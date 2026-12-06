package storage_test

import (
	"context"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// Regression coverage for the storage-and-search scenarios whose observable
// behavior is the storage layer's foreign-key cascade: deleting a record must
// take everything hanging off it with it. The complete scenario → test matrix
// lives in internal/core/regression_storage_test.go.
//
// Scenario → Test mapping:
//  4. Deleting a library removes all its sections   → TestRegression_LibraryDeleteRemovesAllSections
//  7. Deleting a parent section removes descendants → TestRegression_ParentSectionDeleteRemovesDescendants

// Scenario 4: WHEN a library with sections is deleted,
// THEN all sections are removed and none is retrievable afterwards.
func TestRegression_LibraryDeleteRemovesAllSections(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))
	rootID := testutil.SeedSection(t, db, testSection(libraryID, "Intro", nil, 0))
	childID := testutil.SeedSection(t, db, testSection(libraryID, "Guides", intPtr(rootID), 1))
	grandchildID := testutil.SeedSection(t, db, testSection(libraryID, "Migration Guide", intPtr(childID), 2))

	if err := db.DeleteLibrary(ctx, libraryID); err != nil {
		t.Fatalf("delete library: %v", err)
	}
	if _, err := db.GetLibrary(ctx, libraryID); !storage.IsNotFound(err) {
		t.Fatalf("library should be gone after deletion, got error: %v", err)
	}
	for _, id := range []int64{rootID, childID, grandchildID} {
		if _, err := db.GetSection(ctx, id); !storage.IsNotFound(err) {
			t.Fatalf("section %d should be gone after the library cascade delete, got error: %v", id, err)
		}
	}
	remaining, err := db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections after library deletion: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("library deletion left %d section(s) behind", len(remaining))
	}
}

// Scenario 7: WHEN a section with children is deleted,
// THEN all of its descendants are deleted with it.
func TestRegression_ParentSectionDeleteRemovesDescendants(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))
	watchersID := testutil.SeedSection(t, db, testSection(libraryID, "Watchers", nil, 0))
	watchEffectID := testutil.SeedSection(t, db, testSection(libraryID, "watchEffect", intPtr(watchersID), 1))
	flushID := testutil.SeedSection(t, db, testSection(libraryID, "Flush Timing", intPtr(watchEffectID), 2))
	standaloneID := testutil.SeedSection(t, db, testSection(libraryID, "Reactivity", nil, 1))

	if err := db.DeleteSection(ctx, watchersID); err != nil {
		t.Fatalf("delete parent section: %v", err)
	}
	for _, id := range []int64{watchersID, watchEffectID, flushID} {
		if _, err := db.GetSection(ctx, id); !storage.IsNotFound(err) {
			t.Fatalf("section %d should be gone after the cascade delete, got error: %v", id, err)
		}
	}
	if _, err := db.GetSection(ctx, standaloneID); err != nil {
		t.Fatalf("unrelated section must survive the cascade delete: %v", err)
	}
}
