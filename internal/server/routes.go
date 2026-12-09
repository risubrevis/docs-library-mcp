package server

import (
	"net/http"

	"github.com/risubrevis/docs-library-mcp/internal/api"
	"github.com/risubrevis/docs-library-mcp/internal/mcp"
)

// registerRoutes mounts the full route table: MCP transport, REST handlers,
// JSON /api catch-alls, and the SPA at the root. It always assumes an open
// database — the CLI opens (or creates) one before building the server. The
// nil-database 501 stubs used by the handler-shell tests live in
// routes_stub_test.go so production keeps no unreachable branches.
func (s *Server) registerRoutes() {
	s.registerMCPRoutes()
	s.registerAPIRoutes()

	// "/" is deliberately methodless: a "GET /" pattern would overlap the
	// methodless /api and /mcp catch-alls with neither being more specific,
	// which ServeMux rejects at registration time. The SPA handler itself
	// rejects non-GET methods.
	s.mux.Handle("/", s.spa)
}

func (s *Server) registerAPIRoutes() {
	api.NewHandler(s.db).RegisterRoutes(s.mux)
	// The server (not the api package) keeps ownership of these catch-alls so
	// unmatched API paths still answer with JSON 404s instead of falling
	// through to the SPA.
	s.mux.HandleFunc("/api", apiNotFound)
	s.mux.HandleFunc("/api/{path...}", apiNotFound)
}

func (s *Server) registerMCPRoutes() {
	transport := mcp.NewHTTPTransport(s.db)
	s.mux.HandleFunc("/mcp", transport.ServeHTTP)
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	api.WriteJSONError(w, http.StatusNotFound, "not found")
}
