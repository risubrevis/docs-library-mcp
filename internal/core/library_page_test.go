package core

import (
	"slices"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// listPageFixture is one storage-seeded library for the ListPage tests; the
// core layer is fed through the storage seeder so timestamps and sort orders
// stay fully controlled.
type listPageFixture struct {
	id, name       string
	createdAt      time.Time
	active         bool
	sortOrder      int
	activeSections int
}

// seedListPageData seeds the shared dataset. Expected orders:
//
//	manual:  alpha, bravo, charlie, delta, echo (sort_order)
//	name:    echo, bravo, alpha, charlie, delta (LOWER(name), echo first)
//	created: charlie(3d), delta(2d), alpha(1d), bravo(12h)
//	sections: alpha/echo (1 each) < bravo (3); delta has none
func seedListPageData(t *testing.T, service *LibraryService, db *storage.DB) []listPageFixture {
	t.Helper()
	base := time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)
	fixtures := []listPageFixture{
		{id: "alpha", name: "Vue Framework", createdAt: base.Add(24 * time.Hour), active: true, sortOrder: 0, activeSections: 1},
		{id: "bravo", name: "Vue Toolkit", createdAt: base.Add(12 * time.Hour), active: true, sortOrder: 1, activeSections: 3},
		{id: "charlie", name: "Charter", createdAt: base.Add(72 * time.Hour), active: false, sortOrder: 2, activeSections: 0},
		{id: "delta", name: "Delta Doc", createdAt: base.Add(48 * time.Hour), active: true, sortOrder: 3, activeSections: 2},
		{id: "echo", name: "Alpha Kit", createdAt: base.Add(36 * time.Hour), active: true, sortOrder: 4, activeSections: 1},
	}
	for _, fixture := range fixtures {
		testutil.SeedLibrary(t, db, storage.Library{
			ID:        fixture.id,
			Name:      fixture.name,
			Version:   "1.0.0",
			IsActive:  fixture.active,
			SortOrder: fixture.sortOrder,
			CreatedAt: fixture.createdAt,
			UpdatedAt: fixture.createdAt,
		})
		for i := 0; i < fixture.activeSections; i++ {
			seedSectionRow(t, db, fixture.id, fixture.id+" "+string(rune('a'+i)), true)
		}
	}
	return fixtures
}

func TestListPageOrdersAndCounts(t *testing.T) {
	service, db := newLibraryService(t)
	seedListPageData(t, service, db)

	tests := []struct {
		name      string
		active    string
		sort      string
		want      []string
		wantTotal int
	}{
		{"manual order over all rows", LibraryAllStates, LibrarySortManual,
			[]string{"alpha", "bravo", "charlie", "delta", "echo"}, 5},
		{"name order", LibraryAllStates, LibrarySortNameAsc,
			[]string{"echo", "charlie", "delta", "alpha", "bravo"}, 5},
		{"created order", LibraryAllStates, LibrarySortCreatedAsc,
			[]string{"bravo", "alpha", "echo", "delta", "charlie"}, 5},
		{"section count order", LibraryAllStates, LibrarySortSectionsAsc,
			[]string{"charlie", "echo", "alpha", "delta", "bravo"}, 5},
		{"descending section count order", LibraryAllStates, LibrarySortSectionsDesc,
			[]string{"bravo", "delta", "echo", "alpha", "charlie"}, 5},
		{"default hides inactive rows", LibraryActiveDefault, LibrarySortManual,
			[]string{"alpha", "bravo", "delta", "echo"}, 4},
		{"descending name order", LibraryInactiveOnly, LibrarySortNameDesc,
			[]string{"charlie"}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := service.ListPage(serviceCtx, LibraryPageFilter{Active: tt.active, Sort: tt.sort})
			if err != nil {
				t.Fatalf("list page: %v", err)
			}
			ids := make([]string, 0, len(page.Libraries))
			for _, library := range page.Libraries {
				ids = append(ids, library.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Fatalf("order = %v, want %v", ids, tt.want)
			}
			if page.Total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", page.Total, tt.wantTotal)
			}
		})
	}
}

