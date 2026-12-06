package parser

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func exportSectionOf(title string, level int, sortOrder int, content string) ExportSection {
	return ExportSection{
		Title:        title,
		HeadingLevel: level,
		Content:      content,
		SortOrder:    sortOrder,
	}
}

// exportBodyOf returns everything after the frontmatter's closing "---" line.
func exportBodyOf(doc string) string {
	_, body, _ := strings.Cut(doc, "\n---\n")
	return body
}

func TestExportBasicDocument(t *testing.T) {
	meta := LibraryMeta{
		ID:          "vue-3",
		Name:        "Vue.js",
		Version:     "3.5",
		Description: "Progressive JavaScript framework",
		Tags:        []string{"frontend", "javascript"},
		IsActive:    true,
	}
	sections := []ExportSection{
		exportSectionOf("Getting Started", 1, 0, "Install Vue with npm."),
		exportSectionOf("Reactivity", 2, 1, "Use `ref` and `computed` for reactive state."),
	}

	doc, err := Export(meta, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	for _, want := range []string{
		"---\nid: vue-3\n",
		"name: Vue.js\n",
		"description: Progressive JavaScript framework\n",
		"active: true\n",
		"\n# Getting Started\n\nInstall Vue with npm.\n",
		"\n## Reactivity\n\nUse `ref` and `computed` for reactive state.\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document missing segment %q\ngot:\n%s", want, doc)
		}
	}
}

func TestExportOrdersSectionsBySortOrder(t *testing.T) {
	sections := []ExportSection{
		exportSectionOf("Last", 1, 2, "last content"),
		exportSectionOf("First", 1, 0, "first content"),
		exportSectionOf("Middle", 1, 1, "middle content"),
	}

	doc, err := Export(LibraryMeta{Name: "lib"}, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	want := "\n# First\n\nfirst content\n\n# Middle\n\nmiddle content\n\n# Last\n\nlast content\n"
	if body := exportBodyOf(doc); body != want {
		t.Errorf("sections not ordered by sort_order\nwant:\n%q\ngot:\n%q", want, body)
	}
}

func TestExportHeadingLevelsOneThroughSix(t *testing.T) {
	var sections []ExportSection
	for level := 1; level <= 6; level++ {
		sortOrder := level
		sections = append(sections, exportSectionOf(fmt.Sprintf("Level %d", level), level, sortOrder, "content"))
	}

	doc, err := Export(LibraryMeta{Name: "levels"}, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	for level, want := range []string{
		"\n# Level 1\n",
		"\n## Level 2\n",
		"\n### Level 3\n",
		"\n#### Level 4\n",
		"\n##### Level 5\n",
		"\n###### Level 6\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("level %d heading not rendered as %q\ngot:\n%s", level+1, want, doc)
		}
	}
}

func TestExportPreservesFencedCodeBlocks(t *testing.T) {
	code := "```go\npackage main\n\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n```"
	sections := []ExportSection{
		exportSectionOf("Usage", 2, 0, "Example:\n\n"+code+"\n"),
	}

	doc, err := Export(LibraryMeta{Name: "lib"}, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	if !strings.Contains(doc, code) {
		t.Errorf("code block not preserved byte-for-byte\ngot:\n%s", doc)
	}
}

func TestExportDeepSectionWithFence(t *testing.T) {
	code := "```python\nprint([x * 2 for x in range(3)])\n```"
	sections := []ExportSection{
		exportSectionOf("Internals", 5, 0, "Pseudo-flow:\n\n"+code),
	}

	doc, err := Export(LibraryMeta{Name: "lib"}, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	for _, want := range []string{
		"\n##### Internals\n\nPseudo-flow:\n\n",
		code,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document missing segment %q\ngot:\n%s", want, doc)
		}
	}
}

func TestExportRendersHeadingForEmptyContent(t *testing.T) {
	sections := []ExportSection{
		exportSectionOf("Placeholder", 3, 0, ""),
		exportSectionOf("After", 2, 1, "after content"),
	}

	doc, err := Export(LibraryMeta{Name: "lib"}, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	for _, want := range []string{
		"\n### Placeholder\n\n\n",
		"\n## After\n\nafter content\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document missing segment %q\ngot:\n%s", want, doc)
		}
	}
}

func TestExportTagsRenderedAsFlowSequence(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want string
	}{
		{"multiple", []string{"frontend", "javascript"}, "tags: [frontend, javascript]\n"},
		{"single", []string{"api"}, "tags: [api]\n"},
		{"nil", nil, "tags: []\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Export(LibraryMeta{Tags: tc.tags}, nil)
			if err != nil {
				t.Fatalf("Export returned error: %v", err)
			}
			if !strings.Contains(doc, tc.want) {
				t.Errorf("tags not rendered as %q\ngot:\n%s", tc.want, doc)
			}
		})
	}
}

func TestExportQuotesVersionAsYAMLString(t *testing.T) {
	doc, err := Export(LibraryMeta{Version: "3.5"}, nil)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	if !strings.Contains(doc, "version: \"3.5\"\n") {
		t.Errorf("version not quoted in frontmatter\ngot:\n%s", doc)
	}

	front := strings.TrimPrefix(doc, "---\n")
	front = strings.TrimSuffix(front, "---\n")
	var decoded struct {
		Version string `yaml:"version"`
	}
	if err := yaml.Unmarshal([]byte(front), &decoded); err != nil {
		t.Fatalf("unmarshal frontmatter: %v", err)
	}
	if decoded.Version != "3.5" {
		t.Errorf("version round-tripped as %q, want string %q", decoded.Version, "3.5")
	}
}

func TestExportByteForByteRoundTrip(t *testing.T) {
	meta := LibraryMeta{
		ID:          "vue-3",
		Name:        "Vue.js",
		Version:     "3.5",
		Description: "Progressive JavaScript framework",
		Tags:        []string{"frontend", "javascript"},
		IsActive:    true,
	}
	sections := []ExportSection{
		exportSectionOf("Getting Started", 1, 0,
			"Install Vue with npm.\n\n```bash\nnpm create vue@latest\n```"),
		exportSectionOf("Reactivity", 2, 1,
			"Use `ref` and `computed` for reactive state."),
	}

	doc, err := Export(meta, sections)
	if err != nil {
		t.Fatalf("Export returned error: %v", err)
	}

	want := strings.Join([]string{
		"---",
		"id: vue-3",
		"name: Vue.js",
		`version: "3.5"`,
		"description: Progressive JavaScript framework",
		"tags: [frontend, javascript]",
		"active: true",
		"---",
		"",
		"# Getting Started",
		"",
		"Install Vue with npm.",
		"",
		"```bash",
		"npm create vue@latest",
		"```",
		"",
		"## Reactivity",
		"",
		"Use `ref` and `computed` for reactive state.",
		"",
	}, "\n")

	if doc != want {
		t.Errorf("exported document mismatch\nwant:\n%q\ngot:\n%q", want, doc)
	}
}

func TestExportRejectsHeadingLevelOutOfRange(t *testing.T) {
	for _, level := range []int{0, 7} {
		_, err := Export(LibraryMeta{Name: "lib"},
			[]ExportSection{exportSectionOf("Bad", level, 0, "content")})
		if err == nil {
			t.Errorf("level %d: expected error, got none", level)
		}
	}
}
