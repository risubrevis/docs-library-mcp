package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// Regression matrix — one named httptest contract test per REST API scenario
// from the web-ui-and-api spec
// (openspec/changes/init-docs-library-mcp/specs/web-ui-and-api/spec.md).
//
// Every test drives the registered routes over an in-memory database and pins
// the HTTP status, the JSON response shape (key fields present), and — for the
// error scenarios — the shared { "error": string } body. Scenarios 1-29 run
// against the api package routes; the SPA-serving scenarios 30-32 are the
// server package's behavior and live in internal/server/regression_test.go.
// The task brief numbered the SPA group 29-31 right after error scenarios
// 26-29, duplicating "29"; this matrix numbers each scenario once, sequentially.
//
//  1. List active libraries ................................. TestRegression_ListActiveLibraries
//  2. Include inactive libraries ........................... TestRegression_IncludeInactiveLibraries
//  3. Create a library ..................................... TestRegression_CreateLibrary
//  4. Update library metadata .............................. TestRegression_UpdateLibraryMetadata
//  5. Delete a library ..................................... TestRegression_DeleteLibrary
//  6. Toggle library active state .......................... TestRegression_ToggleLibraryActiveState
//  7. Update library sort order ............................ TestRegression_UpdateLibrarySortOrder
//  8. List sections of a library ........................... TestRegression_ListSectionsOfLibrary
//  9. Create a section ..................................... TestRegression_CreateSection
// 10. Update a section ..................................... TestRegression_UpdateSection
// 11. Delete a section ..................................... TestRegression_DeleteSection
// 12. Toggle section active state .......................... TestRegression_ToggleSectionActiveState
// 13. Reorder with up or down .............................. TestRegression_ReorderSectionUpDown
// 14. Move under new parent ................................ TestRegression_MoveSectionUnderNewParent
// 15. Verify markdown before import ........................ TestRegression_VerifyMarkdownBeforeImport
// 16. Report verification warnings ......................... TestRegression_ReportVerificationWarnings
// 17. Import in create mode ................................ TestRegression_ImportCreateMode
// 18. Import in upsert mode ................................ TestRegression_ImportUpsertMode
// 19. Import in replace mode ............................... TestRegression_ImportReplaceMode
// 20. Per-file results for bulk import ..................... TestRegression_PerFileResultsBulkImport
// 21. Export a library ..................................... TestRegression_ExportLibrary
// 22. Search returns scored results ........................ TestRegression_SearchReturnsScoredResults
// 23. Maximum character limit is honored .................... TestRegression_SearchHonorsMaxChars
// 24. Result count limit is honored ......................... TestRegression_SearchHonorsLimit
// 25. Search with no matches ................................ TestRegression_SearchNoMatches
// 26. Invalid request payload ............................... TestRegression_InvalidRequestPayloadReturns400
// 27. Unknown resource ...................................... TestRegression_UnknownResourceReturns404
// 28. State conflict ........................................ TestRegression_StateConflictReturns409
// 29. Server-side failure ................................... TestRegression_ServerSideFailureReturns500
// 30. Serve the application root ............................ TestRegression_SPARootServesWebUI (internal/server)
// 31. SPA route fallback .................................... TestRegression_SPARouteFallbackServesIndex (internal/server)
// 32. Fully local assets .................................... TestRegression_SPAAssetsFullyLocal (internal/server)

// regressionDoc seeds the import and export scenarios: two top-level sections
// with distinctive content so re-import outcomes are observable.
const regressionDoc = `---
id: regression-lib
name: Regression Library
version: "1.0"
description: Original description
tags: [test]
active: true
---

# Getting Started

Install the binary and run the server.

# Reference

Commands, flags, and exit codes.
`

// regressionReDoc keeps the regression-lib id with replacement metadata and
// sections, so upsert and replace imports visibly overwrite stored data.
const regressionReDoc = `---
id: regression-lib
name: Regression Library
version: "1.1"
description: Replacement description
tags: [test, updated]
active: true
---

# Overview

Every section is new after this import.

# Advanced

Deeper material only present in this document.
`

// regressionSecondDoc is the second library of the bulk-import scenario.
const regressionSecondDoc = `---
id: regression-second
name: Second Library
version: "2.0"
description: Second bulk import
tags: [bulk]
active: true
---

# Operations

Health checks and uptime.
`

// regressionWarningsDoc trips the parser warning twice: the Shell root keeps
// no prose of its own, and Aliases has no content before the document ends.
const regressionWarningsDoc = `---
id: warning-lib
name: Warning Library
---

# Shell

## Aliases
`

// regressionFailDoc feeds the server-side failure scenario: an injected
// SQLite trigger (see TestRegression_ServerSideFailureReturns500) makes the
// sections of this library uninsertable.
const regressionFailDoc = `---
id: regression-fail
name: Failing Import
---

# Broken

Content that must never land.
`

