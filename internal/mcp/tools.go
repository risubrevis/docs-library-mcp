package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// The MCP tool surface is fixed by design D7: exactly two tools,
// discover-first, with budgeted output. Tool names are the ids clients pass
// to tools/call.
const (
	ToolSearchLibraries = "search_libraries"
	ToolQueryDocs       = "query_docs"
)

// Input schemas stay verbatim next to the handlers that interpret them.
// RawMessage lets tools/list answer with the exact document. The query_docs
// budget numbers are rendered from the core constants that enforce them, so
// the advertised schema cannot drift from the search policy.
var inputSchemaSearchLibraries = json.RawMessage(`{
	"type": "object",
	"properties": {
		"query": {
			"type": "string",
			"description": "Search query. Empty or omitted returns all active libraries."
		}
	},
	"additionalProperties": false
}`)

var inputSchemaQueryDocs = json.RawMessage(fmt.Sprintf(`{
	"type": "object",
	"properties": {
		"library_id": {
			"type": "string",
			"description": "Library identifier (from search_libraries)"
		},
		"query": {
			"type": "string",
			"description": "Search query"
		},
		"limit": {
			"type": "integer",
			"default": %d,
			"maximum": %d,
			"description": "Max sections to return"
		},
		"max_chars": {
			"type": "integer",
			"default": %d,
			"description": "Max characters in response"
		}
	},
	"required": ["library_id", "query"],
	"additionalProperties": false
}`, core.DefaultSearchLimit, core.MaxSearchLimit, core.DefaultSearchMaxChars))

func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		{
			Name: ToolSearchLibraries,
			Description: "Discover documentation libraries. Returns every active library " +
				"(id, name, version, description, tags, active section count) with no query, " +
				"or only those whose id, name, description, or tags contain the query.",
			InputSchema: inputSchemaSearchLibraries,
		},
		{
			Name: ToolQueryDocs,
			Description: "Search one documentation library and get the most relevant sections " +
				"as Markdown, each headed by its breadcrumb path and section_id, within an " +
				"output budget (limit and max_chars).",
			InputSchema: inputSchemaQueryDocs,
		},
	}
}

// invokeTool routes one tools/call to its implementation and returns the text
// content to send back. An unknown tool is client misuse, so it becomes a
// validation error and maps to invalid params through the shared taxonomy.
func (h *Handler) invokeTool(ctx context.Context, name string, arguments json.RawMessage) (string, error) {
	switch name {
	case ToolSearchLibraries:
		return h.searchLibraries(ctx, arguments)
	case ToolQueryDocs:
		return h.queryDocs(ctx, arguments)
	default:
		return "", core.NewValidationError("tools", name,
			fmt.Sprintf("unknown tool; available tools are %s and %s", ToolSearchLibraries, ToolQueryDocs))
	}
}

type searchLibrariesArguments struct {
	Query string `json:"query"`
}

// searchLibraries implements search_libraries: the active library catalog,
// optionally filtered by a case-insensitive substring over id, name,
// description, and tags. LibraryService.List already hides inactive
// libraries, so they are unreachable on every path.
func (h *Handler) searchLibraries(ctx context.Context, arguments json.RawMessage) (string, error) {
	var args searchLibrariesArguments
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}

	libraries, err := h.libraries.List(ctx, false)
	if err != nil {
		return "", err
	}
	if needle := strings.ToLower(strings.TrimSpace(args.Query)); needle != "" {
		libraries = filterLibraries(libraries, needle)
	}
	if len(libraries) == 0 {
		if args.Query == "" {
			return "No active libraries registered yet.", nil
		}
		return fmt.Sprintf("No libraries match %q.", strings.TrimSpace(args.Query)), nil
	}
	return renderLibraryList(libraries), nil
}

