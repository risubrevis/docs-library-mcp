package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/mcp"
)

// stdioOptions carries the resolved runtime settings for one stdio session.
type stdioOptions struct {
	dbPath string
}

func newStdioCmd() *cobra.Command {
	opts := stdioOptions{}
	cmd := &cobra.Command{
		Use:   "stdio",
		Short: "Serve documentation over the MCP stdio transport",
		Long: `Serves the Model Context Protocol over stdin and stdout, letting agent harnesses and editor plugins drive docs-library-mcp without opening a network port.

Each stdin line is one JSON-RPC request and each stdout line is the matching response; the tools are identical to the HTTP transport (design D8). stdout carries protocol traffic only, so all diagnostics go to stderr. The session ends on stdin EOF or SIGINT/SIGTERM. The --db path resolves in this order: flag, then the DOCS_LIBRARY_MCP_DB environment variable, then optional config.yaml overrides, then XDG defaults.`,
		Example: `docs-library-mcp stdio
  docs-library-mcp stdio --db ~/.local/share/docs-library-mcp/docs.db`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStdio(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file (created if missing)")
	return cmd
}

func runStdio(cmd *cobra.Command, opts stdioOptions) error {
	opts, err := resolveStdioOptions(cmd, opts)
	if err != nil {
		return err
	}

	db, err := openDatabase(opts.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// stdout carries JSON-RPC responses only, so the startup note goes to
	// stderr, where MCP clients surface transport diagnostics.
	fmt.Fprintf(cmd.ErrOrStderr(), "docs-library-mcp serving MCP tools over stdio (database: %s)\n", opts.dbPath)
	return mcp.NewStdioTransport(db).Run(ctx)
}

// resolveStdioOptions prefers an explicitly set --db flag and falls back to
// the resolved configuration (XDG defaults, config.yaml overrides, and
// DOCS_LIBRARY_MCP_DB), mirroring the serve command.
func resolveStdioOptions(cmd *cobra.Command, opts stdioOptions) (stdioOptions, error) {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return stdioOptions{}, err
	}
	opts.dbPath = dbPath
	return opts, nil
}
