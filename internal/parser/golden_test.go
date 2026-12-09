package parser_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// goldenLibrary and goldenSection pin exactly the fields the corpus commits
// to, serialized with the JSON names used by the CLI --json adapter.
type goldenLibrary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Active      bool     `json:"active"`
}

type goldenSection struct {
	Title        string `json:"title"`
	Breadcrumb   string `json:"breadcrumb"`
	HeadingLevel int    `json:"heading_level"`
	// Depth pins the actual nesting depth, which may differ from
	// heading_level when the document skips heading levels.
	Depth         int    `json:"depth"`
	Content       string `json:"content"`
	TokenEstimate int    `json:"token_estimate"`
	SortOrder     int    `json:"sort_order"`
}

type goldenDocument struct {
	Library  goldenLibrary   `json:"library"`
	Sections []goldenSection `json:"sections"`
	Errors   []string        `json:"errors"`
	Warnings []string        `json:"warnings"`
}

// newGoldenDocument normalizes ParseResult for byte-stable JSON: lists are
// always arrays (never null) and metadata is filtered to the pinned fields.
func newGoldenDocument(result *parser.ParseResult) goldenDocument {
	document := goldenDocument{
		Library: goldenLibrary{
			ID:          result.Library.ID,
			Name:        result.Library.Name,
			Version:     result.Library.Version,
			Description: result.Library.Description,
			Tags:        result.Library.Tags,
			Active:      result.Library.IsActive,
		},
		Errors:   result.Errors,
		Warnings: result.Warnings,
	}
	if document.Library.Tags == nil {
		document.Library.Tags = []string{}
	}
	if document.Errors == nil {
		document.Errors = []string{}
	}
	if document.Warnings == nil {
		document.Warnings = []string{}
	}
	for _, section := range result.Sections {
		document.Sections = append(document.Sections, goldenSection{
			Title:         section.Title,
			Breadcrumb:    section.Breadcrumb,
			HeadingLevel:  section.HeadingLevel,
			Depth:         section.Depth,
			Content:       section.Content,
			TokenEstimate: section.TokenEstimate,
			SortOrder:     section.SortOrder,
		})
	}
	if document.Sections == nil {
		document.Sections = []goldenSection{}
	}
	return document
}

// encodeGolden keeps <, >, and & literal inside the committed JSON so the
// corpus stays diffable and human-readable.
func encodeGolden(result *parser.ParseResult) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(newGoldenDocument(result)); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func TestGoldenCorpus(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("read testdata directory: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			result, err := parser.Parse(name, string(content), false)
			if err != nil {
				t.Fatalf("parse %s: %v", name, err)
			}
			encoded, err := encodeGolden(result)
			if err != nil {
				t.Fatalf("marshal golden output: %v", err)
			}
			goldenPath := filepath.Join("testdata", strings.TrimSuffix(name, ".md")+".golden.json")
			testutil.GoldenCompare(t, string(encoded), goldenPath)
		})
	}
}
