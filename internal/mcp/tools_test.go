package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// Contract tests for the two tools, one named test per mcp-server spec
// scenario. They run through Handler.Handle (harness lives in
// protocol_test.go) against an in-memory database with stable fixtures.

// libraryFixture builds a library record; an empty version omits the (...)
// suffix from the rendered heading.
func libraryFixture(id, name, version, description string, active bool, tags ...string) storage.Library {
	return storage.Library{
		ID:          id,
		Name:        name,
		Version:     version,
		Description: description,
		Tags:        tags,
		IsActive:    active,
	}
}

// sectionFixture builds an active section whose breadcrumb ends with the
// title, mirroring imported documentation.
func sectionFixture(libraryID, title, breadcrumb, content string) storage.Section {
	return storage.Section{
		LibraryID:    libraryID,
		Title:        title,
		Breadcrumb:   breadcrumb,
		HeadingLevel: 2,
		Content:      content,
		IsActive:     true,
	}
}

// seedCatalogFixture installs two active libraries and an inactive one:
// vue-3 carries sections, go-1-23 has none, legacy-vue is deactivated.
func seedCatalogFixture(t *testing.T, db *storage.DB) {
	t.Helper()

	testutil.SeedLibrary(t, db, libraryFixture("vue-3", "Vue.js", "3.5", "Reactive component guides", true, "frontend", "composition"))
	testutil.SeedSection(t, db, sectionFixture("vue-3", "Watchers", "Reactivity > Watchers", "use watchEffect to rerun logic when reactive state changes"))
	testutil.SeedSection(t, db, sectionFixture("vue-3", "Lifecycle Hooks", "Lifecycle Hooks", "mounted lifecycle hook runs after the DOM is updated"))

	testutil.SeedLibrary(t, db, libraryFixture("go-1-23", "Go", "1.23", "Standard library reference", true, "backend"))

	testutil.SeedLibrary(t, db, libraryFixture("legacy-vue", "Vue.js Legacy", "2.7", "Legacy reactive bundles", false, "legacy"))
	testutil.SeedSection(t, db, sectionFixture("legacy-vue", "Golden Patterns", "Golden Patterns", "secret golden nugget content"))
}

func withCatalogFixture(t *testing.T) (*Handler, *storage.DB) {
	t.Helper()
	handler, db := newTestHandler(t)
	seedCatalogFixture(t, db)
	return handler, db
}

// seedRepeatedSections seeds count identically-worded sections so limit and
// budget behavior stays observable over one query token.
func seedRepeatedSections(t *testing.T, db *storage.DB, libraryID, titlePrefix, content string, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		title := fmt.Sprintf("%s %02d", titlePrefix, i)
		testutil.SeedSection(t, db, sectionFixture(libraryID, title, title, content))
	}
}

// toolText sends one tools/call and returns the single text block.
func toolText(t *testing.T, handler *Handler, name string, arguments any) string {
	t.Helper()
	return contentText(t, requireSuccess(t, callTool(t, handler, name, arguments)))
}

func TestSearchLibrariesEmptyQueryReturnsAllActiveLibraries(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	for _, arguments := range []map[string]any{nil, {"query": ""}} {
		catalog := toolText(t, handler, ToolSearchLibraries, arguments)
		for _, want := range []string{
			"## vue-3 — Vue.js (3.5)",
			"Reactive component guides",
			"Active sections: 2",
			"Tags: frontend, composition",
			"## go-1-23 — Go (1.23)",
			"Active sections: 0",
		} {
			if !strings.Contains(catalog, want) {
				t.Errorf("catalog listing missing %q:\n%s", want, catalog)
			}
		}
		if strings.Contains(catalog, "legacy-vue") {
			t.Errorf("inactive library leaked into the listing:\n%s", catalog)
		}
	}
}

