package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	testIndexHTML   = `<!DOCTYPE html><html><head><title>spa test</title></head><body>spa-test-index</body></html>`
	testIndexMarker = "spa-test-index"
)

func newTestSPAHandler() spaHandler {
	assets := fstest.MapFS{
		"index.html":               &fstest.MapFile{Data: []byte(testIndexHTML)},
		"assets/app-a1b2c3.js":     &fstest.MapFile{Data: []byte("// app script")},
		"assets/main-d4e5f6.css":   &fstest.MapFile{Data: []byte("body { color: black; }")},
		"images/logo-0a1b2c.svg":   &fstest.MapFile{Data: []byte("<svg/>")},
		"fonts/inter-3d4e5f.woff2": &fstest.MapFile{Data: []byte("wOF2")},
		"data/config.json":         &fstest.MapFile{Data: []byte("{}")},
		"favicon.ico":              &fstest.MapFile{Data: []byte{0x00, 0x00, 0x01, 0x00}},
		"robots.txt":               &fstest.MapFile{Data: []byte("User-agent: *\n")},
		// PWA entry files as the frontend build emits them: stable root names,
		// no content hashing. Both manifest and service worker spellings are
		// exercised so the policy cannot depend on one emitter's convention.
		"manifest.webmanifest":        &fstest.MapFile{Data: []byte(`{"name":"docs-library-mcp"}`)},
		"manifest.json":               &fstest.MapFile{Data: []byte(`{"name":"docs-library-mcp-renamed"}`)},
		"sw.js":                       &fstest.MapFile{Data: []byte("// offline cache")},
		"service-worker.js":           &fstest.MapFile{Data: []byte("// offline cache alias")},
		"registerSW.js":               &fstest.MapFile{Data: []byte("import{registerSW}from'virtual:pwa-register'")},
		"pwa-192x192.png":             &fstest.MapFile{Data: []byte{0x89, 'P', 'N', 'G'}},
		"pwa-512x512.png":             &fstest.MapFile{Data: []byte{0x89, 'P', 'N', 'G', 0x0d}},
		"icon.svg":                    &fstest.MapFile{Data: []byte("<svg/>")},
		"assets/manifest-a1b2c3.json": &fstest.MapFile{Data: []byte(`{"chunk":true}`)},
	}
	return spaHandler{assets: assets, index: mustReadIndex(assets)}
}

func TestAssetsServedWithDeclaredMimeTypes(t *testing.T) {
	handler := newTestSPAHandler()
	cases := []struct {
		path        string
		contentType string
	}{
		{"/assets/app-a1b2c3.js", "text/javascript; charset=utf-8"},
		{"/assets/main-d4e5f6.css", "text/css; charset=utf-8"},
		{"/images/logo-0a1b2c.svg", "image/svg+xml"},
		{"/fonts/inter-3d4e5f.woff2", "font/woff2"},
		{"/data/config.json", "application/json"},
		{"/favicon.ico", "image/x-icon"},
		{"/robots.txt", "text/plain; charset=utf-8"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			if got := recorder.Header().Get("Content-Type"); got != tc.contentType {
				t.Errorf("content type = %q, want %q", got, tc.contentType)
			}
			wantCache := "public, max-age=31536000, immutable"
			if got := recorder.Header().Get("Cache-Control"); got != wantCache {
				t.Errorf("cache control = %q, want %q", got, wantCache)
			}
		})
	}
}

// PWA files ride on stable, un-hashed names, so their serving contract differs
// from fingerprinted build output: the manifest and the service worker must
// revalidate, and the service worker must additionally advertise the root
// scope. Byte equality against the fixture pins that these paths are served as
// real files, never through the history-mode index fallback.
func TestPWAFilesServeWithPWAPolicy(t *testing.T) {
	handler := newTestSPAHandler()
	const immutable = "public, max-age=31536000, immutable"
	cases := []struct {
		path          string
		contentType   string
		cacheControl  string
		workerAllowed string
	}{
		{"/manifest.webmanifest", "application/manifest+json", "no-cache", ""},
		{"/manifest.json", "application/manifest+json", "no-cache", ""},
		{"/sw.js", "text/javascript; charset=utf-8", "no-cache", "/"},
		{"/service-worker.js", "text/javascript; charset=utf-8", "no-cache", "/"},
		{"/registerSW.js", "text/javascript; charset=utf-8", immutable, ""},
		{"/pwa-192x192.png", "image/png", immutable, ""},
		{"/pwa-512x512.png", "image/png", immutable, ""},
		{"/icon.svg", "image/svg+xml", immutable, ""},
		// The manifest role attaches to the root file name: a hashed manifest
		// copy under assets/ is ordinary JSON output.
		{"/assets/manifest-a1b2c3.json", "application/json", immutable, ""},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			if got := recorder.Header().Get("Content-Type"); got != tc.contentType {
				t.Errorf("content type = %q, want %q", got, tc.contentType)
			}
			if got := recorder.Header().Get("Cache-Control"); got != tc.cacheControl {
				t.Errorf("cache control = %q, want %q", got, tc.cacheControl)
			}
			if got := recorder.Header().Get("Service-Worker-Allowed"); got != tc.workerAllowed {
				t.Errorf("service worker allowed = %q, want %q", got, tc.workerAllowed)
			}
			want, err := fs.ReadFile(handler.assets, strings.TrimPrefix(tc.path, "/"))
			if err != nil {
				t.Fatalf("fixture asset %q unreadable: %v", tc.path, err)
			}
			if !bytes.Equal(recorder.Body.Bytes(), want) {
				t.Errorf("served body differs from the fixture asset (index fallback?):\n%s", recorder.Body.String())
			}
		})
	}
}

func TestIndexServedWithoutLongCaching(t *testing.T) {
	handler := newTestSPAHandler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("cache control = %q, want %q", got, "no-cache")
	}
	if !strings.Contains(recorder.Body.String(), testIndexMarker) {
		t.Errorf("index body missing marker:\n%s", recorder.Body.String())
	}
}

func TestDeepSPARouteFallsBackToIndex(t *testing.T) {
	handler := newTestSPAHandler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/libraries/vue-3/sections/12", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	wantType := "text/html; charset=utf-8"
	if got := recorder.Header().Get("Content-Type"); got != wantType {
		t.Errorf("content type = %q, want %q", got, wantType)
	}
	if !strings.Contains(recorder.Body.String(), testIndexMarker) {
		t.Errorf("deep-route fallback should serve the index:\n%s", recorder.Body.String())
	}
}

// The SPA is self-contained by design: no CDN script, stylesheet, or font
// URLs may leak in, or offline serving breaks.
func TestEmbeddedIndexStaysSameOrigin(t *testing.T) {
	recorder := request(t, newTestServer(), httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	if strings.Contains(body, `src="http`) || strings.Contains(body, `href="http`) {
		t.Errorf("embedded index references external origins:\n%s", body)
	}
}
