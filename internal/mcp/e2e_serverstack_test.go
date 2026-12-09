package mcp_test

// The server-stack e2e drives the real internal/server stack — the ServeMux
// with every route (SPA, REST API, /mcp) behind the logging and recovery
// middleware — over a live loopback listener, exactly as the serve command
// runs it. This file lives in the external test package mcp_test because an
// in-package test file importing internal/server would form the forbidden
// mcp → server → mcp import cycle; the per-transport e2e tests stay in
// e2e_test.go (package mcp).

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/mcp"
	"github.com/risubrevis/docs-library-mcp/internal/server"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

const (
	// e2eStackTimeout bounds every HTTP exchange and the readiness and
	// shutdown waits, so a wedged stack fails the test instead of hanging it.
	e2eStackTimeout = 10 * time.Second

	// e2eStackAccept is the Accept header every compliant MCP POST must send.
	e2eStackAccept = "application/json, text/event-stream"
)

// e2eFreeAddr reserves a free loopback port and releases it for the server
// under test. The brief gap between release and bind is the standard trade for
// tests that do not own the listener; a collision surfaces as a loud listen
// error, not a silently wrong server.
func e2eFreeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve loopback port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release reserved port %s: %v", addr, err)
	}
	return addr
}

// e2eStackWaitReady blocks until the stack accepts TCP connections, so the
// first real exchange cannot race the listener opening.
func e2eStackWaitReady(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(e2eStackTimeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server on %s never began accepting connections", addr)
}

// e2eStackExchange captures one HTTP exchange with the live /mcp endpoint.
type e2eStackExchange struct {
	status int
	header http.Header
	body   []byte
}

func (e e2eStackExchange) requireStatus(t *testing.T, want int) e2eStackExchange {
	t.Helper()
	if e.status != want {
		t.Fatalf("status = %d, want %d (body: %s)", e.status, want, e.body)
	}
	return e
}

// e2eStackSend performs one request against the live /mcp endpoint.
func e2eStackSend(t *testing.T, method, baseURL, sessionID string, payload []byte) e2eStackExchange {
	t.Helper()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	request, err := http.NewRequest(method, baseURL+"/mcp", body)
	if err != nil {
		t.Fatalf("build %s request: %v", method, err)
	}
	if method == http.MethodPost {
		request.Header.Set("Accept", e2eStackAccept)
	}
	if sessionID != "" {
		request.Header.Set("Mcp-Session-Id", sessionID)
	}

	client := &http.Client{Timeout: e2eStackTimeout}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s /mcp: %v", method, err)
	}
	defer response.Body.Close()
	received, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s response: %v", method, err)
	}
	return e2eStackExchange{status: response.StatusCode, header: response.Header, body: received}
}

// e2eStackRequest builds one JSON-RPC request for the wire.
func e2eStackRequest(t *testing.T, id int, method string, params any) []byte {
	t.Helper()
	message := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		message["params"] = params
	}
	encoded, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal %s request: %v", method, err)
	}
	return encoded
}

// e2eStackTool is one tool name advertised by tools/list.
type e2eStackTool struct {
	Name string `json:"name"`
}

