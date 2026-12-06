package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
)

// errStdioNotImplemented is shown by the stdio stub until the stdio transport
// (milestone 4) replaces it.
var errStdioNotImplemented = errors.New("stdio transport not yet implemented")

// stdioOptions reserves the flag surface for the stdio transport; the stub
// keeps --db accepted so help output already shows the final contract.
type stdioOptions struct {
	dbPath string
}

func newStdioCmd() *cobra.Command {
	opts := stdioOptions{}
	cmd := &cobra.Command{
		Use:   "stdio",
		Short: "Serve documentation over the MCP stdio transport (not yet implemented)",
		Long: `Will serve the Model Context Protocol over stdin and stdout, letting agent harnesses and editor plugins drive docs-library-mcp without opening a network port.

The command surface is reserved ahead of the implementation; this stub reports that the transport is not yet implemented and starts nothing.`,
		Example: `docs-library-mcp stdio --db ~/.local/share/docs-library-mcp/docs.db`,
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return errStdioNotImplemented
		},
	}
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}
