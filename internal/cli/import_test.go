package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

func TestImportStoresLibraryAndSectionTree(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("nested_headings.md"))
	db := openCheckDB(t, dbPath)

	library, err := db.GetLibrary(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("load imported library: %v", err)
	}
	if library.Name != "Vue.js Guide" || library.Version != "3.5" {
		t.Errorf("library metadata mismatch: %+v", library)
	}
	if library.Description != "Deep dive into Vue reactivity" {
		t.Errorf("description mismatch: %q", library.Description)
	}
	if !library.IsActive || len(library.Tags) != 2 {
		t.Errorf("library active/tags mismatch: active=%v tags=%v", library.IsActive, library.Tags)
	}

	sections, err := db.ListSectionTree(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("list section tree: %v", err)
	}
	if len(sections) != 6 {
		t.Fatalf("stored %d sections, want 6", len(sections))
	}
	for _, section := range sections {
		if !section.IsActive {
			t.Errorf("section %q must be active after import", section.Title)
		}
	}
	watchEffect := findSection(sections, "watchEffect")
	if watchEffect == nil {
		t.Fatal("section watchEffect missing from the stored tree")
	}
	if watchEffect.Breadcrumb != "Reactivity > Watchers > watchEffect" || watchEffect.HeadingLevel != 3 {
		t.Errorf("watchEffect breadcrumb/level mismatch: %q at level %d",
			watchEffect.Breadcrumb, watchEffect.HeadingLevel)
	}
	if watchEffect.ParentID == nil || parentTitle(sections, *watchEffect.ParentID) != "Watchers" {
		t.Errorf("watchEffect must nest under Watchers, got parent %+v", watchEffect.ParentID)
	}
}

// TestImportValidationErrorsNeverTouchStorage holds two guarantees at once:
// the database file is not even created when validation refuses the import,
// and a --replace reimport of a broken file cannot destroy existing data.
func TestImportValidationErrorsNeverTouchStorage(t *testing.T) {
	t.Run("fresh database not created", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "docs.db")

		if _, _, err := runCLI(t, "import", corpusPath("unclosed_fence.md"), "--db", dbPath); err == nil {
			t.Fatal("import with validation errors must fail, got success")
		}
		if _, statErr := os.Stat(dbPath); !os.IsNotExist(statErr) {
			t.Errorf("refused import created the database file: %v", statErr)
		}
	})

	t.Run("existing data survives refused replace", func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "docs.db")
		importFile(t, dbPath, corpusPath("sibling_headings.md"))
		db := openCheckDB(t, dbPath)

		beforeSections := snapshotSections(t, db, "http-reference-1-0")
		beforeLibrary := snapshotLibrary(t, db, "http-reference-1-0")

		if _, _, err := runCLI(t, "import", corpusPath("unclosed_fence.md"), "--db", dbPath, "--replace"); err == nil {
			t.Fatal("refused import must fail even in replace mode")
		}
		assertSnapshotsEqual(t, "refused import rewrote existing sections",
			snapshotSections(t, db, "http-reference-1-0"), beforeSections)
		if after := snapshotLibrary(t, db, "http-reference-1-0"); !reflect.DeepEqual(after, beforeLibrary) {
			t.Errorf("refused import changed the library\nbefore: %+v\nafter: %+v", beforeLibrary, after)
		}
	})
}

func TestImportWarningsDoNotBlock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	stdout := importFile(t, dbPath, corpusPath("empty_section.md"))
	if !strings.Contains(stdout, `empty section "Shell > Aliases"`) {
		t.Errorf("import output must report the warning\nstdout:\n%s", stdout)
	}

	db := openCheckDB(t, dbPath)
	sections, err := db.ListSectionTree(t.Context(), "empty-spots")
	if err != nil {
		t.Fatalf("list section tree: %v", err)
	}
	if len(sections) != 4 {
		t.Fatalf("stored %d sections, want 4", len(sections))
	}
	aliases := findSection(sections, "Aliases")
	if aliases == nil || aliases.Content != "" {
		t.Errorf("empty section must be stored with empty content, got %+v", aliases)
	}
}