func TestListPageFiltersAndPaginates(t *testing.T) {
	service, db := newLibraryService(t)
	fixtures := seedListPageData(t, service, db)

	tests := []struct {
		name        string
		filter      LibraryPageFilter
		wantIDs     []string
		wantTotal   int
		wantPage    int
		wantPerPage int
	}{
		{
			name:        "first page slices the manual order",
			filter:      LibraryPageFilter{Active: LibraryAllStates, Page: 1, PerPage: 2},
			wantIDs:     []string{"alpha", "bravo"},
			wantTotal:   5,
			wantPage:    1,
			wantPerPage: 2,
		},
		{
			name:        "third page carries the last row",
			filter:      LibraryPageFilter{Active: LibraryAllStates, Sort: LibrarySortManual, Page: 3, PerPage: 2},
			wantIDs:     []string{"echo"},
			wantTotal:   5,
			wantPage:    3,
			wantPerPage: 2,
		},
		{
			name:        "page beyond the data is empty with the full total",
			filter:      LibraryPageFilter{Active: LibraryAllStates, Sort: LibrarySortManual, Page: 50, PerPage: 2},
			wantIDs:     []string{},
			wantTotal:   5,
			wantPage:    50,
			wantPerPage: 2,
		},
		{
			name:        "tag filter is exact",
			filter:      LibraryPageFilter{Active: LibraryAllStates, Tag: "docs"},
			wantIDs:     []string{"alpha", "bravo", "delta"},
			wantTotal:   3,
			wantPage:    1,
			wantPerPage: 0,
		},
		{
			name:        "unpaginated request returns every row",
			filter:      LibraryPageFilter{Active: LibraryAllStates, Sort: LibrarySortNameAsc},
			wantIDs:     []string{"echo", "charlie", "delta", "alpha", "bravo"},
			wantTotal:   5,
			wantPage:    1,
			wantPerPage: 0,
		},
	}

	// Give the first three fixtures the shared "docs" tag; the tag filter
	// subtests above assume it.
	for _, fixture := range fixtures[:2] {
		if _, err := service.Update(serviceCtx, fixture.id, LibraryInput{Tags: &[]string{"docs", "shared"}}); err != nil {
			t.Fatalf("tag library: %v", err)
		}
	}
	if _, err := service.Update(serviceCtx, "delta", LibraryInput{Tags: &[]string{"docs"}}); err != nil {
		t.Fatalf("tag library: %v", err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := service.ListPage(serviceCtx, tt.filter)
			if err != nil {
				t.Fatalf("list page: %v", err)
			}
			ids := make([]string, 0, len(page.Libraries))
			for _, library := range page.Libraries {
				ids = append(ids, library.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Fatalf("ids = %v, want %v", ids, tt.wantIDs)
			}
			if page.Total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", page.Total, tt.wantTotal)
			}
			if page.Page != tt.wantPage || page.PerPage != tt.wantPerPage {
				t.Fatalf("page/per_page = %d/%d, want %d/%d", page.Page, page.PerPage, tt.wantPage, tt.wantPerPage)
			}
		})
	}
}

func TestListPageCarriesSectionCountsForPageRows(t *testing.T) {
	service, db := newLibraryService(t)
	fixtures := seedListPageData(t, service, db)

	page, err := service.ListPage(serviceCtx, LibraryPageFilter{
		Active:  LibraryAllStates,
		Sort:    LibrarySortManual,
		Page:    1,
		PerPage: 1,
	})
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if len(page.Libraries) != 1 || page.Libraries[0].ID != "alpha" {
		t.Fatalf("page rows = %v, want only alpha", page.Libraries)
	}
	if want := fixtures[0].activeSections; page.Libraries[0].SectionCount != want {
		t.Fatalf("section_count = %d, want %d", page.Libraries[0].SectionCount, want)
	}

	page2, err := service.ListPage(serviceCtx, LibraryPageFilter{
		Active:  LibraryAllStates,
		Sort:    LibrarySortManual,
		Page:    2,
		PerPage: 1,
	})
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if page2.Page != 2 || len(page2.Libraries) != 1 {
		t.Fatalf("second page = %+v, want one row", page2)
	}
}

