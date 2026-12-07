package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestDefaultRespectsXDGVariables pins the primary resolution rule: an
// explicit XDG root is used verbatim with the docs-library-mcp directory
// appended.
func TestDefaultRespectsXDGVariables(t *testing.T) {
	dataHome, configHome, stateHome := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)

	cfg := Default()

	if cfg.Addr != "127.0.0.1:8765" {
		t.Errorf("default addr = %q, want %q", cfg.Addr, "127.0.0.1:8765")
	}
	if got, want := cfg.DBPath, filepath.Join(dataHome, appDirName, "docs.db"); got != want {
		t.Errorf("db path = %q, want %q", got, want)
	}
	if got, want := cfg.ConfigPath, filepath.Join(configHome, appDirName, "config.yaml"); got != want {
		t.Errorf("config path = %q, want %q", got, want)
	}
	if got, want := cfg.StateDir, filepath.Join(stateHome, appDirName); got != want {
		t.Errorf("state dir = %q, want %q", got, want)
	}
}

// TestDefaultFallsBackToHome checks the XDG defaults under $HOME when the
// variables are unset; an empty value counts as unset per the spec.
func TestDefaultFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")

	cfg := Default()

	if got, want := cfg.DBPath, filepath.Join(home, ".local", "share", appDirName, "docs.db"); got != want {
		t.Errorf("db path = %q, want %q", got, want)
	}
	if got, want := cfg.ConfigPath, filepath.Join(home, ".config", appDirName, "config.yaml"); got != want {
		t.Errorf("config path = %q, want %q", got, want)
	}
	if got, want := cfg.StateDir, filepath.Join(home, ".local", "state", appDirName); got != want {
		t.Errorf("state dir = %q, want %q", got, want)
	}
}

// clearAppEnv resets the application-level environment overrides so a test
// only reacts to the XDG roots it configures itself; empty counts as unset.
func clearAppEnv(t *testing.T) {
	t.Helper()
	t.Setenv(envAddrVar, "")
	t.Setenv(envDBVar, "")
}

// TestLoadCreatesDirectoriesWithRestrictedMode verifies the first-run setup:
// all three application directories materialise with mode 0750, private to
// the owner and their group.
func TestLoadCreatesDirectoriesWithRestrictedMode(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))

	if _, err := Load(); err != nil {
		t.Fatalf("load config: %v", err)
	}

	for _, dir := range []string{
		"data/" + appDirName,
		"config/" + appDirName,
		"state/" + appDirName,
	} {
		info, err := os.Stat(filepath.Join(base, dir))
		if err != nil {
			t.Fatalf("directory %s was not created: %v", dir, err)
		}
		if !info.IsDir() {
			t.Errorf("%s is not a directory", dir)
		}
		if perm := info.Mode().Perm(); perm != 0o750 {
			t.Errorf("directory %s has mode %o, want %o", dir, perm, 0o750)
		}
	}
}

// TestLoadWithoutConfigFileReturnsDefault pins optionality: a missing
// config.yaml is not an error and not an override.
func TestLoadWithoutConfigFileReturnsDefault(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	clearAppEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load without config file: %v", err)
	}

	if want := Default(); cfg != want {
		t.Errorf("config = %+v, want default %+v", cfg, want)
	}
}

// TestLoadOverridesFromConfigFile checks that the two server-relevant keys —
// addr and db_path — take effect while the path layout stays resolved.
func TestLoadOverridesFromConfigFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	clearAppEnv(t)

	configDir := filepath.Join(base, "config", appDirName)
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	dbPath := filepath.Join(base, "legacy", "docs.db")
	configYAML := fmt.Sprintf("addr: 0.0.0.0:9999\ndb_path: %s\n", dbPath)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load with config file: %v", err)
	}

	if cfg.Addr != "0.0.0.0:9999" {
		t.Errorf("addr = %q, want %q", cfg.Addr, "0.0.0.0:9999")
	}
	if cfg.DBPath != dbPath {
		t.Errorf("db path = %q, want %q", cfg.DBPath, dbPath)
	}
	if info, err := os.Stat(filepath.Dir(dbPath)); err != nil || !info.IsDir() {
		t.Errorf("directory %s for the overridden db path was not created", filepath.Dir(dbPath))
	}
	if want := Default().StateDir; cfg.StateDir != want {
		t.Errorf("state dir = %q, want default %q", cfg.StateDir, want)
	}
	if want := Default().ConfigPath; cfg.ConfigPath != want {
		t.Errorf("config path = %q, want default %q", cfg.ConfigPath, want)
	}
}