func TestImportDefaultModeFailsOnExistingLibrary(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("sibling_headings.md"))
	db := openCheckDB(t, dbPath)

	// A different document forced onto the same identifier must not land.
	stdout, _, err := runCLI(t, "import", corpusPath("leading_prose.md"),
		"--db", dbPath, "--id", "http-reference-1-0")
	if err == nil {
		t.Fatalf("default import of an existing id must fail, got success\nstdout: %s", stdout)
	}
	if !strings.Contains(err.Error(), "already exists; pass --replace to overwrite it or --upsert to update it") {
		t.Errorf("conflict error should keep the documented --replace/--upsert wording, got: %v", err)
	}

	if library := snapshotLibrary(t, db, "http-reference-1-0"); library.Name != "HTTP Reference" {
		t.Errorf("existing library was modified: %+v", library)
	}
	assertStoredTreeMatchesGolden(t, db, "http-reference-1-0", "sibling_headings.md")
	if _, err := db.GetLibrary(t.Context(), "intro-first"); !storage.IsNotFound(err) {
		t.Errorf("foreign document leaked into the database: %v", err)
	}
}

func TestImportReplaceOverwritesExistingLibrary(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, writeDocFile(t, "old.md", libraryDoc("swappable", "Original Name", "1.0", "One")))
	db := openCheckDB(t, dbPath)

	stdout := importFile(t, dbPath, writeDocFile(t, "new.md", libraryDoc("swappable", "Replacement", "2.0", "Both")), "--replace")
	if !strings.Contains(stdout, "replaced") {
		t.Errorf("replace output should announce the replacement\nstdout:\n%s", stdout)
	}

	if library := snapshotLibrary(t, db, "swappable"); library.Name != "Replacement" || library.Version != "2.0" {
		t.Errorf("replaced library metadata mismatch: %+v", library)
	}
	sections := snapshotSections(t, db, "swappable")
	if len(sections) != 4 || sections[0].Content != "Updated body one." {
		t.Errorf("old sections were not replaced by the file's sections: %+v", sections)
	}
	for _, section := range sections {
		if strings.Contains(section.Content, "Old") {
			t.Errorf("stale section survived replace: %+v", section)
		}
	}
}

func TestImportUpsertUpdatesExistingLibrary(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, writeDocFile(t, "old.md", libraryDoc("swappable", "Original Name", "1.0", "One")))
	db := openCheckDB(t, dbPath)

	importFile(t, dbPath, writeDocFile(t, "new.md", libraryDoc("swappable", "Updated Name", "1.1", "Both")), "--upsert")

	if library := snapshotLibrary(t, db, "swappable"); library.Name != "Updated Name" || library.Version != "1.1" {
		t.Errorf("upserted library metadata mismatch: %+v", library)
	}
	sections := snapshotSections(t, db, "swappable")
	if len(sections) != 4 || sections[0].Content != "Updated body one." {
		t.Errorf("upsert did not adopt the file's section tree: %+v", sections)
	}
}

// TestImportUpsertCreatesMissingLibrary holds the "or creates" half of the
// spec scenario: upsert mode must behave like a plain import when the id is
// absent.
func TestImportUpsertCreatesMissingLibrary(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")

	stdout := importFile(t, dbPath, corpusPath("nested_headings.md"), "--upsert")
	if !strings.Contains(stdout, "imported library") {
		t.Errorf("unexpected import output\nstdout:\n%s", stdout)
	}

	db := openCheckDB(t, dbPath)
	assertStoredTreeMatchesGolden(t, db, "vue-js-guide-3-5", "nested_headings.md")
}

func TestImportInactiveFlagOverridesFrontmatter(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	doc := writeDocFile(t, "active.md", "---\nid: flip-me\nname: Flip Me\nactive: true\n---\n\n# Section\n\nContent.\n")

	importFile(t, dbPath, doc, "--inactive")

	opened := openCheckDB(t, dbPath)
	if library := snapshotLibrary(t, opened, "flip-me"); library.IsActive {
		t.Error("--inactive must deactivate the library despite the frontmatter")
	}
}

func TestImportFrontmatterActiveFalseKeepsLibraryInactive(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	doc := writeDocFile(t, "inactive.md", "---\nid: quiet-doc\nname: Quiet Doc\nactive: false\n---\n\n# Section\n\nContent.\n")

	importFile(t, dbPath, doc)

	opened := openCheckDB(t, dbPath)
	if library := snapshotLibrary(t, opened, "quiet-doc"); library.IsActive {
		t.Error("frontmatter active: false must keep the library inactive without activation flags")
	}
}

