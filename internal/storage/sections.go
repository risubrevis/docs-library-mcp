package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
)

const sectionColumns = `id, library_id, parent_id, title, breadcrumb, heading_level, content, token_estimate, sort_order, is_active, created_at, updated_at`

const insertSectionSQL = `INSERT INTO sections (
	id, library_id, parent_id, title, breadcrumb, heading_level,
	content, token_estimate, sort_order, is_active, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id`

const selectSectionSQL = `SELECT ` + sectionColumns + ` FROM sections WHERE id = ?`

const deleteSectionSQL = `DELETE FROM sections WHERE id = ?`

// Direction values accepted by MoveSection.
const (
	DirectionUp   = "up"
	DirectionDown = "down"
)

// InsertSection stores a new section and returns its generated ID. When
// sec.ID is non-zero it is used instead of the AUTOINCREMENT value. A parent
// must exist and belong to the same library; zero timestamps default to now.
func (db *DB) InsertSection(ctx context.Context, sec Section) (int64, error) {
	return insertSection(ctx, db, sec)
}

// InsertSectionTx inserts a section inside a caller-managed transaction with
// the same validation as InsertSection; bulk imports interleave library and
// section writes this way (design D4).
func InsertSectionTx(ctx context.Context, tx *sql.Tx, sec Section) (int64, error) {
	return insertSection(ctx, tx, sec)
}

