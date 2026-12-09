package api

import (
	"net/http"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// libraryRequest binds library metadata for POST and PUT; nil leaves a field
// unset so the service layer decides defaults and partial updates.
type libraryRequest struct {
	Name        *string   `json:"name"`
	Version     *string   `json:"version"`
	Description *string   `json:"description"`
	Tags        *[]string `json:"tags"`
}

func (req libraryRequest) toCore() core.LibraryInput {
	return core.LibraryInput{
		Name:        req.Name,
		Version:     req.Version,
		Description: req.Description,
		Tags:        req.Tags,
	}
}

// libraryResponse is the stored-library shape of every library endpoint.
type libraryResponse struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Version      string    `json:"version"`
	Description  string    `json:"description"`
	Tags         []string  `json:"tags"`
	IsActive     bool      `json:"is_active"`
	SortOrder    int       `json:"sort_order"`
	SectionCount int       `json:"section_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type libraryListResponse struct {
	Libraries []libraryResponse `json:"libraries"`
}

func newLibraryResponse(library *core.Library) libraryResponse {
	return libraryResponse{
		ID:           library.ID,
		Name:         library.Name,
		Version:      library.Version,
		Description:  library.Description,
		Tags:         nonNilStrings(library.Tags),
		IsActive:     library.IsActive,
		SortOrder:    library.SortOrder,
		SectionCount: library.SectionCount,
		CreatedAt:    library.CreatedAt,
		UpdatedAt:    library.UpdatedAt,
	}
}

func (h *Handler) handleListLibraries(w http.ResponseWriter, r *http.Request) {
	libraries, err := h.libraries.List(r.Context(), r.URL.Query().Get("all") == "true")
	if err != nil {
		writeDomainError(w, err)
		return
	}
	list := make([]libraryResponse, len(libraries))
	for i := range libraries {
		list[i] = newLibraryResponse(&libraries[i])
	}
	writeJSON(w, http.StatusOK, libraryListResponse{Libraries: list})
}

func (h *Handler) handleCreateLibrary(w http.ResponseWriter, r *http.Request) {
	req := libraryRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	library, err := h.libraries.Create(r.Context(), req.toCore())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.writeLibrary(w, r, http.StatusCreated, library)
}

func (h *Handler) handleGetLibrary(w http.ResponseWriter, r *http.Request) {
	library, err := h.libraries.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.writeLibrary(w, r, http.StatusOK, library)
}

func (h *Handler) handleUpdateLibrary(w http.ResponseWriter, r *http.Request) {
	req := libraryRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	library, err := h.libraries.Update(r.Context(), r.PathValue("id"), req.toCore())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.writeLibrary(w, r, http.StatusOK, library)
}

func (h *Handler) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	if err := h.libraries.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleToggleLibraryActive(w http.ResponseWriter, r *http.Request) {
	req := toggleRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.IsActive == nil {
		writeJSONError(w, http.StatusBadRequest, "is_active is required")
		return
	}

	setActive := h.libraries.Enable
	if !*req.IsActive {
		setActive = h.libraries.Disable
	}
	library, err := setActive(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.writeLibrary(w, r, http.StatusOK, library)
}

func (h *Handler) handleUpdateLibraryOrder(w http.ResponseWriter, r *http.Request) {
	req := reorderRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.SortOrder == nil {
		writeJSONError(w, http.StatusBadRequest, "sort_order is required")
		return
	}
	if *req.SortOrder < 0 {
		writeJSONError(w, http.StatusBadRequest, "sort_order must not be negative")
		return
	}

	library, err := h.libraries.Reorder(r.Context(), r.PathValue("id"), *req.SortOrder)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	h.writeLibrary(w, r, http.StatusOK, library)
}

// writeLibrary renders one stored library, filling in the active section
// count the service layer carries only on listings (design D7).
func (h *Handler) writeLibrary(w http.ResponseWriter, r *http.Request, status int, library *core.Library) {
	counts, err := h.db.ActiveSectionCounts(r.Context())
	if err != nil {
		// Storage detail stays server-side: the generic message matches the
		// rest of the api package's 5xx responses.
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	response := newLibraryResponse(library)
	response.SectionCount = counts[library.ID]
	writeJSON(w, status, response)
}
