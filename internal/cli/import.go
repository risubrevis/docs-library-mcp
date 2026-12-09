package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/parser"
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

	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	replaced, err := core.NewImportService(db).Import(cmd.Context(), meta, result.Sections, importFlagMode(opts))
	if err != nil {
		return importError(err, meta.ID)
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

// importFlagMode maps the --replace/--upsert flags onto the transport-neutral
// import modes; neither flag means create. (The mutually-exclusive case is
// rejected by runImport before this mapping.)
func importFlagMode(opts importOptions) core.ImportMode {
	switch {
	case opts.replace:
		return core.ImportReplace
	case opts.upsert:
		return core.ImportUpsert
	default:
		return core.ImportCreate
	}
}

// importError renders a core import failure for the CLI user. The conflict
// case keeps the documented --replace/--upsert wording (the core reason is
// transport-neutral); every other failure carries the import context.
func importError(err error, libraryID string) error {
	if core.IsConflict(err) {
		return fmt.Errorf(
			"import library %q: library %q already exists; pass --replace to overwrite it or --upsert to update it",
			libraryID, libraryID)
	}
	return fmt.Errorf("import library %q: %w", libraryID, err)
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

func importParseFailure(parseErr error) importFailureReport {
	return importFailureReport{OK: false, Errors: []string{parseErr.Error()}, Warnings: []string{}}
}
