package testutil

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite golden files with current output")

// NewMemoryDB opens a fully migrated in-memory SQLite database and registers
// cleanup on t. It fails the test on open or migration errors.
func NewMemoryDB(t *testing.T) *storage.DB {
	t.Helper()

	db, err := storage.OpenMemory()
	if err != nil {
		t.Fatalf("open in-memory database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := storage.RunMigrations(db); err != nil {
		t.Fatalf("migrate in-memory database: %v", err)
	}
	return db
}

// SeedLibrary inserts lib and returns its ID.
func SeedLibrary(t *testing.T, db *storage.DB, lib storage.Library) string {
	t.Helper()
	if err := db.InsertLibrary(context.Background(), lib); err != nil {
		t.Fatalf("seed library %q: %v", lib.ID, err)
	}
	return lib.ID
}

// SeedSection inserts sec and returns its generated ID.
func SeedSection(t *testing.T, db *storage.DB, sec storage.Section) int64 {
	t.Helper()
	id, err := db.InsertSection(context.Background(), sec)
	if err != nil {
		t.Fatalf("seed section %q: %v", sec.Title, err)
	}
	return id
}

// AssertCascadeDelete deletes the library and verifies every section of that
// library (plus the library itself) became unretrievable.
func AssertCascadeDelete(t *testing.T, db *storage.DB, libraryID string) {
	t.Helper()
	ctx := context.Background()

	sections, err := db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections before deleting library %q: %v", libraryID, err)
	}
	if len(sections) == 0 {
		t.Fatalf("seed at least one section for library %q before asserting cascade delete", libraryID)
	}

	if err := db.DeleteLibrary(ctx, libraryID); err != nil {
		t.Fatalf("delete library %q: %v", libraryID, err)
	}
	if _, err := db.GetLibrary(ctx, libraryID); !storage.IsNotFound(err) {
		t.Fatalf("library %q should be gone after deletion, got error: %v", libraryID, err)
	}
	if remaining, err := db.ListSections(ctx, libraryID); err != nil || len(remaining) != 0 {
		t.Fatalf("library %q deletion left %d section(s) behind: %v", libraryID, len(remaining), err)
	}
}

// AssertFTSSync verifies the FTS mirror of the section reflects its stored
// title and content while it exists, or is absent once the section is
// deleted.
func AssertFTSSync(t *testing.T, db *storage.DB, sectionID int64) {
	t.Helper()
	ctx := context.Background()

	var ftsTitle, ftsContent string
	scanErr := db.QueryRowContext(ctx,
		`SELECT title, content FROM sections_fts WHERE section_id = ?`, sectionID,
	).Scan(&ftsTitle, &ftsContent)

	sec, getErr := db.GetSection(ctx, sectionID)
	if storage.IsNotFound(getErr) {
		if scanErr == nil {
			t.Fatalf("FTS index still contains deleted section %d", sectionID)
		}
		if !isNoRows(scanErr) {
			t.Fatalf("query FTS for deleted section %d: %v", sectionID, scanErr)
		}
		return
	}
	if getErr != nil {
		t.Fatalf("load section %d: %v", sectionID, getErr)
	}
	if isNoRows(scanErr) {
		t.Fatalf("FTS index is missing section %d", sectionID)
	}
	if scanErr != nil {
		t.Fatalf("query FTS for section %d: %v", sectionID, scanErr)
	}
	if ftsTitle != sec.Title || ftsContent != sec.Content {
		t.Fatalf("FTS row for section %d is stale:\nindex title %q != %q\nindex content %q != %q",
			sectionID, ftsTitle, sec.Title, ftsContent, sec.Content)
	}
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

// GoldenCompare checks got against the file at goldenPath. With
// -update-golden (or UPDATE_GOLDEN=1) it rewrites the file with got instead.
func GoldenCompare(t *testing.T, got, goldenPath string) {
	t.Helper()

	if *updateGolden || os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatalf("create golden file directory: %v", err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden file %s: %v", goldenPath, err)
		}
		t.Logf("updated golden file %s", goldenPath)
		return
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden file %s: %v (run with -update-golden to create it)", goldenPath, err)
	}
	if normalizeGolden(got) != normalizeGolden(string(want)) {
		t.Fatalf("golden mismatch for %s\n--- want ---\n%s\n--- got ---\n%s",
			goldenPath, strings.TrimRight(string(want), "\n"), strings.TrimRight(got, "\n"))
	}
}

// normalizeGolden tolerates platform line endings and a single trailing
// newline difference.
func normalizeGolden(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}
