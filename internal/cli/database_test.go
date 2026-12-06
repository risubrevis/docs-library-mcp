package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultDatabasePathPrefersXDGDataHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/custom/xdg-data")

	got := defaultDatabasePath()
	want := "/custom/xdg-data/docs-library-mcp/docs.db"
	if got != want {
		t.Errorf("default database path = %q, want %q", got, want)
	}
}

func TestDefaultDatabasePathFallsBacktoHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/home/tester")

	got := defaultDatabasePath()
	want := "/home/tester/.local/share/docs-library-mcp/docs.db"
	if got != want {
		t.Errorf("default database path = %q, want %q", got, want)
	}
}

func TestOpenDatabaseCreatesMissingDirectoriesAndMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "levels", "docs.db")

	db, err := openDatabase(path)
	if err != nil {
		t.Fatalf("open database %s: %v", path, err)
	}
	defer db.Close()

	// A migrated schema serves library queries without errors.
	if _, err := db.ListLibraries(context.Background(), true); err != nil {
		t.Fatalf("migrated database does not serve library queries: %v", err)
	}
}

func TestOpenDatabaseReportsMigrationFailureWithDatabasePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "docs.db")

	tampered, err := openDatabase(path)
	if err != nil {
		t.Fatalf("open database %s: %v", path, err)
	}
	// Resetting user_version while the tables remain forces migration 1 to
	// attempt CREATE TABLE on an existing table: a real migration failure.
	if _, err := tampered.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatalf("tamper schema version: %v", err)
	}
	if err := tampered.Close(); err != nil {
		t.Fatalf("close tampered database: %v", err)
	}

	if _, err := openDatabase(path); err == nil {
		t.Fatal("expected migration failure, got none")
	} else if !strings.Contains(err.Error(), path) {
		t.Errorf("migration failure lacks database path context: %v", err)
	}
}
