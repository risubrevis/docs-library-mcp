package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// Regression suite for the mcp-server spec: one named contract test per spec
// scenario. Transport scenarios are driven exactly as a Streamable HTTP client
// drives the server; tool scenarios replay through a live, session-gated HTTP
// conversation so every assertion spans the full server surface (HTTP status,
// JSON-RPC envelope, error object, tool output). Scenario 15 pins stdio and
// HTTP to identical results over one shared seeded database. The helper
// harnesses live in protocol_test.go, tools_test.go, http_test.go, and
// stdio_test.go.
//
// Scenario matrix:
//
//	MCP over Streamable HTTP transport
//	 1. Initialize handshake over HTTP ............... TestRegression_InitializeHandshake
//	 2. Response delivered over the streamable transport ... TestRegression_ResponseDeliveredOverStreamable
//
//	Session lifecycle on the HTTP transport
//	 3. Session identifier issued by the server ...... TestRegression_SessionIdentifierIssued
//	 4. Session terminated by DELETE ................. TestRegression_SessionTerminatedByDelete
//
//	search_libraries returns active libraries as a compact list
//	 5. Empty query returns all active libraries ..... TestRegression_SearchLibrariesEmptyQueryReturnsAllActive
//	 6. Non-empty query filters by searchable fields . TestRegression_SearchLibrariesQueryFiltersSearchableFields
//	 7. Inactive libraries are never returned ........ TestRegression_SearchLibrariesNeverReturnsInactive
//
//	query_docs returns relevance-ranked Markdown sections
//	 8. Matching sections with breadcrumbs ........... TestRegression_QueryDocsReturnsRankedSectionsWithBreadcrumbs
//	 9. Default amount of results .................... TestRegression_QueryDocsDefaultLimitIsFive
//
//	query_docs output respects the max_chars budget
//	10. Output fits the budget ....................... TestRegression_QueryDocsUnderBudgetReturnsFullOutput
//	11. Output exceeding the budget is truncated ..... TestRegression_QueryDocsTruncatesExcessOutput
//
//	query_docs limit parameter is bounded
//	12. Large limit is clamped ....................... TestRegression_QueryDocsClampsLargeLimit
//
//	query_docs rejects unknown or inactive libraries with guidance
//	13. Non-existent library_id ...................... TestRegression_QueryDocsUnknownLibrarySuggestsSearch
//	14. Deactivated library .......................... TestRegression_QueryDocsInactiveLibrarySuggestsSearch
//
//	stdio mode serves the same tools from the same database
//	15. Same tools available over stdio .............. TestRegression_StdioHTTPTransportParity

// newRegressionTransport builds a live, catalog-seeded HTTP transport and
// completes the initialize handshake, so tool scenarios run end to end.
func newRegressionTransport(t *testing.T) (*HTTPTransport, string) {
	t.Helper()
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)
	return transport, sessionID
}

// regressionToolCall drives one tools/call through the transport inside a live
// session, asserting the HTTP-level contract (200, JSON content type,
// decodable JSON-RPC envelope) before returning the decoded response.
func regressionToolCall(t *testing.T, transport *HTTPTransport, sessionID string, id int, name string, arguments any) decodedResponse {
	t.Helper()
	recorder := postMCP(t, transport, sessionID, rpcMessage(t, id, MethodToolsCall,
		map[string]any{"name": name, "arguments": arguments}))
	return requireJSONRPCBody(t, recorder, http.StatusOK)
}

// regressionToolText runs one tool call and returns its single text block.
func regressionToolText(t *testing.T, transport *HTTPTransport, sessionID string, id int, name string, arguments any) string {
	t.Helper()
	return contentText(t, requireSuccess(t, regressionToolCall(t, transport, sessionID, id, name, arguments)))
}

// assertUnaltered fails unless the transport's response bytes equal what the
// protocol handler answers for the same request over the same database.
func assertUnaltered(t *testing.T, transported string, direct *Handler, request []byte) {
	t.Helper()
	forwarded, err := direct.Handle(context.Background(), request)
	if err != nil {
		t.Fatalf("direct handler failed on the replayed request: %v", err)
	}
	if transported != string(forwarded) {
		t.Fatalf("transport altered the response\ntransported: %s\nhandler:     %s", transported, forwarded)
	}
}

