// Security middleware for the single-port server. The REST API is
// intentionally unauthenticated (single user, loopback bind), so instead of
// an authentication layer these guards remove the two ways a malicious web
// page can reach the API without authentication: a rebound Host header
// (DNS rebinding) and a no-cors cross-site POST. A baseline of defensive
// response headers rounds the set off.
package server

import (
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/api"
)

// securityHeadersMiddleware sets defensive response headers on every
// response. A Content-Security-Policy is deliberately absent: tuning one for
// the embedded SPA needs live browser verification, so it stays deferred
// hardening rather than a guessed policy.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		// Refuse to MIME-sniff rendered content (scripts, styles) out of the
		// JSON and HTML this server serves.
		header.Set("X-Content-Type-Options", "nosniff")
		// Keep the reader UI out of framing contexts, denying clickjacking
		// against the unauthenticated single-user API.
		header.Set("X-Frame-Options", "DENY")
		// The app is local; referrer URLs must never leak to other origins.
		header.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// hostGuardMiddleware rejects requests whose Host header is not on the
// allowlist derived from the configured listen address. A web page can point
// attacker.tld at 127.0.0.1 through DNS rebinding; the browser then sends
// Host: attacker.tld to the local port, and this guard refuses it instead of
// handing the page the database. Loopback literals are always accepted. An
// entirely missing Host header cannot carry the attack, but HTTP/1.1 made it
// mandatory and Go's ReadRequest does not enforce the rule, so the guard
// refuses a host-less HTTP/1.1 request outright and keeps the empty-host
// pass only as the HTTP/1.0 fallback.
func hostGuardMiddleware(allow hostAllowlist, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "" && r.ProtoAtLeast(1, 1) {
			logger.LogAttrs(r.Context(), slog.LevelWarn, "request host rejected",
				slog.String("host", r.Host),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)
			api.WriteJSONError(w, http.StatusMisdirectedRequest, "unrecognized request host")
			return
		}
		if !allow.allows(normalizeHostHeader(r.Host)) {
			logger.LogAttrs(r.Context(), slog.LevelWarn, "request host rejected",
				slog.String("host", r.Host),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)
			api.WriteJSONError(w, http.StatusMisdirectedRequest, "unrecognized request host")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostAllowlist is the set of accepted Host header values, keyed in
// normalized form: lowercase, port stripped, IPv6 unbracketed.
type hostAllowlist map[string]struct{}

// newHostAllowlist derives the accepted hosts from the configured listen
// address. Loopback literals are always in, because local clients address the
// server as localhost, 127.0.0.1, or ::1, and a rebinding page always keeps
// its own attacker.tld-style Host header, which none of them match. When the
// bind host is a concrete, non-wildcard address or hostname, that host is
// accepted too. Wildcard binds (":port", "0.0.0.0", "::") deliberately stay
// loopback-host-only: with no single trusted host, accepting any Host header
// would reopen the rebinding hole. The tradeoff is that a LAN browser cannot
// address a wildcard-bound server by its LAN IP; deployments that serve other
// hosts on the LAN must bind the concrete LAN address instead
// (serve --addr 192.168.1.10:8765), which this function then allowlists.
func newHostAllowlist(listenAddr string) hostAllowlist {
	allow := make(hostAllowlist, 4)
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		allow[host] = struct{}{}
	}
	if host := listenHost(listenAddr); !isWildcardBindHost(host) {
		allow[strings.ToLower(host)] = struct{}{}
	}
	return allow
}

// allows reports whether the normalized Host header names a served host. An
// empty header (HTTP/1.0 request) passes here for the HTTP/1.0 path only; the
// host guard refuses empty hosts on HTTP/1.1+, where the RFC makes the
// header mandatory. Browsers, curl, and MCP agents always send Host anyway,
// so an empty value is not a rebinding vector.
func (allow hostAllowlist) allows(host string) bool {
	if host == "" {
		return true
	}
	_, ok := allow[host]
	return ok
}

// listenHost extracts the host portion of a listen address; a host-less
// address such as ":8765" yields "", the wildcard bind.
func listenHost(listenAddr string) string {
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		// Not host:port, so the entire value is the host; brackets are
		// stripped so "[::1]" and "::1" agree.
		return strings.TrimSuffix(strings.TrimPrefix(listenAddr, "["), "]")
	}
	return host
}

