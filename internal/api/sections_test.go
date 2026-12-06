package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// seedSiblings creates a library plus three top-level sections ordered for
// sibling-move tests, returning their ids in sort order.
func seedSiblings(t *testing.T, db *storage.DB, libraryID string) (first, second, third int64) {
	t.Helper()
	seedLibraryRow(t, db, storage.Library{ID: libraryID, Name: "Vue.js", IsActive: true})
	first = seedTopSection(t, db, libraryID, "Guide", "guide intro", 0)
	second = seedTopSection(t, db, libraryID, "Setup", "setup steps", 1)
	third = seedTopSection(t, db, libraryID, "Components", "component docs", 2)
	return first, second, third
}

func TestListSections(t *testing.T) {
	db, mux := newTestAPI(t)
	first, second, third := seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)
	requireSectionIDs(t, rec, first, second, third)

	var body sectionListResponse
	decodeBody(t, rec, &body)
	if body.Sections[0].Breadcrumb != "Guide" || body.Sections[0].IsActive != true {
		t.Errorf("first section mismatch: %+v", body.Sections[0])
	}
}

func TestListSectionsUnknownLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/nope/sections", nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
	if errorMessage(t, rec) == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestCreateSection(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPost, "/api/libraries/vue-3/sections", map[string]any{
		"title":         "Guide",
		"heading_level": 1,
		"content":       "Everything starts here.",
	})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	var guide sectionResponse
	decodeBody(t, rec, &guide)
	if guide.ID == 0 || guide.LibraryID != "vue-3" || guide.ParentID != nil || guide.SortOrder != 0 {
		t.Errorf("created root section mismatch: %+v", guide)
	}
	if guide.Breadcrumb != "Guide" || guide.HeadingLevel != 1 {
		t.Errorf("root section should carry its title as breadcrumb: %+v", guide)
	}

	nested := doJSON(t, mux, http.MethodPost, "/api/libraries/vue-3/sections", map[string]any{
		"parent_id": guide.ID,
		"title":     "Setup",
		"content":   "Install with npm.",
	})
	requireStatus(t, nested, http.StatusCreated)

	var setup sectionResponse
	decodeBody(t, nested, &setup)
	if setup.ParentID == nil || *setup.ParentID != guide.ID {
		t.Errorf("parent_id = %v, want %d", setup.ParentID, guide.ID)
	}
	if setup.Breadcrumb != "Guide > Setup" || setup.HeadingLevel != 2 {
		t.Errorf("child should derive breadcrumb and level from the parent: %+v", setup)
	}
}

func TestCreateSectionRejectsInvalidInput(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	cases := []struct {
		name    string
		payload map[string]any
		status  int
	}{
		{"missing title", map[string]any{"heading_level": 1, "content": "..."}, http.StatusBadRequest},
		{"top-level without heading level", map[string]any{"title": "Rootless", "content": "..."}, http.StatusBadRequest},
		{"heading level out of range", map[string]any{"title": "Deep", "heading_level": 7, "content": "..."}, http.StatusBadRequest},
		{"unknown parent", map[string]any{"title": "Orphan", "heading_level": 2, "parent_id": 424242}, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodPost, "/api/libraries/vue-3/sections", tc.payload)
			requireStatus(t, rec, tc.status)
			requireJSONBody(t, rec)
		})
	}
}

func TestGetSection(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(first), nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body sectionResponse
	decodeBody(t, rec, &body)
	if body.ID != first || body.Title != "Guide" || body.Content != "guide intro" {
		t.Errorf("section mismatch: %+v", body)
	}
}

func TestGetSectionRejectsBadIDs(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSiblings(t, db, "vue-3")

	nonInteger := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/abc", nil)
	requireStatus(t, nonInteger, http.StatusBadRequest)
	requireJSONBody(t, nonInteger)

	unknown := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/424242", nil)
	requireStatus(t, unknown, http.StatusNotFound)
	requireJSONBody(t, unknown)
}

func TestSectionFromAnotherLibraryIsInvisible(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSiblings(t, db, "vue-3")
	seedLibraryRow(t, db, storage.Library{ID: "go-1", Name: "Go", IsActive: true})
	alien := seedTopSection(t, db, "go-1", "Modules", "module docs", 0)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(alien), nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
}

func TestUpdateSection(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")
	updatedContent := "completely new intro"

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3/sections/"+formatInt64(first),
		map[string]any{"content": updatedContent})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body sectionResponse
	decodeBody(t, rec, &body)
	if body.Content != updatedContent {
		t.Errorf("content not applied: %+v", body)
	}
	if body.TokenEstimate != len(updatedContent)/4 {
		t.Errorf("token_estimate = %d, want recalculated value", body.TokenEstimate)
	}

	persisted := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(first), nil)
	requireStatus(t, persisted, http.StatusOK)
	var stored sectionResponse
	decodeBody(t, persisted, &stored)
	if stored.Content != updatedContent {
		t.Errorf("update did not persist: %+v", stored)
	}
}

func TestUpdateSectionRejectsEmptyTitle(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3/sections/"+formatInt64(first), map[string]any{"title": ""})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
}

