package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/core"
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
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	exported, err := core.NewExportService(db).Document(ctx, libraryID)
	if err != nil {
		if core.IsNotFound(err) {
			return fmt.Errorf("library %q not found", libraryID)
		}
		return fmt.Errorf("export library %q: %w", libraryID, err)
	}

	if opts.output == "" {
		fmt.Fprint(cmd.OutOrStdout(), exported.Document)
		return nil
	}
	if err := os.WriteFile(opts.output, []byte(exported.Document), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", opts.output, err)
	}
	return nil
}
