package parser

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ExportSection is a single section of the exported document, in storage shape.
type ExportSection struct {
	Title        string
	HeadingLevel int
	Content      string
	SortOrder    int
}

// exportFrontMatter mirrors the export YAML header field order.
type exportFrontMatter struct {
	ID          string        `yaml:"id"`
	Name        string        `yaml:"name"`
	Version     quotedVersion `yaml:"version"`
	Description string        `yaml:"description"`
	Tags        flowTags      `yaml:"tags"`
	Active      bool          `yaml:"active"`
}

// quotedVersion keeps versions like "3.5" from resolving to a YAML float,
// which would silently change the version semantics on re-import.
type quotedVersion string

func (q quotedVersion) MarshalYAML() (any, error) {
	return &yaml.Node{
		Kind:  yaml.ScalarNode,
		Value: string(q),
		Style: yaml.DoubleQuotedStyle,
	}, nil
}

// flowTags renders tags as a compact flow sequence and keeps empty or nil
// slices as [], which yaml.v3 would otherwise emit as null.
type flowTags []string

func (t flowTags) MarshalYAML() (any, error) {
	sequence := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, tag := range t {
		sequence.Content = append(sequence.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Value: tag,
		})
	}
	return sequence, nil
}

// Export renders a library and its sections back into a single Markdown
// document with YAML frontmatter. Sections are emitted in sort_order order
// regardless of input order. Content is trimmed at its outer edges only;
// fenced code blocks survive byte-for-byte.
func Export(meta LibraryMeta, sections []ExportSection) (string, error) {
	ordered := slices.Clone(sections)
	slices.SortStableFunc(ordered, func(a, b ExportSection) int {
		return cmp.Compare(a.SortOrder, b.SortOrder)
	})

	if err := validateSectionLevels(ordered); err != nil {
		return "", fmt.Errorf("export library %q: %w", meta.ID, err)
	}

	header, err := yaml.Marshal(exportFrontMatter{
		ID:          meta.ID,
		Name:        meta.Name,
		Version:     quotedVersion(meta.Version),
		Description: meta.Description,
		Tags:        flowTags(meta.Tags),
		Active:      meta.IsActive,
	})
	if err != nil {
		return "", fmt.Errorf("export library %q: marshal frontmatter: %w", meta.ID, err)
	}

	var doc strings.Builder
	doc.WriteString("---\n")
	doc.Write(header)
	doc.WriteString("---\n")
	for _, section := range ordered {
		renderSection(&doc, section)
	}
	return doc.String(), nil
}

func renderSection(doc *strings.Builder, section ExportSection) {
	doc.WriteString("\n")
	doc.WriteString(strings.Repeat("#", section.HeadingLevel))
	doc.WriteString(" ")
	doc.WriteString(section.Title)
	doc.WriteString("\n\n")
	doc.WriteString(strings.TrimSpace(section.Content))
	doc.WriteString("\n")
}

func validateSectionLevels(sections []ExportSection) error {
	for _, section := range sections {
		if section.HeadingLevel < 1 || section.HeadingLevel > 6 {
			return fmt.Errorf("section %q: heading level %d out of range, want 1-6",
				section.Title, section.HeadingLevel)
		}
	}
	return nil
}
