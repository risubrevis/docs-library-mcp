package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// The stdio transport is driven exactly as an MCP harness drives it: JSON-RPC
// request lines in, response lines out, nothing else on stdout. The session
// helper scripts the client side over in-memory pipes.

const (
	// sessionDrainTimeout bounds how long the transport may take to report
	// its final Run result after the session is ended.
	sessionDrainTimeout = 5 * time.Second

	// cancelStopTimeout keeps the cancellation test honest: the input pipe
	// stays open, so only the context can end the loop within this window.
	cancelStopTimeout = 2 * time.Second
)

type stdioSession struct {
	t            *testing.T
	input        *io.PipeWriter
	output       *bufio.Reader
	outputWriter *io.PipeWriter
	done         <-chan error

	guard  sync.Mutex
	ended  bool
	runErr error
}

// startStdioSession wires the transport to in-memory pipes and runs it in the
// background, so tests script the client side: each request produces either
// zero responses (notifications) or exactly one, read synchronously.
func startStdioSession(t *testing.T, ctx context.Context, handler *Handler) *stdioSession {
	t.Helper()

	inputReader, input := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	transport := newStdioTransport(handler, inputReader, outputWriter, io.Discard)
	done := make(chan error, 1)
	go func() { done <- transport.Run(ctx) }()

	session := &stdioSession{
		t:            t,
		input:        input,
		output:       bufio.NewReader(outputReader),
		outputWriter: outputWriter,
		done:         done,
	}
	t.Cleanup(func() { _ = session.finish() })
	return session
}

func (s *stdioSession) sendRequest(raw []byte) {
	s.t.Helper()
	if _, err := s.input.Write(append(raw, '\n')); err != nil {
		s.t.Fatalf("send request %s: %v", raw, err)
	}
}

func (s *stdioSession) nextResponse() decodedResponse {
	return decodeResponse(s.t, []byte(s.nextRawResponse()))
}

// nextRawResponse reads exactly one stdout line, which only completes when
// the transport flushed the frame delimiter after it.
func (s *stdioSession) nextRawResponse() string {
	s.t.Helper()
	line, err := s.output.ReadString('\n')
	if err != nil {
		s.t.Fatalf("read response line: %v", err)
	}
	return strings.TrimSuffix(line, "\n")
}

// stop awaits the transport's Run result without closing the streams, which
// is how the cancellation test proves the context alone ended the session.
func (s *stdioSession) stop(timeout time.Duration) error {
	s.guard.Lock()
	defer s.guard.Unlock()
	if !s.ended {
		select {
		case s.runErr = <-s.done:
		case <-time.After(timeout):
			s.t.Errorf("stdio transport did not stop within %s", timeout)
		}
		s.ended = true
	}
	return s.runErr
}

// finish ends the session for real: the output closes first so a transport
// blocked writing to a reader that a failed test stopped serving is freed,
// then the input close delivers the EOF the loop needs to end.
func (s *stdioSession) finish() error {
	_ = s.outputWriter.Close()
	_ = s.input.Close()
	return s.stop(sessionDrainTimeout)
}

func TestStdioConversationServesHandshakeAndBothTools(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	session := startStdioSession(t, context.Background(), handler)

	session.sendRequest(rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "stdio-client", "version": "1.0"},
	}))
	handshake := decodeHandshake(t, requireSuccess(t, session.nextResponse()))
	if handshake.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocolVersion = %q, want %q", handshake.ProtocolVersion, ProtocolVersion)
	}
	if handshake.Capabilities.Tools == nil {
		t.Error("capabilities must advertise tool support")
	}
	if handshake.ServerInfo.Name != ServerName {
		t.Fatalf("serverInfo name = %q, want %q", handshake.ServerInfo.Name, ServerName)
	}

	// The handshake completes with a notification that must not add a stdout
	// line; the tools/list response read next proves the order.
	session.sendRequest(rpcMessage(t, nil, MethodInitialized, nil))

	session.sendRequest(rpcMessage(t, 2, MethodToolsList, nil))
	var listing toolsListResult
	if err := json.Unmarshal(requireSuccess(t, session.nextResponse()), &listing); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(listing.Tools) != 2 {
		t.Fatalf("tools count = %d, want exactly 2", len(listing.Tools))
	}
	if listing.Tools[0].Name != ToolSearchLibraries || listing.Tools[1].Name != ToolQueryDocs {
		t.Fatalf("tool names = [%s %s], want [%s %s]",
			listing.Tools[0].Name, listing.Tools[1].Name, ToolSearchLibraries, ToolQueryDocs)
	}

	session.sendRequest(rpcMessage(t, 3, MethodToolsCall, map[string]any{
		"name": ToolSearchLibraries, "arguments": map[string]any{}},
	))
	catalog := contentText(t, requireSuccess(t, session.nextResponse()))
	if !strings.Contains(catalog, "vue-3") {
		t.Fatalf("search_libraries should list the seeded library:\n%s", catalog)
	}

	session.sendRequest(rpcMessage(t, 4, MethodToolsCall, map[string]any{
		"name":      ToolQueryDocs,
		"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
	}))
	sections := contentText(t, requireSuccess(t, session.nextResponse()))
	if !strings.Contains(sections, "## Reactivity > Watchers") || !strings.Contains(sections, "*section_id:") {
		t.Fatalf("query_docs should return Markdown with breadcrumb and section_id:\n%s", sections)
	}

	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully after EOF, got %v", err)
	}
}

