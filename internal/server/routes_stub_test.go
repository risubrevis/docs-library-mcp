package server

// The nil-database stub router. Production always builds the full route table
// over an open database (the CLI opens it before server.New), so the retired
// 501 scaffolding lives only here. It keeps the handler-shell tests
// meaningful: reserved API routes and the MCP method gate still answer
// deliberate 501s, and the tests therefore exercise guards, catch-alls, and
// the SPA against a real middleware chain instead of panic-converted 500s.

import (
	"log/slog"
	"net/http"

	"github.com/risubrevis/docs-library-mcp/internal/api"
)

// reservedAPIRoutes are the REST patterns the stub router leaves on its 501
// surface, mirroring the route table the real api.Handler registers.
var reservedAPIRoutes = []string{
	"GET /api/libraries",
	"GET /api/libraries/{id}",
	"POST /api/search",
}

// newStubServer shapes a Server exactly like New, minus the database: the
// reserved API routes and /mcp answer 501, while the /api catch-alls, the
// SPA, and the middleware chain (reused through buildHandler) behave as in
// production.
func newStubServer(addr string) *Server {
	s := &Server{
		addr:   addr,
		mux:    http.NewServeMux(),
		logger: slog.Default(),
	}
	s.spa = newEmbeddedSPAHandler()
	s.hostAllowlist = newHostAllowlist(addr)

	for _, pattern := range reservedAPIRoutes {
		s.mux.HandleFunc(pattern, notImplemented)
	}
	s.mux.HandleFunc("/api", apiNotFound)
	s.mux.HandleFunc("/api/{path...}", apiNotFound)
	s.mux.HandleFunc("/mcp", mcpUnavailable)
	s.mux.Handle("/", s.spa)

	s.httpd = &http.Server{
		Addr:              addr,
		Handler:           s.buildHandler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return s
}

// notImplemented answers the deliberate 501 reserved routes give clients
// instead of a silent failure.
func notImplemented(w http.ResponseWriter, _ *http.Request) {
	api.WriteJSONError(w, http.StatusNotImplemented, "not implemented")
}

// mcpUnavailable keeps /mcp behind the same deliberate 501 surface as the
// reserved API routes when no database is open: a protocol-only method like
// initialize would otherwise answer successfully and later tool calls would
// degrade into recovery-middleware 500s.
func mcpUnavailable(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodDelete:
		api.WriteJSONError(w, http.StatusNotImplemented, "not implemented")
	default:
		w.Header().Set("Allow", "POST, DELETE")
		api.WriteJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
