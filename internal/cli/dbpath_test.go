package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The precedence tests live against resolveServeInTempScope and
// writeServeConfigYAML from serve_test.go: they pin every XDG root inside a
// temporary base directory and materialise a config.yaml, so only the layers
// a test sets up itself are ever visible.

// defaultDatabasePath returns the XDG default database file inside the pinned
// data directory.
func defaultDatabasePath(t *testing.T, base string) string {
	t.Helper()

	return filepath.Join(base, "data", "docs-library-mcp", "docs.db")
}

// TestResolveDatabasePath pins the precedence the helper implements in
// isolation: an explicitly set flag always wins, otherwise the resolved
// configuration (XDG defaults, config.yaml, DOCS_LIBRARY_MCP_DB) supplies the
// path.
func TestResolveDatabasePath(t *testing.T) {
	base := resolveServeInTempScope(t)

	flagPath := filepath.Join(base, "flag", "docs.db")
	flagCmd := newLibListCmd()
	if err := flagCmd.Flags().Set("db", flagPath); err != nil {
		t.Fatalf("set --db flag: %v", err)
	}
	resolved, err := resolveDatabasePath(flagCmd, flagPath)
	if err != nil {
		t.Fatalf("resolve database path with explicit flag: %v", err)
	}
	if resolved != flagPath {
		t.Errorf("explicit flag = %q, want it kept as %q", resolved, flagPath)
	}

	envDB := filepath.Join(base, "env", "docs.db")
	t.Setenv("DOCS_LIBRARY_MCP_DB", envDB)
	envCmd := newLibListCmd()
	envFlag, _ := envCmd.Flags().GetString("db")
	resolved, err = resolveDatabasePath(envCmd, envFlag)
	if err != nil {
		t.Fatalf("resolve database path without explicit flag: %v", err)
	}
	if resolved != envDB {
		t.Errorf("resolved path = %q, want the environment value %q", resolved, envDB)
	}
}

// TestLibListUsesDatabaseFromEnvironment pins the documented precedence for a
// read-only command run without --db: the environment database is consulted
// instead of the populated XDG default.
func TestLibListUsesDatabaseFromEnvironment(t *testing.T) {
	base := resolveServeInTempScope(t)

	importFile(t, defaultDatabasePath(t, base), corpusPath("nested_headings.md"))

	envDB := filepath.Join(base, "env", "docs.db")
	t.Setenv("DOCS_LIBRARY_MCP_DB", envDB)

	stdout, stderr, err := runCLI(t, "lib", "list")
	if err != nil {
		t.Fatalf("lib list with DOCS_LIBRARY_MCP_DB failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "no libraries stored") {
		t.Errorf("lib list must read the empty environment database, not the seeded default\ngot: %s\nstderr: %s", stdout, stderr)
	}
	if _, statErr := os.Stat(envDB); statErr != nil {
		t.Fatalf("environment database %s was not created: %v", envDB, statErr)
	}
}

// TestImportWritesDatabaseFromEnvironment ensures an import without --db
// honors DOCS_LIBRARY_MCP_DB: rows land in the environment database and the
// XDG default stays untouched.
func TestImportWritesDatabaseFromEnvironment(t *testing.T) {
	base := resolveServeInTempScope(t)

	envDB := filepath.Join(base, "env", "docs.db")
	t.Setenv("DOCS_LIBRARY_MCP_DB", envDB)

	if _, _, err := runCLI(t, "import", corpusPath("nested_headings.md")); err != nil {
		t.Fatalf("import with DOCS_LIBRARY_MCP_DB failed: %v", err)
	}

	defaultDB := defaultDatabasePath(t, base)
	if _, statErr := os.Stat(defaultDB); !os.IsNotExist(statErr) {
		t.Errorf("import with DOCS_LIBRARY_MCP_DB touched the default database %s: %v", defaultDB, statErr)
	}

	db := openCheckDB(t, envDB)
	library, err := db.GetLibrary(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("load library from the environment database: %v", err)
	}
	if library.Name != "Vue.js Guide" {
		t.Errorf("imported library mismatch: %+v", library)
	}
}

// TestExplicitDBFlagBeatsEnvironment keeps the flag at the top of the
// precedence chain: an imported library must land on the flag's database even
// while DOCS_LIBRARY_MCP_DB points somewhere else.
func TestExplicitDBFlagBeatsEnvironment(t *testing.T) {
	base := resolveServeInTempScope(t)

	envDB := filepath.Join(base, "env", "docs.db")
	t.Setenv("DOCS_LIBRARY_MCP_DB", envDB)

	flagDB := filepath.Join(base, "flag", "docs.db")
	if _, _, err := runCLI(t, "import", corpusPath("nested_headings.md"), "--db", flagDB); err != nil {
		t.Fatalf("import with explicit --db failed: %v", err)
	}

	if _, statErr := os.Stat(envDB); !os.IsNotExist(statErr) {
		t.Errorf("environment database %s was created despite the explicit --db flag: %v", envDB, statErr)
	}

	db := openCheckDB(t, flagDB)
	if _, err := db.GetLibrary(t.Context(), "vue-js-guide-3-5"); err != nil {
		t.Fatalf("load library from the flag database: %v", err)
	}
}

// TestConfigFileDBPathReachesDatabaseCommands extends the serve-covered
// precedence chain to the rest of the CLI: with neither flag nor environment
// set, config.yaml's db_path selects the database that lib list opens.
func TestConfigFileDBPathReachesDatabaseCommands(t *testing.T) {
	base := resolveServeInTempScope(t)

	fileDB := filepath.Join(base, "file", "docs.db")
	writeServeConfigYAML(t, base, "127.0.0.1:9000", fileDB)

	stdout, stderr, err := runCLI(t, "lib", "list")
	if err != nil {
		t.Fatalf("lib list with config.yaml db_path failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "no libraries stored") {
		t.Errorf("lib list must read the empty config.yaml database\ngot: %s\nstderr: %s", stdout, stderr)
	}
	if _, statErr := os.Stat(fileDB); statErr != nil {
		t.Fatalf("config.yaml database %s was not created: %v", fileDB, statErr)
	}
	if _, statErr := os.Stat(defaultDatabasePath(t, base)); !os.IsNotExist(statErr) {
		t.Errorf("config.yaml db_path ignored, default database %s was created: %v", defaultDatabasePath(t, base), statErr)
	}
}