// e2eStackResponse is a permissive decode of any JSON-RPC envelope the
// conversation produces; each assertion reads the fields it cares about.
type e2eStackResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
		Tools   []e2eStackTool `json:"tools"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func e2eStackDecode(t *testing.T, raw []byte) e2eStackResponse {
	t.Helper()
	var response e2eStackResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatalf("decode response %s: %v", raw, err)
	}
	return response
}

// requireText asserts a successful tools/call result carrying one text block
// and returns its text.
func (r e2eStackResponse) requireText(t *testing.T) string {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("expected a successful result, got error %d %q", r.Error.Code, r.Error.Message)
	}
	if len(r.Result.Content) != 1 || r.Result.Content[0].Type != "text" {
		t.Fatalf("result should carry exactly one text block, got: %+v", r.Result.Content)
	}
	return r.Result.Content[0].Text
}

// assertStackToolNameSet is the order-agnostic tools/list membership check
// for the stack e2e: exactly the two documented tools, without duplicates or
// extras. The single order pin lives in protocol_test.go
// (TestToolsListCanonicalOrder, in-package).
func assertStackToolNameSet(t *testing.T, tools []e2eStackTool) {
	t.Helper()
	seen := make(map[string]bool, len(tools))
	for _, tool := range tools {
		if seen[tool.Name] {
			t.Fatalf("tool %s listed twice: %v", tool.Name, tools)
		}
		seen[tool.Name] = true
	}
	for _, name := range []string{mcp.ToolSearchLibraries, mcp.ToolQueryDocs} {
		if !seen[name] {
			t.Fatalf("tools/list is missing %q: %v", name, tools)
		}
	}
	if len(tools) != 2 {
		t.Fatalf("tools count = %d, want exactly the two documented tools: %v", len(tools), tools)
	}
}

// seedStackFixture installs one active library with one searchable section.
func seedStackFixture(t *testing.T, db *storage.DB) {
	t.Helper()
	testutil.SeedLibrary(t, db, storage.Library{
		ID:          "stack-docs",
		Name:        "Stack Docs",
		Version:     "1.2",
		Description: "Fixture served through the full server stack",
		Tags:        []string{"fixture"},
		IsActive:    true,
	})
	testutil.SeedSection(t, db, storage.Section{
		LibraryID:    "stack-docs",
		Title:        "Overview",
		Breadcrumb:   "Stack Docs > Overview",
		HeadingLevel: 2,
		Content:      "The single-port server mounts the MCP transport at /mcp.",
		IsActive:     true,
	})
}

// TestE2E_ServerStackMountsMCPEndToEnd verifies the serve wiring end to end:
// the real ServeMux, the middleware chain, and the MCP transport together
// answer a complete Streamable HTTP conversation over a live listener, from
// the method gate through the handshake, discovery, tool calls, and session
// teardown, and shut down gracefully on cancellation.
func TestE2E_ServerStackMountsMCPEndToEnd(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedStackFixture(t, db)
	addr := e2eFreeAddr(t)

	srv := server.New(addr, db)
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- srv.Start(ctx) }()
	t.Cleanup(cancel)

	baseURL := "http://" + addr
	e2eStackWaitReady(t, addr)

	// The method gate survives the middleware stack.
	gate := e2eStackSend(t, http.MethodGet, baseURL, "", nil)
	if gate.status != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp: status = %d, want %d (body: %s)", gate.status, http.StatusMethodNotAllowed, gate.body)
	}
	if allow := gate.header.Get("Allow"); allow != "POST, DELETE" {
		t.Fatalf("GET /mcp: allow header = %q, want %q", allow, "POST, DELETE")
	}

	connect := e2eStackSend(t, http.MethodPost, baseURL, "", e2eStackRequest(t, 1, "initialize", map[string]any{
		"protocolVersion": mcp.ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "stack-e2e", "version": "1.0"},
	})).requireStatus(t, http.StatusOK)
	sessionID := connect.header.Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("initialize must issue a Mcp-Session-Id header through the full stack")
	}
	handshake := e2eStackDecode(t, connect.body)
	if handshake.Result.ProtocolVersion != mcp.ProtocolVersion || handshake.Result.ServerInfo.Name != mcp.ServerName {
		t.Fatalf("handshake mismatch: %+v", handshake.Result)
	}

	listing := e2eStackSend(t, http.MethodPost, baseURL, sessionID, e2eStackRequest(t, 2, "tools/list", nil)).
		requireStatus(t, http.StatusOK)
	assertStackToolNameSet(t, e2eStackDecode(t, listing.body).Result.Tools)

	sections := e2eStackSend(t, http.MethodPost, baseURL, sessionID, e2eStackRequest(t, 3, "tools/call", map[string]any{
		"name": mcp.ToolQueryDocs,
		"arguments": map[string]any{
			"library_id": "stack-docs", "query": "mcp transport",
		},
	})).requireStatus(t, http.StatusOK)
	text := e2eStackDecode(t, sections.body).requireText(t)
	if !strings.Contains(text, "Stack Docs > Overview") || !strings.Contains(text, "mounts the MCP transport") {
		t.Fatalf("query_docs through the stack should return the seeded section:\n%s", text)
	}

	e2eStackSend(t, http.MethodDelete, baseURL, sessionID, nil).
		requireStatus(t, http.StatusNoContent)

	terminated := e2eStackSend(t, http.MethodPost, baseURL, sessionID, e2eStackRequest(t, 4, "tools/list", nil))
	if terminated.status != http.StatusNotFound {
		t.Fatalf("POST after teardown: status = %d, want %d (body: %s)",
			terminated.status, http.StatusNotFound, terminated.body)
	}

	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("graceful shutdown should end Start with nil, got %v", err)
		}
	case <-time.After(e2eStackTimeout):
		t.Fatal("server did not shut down after cancellation")
	}
}
