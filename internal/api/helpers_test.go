package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// newTestAPI mounts a Handler on an in-memory database plus the same JSON
// catch-alls the server registers, so unmatched API paths assert exactly what
// production answers.
func newTestAPI(t *testing.T) (*storage.DB, *http.ServeMux) {
	t.Helper()
	db := testutil.NewMemoryDB(t)
	mux := http.NewServeMux()
	NewHandler(db).RegisterRoutes(mux)
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "not found")
	})
	mux.HandleFunc("/api/{path...}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "not found")
	})
	return db, mux
}

// doJSON runs one request through the registered routes with a JSON body.
// A nil payload sends an empty body.
func doJSON(t *testing.T, mux *http.ServeMux, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, payloadReader(t, payload))
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// doRaw sends a hand-written body, for malformed-JSON cases.
func doRaw(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func payloadReader(t *testing.T, payload any) io.Reader {
	t.Helper()
	if payload == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("encode request payload: %v", err)
	}
	return bytes.NewReader(raw)
}

func requireStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d\nbody: %s", rec.Code, want, rec.Body.String())
	}
}

func requireJSONBody(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	const want = "application/json; charset=utf-8"
	if got := rec.Header().Get("Content-Type"); got != want {
		t.Errorf("content type = %q, want %q", got, want)
	}
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body errorBody
	decodeBody(t, rec, &body)
	return body.Error
}

func seedLibraryRow(t *testing.T, db *storage.DB, lib storage.Library) string {
	t.Helper()
	return testutil.SeedLibrary(t, db, lib)
}

func seedSectionRow(t *testing.T, db *storage.DB, sec storage.Section) int64 {
	t.Helper()
	return testutil.SeedSection(t, db, sec)
}

// seedTopSection seeds one active root section with its title as breadcrumb.
func seedTopSection(t *testing.T, db *storage.DB, libraryID, title, content string, sortOrder int) int64 {
	t.Helper()
	return seedSectionRow(t, db, storage.Section{
		LibraryID:     libraryID,
		Title:         title,
		Breadcrumb:    title,
		HeadingLevel:  1,
		Content:       content,
		SortOrder:     sortOrder,
		TokenEstimate: len(content) / 4,
		IsActive:      true,
	})
}

func requireSectionIDs(t *testing.T, rec *httptest.ResponseRecorder, want ...int64) {
	t.Helper()
	var body sectionListResponse
	decodeBody(t, rec, &body)
	if len(body.Sections) != len(want) {
		t.Fatalf("section count = %d, want %d", len(body.Sections), len(want))
	}
	for i, section := range body.Sections {
		if section.ID != want[i] {
			t.Fatalf("section %d = id %d, want %d", i, section.ID, want[i])
		}
	}
}