// Shape assertions for the JSON contracts exercised by the scenarios below.
// Decoding responses into generic objects lets the tests require key presence
// instead of silently accepting zero-value struct fields.

// decodeObject decodes a JSON response body into a generic object.
func decodeObject(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	decodeBody(t, rec, &body)
	return body
}

// requireKeys fails the test when any key is missing from the decoded body.
func requireKeys(t *testing.T, body map[string]any, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if _, present := body[key]; !present {
			t.Errorf("response body missing key %q, body: %v", key, body)
		}
	}
}

// requireObjectArray extracts body[key] as a JSON array of objects.
func requireObjectArray(t *testing.T, body map[string]any, key string) []map[string]any {
	t.Helper()
	raw, present := body[key]
	if !present {
		t.Fatalf("response body missing key %q, body: %v", key, body)
	}
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("body[%q] = %T, want a JSON array", key, raw)
	}
	objects := make([]map[string]any, len(items))
	for i, item := range items {
		object, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("body[%q][%d] = %T, want a JSON object", key, i, item)
		}
		objects[i] = object
	}
	return objects
}

// requireItemKeys fails the test when any object lacks one of the keys.
func requireItemKeys(t *testing.T, items []map[string]any, keys ...string) {
	t.Helper()
	for i, item := range items {
		for _, key := range keys {
			if _, present := item[key]; !present {
				t.Errorf("item %d missing key %q, item: %v", i, key, item)
			}
		}
	}
}

// objectField extracts an object-valued field from a decoded body.
func objectField(t *testing.T, body map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := body[key].(map[string]any)
	if !ok {
		t.Fatalf("field %q = %T (%v), want a JSON object", key, body[key], body[key])
	}
	return value
}

// stringArray extracts a JSON array-of-strings field from a decoded body.
func stringArray(t *testing.T, body map[string]any, key string) []string {
	t.Helper()
	raw, ok := body[key].([]any)
	if !ok {
		t.Fatalf("field %q = %T (%v), want a JSON array", key, body[key], body[key])
	}
	values := make([]string, 0, len(raw))
	for i, item := range raw {
		value, ok := item.(string)
		if !ok {
			t.Fatalf("field %q[%d] = %T, want a string", key, i, item)
		}
		values = append(values, value)
	}
	return values
}

// jsonString reads a string field, failing the test on a type mismatch.
func jsonString(t *testing.T, item map[string]any, key string) string {
	t.Helper()
	value, ok := item[key].(string)
	if !ok {
		t.Fatalf("field %q = %T (%v), want a string", key, item[key], item[key])
	}
	return value
}

// jsonNumber reads a numeric field, failing the test on a type mismatch.
func jsonNumber(t *testing.T, item map[string]any, key string) float64 {
	t.Helper()
	value, ok := item[key].(float64)
	if !ok {
		t.Fatalf("field %q = %T (%v), want a number", key, item[key], item[key])
	}
	return value
}

// jsonBool reads a boolean field, failing the test on a type mismatch.
func jsonBool(t *testing.T, item map[string]any, key string) bool {
	t.Helper()
	value, ok := item[key].(bool)
	if !ok {
		t.Fatalf("field %q = %T (%v), want a boolean", key, item[key], item[key])
	}
	return value
}

// itemStrings collects a string field from every object in items.
func itemStrings(t *testing.T, items []map[string]any, key string) []string {
	t.Helper()
	values := make([]string, 0, len(items))
	for _, item := range items {
		values = append(values, jsonString(t, item, key))
	}
	return values
}

// requireErrorContract pins the shared error body contract: the expected
// status, the JSON content type, and a non-empty "error" message. It returns
// the message for further assertions.
func requireErrorContract(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	requireStatus(t, rec, status)
	requireJSONBody(t, rec)
	body := decodeObject(t, rec)
	requireKeys(t, body, "error")
	message := jsonString(t, body, "error")
	if message == "" {
		t.Error("error body carries an empty message")
	}
	return message
}

// Scenario 1: WHEN a client requests the library list without extra
// parameters, THEN it answers 200 with JSON containing the active libraries.
func TestRegression_ListActiveLibraries(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "legacy", Name: "Legacy", IsActive: false})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "libraries")
	items := requireObjectArray(t, body, "libraries")
	requireItemKeys(t, items,
		"id", "name", "version", "description", "tags", "is_active",
		"sort_order", "section_count", "created_at", "updated_at")

	if len(items) != 1 {
		t.Fatalf("library count = %d, want only the active library", len(items))
	}
	if id := jsonString(t, items[0], "id"); id != "vue-3" {
		t.Errorf("id = %q, want %q", id, "vue-3")
	}
	if !jsonBool(t, items[0], "is_active") {
		t.Error("the default listing must contain active libraries only")
	}
}

