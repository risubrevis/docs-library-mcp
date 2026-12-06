package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// defaultDatabasePath resolves the XDG data location of docs.db for the --db
// flag default. The config package (milestone 6) will take ownership of this;
// until then the CLI computes it directly from the environment.
func defaultDatabasePath() string {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "docs.db"
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataHome, "docs-library-mcp", "docs.db")
}

// openDatabase opens the SQLite file, creating missing directories on the way,
// and brings the schema up to date. First-run imports and exports must work
// without any manual setup.
func openDatabase(path string) (*storage.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory %s: %w", filepath.Dir(path), err)
	}
	db, err := storage.Open(path)
	if err != nil {
		return nil, err
	}
	if err := storage.RunMigrations(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate database %s: %w", path, err)
	}
	return db, nil
}
