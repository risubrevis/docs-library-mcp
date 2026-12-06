package testutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

func TestNewMemoryDBServesMigratedSchema(t *testing.T) {
	db := NewMemoryDB(t)

	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version < 1 {
		t.Fatalf("migrations must run on the factory database, user_version = %d", version)
	}

	var tables int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master
		 WHERE type = 'table' AND name IN ('libraries', 'sections', 'sections_fts')`,
	).Scan(&tables); err != nil {
		t.Fatalf("introspect tables: %v", err)
	}
	if tables != 3 {
		t.Fatalf("expected tables libraries, sections, sections_fts, found %d", tables)
	}

	var foreignKeys int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}
}

func TestSeedHelpersPersistRecords(t *testing.T) {
	db := NewMemoryDB(t)
	ctx := context.Background()

	libraryID := SeedLibrary(t, db, storage.Library{ID: "vue-3", Name: "Vue", IsActive: true})
	gotLibrary, err := db.GetLibrary(ctx, libraryID)
	if err != nil {
		t.Fatalf("get seeded library: %v", err)
	}
	if gotLibrary.Name != "Vue" || !gotLibrary.IsActive {
		t.Fatalf("seeded library wrong: %+v", *gotLibrary)
	}

	sectionID := SeedSection(t, db, storage.Section{
		LibraryID:    libraryID,
		Title:        "Intro",
		Breadcrumb:   "Intro",
		HeadingLevel: 1,
		Content:      "getting started",
		IsActive:     true,
	})
	gotSection, err := db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("get seeded section: %v", err)
	}
	if gotSection.Title != "Intro" || gotSection.ID != sectionID {
		t.Fatalf("seeded section wrong: %+v", *gotSection)
	}
}

func TestAssertCascadeDeleteRemovesEverything(t *testing.T) {
	db := NewMemoryDB(t)

	libraryID := SeedLibrary(t, db, storage.Library{ID: "vue-3", Name: "Vue", IsActive: true})
	rootID := SeedSection(t, db, storage.Section{
		LibraryID: libraryID, Title: "root", Breadcrumb: "root", HeadingLevel: 1, IsActive: true,
	})
	root, err := db.GetSection(context.Background(), rootID)
	if err != nil {
		t.Fatalf("get seeded section: %v", err)
	}
	SeedSection(t, db, storage.Section{
		LibraryID: libraryID, ParentID: &root.ID, Title: "leaf", Breadcrumb: "root > leaf", HeadingLevel: 2, IsActive: true,
	})

	// Passes when the library truly cascades; a failing assert would fail
	// this test through t.Fatal.
	AssertCascadeDelete(t, db, libraryID)
}

func TestAssertFTSSyncAcceptsSyncedAndDeletedSections(t *testing.T) {
	db := NewMemoryDB(t)
	libraryID := SeedLibrary(t, db, storage.Library{ID: "vue-3", Name: "Vue", IsActive: true})

	sectionID := SeedSection(t, db, storage.Section{
		LibraryID: libraryID, Title: "synced", Breadcrumb: "synced",
		HeadingLevel: 1, Content: "watch patterns", IsActive: true,
	})
	AssertFTSSync(t, db, sectionID)

	if err := db.DeleteSection(context.Background(), sectionID); err != nil {
		t.Fatalf("delete section: %v", err)
	}
	AssertFTSSync(t, db, sectionID)
}

func TestGoldenCompare(t *testing.T) {
	dir := t.TempDir()
	golden := filepath.Join(dir, "rendered.txt")

	t.Run("update mode writes the golden file", func(t *testing.T) {
		t.Setenv("UPDATE_GOLDEN", "1")
		GoldenCompare(t, "line one\nline two\n", golden)
		data, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("golden file must be written in update mode: %v", err)
		}
		if string(data) != "line one\nline two\n" {
			t.Fatalf("golden file content = %q, want %q", data, "line one\nline two\n")
		}
	})

	t.Run("matching output passes", func(t *testing.T) {
		GoldenCompare(t, "line one\nline two\n", golden)
	})

	t.Run("trailing newline difference is tolerated", func(t *testing.T) {
		GoldenCompare(t, "line one\nline two", golden)
	})

	t.Run("normalization tolerates platform line endings", func(t *testing.T) {
		if got := normalizeGolden("a\r\nb\n"); got != "a\nb" {
			t.Fatalf("normalizeGolden = %q, want %q", got, "a\nb")
		}
	})
}