// isWildcardBindHost reports whether the configured bind host accepts every
// interface, meaning the address carries no single trusted host name.
func isWildcardBindHost(host string) bool {
	switch strings.ToLower(host) {
	case "", "0.0.0.0", "::":
		return true
	}
	return false
}

// normalizeHostHeader canonicalizes a Host (or Origin authority) value for
// comparison: lowercase, port stripped, IPv6 unbracketed.
func normalizeHostHeader(hostHeader string) string {
	hostHeader = strings.ToLower(strings.TrimSpace(hostHeader))
	if host, _, err := net.SplitHostPort(hostHeader); err == nil {
		return host
	}
	return strings.TrimSuffix(strings.TrimPrefix(hostHeader, "["), "]")
}

// apiWriteGuardMiddleware protects the unauthenticated write surface from
// browser-driven cross-site requests. A page on another origin cannot read
// API responses, but it can fire writes (fetch no-cors), so two gates are
// applied. On /api write methods curl and MCP-style agents pass by sending no
// browser headers at all:
//
//  1. an Origin header must match the request's Host authority;
//  2. Sec-Fetch-Site: cross-site is refused outright;
//  3. a non-empty body must be declared application/json, so the no-cors
//     content types (text/plain, multipart/form-data, or a type-less Blob
//     body) cannot smuggle JSON into /api/import.
//
// The MCP transport's POST/DELETE at /mcp get a lighter gate: only the
// origin-vs-Host check, because the transport already enforces its own Accept
// and body contracts. It is the origin check specifically that matters: a
// no-cors POST can still safelist an Accept header, but every browser fetch
// attaches Origin, so mismatched cross-site initialize floods are refused
// before they reach the transport. GET/HEAD/OPTIONS stay ungated.
func apiWriteGuardMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMCPWriteRequest(r) {
			if !sameOriginAsHeader(r) {
				api.WriteJSONError(w, http.StatusForbidden, "cross-origin write refused")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if !isAPIWriteRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !sameOriginAsHeader(r) {
			api.WriteJSONError(w, http.StatusForbidden, "cross-origin write refused")
			return
		}
		if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			api.WriteJSONError(w, http.StatusForbidden, "cross-site write refused")
			return
		}
		if requestHasBody(r) && !declaresJSONContentType(r.Header.Get("Content-Type")) {
			api.WriteJSONError(w, http.StatusUnsupportedMediaType,
				"unsupported media type; writes must send application/json")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isMCPWriteRequest scopes the lightweight /mcp gate to the transport's two
// write verbs on its exact route; reads must stay untouched.
func isMCPWriteRequest(r *http.Request) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		return false
	}
	return r.URL.Path == "/mcp"
}

// sameOriginAsHeader passes request when no Origin header is present (curl,
// MCP SDK clients, agents) or when it names the request's Host authority; a
// cross-site browser request always carries a mismatching Origin, so that
// single header is enough to spot it.
func sameOriginAsHeader(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "" || sameOriginAsRequest(origin, r.Host)
}

// isAPIWriteRequest scopes the write gate to /api paths carrying the methods
// that mutate state.
func isAPIWriteRequest(r *http.Request) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodPut &&
		r.Method != http.MethodPatch && r.Method != http.MethodDelete {
		return false
	}
	path := r.URL.Path
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

// sameOriginAsRequest compares an Origin header's authority with the request
// Host. A different port is a different origin, so a dev server origin never
// matches; unparsable or authority-less origins ("null") prove nothing and
// are refused.
func sameOriginAsRequest(origin, requestHost string) bool {
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, requestHost)
}

// requestHasBody reports whether the request carries a body whose declared
// content type matters. ContentLength 0 means no body (DELETE calls in
// practice), while an unknown length (-1) is treated as a body and therefore
// requires the JSON declaration.
func requestHasBody(r *http.Request) bool {
	return r.ContentLength != 0
}

// declaresJSONContentType accepts "application/json" with any parameters
// (charset included): the media type itself must match.
func declaresJSONContentType(contentType string) bool {
	mediaType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
	return strings.EqualFold(mediaType, "application/json")
}
