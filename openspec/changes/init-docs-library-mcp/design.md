# Design

> Companion to [proposal.md](./proposal.md). This document explains **how** `docs-library-mcp` is built: the architecture, the key technical decisions, their rationale, and the accepted trade-offs. What it does is in the proposal; detailed behavior lives in the per-capability specs.

## Context

`docs-library-mcp` is a **greenfield project** — there is no existing code to preserve (see proposal.md for motivation). The design starts from an empty repository and defines the architecture from scratch.

Hard constraints that shape every decision below:

- **100% offline at runtime.** No telemetry, no cloud embeddings, no external APIs. Everything — database, search, MCP server, UI — is inside binary + local files.
- **Single static Go binary, cross-compiled.** `CGO_ENABLED=0`; artifacts for `linux-amd64` and `linux-arm64` (optionally Darwin) must be buildable in CI without per-target toolchains.
- **Small-context local models are first-class clients.** MCP tool outputs must fit tight budgets (default 6 000 chars) and be self-explanatory without human guidance.
- **One process, one port, one data file.** Default `127.0.0.1:8765` serves the SPA `/`, REST `/api/*`, and MCP `/mcp`; state lives in one SQLite database.
- **Linux-first, user-level ops.** XDG Base Directory layout; systemd *user* unit is the default service mode; no `sudo` required for the default install.
- **Repository:** `github.com/risubrevis/docs-library-mcp`; all docs and spec artifacts in English.

## Goals / Non-Goals

**Goals (design-level boundaries):**

- One **transport-agnostic service core** (libraries, sections, search, import/export) shared verbatim by MCP, REST, and CLI — one implementation, three consistent surfaces.
- **Deterministic ingestion:** the same `.md` file always parses into the same section tree; fenced code blocks are never split; export round-trips import.
- **Agent-first ergonomics:** exhaustive `--help`, stable exit codes, `--json` output flags, and MCP errors that *tell the model what to do next* (e.g., "call `search_libraries`").
- **Zero C toolchain** anywhere in the build, test, or release pipeline.
- **Future-proof storage:** schema versioned from day one (`PRAGMA user_version` + sequential migrations) so later changes don't require DB wipes.
- Predictable resource profile: binary ≲ 25 MB, default RSS well under 100 MB, import of a multi-MB monolith completes in seconds.

**Non-Goals (explicitly out of design scope for v1):**

- No authentication/authorization, multi-tenancy, or TLS — the server binds to loopback by default; hardened exposure is a future opt-in.
- No embeddings, vector search, or semantic ranking — FTS5 BM25 only.
- No remote sync, replication, or multiple concurrent databases per process.
- No file-watching/auto-reload daemons; imports are explicit command/API calls.
- No Windows support (XDG + systemd are Linux-centric); Darwin is build-only, no service integration.
- No MCP resources, prompts, sampling, or completions — tools only.
- No multi-user concurrent editing semantics beyond SQLite's single-writer discipline.

## Architecture Overview

The system is a layered monolith. All client transports are thin adapters over the same service core; the SPA is embedded into the same binary at build time.

```mermaid
graph TD
    LLM[LLM / IDE agent] --> MCPX[internal/mcp · Streamable HTTP /mcp · stdio]
    BROWSER[Browser · embedded SPA Vue 3] --> APIX[internal/api · REST /api/*]
    OPERATOR[Operator / scripts] --> CLIX[internal/cli · cobra commands]
    MCPX --> CORE[internal/core services · libraries · sections · search · import/export]
    APIX --> CORE
    CLIX --> CORE
    CORE --> PARSER[internal/parser · front matter · code-block-safe chunking]
    CORE --> STORE[internal/storage · SQLite FTS5 repos · triggers · migrations]
    STORE --> DB[(docs.db · WAL)]
```

Package layout (single Go module, `internal/` for everything except the entry point):

