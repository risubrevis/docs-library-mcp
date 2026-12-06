package cli

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// runLibCommand executes the lib group against dbPath and returns the captured
// stdout, stderr, and execution error.
func runLibCommand(t *testing.T, dbPath string, args ...string) (string, string, error) {
	t.Helper()

	commandLine := append([]string{"lib"}, args...)
	commandLine = append(commandLine, "--db", dbPath)
	return runCLI(t, commandLine...)
}

// seedTwoLibraryDatabase stores only the library fixture, without sections.
func seedTwoLibraryDatabase(t *testing.T) string {
	t.Helper()

	return seedDatabase(t, func(db *storage.DB) {
		seedLibrariesFixture(t, db)
	})
}

// seedLibraryWithTree stores the library fixture plus a section tree under the
// active library, returning the generated section ids keyed by title.
func seedLibraryWithTree(t *testing.T) (string, map[string]int64) {
	t.Helper()

	var sectionIDs map[string]int64
	dbPath := seedDatabase(t, func(db *storage.DB) {
		seedLibrariesFixture(t, db)
		sectionIDs = seedSectionTree(t, db, "api-guide")
	})
	return dbPath, sectionIDs
}

func decodeLibraryList(t *testing.T, output string) []librarySummaryJSON {
	t.Helper()

	var listed []librarySummaryJSON
	decodeJSON(t, output, &listed)
	return listed
}

func TestLibListHidesInactiveLibrariesByDefault(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	stdout, _, err := runLibCommand(t, dbPath, "list")
	if err != nil {
		t.Fatalf("lib list: %v", err)
	}
	if !strings.Contains(stdout, "api-guide") {
		t.Errorf("default lib list is missing the active library\n%s", stdout)
	}
	if strings.Contains(stdout, "legacy-notes") {
		t.Errorf("default lib list leaked the inactive library\n%s", stdout)
	}
}

func TestLibListAllIncludesInactiveLibraries(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	stdout, _, err := runLibCommand(t, dbPath, "list", "--all")
	if err != nil {
		t.Fatalf("lib list --all: %v", err)
	}
	for _, want := range []string{"api-guide", "legacy-notes", "active", "inactive"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("--all output must show %q with its state label\n%s", want, stdout)
		}
	}
}

func TestLibListJSONEmitsValidArray(t *testing.T) {
	dbPath, _ := seedLibraryWithTree(t)

	stdout, _, err := runLibCommand(t, dbPath, "list", "--json")
	if err != nil {
		t.Fatalf("lib list --json: %v", err)
	}
	listed := decodeLibraryList(t, stdout)
	if len(listed) != 1 {
		t.Fatalf("default list must show only the active library, got %d entries: %+v", len(listed), listed)
	}
	summary := listed[0]
	if summary.ID != "api-guide" || !summary.Active {
		t.Errorf("active library must be marked active: %+v", summary)
	}
	if summary.SectionCount != 4 {
		t.Errorf("listing must carry the active section count, got %d", summary.SectionCount)
	}
	if len(summary.Tags) != 2 {
		t.Errorf("tags must serialize as an array, got %+v", summary.Tags)
	}

	allOutput, _, err := runLibCommand(t, dbPath, "list", "--all", "--json")
	if err != nil {
		t.Fatalf("lib list --all --json: %v", err)
	}
	everyone := decodeLibraryList(t, allOutput)
	if len(everyone) != 2 {
		t.Fatalf("--all must list both libraries, got %d entries: %+v", len(everyone), everyone)
	}
	states := make(map[string]bool, len(everyone))
	for _, entry := range everyone {
		states[entry.ID] = entry.Active
	}
	if !states["api-guide"] || states["legacy-notes"] {
		t.Errorf("--all must keep states distinguishable: %+v", states)
	}
}