// Scenario 2: WHEN the list request sets the all query parameter to true,
// THEN the JSON additionally contains the inactive libraries.
func TestRegression_IncludeInactiveLibraries(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "legacy", Name: "Legacy", IsActive: false})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	requireStatus(t, rec, http.StatusOK)

	items := requireObjectArray(t, decodeObject(t, rec), "libraries")
	requireItemKeys(t, items, "id", "is_active")

	states := make(map[string]bool, len(items))
	for _, item := range items {
		states[jsonString(t, item, "id")] = jsonBool(t, item, "is_active")
	}
	if len(states) != 2 {
		t.Fatalf("all=true returned %d libraries, want the active and the inactive one", len(states))
	}
	if !states["vue-3"] || states["legacy"] {
		t.Errorf("active flags = %v, want vue-3 active and legacy inactive", states)
	}
}

// Scenario 3: WHEN valid library metadata is submitted, THEN the API answers
// 201 with the stored record.
func TestRegression_CreateLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/libraries", map[string]any{
		"name":        "Go",
		"version":     "1.22",
		"description": "The Go programming language",
		"tags":        []string{"backend", "systems"},
	})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "name", "version", "description", "tags",
		"is_active", "sort_order", "section_count", "created_at", "updated_at")

	if id := jsonString(t, body, "id"); id == "" {
		t.Error("created library must carry a generated id")
	}
	if got, want := jsonString(t, body, "name"), "Go"; got != want {
		t.Errorf("name = %q, want %q", got, want)
	}
	if got, want := jsonString(t, body, "version"), "1.22"; got != want {
		t.Errorf("version = %q, want %q", got, want)
	}
	if !jsonBool(t, body, "is_active") {
		t.Error("a freshly created library is active by default")
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries/"+jsonString(t, body, "id"), nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonString(t, decodeObject(t, stored), "description"), "The Go programming language"; got != want {
		t.Errorf("stored description = %q, want %q", got, want)
	}
}

// Scenario 4: WHEN updated metadata is submitted for an existing library,
// THEN the API answers 200 with the updated record.
func TestRegression_UpdateLibraryMetadata(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/vue-3", map[string]any{
		"description": "Progressive JavaScript framework",
		"tags":        []string{"frontend"},
	})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "name", "description", "tags", "updated_at")
	if got, want := jsonString(t, body, "description"), "Progressive JavaScript framework"; got != want {
		t.Errorf("description = %q, want %q", got, want)
	}
	if got, want := jsonString(t, body, "name"), "Vue.js"; got != want {
		t.Errorf("name = %q, want the untouched metadata to persist", want)
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonString(t, decodeObject(t, stored), "description"), "Progressive JavaScript framework"; got != want {
		t.Errorf("persisted description = %q, want %q", got, want)
	}
}

// Scenario 5: WHEN a library is deleted by id, THEN it is removed and no
// longer appears in listings.
func TestRegression_DeleteLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	seedTopSection(t, db, "vue-3", "Guide", "intro", 0)

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/vue-3", nil)
	requireStatus(t, rec, http.StatusNoContent)

	if gone := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil); gone.Code != http.StatusNotFound {
		t.Errorf("GET after delete = %d, want 404", gone.Code)
	}
	remaining := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	if ids := itemStrings(t, requireObjectArray(t, decodeObject(t, remaining), "libraries"), "id"); len(ids) != 0 {
		t.Errorf("listing after delete = %v, want the library removed", ids)
	}
}

// Scenario 6: WHEN the active state of an existing library is toggled, THEN
// the response reflects the new state.
func TestRegression_ToggleLibraryActiveState(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	off := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/active", map[string]any{"is_active": false})
	requireStatus(t, off, http.StatusOK)
	offBody := decodeObject(t, off)
	requireKeys(t, offBody, "id", "is_active", "updated_at")
	if jsonBool(t, offBody, "is_active") {
		t.Error("is_active = true, want the deactivated state")
	}

	defaultList := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	if ids := itemStrings(t, requireObjectArray(t, decodeObject(t, defaultList), "libraries"), "id"); len(ids) != 0 {
		t.Errorf("deactivated library still listed by default: %v", ids)
	}

	on := doJSON(t, mux, http.MethodPatch, "/api/libraries/vue-3/active", map[string]any{"is_active": true})
	requireStatus(t, on, http.StatusOK)
	if !jsonBool(t, decodeObject(t, on), "is_active") {
		t.Error("re-toggled library must come back active")
	}
	restored := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	if ids := itemStrings(t, requireObjectArray(t, decodeObject(t, restored), "libraries"), "id"); !slices.Equal(ids, []string{"vue-3"}) {
		t.Errorf("listing after reactivation = %v, want [vue-3]", ids)
	}
}