func TestStdioUnknownMethodReturnsErrorResponse(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	session := startStdioSession(t, context.Background(), handler)

	session.sendRequest([]byte(`{"jsonrpc":"2.0","id":7,"method":"resources/list"}`))
	response := session.nextResponse()
	rpcErr := requireRPCError(t, response, codeMethodNotFound)
	if !strings.Contains(rpcErr.Message, "resources/list") {
		t.Fatalf("error should name the unknown method: %q", rpcErr.Message)
	}
	if string(response.ID) != "7" {
		t.Fatalf("response id = %s, want the request id 7", response.ID)
	}

	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}

func TestStdioMalformedJSONReturnsParseErrorWithoutKillingTheSession(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	session := startStdioSession(t, context.Background(), handler)

	session.sendRequest([]byte(`{"jsonrpc":"2.0","id":`))
	response := session.nextResponse()
	requireRPCError(t, response, codeParseError)
	if string(response.ID) != "null" {
		t.Fatalf("parse error id = %s, want null (no id survived the broken message)", response.ID)
	}

	// The malformed line must not poison the session: the next request is
	// still answered.
	session.sendRequest(rpcMessage(t, 2, MethodToolsList, nil))
	requireSuccess(t, session.nextResponse())

	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}

func TestStdioNotificationWritesNothingToStdout(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	session := startStdioSession(t, context.Background(), handler)

	session.sendRequest(rpcMessage(t, nil, MethodInitialized, nil))

	// The probe lands after the notification; if the notification provoked a
	// stdout line, the response read below would carry its id instead of the
	// probe's.
	session.sendRequest(rpcMessage(t, 42, "ping", nil))
	response := session.nextResponse()
	if string(response.ID) != "42" {
		t.Fatalf("first stdout line served id %s, want only the probe '42'", response.ID)
	}
	requireRPCError(t, response, codeMethodNotFound)

	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}

func TestStdioEOFEndsTheSessionGracefully(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	session := startStdioSession(t, context.Background(), handler)

	session.sendRequest(rpcMessage(t, 1, MethodToolsList, nil))
	requireSuccess(t, session.nextResponse())

	if err := session.finish(); err != nil {
		t.Fatalf("stdin EOF should end the session with a nil error, got %v", err)
	}
}

func TestStdioContextCancellationStopsTheSessionGracefully(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session := startStdioSession(t, ctx, handler)

	session.sendRequest(rpcMessage(t, 1, MethodToolsList, nil))
	requireSuccess(t, session.nextResponse())

	// The input pipe stays open, so only the cancellation can end the loop.
	cancel()
	if err := session.stop(cancelStopTimeout); err != nil {
		t.Fatalf("cancellation should end the session with a nil error, got %v", err)
	}
}