func TestLibShowDisplaysLibraryMetadata(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	stdout, _, err := runLibCommand(t, dbPath, "show", "api-guide")
	if err != nil {
		t.Fatalf("lib show: %v", err)
	}
	for _, want := range []string{
		"id: api-guide",
		"name: API Guide",
		"version: 2.1",
		"description: REST and GraphQL endpoints",
		"tags: api, rest",
		"state: active",
		"sort_order: 0",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("lib show output missing %q\n%s", want, stdout)
		}
	}
}

func TestLibShowTreeRendersSectionHierarchy(t *testing.T) {
	dbPath, ids := seedLibraryWithTree(t)

	stdout, _, err := runLibCommand(t, dbPath, "show", "api-guide", "--tree")
	if err != nil {
		t.Fatalf("lib show --tree: %v", err)
	}
	parentLine := fmt.Sprintf("#%d Getting started", ids["Getting started"])
	childLine := fmt.Sprintf("  #%d Installation", ids["Installation"])
	parentAt := strings.Index(stdout, parentLine)
	childAt := strings.Index(stdout, childLine)
	if parentAt < 0 || childAt < 0 {
		t.Fatalf("tree must render ids and titles for every root and child\n%s", stdout)
	}
	if childAt < parentAt {
		t.Errorf("child %q must render after its parent %q\n%s", childLine, parentLine, stdout)
	}
}

func TestLibShowUnknownLibraryFails(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	_, _, err := runLibCommand(t, dbPath, "show", "missing")
	if err == nil {
		t.Fatal("lib show with an unknown id must fail")
	}
	if !strings.Contains(err.Error(), `library "missing" not found`) {
		t.Errorf("error must name the missing library, got: %v", err)
	}
}

func TestLibUpdateNamePersists(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	if _, _, err := runLibCommand(t, dbPath, "update", "api-guide", "--name", "Renamed Guide"); err != nil {
		t.Fatalf("lib update --name: %v", err)
	}

	stdout, _, err := runLibCommand(t, dbPath, "show", "api-guide")
	if err != nil {
		t.Fatalf("lib show after update: %v", err)
	}
	if !strings.Contains(stdout, "name: Renamed Guide") {
		t.Errorf("renamed library must persist\n%s", stdout)
	}
}

func TestLibUpdateOrderRepositionsLibrary(t *testing.T) {
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "first", Name: "First", Version: "1", IsActive: true})
		testutil.SeedLibrary(t, db, storage.Library{ID: "second", Name: "Second", Version: "1", IsActive: true, SortOrder: 1})
		testutil.SeedLibrary(t, db, storage.Library{ID: "third", Name: "Third", Version: "1", IsActive: true, SortOrder: 2})
	})

	if _, _, err := runLibCommand(t, dbPath, "update", "third", "--order", "0"); err != nil {
		t.Fatalf("lib update --order: %v", err)
	}

	stdout, _, err := runLibCommand(t, dbPath, "list", "--json")
	if err != nil {
		t.Fatalf("lib list --json after reorder: %v", err)
	}
	listed := decodeLibraryList(t, stdout)
	ids := make([]string, 0, len(listed))
	for _, entry := range listed {
		ids = append(ids, entry.ID)
	}
	want := []string{"third", "first", "second"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("--order 0 must move third to the front and renumber the rest\nwant: %v\ngot:  %v", want, ids)
	}
}

func TestLibUpdateWithoutAnyChangeFails(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	_, _, err := runLibCommand(t, dbPath, "update", "api-guide")
	if err == nil {
		t.Fatal("lib update without flags must fail instead of silently doing nothing")
	}
	if !strings.Contains(err.Error(), "nothing to update") {
		t.Errorf("error must point to the update flags, got: %v", err)
	}
}

