package storage

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// TestFTS5BM25Availability guards against a modernc.org/sqlite driver build
// without FTS5 support (design decisions D2/D5). The search engine rests on
// FTS5 being compiled into the driver, so CI opens a private in-memory
// database, creates the sections_fts index shape used by the storage layer,
// and runs a bm25() ranking query.
func TestFTS5BM25Availability(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open :memory: database: %v", err)
	}
	defer db.Close()
	// Each pool connection to :memory: would get its own private database.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`CREATE VIRTUAL TABLE sections_fts USING fts5(
		title, breadcrumb, content,
		section_id UNINDEXED, library_id UNINDEXED
	)`); err != nil {
		t.Fatalf("create FTS5 virtual table: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO sections_fts
		(title, breadcrumb, content, section_id, library_id)
		VALUES ('watchers guide', 'guide > watchers',
			'recompute effects when reactive dependencies change', 's1', 'l1')`); err != nil {
		t.Fatalf("insert indexed row: %v", err)
	}

	var sectionID string
	var rank float64
	if err := db.QueryRow(`SELECT section_id, bm25(sections_fts) FROM sections_fts
		WHERE sections_fts MATCH 'effects'
		ORDER BY bm25(sections_fts)`).Scan(&sectionID, &rank); err != nil {
		t.Fatalf("bm25() ranking query: %v", err)
	}
	if sectionID != "s1" {
		t.Fatalf("bm25() query returned section %q, want %q", sectionID, "s1")
	}
	// SQLite ranks matched documents with negative bm25() values.
	if rank >= 0 {
		t.Fatalf("bm25() returned %f for a matched document, want a negative rank", rank)
	}

	if err := db.QueryRow(`SELECT section_id FROM sections_fts
		WHERE sections_fts MATCH 'nosuchtoken'`).Scan(&sectionID); err != sql.ErrNoRows {
		t.Fatalf("query for absent token: got error %v, want %v", err, sql.ErrNoRows)
	}
}