func TestStdioResponsesMatchTheProtocolHandlerByteForByte(t *testing.T) {
	handler, _ := withCatalogFixture(t)

	lines := []string{
		string(rpcMessage(t, 1, MethodInitialize, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "parity-client", "version": "1.0"},
		})),
		string(rpcMessage(t, nil, MethodInitialized, nil)),
		string(rpcMessage(t, 2, MethodToolsList, nil)),
		string(rpcMessage(t, 3, MethodToolsCall, map[string]any{
			"name": ToolSearchLibraries, "arguments": map[string]any{}},
		)),
		string(rpcMessage(t, 4, MethodToolsCall, map[string]any{
			"name":      ToolQueryDocs,
			"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
		})),
		string(rpcMessage(t, 5, MethodToolsCall, map[string]any{
			"name":      ToolQueryDocs,
			"arguments": map[string]any{"library_id": "ghost", "query": "anything"},
		})),
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":`,
		`{"jsonrpc":"2.0","method":"notifications/whatever"}`,
	}

	// Design D8 pins both transports to Handler.Handle, so a stdio session
	// replaying the same line sequence must emit the protocol layer's bytes
	// verbatim: one line per response, none for notifications. Task 5.7
	// extends this parity matrix once the live HTTP endpoint (5.4) exists.
	responses := make([][]byte, len(lines))
	for i, line := range lines {
		response, err := handler.Handle(context.Background(), []byte(line))
		if err != nil {
			t.Fatalf("protocol layer rejected line %d: %v", i, err)
		}
		responses[i] = response
	}

	session := startStdioSession(t, context.Background(), handler)
	for i, line := range lines {
		session.sendRequest([]byte(line))
		if responses[i] == nil {
			continue
		}
		if got := session.nextRawResponse(); got != string(responses[i]) {
			t.Fatalf("stdio response for line %d diverges\nstdio:   %s\nhandler: %s", i, got, responses[i])
		}
	}
	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}

// TestStdioAndHTTPTransportsProduceIdenticalResponses is the transport-parity
// contract: with the identical conversation replayed over both transports on
// the same seeded database, every JSON-RPC response body the HTTP transport
// writes must match the stdio line byte for byte, and neither transport may
// answer a notification.
func TestStdioAndHTTPTransportsProduceIdenticalResponses(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)

	httpTransport := NewHTTPTransport(db)
	session := startStdioSession(t, context.Background(), NewHandler(db))

	steps := []struct {
		name           string
		line           string
		wantHTTPStatus int
	}{
		{"initialize", string(rpcMessage(t, 1, MethodInitialize, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "parity-client", "version": "1.0"},
		})), http.StatusOK},
		{"initialized notification", string(rpcMessage(t, nil, MethodInitialized, nil)), http.StatusAccepted},
		{"tools/list", string(rpcMessage(t, 2, MethodToolsList, nil)), http.StatusOK},
		{"search_libraries call", string(rpcMessage(t, 3, MethodToolsCall, map[string]any{
			"name": ToolSearchLibraries, "arguments": map[string]any{}},
		)), http.StatusOK},
		{"query_docs call", string(rpcMessage(t, 4, MethodToolsCall, map[string]any{
			"name":      ToolQueryDocs,
			"arguments": map[string]any{"library_id": "vue-3", "query": "watchEffect"},
		})), http.StatusOK},
		{"query_docs on an unknown library", string(rpcMessage(t, 5, MethodToolsCall, map[string]any{
			"name":      ToolQueryDocs,
			"arguments": map[string]any{"library_id": "ghost", "query": "anything"},
		})), http.StatusOK},
		{"unknown method", `{"jsonrpc":"2.0","id":6,"method":"resources/list"}`, http.StatusOK},
		{"malformed json", `{"jsonrpc":"2.0","id":`, http.StatusOK},
		{"unknown notification", `{"jsonrpc":"2.0","method":"notifications/whatever"}`, http.StatusAccepted},
	}

	sessionID := ""
	for _, step := range steps {
		recorder := postMCP(t, httpTransport, sessionID, []byte(step.line))
		if issued := recorder.Header().Get(headerSessionID); issued != "" {
			sessionID = issued
		}
		if recorder.Code != step.wantHTTPStatus {
			t.Fatalf("%s: HTTP status = %d, want %d (body %s)", step.name, recorder.Code, step.wantHTTPStatus, recorder.Body.String())
		}

		session.sendRequest([]byte(step.line))
		if step.wantHTTPStatus == http.StatusAccepted {
			// Neither transport answers a notification; the next compared
			// response would surface a stray stdio line.
			continue
		}
		if got := session.nextRawResponse(); got != recorder.Body.String() {
			t.Fatalf("%s: transports diverge\nstdio: %s\nhttp:  %s", step.name, got, recorder.Body.String())
		}
	}
	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}
