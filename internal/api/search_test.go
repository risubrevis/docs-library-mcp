package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// seedSearchData creates one library whose three sections share the token
// "vue" (so a broad query matches all) plus per-section discriminators.
func seedSearchData(t *testing.T, db *storage.DB) {
	t.Helper()
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedTopSection(t, db, "vue-3", "Guide", "the guide covers state props and events for vue", 0)
	seedTopSection(t, db, "vue-3", "Reactivity", "reactivity tracks state changes automatically in vue", 1)
	seedTopSection(t, db, "vue-3", "Directives", "directives render templates declaratively with vue", 2)
}

func search(t *testing.T, mux *http.ServeMux, payload map[string]any) (searchResponse, int) {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/search", payload)
	requireJSONBody(t, rec)
	var body searchResponse
	decodeBody(t, rec, &body)
	return body, rec.Code
}

func TestSearchReturnsScoredResults(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	body, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "reactivity"})
	requireStatusFromCode(t, status, http.StatusOK)

	if len(body.Results) != 1 {
		t.Fatalf("results = %d, want the one reactivity section", len(body.Results))
	}
	result := body.Results[0]
	if result.Title != "Reactivity" || result.LibraryName != "Vue.js" || result.LibraryID != "vue-3" {
		t.Errorf("result mismatch: %+v", result)
	}
	if result.Score >= 0 {
		t.Errorf("BM25 score should be negative for a match, got %v", result.Score)
	}
	if body.TotalFound != len(body.Results) || body.Truncated {
		t.Errorf("unpacked search should report every hit: total=%d truncated=%v", body.TotalFound, body.Truncated)
	}
	if !containsAll(body.Markdown, "## Reactivity", "section_id:") {
		t.Errorf("markdown response missing expected blocks: %q", body.Markdown)
	}
}

func TestSearchHonorsMaxChars(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	const maxChars = 100
	body, status := search(t, mux, map[string]any{
		"library_id": "vue-3",
		"query":      "vue",
		"max_chars":  maxChars,
	})
	requireStatusFromCode(t, status, http.StatusOK)

	if len(body.Results) == 0 {
		t.Fatal("expected packed results")
	}
	for _, result := range body.Results {
		if len(result.Content) > maxChars {
			t.Errorf("result %q content is %d chars, budget is %d", result.Title, len(result.Content), maxChars)
		}
	}
	if !body.Truncated {
		t.Errorf("a %d-char budget cannot fit three sections; response should be marked truncated", maxChars)
	}
	if body.TotalFound != 3 {
		t.Errorf("total_found = %d, want every row before packing (3)", body.TotalFound)
	}
}

func TestSearchHonorsLimit(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	body, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2})
	requireStatusFromCode(t, status, http.StatusOK)

	if len(body.Results) != 2 {
		t.Errorf("results = %d, want exactly the limit (2)", len(body.Results))
	}
	if body.TotalFound != 3 {
		t.Errorf("total_found = %d, want every matching section (3), not the capped result count", body.TotalFound)
	}
}

func TestSearchNoMatches(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	body, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "zzzunfindable"})
	requireStatusFromCode(t, status, http.StatusOK)

	if len(body.Results) != 0 {
		t.Errorf("results = %v, want an empty list", body.Results)
	}
	if body.TotalFound != 0 {
		t.Errorf("total_found = %d, want 0", body.TotalFound)
	}
}

// TestSearchRejectsInvalidFTS5QuerySyntax pins the contract that FTS5 syntax
// errors are caller mistakes: they answer 400 with an actionable message
// instead of leaking a 500 storage failure.
func TestSearchRejectsInvalidFTS5QuerySyntax(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	for _, tc := range []struct {
		name  string
		query string
	}{
		{"dangling operator", "reactivity AND"},
		{"unbalanced bracket", "reactivity OR ( state"},
		{"column exclusion outside the index", "reactivity -setup"},
		{"column filter outside the index", "hello:world"},
		{"dangling quote", `"reactivity`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{
				"library_id": "vue-3", "query": tc.query,
			})
			requireStatus(t, rec, http.StatusBadRequest)
			requireJSONBody(t, rec)
			if msg := errorMessage(t, rec); !containsAll(msg, "not valid full-text query syntax") {
				t.Errorf("error = %q, want an explicit query-syntax message", msg)
			}
		})
	}
}

func TestSearchUnknownLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "nope", "query": "vue"})
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
}

func TestSearchSkipsInactiveLibraries(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "legacy", Name: "Legacy", IsActive: false})
	seedTopSection(t, db, "legacy", "Guide", "the legacy guide mentions vue", 0)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "legacy", "query": "vue"})
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)

	global, status := search(t, mux, map[string]any{"query": "vue"})
	requireStatusFromCode(t, status, http.StatusOK)
	if len(global.Results) != 0 {
		t.Errorf("inactive library sections must stay invisible: %+v", global.Results)
	}
}

func TestSearchRequiresQuery(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "vue-3", "query": "   "})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
}

func TestSearchWithoutLibraryFilter(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	body, status := search(t, mux, map[string]any{"query": "reactivity"})
	requireStatusFromCode(t, status, http.StatusOK)
	if len(body.Results) == 0 || body.Results[0].Title != "Reactivity" {
		t.Errorf("global search should span every active library: %+v", body.Results)
	}
}

// TestSearchParityWithService asserts the REST search output equals the
// SearchService output for the same query (design D7: SPA preview matches
// MCP query_docs exactly).
func TestSearchParityWithService(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	want, err := core.NewSearchService(db).SearchBudgeted(context.Background(), "vue-3", "vue", core.BudgetOptions{
		Limit:    2,
		MaxChars: 100,
	})
	if err != nil {
		t.Fatalf("direct service search: %v", err)
	}

	body, status := search(t, mux, map[string]any{
		"library_id": "vue-3",
		"query":      "vue",
		"limit":      2,
		"max_chars":  100,
	})
	requireStatusFromCode(t, status, http.StatusOK)

	if body.TotalFound != want.TotalFound || body.Truncated != want.Truncated {
		t.Errorf("parity mismatch: total_found=%d/%d truncated=%v/%v",
			body.TotalFound, want.TotalFound, body.Truncated, want.Truncated)
	}
	if body.Markdown != want.RenderedMarkdown {
		t.Errorf("markdown parity mismatch:\nHTTP: %q\nService: %q", body.Markdown, want.RenderedMarkdown)
	}
	if len(body.Results) != len(want.Results) {
		t.Fatalf("result count %d != service count %d", len(body.Results), len(want.Results))
	}
	for i := range want.Results {
		if result := body.Results[i]; !sameSearchResult(result, want.Results[i]) {
			t.Errorf("result %d mismatch:\nHTTP: %+v\nService: %+v", i, result, want.Results[i])
		}
	}
}

func sameSearchResult(got searchResultResponse, want core.SearchResult) bool {
	return got.LibraryID == want.LibraryID &&
		got.LibraryName == want.LibraryName &&
		got.SectionID == want.SectionID &&
		got.Breadcrumb == want.Breadcrumb &&
		got.Title == want.Title &&
		got.Content == want.Content &&
		got.Score == want.Score
}

func requireStatusFromCode(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, want %d", got, want)
	}
}

func containsAll(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if !strings.Contains(haystack, needle) {
			return false
		}
	}
	return true
}

// TestSearchResponsePublishesLimits pins the budget-policy publication the
// SPA playground adopts (web/src/composables/useSearch.ts: sanitizeLimits):
// the JSON field names match the SearchLimits type and the values are exactly
// the shared D7 constants, the single source the MCP query_docs schema also
// renders from.
func TestSearchResponsePublishesLimits(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "vue-3", "query": "vue"})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	// Anonymous shape so a renamed JSON key decodes to zero and fails.
	var body struct {
		Limits struct {
			DefaultLimit int `json:"default_limit"`
			MaxLimit     int `json:"max_limit"`
			MaxChars     int `json:"max_chars"`
		} `json:"limits"`
	}
	decodeBody(t, rec, &body)

	if body.Limits.DefaultLimit != core.DefaultSearchLimit ||
		body.Limits.MaxLimit != core.MaxSearchLimit ||
		body.Limits.MaxChars != core.DefaultSearchMaxChars {
		t.Fatalf("limits = %+v, want {default_limit:%d max_limit:%d max_chars:%d}",
			body.Limits, core.DefaultSearchLimit, core.MaxSearchLimit, core.DefaultSearchMaxChars)
	}
}
