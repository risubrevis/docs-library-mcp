package cli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// Regression matrix — one named test per markdown-ingestion spec scenario
// (openspec/changes/init-docs-library-mcp/specs/markdown-ingestion/spec.md).
//
//  1. Missing required name fails validation ................. TestRegression_MissingNameFailsValidation
//  2. Active defaults to true ................................ TestRegression_ActiveDefaultsToTrue
//  3. Identifier generated when absent ....................... TestRegression_IdentifierGeneratedWhenAbsent
//  4. Nested headings produce nested tree with breadcrumbs ... TestRegression_NestedHeadingsProduceNestedTree
//  5. Consecutive same-level headings become siblings ........ TestRegression_ConsecutiveSameLevelHeadingsBecomeSiblings
//  6. Hash inside code fence does not create a heading ....... TestRegression_HashInsideCodeFenceDoesNotCreateHeading
//  7. Long content with code block keeps block whole ......... TestRegression_LongContentKeepsCodeBlockWhole
//  8. Leading prose becomes introduction section ............. TestRegression_LeadingProseBecomesOverviewSection
//  9. No leading prose creates no introduction ............... TestRegression_NoLeadingProseCreatesNoOverview
// 10. Unclosed code fence is a validation error .............. TestRegression_UnclosedCodeFenceIsValidationError
// 11. Empty section is a warning ............................. TestRegression_EmptySectionIsWarning
// 12. Verify never modifies stored data ...................... TestRegression_VerifyNeverModifiesStoredData
// 13. Statistics describe the would-be import ................ TestRegression_StatisticsDescribeWouldBeImport
// 14. Strict mode fails on warnings only ..................... TestRegression_StrictModeFailsOnWarningsOnly
// 15. Non-strict mode passes on warnings only ................ TestRegression_NonStrictModePassesOnWarningsOnly
// 16. Verify JSON output ..................................... TestRegression_VerifyJSONOutput
// 17. Import JSON output ..................................... TestRegression_ImportJSONOutput
// 18. Import blocked by validation errors .................... TestRegression_ImportBlockedByValidationErrors
// 19. Warnings do not block normal import .................... TestRegression_WarningsDoNotBlockNormalImport
// 20. Default mode fails on existing library ................. TestRegression_DefaultModeFailsOnExistingLibrary
// 21. Replace mode overwrites existing library ............... TestRegression_ReplaceModeOverwritesExistingLibrary
// 22. Upsert mode updates or creates ......................... TestRegression_UpsertModeUpdatesOrCreates
// 23. Inactive flag overrides frontmatter .................... TestRegression_InactiveFlagOverridesFrontmatter
// 24. Frontmatter governs when no flags given ................ TestRegression_FrontmatterGovernsWhenNoFlagsGiven
// 25. Exported body mirrors section tree ..................... TestRegression_ExportedBodyMirrorsSectionTree
// 26. Exported frontmatter enables re-import ................. TestRegression_ExportedFrontmatterEnablesReImport
// 27. Import, export, import yields the same tree ............ TestRegression_ImportExportImportYieldsSameTree
// 28. Code-fence headings survive round trip ................. TestRegression_CodeFenceHeadingsSurviveRoundTrip

// Scenario 1: a document without a name is refused by verify and import.
func TestRegression_MissingNameFailsValidation(t *testing.T) {
	stdout, _, verifyErr := runCLI(t, "verify", corpusPath("missing_name.md"))
	if verifyErr == nil {
		t.Error("verify must refuse a document without a name")
	}
	if !strings.Contains(stdout, `missing required "name" field in front matter`) {
		t.Errorf("verify output lacks the missing-name error\n%s", stdout)
	}

	dbPath := filepath.Join(t.TempDir(), "docs.db")
	_, _, importErr := runCLI(t, "import", corpusPath("missing_name.md"), "--db", dbPath)
	if importErr == nil {
		t.Error("import must refuse a document without a name")
	}
}

// Scenario 2: an omitted active field activates the library and its sections.
func TestRegression_ActiveDefaultsToTrue(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	db := openCheckDB(t, dbPath)

	assertStoredLibraryActive(t, db, "vue-js-guide-3-5", true)
	assertStoredSectionsActive(t, db, "vue-js-guide-3-5")
}

