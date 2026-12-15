package core

import (
	"context"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// seedOffsetServiceData seeds one library with five matching sections so
// offset behavior is observable at the service layer.
func seedOffsetServiceData(t *testing.T, db *storage.DB) {
	t.Helper()
	seedSearchLibrary(t, db, "vue-3", "Vue Guide")
	for i := 0; i < 5; i++ {
		title := "Page " + string(rune('A'+i))
		seedSearchSection(t, db, "vue-3", title, title, "vue content for "+title)
	}
}

func TestSearchBudgetedOffsetPagination(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedOffsetServiceData(t, db)
	ctx := context.Background()

	budget := BudgetOptions{Limit: 2, MaxChars: 100000}

	first, err := svc.SearchBudgeted(ctx, "vue-3", "vue", budget)
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if first.Offset != 0 || len(first.Results) != 2 {
		t.Fatalf("first page offset/rows = %d/%d, want 0/2", first.Offset, len(first.Results))
	}

	second, err := svc.SearchBudgeted(ctx, "vue-3", "vue", BudgetOptions{Limit: 2, MaxChars: 100000, Offset: 2})
	if err != nil {
		t.Fatalf("paged search: %v", err)
	}
	if second.Offset != 2 || len(second.Results) != 2 {
		t.Fatalf("second page offset/rows = %d/%d, want 2/2", second.Offset, len(second.Results))
	}
	if overlap(second.Results, first.Results) {
		t.Fatal("offset page overlaps the first page")
	}
	if second.TotalFound != 5 {
		t.Fatalf("full page total_found = %d, want the absolute 5 (COUNT path)", second.TotalFound)
	}

	last, err := svc.SearchBudgeted(ctx, "vue-3", "vue", BudgetOptions{Limit: 2, MaxChars: 100000, Offset: 4})
	if err != nil {
		t.Fatalf("tail search: %v", err)
	}
	if last.Offset != 4 || len(last.Results) != 1 {
		t.Fatalf("tail page offset/rows = %d/%d, want 4/1", last.Offset, len(last.Results))
	}
	if last.TotalFound != 5 {
		t.Fatalf("short page total_found = %d, want the absolute 5 (offset+rows path)", last.TotalFound)
	}
}

// TestSearchBudgetedZeroOffsetKeepsLegacyShape pins the zero-value contract
// the MCP surface relies on: BudgetOptions without Offset behaves exactly
// like the pre-offset search.
func TestSearchBudgetedZeroOffsetKeepsLegacyShape(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedOffsetServiceData(t, db)
	ctx := context.Background()

	budgeted, err := svc.SearchBudgeted(ctx, "vue-3", "vue", BudgetOptions{Limit: 3, MaxChars: 0})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if budgeted.Offset != 0 {
		t.Fatalf("offset = %d, want the zero-value default", budgeted.Offset)
	}
	if len(budgeted.Results) != 3 || budgeted.TotalFound != 5 || budgeted.Truncated {
		t.Fatalf("legacy shape drifted: rows=%d total=%d truncated=%v",
			len(budgeted.Results), budgeted.TotalFound, budgeted.Truncated)
	}
	negative, err := svc.SearchBudgeted(ctx, "vue-3", "vue", BudgetOptions{Limit: 2, Offset: -100})
	if err != nil {
		t.Fatalf("negative offset search: %v", err)
	}
	if negative.Offset != 0 || len(negative.Results) != 2 {
		t.Fatalf("negative offset clamped page offset/rows = %d/%d, want 0/2", negative.Offset, len(negative.Results))
	}
}

func overlap(a, b []SearchResult) bool {
	ids := make(map[int64]bool, len(b))
	for _, result := range b {
		ids[result.SectionID] = true
	}
	for _, result := range a {
		if ids[result.SectionID] {
			return true
		}
	}
	return false
}