// assertSectionCount decodes a tools/call success body and fails unless the
// Markdown content carries exactly count sections.
func assertSectionCount(t *testing.T, sharedBody string, count int) {
	t.Helper()
	text := contentText(t, requireSuccess(t, decodeResponse(t, []byte(sharedBody))))
	if got := strings.Count(text, "*section_id:"); got != count {
		t.Fatalf("returned %d sections, want %d:\n%s", got, count, text)
	}
}

// --- Scenario 1: MCP over Streamable HTTP transport -------------------------

// A compliant POST initialize completes the handshake, negotiating the
// protocol version and advertising capabilities.
func TestRegression_InitializeHandshake(t *testing.T) {
	transport := newTestTransport(t)

	recorder := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "regression-client", "version": "1.0"},
	}))
	handshake := decodeHandshake(t, requireSuccess(t, requireJSONRPCBody(t, recorder, http.StatusOK)))

	if handshake.ProtocolVersion != ProtocolVersion {
		t.Fatalf("negotiated protocolVersion = %q, want %q", handshake.ProtocolVersion, ProtocolVersion)
	}
	if handshake.Capabilities.Tools == nil {
		t.Error("capabilities must advertise tool support")
	}
	if handshake.ServerInfo.Name != ServerName || handshake.ServerInfo.Version == "" {
		t.Errorf("serverInfo = %+v, want name %q and a non-empty version", handshake.ServerInfo, ServerName)
	}

	// Negotiation covers unmatched revisions too: the server answers with its
	// only supported version instead of failing the handshake.
	unknown := postMCP(t, transport, "", rpcMessage(t, 2, MethodInitialize,
		map[string]any{"protocolVersion": "2024-11-05"}))
	negotiated := decodeHandshake(t, requireSuccess(t, requireJSONRPCBody(t, unknown, http.StatusOK)))
	if negotiated.ProtocolVersion != ProtocolVersion {
		t.Fatalf("unmatched client version negotiated %q, want %q", negotiated.ProtocolVersion, ProtocolVersion)
	}
}

// Any subsequent request with both JSON and SSE accepted is answered without
// altering tool behavior: the transport forwards the bytes to the protocol
// handler, proven by byte-identical responses from a direct handler on the
// same database, for tools/list (schemas) and tools/call (output) alike.
func TestRegression_ResponseDeliveredOverStreamable(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)
	transport := NewHTTPTransport(db)
	direct := NewHandler(db)
	sessionID, _ := initializeSession(t, transport)

	// tools/list: the advertised tool JSON schemas must arrive verbatim.
	listing := rpcMessage(t, 2, MethodToolsList, nil)
	recorder := postMCP(t, transport, sessionID, listing)
	response := requireJSONRPCBody(t, recorder, http.StatusOK)
	assertUnaltered(t, recorder.Body.String(), direct, listing)

	var tools toolsListResult
	if err := json.Unmarshal(requireSuccess(t, response), &tools); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(tools.Tools) != 2 || tools.Tools[0].Name != ToolSearchLibraries || tools.Tools[1].Name != ToolQueryDocs {
		t.Fatalf("tools = %+v, want exactly %s and %s", tools.Tools, ToolSearchLibraries, ToolQueryDocs)
	}
	// Both tools must keep closed object schemas; query_docs must expose the
	// bounded limit.
	docsSchema := decodeSchema(t, tools.Tools[1])
	limit := docsSchema.Properties["limit"]
	if limit.Default != core.DefaultSearchLimit || limit.Maximum != core.MaxSearchLimit {
		t.Fatalf("limit schema = {default:%d maximum:%d}, want {default:%d maximum:%d}",
			limit.Default, limit.Maximum, core.DefaultSearchLimit, core.MaxSearchLimit)
	}

	// tools/call: the tool output itself must be unchanged.
	call := rpcMessage(t, 3, MethodToolsCall, map[string]any{
		"name":      ToolQueryDocs,
		"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
	})
	callRecorder := postMCP(t, transport, sessionID, call)
	callResponse := requireJSONRPCBody(t, callRecorder, http.StatusOK)
	assertUnaltered(t, callRecorder.Body.String(), direct, call)

	text := contentText(t, requireSuccess(t, callResponse))
	if !strings.Contains(text, "## Reactivity > Watchers") || !strings.Contains(text, "*section_id:") {
		t.Fatalf("query_docs lost its Markdown contract over HTTP:\n%s", text)
	}
}

