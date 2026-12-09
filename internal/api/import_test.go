package api

import (
	"net/http"
	"strings"
	"testing"
)

const importDoc = `---
id: vue-3
name: Vue.js
version: "3.5"
description: Progressive JavaScript framework
tags: [frontend]
active: true
---

# Guide

Everything starts here.

## Setup

Install with npm.
`

// reimportDoc keeps the same library id but different metadata and sections,
// so upsert/replace imports are observable.
const reimportDoc = `---
id: vue-3
name: Vue.js
version: "3.5"
description: Updated description
tags: [frontend, reactive]
active: true
---

# Overview

Refreshed overview content.
`

const invalidImportDoc = `---
version: "3.5"
---

# Guide

Missing the name field.
`

const unclosedImportDoc = "---\nid: vue-3\nname: Vue.js\n"

// bulkGoDoc is a second library for bulk-import tests with a distinct id.
const bulkGoDoc = `---
id: go-1
name: Go
version: "1.22"
description: The Go programming language
tags: [backend]
active: true
---

# Modules

Organize code into packages.
`

func TestVerifyImport(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{"content": importDoc})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body verifyReport
	decodeBody(t, rec, &body)
	if !body.OK {
		t.Errorf("verify should pass: errors=%v warnings=%v", body.Errors, body.Warnings)
	}
	if body.Library.ID != "vue-3" || body.Library.Name != "Vue.js" || !body.Library.IsActive {
		t.Errorf("library meta mismatch: %+v", body.Library)
	}
	if len(body.Sections) != 2 {
		t.Fatalf("section count = %d, want 2 (%+v)", len(body.Sections), body.Sections)
	}
	if body.Sections[1].Breadcrumb != "Guide > Setup" {
		t.Errorf("nested breadcrumb = %q, want the prospective tree path", body.Sections[1].Breadcrumb)
	}
	if body.Stats.SectionCount != 2 || body.Stats.MaxNestingDepth != 2 {
		t.Errorf("stats mismatch: %+v", body.Stats)
	}
	if !strings.Contains(body.Stats.HeadingTree, "Setup") {
		t.Errorf("heading tree should outline all sections: %q", body.Stats.HeadingTree)
	}

	if count := countLibraries(t, mux); count != 0 {
		t.Errorf("verify must not write anything: %d libraries stored", count)
	}
}

func TestVerifyImportReportsErrorsWithoutWriting(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{"content": invalidImportDoc})
	requireStatus(t, rec, http.StatusOK)

	var body verifyReport
	decodeBody(t, rec, &body)
	if body.OK {
		t.Error("unexpected: document is missing the name field")
		return
	}
	if len(body.Errors) == 0 {
		t.Error("errors should report the missing name")
	}

	if count := countLibraries(t, mux); count != 0 {
		t.Errorf("verify must not write anything: %d libraries stored", count)
	}
}

func TestVerifyImportRequiresContent(t *testing.T) {
	_, mux := newTestAPI(t)

	empty := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{})
	requireStatus(t, empty, http.StatusBadRequest)
	requireJSONBody(t, empty)

	malformed := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{"content": unclosedImportDoc})
	requireStatus(t, malformed, http.StatusBadRequest)
	requireJSONBody(t, malformed)
	if errorMessage(t, malformed) == "" {
		t.Error("expected a non-empty parse error message")
	}
}

// TestVerifyImportRejectsFiles holds the bulk-form boundary (no bulk-verify
// implemented): a files submission must answer 400 instead of silently
// checking only the content field.
func TestVerifyImportRejectsFiles(t *testing.T) {
	_, mux := newTestAPI(t)

	// Both content and files in one body must still refuse on the bulk
	// boundary, not verify the content part silently.
	rejection := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{
		"content": importDoc,
		"files":   []map[string]string{{"filename": "vue.md", "content": importDoc}},
	})
	requireStatus(t, rejection, http.StatusBadRequest)
	requireJSONBody(t, rejection)
	if message := errorMessage(t, rejection); !strings.Contains(message, "files") {
		t.Errorf("rejection should name the unsupported files field: %q", message)
	}

	// A files-only submission (no content at all) must still be refused
	// on the bulk boundary, not by a misleading content error.
	filesOnly := doJSON(t, mux, http.MethodPost, "/api/import/verify", map[string]any{
		"files": []map[string]string{{"filename": "vue.md", "content": importDoc}},
	})
	requireStatus(t, filesOnly, http.StatusBadRequest)
	if count := countLibraries(t, mux); count != 0 {
		t.Errorf("verify must not write anything: %d libraries stored", count)
	}
}