// Scenario 3: an omitted id generates the slug from name and version.
func TestRegression_IdentifierGeneratedWhenAbsent(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	db := openCheckDB(t, dbPath)

	library, err := db.GetLibrary(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("generated identifier not stored: %v", err)
	}
	if library.Name != "Vue.js Guide" || library.Version != "3.5" {
		t.Errorf("identifier must derive from name and version, got %+v", library)
	}
}

// Scenario 4: level 1 → 2 → 3 creates a nested tree with full breadcrumbs.
func TestRegression_NestedHeadingsProduceNestedTree(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	db := openCheckDB(t, dbPath)

	assertStoredTreeMatchesGolden(t, db, "vue-js-guide-3-5", "nested_headings.md")
}

// Scenario 5: two level-2 headings under one level-1 heading are siblings.
func TestRegression_ConsecutiveSameLevelHeadingsBecomeSiblings(t *testing.T) {
	dbPath := importCorpus(t, "sibling_headings.md")
	db := openCheckDB(t, dbPath)

	sections, err := db.ListSections(t.Context(), "http-reference-1-0")
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	methods := findSection(sections, "Methods")
	get := findSection(sections, "GET")
	post := findSection(sections, "POST")
	if methods == nil || get == nil || post == nil {
		t.Fatalf("fixture sections missing: %v", sectionTitles(sections))
	}
	if get.ParentID == nil || *get.ParentID != methods.ID {
		t.Errorf("GET must be a child of Methods, got parent %v", get.ParentID)
	}
	if post.ParentID == nil || *post.ParentID != methods.ID {
		t.Errorf("POST must be a child of Methods, got parent %v", post.ParentID)
	}
}

// Scenario 6: hash lines inside fences stay content and create no sections.
func TestRegression_HashInsideCodeFenceDoesNotCreateHeading(t *testing.T) {
	dbPath := importCorpus(t, "code_fence_headings.md")
	db := openCheckDB(t, dbPath)

	assertStoredTreeMatchesGolden(t, db, "parser-notes-0-1", "code_fence_headings.md")

	sections, err := db.ListSections(t.Context(), "parser-notes-0-1")
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	for _, section := range sections {
		if strings.Contains(section.Title, "comment") || strings.Contains(section.Title, "heading") {
			t.Errorf("fence content leaked into a section title: %q", section.Title)
		}
	}
	comments := findSection(sections, "Backtick fences")
	if comments == nil || !strings.Contains(comments.Content, "# this is a comment") {
		t.Errorf("fenced comment must stay inside its section's content, got %+v", comments)
	}
}

// Scenario 7: a code block never splits across sections; byte-equality with
// the golden corpus proves the block landed whole in one section.
func TestRegression_LongContentKeepsCodeBlockWhole(t *testing.T) {
	dbPath := importCorpus(t, "code_heavy.md")
	db := openCheckDB(t, dbPath)

	assertStoredTreeMatchesGolden(t, db, "code-cookbook-1-2", "code_heavy.md")

	sections, err := db.ListSections(t.Context(), "code-cookbook-1-2")
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	heredoc := findSection(sections, "Quoted heredoc")
	if heredoc == nil {
		t.Fatal("Quoted heredoc section missing")
	}
	for _, fenceLine := range []string{"~~~bash", "cat <<'EOF'", "## looks like a heading", "EOF", "~~~"} {
		if !strings.Contains(heredoc.Content, fenceLine) {
			t.Errorf("code block fragment %q escaped the single section\ncontent:\n%s", fenceLine, heredoc.Content)
		}
	}
}

// Scenario 8: prose before the first heading becomes the Overview section.
func TestRegression_LeadingProseBecomesOverviewSection(t *testing.T) {
	dbPath := importCorpus(t, "leading_prose.md")
	db := openCheckDB(t, dbPath)

	sections, err := db.ListSectionTree(t.Context(), "intro-first")
	if err != nil {
		t.Fatalf("list section tree: %v", err)
	}
	if len(sections) == 0 {
		t.Fatal("no sections stored")
	}
	overview := sections[0]
	if overview.Title != "Overview" || overview.HeadingLevel != 1 || overview.SortOrder != 0 {
		t.Errorf("first section must be the Overview introduction, got %+v", overview)
	}
	if !strings.Contains(overview.Content, "This paragraph appears before any heading") {
		t.Errorf("Overview must hold the prose\ncontent:\n%s", overview.Content)
	}
}