// --- Scenario 3-4: Session lifecycle on the HTTP transport ------------------

// Completing the handshake makes the server hand back a session identifier
// through the Mcp-Session-Id header, which then gates the session.
func TestRegression_SessionIdentifierIssued(t *testing.T) {
	transport := newTestTransport(t)

	recorder := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
	}))
	requireJSONRPCBody(t, recorder, http.StatusOK)

	sessionID := recorder.Header().Get(headerSessionID)
	if sessionID == "" {
		t.Fatalf("handshake must hand back a %s header", headerSessionID)
	}

	followUp := postMCP(t, transport, sessionID, rpcMessage(t, 2, MethodToolsList, nil))
	requireJSONRPCBody(t, followUp, http.StatusOK)
}

// DELETE with the session id terminates the session, after which the
// identifier is unusable for any purpose.
func TestRegression_SessionTerminatedByDelete(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	terminated := serveMCP(t, transport, http.MethodDelete, map[string]string{headerSessionID: sessionID}, nil)
	if terminated.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d (body: %s)", terminated.Code, http.StatusNoContent, terminated.Body.String())
	}
	if terminated.Body.Len() != 0 {
		t.Errorf("204 must carry no body, got: %q", terminated.Body.String())
	}

	reused := postMCP(t, transport, sessionID, rpcMessage(t, 2, MethodToolsList, nil))
	assertHTTPError(t, reused, http.StatusNotFound)

	// The terminated id cannot even be torn down a second time.
	again := serveMCP(t, transport, http.MethodDelete, map[string]string{headerSessionID: sessionID}, nil)
	assertHTTPError(t, again, http.StatusNotFound)
}

// --- Scenarios 5-7: search_libraries -----------------------------------------

// Without a query, every active library is returned as a compact block with
// id, name, version, description, and the active section count.
func TestRegression_SearchLibrariesEmptyQueryReturnsAllActive(t *testing.T) {
	transport, sessionID := newRegressionTransport(t)

	for _, arguments := range []map[string]any{nil, {"query": ""}} {
		catalog := regressionToolText(t, transport, sessionID, 2, ToolSearchLibraries, arguments)
		for _, want := range []string{
			"## vue-3 — Vue.js (3.5)",
			"Reactive component guides",
			"Active sections: 2",
			"Tags: frontend, composition",
			"## go-1-23 — Go (1.23)",
			"Standard library reference",
			"Active sections: 0",
		} {
			if !strings.Contains(catalog, want) {
				t.Errorf("catalog missing %q:\n%s", want, catalog)
			}
		}
	}
}

