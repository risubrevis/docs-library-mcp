package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// TestRootHelpListsEveryCommand guards top-level discovery (design D9): the
// root help alone must reveal every command, including the server surface.
func TestRootHelpListsEveryCommand(t *testing.T) {
	stdout, _, err := runCLI(t, "--help")
	if err != nil {
		t.Fatalf("root --help returned error: %v", err)
	}
	for _, command := range []string{"verify", "import", "export", "lib", "section", "serve", "stdio", "version"} {
		if !strings.Contains(stdout, command) {
			t.Errorf("root help missing command %q\nstdout: %s", command, stdout)
		}
	}
}

// TestNewCommandsExposeHelp pins that the reserved commands are actually
// registered and answer --help, not merely listed by the root.
func TestNewCommandsExposeHelp(t *testing.T) {
	for _, args := range [][]string{{"serve", "--help"}, {"stdio", "--help"}, {"version", "--help"}} {
		stdout, _, err := runCLI(t, args...)
		if err != nil {
			t.Fatalf("%v returned error: %v\nstdout: %s", args, err, stdout)
		}
		for _, want := range []string{"Usage:"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("help output of %v missing %q\nstdout: %s", args, want, stdout)
			}
		}
	}
}

func TestLibHelpListsSubcommands(t *testing.T) {
	stdout, _, err := runCLI(t, "lib", "--help")
	if err != nil {
		t.Fatalf("lib --help returned error: %v", err)
	}
	for _, subcommand := range []string{"list", "show", "update", "enable", "disable", "delete"} {
		if !strings.Contains(stdout, subcommand) {
			t.Errorf("lib help missing subcommand %q\nstdout: %s", subcommand, stdout)
		}
	}
}

func TestSectionHelpListsSubcommands(t *testing.T) {
	stdout, _, err := runCLI(t, "section", "--help")
	if err != nil {
		t.Fatalf("section --help returned error: %v", err)
	}
	for _, subcommand := range []string{"list", "enable", "disable", "move", "delete"} {
		if !strings.Contains(stdout, subcommand) {
			t.Errorf("section help missing subcommand %q\nstdout: %s", subcommand, stdout)
		}
	}
}

// TestSubcommandHelpShowsUsageAndFlags keeps the leaf commands self-sufficient:
// each help screen must show the usage line, an example, and every flag with
// its description.
func TestSubcommandHelpShowsUsageAndFlags(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		contains []string
	}{
		{
			name:     "lib list",
			args:     []string{"lib", "list", "--help"},
			contains: []string{"Usage:", "docs-library-mcp lib list [flags]", "Examples:", "--all", "--json", "--db"},
		},
		{
			name:     "lib delete",
			args:     []string{"lib", "delete", "--help"},
			contains: []string{"Usage:", "library-id", "--force", "--db"},
		},
		{
			name:     "section move",
			args:     []string{"section", "move", "--help"},
			contains: []string{"Usage:", "section-id", "--up", "--down", "--parent", "--json", "--db"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := runCLI(t, tc.args...)
			if err != nil {
				t.Fatalf("%v returned error: %v\nstdout: %s", tc.args, err, stdout)
			}
			for _, want := range tc.contains {
				if !strings.Contains(stdout, want) {
					t.Errorf("help output missing %q\nstdout: %s", want, stdout)
				}
			}
		})
	}
}

// TestSuccessfulCommandExitsZero pins the success branch of the exit-code
// contract; every err-free test below depends on the same mapping.
func TestSuccessfulCommandExitsZero(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) { seedLibrariesFixture(t, db) })

	_, _, err := runCLI(t, "lib", "list", "--db", dbPath)
	if err != nil {
		t.Fatalf("successful command must exit 0, got error: %v", err)
	}
}

func TestUnknownLibraryExitsOne(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) { seedLibrariesFixture(t, db) })

	_, stderr, err := runCLI(t, "lib", "show", "ghost", "--db", dbPath)
	if err == nil {
		t.Fatal("unknown library must fail")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("unknown library exit code = %d, want %d (error: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(stderr, "not found") {
		t.Errorf("stderr should name the missing resource\ngot: %s", stderr)
	}
}

func TestBadFlagExitsTwo(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) { seedLibrariesFixture(t, db) })

	_, stderr, err := runCLI(t, "lib", "list", "--bad-flag", "--db", dbPath)
	if err == nil {
		t.Fatal("unknown flag must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("bad flag exit code = %d, want %d (error: %v)", code, ExitUsage, err)
	}
	if !strings.Contains(stderr, "unknown flag") {
		t.Errorf("stderr should report the unknown flag\ngot: %s", stderr)
	}
}

