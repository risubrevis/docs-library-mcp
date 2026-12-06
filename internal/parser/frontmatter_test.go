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

func TestParseMalformedFrontMatterWrapsFilename(t *testing.T) {
	_, err := Parse("broken.md", "---\nname: [broken\n---\n", false)
	if err == nil {
		t.Fatalf("Parse succeeded, want malformed front matter error")
	}
	if !strings.HasPrefix(err.Error(), "broken.md: ") {
		t.Fatalf("error %q does not start with the filename", err)
	}
}
