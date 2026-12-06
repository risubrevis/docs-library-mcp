package storage_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func TestFTSIndexesInsertedSection(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sec := testSection(libraryID, "watchEffect", nil, 0)
	sec.Breadcrumb = "Reactivity > Watchers > watchEffect"
	sec.Content = "quantum tuning knobs inside watchEffect"
	secID := testutil.SeedSection(t, db, sec)

	var title, breadcrumb, content string
	var indexedSectionID int64
	var indexedLibraryID string
	err := db.QueryRowContext(ctx,
		`SELECT title, breadcrumb, content, section_id, library_id
		 FROM sections_fts WHERE sections_fts MATCH 'quantum'`,
	).Scan(&title, &breadcrumb, &content, &indexedSectionID, &indexedLibraryID)
	if err != nil {
		t.Fatalf("query FTS for seeded section: %v", err)
	}
	if title != sec.Title || breadcrumb != sec.Breadcrumb || content != sec.Content ||
		indexedSectionID != secID || indexedLibraryID != libraryID {
		t.Fatalf("FTS row mismatch: got (%q, %q, %q, %d, %q)", title, breadcrumb, content, indexedSectionID, indexedLibraryID)
	}
}

func TestFTSReflectsContentUpdate(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sec := testSection(libraryID, "neutral-title", nil, 0)
	sec.Content = "antique content marker"
	secID := testutil.SeedSection(t, db, sec)

	newContent := "zephyr integration notes only"
	if err := db.UpdateSection(ctx, secID, storage.SectionUpdate{Content: &newContent}); err != nil {
		t.Fatalf("update section content: %v", err)
	}

	if err := expectTopMatch(t, ctx, db, "zephyr", secID); err != nil {
		t.Fatal(err)
	}
	if got := countMatches(t, ctx, db, "antique"); got != 0 {
		t.Fatalf("replaced content still matches %d FTS row(s)", got)
	}
	testutil.AssertFTSSync(t, db, secID)
}

func TestFTSReflectsTitleUpdate(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sec := testSection(libraryID, "untitled-widget", nil, 0)
	secID := testutil.SeedSection(t, db, sec)

	title := "named-widget"
	if err := db.UpdateSection(ctx, secID, storage.SectionUpdate{Title: &title}); err != nil {
		t.Fatalf("update section title: %v", err)
	}

	if err := expectTopMatch(t, ctx, db, "named", secID); err != nil {
		t.Fatal(err)
	}
	testutil.AssertFTSSync(t, db, secID)
}

func TestFTSDropsDeletedSection(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sec := testSection(libraryID, "removable", nil, 0)
	sec.Content = "ephemeral content marker"
	secID := testutil.SeedSection(t, db, sec)
	testutil.AssertFTSSync(t, db, secID)

	if err := db.DeleteSection(ctx, secID); err != nil {
		t.Fatalf("delete section: %v", err)
	}
	if got := countMatches(t, ctx, db, "ephemeral"); got != 0 {
		t.Fatalf("FTS still matches %d row(s) for deleted section content", got)
	}
	testutil.AssertFTSSync(t, db, secID)
}

func TestFTSDropsCascadedSectionsWithLibrary(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	parentID := testutil.SeedSection(t, db, testSection(libraryID, "parent", nil, 0))
	parent, err := db.GetSection(ctx, parentID)
	if err != nil {
		t.Fatalf("get parent: %v", err)
	}
	childID := testutil.SeedSection(t, db, testSection(libraryID, "child", &parent.ID, 0))

	testutil.AssertCascadeDelete(t, db, libraryID)

	var indexed int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sections_fts WHERE library_id = ?`, libraryID).Scan(&indexed); err != nil {
		t.Fatalf("count FTS rows for deleted library: %v", err)
	}
	if indexed != 0 {
		t.Fatalf("FTS kept %d row(s) for cascaded sections", indexed)
	}
	testutil.AssertFTSSync(t, db, parentID)
	testutil.AssertFTSSync(t, db, childID)
}

func TestFTSUnaffectedByReordersAndActivation(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	firstID := testutil.SeedSection(t, db, testSection(libraryID, "first", nil, 0))
	secondID := testutil.SeedSection(t, db, testSection(libraryID, "second", nil, 1))

	if err := db.MoveSection(ctx, firstID, storage.DirectionDown); err != nil {
		t.Fatalf("move section down: %v", err)
	}
	if err := db.SetSectionActive(ctx, secondID, false); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}

	testutil.AssertFTSSync(t, db, firstID)
	testutil.AssertFTSSync(t, db, secondID)
	if err := expectTopMatch(t, ctx, db, "second", secondID); err != nil {
		t.Fatal(err)
	}
}

func TestFTSBM25RanksStrongerMatchesFirst(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	weak := testSection(libraryID, "log", nil, 0)
	weak.Content = "monitor end"
	weakID := testutil.SeedSection(t, db, weak)

	strong := testSection(libraryID, "dashboard", nil, 1)
	strong.Content = "monitor monitor monitor monitor monitor end"
	strongID := testutil.SeedSection(t, db, strong)

	rows, err := db.QueryContext(ctx, `SELECT section_id FROM sections_fts
		WHERE sections_fts MATCH 'monitor' ORDER BY bm25(sections_fts), section_id`)
	if err != nil {
		t.Fatalf("ranked FTS query: %v", err)
	}
	var ranked []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatalf("scan ranked result: %v", err)
		}
		ranked = append(ranked, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate ranked results: %v", err)
	}

	if want := []int64{strongID, weakID}; !slices.Equal(ranked, want) {
		t.Fatalf("ranked sections = %v, want %v (strongest match first)", ranked, want)
	}
}

// expectTopMatch asserts the single best-ranked FTS match for term is wantID.
func expectTopMatch(t *testing.T, ctx context.Context, db *storage.DB, term string, wantID int64) error {
	t.Helper()
	var id int64
	err := db.QueryRowContext(ctx,
		`SELECT section_id FROM sections_fts
		 WHERE sections_fts MATCH ? ORDER BY bm25(sections_fts), section_id LIMIT 1`,
		term,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("FTS has no match for %q (want section %d)", term, wantID)
	}
	if err != nil {
		return fmt.Errorf("query FTS for %q: %w", term, err)
	}
	if id != wantID {
		return fmt.Errorf("top FTS match for %q is section %d, want section %d", term, id, wantID)
	}
	return nil
}

func countMatches(t *testing.T, ctx context.Context, db *storage.DB, term string) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sections_fts WHERE sections_fts MATCH ?`, term,
	).Scan(&count); err != nil {
		t.Fatalf("count FTS matches for %q: %v", term, err)
	}
	return count
}
