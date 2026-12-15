package core

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// LibraryService implements the library half of the transport-agnostic core
// (design D1): MCP, REST, and CLI adapters call these methods instead of
// duplicating business rules per surface.
type LibraryService struct {
	db *storage.DB
}

func NewLibraryService(db *storage.DB) *LibraryService {
	return &LibraryService{db: db}
}

// Create builds a library from input, generating the slug id from name and
// version the same way imports do.
func (s *LibraryService) Create(ctx context.Context, input LibraryInput) (*Library, error) {
	id := parser.GenerateLibraryID(derefString(input.Name), derefString(input.Version))
	return s.CreateWithID(ctx, id, input)
}

// CreateWithID builds a library under a caller-supplied id, so front matter
// that names its own id keeps working through the service layer.
func (s *LibraryService) CreateWithID(ctx context.Context, id string, input LibraryInput) (*Library, error) {
	if input.Name == nil || *input.Name == "" {
		return nil, NewValidationError("library", id, "name is required")
	}
	if id == "" {
		return nil, NewValidationError("library", id, "id must not be empty")
	}

	record := storage.Library{
		ID:          id,
		Name:        derefString(input.Name),
		Version:     derefString(input.Version),
		Description: derefString(input.Description),
		Tags:        inputTags(input),
		IsActive:    true,
	}

	// The existence probe shares the insert's transaction so a concurrent
	// create cannot slip between check and write.
	err := s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		_, lookupErr := storage.GetLibraryTx(ctx, tx, id)
		if lookupErr == nil {
			return NewConflictError("library", id, "already exists")
		}
		if !storage.IsNotFound(lookupErr) {
			return lookupErr
		}
		return storage.InsertLibraryTx(ctx, tx, record)
	})
	if err != nil {
		return nil, serviceError(err, "library", id)
	}
	return s.Get(ctx, id)
}

func inputTags(input LibraryInput) []string {
	if input.Tags == nil {
		return []string{}
	}
	return *input.Tags
}

// Get returns the library with the given id.
func (s *LibraryService) Get(ctx context.Context, id string) (*Library, error) {
	record, err := s.db.GetLibrary(ctx, id)
	if err != nil {
		return nil, serviceError(err, "library", id)
	}
	library := libraryFromStorage(*record)
	return &library, nil
}

// List returns libraries ordered by sort_order. Inactive ones are hidden
// unless includeInactive is set; every result carries its active section
// count for compact listings (design D7).
func (s *LibraryService) List(ctx context.Context, includeInactive bool) ([]Library, error) {
	records, err := s.db.ListLibraries(ctx, includeInactive)
	if err != nil {
		return nil, serviceError(err, "library", "")
	}
	counts, err := s.db.ActiveSectionCounts(ctx)
	if err != nil {
		return nil, serviceError(err, "library", "")
	}

	libraries := make([]Library, len(records))
	for i, record := range records {
		libraries[i] = libraryFromStorage(record)
		libraries[i].SectionCount = counts[record.ID]
	}
	return libraries, nil
}

// Library listing sort values accepted by LibraryPageFilter.Sort, and listing
// active-state values. They mirror the storage clause whitelist.
const (
	LibrarySortManual       = storage.LibrarySortManual
	LibrarySortNameAsc      = storage.LibrarySortNameAsc
	LibrarySortNameDesc     = storage.LibrarySortNameDesc
	LibrarySortCreatedAsc   = storage.LibrarySortCreatedAsc
	LibrarySortCreatedDesc  = storage.LibrarySortCreatedDesc
	LibrarySortSectionsAsc  = storage.LibrarySortSectionsAsc
	LibrarySortSectionsDesc = storage.LibrarySortSectionsDesc

	LibraryActiveDefault = storage.LibraryActiveOnly
	LibraryInactiveOnly  = storage.LibraryInactiveOnly
	LibraryAllStates     = storage.LibraryAllStates
)

// librarySorts and libraryActiveStates back the Valid helpers.
var (
	librarySorts = []string{
		LibrarySortManual,
		LibrarySortNameAsc,
		LibrarySortNameDesc,
		LibrarySortCreatedAsc,
		LibrarySortCreatedDesc,
		LibrarySortSectionsAsc,
		LibrarySortSectionsDesc,
	}
	libraryActiveStates = []string{
		LibraryActiveDefault,
		LibraryInactiveOnly,
		LibraryAllStates,
	}
)

// ValidLibrarySort reports whether sort is an accepted library list order.
func ValidLibrarySort(sort string) bool {
	return slices.Contains(librarySorts, sort)
}

// ValidLibraryActiveState reports whether active is an accepted listing
// active-state filter value.
func ValidLibraryActiveState(active string) bool {
	return slices.Contains(libraryActiveStates, active)
}

// Library page bounds: the default per-page when a page is requested, and
// the per-page cap. Both are shared with the REST layer; maxLibraryPageNumber
// is the internal page cap that keeps the derived OFFSET within integer
// range even for hand-crafted page values.
const (
	DefaultLibraryPerPage = 20
	MaxLibraryPerPage     = 100
	maxLibraryPageNumber  = 1_000_000
)

