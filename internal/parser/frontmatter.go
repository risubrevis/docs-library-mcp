package parser

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

const frontMatterDelimiter = "---"

// frontMatterYAML mirrors the documented front matter schema. Text fields use
// flexibleString so authors can write unquoted values such as `version: 3.5`.
type frontMatterYAML struct {
	ID          flexibleString `yaml:"id"`
	Name        flexibleString `yaml:"name"`
	Version     flexibleString `yaml:"version"`
	Description flexibleString `yaml:"description"`
	Tags        []string       `yaml:"tags"`
	Active      *bool          `yaml:"active"`
}

// flexibleString accepts any YAML scalar; yaml.v3 would otherwise reject
// unquoted numbers and booleans when the target field is a string.
type flexibleString string

// UnmarshalYAML implements yaml.Unmarshaler.
func (f *flexibleString) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("expected a scalar value but found %s", node.Tag)
	}
	*f = flexibleString(node.Value)
	return nil
}

// extractFrontMatter splits a document into its library metadata and the
// remaining body. A document that does not start with a front matter
// delimiter is returned unchanged with default metadata.
func extractFrontMatter(content string) (LibraryMeta, string, error) {
	library := LibraryMeta{Tags: []string{}, IsActive: true}

	raw, body, ok, err := splitFrontMatter(content)
	if err != nil {
		return library, "", err
	}
	if !ok {
		return library, content, nil
	}

	var fm frontMatterYAML
	if err := yaml.Unmarshal([]byte(raw), &fm); err != nil {
		return library, "", fmt.Errorf("invalid front matter: %w", err)
	}

	library.Name = string(fm.Name)
	library.Version = string(fm.Version)
	library.Description = string(fm.Description)
	library.ID = string(fm.ID)
	if library.ID == "" {
		library.ID = generateLibraryID(library.Name, library.Version)
	}
	if len(fm.Tags) > 0 {
		library.Tags = fm.Tags
	}
	if fm.Active != nil {
		library.IsActive = *fm.Active
	}
	return library, body, nil
}

// splitFrontMatter detects a leading "---" block. ok reports front matter
// presence; raw holds the YAML between the delimiters and body the remainder.
func splitFrontMatter(content string) (raw, body string, ok bool, err error) {
	lines := splitLines(content)
	if len(lines) == 0 || !isDelimiter(lines[0]) {
		return "", content, false, nil
	}
	for i := 1; i < len(lines); i++ {
		if !isDelimiter(lines[i]) {
			continue
		}
		body = strings.Join(lines[i+1:], "\n")
		if i+1 < len(lines) && strings.HasSuffix(content, "\n") {
			body += "\n"
		}
		return strings.Join(lines[1:i], "\n"), body, true, nil
	}
	return "", "", false, fmt.Errorf("unclosed front matter; expected a terminating %q line", frontMatterDelimiter)
}

// isDelimiter tolerates trailing whitespace and Windows line endings.
func isDelimiter(line string) bool {
	return strings.TrimRight(line, " \t\r") == frontMatterDelimiter
}

// GenerateLibraryID exposes the documented id convention to other packages
// (core services) so hand-created libraries slug identically to imports.
func GenerateLibraryID(name, version string) string {
	return generateLibraryID(name, version)
}

// generateLibraryID builds the identifier convention used when front matter
// omits id: a slugged name, suffixed with the slugged version when present
// (e.g. "Vue.js" + "3.5" -> "vue-js-3-5").
func generateLibraryID(name, version string) string {
	id := slugify(name)
	if id == "" || version == "" {
		return id
	}
	if suffix := slugify(version); suffix != "" {
		return id + "-" + suffix
	}
	return id
}

// slugify lowercases the input and collapses every run of non-alphanumeric
// characters into a single hyphen. Non-ASCII text is not transliterated.
func slugify(s string) string {
	var builder strings.Builder
	seeded := true
	for _, r := range strings.ToLower(s) {
		if isASCIIAlphanumeric(r) {
			builder.WriteRune(r)
			seeded = false
			continue
		}
		if !seeded {
			builder.WriteByte('-')
			seeded = true
		}
	}
	return strings.TrimSuffix(builder.String(), "-")
}

func isASCIIAlphanumeric(r rune) bool {
	return ('a' <= r && r <= 'z') || ('0' <= r && r <= '9')
}