// A non-empty query keeps only the active libraries whose id, name,
// description, or tags contain it.
func TestRegression_SearchLibrariesQueryFiltersSearchableFields(t *testing.T) {
	transport, sessionID := newRegressionTransport(t)

	tests := []struct {
		name    string
		query   string
		wantID  string
		notWant []string
	}{
		{"id substring", "go-1-23", "go-1-23", []string{"vue-3"}},
		{"name", "Vue.js", "vue-3", []string{"go-1-23"}},
		{"description", "standard library reference", "go-1-23", []string{"vue-3"}},
		{"tags", "composition", "vue-3", []string{"go-1-23"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog := regressionToolText(t, transport, sessionID, 3, ToolSearchLibraries,
				map[string]any{"query": tt.query})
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

// A query that matches a deactivated library never returns it.
func TestRegression_SearchLibrariesNeverReturnsInactive(t *testing.T) {
	transport, sessionID := newRegressionTransport(t)

	unfiltered := regressionToolText(t, transport, sessionID, 2, ToolSearchLibraries, map[string]any{})
	if strings.Contains(unfiltered, "legacy-vue") {
		t.Fatalf("inactive library in the unrestricted listing:\n%s", unfiltered)
	}

	// "reactive" matches the descriptions of both the active and the inactive
	// library, so only correct activation filtering keeps legacy-vue out.
	matching := regressionToolText(t, transport, sessionID, 3, ToolSearchLibraries,
		map[string]any{"query": "reactive"})
	if !strings.Contains(matching, "vue-3") {
		t.Fatalf("active library missing from matching results:\n%s", matching)
	}
	if strings.Contains(matching, "legacy-vue") {
		t.Fatalf("inactive library matched by query and still returned:\n%s", matching)
	}

	inactiveOnly := regressionToolText(t, transport, sessionID, 4, ToolSearchLibraries,
		map[string]any{"query": "legacy"})
	if strings.Contains(inactiveOnly, "legacy-vue") {
		t.Fatalf("query matching only the inactive library returned it:\n%s", inactiveOnly)
	}
}

// --- Scenarios 8-12: query_docs ----------------------------------------------

// Matching sections come back as Markdown in relevance order, each headed by
// its breadcrumb and section id.
func TestRegression_QueryDocsReturnsRankedSectionsWithBreadcrumbs(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	testutil.SeedLibrary(t, db, libraryFixture("rank-docs", "Rank Docs", "1.0", "Relevance fixtures", true))
	// The title match carries the stronger BM25 weight, so seed order must not
	// decide the ranking.
	testutil.SeedSection(t, db, sectionFixture("rank-docs", "Overview", "Guide > Overview", "ranked topic body text"))
	testutil.SeedSection(t, db, sectionFixture("rank-docs", "Ranked Topic", "Appendix > Ranked Topic", "unrelated filler text"))
	transport := NewHTTPTransport(db)
	sessionID, _ := initializeSession(t, transport)

	text := regressionToolText(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "rank-docs",
		"query":      "ranked",
	})

	for _, want := range []string{
		"## Appendix > Ranked Topic",
		"*section_id: 2*",
		"## Guide > Overview",
		"*section_id: 1*",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("markdown missing %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "## Appendix > Ranked Topic") > strings.Index(text, "## Guide > Overview") {
		t.Fatalf("title match must rank above content-only match:\n%s", text)
	}
}

// Without limit, at most 5 sections are returned.
func TestRegression_QueryDocsDefaultLimitIsFive(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	testutil.SeedLibrary(t, db, libraryFixture("limit-docs", "Limit Docs", "", "Default limit fixtures", true))
	seedRepeatedSections(t, db, "limit-docs", "Budget Rules", "budget rules and edge cases", 7)
	transport := NewHTTPTransport(db)
	sessionID, _ := initializeSession(t, transport)

	text := regressionToolText(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "limit-docs",
		"query":      "budget",
	})

	if got := strings.Count(text, "*section_id:"); got != core.DefaultSearchLimit {
		t.Fatalf("default limit returned %d sections, want %d:\n%s", got, core.DefaultSearchLimit, text)
	}
}

// Content smaller than max_chars is returned in full.
func TestRegression_QueryDocsUnderBudgetReturnsFullOutput(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	testutil.SeedLibrary(t, db, libraryFixture("in-budget-docs", "In Budget Docs", "", "Budget floor fixtures", true))
	testutil.SeedSection(t, db, sectionFixture("in-budget-docs", "Alpha", "Alpha", "alpha passage covers the shared topic"))
	testutil.SeedSection(t, db, sectionFixture("in-budget-docs", "Beta", "Beta", "beta passage covers the shared topic"))
	transport := NewHTTPTransport(db)
	sessionID, _ := initializeSession(t, transport)

	text := regressionToolText(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "in-budget-docs",
		"query":      "shared",
		"max_chars":  2000,
	})

	if strings.Contains(text, core.TruncationMarker) {
		t.Fatalf("in-budget content must not be truncated:\n%s", text)
	}
	for _, want := range []string{"alpha passage covers the shared topic", "beta passage covers the shared topic"} {
		if !strings.Contains(text, want) {
			t.Fatalf("in-budget response lost a full section (%q):\n%s", want, text)
		}
	}
}

// Content exceeding max_chars is truncated with an explicit indicator, and
// sections past the budget are dropped entirely.
func TestRegression_QueryDocsTruncatesExcessOutput(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	testutil.SeedLibrary(t, db, libraryFixture("overflow-docs", "Overflow Docs", "", "Truncation fixtures", true))
	fat := strings.Repeat("snippet ", 60)
	testutil.SeedSection(t, db, sectionFixture("overflow-docs", "Alpha Section", "Alpha Section", fat))
	testutil.SeedSection(t, db, sectionFixture("overflow-docs", "Beta Section", "Beta Section", fat))
	transport := NewHTTPTransport(db)
	sessionID, _ := initializeSession(t, transport)

	text := regressionToolText(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "overflow-docs",
		"query":      "snippet",
		"max_chars":  300,
	})

	if !strings.Contains(text, core.TruncationMarker) {
		t.Fatalf("budget overflow must carry the truncation marker:\n%s", text)
	}
	if strings.Contains(text, "Beta Section") {
		t.Fatalf("sections beyond the budget must be dropped entirely:\n%s", text)
	}
}

// A limit above 10 is clamped to 10 sections without an error.
func TestRegression_QueryDocsClampsLargeLimit(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	testutil.SeedLibrary(t, db, libraryFixture("clamp-docs", "Clamp Docs", "", "Clamp fixtures", true))
	seedRepeatedSections(t, db, "clamp-docs", "Clamp Topic", "clampable topic body", 12)
	transport := NewHTTPTransport(db)
	sessionID, _ := initializeSession(t, transport)

	// regressionToolText fails unless the call succeeded, so reaching the
	// count check below already proves "no error".
	text := regressionToolText(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "clamp-docs",
		"query":      "clampable",
		"limit":      50,
	})

	if got := strings.Count(text, "*section_id:"); got != core.MaxSearchLimit {
		t.Fatalf("limit 50 returned %d sections, want clamped to %d:\n%s", got, core.MaxSearchLimit, text)
	}
}