// TestImportEmptyFilesArrayCountsAsUnset holds the len-based criterion: an
// empty files array is unset, so it never conflicts with content and a
// files-only-empty body is simply a payload error.
func TestImportEmptyFilesArrayCountsAsUnset(t *testing.T) {
	_, mux := newTestAPI(t)

	contentPlusEmpty := doJSON(t, mux, http.MethodPost, "/api/import",
		map[string]any{"content": importDoc, "files": []importFileRequest{}})
	requireStatus(t, contentPlusEmpty, http.StatusCreated)

	emptyOnly := doJSON(t, mux, http.MethodPost, "/api/import",
		map[string]any{"files": []importFileRequest{}})
	requireStatus(t, emptyOnly, http.StatusBadRequest)
	requireJSONBody(t, emptyOnly)
}

func TestImportCreateMode(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
	requireStatus(t, rec, http.StatusCreated)
	requireJSONBody(t, rec)

	var body importResultResponse
	decodeBody(t, rec, &body)
	if body.LibraryID != "vue-3" || body.SectionCount != 2 || body.Replaced {
		t.Errorf("import result mismatch: %+v", body)
	}

	sections := listSections(t, mux, "vue-3")
	requireStatus(t, sections, http.StatusOK)
	var list sectionListResponse
	decodeBody(t, sections, &list)
	if len(list.Sections) != 2 || list.Sections[1].Breadcrumb != "Guide > Setup" {
		t.Fatalf("imported sections mismatch: %+v", list.Sections)
	}
	if !list.Sections[0].IsActive {
		t.Error("imported sections should be active")
	}
}

func TestImportDefaultsToCreateMode(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc})
	requireStatus(t, rec, http.StatusCreated)
	if count := countLibraries(t, mux); count != 1 {
		t.Errorf("library count = %d, want 1", count)
	}
}

func TestImportCreateModeConflicts(t *testing.T) {
	_, mux := newTestAPI(t)

	first := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
	requireStatus(t, first, http.StatusCreated)

	second := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
	requireStatus(t, second, http.StatusConflict)
	requireJSONBody(t, second)
	if !strings.Contains(errorMessage(t, second), "already exists") {
		t.Errorf("conflict should name the existing library: %q", errorMessage(t, second))
	}

	if count := countLibraries(t, mux); count != 1 {
		t.Errorf("failed import must leave the store untouched: %d libraries", count)
	}
	if sections := listSections(t, mux, "vue-3"); sections.Code != http.StatusOK {
		t.Errorf("original import should survive the failed one: %d", sections.Code)
	}
}

func TestImportUpsertMode(t *testing.T) {
	_, mux := newTestAPI(t)

	initial := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
	requireStatus(t, initial, http.StatusCreated)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": reimportDoc, "mode": "upsert"})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body importResultResponse
	decodeBody(t, rec, &body)
	if body.LibraryID != "vue-3" || !body.Replaced || body.SectionCount != 1 {
		t.Errorf("upsert result mismatch: %+v", body)
	}

	library := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3", nil)
	var updated libraryResponse
	decodeBody(t, library, &updated)
	if updated.Description != "Updated description" {
		t.Errorf("upsert metadata did not apply: %+v", updated)
	}
	if !reflectStringsContain(updated.Tags, "reactive") {
		t.Errorf("upsert tags did not apply: %v", updated.Tags)
	}
}

func TestImportReplaceMode(t *testing.T) {
	_, mux := newTestAPI(t)

	initial := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
	requireStatus(t, initial, http.StatusCreated)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": reimportDoc, "mode": "replace"})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body importResultResponse
	decodeBody(t, rec, &body)
	if body.LibraryID != "vue-3" || !body.Replaced || body.SectionCount != 1 {
		t.Errorf("replace result mismatch: %+v", body)
	}
	sections := listSections(t, mux, "vue-3")
	var list sectionListResponse
	decodeBody(t, sections, &list)
	if len(list.Sections) != 1 || list.Sections[0].Title != "Overview" {
		t.Errorf("replace should rebuild the section tree: %+v", list.Sections)
	}
}

func TestImportRejectsInvalidMarkdown(t *testing.T) {
	_, mux := newTestAPI(t)

	invalid := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": invalidImportDoc, "mode": "create"})
	requireStatus(t, invalid, http.StatusBadRequest)
	requireJSONBody(t, invalid)

	var body importFailureResponse
	decodeBody(t, invalid, &body)
	if len(body.Errors) == 0 {
		t.Error("errors should explain what the parser found")
	}

	unclosed := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": unclosedImportDoc, "mode": "create"})
	requireStatus(t, unclosed, http.StatusBadRequest)
	requireJSONBody(t, unclosed)

	if count := countLibraries(t, mux); count != 0 {
		t.Errorf("failed imports must not write: %d libraries", count)
	}
}

