package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// The MCP package is exercised exactly as both transports will drive it (D8):
// raw JSON-RPC bytes in, raw response bytes out. No HTTP, no stdio.

func newTestHandler(t *testing.T) (*Handler, *storage.DB) {
	t.Helper()
	db := testutil.NewMemoryDB(t)
	return NewHandler(db), db
}

type decodedResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func rpcMessage(t *testing.T, id any, method string, params any) []byte {
	t.Helper()
	message := map[string]any{"jsonrpc": jsonRPCVersion, "method": method}
	if id != nil {
		message["id"] = id
	}
	if params != nil {
		message["params"] = params
	}
	encoded, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal %s request: %v", method, err)
	}
	return encoded
}

func callJSONRPC(t *testing.T, handler *Handler, id any, method string, params any) decodedResponse {
	t.Helper()
	raw, err := handler.Handle(context.Background(), rpcMessage(t, id, method, params))
	if err != nil {
		t.Fatalf("Handle(%s): unexpected error from the protocol layer: %v", method, err)
	}
	if raw == nil {
		t.Fatalf("Handle(%s): expected a response, got none", method)
	}
	return decodeResponse(t, raw)
}

func callTool(t *testing.T, handler *Handler, name string, arguments any) decodedResponse {
	t.Helper()
	return callJSONRPC(t, handler, 1, MethodToolsCall, map[string]any{"name": name, "arguments": arguments})
}

func decodeResponse(t *testing.T, raw []byte) decodedResponse {
	t.Helper()
	var response decodedResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("decode response %s: %v", raw, err)
	}
	return response
}

func requireSuccess(t *testing.T, response decodedResponse) json.RawMessage {
	t.Helper()
	if response.Error != nil {
		t.Fatalf("expected a successful response, got error %d %q", response.Error.Code, response.Error.Message)
	}
	if len(response.Result) == 0 {
		t.Fatal("successful response carries no result")
	}
	return response.Result
}

func requireRPCError(t *testing.T, response decodedResponse, wantCode int) *rpcError {
	t.Helper()
	if response.Error == nil {
		t.Fatalf("expected error %d, got success: %s", wantCode, response.Result)
	}
	if response.Error.Code != wantCode {
		t.Fatalf("error code = %d, want %d (message: %q)", response.Error.Code, wantCode, response.Error.Message)
	}
	if response.JSONRPC != jsonRPCVersion {
		t.Errorf("error response jsonrpc = %q, want %q", response.JSONRPC, jsonRPCVersion)
	}
	return response.Error
}

func contentText(t *testing.T, result json.RawMessage) string {
	t.Helper()
	var decoded struct {
		Content []contentBlock `json:"content"`
	}
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(decoded.Content) != 1 || decoded.Content[0].Type != "text" {
		t.Fatalf("result should carry exactly one text block, got: %s", result)
	}
	return decoded.Content[0].Text
}

func decodeHandshake(t *testing.T, result json.RawMessage) initializeResult {
	t.Helper()
	var handshake initializeResult
	if err := json.Unmarshal(result, &handshake); err != nil {
		t.Fatalf("decode initialize result: %v", err)
	}
	return handshake
}

func TestInitializeNegotiatesProtocolVersion(t *testing.T) {
	handler, _ := newTestHandler(t)

	supported := callJSONRPC(t, handler, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "contract-client", "version": "0"},
	})
	if got := string(supported.ID); got != "1" {
		t.Fatalf("response id = %s, want the request id echoed", got)
	}

	handshake := decodeHandshake(t, requireSuccess(t, supported))
	if handshake.ProtocolVersion != ProtocolVersion {
		t.Fatalf("negotiated protocolVersion = %q, want %q", handshake.ProtocolVersion, ProtocolVersion)
	}
	if handshake.Capabilities.Tools == nil {
		t.Error("capabilities must advertise tool support")
	}
	if handshake.ServerInfo.Name != ServerName || handshake.ServerInfo.Version == "" {
		t.Fatalf("serverInfo = %+v, want name %q and a non-empty version", handshake.ServerInfo, ServerName)
	}

	// A revision we do not know still lands on the server's supported version.
	unknown := callJSONRPC(t, handler, 2, MethodInitialize, map[string]any{"protocolVersion": "2024-11-05"})
	handshake = decodeHandshake(t, requireSuccess(t, unknown))
	if handshake.ProtocolVersion != ProtocolVersion {
		t.Fatalf("unmatched client version negotiated %q, want %q", handshake.ProtocolVersion, ProtocolVersion)
	}
}

