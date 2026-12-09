package server

// Focused tests for the request-integrity guards (security.go): the Host
// allowlist against DNS rebinding, the /api and /mcp cross-site write gates,
// and the defensive response headers. Guard behavior is asserted at the
// middleware level with each guard in isolation; integration cases at the
// end pin the chain wiring built in server.go.

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// guardNext is the terminal handler the guards protect: it answers 200 so a
// test can assert the guard let the request through.
func guardNext() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

// driveHostGuard runs one request, carrying requestHost, through a guard
// whose allowlist derives from listenAddr. The buffer captures guard logs.
func driveHostGuard(t *testing.T, listenAddr, requestHost string) (*httptest.ResponseRecorder, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	handler := hostGuardMiddleware(newHostAllowlist(listenAddr), bufferLogger(logs), guardNext())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = requestHost
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder, logs
}

func TestHostGuardMiddleware(t *testing.T) {
	tests := []struct {
		name        string
		listenAddr  string
		requestHost string
		wantAllowed bool
	}{
		// Loopback literals are always accepted, with or without a port,
		// in both IPv6 bracket spellings, and case-insensitively.
		{"configured loopback", "127.0.0.1:8765", "127.0.0.1", true},
		{"loopback with port", "127.0.0.1:8765", "127.0.0.1:8765", true},
		{"localhost", "127.0.0.1:8765", "localhost", true},
		{"localhost with port", "127.0.0.1:8765", "localhost:8765", true},
		{"localhost case-folded", "127.0.0.1:8765", "LOCALHOST", true},
		{"ipv6 bracketed", "[::1]:8765", "[::1]", true},
		{"ipv6 bracketed with port", "[::1]:8765", "[::1]:9999", true},
		{"ipv6 unbracketed header", "[::1]:8765", "::1", true},
		{"rebound host", "127.0.0.1:8765", "attacker.example", false},
		{"rebound host with port", "127.0.0.1:8765", "attacker.example:8080", false},
		// 127.0.0.2 is not one of the allowlisted loopback literals; the
		// check fails closed on unexpected host spellings.
		{"other loopback octet fails closed", "127.0.0.1:8765", "127.0.0.2", false},
		{"wildcard literal fails closed", "127.0.0.1:8765", "0.0.0.0", false},

		// Wildcard bind: only loopback hosts pass. This is the documented
		// tradeoff — a LAN browser addressing the wildcard-bound server is
		// refused, because no arbitrary Host header can be trusted.
		{"host-less wildcard accepts loopback", ":8765", "127.0.0.1", true},
		{"host-less wildcard accepts localhost", ":8765", "localhost", true},
		{"host-less wildcard refuses arbitrary host", ":8765", "192.168.1.10", false},
		{"all-interfaces wildcard refuses lan browser", "0.0.0.0:8765", "192.168.1.10", false},
		{"ipv6 wildcard refuses arbitrary host", "[::]:8765", "192.168.1.10", false},

		// A concrete non-loopback bind allowlists its own host.
		{"concrete lan bind self-host", "192.168.1.10:8765", "192.168.1.10", true},
		{"concrete lan bind still serves loopback", "192.168.1.10:8765", "127.0.0.1", true},
		{"concrete lan bind refuses rebound host", "192.168.1.10:8765", "attacker.example", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			recorder, logs := driveHostGuard(t, tc.listenAddr, tc.requestHost)
			if !tc.wantAllowed {
				assertJSONError(t, recorder, http.StatusMisdirectedRequest, "unrecognized request host")
				for _, want := range []string{"request host rejected", tc.requestHost} {
					if !strings.Contains(logs.String(), want) {
						t.Errorf("guard log missing %q:\n%s", want, logs.String())
					}
				}
				return
			}
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, http.StatusOK, recorder.Body.String())
			}
			if logs.Len() != 0 {
				t.Errorf("accepted request must not log a rejection:\n%s", logs.String())
			}
		})
	}
}

// driveRawHostGuard submits a verbatim HTTP/1.x request through the host
// guard, for the Host-less shapes httptest.NewRequest cannot express.
func driveRawHostGuard(t *testing.T, listenAddr, rawRequest string) (*httptest.ResponseRecorder, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	handler := hostGuardMiddleware(newHostAllowlist(listenAddr), bufferLogger(logs), guardNext())
	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(rawRequest)))
	if err != nil {
		t.Fatalf("parse raw request %q: %v", rawRequest, err)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder, logs
}

