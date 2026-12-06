package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// sectionCreateRequest binds a new section; heading_level defaults to one
// deeper than the parent when omitted.
type sectionCreateRequest struct {
	ParentID     *int64 `json:"parent_id"`
	Title        string `json:"title"`
	HeadingLevel int    `json:"heading_level"`
	Content      string `json:"content"`
}

// sectionUpdateRequest binds PATCH-able section fields; nil leaves a field
// untouched.
type sectionUpdateRequest struct {
	Title   *string `json:"title"`
	Content *string `json:"content"`
}

// moveSectionRequest holds either a sibling direction or a new parent id.
// parent_id is kept raw so an explicit null — promote back to root — stays
// distinguishable from an omitted key.
type moveSectionRequest struct {
	Direction string          `json:"direction"`
	ParentID  json.RawMessage `json:"parent_id"`
}

// sectionResponse is the stored-section shape of every section endpoint.
type sectionResponse struct {
	ID            int64     `json:"id"`
	LibraryID     string    `json:"library_id"`
	ParentID      *int64    `json:"parent_id"`
	Title         string    `json:"title"`
	Breadcrumb    string    `json:"breadcrumb"`
	HeadingLevel  int       `json:"heading_level"`
	Content       string    `json:"content"`
	TokenEstimate int       `json:"token_estimate"`
	SortOrder     int       `json:"sort_order"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type sectionListResponse struct {
	Sections []sectionResponse `json:"sections"`
}

func newSectionResponse(section *core.Section) sectionResponse {
	return sectionResponse{
		ID:            section.ID,
		LibraryID:     section.LibraryID,
		ParentID:      section.ParentID,
		Title:         section.Title,
		Breadcrumb:    section.Breadcrumb,
		HeadingLevel:  section.HeadingLevel,
		Content:       section.Content,
		TokenEstimate: section.TokenEstimate,
		SortOrder:     section.SortOrder,
		IsActive:      section.IsActive,
		CreatedAt:     section.CreatedAt,
		UpdatedAt:     section.UpdatedAt,
	}
}

func (h *Handler) handleListSections(w http.ResponseWriter, r *http.Request) {
	sections, err := h.sections.List(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	list := make([]sectionResponse, len(sections))
	for i := range sections {
		list[i] = newSectionResponse(&sections[i])
	}
	writeJSON(w, http.StatusOK, sectionListResponse{Sections: list})
}

func (h *Handler) handleCreateSection(w http.ResponseWriter, r *http.Request) {
	req := sectionCreateRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	section, err := h.sections.Create(r.Context(), core.SectionInput{
		LibraryID:    r.PathValue("id"),
		ParentID:     req.ParentID,
		Title:        req.Title,
		HeadingLevel: req.HeadingLevel,
		Content:      req.Content,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newSectionResponse(section))
}

func (h *Handler) handleGetSection(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadOwnedSection(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, newSectionResponse(section))
}

func (h *Handler) handleUpdateSection(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadOwnedSection(w, r)
	if !ok {
		return
	}
	req := sectionUpdateRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	updated, err := h.sections.Update(r.Context(), section.ID, core.SectionUpdateInput{
		Title:   req.Title,
		Content: req.Content,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSectionResponse(updated))
}

func (h *Handler) handleDeleteSection(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadOwnedSection(w, r)
	if !ok {
		return
	}
	if err := h.sections.Delete(r.Context(), section.ID); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleToggleSectionActive(w http.ResponseWriter, r *http.Request) {
	section, ok := h.loadOwnedSection(w, r)
	if !ok {
		return
	}
	req := toggleRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.IsActive == nil {
		writeJSONError(w, http.StatusBadRequest, "is_active is required")
		return
	}

	setActive := h.sections.Enable
	if !*req.IsActive {
		setActive = h.sections.Disable
	}
	updated, err := setActive(r.Context(), section.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSectionResponse(updated))
}

func (h *Handler) handleMoveSection(w http.ResponseWriter, r *http.Request) {
	req := moveSectionRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	section, ok := h.loadOwnedSection(w, r)
	if !ok {
		return
	}

	switch {
	case req.ParentID != nil && req.Direction != "":
		writeJSONError(w, http.StatusBadRequest, "direction and parent_id are mutually exclusive")
	case req.ParentID != nil:
		h.reparentSection(w, r, section, req.ParentID)
	case req.Direction != "":
		h.moveSectionDirection(w, r, section, req.Direction)
	default:
		writeJSONError(w, http.StatusBadRequest, `move request needs "direction" or "parent_id"`)
	}
}

func (h *Handler) reparentSection(w http.ResponseWriter, r *http.Request, owned *core.Section, rawParentID json.RawMessage) {
	var parentID *int64
	if err := json.Unmarshal(rawParentID, &parentID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "parent_id must be a section id or null")
		return
	}
	section, err := h.sections.Reparent(r.Context(), owned.ID, parentID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSectionResponse(section))
}

func (h *Handler) moveSectionDirection(w http.ResponseWriter, r *http.Request, owned *core.Section, direction string) {
	var move func(context.Context, int64) (*core.Section, error)
	switch direction {
	case storage.DirectionUp:
		move = h.sections.MoveUp
	case storage.DirectionDown:
		move = h.sections.MoveDown
	default:
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("unknown direction %q, want %q or %q",
			direction, storage.DirectionUp, storage.DirectionDown))
		return
	}

	section, err := move(r.Context(), owned.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSectionResponse(section))
}

// loadOwnedSection resolves {id}/{sid} into a section that exists in the path
// library: unknown libraries and unknown sections answer 404, a section from
// another library stays invisible under this path, and non-integer ids are
// client errors.
func (h *Handler) loadOwnedSection(w http.ResponseWriter, r *http.Request) (*core.Section, bool) {
	libraryID := r.PathValue("id")
	if _, err := h.libraries.Get(r.Context(), libraryID); err != nil {
		writeDomainError(w, err)
		return nil, false
	}
	sectionID, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest,
			fmt.Sprintf("section id %q is not an integer", r.PathValue("sid")))
		return nil, false
	}
	section, err := h.sections.Get(r.Context(), sectionID)
	if err != nil {
		writeDomainError(w, err)
		return nil, false
	}
	if section.LibraryID != libraryID {
		writeJSONError(w, http.StatusNotFound,
			fmt.Sprintf("section %s not found in library %q", formatInt64(sectionID), libraryID))
		return nil, false
	}
	return section, true
}