func insertSection(ctx context.Context, q queryer, sec Section) (int64, error) {
	if sec.ParentID != nil {
		parent, err := fetchSection(ctx, q, *sec.ParentID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, notFound("parent section", *sec.ParentID)
		}
		if err != nil {
			return 0, fmt.Errorf("load parent section %d: %w", *sec.ParentID, err)
		}
		if parent.LibraryID != sec.LibraryID {
			return 0, fmt.Errorf(
				"insert section in library %q: parent section %d belongs to library %q",
				sec.LibraryID, *sec.ParentID, parent.LibraryID,
			)
		}
	}

	createdAt, updatedAt := fillTimestamps(sec.CreatedAt, sec.UpdatedAt)
	var sectionID int64
	if err := q.QueryRowContext(ctx, insertSectionSQL,
		nullableID(sec.ID),
		sec.LibraryID, sec.ParentID,
		sec.Title, sec.Breadcrumb, sec.HeadingLevel, sec.Content, sec.TokenEstimate,
		sec.SortOrder, boolToInt(sec.IsActive),
		formatTime(createdAt), formatTime(updatedAt),
	).Scan(&sectionID); err != nil {
		return 0, fmt.Errorf("insert section %q into library %q: %w", sec.Title, sec.LibraryID, err)
	}
	return sectionID, nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// GetSection returns the section with the given ID, or ErrNotFound.
func (db *DB) GetSection(ctx context.Context, id int64) (*Section, error) {
	section, err := fetchSection(ctx, db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("section", id)
	}
	if err != nil {
		return nil, fmt.Errorf("get section %d: %w", id, err)
	}
	return &section, nil
}

// ListSections returns the flat section list of a library ordered by
// sort_order (sibling groups interleave).
func (db *DB) ListSections(ctx context.Context, libraryID string) ([]Section, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT `+sectionColumns+` FROM sections WHERE library_id = ? ORDER BY sort_order, id`,
		libraryID,
	)
	if err != nil {
		return nil, fmt.Errorf("list sections for library %q: %w", libraryID, err)
	}
	sections, err := collectRows(rows, scanSection)
	if err != nil {
		return nil, fmt.Errorf("list sections for library %q: %w", libraryID, err)
	}
	return sections, nil
}

// ListSectionTree returns the library's sections in depth-first order: every
// section appears after its parent, siblings keep their sort_order.
func (db *DB) ListSectionTree(ctx context.Context, libraryID string) ([]Section, error) {
	sections, err := db.ListSections(ctx, libraryID)
	if err != nil {
		return nil, err
	}
	return orderDepthFirst(sections), nil
}

func orderDepthFirst(sections []Section) []Section {
	children := make(map[int64][]Section, len(sections))
	var roots []Section
	for _, section := range sections {
		if section.ParentID == nil {
			roots = append(roots, section)
			continue
		}
		children[*section.ParentID] = append(children[*section.ParentID], section)
	}

	ordered := make([]Section, 0, len(sections))
	for _, root := range roots {
		ordered = append(ordered, root)
		ordered = appendDescendants(ordered, root.ID, children)
	}

	// Sections whose parent is missing from this library cannot be reached
	// by the walk; surface them instead of silently dropping them.
	if len(ordered) < len(sections) {
		emitted := idSet(ordered)
		for _, section := range sections {
			if !emitted[section.ID] {
				ordered = append(ordered, section)
			}
		}
	}
	return ordered
}

func appendDescendants(into []Section, parentID int64, children map[int64][]Section) []Section {
	for _, child := range children[parentID] {
		into = append(into, child)
		into = appendDescendants(into, child.ID, children)
	}
	return into
}

func idSet(sections []Section) map[int64]bool {
	set := make(map[int64]bool, len(sections))
	for _, section := range sections {
		set[section.ID] = true
	}
	return set
}

// UpdateSection applies the non-nil fields to the section and refreshes
// updated_at. Content changes recalculate token_estimate (design D6:
// len(content)/4 as a deterministic approximation).
func (db *DB) UpdateSection(ctx context.Context, id int64, fields SectionUpdate) error {
	upd := newColumnUpdate()
	upd.add("updated_at", formatTime(time.Now().UTC()))
	if fields.Title != nil {
		upd.add("title", *fields.Title)
	}
	if fields.Breadcrumb != nil {
		upd.add("breadcrumb", *fields.Breadcrumb)
	}
	if fields.HeadingLevel != nil {
		upd.add("heading_level", *fields.HeadingLevel)
	}
	if fields.Content != nil {
		upd.add("content", *fields.Content)
		upd.add("token_estimate", parser.EstimateTokens(*fields.Content))
	}

	query := `UPDATE sections SET ` + upd.sql() + ` WHERE id = ?`
	result, err := db.ExecContext(ctx, query, append(upd.args, id)...)
	if err != nil {
		return fmt.Errorf("update section %d: %w", id, err)
	}
	return requireRowsAffected(result, "section", id)
}

// MoveSection swaps the section one slot up or down among its siblings and
// normalizes sibling sort_order values to a unique 0..n-1 sequence. A section
// already at the edge stays put.
func (db *DB) MoveSection(ctx context.Context, id int64, direction string) error {
	if direction != DirectionUp && direction != DirectionDown {
		return fmt.Errorf("invalid move direction %q: must be %q or %q", direction, DirectionUp, DirectionDown)
	}
	return db.WriteTx(ctx, func(tx *sql.Tx) error {
		return moveSectionTx(ctx, tx, id, direction)
	})
}

func moveSectionTx(ctx context.Context, tx *sql.Tx, id int64, direction string) error {
	sec, err := fetchSection(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("section", id)
	}
	if err != nil {
		return fmt.Errorf("load section %d: %w", id, err)
	}

	siblings, err := fetchSectionSiblings(ctx, tx, sec.LibraryID, sec.ParentID)
	if err != nil {
		return err
	}
	if len(siblings) < 2 {
		return nil
	}

	index := -1
	for i, sibling := range siblings {
		if sibling.id == id {
			index = i
			break
		}
	}
	if index < 0 {
		return fmt.Errorf("move section %d: not found among its %d siblings", id, len(siblings))
	}

	target := index
	if direction == DirectionUp {
		target--
	} else {
		target++
	}
	if target < 0 || target >= len(siblings) {
		return nil
	}

	movedTarget := siblings[index]
	reordered := insertAt(removeAt(siblings, index), movedTarget, target)
	return renumberSections(ctx, tx, reordered)
}

func renumberSections(ctx context.Context, tx *sql.Tx, siblings []sectionSibling) error {
	for position, sibling := range siblings {
		if sibling.order == position {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE sections SET sort_order = ?, updated_at = ? WHERE id = ?`,
			position, formatTime(time.Now().UTC()), sibling.id,
		); err != nil {
			return fmt.Errorf("renumber section %d: %w", sibling.id, err)
		}
	}
	return nil
}

