package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// upgradeStub serves the two surfaces upgrade touches: a /releases/latest API
// document whose asset URLs are rewritten to point back into the stub, and
// the /binary and /checksums payloads those URLs deliver.
type upgradeStub struct {
	server    *httptest.Server
	release   githubRelease
	binary    string
	checksums string
	requests  atomic.Int64
}

func newUpgradeStub(t *testing.T, release githubRelease, binaryContent, checksums string) *upgradeStub {
	t.Helper()
	stub := &upgradeStub{release: release, binary: binaryContent, checksums: checksums}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		base := "http://" + r.Host
		rewritten := stub.release
		for i := range rewritten.Assets {
			switch rewritten.Assets[i].Name {
			case binaryAssetName():
				rewritten.Assets[i].BrowserDownloadURL = base + "/binary"
			case checksumsAssetName:
				rewritten.Assets[i].BrowserDownloadURL = base + "/checksums"
			}
		}
		w.Header().Set("Content-Type", "application/vnd.github+json")
		_ = json.NewEncoder(w).Encode(rewritten)
	})
	mux.HandleFunc("/binary", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		fmt.Fprint(w, stub.binary)
	})
	mux.HandleFunc("/checksums", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		fmt.Fprint(w, stub.checksums)
	})
	stub.server = httptest.NewServer(mux)
	t.Cleanup(stub.server.Close)
	return stub
}

// newInterruptedDownloadStub stands in for a cut network connection: the
// releases API document and checksums.txt arrive intact, but the binary
// asset's stream is torn down mid-body before the client reads it all.
func newInterruptedDownloadStub(t *testing.T, release githubRelease, binaryContent, checksums string) *upgradeStub {
	t.Helper()
	stub := &upgradeStub{release: release, binary: binaryContent, checksums: checksums}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		base := "http://" + r.Host
		rewritten := stub.release
		for i := range rewritten.Assets {
			switch rewritten.Assets[i].Name {
			case binaryAssetName():
				rewritten.Assets[i].BrowserDownloadURL = base + "/binary-interrupted"
			case checksumsAssetName:
				rewritten.Assets[i].BrowserDownloadURL = base + "/checksums"
			}
		}
		w.Header().Set("Content-Type", "application/vnd.github+json")
		_ = json.NewEncoder(w).Encode(rewritten)
	})
	mux.HandleFunc("/binary-interrupted", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		// Announce the full length, deliver half, then abort: the client
		// observes a truncated stream rather than a clean end of body.
		w.Header().Set("Content-Length", strconv.Itoa(len(stub.binary)))
		fmt.Fprint(w, stub.binary[:len(stub.binary)/2])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		// net/http stops this panic without logging, like a dropped socket.
		panic(http.ErrAbortHandler)
	})
	mux.HandleFunc("/checksums", func(w http.ResponseWriter, r *http.Request) {
		stub.requests.Add(1)
		fmt.Fprint(w, stub.checksums)
	})
	stub.server = httptest.NewServer(mux)
	t.Cleanup(stub.server.Close)
	return stub
}

// releaseWithAssets builds the API document of a release that ships exactly
// what a real release does: the platform binary and checksums.txt.
func releaseWithAssets(tag string) githubRelease {
	return githubRelease{
		TagName: tag,
		Assets: []githubAsset{
			{Name: binaryAssetName()},
			{Name: checksumsAssetName},
		},
	}
}

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func checksumLine(binaryName, digest string) string {
	return fmt.Sprintf("%s  %s\n", digest, binaryName)
}

func upgradeTestDeps(version string, stub *upgradeStub, executable string, services serviceManager) upgradeDeps {
	return upgradeDeps{
		currentVersion: version,
		client:         stub.server.Client(),
		releasesURL:    stub.server.URL + "/releases/latest",
		executablePath: func() (string, error) { return executable, nil },
		services:       services,
	}
}

