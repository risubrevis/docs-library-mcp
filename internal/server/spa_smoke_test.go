package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/web"
)

// Smoke tests for the placeholder SPA that ships compiled into the binary.
// Unlike spa_test.go, which feeds the handler a synthetic fstest.MapFS, these
// tests drive the fully wired handler over the real go:embed FS, so a broken
// embed layout, a missing asset, or a wrong MIME type cannot hide behind test
// doubles. The placeholder set is swapped for the bundled SPA in M5; the
// assertions keep holding as long as the served asset names stay stable.

// smokeAssets roots the fixture FS at web/dist exactly the way the production
// handler does, letting responses be compared against embedded bytes.
func smokeAssets(t *testing.T) fs.FS {
	t.Helper()
	return mustSubFS(web.Dist, "dist")
}

// smokeGet runs a GET through the fully wrapped handler, middleware included.
func smokeGet(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return request(t, newTestServer(), httptest.NewRequest(http.MethodGet, path, nil))
}

func assertContentType(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := recorder.Header().Get("Content-Type"); got != want {
		t.Errorf("content type = %q, want %q", got, want)
	}
}

func assertCacheControl(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := recorder.Header().Get("Cache-Control"); got != want {
		t.Errorf("cache control = %q, want %q", got, want)
	}
}

// assertServesEmbeddedAsset compares the recorded body with the named asset
// from the embedded FS: the response must be the real placeholder bytes, not
// a fallback or stale content.
func assertServesEmbeddedAsset(t *testing.T, recorder *httptest.ResponseRecorder, name string) {
	t.Helper()
	want, err := fs.ReadFile(smokeAssets(t), name)
	if err != nil {
		t.Fatalf("embedded asset %q unreadable: %v", name, err)
	}
	if !bytes.Equal(recorder.Body.Bytes(), want) {
		t.Errorf("served body for %q differs from the embedded placeholder:\n%s", name, recorder.Body.String())
	}
}

func TestSmokeIndexServesEmbeddedPlaceholder(t *testing.T) {
	recorder := smokeGet(t, "/")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	assertContentType(t, recorder, "text/html; charset=utf-8")
	assertCacheControl(t, recorder, "no-cache")
	assertServesEmbeddedAsset(t, recorder, indexAsset)
	if !strings.Contains(recorder.Body.String(), spaAppMarker) {
		t.Errorf("index body missing placeholder marker:\n%s", recorder.Body.String())
	}
}

// Assets must carry their declared MIME type and the per-asset cache policy:
// immutable for fingerprinted build output, revalidating for the stably named
// PWA entry files (manifest, service worker). The test discovers assets
// dynamically from the embedded FS rather than hardcoding names, so new build
// output is picked up automatically; the expectations mirror spa.go literally
// so a drifted serving policy fails here instead of agreeing with itself.
func TestSmokePlaceholderAssetsServeWithDeclaredTypes(t *testing.T) {
	assets := smokeAssets(t)
	checked := 0
	err := fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := path
		if d.IsDir() || strings.HasSuffix(name, ".gitkeep") || name == indexAsset {
			return nil
		}

		recorder := smokeGet(t, "/"+name)
		if recorder.Code != http.StatusOK {
			t.Errorf("asset %q: status = %d, want 200", name, recorder.Code)
			return nil
		}
		assertCacheControl(t, recorder, expectedAssetCacheControl(name))

		wantType := expectedAssetMIME(name)
		if got := recorder.Header().Get("Content-Type"); got != wantType {
			t.Errorf("asset %q: content type = %q, want %q", name, got, wantType)
		}

		wantAllowed := ""
		if isServiceWorkerSmokeAsset(name) {
			wantAllowed = "/"
		}
		if got := recorder.Header().Get("Service-Worker-Allowed"); got != wantAllowed {
			t.Errorf("asset %q: service worker allowed = %q, want %q", name, got, wantAllowed)
		}

		want, rerr := fs.ReadFile(assets, name)
		if rerr != nil {
			t.Fatalf("embedded asset %q unreadable: %v", name, rerr)
		}
		if !bytes.Equal(recorder.Body.Bytes(), want) {
			t.Errorf("asset %q: served body differs from embedded bytes", name)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded dist: %v", err)
	}
	if checked == 0 {
		t.Fatal("no non-index assets found in embedded dist; build may be empty")
	}
}