func TestSearchLibrariesQueryFiltersBySearchableFields(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	tests := []struct {
		name    string
		query   string
		wantID  string
		notWant []string
	}{
		{"tag", "composition", "vue-3", []string{"go-1-23"}},
		{"description", "library reference", "go-1-23", []string{"vue-3"}},
		{"case-insensitive name", "VUE.JS", "vue-3", []string{"go-1-23"}},
		{"id substring", "go-1", "go-1-23", []string{"vue-3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog := toolText(t, handler, ToolSearchLibraries, map[string]any{"query": tt.query})
			if !strings.Contains(catalog, tt.wantID) {
				t.Fatalf("query %q missed %q:\n%s", tt.query, tt.wantID, catalog)
			}
			for _, unwanted := range tt.notWant {
				if strings.Contains(catalog, unwanted) {
					t.Fatalf("query %q returned unrelated %q:\n%s", tt.query, unwanted, catalog)
				}
			}
		})
	}
}

func TestSearchLibrariesNeverReturnsInactiveLibraries(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	catalog := toolText(t, handler, ToolSearchLibraries, map[string]any{})
	if strings.Contains(catalog, "legacy-vue") {
		t.Fatalf("inactive library in the unrestricted listing:\n%s", catalog)
	}

	// "reactive" matches the descriptions of both the active and the inactive
	// library, so only correct activation filtering can keep legacy-vue out.
	matching := toolText(t, handler, ToolSearchLibraries, map[string]any{"query": "reactive"})
	if !strings.Contains(matching, "vue-3") {
		t.Fatalf("active library missing from matching results:\n%s", matching)
	}
	if strings.Contains(matching, "legacy-vue") {
		t.Fatalf("inactive library matched by content and still returned:\n%s", matching)
	}
}

func TestSearchLibrariesNoMatchesExplainsEmptyResult(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	catalog := toolText(t, handler, ToolSearchLibraries, map[string]any{"query": "zzz-nothing-matches"})
	if !strings.Contains(catalog, "No libraries match") {
		t.Fatalf("empty match should be explained:\n%s", catalog)
	}
}

func TestQueryDocsReturnsRelevanceOrderedMarkdownWithBreadcrumbs(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("pinia-guide", "Pinia Guide", "1.0", "Store recipes", true))
	// The first section only matches in content, the second in the title,
	// which carries the stronger BM25 weight. Seed order (ids) must not
	// decide the ranking.
	testutil.SeedSection(t, db, sectionFixture("pinia-guide", "Stores", "Stores", "pinia stores keep state"))
	testutil.SeedSection(t, db, sectionFixture("pinia-guide", "Pinia", "Pinia", "stores keep state"))
	testutil.SeedSection(t, db, sectionFixture("pinia-guide", "Plugins", "Plugins", "plugin ecosystem glue code"))

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "pinia-guide",
		"query":      "pinia",
	})

	if !strings.Contains(text, "## Pinia") {
		t.Fatalf("markdown lost the strongest (title) match with its breadcrumb:\n%s", text)
	}
	if !strings.Contains(text, "## Stores") {
		t.Fatalf("markdown is missing the weaker (content-only) match:\n%s", text)
	}
	// Ranking is asserted by section title, not autoincrement ids, so the
	// fixture seed order cannot decide which section beats which.
	if strings.Index(text, "## Pinia") > strings.Index(text, "## Stores") {
		t.Fatalf("title match must rank above content-only match:\n%s", text)
	}
}

func TestQueryDocsDefaultLimitIsFiveSections(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("go-stdlib", "Go Standard Library", "", "Reference pages", true))
	seedRepeatedSections(t, db, "go-stdlib", "Pagination Rules", "pagination guidance and edge cases", 7)

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "go-stdlib",
		"query":      "pagination",
	})

	if got := strings.Count(text, "*section_id:"); got != 5 {
		t.Fatalf("default limit returned %d sections, want 5:\n%s", got, text)
	}
}

