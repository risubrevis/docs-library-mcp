package storage_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// pageSeedTime is the base timestamp of the listing dataset; per-library
// offsets spread created_at so the created sorts are observable.
var pageSeedTime = time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)

// pageFixture describes one library of the shared listing dataset. Section
// counts are seeded as active top-level sections.
type pageFixture struct {
	id, name, description string
	tags                  []string
	active                bool
	sortOrder             int
	createdAtOffset       time.Duration
	activeSections        int
}

// pageFixtures is the dataset behind most ListLibrariesPage subtests. Names
// deliberately sort differently from sort_order, and two libraries share a
// created_at so the LOWER(name) tie-break is observable.
func pageFixtures() []pageFixture {
	return []pageFixture{
		{id: "alpha", name: "Beta Framework", description: "alpha description", tags: []string{"tools", "web"}, active: true, sortOrder: 0, createdAtOffset: 24 * time.Hour, activeSections: 1},
		{id: "bravo", name: "Alpha Toolkit", description: "bravo beta", tags: []string{"tools"}, active: true, sortOrder: 1, activeSections: 3},
		{id: "charlie", name: "Charlie Lib", description: "the beta release notes", tags: []string{"release", "beta"}, active: false, sortOrder: 2, createdAtOffset: 32 * 24 * time.Hour, activeSections: 2},
		{id: "delta", name: "Delta Engine", description: "", tags: nil, active: true, sortOrder: 3, createdAtOffset: 14 * 24 * time.Hour, activeSections: 0},
		{id: "echo", name: "AA Echo", description: "echo description", tags: []string{"web"}, active: true, sortOrder: 4, createdAtOffset: 24 * time.Hour, activeSections: 1},
	}
}

// seedPageFixture libraries (and their active sections) returns the dataset's
// library count for convenience.
func seedPageFixtures(t *testing.T, db *storage.DB, fixtures []pageFixture) {
	t.Helper()
	for _, fixture := range fixtures {
		lib := storage.Library{
			ID:          fixture.id,
			Name:        fixture.name,
			Version:     "1.0.0",
			Description: fixture.description,
			Tags:        fixture.tags,
			IsActive:    fixture.active,
			SortOrder:   fixture.sortOrder,
			CreatedAt:   pageSeedTime.Add(fixture.createdAtOffset),
			UpdatedAt:   pageSeedTime.Add(fixture.createdAtOffset),
		}
		testutil.SeedLibrary(t, db, lib)
		for i := 0; i < fixture.activeSections; i++ {
			title := fmt.Sprintf("%s section %d", fixture.id, i)
			testutil.SeedSection(t, db, testSection(fixture.id, title, nil, i))
		}
	}
}

// sectionCount and fixtureIDs are intentionally absent: the expected orders
// below are derived by hand from the pageFixtures table and asserted directly.