// Scenario 7: WHEN a new sort-order value is submitted for an existing
// library, THEN the order is applied and persists.
func TestRegression_UpdateLibrarySortOrder(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "docs", Name: "Docs", SortOrder: 0, IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "api-ref", Name: "API", SortOrder: 1, IsActive: true})
	seedLibraryRow(t, db, storage.Library{ID: "tutorials", Name: "Tutorials", SortOrder: 2, IsActive: true})

	rec := doJSON(t, mux, http.MethodPut, "/api/libraries/tutorials/order", map[string]any{"sort_order": 0})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "sort_order")
	if got, want := jsonNumber(t, body, "sort_order"), float64(0); got != want {
		t.Errorf("sort_order = %v, want %v", got, want)
	}

	listed := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	ids := itemStrings(t, requireObjectArray(t, decodeObject(t, listed), "libraries"), "id")
	wantOrder := []string{"tutorials", "docs", "api-ref"}
	if !slices.Equal(ids, wantOrder) {
		t.Errorf("listing order = %v, want %v", ids, wantOrder)
	}
}

// Scenario 8: WHEN the sections of an existing library are requested, THEN
// the API answers 200 with the JSON section list.
func TestRegression_ListSectionsOfLibrary(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections", nil)
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	items := requireObjectArray(t, decodeObject(t, rec), "sections")
	requireItemKeys(t, items,
		"id", "library_id", "parent_id", "title", "breadcrumb", "heading_level",
		"content", "token_estimate", "sort_order", "is_active", "created_at", "updated_at")

	if len(items) != 3 {
		t.Fatalf("section count = %d, want the three seeded siblings", len(items))
	}
	for i, item := range items {
		if got := jsonString(t, item, "library_id"); got != "vue-3" {
			t.Errorf("section %d library_id = %q, want %q", i, got, "vue-3")
		}
	}
	if got := jsonString(t, items[0], "title"); got != "Guide" {
		t.Errorf("first section = %q, want the lowest sort_order entry", got)
	}
}

// Scenario 9: WHEN valid section data is submitted, THEN the API answers 201
// with the stored record.
func TestRegression_CreateSection(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	rec := doJSON(t, mux, http.MethodPost, "/api/libraries/vue-3/sections", map[string]any{
		"title":         "Guide",
		"heading_level": 1,
		"content":       "Everything starts here.",
	})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "library_id", "parent_id", "title", "breadcrumb",
		"heading_level", "content", "token_estimate", "sort_order", "is_active")

	if got := jsonNumber(t, body, "id"); got < 1 {
		t.Errorf("id = %v, want a stored row id", got)
	}
	if got, want := jsonString(t, body, "library_id"), "vue-3"; got != want {
		t.Errorf("library_id = %q, want %q", got, want)
	}
	if got, want := jsonString(t, body, "breadcrumb"), "Guide"; got != want {
		t.Errorf("breadcrumb = %q, want %q", got, want)
	}
	if !jsonBool(t, body, "is_active") {
		t.Error("a freshly created section is active by default")
	}

	path := "/api/libraries/vue-3/sections/" + formatInt64(int64(jsonNumber(t, body, "id")))
	stored := doJSON(t, mux, http.MethodGet, path, nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonString(t, decodeObject(t, stored), "content"), "Everything starts here."; got != want {
		t.Errorf("stored content = %q, want %q", got, want)
	}
}

// Scenario 10: WHEN updated content or metadata is submitted for an existing
// section, THEN the API answers 200 with the updated record.
func TestRegression_UpdateSection(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(first)

	rec := doJSON(t, mux, http.MethodPut, path, map[string]any{
		"title":   "Renamed",
		"content": "completely new content",
	})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "title", "content", "breadcrumb", "updated_at")
	if got, want := jsonString(t, body, "title"), "Renamed"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := jsonString(t, body, "content"), "completely new content"; got != want {
		t.Errorf("content = %q, want %q", got, want)
	}

	stored := doJSON(t, mux, http.MethodGet, path, nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonString(t, decodeObject(t, stored), "content"), "completely new content"; got != want {
		t.Errorf("persisted content = %q, want %q", got, want)
	}
}

// Scenario 11: WHEN a section is deleted by id, THEN it is removed from the
// section tree.
func TestRegression_DeleteSection(t *testing.T) {
	db, mux := newTestAPI(t)
	first, second, third := seedSiblings(t, db, "vue-3")

	rec := doJSON(t, mux, http.MethodDelete, "/api/libraries/vue-3/sections/"+formatInt64(third), nil)
	requireStatus(t, rec, http.StatusNoContent)

	if gone := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(third), nil); gone.Code != http.StatusNotFound {
		t.Errorf("GET after delete = %d, want 404", gone.Code)
	}
	requireSectionIDs(t, listSections(t, mux, "vue-3"), first, second)
}

