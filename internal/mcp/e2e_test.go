package mcp

// End-to-end tests: both transports are driven exactly as a real client drives
// them (design D8) — the HTTP transport behind a live net/http server on
// loopback, the stdio transport behind pipes that end in EOF — with the key
// contract that the same conversation on the same seeded database produces
// byte-identical JSON-RPC responses wherever the bytes travel. Transport-unit
// contracts live in http_test.go and stdio_test.go; these tests walk the full
// serve journey (handshake, discovery, tool calls, session teardown, budget,
// error guidance) through each transport.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

const (
	// e2eHTTPTimeout bounds every HTTP exchange so a wedged server fails the
	// test instead of hanging the run.
	e2eHTTPTimeout = 10 * time.Second

	// e2eBudgetMaxChars is small enough to cut the truncation fixture
	// mid-content, and comfortably above the marker length so the packer cuts
	// with the marker instead of dropping the section whole.
	e2eBudgetMaxChars = 120

	// e2eMarkdownOverhead bounds the breadcrumb header the renderer adds on
	// top of the character budget; the budget itself counts content only.
	e2eMarkdownOverhead = 100

	// e2eTruncationTail is content that only survives an untruncated search,
	// so its absence proves exactly where the budget cut.
	e2eTruncationTail = "omega"
)

// startE2EHTTPServer serves the real HTTP transport behind a live net/http
// server, so every exchange crosses a full TCP round trip, and returns the
// base URL to address /mcp against.
func startE2EHTTPServer(t *testing.T, db *storage.DB) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", NewHTTPTransport(db).ServeHTTP)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

// e2eConnectSession completes the initialize handshake on the live server and
// returns the issued session id together with the raw exchange, so the
// full-conversation test can also pin the handshake body.
func e2eConnectSession(t *testing.T, baseURL string) (string, e2eExchange) {
	t.Helper()
	connect := e2ePost(t, baseURL, "", rpcMessage(t, 1, MethodInitialize, map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "e2e-http", "version": "1.0"},
	})).requireStatus(t, http.StatusOK)
	sessionID := connect.header.Get(headerSessionID)
	if sessionID == "" {
		t.Fatalf("initialize must issue a %s header", headerSessionID)
	}
	return sessionID, connect
}

// e2eExchange captures one HTTP exchange with the MCP endpoint.
type e2eExchange struct {
	status int
	header http.Header
	body   []byte
}

func (e e2eExchange) requireStatus(t *testing.T, want int) e2eExchange {
	t.Helper()
	if e.status != want {
		t.Fatalf("status = %d, want %d (body: %s)", e.status, want, e.body)
	}
	return e
}

// e2ePost sends one raw JSON-RPC payload as a compliant Streamable HTTP POST
// from an optional session.
func e2ePost(t *testing.T, baseURL, sessionID string, payload []byte) e2eExchange {
	t.Helper()
	return e2eSend(t, http.MethodPost, baseURL, sessionID, payload)
}

// e2eDelete terminates a session the way a compliant client releases it.
func e2eDelete(t *testing.T, baseURL, sessionID string) e2eExchange {
	t.Helper()
	return e2eSend(t, http.MethodDelete, baseURL, sessionID, nil)
}

func e2eSend(t *testing.T, method, baseURL, sessionID string, payload []byte) e2eExchange {
	t.Helper()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	request, err := http.NewRequest(method, baseURL+"/mcp", body)
	if err != nil {
		t.Fatalf("build %s request: %v", method, err)
	}
	request.Header.Set("Accept", acceptJSON+", "+acceptEventStream)
	if sessionID != "" {
		request.Header.Set(headerSessionID, sessionID)
	}

	client := &http.Client{Timeout: e2eHTTPTimeout}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s /mcp: %v", method, err)
	}
	defer response.Body.Close()
	received, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s response: %v", method, err)
	}
	return e2eExchange{status: response.StatusCode, header: response.Header, body: received}
}

// e2eToolsCall builds one tools/call request for either transport to carry.
func e2eToolsCall(t *testing.T, id int, name string, arguments map[string]any) []byte {
	t.Helper()
	return rpcMessage(t, id, MethodToolsCall, map[string]any{"name": name, "arguments": arguments})
}

