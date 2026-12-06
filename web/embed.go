// Package web exposes the compiled SPA (web/dist) for embedding into the
// single static binary.
//
// The //go:embed directive can only reference paths inside the package
// directory, which is why this declaration lives next to web/dist instead
// of in internal/server (design D3).
package web

import "embed"

// Dist holds every build artifact of web/dist. The "all:" prefix keeps
// filenames that a plain "dist" pattern would drop, such as those starting
// with "." or "_".
//
//go:embed all:dist
var Dist embed.FS
