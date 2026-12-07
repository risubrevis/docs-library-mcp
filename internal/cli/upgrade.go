package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// The upgrade flow talks to the public GitHub releases of this repository:
// one API document for discovery, then plain asset downloads for the binary
// and its checksums.
const (
	defaultReleasesURL   = "https://api.github.com/repos/risubrevis/docs-library-mcp/releases/latest"
	binaryAssetPrefix    = "docs-library-mcp-linux-"
	checksumsAssetName   = "checksums.txt"
	upgradeUserAgent     = "docs-library-mcp-upgrade"
	releaseAPITimeout    = 30 * time.Second
	assetDownloadTimeout = 10 * time.Minute
	maxChecksumsSize     = 1 << 20
)

type upgradeOptions struct {
	check   bool
	restart bool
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

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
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
- --restart probes systemctl --user and then systemctl for the docs-library-mcp unit and restarts the first active one. When no unit is active nothing is restarted, and a failed restart is only a warning because the binary itself was already replaced.
- A serve process that is currently running keeps executing the old binary until it exits; restart the systemd unit or run serve again to load the new version.

Exit status: 0 when already up to date, when --check finds nothing newer, or after a successful upgrade; 1 on network, checksum, or replacement failures.`,
		Example: `docs-library-mcp upgrade
  docs-library-mcp upgrade --check
  docs-library-mcp upgrade --restart`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			deps := newUpgradeDeps(version)
			return executeUpgrade(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), deps, opts)
		},
	}
	cmd.Flags().BoolVar(&opts.check, "check", false, "only report whether a newer release exists; never download or modify the binary")
	cmd.Flags().BoolVar(&opts.restart, "restart", false, "after a successful upgrade, restart the docs-library-mcp systemd service at whichever level (user or system) is active")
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
	if !opts.restart {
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

func releaseAssets(release githubRelease) (binary, checksums githubAsset, err error) {
	for _, asset := range release.Assets {
		switch asset.Name {
		case binaryAssetName():
			binary = asset
		case checksumsAssetName:
			checksums = asset
		}
	}
	if binary.Name == "" {
		return binary, checksums, fmt.Errorf("release %s has no %s asset", release.TagName, binaryAssetName())
	}
	if checksums.Name == "" {
		return binary, checksums, fmt.Errorf("release %s has no %s asset", release.TagName, checksumsAssetName)
	}
	return binary, checksums, nil
}

func binaryAssetName() string {
	return binaryAssetPrefix + runtime.GOARCH
}

func fetchLatestRelease(ctx context.Context, client *http.Client, url string) (githubRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, releaseAPITimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return githubRelease{}, fmt.Errorf("build request for %s: %w", url, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", upgradeUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("query GitHub releases API: %w", err)
	}
	defer resp.Body.Close()
	release, err := decodeRelease(resp)
	if err != nil {
		return githubRelease{}, err
	}
	if release.TagName == "" {
		return githubRelease{}, fmt.Errorf("latest release at %s has no tag_name", url)
	}
	return release, nil
}

// decodeRelease maps GitHub API failures onto operator-actionable messages:
// 404 means no release exists yet, and 403/429 usually means the anonymous
// rate limit was exhausted.
func decodeRelease(resp *http.Response) (githubRelease, error) {
	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, errors.New("no published release found, publish one on GitHub first")
	}
	if resp.StatusCode != http.StatusOK {
		if rateLimited(resp) {
			return githubRelease{}, errors.New("GitHub API rate limit exhausted, retry later")
		}
		return githubRelease{}, fmt.Errorf("GitHub releases API returned HTTP %d", resp.StatusCode)
	}
	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return githubRelease{}, fmt.Errorf("decode release response: %w", err)
	}
	return release, nil
}

func rateLimited(resp *http.Response) bool {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return false
	}
	return resp.Header.Get("X-RateLimit-Remaining") == "0"
}

func expectedChecksum(ctx context.Context, client *http.Client, asset githubAsset, binaryName string) (string, error) {
	contents, err := downloadBytes(ctx, client, asset)
	if err != nil {
		return "", err
	}
	return checksumForAsset(contents, binaryName)
}

// checksumForAsset reads a goreleaser-style checksums.txt ("<sha256>  <name>"
// per line) and returns the lowercase digest recorded for the binary.
func checksumForAsset(contents []byte, binaryName string) (string, error) {
	for _, line := range strings.Split(string(contents), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == binaryName {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("%s has no entry for %s", checksumsAssetName, binaryName)
}

func downloadBytes(ctx context.Context, client *http.Client, asset githubAsset) ([]byte, error) {
	body, err := openAssetStream(ctx, client, asset)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxChecksumsSize))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", asset.Name, err)
	}
	return data, nil
}

// downloadTempFile streams the binary asset into a temp file inside the
// directory of the running executable, so the final rename is atomic; any
// failure removes the partial file again.
func downloadTempFile(ctx context.Context, client *http.Client, asset githubAsset, installDir string) (path string, err error) {
	ctx, cancel := context.WithTimeout(ctx, assetDownloadTimeout)
	defer cancel()
	body, err := openAssetStream(ctx, client, asset)
	if err != nil {
		return "", err
	}
	defer body.Close()
	file, err := os.CreateTemp(installDir, ".docs-library-mcp.upgrade-*")
	if err != nil {
		return "", fmt.Errorf("create temporary file in %s (the upgrade needs write access to the install directory): %w", installDir, err)
	}
	path = file.Name()
	defer func() {
		file.Close()
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	if _, err = io.Copy(file, body); err != nil {
		return "", fmt.Errorf("download %s: %w", asset.Name, err)
	}
	if err = file.Sync(); err != nil {
		return "", fmt.Errorf("flush downloaded %s: %w", asset.Name, err)
	}
	if err = file.Close(); err != nil {
		return "", fmt.Errorf("close downloaded %s: %w", asset.Name, err)
	}
	return path, nil
}

// openAssetStream issues the download GET for a release asset and returns the
// response body of a 200; callers own closing it.
func openAssetStream(ctx context.Context, client *http.Client, asset githubAsset) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", asset.Name, err)
	}
	req.Header.Set("User-Agent", upgradeUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", asset.Name, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("download %s: HTTP %d", asset.Name, resp.StatusCode)
	}
	return resp.Body, nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %s for hashing: %w", path, err)
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// preserveFileMode grants the replacement the permissions of the binary it
// will replace; os.CreateTemp starts files at 0600, and a released binary
// defaults to 0755 when the installed one is absent.
func preserveFileMode(downloaded, current string) error {
	mode := os.FileMode(0o755)
	if info, err := os.Stat(current); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.Chmod(downloaded, mode); err != nil {
		return fmt.Errorf("set permissions on %s: %w", downloaded, err)
	}
	return nil
}

// serviceManager restarts the docs-library-mcp systemd unit at whichever
// level (user or system) currently runs it; an empty level means no unit is
// active.
type serviceManager interface {
	restartIfActive(ctx context.Context) (level string, err error)
}

type systemdManager struct {
	unit   string
	runner commandRunner
}

func newSystemdManager() systemdManager {
	return systemdManager{unit: "docs-library-mcp", runner: osCommandRunner{}}
}

func (m systemdManager) restartIfActive(ctx context.Context) (string, error) {
	if m.isActive(ctx, true) {
		return "user", m.restart(ctx, true)
	}
	if m.isActive(ctx, false) {
		return "system", m.restart(ctx, false)
	}
	return "", nil
}

// isActive treats every probe failure — missing systemctl, no user bus,
// inactive unit — as "not active"; probing systemd is best-effort by design.
func (m systemdManager) isActive(ctx context.Context, userLevel bool) bool {
	code, err := m.runner.run(ctx, "systemctl", systemctlArgs(userLevel, "is-active", m.unit)...)
	return err == nil && code == 0
}

func (m systemdManager) restart(ctx context.Context, userLevel bool) error {
	code, err := m.runner.run(ctx, "systemctl", systemctlArgs(userLevel, "restart", m.unit)...)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("systemctl exited with status %d", code)
	}
	return nil
}

func systemctlArgs(userLevel bool, action, unit string) []string {
	if userLevel {
		return []string{"--user", action, unit}
	}
	return []string{action, unit}
}

// commandRunner runs a process and reports its exit status; a non-nil error
// means the process could not be started at all.
type commandRunner interface {
	run(ctx context.Context, name string, args ...string) (exitCode int, err error)
}

type osCommandRunner struct{}

func (osCommandRunner) run(ctx context.Context, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}

// compareVersions orders two version strings, accepting an optional leading
// "v" on either side, returning -1, 0, or 1. Strings that do not parse as
// semver — the unstamped "dev" above all — sort below every release, so
// development builds are always offered the newest one.
func compareVersions(a, b string) int {
	parsedA, parsedB := parseVersion(a), parseVersion(b)
	switch {
	case !parsedA.valid && !parsedB.valid:
		return strings.Compare(a, b)
	case !parsedA.valid:
		return -1
	case !parsedB.valid:
		return 1
	}
	if result := compareInts(parsedA.major, parsedB.major); result != 0 {
		return result
	}
	if result := compareInts(parsedA.minor, parsedB.minor); result != 0 {
		return result
	}
	if result := compareInts(parsedA.patch, parsedB.patch); result != 0 {
		return result
	}
	return comparePrerelease(parsedA.prerelease, parsedB.prerelease)
}

type semverParts struct {
	major, minor, patch int
	prerelease          string
	valid               bool
}

// parseVersion accepts the X.Y.Z shape GitHub release tags use, tolerating a
// "v" prefix, a prerelease suffix, and build metadata.
func parseVersion(raw string) semverParts {
	version := strings.TrimPrefix(raw, "v")
	if at := strings.IndexByte(version, '+'); at >= 0 {
		version = version[:at]
	}
	core, prerelease := version, ""
	if at := strings.IndexByte(version, '-'); at >= 0 {
		core, prerelease = version[:at], version[at+1:]
	}
	components := strings.Split(core, ".")
	if len(components) > 3 {
		return semverParts{}
	}
	numbers := [3]int{}
	for i, component := range components {
		number, err := strconv.Atoi(component)
		if err != nil {
			return semverParts{}
		}
		numbers[i] = number
	}
	return semverParts{major: numbers[0], minor: numbers[1], patch: numbers[2], prerelease: prerelease, valid: true}
}

// comparePrerelease implements the semver rule that a release outranks its
// prereleases, with dot-separated identifiers compared left to right.
func comparePrerelease(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	aIDs, bIDs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(aIDs) && i < len(bIDs); i++ {
		if result := comparePrereleaseIdentifier(aIDs[i], bIDs[i]); result != 0 {
			return result
		}
	}
	return compareInts(len(aIDs), len(bIDs))
}

// comparePrereleaseIdentifier follows semver: numeric identifiers compare
// numerically and rank below alphanumeric ones, the rest compare lexically.
func comparePrereleaseIdentifier(a, b string) int {
	aNumeric, aErr := strconv.Atoi(a)
	bNumeric, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return compareInts(aNumeric, bNumeric)
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func compareInts(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
