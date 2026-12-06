// Package cli wires the docs-library-mcp command tree.
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Execute runs the root command with build-stamped version metadata.
func Execute(version, commit string) error {
	return newRootCommand(version, commit).Execute()
}

func newRootCommand(version, commit string) *cobra.Command {
	// Cobra's default would silently accept arbitrary arguments until
	// subcommands exist; NoArgs keeps unknown commands exiting non-zero.
	// Usage dumps on operational errors stay suppressed; --help is the
	// discovery path (design D9).
	rootCmd := &cobra.Command{
		Use:          "docs-library-mcp",
		Short:        "Serves bundled documentation locally, fully offline, over the Model Context Protocol",
		Long:         "A 100% offline local documentation server implementing the Model Context Protocol (MCP). It bundles SQLite full-text search, a CLI toolset, an MCP server (Streamable HTTP + stdio), and an embedded web reader into a single static binary.",
		Version:      fmt.Sprintf("%s (commit %s)", version, commit),
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	rootCmd.AddCommand(newVerifyCmd())
	rootCmd.AddCommand(newImportCmd())
	rootCmd.AddCommand(newExportCmd())
	rootCmd.AddCommand(newLibCmd())
	rootCmd.AddCommand(newSectionCmd())
	return rootCmd
}