func TestInitializeWithMalformedParamsIsInvalidParams(t *testing.T) {
	handler, _ := newTestHandler(t)

	response := callJSONRPC(t, handler, 8, MethodInitialize, 123)
	requireRPCError(t, response, codeInvalidParams)
}

type inputSchema struct {
	Type                 string                         `json:"type"`
	AdditionalProperties *bool                          `json:"additionalProperties"`
	Required             []string                       `json:"required"`
	Properties           map[string]inputSchemaProperty `json:"properties"`
}

type inputSchemaProperty struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     int    `json:"default"`
	Maximum     int    `json:"maximum"`
}

func decodeSchema(t *testing.T, tool toolDefinition) inputSchema {
	t.Helper()
	var schema inputSchema
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("decode input schema of %s: %v", tool.Name, err)
	}
	if schema.Type != "object" {
		t.Fatalf("input schema of %s must be an object, got type %q", tool.Name, schema.Type)
	}
	if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
		t.Fatalf("input schema of %s must close the object: additionalProperties false", tool.Name)
	}
	return schema
}

func TestToolsListExposesExactlyTwoFullyDescribedTools(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	result := requireSuccess(t, callJSONRPC(t, handler, 2, MethodToolsList, nil))

	var listing toolsListResult
	if err := json.Unmarshal(result, &listing); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(listing.Tools) != 2 {
		t.Fatalf("tools count = %d, want exactly 2", len(listing.Tools))
	}
	if listing.Tools[0].Name != ToolSearchLibraries || listing.Tools[1].Name != ToolQueryDocs {
		t.Fatalf("tool names = [%s, %s], want [%s, %s]",
			listing.Tools[0].Name, listing.Tools[1].Name, ToolSearchLibraries, ToolQueryDocs)
	}
	for _, tool := range listing.Tools {
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("tool %s must carry a description", tool.Name)
		}
	}

	search := decodeSchema(t, listing.Tools[0])
	if _, ok := search.Properties["query"]; !ok {
		t.Error("search_libraries schema must accept a query")
	}

	docs := decodeSchema(t, listing.Tools[1])
	if len(docs.Required) != 2 || docs.Required[0] != "library_id" || docs.Required[1] != "query" {
		t.Fatalf("query_docs required = %v, want [library_id query]", docs.Required)
	}
	limit := docs.Properties["limit"]
	if limit.Default != core.DefaultSearchLimit || limit.Maximum != core.MaxSearchLimit {
		t.Fatalf("limit schema = {default:%d maximum:%d}, want {default:%d maximum:%d}",
			limit.Default, limit.Maximum, core.DefaultSearchLimit, core.MaxSearchLimit)
	}
	chars := docs.Properties["max_chars"]
	if chars.Default != core.DefaultSearchMaxChars {
		t.Fatalf("max_chars default = %d, want %d", chars.Default, core.DefaultSearchMaxChars)
	}
}

func TestToolsCallDispatchesBothTools(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	catalog := contentText(t, requireSuccess(t, callTool(t, handler, ToolSearchLibraries, map[string]any{})))
	if !strings.Contains(catalog, "vue-3") {
		t.Fatalf("search_libraries should list the seeded library: %q", catalog)
	}

	sections := contentText(t, requireSuccess(t, callTool(t, handler, ToolQueryDocs, map[string]any{
		"library_id": "vue-3",
		"query":      "watchEffect",
	})))
	if !strings.Contains(sections, "## Reactivity > Watchers") || !strings.Contains(sections, "*section_id:") {
		t.Fatalf("query_docs should return Markdown with breadcrumb and section_id:\n%s", sections)
	}
}

