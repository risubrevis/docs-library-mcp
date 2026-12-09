package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// The HTTP transport is exercised exactly as a Streamable HTTP client drives
// it: method, headers, and raw JSON-RPC body in; status, headers, and body
// out. Protocol-level contracts (handshake fields, tool semantics) live in
// protocol_test.go and tools_test.go; these tests pin the transport surface.

func newTestTransport(t *testing.T) *HTTPTransport {
	t.Helper()
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)
	return NewHTTPTransport(db)
}

// serveMCP drives one request through the transport and records the response.
func serveMCP(t *testing.T, transport *HTTPTransport, method string, headers map[string]string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/mcp", bytes.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	transport.ServeHTTP(recorder, request)
	return recorder
}

// streamableHeaders is the Accept header every compliant POST must send,
// plus the session header once the client holds one.
func streamableHeaders(sessionID string) map[string]string {
	headers := map[string]string{
		"Accept": acceptJSON + ", " + acceptEventStream,
	}
	if sessionID != "" {
		headers[headerSessionID] = sessionID
	}
	return headers
}

// postMCP sends one JSON-RPC message as a compliant POST from a session.
func postMCP(t *testing.T, transport *HTTPTransport, sessionID string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	return serveMCP(t, transport, http.MethodPost, streamableHeaders(sessionID), body)
}

// requireJSONRPCBody asserts status and content type, then decodes the
// JSON-RPC envelope the protocol layer produced.
func requireJSONRPCBody(t *testing.T, recorder *httptest.ResponseRecorder, status int) decodedResponse {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, status, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != acceptJSON {
		t.Errorf("content type = %q, want %q", got, acceptJSON)
	}
	return decodeResponse(t, recorder.Body.Bytes())
}

// assertHTTPError asserts an HTTP-level rejection carrying the JSON error body.
func assertHTTPError(t *testing.T, recorder *httptest.ResponseRecorder, status int) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, status, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != acceptJSON {
		t.Errorf("content type = %q, want %q", got, acceptJSON)
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", recorder.Body.String(), err)
	}
	if strings.TrimSpace(body.Error) == "" {
		t.Errorf("error body should carry a message, got: %q", body.Error)
	}
}

// initializeSession walks the handshake through the transport and fails the
// test unless a fresh session id came back on the response header.
func initializeSession(t *testing.T, transport *HTTPTransport) (string, decodedResponse) {
	t.Helper()
	recorder := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "http-client", "version": "0"},
	}))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)
	requireSuccess(t, response)

	sessionID := recorder.Header().Get(headerSessionID)
	if sessionID == "" {
		t.Fatalf("initialize response must set the %s header", headerSessionID)
	}
	return sessionID, response
}

// expireSession backdates a session's idle timer past the TTL.
func expireSession(transport *HTTPTransport, sessionID string) {
	transport.sessions.mu.Lock()
	defer transport.sessions.mu.Unlock()
	transport.sessions.sessions[sessionID].lastSeen = time.Now().Add(-2 * sessionTTL)
}

func TestInitializeIssuesSessionWithHandshake(t *testing.T) {
	transport := newTestTransport(t)

	recorder := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "http-client", "version": "0"},
	}))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)

	sessionID := recorder.Header().Get(headerSessionID)
	if len(sessionID) != 2*sessionIDBytes {
		t.Fatalf("session id = %q, want %d hex characters", sessionID, 2*sessionIDBytes)
	}
	handshake := decodeHandshake(t, requireSuccess(t, response))
	if handshake.ProtocolVersion != ProtocolVersion {
		t.Fatalf("negotiated protocolVersion = %q, want %q", handshake.ProtocolVersion, ProtocolVersion)
	}
	if handshake.Capabilities.Tools == nil {
		t.Error("capabilities must advertise tool support")
	}
	if handshake.ServerInfo.Name != ServerName || handshake.ServerInfo.Version == "" {
		t.Errorf("serverInfo = %+v, want name %q and a non-empty version", handshake.ServerInfo, ServerName)
	}
}

