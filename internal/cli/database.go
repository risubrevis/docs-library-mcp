package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// openDatabase opens the SQLite file, creating missing directories on the way,
// and brings the schema up to date. First-run imports and exports must work
// without any manual setup; 0750 matches the XDG directory policy.
func openDatabase(path string) (*storage.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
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

// resolveDatabasePath applies the documented --db precedence for one command
// run: only a flag set on the command line wins over the resolved
// configuration, which already carries XDG defaults, config.yaml overrides,
// and the DOCS_LIBRARY_MCP_DB environment variable. Checking the flag first
// skips config loading entirely for runs that pin the database explicitly.
func resolveDatabasePath(cmd *cobra.Command, flagPath string) (string, error) {
	if cmd.Flags().Changed("db") {
		return flagPath, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	return cfg.DBPath, nil
}
