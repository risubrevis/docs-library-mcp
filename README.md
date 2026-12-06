# docs-library-mcp

A 100% offline local documentation server implementing the [Model Context Protocol (MCP)](https://modelcontextprotocol.io/). It bundles a SQLite + FTS5 full-text search engine, a CLI management toolset, an MCP server (Streamable HTTP + stdio), and an embedded Vue 3 + Tailwind CSS v4 single-page application into a single static Go binary — no external dependencies, no cloud APIs, no telemetry.

Designed for local and cloud LLMs that need accurate, up-to-date library documentation without hallucinating or relying on stale training data.

## Features

- **Single static binary** — Go + `modernc.org/sqlite` (pure-Go, CGO-free cross-compilation). The SPA is embedded via `go:embed`.
- **SQLite + FTS5 search** — BM25-ranked full-text search over documentation sections, scoped to active libraries and sections.
- **MCP server** — Two tools (`search_libraries`, `query_docs`) over Streamable HTTP at `/mcp` and optional stdio transport. Compact output budgets tuned for small-context local models.
- **CLI** — `cobra`-based with exhaustive `--help` at every level: `serve`, `stdio`, `verify`, `import`, `export`, `lib`, `section`, `version`. Designed for both humans and AI agents.
- **Web-View SPA** — Vue 3 + Tailwind CSS v4 with [Lucide](https://lucide.dev) icons (no emoji). App-like UX with library/section CRUD, drag-and-drop ordering, markdown live-preview, bulk import with pre-save verification, and a search playground.
- **Single-file Markdown import** — YAML frontmatter + heading-based chunking that ignores headings inside fenced code blocks. `verify` before `import`, round-trip `export`.

## Quick Start

### Install (Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/risubrevis/docs-library-mcp/main/install.sh | bash
```

This installs the binary to `~/.local/bin/`, sets up a user-level systemd service, and starts it. The Web UI is available at `http://127.0.0.1:8765`.

### Build from Source

```bash
# Build frontend
cd web && npm ci && npm run build && cd ..

# Build binary (embeds frontend)
go build -o docs-library-mcp ./cmd/docs-library-mcp

# Import documentation
./docs-library-mcp import docs/vue-3.md

# Start the server
./docs-library-mcp serve
```

### MCP Client Configuration

Add to your MCP client config (e.g. Claude Desktop, Cursor, Zed):

```json
{
  "mcpServers": {
    "docs-library": {
      "url": "http://127.0.0.1:8765/mcp"
    }
  }
}
```

## Documentation

- [OpenSpec change: init-docs-library-mcp](openspec/changes/init-docs-library-mcp/) — full design and specification.
- `docs-library-mcp --help` — CLI usage.

## License

MIT
