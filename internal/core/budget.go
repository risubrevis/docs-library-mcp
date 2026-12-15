package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Output-budget policy for MCP query_docs and REST POST /api/search (D7).
// The limit is clamped to a small maximum instead of erroring, the offset is
// clamped to [0, MaxSearchOffset], and section content is packed greedily in
// BM25 rank order into a character budget.
const (
	DefaultSearchLimit    = 5
	MaxSearchLimit        = 20
	DefaultSearchMaxChars = 6000
	MaxSearchOffset       = 100000
)

// TruncationMarker is appended to section content that was cut to fit the
// budget, so consumers can tell the output is partial.
const TruncationMarker = "\n[... truncated ...]"

const breadcrumbSeparator = " > "

// BudgetOptions carries the caller-supplied output budget; zero values mean
// the defaults, and out-of-range values are clamped rather than rejected.
type BudgetOptions struct {
	Limit    int
	MaxChars int
	// Offset skips the first Offset ranked matches (offset pagination); the
	// zero value keeps the unpaginated behavior, so existing callers compile
	// and behave unchanged.
	Offset int
}

// BudgetResult is the outcome of a budgeted search: the packed results, the
// real total match count behind the query (COUNT-based, independent of the
// limit, offset, and packing), the applied offset, whether anything was cut
// or dropped, and the Markdown rendering of exactly those results.
type BudgetResult struct {
	Results          []SearchResult
	TotalFound       int
	Offset           int
	Truncated        bool
	RenderedMarkdown string
}

// normalizeLimit clamps the requested result count to the D7 policy.
func normalizeLimit(limit int) int {
	if limit <= 0 {
		return DefaultSearchLimit
	}
	if limit > MaxSearchLimit {
		return MaxSearchLimit
	}
	return limit
}

// normalizeMaxChars falls back to the default budget for zero or negative
// requests; positive budgets are honored as-is so callers can shrink freely.
func normalizeMaxChars(maxChars int) int {
	if maxChars <= 0 {
		return DefaultSearchMaxChars
	}
	return maxChars
}

// normalizeOffset clamps the requested skip count to the search policy; a
// zero offset keeps the unpaginated behavior the MCP surface relies on.
func normalizeOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	if offset > MaxSearchOffset {
		return MaxSearchOffset
	}
	return offset
}

// packResults fills the character budget in the given rank order. Results
// that fit are kept whole; the first result that no longer fits is cut to the
// remaining budget and marked truncated, ending the pass. The budget counts
// section content only — Markdown headers add a small fixed overhead per
// section on top of it.
func packResults(results []SearchResult, maxChars int) ([]SearchResult, bool) {
	packed := make([]SearchResult, 0, len(results))
	used := 0

	for _, result := range results {
		remaining := maxChars - used
		if remaining <= 0 {
			return packed, true
		}
		if len(result.Content) <= remaining {
			packed = append(packed, result)
			used += len(result.Content)
			continue
		}
		if remaining <= len(TruncationMarker) {
			return packed, true
		}
		// Backing the cut up to a rune boundary keeps multi-byte scripts
		// (Cyrillic, CJK, emoji) valid UTF-8 in REST/MCP responses; ASCII
		// content stays byte-identical to the plain splice.
		result.Content = truncateAtRuneBoundary(result.Content, remaining-len(TruncationMarker)) + TruncationMarker
		return append(packed, result), true
	}
	return packed, false
}

// truncateAtRuneBoundary returns the longest prefix of s that fits in max
// bytes and ends on a UTF-8 rune boundary: if the budget would cut a
// multi-byte rune in half, it backs up to the start of that rune. Empty or
// exhausted budgets yield an empty string, and ASCII is unaffected because
// every byte of it is a rune start.
func truncateAtRuneBoundary(s string, max int) string {
	if max >= len(s) {
		return s
	}
	if max <= 0 {
		return ""
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// RenderMarkdown renders search results as self-contained Markdown blocks: a
// header line with the breadcrumb path and section id, then the content.
func RenderMarkdown(results []SearchResult) string {
	if len(results) == 0 {
		return ""
	}

	blocks := make([]string, 0, len(results))
	for _, result := range results {
		blocks = append(blocks, renderSearchResult(result))
	}
	return strings.Join(blocks, "\n\n")
}

func renderSearchResult(result SearchResult) string {
	return fmt.Sprintf("## %s\n*section_id: %d*\n\n%s", displayPath(result), result.SectionID, result.Content)
}

// displayPath returns the full breadcrumb path ending at the section title.
// Stored breadcrumbs already end with the section's own title (top-level
// sections have a breadcrumb equal to the title), so the title is appended
// only when it is missing.
func displayPath(result SearchResult) string {
	if result.Breadcrumb == result.Title || strings.HasSuffix(result.Breadcrumb, breadcrumbSeparator+result.Title) {
		return result.Breadcrumb
	}
	return result.Breadcrumb + breadcrumbSeparator + result.Title
}