func TestImportRejectsBadRequests(t *testing.T) {
	_, mux := newTestAPI(t)

	noPayload := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{})
	requireStatus(t, noPayload, http.StatusBadRequest)
	requireJSONBody(t, noPayload)

	unknownMode := doJSON(t, mux, http.MethodPost, "/api/import",
		map[string]any{"content": importDoc, "mode": "destroy"})
	requireStatus(t, unknownMode, http.StatusBadRequest)
	requireJSONBody(t, unknownMode)

	bothForms := doJSON(t, mux, http.MethodPost, "/api/import",
		map[string]any{"content": importDoc, "files": []map[string]string{{"filename": "a.md", "content": "# A\n"}}})
	requireStatus(t, bothForms, http.StatusBadRequest)
	requireJSONBody(t, bothForms)
}

func TestImportBulkFiles(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{
		"files": []map[string]string{
			{"filename": "vue.md", "content": importDoc},
			{"filename": "go.md", "content": bulkGoDoc},
		},
	})
	requireStatus(t, rec, http.StatusOK)
	requireJSONBody(t, rec)

	var body importBulkResponse
	decodeBody(t, rec, &body)
	if len(body.Results) != 2 {
		t.Fatalf("bulk results = %d, want one per file", len(body.Results))
	}
	for i, result := range body.Results {
		if !result.OK {
			t.Errorf("result %d failed: %v", i, result.Errors)
		}
	}
	if body.Results[0].Filename != "vue.md" || body.Results[0].LibraryID != "vue-3" {
		t.Errorf("first result mismatch: %+v", body.Results[0])
	}
	if body.Results[1].Filename != "go.md" || body.Results[1].LibraryID != "go-1" {
		t.Errorf("second result mismatch: %+v", body.Results[1])
	}
	if count := countLibraries(t, mux); count != 2 {
		t.Errorf("bulk import should store both files: %d libraries", count)
	}
}

func TestImportBulkReportsPerFileFailures(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{
		"files": []map[string]string{
			{"filename": "good.md", "content": importDoc},
			{"filename": "bad.md", "content": invalidImportDoc},
		},
	})
	requireStatus(t, rec, http.StatusBadRequest)
	requireJSONBody(t, rec)

	var body importBulkResponse
	decodeBody(t, rec, &body)
	if body.Error == "" {
		t.Error("bulk failure should carry a summary error")
		return
	}
	if len(body.Results) != 2 {
		t.Fatalf("bulk results = %d, want one per file", len(body.Results))
	}
	if !body.Results[0].OK || body.Results[1].OK || len(body.Results[1].Errors) == 0 {
		t.Errorf("per-file outcome mismatch: %+v", body.Results)
	}

	if count := countLibraries(t, mux); count != 1 {
		t.Errorf("only the valid file should be stored: %d libraries", count)
	}
}

