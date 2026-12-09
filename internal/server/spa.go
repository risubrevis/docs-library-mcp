package server

import (
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/api"
	"github.com/risubrevis/docs-library-mcp/web"
)

const indexAsset = "index.html"

// spaHandler serves the compiled SPA from an embedded or test-provided FS.
// Any path without a matching asset falls back to index.html so the Vue
// Router owns history-mode navigation (design D10).
type spaHandler struct {
	assets fs.FS
	index  []byte
}

// newEmbeddedSPAHandler roots the handler at web/dist inside the embedded FS
// built by web/embed.go.
func newEmbeddedSPAHandler() spaHandler {
	assets := mustSubFS(web.Dist, "dist")
	return spaHandler{assets: assets, index: mustReadIndex(assets)}
}

// A broken embed layout is a build-time mistake; surfacing it as a panic at
// startup beats serving a half-alive binary.
func mustSubFS(root fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(root, dir)
	if err != nil {
		panic(fmt.Sprintf("embedded layout missing %q directory: %v", dir, err))
	}
	return sub
}

func mustReadIndex(assets fs.FS) []byte {
	index, err := fs.ReadFile(assets, indexAsset)
	if err != nil {
		panic(fmt.Sprintf("embedded SPA missing %s: %v", indexAsset, err))
	}
	return index
}

func (h spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		api.WriteJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		h.serveIndex(w)
		return
	}

	// io/fs rejects names outside the tree (e.g. ".."), so a failed read
	// means "no such asset" and goes to the SPA fallback.
	asset, err := fs.ReadFile(h.assets, name)
	if err != nil {
		h.serveIndex(w)
		return
	}
	if name == indexAsset {
		h.serveIndex(w)
		return
	}
	h.serveAsset(w, name, asset)
}

func (h spaHandler) serveIndex(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// no-cache keeps index.html authoritative: it is the only entry point
	// that references hashed assets, and those references change between
	// binaries.
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(h.index)
}

// Asset cache policies. Vite fingerprints build output, so the bytes behind a
// hashed asset name are fixed for the lifetime of the binary and may be
// cached indefinitely. The PWA entry files (manifest, service worker) travel
// under stable names while their bytes change between binaries: immutable
// caching would pin stale bytes for a year, so they must revalidate instead.
const (
	assetCacheImmutable  = "public, max-age=31536000, immutable"
	assetCacheRevalidate = "no-cache"
)

// The PWA entry files ride on the dist root, so exact-name matching keeps a
// hashed copy under assets/ classified as ordinary build output.
var manifestAssets = map[string]bool{
	"manifest.json":        true,
	"manifest.webmanifest": true,
}

// Offline-cache scripts answer to both conventions: vite-plugin-pwa emits
// sw.js, hand-rolled setups commonly name the file service-worker.js.
var serviceWorkerAssets = map[string]bool{
	"service-worker.js": true,
	"sw.js":             true,
}

func isManifestAsset(name string) bool { return manifestAssets[name] }

func isServiceWorkerAsset(name string) bool { return serviceWorkerAssets[name] }

func (h spaHandler) serveAsset(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", assetContentType(name, data))
	w.Header().Set("Cache-Control", assetCacheControl(name))
	if isServiceWorkerAsset(name) {
		// A service worker is only registrable for a scope its script path
		// covers; advertising the root pins scope "/" for registering clients.
		w.Header().Set("Service-Worker-Allowed", "/")
	}
	_, _ = w.Write(data)
}

// assetCacheControl decides the caching contract per asset class. Fingerprinted
// build output is immutable for the binary's lifetime; the stably named PWA
// entry files must always revalidate. The service worker additionally manages
// its own cache updates, so a cached script copy would also delay update
// detection.
func assetCacheControl(name string) string {
	if isManifestAsset(name) || isServiceWorkerAsset(name) {
		return assetCacheRevalidate
	}
	return assetCacheImmutable
}

// assetMimeTypes avoids depending on mime.TypeByExtension, whose table comes
// from the host system: serving must stay deterministic and fully offline.
var assetMimeTypes = map[string]string{
	".css":         "text/css; charset=utf-8",
	".gif":         "image/gif",
	".ico":         "image/x-icon",
	".jpeg":        "image/jpeg",
	".jpg":         "image/jpeg",
	".js":          "text/javascript; charset=utf-8",
	".json":        "application/json",
	".map":         "application/json",
	".mjs":         "text/javascript; charset=utf-8",
	".png":         "image/png",
	".svg":         "image/svg+xml",
	".txt":         "text/plain; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".webp":        "image/webp",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
}

func assetContentType(name string, data []byte) string {
	extension := strings.ToLower(path.Ext(name))
	if extension == ".json" && isManifestAsset(name) {
		// A root file named manifest.json plays the web app manifest role; its
		// plain .json extension would mislabel it and browsers refuse the
		// installation prompt for anything but the manifest media type.
		return "application/manifest+json"
	}
	if contentType, known := assetMimeTypes[extension]; known {
		return contentType
	}
	if contentType := mime.TypeByExtension(extension); contentType != "" {
		return contentType
	}
	return http.DetectContentType(data)
}
