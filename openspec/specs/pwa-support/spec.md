# pwa-support Specification

## Purpose

Turns the embedded web UI into an installable Progressive Web App with offline caching, an app icon, and a web manifest, so users can install it as a desktop or mobile application and load the SPA shell without a network connection.

## Requirements

### Requirement: Web app manifest is served
The server MUST serve a web app manifest at the path referenced by the SPA index document, with the correct MIME type, containing the application name, short name, description, theme color, and at least two icon entries (192x192 and 512x512).

#### Scenario: Manifest is served with correct MIME type
- **WHEN** a client requests the manifest path referenced by the SPA index
- **THEN** the server responds with HTTP 200 and `Content-Type: application/manifest+json`

#### Scenario: Manifest contains required PWA fields
- **WHEN** the manifest is parsed
- **THEN** it contains `name`, `short_name`, `description`, `theme_color`, and at least two icon entries with sizes 192x192 and 512x512

### Requirement: Service worker is served and registered
The server MUST serve the service worker script at the path referenced by the SPA registration code, with the correct MIME type, so the browser can register it for offline caching.

#### Scenario: Service worker script is served
- **WHEN** a client requests the service worker script path
- **THEN** the server responds with HTTP 200 and a JavaScript MIME type

#### Scenario: Service worker is not treated as SPA fallback
- **WHEN** a client requests the service worker script path
- **THEN** the server serves the actual script file, not the SPA index document

### Requirement: App icons are served at correct sizes
The server MUST serve app icon files at the paths referenced by the manifest and the SPA index document, with the correct MIME types for each format (PNG, SVG).

#### Scenario: PNG icon is served with correct MIME type
- **WHEN** a client requests a PNG icon path referenced by the manifest
- **THEN** the server responds with HTTP 200 and `Content-Type: image/png`

#### Scenario: SVG icon is served with correct MIME type
- **WHEN** a client requests the SVG icon path referenced by the index document
- **THEN** the server responds with HTTP 200 and `Content-Type: image/svg+xml`

### Requirement: SPA index references manifest, icons, and theme color
The SPA index document MUST reference the web manifest, at least one icon, the apple-touch-icon, and the theme-color meta tag, so the browser can offer PWA installation.

#### Scenario: Index links to manifest
- **WHEN** the SPA index document is served
- **THEN** it contains a `<link rel="manifest">` tag pointing to the manifest path

#### Scenario: Index declares theme color
- **WHEN** the SPA index document is served
- **THEN** it contains a `<meta name="theme-color">` tag with the application theme color

### Requirement: PWA assets are tracked in the repository
The PWA icon and manifest source assets MUST be committed to the repository so that CI builds embed them via `go:embed`, and the built binary serves them without a separate frontend download.

#### Scenario: Icons are present in the embedded filesystem
- **WHEN** the binary is built from a clean checkout
- **THEN** the embedded `web/dist/` contains the PWA icon files alongside the SPA assets
