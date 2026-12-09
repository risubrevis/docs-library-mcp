package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeServeConfigYAML materialises a config.yaml with the given addr and
// db_path in the configured XDG config directory, simulating a deployment
// whose file settings differ from the defaults.
func writeServeConfigYAML(t *testing.T, base, addr, dbPath string) {
	t.Helper()
	configDir := filepath.Join(base, "config", "docs-library-mcp")
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	configYAML := fmt.Sprintf("addr: %s\ndb_path: %s\n", addr, dbPath)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
}

// resolveServeInTempScope redirects every XDG root into a fresh base
// directory and clears the application overrides, so each call of this test
// helper observes only the layers it sets up itself.
func resolveServeInTempScope(t *testing.T) (base string) {
	t.Helper()
	base = t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("DOCS_LIBRARY_MCP_ADDR", "")
	t.Setenv("DOCS_LIBRARY_MCP_DB", "")
	return base
}

// TestResolveServeOptionsFlagsBeatEnvironmentAndConfigFile pins the top of
// the precedence chain: explicitly set flags win over the environment
// variables, which win over the config file, while the state directory is
// always taken from the resolved configuration.
func TestResolveServeOptionsFlagsBeatEnvironmentAndConfigFile(t *testing.T) {
	base := resolveServeInTempScope(t)

	fileDB := filepath.Join(base, "file", "docs.db")
	writeServeConfigYAML(t, base, "127.0.0.1:9000", fileDB)
	t.Setenv("DOCS_LIBRARY_MCP_ADDR", "127.0.0.1:8000")
	t.Setenv("DOCS_LIBRARY_MCP_DB", filepath.Join(base, "env", "docs.db"))

	flagAddr, flagDB := "127.0.0.1:6001", filepath.Join(base, "flag", "docs.db")
	cmd := newServeCmd()
	for name, value := range map[string]string{"addr": flagAddr, "db": flagDB} {
		if err := cmd.Flags().Set(name, value); err != nil {
			t.Fatalf("set --%s flag: %v", name, err)
		}
	}
	// Parsing fills the bound options struct with the flag values; mirror
	// that here, since resolveServeOptions only re-reads unaffected layers.
	opts := serveOptions{}
	opts.addr, _ = cmd.Flags().GetString("addr")
	opts.dbPath, _ = cmd.Flags().GetString("db")

	resolved, err := resolveServeOptions(cmd, opts)
	if err != nil {
		t.Fatalf("resolve serve options: %v", err)
	}

	if resolved.addr != flagAddr {
		t.Errorf("addr = %q, want the flag value %q", resolved.addr, flagAddr)
	}
	if resolved.dbPath != flagDB {
		t.Errorf("db path = %q, want the flag value %q", resolved.dbPath, flagDB)
	}
	if want := filepath.Join(base, "state", "docs-library-mcp"); resolved.stateDir != want {
		t.Errorf("state dir = %q, want %q from the resolved configuration", resolved.stateDir, want)
	}
}

// TestResolveServeOptionsPrefersEnvironmentOverConfigFile verifies that with
// no flags on the command line, serve consumes the middle of the precedence
// chain: the environment overrides the config file, which overrides the
// defaults it was seeded with.
func TestResolveServeOptionsPrefersEnvironmentOverConfigFile(t *testing.T) {
	base := resolveServeInTempScope(t)

	fileDB := filepath.Join(base, "file", "docs.db")
	writeServeConfigYAML(t, base, "127.0.0.1:9000", fileDB)
	envAddr, envDB := "127.0.0.1:8000", filepath.Join(base, "env", "docs.db")
	t.Setenv("DOCS_LIBRARY_MCP_ADDR", envAddr)
	t.Setenv("DOCS_LIBRARY_MCP_DB", envDB)

	opts, err := resolveServeOptions(newServeCmd(), serveOptions{})
	if err != nil {
		t.Fatalf("resolve serve options: %v", err)
	}

	if opts.addr != envAddr {
		t.Errorf("addr = %q, want the environment value %q over the config file value 127.0.0.1:9000", opts.addr, envAddr)
	}
	if opts.dbPath != envDB {
		t.Errorf("db path = %q, want the environment value %q over the config file value %q", opts.dbPath, envDB, fileDB)
	}
}

// TestOpenServerLogAppendsAcrossRuns checks the runtime-state contract: the
// log file materialises under the state directory, keeps prior content when
// the server restarts, and stays private to the owner.
func TestOpenServerLogAppendsAcrossRuns(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "state", "docs-library-mcp")
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatalf("create state dir: %v", err)
	}

	for _, run := range []string{"first run", "second run"} {
		file, err := openServerLog(stateDir)
		if err != nil {
			t.Fatalf("open server log: %v", err)
		}
		fmt.Fprintln(file, run)
		if err := file.Close(); err != nil {
			t.Fatalf("close server log: %v", err)
		}
	}

	logPath := filepath.Join(stateDir, serverLogFileName)
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read server log: %v", err)
	}
	for _, run := range []string{"first run", "second run"} {
		if !strings.Contains(string(data), run) {
			t.Errorf("server log lost %q after reopen:\n%s", run, data)
		}
	}
	if info, err := os.Stat(logPath); err != nil {
		t.Fatalf("stat server log: %v", err)
	} else if perm := info.Mode().Perm(); perm != logFilePerm {
		t.Errorf("server log has mode %o, want %o", perm, logFilePerm)
	}
}

// TestOpenServerLogWithoutStateDirFallsBackToStderr keeps environments
// without a resolvable XDG root startable: no state directory means no log
// file and no error, leaving slog on its default stderr sink.
func TestOpenServerLogWithoutStateDirFallsBackToStderr(t *testing.T) {
	file, err := openServerLog("")
	if err != nil {
		t.Fatalf("open server log with empty state dir: %v", err)
	}
	if file != nil {
		t.Errorf("open server log with empty state dir = %v, want nil", file)
	}
}

// TestServeAgainstBusyPortFailsWithoutWritingLibraryData exercises the real
// serve command end to end: RunE resolves the options, opens the runtime
// state, and then fails when the configured address is already held by the
// placeholder listener bound below. openDatabase runs before the listener
// binds, so the db file itself materialises even on this failure; the
// write-level contract the command must keep is that it stores no data.
func TestServeAgainstBusyPortFailsWithoutWritingLibraryData(t *testing.T) {
	base := resolveServeInTempScope(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("open placeholder listener: %v", err)
	}
	defer listener.Close()
	busyAddr := listener.Addr().String()

	_, _, err = runCLI(t, "serve", "--addr", busyAddr, "--db", filepath.Join(base, "data", "docs.db"))
	if err == nil {
		t.Fatal("serve against an already-bound address must fail")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("exit code = %d, want %d (err: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(err.Error(), "listen on "+busyAddr) {
		t.Errorf("serve should fail binding %q, got: %v", busyAddr, err)
	}

	// The failed run writes nothing: the database holds exactly zero
	// libraries. openCheckDB keeps the file unmigrated-by-testside, so a
	// future reorder that skips the open entirely fails loudly here.
	db := openCheckDB(t, filepath.Join(base, "data", "docs.db"))
	libraries, err := db.ListLibraries(context.Background(), true)
	if err != nil {
		t.Fatalf("list libraries after failed serve: %v", err)
	}
	if len(libraries) != 0 {
		t.Errorf("failed serve must leave the database empty, found %+v", libraries)
	}
}
