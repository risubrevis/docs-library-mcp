package cli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestVerifyValidFileSucceeds(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", corpusPath("nested_headings.md"))
	if err != nil {
		t.Fatalf("verify valid file failed: %v\nstdout: %s", err, stdout)
	}

	for _, want := range []string{
		"name: Vue.js Guide",
		"id: vue-js-guide-3-5",
		"sections: 6",
		"max nesting depth: 6",
		"heading tree:",
		"          Notes",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("verify report missing %q\nstdout:\n%s", want, stdout)
		}
	}
}

func TestVerifyFileWithErrorsFails(t *testing.T) {
	stdout, stderr, err := runCLI(t, "verify", corpusPath("missing_name.md"))
	if err == nil {
		t.Fatal("verify file with validation errors must fail, got success")
	}
	if !strings.Contains(stdout, `missing required "name" field in front matter`) {
		t.Errorf("error list not reported on stdout\nstdout:\n%s", stdout)
	}
	if stderr == "" {
		t.Error("expected a failure message on stderr")
	}
}

func TestVerifyMissingFileFails(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.md")

	_, stderr, err := runCLI(t, "verify", missing)
	if err == nil {
		t.Fatal("verify of a missing file must fail, got success")
	}
	if !strings.Contains(stderr, "no such file") {
		t.Errorf("stderr lacks the read error\nstderr:\n%s", stderr)
	}
}

func TestVerifyWarningsPassWithoutStrict(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", corpusPath("empty_section.md"))
	if err != nil {
		t.Fatalf("warnings alone must pass without --strict: %v\nstdout: %s", err, stdout)
	}
	for _, want := range []string{
		`- empty section "Shell"`,
		`- empty section "Shell > Aliases"`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("warning %q not reported\nstdout:\n%s", want, stdout)
		}
	}
}

func TestVerifyStrictEscalatesWarnings(t *testing.T) {
	if _, _, err := runCLI(t, "verify", "--strict", corpusPath("empty_section.md")); err == nil {
		t.Fatal("--strict on a warnings-only file must fail, got success")
	}
}

func TestVerifyJSONOutputIsValidAndComplete(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", "--json", corpusPath("empty_section.md"))
	if err != nil {
		t.Fatalf("verify --json failed: %v\nstdout: %s", err, stdout)
	}

	report := decodeVerifyReport(t, stdout)
	if !report.OK {
		t.Errorf("report.ok = false, want true")
	}
	if report.Library.Name != "Empty Spots" || report.Library.ID != "empty-spots" || !report.Library.Active {
		t.Errorf("report.library mismatch: %+v", report.Library)
	}
	if len(report.Warnings) != 2 {
		t.Errorf("report.warnings = %v, want both empty sections", report.Warnings)
	}
	if report.Stats.SectionCount != 4 || report.Stats.MaxNestingDepth != 2 {
		t.Errorf("report.stats mismatch: %+v", report.Stats)
	}
	if report.Stats.HeadingTree == "" {
		t.Error("report stats missing the heading tree")
	}
}

func TestVerifyJSONReportsFailureForMalformedFrontmatter(t *testing.T) {
	broken := writeDocFile(t, "broken.md", "---\nname: Broken\n")

	stdout, _, err := runCLI(t, "verify", "--json", broken)
	if err == nil {
		t.Fatal("unclosed frontmatter must fail, got success")
	}

	report := decodeVerifyReport(t, stdout)
	if report.OK {
		t.Error("failure report must carry ok=false")
	}
	if len(report.Errors) == 0 {
		t.Error("failure report must carry the parse error")
	}
}

// TestVerifyNeverModifiesStoredData holds the spec scenario: verify must not
// produce any change in storage, even though it never receives a database
// handle at all today.
func TestVerifyNeverModifiesStoredData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath("sibling_headings.md"))
	db := openCheckDB(t, dbPath)

	libraryID := "http-reference-1-0"
	sectionsBefore := snapshotSections(t, db, libraryID)
	libraryBefore := snapshotLibrary(t, db, libraryID)

	for _, docPath := range []string{
		corpusPath("empty_section.md"),
		corpusPath("unclosed_fence.md"),
	} {
		// The outcome itself is irrelevant here: verify may legitimately fail
		// on error documents. Only storage state matters for this scenario.
		runCLI(t, "verify", docPath)
	}

	if after := snapshotSections(t, db, libraryID); len(after) != len(sectionsBefore) {
		t.Errorf("verify changed stored sections: %d before, %d after", len(sectionsBefore), len(after))
	}
	if after := snapshotLibrary(t, db, libraryID); !reflect.DeepEqual(after, libraryBefore) {
		t.Errorf("verify changed the stored library\nbefore: %+v\nafter:  %+v", libraryBefore, after)
	}
}