// TestJSONEachSupportedByEmbeddedDriver pins the JSON1 availability the exact
// tag filter relies on: modernc.org/sqlite ships JSON1 enabled, and this test
// fails loudly if the bundled build ever loses it.
func TestJSONEachSupportedByEmbeddedDriver(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	lib := testLibrary("vue-3")
	lib.Tags = []string{"frontend", "release"}
	testutil.SeedLibrary(t, db, lib)

	var matched int
	err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM libraries WHERE EXISTS (
			SELECT 1 FROM json_each(libraries.tags) WHERE json_each.value = ?)`,
		"release",
	).Scan(&matched)
	if err != nil {
		t.Fatalf("json_each is not supported by the embedded driver: %v", err)
	}
	if matched != 1 {
		t.Fatalf("json_each tag match count = %d, want 1", matched)
	}
}

func TestListLibrariesPageSortOrders(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	seedPageFixtures(t, db, pageFixtures())

	tests := []struct {
		sort, active string
		want         []string
	}{
		{storage.LibrarySortManual, storage.LibraryAllStates, []string{"alpha", "bravo", "charlie", "delta", "echo"}},
		{storage.LibrarySortNameAsc, storage.LibraryAllStates, []string{"echo", "bravo", "alpha", "charlie", "delta"}},
		{storage.LibrarySortNameDesc, storage.LibraryAllStates, []string{"delta", "charlie", "alpha", "bravo", "echo"}},
		{storage.LibrarySortCreatedAsc, storage.LibraryAllStates, []string{"bravo", "echo", "alpha", "delta", "charlie"}},
		{storage.LibrarySortCreatedDesc, storage.LibraryAllStates, []string{"charlie", "delta", "echo", "alpha", "bravo"}},
		{storage.LibrarySortSectionsAsc, storage.LibraryAllStates, []string{"delta", "echo", "alpha", "charlie", "bravo"}},
		{storage.LibrarySortSectionsDesc, storage.LibraryAllStates, []string{"bravo", "charlie", "echo", "alpha", "delta"}},
		// The default active filter hides charlie everywhere.
		{storage.LibrarySortManual, storage.LibraryActiveOnly, []string{"alpha", "bravo", "delta", "echo"}},
		{storage.LibrarySortSectionsDesc, storage.LibraryActiveOnly, []string{"bravo", "echo", "alpha", "delta"}},
		{storage.LibrarySortSectionsAsc, storage.LibraryInactiveOnly, []string{"charlie"}},
		{storage.LibrarySortManual, "", []string{"alpha", "bravo", "delta", "echo"}},
	}

	for _, tt := range tests {
		t.Run(tt.sort+"/"+tt.active, func(t *testing.T) {
			libraries, total, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{
				Active: tt.active,
				Sort:   tt.sort,
			})
			if err != nil {
				t.Fatalf("list libraries page: %v", err)
			}
			if got := libraryIDs(libraries); !slices.Equal(got, tt.want) {
				t.Fatalf("order = %v, want %v", got, tt.want)
			}
			wantTotal := len(tt.want)
			if tt.active == storage.LibraryAllStates {
				wantTotal = len(pageFixtures())
			}
			if total != wantTotal {
				t.Fatalf("total = %d, want %d", total, wantTotal)
			}
		})
	}
}

func TestListLibrariesPageFilters(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	seedPageFixtures(t, db, pageFixtures())

	tests := []struct {
		name      string
		query     storage.LibraryQuery
		wantIDs   []string
		wantTotal int
	}{
		{
			name:      "name substring is case-insensitive",
			query:     storage.LibraryQuery{NameQuery: "TOOLKIT", Active: storage.LibraryAllStates},
			wantIDs:   []string{"bravo"},
			wantTotal: 1,
		},
		{
			name:      "description substring matches too",
			query:     storage.LibraryQuery{NameQuery: "release notes", Active: storage.LibraryAllStates},
			wantIDs:   []string{"charlie"},
			wantTotal: 1,
		},
		{
			name:      "query matches either field",
			query:     storage.LibraryQuery{NameQuery: "beta", Active: storage.LibraryAllStates},
			wantIDs:   []string{"alpha", "bravo", "charlie"},
			wantTotal: 3,
		},
		{
			name:      "no query matches everything",
			query:     storage.LibraryQuery{Active: storage.LibraryAllStates},
			wantIDs:   []string{"alpha", "bravo", "charlie", "delta", "echo"},
			wantTotal: 5,
		},
		{
			name:      "exact tag match over multi-tag rows",
			query:     storage.LibraryQuery{Tag: "web", Active: storage.LibraryAllStates},
			wantIDs:   []string{"alpha", "echo"},
			wantTotal: 2,
		},
		{
			name:      "tag match is not a substring match",
			query:     storage.LibraryQuery{Tag: "ool", Active: storage.LibraryAllStates},
			wantIDs:   []string{},
			wantTotal: 0,
		},
		{
			name:      "unknown tag matches nothing",
			query:     storage.LibraryQuery{Tag: "missing", Active: storage.LibraryAllStates},
			wantIDs:   []string{},
			wantTotal: 0,
		},
		{
			name:      "tag combines with the active filter",
			query:     storage.LibraryQuery{Tag: "beta", Active: storage.LibraryAllStates},
			wantIDs:   []string{"charlie"},
			wantTotal: 1,
		},
		{
			name:      "tag with default active filter hides the inactive match",
			query:     storage.LibraryQuery{Tag: "beta"},
			wantIDs:   []string{},
			wantTotal: 0,
		},
		{
			name:      "query and tag combine",
			query:     storage.LibraryQuery{NameQuery: "beta", Tag: "release", Active: storage.LibraryAllStates},
			wantIDs:   []string{"charlie"},
			wantTotal: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			libraries, total, err := db.ListLibrariesPage(ctx, tt.query)
			if err != nil {
				t.Fatalf("list libraries page: %v", err)
			}
			if got := libraryIDs(libraries); !slices.Equal(got, tt.wantIDs) {
				t.Fatalf("ids = %v, want %v", got, tt.wantIDs)
			}
			if total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", total, tt.wantTotal)
			}
		})
	}
}

// TestListLibrariesPageNameQueryEscapesLikeWildcards pins the LIKE escaping of
// the free-text filter: a query containing %, _, or \ must match libraries
// literally, never act as a wildcard, and never turn into a match-all pattern.
func TestListLibrariesPageNameQueryEscapesLikeWildcards(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	wildcards := testLibrary("wildcards")
	wildcards.Name = `100%_go\dir`
	wildcards.Description = "straight path notes"
	testutil.SeedLibrary(t, db, wildcards)
	plain := testLibrary("plain")
	plain.Name = "Plain Go Guide"
	plain.Description = "ordinary documentation"
	testutil.SeedLibrary(t, db, plain)

	tests := []struct {
		name      string
		query     string
		wantIDs   []string
		wantTotal int
	}{
		{
			name:      "wildcard characters match the library literally",
			query:     `100%_go\dir`,
			wantIDs:   []string{"wildcards"},
			wantTotal: 1,
		},
		{
			name:      "a bare percent is a literal, not a match-all wildcard",
			query:     "%",
			wantIDs:   []string{"wildcards"},
			wantTotal: 1,
		},
		{
			name:      "double percent is a literal run that matches nothing",
			query:     "%%",
			wantIDs:   []string{},
			wantTotal: 0,
		},
		{
			name:      "a bare underscore is a literal, not a one-char wildcard",
			query:     "_",
			wantIDs:   []string{"wildcards"},
			wantTotal: 1,
		},
		{
			name:      "a bare backslash is a literal",
			query:     `\`,
			wantIDs:   []string{"wildcards"},
			wantTotal: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			libraries, total, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{
				NameQuery: tt.query,
				Active:    storage.LibraryAllStates,
			})
			if err != nil {
				t.Fatalf("list libraries page: %v", err)
			}
			if got := libraryIDs(libraries); !slices.Equal(got, tt.wantIDs) {
				t.Fatalf("ids = %v, want %v", got, tt.wantIDs)
			}
			if total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", total, tt.wantTotal)
			}
		})
	}
}

func TestListLibrariesPagePagination(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	seedPageFixtures(t, db, pageFixtures())

	// Active-only manual order is alpha, bravo, delta, echo.
	tests := []struct {
		name      string
		limit     int
		offset    int
		wantIDs   []string
		wantTotal int
	}{
		{"first page", 2, 0, []string{"alpha", "bravo"}, 4},
		{"second page", 2, 2, []string{"delta", "echo"}, 4},
		{"last partial page", 3, 3, []string{"echo"}, 4},
		{"page far beyond the data", 2, 100, []string{}, 4},
		{"unpaginated returns everything", 0, 0, []string{"alpha", "bravo", "delta", "echo"}, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			libraries, total, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{
				Sort:   storage.LibrarySortManual,
				Limit:  tt.limit,
				Offset: tt.offset,
			})
			if err != nil {
				t.Fatalf("list libraries page: %v", err)
			}
			if got := libraryIDs(libraries); !slices.Equal(got, tt.wantIDs) {
				t.Fatalf("ids = %v, want %v", got, tt.wantIDs)
			}
			if total != tt.wantTotal {
				t.Fatalf("total = %d, want %d", total, tt.wantTotal)
			}
		})
	}
}

// TestListLibrariesPageUnpaginatedMatchesLegacy pins the backward-compatible
// behavior: the unpaginated listing equals the legacy ListLibraries results
// for both activation states.
func TestListLibrariesPageUnpaginatedMatchesLegacy(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	seedPageFixtures(t, db, pageFixtures())

	for _, includeInactive := range []bool{false, true} {
		legacy, err := db.ListLibraries(ctx, includeInactive)
		if err != nil {
			t.Fatalf("legacy list: %v", err)
		}
		query := storage.LibraryQuery{Sort: storage.LibrarySortManual}
		if includeInactive {
			query.Active = storage.LibraryAllStates
		}
		paged, total, err := db.ListLibrariesPage(ctx, query)
		if err != nil {
			t.Fatalf("page list: %v", err)
		}
		if total != len(legacy) {
			t.Fatalf("total = %d, want %d", total, len(legacy))
		}
		if !slices.Equal(libraryIDs(paged), libraryIDs(legacy)) {
			t.Fatalf("unpaginated order %v, legacy order %v", libraryIDs(paged), libraryIDs(legacy))
		}
	}
}

// TestListLibrariesPageSizeClampsToBounds verifies the storage-level page
// clamp: a limit above the cap returns exactly the cap, keeping the total
// untouched.
func TestListLibrariesPageClamps(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	for i := 0; i < 105; i++ {
		lib := testLibrary(fmt.Sprintf("lib-%04d", i))
		lib.Description = ""
		lib.Tags = nil
		testutil.SeedLibrary(t, db, lib)
	}

	libraries, total, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{
		Sort:  storage.LibrarySortManual,
		Limit: 200,
	})
	if err != nil {
		t.Fatalf("list libraries page: %v", err)
	}
	if len(libraries) != 100 {
		t.Fatalf("row count = %d, want the 100-row clamp", len(libraries))
	}
	if total != 105 {
		t.Fatalf("total = %d, want 105", total)
	}
}

// TestListLibrariesPageRejectsUnknownWhitelistValues guards the SQL whitelist:
// unknown sort and active values are rejected before any statement runs.
func TestListLibrariesPageRejectsUnknownWhitelistValues(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	seedPageFixtures(t, db, pageFixtures())

	if _, _, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{Sort: "bogus; DROP TABLE libraries"}); err == nil {
		t.Fatal("unknown sort must be rejected")
	}
	if _, _, err := db.ListLibrariesPage(ctx, storage.LibraryQuery{Active: "maybe"}); err == nil {
		t.Fatal("unknown active filter must be rejected")
	}
}