func TestListPageNormalizesPagingBounds(t *testing.T) {
	service, db := newLibraryService(t)
	seedListPageData(t, service, db)

	tests := []struct {
		name        string
		page        int
		perPage     int
		wantPage    int
		wantPerPage int
		wantRows    int
	}{
		{"page below 1 normalizes to 1", 0, 2, 1, 2, 2},
		{"negative page normalizes to 1", -4, 2, 1, 2, 2},
		{"page beyond the cap clamps", 5_000_000, 2, 1_000_000, 2, 0},
		{"oversized per-page clamps to 100", 1, MaxLibraryPerPage + 1, 1, MaxLibraryPerPage, 5},
		{"negative per-page means unpaginated", 1, -3, 1, 0, 5},
		{"zero per-page stays unpaginated", 0, 0, 1, 0, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := service.ListPage(serviceCtx, LibraryPageFilter{
				Active:  LibraryAllStates,
				Page:    tt.page,
				PerPage: tt.perPage,
			})
			if err != nil {
				t.Fatalf("list page: %v", err)
			}
			if page.Page != tt.wantPage || page.PerPage != tt.wantPerPage {
				t.Fatalf("page/per_page = %d/%d, want %d/%d", page.Page, page.PerPage, tt.wantPage, tt.wantPerPage)
			}
			if len(page.Libraries) != tt.wantRows {
				t.Fatalf("rows = %d, want %d", len(page.Libraries), tt.wantRows)
			}
			if page.Total != 5 {
				t.Fatalf("total = %d, want 5", page.Total)
			}
		})
	}
}

// TestListPageNonPositivePerPageReturnsAllRows pins the non-positive per-page
// contract of ListPage: every matching row is returned unpaginated with
// per-page 0 and the absolute total, including when a negative size reaches
// the core directly (the REST layer defaults such values beforehand).
func TestListPageNonPositivePerPageReturnsAllRows(t *testing.T) {
	service, db := newLibraryService(t)
	seedListPageData(t, service, db)

	for _, perPage := range []int{-1, 0} {
		page, err := service.ListPage(serviceCtx, LibraryPageFilter{
			Active:  LibraryAllStates,
			Sort:    LibrarySortManual,
			PerPage: perPage,
		})
		if err != nil {
			t.Fatalf("list page with per_page %d: %v", perPage, err)
		}
		if page.Page != 1 || page.PerPage != 0 {
			t.Fatalf("page/per_page = %d/%d, want 1/0 (unpaginated)", page.Page, page.PerPage)
		}
		if page.Total != 5 {
			t.Fatalf("total = %d, want 5", page.Total)
		}
		if len(page.Libraries) != page.Total {
			t.Fatalf("rows = %d, want all %d matches", len(page.Libraries), page.Total)
		}
	}
}

func TestListPageRejectsInvalidSortAndActive(t *testing.T) {
	service, _ := newLibraryService(t)

	if _, err := service.ListPage(serviceCtx, LibraryPageFilter{Sort: "bogus"}); !IsValidation(err) {
		t.Fatalf("bogus sort: want validation error, got %v", err)
	}
	if _, err := service.ListPage(serviceCtx, LibraryPageFilter{Active: "bogus"}); !IsValidation(err) {
		t.Fatalf("bogus active: want validation error, got %v", err)
	}
	if !ValidLibrarySort(LibrarySortSectionsDesc) || ValidLibrarySort("+name") {
		t.Fatal("library sort whitelist is inconsistent")
	}
	if !ValidLibraryActiveState(LibraryAllStates) || ValidLibraryActiveState("everything") {
		t.Fatal("library active whitelist is inconsistent")
	}
}