func isManifestSmokeAsset(name string) bool {
	return name == "manifest.webmanifest" || name == "manifest.json"
}

func isServiceWorkerSmokeAsset(name string) bool {
	return name == "sw.js" || name == "service-worker.js"
}

// expectedAssetCacheControl mirrors spa.go's assetCacheControl: fingerprinted
// build output caches indefinitely, the stably named manifest and service
// worker files must revalidate.
func expectedAssetCacheControl(name string) string {
	if isManifestSmokeAsset(name) || isServiceWorkerSmokeAsset(name) {
		return "no-cache"
	}
	return "public, max-age=31536000, immutable"
}

// expectedAssetMIME mirrors spa.go's assetMimeTypes plus the manifest entries.
// The manifest role is name-based (webmanifest extension, canonical
// manifest.json file name) rather than a property of the .json extension.
func expectedAssetMIME(name string) string {
	switch {
	case isManifestSmokeAsset(name):
		return "application/manifest+json"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".gif"):
		return "image/gif"
	case strings.HasSuffix(name, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(name, ".jpeg"), strings.HasSuffix(name, ".jpg"):
		return "image/jpeg"
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".json"):
		return "application/json"
	case strings.HasSuffix(name, ".map"):
		return "application/json"
	case strings.HasSuffix(name, ".mjs"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".txt"):
		return "text/plain; charset=utf-8"
	case strings.HasSuffix(name, ".webmanifest"):
		return "application/manifest+json"
	case strings.HasSuffix(name, ".webp"):
		return "image/webp"
	case strings.HasSuffix(name, ".woff"):
		return "font/woff"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	default:
		return "application/octet-stream"
	}
}

// pwaSmokeFiles enumerates the un-hashed PWA files the frontend build emits
// into the dist root: vite-plugin-pwa output plus the web/public icons copied
// verbatim. Unlike fingerprinted build output these names are stable across
// releases, so they carry their own serving contract (see TestPWAFilesServeWithPWAPolicy
// for the handler-level fixture). workbox-*.js chunks are fingerprinted and
// therefore covered by the generic asset walk above.
var pwaSmokeFiles = []struct {
	name          string
	contentType   string
	cacheControl  string
	workerAllowed string
}{
	{"manifest.webmanifest", "application/manifest+json", "no-cache", ""},
	{"sw.js", "text/javascript; charset=utf-8", "no-cache", "/"},
	{"registerSW.js", "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", ""},
	{"pwa-192x192.png", "image/png", "public, max-age=31536000, immutable", ""},
	{"pwa-512x512.png", "image/png", "public, max-age=31536000, immutable", ""},
	{"icon.svg", "image/svg+xml", "public, max-age=31536000, immutable", ""},
	{"apple-touch-icon.png", "image/png", "public, max-age=31536000, immutable", ""},
	{"favicon-16.png", "image/png", "public, max-age=31536000, immutable", ""},
	{"favicon-32.png", "image/png", "public, max-age=31536000, immutable", ""},
}

// PWA files are real dist files, not SPA routes: every emitted entry must come
// back byte-identical to the embedded artifact with the PWA serving contract
// applied — never through the history-mode index fallback. A placeholder dist
// ships none of them, but once any exists the full set must be present, which
// catches half-configured frontend builds.
func TestSmokePWAFilesServeWithPWAPolicy(t *testing.T) {
	assets := smokeAssets(t)

	var missing []string
	for _, file := range pwaSmokeFiles {
		want, err := fs.ReadFile(assets, file.name)
		if err != nil {
			missing = append(missing, file.name)
			continue
		}

		recorder := smokeGet(t, "/"+file.name)
		if recorder.Code != http.StatusOK {
			t.Errorf("PWA file %s: status = %d, want 200", file.name, recorder.Code)
			continue
		}
		assertContentType(t, recorder, file.contentType)
		assertCacheControl(t, recorder, file.cacheControl)
		if got := recorder.Header().Get("Service-Worker-Allowed"); got != file.workerAllowed {
			t.Errorf("PWA file %s: service worker allowed = %q, want %q", file.name, got, file.workerAllowed)
		}
		if !bytes.Equal(recorder.Body.Bytes(), want) {
			t.Errorf("PWA file %s: served body differs from embedded bytes (index fallback?)", file.name)
		}
	}
	if len(missing) == len(pwaSmokeFiles) {
		t.Skip("embedded dist ships no PWA files; frontend build still a placeholder")
	}
	for _, name := range missing {
		t.Errorf("PWA file %s missing from the embedded dist", name)
	}
}

