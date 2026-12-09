package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// The 5xx contract of writeDomainError: every server-side failure answers the
// generic message in the shared error shape, because KindStorage and
// non-domain errors carry driver and OS detail no client can act on. 4xx
// messages stay specific: they name the fixable problem.
func TestWriteDomainErrorMapsKindsWithoutLeakingDetail(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantText   string
	}{
		{"not found", core.NewNotFoundError("library", "vue-3", "does not exist"),
			http.StatusNotFound, "library vue-3: does not exist"},
		{"validation", core.NewValidationError("library", "vue-3", "name is required"),
			http.StatusBadRequest, "library vue-3: name is required"},
		{"conflict", core.NewConflictError("library", "vue-3", "id already exists"),
			http.StatusConflict, "library vue-3: id already exists"},

		{"storage hides its detail", core.NewStorageError("library", "query failed", errors.New("disk I/O error (os error 5)")),
			http.StatusInternalServerError, "internal server error"},
		{"wrapped storage hides its detail",
			fmt.Errorf("list libraries: %w", core.NewStorageError("library", "query failed", errors.New("disk I/O error (os error 5)"))),
			http.StatusInternalServerError, "internal server error"},
		{"non-domain error hides its detail", errors.New("driver exploded: secret table names"),
			http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			writeDomainError(rec, tc.err)

			requireStatus(t, rec, tc.wantStatus)
			requireJSONBody(t, rec)
			if got := errorMessage(t, rec); got != tc.wantText {
				t.Errorf("error = %q, want %q", got, tc.wantText)
			}
		})
	}
}
