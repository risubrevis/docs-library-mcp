package server

import (
	"net/http"

	"github.com/risubrevis/docs-library-mcp/internal/api"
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
	s.mux.HandleFunc("/mcp", mcpPlaceholder)
}

// notImplemented marks endpoints the current build cannot serve so clients
// receive a deliberate 501 instead of a silent failure.
func notImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSONError(w, http.StatusNotImplemented, "not implemented")
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSONError(w, http.StatusNotFound, "not found")
}

// mcpPlaceholder reserves /mcp for the Streamable HTTP transport (M4),
// which sends requests via POST and tears sessions down via DELETE. Other
// methods get an explicit Allow surface rather than a bare 404.
func mcpPlaceholder(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodDelete:
		writeJSONError(w, http.StatusNotImplemented, "not implemented")
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