// Scenario 9: a body starting with a heading adds no Overview section.
func TestRegression_NoLeadingProseCreatesNoOverview(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	db := openCheckDB(t, dbPath)

	sections, err := db.ListSectionTree(t.Context(), "vue-js-guide-3-5")
	if err != nil {
		t.Fatalf("list section tree: %v", err)
	}
	for _, section := range sections {
		if section.Title == "Overview" {
			t.Fatalf("Overview section must not exist without leading prose: %v", sectionTitles(sections))
		}
	}
}

// Scenario 10: an unclosed fence is an error for verify and import alike.
func TestRegression_UnclosedCodeFenceIsValidationError(t *testing.T) {
	stdout, _, verifyErr := runCLI(t, "verify", corpusPath("unclosed_fence.md"))
	if verifyErr == nil {
		t.Error("verify must fail on an unclosed fence")
	}
	if !strings.Contains(stdout, "unclosed fenced code block") {
		t.Errorf("verify output must name the unclosed fence\n%s", stdout)
	}

	dbPath := filepath.Join(t.TempDir(), "docs.db")
	_, _, importErr := runCLI(t, "import", corpusPath("unclosed_fence.md"), "--db", dbPath)
	if importErr == nil {
		t.Error("import must fail on an unclosed fence")
	}
}

// Scenario 11: a heading with no content warns; verify still exits cleanly.
func TestRegression_EmptySectionIsWarning(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", corpusPath("empty_section.md"))
	if err != nil {
		t.Fatalf("empty sections must warn, not fail: %v", err)
	}
	if !strings.Contains(stdout, `empty section "Shell > Aliases"`) {
		t.Errorf("empty section warning missing\n%s", stdout)
	}
}

// Scenario 12: verify leaves libraries and sections exactly as they were.
func TestRegression_VerifyNeverModifiesStoredData(t *testing.T) {
	dbPath := importCorpus(t, "sibling_headings.md")
	db := openCheckDB(t, dbPath)

	beforeSections := snapshotSections(t, db, "http-reference-1-0")
	beforeLibrary := snapshotLibrary(t, db, "http-reference-1-0")

	runCLI(t, "verify", corpusPath("empty_section.md"))
	runCLI(t, "verify", "--strict", corpusPath("unclosed_fence.md"))

	assertSnapshotsEqual(t, "verify modified stored sections",
		snapshotSections(t, db, "http-reference-1-0"), beforeSections)
	assertLibrariesEqual(t, "verify modified the stored library",
		snapshotLibrary(t, db, "http-reference-1-0"), beforeLibrary)
}

// Scenario 13: verify reports the count, tree, chunk sizes, and depth an
// import would produce. Numbers confirmed against the reviewed corpus.
func TestRegression_StatisticsDescribeWouldBeImport(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", corpusPath("sibling_headings.md"))
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}

	for _, want := range []string{
		"sections: 3",
		"avg chunk size: 44",
		"max chunk size: 55",
		"max nesting depth: 2",
		"heading tree:",
		"Methods",
		"  GET",
		"  POST",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("statistics output missing %q\nstdout:\n%s", want, stdout)
		}
	}
}

// Scenario 14: --strict promotes warnings to errors and fails the run.
func TestRegression_StrictModeFailsOnWarningsOnly(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", "--strict", "--json", corpusPath("empty_section.md"))
	if err == nil {
		t.Fatal("strict verify of a warnings-only document must fail")
	}

	report := decodeVerifyReport(t, stdout)
	if report.OK || len(report.Errors) != 2 || len(report.Warnings) != 0 {
		t.Errorf("strict report must carry the warnings as errors: %+v", report)
	}
}

// Scenario 15: without --strict the same document passes.
func TestRegression_NonStrictModePassesOnWarningsOnly(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", "--json", corpusPath("empty_section.md"))
	if err != nil {
		t.Fatalf("non-strict verify of a warnings-only document must pass: %v", err)
	}

	report := decodeVerifyReport(t, stdout)
	if !report.OK || len(report.Warnings) != 2 || len(report.Errors) != 0 {
		t.Errorf("non-strict report must keep warnings as warnings: %+v", report)
	}
}

