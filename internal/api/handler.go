// Package api implements the REST JSON handlers that power the embedded SPA.
// Handlers are thin transports over the core services (design D1): they bind
// and render JSON, map domain errors to HTTP statuses, and delegate every
// business rule to internal/core.
package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// Handler owns the service wiring for every /api route. The db is kept for
// the operations services do not cover: the import transaction (design D4
// requires one transaction per file) and per-library section counts.
type Handler struct {
	db        *storage.DB
	libraries *core.LibraryService
	sections  *core.SectionService
	search    *core.SearchService
}

// NewHandler wires the REST handlers onto the shared transport-agnostic core.
func NewHandler(db *storage.DB) *Handler {
	return &Handler{
		db:        db,
		libraries: core.NewLibraryService(db),
		sections:  core.NewSectionService(db),
		search:    core.NewSearchService(db),
	}
}

// errorBody is the single JSON error shape shared by every API handler.
type errorBody struct {
	Error string `json:"error"`
}

// toggleRequest is the body of the library and section PATCH /active routes.
type toggleRequest struct {
	IsActive *bool `json:"is_active"`
}

// reorderRequest is the body of PUT /api/libraries/{id}/order.
type reorderRequest struct {
	SortOrder *int `json:"sort_order"`
}

// writeJSON commits a JSON response. A failed encode is not recoverable: the
// status line is already on the wire, so the body is simply truncated.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorBody{Error: message})
}

// writeDomainError maps core service failures onto the HTTP contract: 404
// unknown resources, 400 invalid requests, 409 state conflicts, 500 the rest.
func writeDomainError(w http.ResponseWriter, err error) {
	domainErr := core.AsError(err)
	if domainErr == nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	switch domainErr.Kind {
	case core.KindNotFound:
		writeJSONError(w, http.StatusNotFound, domainErr.Error())
	case core.KindValidation:
		writeJSONError(w, http.StatusBadRequest, domainErr.Error())
	case core.KindConflict:
		writeJSONError(w, http.StatusConflict, domainErr.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, domainErr.Error())
	}
}

// decodeJSONBody binds the request body into target and writes a 400 on
// invalid JSON. An empty body binds no fields, so PUT-style no-op updates
// stay legal while create routes fail on the missing required fields.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) bool {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "read request body: "+err.Error())
		return false
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return true
	}
	if err := json.Unmarshal(data, target); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func formatInt64(value int64) string {
	return strconv.FormatInt(value, 10)
}