// runUpgradeWith executes the upgrade flow with injected dependencies and
// captured output streams; the real command tree stays untouched.
func runUpgradeWith(t *testing.T, deps upgradeDeps, opts upgradeOptions) (string, string, error) {
	t.Helper()
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	err := executeUpgrade(context.Background(), out, errOut, deps, opts)
	return out.String(), errOut.String(), err
}

// installedBinary plants a fake binary at <tempdir>/docs-library-mcp so the
// upgrade flow has an executable to replace and a directory to keep clean.
func installedBinary(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "docs-library-mcp")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("plant fake binary: %v", err)
	}
	return path
}

func readFileForTest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// assertOnlyBinaryInDir guards the atomic-replace contract: no temporary
// artifact may survive in the install directory.
func assertOnlyBinaryInDir(t *testing.T, executable string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(executable))
	if err != nil {
		t.Fatalf("read install dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "docs-library-mcp" {
		t.Fatalf("install dir must hold only the replaced binary, found %+v", entries)
	}
}

// fakeServiceManager stands in for systemd in executeUpgrade tests.
type fakeServiceManager struct {
	activeLevel  string
	restartErr   error
	restartCalls int
}

func (f *fakeServiceManager) restartIfActive(ctx context.Context) (string, error) {
	if f.activeLevel == "" {
		return "", nil
	}
	f.restartCalls++
	return f.activeLevel, f.restartErr
}

func TestUpgradeAlreadyUpToDate(t *testing.T) {
	content := "old binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.0.0"), content, checksumLine(binaryAssetName(), sha256Hex(content)))
	executable := installedBinary(t, content, 0o755)

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{})
	if err != nil {
		t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "already up to date") {
		t.Errorf("stdout should report the up-to-date state\ngot: %s", stdout)
	}
	if got := readFileForTest(t, executable); got != content {
		t.Errorf("binary must stay untouched, got %q", got)
	}
	if requests := stub.requests.Load(); requests != 1 {
		t.Errorf("expected exactly one API probe, got %d requests", requests)
	}
}

func TestUpgradeCheckReportsAlreadyUpToDate(t *testing.T) {
	content := "old binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.2.3"), content, "")
	executable := installedBinary(t, content, 0o755)

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.2.3", stub, executable, &fakeServiceManager{}), upgradeOptions{check: true})
	if err != nil {
		t.Fatalf("upgrade --check returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "already up to date") {
		t.Errorf("stdout should report the up-to-date state\ngot: %s", stdout)
	}
	if got := readFileForTest(t, executable); got != content {
		t.Errorf("binary must stay untouched, got %q", got)
	}
	if requests := stub.requests.Load(); requests != 1 {
		t.Errorf("expected exactly one API probe, got %d requests", requests)
	}
}

func TestUpgradeCheckReportsUpdateWithoutDownloading(t *testing.T) {
	content := "old binary"
	stub := newUpgradeStub(t, releaseWithAssets("v2.0.0"), content, "")
	executable := installedBinary(t, content, 0o755)

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{check: true})
	if err != nil {
		t.Fatalf("upgrade --check returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "update available: v1.0.0 -> v2.0.0") {
		t.Errorf("stdout should report the update\ngot: %s", stdout)
	}
	if got := readFileForTest(t, executable); got != content {
		t.Errorf("binary must stay untouched, got %q", got)
	}
	if requests := stub.requests.Load(); requests != 1 {
		t.Errorf("expected exactly one API probe, got %d requests", requests)
	}
}