// Scenario 12: WHEN the active state of an existing section is toggled, THEN
// the response reflects the new state.
func TestRegression_ToggleSectionActiveState(t *testing.T) {
	db, mux := newTestAPI(t)
	first, _, _ := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(first)

	off := doJSON(t, mux, http.MethodPatch, path+"/active", map[string]any{"is_active": false})
	requireStatus(t, off, http.StatusOK)
	offBody := decodeObject(t, off)
	requireKeys(t, offBody, "id", "is_active", "updated_at")
	if jsonBool(t, offBody, "is_active") {
		t.Error("is_active = true, want the deactivated state")
	}

	stored := doJSON(t, mux, http.MethodGet, path, nil)
	requireStatus(t, stored, http.StatusOK)
	if jsonBool(t, decodeObject(t, stored), "is_active") {
		t.Error("the new active state must persist")
	}

	on := doJSON(t, mux, http.MethodPatch, path+"/active", map[string]any{"is_active": true})
	requireStatus(t, on, http.StatusOK)
	if !jsonBool(t, decodeObject(t, on), "is_active") {
		t.Error("re-toggled section must come back active")
	}
}

// Scenario 13: WHEN a move request specifies direction up or down, THEN the
// position changes and persists.
func TestRegression_ReorderSectionUpDown(t *testing.T) {
	db, mux := newTestAPI(t)
	first, second, third := seedSiblings(t, db, "vue-3")
	path := "/api/libraries/vue-3/sections/" + formatInt64(second) + "/move"

	up := doJSON(t, mux, http.MethodPut, path, map[string]any{"direction": storage.DirectionUp})
	requireStatus(t, up, http.StatusOK)
	requireKeys(t, decodeObject(t, up), "id", "sort_order")

	requireSectionIDs(t, listSections(t, mux, "vue-3"), second, first, third)

	down := doJSON(t, mux, http.MethodPut, path, map[string]any{"direction": storage.DirectionDown})
	requireStatus(t, down, http.StatusOK)
	requireSectionIDs(t, listSections(t, mux, "vue-3"), first, second, third)
}

// Scenario 14: WHEN a move request specifies a new parent for an existing
// section, THEN the section becomes that parent's child and persists.
func TestRegression_MoveSectionUnderNewParent(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})
	parent := seedTopSection(t, db, "vue-3", "Guide", "guide intro", 0)
	child := seedTopSection(t, db, "vue-3", "Components", "component docs", 1)

	rec := doJSON(t, mux, http.MethodPut,
		"/api/libraries/vue-3/sections/"+formatInt64(child)+"/move",
		map[string]any{"parent_id": parent})
	requireStatus(t, rec, http.StatusOK)

	body := decodeObject(t, rec)
	requireKeys(t, body, "id", "parent_id", "breadcrumb")
	if got, want := jsonNumber(t, body, "parent_id"), float64(parent); got != want {
		t.Errorf("parent_id = %v, want %v", got, want)
	}
	if got, want := jsonString(t, body, "breadcrumb"), "Guide > Components"; got != want {
		t.Errorf("breadcrumb = %q, want %q", got, want)
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/sections/"+formatInt64(child), nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonNumber(t, decodeObject(t, stored), "parent_id"), float64(parent); got != want {
		t.Errorf("persisted parent_id = %v, want %v", got, want)
	}
}

// Scenario 15: WHEN markdown is submitted for verification, THEN the response
// carries the prospective section tree and statistics and no stored data
// changes.
func TestRegression_VerifyMarkdownBeforeImport(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "keeper", Name: "Keeper", IsActive: true})

	rec := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{"content": regressionDoc})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "ok", "library", "sections", "errors", "warnings", "stats")
	if !jsonBool(t, body, "ok") {
		t.Errorf("verify should pass: errors=%v warnings=%v", body["errors"], body["warnings"])
	}

	library := objectField(t, body, "library")
	requireKeys(t, library, "id", "name", "version", "description", "tags", "is_active")
	if got, want := jsonString(t, library, "id"), "regression-lib"; got != want {
		t.Errorf("verified library id = %q, want %q", got, want)
	}

	sections := requireObjectArray(t, body, "sections")
	requireItemKeys(t, sections, "title", "breadcrumb", "heading_level", "content", "token_estimate", "sort_order")
	if len(sections) != 2 {
		t.Errorf("verified section count = %d, want the two parsed sections", len(sections))
	}

	stats := objectField(t, body, "stats")
	requireKeys(t, stats, "section_count", "heading_tree", "avg_chunk_size", "max_chunk_size", "max_nesting_depth")
	if got, want := jsonNumber(t, stats, "section_count"), float64(2); got != want {
		t.Errorf("stats.section_count = %v, want %v", got, want)
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	ids := itemStrings(t, requireObjectArray(t, decodeObject(t, stored), "libraries"), "id")
	if !slices.Equal(ids, []string{"keeper"}) {
		t.Errorf("verify must not touch stored data, listing = %v", ids)
	}
}