// Each issued session id must be unique even across hundreds of handshakes;
// CSPRNG output makes a repeat practically impossible.
func TestSessionIDsAreUniqueAcrossHandshakes(t *testing.T) {
	transport := newTestTransport(t)
	seen := make(map[string]struct{})

	for i := 0; i < 100; i++ {
		sessionID, _ := initializeSession(t, transport)
		if _, repeated := seen[sessionID]; repeated {
			t.Fatalf("session id %q issued twice", sessionID)
		}
		seen[sessionID] = struct{}{}
	}
}

func TestPostWithoutBothAcceptTypesIsRejected(t *testing.T) {
	transport := newTestTransport(t)
	body := rpcMessage(t, 1, MethodInitialize, nil)

	t.Run("no accept header", func(t *testing.T) {
		recorder := serveMCP(t, transport, http.MethodPost, nil, body)
		assertHTTPError(t, recorder, http.StatusNotAcceptable)
	})
	t.Run("json only", func(t *testing.T) {
		recorder := serveMCP(t, transport, http.MethodPost, map[string]string{"Accept": acceptJSON}, body)
		assertHTTPError(t, recorder, http.StatusNotAcceptable)
	})
	t.Run("event stream only", func(t *testing.T) {
		recorder := serveMCP(t, transport, http.MethodPost, map[string]string{"Accept": acceptEventStream}, body)
		assertHTTPError(t, recorder, http.StatusNotAcceptable)
	})
}

func TestToolsListAfterInitializeReturnsBothTools(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	recorder := postMCP(t, transport, sessionID, rpcMessage(t, 2, MethodToolsList, nil))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)

	var listing toolsListResult
	if err := json.Unmarshal(requireSuccess(t, response), &listing); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	assertToolNameSet(t, listing.Tools)
}

func TestToolsCallSearchLibrariesReturnsTextContent(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	recorder := postMCP(t, transport, sessionID, rpcMessage(t, 3, MethodToolsCall,
		map[string]any{"name": ToolSearchLibraries, "arguments": map[string]any{}}))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)

	text := contentText(t, requireSuccess(t, response))
	if !strings.Contains(text, "vue-3") {
		t.Fatalf("search_libraries should list the seeded library:\n%s", text)
	}
}

func TestToolsCallQueryDocsReturnsMarkdownContent(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	recorder := postMCP(t, transport, sessionID, rpcMessage(t, 4, MethodToolsCall, map[string]any{
		"name":      ToolQueryDocs,
		"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
	}))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)

	text := contentText(t, requireSuccess(t, response))
	if !strings.Contains(text, "## Reactivity > Watchers") || !strings.Contains(text, "*section_id:") {
		t.Fatalf("query_docs should return Markdown with breadcrumb and section_id:\n%s", text)
	}
}

func TestPostRequiresLiveSession(t *testing.T) {
	transport := newTestTransport(t)
	body := rpcMessage(t, 2, MethodToolsList, nil)

	t.Run("missing session header", func(t *testing.T) {
		recorder := postMCP(t, transport, "", body)
		assertHTTPError(t, recorder, http.StatusBadRequest)
	})
	t.Run("unknown session id", func(t *testing.T) {
		recorder := postMCP(t, transport, strings.Repeat("a", 2*sessionIDBytes), body)
		assertHTTPError(t, recorder, http.StatusNotFound)
	})
}

func TestProtocolVersionHeaderIsValidatedWhenPresent(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)
	body := rpcMessage(t, 2, MethodToolsList, nil)

	t.Run("matching version passes", func(t *testing.T) {
		headers := streamableHeaders(sessionID)
		headers[headerProtocolVersion] = ProtocolVersion
		requireJSONRPCBody(t, serveMCP(t, transport, http.MethodPost, headers, body), http.StatusOK)
	})
	t.Run("mismatched version is rejected", func(t *testing.T) {
		headers := streamableHeaders(sessionID)
		headers[headerProtocolVersion] = "2024-11-05"
		assertHTTPError(t, serveMCP(t, transport, http.MethodPost, headers, body), http.StatusBadRequest)
	})
}