func TestUpgradeReplacesBinaryAtomically(t *testing.T) {
	newContent := "new binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
	executable := installedBinary(t, "old binary", 0o700)

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{})
	if err != nil {
		t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
	}
	if got := readFileForTest(t, executable); got != newContent {
		t.Errorf("binary content = %q, want %q", got, newContent)
	}
	info, statErr := os.Stat(executable)
	if statErr != nil {
		t.Fatalf("stat replaced binary: %v", statErr)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("replacement mode = %v, want the replaced binary's %v", info.Mode().Perm(), os.FileMode(0o700))
	}
	assertOnlyBinaryInDir(t, executable)
	if !strings.Contains(stdout, "upgraded from v1.0.0 to v1.1.0") {
		t.Errorf("stdout should report the upgrade\ngot: %s", stdout)
	}
	if requests := stub.requests.Load(); requests != 3 {
		t.Errorf("expected API probe plus binary and checksums downloads, got %d requests", requests)
	}
}

func TestUpgradeRejectsChecksumMismatch(t *testing.T) {
	stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), "tampered binary", checksumLine(binaryAssetName(), sha256Hex("another binary altogether")))
	executable := installedBinary(t, "old binary", 0o755)

	_, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{})
	if err == nil {
		t.Fatal("checksum mismatch must fail the upgrade")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("exit code = %d, want %d (err: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("error should diagnose the mismatch\ngot: %v", err)
	}
	if got := readFileForTest(t, executable); got != "old binary" {
		t.Errorf("binary must stay untouched, got %q", got)
	}
	assertOnlyBinaryInDir(t, executable)
	if requests := stub.requests.Load(); requests != 3 {
		t.Errorf("expected API probe plus binary and checksums downloads, got %d requests", requests)
	}
}

// TestUpgradeKeepsOldBinaryWhenDownloadIsInterrupted pins the failure path a
// checksum test cannot reach: the download stream dies mid-body, so nothing
// verifiable was ever downloaded and the installed binary must not budge.
func TestUpgradeKeepsOldBinaryWhenDownloadIsInterrupted(t *testing.T) {
	oldContent := "old binary"
	newContent := "this new binary is cut off before the client can finish reading it"
	stub := newInterruptedDownloadStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
	executable := installedBinary(t, oldContent, 0o755)

	_, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{})
	if err == nil {
		t.Fatal("an interrupted download must fail the upgrade")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("exit code = %d, want %d (err: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(err.Error(), "download "+binaryAssetName()) {
		t.Errorf("error should diagnose the interrupted download\ngot: %v", err)
	}
	if got := readFileForTest(t, executable); got != oldContent {
		t.Errorf("binary must keep the old bytes untouched, got %q", got)
	}
	assertOnlyBinaryInDir(t, executable)
	if requests := stub.requests.Load(); requests != 2 {
		t.Errorf("expected API probe plus the binary download only, got %d requests", requests)
	}
}

func TestUpgradeFailsWhenReleaseLacksAssets(t *testing.T) {
	stub := newUpgradeStub(t, githubRelease{TagName: "v1.1.0"}, "", "")
	executable := installedBinary(t, "old binary", 0o755)

	_, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, &fakeServiceManager{}), upgradeOptions{})
	if err == nil {
		t.Fatal("a release without the platform asset must fail")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("exit code = %d, want %d (err: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(err.Error(), "has no docs-library-mcp-linux-") {
		t.Errorf("error should name the missing asset\ngot: %v", err)
	}
	if got := readFileForTest(t, executable); got != "old binary" {
		t.Errorf("binary must stay untouched, got %q", got)
	}
}

func TestUpgradeRestartsActiveService(t *testing.T) {
	newContent := "new binary"
	cases := []struct {
		name  string
		level string
		want  string
	}{
		{"user level", "user", "restarted the user-level systemd service"},
		{"system level", "system", "restarted the system-level systemd service"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
			executable := installedBinary(t, "old binary", 0o755)
			services := &fakeServiceManager{activeLevel: tc.level}

			stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, services), upgradeOptions{})
			if err != nil {
				t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
			}
			if !strings.Contains(stdout, tc.want) {
				t.Errorf("stdout should report the restart\ngot: %s", stdout)
			}
			if services.restartCalls != 1 {
				t.Errorf("restart calls = %d, want 1", services.restartCalls)
			}
		})
	}
}

