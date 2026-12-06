package server

import (
	"net/http"

	"github.com/risubrevis/docs-library-mcp/internal/api"
	"github.com/risubrevis/docs-library-mcp/internal/mcp"
)

// reservedAPIRoutes keeps a 501 surface for the REST endpoints when the
// server runs without an open database (handler-shell tests, degraded builds):
// requests get a deliberate signal instead of a panic-converted 500. With a
// database attached, internal/api owns every /api route.
var reservedAPIRoutes = []string{
	"GET /api/libraries",
	"GET /api/libraries/{id}",
	"POST /api/search",
}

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
	if s.db == nil {
		for _, pattern := range reservedAPIRoutes {
			s.mux.HandleFunc(pattern, notImplemented)
		}
	} else {
		api.NewHandler(s.db).RegisterRoutes(s.mux)
	}
	s.mux.HandleFunc("/api", apiNotFound)
	s.mux.HandleFunc("/api/{path...}", apiNotFound)
}

func (s *Server) registerMCPRoutes() {
	if s.db == nil {
		s.mux.HandleFunc("/mcp", mcpUnavailable)
		return
	}
	transport := mcp.NewHTTPTransport(s.db)
	s.mux.HandleFunc("/mcp", transport.ServeHTTP)
}

// notImplemented marks endpoints the current build cannot serve so clients
// receive a deliberate 501 instead of a silent failure.
func notImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSONError(w, http.StatusNotImplemented, "not implemented")
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSONError(w, http.StatusNotFound, "not found")
}

// mcpUnavailable keeps /mcp behind the same deliberate 501 surface as the
// reserved API routes when no database is open: a protocol-only method like
// initialize would otherwise answer successfully and later tool calls would
// degrade into recovery-middleware 500s.
func mcpUnavailable(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodDelete:
		writeJSONError(w, http.StatusNotImplemented, "not implemented")
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
