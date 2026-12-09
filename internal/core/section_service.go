package core

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

const (
	minHeadingLevel = 1
	maxHeadingLevel = 6
)

// SectionService implements the section half of the transport-agnostic core
// (design D1). It owns breadcrumb derivation and subtree rewrites — logic the
// storage layer deliberately leaves to the business layer.
type SectionService struct {
	db *storage.DB
}

func NewSectionService(db *storage.DB) *SectionService {
	return &SectionService{db: db}
}

// Create inserts a section, deriving its heading level and breadcrumb from
// the requested parent. Top-level sections carry the title alone as their
// breadcrumb.
func (s *SectionService) Create(ctx context.Context, input SectionInput) (*Section, error) {
	if input.Title == "" {
		return nil, NewValidationError("section", "", "title is required")
	}
	if _, err := s.db.GetLibrary(ctx, input.LibraryID); err != nil {
		return nil, wrapStorageError(err, "library", input.LibraryID)
	}

	breadcrumb := input.Title
	heading := input.HeadingLevel
	if input.ParentID != nil {
		parent, err := s.parentSection(ctx, *input.ParentID)
		if err != nil {
			return nil, err
		}
		if parent.LibraryID != input.LibraryID {
			return nil, NewValidationError("section", "",
				fmt.Sprintf("parent section %d belongs to library %q", parent.ID, parent.LibraryID))
		}
		breadcrumb = joinBreadcrumb(parent.Breadcrumb, input.Title)
		if heading == 0 {
			heading = parent.HeadingLevel + 1
		}
	}
	if !isValidHeadingLevel(heading) {
		return nil, NewValidationError("section", "",
			fmt.Sprintf("heading level %d is outside the range %d-%d", heading, minHeadingLevel, maxHeadingLevel))
	}

	record := storage.Section{
		LibraryID:     input.LibraryID,
		ParentID:      input.ParentID,
		Title:         input.Title,
		Breadcrumb:    breadcrumb,
		HeadingLevel:  heading,
		Content:       input.Content,
		TokenEstimate: parser.EstimateTokens(input.Content),
		IsActive:      true,
	}

	// Existence and parent checks ran outside the transaction; the sibling
	// sort_order probe and the insert share one serialized write, so two
	// concurrent creates under the same parent cannot observe the same
	// highest sort_order and race for the slot.
	var id int64
	if err := s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		sortOrder, err := nextSiblingSortOrderTx(ctx, tx, input.LibraryID, input.ParentID)
		if err != nil {
			return err
		}
		record.SortOrder = sortOrder
		var insertErr error
		id, insertErr = storage.InsertSectionTx(ctx, tx, record)
		return insertErr
	}); err != nil {
		return nil, wrapStorageError(err, "section", "")
	}
	return s.Get(ctx, id)
}

func isValidHeadingLevel(level int) bool {
	return level >= minHeadingLevel && level <= maxHeadingLevel
}

func joinBreadcrumb(parentBreadcrumb, title string) string {
	if parentBreadcrumb == "" {
		return title
	}
	return parentBreadcrumb + breadcrumbSeparator + title
}

// nextSiblingSortOrderTx appends after the highest sort_order among the
// parent's children, tolerating gaps left behind by deletions. The MAX read
// and the caller's insert share the same transaction, so a concurrent sibling
// insert cannot slip between the read and the write.
func nextSiblingSortOrderTx(ctx context.Context, tx *sql.Tx, libraryID string, parentID *int64) (int, error) {
	query := `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM sections WHERE library_id = ?`
	if parentID == nil {
		query += ` AND parent_id IS NULL`
	} else {
		query += ` AND parent_id = ?`
	}
	args := []any{libraryID}
	if parentID != nil {
		args = append(args, *parentID)
	}

	var sortOrder int
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&sortOrder); err != nil {
		return 0, fmt.Errorf("find sibling sort order for library %q: %w", libraryID, err)
	}
	return sortOrder, nil
}

// Get returns the section with the given id.
func (s *SectionService) Get(ctx context.Context, id int64) (*Section, error) {
	record, err := s.db.GetSection(ctx, id)
	if err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}
	section := sectionFromStorage(*record)
	return &section, nil
}

// List returns the library's flat section list ordered by sort_order.
func (s *SectionService) List(ctx context.Context, libraryID string) ([]Section, error) {
	if _, err := s.db.GetLibrary(ctx, libraryID); err != nil {
		return nil, wrapStorageError(err, "library", libraryID)
	}
	records, err := s.db.ListSections(ctx, libraryID)
	if err != nil {
		return nil, wrapStorageError(err, "section", "")
	}
	return sectionsFromStorage(records), nil
}