func TestUpgradeNoRestartFlagSkipsServiceRestart(t *testing.T) {
	newContent := "new binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
	executable := installedBinary(t, "old binary", 0o755)
	services := &fakeServiceManager{activeLevel: "user"}

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, services), upgradeOptions{noRestart: true})
	if err != nil {
		t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "upgraded from v1.0.0 to v1.1.0") {
		t.Errorf("stdout should still report the upgrade\ngot: %s", stdout)
	}
	if strings.Contains(stdout, "restarted") {
		t.Errorf("--no-restart must not report a restart\ngot: %s", stdout)
	}
	if services.restartCalls != 0 {
		t.Errorf("restart calls = %d, want 0", services.restartCalls)
	}
}

func TestUpgradeSkipsRestartWhenUpToDate(t *testing.T) {
	content := "old binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.0.0"), content, "")
	services := &fakeServiceManager{activeLevel: "user"}

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, installedBinary(t, content, 0o755), services), upgradeOptions{})
	if err != nil {
		t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "already up to date") {
		t.Errorf("stdout should report the up-to-date state\ngot: %s", stdout)
	}
	if services.restartCalls != 0 {
		t.Errorf("restart must not run when nothing was upgraded, got %d calls", services.restartCalls)
	}
}

func TestUpgradeReportsNoServiceFound(t *testing.T) {
	newContent := "new binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
	services := &fakeServiceManager{}

	stdout, _, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, installedBinary(t, "old binary", 0o755), services), upgradeOptions{})
	if err != nil {
		t.Fatalf("upgrade returned error: %v\nstdout: %s", err, stdout)
	}
	if !strings.Contains(stdout, "no service found to restart") {
		t.Errorf("stdout should report the missing service\ngot: %s", stdout)
	}
	if services.restartCalls != 0 {
		t.Errorf("restart calls = %d, want 0", services.restartCalls)
	}
}

func TestUpgradeReportsFailedRestartAsWarning(t *testing.T) {
	newContent := "new binary"
	stub := newUpgradeStub(t, releaseWithAssets("v1.1.0"), newContent, checksumLine(binaryAssetName(), sha256Hex(newContent)))
	executable := installedBinary(t, "old binary", 0o755)
	services := &fakeServiceManager{activeLevel: "user", restartErr: errors.New("bus unavailable")}

	stdout, stderr, err := runUpgradeWith(t, upgradeTestDeps("v1.0.0", stub, executable, services), upgradeOptions{})
	if err != nil {
		t.Fatalf("a failed restart must stay a warning, not fail the command: %v", err)
	}
	if !strings.Contains(stdout, "upgraded from v1.0.0 to v1.1.0") {
		t.Errorf("stdout should still report the upgrade\ngot: %s", stdout)
	}
	if !strings.Contains(stderr, "warning") || !strings.Contains(stderr, "bus unavailable") {
		t.Errorf("stderr should explain the restart failure\ngot: %s", stderr)
	}
}

func TestUpgradeReportsUnreachableReleasesAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Close()

	deps := upgradeDeps{
		currentVersion: "v1.0.0",
		client:         server.Client(),
		releasesURL:    server.URL + "/releases/latest",
		executablePath: func() (string, error) { return filepath.Join(t.TempDir(), "docs-library-mcp"), nil },
		services:       &fakeServiceManager{},
	}

	_, _, err := runUpgradeWith(t, deps, upgradeOptions{check: true})
	if err == nil {
		t.Fatal("an unreachable releases API must fail")
	}
	if code := ExitCode(err); code != ExitFailure {
		t.Errorf("exit code = %d, want %d (err: %v)", code, ExitFailure, err)
	}
	if !strings.Contains(err.Error(), "query GitHub releases API") {
		t.Errorf("error should explain the API failure\ngot: %v", err)
	}
}

