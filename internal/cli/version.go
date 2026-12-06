package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
)

// versionReport is the machine-readable shape of the version command: build
// metadata plus the resolved XDG layout, in the same snake_case style as the
// other --json payloads.
type versionReport struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	DBPath     string `json:"db_path"`
	ConfigPath string `json:"config_path"`
	StateDir   string `json:"state_dir"`
}

func newVersionCmd(version, commit string) *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the build version, commit, and resolved XDG paths",
		Long: `Prints the stamped build version and commit, plus the paths every command resolves by default: the SQLite database, the optional YAML config file, and the state directory.

The paths follow XDG_DATA_HOME, XDG_CONFIG_HOME, and XDG_STATE_HOME (with their $HOME defaults) and any overrides from the config file. The run also creates the application directories a first run needs, so an agent can call version once to bootstrap the layout. --json emits the same information as machine-readable JSON.`,
		Example: `docs-library-mcp version
  docs-library-mcp version --json`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVersion(cmd, version, commit, jsonOutput)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "emit the version report as machine-readable JSON")
	return cmd
}

func runVersion(cmd *cobra.Command, version, commit string, jsonOutput bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	report := versionReport{
		Version:    version,
		Commit:     commit,
		DBPath:     cfg.DBPath,
		ConfigPath: cfg.ConfigPath,
		StateDir:   cfg.StateDir,
	}
	if jsonOutput {
		return writeJSON(cmd, report)
	}
	printVersion(cmd.OutOrStdout(), report)
	return nil
}

func printVersion(out io.Writer, report versionReport) {
	fmt.Fprintf(out, "docs-library-mcp %s (commit %s)\n", report.Version, report.Commit)
	fmt.Fprintf(out, "database path: %s\n", report.DBPath)
	fmt.Fprintf(out, "config path: %s\n", report.ConfigPath)
	fmt.Fprintf(out, "state dir: %s\n", report.StateDir)
}