func TestLibDisableHidesLibraryFromDefaultList(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	if _, _, err := runLibCommand(t, dbPath, "disable", "api-guide"); err != nil {
		t.Fatalf("lib disable: %v", err)
	}

	stdout, _, err := runLibCommand(t, dbPath, "list")
	if err != nil {
		t.Fatalf("lib list after disable: %v", err)
	}
	if strings.Contains(stdout, "api-guide") {
		t.Errorf("disabled library must disappear from the default list\n%s", stdout)
	}

	details, _, err := runLibCommand(t, dbPath, "show", "api-guide")
	if err != nil {
		t.Fatalf("lib show after disable: %v", err)
	}
	if !strings.Contains(details, "state: inactive") {
		t.Errorf("disabled library must persist as inactive\n%s", details)
	}
}

func TestLibEnableRestoresDisabledLibrary(t *testing.T) {
	dbPath := seedTwoLibraryDatabase(t)

	if _, _, err := runLibCommand(t, dbPath, "enable", "legacy-notes"); err != nil {
		t.Fatalf("lib enable: %v", err)
	}

	stdout, _, err := runLibCommand(t, dbPath, "list")
	if err != nil {
		t.Fatalf("lib list after enable: %v", err)
	}
	if !strings.Contains(stdout, "legacy-notes") {
		t.Errorf("enabled library must reappear in the default list\n%s", stdout)
	}
}

func TestLibDeleteForceRemovesLibraryAndSections(t *testing.T) {
	dbPath, _ := seedLibraryWithTree(t)

	stdout, _, err := runLibCommand(t, dbPath, "delete", "api-guide", "--force")
	if err != nil {
		t.Fatalf("lib delete --force: %v", err)
	}
	if !strings.Contains(stdout, `deleted library "api-guide"`) {
		t.Errorf("delete must report what it removed\n%s", stdout)
	}

	if _, _, err := runLibCommand(t, dbPath, "show", "api-guide"); err == nil {
		t.Error("deleted library must no longer be retrievable")
	}

	db := openCheckDB(t, dbPath)
	sections, err := db.ListSections(context.Background(), "api-guide")
	if err != nil {
		t.Fatalf("list sections after library delete: %v", err)
	}
	if len(sections) != 0 {
		t.Errorf("library delete must cascade to its sections, %d remain", len(sections))
	}
}

func TestLibDeleteWithoutForceInNonTTYFailsSafely(t *testing.T) {
	dbPath, _ := seedLibraryWithTree(t)

	_, _, err := runLibCommand(t, dbPath, "delete", "api-guide")
	if err == nil {
		t.Fatal("delete without --force must fail in a non-interactive context")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error must tell the caller to pass --force, got: %v", err)
	}

	db := openCheckDB(t, dbPath)
	if _, err := db.GetLibrary(context.Background(), "api-guide"); err != nil {
		t.Fatalf("refused delete must leave the library alone: %v", err)
	}
	sections, err := db.ListSections(context.Background(), "api-guide")
	if err != nil {
		t.Fatalf("list sections after refused delete: %v", err)
	}
	if len(sections) != 4 {
		t.Errorf("refused delete must leave all sections alone, %d remain", len(sections))
	}
}

func TestLibHelpDiscoversSubcommands(t *testing.T) {
	cases := []struct {
		args     []string
		contains []string
	}{
		{
			args:     []string{"lib", "--help"},
			contains: []string{"list", "show", "update", "enable", "disable", "delete"},
		},
		{
			args:     []string{"lib", "list", "--help"},
			contains: []string{"--all", "--json", "--db"},
		},
		{
			args:     []string{"lib", "show", "--help"},
			contains: []string{"--tree", "--json", "--db", "library-id"},
		},
		{
			args:     []string{"lib", "update", "--help"},
			contains: []string{"--name", "--version", "--description", "--order", "--json", "--db"},
		},
		{
			args:     []string{"lib", "delete", "--help"},
			contains: []string{"--force", "confirmation", "--db"},
		},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			stdout, _, err := runCLI(t, tc.args...)
			if err != nil {
				t.Fatalf("help %v returned error: %v", tc.args, err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(stdout, want) {
					t.Errorf("help output missing %q\n%s", want, stdout)
				}
			}
		})
	}
}