// seedTruncationFixture installs one library whose single section is long
// enough for the small budget to cut it mid-content.
func seedTruncationFixture(t *testing.T, db *storage.DB) {
	t.Helper()
	content := strings.Repeat("alpha ", 40) + strings.Repeat(e2eTruncationTail+" ", 40)
	testutil.SeedLibrary(t, db, libraryFixture("budget-docs", "Budget Docs", "1.0",
		"Content long enough to overflow a small budget", true, "fixture"))
	testutil.SeedSection(t, db, sectionFixture("budget-docs", "Long Section",
		"Budget Docs > Long Section", content))
}

func TestE2E_HTTPServeFullConversation(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)
	baseURL := startE2EHTTPServer(t, db)

	sessionID, connect := e2eConnectSession(t, baseURL)
	handshake := decodeHandshake(t, requireSuccess(t, decodeResponse(t, connect.body)))
	if handshake.ProtocolVersion != ProtocolVersion || handshake.ServerInfo.Name != ServerName {
		t.Fatalf("handshake mismatch: %+v", handshake)
	}

	accepted := e2ePost(t, baseURL, sessionID, rpcMessage(t, nil, MethodInitialized, nil)).
		requireStatus(t, http.StatusAccepted)
	if len(accepted.body) != 0 {
		t.Fatalf("the initialized notification must not carry a JSON-RPC reply, body: %s", accepted.body)
	}

	listing := e2ePost(t, baseURL, sessionID, rpcMessage(t, 2, MethodToolsList, nil)).
		requireStatus(t, http.StatusOK)
	var tools toolsListResult
	if err := json.Unmarshal(requireSuccess(t, decodeResponse(t, listing.body)), &tools); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(tools.Tools) != 2 || tools.Tools[0].Name != ToolSearchLibraries || tools.Tools[1].Name != ToolQueryDocs {
		t.Fatalf("tools/list = %+v, want exactly %s then %s", tools.Tools, ToolSearchLibraries, ToolQueryDocs)
	}

	catalog := contentText(t, requireSuccess(t, decodeResponse(t, e2ePost(t, baseURL, sessionID,
		e2eToolsCall(t, 3, ToolSearchLibraries, map[string]any{})).body)))
	if !strings.Contains(catalog, "## vue-3 — Vue.js (3.5)") {
		t.Fatalf("search_libraries should list the seeded library:\n%s", catalog)
	}

	sections := contentText(t, requireSuccess(t, decodeResponse(t, e2ePost(t, baseURL, sessionID,
		e2eToolsCall(t, 4, ToolQueryDocs, map[string]any{
			"library_id": "vue-3", "query": "watchEffect",
		})).body)))
	if !strings.Contains(sections, "Reactivity > Watchers") || !strings.Contains(sections, "watchEffect") {
		t.Fatalf("query_docs should return the seeded section with breadcrumb and content:\n%s", sections)
	}

	e2eDelete(t, baseURL, sessionID).requireStatus(t, http.StatusNoContent)

	rejected := e2ePost(t, baseURL, sessionID, rpcMessage(t, 5, MethodToolsList, nil)).
		requireStatus(t, http.StatusNotFound)
	var httpErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rejected.body, &httpErr); err != nil {
		t.Fatalf("decode termination rejection %q: %v", rejected.body, err)
	}
	if !strings.Contains(httpErr.Error, "session") || !strings.Contains(httpErr.Error, "initialize") {
		t.Fatalf("a terminated session must be rejected with guidance to reconnect: %q", httpErr.Error)
	}

	// Replaying the teardown itself is equally rejected.
	e2eDelete(t, baseURL, sessionID).requireStatus(t, http.StatusNotFound)
}

func TestE2E_HTTPServeBudgetEnforcement(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedTruncationFixture(t, db)
	baseURL := startE2EHTTPServer(t, db)
	sessionID, _ := e2eConnectSession(t, baseURL)

	truncated := e2ePost(t, baseURL, sessionID, e2eToolsCall(t, 2, ToolQueryDocs, map[string]any{
		"library_id": "budget-docs", "query": "alpha", "max_chars": e2eBudgetMaxChars,
	})).requireStatus(t, http.StatusOK)
	text := contentText(t, requireSuccess(t, decodeResponse(t, truncated.body)))
	if !strings.HasSuffix(text, core.TruncationMarker) {
		t.Fatalf("a small max_chars must truncate the response, got:\n%s", text)
	}
	if strings.Contains(text, e2eTruncationTail) {
		t.Fatalf("the truncated response must cut before the tail content:\n%s", text)
	}
	if len(text) > e2eBudgetMaxChars+e2eMarkdownOverhead {
		t.Fatalf("rendered text of %d chars exceeds the %d-char budget even with Markdown overhead",
			len(text), e2eBudgetMaxChars)
	}

	// The default budget returns the section whole, proving the smaller
	// budget — not the fixture — caused the truncation above.
	full := e2ePost(t, baseURL, sessionID, e2eToolsCall(t, 3, ToolQueryDocs, map[string]any{
		"library_id": "budget-docs", "query": "alpha",
	})).requireStatus(t, http.StatusOK)
	fullText := contentText(t, requireSuccess(t, decodeResponse(t, full.body)))
	if !strings.Contains(fullText, e2eTruncationTail) || strings.HasSuffix(fullText, core.TruncationMarker) {
		t.Fatalf("the default budget must return the section whole:\n%s", fullText)
	}
}

