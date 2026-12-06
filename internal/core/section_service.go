package core

import (
	"context"
	"fmt"
	"strconv"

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

	siblings, err := s.db.ListSections(ctx, input.LibraryID)
	if err != nil {
		return nil, wrapStorageError(err, "section", "")
	}

	record := storage.Section{
		LibraryID:     input.LibraryID,
		ParentID:      input.ParentID,
		Title:         input.Title,
		Breadcrumb:    breadcrumb,
		HeadingLevel:  heading,
		Content:       input.Content,
		TokenEstimate: estimateTokens(input.Content),
		SortOrder:     nextSiblingSortOrder(siblings, input.ParentID),
		IsActive:      true,
	}

	id, err := s.db.InsertSection(ctx, record)
	if err != nil {
		return nil, wrapStorageError(err, "section", "")
	}
	return s.Get(ctx, id)
}

// estimateTokens mirrors the parser's bytes/4 approximation (design D6) so
// service-created sections rank the same as imported ones.
func estimateTokens(content string) int {
	return len(content) / 4
}

func isValidHeadingLevel(level int) bool {
	return level >= minHeadingLevel && level <= maxHeadingLevel
}

func joinBreadcrumb(parentBreadcrumb, title string) string {
	if parentBreadcrumb == "" {
		return title
	}
	return parentBreadcrumb + " > " + title
}

// nextSiblingSortOrder appends after every existing sibling, tolerating gaps
// left behind by deletions.
func nextSiblingSortOrder(sections []storage.Section, parentID *int64) int {
	highest := -1
	for _, section := range sections {
		if !sameParentID(section.ParentID, parentID) {
			continue
		}
		if section.SortOrder > highest {
			highest = section.SortOrder
		}
	}
	return highest + 1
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
// true path from the root.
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
	if err := s.db.UpdateSection(ctx, id, fields); err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}

	if fields.Breadcrumb != nil {
		sections, err := s.librarySections(ctx, current.LibraryID)
		if err != nil {
			return nil, err
		}
		if err := s.rewriteSubtreeBreadcrumbs(ctx, indexChildren(sections), *current, newBreadcrumb); err != nil {
			return nil, err
		}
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
// they all extend the moved section's path.
func (s *SectionService) Reparent(ctx context.Context, id int64, newParentID *int64) (*Section, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if sameParentID(current.ParentID, newParentID) {
		return current, nil
	}

	sections, err := s.librarySections(ctx, current.LibraryID)
	if err != nil {
		return nil, err
	}
	children := indexChildren(sections)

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

	if err := s.db.ReparentSection(ctx, id, newParentID); err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}
	if err := s.db.UpdateSection(ctx, id, storage.SectionUpdate{Breadcrumb: &breadcrumb}); err != nil {
		return nil, wrapStorageError(err, "section", formatSectionID(id))
	}
	if err := s.rewriteSubtreeBreadcrumbs(ctx, children, *current, breadcrumb); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// rewriteSubtreeBreadcrumbs rebuilds each descendant's breadcrumb from its
// parent's new breadcrumb plus the child title, walking depth-first from the
// section whose breadcrumb just changed.
func (s *SectionService) rewriteSubtreeBreadcrumbs(
	ctx context.Context,
	children map[int64][]Section,
	node Section,
	nodeBreadcrumb string,
) error {
	for _, child := range children[node.ID] {
		breadcrumb := joinBreadcrumb(nodeBreadcrumb, child.Title)
		if err := s.db.UpdateSection(ctx, child.ID, storage.SectionUpdate{Breadcrumb: &breadcrumb}); err != nil {
			return wrapStorageError(err, "section", formatSectionID(child.ID))
		}
		if err := s.rewriteSubtreeBreadcrumbs(ctx, children, child, breadcrumb); err != nil {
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

func indexChildren(sections []Section) map[int64][]Section {
	children := make(map[int64][]Section, len(sections))
	for _, section := range sections {
		if section.ParentID == nil {
			continue
		}
		children[*section.ParentID] = append(children[*section.ParentID], section)
	}
	return children
}

// isWithinSubtree reports whether candidateID sits anywhere in the subtree
// rooted at rootID, including the root itself (a section cannot adopt itself
// as parent).
func isWithinSubtree(children map[int64][]Section, rootID, candidateID int64) bool {
	queue := []int64{rootID}
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if nodeID == candidateID {
			return true
		}
		for _, child := range children[nodeID] {
			queue = append(queue, child.ID)
		}
	}
	return false
}

func sameParentID(current, requested *int64) bool {
	if current == nil || requested == nil {
		return current == nil && requested == nil
	}
	return *current == *requested
}

func formatSectionID(id int64) string {
	return strconv.FormatInt(id, 10)
}