| Path | Responsibility |
| --- | --- |
| `cmd/docs-library-mcp/` | `main`: parses config, wires storage → core → transports, selects serve/stdio mode |
| `internal/storage/` | SQLite connection, pragmas, schema migrations, repositories (libraries, sections, FTS search), trigger DDL |
| `internal/parser/` | YAML front matter, heading-tree parser (code-block aware), verifier, exporter |
| `internal/core/` | Transport-agnostic services: `LibraryService`, `SectionService`, `SearchService`, `ImportService`, `ExportService`; domain types; error taxonomy |
| `internal/mcp/` | JSON-RPC framing, tool handlers, Streamable HTTP endpoint, stdio transport |
| `internal/api/` | REST handlers for the SPA |
| `internal/cli/` | Cobra command tree (thin wrappers over core) |
| `internal/config/` | `config.yaml` loading, flag/env/file precedence |
| `internal/server/` | Single-port `net/http` mux, logging middleware, SPA fallback, embedded FS |
| `web/` → `web/dist/` | Vue 3 + Tailwind CSS v4 source; Vite build output embedded via `go:embed` |

**Key rule:** transports never touch SQL or parse markdown themselves. CLI, REST, and MCP handlers call the same `internal/core` methods, so behavior (activation filtering, budgeting, validation) cannot drift between surfaces.

## Decisions

Summary of the decisions, detailed in the subsections:

| # | Decision | One-line rationale |
| --- | --- | --- |
| D1 | Layered core shared by all transports | No behavior drift between MCP/REST/CLI |
| D2 | Go + `CGO_ENABLED=0` + `modernc.org/sqlite` | Cross-compilation with zero C toolchain |
| D3 | Single binary, SPA via `go:embed` | Zero deployment friction; one artifact |
| D4 | SQLite WAL + pragmas + serialized writes | Safe concurrent readers, atomic imports |
| D5 | FTS5 + BM25, trigger-synced, `unicode61` | Built-in relevance ranking, no extra engine |
| D6 | Hand-rolled line-based Markdown chunker + `yaml.v3` | Exact control over chunk boundaries and code blocks |
| D7 | Two MCP tools with char-budget output | Sized for small-context local models |
| D8 | MCP Streamable HTTP + stdio reusing handlers | Modern transport; broad client compatibility |
| D9 | Cobra CLI with agent-discoverable conventions | AI agents find commands via `--help` |
| D10 | Stdlib `net/http` mux, one port, loopback default | No router dep; safe-by-default exposure |
| D11 | Vue 3 + Tailwind CSS v4 + Vite + Lucide (no emoji) | Modern app-like SPA, small bundle |
| D12 | XDG + user-level systemd + plain GH Actions release | No-sudo ops; transparent CI |
| D13 | `PRAGMA user_version` sequential migrations | Wipe-free schema evolution |

### D1 — Transport-agnostic service core

**Decision.** All business logic lives in `internal/core` services operating on domain types. `internal/mcp`, `internal/api`, and `internal/cli` are adapters that map wire formats to service calls and format results.

**Rationale.** The same operations (list active libraries, query docs with budget, verify a file, toggle a section) are needed by three surfaces with different framing. Implementing each once eliminates drift — e.g., the "active libraries only" filter used by `search_libraries`-style MCP queries is by construction identical to `GET /api/libraries` and `lib list`.

**Alternatives considered.**
- *Per-transport handlers with shared helpers* — rejected: drift is the historical failure mode (e.g., CLI filters differently than REST); the adapter pattern makes divergence structurally impossible.
- *Hexagonal/ports-and-events with plugin registry* — overkill for a single-binary tool; rejected for complexity.

**Consequences.** Service methods must return rich, transport-neutral errors (typed error taxonomy in `internal/core`), which each adapter maps to JSON-RPC errors, HTTP statuses, or CLI exit codes.

### D2 — Pure-Go SQLite: `modernc.org/sqlite`, `CGO_ENABLED=0`

**Decision.** The Go code is built with `CGO_ENABLED=0` and uses `modernc.org/sqlite` (SQLite transpiled to Go) as the only database driver.

**Rationale.** FTS5 is compiled into the driver build, so BM25 search needs no external engine or extension loading. The decisive benefit is the release pipeline: cross-compiling `linux/amd64`, `linux/arm64` (and optionally `darwin/amd64+arm64`) is a plain `GOOS/GOARCH` matrix with no per-target C cross-toolchains, and users can `go install` from source without gcc.