func TestE2E_HTTPServeUnknownLibraryErrorContract(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)
	baseURL := startE2EHTTPServer(t, db)
	sessionID, _ := e2eConnectSession(t, baseURL)

	// A JSON-RPC error rides inside a successful HTTP exchange; the error
	// contract itself is what must guide the client to discovery.
	response := e2ePost(t, baseURL, sessionID, e2eToolsCall(t, 2, ToolQueryDocs, map[string]any{
		"library_id": "ghost-library", "query": "anything",
	})).requireStatus(t, http.StatusOK)
	rpcErr := requireRPCError(t, decodeResponse(t, response.body), codeInvalidParams)
	if !strings.Contains(rpcErr.Message, ToolSearchLibraries) {
		t.Fatalf("the error should point the client at search_libraries: %q", rpcErr.Message)
	}

	// The failed call leaves the session and endpoint healthy.
	after := e2ePost(t, baseURL, sessionID, e2eToolsCall(t, 3, ToolSearchLibraries, map[string]any{})).
		requireStatus(t, http.StatusOK)
	catalog := contentText(t, requireSuccess(t, decodeResponse(t, after.body)))
	if !strings.Contains(catalog, "vue-3") {
		t.Fatalf("discovery should keep working after a tool error:\n%s", catalog)
	}
}

// e2eStdioPipe scripts the client side of a complete stdio session: the
// requests are written into the input pipe in one background pass and stdin is
// closed (the EOF that ends the serve loop), while the test reads each
// response line as the transport flushes it. stderr is captured so tests can
// prove that stdout alone carries responses.
type e2eStdioPipe struct {
	t            *testing.T
	input        *io.PipeWriter
	output       *bufio.Reader
	outputWriter *io.PipeWriter
	stderr       *bytes.Buffer
	feedDone     <-chan error
	runDone      <-chan error

	guard    sync.Mutex
	stopped  bool
	runErr   error
	feedErr  error
	fedLines bool
}

// startE2EStdioPipe runs the transport with the same handler a live client
// would reach, wired to in-memory pipes instead of process descriptors.
func startE2EStdioPipe(t *testing.T, handler *Handler) *e2eStdioPipe {
	t.Helper()

	inputReader, input := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	stderr := &bytes.Buffer{}
	transport := newStdioTransport(handler, inputReader, outputWriter, stderr)
	runDone := make(chan error, 1)
	go func() { runDone <- transport.Run(context.Background()) }()

	session := &e2eStdioPipe{
		t:            t,
		input:        input,
		output:       bufio.NewReader(outputReader),
		outputWriter: outputWriter,
		stderr:       stderr,
		runDone:      runDone,
	}
	t.Cleanup(func() { _ = session.finish() })
	return session
}

// feed writes every request line in one background pass and closes stdin, so
// the conversation drains while the test reads responses. Writing concurrently
// is what keeps io.Pipe's unbuffered frame exchange from deadlocking: the
// transport blocks writing each response until the test reads it.
func (s *e2eStdioPipe) feed(lines ...string) {
	s.t.Helper()
	feedDone := make(chan error, 1)
	go func() {
		for _, line := range lines {
			if _, err := s.input.Write([]byte(line + "\n")); err != nil {
				feedDone <- fmt.Errorf("write request %s: %w", line, err)
				return
			}
		}
		_ = s.input.Close()
		feedDone <- nil
	}()
	s.feedDone = feedDone
	s.fedLines = true
}

func (s *e2eStdioPipe) nextResponseLine() string {
	s.t.Helper()
	line, err := s.output.ReadString('\n')
	if err != nil {
		s.t.Fatalf("read response line: %v", err)
	}
	return strings.TrimSuffix(line, "\n")
}

