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
	"runtime"
	"strings"
	"time"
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
	// maxChecksumsSize bounds the checksums.txt read; the binary download has
	// its own, far larger cap (downloadTempFile).
	maxChecksumsSize = 1 << 20

	// maxBinarySize caps the streamed release binary at a generous ceiling.
	// The asset comes from this project's own GitHub releases — a trusted
	// source, verified afterward by checksum — so the cap is not a trust
	// boundary; it only keeps a mispublished or proxy-corrupted release from
	// filling the disk through the temp file. 512 MiB is far above any
	// plausible docs-library-mcp binary.
	maxBinarySize = 512 << 20
)

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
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
func downloadTempFile(ctx context.Context, client *http.Client, asset githubAsset, installDir string) (string, error) {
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
	// created must be its own variable: an empty return value would reach the
	// deferred os.Remove below, because a return statement assigns the named
	// result values before deferred functions run.
	created := file.Name()
	defer func() {
		file.Close()
		if err != nil {
			_ = os.Remove(created)
		}
	}()
	// The cap matters only after the stream copies cleanly; a torn connection
	// (or an oversized asset) surfaces as the copy error itself.
	if err = copyBinaryCapped(file, body); err != nil {
		return "", fmt.Errorf("download %s: %w", asset.Name, err)
	}
	if err = file.Sync(); err != nil {
		return "", fmt.Errorf("flush downloaded %s: %w", asset.Name, err)
	}
	if err = file.Close(); err != nil {
		return "", fmt.Errorf("close downloaded %s: %w", asset.Name, err)
	}
	return created, nil
}

// copyBinaryCapped streams the release asset into dst, reading one byte
// past the cap so an oversized asset is detectable as such instead of
// silently truncated; the extra byte is never written. A read failure (a
// connection torn mid-body) surfaces through the copy error.
func copyBinaryCapped(dst io.Writer, body io.Reader) error {
	written, err := io.Copy(dst, io.LimitReader(body, maxBinarySize+1))
	if err != nil {
		return err
	}
	if written > maxBinarySize {
		return fmt.Errorf("asset exceeds the %d MiB download cap", maxBinarySize>>20)
	}
	return nil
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
