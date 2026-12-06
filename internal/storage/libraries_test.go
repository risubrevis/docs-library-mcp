package storage_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func TestLibraryInsertGetRoundTrip(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	lib := testLibrary("vue-3")
	lib.Tags = []string{"frontend", "reactive"}
	testutil.SeedLibrary(t, db, lib)

	got, err := db.GetLibrary(ctx, "vue-3")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.ID != lib.ID ||
		got.Name != lib.Name ||
		got.Version != lib.Version ||
		got.Description != lib.Description ||
		!slices.Equal(got.Tags, lib.Tags) ||
		got.IsActive != lib.IsActive ||
		got.SortOrder != lib.SortOrder ||
		!got.CreatedAt.Equal(lib.CreatedAt) ||
		!got.UpdatedAt.Equal(lib.UpdatedAt) {
		t.Fatalf("round trip mismatch:\nwant %+v\ngot  %+v", lib, *got)
	}
}

func TestLibraryInsertFillsDefaultTimestamps(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	lib := testLibrary("go-1")
	lib.CreatedAt = time.Time{}
	lib.UpdatedAt = time.Time{}
	lib.Tags = nil
	testutil.SeedLibrary(t, db, lib)

	got, err := db.GetLibrary(ctx, "go-1")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("zero timestamps must default to now, got created=%v updated=%v", got.CreatedAt, got.UpdatedAt)
	}
	if len(got.Tags) != 0 {
		t.Fatalf("nil tags must decode into an empty slice, got %v", got.Tags)
	}
}