// TestImport500FailuresCarryGenericMessages keeps storage/driver detail off
// the wire on the server-side failure path, while caller-fixable (4xx)
// failures keep their specific messages. The single-file body and the bulk
// per-file errors must agree with the already-generic bulk summary.
func TestImport500FailuresCarryGenericMessages(t *testing.T) {
	t.Run("conflict keeps the specific message", func(t *testing.T) {
		_, mux := newTestAPI(t)

		first := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
		requireStatus(t, first, http.StatusCreated)

		rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
		requireStatus(t, rec, http.StatusConflict)
		requireJSONBody(t, rec)
		var body importFailureResponse
		decodeBody(t, rec, &body)
		if !strings.Contains(strings.Join(body.Errors, "; "), "already exists") {
			t.Errorf("4xx per-file errors must keep the specific text: %v", body.Errors)
		}
		if !strings.Contains(body.Error, "already exists") {
			t.Errorf("4xx single-file error must keep the specific text: %q", body.Error)
		}
	})

	t.Run("bulk conflict keeps specific per-file errors", func(t *testing.T) {
		_, mux := newTestAPI(t)
		files := map[string]any{
			"files": []map[string]string{
				{"filename": "vue.md", "content": importDoc},
				{"filename": "go.md", "content": bulkGoDoc},
			},
		}
		first := doJSON(t, mux, http.MethodPost, "/api/import", files)
		requireStatus(t, first, http.StatusOK)

		rec := doJSON(t, mux, http.MethodPost, "/api/import", files)
		requireStatus(t, rec, http.StatusBadRequest)
		var body importBulkResponse
		decodeBody(t, rec, &body)
		if len(body.Results) != 2 {
			t.Fatalf("bulk results = %d, want one per file", len(body.Results))
		}
		for i, result := range body.Results {
			if result.OK || !strings.Contains(strings.Join(result.Errors, "; "), "already exists") {
				t.Errorf("result %d must keep the specific 4xx conflict text: %+v", i, result)
			}
		}
	})

	t.Run("storage failure yields the generic message", func(t *testing.T) {
		db, mux := newTestAPI(t)
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}

		rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})
		requireStatus(t, rec, http.StatusInternalServerError)
		requireJSONBody(t, rec)
		var body importFailureResponse
		decodeBody(t, rec, &body)
		for _, text := range append([]string{body.Error}, body.Errors...) {
			if text != "internal server error" {
				t.Errorf("5xx errors must be generic, got %q", text)
			}
		}
		if strings.Contains(rec.Body.String(), "database") {
			t.Errorf("driver text must not leak to the wire:\n%s", rec.Body.String())
		}
	})

	t.Run("bulk storage failure yields generic per-file errors", func(t *testing.T) {
		db, mux := newTestAPI(t)
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}

		rec := doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{
			"files": []map[string]string{
				{"filename": "vue.md", "content": importDoc},
				{"filename": "go.md", "content": bulkGoDoc},
			},
		})
		requireStatus(t, rec, http.StatusInternalServerError)
		var body importBulkResponse
		decodeBody(t, rec, &body)
		if body.Error != "import failed for a server-side reason" {
			t.Errorf("bulk summary = %q, want the generic one", body.Error)
		}
		if len(body.Results) != 2 {
			t.Fatalf("bulk results = %d, want one per file", len(body.Results))
		}
		for i, result := range body.Results {
			if result.OK || len(result.Errors) != 1 || result.Errors[0] != "internal server error" {
				t.Errorf("result %d must carry only the generic error: %+v", i, result)
			}
		}
		if strings.Contains(rec.Body.String(), "database") {
			t.Errorf("driver text must not leak to the wire:\n%s", rec.Body.String())
		}
	})
}

func TestExportLibrary(t *testing.T) {
	_, mux := newTestAPI(t)
	doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/export", nil)
	requireStatus(t, rec, http.StatusOK)
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/markdown") {
		t.Errorf("content type = %q, want markdown", got)
	}
	document := rec.Body.String()
	if !strings.HasPrefix(document, "---") {
		t.Errorf("export should start with front matter: %q", firstLine(document))
	}
	for _, want := range []string{"id: vue-3", "# Guide", "## Setup", "Everything starts here."} {
		if !strings.Contains(document, want) {
			t.Errorf("export document missing %q:\n%s", want, document)
		}
	}
}

func TestExportLibraryRoundTrips(t *testing.T) {
	_, mux := newTestAPI(t)
	doJSON(t, mux, http.MethodPost, "/api/import", map[string]any{"content": importDoc, "mode": "create"})

	exported := doJSON(t, mux, http.MethodGet, "/api/libraries/vue-3/export", nil)
	requireStatus(t, exported, http.StatusOK)

	roundTrip := doJSON(t, mux, http.MethodPost, "/api/import",
		map[string]any{"content": exported.Body.String(), "mode": "replace"})
	requireStatus(t, roundTrip, http.StatusOK)

	var body importResultResponse
	decodeBody(t, roundTrip, &body)
	if body.LibraryID != "vue-3" || body.SectionCount != 2 || !body.Replaced {
		t.Errorf("round trip import mismatch: %+v", body)
	}
}

func TestExportUnknownLibrary(t *testing.T) {
	_, mux := newTestAPI(t)

	rec := doJSON(t, mux, http.MethodGet, "/api/libraries/nope/export", nil)
	requireStatus(t, rec, http.StatusNotFound)
	requireJSONBody(t, rec)
}

func countLibraries(t *testing.T, mux *http.ServeMux) int {
	t.Helper()
	rec := doJSON(t, mux, http.MethodGet, "/api/libraries?all=true", nil)
	requireStatus(t, rec, http.StatusOK)
	var body libraryListResponse
	decodeBody(t, rec, &body)
	return len(body.Libraries)
}

func firstLine(document string) string {
	line, _, _ := strings.Cut(document, "\n")
	return line
}

func reflectStringsContain(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
