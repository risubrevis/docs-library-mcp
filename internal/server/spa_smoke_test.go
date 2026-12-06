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
	if !strings.Contains(recorder.Body.String(), spaPlaceholderMarker) {
		t.Errorf("index body missing placeholder marker:\n%s", recorder.Body.String())
	}
}

// Assets must carry their declared type and the immutable cache policy. The
// text/javascript type is the RFC 9239 name for application/javascript.
func TestSmokePlaceholderAssetsServeWithDeclaredTypes(t *testing.T) {
	const assetCache = "public, max-age=31536000, immutable"

	cases := []struct {
		path        string
		contentType string
	}{
		{"/style.css", "text/css; charset=utf-8"},
		{"/app.js", "text/javascript; charset=utf-8"},
		{"/favicon.svg", "image/svg+xml"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			recorder := smokeGet(t, tc.path)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			assertContentType(t, recorder, tc.contentType)
			assertCacheControl(t, recorder, assetCache)
			assertServesEmbeddedAsset(t, recorder, strings.TrimPrefix(tc.path, "/"))
		})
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