// Tree returns the library's sections nested into SectionNode roots; a
// section's children keep their list order.
func (s *SectionService) Tree(ctx context.Context, libraryID string) ([]*SectionNode, error) {
	sections, err := s.List(ctx, libraryID)
	if err != nil {
		return nil, err
	}
	return buildSectionTree(sections), nil
}

func buildSectionTree(sections []Section) []*SectionNode {
	nodes := make(map[int64]*SectionNode, len(sections))
	for i := range sections {
		nodes[sections[i].ID] = &SectionNode{Section: &sections[i]}
	}

	roots := make([]*SectionNode, 0, len(sections))
	for i := range sections {
		if sections[i].ParentID == nil {
			roots = append(roots, nodes[sections[i].ID])
			continue
		}
		parent, ok := nodes[*sections[i].ParentID]
		if !ok {
			// Orphans cannot exist under the foreign key; keeping them as
			// roots avoids ever silently dropping a row.
			roots = append(roots, nodes[sections[i].ID])
			continue
		}
		parent.Children = append(parent.Children, nodes[sections[i].ID])
	}
	return roots
}

// Update applies title and/or content changes. A title change rebuilds the
// section's breadcrumb and rewrites every descendant's breadcrumb to stay a
// true path from the root. The section update and the whole subtree rewrite
// commit in one transaction: a failure mid-rewrite leaves the previous
// breadcrumbs intact instead of half-updating the tree.
func (s *SectionService) Update(ctx context.Context, id int64, input SectionUpdateInput) (*Section, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if input.Title != nil && *input.Title == "" {
		return nil, NewValidationError("section", formatSectionID(id), "title must not be empty")
	}
	if input.Title == nil && input.Content == nil {
		return current, nil
	}

	fields := storage.SectionUpdate{Title: input.Title, Content: input.Content}
	var newBreadcrumb string
	if input.Title != nil {
		breadcrumb, err := s.breadcrumbForNewTitle(ctx, current, *input.Title)
		if err != nil {
			return nil, err
		}
		fields.Breadcrumb = &breadcrumb
		newBreadcrumb = breadcrumb
	}

	libraryID := current.LibraryID
	if err := s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		updated := time.Now().UTC()
		if err := updateSectionTx(ctx, tx, updated, id, fields); err != nil {
			return wrapStorageError(err, "section", formatSectionID(id))
		}
		if fields.Breadcrumb == nil {
			return nil
		}
		return rewriteSubtreeBreadcrumbsTx(ctx, tx, updated, libraryID, id, newBreadcrumb)
	}); err != nil {
		return nil, serviceError(err, "section", formatSectionID(id))
	}
	return s.Get(ctx, id)
}

func (s *SectionService) breadcrumbForNewTitle(ctx context.Context, section *Section, title string) (string, error) {
	if section.ParentID == nil {
		return title, nil
	}
	parent, err := s.parentSection(ctx, *section.ParentID)
	if err != nil {
		return "", err
	}
	return joinBreadcrumb(parent.Breadcrumb, title), nil
}

// MoveUp swaps the section one slot earlier among its siblings.
func (s *SectionService) MoveUp(ctx context.Context, id int64) (*Section, error) {
	return s.move(ctx, id, storage.DirectionUp)
}

// MoveDown swaps the section one slot later among its siblings.
func (s *SectionService) MoveDown(ctx context.Context, id int64) (*Section, error) {
	return s.move(ctx, id, storage.DirectionDown)
}

func (s *SectionService) move(ctx context.Context, id int64, direction string) (*Section, error) {
	if err := s.db.MoveSection(ctx, id, direction); err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}
	return s.Get(ctx, id)
}