// Scenario 16: WHEN the submitted content would produce warnings during
// import, THEN the warnings are included in the response without failing it.
func TestRegression_ReportVerificationWarnings(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{"content": regressionWarningsDoc})
	requireStatus(t, rec, http.StatusOK)

	body := decodeObject(t, rec)
	requireKeys(t, body, "ok", "errors", "warnings")
	if !jsonBool(t, body, "ok") {
		t.Error("warnings must not fail verification")
	}
	if got := stringArray(t, body, "errors"); len(got) != 0 {
		t.Errorf("errors = %v, want none for a warnings-only document", got)
	}

	warnings := stringArray(t, body, "warnings")
	if len(warnings) == 0 {
		t.Fatal("want the parser warnings to be reported")
	}
	for _, warning := range warnings {
		if !strings.HasPrefix(warning, "empty section") {
			t.Errorf("warning %q does not name an empty section", warning)
		}
	}
	if !containsAll(strings.Join(warnings, "\n"), `empty section "Shell > Aliases"`) {
		t.Errorf("warnings should name the empty section by breadcrumb: %v", warnings)
	}
}

// Scenario 17: WHEN an import is executed with the create mode, THEN the
// content is stored as a new library.
func TestRegression_ImportCreateMode(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "create"})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "library_id", "section_count", "warnings", "replaced")
	if got, want := jsonString(t, body, "library_id"), "regression-lib"; got != want {
		t.Errorf("library_id = %q, want %q", got, want)
	}
	if got, want := jsonNumber(t, body, "section_count"), float64(2); got != want {
		t.Errorf("section_count = %v, want %v", got, want)
	}
	if jsonBool(t, body, "replaced") {
		t.Error("a create-mode import must not report a replacement")
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries/regression-lib", nil)
	requireStatus(t, stored, http.StatusOK)
}

// importExistingThen seeds regressionDoc with a create-mode import and
// re-imports replacement in the requested mode.
func importExistingThen(t *testing.T, mux *http.ServeMux, replacement, mode string) *httptest.ResponseRecorder {
	t.Helper()
	initial := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "create"})
	if initial.Code != http.StatusCreated {
		t.Fatalf("seed initial import: status = %d, body: %s", initial.Code, initial.Body.String())
	}
	return doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": replacement, "mode": mode})
}

// requireReimportedTree asserts the replacement document landed: the library
// carries the replacement description and the section titles are the new set.
func requireReimportedTree(t *testing.T, mux *http.ServeMux, libraryID string) {
	t.Helper()
	stored := doJSON(t, mux, http.MethodGet, "/api/libraries/"+libraryID, nil)
	requireStatus(t, stored, http.StatusOK)
	if got, want := jsonString(t, decodeObject(t, stored), "description"), "Replacement description"; got != want {
		t.Errorf("description = %q, want %q", got, want)
	}

	var tree sectionListResponse
	decodeBody(t, listSections(t, mux, libraryID), &tree)
	titles := make([]string, 0, len(tree.Sections))
	for _, section := range tree.Sections {
		titles = append(titles, section.Title)
	}
	wantTitles := []string{"Overview", "Advanced"}
	if !slices.Equal(titles, wantTitles) {
		t.Errorf("sections after re-import = %v, want %v", titles, wantTitles)
	}
}

// Scenario 18: WHEN an import is executed with the upsert mode, THEN the
// matching entries are updated and the rest created.
func TestRegression_ImportUpsertMode(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := importExistingThen(t, mux, regressionReDoc, "upsert")
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "library_id", "section_count", "replaced")
	if got, want := jsonString(t, body, "library_id"), "regression-lib"; got != want {
		t.Errorf("library_id = %q, want the matching entry updated", got)
	}
	if !jsonBool(t, body, "replaced") {
		t.Error("upsert of an existing library must report the replacement")
	}

	requireReimportedTree(t, mux, "regression-lib")
}

// Scenario 19: WHEN an import is executed with the replace mode, THEN the
// existing library is replaced.
func TestRegression_ImportReplaceMode(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := importExistingThen(t, mux, regressionReDoc, "replace")
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "library_id", "section_count", "replaced")
	if !jsonBool(t, body, "replaced") {
		t.Error("replace of an existing library must report the replacement")
	}

	requireReimportedTree(t, mux, "regression-lib")
}

// Scenario 20: WHEN an import request contains multiple markdown files, THEN
// the response reports the outcome for every file.
func TestRegression_PerFileResultsBulkImport(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{
		"files": []map[string]string{
			{"filename": "regression.md", "content": regressionDoc},
			{"filename": "second.md", "content": regressionSecondDoc},
		},
	})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "results")
	results := requireObjectArray(t, body, "results")
	requireItemKeys(t, results, "filename", "ok", "library_id", "section_count", "replaced", "warnings")

	if len(results) != 2 {
		t.Fatalf("results = %d, want one outcome per file", len(results))
	}
	wantLibraries := []string{"regression-lib", "regression-second"}
	for i, result := range results {
		if !jsonBool(t, result, "ok") {
			t.Errorf("file %q must report success, outcome: %v", jsonString(t, result, "filename"), result)
		}
		if got, want := jsonString(t, result, "library_id"), wantLibraries[i]; got != want {
			t.Errorf("file %d library_id = %q, want %q", i, got, want)
		}
	}

	listed := doJSON(t, mux, http.MethodGet, "/api/libraries", nil)
	ids := itemStrings(t, requireObjectArray(t, decodeObject(t, listed), "libraries"), "id")
	slices.Sort(ids)
	if !slices.Equal(ids, wantLibraries) {
		t.Errorf("listing after bulk import = %v, want %v", ids, wantLibraries)
	}
}

