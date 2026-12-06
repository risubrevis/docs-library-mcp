package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

const corpusDir = "../parser/testdata"

// runCLI executes the full command tree with the given arguments and returns
// the captured stdout, stderr, and execution error. Each call builds a fresh
// command tree, so flag state never leaks between runs.
func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	root := newRootCommand("test", "test")
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(args)
	err := root.Execute()
	return stdout.String(), stderr.String(), err
}

func corpusPath(name string) string {
	return filepath.Join(corpusDir, name)
}

func readCorpus(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(corpusPath(name))
	if err != nil {
		t.Fatalf("read corpus fixture %s: %v", name, err)
	}
	return string(content)
}

// parseCorpus parses a reviewed corpus fixture; a parse failure here means the
// corpus itself changed, not the CLI.
func parseCorpus(t *testing.T, name string) *parser.ParseResult {
	t.Helper()

	result, err := parser.Parse(name, readCorpus(t, name), false)
	if err != nil {
		t.Fatalf("parse corpus fixture %s: %v", name, err)
	}
	return result
}

func writeDocFile(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write document %s: %v", name, err)
	}
	return path
}

// openCheckDB opens a database the CLI created or was pointed at, without
// running migrations, so assertions observe exactly what the CLI produced.
func openCheckDB(t *testing.T, path string) *storage.DB {
	t.Helper()

	db, err := storage.Open(path)
	if err != nil {
		t.Fatalf("open database %s: %v", path, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// importFile runs a successful import against dbPath; extraArgs carries the
// flags under test, such as --replace or --json.
func importFile(t *testing.T, dbPath, docPath string, extraArgs ...string) string {
	t.Helper()

	args := append([]string{"import", docPath, "--db", dbPath}, extraArgs...)
	stdout, _, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("import %s: %v\nstdout: %s", docPath, err, stdout)
	}
	return stdout
}

// exportLibrary runs a successful export and returns the rendered document.
func exportLibrary(t *testing.T, dbPath, libraryID string) string {
	t.Helper()

	stdout, _, err := runCLI(t, "export", libraryID, "--db", dbPath)
	if err != nil {
		t.Fatalf("export library %q: %v\nstdout: %s", libraryID, err, stdout)
	}
	return stdout
}

// sectionSnapshot captures the storage-visible identity of a section: every
// field an import must preserve and a round trip may not lose.
type sectionSnapshot struct {
	Title         string
	Breadcrumb    string
	HeadingLevel  int
	Content       string
	TokenEstimate int
	SortOrder     int
}

func snapshotSections(t *testing.T, db *storage.DB, libraryID string) []sectionSnapshot {
	t.Helper()

	sections, err := db.ListSectionTree(context.Background(), libraryID)
	if err != nil {
		t.Fatalf("list section tree of library %q: %v", libraryID, err)
	}
	snapshots := make([]sectionSnapshot, 0, len(sections))
	for _, section := range sections {
		snapshots = append(snapshots, sectionSnapshot{
			Title:         section.Title,
			Breadcrumb:    section.Breadcrumb,
			HeadingLevel:  section.HeadingLevel,
			Content:       section.Content,
			TokenEstimate: section.TokenEstimate,
			SortOrder:     section.SortOrder,
		})
	}
	return snapshots
}

// librarySnapshot holds the metadata fields that must survive storage and
// round trips; timestamps are deliberately excluded.
type librarySnapshot struct {
	Name        string
	Version     string
	Description string
	Tags        []string
	IsActive    bool
}

func snapshotLibrary(t *testing.T, db *storage.DB, libraryID string) librarySnapshot {
	t.Helper()

	library, err := db.GetLibrary(context.Background(), libraryID)
	if err != nil {
		t.Fatalf("load library %q: %v", libraryID, err)
	}
	return librarySnapshot{
		Name:        library.Name,
		Version:     library.Version,
		Description: library.Description,
		Tags:        library.Tags,
		IsActive:    library.IsActive,
	}
}

func assertSnapshotsEqual(t *testing.T, context string, got, want []sectionSnapshot) {
	t.Helper()

	if !reflect.DeepEqual(want, got) {
		t.Fatalf("%s: section trees differ\nfirst:\n%+v\nsecond:\n%+v", context, want, got)
	}
}

func decodeJSON(t *testing.T, output string, into any) {
	t.Helper()

	if err := json.Unmarshal([]byte(output), into); err != nil {
		t.Fatalf("decode JSON output: %v\nraw output:\n%s", err, output)
	}
}

func decodeVerifyReport(t *testing.T, output string) verifyReport {
	t.Helper()

	var report verifyReport
	decodeJSON(t, output, &report)
	return report
}

func decodeImportReport(t *testing.T, output string) importReport {
	t.Helper()

	var report importReport
	decodeJSON(t, output, &report)
	return report
}

func decodeImportFailure(t *testing.T, output string) importFailureReport {
	t.Helper()

	var report importFailureReport
	decodeJSON(t, output, &report)
	return report
}

// goldenCorpus mirrors the committed golden JSON shape of the parser corpus,
// so CLI tests can hold stored sections against the reviewed expectations.
type goldenCorpus struct {
	Library struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Version     string   `json:"version"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		Active      bool     `json:"active"`
	} `json:"library"`
	Sections []struct {
		Title         string `json:"title"`
		Breadcrumb    string `json:"breadcrumb"`
		HeadingLevel  int    `json:"heading_level"`
		Content       string `json:"content"`
		TokenEstimate int    `json:"token_estimate"`
		SortOrder     int    `json:"sort_order"`
	} `json:"sections"`
}

func corpusGolden(t *testing.T, name string) goldenCorpus {
	t.Helper()

	goldenPath := corpusPath(name[:len(name)-len(".md")] + ".golden.json")
	content, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden file %s: %v", goldenPath, err)
	}
	var corpus goldenCorpus
	if err := json.Unmarshal(content, &corpus); err != nil {
		t.Fatalf("decode golden file %s: %v", goldenPath, err)
	}
	return corpus
}

// assertStoredTreeMatchesGolden holds the imported section tree against the
// reviewed golden expectations for the corpus file it came from.
func assertStoredTreeMatchesGolden(t *testing.T, db *storage.DB, libraryID, corpusName string) {
	t.Helper()

	golden := corpusGolden(t, corpusName)
	stored := snapshotSections(t, db, libraryID)
	if len(stored) != len(golden.Sections) {
		t.Fatalf("library %q has %d sections, golden corpus %s has %d",
			libraryID, len(stored), corpusName, len(golden.Sections))
	}
	for i, want := range golden.Sections {
		got := stored[i]
		if got.Title != want.Title || got.Breadcrumb != want.Breadcrumb ||
			got.HeadingLevel != want.HeadingLevel || got.Content != want.Content ||
			got.TokenEstimate != want.TokenEstimate || got.SortOrder != want.SortOrder {
			t.Fatalf("stored section %d of %q does not match golden corpus %s\nwant: %+v\ngot:  %+v",
				i, libraryID, corpusName, want, got)
		}
	}
}