func (s *e2eStdioPipe) nextResponse() decodedResponse {
	return decodeResponse(s.t, []byte(s.nextResponseLine()))
}

// finish tears the session down. The output close first frees a transport
// blocked writing to a reader a failed test stopped serving; the feed is
// awaited because draining every expected response guarantees its remaining
// writes are consumable; the stdin close delivers the EOF. Idempotent so
// cleanup can always run it.
func (s *e2eStdioPipe) finish() error {
	s.guard.Lock()
	defer s.guard.Unlock()
	if s.stopped {
		return s.runErr
	}
	s.stopped = true

	_ = s.outputWriter.Close()
	if s.fedLines {
		select {
		case err := <-s.feedDone:
			s.feedErr = err
		case <-time.After(sessionDrainTimeout):
			s.t.Errorf("request feed did not complete within %s", sessionDrainTimeout)
		}
		if s.feedErr != nil {
			s.t.Errorf("request feed failed: %v", s.feedErr)
		}
	}
	_ = s.input.Close()
	select {
	case s.runErr = <-s.runDone:
	case <-time.After(sessionDrainTimeout):
		s.t.Errorf("stdio transport did not finish within %s", sessionDrainTimeout)
	}
	return s.runErr
}

func TestE2E_StdioPipeFullConversation(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	rig := startE2EStdioPipe(t, handler)

	rig.feed(
		string(rpcMessage(t, 1, MethodInitialize, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "e2e-stdio", "version": "1.0"},
		})),
		string(rpcMessage(t, nil, MethodInitialized, nil)),
		string(rpcMessage(t, 2, MethodToolsList, nil)),
		string(e2eToolsCall(t, 3, ToolSearchLibraries, map[string]any{})),
		string(e2eToolsCall(t, 4, ToolQueryDocs, map[string]any{
			"library_id": "vue-3", "query": "watchEffect",
		})),
	)

	// The notification is silent, so exactly one response line follows each
	// request that carries an id, in request order.
	handshake := decodeHandshake(t, requireSuccess(t, rig.nextResponse()))
	if handshake.ProtocolVersion != ProtocolVersion || handshake.ServerInfo.Name != ServerName {
		t.Fatalf("handshake mismatch: %+v", handshake)
	}

	listing := rig.nextResponse()
	if got := string(listing.ID); got != "2" {
		t.Fatalf("tools/list response id = %s, want 2 (a notification must produce no line)", got)
	}
	var tools toolsListResult
	if err := json.Unmarshal(requireSuccess(t, listing), &tools); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(tools.Tools) != 2 || tools.Tools[0].Name != ToolSearchLibraries || tools.Tools[1].Name != ToolQueryDocs {
		t.Fatalf("tools/list = %+v, want exactly %s then %s", tools.Tools, ToolSearchLibraries, ToolQueryDocs)
	}

	catalog := contentText(t, requireSuccess(t, rig.nextResponse()))
	if !strings.Contains(catalog, "vue-3") {
		t.Fatalf("search_libraries should list the seeded library:\n%s", catalog)
	}

	sections := contentText(t, requireSuccess(t, rig.nextResponse()))
	if !strings.Contains(sections, "Reactivity > Watchers") || !strings.Contains(sections, "watchEffect") {
		t.Fatalf("query_docs should return the seeded section with breadcrumb and content:\n%s", sections)
	}

	if err := rig.finish(); err != nil {
		t.Fatalf("stdin EOF must end the session gracefully, got %v", err)
	}
	if diagnostics := rig.stderr.String(); diagnostics != "" {
		t.Errorf("stdout carries responses only, stderr must stay silent:\n%s", diagnostics)
	}
}

func TestE2E_StdioPipeBudgetEnforcement(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedTruncationFixture(t, db)
	rig := startE2EStdioPipe(t, NewHandler(db))

	rig.feed(string(e2eToolsCall(t, 1, ToolQueryDocs, map[string]any{
		"library_id": "budget-docs", "query": "alpha", "max_chars": e2eBudgetMaxChars,
	})))
	text := contentText(t, requireSuccess(t, rig.nextResponse()))
	if !strings.HasSuffix(text, core.TruncationMarker) {
		t.Fatalf("a small max_chars must truncate the response, got:\n%s", text)
	}
	if strings.Contains(text, e2eTruncationTail) {
		t.Fatalf("the truncated response must cut before the tail content:\n%s", text)
	}
	if len(text) > e2eBudgetMaxChars+e2eMarkdownOverhead {
		t.Fatalf("rendered text of %d chars exceeds the %d-char budget even with Markdown overhead",
			len(text), e2eBudgetMaxChars)
	}

	if err := rig.finish(); err != nil {
		t.Fatalf("stdin EOF must end the session gracefully, got %v", err)
	}
	if diagnostics := rig.stderr.String(); diagnostics != "" {
		t.Errorf("stdout carries responses only, stderr must stay silent:\n%s", diagnostics)
	}
}

