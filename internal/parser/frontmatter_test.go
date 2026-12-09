package parser

import (
	"reflect"
	"strings"
	"testing"
)

func TestExtractFrontMatterSafeDefaults(t *testing.T) {
	library, body, err := extractFrontMatter("---\nname: Vue.js Guide\n---\n# Body\n")
	if err != nil {
		t.Fatalf("extractFrontMatter returned error: %v", err)
	}
	want := LibraryMeta{
		ID:       "vue-js-guide",
		Name:     "Vue.js Guide",
		Tags:     []string{},
		IsActive: true,
	}
	if !reflect.DeepEqual(library, want) {
		t.Fatalf("library mismatch:\n got %+v\nwant %+v", library, want)
	}
	if body != "# Body\n" {
		t.Fatalf("body = %q, want %q", body, "# Body\n")
	}
}

func TestExtractFrontMatterHonorsExplicitID(t *testing.T) {
	library, _, err := extractFrontMatter("---\nid: custom-lib\nname: Vue.js\nversion: 3.5\n---\n")
	if err != nil {
		t.Fatalf("extractFrontMatter returned error: %v", err)
	}
	if library.ID != "custom-lib" {
		t.Fatalf("ID = %q, want %q", library.ID, "custom-lib")
	}
}

func TestExtractFrontMatterActiveFalse(t *testing.T) {
	library, _, err := extractFrontMatter("---\nname: Hidden\nactive: false\n---\n")
	if err != nil {
		t.Fatalf("extractFrontMatter returned error: %v", err)
	}
	if library.IsActive {
		t.Fatalf("IsActive = true, want false")
	}
}

// version: 3.5 resolves as a YAML float; the parser must still keep the
// literal text instead of failing or reformatting it.
func TestExtractFrontMatterUnquotedNumericVersion(t *testing.T) {
	library, _, err := extractFrontMatter("---\nname: Vue\nversion: 3.5\n---\n")
	if err != nil {
		t.Fatalf("extractFrontMatter returned error: %v", err)
	}
	if library.Version != "3.5" {
		t.Fatalf("Version = %q, want %q", library.Version, "3.5")
	}
	if library.ID != "vue-3-5" {
		t.Fatalf("ID = %q, want %q", library.ID, "vue-3-5")
	}
}

func TestExtractFrontMatterWithoutFrontMatter(t *testing.T) {
	content := "# Title\n\nplain prose\n"
	library, body, err := extractFrontMatter(content)
	if err != nil {
		t.Fatalf("extractFrontMatter returned error: %v", err)
	}
	if body != content {
		t.Fatalf("body = %q, want the full content", body)
	}
	want := LibraryMeta{Tags: []string{}, IsActive: true}
	if !reflect.DeepEqual(library, want) {
		t.Fatalf("library mismatch:\n got %+v\nwant %+v", library, want)
	}
}

func TestExtractFrontMatterMalformedYAML(t *testing.T) {
	_, _, err := extractFrontMatter("---\nname: [broken\n---\n# Body\n")
	if err == nil {
		t.Fatalf("extractFrontMatter succeeded, want malformed YAML error")
	}
	if !strings.Contains(err.Error(), "front matter") {
		t.Fatalf("error %q does not mention front matter", err)
	}
}

func TestExtractFrontMatterUnclosed(t *testing.T) {
	_, _, err := extractFrontMatter("---\nname: X\n# Body\n")
	if err == nil {
		t.Fatalf("extractFrontMatter succeeded, want unclosed front matter error")
	}
	if !strings.Contains(err.Error(), "unclosed front matter") {
		t.Fatalf("error %q does not mention unclosed front matter", err)
	}
}

func TestExtractFrontMatterRejectsNonScalarTextField(t *testing.T) {
	if _, _, err := extractFrontMatter("---\nname:\n  - a\n  - b\n---\n"); err == nil {
		t.Fatalf("extractFrontMatter succeeded, want error for non-scalar name")
	}
}