func TestDeleteSectionCascadesToChildren(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	parent := seedTopSection(t, db, "vue-3", "Guide", "intro", 0)
	child := createChildSection(t, mux, "vue-3", parent, "Setup")

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/vue-3/sections/"+formatInt64(parent), nil)
	requireStatus(t, rec, http.StatusNoContent)

	if gone := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(child), nil); gone.Code != http.StatusNotFound {
		t.Errorf("child section fetch after parent delete = %d, want 404", gone.Code)
	}
}

func TestDeleteUnknownSection(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/vue-3/sections/424242", nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
}

func TestToggleSectionActive(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(first) + "/active"

	rec := doJSON(t, mux, http.MethodPatch, path, map[string]any{"is_active": false})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body sectionResponse
	decodeBody(t, rec, &body)
	if body.IsActive {
		t.Errorf("section should be inactive: %+v", body)
	}

	back := doJSON(t, mux, http.MethodPatch, path, map[string]any{"is_active": true})
	requireStatus(t, back, http.StatusOK)

	missing := doJSON(t, mux, http.MethodPatch, path, map[string]any{})
	requireStatus(t, missing, http.StatusBadRequest)
	requireJSONBody(t, missing)

	unknown := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/sections/424242/active", map[string]any{"is_active": true})
	requireStatus(t, unknown, http.StatusNotFound)
}

func TestMoveSectionAmongSiblings(t *testing.T) {
	db, mux := newTestAPI(t)
	first, second, third := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(second) + "/move"

	up := doJSON(t, mux, http.MethodPut, path, map[string]any{"direction": "up"})
	requireStatus(t, up, http.StatusOK)
	requireJSONBody(t, up)
	requireSectionIDs(t, listSections(t, mux, "vue-3"), second, first, third)

	down := doJSON(t, mux, http.MethodPut, path, map[string]any{"direction": "down"})
	requireStatus(t, down, http.StatusOK)
	requireSectionIDs(t, listSections(t, mux, "vue-3"), first, second, third)

	atEdge := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3/sections/"+formatInt64(first)+"/move",
		map[string]any{"direction": "up"})
	requireStatus(t, atEdge, http.StatusOK)
	requireSectionIDs(t, listSections(t, mux, "vue-3"), first, second, third)
}

func TestMoveSectionUnderNewParent(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	parent := seedTopSection(t, db, "vue-3", "Guide", "guide intro", 0)
	child := seedTopSection(t, db, "vue-3", "Components", "component docs", 1)

	rec := doJSON(t, mux, http.MethodPut,
		"/api/libraries/vue-3/sections/"+formatInt64(child)+"/move",
		map[string]any{"parent_id": parent})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body sectionResponse
	decodeBody(t, rec, &body)
	if body.ParentID == nil || *body.ParentID != parent {
		t.Errorf("parent_id = %v, want %d", body.ParentID, parent)
	}
	if body.Breadcrumb != "Guide > Components" {
		t.Errorf("breadcrumb = %q, want rebuilt path under the new parent", body.Breadcrumb)
	}
}

func TestMoveSectionBackToRoot(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	parent := seedTopSection(t, db, "vue-3", "Guide", "guide intro", 0)
	child := createChildSection(t, mux, "vue-3", parent, "Setup")

	rec := doJSON(t, mux, http.MethodPut,
		"/api/libraries/vue-3/sections/"+formatInt64(child)+"/move",
		map[string]any{"parent_id": nil})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body sectionResponse
	decodeBody(t, rec, &body)
	if body.ParentID != nil {
		t.Errorf("parent_id = %v, want null after promoting to root", body.ParentID)
	}
	if body.Breadcrumb != "Setup" {
		t.Errorf("breadcrumb = %q, want the plain title for a root section", body.Breadcrumb)
	}
}

func TestMoveSectionRejectsInvalidPayload(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(first) + "/move"

	cases := []struct {
		name    string
		payload map[string]any
		status  int
	}{
		{"missing direction and parent", map[string]any{}, http.StatusBadRequest},
		{"unknown direction", map[string]any{"direction": "sideways"}, http.StatusBadRequest},
		{"both direction and parent", map[string]any{"direction": "up", "parent_id": 1}, http.StatusBadRequest},
		{"unknown parent", map[string]any{"parent_id": 424242}, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodPut, path, tc.payload)
			requireStatus(t, rec, tc.status)
			requireJSONBody(t, rec)
		})
	}
}

func TestMoveSectionUnderOwnDescendantRejected(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	parent := seedTopSection(t, db, "vue-3", "Guide", "guide intro", 0)
	child := createChildSection(t, mux, "vue-3", parent, "Setup")

	rec := doJSON(t, mux, http.MethodPut,
		"/api/libraries/vue-3/sections/"+formatInt64(parent)+"/move",
		map[string]any{"parent_id": child})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
}

func listSections(t *testing.T, mux *http.ServeMux, libraryID string) *httptest.ResponseRecorder {
	return doJSON(t, mux, http.MethodGet, "/api/libraries/"+libraryID+"/sections", nil)
}

// createChildSection posts one section under parentID and returns its id.
func createChildSection(t *testing.T, mux *http.ServeMux, libraryID string, parentID int64, title string) int64 {
	t.Helper()
	rec := doJSON(t, mux, http.MethodPost, "/api/libraries/"+libraryID+"/sections", map[string]any{
		"parent_id": parentID,
		"title":     title,
		"content":   "content of " + title,
	})
	requireStatus(t, rec, http.StatusCreated)
	var body sectionResponse
	decodeBody(t, rec, &body)
	return body.ID
}
