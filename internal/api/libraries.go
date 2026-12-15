package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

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
	Total     int               `json:"total"`
	Page      int               `json:"page"`
	PerPage   int               `json:"per_page"`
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

// maxLibraryQueryRunes caps the free-text q parameter of the library list;
// anything longer is caller misuse, not a search.
const maxLibraryQueryRunes = 200

// handleListLibraries serves GET /api/libraries with optional q, tag, active,
// sort, and paging parameters. Without paging parameters the legacy behavior
// holds: every match returns in manual order and the response reports page 1
// with per_page 0.
func (h *Handler) handleListLibraries(w http.ResponseWriter, r *http.Request) {
	filter, err := parseLibraryListFilter(r.URL.Query())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := h.libraries.ListPage(r.Context(), filter)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	list := make([]libraryResponse, len(page.Libraries))
	for i := range page.Libraries {
		list[i] = newLibraryResponse(&page.Libraries[i])
	}
	writeJSON(w, http.StatusOK, libraryListResponse{
		Libraries: list,
		Total:     page.Total,
		Page:      page.Page,
		PerPage:   page.PerPage,
	})
}

// parseLibraryListFilter binds and validates the GET /api/libraries query
// parameters. Unknown or out-of-range values become 400s; the accepted
// enumerations come from the shared core whitelists.
func parseLibraryListFilter(query url.Values) (core.LibraryPageFilter, error) {
	filter := core.LibraryPageFilter{
		NameQuery: query.Get("q"),
		Tag:       query.Get("tag"),
	}

	if utf8.RuneCountInString(filter.NameQuery) > maxLibraryQueryRunes {
		return filter, fmt.Errorf("q accepts at most %d characters", maxLibraryQueryRunes)
	}

	if query.Has("active") {
		filter.Active = query.Get("active")
		if !core.ValidLibraryActiveState(filter.Active) {
			return filter, fmt.Errorf("unsupported active value %q; expected one of: active, inactive, all", filter.Active)
		}
	} else if query.Get("all") == "true" {
		// Legacy alias kept for compatibility: all=true behaves like active=all.
		// An explicit active parameter takes precedence.
		filter.Active = core.LibraryAllStates
	}

	if query.Has("sort") {
		filter.Sort = query.Get("sort")
		if !core.ValidLibrarySort(filter.Sort) {
			return filter, fmt.Errorf("unsupported sort value %q; expected one of: manual, name, -name, created, -created, sections, -sections", filter.Sort)
		}
	}

	page, pageGiven, err := parseQueryIntParam(query, "page")
	if err != nil {
		return filter, err
	}
	perPage, perPageGiven, err := parseQueryIntParam(query, "per_page")
	if err != nil {
		return filter, err
	}

	if !pageGiven && !perPageGiven {
		// Neither parameter present: unpaginated legacy listing.
		filter.Page, filter.PerPage = 1, 0
		return filter, nil
	}
	// A requested page window defaults its size and clamps both bounds; the
	// core layer re-validates, this just turns query text into sane values.
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = core.DefaultLibraryPerPage
	}
	if perPage > core.MaxLibraryPerPage {
		perPage = core.MaxLibraryPerPage
	}
	filter.Page, filter.PerPage = page, perPage
	return filter, nil
}

// parseQueryIntParam reads an optional integer query parameter, reporting
// whether it was present. Any present value must parse as an integer or the
// request is rejected.
func parseQueryIntParam(query url.Values, name string) (int, bool, error) {
	if !query.Has(name) {
		return 0, false, nil
	}
	value, err := strconv.Atoi(query.Get(name))
	if err != nil {
		return 0, true, fmt.Errorf("%s must be an integer", name)
	}
	return value, true, nil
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
