package core

import (
	"strings"
	"testing"
)

func TestNormalizeLimit(t *testing.T) {
	tests := []struct {
		name string
		in   int
		want int
	}{
		{"zero gets default", 0, 5},
		{"negative gets default", -1, 5},
		{"default passthrough", 5, 5},
		{"maximum passthrough", 10, 10},
		{"above maximum clamped", 11, 10},
		{"far above maximum clamped", 100, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeLimit(tt.in); got != tt.want {
				t.Errorf("normalizeLimit(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeMaxChars(t *testing.T) {
	tests := []struct {
		name string
		in   int
		want int
	}{
		{"zero gets default", 0, 6000},
		{"negative gets default", -1, 6000},
		{"default passthrough", 6000, 6000},
		{"smaller budgets honored", 100, 100},
		{"larger budgets honored", 10000, 10000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeMaxChars(tt.in); got != tt.want {
				t.Errorf("normalizeMaxChars(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestPackResultsFillsExactBudgetBoundary(t *testing.T) {
	results := []SearchResult{
		{SectionID: 1, Content: strings.Repeat("a", 30)},
		{SectionID: 2, Content: strings.Repeat("b", 50)},
	}

	packed, truncated := packResults(results, 80)

	if truncated {
		t.Error("truncated = true, want false for results fitting the budget exactly")
	}
	if len(packed) != 2 {
		t.Fatalf("len(packed) = %d, want 2", len(packed))
	}
	for i, result := range results {
		if packed[i].Content != result.Content {
			t.Errorf("packed[%d].Content = %q, want full content %q", i, packed[i].Content, result.Content)
		}
		if packed[i].SectionID != result.SectionID {
			t.Errorf("packed[%d].SectionID = %d, want %d (rank order preserved)", i, packed[i].SectionID, result.SectionID)
		}
	}
}

func TestPackResultsTruncatesFirstResultPastBudget(t *testing.T) {
	first := SearchResult{SectionID: 1, Content: strings.Repeat("a", 30)}
	second := SearchResult{SectionID: 2, Content: strings.Repeat("b", 50)}
	budget := 70

	packed, truncated := packResults([]SearchResult{first, second}, budget)

	if !truncated {
		t.Error("truncated = false, want true when content exceeds the budget")
	}
	if len(packed) != 2 {
		t.Fatalf("len(packed) = %d, want 2 (last result truncated, not dropped)", len(packed))
	}
	if packed[0].Content != first.Content {
		t.Errorf("packed[0].Content = %q, want untouched first result", packed[0].Content)
	}
	keep := budget - len(first.Content) - len(TruncationMarker)
	want := second.Content[:keep] + TruncationMarker
	if packed[1].Content != want {
		t.Errorf("packed[1].Content = %q, want truncated tail %q", packed[1].Content, want)
	}
	total := len(packed[0].Content) + len(packed[1].Content)
	if total != budget {
		t.Errorf("packed content length = %d, want exactly the budget %d", total, budget)
	}
}

func TestPackResultsDropsResultWhenRemainderFitsNoMarker(t *testing.T) {
	results := []SearchResult{
		{SectionID: 1, Content: strings.Repeat("a", 80)},
		{SectionID: 2, Content: strings.Repeat("b", 30)},
	}

	packed, truncated := packResults(results, 100)

	if !truncated {
		t.Error("truncated = false, want true when a result is dropped")
	}
	if len(packed) != 1 {
		t.Fatalf("len(packed) = %d, want 1 (second result cannot fit even the marker)", len(packed))
	}
	if packed[0].Content != results[0].Content {
		t.Errorf("packed[0].Content = %q, want full first result", packed[0].Content)
	}
}

func TestPackResultsTruncatesSingleOversizedResult(t *testing.T) {
	content := strings.Repeat("x", 100)
	budget := 40

	packed, truncated := packResults([]SearchResult{{SectionID: 7, Content: content}}, budget)

	if !truncated {
		t.Error("truncated = false, want true for a single over-budget result")
	}
	if len(packed) != 1 {
		t.Fatalf("len(packed) = %d, want 1", len(packed))
	}
	keep := budget - len(TruncationMarker)
	want := content[:keep] + TruncationMarker
	if packed[0].Content != want {
		t.Errorf("packed[0].Content = %q, want %q", packed[0].Content, want)
	}
	if len(packed[0].Content) != budget {
		t.Errorf("truncated content length = %d, want the budget %d", len(packed[0].Content), budget)
	}
	if packed[0].SectionID != 7 {
		t.Errorf("SectionID = %d, want 7 (metadata survived truncation)", packed[0].SectionID)
	}
}

func TestPackResultsEmptyResults(t *testing.T) {
	packed, truncated := packResults(nil, DefaultSearchMaxChars)

	if truncated {
		t.Error("truncated = true, want false for empty input")
	}
	if len(packed) != 0 {
		t.Errorf("len(packed) = %d, want 0", len(packed))
	}
}

func TestRenderMarkdownKeepsBreadcrumbEndingInTitle(t *testing.T) {
	result := SearchResult{
		Breadcrumb: "Reactivity > Watchers > watchEffect",
		Title:      "watchEffect",
		Content:    "Runs effects immediately.",
		SectionID:  42,
	}

	want := "## Reactivity > Watchers > watchEffect\n*section_id: 42*\n\nRuns effects immediately."
	if got := RenderMarkdown([]SearchResult{result}); got != want {
		t.Errorf("RenderMarkdown() =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderMarkdownAppendsMissingTitle(t *testing.T) {
	result := SearchResult{
		Breadcrumb: "Getting Started",
		Title:      "Installation",
		Content:    "Install the binary.",
		SectionID:  9,
	}

	want := "## Getting Started > Installation\n*section_id: 9*\n\nInstall the binary."
	if got := RenderMarkdown([]SearchResult{result}); got != want {
		t.Errorf("RenderMarkdown() =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderMarkdownSeparatesMultipleResults(t *testing.T) {
	results := []SearchResult{
		{Breadcrumb: "Setup", Title: "Setup", Content: "First steps.", SectionID: 1},
		{Breadcrumb: "Usage > CLI", Title: "CLI", Content: "Command line.", SectionID: 2},
	}

	want := "## Setup\n*section_id: 1*\n\nFirst steps.\n\n## Usage > CLI\n*section_id: 2*\n\nCommand line."
	if got := RenderMarkdown(results); got != want {
		t.Errorf("RenderMarkdown() =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderMarkdownEmptyResults(t *testing.T) {
	if got := RenderMarkdown(nil); got != "" {
		t.Errorf("RenderMarkdown(nil) = %q, want empty string", got)
	}
}