func TestToolsCallWithoutToolNameIsInvalidParams(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	response := callJSONRPC(t, handler, 4, MethodToolsCall, map[string]any{})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, "params.name") {
		t.Fatalf("error should point at the missing tool name: %q", rpcErr.Message)
	}
}

func TestUnknownToolIsInvalidParams(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	response := callTool(t, handler, "resources_read", map[string]any{})
	rpcErr := requireRPCError(t, response, codeInvalidParams)
	if !strings.Contains(rpcErr.Message, ToolQueryDocs) {
		t.Fatalf("error should name the available tools: %q", rpcErr.Message)
	}
}

func TestMalformedToolArgumentsAreInvalidParams(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	wrongType := callTool(t, handler, ToolQueryDocs, map[string]any{"library_id": 42, "query": "watchers"})
	requireRPCError(t, wrongType, codeInvalidParams)

	wrongSearchType := callTool(t, handler, ToolSearchLibraries, map[string]any{"query": 7})
	requireRPCError(t, wrongSearchType, codeInvalidParams)
}

func TestUnknownMethodReturnsMethodNotFound(t *testing.T) {
	handler, _ := newTestHandler(t)

	response := callJSONRPC(t, handler, 3, "resources/list", nil)
	rpcErr := requireRPCError(t, response, codeMethodNotFound)
	if !strings.Contains(rpcErr.Message, "resources/list") {
		t.Fatalf("error should name the unknown method: %q", rpcErr.Message)
	}
}

func TestMalformedJSONReturnsParseError(t *testing.T) {
	handler, _ := newTestHandler(t)

	raw, err := handler.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","id":`))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	response := decodeResponse(t, raw)
	requireRPCError(t, response, codeParseError)
	if string(response.ID) != "null" {
		t.Errorf("parse error id = %s, want null (no id survived the broken message)", response.ID)
	}
}

func TestNotificationsProduceNoResponse(t *testing.T) {
	handler, _ := newTestHandler(t)

	initialized := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	data, err := handler.Handle(context.Background(), initialized)
	if err != nil {
		t.Fatalf("handle initialized notification: %v", err)
	}
	if data != nil {
		t.Fatalf("initialized notification must not produce a response: %s", data)
	}

	// Unknown notifications are dropped silently per JSON-RPC 2.0.
	unknown := []byte(`{"jsonrpc":"2.0","method":"notifications/whatever"}`)
	data, err = handler.Handle(context.Background(), unknown)
	if err != nil {
		t.Fatalf("handle unknown notification: %v", err)
	}
	if data != nil {
		t.Fatalf("unknown notification must produce no response: %s", data)
	}
}

func TestCoreErrorsMapToJSONRPCCodes(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
	}{
		{"not found", core.NewNotFoundError("library", "vue-3", "unknown or inactive library"), codeInvalidParams},
		{"validation", core.NewValidationError("query", "", "query must not be empty"), codeInvalidParams},
		{"conflict", core.NewConflictError("library", "vue-3", "already exists"), codeInternalError},
		{"storage", core.NewStorageError("search", "run full-text query", fmt.Errorf("disk gone")), codeInternalError},
		{"non-domain", fmt.Errorf("unexpected runtime failure"), codeInternalError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mapped := errorFromDomain(tt.err)
			if mapped.Code != tt.wantCode {
				t.Fatalf("error code = %d, want %d (message %q)", mapped.Code, tt.wantCode, mapped.Message)
			}
		})
	}
}

func TestLibraryNotFoundCarriesDiscoveryGuidance(t *testing.T) {
	mapped := errorFromDomain(core.NewNotFoundError("library", "vue-3", "unknown or inactive library"))

	if mapped.Code != codeInvalidParams {
		t.Fatalf("code = %d, want %d", mapped.Code, codeInvalidParams)
	}
	if !strings.Contains(mapped.Message, "library 'vue-3' not found or inactive") ||
		!strings.Contains(mapped.Message, "search_libraries") {
		t.Fatalf("guidance missing from: %q", mapped.Message)
	}
}
