package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

type exportOptions struct {
	output string
	dbPath string
}

func newExportCmd() *cobra.Command {
	opts := exportOptions{}
	cmd := &cobra.Command{
		Use:   "export <library-id>",
		Short: "Export a stored library as a single Markdown file",
		Long: `Renders the library metadata as YAML frontmatter (id, name, version, description, tags, active) followed by the full section tree as headings at their stored levels, ordered by sort_order.

The document is a valid import file: it round-trips through import without external metadata.`,
		Example: `docs-library-mcp export vue
  docs-library-mcp export vue --output vue.md`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExport(cmd, args[0], opts)
		},
	}
	cmd.Flags().StringVarP(&opts.output, "output", "o", "", "write the document to this file instead of stdout")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runExport(cmd *cobra.Command, libraryID string, opts exportOptions) error {
	ctx := cmd.Context()
	db, err := openDatabase(opts.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	library, err := db.GetLibrary(ctx, libraryID)
	if storage.IsNotFound(err) {
		return fmt.Errorf("library %q not found", libraryID)
	}
	if err != nil {
		return fmt.Errorf("load library %q: %w", libraryID, err)
	}

	sections, err := db.ListSections(ctx, libraryID)
	if err != nil {
		return fmt.Errorf("list sections of library %q: %w", libraryID, err)
	}

	document, err := parser.Export(exportMeta(*library), exportSections(sections))
	if err != nil {
		return fmt.Errorf("export library %q: %w", libraryID, err)
	}

	if opts.output == "" {
		fmt.Fprint(cmd.OutOrStdout(), document)
		return nil
	}
	if err := os.WriteFile(opts.output, []byte(document), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", opts.output, err)
	}
	return nil
}

func exportMeta(library storage.Library) parser.LibraryMeta {
	return parser.LibraryMeta{
		ID:          library.ID,
		Name:        library.Name,
		Version:     library.Version,
		Description: library.Description,
		Tags:        library.Tags,
		IsActive:    library.IsActive,
	}
}

func exportSections(sections []storage.Section) []parser.ExportSection {
	exportable := make([]parser.ExportSection, 0, len(sections))
	for _, section := range sections {
		exportable = append(exportable, parser.ExportSection{
			Title:        section.Title,
			HeadingLevel: section.HeadingLevel,
			Content:      section.Content,
			SortOrder:    section.SortOrder,
		})
	}
	return exportable
}
