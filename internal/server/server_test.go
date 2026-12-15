package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/mcp"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

const (
	// Structural vite-index markers: a module script boots the SPA and the app
	// root div mounts it. Both survive cosmetic rewrites (titles, app name).
	embeddedIndexMarker = `<script type="module"`
	spaAppMarker        = `<div id="app">`
)

func newTestServer() *Server {
	return newStubServer("127.0.0.1:0")
}

// request runs a request through the fully wrapped handler, middleware
// included, and returns the recorded response. The Host is normalized to the
// loopback address the middleware chain allowlists, exactly as a real client
// addressing the configured bind reaches the server; security_test.go drives
// foreign Host headers explicitly.
func request(t *testing.T, srv *Server, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	r.Host = "127.0.0.1"
	recorder := httptest.NewRecorder()
	srv.httpd.Handler.ServeHTTP(recorder, r)
	return recorder
}

func bufferLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}

func assertJSONError(t *testing.T, recorder *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if recorder.Code != status {
		t.Errorf("status = %d, want %d", recorder.Code, status)
	}
	wantType := "application/json; charset=utf-8"
	if got := recorder.Header().Get("Content-Type"); got != wantType {
		t.Errorf("content type = %q, want %q", got, wantType)
	}
	// The writer behind the shape lives in internal/api; decoding an
	// anonymous shape keeps this assertion independent of that package.
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	if body.Error != message {
		t.Errorf("error = %q, want %q", body.Error, message)
	}
}

func TestRootServesEmbeddedIndex(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	wantType := "text/html; charset=utf-8"
	if got := recorder.Header().Get("Content-Type"); got != wantType {
		t.Errorf("content type = %q, want %q", got, wantType)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, embeddedIndexMarker) || !strings.Contains(body, spaAppMarker) {
		t.Errorf("index response missing placeholder markers, body:\n%s", body)
	}
}

func TestUnknownSPARouteFallsBackToIndex(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodGet, "/foo/bar", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), spaAppMarker) {
		t.Errorf("fallback should serve the index, body:\n%s", recorder.Body.String())
	}
}

func TestReservedAPIRespondsNotImplemented(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodGet, "/api/libraries", nil))
	assertJSONError(t, recorder, http.StatusNotImplemented, "not implemented")
}

func TestUnknownAPIPathRespondsNotFound(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"unknown get", http.MethodGet, "/api/foo"},
		{"api root", http.MethodGet, "/api"},
		{"trailing slash", http.MethodGet, "/api/libraries/"},
		{"unknown post", http.MethodPost, "/api/foo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := request(t, newTestServer(), httptest.NewRequest(tc.method, tc.path, nil))
			assertJSONError(t, recorder, http.StatusNotFound, "not found")
		})
	}
}

func TestMCPRouteGatesMethods(t *testing.T) {
	srv := newTestServer()

	t.Run("get is rejected with allow header", func(t *testing.T) {
		recorder := request(t, srv, httptest.NewRequest(http.MethodGet, "/mcp", nil))
		assertJSONError(t, recorder, http.StatusMethodNotAllowed, "method not allowed")
		if got := recorder.Header().Get("Allow"); got != "POST, DELETE" {
			t.Errorf("allow header = %q, want %q", got, "POST, DELETE")
		}
	})
	t.Run("post is reserved", func(t *testing.T) {
		recorder := request(t, srv, httptest.NewRequest(http.MethodPost, "/mcp", nil))
		assertJSONError(t, recorder, http.StatusNotImplemented, "not implemented")
	})
	t.Run("delete is reserved", func(t *testing.T) {
		recorder := request(t, srv, httptest.NewRequest(http.MethodDelete, "/mcp", nil))
		assertJSONError(t, recorder, http.StatusNotImplemented, "not implemented")
	})
}

// With a database open, the real Streamable HTTP transport takes /mcp:
// initialize answers with a session header and the negotiated protocol
// version, while the method gate keeps non-transport verbs out.
func TestMCPRouteServesStreamableHTTP(t *testing.T) {
	srv := New("127.0.0.1:0", testutil.NewMemoryDB(t))

	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":%q}}`, mcp.ProtocolVersion)
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Accept", "application/json, text/event-stream")
	recorder := request(t, srv, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("initialize status = %d, want %d (body: %s)", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	if recorder.Header().Get("Mcp-Session-Id") == "" {
		t.Error("initialize must issue a Mcp-Session-Id header")
	}
	var handshake struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &handshake); err != nil {
		t.Fatalf("decode initialize response %q: %v", recorder.Body.String(), err)
	}
	if handshake.Result.ProtocolVersion != mcp.ProtocolVersion {
		t.Errorf("negotiated protocolVersion = %q, want %q", handshake.Result.ProtocolVersion, mcp.ProtocolVersion)
	}

	t.Run("get is still rejected by the transport", func(t *testing.T) {
		recorder := request(t, srv, httptest.NewRequest(http.MethodGet, "/mcp", nil))
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
		}
		if got := recorder.Header().Get("Allow"); got != "POST, DELETE" {
			t.Errorf("allow header = %q, want %q", got, "POST, DELETE")
		}
	})
}

func TestSPARouteRejectsNonGETMethods(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodPost, "/some/page", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if got := recorder.Header().Get("Allow"); got != "GET, HEAD" {
		t.Errorf("allow header = %q, want %q", got, "GET, HEAD")
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := recoveryMiddleware(bufferLogger(buf), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panicking", nil))

	assertJSONError(t, recorder, http.StatusInternalServerError, "internal server error")

	logged := buf.String()
	for _, want := range []string{"http handler panic", "boom", "stack"} {
		if !strings.Contains(logged, want) {
			t.Errorf("panic log missing %q:\n%s", want, logged)
		}
	}
}

func TestLoggingMiddleware(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := loggingMiddleware(bufferLogger(buf), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/some/path", nil))

	if recorder.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusCreated)
	}
	logged := buf.String()
	for _, want := range []string{"method=POST", "path=/some/path", "status=201", "duration_ms="} {
		if !strings.Contains(logged, want) {
			t.Errorf("access log missing %q:\n%s", want, logged)
		}
	}
}

func TestLoggingMiddlewareDefaultsToStatusOK(t *testing.T) {
	buf := &bytes.Buffer{}
	handler := loggingMiddleware(bufferLogger(buf), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("implicit 200"))
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if !strings.Contains(buf.String(), "status=200") {
		t.Errorf("access log should record the implicit 200:\n%s", buf.String())
	}
}