func TestGenerateLibraryID(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{"Vue.js", "3.5", "vue-js-3-5"},
		{"Go", "1.23", "go-1-23"},
		{"Go", "", "go"},
		{"PostgreSQL Handbook", "", "postgresql-handbook"},
		{"C++", "17", "c-17"},
		{"My  Docs!", "beta 1", "my-docs-beta-1"},
		{"", "2.0", ""},
		// Names without ASCII slug characters produce no identifier at
		// all, with or without a version: document.PDF → "".
		{"中文文档", "", ""},
		{"!!!", "1.0", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name+"|"+tt.version, func(t *testing.T) {
			if got := generateLibraryID(tt.name, tt.version); got != tt.want {
				t.Fatalf("generateLibraryID(%q, %q) = %q, want %q",
					tt.name, tt.version, got, tt.want)
			}
		})
	}
}

func TestParseRejectsMissingName(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"front matter without name", "---\nversion: \"2.0\"\n---\n# Heading\n"},
		{"no front matter at all", "# Heading\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Parse("doc.md", tt.content, false)
			if err != nil {
				t.Fatalf("Parse returned error: %v", err)
			}
			if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], `"name"`) {
				t.Fatalf("Errors = %v, want exactly one error mentioning %q", result.Errors, "name")
			}
			if len(result.Sections) != 1 || result.Sections[0].Title != "Heading" {
				t.Fatalf("Sections = %+v, want the heading section to still be parsed", result.Sections)
			}
		})
	}
}

// A name without ASCII slug characters cannot yield an identifier under
// the slug convention; the parser must route that failure into ParseResult
// errors so both import paths (CLI and REST) reject it — never storing a
// library with an empty id. The frontmatter "id" field is the escape hatch.
func TestParseRejectsUngeneratableLibraryID(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"non-ascii name", "---\nname: 中文文档\n---\n\n# Body\n"},
		{"non-ascii name with version", "---\nname: 中文文档\nversion: \"1.0\"\n---\n\n# Body\n"},
		{"punctuation-only name quoted", "---\nname: \"!!!\"\n---\n\n# Body\n"},
		{"empty explicit id", "---\nid: \"\"\nname: 中文文档\n---\n\n# Body\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Parse("doc.md", tt.content, false)
			if err != nil {
				t.Fatalf("Parse returned error: %v", err)
			}
			if result.Library.ID != "" {
				t.Fatalf("Library.ID = %q, want an empty id (the error replaces any generated value)", result.Library.ID)
			}
			if len(result.Errors) != 1 ||
				!strings.Contains(result.Errors[0], "cannot generate a library id") ||
				!strings.Contains(result.Errors[0], `set an "id" field`) {
				t.Fatalf("Errors = %v, want one actionable validation error about the ungeneratable id", result.Errors)
			}
			if len(result.Sections) != 1 || result.Sections[0].Title != "Body" {
				t.Fatalf("Sections = %+v, want the body to still be parsed for the report", result.Sections)
			}
		})
	}
}

// YAML degrades an unquoted !!! to an empty name string, so the document
// is refused as a missing name instead of an id problem — either way the
// import can never proceed with an empty identifier.
func TestParseRejectsUnquotedTagLookingName(t *testing.T) {
	result, err := Parse("doc.md", "---\nname: !!!\n---\n\n# Body\n", false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], `"name"`) {
		t.Fatalf("Errors = %v, want one missing-name error", result.Errors)
	}
}

// An explicit alphanumeric id on an otherwise unsluggable name imports fine.
func TestParseAcceptsExplicitIDForUnsluggableName(t *testing.T) {
	result, err := Parse("doc.md", "---\nid: chinese-docs\nname: 中文文档\n---\n\n# Body\n", false)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("Errors = %v, want none for an explicit id", result.Errors)
	}
	if result.Library.ID != "chinese-docs" {
		t.Fatalf("Library.ID = %q, want %q", result.Library.ID, "chinese-docs")
	}
}

func TestParseMalformedFrontMatterWrapsFilename(t *testing.T) {
	_, err := Parse("broken.md", "---\nname: [broken\n---\n", false)
	if err == nil {
		t.Fatalf("Parse succeeded, want malformed front matter error")
	}
	if !strings.HasPrefix(err.Error(), "broken.md: ") {
		t.Fatalf("error %q does not start with the filename", err)
	}
}