func TestMissingArgumentExitsTwo(t *testing.T) {
	_, _, err := runCLI(t, "lib", "show")
	if err == nil {
		t.Fatal("missing argument must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("missing argument exit code = %d, want %d (error: %v)", code, ExitUsage, err)
	}
}

func TestUnknownCommandExitsTwo(t *testing.T) {
	_, _, err := runCLI(t, "bogus")
	if err == nil {
		t.Fatal("unknown command must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("unknown command exit code = %d, want %d (error: %v)", code, ExitUsage, err)
	}
}

func TestInvalidSectionIDExitsTwo(t *testing.T) {
	_, _, err := runCLI(t, "section", "move", "not-an-id", "--up")
	if err == nil {
		t.Fatal("invalid section id must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("invalid section id exit code = %d, want %d (error: %v)", code, ExitUsage, err)
	}
}

// TestServeHelpShowsFlags pins the reserved --addr/--db flag surface of the
// serve command through help alone, without starting a server.
func TestServeHelpShowsFlags(t *testing.T) {
	stdout, _, err := runCLI(t, "serve", "--help")
	if err != nil {
		t.Fatalf("serve --help returned error: %v\nstdout: %s", err, stdout)
	}
	for _, want := range []string{"--addr", "--db"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("serve help missing flag %q\nstdout: %s", want, stdout)
		}
	}
}

func TestLibraryStateJSONReportsUpdatedState(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) { seedLibrariesFixture(t, db) })

	stdout, _, err := runCLI(t, "lib", "disable", "api-guide", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("lib disable --json returned error: %v\nstdout: %s", err, stdout)
	}
	var library libraryJSON
	decodeJSON(t, stdout, &library)
	if library.ID != "api-guide" {
		t.Errorf("json id = %q, want %q", library.ID, "api-guide")
	}
	if library.Active {
		t.Error("disable --json must report the library as inactive")
	}

	stdout, _, err = runCLI(t, "lib", "enable", "api-guide", "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("lib enable --json returned error: %v\nstdout: %s", err, stdout)
	}
	decodeJSON(t, stdout, &library)
	if !library.Active {
		t.Error("enable --json must report the library as active")
	}
}

func TestSectionStateJSONReportsUpdatedState(t *testing.T) {
	var sectionIDs map[string]int64
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "api-guide", Name: "API Guide", IsActive: true})
		sectionIDs = seedSectionTree(t, db, "api-guide")
	})
	sectionID := strconv.FormatInt(sectionIDs["Getting started"], 10)

	stdout, _, err := runCLI(t, "section", "disable", sectionID, "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("section disable --json returned error: %v\nstdout: %s", err, stdout)
	}
	var section sectionJSON
	decodeJSON(t, stdout, &section)
	if section.ID != sectionIDs["Getting started"] {
		t.Errorf("json id = %d, want %d", section.ID, sectionIDs["Getting started"])
	}
	if section.Active {
		t.Error("disable --json must report the section as inactive")
	}

	stdout, _, err = runCLI(t, "section", "enable", sectionID, "--db", dbPath, "--json")
	if err != nil {
		t.Fatalf("section enable --json returned error: %v\nstdout: %s", err, stdout)
	}
	decodeJSON(t, stdout, &section)
	if !section.Active {
		t.Error("enable --json must report the section as active")
	}
}

// TestSectionMoveValidationExitsTwo pins the exactly-one-move-flag rule as a
// usage error so agents learn how to call the command, not just that it broke.
// The flags are validated after the section resolves, so a real tree matters.
func TestSectionMoveValidationExitsTwo(t *testing.T) {
	var sectionIDs map[string]int64
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "api-guide", Name: "API Guide", IsActive: true})
		sectionIDs = seedSectionTree(t, db, "api-guide")
	})
	sectionID := strconv.FormatInt(sectionIDs["Getting started"], 10)

	cases := []struct {
		name string
		args []string
	}{
		{"no action", []string{"section", "move", sectionID, "--db", dbPath}},
		{"two actions", []string{"section", "move", sectionID, "--db", dbPath, "--up", "--down"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, err := runCLI(t, tc.args...)
			if err == nil {
				t.Fatal("invalid move invocation must fail")
			}
			if code := ExitCode(err); code != ExitUsage {
				t.Errorf("invalid move exit code = %d, want %d (error: %v)", code, ExitUsage, err)
			}
			if !strings.Contains(stderr, "--up") {
				t.Errorf("stderr should mention the move flags\ngot: %s", stderr)
			}
		})
	}
}

// TestNothingToUpdateExitsTwo pins that lib update without flags is a usage
// mistake, guiding agents to the editable fields in the message.
func TestNothingToUpdateExitsTwo(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "api-guide", Name: "API Guide", IsActive: true})
	})

	_, stderr, err := runCLI(t, "lib", "update", "api-guide", "--db", dbPath)
	if err == nil {
		t.Fatal("lib update without flags must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("nothing-to-update exit code = %d, want %d (error: %v)", code, ExitUsage, err)
	}
	if !strings.Contains(stderr, "--name") {
		t.Errorf("stderr should point at the editable flags\ngot: %s", stderr)
	}
}

// TestDataCommandsDefaultToXDGDatabasePath checks the config integration:
// omitting --db falls back to the resolved XDG location instead of failing.
// The config file and application environment variables are pinned empty so a
// developer machine's config.yaml cannot redirect the default resolution.
func TestDataCommandsDefaultToXDGDatabasePath(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("DOCS_LIBRARY_MCP_DB", "")

	_, _, err := runCLI(t, "import", corpusPath("nested_headings.md"), "--json")
	if err != nil {
		t.Fatalf("first-run import must import into the default XDG database: %v", err)
	}
	wantDB := filepath.Join(dataHome, "docs-library-mcp", "docs.db")
	if _, err := os.Stat(wantDB); err != nil {
		t.Fatalf("default database %s was not created: %v", wantDB, err)
	}
}
