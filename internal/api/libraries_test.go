package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

func TestListLibrariesReturnsActiveOnly(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "legacy", Name: "Legacy", IsActive: false})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body libraryListResponse
	decodeBody(t, rec, &body)
	if len(body.Libraries) != 1 {
		t.Fatalf("library count = %d, want 1 (%+v)", len(body.Libraries), body.Libraries)
	}
	library := body.Libraries[0]
	if library.ID != "vue-3" || library.Name != "Vue.js" || !library.IsActive {
		t.Errorf("active library mismatch: %+v", library)
	}
}

func TestListLibrariesIncludesInactiveWithAll(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "legacy", Name: "Legacy", IsActive: false})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	requireStatus(t, rec, http.StatusOK)

	var body libraryListResponse
	decodeBody(t, rec, &body)
	ids := libraryIDs(body.Libraries)
	if !reflect.DeepEqual(ids, []string{"vue-3", "legacy"}) {
		t.Errorf("ids = %v, want both libraries", ids)
	}
}

func TestListLibrariesCarriesSectionCount(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedTopSection(t, db, "vue-3", "Guide", "intro", 0)
	seedTopSection(t, db, "vue-3", "Setup", "steps", 1)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	requireStatus(t, rec, http.StatusOK)

	var body libraryListResponse
	decodeBody(t, rec, &body)
	if len(body.Libraries) != 1 || body.Libraries[0].SectionCount != 2 {
		t.Fatalf("libraries = %+v, want one library with 2 sections", body.Libraries)
	}
}

func TestCreateLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/libraries", map[string]any{
		"name":        "Go",
		"version":     "1.22",
		"description": "The Go programming language",
		"tags":        []string{"backend", "systems"},
	})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	var body libraryResponse
	decodeBody(t, rec, &body)
	if body.ID != "go-1-22" {
		t.Errorf("id = %q, want the name+version slug %q", body.ID, "go-1-22")
	}
	if body.Name != "Go" || body.Version != "1.22" || !body.IsActive {
		t.Errorf("created library mismatch: %+v", body)
	}
	if body.IsActive != true || body.SectionCount != 0 {
		t.Errorf("fresh library should be active with no sections: %+v", body)
	}
	if !reflect.DeepEqual(body.Tags, []string{"backend", "systems"}) {
		t.Errorf("tags = %v, want [backend systems]", body.Tags)
	}
}

func TestCreateLibraryRequiresName(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/libraries", map[string]any{"name": ""})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
	if errorMessage(t, rec) == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestCreateLibraryRejectsMalformedJSON(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doRaw(t, mux, http.MethodPost, "/api/libraries", "{not json")
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
}

func TestGetLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", Version: "3.5", IsActive: true})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body libraryResponse
	decodeBody(t, rec, &body)
	if body.ID != "vue-3" || body.Version != "3.5" {
		t.Errorf("library mismatch: %+v", body)
	}
}

func TestGetLibraryCountsSections(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedTopSection(t, db, "vue-3", "Guide", "intro", 0)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil)
	requireStatus(t, rec, http.StatusOK)

	var body libraryResponse
	decodeBody(t, rec, &body)
	if body.SectionCount != 1 {
		t.Errorf("section_count = %d, want 1", body.SectionCount)
	}
}

func TestGetUnknownLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/nope", nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
	if errorMessage(t, rec) == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestUpdateLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3", map[string]any{
		"description": "Progressive framework",
		"tags":        []string{"frontend"},
	})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body libraryResponse
	decodeBody(t, rec, &body)
	if body.Description != "Progressive framework" || !reflect.DeepEqual(body.Tags, []string{"frontend"}) {
		t.Errorf("update not applied: %+v", body)
	}

	reloaded := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil)
	requireStatus(t, reloaded, http.StatusOK)
	var persisted libraryResponse
	decodeBody(t, reloaded, &persisted)
	if persisted.Description != "Progressive framework" {
		t.Errorf("description did not persist: %+v", persisted)
	}
}

func TestUpdateLibraryRejectsEmptyName(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3", map[string]any{"name": ""})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)
	if errorMessage(t, rec) == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestDeleteLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedTopSection(t, db, "vue-3", "Guide", "intro", 0)

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/vue-3", nil)
	requireStatus(t, rec, http.StatusNoContent)

	if gone := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil); gone.Code != http.StatusNotFound {
		t.Errorf("deleted library fetch = %d, want 404", gone.Code)
	}
	if _, err := db.GetLibrary(context.Background(), "vue-3"); !storage.IsNotFound(err) {
		t.Errorf("library still stored after delete: %v", err)
	}
}

func TestDeleteUnknownLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/nope", nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
}

func TestToggleLibraryActive(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	disable := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/active", map[string]any{"is_active": false})
	requireStatus(t, disable, http.StatusOK)

	var disabled libraryResponse
	decodeBody(t, disable, &disabled)
	if disabled.IsActive {
		t.Errorf("library should be inactive: %+v", disabled)
	}
	if listed := doJSON(t, mux, http.MethodGet, "/api/libraries", nil); listContains(listed, "vue-3") {
		t.Error("inactive library must not appear in the default list")
	}

	enable := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/active", map[string]any{"is_active": true})
	requireStatus(t, enable, http.StatusOK)

	var enabled libraryResponse
	decodeBody(t, enable, &enabled)
	if !enabled.IsActive {
		t.Errorf("library should be active again: %+v", enabled)
	}
}

func TestToggleLibraryActiveRequiresValue(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/active", map[string]any{})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)

	unknown := doJSON(t, mux, http.MethodPatch, "/api/libraries/nope/active", map[string]any{"is_active": true})
	requireStatus(t, unknown, http.StatusNotFound)
}

func TestUpdateLibraryOrder(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "docs", Name: "Docs", SortOrder: 0, IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "api-ref", Name: "API", SortOrder: 1, IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "tutorials", Name: "Tutorials", SortOrder: 2, IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/tutorials/order", map[string]any{"sort_order": 0})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body libraryResponse
	decodeBody(t, rec, &body)
	if body.SortOrder != 0 {
		t.Errorf("sort_order = %d, want 0", body.SortOrder)
	}

	list := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	requireStatus(t, list, http.StatusOK)
	var listed libraryListResponse
	decodeBody(t, list, &listed)
	if !reflect.DeepEqual(libraryIDs(listed.Libraries), []string{"tutorials", "docs", "api-ref"}) {
		t.Errorf("order after reorder = %v", libraryIDs(listed.Libraries))
	}
}

func TestUpdateLibraryOrderRejectsNegative(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "docs", Name: "Docs", IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/docs/order", map[string]any{"sort_order": -1})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)

	missingField := doJSON(t, mux, http.MethodPut, "/api/libraries/docs/order", map[string]any{})
	requireStatus(t, missingField, http.StatusBadRequest)

	unknown := doJSON(t, mux, http.MethodPut, "/api/libraries/nope/order", map[string]any{"sort_order": 0})
	requireStatus(t, unknown, http.StatusNotFound)
}

func libraryIDs(libraries []libraryResponse) []string {
	ids := make([]string, 0, len(libraries))
	for _, library := range libraries {
		ids = append(ids, library.ID)
	}
	return ids
}

func listContains(rec *httptest.ResponseRecorder, id string) bool {
	var body libraryListResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	for _, library := range body.Libraries {
		if library.ID == id {
			return true
		}
	}
	return false
}
