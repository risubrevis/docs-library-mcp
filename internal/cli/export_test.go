package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExportWritesDocumentToStdout(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("nested_headings.md"))

	document := exportLibrary(t, dbPath, "vue-js-guide-3-5")

	for _, want := range []string{
		"---\nid: vue-js-guide-3-5\n",
		"name: Vue.js Guide\n",
		"version: \"3.5\"\n",
		"description: Deep dive into Vue reactivity\n",
		"tags: [vue, guide]\n",
		"active: true\n",
		"\n# Reactivity\n\nVue's reactivity system tracks",
		"\n## Watchers\n\nWatchers run side effects",
		"\n### watchEffect\n\n",
		"\n#### Cleanup\n\n",
		"\n##### Immediate\n\n",
		"\n###### Notes\n\n",
	} {
		if !strings.Contains(document, want) {
			t.Errorf("exported document missing %q\ndocument:\n%s", want, document)
		}
	}

	assertHeadingOrder(t, document, "# Reactivity", "## Watchers", "### watchEffect", "#### Cleanup", "##### Immediate", "###### Notes")
}

func TestExportOutputOptionWritesFile(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("nested_headings.md"))
	target := filepath.Join(t.TempDir(), "exported.md")

	document := exportLibrary(t, dbPath, "vue-js-guide-3-5")

	_, _, err := runCLI(t, "export", "vue-js-guide-3-5", "--db", dbPath, "-o", target)
	if err != nil {
		t.Fatalf("export to file failed: %v", err)
	}
	if stdout, _, _ := runCLI(t, "export", "vue-js-guide-3-5", "--db", dbPath, "-o", target); stdout != "" {
		t.Errorf("-o mode must keep stdout empty, got %q", stdout)
	}

	written, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	if string(written) != document {
		t.Errorf("-o file must hold the exported document\nfile:\n%q\ndocument:\n%q", written, document)
	}
}

func TestExportUnknownLibraryFails(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("nested_headings.md"))

	_, stderr, err := runCLI(t, "export", "no-such-library", "--db", dbPath)
	if err == nil {
		t.Fatal("export of an unknown id must fail, got success")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error should name the missing library, got: %v", err)
	}
	if stderr == "" {
		t.Error("expected the failure message on stderr")
	}
}

// TestRoundTripPreservesSectionTree holds the round-trip fidelity scenario:
// import, export, re-import reproduces the section tree byte-for-byte.
func TestRoundTripPreservesSectionTree(t *testing.T) {
	outcome := roundTripThroughExport(t, "nested_headings.md")

	assertSnapshotsEqual(t, "re-imported section tree diverged",
		outcome.reimportedSections, outcome.beforeSections)
	if !reflect.DeepEqual(outcome.beforeLibrary, outcome.reimportedLibrary) {
		t.Errorf("re-imported library metadata diverged\nbefore: %+v\nafter:  %+v",
			outcome.beforeLibrary, outcome.reimportedLibrary)
	}
}

// assertHeadingOrder checks the headings appear in document order within the
// exported body.
func assertHeadingOrder(t *testing.T, document string, headings ...string) {
	t.Helper()

	offset := -1
	for _, heading := range headings {
		at := strings.Index(document, "\n"+heading+"\n")
		if at < 0 {
			t.Fatalf("document missing heading %q\ndocument:\n%s", heading, document)
		}
		if at <= offset {
			t.Errorf("heading %q is out of order\n%s", heading, document)
		}
		offset = at
	}
}

// roundTripOutcome carries both sides of an import/export/re-import cycle for
// comparison by the regression suite.
type roundTripOutcome struct {
	document           string
	beforeSections     []sectionSnapshot
	reimportedSections []sectionSnapshot
	beforeLibrary      librarySnapshot
	reimportedLibrary  librarySnapshot
}

// roundTripThroughExport imports a corpus file, exports it, and re-imports the
// exported document into a fresh database, returning every observable so tests
// can compare the two worlds.
func roundTripThroughExport(t *testing.T, corpusName string) roundTripOutcome {
	t.Helper()

	parsed := parseCorpus(t, corpusName)
	libraryID := parsed.Library.ID

	firstDB := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, firstDB, corpusPath(corpusName))
	first := openCheckDB(t, firstDB)

	var outcome roundTripOutcome
	outcome.beforeSections = snapshotSections(t, first, libraryID)
	outcome.beforeLibrary = snapshotLibrary(t, first, libraryID)

	outcome.document = exportLibrary(t, firstDB, libraryID)

	secondDB := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, secondDB, writeDocFile(t, "exported.md", outcome.document))
	second := openCheckDB(t, secondDB)

	outcome.reimportedSections = snapshotSections(t, second, libraryID)
	outcome.reimportedLibrary = snapshotLibrary(t, second, libraryID)
	return outcome
}

// TestExportOfEmptyLibraryRendersFrontmatterOnly documents the degenerate
// library: a frontmatter-only document imports with zero sections, and its
// export is an importable frontmatter-only document again.
func TestExportOfEmptyLibraryRendersFrontmatterOnly(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, writeDocFile(t, "bare.md", "---\nid: bare\nname: Bare\n---\n"))

	document := exportLibrary(t, dbPath, "bare")

	if !strings.Contains(document, "id: bare") || !strings.Contains(document, "name: Bare") {
		t.Errorf("frontmatter missing from empty-library export\n%s", document)
	}
	if strings.Contains(document, "# ") {
		t.Errorf("a sectionless library must export no headings\n%s", document)
	}
}
