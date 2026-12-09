package parser

import (
	"strings"
	"testing"
)

// assertSections compares parsed sections element by element; ParsedSection
// is comparable, so a mismatch prints the full struct.
func assertSections(t *testing.T, got, want []ParsedSection) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("section count = %d, want %d\n got %+v\nwant %+v", len(got), len(want), got, want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("section %d mismatch:\n got %+v\nwant %+v", i, got[i], w)
		}
	}
}

func scanSections(t *testing.T, body string) []ParsedSection {
	t.Helper()
	return scanBody(body, 1).sections
}

func TestChunkerNestedHeadings(t *testing.T) {
	body := "# Reactivity\n\nTracks state.\n\n## Watchers\n\nRuns effects.\n\n### watchEffect\n\nImmediate re-runs.\n"
	want := []ParsedSection{
		{Title: "Reactivity", Breadcrumb: "Reactivity", HeadingLevel: 1, Depth: 1, Content: "Tracks state.",
			TokenEstimate: len("Tracks state.") / 4, SortOrder: 0},
		{Title: "Watchers", Breadcrumb: "Reactivity > Watchers", HeadingLevel: 2, Depth: 2, Content: "Runs effects.",
			TokenEstimate: len("Runs effects.") / 4, SortOrder: 1},
		{Title: "watchEffect", Breadcrumb: "Reactivity > Watchers > watchEffect", HeadingLevel: 3, Depth: 3, Content: "Immediate re-runs.",
			TokenEstimate: len("Immediate re-runs.") / 4, SortOrder: 2},
	}
	assertSections(t, scanSections(t, body), want)
}

func TestChunkerSiblingHeadings(t *testing.T) {
	body := "# Methods\n\nActions on a resource.\n\n## GET\n\nFetches.\n\n## POST\n\nCreates.\n"
	want := []ParsedSection{
		{Title: "Methods", Breadcrumb: "Methods", HeadingLevel: 1, Depth: 1, Content: "Actions on a resource.",
			TokenEstimate: len("Actions on a resource.") / 4, SortOrder: 0},
		{Title: "GET", Breadcrumb: "Methods > GET", HeadingLevel: 2, Depth: 2, Content: "Fetches.",
			TokenEstimate: len("Fetches.") / 4, SortOrder: 1},
		{Title: "POST", Breadcrumb: "Methods > POST", HeadingLevel: 2, Depth: 2, Content: "Creates.",
			TokenEstimate: len("Creates.") / 4, SortOrder: 2},
	}
	assertSections(t, scanSections(t, body), want)
}

// A heading may skip levels; it still nests under the nearest shallower
// ancestor in the stack. Its depth is the real nesting depth (2), not its
// raw heading level (3).
func TestChunkerSkippedHeadingLevel(t *testing.T) {
	body := "# Root\n\nIntro.\n\n### Deep\n\nSkips level two.\n"
	want := []ParsedSection{
		{Title: "Root", Breadcrumb: "Root", HeadingLevel: 1, Depth: 1, Content: "Intro.",
			TokenEstimate: len("Intro.") / 4, SortOrder: 0},
		{Title: "Deep", Breadcrumb: "Root > Deep", HeadingLevel: 3, Depth: 2, Content: "Skips level two.",
			TokenEstimate: len("Skips level two.") / 4, SortOrder: 1},
	}
	assertSections(t, scanSections(t, body), want)
}

func TestChunkerHeadingInsideBacktickFence(t *testing.T) {
	body := "## Before\n\n```python\n# not a heading\n## Inside\n```\n\n## After\n\nTail.\n"
	want := []ParsedSection{
		{Title: "Before", Breadcrumb: "Before", HeadingLevel: 2, Depth: 1,
			Content: "```python\n# not a heading\n## Inside\n```", SortOrder: 0},
		{Title: "After", Breadcrumb: "After", HeadingLevel: 2, Depth: 1, Content: "Tail.", SortOrder: 1},
	}
	for i := range want {
		want[i].TokenEstimate = len(want[i].Content) / 4
	}
	assertSections(t, scanSections(t, body), want)
}

func TestChunkerHeadingInsideTildeFence(t *testing.T) {
	body := "# Top\n\n~~~\n###### deeper, still content\n# shallow, still content\n~~~\n"
	got := scanSections(t, body)
	if len(got) != 1 || got[0].Title != "Top" {
		t.Fatalf("got sections %+v, want only the Top section", got)
	}
	wantContent := "~~~\n###### deeper, still content\n# shallow, still content\n~~~"
	if got[0].Content != wantContent {
		t.Fatalf("content = %q, want %q", got[0].Content, wantContent)
	}
}