// Scenario 16: --json emits warnings and statistics as machine-readable JSON.
func TestRegression_VerifyJSONOutput(t *testing.T) {
	stdout, _, err := runCLI(t, "verify", "--json", corpusPath("empty_section.md"))
	if err != nil {
		t.Fatalf("verify --json failed: %v\nstdout: %s", err, stdout)
	}

	report := decodeVerifyReport(t, stdout)
	if !report.OK || len(report.Warnings) != 2 {
		t.Errorf("report must describe the warnings: %+v", report)
	}
	// Values confirmed by a reviewed run of the binary over this corpus.
	if report.Stats.SectionCount != 4 || report.Stats.AvgChunkSize != 22 ||
		report.Stats.MaxChunkSize != 49 || report.Stats.MaxNestingDepth != 2 {
		t.Errorf("stats must describe the would-be import: %+v", report.Stats)
	}
}

// Scenario 17: --json emits the import result as machine-readable JSON.
func TestRegression_ImportJSONOutput(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "docs.db")
	stdout, _, err := runCLI(t, "import", "--json", corpusPath("code_heavy.md"), "--db", dbPath)
	if err != nil {
		t.Fatalf("import --json failed: %v\nstdout: %s", err, stdout)
	}

	report := decodeImportReport(t, stdout)
	golden := corpusGolden(t, "code_heavy.md")
	if !report.OK || report.LibraryID != golden.Library.ID || report.SectionCount != len(golden.Sections) || report.Replaced {
		t.Errorf("import JSON mismatch: report=%+v golden library=%+v with %d sections",
			report, golden.Library, len(golden.Sections))
	}
}

// Scenario 18: a document with validation errors imports nothing.
func TestRegression_ImportBlockedByValidationErrors(t *testing.T) {
	dbPath := importCorpus(t, "sibling_headings.md")
	db := openCheckDB(t, dbPath)

	before := snapshotSections(t, db, "http-reference-1-0")
	librariesBefore, err := db.ListLibraries(t.Context(), true)
	if err != nil {
		t.Fatalf("list libraries: %v", err)
	}

	if _, _, importErr := runCLI(t, "import", corpusPath("unclosed_fence.md"), "--db", dbPath); importErr == nil {
		t.Fatal("import of a broken document must fail")
	}
	assertSnapshotsEqual(t, "blocked import changed stored sections",
		snapshotSections(t, db, "http-reference-1-0"), before)

	librariesAfter, err := db.ListLibraries(t.Context(), true)
	if err != nil {
		t.Fatalf("list libraries after blocked import: %v", err)
	}
	if len(librariesAfter) != len(librariesBefore) {
		t.Errorf("blocked import must not add libraries: before=%d after=%d", len(librariesBefore), len(librariesAfter))
	}
}

// Scenario 19: a warnings-only document imports fully, reporting the warnings.
func TestRegression_WarningsDoNotBlockNormalImport(t *testing.T) {
	dbPath := importCorpus(t, "empty_section.md")
	db := openCheckDB(t, dbPath)

	if _, err := db.GetLibrary(t.Context(), "empty-spots"); err != nil {
		t.Fatalf("warnings-only import must still create the library: %v", err)
	}
	assertStoredTreeMatchesGolden(t, db, "empty-spots", "empty_section.md")
}

// Scenario 20: importing an existing id without conflict flags fails and
// leaves the existing library untouched.
func TestRegression_DefaultModeFailsOnExistingLibrary(t *testing.T) {
	dbPath := importCorpus(t, "sibling_headings.md")
	db := openCheckDB(t, dbPath)
	before := snapshotSections(t, db, "http-reference-1-0")

	_, _, err := runCLI(t, "import", corpusPath("leading_prose.md"), "--db", dbPath, "--id", "http-reference-1-0")
	if err == nil {
		t.Fatal("default import of an existing id must fail")
	}

	assertSnapshotsEqual(t, "failed import changed stored sections",
		snapshotSections(t, db, "http-reference-1-0"), before)
}