func TestNotificationIsAcceptedWithoutBody(t *testing.T) {
	transport := newTestTransport(t)

	t.Run("initialized notification after handshake", func(t *testing.T) {
		sessionID, _ := initializeSession(t, transport)
		recorder := postMCP(t, transport, sessionID, rpcMessage(t, nil, MethodInitialized, nil))
		if recorder.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusAccepted)
		}
		if recorder.Body.Len() != 0 {
			t.Errorf("notification response must carry no body, got: %q", recorder.Body.String())
		}
	})
	t.Run("notification without a session is rejected", func(t *testing.T) {
		recorder := postMCP(t, transport, "", rpcMessage(t, nil, MethodInitialized, nil))
		assertHTTPError(t, recorder, http.StatusBadRequest)
	})
	t.Run("notification-shaped initialize issues no session", func(t *testing.T) {
		// A transport of its own: the earlier subtests already issued a
		// session, and the slot accounting here starts from an empty registry.
		transport := newTestTransport(t)
		recorder := postMCP(t, transport, "", rpcMessage(t, nil, MethodInitialize,
			map[string]any{"protocolVersion": ProtocolVersion}))
		if recorder.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusAccepted)
		}
		if got := recorder.Header().Get(headerSessionID); got != "" {
			t.Errorf("notification must not be issued a session id, got %q", got)
		}
		if size := registrySize(transport.sessions); size != 0 {
			t.Errorf("registry size = %d, want 0: a notification initialize must not consume a slot", size)
		}
	})
}

// Spent capacity must track completed handshakes, not raw POSTs: a failed
// initialize answers its JSON-RPC error but consumes no registry slot, so a
// flood of protocol-broken or orphan-prone initializes cannot hold the 256
// slots for the idle TTL.
func TestFailedInitializeConsumesNoSlot(t *testing.T) {
	transport := newTestTransport(t)

	t.Run("initialize with undecodable params", func(t *testing.T) {
		recorder := postMCP(t, transport, "", rpcMessage(t, 1, MethodInitialize, "bogus-params"))
		requireRPCError(t, requireJSONRPCBody(t, recorder, http.StatusOK), codeInvalidParams)
		if got := recorder.Header().Get(headerSessionID); got != "" {
			t.Errorf("failed initialize must not issue a %s, got %q", headerSessionID, got)
		}
		if size := registrySize(transport.sessions); size != 0 {
			t.Errorf("registry size = %d, want 0: a failed initialize must not consume a slot", size)
		}
	})
	t.Run("initialize with invalid request envelope", func(t *testing.T) {
		recorder := postMCP(t, transport, "", []byte(`{"jsonrpc":"1.0","id":2,"method":"initialize"}`))
		requireRPCError(t, requireJSONRPCBody(t, recorder, http.StatusOK), codeInvalidRequest)
		if got := recorder.Header().Get(headerSessionID); got != "" {
			t.Errorf("failed initialize must not issue a %s, got %q", headerSessionID, got)
		}
		if size := registrySize(transport.sessions); size != 0 {
			t.Errorf("registry size = %d, want 0: a failed initialize must not consume a slot", size)
		}
	})
	t.Run("successful initialize still issues a session", func(t *testing.T) {
		sessionID, _ := initializeSession(t, transport)
		if size := registrySize(transport.sessions); size != 1 {
			t.Errorf("registry size = %d, want 1 for the successful handshake", size)
		}
		if _, alive := transport.sessions.get(sessionID); !alive {
			t.Errorf("issued session %q must be live", sessionID)
		}
	})
}