// TestImportFlagsOverrideFrontmatter holds flag precedence over frontmatter;
// the identifier stays the parsed one unless --id overrides it.
func TestImportFlagsOverrideFrontmatter(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("nested_headings.md"),
		"--name", "React Handbook", "--version", "18.3", "--description", "Custom description")

	db := openCheckDB(t, dbPath)
	library, err := db.GetLibrary(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("load library: %v", err)
	}
	if library.Name != "React Handbook" || library.Version != "18.3" {
		t.Errorf("name/version flags did not override frontmatter: %+v", library)
	}
	if library.Description != "Custom description" {
		t.Errorf("description flag did not override frontmatter: %q", library.Description)
	}
	if library.Tags[0] != "vue" || !library.IsActive {
		t.Errorf("untouched frontmatter fields must be preserved: %+v", library)
	}
}

func TestImportJSONOutputIsValidAndComplete(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	stdout := importFile(t, dbPath, corpusPath("empty_section.md"), "--json")

	report := decodeImportReport(t, stdout)
	if !report.OK {
		t.Error("report.ok = false, want true")
	}
	if report.LibraryID != "empty-spots" || report.SectionCount != 4 || report.Replaced {
		t.Errorf("report mismatch: %+v", report)
	}
	if len(report.Warnings) != 2 {
		t.Errorf("report.warnings = %v, want both empty sections", report.Warnings)
	}
}

func TestImportJSONReportsValidationFailure(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")

	stdout, _, err := runCLI(t, "import", corpusPath("missing_name.md"), "--db", dbPath, "--json")
	if err == nil {
		t.Fatal("import of a failing document must fail, got success")
	}

	failure := decodeImportFailure(t, stdout)
	if failure.OK {
		t.Error("failure report must carry ok=false")
	}
	if len(failure.Errors) == 0 {
		t.Error("failure report must carry the validation errors")
	}
}

// TestImportFailureRollsBackInOneTransaction proves a failed section write
// cannot leave a half-imported library behind. A WHEN-trigger aborts the first
// section insert after the library row already landed, exactly the point where
// non-atomic writes would leak a library without sections.
func TestImportFailureRollsBackInOneTransaction(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	db, err := openDatabase(dbPath)
	if err != nil {
		t.Fatalf("open database %s: %v", dbPath, err)
	}
	defer db.Close()

	if _, err := db.Exec(`CREATE TRIGGER fail_imported_sections
		BEFORE INSERT ON sections
		WHEN NEW.library_id = 'atomic-test'
		BEGIN
			SELECT RAISE(ABORT, 'injected failure');
		END`); err != nil {
		t.Fatalf("create abort trigger: %v", err)
	}

	_, _, importErr := runCLI(t, "import", writeDocFile(t, "doc.md", libraryDoc("atomic-test", "Atomic", "1.0", "Both")), "--db", dbPath)
	if importErr == nil {
		t.Fatal("import blocked by the injected failure must fail, got success")
	}

	if _, err := db.GetLibrary(t.Context(), "atomic-test"); !storage.IsNotFound(err) {
		t.Errorf("library row must roll back with its failed sections, got: %v", err)
	}
}

func TestImportRejectsMutuallyExclusiveFlags(t *testing.T) {
	_, _, err := runCLI(t, "import", corpusPath("nested_headings.md"),
		"--db", filepath.Join(t.TempDir(), "docs.db"), "--replace", "--upsert")
	if err == nil {
		t.Fatal("--replace with --upsert must fail, got success")
	}
	if !strings.Contains(err.Error(), "mutually exclusive") {
		t.Errorf("conflict-flag error should be explicit, got: %v", err)
	}
}

// libraryDoc renders a two-depth library document for the conflict-mode tests;
// suffix picks between two bodies so replace/upsert must show the new one.
func libraryDoc(id, name, version, bodySet string) string {
	old := bodySet == "One"
	doc := "---\nid: " + id + "\nname: " + name + "\nversion: \"" + version + "\"\n---\n\n"
	if old {
		doc += "# Old Section\n\nOld content.\n"
		return doc
	}
	doc += "# Renewed\n\nUpdated body one.\n\n## Second\n\nUpdated body two.\n\n### Third\n\nUpdated body three.\n\n#### Fourth\n\nUpdated body four.\n"
	return doc
}

func findSection(sections []storage.Section, title string) *storage.Section {
	for i := range sections {
		if sections[i].Title == title {
			return &sections[i]
		}
	}
	return nil
}

func parentTitle(sections []storage.Section, parentID int64) string {
	for i := range sections {
		if sections[i].ID == parentID {
			return sections[i].Title
		}
	}
	return ""
}
