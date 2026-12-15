package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// apiPageSeedTime is the base timestamp of the API listing dataset.
var apiPageSeedTime = time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)

// seedAPILibraries seeds the shared API dataset:
//
//	alpha   "Vue Framework" tags[tools web] active  order 0 +24h, 1 section
//	bravo   "Vue Toolkit"   tags[docs]     active  order 1 +12h, 3 sections
//	charlie "Charter"       tags[docs]     inactive order 2 +72h
//	delta   "Delta Doc"                     active  order 3 +48h
func seedAPILibraries(t *testing.T, db *storage.DB) {
	t.Helper()
	seedLibraryRow(t, db, storage.Library{ID: "alpha", Name: "Vue Framework", Description: "vue setup steps", Tags: []string{"tools", "web"}, IsActive: true, SortOrder: 0, CreatedAt: apiPageSeedTime.Add(24 * time.Hour), UpdatedAt: apiPageSeedTime.Add(24 * time.Hour)})
	seedLibraryRow(t, db, storage.Library{ID: "bravo", Name: "Vue Toolkit", Tags: []string{"docs"}, IsActive: true, SortOrder: 1, CreatedAt: apiPageSeedTime.Add(12 * time.Hour), UpdatedAt: apiPageSeedTime.Add(12 * time.Hour)})
	seedLibraryRow(t, db, storage.Library{ID: "charlie", Name: "Charter", Tags: []string{"docs"}, IsActive: false, SortOrder: 2, CreatedAt: apiPageSeedTime.Add(72 * time.Hour), UpdatedAt: apiPageSeedTime.Add(72 * time.Hour)})
	seedLibraryRow(t, db, storage.Library{ID: "delta", Name: "Delta Doc", IsActive: true, SortOrder: 3, CreatedAt: apiPageSeedTime.Add(48 * time.Hour), UpdatedAt: apiPageSeedTime.Add(48 * time.Hour)})

	seedTopSection(t, db, "alpha", "Guide", "intro", 0)
	seedTopSection(t, db, "bravo", "Install", "steps a", 0)
	seedTopSection(t, db, "bravo", "Setup", "steps b", 1)
	seedTopSection(t, db, "bravo", "Deploy", "steps c", 2)
}

// libraryIDList extracts the id values in the response order.
func libraryIDList(t *testing.T, body map[string]any, key string) []string {
	t.Helper()
	items := requireObjectArray(t, body, key)
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, jsonString(t, item, "id"))
	}
	return ids
}

// TestListLibrariesWithoutPagingKeepsLegacyResponse pins the backward
// compatibility of GET /api/libraries: no paging parameters return every
// active library in manual order, with the legacy libraryResponse shape plus
// the additive page = 1, per_page = 0, and total fields.
func TestListLibrariesWithoutPagingKeepsLegacyResponse(t *testing.T) {
	db, mux := newTestAPI(t)
	seedAPILibraries(t, db)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "libraries", "total", "page", "per_page")
	items := requireObjectArray(t, body, "libraries")
	requireItemKeys(t, items,
		"id", "name", "version", "description", "tags", "is_active",
		"sort_order", "section_count", "created_at", "updated_at")

	if ids := libraryIDList(t, body, "libraries"); len(ids) != 3 || ids[0] != "alpha" {
		t.Fatalf("ids = %v, want the three active libraries in manual order", ids)
	}
	if got := jsonNumber(t, body, "total"); got != 3 {
		t.Errorf("total = %v, want 3", got)
	}
	if got := jsonNumber(t, body, "page"); got != 1 {
		t.Errorf("page = %v, want 1", got)
	}
	if got := jsonNumber(t, body, "per_page"); got != 0 {
		t.Errorf("per_page = %v, want 0", got)
	}
}

func TestListLibrariesAllLegacyAlias(t *testing.T) {
	db, mux := newTestAPI(t)
	seedAPILibraries(t, db)

	legacy := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	requireStatus(t, legacy, http.StatusOK)
	current := doJSON(t, mux, http.MethodGet, "/api/libraries?active=all", nil)
	requireStatus(t, current, http.StatusOK)

	legacyIDs := libraryIDList(t, decodeObject(t, legacy), "libraries")
	currentIDs := libraryIDList(t, decodeObject(t, current), "libraries")
	if len(legacyIDs) != 4 || len(currentIDs) != 4 {
		t.Fatalf("all=true ids %v, active=all ids %v, want 4 rows both ways", legacyIDs, currentIDs)
	}
	for i := range legacyIDs {
		if legacyIDs[i] != currentIDs[i] {
			t.Fatalf("alias result drift: %v vs %v", legacyIDs, currentIDs)
		}
	}
}