func TestDeleteTerminatesSession(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	recorder := serveMCP(t, transport, http.MethodDelete, map[string]string{headerSessionID: sessionID}, nil)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("204 must carry no body, got: %q", recorder.Body.String())
	}

	t.Run("reuse after delete is rejected", func(t *testing.T) {
		replay := postMCP(t, transport, sessionID, rpcMessage(t, 3, MethodToolsList, nil))
		assertHTTPError(t, replay, http.StatusNotFound)
	})
	t.Run("replayed delete is rejected", func(t *testing.T) {
		again := serveMCP(t, transport, http.MethodDelete, map[string]string{headerSessionID: sessionID}, nil)
		assertHTTPError(t, again, http.StatusNotFound)
	})
	t.Run("delete without session header is rejected", func(t *testing.T) {
		missing := serveMCP(t, transport, http.MethodDelete, nil, nil)
		assertHTTPError(t, missing, http.StatusBadRequest)
	})
}

func TestNonPostMethodsAreNotAllowed(t *testing.T) {
	transport := newTestTransport(t)

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			recorder := serveMCP(t, transport, method, nil, nil)
			assertHTTPError(t, recorder, http.StatusMethodNotAllowed)
			if got := recorder.Header().Get(headerAllow); got != allowedMCPMethods {
				t.Errorf("allow header = %q, want %q", got, allowedMCPMethods)
			}
		})
	}
}

func TestExpiredSessionSweepsAndIsRejected(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)
	expireSession(transport, sessionID)

	recorder := postMCP(t, transport, sessionID, rpcMessage(t, 2, MethodToolsList, nil))
	assertHTTPError(t, recorder, http.StatusNotFound)
}

func TestOversizedBodyIsRejected(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	padded := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list","pad":"` +
		strings.Repeat("a", maxRequestBytes) + `"}`)
	recorder := postMCP(t, transport, sessionID, padded)
	assertHTTPError(t, recorder, http.StatusRequestEntityTooLarge)
}

func TestMalformedBodyFlowsThroughProtocolLayer(t *testing.T) {
	transport := newTestTransport(t)
	sessionID, _ := initializeSession(t, transport)

	recorder := postMCP(t, transport, sessionID, []byte(`{"jsonrpc":"2.0","id":`))
	response := requireJSONRPCBody(t, recorder, http.StatusOK)
	requireRPCError(t, response, codeParseError)
}

// The spec's verify scenario: a reference-client conversation replayed through
// the transport, from handshake to rejected reuse of the torn-down session.
func TestFullStreamableHTTPConversation(t *testing.T) {
	transport := newTestTransport(t)

	sessionID, handshakeResponse := initializeSession(t, transport)
	decoded := decodeHandshake(t, handshakeResponse.Result)
	if decoded.ProtocolVersion != ProtocolVersion {
		t.Fatalf("handshake negotiated %q, want %q", decoded.ProtocolVersion, ProtocolVersion)
	}

	listing := requireJSONRPCBody(t,
		postMCP(t, transport, sessionID, rpcMessage(t, 2, MethodToolsList, nil)),
		http.StatusOK)
	var tools toolsListResult
	if err := json.Unmarshal(requireSuccess(t, listing), &tools); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(tools.Tools) != 2 {
		t.Fatalf("tools count = %d, want 2", len(tools.Tools))
	}

	search := requireJSONRPCBody(t,
		postMCP(t, transport, sessionID, rpcMessage(t, 3, MethodToolsCall,
			map[string]any{"name": ToolSearchLibraries, "arguments": map[string]any{}})),
		http.StatusOK)
	if !strings.Contains(contentText(t, requireSuccess(t, search)), "vue-3") {
		t.Fatal("search_libraries should list the seeded catalog")
	}

	query := requireJSONRPCBody(t,
		postMCP(t, transport, sessionID, rpcMessage(t, 4, MethodToolsCall, map[string]any{
			"name":      ToolQueryDocs,
			"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
		})),
		http.StatusOK)
	if !strings.Contains(contentText(t, requireSuccess(t, query)), "## Reactivity > Watchers") {
		t.Fatal("query_docs should return the matching section")
	}

	terminated := serveMCP(t, transport, http.MethodDelete, map[string]string{headerSessionID: sessionID}, nil)
	if terminated.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d", terminated.Code, http.StatusNoContent)
	}

	reused := postMCP(t, transport, sessionID, rpcMessage(t, 5, MethodToolsList, nil))
	assertHTTPError(t, reused, http.StatusNotFound)
}
