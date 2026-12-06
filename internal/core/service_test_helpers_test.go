package core

import (
	"context"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// serviceCtx is a plain background context; services take ctx but tests have
// no cancellation needs.
var serviceCtx = context.Background()

func strPtr(value string) *string { return &value }

func idPtr(value int64) *int64 { return &value }

func requireDomainError(t *testing.T, err error, kind ErrorKind, resource, id string) {
	t.Helper()
	domainErr := AsError(err)
	if domainErr == nil {
		t.Fatalf("want a %d domain error, got non-domain error: %v", kind, err)
	}
	if domainErr.Kind != kind {
		t.Fatalf("error kind = %d, want %d (err: %v)", domainErr.Kind, kind, err)
	}
	if domainErr.Resource != resource {
		t.Fatalf("error resource = %q, want %q (err: %v)", domainErr.Resource, resource, err)
	}
	if domainErr.ID != id {
		t.Fatalf("error id = %q, want %q (err: %v)", domainErr.ID, id, err)
	}
}

func seedSectionRow(t *testing.T, db *storage.DB, libraryID, title string, active bool) int64 {
	t.Helper()
	return testutil.SeedSection(t, db, storage.Section{
		LibraryID:    libraryID,
		Title:        title,
		Breadcrumb:   title,
		HeadingLevel: 1,
		Content:      "content of " + title,
		IsActive:     active,
	})
}