func TestE2E_StdioPipeUnknownLibraryErrorContract(t *testing.T) {
	handler, _ := withCatalogFixture(t)
	rig := startE2EStdioPipe(t, handler)

	rig.feed(
		string(e2eToolsCall(t, 1, ToolQueryDocs, map[string]any{
			"library_id": "ghost-library", "query": "anything",
		})),
		string(rpcMessage(t, 2, MethodToolsList, nil)),
	)

	rpcErr := requireRPCError(t, rig.nextResponse(), codeInvalidParams)
	if !strings.Contains(rpcErr.Message, ToolSearchLibraries) {
		t.Fatalf("the error should point the client at search_libraries: %q", rpcErr.Message)
	}

	// The error must not desync the line protocol: the session answers the
	// very next request normally.
	after := rig.nextResponse()
	if got := string(after.ID); got != "2" {
		t.Fatalf("response after the error carries id %s, want 2", got)
	}
	var tools toolsListResult
	if err := json.Unmarshal(requireSuccess(t, after), &tools); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(tools.Tools) != 2 || tools.Tools[0].Name != ToolSearchLibraries {
		t.Fatalf("discovery should keep working after a tool error: %+v", tools.Tools)
	}

	if err := rig.finish(); err != nil {
		t.Fatalf("stdin EOF must end the session gracefully, got %v", err)
	}
}

// TestE2E_HTTPAndStdioResponsesAreByteIdentical is the transport-parity e2e:
// the identical conversation over one seeded database crosses both a live HTTP
// server and a stdio pipe, and every JSON-RPC response must match byte for
// byte — the transports may frame the bytes (status codes, TCP, newlines) but
// never rewrite them. The recorder-level version of this contract lives in
// stdio_test.go; this one additionally pins whatever net/http does to the
// bytes on the wire.
func TestE2E_HTTPAndStdioResponsesAreByteIdentical(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	seedCatalogFixture(t, db)

	baseURL := startE2EHTTPServer(t, db)
	session := startStdioSession(t, context.Background(), NewHandler(db))

	steps := []struct {
		name           string
		payload        []byte
		wantStatus     int
		expectResponse bool
	}{
		{"initialize", rpcMessage(t, 1, MethodInitialize, map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "parity", "version": "1.0"},
		}), http.StatusOK, true},
		{"initialized notification", rpcMessage(t, nil, MethodInitialized, nil), http.StatusAccepted, false},
		{"tools/list", rpcMessage(t, 2, MethodToolsList, nil), http.StatusOK, true},
		{"search_libraries call", e2eToolsCall(t, 3, ToolSearchLibraries, map[string]any{}), http.StatusOK, true},
		{"query_docs call", e2eToolsCall(t, 4, ToolQueryDocs, map[string]any{
			"library_id": "vue-3", "query": "watchEffect",
		}), http.StatusOK, true},
		{"query_docs on an unknown library", e2eToolsCall(t, 5, ToolQueryDocs, map[string]any{
			"library_id": "ghost", "query": "anything",
		}), http.StatusOK, true},
	}

	httpSession := ""
	for _, step := range steps {
		exchange := e2ePost(t, baseURL, httpSession, step.payload).requireStatus(t, step.wantStatus)
		if issued := exchange.header.Get(headerSessionID); issued != "" {
			httpSession = issued
		}

		session.sendRequest(step.payload)
		if !step.expectResponse {
			// Neither transport answers a notification; the next compared
			// response would surface any stray stdio or HTTP body.
			if len(exchange.body) != 0 {
				t.Fatalf("%s: the HTTP transport answered a notification with a body: %s", step.name, exchange.body)
			}
			continue
		}
		if stdioLine, httpBody := session.nextRawResponse(), string(exchange.body); stdioLine != httpBody {
			t.Fatalf("%s: transports diverge\nstdio: %s\nhttp:  %s", step.name, stdioLine, httpBody)
		}
	}

	if err := session.finish(); err != nil {
		t.Fatalf("session should end gracefully, got %v", err)
	}
}
