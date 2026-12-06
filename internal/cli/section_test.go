package cli

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// runSectionCommand executes the section group against dbPath and returns the
// captured stdout, stderr, and execution error.
func runSectionCommand(t *testing.T, dbPath string, args ...string) (string, string, error) {
	t.Helper()

	commandLine := append([]string{"section"}, args...)
	commandLine = append(commandLine, "--db", dbPath)
	return runCLI(t, commandLine...)
}

func formatSectionID(id int64) string {
	return strconv.FormatInt(id, 10)
}

// seedSectionDatabase stores the library fixture with the shared section tree.
func seedSectionDatabase(t *testing.T) (string, map[string]int64) {
	t.Helper()

	var sectionIDs map[string]int64
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "api-guide", Name: "API Guide", Version: "2.1", IsActive: true})
		sectionIDs = seedSectionTree(t, db, "api-guide")
	})
	return dbPath, sectionIDs
}

// seedSiblingDatabase stores three root-level sections so sibling reordering
// has a full row of ordered sections to move within.
func seedSiblingDatabase(t *testing.T) (string, map[string]int64) {
	t.Helper()

	ids := make(map[string]int64, 3)
	dbPath := seedDatabase(t, func(db *storage.DB) {
		testutil.SeedLibrary(t, db, storage.Library{ID: "api-guide", Name: "API Guide", Version: "2.1", IsActive: true})
		for i, title := range []string{"Alpha", "Beta", "Gamma"} {
			id := testutil.SeedSection(t, db, storage.Section{
				LibraryID:    "api-guide",
				Title:        title,
				Breadcrumb:   title,
				HeadingLevel: 1,
				Content:      title + " content.",
				SortOrder:    i,
				IsActive:     true,
			})
			ids[title] = id
		}
	})
	return dbPath, ids
}

// sectionStates runs section list --json and indexes the result by section id.
func sectionStates(t *testing.T, dbPath string) map[int64]sectionJSON {
	t.Helper()

	stdout, _, err := runSectionCommand(t, dbPath, "list", "api-guide", "--json")
	if err != nil {
		t.Fatalf("section list --json: %v", err)
	}
	var listed []sectionJSON
	decodeJSON(t, stdout, &listed)
	states := make(map[int64]sectionJSON, len(listed))
	for _, section := range listed {
		states[section.ID] = section
	}
	return states
}

// sectionOrder runs section list --json and returns the titles in display order.
func sectionOrder(t *testing.T, dbPath string) []string {
	t.Helper()

	stdout, _, err := runSectionCommand(t, dbPath, "list", "api-guide", "--json")
	if err != nil {
		t.Fatalf("section list --json: %v", err)
	}
	var listed []sectionJSON
	decodeJSON(t, stdout, &listed)
	titles := make([]string, 0, len(listed))
	for _, section := range listed {
		titles = append(titles, section.Title)
	}
	return titles
}

func TestSectionListShowsSectionsWithHierarchy(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)

	stdout, _, err := runSectionCommand(t, dbPath, "list", "api-guide")
	if err != nil {
		t.Fatalf("section list: %v", err)
	}
	for title, id := range ids {
		if !strings.Contains(stdout, formatSectionID(id)) || !strings.Contains(stdout, title) {
			t.Errorf("section list must show section %q with its id %d\n%s", title, id, stdout)
		}
	}
	if !strings.Contains(stdout, "Getting started > Installation") {
		t.Errorf("breadcrumb must reflect the hierarchy\n%s", stdout)
	}
}

func TestSectionListJSONEmitsValidArray(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)

	stdout, _, err := runSectionCommand(t, dbPath, "list", "api-guide", "--json")
	if err != nil {
		t.Fatalf("section list --json: %v", err)
	}
	var listed []sectionJSON
	decodeJSON(t, stdout, &listed)
	if len(listed) != 4 {
		t.Fatalf("all four seeded sections must be listed, got %d: %+v", len(listed), listed)
	}
	first := listed[0]
	if first.ID != ids["Getting started"] || first.LibraryID != "api-guide" ||
		first.HeadingLevel != 1 || first.ParentID != nil || !first.Active {
		t.Errorf("first section must be the active root: %+v", first)
	}
	installation := listed[1]
	if installation.ParentID == nil || *installation.ParentID != ids["Getting started"] {
		t.Errorf("Installation must sit under Getting started: %+v", installation)
	}
	if installation.Breadcrumb != "Getting started > Installation" {
		t.Errorf("breadcrumb must reflect the hierarchy, got %q", installation.Breadcrumb)
	}

	missingOutput, _, err := runSectionCommand(t, dbPath, "list", "no-such-library", "--json")
	if err == nil {
		t.Fatal("section list for an unknown library must fail")
	}
	if strings.TrimSpace(missingOutput) != "" {
		t.Errorf("failed section list must not print data output, got:\n%s", missingOutput)
	}
	if !strings.Contains(err.Error(), `library "no-such-library" not found`) {
		t.Errorf("error must name the missing library, got: %v", err)
	}
}

func TestSectionListUnknownLibraryFails(t *testing.T) {
	dbPath, _ := seedSectionDatabase(t)

	_, _, err := runSectionCommand(t, dbPath, "list", "missing")
	if err == nil {
		t.Fatal("section list for an unknown library must fail")
	}
	if !strings.Contains(err.Error(), `library "missing" not found`) {
		t.Errorf("error must name the missing library, got: %v", err)
	}
}