func TestQueryDocsLargeLimitClampsToMaxWithoutError(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("clamp-docs", "Clamp Docs", "1.0", "Limit checks", true))
	seedRepeatedSections(t, db, "clamp-docs", "Clamp Section", "clampable topic body", 25)

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "clamp-docs",
		"query":      "clampable",
		"limit":      25,
	})

	if got := strings.Count(text, "*section_id:"); got != core.MaxSearchLimit {
		t.Fatalf("limit 25 returned %d sections, want clamped to %d:\n%s", got, core.MaxSearchLimit, text)
	}
}

func TestQueryDocsUnderBudgetReturnsAllSectionsInFull(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("small-docs", "Small Docs", "", "Budget floor", true))
	testutil.SeedSection(t, db, sectionFixture("small-docs", "First", "First", "anchor topic covers alpha material"))
	testutil.SeedSection(t, db, sectionFixture("small-docs", "Second", "Second", "anchor topic covers beta material"))

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "small-docs",
		"query":      "anchor",
	})

	if got := strings.Count(text, "*section_id:"); got != 2 {
		t.Fatalf("in-budget query returned %d sections, want 2:\n%s", got, text)
	}
	if strings.Contains(text, core.TruncationMarker) {
		t.Fatalf("small content must not be truncated:\n%s", text)
	}
}

func TestQueryDocsDefaultBudgetIsSixThousandChars(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("padding-docs", "Padding Docs", "1.0", "Wide pages", true))
	testutil.SeedSection(t, db, sectionFixture("padding-docs", "Oversized", "Oversized", strings.Repeat("fodder ", 1000)))

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "padding-docs",
		"query":      "fodder",
	})

	if !strings.Contains(text, core.TruncationMarker) {
		t.Fatalf("7000-char content must hit the default 6000 budget:\n%s", text[:400])
	}
}

func TestQueryDocsExceedingBudgetTruncatesWithMarker(t *testing.T) {
	handler, db := newTestHandler(t)
	testutil.SeedLibrary(t, db, libraryFixture("budget-docs", "Budget Docs", "", "Budget checks", true))
	fat := strings.Repeat("snippet ", 50)
	testutil.SeedSection(t, db, sectionFixture("budget-docs", "Alpha Section", "Alpha Section", fat))
	testutil.SeedSection(t, db, sectionFixture("budget-docs", "Beta Section", "Beta Section", fat))

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "budget-docs",
		"query":      "snippet",
		"max_chars":  200,
		"limit":      5,
	})

	if !strings.Contains(text, core.TruncationMarker) {
		t.Fatalf("budget overflow must carry the truncation marker:\n%s", text)
	}
	if strings.Contains(text, "Beta Section") {
		t.Fatalf("sections beyond the budget must be dropped entirely:\n%s", text)
	}
}

func TestQueryDocsUnknownLibrarySuggestsSearchLibraries(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	response := callTool(t, handler, ToolQueryDocs, map[string]any{"library_id": "ghost", "query": "anything"})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "library 'ghost' not found or inactive") ||
		!strings.Contains(rpcErr.Message, "search_libraries") {
		t.Fatalf("guidance missing from: %q", rpcErr.Message)
	}
	if len(response.Result) != 0 {
		t.Fatalf("failed call must not carry results: %s", response.Result)
	}
}

func TestQueryDocsInactiveLibrarySuggestsSearchLibrariesWithoutLeakingContent(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	response := callTool(t, handler, ToolQueryDocs, map[string]any{"library_id": "legacy-vue", "query": "golden"})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "legacy-vue") ||
		!strings.Contains(rpcErr.Message, "search_libraries") {
		t.Fatalf("guidance missing from: %q", rpcErr.Message)
	}
	if strings.Contains(rpcErr.Message, "golden") {
		t.Fatal("error must not leak section content of an inactive library")
	}
	if len(response.Result) != 0 {
		t.Fatalf("failed call must not carry results: %s", response.Result)
	}
}