type sectionSibling struct {
	id    int64
	order int
}

func scanSectionSibling(row rowScanner) (sectionSibling, error) {
	var sibling sectionSibling
	if err := row.Scan(&sibling.id, &sibling.order); err != nil {
		return sectionSibling{}, err
	}
	return sibling, nil
}

func fetchSectionSiblings(ctx context.Context, q queryer, libraryID string, parentID *int64) ([]sectionSibling, error) {
	base := `SELECT id, sort_order FROM sections WHERE library_id = ?`
	if parentID == nil {
		base += ` AND parent_id IS NULL`
	} else {
		base += ` AND parent_id = ?`
	}
	base += ` ORDER BY sort_order, id`

	args := []any{libraryID}
	if parentID != nil {
		args = append(args, *parentID)
	}

	rows, err := q.QueryContext(ctx, base, args...)
	if err != nil {
		return nil, fmt.Errorf("load sibling sections of library %q: %w", libraryID, err)
	}
	siblings, err := collectRows(rows, scanSectionSibling)
	if err != nil {
		return nil, fmt.Errorf("load sibling sections of library %q: %w", libraryID, err)
	}
	return siblings, nil
}

// reparentSectionTx moves a section under a new parent inside a
// caller-managed transaction (the service layer commits it together with the
// breadcrumb rewrite it triggers). The new parent must exist, live in the
// same library, and must not be a descendant of the moved section. Among the
// new siblings the section becomes the last child and sibling positions are
// renumbered.
func reparentSectionTx(ctx context.Context, tx *sql.Tx, id int64, newParentID *int64) error {
	sec, err := fetchSection(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("section", id)
	}
	if err != nil {
		return fmt.Errorf("load section %d: %w", id, err)
	}
	if SameParentID(sec.ParentID, newParentID) {
		return nil
	}

	var parent Section
	if newParentID != nil {
		parent, err = fetchSection(ctx, tx, *newParentID)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("parent section", *newParentID)
		}
		if err != nil {
			return fmt.Errorf("load parent section %d: %w", *newParentID, err)
		}
		if parent.LibraryID != sec.LibraryID {
			return fmt.Errorf(
				"reparent section %d: parent belongs to library %q, section to %q",
				id, parent.LibraryID, sec.LibraryID,
			)
		}
		descendant, err := isDescendantOf(ctx, tx, id, parent)
		if err != nil {
			return fmt.Errorf("reparent section %d: verify ancestry under %d: %w", id, *newParentID, err)
		}
		if descendant {
			return fmt.Errorf("reparent section %d under %d: cannot move a section under its own descendant", id, *newParentID)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE sections SET parent_id = ?, updated_at = ? WHERE id = ?`,
		newParentID, formatTime(time.Now().UTC()), id,
	); err != nil {
		return fmt.Errorf("reparent section %d: %w", id, err)
	}

	if newParentID != nil {
		return appendAsLastChild(ctx, tx, sec, *newParentID)
	}
	return nil
}

// SameParentID reports whether the section already sits under the requested
// parent (nil on both sides counts as equal). Exported because the core layer
// needs the same nil-safe comparison and core already imports storage.
func SameParentID(current, requested *int64) bool {
	if current == nil || requested == nil {
		return current == nil && requested == nil
	}
	return *current == *requested
}

// isDescendantOf reports whether sectionID sits anywhere on the parent chain
// of candidate, including the degenerate section == candidate case. A chain
// read error is propagated instead of reporting "not a descendant": an
// unreadable chain cannot prove the move safe, so the caller refuses it.
// The visited set gives a looping parent chain the same treatment (hand
// corrupted data only; intact databases are acyclic by the foreign keys):
// it is reported as a cycle instead of walking the same ancestors forever.
func isDescendantOf(ctx context.Context, tx *sql.Tx, sectionID int64, candidate Section) (bool, error) {
	visited := make(map[int64]bool, 8)
	for ancestor := candidate; ; {
		if ancestor.ID == sectionID {
			return true, nil
		}
		if visited[ancestor.ID] {
			return false, fmt.Errorf("parent chain cycle at section %d", ancestor.ID)
		}
		visited[ancestor.ID] = true
		if ancestor.ParentID == nil {
			return false, nil
		}
		fetched, err := fetchSection(ctx, tx, *ancestor.ParentID)
		if err != nil {
			return false, fmt.Errorf(
				"walk parent chain of section %d at ancestor %d: %w",
				candidate.ID, *ancestor.ParentID, err,
			)
		}
		ancestor = fetched
	}
}

// appendAsLastChild renews the moved section's siblings: the fetched children
// already include the moved row (the re-parent write just landed), so it is
// removed and re-appended at the tail, then everything is renumbered into a
// unique 0..n-1 sequence.
func appendAsLastChild(ctx context.Context, tx *sql.Tx, sec Section, newParentID int64) error {
	children, err := fetchSectionSiblings(ctx, tx, sec.LibraryID, &newParentID)
	if err != nil {
		return err
	}

	withoutMoved := make([]sectionSibling, 0, len(children))
	for _, child := range children {
		if child.id != sec.ID {
			withoutMoved = append(withoutMoved, child)
		}
	}
	renumbered := append(withoutMoved, sectionSibling{id: sec.ID, order: sec.SortOrder})
	return renumberSections(ctx, tx, renumbered)
}

// SetSectionActive enables or disables the section.
func (db *DB) SetSectionActive(ctx context.Context, id int64, active bool) error {
	result, err := db.ExecContext(ctx,
		`UPDATE sections SET is_active = ?, updated_at = ? WHERE id = ?`,
		boolToInt(active), formatTime(time.Now().UTC()), id,
	)
	if err != nil {
		return fmt.Errorf("set active on section %d: %w", id, err)
	}
	return requireRowsAffected(result, "section", id)
}

// DeleteSection removes the section; all descendant sections (and their FTS
// entries) disappear through the foreign-key cascade.
func (db *DB) DeleteSection(ctx context.Context, id int64) error {
	result, err := db.ExecContext(ctx, deleteSectionSQL, id)
	if err != nil {
		return fmt.Errorf("delete section %d: %w", id, err)
	}
	return requireRowsAffected(result, "section", id)
}

// ActiveSectionCounts reports how many active sections each library owns.
// Libraries without active sections are absent from the result.
func (db *DB) ActiveSectionCounts(ctx context.Context) (map[string]int, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT library_id, COUNT(*) FROM sections WHERE is_active = 1 GROUP BY library_id`,
	)
	if err != nil {
		return nil, fmt.Errorf("count active sections per library: %w", err)
	}
	counts, err := collectRows(rows, scanSectionCount)
	if err != nil {
		return nil, fmt.Errorf("count active sections per library: %w", err)
	}

	countsByLibrary := make(map[string]int, len(counts))
	for _, entry := range counts {
		countsByLibrary[entry.libraryID] = entry.count
	}
	return countsByLibrary, nil
}

type sectionCount struct {
	libraryID string
	count     int
}

func scanSectionCount(row rowScanner) (sectionCount, error) {
	var entry sectionCount
	if err := row.Scan(&entry.libraryID, &entry.count); err != nil {
		return sectionCount{}, err
	}
	return entry, nil
}