func TestListLibrariesFilterSortPaginate(t *testing.T) {
	db, mux := newTestAPI(t)
	seedAPILibraries(t, db)

	tests := []struct {
		name        string
		query       string
		wantIDs     []string
		wantTotal   float64
		wantPage    float64
		wantPerPage float64
	}{
		{"q matches the name case-insensitively", "q=vue", []string{"alpha", "bravo"}, 2, 1, 0},
		{"q matches the description too", "q=steps", []string{"alpha"}, 1, 1, 0},
		{"q with active=all", "q=charter&active=all", []string{"charlie"}, 1, 1, 0},
		{"exact tag under the default active filter", "tag=docs", []string{"bravo"}, 1, 1, 0},
		{"exact tag over inactive rows", "tag=docs&active=all", []string{"bravo", "charlie"}, 2, 1, 0},
		{"unknown tag matches nothing", "tag=missing", []string{}, 0, 1, 0},
		{"active=inactive lists hidden rows", "active=inactive", []string{"charlie"}, 1, 1, 0},
		{"name sort", "sort=name", []string{"delta", "alpha", "bravo"}, 3, 1, 0},
		{"descending name sort", "sort=-name", []string{"bravo", "alpha", "delta"}, 3, 1, 0},
		{"created sort", "sort=created", []string{"bravo", "alpha", "delta"}, 3, 1, 0},
		{"descending created sort", "sort=-created", []string{"delta", "alpha", "bravo"}, 3, 1, 0},
		{"section count sort", "sort=sections", []string{"delta", "alpha", "bravo"}, 3, 1, 0},
		{"descending section count sort", "sort=-sections", []string{"bravo", "alpha", "delta"}, 3, 1, 0},
		{"sort with active=all", "sort=sections&active=all", []string{"charlie", "delta", "alpha", "bravo"}, 4, 1, 0},
		{"second page of size one", "active=all&page=2&per_page=1", []string{"bravo"}, 4, 2, 1},
		{"page beyond the data", "page=9&per_page=2", []string{}, 3, 9, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodGet, "/api/libraries?"+tt.query, nil)
			requireStatus(t, rec, http.StatusOK)

			body := decodeObject(t, rec)
			requireKeys(t, body, "libraries", "total", "page", "per_page")
			ids := libraryIDList(t, body, "libraries")
			if len(ids) != len(tt.wantIDs) {
				t.Fatalf("ids = %v, want %v (body: %v)", ids, tt.wantIDs, body)
			}
			for i := range ids {
				if ids[i] != tt.wantIDs[i] {
					t.Fatalf("ids = %v, want %v", ids, tt.wantIDs)
				}
			}
			if got := jsonNumber(t, body, "total"); got != tt.wantTotal {
				t.Errorf("total = %v, want %v", got, tt.wantTotal)
			}
			if got := jsonNumber(t, body, "page"); got != tt.wantPage {
				t.Errorf("page = %v, want %v", got, tt.wantPage)
			}
			if got := jsonNumber(t, body, "per_page"); got != tt.wantPerPage {
				t.Errorf("per_page = %v, want %v", got, tt.wantPerPage)
			}
		})
	}
}

func TestListLibrariesRejectsInvalidParameters(t *testing.T) {
	db, mux := newTestAPI(t)
	seedAPILibraries(t, db)

	tooLongQuery := make([]byte, 0, 300)
	for i := 0; i < 201; i++ {
		tooLongQuery = append(tooLongQuery, 'a')
	}

	tests := []struct {
		name  string
		query string
	}{
		{"unknown sort", "sort=popularity"},
		{"empty sort", "sort="},
		{"unknown active", "active=maybe"},
		{"empty active", "active="},
		{"non-integer page", "page=abc"},
		{"non-integer per_page", "per_page=many"},
		{"page overflow", "page=99999999999999999999"},
		{"overlong q", "q=" + string(tooLongQuery)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodGet, "/api/libraries?"+tt.query, nil)
			requireStatus(t, rec, http.StatusBadRequest)
			requireJSONBody(t, rec)
			if errorMessage(t, rec) == "" {
				t.Error("expected a non-empty validation error message")
			}
		})
	}
}

func TestListLibrariesPerPageDefaultsAndClamps(t *testing.T) {
	db, mux := newTestAPI(t)
	for i := 0; i < 25; i++ {
		seedLibraryRow(t, db, storage.Library{ID: formatInt64(int64(i)), Name: "Seq", IsActive: true, SortOrder: i})
	}

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries?page=1&per_page=0", nil)
	requireStatus(t, rec, http.StatusOK)
	body := decodeObject(t, rec)
	if rows := len(requireObjectArray(t, body, "libraries")); rows != 20 {
		t.Fatalf("rows = %d, want the 20 default", rows)
	}
	if got := jsonNumber(t, body, "per_page"); got != 20 {
		t.Errorf("per_page = %v, want the 20 default", got)
	}

	page2 := doJSON(t, mux, http.MethodGet, "/api/libraries?page=2&per_page=0", nil)
	requireStatus(t, page2, http.StatusOK)
	if rows := len(requireObjectArray(t, decodeObject(t, page2), "libraries")); rows != 5 {
		t.Fatalf("second page rows = %d, want the remaining 5", rows)
	}

	oversized := doJSON(t, mux, http.MethodGet, "/api/libraries?page=1&per_page=500", nil)
	requireStatus(t, oversized, http.StatusOK)
	oversizedBody := decodeObject(t, oversized)
	if rows := len(requireObjectArray(t, oversizedBody, "libraries")); rows != 25 {
		t.Fatalf("rows = %d, want the 25 libraries", rows)
	}
	if got := jsonNumber(t, oversizedBody, "per_page"); got != 100 {
		t.Errorf("per_page = %v, want the 100 clamp", got)
	}
}

func TestListLibrariesPerPageClampedToMaximum(t *testing.T) {
	db, mux := newTestAPI(t)
	for i := 0; i < 105; i++ {
		seedLibraryRow(t, db, storage.Library{ID: formatInt64(int64(i)), Name: "Seq", IsActive: true, SortOrder: i})
	}

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries?page=1&per_page=500", nil)
	requireStatus(t, rec, http.StatusOK)
	body := decodeObject(t, rec)
	if rows := len(requireObjectArray(t, body, "libraries")); rows != 100 {
		t.Fatalf("rows = %d, want the 100-row clamp", rows)
	}
	if got := jsonNumber(t, body, "per_page"); got != 100 {
		t.Errorf("per_page = %v, want the 100 clamp", got)
	}
	if got := jsonNumber(t, body, "total"); got != 105 {
		t.Errorf("total = %v, want 105", got)
	}
}