// Scenario 21: WHEN export is requested for an existing library, THEN the API
// returns the library as a markdown document.
func TestRegression_ExportLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	imported := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "create"})
	requireStatus(t, imported, http.StatusCreated)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/regression-lib/export", nil)
	requireStatus(t, rec, http.StatusOK)
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/markdown") {
		t.Errorf("content type = %q, want a markdown document", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "regression-lib.md") {
		t.Errorf("content disposition = %q, want the library file name", got)
	}

	document := rec.Body.String()
	if !containsAll(document,
		"id: regression-lib",
		"name: Regression Library",
		"# Getting Started",
		"Install the binary and run the server.",
		"# Reference",
	) {
		t.Errorf("export must carry the front matter and every section:\n%s", document)
	}
}

// Scenario 22: WHEN a search is executed against a selected library with a
// query, THEN the results carry BM25 relevance scores and a markdown
// rendering.
func TestRegression_SearchReturnsScoredResults(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "vue-3", "query": "reactivity"})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "results", "total_found", "truncated", "markdown")
	results := requireObjectArray(t, body, "results")
	requireItemKeys(t, results, "library_id", "library_name", "section_id", "breadcrumb", "title", "content", "score")

	if len(results) != 1 {
		t.Fatalf("results = %d, want the one reactivity section", len(results))
	}
	result := results[0]
	if got, want := jsonString(t, result, "title"), "Reactivity"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := jsonString(t, result, "library_id"), "vue-3"; got != want {
		t.Errorf("library_id = %q, want %q", got, want)
	}
	if got, want := jsonString(t, result, "library_name"), "Vue.js"; got != want {
		t.Errorf("library_name = %q, want %q", got, want)
	}
	if got := jsonNumber(t, result, "section_id"); got < 1 {
		t.Errorf("section_id = %v, want the stored section", got)
	}
	if score := jsonNumber(t, result, "score"); score >= 0 {
		t.Errorf("score = %v, want a negative BM25 score for a match", score)
	}
	if got := jsonString(t, result, "content"); got == "" {
		t.Error("result content must carry the matched fragment")
	}
	if got := jsonString(t, body, "markdown"); !containsAll(got, "## Reactivity", "section_id:") {
		t.Errorf("markdown response missing the rendered blocks: %q", got)
	}
}

// Scenario 23: WHEN a search is executed with a max_chars limit, THEN the
// response text stays within the budget.
func TestRegression_SearchHonorsMaxChars(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	const budget = 100
	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{
		"library_id": "vue-3",
		"query":      "vue",
		"max_chars":  budget,
	})
	requireStatus(t, rec, http.StatusOK)

	body := decodeObject(t, rec)
	requireKeys(t, body, "results", "total_found", "truncated", "markdown")
	results := requireObjectArray(t, body, "results")
	if len(results) == 0 {
		t.Fatal("want packed results within the budget")
	}
	for _, result := range results {
		size := len(jsonString(t, result, "content"))
		if size > budget {
			t.Errorf("result %q content is %d chars, budget is %d", jsonString(t, result, "title"), size, budget)
		}
	}
	if got := jsonNumber(t, body, "total_found"); got != 3 {
		t.Errorf("total_found = %v, want all hits before packing (3)", got)
	}
	if !jsonBool(t, body, "truncated") {
		t.Error("a 100-char budget cannot fit three sections, want truncated=true")
	}
}

// Scenario 24: WHEN a search is executed with a result limit, THEN no more
// than the limit number of results comes back.
func TestRegression_SearchHonorsLimit(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	const limit = 2
	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{
		"library_id": "vue-3",
		"query":      "vue",
		"limit":      limit,
	})
	requireStatus(t, rec, http.StatusOK)

	body := decodeObject(t, rec)
	results := requireObjectArray(t, body, "results")
	if len(results) != limit {
		t.Errorf("results = %d, want no more than %d", len(results), limit)
	}
}

// Scenario 25: WHEN a query matches nothing in the selected library, THEN the
// API answers 200 with an empty result list.
func TestRegression_SearchNoMatches(t *testing.T) {
	db, mux := newTestAPI(t)
	seedSearchData(t, db)

	rec := doJSON(t, mux, http.MethodPost, "/api/search", map[string]any{"library_id": "vue-3", "query": "zzzunfindable"})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "results", "total_found", "truncated", "markdown")
	if results := requireObjectArray(t, body, "results"); len(results) != 0 {
		t.Errorf("results = %v, want an empty list", results)
	}
	if got := jsonNumber(t, body, "total_found"); got != 0 {
		t.Errorf("total_found = %v, want 0", got)
	}
}