// TestLoadRejectsMalformedConfigFile makes sure a broken YAML file surfaces
// as an error instead of being silently ignored.
func TestLoadRejectsMalformedConfigFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))

	configDir := filepath.Join(base, "config", appDirName)
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte("addr: [unclosed"), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	if _, err := Load(); err == nil {
		t.Error("malformed config file must fail to load")
	}
}

// TestLoadOverridesFromEnvironment pins the environment layer of the
// precedence chain: both DOCS_LIBRARY_MCP_* variables take effect without a
// config file, the XDG-derived paths stay in place, and unrelated variables
// sharing the prefix are ignored.
func TestLoadOverridesFromEnvironment(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	clearAppEnv(t)

	dbPath := filepath.Join(base, "env-chosen", "docs.db")
	t.Setenv(envAddrVar, "127.0.0.1:7070")
	t.Setenv(envDBVar, dbPath)
	t.Setenv("DOCS_LIBRARY_MCP_NOT_A_SETTING", "noise")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load with environment overrides: %v", err)
	}

	if cfg.Addr != "127.0.0.1:7070" {
		t.Errorf("addr = %q, want %q", cfg.Addr, "127.0.0.1:7070")
	}
	if cfg.DBPath != dbPath {
		t.Errorf("db path = %q, want %q", cfg.DBPath, dbPath)
	}
	if want := filepath.Join(base, "state", appDirName); cfg.StateDir != want {
		t.Errorf("state dir = %q, want %q", cfg.StateDir, want)
	}
	if info, err := os.Stat(filepath.Dir(dbPath)); err != nil || !info.IsDir() {
		t.Errorf("directory %s for the overridden db path was not created", filepath.Dir(dbPath))
	}
}

// TestLoadEmptyEnvironmentValuesCountAsUnset keeps shell-exported empty
// variables from clobbering the config file: empty means unset, as with the
// XDG roots.
func TestLoadEmptyEnvironmentValuesCountAsUnset(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))

	configDir := filepath.Join(base, "config", appDirName)
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	dbPath := filepath.Join(base, "file", "docs.db")
	configYAML := fmt.Sprintf("addr: 127.0.0.1:9000\ndb_path: %s\n", dbPath)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	t.Setenv(envAddrVar, "")
	t.Setenv(envDBVar, "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load with empty environment variables: %v", err)
	}

	if cfg.Addr != "127.0.0.1:9000" {
		t.Errorf("addr = %q, want the config file value %q", cfg.Addr, "127.0.0.1:9000")
	}
	if cfg.DBPath != dbPath {
		t.Errorf("db path = %q, want the config file value %q", cfg.DBPath, dbPath)
	}
}

// TestLoadEnvironmentBeatsConfigFile pins the expected override order:
// config.yaml values win over the built-in defaults and the environment
// wins over the config file, so flags > env > config file > defaults holds
// once the CLI layer adds its flags on top.
func TestLoadEnvironmentBeatsConfigFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))

	configDir := filepath.Join(base, "config", appDirName)
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	fileAddr, fileDB := "127.0.0.1:9000", filepath.Join(base, "file", "docs.db")
	configYAML := fmt.Sprintf("addr: %s\ndb_path: %s\n", fileAddr, fileDB)
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configYAML), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	envAddr, envDB := "127.0.0.1:8000", filepath.Join(base, "env", "docs.db")
	t.Setenv(envAddrVar, envAddr)
	t.Setenv(envDBVar, envDB)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load with environment and config file: %v", err)
	}

	if cfg.Addr != envAddr {
		t.Errorf("addr = %q, want the environment value %q over the config file %q", cfg.Addr, envAddr, fileAddr)
	}
	if cfg.DBPath != envDB {
		t.Errorf("db path = %q, want the environment value %q over the config file %q", cfg.DBPath, envDB, fileDB)
	}
}

// TestLoadStateDirStaysUnderXDGStateHome guards the runtime-state contract:
// the resolved state directory lives under the XDG state root, and Load
// creates it so serve can start writing its log without extra setup.
func TestLoadStateDirStaysUnderXDGStateHome(t *testing.T) {
	stateHome := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateHome)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clearAppEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	want := filepath.Join(stateHome, appDirName)
	if cfg.StateDir != want {
		t.Errorf("state dir = %q, want %q", cfg.StateDir, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("state dir %s was not created by Load: %v", want, err)
	}
}