**Alternatives considered.**
- *`mattn/go-sqlite3` (cgo)* — mature, marginally faster execution and more exotic compile-time knobs, but requires a C toolchain per target platform and complicates CI and user builds. Rejected: the build friction outweighs the modest performance delta for this workload (small DBs, low QPS, mostly FTS scans and point reads).
- *Other engines (DuckDB, Bleve/Bbolt, Postgres)* — mismatched: DuckDB is OLAP-oriented without mature FTS in this embed model; Bleve adds large indices and no relational queries; Postgres violates the single-binary/offline constraint. Rejected.

**Consequences / Trade-offs.**
- Throughput on heavy write bursts is lower than cgo SQLite; acceptable for the import/export and search workloads here (import is one transaction per file — see D4).
- Driver maturity risk is mitigated by pinning the dependency version and by a CI smoke test that opens an in-memory DB, creates `sections_fts`, and runs a `bm25()` query on every build (guards against accidentally picking a driver build without FTS5).

### D3 — Single binary with `go:embed`-embedded SPA

**Decision.** The Vite production build of the SPA (`web/dist/`) is embedded into the Go binary at compile time via `go:embed` and served by `internal/server`. The binary is the only artifact to install.

**Rationale.** Zero deployment friction: one file, no asset copying, no path configuration; `install.sh` downloads a binary plus checksums and is done. Embedding also keeps the SPA and API version-locked, eliminating "UI newer/older than API" mismatches.

**Alternatives considered.**
- *Ship `web/dist` as a separate directory next to the binary* — rejected: breaks the one-file contract, invites stale-asset bugs, complicates systemd unit paths.
- *Build UI at first start* — requires Node on target, violates offline constraint. Rejected.

**Consequences / Trade-offs.**
- Any SPA change requires a Go rebuild; in development this is bypassed — `vite dev` runs on its own port and proxies `/api` and `/mcp` to the running Go server, so front-end iteration doesn't touch embedding.
- Embedded assets add their weight to the binary (mitigated: Vite minification, Lucide tree-shaking, size budget tracked in CI).

### D4 — SQLite pragmas, WAL, and single-writer discipline

**Decision.** Every connection enables `journal_mode=WAL`, `foreign_keys=ON`, and `busy_timeout=5000`. Writes are short transactions; bulk import performs **all** section replaces/inserts and FTS trigger effects in **one transaction** per file (atomicity: a failed import leaves the DB untouched). The storage layer additionally serializes import/mass-update writes with an in-process mutex to keep long multi-statement operations from interleaving.

**Rationale.** WAL allows the SPA (REST), MCP queries, and CLI reads to proceed concurrently while one writer works — the actual usage pattern. `busy_timeout` absorbs writer contention between API and CLI processes sharing the same DB file. Atomic single-transaction imports make `--replace` semantics safe: a malformed re-import can never destroy the old content.

**Alternatives considered.**
- *Row-by-row autocommit inserts* — rejected: non-atomic, orders of magnitude slower for large imports due to per-statement fsync.
- *Multiple pooled connections with liberal writes* — rejected for v1: risk of `SQLITE_BUSY`/lock-upgrade churn in the pure-Go driver; the mutex + short transactions approach is deterministic. Revisit only under measured load.

### D5 — FTS5 + BM25 with trigger synchronization

**Decision.** Search is a single FTS5 table `sections_fts` indexing `title`, `breadcrumb`, `content` (UNINDEXED: `section_id`, `library_id`), kept in sync by `AFTER INSERT / UPDATE OF content,title,breadcrumb / AFTER DELETE` triggers on `sections`. Queries join `sections` and `libraries` and always filter `libraries.is_active = 1 AND sections.is_active = 1`; ranking is `ORDER BY bm25(sections_fts, w_title, w_breadcrumb, w_content)` with mild column-upweighting of title/breadcrumb over body text.

**Rationale.** FTS5 + BM25 is built into the driver (no extra service or index format), gives quality ranking out of the box, and triggers guarantee index/row consistency even when rows are modified outside core services (e.g., ad-hoc SQL maintenance). Denormalized `breadcrumb` (e.g., `Reactivity > Watchers > watchEffect`) is indexed because it carries strong signal for library-scoped queries without needing recursive CTE evaluation at query time.

