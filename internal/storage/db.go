package storage

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"

	// Registers the pure-Go SQLite driver under the name "sqlite".
	_ "modernc.org/sqlite"
)

const driverName = "sqlite"

const busyTimeoutMilliseconds = 5000

// memoryDBCounter gives each in-memory database a unique shared-cache name so
// concurrent OpenMemory calls never collide within one process.
var memoryDBCounter atomic.Int64

// DB wraps a SQLite connection pool with an in-process mutex that serializes
// multi-statement writes (design D4): WAL keeps readers concurrent while the
// write mutex keeps bulk mutations from interleaving.
type DB struct {
	*sql.DB
	writeMu sync.Mutex
}

// Open opens (creating if needed) the SQLite database file at path.
func Open(path string) (*DB, error) {
	return open(buildFileDSN(path), path)
}

// OpenMemory opens a private in-memory database. Pooled connections share the
// same instance through SQLite shared cache.
func OpenMemory() (*DB, error) {
	name := fmt.Sprintf("docs-library-mcp-%d", memoryDBCounter.Add(1))
	return open(buildMemoryDSN(name), ":memory:"+name)
}

func open(dsn, target string) (*DB, error) {
	pool, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database %s: %w", target, err)
	}
	if err := pool.Ping(); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("ping sqlite database %s: %w", target, err)
	}
	return &DB{DB: pool}, nil
}

// Close releases the connection pool. Pending write transactions are not
// awaited; callers must finish them before closing.
func (db *DB) Close() error {
	return db.DB.Close()
}

// WriteTx runs fn inside a single transaction, serialized against other
// writers through the in-process mutex. Any error rolls back the transaction
// and is propagated unchanged.
func (db *DB) WriteTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	db.writeMu.Lock()
	defer db.writeMu.Unlock()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write transaction: %w", err)
	}
	if fnErr := fn(tx); fnErr != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf("%w (and rollback failed: %v)", fnErr, rbErr)
		}
		return fnErr
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit write transaction: %w", err)
	}
	return nil
}

// buildFileDSN wires the required pragmas into the DSN so every pooled
// connection gets them, not just the first (SQLite pragmas are per
// connection).
func buildFileDSN(path string) string {
	params := url.Values{}
	params.Add("_txlock", "immediate")
	params.Add("_pragma", "journal_mode(WAL)")
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMilliseconds))
	u := url.URL{Scheme: "file", Path: path, RawQuery: params.Encode()}
	return u.String()
}

// In-memory databases cannot use WAL (SQLite restriction), but keep
// foreign_keys and busy_timeout identical to the file-backed case. The name
// is slash-prefixed: without it SQLite's URI parser reads it as a host and
// rejects the empty in-memory filename.
func buildMemoryDSN(name string) string {
	params := url.Values{}
	params.Add("mode", "memory")
	params.Add("cache", "shared")
	params.Add("_txlock", "immediate")
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMilliseconds))
	u := url.URL{Scheme: "file", Path: "/" + name, RawQuery: params.Encode()}
	return u.String()
}