// A Host-less request is only tolerated as the HTTP/1.0 fallback: that era
// predates the mandatory Host rule, and such a request cannot carry a
// rebinding attack either. Browsers, curl, and MCP agents always send Host.
func TestHostGuardAllowsMissingHostHeaderForHTTP10(t *testing.T) {
	recorder, _ := driveRawHostGuard(t, "127.0.0.1:8765", "GET / HTTP/1.0\r\n\r\n")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d for a Host-less HTTP/1.0 request", recorder.Code, http.StatusOK)
	}
}

// Go's ReadRequest does not enforce the HTTP/1.1 mandatory Host (an empty
// Host reaches the guard), so the guard itself refuses the shape with the
// same 421 error the non-allowlisted hosts get.
func TestHostGuardRefusesHTTP11WithoutHostHeader(t *testing.T) {
	// Verified shape: http.ReadRequest on this input yields Host == "".
	recorder, logs := driveRawHostGuard(t, "127.0.0.1:8765", "GET / HTTP/1.1\r\n\r\n")
	assertJSONError(t, recorder, http.StatusMisdirectedRequest, "unrecognized request host")
	for _, want := range []string{"request host rejected"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("guard log missing %q:\n%s", want, logs.String())
		}
	}
}

func TestAPIWriteGuardMiddleware(t *testing.T) {
	handler := apiWriteGuardMiddleware(guardNext())

	tests := []struct {
		name         string
		method       string
		path         string
		contentType  string
		origin       string
		secFetchSite string
		body         string
		want         int
	}{
		// Header-less agents (curl, MCP-style clients) keep working.
		{"agent json write passes", http.MethodPost, "/api/import", "application/json", "", "", `{"content":"# doc"}`, http.StatusOK},
		{"json charset tolerated", http.MethodPost, "/api/libraries", "application/json; charset=utf-8", "", "", `{"name":"x"}`, http.StatusOK},
		{"agent bodyless delete passes", http.MethodDelete, "/api/libraries/vue-3", "", "", "", "", http.StatusOK},
		{"agent bodyless post passes", http.MethodPost, "/api/search", "", "", "", "", http.StatusOK},
		{"origin matching host passes", http.MethodPost, "/api/search", "application/json", "http://127.0.0.1:8765", "", `{"query":"x"}`, http.StatusOK},
		{"same-site fetch passes", http.MethodPost, "/api/search", "application/json", "http://127.0.0.1:8765", "same-site", `{"query":"x"}`, http.StatusOK},
		{"same-origin fetch passes", http.MethodPost, "/api/search", "application/json", "http://127.0.0.1:8765", "same-origin", `{"query":"x"}`, http.StatusOK},

		// Cross-origin browser writes.
		{"origin mismatch refused", http.MethodPost, "/api/search", "application/json", "http://127.0.0.1:9999", "", `{"query":"x"}`, http.StatusForbidden},
		{"null origin refused", http.MethodPost, "/api/search", "application/json", "null", "", `{"query":"x"}`, http.StatusForbidden},
		{"cross-site fetch refused", http.MethodPost, "/api/search", "application/json", "http://attacker.example", "cross-site", `{"query":"x"}`, http.StatusForbidden},

		// The no-cors content-type bypass on JSON-body writes.
		{"text/plain body refused", http.MethodPost, "/api/import", "text/plain", "", "", `{"mode":"replace"}`, http.StatusUnsupportedMediaType},
		{"form body refused", http.MethodPost, "/api/import", "application/x-www-form-urlencoded", "", "", `mode=replace`, http.StatusUnsupportedMediaType},
		{"body without content type refused", http.MethodPost, "/api/import", "", "", "", `{"mode":"replace"}`, http.StatusUnsupportedMediaType},
		{"bare /api path gated", http.MethodPost, "/api", "text/plain", "", "", `x`, http.StatusUnsupportedMediaType},

		// The gate does not touch reads or non-API routes.
		{"get stays ungated", http.MethodGet, "/api/libraries", "text/plain", "http://attacker.example", "cross-site", "x", http.StatusOK},
		{"head stays ungated", http.MethodHead, "/api/libraries", "text/plain", "http://attacker.example", "cross-site", "", http.StatusOK},
		{"options stays ungated", http.MethodOptions, "/api/import", "text/plain", "http://attacker.example", "cross-site", "x", http.StatusOK},
		{"spa path not gated", http.MethodPost, "/some/page", "text/plain", "http://attacker.example", "cross-site", `x`, http.StatusOK},

		// The /mcp gate is origin-only: the transport keeps its own Accept
		// and body contracts, so a type-less body passes — but a browser
		// fetch's mismatching Origin (present on every no-cors POST) is the
		// cross-site signal, port-inclusive.
		{"mcp post without origin passes", http.MethodPost, "/mcp", "text/plain", "", "", `x`, http.StatusOK},
		{"mcp post matching origin passes", http.MethodPost, "/mcp", "", "http://127.0.0.1:8765", "same-origin", `x`, http.StatusOK},
		{"mcp post mismatched origin refused", http.MethodPost, "/mcp", "text/plain", "http://127.0.0.1:9999", "", `x`, http.StatusForbidden},
		{"mcp post null origin refused", http.MethodPost, "/mcp", "text/plain", "null", "cross-site", `x`, http.StatusForbidden},
		{"mcp delete without origin passes", http.MethodDelete, "/mcp", "", "", "", "", http.StatusOK},
		{"mcp delete matching origin passes", http.MethodDelete, "/mcp", "", "http://127.0.0.1:8765", "same-origin", "", http.StatusOK},
		{"mcp delete mismatched origin refused", http.MethodDelete, "/mcp", "", "http://attacker.example", "cross-site", "", http.StatusForbidden},
		{"mcp post to subpath not gated", http.MethodPost, "/mcp/other", "text/plain", "http://attacker.example", "cross-site", `x`, http.StatusOK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			req := httptest.NewRequest(tc.method, tc.path, body)
			req.Host = "127.0.0.1:8765"
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.secFetchSite)

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			if recorder.Code != tc.want {
				t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, tc.want, recorder.Body.String())
			}
		})
	}
}