// Reparent moves the section under a new parent (nil promotes it to a root)
// and rebuilds the breadcrumbs of the section and its whole subtree, since
// they all extend the moved section's path. Validation, the parent move, and
// the whole subtree rewrite commit in one transaction so a failure mid-chain
// cannot leave a reparented root with stale descendants. The structural
// checks run before the transaction and again inside it (against the
// transaction's own snapshot): the earlier reads can go stale while a
// concurrent writer holds the lock, and only the in-tx re-validation can
// still stop a move that has just become cycle-forming.
func (s *SectionService) Reparent(ctx context.Context, id int64, newParentID *int64) (*Section, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if storage.SameParentID(current.ParentID, newParentID) {
		return current, nil
	}

	sections, err := s.librarySections(ctx, current.LibraryID)
	if err != nil {
		return nil, err
	}
	children := indexSectionRefChildren(sectionRefList(sections))

	breadcrumb := current.Title
	if newParentID != nil {
		parent, err := s.parentSection(ctx, *newParentID)
		if err != nil {
			return nil, err
		}
		if parent.LibraryID != current.LibraryID {
			return nil, NewValidationError("section", formatSectionID(id),
				fmt.Sprintf("parent section %d belongs to library %q", parent.ID, parent.LibraryID))
		}
		if isWithinSubtree(children, id, parent.ID) {
			return nil, NewValidationError("section", formatSectionID(id),
				fmt.Sprintf("cannot move section %d under its own descendant %d", id, parent.ID))
		}
		breadcrumb = joinBreadcrumb(parent.Breadcrumb, current.Title)
	}

	libraryID := current.LibraryID
	if err := s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		return reparentSectionTx(ctx, tx, libraryID, id, newParentID, breadcrumb)
	}); err != nil {
		return nil, serviceError(err, "section", formatSectionID(id))
	}
	return s.Get(ctx, id)
}

// reparentSectionTx runs the in-transaction half of Reparent. Before mutating,
// it re-validates the two structural invariants against the transaction's own
// snapshot: the pre-transaction reads (target parent in the library, no move
// inside the subtree) may be stale by the time the write lock is taken, and
// applying a stale move would weave a parent cycle that the breadcrumb
// rewrite recurses into. A re-validation failure is the same validation
// error the pre-transaction check would have produced. The moved row's own
// continued existence is not re-checked here: if it vanished,
// updateSectionParentTx's rows-affected check surfaces ErrNotFound and the
// transaction rolls back.
func reparentSectionTx(ctx context.Context, tx *sql.Tx, libraryID string, id int64, newParentID *int64, breadcrumb string) error {
	if newParentID != nil {
		refs, err := listSectionRefsTx(ctx, tx, libraryID)
		if err != nil {
			return wrapStorageError(err, "section", "")
		}
		if !slices.ContainsFunc(refs, func(ref sectionRef) bool { return ref.id == *newParentID }) {
			return NewValidationError("section", formatSectionID(id),
				fmt.Sprintf("parent section %d is no longer part of library %q", *newParentID, libraryID))
		}
		if isWithinSubtree(indexSectionRefChildren(refs), id, *newParentID) {
			return NewValidationError("section", formatSectionID(id),
				fmt.Sprintf("cannot move section %d under its own descendant %d", id, *newParentID))
		}
	}

	updated := time.Now().UTC()
	if err := updateSectionParentTx(ctx, tx, updated, libraryID, id, newParentID); err != nil {
		return wrapStorageError(err, "section", formatSectionID(id))
	}
	if err := updateSectionTx(ctx, tx, updated, id, storage.SectionUpdate{Breadcrumb: &breadcrumb}); err != nil {
		return wrapStorageError(err, "section", formatSectionID(id))
	}
	return rewriteSubtreeBreadcrumbsTx(ctx, tx, updated, libraryID, id, breadcrumb)
}

// sectionRef is the read model the subtree rewrite needs: the identity,
// position, and title of one section. The values come from the same
// transaction whose writes commit with them, so the walk never sees a
// half-updated snapshot.
type sectionRef struct {
	id       int64
	parentID *int64
	title    string
}

// siblingOrder pairs a section id with its current position under one parent.
type siblingOrder struct {
	id    int64
	order int
}