// filterLibraries keeps libraries whose id, name, description, or tags contain
// needle; the caller lower-cases it once so every field compares cheaply.
func filterLibraries(libraries []core.Library, needle string) []core.Library {
	matches := make([]core.Library, 0, len(libraries))
	for _, library := range libraries {
		if libraryMatches(library, needle) {
			matches = append(matches, library)
		}
	}
	return matches
}

func libraryMatches(library core.Library, needle string) bool {
	return strings.Contains(strings.ToLower(library.ID), needle) ||
		strings.Contains(strings.ToLower(library.Name), needle) ||
		strings.Contains(strings.ToLower(library.Description), needle) ||
		tagMatches(library.Tags, needle)
}

func tagMatches(tags []string, needle string) bool {
	for _, tag := range tags {
		if strings.Contains(strings.ToLower(tag), needle) {
			return true
		}
	}
	return false
}

func renderLibraryList(libraries []core.Library) string {
	blocks := make([]string, 0, len(libraries))
	for _, library := range libraries {
		blocks = append(blocks, renderLibraryEntry(library))
	}
	return strings.Join(blocks, "\n\n")
}

// renderLibraryEntry produces the compact per-library block (D7): one heading
// with id — name (version), the optional description, then the active section
// count and tags.
func renderLibraryEntry(library core.Library) string {
	var entry strings.Builder
	entry.WriteString(libraryHeading(library))
	if library.Description != "" {
		entry.WriteString("\n")
		entry.WriteString(library.Description)
	}
	entry.WriteString(fmt.Sprintf("\n\nActive sections: %d", library.SectionCount))
	if len(library.Tags) > 0 {
		entry.WriteString("\nTags: ")
		entry.WriteString(strings.Join(library.Tags, ", "))
	}
	return entry.String()
}

func libraryHeading(library core.Library) string {
	if library.Version == "" {
		return fmt.Sprintf("## %s — %s", library.ID, library.Name)
	}
	return fmt.Sprintf("## %s — %s (%s)", library.ID, library.Name, library.Version)
}

type queryDocsArguments struct {
	LibraryID string `json:"library_id"`
	Query     string `json:"query"`
	Limit     *int   `json:"limit"`
	MaxChars  *int   `json:"max_chars"`
}

// queryDocs implements query_docs over the shared budgeted search (D7):
// relevance-ranked Markdown within limit (default 5, max 10) and max_chars
// (default 6000). Unknown or inactive libraries error before any section
// content can flow back.
func (h *Handler) queryDocs(ctx context.Context, arguments json.RawMessage) (string, error) {
	var args queryDocsArguments
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.LibraryID == "" {
		return "", core.NewValidationError("query_docs", "library_id",
			"library_id is required; call search_libraries to pick one")
	}
	if args.Query == "" {
		return "", core.NewValidationError("query_docs", "query",
			"query is required and must not be empty")
	}

	budgeted, err := h.search.SearchBudgeted(ctx, args.LibraryID, args.Query, core.BudgetOptions{
		Limit:    intOrZero(args.Limit),
		MaxChars: intOrZero(args.MaxChars),
	})
	if err != nil {
		return "", err
	}
	if budgeted.RenderedMarkdown == "" {
		return fmt.Sprintf("No sections in %q matched %q.", args.LibraryID, args.Query), nil
	}
	return budgeted.RenderedMarkdown, nil
}

// decodeArguments unmarshals tool arguments; omitted arguments produce the
// zero value. Malformed arguments become validation errors so every client
// mistake flows through the single error-mapping path.
func decodeArguments(arguments json.RawMessage, target any) error {
	if len(arguments) == 0 {
		return nil
	}
	if err := json.Unmarshal(arguments, target); err != nil {
		return core.NewValidationError("arguments", "", fmt.Sprintf("decode tool arguments: %v", err))
	}
	return nil
}

// intOrZero yields 0 for omitted fields so the core budget policy applies its
// defaults and clamps (limit→5/10, max_chars→6000) in one place.
func intOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