// Scenario 21: --replace removes the previous library and stores the file.
func TestRegression_ReplaceModeOverwritesExistingLibrary(t *testing.T) {
	dbPath := importCorpus(t, "sibling_headings.md")
	db := openCheckDB(t, dbPath)
	before := snapshotSections(t, db, "http-reference-1-0")

	importFile(t, dbPath, corpusPath("nested_headings.md"), "--id", "http-reference-1-0", "--replace")

	after := snapshotSections(t, db, "http-reference-1-0")
	if titlesEqual(before, after) {
		t.Fatalf("replace mode stored identical sections: %+v", after)
	}
	if after[0].Title != "Reactivity" {
		t.Errorf("replace mode must store the new file's sections, got %+v", after)
	}
}

// Scenario 22: --upsert updates an existing library and creates a missing one.
func TestRegression_UpsertModeUpdatesOrCreates(t *testing.T) {
	t.Run("updates existing", func(t *testing.T) {
		dbPath := importCorpus(t, "sibling_headings.md")
		db := openCheckDB(t, dbPath)

		importFile(t, dbPath, corpusPath("nested_headings.md"), "--id", "http-reference-1-0", "--upsert")

		after := snapshotSections(t, db, "http-reference-1-0")
		if after[0].Title != "Reactivity" {
			t.Errorf("upsert must adopt the file's sections, got %+v", after)
		}
	})

	t.Run("creates missing", func(t *testing.T) {
		dbPath := importCorpus(t, "sibling_headings.md")

		importFile(t, dbPath, corpusPath("leading_prose.md"), "--upsert")

		db := openCheckDB(t, dbPath)
		if _, err := db.GetLibrary(t.Context(), "intro-first"); err != nil {
			t.Errorf("upsert must create a missing library: %v", err)
		}
	})
}

// Scenario 23: --inactive deactivates a file whose frontmatter says active.
func TestRegression_InactiveFlagOverridesFrontmatter(t *testing.T) {
	doc := writeDocFile(t, "loud.md", "---\nid: loud\nname: Loud\nactive: true\n---\n\n# Section\n\nContent.\n")
	dbPath := filepath.Join(t.TempDir(), "docs.db")

	importFile(t, dbPath, doc, "--inactive")

	assertStoredLibraryActive(t, openCheckDB(t, dbPath), "loud", false)
}

// Scenario 24: without activation flags the frontmatter decides; an omitted
// active field keeps the library active.
func TestRegression_FrontmatterGovernsWhenNoFlagsGiven(t *testing.T) {
	inactive := writeDocFile(t, "quiet.md", "---\nid: quiet\nname: Quiet\nactive: false\n---\n\n# Section\n\nContent.\n")
	quietDB := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, quietDB, inactive)
	assertStoredLibraryActive(t, openCheckDB(t, quietDB), "quiet", false)

	active := writeDocFile(t, "active.md", "---\nid: active\nname: Active\n---\n\n# Section\n\nContent.\n")
	activeDB := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, activeDB, active)
	assertStoredLibraryActive(t, openCheckDB(t, activeDB), "active", true)
}

// Scenario 25: headings at stored levels, nested and ordered, each with content.
func TestRegression_ExportedBodyMirrorsSectionTree(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	document := exportLibrary(t, dbPath, "vue-js-guide-3-5")

	for _, want := range []string{
		"\n# Reactivity\n\nVue's reactivity system",
		"\n## Watchers\n\nWatchers run side effects",
		"\n### watchEffect\n\n`watchEffect` runs immediately",
		"\n#### Cleanup\n\nCleanup functions detach",
		"\n##### Immediate\n\nThe first run happens",
		"\n###### Notes\n\nLevel six marks",
	} {
		if !strings.Contains(document, want) {
			t.Errorf("exported body missing %q\n%s", want, document)
		}
	}
	assertHeadingOrder(t, document,
		"# Reactivity", "## Watchers", "### watchEffect", "#### Cleanup", "##### Immediate", "###### Notes")
}

