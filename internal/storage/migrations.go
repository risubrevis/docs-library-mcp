package storage

import (
	"context"
	"database/sql"
	"fmt"
)

// migration is one sequential schema step. Version N is recorded in
// PRAGMA user_version immediately after its statements commit, so a partially
// applied migration never advances the schema version (design D13).
type migration struct {
	version    int
	statements []string
}

var migrations = []migration{
	{
		version: 1,
		statements: []string{
			createLibrariesTable,
			createSectionsTable,
			createSectionsLibraryIndex,
			createSectionsParentIndex,
			createLibrariesSortOrderIndex,
		},
	},
	{
		version: 2,
		statements: []string{
			createSectionsFTS,
			createSectionsFTSInsertTrigger,
			createSectionsFTSUpdateTrigger,
			createSectionsFTSDeleteTrigger,
		},
	},
}

// RunMigrations applies every migration newer than the stored schema version,
// each inside its own transaction, and aborts on the first failure.
func RunMigrations(db *DB) error {
	db.writeMu.Lock()
	defer db.writeMu.Unlock()

	return runMigrations(context.Background(), db.DB, migrations)
}

// runMigrations is separated from RunMigrations so tests can inject an
// arbitrary migration list.
func runMigrations(ctx context.Context, pool *sql.DB, list []migration) error {
	for _, m := range list {
		if err := applyMigration(ctx, pool, m); err != nil {
			return fmt.Errorf("migration %d: %w", m.version, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, pool *sql.DB, m migration) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	current, err := schemaVersion(tx)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if current >= m.version {
		_ = tx.Rollback()
		return nil
	}

	for _, statement := range m.statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("%w: %s", err, abbreviate(statement))
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("bump schema version to %d: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("commit migration %d: %w", m.version, err)
	}
	return nil
}

func schemaVersion(tx *sql.Tx) (int, error) {
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

func abbreviate(statement string) string {
	const limit = 60
	if len(statement) <= limit {
		return statement
	}
	return statement[:limit] + "…"
}
