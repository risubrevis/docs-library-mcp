package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type upgradeOptions struct {
	check     bool
	noRestart bool
}

// upgradeDeps carries everything the flow touches outside the process so
// tests can substitute the GitHub API, the executable location, and systemd.
type upgradeDeps struct {
	currentVersion string
	client         *http.Client
	releasesURL    string
	executablePath func() (string, error)
	services       serviceManager
}

func newUpgradeDeps(version string) upgradeDeps {
	return upgradeDeps{
		currentVersion: version,
		client:         &http.Client{},
		releasesURL:    defaultReleasesURL,
		executablePath: os.Executable,
		services:       newSystemdManager(),
	}
}

func newUpgradeCmd(version string) *cobra.Command {
	var opts upgradeOptions
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Self-update this binary from the latest GitHub release",
		Long: `Checks the GitHub Releases API for the newest published release of docs-library-mcp and, when it is newer than the running build, replaces this binary in place: it downloads the platform asset (docs-library-mcp-linux-{arch}), verifies its SHA256 against the release checksums.txt, writes it to a temporary file next to the running binary, and renames it over the executable in one atomic step.

Details worth knowing:
- Versions follow the vX.Y.Z release tags. An unstamped build ("dev") counts as older than any release, so source builds are always offered the newest one.
- The replacement keeps the executable permissions of the binary it replaces, and the install directory must be writable by the invoking user.
- --check only reports whether a newer release exists; nothing is downloaded or modified.
- After a successful upgrade the service restart automatically: the command probes systemctl --user and then systemctl for the docs-library-mcp unit and restarts the first active one, so the freshly replaced binary serves right away. When no unit is active nothing is restarted, and a failed restart is only a warning because the binary itself was already replaced. Pass --no-restart to keep this run script-driven and skip the restart.
- A serve process started outside systemd keeps executing the old binary until it exits; restart it manually or run serve again to load the new version.

Exit status: 0 when already up to date, when --check finds nothing newer, or after a successful upgrade; 1 on network, checksum, or replacement failures.`,
		Example: `docs-library-mcp upgrade
  docs-library-mcp upgrade --check
  docs-library-mcp upgrade --no-restart`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			deps := newUpgradeDeps(version)
			return executeUpgrade(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), deps, opts)
		},
	}
	cmd.Flags().BoolVar(&opts.check, "check", false, "only report whether a newer release exists; never download or modify the binary")
	cmd.Flags().BoolVar(&opts.noRestart, "no-restart", false, "skip restarting the docs-library-mcp systemd service after a successful upgrade; restart behavior is on by default and only touches a unit that is actually active")
	return cmd
}

func executeUpgrade(ctx context.Context, out, errOut io.Writer, deps upgradeDeps, opts upgradeOptions) error {
	release, err := fetchLatestRelease(ctx, deps.client, deps.releasesURL)
	if err != nil {
		return err
	}
	if compareVersions(deps.currentVersion, release.TagName) >= 0 {
		fmt.Fprintf(out, "already up to date (latest release %s)\n", release.TagName)
		return nil
	}
	if opts.check {
		fmt.Fprintf(out, "update available: %s -> %s\n", deps.currentVersion, release.TagName)
		return nil
	}
	if err := performUpgrade(ctx, deps, release); err != nil {
		return err
	}
	fmt.Fprintf(out, "upgraded from %s to %s\n", deps.currentVersion, release.TagName)
	if opts.noRestart {
		return nil
	}
	reportServiceRestart(ctx, out, errOut, deps.services)
	return nil
}

// reportServiceRestart restarts an active docs-library-mcp unit after the
// binary was replaced; a restart failure stays a warning on stderr because
// the upgrade itself already succeeded.
func reportServiceRestart(ctx context.Context, out, errOut io.Writer, services serviceManager) {
	level, err := services.restartIfActive(ctx)
	switch {
	case err != nil:
		fmt.Fprintf(errOut, "warning: binary upgraded, but restarting the %s-level service failed: %v\n", level, err)
	case level == "":
		fmt.Fprintln(out, "binary upgraded; no service found to restart")
	default:
		fmt.Fprintf(out, "restarted the %s-level systemd service\n", level)
	}
}

func performUpgrade(ctx context.Context, deps upgradeDeps, release githubRelease) (err error) {
	binary, checksums, err := releaseAssets(release)
	if err != nil {
		return err
	}
	executable, err := deps.executablePath()
	if err != nil {
		return fmt.Errorf("locate running binary: %w", err)
	}
	downloaded, err := downloadTempFile(ctx, deps.client, binary, filepath.Dir(executable))
	if err != nil {
		return err
	}
	// Every failure past this point must not leave artifacts next to the
	// binary: the rename succeeds, or the downloaded file is worthless.
	defer func() {
		if err != nil {
			_ = os.Remove(downloaded)
		}
	}()
	expected, err := expectedChecksum(ctx, deps.client, checksums, binary.Name)
	if err != nil {
		return err
	}
	actual, err := fileSHA256(downloaded)
	if err != nil {
		return err
	}
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("checksum mismatch for %s: downloaded %s, expected %s", binary.Name, actual, expected)
	}
	if err := preserveFileMode(downloaded, executable); err != nil {
		return err
	}
	if err := os.Rename(downloaded, executable); err != nil {
		return fmt.Errorf("atomically replace %s: %w", executable, err)
	}
	return nil
}
