package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// setXDGTempHomes pins the three XDG roots to fresh temp dirs so version
// output is deterministic and tests never write into the real $HOME.
func setXDGTempHomes(t *testing.T) (dataHome, configHome, stateHome string) {
	t.Helper()

	dataHome, configHome, stateHome = t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)
	return dataHome, configHome, stateHome
}

func TestVersionPrintsBuildMetadataAndXDGPaths(t *testing.T) {
	dataHome, configHome, stateHome := setXDGTempHomes(t)

	stdout, _, err := runCLI(t, "version")
	if err != nil {
		t.Fatalf("version returned error: %v\nstdout: %s", err, stdout)
	}
	for _, want := range []string{
		"docs-library-mcp test (commit test)",
		filepath.Join(dataHome, "docs-library-mcp", "docs.db"),
		filepath.Join(configHome, "docs-library-mcp", "config.yaml"),
		filepath.Join(stateHome, "docs-library-mcp"),
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("version output missing %q\nstdout: %s", want, stdout)
		}
	}
}

func TestVersionJSONIsValidAndComplete(t *testing.T) {
	dataHome, configHome, stateHome := setXDGTempHomes(t)

	stdout, _, err := runCLI(t, "version", "--json")
	if err != nil {
		t.Fatalf("version --json returned error: %v\nstdout: %s", err, stdout)
	}

	var report versionReport
	decodeJSON(t, stdout, &report)
	if report.Version != "test" {
		t.Errorf("json version = %q, want %q", report.Version, "test")
	}
	if report.Commit != "test" {
		t.Errorf("json commit = %q, want %q", report.Commit, "test")
	}
	if got, want := report.DBPath, filepath.Join(dataHome, "docs-library-mcp", "docs.db"); got != want {
		t.Errorf("json db_path = %q, want %q", got, want)
	}
	if got, want := report.ConfigPath, filepath.Join(configHome, "docs-library-mcp", "config.yaml"); got != want {
		t.Errorf("json config_path = %q, want %q", got, want)
	}
	if got, want := report.StateDir, filepath.Join(stateHome, "docs-library-mcp"); got != want {
		t.Errorf("json state_dir = %q, want %q", got, want)
	}
}