**Alternatives considered.**
- *External search engine (Meilisearch, Bleve)* — rejected: extra binary/index, network, sync logic — violates the zero-dependency constraint.
- *App-managed FTS (manual deletes/inserts in service code)* — rejected: one missed path silently corrupts the index; triggers fail closed.
- *`trigram` tokenizer for code-heavy corpora* — viable and kept as a future option, but rejected for v1: it requires ≥3-char queries and larger indices; `unicode61 remove_diacritics 2` fits prose documentation best. Tokenizer is fixed at table creation, so changing it is a documented migration (rebuild `sections_fts`), not a free parameter — see Open Questions.

**Consequences.** Activation toggles don't touch the FTS table (filtering happens at query time), which makes enable/disable instantaneous. bm25 weights are constants in code, tunable later without schema change.

### D6 — Hand-rolled, code-block-aware Markdown chunker; `yaml.v3` front matter

**Decision.** `internal/parser` is a **line-based scanner** (not a general Markdown AST) that: (1) extracts YAML front matter with `gopkg.in/yaml.v3`; (2) walks the body respecting fenced code blocks (` ``` ` and `~~~`, including info-string/indentation forms); (3) opens a new section at each heading `#`–`######` and nests under the active heading stack; (4) accumulates consecutive lines into the current section, so a fenced block is always wholly inside one section; (5) assigns text before the first heading to an "Overview" section. `breadcrumb` is built from the heading stack; `token_estimate = len(content) / 4` (deterministic approximation, advisory only).

**Rationale.** The chunking rules are the product — splitting behavior, code-block safety, and heading-level semantics must be exact and testable, whereas general Markdown AST is irrelevant beyond headings/fences. A small dedicated scanner is ~a few hundred lines, fully under our control, and verifiable with a golden corpus. Fenced blocks are stored verbatim (fences included) so that export reconstruction is trivial and rendering in the SPA works unmodified.

**Alternatives considered.**
- *`goldmark` AST walking* — high-quality parser, but chunk boundaries, code-block suppression of headings, and front-matter conventions would still need custom walkers; the dependency adds an API surface we don't need. Rejected as ingestion engine (it remains a candidate for SPA preview rendering, which is display-only).
- *Regex heading extraction* — insufficient (fence state, setext-ish edge cases, info strings). Rejected.

**Consequences / Trade-offs.** We document and enforce a supported subset: ATX headings `#`–`######`, fenced blocks with backticks/tildes, indented-code blocks treated as plain content. Pathological Markdown (HTML comments, exotic containers) parses as plain text — harmless because sections are opaque chunks for retrieval. Every structural decision is covered by the `verify` command and a golden-file test corpus (see Risks).

### D7 — MCP surface: exactly two tools, budgeted output

**Decision.** The MCP server exposes **`search_libraries`** and **`query_docs`** only — no resources, no prompts. `query_docs(library_id, query, limit=5 (max 10), max_chars=6000)` returns Markdown snippets (`breadcrumb` + `section_id` header lines), ordered by BM25 rank, greedily packed within `max_chars`; an over-budget section is truncated with an explicit truncation marker. Errors are actionable: unknown/inactive `library_id` returns a message instructing the model to call `search_libraries` first.

**Rationale.** Local models with 4–8K effective contexts are the primary clients. A two-step flow (discover → retrieve) minimizes wasted tokens: `search_libraries` answers "what do I have" cheaply (ids, names, versions, `active_sections_count`), then `query_docs` pays the token cost only for retrieved content. Hard `max_chars` budgeting guarantees the response can never blow the context, independent of corpus size.

**Alternatives considered.**
- *One auto-routing "docs" tool* — rejected: forces the model to guess library ids; more failure modes, worse small-model behavior.
- *Fine-grained CRUD tools over MCP* — rejected by scope: management is CLI/REST/SPA territory; MCP stays read-only-and-focused (also a safety property for agent-facing surfaces).

**Consequences.** Budget packing (rank order, truncation marker, `limit` clamping) must be implemented once in `SearchService` and reused by the REST playground `POST /api/search` so the SPA previews exactly what MCP clients receive.

### D8 — MCP transport: Streamable HTTP at `/mcp`; stdio reuses handlers

**Decision.** The MCP endpoint implements the Streamable HTTP profile: `POST /mcp` with `Accept: application/json, text/event-stream`; the server responds `application/json` for simple requests (allowed by the protocol); sessions are tracked via the `Mcp-Session-Id` response header, required on subsequent requests; `DELETE /mcp` (with session id) terminates the session; `GET /mcp` (server-initiated stream) returns `405`, which the spec permits when the server doesn't offer standing streams. The `stdio` mode wraps the identical tool handlers in a JSON-RPC line-framing loop. Implementations cover `initialize`, `tools/list`, `tools/call`, and standard JSON-RPC error codes; protocol version negotiation follows `initialize`.

**Rationale.** Streamable HTTP is the current MCP transport, works with plain HTTP clients (no SSE-only assumptions), and fits single-binary operation. JSON (not SSE) responses keep the server side simple while remaining protocol-compliant; SSE is listed as a future response mode without transport redesign. Session ids enable the standard client lifecycle instead of stateless reinvention. Reusing handlers for stdio means one code path for tool semantics and error contracts.

**Alternatives considered.**
- *Legacy HTTP+SSE transport only* — the deprecated predecessor; rejected (worse client coverage).
- *Stateless HTTP (ignore sessions)* — tempting for simplicity, but some clients expect session semantics; the in-memory session map (id → protocol version, TTL sweep) is cheap. Rejected.
- *Full SSE-first implementation* — deferred; adds bidirectional stream machinery with no v1 consumer.

**Consequences / Trade-offs.** Sessions are in-process memory: restarting the server orphans sessions (clients re-`initialize` — normal behavior, acceptable). `Mcp-Protocol-Version` headers from clients are validated when present.

### D9 — Cobra CLI with agent-discoverable conventions

**Decision.** Every command is built on `spf13/cobra` with exhaustive, example-rich `--help` at root and every subcommand; global `--json` switches to machine-readable output on `verify`, `import`, `lib`, `section`; exit codes are stable: `0` success, `1` operational failure, `2` usage error. Command tree: `serve [--addr] [--db]`, `stdio [--db]`, `verify <file.md> [--strict] [--json]`, `import <file.md> [--id] [--name] [--version] [--description] [--replace|--upsert] [--inactive] [--json]`, `export <library-id> [-o]`, `lib list|show|update|enable|disable|delete [--force]`, `section list|enable|disable|move|delete`, `version`.

**Rationale.** The CLI is a contract for AI agents in constrained environments (no MCP client, no browser): agents discover capabilities by running `--help`. Cobra's generated help is consistent, and its flag validation yields stable usage errors. JSON flags let an agent pipe structured results into further reasoning; stable exit codes let scripts and agents branch without parsing prose.

**Alternatives considered.**
- *Stdlib `flag`* — no subcommand ergonomics, no help generation, inconsistent UX. Rejected.
- *`urfave/cli`* — comparable, weaker help customization conventions. Rejected (`cobra` is the ecosystem default).

**Consequences.** Cobra commands stay thin: parse flags → call `internal/core` → format (text or JSON). No business logic in the CLI layer; text formatting lives in small per-verb renderers.

### D10 — Single port, stdlib router, loopback-by-default, no auth in v1

**Decision.** One `net/http` server (Go ≥ 1.22 enhanced `ServeMux` with method+pattern routing, e.g. `GET /api/libraries/{id}`) multiplexes `/` (SPA + history-mode fallback to `index.html`), `/api/*`, and `/mcp`. Default bind address is `127.0.0.1:8765` (override with `--addr` / config). **No authentication in v1**; the design treats loopback binding as the security boundary, and non-loopback binds are allowed but documented as exposing an unauthenticated API.

**Rationale.** The standard library mux in current Go covers method matching, path wildcards, and trailing-slash rules — a third-party router (chi, gin, echo) would add a dependency without changing this design's shape. Binding to loopback by default makes the product safe out of the box for the stated audience (local LLMs, IDEs) without building an auth system no single-user tool needs.

**Alternatives considered.**
- *chi/gin router* — rejected: nice middleware, but stdlib + two hand-rolled middlewares (logging, panic-recover) is sufficient and dependency-free.
- *Token auth optional from day one* — deferred (Open Questions): adding a `--token` later is additive; building half-used auth now is not.

**Consequences.** `internal/server` owns route registration and SPA fallback; `internal/api` holds only handlers. Any future auth lands as a middleware in `internal/server` without touching handlers.

### D11 — SPA stack: Vue 3 + Tailwind CSS v4 + Vite + Lucide, no emoji

**Decision.** The SPA uses Vue 3 (Composition API, `<script setup>`), Tailwind CSS v4 via the first-party `@tailwindcss/vite` plugin, Vite for build/dev, and `lucide-vue-next` for all icons. **Emoji are banned** in UI copy and controls — enforced by a CI grep over `web/src` (plus code review).

**Rationale.** Vue 3's `<script setup>` is compact and typed-friendly; Tailwind v4 keeps styling colocated and produces a small CSS bundle with no config-file ceremony; Vite gives fast HMR against the proxied Go server (D3). Lucide provides a consistent, monochrome, professional icon set with per-icon tree-shaking. Banning emoji: emoji render inconsistently across platforms/fonts and read as decorative rather than app-like; for a technical management UI, Lucide's uniform stroke icons maintain professional polish and predictability (this also matters for any AI-generated UI copy).

**Alternatives considered.**
- *React/Svelte* — equally viable technically; Vue 3 chosen for smaller bundle, template ergonomics, and the team's stated preference in the spec.
- *Hand-written CSS / component kits (Vuetify, PrimeVue)* — rejected: Tailwind v4 gives the app-like density we need without bundle weight; a full kit fights the custom UX goals.
- *Other icon sets (Heroicons, Tabler)* — fine, but unimportant; Lucide's Vue integration is first-class and its coverage is broad enough.

**Consequences.** Icons are imported individually (`import { Search } from 'lucide-vue-next'`) to preserve tree-shaking; a small ESLint/grep gate keeps emoji out of the codebase.

### D12 — Distribution: XDG, user-level systemd, plain GitHub Actions release

**Decision.**
- **XDG layout:** DB at `${XDG_DATA_HOME:-~/.local/share}/docs-library-mcp/docs.db`; config at `${XDG_CONFIG_HOME:-~/.config}/docs-library-mcp/config.yaml`; both directory trees auto-created with mode `0750` on first run.
- **Config precedence:** CLI flags > environment > `config.yaml` > built-in defaults (`127.0.0.1:8765`, XDG DB path).
- **Service mode:** a **systemd user unit** is the default (`ExecStart=%h/.local/bin/docs-library-mcp serve`, `Restart=on-failure`, `WantedBy=default.target`); `--system` installation is opt-in.
- **`install.sh`:** detects `uname -m` (x86_64 → amd64, aarch64 → arm64), downloads the matching release binary + `checksums.txt` from GitHub Releases, verifies SHA256, installs to `~/.local/bin` (PATH check + hint), writes the user unit, runs `systemctl --user daemon-reload && enable --now`. **`uninstall.sh`:** stops/disables the unit, removes unit + binary, **preserves the DB by default**, `--purge` removes data/config too.
- **Release pipeline:** a transparent GitHub Actions workflow on `v*` tags: build SPA → `CGO_ENABLED=0 GOOS/GOARCH` matrix compile → `sha256sum` → `checksums.txt` → GitHub Release. Version is stamped via `-ldflags "-X main.version=$TAG"`; `version` prints version/commit/date.

**Rationale.** User-level systemd requires no sudo, aligns with XDG, keeps the blast radius of uninstall minimal, and survives without `enable-linger` in normal desktop sessions (a `loginctl enable-linger` hint is printed for headless hosts). A hand-rolled Actions matrix is auditable in one file and avoids learning/maintaining a release tool for a two-target build; the checksum step makes the one-liner install script verifiable.

**Alternatives considered.**
- *System-level install as default* — rejected: needs root, pollutes global paths, harder rollback; kept only as `--system`.
- *goreleaser* — excellent, rejected for v1 (extra config surface for a simple matrix); migrating later is trivial if targets multiply (Darwin, etc.).
- *Flatpak/AppImage/deb packaging* — rejected for v1: maintenance surface with marginal benefit for a single-binary tool; documented manual install covers the rest.

**Consequences / Trade-offs.** On systems without systemd or without a user manager (some WSL/minimal images), service mode degrades to documented manual start; `install.sh` detects the missing `systemctl --user` and prints instructions instead of failing mid-way.

### D13 — Schema versioning and migrations

**Decision.** The SQLite file records `PRAGMA user_version`; migrations are sequential, numbered SQL/Go steps in `internal/storage/migrations`, applied at startup before serving. Version 1 creates `libraries`, `sections`, `sections_fts` (with triggers) exactly per the spec. Migration is idempotent, runs in a transaction, and aborts startup on failure (no half-migrated server).

**Rationale.** Even a v1-only product faces schema drift the moment it ships; baking in migration machinery costs little now and prevents "delete docs.db and re-import all libraries" as the only upgrade path (documentation can be large and manually curated).

**Alternatives considered.**
- *Schema-on-start with no version marker (CREATE IF NOT EXISTS everywhere)* — rejected: cannot express column changes or FTS rebuilds safely.
- *External migration tool* — rejected: dependency for a single-digit-migrations problem.

**Consequences.** The tokenizer change (D5) and any future index-shape change are migrations, not reinstalls; `export` remains a portable escape hatch regardless (Markdown format is the durable export contract).

## Risks / Trade-offs

- **[Risk] `modernc.org/sqlite` FTS5/performance gaps vs. the C library (subtler query-plan differences, slower writes).]** → Mitigation: pin the driver version; CI smoke test proving FTS5+`bm25()` works; performance sanity check (import a multi-MB doc, search latency budget) as a milestone exit criterion; documented escape hatch to `mattn/go-sqlite3` + CGO in the release pipeline if a hard blocker appears.
- **[Risk] Parser edge cases (headings inside fences, nested fences of different characters, missing front matter, huge single headings) produce wrong sections silently.]** → Mitigation: `verify` is the always-available dry run (`--strict` fails on warnings); golden-corpus tests in CI cover the documented supported subset; `import` rejects files whose parse produces zero sections or unbalanced fences; `export` round-trip test validates reconstruction.
- **[Risk] MCP client compatibility (some clients expect SSE-streamed responses or specific session behaviors).]** → Mitigation: implement the spec-compliant subset exactly (POST-only JSON responses permitted, 405 on GET, `Mcp-Session-Id` lifecycle, DELETE termination); test against a reference MCP client (Inspector) plus a stdio harness; stdio remains the universal fallback.
- **[Risk] DB contention when REST (user clicking in SPA), MCP queries, and a large import collide.]** → Mitigation: WAL + `busy_timeout=5000` + short transactions; imports are single-transaction but chunked inserts keep the lock window proportional to size; retry-on-busy at the storage boundary for known-recoverable cases.
- **[Risk] Tokenizer choice (`unicode61`) under-serves code-heavy libraries where tokens like `getUserById` are wanted verbatim.]** → Mitigation: accepted for v1 (BM25 word matching still ranks prose strongly); `max_chars`-budgeted snippets surface code within matched sections; trigram (or both) is a documented future migration via D13 (rebuild `sections_fts`) pending real-corpus measurement — see Open Questions.
- **[Risk] Non-loopback binding exposes an unauthenticated mutating API (SPA + REST can delete libraries).]** → Mitigation: default bind is `127.0.0.1`; `--addr` override prints a prominent warning when binding non-loopback; docs recommend firewall/SSH-tunnel patterns; optional bearer token deferred as a small additive change.
- **[Risk] Embedded SPA growth pushes binary size (budget ≲ 25 MB).]** → Mitigation: Vite minification + Lucide per-icon imports + Tailwind pruning; CI reports `web/dist` and binary sizes per build; if breached, lazy-loading or on-demand asset serving from disk fallback is a designed extension of `internal/server`.
- **[Risk] `token_estimate` (chars/4) is visibly wrong for some languages, eroding trust in counts shown in UI/help.]** → Mitigation: always labeled as an *estimate* in UI/API/CLI; never used for hard decisions (budgeting in `query_docs` is char-based, which is exact).
- **[Risk] systemd user units absent or restricted in minimal environments (containers, some WSL setups).]** → Mitigation: `install.sh` detects missing `systemctl --user`, installs binary only, and prints manual-run instructions; binary runs standalone with zero service prerequisites.
- **[Risk] Large monolith imports (multi-MB single file) inflate memory during parse + transaction.]** → Mitigation: streaming line scanner (no full-file AST), insert batching inside the single transaction, memory-conscious strings (reuse line buffers); cap section count with a clear verify-time warning for pathological files.