// Scenario 26: WHEN a request is submitted with missing or invalid fields,
// THEN the API answers 400 with the shared JSON error body.
func TestRegression_InvalidRequestPayloadReturns400(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	cases := []struct {
		name    string
		method  string
		path    string
		payload any
	}{
		{"missing library name", http.MethodPost, "/api/libraries", map[string]any{}},
		{"empty library name", http.MethodPost, "/api/libraries", map[string]any{"name": ""}},
		{"missing section title", http.MethodPost, "/api/libraries/vue-3/sections", map[string]any{"content": "orphan"}},
		{"unknown import mode", http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "destroy"}},
		{"blank search query", http.MethodPost, "/api/search", map[string]any{"library_id": "vue-3", "query": "   "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireErrorContract(t, doJSON(t, mux, tc.method, tc.path, tc.payload), http.StatusBadRequest)
		})
	}
}

// Scenario 27: WHEN any endpoint is addressed with an id that does not exist,
// THEN the API answers 404 with the shared JSON error body.
func TestRegression_UnknownResourceReturns404(t *testing.T) {
	db, mux := newTestAPI(t)
	seedLibraryRow(t, db, storage.Library{ID: "vue-3", Name: "Vue.js", IsActive: true})

	cases := []struct {
		name    string
		method  string
		path    string
		payload any
	}{
		{"get unknown library", http.MethodGet, "/api/libraries/missing", nil},
		{"update unknown library", http.MethodPut, "/api/libraries/missing", map[string]any{"name": "Ghost"}},
		{"delete unknown library", http.MethodDelete, "/api/libraries/missing", nil},
		{"toggle unknown library", http.MethodPatch, "/api/libraries/missing/active", map[string]any{"is_active": true}},
		{"list sections of unknown library", http.MethodGet, "/api/libraries/missing/sections", nil},
		{"get unknown section", http.MethodGet, "/api/libraries/vue-3/sections/424242", nil},
		{"export unknown library", http.MethodGet, "/api/libraries/missing/export", nil},
		{"search unknown library", http.MethodPost, "/api/search", map[string]any{"library_id": "missing", "query": "vue"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireErrorContract(t, doJSON(t, mux, tc.method, tc.path, tc.payload), http.StatusNotFound)
		})
	}
}

// Scenario 28: WHEN a request conflicts with the current stored state, THEN
// the API answers 409 with the shared JSON error body.
func TestRegression_StateConflictReturns409(t *testing.T) {
	_, mux := newTestAPI(t)

	created := doJSON(t, mux, http.MethodPost, "/api/libraries", map[string]any{"name": "Vue", "version": "3"})
	requireStatus(t, created, http.StatusCreated)

	duplicate := doJSON(t, mux, http.MethodPost, "/api/libraries", map[string]any{"name": "Vue", "version": "3"})
	if message := requireErrorContract(t, duplicate, http.StatusConflict); !strings.Contains(message, "already exists") {
		t.Errorf("conflict error should name the existing library: %q", message)
	}

	imported := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "create"})
	requireStatus(t, imported, http.StatusCreated)

	reimport := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionDoc, "mode": "create"})
	if message := requireErrorContract(t, reimport, http.StatusConflict); !strings.Contains(message, "already exists") {
		t.Errorf("import conflict error should name the existing library: %q", message)
	}
}

// Scenario 29: WHEN an unexpected server-side failure prevents a request from
// completing, THEN the API answers 500 with the JSON error body. The failure
// is injected through a SQLite trigger, mirroring the CLI atomicity test, so
// no production code needs to fail on purpose.
func TestRegression_ServerSideFailureReturns500(t *testing.T) {
	db, mux := newTestAPI(t)

	if _, err := db.Exec(`CREATE TRIGGER regression_fail_sections
		BEFORE INSERT ON sections
		WHEN NEW.library_id = 'regression-fail'
		BEGIN
			SELECT RAISE(ABORT, 'injected regression failure');
		END`); err != nil {
		t.Fatalf("inject server-side failure trigger: %v", err)
	}

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": regressionFailDoc, "mode": "create"})
	requireStatus(t, rec, http.StatusInternalServerError)
	requireJSONBody(t, rec)

	body := decodeObject(t, rec)
	requireKeys(t, body, "error", "errors", "warnings")
	if got := stringArray(t, body, "errors"); len(got) == 0 {
		t.Error("the failure must be explained in the errors list")
	}

	stored := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	if ids := itemStrings(t, requireObjectArray(t, decodeObject(t, stored), "libraries"), "id"); len(ids) != 0 {
		t.Errorf("the failed import must not leave data behind, listing = %v", ids)
	}
}