func TestSectionDisablePersists(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)
	disabled := ids["Installation"]

	if _, _, err := runSectionCommand(t, dbPath, "disable", formatSectionID(disabled)); err != nil {
		t.Fatalf("section disable: %v", err)
	}

	states := sectionStates(t, dbPath)
	if states[disabled].Active {
		t.Errorf("disabled section must persist as inactive: %+v", states[disabled])
	}
	if !states[ids["Getting started"]].Active {
		t.Error("disabling a child must not disable its parent")
	}
}

func TestSectionEnablePersists(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)
	target := ids["Configuration"]

	if _, _, err := runSectionCommand(t, dbPath, "disable", formatSectionID(target)); err != nil {
		t.Fatalf("section disable: %v", err)
	}
	if _, _, err := runSectionCommand(t, dbPath, "enable", formatSectionID(target)); err != nil {
		t.Fatalf("section enable: %v", err)
	}

	states := sectionStates(t, dbPath)
	if !states[target].Active {
		t.Errorf("enabled section must persist as active: %+v", states[target])
	}
}

func TestSectionMoveUpRepositionsAmongSiblings(t *testing.T) {
	dbPath, ids := seedSiblingDatabase(t)

	if _, _, err := runSectionCommand(t, dbPath, "move", formatSectionID(ids["Beta"]), "--up"); err != nil {
		t.Fatalf("section move --up: %v", err)
	}

	order := sectionOrder(t, dbPath)
	want := []string{"Beta", "Alpha", "Gamma"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("--up must swap Beta ahead of Alpha\nwant: %v\ngot:  %v", want, order)
	}
}

func TestSectionMoveDownRepositionsAmongSiblings(t *testing.T) {
	dbPath, ids := seedSiblingDatabase(t)

	if _, _, err := runSectionCommand(t, dbPath, "move", formatSectionID(ids["Alpha"]), "--down"); err != nil {
		t.Fatalf("section move --down: %v", err)
	}

	order := sectionOrder(t, dbPath)
	want := []string{"Beta", "Alpha", "Gamma"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("--down must push Alpha behind Beta\nwant: %v\ngot:  %v", want, order)
	}
}

func TestSectionMoveParentReparents(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)

	if _, _, err := runSectionCommand(t, dbPath, "move",
		formatSectionID(ids["Configuration"]), "--parent", formatSectionID(ids["Authentication"])); err != nil {
		t.Fatalf("section move --parent: %v", err)
	}

	states := sectionStates(t, dbPath)
	moved := states[ids["Configuration"]]
	if moved.ParentID == nil || *moved.ParentID != ids["Authentication"] {
		t.Errorf("Configuration must become a child of Authentication: %+v", moved)
	}
	if moved.Breadcrumb != "Authentication > Configuration" {
		t.Errorf("reparenting must rebuild the breadcrumb, got %q", moved.Breadcrumb)
	}
}

func TestSectionMoveRejectsBadInvocations(t *testing.T) {
	dbPath, ids := seedSiblingDatabase(t)
	alpha := formatSectionID(ids["Alpha"])

	cases := []struct {
		name     string
		args     []string
		contains string
	}{
		{name: "no action", args: []string{"move", alpha}, contains: "--up"},
		{name: "conflicting actions", args: []string{"move", alpha, "--up", "--down"}, contains: "one"},
		{name: "unknown section", args: []string{"move", "999", "--up"}, contains: "not found"},
		{name: "non-integer id", args: []string{"move", "abc", "--up"}, contains: "integer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := runSectionCommand(t, dbPath, tc.args...)
			if err == nil {
				t.Fatalf("section move %v must fail", tc.args)
			}
			if !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("error must mention %q, got: %v", tc.contains, err)
			}
		})
	}
}

func TestSectionDeleteForceRemovesSubtree(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)

	if _, _, err := runSectionCommand(t, dbPath, "delete", formatSectionID(ids["Getting started"]), "--force"); err != nil {
		t.Fatalf("section delete --force: %v", err)
	}

	states := sectionStates(t, dbPath)
	if _, gone := states[ids["Getting started"]]; gone {
		t.Error("deleted section must be gone from the listing")
	}
	for _, child := range []string{"Installation", "Configuration"} {
		if _, gone := states[ids[child]]; gone {
			t.Errorf("child %s must cascade away with its parent", child)
		}
	}
	if _, kept := states[ids["Authentication"]]; !kept {
		t.Error("unrelated sibling Authentication must remain")
	}
}

func TestSectionDeleteWithoutForceInNonTTYFails(t *testing.T) {
	dbPath, ids := seedSectionDatabase(t)

	_, _, err := runSectionCommand(t, dbPath, "delete", formatSectionID(ids["Getting started"]))
	if err == nil {
		t.Fatal("delete without --force must fail in a non-interactive context")
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error must tell the caller to pass --force, got: %v", err)
	}

	states := sectionStates(t, dbPath)
	if _, kept := states[ids["Getting started"]]; !kept {
		t.Error("refused delete must leave the section untouched")
	}
	if _, kept := states[ids["Installation"]]; !kept {
		t.Error("refused delete must leave child sections untouched")
	}
}

func TestSectionHelpDiscoversSubcommands(t *testing.T) {
	cases := []struct {
		args     []string
		contains []string
	}{
		{
			args:     []string{"section", "--help"},
			contains: []string{"list", "enable", "disable", "move", "delete"},
		},
		{
			args:     []string{"section", "list", "--help"},
			contains: []string{"--json", "--db", "library-id"},
		},
		{
			args:     []string{"section", "move", "--help"},
			contains: []string{"--up", "--down", "--parent", "--db"},
		},
		{
			args:     []string{"section", "delete", "--help"},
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