// LibraryPageFilter carries the filtered, sorted, and optionally paged
// library-listing parameters of ListPage.
type LibraryPageFilter struct {
	NameQuery string // case-insensitive substring on name and description; empty disables it
	Tag       string // exact tag match; empty disables it
	Active    string // "active" (default), "inactive", or "all"
	Sort      string // manual (default), name, -name, created, -created, sections, -sections
	Page      int    // 1-based page number; values below 1 normalize to 1
	PerPage   int    // rows per page; 0 returns every match unpaginated
}

// LibraryPage is one page of a filtered listing: the returned libraries, the
// absolute count of matching rows (independent of paging), and the applied
// page numbers.
type LibraryPage struct {
	Libraries []Library
	Total     int
	Page      int
	PerPage   int
}

// normalizeLibraryPaging clamps the requested page window: page numbers start
// at 1, the per-page size is capped at MaxLibraryPerPage, and a non-positive
// size means an unpaginated listing (kept as 0 in the response).
func normalizeLibraryPaging(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if page > maxLibraryPageNumber {
		page = maxLibraryPageNumber
	}
	if perPage > MaxLibraryPerPage {
		perPage = MaxLibraryPerPage
	} else if perPage < 0 {
		perPage = 0
	}
	return page, perPage
}

// ListPage returns one page of filtered libraries together with the absolute
// matching-row total. A zero PerPage returns everything unpaginated (page 1,
// per-page 0). Only the returned page pays the active-section count query
// (design D7): the rows outside it keep no counts.
func (s *LibraryService) ListPage(ctx context.Context, filter LibraryPageFilter) (*LibraryPage, error) {
	sort := filter.Sort
	if sort == "" {
		sort = LibrarySortManual
	}
	if !ValidLibrarySort(sort) {
		return nil, NewValidationError("libraries", "", fmt.Sprintf("unsupported sort %q", sort))
	}
	active := filter.Active
	if active == "" {
		active = LibraryActiveDefault
	}
	if !ValidLibraryActiveState(active) {
		return nil, NewValidationError("libraries", "", fmt.Sprintf("unsupported active filter %q", active))
	}

	page, perPage := normalizeLibraryPaging(filter.Page, filter.PerPage)
	limit := perPage
	var offset int
	if perPage > 0 {
		offset = (page - 1) * perPage
	}

	records, total, err := s.db.ListLibrariesPage(ctx, storage.LibraryQuery{
		NameQuery: filter.NameQuery,
		Tag:       filter.Tag,
		Active:    active,
		Sort:      sort,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		return nil, serviceError(err, "library", "")
	}

	counts, err := s.db.ActiveSectionCounts(ctx)
	if err != nil {
		return nil, serviceError(err, "library", "")
	}

	libraries := make([]Library, len(records))
	for i, record := range records {
		libraries[i] = libraryFromStorage(record)
		libraries[i].SectionCount = counts[record.ID]
	}
	return &LibraryPage{Libraries: libraries, Total: total, Page: page, PerPage: perPage}, nil
}

// Update applies the non-nil input fields; untouched fields keep their value.
// Renaming does not regenerate the id — ids are stable references for links
// and imports.
func (s *LibraryService) Update(ctx context.Context, id string, input LibraryInput) (*Library, error) {
	if input.Name != nil && *input.Name == "" {
		return nil, NewValidationError("library", id, "name must not be empty")
	}
	if !libraryInputHasChanges(input) {
		return s.Get(ctx, id)
	}

	fields := storage.LibraryUpdate{
		Name:        input.Name,
		Version:     input.Version,
		Description: input.Description,
		Tags:        input.Tags,
	}
	if err := s.db.UpdateLibrary(ctx, id, fields); err != nil {
		return nil, serviceError(err, "library", id)
	}
	return s.Get(ctx, id)
}

func libraryInputHasChanges(input LibraryInput) bool {
	return input.Name != nil || input.Version != nil ||
		input.Description != nil || input.Tags != nil
}

// Reorder moves the library to the requested display position; the storage
// layer renumbers every list position into a consistent 0..n-1 sequence.
func (s *LibraryService) Reorder(ctx context.Context, id string, position int) (*Library, error) {
	if err := s.db.UpdateLibraryOrder(ctx, id, position); err != nil {
		return nil, serviceError(err, "library", id)
	}
	return s.Get(ctx, id)
}

// Enable unhides the library for searches and listings.
func (s *LibraryService) Enable(ctx context.Context, id string) (*Library, error) {
	return s.setActive(ctx, id, true)
}

// Disable hides the library for searches and listings.
func (s *LibraryService) Disable(ctx context.Context, id string) (*Library, error) {
	return s.setActive(ctx, id, false)
}

func (s *LibraryService) setActive(ctx context.Context, id string, active bool) (*Library, error) {
	if err := s.db.SetLibraryActive(ctx, id, active); err != nil {
		return nil, serviceError(err, "library", id)
	}
	return s.Get(ctx, id)
}

// Delete removes the library; its sections disappear through the storage
// cascade.
func (s *LibraryService) Delete(ctx context.Context, id string) error {
	if err := s.db.DeleteLibrary(ctx, id); err != nil {
		return serviceError(err, "library", id)
	}
	return nil
}

// serviceError lets typed domain errors raised inside service transactions
// pass through untouched while wrapping raw storage failures.
func serviceError(err error, resource, id string) error {
	if domainErr := AsError(err); domainErr != nil {
		return domainErr
	}
	return wrapStorageError(err, resource, id)
}
