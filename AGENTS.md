# docs-library-mcp — Agent Guide

## Project Overview

`docs-library-mcp` is a 100% offline local documentation server implementing the Model Context Protocol (MCP). It bundles a SQLite + FTS5 search engine, a CLI management toolset, an MCP server (Streamable HTTP + stdio), and an embedded Vue 3 + Tailwind CSS v4 SPA into a single static Go binary.

- **Repository:** https://github.com/risubrevis/docs-library-mcp
- **Language:** All documentation, code comments, commit messages, and OpenSpec artifacts MUST be in English.
- **Spec-Driven Development:** This project uses [OpenSpec](https://github.com/openspec-dev/openspec). Planning artifacts live in `openspec/`. See `openspec/changes/` for in-flight changes and `openspec/specs/` for archived specs.

## Tech Stack

| Layer    | Technology                                                        |
| -------- | ----------------------------------------------------------------- |
| Backend  | Go (latest stable), `CGO_ENABLED=0`, `modernc.org/sqlite`         |
| CLI      | `spf13/cobra`                                                     |
| Frontend | Vue 3 (Composition API, `<script setup>`), Tailwind CSS v4, Vite  |
| Icons    | `lucide-vue-next` — **NO emoji icons anywhere in the SPA**        |
| Storage  | SQLite + FTS5 (BM25 ranking)                                      |
| Embed    | `go:embed` for SPA static assets                                  |

## Project Layout

```
cmd/docs-library-mcp/   # Entry point
internal/storage/       # SQLite + FTS5 layer
internal/parser/        # Markdown parser (code-block-safe chunking)
internal/mcp/           # MCP server (Streamable HTTP + stdio)
internal/api/           # REST API handlers (/api/*)
internal/cli/           # Cobra command tree
internal/config/       # XDG paths, config.yaml + env override resolution
web/                    # Vue 3 SPA source
web/dist/               # Built SPA (embedded via go:embed)
```

## Key Conventions

- **Offline-only:** No external API calls, no telemetry, no cloud embeddings at runtime.
- **Single binary:** Everything compiles into one static binary. The SPA is embedded.
- **App-like UI:** The SPA must feel like a native app, not a website. Use Lucide icons, not emoji.
- **XDG-compliant:** Respect `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` with correct defaults.
- **AI-agent friendly CLI:** Every command and subcommand has exhaustive `--help`. Agents discover commands via `--help`.

## Configuration & Runtime State

- **Precedence:** CLI flags > `DOCS_LIBRARY_MCP_*` environment variables (`DOCS_LIBRARY_MCP_ADDR`, `DOCS_LIBRARY_MCP_DB`) > `config.yaml` (snake_case keys: `addr`, `db_path`) > built-in XDG defaults. `internal/config.Load()` resolves everything up to the environment; CLI commands apply their flags on top of its result.
- **Runtime state:** `serve` writes request logs to `<XDG_STATE_HOME>/docs-library-mcp/server.log` (append-only, mode 0600); application directories materialise with mode 0750 on first use.
- **Self-update:** the `upgrade` command pulls the latest GitHub Release (architecture-matched binary, SHA256-verified, atomically replaced). It is the only intentional network use in the project.

## OpenSpec Workflow

1. **Propose:** `openspec new change <name>` → create proposal, specs, design, tasks.
2. **Apply:** Implement tasks from `tasks.md`. Use the `/openspec-apply-change` skill.
3. **Archive:** When implementation is complete, use the `/openspec-archive-change` skill.

## Build & Test

```bash
# Frontend
cd web && npm ci && npm run build

# Backend (embeds web/dist via go:embed)
go build -o docs-library-mcp ./cmd/docs-library-mcp

# Run
./docs-library-mcp serve
```
