package api

import "net/http"

// RegisterRoutes mounts every REST endpoint on mux. The server package keeps
// ownership of the /api and /api/{path...} catch-alls so unmatched API paths
// still answer with JSON 404s instead of falling through to the SPA.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	// Libraries.
	mux.HandleFunc("GET /api/libraries", h.handleListLibraries)
	mux.HandleFunc("POST /api/libraries", h.handleCreateLibrary)
	mux.HandleFunc("GET /api/libraries/{id}", h.handleGetLibrary)
	mux.HandleFunc("PUT /api/libraries/{id}", h.handleUpdateLibrary)
	mux.HandleFunc("DELETE /api/libraries/{id}", h.handleDeleteLibrary)
	mux.HandleFunc("PATCH /api/libraries/{id}/active", h.handleToggleLibraryActive)
	mux.HandleFunc("PUT /api/libraries/{id}/order", h.handleUpdateLibraryOrder)

	// Sections of a library.
	mux.HandleFunc("GET /api/libraries/{id}/sections", h.handleListSections)
	mux.HandleFunc("POST /api/libraries/{id}/sections", h.handleCreateSection)
	mux.HandleFunc("GET /api/libraries/{id}/sections/{sid}", h.handleGetSection)
	mux.HandleFunc("PUT /api/libraries/{id}/sections/{sid}", h.handleUpdateSection)
	mux.HandleFunc("DELETE /api/libraries/{id}/sections/{sid}", h.handleDeleteSection)
	mux.HandleFunc("PATCH /api/libraries/{id}/sections/{sid}/active", h.handleToggleSectionActive)
	mux.HandleFunc("PUT /api/libraries/{id}/sections/{sid}/move", h.handleMoveSection)

	// Import, export, and search.
	mux.HandleFunc("POST /api/import/verify", h.handleVerifyImport)
	mux.HandleFunc("POST /api/import", h.handleImport)
	mux.HandleFunc("GET /api/libraries/{id}/export", h.handleExportLibrary)
	mux.HandleFunc("POST /api/search", h.handleSearch)
}
