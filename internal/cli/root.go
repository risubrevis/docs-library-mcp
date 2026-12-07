// Package cli wires the docs-library-mcp command tree.
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Execute runs the root command with build-stamped version metadata; the
// returned error carries its exit-code classification via ExitCode.
func Execute(version, commit string) error {
	return newRootCommand(version, commit).Execute()
}

func newRootCommand(version, commit string) *cobra.Command {
	// Cobra's default would silently accept arbitrary arguments until
	// subcommands exist; noArgs keeps unknown commands exiting non-zero.
	// Usage dumps on operational errors stay suppressed; --help is the
	// discovery path (design D9). Flag failures reroute through UsageError
	// so bad invocations exit 2 while operational failures exit 1.
	rootCmd := &cobra.Command{
		Use:     "docs-library-mcp",
		Short:   "Serves bundled documentation locally, fully offline, over the Model Context Protocol",
		Long:    "A 100% offline local documentation server implementing the Model Context Protocol (MCP). It bundles SQLite full-text search, a CLI toolset, an MCP server (Streamable HTTP + stdio), and an embedded web reader into a single static binary.",
		Version: fmt.Sprintf("%s (commit %s)", version, commit),
		Example: `docs-library-mcp import ./stack.md
  docs-library-mcp lib list --all --json
  docs-library-mcp serve --addr 127.0.0.1:8765`,
		Args:         noArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	// The generated completion command is noise for a single offline binary;
	// agents discover the tree through --help alone.
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	rootCmd.SetFlagErrorFunc(flagUseError)
	rootCmd.AddCommand(newVerifyCmd())
	rootCmd.AddCommand(newImportCmd())
	rootCmd.AddCommand(newExportCmd())
	rootCmd.AddCommand(newLibCmd())
	rootCmd.AddCommand(newSectionCmd())
	rootCmd.AddCommand(newServeCmd())
	rootCmd.AddCommand(newStdioCmd())
	rootCmd.AddCommand(newVersionCmd(version, commit))
	rootCmd.AddCommand(newUpgradeCmd(version))
	return rootCmd
}