// Scenario 26: exported frontmatter carries every field re-import needs and
// the document parses cleanly.
func TestRegression_ExportedFrontmatterEnablesReImport(t *testing.T) {
	dbPath := importCorpus(t, "nested_headings.md")
	document := exportLibrary(t, dbPath, "vue-js-guide-3-5")

	for _, want := range []string{
		"id: vue-js-guide-3-5\n",
		"name: Vue.js Guide\n",
		"version: \"3.5\"\n",
		"description: Deep dive into Vue reactivity\n",
		"tags: [vue, guide]\n",
		"active: true\n",
	} {
		if !strings.Contains(document, want) {
			t.Errorf("exported frontmatter missing %q\n%s", want, document)
		}
	}

	result, err := parser.Parse("exported.md", document, false)
	if err != nil {
		t.Fatalf("exported document does not parse: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Errorf("exported document carries validation errors: %v", result.Errors)
	}
	if result.Library.Name != "Vue.js Guide" || result.Library.Version != "3.5" || !result.Library.IsActive {
		t.Errorf("re-parsed frontmatter must restore the library identity: %+v", result.Library)
	}
}

// Scenario 27: the stored tree after re-import equals the original import.
func TestRegression_ImportExportImportYieldsSameTree(t *testing.T) {
	outcome := roundTripThroughExport(t, "code_heavy.md")

	assertSnapshotsEqual(t, "re-imported section tree diverged",
		outcome.reimportedSections, outcome.beforeSections)
	assertLibrariesEqual(t, "re-imported library metadata diverged",
		outcome.reimportedLibrary, outcome.beforeLibrary)
}

// Scenario 28: fenced code keeps hash lines inside content after a round trip.
func TestRegression_CodeFenceHeadingsSurviveRoundTrip(t *testing.T) {
	outcome := roundTripThroughExport(t, "code_fence_headings.md")

	assertSnapshotsEqual(t, "fence-heavy section tree diverged",
		outcome.reimportedSections, outcome.beforeSections)

	var backticks *sectionSnapshot
	for i := range outcome.reimportedSections {
		if outcome.reimportedSections[i].Title == "Backtick fences" {
			backticks = &outcome.reimportedSections[i]
		}
	}
	if backticks == nil {
		t.Fatalf("Backtick fences section missing after the round trip: %v",
			sectionTitlesOfSnapshots(outcome.reimportedSections))
	}
	for _, fenceLine := range []string{"```python", "# this is a comment", "def main():", "```"} {
		if !strings.Contains(backticks.Content, fenceLine) {
			t.Errorf("fence line %q did not survive the round trip\ncontent:\n%s", fenceLine, backticks.Content)
		}
	}
}

// ---- regression helpers ----

func importCorpus(t *testing.T, corpusName string) string {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "docs.db")
	importFile(t, dbPath, corpusPath(corpusName))
	return dbPath
}

func assertStoredLibraryActive(t *testing.T, db *storage.DB, libraryID string, want bool) {
	t.Helper()

	library, err := db.GetLibrary(t.Context(), libraryID)
	if err != nil {
		t.Fatalf("load library %q: %v", libraryID, err)
	}
	if library.IsActive != want {
		t.Errorf("library %q is_active = %v, want %v", libraryID, library.IsActive, want)
	}
}

func assertStoredSectionsActive(t *testing.T, db *storage.DB, libraryID string) {
	t.Helper()

	sections, err := db.ListSectionTree(t.Context(), libraryID)
	if err != nil {
		t.Fatalf("list section tree of %q: %v", libraryID, err)
	}
	for _, section := range sections {
		if !section.IsActive {
			t.Errorf("section %q must be active after import", section.Title)
		}
	}
}

func assertLibrariesEqual(t *testing.T, context string, got, want librarySnapshot) {
	t.Helper()

	if !reflect.DeepEqual(want, got) {
		t.Fatalf("%s: library metadata differs\nfirst:\n%+v\nsecond:\n%+v", context, want, got)
	}
}

func sectionTitles(sections []storage.Section) []string {
	titles := make([]string, 0, len(sections))
	for _, section := range sections {
		titles = append(titles, section.Title)
	}
	return titles
}

func sectionTitlesOfSnapshots(sections []sectionSnapshot) []string {
	titles := make([]string, 0, len(sections))
	for _, section := range sections {
		titles = append(titles, section.Title)
	}
	return titles
}

func titlesEqual(a, b []sectionSnapshot) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Title != b[i].Title {
			return false
		}
	}
	return true
}