// History-mode fallback: unknown routes return the index, never a 404, so the
// Vue Router owns client-side navigation.
func TestSmokeUnknownRouteFallsBackToIndex(t *testing.T) {
	recorder := smokeGet(t, "/unknown/route/foo")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (fallback, not 404)", recorder.Code, http.StatusOK)
	}
	assertContentType(t, recorder, "text/html; charset=utf-8")
	assertCacheControl(t, recorder, "no-cache")
	assertServesEmbeddedAsset(t, recorder, indexAsset)
}

// /api/* must stay on the JSON handlers even though they are not implemented
// yet. assertJSONError decodes the body as JSON, so a dropped SPA fallback
// here fails loudly.
func TestSmokeAPIRoutesStayOffSPAFallback(t *testing.T) {
	t.Run("reserved library endpoint returns 501", func(t *testing.T) {
		assertJSONError(t, smokeGet(t, "/api/libraries"), http.StatusNotImplemented, "not implemented")
	})
	t.Run("unknown api path returns 404", func(t *testing.T) {
		assertJSONError(t, smokeGet(t, "/api/unknown/route"), http.StatusNotFound, "not found")
	})
}

// indexReferencePattern extracts double-quoted src/href values. Both the
// placeholder and the M5 Vue build emit double-quoted attributes; a leading
// \s keeps attribute names like data-src from matching.
var indexReferencePattern = regexp.MustCompile(`\s(?:src|href)\s*=\s*"([^"]*)"`)

// indexReferences returns the asset references found in an index document,
// skipping values that carry no asset: empty, fragments, data URIs, contact
// links. Such values are offline-safe and need no resolution check.
func indexReferences(html string) []string {
	var refs []string
	for _, match := range indexReferencePattern.FindAllStringSubmatch(html, -1) {
		ref := match[1]
		if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "mailto:") {
			continue
		}
		refs = append(refs, ref)
	}
	return refs
}

func isExternalReference(ref string) bool {
	return strings.HasPrefix(ref, "//") || strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://")
}

// Same-origin guarantee: every reference in the served index must live in the
// embedded FS and come back byte-identical over HTTP. Any http(s) or
// protocol-relative reference would break the SPA in offline serving, which
// is the product's core constraint.
func TestSmokeIndexReferencesStaySameOrigin(t *testing.T) {
	recorder := smokeGet(t, "/")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	checked := 0
	for _, ref := range indexReferences(recorder.Body.String()) {
		if isExternalReference(ref) {
			t.Errorf("index references external origin %q; the SPA must work fully offline", ref)
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(ref, "/"), "./")
		want, err := fs.ReadFile(smokeAssets(t), name)
		if err != nil {
			t.Errorf("index references %q, which is missing from the embedded FS: %v", ref, err)
			continue
		}
		served := smokeGet(t, "/"+name)
		if served.Code != http.StatusOK {
			t.Errorf("GET /%s: status = %d, want %d", name, served.Code, http.StatusOK)
			continue
		}
		if !bytes.Equal(served.Body.Bytes(), want) {
			t.Errorf("GET /%s: served body differs from the embedded placeholder", name)
		}
		checked++
	}
	if checked == 0 {
		t.Error("no same-origin asset references found in the index; broken index or reference scanner")
	}
}

// HEAD must return the same headers as GET. The recorder cannot model wire
// semantics (net/http strips the body of HEAD responses itself), so only
// header values are asserted here.
func TestSmokeHeadIndexReturnsCorrectHeaders(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodHead, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	assertContentType(t, recorder, "text/html; charset=utf-8")
	assertCacheControl(t, recorder, "no-cache")
}
