package server

import (
	"io/fs"
	"net/http"
	"strings"
	"testing"
)

// Regression matrix — the web-ui-and-api spec's SPA-serving scenarios, which
// the server package owns
// (openspec/changes/init-docs-library-mcp/specs/web-ui-and-api/spec.md).
//
// The complete REST API regression matrix lives in
// internal/api/regression_test.go; scenarios 30-32 below complete it. The
// smoke tests (spa_test.go, spa_smoke_test.go) cover the same behaviors in
// more depth; these are the scenario-named contract checks.
//
// 30. Serve the application root → TestRegression_SPARootServesWebUI
// 31. SPA route fallback         → TestRegression_SPARouteFallbackServesIndex
// 32. Fully local assets         → TestRegression_SPAAssetsFullyLocal

// Scenario 30: WHEN a browser opens the server root URL, THEN the web UI
// loads as the embedded index document.
func TestRegression_SPARootServesWebUI(t *testing.T) {
	recorder := smokeGet(t, "/")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	assertContentType(t, recorder, "text/html; charset=utf-8")
	body := recorder.Body.String()
	if !strings.Contains(body, embeddedIndexMarker) || !strings.Contains(body, spaPlaceholderMarker) {
		t.Errorf("root response is not the web UI index:\n%s", body)
	}
}

// Scenario 31: WHEN a browser requests an application route with no API or
// file match, THEN the index document is served, never a 404.
func TestRegression_SPARouteFallbackServesIndex(t *testing.T) {
	recorder := smokeGet(t, "/libraries/vue-3/sections/12")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (fallback must not answer 404)", recorder.Code, http.StatusOK)
	}
	assertContentType(t, recorder, "text/html; charset=utf-8")
	assertCacheControl(t, recorder, "no-cache")
	assertServesEmbeddedAsset(t, recorder, indexAsset)
}

// Scenario 32: WHEN the web UI loads with no internet connectivity, THEN
// every asset it references is served by the application itself: no external
// origins, and every reference resolves to a local response.
func TestRegression_SPAAssetsFullyLocal(t *testing.T) {
	index := smokeGet(t, "/")
	if index.Code != http.StatusOK {
		t.Fatalf("GET /: status = %d, want %d", index.Code, http.StatusOK)
	}

	refs := indexReferences(index.Body.String())
	if len(refs) == 0 {
		t.Fatal("index carries no asset references to verify")
	}
	for _, ref := range refs {
		if isExternalReference(ref) {
			t.Errorf("index references the external origin %q; the UI must be fully local", ref)
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(ref, "/"), "./")
		if _, err := fs.ReadFile(smokeAssets(t), name); err != nil {
			t.Errorf("index references %q, which the app does not serve: %v", ref, err)
			continue
		}
		if served := smokeGet(t, "/"+name); served.Code != http.StatusOK {
			t.Errorf("GET /%s: status = %d, want the asset served by the app", name, served.Code)
		}
	}
}
