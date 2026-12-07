# Tasks

## 1. PWA setup and manifest

- [x] 1.1 Install `vite-plugin-pwa` and configure in `vite.config.ts` with manifest (name, short_name, description, theme_color, icons), `registerType: 'autoUpdate'`, and `includeAssets` for favicon files. Generate service worker for offline caching. Verify: `cd web && npm run build` produces `web/dist/manifest.webmanifest`, `web/dist/service-worker.js`, and `web/dist/registerSW.js` alongside the existing SPA assets; `npm run lint` passes. (Note: the generateSW strategy emits the worker as `sw.js`, not `service-worker.js`.)
- [x] 1.2 Place app icons in `web/public/` (already created: `icon.svg`, `pwa-192x192.png`, `pwa-512x512.png`, `apple-touch-icon.png`, `favicon-32.png`, `favicon-16.png`). Wire them into the manifest `icons` array and `includeAssets`. Update `web/index.html` to reference favicon and apple-touch-icon. Verify: icons appear in built `web/dist/` and are served by the Go server with correct MIME types.
- [x] 1.3 Update `internal/server/spa.go` to serve PWA files from the embedded FS: `manifest.webmanifest` (`Content-Type: application/manifest+json`), `service-worker.js` (`Content-Type: application/javascript`), `registerSW.js`, and all icon files from `web/public/` (PNG with `image/png`, SVG with `image/svg+xml`). These must NOT fall through to the SPA index fallback — they are real files, not SPA routes. Verify: httptest — `GET /manifest.webmanifest` returns 200 with correct MIME, `GET /sw.js` or `GET /service-worker.js` returns 200, `GET /pwa-192x192.png` returns 200 with `image/png`, unknown SPA routes still fall back to index.
- [x] 1.4 Update `web/index.html` to include `<link rel="manifest" href="/manifest.webmanifest">`, `<link rel="icon" href="/icon.svg">`, `<link rel="apple-touch-icon" href="/apple-touch-icon.png">`, and `<meta name="theme-color" content="#4f46e5">`. Verify: built index.html references manifest and icons; Go server serves them correctly. (Note: the manifest link is injected by vite-plugin-pwa at build time — a hand-written one would be duplicated.)
- [x] 1.5 Update `.gitignore` to track PWA icon assets in `web/public/` (they must be committed for CI builds to embed them). Verify: `git status` shows `web/public/` files as tracked, not ignored.

## 2. PWA spec and validation

- [x] 2.1 Create `specs/pwa-support/spec.md` with requirements for: manifest served at correct path with correct MIME type, service worker registered and served, app icons served at correct sizes with correct MIME types, PWA installable (manifest has required fields), offline caching works (service worker caches SPA shell). Each requirement has at least one `#### Scenario:` with GIVEN/WHEN/THEN. Verify: `openspec validate add-pwa-support --strict` passes.

## Workflow follow-up

- Archive the change after implementation and verification are complete.