func TestLibraryOperationsOnMissingIDReturnNotFound(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	if _, err := db.GetLibrary(ctx, "missing"); !storage.IsNotFound(err) {
		t.Fatalf("GetLibrary(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.UpdateLibrary(ctx, "missing", storage.LibraryUpdate{Name: strPtr("x")}); !storage.IsNotFound(err) {
		t.Fatalf("UpdateLibrary(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.SetLibraryActive(ctx, "missing", true); !storage.IsNotFound(err) {
		t.Fatalf("SetLibraryActive(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.UpdateLibraryOrder(ctx, "missing", 3); !storage.IsNotFound(err) {
		t.Fatalf("UpdateLibraryOrder(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.DeleteLibrary(ctx, "missing"); !storage.IsNotFound(err) {
		t.Fatalf("DeleteLibrary(missing) error = %v, want ErrNotFound", err)
	}
}

func TestListLibrariesFiltersAndOrdersBySortOrder(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()

	active := testLibrary("a")
	active.SortOrder = 2
	testutil.SeedLibrary(t, db, active)
	top := testLibrary("b")
	top.SortOrder = 0
	testutil.SeedLibrary(t, db, top)
	inactive := testLibrary("c")
	inactive.SortOrder = 1
	inactive.IsActive = false
	testutil.SeedLibrary(t, db, inactive)

	activeOnly, err := db.ListLibraries(ctx, false)
	if err != nil {
		t.Fatalf("list active libraries: %v", err)
	}
	if want := []string{"b", "a"}; !slices.Equal(libraryIDs(activeOnly), want) {
		t.Fatalf("active list = %v, want %v", libraryIDs(activeOnly), want)
	}

	all, err := db.ListLibraries(ctx, true)
	if err != nil {
		t.Fatalf("list all libraries: %v", err)
	}
	if want := []string{"b", "c", "a"}; !slices.Equal(libraryIDs(all), want) {
		t.Fatalf("all list = %v, want %v", libraryIDs(all), want)
	}
}

func TestUpdateLibraryRefreshesTimestampAndPreservesUnlistedFields(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	newTags := []string{"release"}
	newVersion := "3.5"
	err := db.UpdateLibrary(ctx, "vue-3", storage.LibraryUpdate{
		Name:        strPtr("Vue"),
		Version:     &newVersion,
		Description: strPtr("Framework docs"),
		Tags:        &newTags,
	})
	if err != nil {
		t.Fatalf("update library: %v", err)
	}

	got, err := db.GetLibrary(ctx, "vue-3")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.Name != "Vue" || got.Version != "3.5" || got.Description != "Framework docs" || !slices.Equal(got.Tags, newTags) {
		t.Fatalf("updated fields wrong: %+v", *got)
	}
	if got.SortOrder != 0 || !got.IsActive {
		t.Fatalf("unlisted fields must survive: %+v", *got)
	}
	if !got.UpdatedAt.After(got.CreatedAt) {
		t.Fatalf("update must refresh updated_at past created_at, got %v vs %v", got.UpdatedAt, got.CreatedAt)
	}
}

func TestUpdateLibraryWithEmptyFieldsStillRefreshesTimestamp(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	if err := db.UpdateLibrary(ctx, "vue-3", storage.LibraryUpdate{}); err != nil {
		t.Fatalf("update library: %v", err)
	}
	got, err := db.GetLibrary(ctx, "vue-3")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if !got.UpdatedAt.After(seedTime) {
		t.Fatalf("updated_at = %v, want after %v", got.UpdatedAt, seedTime)
	}
}

func TestUpdateLibraryOrderNormalizesPositions(t *testing.T) {
	t.Run("moves within bounds and clamps beyond the end", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		ctx := context.Background()
		for id, order := range map[string]int{"a": 0, "b": 1, "c": 2} {
			lib := testLibrary(id)
			lib.SortOrder = order
			testutil.SeedLibrary(t, db, lib)
		}

		if err := db.UpdateLibraryOrder(ctx, "a", 99); err != nil {
			t.Fatalf("move library beyond end: %v", err)
		}
		all, err := db.ListLibraries(ctx, true)
		if err != nil {
			t.Fatalf("list libraries: %v", err)
		}
		if !slices.Equal(libraryIDs(all), []string{"b", "c", "a"}) {
			t.Fatalf("order after clamp = %v, want [b c a]", libraryIDs(all))
		}
		if want := []int{0, 1, 2}; !slices.Equal(libraryOrders(all), want) {
			t.Fatalf("sort orders = %v, want %v", libraryOrders(all), want)
		}

		if err := db.UpdateLibraryOrder(ctx, "a", 0); err != nil {
			t.Fatalf("move library to first position: %v", err)
		}
		all, err = db.ListLibraries(ctx, true)
		if err != nil {
			t.Fatalf("list libraries: %v", err)
		}
		if !slices.Equal(libraryIDs(all), []string{"a", "b", "c"}) {
			t.Fatalf("order after move-up = %v, want [a b c]", libraryIDs(all))
		}
	})

	t.Run("normalizes tied sort_order values", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		ctx := context.Background()
		for _, id := range []string{"x", "y", "z"} {
			testutil.SeedLibrary(t, db, testLibrary(id))
		}

		if err := db.UpdateLibraryOrder(ctx, "y", 1); err != nil {
			t.Fatalf("move library y: %v", err)
		}
		all, err := db.ListLibraries(ctx, true)
		if err != nil {
			t.Fatalf("list libraries: %v", err)
		}
		if !slices.Equal(libraryIDs(all), []string{"x", "y", "z"}) {
			t.Fatalf("order after normalization = %v, want [x y z]", libraryIDs(all))
		}
		if want := []int{0, 1, 2}; !slices.Equal(libraryOrders(all), want) {
			t.Fatalf("normalized sort orders = %v, want %v", libraryOrders(all), want)
		}

		if !all[0].UpdatedAt.Equal(seedTime) {
			t.Fatal("untouched library must keep its seeded timestamp")
		}
		if !all[1].UpdatedAt.After(seedTime) || !all[2].UpdatedAt.After(seedTime) {
			t.Fatal("renumbered libraries must have refreshed updated_at")
		}
	})
}

func TestSetLibraryActivePersistsAndRefreshesTimestamp(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	if err := db.SetLibraryActive(ctx, "vue-3", false); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}
	got, err := db.GetLibrary(ctx, "vue-3")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.IsActive {
		t.Fatal("library must be inactive after SetLibraryActive(false)")
	}
	if !got.UpdatedAt.After(seedTime) {
		t.Fatalf("updated_at = %v, want after %v", got.UpdatedAt, seedTime)
	}

	if err := db.SetLibraryActive(ctx, "vue-3", true); err != nil {
		t.Fatalf("reactivate library: %v", err)
	}
	got, err = db.GetLibrary(ctx, "vue-3")
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if !got.IsActive {
		t.Fatal("library must be active again after SetLibraryActive(true)")
	}
}

func TestDeleteLibraryCascadesToSections(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	topID := testutil.SeedSection(t, db, testSection(libraryID, "Top", nil, 0))
	top, err := db.GetSection(ctx, topID)
	if err != nil {
		t.Fatalf("load top section: %v", err)
	}
	nestedID := testutil.SeedSection(t, db, testSection(libraryID, "Nested", &top.ID, 0))

	testutil.AssertCascadeDelete(t, db, libraryID)

	for _, id := range []int64{topID, nestedID} {
		if _, err := db.GetSection(ctx, id); !storage.IsNotFound(err) {
			t.Fatalf("section %d should be gone after library deletion, got error: %v", id, err)
		}
	}
}