func listSectionRefsTx(ctx context.Context, tx *sql.Tx, libraryID string) ([]sectionRef, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, parent_id, title FROM sections WHERE library_id = ? ORDER BY sort_order, id`,
		libraryID,
	)
	if err != nil {
		return nil, fmt.Errorf("list sections for library %q: %w", libraryID, err)
	}
	defer rows.Close()

	refs := make([]sectionRef, 0, 16)
	for rows.Next() {
		var parentID sql.NullInt64
		var ref sectionRef
		if err := rows.Scan(&ref.id, &parentID, &ref.title); err != nil {
			return nil, fmt.Errorf("list sections for library %q: %w", libraryID, err)
		}
		if parentID.Valid {
			ref.parentID = &parentID.Int64
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list sections for library %q: %w", libraryID, err)
	}
	return refs, nil
}

// updateSectionTx applies the non-nil SectionUpdate fields at the
// transaction's connection, mirroring storage.UpdateSection's column
// handling: updated_at always refreshes and a content change recalculates
// token_estimate. Zero affected rows surface as storage.ErrNotFound so the
// caller's wrap keeps the usual NotFound mapping.
func updateSectionTx(ctx context.Context, tx *sql.Tx, updated time.Time, id int64, fields storage.SectionUpdate) error {
	setClauses := []string{"updated_at = ?"}
	args := []any{updated.Format(storage.TimestampFormat)}
	if fields.Title != nil {
		setClauses = append(setClauses, "title = ?")
		args = append(args, *fields.Title)
	}
	if fields.Breadcrumb != nil {
		setClauses = append(setClauses, "breadcrumb = ?")
		args = append(args, *fields.Breadcrumb)
	}
	if fields.HeadingLevel != nil {
		setClauses = append(setClauses, "heading_level = ?")
		args = append(args, *fields.HeadingLevel)
	}
	if fields.Content != nil {
		setClauses = append(setClauses, "content = ?", "token_estimate = ?")
		args = append(args, *fields.Content, parser.EstimateTokens(*fields.Content))
	}
	args = append(args, id)

	query := `UPDATE sections SET ` + strings.Join(setClauses, ", ") + ` WHERE id = ?`
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update section %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update section %d: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("update section %d: %w", id, storage.ErrNotFound)
	}
	return nil
}

// updateSectionParentTx changes the section's parent inside the caller's
// transaction. It mirrors the writes of storage's reparentSectionTx — the
// parent update plus the append-as-last-child renumbering that keeps sibling
// sort_order values unique — so the move commits together with the breadcrumb
// rewrite it triggers instead of as its own autocommit.
func updateSectionParentTx(ctx context.Context, tx *sql.Tx, updated time.Time, libraryID string, id int64, newParentID *int64) error {
	result, err := tx.ExecContext(ctx,
		`UPDATE sections SET parent_id = ?, updated_at = ? WHERE id = ?`,
		newParentID, updated.Format(storage.TimestampFormat), id,
	)
	if err != nil {
		return fmt.Errorf("reparent section %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("reparent section %d: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("reparent section %d: %w", id, storage.ErrNotFound)
	}
	if newParentID == nil {
		return nil
	}
	return appendAsLastChildTx(ctx, tx, updated, libraryID, id, *newParentID)
}

// appendAsLastChildTx renews the moved section's new siblings: the children
// read inside the transaction already include the moved row (the re-parent
// write just landed), so it is removed and re-appended at the tail, then
// every sibling whose stored sort_order differs from its position is
// renumbered into a unique 0..n-1 sequence. The read is scoped to the
// parent's library too: parent_id references a globally unique section id,
// so the filter is redundant, but it keeps the sibling invariant local
// instead of leaning on that uniqueness.
func appendAsLastChildTx(ctx context.Context, tx *sql.Tx, updated time.Time, libraryID string, sectionID, newParentID int64) error {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, sort_order FROM sections WHERE library_id = ? AND parent_id = ? ORDER BY sort_order, id`,
		libraryID, newParentID,
	)
	if err != nil {
		return fmt.Errorf("load sibling sections of parent section %d: %w", newParentID, err)
	}
	defer rows.Close()

	siblings := make([]siblingOrder, 0, 8)
	movedOrder := -1
	for rows.Next() {
		var sibling siblingOrder
		if err := rows.Scan(&sibling.id, &sibling.order); err != nil {
			return fmt.Errorf("load sibling sections of parent section %d: %w", newParentID, err)
		}
		if sibling.id == sectionID {
			movedOrder = sibling.order
			continue
		}
		siblings = append(siblings, sibling)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("load sibling sections of parent section %d: %w", newParentID, err)
	}
	siblings = append(siblings, siblingOrder{id: sectionID, order: movedOrder})

	updatedArg := updated.Format(storage.TimestampFormat)
	for position, sibling := range siblings {
		if sibling.order == position {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE sections SET sort_order = ?, updated_at = ? WHERE id = ?`,
			position, updatedArg, sibling.id,
		); err != nil {
			return fmt.Errorf("renumber section %d: %w", sibling.id, err)
		}
	}
	return nil
}

// rewriteSubtreeBreadcrumbsTx rebuilds the breadcrumbs of the section's
// descendants from its new breadcrumb plus each child title, walking
// depth-first. The tree read and every write share the caller's transaction,
// so a failure mid-walk rolls the whole rewrite (and the triggering parent
// change) back atomically.
func rewriteSubtreeBreadcrumbsTx(
	ctx context.Context,
	tx *sql.Tx,
	updated time.Time,
	libraryID string,
	nodeID int64,
	nodeBreadcrumb string,
) error {
	refs, err := listSectionRefsTx(ctx, tx, libraryID)
	if err != nil {
		return wrapStorageError(err, "section", "")
	}
	return rewriteChildrenBreadcrumbsTx(ctx, tx, updated, indexSectionRefChildren(refs), nodeID, nodeBreadcrumb, map[int64]bool{nodeID: true})
}

// rewriteChildrenBreadcrumbsTx writes each child's breadcrumb from its
// parent's and recurses into the child's own children. The visited set turns
// a looping parent chain (only possible in a hand-corrupted database; intact
// databases are acyclic by the foreign keys) into a refusal instead of an
// endless recursion, mirroring the fail-closed discipline of the storage
// ancestry walk: the caller's transaction rolls everything back.
func rewriteChildrenBreadcrumbsTx(
	ctx context.Context,
	tx *sql.Tx,
	updated time.Time,
	children map[int64][]sectionRef,
	nodeID int64,
	nodeBreadcrumb string,
	visited map[int64]bool,
) error {
	for _, child := range children[nodeID] {
		if visited[child.id] {
			return fmt.Errorf("parent chain cycle at section %d", child.id)
		}
		visited[child.id] = true
		breadcrumb := joinBreadcrumb(nodeBreadcrumb, child.title)
		if err := updateSectionTx(ctx, tx, updated, child.id, storage.SectionUpdate{Breadcrumb: &breadcrumb}); err != nil {
			return wrapStorageError(err, "section", formatSectionID(child.id))
		}
		if err := rewriteChildrenBreadcrumbsTx(ctx, tx, updated, children, child.id, breadcrumb, visited); err != nil {
			return err
		}
	}
	return nil
}

// Enable unhides the section for searches.
func (s *SectionService) Enable(ctx context.Context, id int64) (*Section, error) {
	return s.setActive(ctx, id, true)
}

// Disable hides the section from searches and listings.
func (s *SectionService) Disable(ctx context.Context, id int64) (*Section, error) {
	return s.setActive(ctx, id, false)
}

func (s *SectionService) setActive(ctx context.Context, id int64, active bool) (*Section, error) {
	if err := s.db.SetSectionActive(ctx, id, active); err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}
	return s.Get(ctx, id)
}

// Delete removes the section; its descendants disappear through the storage
// cascade.
func (s *SectionService) Delete(ctx context.Context, id int64) error {
	if err := s.db.DeleteSection(ctx, id); err != nil {
		return wrapStorageError(err, "section", formatSectionID(id))
	}
	return nil
}

func (s *SectionService) parentSection(ctx context.Context, id int64) (*Section, error) {
	record, err := s.db.GetSection(ctx, id)
	if err != nil {
		return nil, wrapStorageError(err, "parent section", formatSectionID(id))
	}
	section := sectionFromStorage(*record)
	return &section, nil
}

func (s *SectionService) librarySections(ctx context.Context, libraryID string) ([]Section, error) {
	records, err := s.db.ListSections(ctx, libraryID)
	if err != nil {
		return nil, wrapStorageError(err, "section", "")
	}
	return sectionsFromStorage(records), nil
}

// indexSectionRefChildren groups subtree-walk refs by parent id. Roots and
// refs whose parent is absent from the slice stay unindexed, so the walk
// cannot reach them.
func indexSectionRefChildren(refs []sectionRef) map[int64][]sectionRef {
	children := make(map[int64][]sectionRef, len(refs))
	for _, ref := range refs {
		if ref.parentID == nil {
			continue
		}
		children[*ref.parentID] = append(children[*ref.parentID], ref)
	}
	return children
}

// sectionRefList projects full section records onto the subtree-walk read
// model: the walk needs only identity and parent position.
func sectionRefList(sections []Section) []sectionRef {
	refs := make([]sectionRef, 0, len(sections))
	for _, section := range sections {
		refs = append(refs, sectionRef{id: section.ID, parentID: section.ParentID, title: section.Title})
	}
	return refs
}

// isWithinSubtree reports whether candidateID sits anywhere in the subtree
// rooted at rootID, including the root itself (a section cannot adopt itself
// as parent). The visited set keeps the walk at one visit per section — all
// membership needs — so it terminates on a hand-corrupted children map that
// loops instead of re-expanding the same nodes forever.
func isWithinSubtree(children map[int64][]sectionRef, rootID, candidateID int64) bool {
	queue := []int64{rootID}
	visited := map[int64]bool{rootID: true}
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if nodeID == candidateID {
			return true
		}
		for _, child := range children[nodeID] {
			if visited[child.id] {
				continue
			}
			visited[child.id] = true
			queue = append(queue, child.id)
		}
	}
	return false
}

func formatSectionID(id int64) string {
	return strconv.FormatInt(id, 10)
}
