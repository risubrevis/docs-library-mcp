package api

// Focused tests for the request-body contract in decodeJSONBody: the
// maxBodyBytes cap answers 413 on oversized bodies, while the cap stays far
// above legitimate bulk imports and does not disturb the empty-body no-op.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// oversizedImportBody builds an import submission one byte over the cap: the
// shape is valid JSON (it would import), so only the size can be at fault.
func oversizedImportBody() string {
	prefix := `{"files":[],"pad":"`
	return prefix + strings.Repeat("a", maxBodyBytes) + `"}`
}

// The read is capped before parsing, so the 413 arrives without ever holding
// an unbounded body in memory. Exercised both directly through the decoder
// and through the registered import route.
func TestDecodeJSONBodyRejectsOversizedBody(t *testing.T) {
	body := oversizedImportBody()

	t.Run("direct decoder call", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(body))
		var target importRequest
		if decodeJSONBody(rec, req, &target) {
			t.Fatal("oversized body must be rejected, not bound")
		}
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want %d (body: %s)", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
		}
		var errBody errorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
		}
		if errBody.Error == "" {
			t.Error("413 must carry a non-empty error message")
		}
	})

	t.Run("through the import route", func(t *testing.T) {
		_, mux := newTestAPI(t)
		rec := doRaw(t, mux, http.MethodPost, "/api/import", body)
		requireStatus(t, rec, http.StatusRequestEntityTooLarge)
		requireJSONBody(t, rec)
	})
}

// A submission comfortably under the cap still binds; the cap is sized far
// above legitimate bulk imports.
func TestDecodeJSONBodyAcceptsBodiesUnderTheCap(t *testing.T) {
	payload := `{"content":"# A small library guide"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")

	var target importRequest
	if !decodeJSONBody(rec, req, &target) {
		t.Fatalf("body under the cap must bind, got error response:\n%s", rec.Body.String())
	}
	if target.Content != "# A small library guide" {
		t.Errorf("content = %q, want the submitted document", target.Content)
	}
}

// An empty body binds no fields with or without a Content-Type declaration:
// the JSON-only content-type policy lives in the server write gate, and the
// PUT-style no-op updates rely on this behavior.
func TestDecodeJSONBodyLeavesEmptyBodyAsNoOp(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/libraries/vue-3/active", nil)

	var target toggleRequest
	if !decodeJSONBody(rec, req, &target) {
		t.Fatalf("empty body must be a legal no-op, got error response:\n%s", rec.Body.String())
	}
	if target.IsActive != nil {
		t.Errorf("empty body must bind no fields, got %+v", target.IsActive)
	}
}
