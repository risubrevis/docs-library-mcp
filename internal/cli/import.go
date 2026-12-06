package cli

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

type importOptions struct {
	id          string
	name        string
	version     string
	description string
	replace     bool
	upsert      bool
	inactive    bool
	json        bool
	dbPath      string
}

type importReport struct {
	OK           bool     `json:"ok"`
	LibraryID    string   `json:"library_id"`
	SectionCount int      `json:"section_count"`
	Replaced     bool     `json:"replaced"`
	Warnings     []string `json:"warnings"`
}

type importFailureReport struct {
	OK       bool     `json:"ok"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

func newImportCmd() *cobra.Command {
	opts := importOptions{}
	cmd := &cobra.Command{
		Use:   "import <file.md>",
		Short: "Import a Markdown documentation file into the local database",
		Long: `Parses the file and stores the library together with its whole section tree in one transaction: either every section lands, or nothing changes.

Warnings, such as empty sections, are reported but never block; validation errors refuse the import before anything is written. CLI flags override the frontmatter values.

Conflict handling: without a conflict flag, an existing library id fails without modification; --replace deletes the existing library and imports the file in its place; --upsert updates an existing library to match the file, or creates it when missing.`,
		Example: `docs-library-mcp import ./vue.md --replace --json
  docs-library-mcp import ./vue.md --id vue --name "Vue 3"`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImport(cmd, args[0], opts)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.id, "id", "", "override the library identifier")
	flags.StringVar(&opts.name, "name", "", "override the library name")
	flags.StringVar(&opts.version, "version", "", "override the library version")
	flags.StringVar(&opts.description, "description", "", "override the library description")
	flags.BoolVar(&opts.replace, "replace", false, "delete an existing library with this id and store the file in its place")
	flags.BoolVar(&opts.upsert, "upsert", false, "update an existing library with this id to match the file, or create it when it is missing")
	flags.BoolVar(&opts.inactive, "inactive", false, "import the library as inactive, overriding the frontmatter active value")
	flags.BoolVar(&opts.json, "json", false, "emit the result as machine-readable JSON")
	flags.StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runImport(cmd *cobra.Command, path string, opts importOptions) error {
	if opts.replace && opts.upsert {
		return usageErrorf("--replace and --upsert are mutually exclusive")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	result, err := parser.Parse(path, string(content), false)
	if err != nil {
		if opts.json {
			if writeErr := writeJSON(cmd, importParseFailure(err)); writeErr != nil {
				return writeErr
			}
		}
		return fmt.Errorf("parse %s: %w", path, err)
	}

	if len(result.Errors) > 0 {
		if opts.json {
			if writeErr := writeJSON(cmd, importFailureReport{OK: false, Errors: nonNilStrings(result.Errors), Warnings: nonNilStrings(result.Warnings)}); writeErr != nil {
				return writeErr
			}
		}
		return fmt.Errorf("import %s: %d validation error(s), nothing was written", path, len(result.Errors))
	}

	meta := applyImportOverrides(result.Library, opts)

	db, err := openDatabase(opts.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	var replaced bool
	if err := db.WriteTx(cmd.Context(), func(tx *sql.Tx) error {
		var txErr error
		replaced, txErr = importIntoTx(cmd.Context(), tx, meta, result.Sections, opts)
		return txErr
	}); err != nil {
		return fmt.Errorf("import library %q: %w", meta.ID, err)
	}

	if opts.json {
		return writeJSON(cmd, importReport{
			OK:           true,
			LibraryID:    meta.ID,
			SectionCount: len(result.Sections),
			Replaced:     replaced,
			Warnings:     nonNilStrings(result.Warnings),
		})
	}
	printImportResult(cmd.OutOrStdout(), meta.ID, len(result.Sections), replaced, result.Warnings)
	return nil
}

func printImportResult(out io.Writer, libraryID string, sectionCount int, replaced bool, warnings []string) {
	if replaced {
		fmt.Fprintf(out, "imported library %q: %d sections (replaced previous version)\n", libraryID, sectionCount)
	} else {
		fmt.Fprintf(out, "imported library %q: %d sections\n", libraryID, sectionCount)
	}
	if len(warnings) > 0 {
		printIssues(out, "warnings", warnings)
	}
}

// applyImportOverrides layers the CLI flags over the parsed frontmatter.
// The identifier still comes from the parser (frontmatter id, or the generated
// slug) and changes only through --id or the frontmatter itself.
func applyImportOverrides(parsed parser.LibraryMeta, opts importOptions) parser.LibraryMeta {
	if opts.id != "" {
		parsed.ID = opts.id
	}
	if opts.name != "" {
		parsed.Name = opts.name
	}
	if opts.version != "" {
		parsed.Version = opts.version
	}
	if opts.description != "" {
		parsed.Description = opts.description
	}
	if opts.inactive {
		parsed.IsActive = false
	}
	return parsed
}

// importIntoTx resolves the conflict mode and writes the library plus all its
// sections inside one transaction. Replace and upsert delete the existing
// library first; the foreign-key cascade wipes its sections with it. The
// returned flag reports whether an existing library was replaced.
func importIntoTx(ctx context.Context, tx *sql.Tx, meta parser.LibraryMeta, sections []parser.ParsedSection, opts importOptions) (bool, error) {
	_, err := storage.GetLibraryTx(ctx, tx, meta.ID)
	if err != nil && !storage.IsNotFound(err) {
		return false, fmt.Errorf("load existing library: %w", err)
	}
	exists := err == nil
	if exists && !opts.replace && !opts.upsert {
		return false, fmt.Errorf("library %q already exists; pass --replace to overwrite it or --upsert to update it", meta.ID)
	}

	replaced := exists
	if replaced {
		if err := storage.DeleteLibraryTx(ctx, tx, meta.ID); err != nil {
			return false, fmt.Errorf("delete existing library: %w", err)
		}
	}
	if err := storage.InsertLibraryTx(ctx, tx, libraryRow(meta)); err != nil {
		return false, err
	}
	if err := insertSectionsTx(ctx, tx, meta.ID, sections); err != nil {
		return false, err
	}
	return replaced, nil
}

func libraryRow(meta parser.LibraryMeta) storage.Library {
	return storage.Library{
		ID:          meta.ID,
		Name:        meta.Name,
		Version:     meta.Version,
		Description: meta.Description,
		Tags:        meta.Tags,
		IsActive:    meta.IsActive,
	}
}

// insertSectionsTx stores every parsed section in document order, resolving
// each parent by heading depth, so parents land before their children and
// sort_order values follow the document exactly.
func insertSectionsTx(ctx context.Context, tx *sql.Tx, libraryID string, sections []parser.ParsedSection) error {
	parents := resolveParentIndexes(sections)
	ids := make([]int64, len(sections))
	for i, section := range sections {
		row := storage.Section{
			LibraryID:     libraryID,
			ParentID:      parentIDAt(ids, parents[i]),
			Title:         section.Title,
			Breadcrumb:    section.Breadcrumb,
			HeadingLevel:  section.HeadingLevel,
			Content:       section.Content,
			TokenEstimate: section.TokenEstimate,
			SortOrder:     i,
			IsActive:      true,
		}
		id, err := storage.InsertSectionTx(ctx, tx, row)
		if err != nil {
			return err
		}
		ids[i] = id
	}
	return nil
}

// resolveParentIndexes maps each section to the index of the nearest preceding
// shallower heading, or -1 when the section is a root.
func resolveParentIndexes(sections []parser.ParsedSection) []int {
	parents := make([]int, len(sections))
	var stack []int
	for i, section := range sections {
		for len(stack) > 0 && sections[stack[len(stack)-1]].HeadingLevel >= section.HeadingLevel {
			stack = stack[:len(stack)-1]
		}
		parents[i] = -1
		if len(stack) > 0 {
			parents[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return parents
}

func parentIDAt(ids []int64, parentIndex int) *int64 {
	if parentIndex < 0 {
		return nil
	}
	return &ids[parentIndex]
}

func importValidationFailure(result *parser.ParseResult) importFailureReport {
	return importFailureReport{
		OK:       false,
		Errors:   nonNilStrings(result.Errors),
		Warnings: nonNilStrings(result.Warnings),
	}
}

func importParseFailure(parseErr error) importFailureReport {
	return importFailureReport{OK: false, Errors: []string{parseErr.Error()}, Warnings: []string{}}
}
