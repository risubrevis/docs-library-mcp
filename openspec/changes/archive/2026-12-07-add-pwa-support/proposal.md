# Proposal

## Why

The SPA is fully functional but runs only as a web page — it lacks PWA capabilities (installable app icon, offline service worker, manifest). Since the entire product is built around the offline-first principle (100% offline, no external calls), making the web UI a PWA is the natural next step: users can install it as a desktop/mobile app, get an app icon, and the service worker caches the SPA shell so it loads instantly even without the server running.

## What Changes

- Add `vite-plugin-pwa` to the frontend build for zero-config PWA support (manifest generation, service worker, auto-update).
- Create a web app manifest with app metadata, theme colors, and icons (192x192, 512x512, SVG, apple-touch-icon, favicons).
- Create a custom open-source app icon (SVG-based, indigo book-with-search design matching the project's documentation/library theme).
- Configure the service worker for offline caching of SPA assets.
- Update the Go server to serve PWA files (`manifest.webmanifest`, `service-worker.js`, icon files) from the embedded `web/dist/`.
- Update SPA shell to support PWA install prompt and offline usage.
- Update `.gitignore` to track PWA icon assets in `web/public/`.

## Capabilities

### New Capabilities

- `pwa-support`: Progressive Web App capabilities — manifest, service worker, offline caching, installable app icon.

### Modified Capabilities

- `web-ui-and-api`: The server must serve PWA files (manifest, service worker, icons) from the embedded SPA assets.

## Impact

- **New dependency**: `vite-plugin-pwa` (frontend dev dependency).
- **New assets**: App icons in `web/public/` (SVG, PNG at multiple sizes).
- **Server**: `internal/server/spa.go` must serve PWA files from the embedded FS with correct MIME types.
- **CI**: Frontend build step already handles `web/dist/` — PWA assets are included automatically via `go:embed`.