// A rejected cross-site write must fail with the shared JSON error shape.
func TestAPIWriteGuardRejectionsCarryJSONError(t *testing.T) {
	handler := apiWriteGuardMiddleware(guardNext())

	req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(`{"mode":"replace"}`))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Content-Type", "text/plain")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	assertJSONError(t, recorder, http.StatusUnsupportedMediaType, "unsupported media type; writes must send application/json")
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	handler := securityHeadersMiddleware(guardNext())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

// Integration through the full chain built in server.go (buildHandler): the
// host guard, the write gate, and the security headers cooperate with the
// route table.
func TestServerChainEnforcesSecurityGuards(t *testing.T) {
	srv := newStubServer("127.0.0.1:8765")

	t.Run("rebound host is refused by the chain", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "attacker.example"
		recorder := httptest.NewRecorder()
		srv.httpd.Handler.ServeHTTP(recorder, req)
		assertJSONError(t, recorder, http.StatusMisdirectedRequest, "unrecognized request host")
	})

	t.Run("loopback agent request reaches the handlers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/search", nil)
		req.Host = "127.0.0.1"
		recorder := httptest.NewRecorder()
		srv.httpd.Handler.ServeHTTP(recorder, req)
		// The reserved route answers 501: nothing in the guards refused it.
		assertJSONError(t, recorder, http.StatusNotImplemented, "not implemented")
	})

	t.Run("cross-site api write is refused by the chain", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(`{"mode":"replace"}`))
		req.Host = "127.0.0.1"
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		recorder := httptest.NewRecorder()
		srv.httpd.Handler.ServeHTTP(recorder, req)
		assertJSONError(t, recorder, http.StatusForbidden, "cross-site write refused")
	})

	t.Run("cross-site mcp post is refused by the chain", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
		req.Host = "127.0.0.1"
		req.Header.Set("Origin", "http://attacker.example:8765")
		recorder := httptest.NewRecorder()
		srv.httpd.Handler.ServeHTTP(recorder, req)
		assertJSONError(t, recorder, http.StatusForbidden, "cross-origin write refused")
	})

	t.Run("origin-less mcp post reaches the transport", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
		req.Host = "127.0.0.1"
		recorder := httptest.NewRecorder()
		srv.httpd.Handler.ServeHTTP(recorder, req)
		// The stub route answers 501: nothing in the guards refused it.
		assertJSONError(t, recorder, http.StatusNotImplemented, "not implemented")
	})

	t.Run("security headers ride every response", func(t *testing.T) {
		recorder := request(t, srv, httptest.NewRequest(http.MethodGet, "/", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
		}
		if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want %q", got, "nosniff")
		}
		if got := recorder.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("X-Frame-Options = %q, want %q", got, "DENY")
		}
		if got := recorder.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("Referrer-Policy = %q, want %q", got, "no-referrer")
		}
	})
}
