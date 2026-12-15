package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// seedOffsetSearchData creates one library whose five sections all match the
// single token "vue", giving offset pagination a known ranked result set
// (BM25 ties break by section id, so the order is deterministic).
func seedOffsetSearchData(t *testing.T, db *storage.DB) {
	t.Helper()
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	for i := 0; i < 5; i++ {
		title := "Page " + string(rune('A'+i))
		seedTopSection(t, db, "vue-3", title, "vue offset pagination marker "+title, i)
	}
}

// resultTitles decodes the returned page's titles in rank order.
func resultTitles(body searchResponse) []string {
	titles := make([]string, 0, len(body.Results))
	for _, result := range body.Results {
		titles = append(titles, result.Title)
	}
	return titles
}

func TestSearchEchoesAppliedOffsetAndDefaultsToZero(t *testing.T) {
	db, mux := newTestAPI(t)
	seedOffsetSearchData(t, db)

	body, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue"})
	requireStatusFromCode(t, status, http.StatusOK)
	if body.Offset != 0 {
		t.Fatalf("offset echo = %d, want the 0 default", body.Offset)
	}
	if len(body.Results) != 5 {
		t.Fatalf("results = %d, want the 5 default limit", len(body.Results))
	}
}

func TestSearchOffsetReturnsNextRankedSlice(t *testing.T) {
	db, mux := newTestAPI(t)
	seedOffsetSearchData(t, db)

	first, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2})
	requireStatusFromCode(t, status, http.StatusOK)
	second, _ := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2, "offset": 2})
	third, _ := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2, "offset": 4})

	secondTitles := resultTitles(second)
	if len(secondTitles) != 2 {
		t.Fatalf("second page rows = %d, want 2", len(secondTitles))
	}
	firstTitles := resultTitles(first)
	secondText := strings.Join(secondTitles, "\n")
	for _, title := range firstTitles {
		if strings.Contains(secondText, title) {
			t.Fatalf("offset page %v overlaps the first page %v", secondTitles, firstTitles)
		}
	}
	thirdTitles := resultTitles(third)
	if len(thirdTitles) != 1 {
		t.Fatalf("third page = %v, want the single last row", thirdTitles)
	}
	if second.Offset != 2 || third.Offset != 4 {
		t.Fatalf("offset echo = %d/%d, want 2/4", second.Offset, third.Offset)
	}
	// A full page resolves the total through COUNT, a short page through the
	// row count plus the offset; both must report the absolute match count.
	if second.TotalFound != 5 || third.TotalFound != 5 {
		t.Fatalf("total_found = %d/%d, want the absolute 5", second.TotalFound, third.TotalFound)
	}
}

func TestSearchOffsetBeyondMatchesStaysAbsolute(t *testing.T) {
	db, mux := newTestAPI(t)
	seedOffsetSearchData(t, db)

	body, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2, "offset": 500})
	requireStatusFromCode(t, status, http.StatusOK)
	if len(body.Results) != 0 {
		t.Fatalf("results = %d, want an empty page", len(body.Results))
	}
	if body.TotalFound != 5 {
		t.Fatalf("total_found = %d, want the absolute 5, not the offset", body.TotalFound)
	}
	if body.Offset != 500 {
		t.Fatalf("offset echo = %d, want 500", body.Offset)
	}
}

func TestSearchOffsetClampsToPolicy(t *testing.T) {
	db, mux := newTestAPI(t)
	seedOffsetSearchData(t, db)

	negative, status := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "offset": -5})
	requireStatusFromCode(t, status, http.StatusOK)
	if negative.Offset != 0 {
		t.Fatalf("negative offset echo = %d, want the 0 clamp", negative.Offset)
	}
	if len(negative.Results) != 5 {
		t.Fatalf("results = %d, want the first page of 5 rows", len(negative.Results))
	}

	huge, _ := search(t, mux, map[string]any{"library_id": "vue-3", "query": "vue", "limit": 2, "offset": 999999})
	if huge.Offset != core.MaxSearchOffset {
		t.Fatalf("offset echo = %d, want the %d clamp", huge.Offset, core.MaxSearchOffset)
	}
	if len(huge.Results) != 0 {
		t.Fatalf("results = %d, want an empty page", len(huge.Results))
	}
	if huge.TotalFound != 5 {
		t.Fatalf("total_found = %d, want the absolute 5", huge.TotalFound)
	}
}