## Migration Plan

This is a greenfield build; "migration" here means **build order, deployment, and rollback**. No upgrade path precedes v1.

**Milestones (each ends with a working, verified binary):**

1. **M0 — Skeleton + storage.** Repo layout, Cobra root, `internal/storage` with schema v1, migrations, pragmas, triggers; in-memory SQLite integration tests; FTS5 smoke test in CI.
2. **M1 — Ingestion.** `internal/parser` (front matter, code-block-safe chunking, breadcrumb, verifier) + golden corpus; `import/export/verify` CLI working against storage; round-trip test.
3. **M2 — Core services + search.** `internal/core` (libraries, sections, activation, BM25 `SearchService` with budgeting); `lib`/`section` command groups complete.
4. **M3 — Transports.** Cobra CLI finished (agent-UX pass: help text, JSON flags, exit codes); REST API handlers; SPA-embedding smoke test.
5. **M4 — MCP.** Tool handlers + Streamable HTTP endpoint + stdio mode; reference-client (Inspector) verification; budget/error-contract tests.
6. **M5 — SPA.** Vue 3 app: libraries + section tree + import preview + search playground; Vite build embedded; `/api` proxy dev flow.
7. **M6 — Distribution.** XDG/config plumbing, user unit, `install.sh`/`uninstall.sh`, release workflow; end-to-end: install from a staged release, enable service, MCP + SPA + CLI all green; docs.

