package parser

import (
	"fmt"
	"strings"
)

// documentIssues renders the validation outcome for a parsed document:
// errors block an import while warnings only inform — Parse promotes them to
// errors when strict mode is requested.
func documentIssues(scanned scanResult, library LibraryMeta) (errors, warnings []string) {
	if library.Name == "" {
		errors = append(errors, `missing required "name" field in front matter`)
	} else if library.ID == "" {
		// The name cannot produce an identifier under the slug convention;
		// an empty id would collide in storage, so the import is refused.
		errors = append(errors, fmt.Sprintf(
			`cannot generate a library id from name %q: it has no ASCII alphanumeric characters; set an "id" field in the front matter`,
			library.Name))
	}
	if scanned.unclosed != nil {
		errors = append(errors,
			fmt.Sprintf("unclosed fenced code block opened on line %d", scanned.unclosed.openLine))
	}
	for _, section := range scanned.sections {
		if strings.TrimSpace(section.Content) == "" {
			warnings = append(warnings, fmt.Sprintf("empty section %q", section.Breadcrumb))
		}
	}
	return errors, warnings
}

// computeStats summarizes the section list that an import would produce.
func computeStats(sections []ParsedSection) ImportStats {
	var (
		totalChunks int
		maxChunk    int
		maxDepth    int
	)
	for _, section := range sections {
		totalChunks += len(section.Content)
		if len(section.Content) > maxChunk {
			maxChunk = len(section.Content)
		}
		if section.Depth > maxDepth {
			maxDepth = section.Depth
		}
	}
	avgChunk := 0
	if len(sections) > 0 {
		avgChunk = totalChunks / len(sections)
	}
	return ImportStats{
		SectionCount:    len(sections),
		HeadingTree:     renderHeadingTree(sections),
		AvgChunkSize:    avgChunk,
		MaxChunkSize:    maxChunk,
		MaxNestingDepth: maxDepth,
	}
}

// renderHeadingTree draws the section list as an indentation-based outline.
// Indentation follows actual nesting depth, so a heading that skips levels
// aligns with its real position in the tree, not its raw level.
func renderHeadingTree(sections []ParsedSection) string {
	var lines []string
	for _, section := range sections {
		indent := ""
		if section.Depth > 1 {
			indent = strings.Repeat("  ", section.Depth-1)
		}
		lines = append(lines, indent+section.Title)
	}
	return strings.Join(lines, "\n")
}
