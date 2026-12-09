// Package api implements the REST JSON handlers that power the embedded SPA.
// Handlers are thin transports over the core services (design D1): they bind
// and render JSON, map domain errors to HTTP statuses, and delegate every
// business rule to internal/core.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// Handler owns the service wiring for every /api route. The shared db stays:
// the import and export flows construct core services on top of it, and the
// per-library section counts (design D7) are the one direct storage read the
// services do not cover.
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

// maxBodyBytes caps the request body a REST handler may read. Bulk imports
// are legitimately multi-MB documents, so the cap is generous in absolute
// terms; its job is to keep the unbounded body read from becoming a memory
// exhaustion lever for any caller, not to police valid exports. The MCP
// transport keeps its own tighter 1 MiB request cap by design (one JSON-RPC
// message), so the two limits are intentionally not shared.
const maxBodyBytes = 32 << 20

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

// WriteJSONError commits one JSON error response in the shared
// {"error": message} shape. It is exported because the server package leans
// on it for its transport-level responses (route 404s, panic recovery, the
// security guards), so the error shape and writer cannot drift between the
// layers.
func WriteJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorBody{Error: message})
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	WriteJSONError(w, status, message)
}

// writeDomainError maps core service failures onto the HTTP contract: 404
// unknown resources, 400 invalid requests, 409 state conflicts, 500 the rest.
// 500s never echo the underlying detail: KindStorage (and any future internal
// kind) carries driver or OS text a client cannot act on, so every 5xx
// answers the generic message. The access log records the 5xx status, but
// the api layer has no logger seam to capture the full detail.
func writeDomainError(w http.ResponseWriter, err error) {
	const internalMessage = "internal server error"

	domainErr := core.AsError(err)
	if domainErr == nil {
		writeJSONError(w, http.StatusInternalServerError, internalMessage)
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
		writeJSONError(w, http.StatusInternalServerError, internalMessage)
	}
}

// decodeJSONBody binds the request body into target and writes a 400 on
// invalid JSON. An empty body binds no fields, so PUT-style no-op updates
// stay legal while create routes fail on the missing required fields. The
// read is capped at maxBodyBytes, answering 413 when a client overflows it.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds the size limit")
			return false
		}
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
