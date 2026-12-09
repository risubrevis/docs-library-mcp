package parser

import (
	"strings"
	"testing"
)

const strictDoc = "---\nname: Strict Sample\n---\n\n# A\n\nText for A.\n\n## B\n\n## C\n\nMore text for C.\n"

func TestParseUnclosedFenceIsError(t *testing.T) {
	content := "---\nname: Broken\n---\n\n# Snippets\n\n```python\nnever closed\n"
	result, err := Parse("unclosed.md", content, false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "unclosed fenced code block") {
		t.Fatalf("Errors = %v, want exactly one unclosed fence error", result.Errors)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("Warnings = %v, want none", result.Warnings)
	}
	if !strings.Contains(result.Errors[0], "opened on line ") {
		t.Fatalf("error %q does not report the opening line", result.Errors[0])
	}
}

func TestParseEmptySectionIsWarning(t *testing.T) {
	result, err := Parse("empty.md", strictDoc, false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("Errors = %v, want none", result.Errors)
	}
	if len(result.Warnings) != 1 || result.Warnings[0] != `empty section "A > B"` {
		t.Fatalf("Warnings = %v, want a single warning about section B", result.Warnings)
	}
}

func TestParseStrictModePromotesWarnings(t *testing.T) {
	result, err := Parse("empty.md", strictDoc, true)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("Warnings = %v, want warnings promoted out of the list", result.Warnings)
	}
	if len(result.Errors) != 1 || result.Errors[0] != `empty section "A > B"` {
		t.Fatalf("Errors = %v, want the promoted warning", result.Errors)
	}
}

func TestParseStats(t *testing.T) {
	content := "---\nname: Stats Doc\n---\n\n# Alpha\n\n1234\n\n## Beta\n\n12345678\n"
	result, err := Parse("stats.md", content, false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	wantTree := "Alpha\n  Beta"
	stats := result.Stats
	switch {
	case stats.SectionCount != 2:
		t.Fatalf("SectionCount = %d, want 2", stats.SectionCount)
	case stats.HeadingTree != wantTree:
		t.Fatalf("HeadingTree = %q, want %q", stats.HeadingTree, wantTree)
	case stats.AvgChunkSize != 6:
		t.Fatalf("AvgChunkSize = %d, want 6", stats.AvgChunkSize)
	case stats.MaxChunkSize != 8:
		t.Fatalf("MaxChunkSize = %d, want 8", stats.MaxChunkSize)
	case stats.MaxNestingDepth != 2:
		t.Fatalf("MaxNestingDepth = %d, want 2", stats.MaxNestingDepth)
	}
}

// Stats must report the actual nesting depth when levels are skipped:
// "# Alpha" then "### Deep" sits at depth 2 even though its raw level is 3,
// and the heading tree indents by depth, not by level.
func TestParseStatsSkippedLevelReportsActualDepth(t *testing.T) {
	content := "---\nname: Skipped Depth\n---\n\n# Alpha\n\n1234\n\n### Deep\n\n12345678\n\n## Shallow\n\n1234\n"
	result, err := Parse("skipped.md", content, false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Sections) != 3 {
		t.Fatalf("Sections = %+v, want 3", result.Sections)
	}
	wantDepths := []int{1, 2, 2}
	wantLevels := []int{1, 3, 2}
	for i, section := range result.Sections {
		if section.Depth != wantDepths[i] {
			t.Fatalf("section %d Depth = %d, want %d", i, section.Depth, wantDepths[i])
		}
		if section.HeadingLevel != wantLevels[i] {
			t.Fatalf("section %d HeadingLevel = %d, want %d", i, section.HeadingLevel, wantLevels[i])
		}
	}
	stats := result.Stats
	wantTree := "Alpha\n  Deep\n  Shallow"
	if stats.MaxNestingDepth != 2 {
		t.Fatalf("MaxNestingDepth = %d, want 2 (actual nesting, not raw level 3)", stats.MaxNestingDepth)
	}
	if stats.HeadingTree != wantTree {
		t.Fatalf("HeadingTree = %q, want %q", stats.HeadingTree, wantTree)
	}
}

func TestParseStatsEmptyDocument(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"front matter only", "---\nname: Empty\n---\n"},
		{"only blank lines", "---\nname: Empty\n---\n\n\n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Parse("empty.md", tt.content, false)
			if err != nil {
				t.Fatalf("Parse returned error: %v", err)
			}
			stats := result.Stats
			if stats.SectionCount != 0 || stats.HeadingTree != "" ||
				stats.AvgChunkSize != 0 || stats.MaxChunkSize != 0 || stats.MaxNestingDepth != 0 {
				t.Fatalf("Stats = %+v, want all zeros", stats)
			}
			if len(result.Errors) != 0 || len(result.Warnings) != 0 {
				t.Fatalf("Errors/Warnings = %v / %v, want none", result.Errors, result.Warnings)
			}
		})
	}
}
