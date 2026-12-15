# docs-library-mcp

A 100% offline local documentation server implementing the [Model Context Protocol (MCP)](https://modelcontextprotocol.io/). It bundles a SQLite + FTS5 full-text search engine, a CLI management toolset, an MCP server (Streamable HTTP + stdio), and an embedded Vue 3 + Tailwind CSS v4 single-page application into a single static Go binary — no external dependencies, no cloud APIs, no telemetry.

Designed for local and cloud LLMs that need accurate, up-to-date library documentation without hallucinating or relying on stale training data.

## Screenshots

The Web UI is a dark, desktop-first single-page application — app-like shell with a collapsible sidebar, keyboard shortcuts, and a command palette. More page shots live in [`screenshots/`](screenshots/).

![Docs Library — dashboard with the library catalog, tag filters, drag-and-drop reordering, and 20-per-page pagination](screenshots/home-dark.png)

## Features

- **Single static binary** — Go + `modernc.org/sqlite` (pure-Go, CGO-free cross-compilation). The SPA is embedded via `go:embed`.
- **SQLite + FTS5 search** — BM25-ranked full-text search over documentation sections, scoped to active libraries and sections.
- **MCP server** — Two tools (`search_libraries`, `query_docs`) over Streamable HTTP at `/mcp` and optional stdio transport. Compact output budgets tuned for small-context local models.
- **CLI** — `cobra`-based with exhaustive `--help` at every level: `serve`, `stdio`, `verify`, `import`, `export`, `lib`, `section`, `version`, `upgrade`. Designed for both humans and AI agents.
- **Web-View SPA** — Vue 3 + Tailwind CSS v4 with [Lucide](https://lucide.dev) icons (no emoji). App-like UX with library/section CRUD, drag-and-drop ordering, markdown live-preview, bulk import with pre-save verification, and a search playground.
- **Single-file Markdown import** — YAML frontmatter + heading-based chunking that ignores headings inside fenced code blocks. `verify` before `import`, round-trip `export`.
- **XDG-compliant configuration** — one optional `config.yaml` plus environment variables, resolved in a strict order: flags > environment > config file > built-in defaults.

## Quick Start

### Install (Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/risubrevis/docs-library-mcp/main/install.sh | bash
```

The install script:

- resolves the latest GitHub Release and downloads the binary matching `uname -m` (amd64/arm64), verifying it against the published SHA256 checksums;
- installs it user-level to `~/.local/bin` (pass the script's `--system` flag for `/usr/local/bin` and a system-wide service);
- installs a user systemd unit, enables and starts the service, and prints the service status, the web UI URL, and the MCP client configuration snippet.

The Web UI is available at `http://127.0.0.1:8765`. On headless hosts without a login session, run `sudo loginctl enable-linger $USER` so the user service keeps running (see [Systemd](#systemd)).

### Build from Source

```bash
# Build frontend
cd web && npm ci && npm run build && cd ..

# Build binary (embeds frontend)
go build -o docs-library-mcp ./cmd/docs-library-mcp
```

### Import a Sample Library

Create a small documentation file, validate it, and import it:

````bash
cat > ~/sample-library.md <<'EOF'
---
name: Vue.js
version: "3.5"
description: Core concepts of the Vue.js framework
tags: [javascript, frontend, vue]
---

# Overview

Vue.js is a progressive JavaScript framework for building user interfaces.
Every heading below becomes an independently searchable section.

## Getting Started

Create a project:

```bash
npm create vue@latest my-app
```

### Configuration

Heading-like lines inside fenced code blocks never split sections:

```yaml
# this comment is section content, not a heading:
editor:
  tab_size: 2
```
EOF
````

```bash
docs-library-mcp verify ~/sample-library.md    # dry-run validation, no database writes
docs-library-mcp import ~/sample-library.md    # stores the library atomically (id: vue-js-3-5)
docs-library-mcp lib list                      # confirm it is stored and active
```

### Start the Server

```bash
docs-library-mcp serve
```

```
docs-library-mcp serving on 127.0.0.1:8765
Web UI at http://127.0.0.1:8765/
Server log at /home/you/.local/state/docs-library-mcp/server.log
```

- `http://127.0.0.1:8765/` — embedded web reader (SPA)
- `http://127.0.0.1:8765/mcp` — MCP Streamable HTTP endpoint
- `docs-library-mcp stdio` — same MCP tools over stdin/stdout for editor plugins; no network port involved

The listener binds to loopback by default and the server exposes no authentication, so avoid passing a non-loopback `--addr` on shared machines.

### MCP Client Configuration

Add the server to your MCP client configuration (Claude Desktop, Cursor, Zed, and most MCP clients):

```json
{
  "mcpServers": {
    "docs-library": {
      "url": "http://127.0.0.1:8765/mcp"
    }
  }
}
```

The server exposes two tools: `search_libraries` (BM25-ranked catalogue search) and `query_docs` (retrieves documentation sections with output budgets sized for small-context local models).

## CLI Reference

`docs-library-mcp --help` and `docs-library-mcp <command> --help` are the authoritative, exhaustive reference — every command documents every flag with examples, so agents can discover the full surface without external docs. This table is only a map:

| Command | Purpose |
| ------- | ------- |
| `serve` | Start the local documentation server (web reader + REST + MCP Streamable HTTP on one port) |
| `stdio` | Serve the same MCP tools over stdin/stdout |
| `verify` | Validate a Markdown documentation file without touching the database |
| `import` | Import a Markdown documentation file in one atomic transaction (`--replace` / `--upsert`) |
| `export` | Export a stored library back to a single Markdown file |
| `lib` | Inspect and manage libraries: `list`, `show`, `update`, `enable`, `disable`, `delete` |
| `section` | Inspect and manage sections: `list`, `enable`, `disable`, `move`, `delete` |
| `version` | Print build metadata and the resolved database, config, and state paths |
| `upgrade` | Self-update the binary from the latest GitHub Release |

## Import/Export Format

Documentation lives in one Markdown file per library: optional YAML frontmatter describes the library, and the heading tree below it defines the searchable sections. `verify` checks a file before import; `export` round-trips stored libraries back into the same shape.

### Frontmatter

```yaml
---
id: vue-js-3-5        # optional; defaults to slugged name + version ("Vue.js" + "3.5" -> vue-js-3-5)
name: Vue.js          # required; a missing name is a validation error
version: "3.5"        # quote numeric versions so "3.5" is not read as a float
description: Core concepts of the Vue.js framework
tags: [javascript, frontend, vue]
active: true          # inactive libraries are excluded from list and search by default
---
```

| Field | Required | Default | Notes |
| ----- | -------- | ------- | ----- |
| `id` | no | slugged `name` + `version` | Unique per database; drives `import` conflict checks and `lib`/`section` commands. |
| `name` | yes | — | Display name; imports fail without it. |
| `version` | no | — | Quote numeric versions (`"3.5"`) to preserve their text form. |
| `description` | no | — | Short catalogue description. |
| `tags` | no | `[]` | YAML list of filter/searchable labels. |
| `active` | no | `true` | `false` imports the library as inactive (search skips it until `lib enable`). |

CLI flags override frontmatter values: `import --id`, `--name`, `--version`, `--description`, `--inactive`.

### Sectioning Rules

- ATX headings (`#` through `######`) split the body into sections; nesting follows heading levels, so `### Configuration` under `## Getting Started` is stored with the breadcrumb `Getting Started > Configuration`.
- Prose before the first heading becomes a level-1 `Overview` section.
- Fenced code blocks are chunk-safe: a fence opens with a run of at least three backticks or tildes (up to three leading spaces of indentation) and closes only with a run of the same marker at least as long. Inside an open fence — headings, `---` lines, everything — is verbatim content, never structure.

### Validation

- **Errors** refuse the import before anything is written: malformed frontmatter, missing `name`, or a fenced block left open at end of file.
- **Warnings** (such as empty sections) are reported but do not block; `verify --strict` promotes them to errors.
- `import` is transactional: either every section lands or the database is unchanged. Importing an id that already exists fails by default; `--replace` deletes the old library and stores the file in its place, `--upsert` updates it to match the file.

### Export

```bash
docs-library-mcp export vue-js-3-5 -o vue.md
```

Export writes sections in display order under identical frontmatter, so an exported file can be re-imported (e.g. `import --upsert`) without surprises.

## Configuration & XDG Paths

Settings resolve in a strict precedence order — later layers override earlier ones:

```
CLI flags  >  environment variables  >  config.yaml  >  built-in defaults
```

| Setting | Built-in default | `config.yaml` key | Environment variable | CLI flag |
| ------- | ---------------- | ----------------- | -------------------- | -------- |
| Listen address | `127.0.0.1:8765` | `addr` | `DOCS_LIBRARY_MCP_ADDR` | `serve --addr` |
| Database file | `<XDG_DATA_HOME>/docs-library-mcp/docs.db` | `db_path` | `DOCS_LIBRARY_MCP_DB` | `serve --db`, `stdio --db`, and every data command |
| Config file | `<XDG_CONFIG_HOME>/docs-library-mcp/config.yaml` | — | — | — |
| Server log | `<XDG_STATE_HOME>/docs-library-mcp/server.log` | — | — | — |

The XDG roots default to `~/.local/share`, `~/.config`, and `~/.local/state`; exporting `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, or `XDG_STATE_HOME` relocates everything beneath them (see the XDG Base Directory Specification). Application directories are created on first use with private modes (0750 directories, 0600 log file), so no manual setup is required.

Example `~/.config/docs-library-mcp/config.yaml`:

```yaml
addr: "127.0.0.1:9000"
db_path: "/srv/docs/docs.db"
```

The same values via the environment, taking precedence over the file:

```bash
DOCS_LIBRARY_MCP_ADDR=127.0.0.1:9000 DOCS_LIBRARY_MCP_DB=/srv/docs/docs.db docs-library-mcp serve
```

`docs-library-mcp version` prints the resolved paths for the current environment.

## Systemd

The install script ships a user-level unit at `~/.config/systemd/user/docs-library-mcp.service`:

```bash
systemctl --user status docs-library-mcp
journalctl --user -u docs-library-mcp -f                    # stdout/stderr of the unit
tail -f ~/.local/state/docs-library-mcp/server.log          # request log in the state dir
systemctl --user restart docs-library-mcp
```

Headless servers end user sessions when nobody is logged in, which stops user services. Enable linger once so your unit keeps running:

```bash
sudo loginctl enable-linger $USER
```

Running from source instead? A minimal user unit:

```ini
# ~/.config/systemd/user/docs-library-mcp.service
[Unit]
Description=docs-library-mcp offline documentation server

[Service]
ExecStart=%h/.local/bin/docs-library-mcp serve
Restart=on-failure

[Install]
WantedBy=default.target
```

Then reload and start:

```bash
systemctl --user daemon-reload
systemctl --user enable --now docs-library-mcp
```

## Offline Guarantees

The runtime is fully offline:

- **No external API calls.** Server, web reader, CLI, and both MCP transports touch only local files and the loopback interface at runtime.
- **No telemetry.** Nothing is collected, counted, or reported anywhere.
- **No cloud embeddings.** Search is BM25 computed locally by SQLite FTS5 over your imported files.
- **Self-contained assets.** The SPA, icons, and fonts are embedded in the binary — no CDN requests from the web reader.

The network is used in exactly two places, both explicit user actions: obtaining the binary via the install script, and running `docs-library-mcp upgrade`, which contacts GitHub Releases only when you invoke it. Downloads are SHA256-verified against the published `checksums.txt`; nothing is uploaded.

## Upgrade

`docs-library-mcp upgrade` keeps a binary installed by the install script current:

```bash
docs-library-mcp upgrade --check    # report whether a newer release exists; changes nothing
docs-library-mcp upgrade            # download, verify, and atomically replace the binary
docs-library-mcp upgrade --restart  # additionally restart the systemd service when one is active
```

The command detects the CPU architecture (amd64/arm64), downloads the matching release and its `checksums.txt`, verifies the SHA256 digest, and replaces the binary atomically — a failed verification or download leaves the current installation untouched.

## Documentation

- [OpenSpec change: init-docs-library-mcp](openspec/changes/init-docs-library-mcp/) — full design and specification.
- `docs-library-mcp --help` — CLI usage.

## License

MIT
