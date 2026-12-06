package core

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorKinds(t *testing.T) {
	tests := []struct {
		name   string
		err    *Error
		kind   ErrorKind
		target func(error) bool
	}{
		{"not found", NewNotFoundError("library", "vue-3", "does not exist"), KindNotFound, IsNotFound},
		{"validation", NewValidationError("library", "vue-3", "name is required"), KindValidation, IsValidation},
		{"conflict", NewConflictError("library", "vue-3", "id already exists"), KindConflict, IsConflict},
		{"storage", NewStorageError("library", "disk full", nil), KindStorage, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Kind != tt.kind {
				t.Errorf("kind = %d, want %d", tt.err.Kind, tt.kind)
			}
			if tt.err.Resource == "" {
				t.Error("resource is empty")
			}
			if tt.err.Reason == "" {
				t.Error("reason is empty")
			}
			if tt.err.Error() == "" {
				t.Error("Error() returned empty string")
			}
			if tt.target != nil && !tt.target(tt.err) {
				t.Errorf("predicate returned false for %s", tt.name)
			}
		})
	}
}

func TestErrorContext(t *testing.T) {
	err := NewNotFoundError("library", "vue-3", "does not exist")
	if err.ID != "vue-3" {
		t.Errorf("ID = %q, want %q", err.ID, "vue-3")
	}
	if err.Resource != "library" {
		t.Errorf("Resource = %q, want %q", err.Resource, "library")
	}
	if err.Error() == "" {
		t.Error("Error() returned empty string")
	}
}

func TestAsError(t *testing.T) {
	original := NewValidationError("section", "42", "heading level out of range")
	wrapped := fmt.Errorf("update failed: %w", original)

	extracted := AsError(wrapped)
	if extracted == nil {
		t.Fatal("AsError returned nil for wrapped error")
	}
	if extracted.Kind != KindValidation {
		t.Errorf("kind = %d, want %d", extracted.Kind, KindValidation)
	}
}

func TestAsErrorNonDomain(t *testing.T) {
	plain := errors.New("something went wrong")
	if AsError(plain) != nil {
		t.Error("AsError should return nil for non-domain errors")
	}
}

func TestUnwrap(t *testing.T) {
	cause := errors.New("underlying disk error")
	err := NewStorageError("library", "disk write failed", cause)
	if !errors.Is(err, cause) {
		t.Error("Unwrap does not return the cause")
	}
}