func TestQueryDocsMissingRequiredParamsAreInvalidParams(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	missingLibrary := callTool(t, handler, ToolQueryDocs, map[string]any{"query": "watchers"})
	rpcErr := requireRPCError(t, missingLibrary, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "library_id is required") {
		t.Fatalf("error should name the missing library_id: %q", rpcErr.Message)
	}

	missingQuery := callTool(t, handler, ToolQueryDocs, map[string]any{"library_id": "vue-3"})
	rpcErr = requireRPCError(t, missingQuery, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "query is required") {
		t.Fatalf("error should name the missing query: %q", rpcErr.Message)
	}

	bothMissing := callTool(t, handler, ToolQueryDocs, nil)
	requireRPCError(t, bothMissing, codeInvalidParams)
}

func TestQueryDocsNoMatchesExplainsEmptyResult(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	text := toolText(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "vue-3",
		"query":      "nonexistentterm",
	})
	if !strings.Contains(text, "No sections in") || !strings.Contains(text, "nonexistentterm") {
		t.Fatalf("empty match should be explained:\n%s", text)
	}
}

// TestQueryDocsSchemaTracksCoreBudgetPolicy guards the rendered query_docs
// input schema against drifting from the enforced budget policy: the numbers
// must equal the core constants that clamp the search, and for the current
// constant values the wire document must stay byte-identical, so formatting
// churn is a deliberate change.
func TestQueryDocsSchemaTracksCoreBudgetPolicy(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	result := requireSuccess(t, callJSONRPC(t, handler, 1, MethodToolsList, nil))
	var listing toolsListResult
	if err := json.Unmarshal(result, &listing); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	docs := toolByName(t, listing.Tools, ToolQueryDocs)

	var schema struct {
		Properties struct {
			Limit struct {
				Type    string `json:"type"`
				Default int    `json:"default"`
				Maximum int    `json:"maximum"`
			} `json:"limit"`
			MaxChars struct {
				Type    string `json:"type"`
				Default int    `json:"default"`
			} `json:"max_chars"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(docs.InputSchema, &schema); err != nil {
		t.Fatalf("decode query_docs input schema: %v", err)
	}
	if schema.Properties.Limit.Type != "integer" ||
		schema.Properties.Limit.Default != core.DefaultSearchLimit ||
		schema.Properties.Limit.Maximum != core.MaxSearchLimit {
		t.Fatalf("limit schema = {type:%s default:%d maximum:%d}, want integer %d/%d",
			schema.Properties.Limit.Type, schema.Properties.Limit.Default, schema.Properties.Limit.Maximum,
			core.DefaultSearchLimit, core.MaxSearchLimit)
	}
	if schema.Properties.MaxChars.Type != "integer" ||
		schema.Properties.MaxChars.Default != core.DefaultSearchMaxChars {
		t.Fatalf("max_chars schema = {type:%s default:%d}, want integer %d",
			schema.Properties.MaxChars.Type, schema.Properties.MaxChars.Default, core.DefaultSearchMaxChars)
	}

	// Byte-stability golden for the current constants. The encoder compacts
	// every RawMessage on the wire, so the readable literals are compared in
	// compacted form; the served bytes must be exactly what the pretty
	// document produces with today's constant values, no more, no less.
	const wantSchema = `{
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
			"default": 5,
			"maximum": 20,
			"description": "Max sections to return"
		},
		"max_chars": {
			"type": "integer",
			"default": 6000,
			"description": "Max characters in response"
		}
	},
	"required": ["library_id", "query"],
	"additionalProperties": false
}`
	var want bytes.Buffer
	if err := json.Compact(&want, []byte(wantSchema)); err != nil {
		t.Fatalf("compact golden schema: %v", err)
	}
	if got := string(docs.InputSchema); got != want.String() {
		t.Fatalf("query_docs input schema changed its wire format for the current constants:\ngot:  %s\nwant: %s", got, want.String())
	}
}