// A fence opened in one style must not be closed by the other, and headings
// anywhere inside stay content.
func TestChunkerMixedFenceStylesStayWhole(t *testing.T) {
	body := "## Mixed\n\n```python\n~~~ not a closer\n#### fake heading\nStill inside.\n```\n\nTrailing prose.\n"
	want := []ParsedSection{
		{Title: "Mixed", Breadcrumb: "Mixed", HeadingLevel: 2, Depth: 1,
			Content:   "```python\n~~~ not a closer\n#### fake heading\nStill inside.\n```\n\nTrailing prose.",
			SortOrder: 0},
	}
	want[0].TokenEstimate = len(want[0].Content) / 4
	assertSections(t, scanSections(t, body), want)
}

func TestChunkerLeadingProseBecomesOverview(t *testing.T) {
	body := "First paragraph.\n\nSecond paragraph.\n\n# First\n\nBody.\n"
	want := []ParsedSection{
		{Title: overviewTitle, Breadcrumb: overviewTitle, HeadingLevel: overviewLevel, Depth: 1,
			Content: "First paragraph.\n\nSecond paragraph.", SortOrder: 0},
		{Title: "First", Breadcrumb: "First", HeadingLevel: 1, Depth: 1, Content: "Body.", SortOrder: 1},
	}
	for i := range want {
		want[i].TokenEstimate = len(want[i].Content) / 4
	}
	assertSections(t, scanSections(t, body), want)
}

func TestChunkerNoLeadingProseNoOverview(t *testing.T) {
	body := "\n\n# Start\n\nBody.\n"
	want := []ParsedSection{
		{Title: "Start", Breadcrumb: "Start", HeadingLevel: 1, Depth: 1, Content: "Body.",
			TokenEstimate: len("Body.") / 4, SortOrder: 0},
	}
	assertSections(t, scanSections(t, body), want)
}

// The fence must arrive in one piece even when its lines look like headings.
func TestChunkerFenceNeverSplitAcrossSections(t *testing.T) {
	body := "## Start\n\nShort intro.\n\n```python\nline one\n#### fake heading\nline two\n```\n\n## End\n\nTail.\n"
	got := scanSections(t, body)
	if len(got) != 2 {
		t.Fatalf("section count = %d, want 2\n got %+v", len(got), got)
	}
	if !strings.Contains(got[0].Content, "#### fake heading") {
		t.Fatalf("fence content %q lost the fake heading line", got[0].Content)
	}
	if !strings.Contains(got[0].Content, "line two\n```") {
		t.Fatalf("fence content %q lost its closing fence", got[0].Content)
	}
}

func TestChunkerTokenEstimate(t *testing.T) {
	body := "# A\n\nabcdefgh\n\n# B\n"
	got := scanSections(t, body)
	if got[0].TokenEstimate != 2 {
		t.Fatalf("TokenEstimate = %d, want 2", got[0].TokenEstimate)
	}
	if got[1].Content != "" || got[1].TokenEstimate != 0 {
		t.Fatalf("empty section got Content %q TokenEstimate %d", got[1].Content, got[1].TokenEstimate)
	}
}

// EstimateTokens is the single token heuristic shared by sections and
// reports: one token per tokenDivisor (4) bytes, empty-safe.
func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		content string
		want    int
	}{
		{"", 0},
		{"abcdefgh", 2},
		{"abc", 0},
		{"abcde", 1},
	}
	for _, tt := range tests {
		if got := EstimateTokens(tt.content); got != tt.want {
			t.Fatalf("EstimateTokens(%q) = %d, want %d", tt.content, got, tt.want)
		}
	}
}

func TestChunkerIndentedHashIsNotHeading(t *testing.T) {
	body := "# Real\n\n    # indented code comment\n"
	got := scanSections(t, body)
	if len(got) != 1 {
		t.Fatalf("section count = %d, want 1\n got %+v", len(got), got)
	}
	if got[0].Content != "    # indented code comment" {
		t.Fatalf("content = %q, want the indented line verbatim", got[0].Content)
	}
}

func TestChunkerClosingSequenceStrippedFromTitle(t *testing.T) {
	body := "## Heading ###\n\nText.\n"
	want := []ParsedSection{
		{Title: "Heading", Breadcrumb: "Heading", HeadingLevel: 2, Depth: 1, Content: "Text.",
			TokenEstimate: len("Text.") / 4, SortOrder: 0},
	}
	assertSections(t, scanSections(t, body), want)
}