// --- Scenarios 13-14: query_docs rejects unusable libraries ------------------

// An unknown library_id is rejected with guidance pointing at search_libraries.
func TestRegression_QueryDocsUnknownLibrarySuggestsSearch(t *testing.T) {
	transport, sessionID := newRegressionTransport(t)

	response := regressionToolCall(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "ghost",
		"query":      "anything",
	})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "library 'ghost' not found or inactive") ||
		!strings.Contains(rpcErr.Message, "search_libraries") {
		t.Fatalf("guidance missing from: %q", rpcErr.Message)
	}
	if len(response.Result) != 0 {
		t.Fatalf("failed call must not carry results: %s", response.Result)
	}
}

// A deactivated library_id is rejected with the same guidance, and its content
// is never revealed.
func TestRegression_QueryDocsInactiveLibrarySuggestsSearch(t *testing.T) {
	transport, sessionID := newRegressionTransport(t)

	// "golden" matches the deactivated library's only section, so the error
	// must surface guidance, never the matched content.
	response := regressionToolCall(t, transport, sessionID, 2, ToolQueryDocs, map[string]any{
		"library_id": "legacy-vue",
		"query":      "golden",
	})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "legacy-vue") ||
		!strings.Contains(rpcErr.Message, "search_libraries") {
		t.Fatalf("guidance missing from: %q", rpcErr.Message)
	}
	if strings.Contains(rpcErr.Message, "golden") {
		t.Fatal("the error must not leak section content of an inactive library")
	}
	if len(response.Result) != 0 {
		t.Fatalf("failed call must not carry results: %s", response.Result)
	}
}

// --- Scenario 15: stdio serves the same tools from the same database ---------