func TestUpgradeHelpDocumentsFlags(t *testing.T) {
	stdout, _, err := runCLI(t, "upgrade", "--help")
	if err != nil {
		t.Fatalf("upgrade --help returned error: %v\nstdout: %s", err, stdout)
	}
	for _, want := range []string{"--check", "--no-restart", "checksums.txt", "atomic"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("upgrade help missing %q\n%s", want, stdout)
		}
	}
}

func TestUpgradeBadFlagExitsTwo(t *testing.T) {
	_, stderr, err := runCLI(t, "upgrade", "--bogus")
	if err == nil {
		t.Fatal("unknown flag must fail")
	}
	if code := ExitCode(err); code != ExitUsage {
		t.Errorf("bad flag exit code = %d, want %d (err: %v)", code, ExitUsage, err)
	}
	if !strings.Contains(stderr, "unknown flag") {
		t.Errorf("stderr should report the unknown flag\ngot: %s", stderr)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.0.0", "v1.0.0", 0},
		{"1.0.0", "v1.0.0", 0},
		{"v0.3.0", "v0.2.0", 1},
		{"0.10.1", "0.9.5", 1},
		{"1.2.3", "1.2.10", -1},
		{"v0.2.0", "v0.20.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0", "1.0", 0},
		{"1.0.0+build.7", "v1.0.0", 0},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-2", "1.0.0-beta", -1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"dev", "v0.0.1", -1},
		{"dev", "dev", 0},
	}
	for _, tc := range cases {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestChecksumForAsset(t *testing.T) {
	cases := []struct {
		name     string
		contents string
		asset    string
		want     string
		wantErr  bool
	}{
		{
			name:     "goreleaser line",
			contents: "0aaaaaa  docs-library-mcp-linux-amd64\n0bbbbbb  checksums.txt\n",
			asset:    "docs-library-mcp-linux-amd64",
			want:     "0aaaaaa",
		},
		{
			name:     "crlf and uppercase digest",
			contents: "ABCDEF  other\r\nABCDEF12  docs-library-mcp-linux-arm64\r\n",
			asset:    "docs-library-mcp-linux-arm64",
			want:     "abcdef12",
		},
		{name: "missing entry", contents: "x  y\n", asset: "docs-library-mcp-linux-amd64", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checksumForAsset([]byte(tc.contents), tc.asset)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected failure for %q", tc.contents)
				}
				return
			}
			if err != nil {
				t.Fatalf("checksumForAsset: %v", err)
			}
			if got != tc.want {
				t.Errorf("digest = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCopyBinaryCapped pins the binary download cap without materializing
// 512 MiB: the source streams zeros (or a stuck error) and the sink is
// io.Discard, so only the copy accounting runs. At the cap exactly the copy
// succeeds; one byte past it is a clear error, never a silent truncation.
func TestCopyBinaryCapped(t *testing.T) {
	t.Run("asset at the cap copies cleanly", func(t *testing.T) {
		source := io.LimitReader(zeroReader{}, maxBinarySize)
		if err := copyBinaryCapped(io.Discard, source); err != nil {
			t.Fatalf("copy at cap: %v", err)
		}
	})
	t.Run("asset one byte past the cap is refused", func(t *testing.T) {
		source := io.LimitReader(zeroReader{}, maxBinarySize+1)
		err := copyBinaryCapped(io.Discard, source)
		if err == nil {
			t.Fatal("an oversized asset must fail the copy")
		}
		if !strings.Contains(err.Error(), "download cap") {
			t.Errorf("error should name the cap, got: %v", err)
		}
	})
	t.Run("torn stream surfaces the read error", func(t *testing.T) {
		sentinel := errors.New("connection reset mid-body")
		err := copyBinaryCapped(io.Discard, failingReader{err: sentinel})
		if !errors.Is(err, sentinel) {
			t.Errorf("error = %v, want the read error", err)
		}
	})
}

// zeroReader is an endless source of zero bytes, so cap-boundary slices can
// be built without buffers of the cap's size.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

// failingReader always returns the same error, standing in for a torn
// connection mid-body.
type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// fakeCommandRunner records the systemctl invocations and replays scripted
// exit statuses, standing in for real process execution in unit tests.
type fakeCommandRunner struct {
	script func(args ...string) (int, error)
	calls  [][]string
}

func (f *fakeCommandRunner) run(ctx context.Context, name string, args ...string) (int, error) {
	f.calls = append(f.calls, args)
	return f.script(args...)
}

func TestSystemdManagerRestartsOnlyActiveLevel(t *testing.T) {
	unit := "docs-library-mcp"
	cases := []struct {
		name          string
		userActive    bool
		systemActive  bool
		restartStatus int
		wantLevel     string
		wantErrText   string
		wantCalls     [][]string
	}{
		{
			name:       "user level wins",
			userActive: true,
			wantLevel:  "user",
			wantCalls:  [][]string{{"--user", "is-active", unit}, {"--user", "restart", unit}},
		},
		{
			name:         "system level fallback",
			systemActive: true,
			wantLevel:    "system",
			wantCalls:    [][]string{{"--user", "is-active", unit}, {"is-active", unit}, {"restart", unit}},
		},
		{
			name:      "no active unit",
			wantLevel: "",
			wantCalls: [][]string{{"--user", "is-active", unit}, {"is-active", unit}},
		},
		{
			name:          "restart failure",
			userActive:    true,
			restartStatus: 3,
			wantLevel:     "user",
			wantErrText:   "status 3",
			wantCalls:     [][]string{{"--user", "is-active", unit}, {"--user", "restart", unit}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var runner fakeCommandRunner
			runner.script = func(args ...string) (int, error) {
				if args[0] == "--user" && args[1] == "is-active" {
					if tc.userActive {
						return 0, nil
					}
					return 3, nil
				}
				if args[0] == "--user" && args[1] == "restart" {
					return tc.restartStatus, nil
				}
				if args[0] == "is-active" {
					if tc.systemActive {
						return 0, nil
					}
					return 3, nil
				}
				if args[0] == "restart" {
					return tc.restartStatus, nil
				}
				t.Errorf("unexpected systemctl invocation %v", args)
				return 1, nil
			}
			manager := systemdManager{unit: unit, runner: &runner}

			level, err := manager.restartIfActive(context.Background())
			assertCalls(t, runner.calls, tc.wantCalls)
			if tc.wantErrText != "" {
				if err == nil {
					t.Fatal("restart failure must surface as an error")
				}
				if !strings.Contains(err.Error(), tc.wantErrText) {
					t.Errorf("error %v should mention %q", err, tc.wantErrText)
				}
				return
			}
			if err != nil {
				t.Fatalf("restartIfActive: %v", err)
			}
			if level != tc.wantLevel {
				t.Errorf("level = %q, want %q", level, tc.wantLevel)
			}
		})
	}
}

func assertCalls(t *testing.T, calls, want [][]string) {
	t.Helper()
	if len(calls) != len(want) {
		t.Fatalf("systemctl calls = %v, want %v", calls, want)
	}
	for i, call := range calls {
		if !reflect.DeepEqual(call, want[i]) {
			t.Fatalf("systemctl call %d = %v, want %v", i, call, want[i])
		}
	}
}

func TestOSCommandRunnerReportsExitStatuses(t *testing.T) {
	runner := osCommandRunner{}

	code, err := runner.run(context.Background(), "true")
	if err != nil || code != 0 {
		t.Fatalf("true: code = %d, err = %v", code, err)
	}

	code, err = runner.run(context.Background(), "sh", "-c", "exit 7")
	if err != nil || code != 7 {
		t.Fatalf("sh -c 'exit 7': code = %d, err = %v", code, err)
	}

	if _, err = runner.run(context.Background(), "docs-library-mcp-no-such-binary"); err == nil {
		t.Fatal("a missing binary must surface as a start error")
	}
}
