# Proposal

## Why

AI agents (local LLMs, cloud LLMs, IDE assistants) need accurate, up-to-date library documentation at their fingertips. Today, they either hallucinate API details, rely on stale training data, or depend on cloud embedding services and external APIs that raise privacy, cost, and offline-use concerns. There is no single self-contained binary that bundles a local documentation store, a full-text search engine, an MCP server, and a management UI — all running 100% offline with zero external dependencies.

`docs-library-mcp` fills that gap: a single static Go binary embeds a SQLite + FTS5 documentation database, a Model Context Protocol server (Streamable HTTP and stdio transports), a CLI management toolset, and a Vue 3 + Tailwind CSS v4 single-page application for full CRUD control — all behind one configurable port.

## What Changes

This is a greenfield project. Everything is new:

- **Single static binary** compiled with `CGO_ENABLED=0` using the pure-Go `modernc.org/sqlite` driver for easy cross-compilation.
- **SQLite + FTS5 storage engine** with `libraries`, `sections`, and `sections_fts` tables; ordered sections with parent/child hierarchy; per-library and per-section `is_active` soft-switch; BM25-ranked full-text search honoring active flags.
- **Single-file Markdown ingestion** (`import`/`export`/`verify`): YAML frontmatter metadata, heading-based chunking that ignores headings inside fenced code blocks, breadcrumb path construction, code-block integrity guarantees, and dry-run validation statistics.
- **MCP server** with two tools (`search_libraries`, `query_docs`) over Streamable HTTP transport at `/mcp` and an optional `stdio` subcommand; compact output budgets (`max_chars`) tuned for small-context local models.
- **CLI** built on `cobra` with exhaustive `--help` at every level: `serve`, `stdio`, `verify`, `import`, `export`, `lib`, `section`, `version` — designed for both humans and AI agents that discover commands through `--help`.
- **REST API** at `/api/*` powering the SPA: library CRUD, section CRUD, bulk import/verify, search playground.
- **Embedded SPA** at `/` (Vue 3 Composition API + Tailwind CSS v4) with Lucide icon set (no emoji), app-like UX, drag-and-drop ordering, markdown live-preview, search sandbox.
- **Linux distribution**: XDG Base Directory compliance, user-level systemd unit by default, `install.sh` / `uninstall.sh` scripts, self-update via `upgrade` command, GitHub Actions release pipeline building `linux-amd64` and `linux-arm64` (optionally Darwin) binaries with SHA256 checksums.

## Capabilities

### New Capabilities

- `storage-and-search`: SQLite + FTS5 schema, section hierarchy, soft activation/deactivation, BM25 search scoped to active libraries and sections.
- `markdown-ingestion`: single-file Markdown import/export format with YAML frontmatter, code-block-safe heading chunking, `verify` dry-run validation, and round-trip export.
- `mcp-server`: Streamable HTTP MCP endpoint (`/mcp`) and stdio transport, `search_libraries` and `query_docs` tools with `max_chars` budgeting.
- `cli-management`: full `cobra`-based CLI command tree with structured `--help`, JSON output flags, AI-agent discoverability, and self-update via `upgrade` command.
- `web-ui-and-api`: REST API at `/api/*` and embedded Vue 3 + Tailwind CSS v4 SPA at `/` with Lucide icons, library/section management, bulk import, and search sandbox.
- `distribution-and-ops`: XDG Base Directory layout, systemd user unit, `install.sh`/`uninstall.sh`, self-update via `upgrade` command, GitHub Actions cross-compile release workflow.

### Modified Capabilities

_None — this is the initial project creation._

## Impact

- **New codebase**: Go backend (`cmd/`, `internal/`), Vue 3 frontend (`web/`), embedded assets via `go:embed`.
- **New dependencies**: `modernc.org/sqlite`, `spf13/cobra`, Vue 3, Tailwind CSS v4, Vite, `lucide-vue-next`, and related frontend tooling.
- **No external network calls**: 100% offline — no telemetry, no cloud embeddings, no external APIs at runtime.
- **System integration**: systemd user/system units, XDG directories, shell installer scripts.
- **CI/CD**: GitHub Actions workflow triggered by `v*` tags.
- **Repository**: public GitHub repo at `https://github.com/risubrevis/docs-library-mcp`; all documentation and spec artifacts in English.
