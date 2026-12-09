package parser

import (
	"fmt"
	"strings"
)

// LibraryMeta carries the front matter metadata of a documentation library.
// It mirrors the storage model without coupling the parser to the storage
// package; export and import share it so round-trips need no mapping.
type LibraryMeta struct {
	ID          string
	Name        string
	Version     string
	Description string
	Tags        []string
	IsActive    bool
}

// ParsedSection is one chunk of the document tree before any storage
// assignments: identifiers and parent linkage are attached during import.
type ParsedSection struct {
	Title        string
	Breadcrumb   string
	HeadingLevel int
	// Depth is the actual nesting depth, counted over ancestor headings
	// even when levels are skipped ("# A" then "### B" nests B at depth 2
	// although its level is 3).
	Depth         int
	Content       string
	TokenEstimate int
	SortOrder     int
}

// ImportStats describes what an import of the document would produce.
type ImportStats struct {
	SectionCount    int
	HeadingTree     string
	AvgChunkSize    int
	MaxChunkSize    int
	MaxNestingDepth int
}

// ParseResult is the complete outcome of parsing a documentation file.
type ParseResult struct {
	Library  LibraryMeta
	Sections []ParsedSection
	Errors   []string
	Warnings []string
	Stats    ImportStats
}

// Parse splits a Markdown document into library metadata, section chunks,
// and the validation outcome. Malformed front matter is reported through the
// error return; every other problem (missing name, unclosed fence, empty
// sections) is collected in Errors/Warnings so callers can still report a
// full picture. In strict mode warnings are promoted to errors.
func Parse(filename string, content string, strict bool) (*ParseResult, error) {
	library, body, err := extractFrontMatter(content)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}

	scanned := scanBody(body, lineOffset(content, body))

	result := &ParseResult{Library: library, Sections: scanned.sections}
	result.Errors, result.Warnings = documentIssues(scanned, library)
	if strict {
		result.Errors = append(result.Errors, result.Warnings...)
		result.Warnings = nil
	}
	result.Stats = computeStats(result.Sections)
	return result, nil
}

// lineOffset returns the 1-based line number where suffix begins inside
// document. The body passed in is by construction a suffix of content.
func lineOffset(content, body string) int {
	return 1 + strings.Count(content[:len(content)-len(body)], "\n")
}