// In stdio mode the same tools serve the same database: every step of one
// seeded conversation produces byte-identical JSON-RPC responses on both
// transports, including default and clamped limits and error behavior.
func TestRegression_StdioHTTPTransportParity(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)
	// Ten extra matching sections make limit behavior observable on both
	// sides: 5 sections at the default limit, 10 when a larger limit clamps.
	seedRepeatedSections(t, db, "vue-3", "Parity Notes", "parity topic notes", 10)

	httpTransport := NewHTTPTransport(db)
	session := startStdioSession(t, context.Background(), NewHandler(db))

	steps := []struct {
		name   string
		line   string
		status int
		silent bool
		verify func(t *testing.T, sharedBody string)
	}{
		{
			name: "initialize",
			line: string(rpcMessage(t, 1, MethodInitialize, map[string]any{
				"protocolVersion": ProtocolVersion,
				"capabilities":    map[string]any{},
				"clientInfo":      map[string]any{"name": "parity-client", "version": "1.0"},
			})),
			status: http.StatusOK,
		},
		{
			name:   "initialized notification",
			line:   string(rpcMessage(t, nil, MethodInitialized, nil)),
			status: http.StatusAccepted,
			silent: true,
		},
		{
			name:   "tools/list",
			line:   string(rpcMessage(t, 2, MethodToolsList, nil)),
			status: http.StatusOK,
			verify: func(t *testing.T, sharedBody string) {
				response := decodeResponse(t, []byte(sharedBody))
				var tools toolsListResult
				if err := json.Unmarshal(requireSuccess(t, response), &tools); err != nil {
					t.Fatalf("decode tools/list result: %v", err)
				}
				if len(tools.Tools) != 2 ||
					tools.Tools[0].Name != ToolSearchLibraries || tools.Tools[1].Name != ToolQueryDocs {
					t.Fatalf("tools = %+v, want exactly %s and %s", tools.Tools, ToolSearchLibraries, ToolQueryDocs)
				}
			},
		},
		{
			name: "search_libraries unfiltered",
			line: string(rpcMessage(t, 3, MethodToolsCall, map[string]any{
				"name": ToolSearchLibraries, "arguments": map[string]any{},
			})),
			status: http.StatusOK,
		},
		{
			name: "search_libraries filtered",
			line: string(rpcMessage(t, 4, MethodToolsCall, map[string]any{
				"name": ToolSearchLibraries, "arguments": map[string]any{"query": "vue"},
			})),
			status: http.StatusOK,
		},
		{
			name: "query_docs default limit",
			line: string(rpcMessage(t, 5, MethodToolsCall, map[string]any{
				"name":      ToolQueryDocs,
				"arguments": map[string]any{"library_id": "vue-3", "query": "parity"},
			})),
			status: http.StatusOK,
			verify: func(t *testing.T, sharedBody string) {
				assertSectionCount(t, sharedBody, core.DefaultSearchLimit)
			},
		},
		{
			name: "query_docs clamped limit",
			line: string(rpcMessage(t, 6, MethodToolsCall, map[string]any{
				"name": ToolQueryDocs,
				"arguments": map[string]any{
					"library_id": "vue-3", "query": "parity", "limit": 25,
				},
			})),
			status: http.StatusOK,
			verify: func(t *testing.T, sharedBody string) {
				assertSectionCount(t, sharedBody, core.MaxSearchLimit)
			},
		},
		{
			name: "query_docs unknown library error",
			line: string(rpcMessage(t, 7, MethodToolsCall, map[string]any{
				"name":      ToolQueryDocs,
				"arguments": map[string]any{"library_id": "ghost", "query": "anything"},
			})),
			status: http.StatusOK,
			verify: func(t *testing.T, sharedBody string) {
				rpcErr := requireRPCError(t, decodeResponse(t, []byte(sharedBody)), codeInvalidParams)
				if !strings.Contains(rpcErr.Message, "search_libraries") {
					t.Fatalf("error must suggest search_libraries: %q", rpcErr.Message)
				}
			},
		},
		{
			name: "query_docs inactive library error",
			line: string(rpcMessage(t, 8, MethodToolsCall, map[string]any{
				"name":      ToolQueryDocs,
				"arguments": map[string]any{"library_id": "legacy-vue", "query": "anything"},
			})),
			status: http.StatusOK,
			verify: func(t *testing.T, sharedBody string) {
				rpcErr := requireRPCError(t, decodeResponse(t, []byte(sharedBody)), codeInvalidParams)
				if !strings.Contains(rpcErr.Message, "search_libraries") {
					t.Fatalf("error must suggest search_libraries: %q", rpcErr.Message)
				}
			},
		},
		{
			name:   "malformed json",
			line:   `{"jsonrpc":"2.0","id":`,
			status: http.StatusOK,
		},
		{
			name:   "unknown notification",
			line:   `{"jsonrpc":"2.0","method":"notifications/whatever"}`,
			status: http.StatusAccepted,
			silent: true,
		},
	}

	sessionID := ""
	for _, step := range steps {
		recorder := postMCP(t, httpTransport, sessionID, []byte(step.line))
		if issued := recorder.Header().Get(headerSessionID); issued != "" {
			sessionID = issued
		}
		if recorder.Code != step.status {
			t.Fatalf("%s: HTTP status = %d, want %d (body %s)", step.name, recorder.Code, step.status, recorder.Body.String())
		}

		session.sendRequest([]byte(step.line))
		if step.silent {
			// Notifications are answered by neither transport.
			continue
		}
		sharedBody := recorder.Body.String()
		if got := session.nextRawResponse(); got != sharedBody {
			t.Fatalf("%s: transports diverge\nstdio: %s\nhttp:  %s", step.name, got, sharedBody)
		}
		if step.verify != nil {
			step.verify(t, sharedBody)
		}
	}
	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}
