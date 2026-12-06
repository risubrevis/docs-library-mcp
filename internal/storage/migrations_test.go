package storage

import (
	"context"
	"path/filepath"
	"testing"

	"database/sql"
)

func openMigrationDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "migrate.db"))
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func readSchemaVersion(t *testing.T, pool *sql.DB) int {
	t.Helper()
	var version int
	if err := pool.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return version
}

func objectExists(t *testing.T, pool *sql.DB, kind, name string) bool {
	t.Helper()
	var count int
	if err := pool.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = ? AND name = ?`, kind, name,
	).Scan(&count); err != nil {
		t.Fatalf("query sqlite_master for %s %q: %v", kind, name, err)
	}
	return count > 0
}

func TestRunMigrationsReachesExpectedVersion(t *testing.T) {
	db := openMigrationDB(t)

	if err := RunMigrations(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	if got := readSchemaVersion(t, db.DB); got != len(migrations) {
		t.Fatalf("user_version = %d, want %d", got, len(migrations))
	}
}

func TestRunMigrationsReopeningUpToDateDBIsNoOp(t *testing.T) {
	db := openMigrationDB(t)
	if err := RunMigrations(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	// Migration 1 re-executed would abort on the existing libraries table, so
	// a clean run proves the version check skipped it.
	list := []migration{
		{version: 1, statements: []string{createLibrariesTable}},
	}
	if err := runMigrations(context.Background(), db.DB, list); err != nil {
		t.Fatalf("re-running an applied migration must be a no-op, got error: %v", err)
	}
	if got := readSchemaVersion(t, db.DB); got != len(migrations) {
		t.Fatalf("user_version = %d, want %d after no-op migration", got, len(migrations))
	}
}

func TestRunMigrationsFailingMigrationAbortsAndRollsBack(t *testing.T) {
	db := openMigrationDB(t)

	list := []migration{
		{version: 1, statements: []string{`CREATE TABLE failing_probe (id INTEGER)`}},
		{version: 2, statements: []string{
			`CREATE TABLE failing_partial (id INTEGER)`,
			`CREATE TABLE oops (`,
		}},
	}
	err := runMigrations(context.Background(), db.DB, list)
	if err == nil {
		t.Fatal("expected the malformed migration 2 to fail")
	}

	if got := readSchemaVersion(t, db.DB); got != 1 {
		t.Fatalf("user_version = %d, want 1 after failed migration (version must not advance)", got)
	}
	if !objectExists(t, db.DB, "table", "failing_probe") {
		t.Error("migration 1 should have committed its table before migration 2 failed")
	}
	if objectExists(t, db.DB, "table", "failing_partial") {
		t.Error("statements of the failed migration must be rolled back (failing_partial survived)")
	}
}

func TestMigrationsCreateSpecifiedSchema(t *testing.T) {
	db := openMigrationDB(t)
	if err := RunMigrations(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	assertTableColumns(t, db.DB, "libraries", []string{
		"id", "name", "version", "description", "tags",
		"is_active", "sort_order", "created_at", "updated_at",
	})
	assertTableColumns(t, db.DB, "sections", []string{
		"id", "library_id", "parent_id", "title", "breadcrumb", "heading_level",
		"content", "token_estimate", "sort_order", "is_active", "created_at", "updated_at",
	})
	for _, table := range []string{"libraries", "sections", "sections_fts"} {
		if !objectExists(t, db.DB, "table", table) {
			t.Errorf("table %q missing after migrations", table)
		}
	}
	for _, trigger := range []string{
		"sections_fts_after_insert", "sections_fts_after_update", "sections_fts_after_delete",
	} {
		if !objectExists(t, db.DB, "trigger", trigger) {
			t.Errorf("trigger %q missing after migrations", trigger)
		}
	}
}

func TestMigrationsEnforceConstraints(t *testing.T) {
	db := openMigrationDB(t)
	if err := RunMigrations(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	ctx := context.Background()
	if err := db.InsertLibrary(ctx, Library{ID: "vue-3", Name: "Vue"}); err != nil {
		t.Fatalf("insert fixture library: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO sections (
		library_id, title, breadcrumb, heading_level, content, token_estimate, sort_order, created_at, updated_at
	) VALUES ('vue-3', 'bad', 'bad', 7, '', 0, 0, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`); err == nil {
		t.Error("heading_level 7 must violate the CHECK constraint")
	}
	if _, err := db.Exec(`INSERT INTO libraries (
		id, name, version, description, tags, is_active, sort_order, created_at, updated_at
	) VALUES ('bad', 'Bad', '', '', '[]', 2, 0, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`); err == nil {
		t.Error("is_active 2 must violate the CHECK constraint")
	}
	if _, err := db.Exec(`INSERT INTO sections (
		library_id, title, breadcrumb, heading_level, content, token_estimate, sort_order, created_at, updated_at
	) VALUES ('missing-library', 'orphan', 'orphan', 1, '', 0, 0, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`); err == nil {
		t.Error("sections.library_id must reference libraries (foreign key must reject unknown library)")
	}
}

func assertTableColumns(t *testing.T, pool *sql.DB, table string, want []string) {
	t.Helper()
	rows, err := pool.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		t.Fatalf("inspect columns of %s: %v", table, err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatalf("scan table_info of %s: %v", table, err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate table_info of %s: %v", table, err)
	}
	if len(got) != len(want) {
		t.Fatalf("table %s columns = %v, want %v", table, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("table %s columns = %v, want %v", table, got, want)
		}
	}
}
