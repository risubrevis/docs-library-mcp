package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// openFileDB opens a migrated file-backed database in a temporary directory;
// WAL behavior under test only exists on disk, not for in-memory databases.
func openFileDB(t *testing.T) *storage.DB {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "docs.db"))
	if err != nil {
		t.Fatalf("open file database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := storage.RunMigrations(db); err != nil {
		t.Fatalf("migrate file database: %v", err)
	}
	return db
}

func TestOpenSetsPragmasOnEveryPooledConnection(t *testing.T) {
	db := openFileDB(t)
	ctx := context.Background()

	connA, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("acquire first connection: %v", err)
	}
	defer connA.Close()
	connB, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("acquire second connection: %v", err)
	}
	defer connB.Close()

	for connIndex, conn := range map[int]*sql.Conn{0: connA, 1: connB} {
		var journalMode string
		if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
			t.Fatalf("connection %d: read journal_mode: %v", connIndex, err)
		}
		if journalMode != "wal" {
			t.Errorf("connection %d: journal_mode = %q, want %q", connIndex, journalMode, "wal")
		}

		var foreignKeys int
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
			t.Fatalf("connection %d: read foreign_keys: %v", connIndex, err)
		}
		if foreignKeys != 1 {
			t.Errorf("connection %d: foreign_keys = %d, want 1", connIndex, foreignKeys)
		}

		var busyTimeout int
		if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
			t.Fatalf("connection %d: read busy_timeout: %v", connIndex, err)
		}
		if busyTimeout != 5000 {
			t.Errorf("connection %d: busy_timeout = %d, want 5000", connIndex, busyTimeout)
		}
	}
}

func TestSecondConnectionReadsDuringOpenWriteTransaction(t *testing.T) {
	db := openFileDB(t)
	ctx := context.Background()
	testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin write transaction: %v", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO libraries (
		id, name, version, description, tags, is_active, sort_order, created_at, updated_at
	) VALUES ('pending', 'Pending', '', '', '[]', 1, 0, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("insert pending library inside transaction: %v", err)
	}

	// WAL lets other connections read the last committed state while this
	// transaction holds the write lock; a two second deadline turns a
	// blocking reader into a loud failure.
	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var visible int
	if err := db.QueryRowContext(readCtx, `SELECT COUNT(*) FROM libraries`).Scan(&visible); err != nil {
		t.Fatalf("second connection could not read during open write transaction: %v", err)
	}
	if visible != 1 {
		t.Fatalf("second connection saw %d libraries, want 1 (uncommitted data must not leak)", visible)
	}
}

func TestWriteTxSerializesConcurrentWriters(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))
	sectionID := testutil.SeedSection(t, db, testSection(libraryID, "counter", nil, 0))

	initial, err := db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("load seeded section: %v", err)
	}

	const writers = 25
	var wg sync.WaitGroup
	errCh := make(chan error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- db.WriteTx(ctx, func(tx *sql.Tx) error {
				var current int
				if err := tx.QueryRowContext(ctx,
					`SELECT token_estimate FROM sections WHERE id = ?`, sectionID,
				).Scan(&current); err != nil {
					return err
				}
				time.Sleep(time.Millisecond)
				_, updateErr := tx.ExecContext(ctx,
					`UPDATE sections SET token_estimate = ? WHERE id = ?`, current+1, sectionID)
				return updateErr
			})
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent write transaction failed: %v", err)
		}
	}

	final, err := db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("reload section: %v", err)
	}
	if final.TokenEstimate != initial.TokenEstimate+writers {
		t.Fatalf("token_estimate = %d, want %d (writers interleaved: lost updates)",
			final.TokenEstimate, initial.TokenEstimate+writers)
	}
}