**Deployment steps (per release):**

1. Tag `vX.Y.Z`; CI builds binaries + `checksums.txt` and publishes the GitHub Release.
2. User runs `install.sh` (curl one-liner or downloaded script): binary to `~/.local/bin`, user unit written, `enable --now`.
3. Confirm with `docs-library-mcp version`, `systemctl --user status docs-library-mcp`, and `GET /api/libraries` on `127.0.0.1:8765`.
4. Content onboarding: `docs-library-mcp import file.md` (optionally `verify` first) or SPA bulk import.

**Rollback:**

- `uninstall.sh` stops/disables the unit, removes the binary and unit file, **keeps** `${XDG_DATA_HOME}/docs-library-mcp/docs.db`; `--purge` removes data and config as well.
- Because each release is a new static binary, "downgrade" = reinstall an older release asset through the same script; the DB persists (D13 migrations make older binaries refuse newer schemas loudly rather than corrupting data — version check before startup, clear error message).
- Content-level backup/restore at any time: `export` writes a portable `.md`; imports are idempotent with `--id`/`--upsert`.

**Testing & verification (run continuously per milestone):** go unit + in-memory-SQLite integration tests; `httptest` suites for `/api` and `/mcp`; a stdio harness driving MCP handlers end-to-end; golden parser corpus; frontend lint/build; final milestone runs the full installed-service smoke test.

## Open Questions

1. **FTS5 tokenizer for code-heavy corpora:** keep `unicode61 remove_diacritics 2` as the only mode, or offer a per-DB (re)build path with `trigram` once real libraries are measured? Deferred until M2 search quality is evaluated on real documentation; changing later is a D13 migration, not a redesign.
2. **Optional bearer-token auth for non-loopback binds:** add `--token` (constant-compare, required header on `/api` and `/mcp`) in a v1.x patch, or keep the loopback-only story indefinite? Deferred; additive either way.
3. **SSE-formatted MCP responses:** some environments may prefer server-streamed replies; JSON-only responses are compliant now. Deferred until a concrete client needs it (transport design already accommodates it).
4. **REST import progress for very large files:** v1 API is synchronous; async job + polling (or SSE) only if SPA UX shows real friction. Deferred.
