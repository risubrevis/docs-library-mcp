#!/usr/bin/env bash
#
# Cross-cutting acceptance test for docs-library-mcp (OpenSpec task 8.2).
#
# Runs the full user-facing lifecycle against one locally built binary in an
# isolated workspace:
#
#   1. builds the SPA (only when the embedded dist lacks its hashed assets)
#      and compiles the binary offline (CGO_ENABLED=0)
#   2. serves it and verifies the API answers as an empty catalog
#   3. exercises library CRUD and drag-drop reorder through the REST API
#   4. verifies and imports a sample library through the CLI
#   5. bulk-imports two libraries through the REST API (per-file results)
#   6. exercises section CRUD, including the edit/move/delete flows the SPA
#      section editor backs with
#   7. exports the library through the REST API and through the CLI, compares
#      the two channels byte-for-byte, and re-imports the export with upsert
#   8. searches through the REST API (the playground's ranking path)
#   9. queries MCP over Streamable HTTP and over stdio
#  10. verifies the SPA history-mode fallback and hashed asset MIME types
#  11. manages libraries and sections through the CLI, cross-checking state
#      changes through the running server
#
# Every HTTP interaction is curl-based, so no browser is needed.
#
# Usage:
#   scripts/acceptance-test.sh [--help]
#
# Environment knobs:
#   ACCEPT_ROOT       working root for the binary, database, and artifacts
#                     (/tmp/acceptance); it is removed again on exit
#   ACCEPT_ADDR       listen address for the test server (127.0.0.1:18765)
#   ACCEPT_TIMEOUT    seconds to wait for the server to come up (30)
#   ACCEPT_VERBOSE=1  print every check outcome, not only failures
#   NO_COLOR=1        disable colored output (also off on non-TTY)
#
# Requires curl, node/npm (when the SPA needs rebuilding), and Go.

set -euo pipefail

# ---------------------------------------------------------------------------
# Configuration

readonly STEP_TOTAL=14

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ACCEPT_ROOT="${ACCEPT_ROOT:-/tmp/acceptance}"
ACCEPT_ADDR="${ACCEPT_ADDR:-127.0.0.1:18765}"
ACCEPT_TIMEOUT="${ACCEPT_TIMEOUT:-30}"

BASE_URL="http://$ACCEPT_ADDR"
MCP_URL="$BASE_URL/mcp"

# The generated id convention slugs "Vue.js" + "3.5" into this exact id, so
# the hand-created library and the CLI-imported one must land on it.
LIBRARY_ID="vue-js-3-5"
LIBRARY_NAME="Vue.js"
BULK_VITEST_ID="vitest-2-1"
BULK_VITE_ID="vite-5-4"
SEARCH_QUERY="composition"
PROBE_TITLE="Edit Playground Probe"

# The only MCP protocol revision this server speaks (design D8).
MCP_PROTOCOL="2025-06-18"

ACCEPT_ROOT_CLEANUP=""
SERVER_PID=0
SERVER_LOG=""
MCP_SESSION_ID=""
HTTP_STATUS=""
HTTP_BODY=""

VERBOSE=0
if [ "${ACCEPT_VERBOSE:-}" = "1" ]; then
	VERBOSE=1
fi

# The Go build must see the developer's real caches, so the original values
# are captured before the isolated environment takes over.
REAL_HOME="${HOME:-}"
REAL_XDG_DATA_HOME="${XDG_DATA_HOME:-}"
REAL_XDG_CONFIG_HOME="${XDG_CONFIG_HOME:-}"
REAL_XDG_STATE_HOME="${XDG_STATE_HOME:-}"

# ---------------------------------------------------------------------------
# Output helpers

setup_colors() {
	if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
		C_GREEN=$'\033[32m'
		C_RED=$'\033[31m'
		C_YELLOW=$'\033[33m'
		C_DIM=$'\033[2m'
		C_RESET=$'\033[0m'
	else
		C_GREEN=''
		C_RED=''
		C_YELLOW=''
		C_DIM=''
		C_RESET=''
	fi
}

# note prints failure evidence on stderr so stdout stays a clean report.
note() {
	printf '%s%s%s\n' "$C_YELLOW" "$1" "$C_RESET" >&2
}

# dump_log prints a diagnostic log file on stderr, indented, triage-style.
dump_log() {
	local file="$1"
	if [ -s "$file" ]; then
		sed 's/^/      /' "$file" >&2
	fi
}

# body_excerpt shortens a response body to one line for failure notes.
body_excerpt() {
	printf '%.240s' "$1" | tr '\n' ' '
}

die() {
	printf '%sacceptance test: %s%s\n' "$C_RED" "$1" "$C_RESET" >&2
	exit 1
}

# ---------------------------------------------------------------------------
# Assertion helpers

# check runs one expectation and reports its outcome. Failures always print
# on stderr; passing checks print in verbose mode only.
check() {
	local description="$1"
	shift
	if "$@"; then
		if [ "$VERBOSE" -eq 1 ]; then
			note "ok: $description"
		fi
		return 0
	fi
	note "FAILED: $description"
	return 1
}

# body_matches greps a file for an extended regex. Formatting-flexible
# patterns ("key" *: *value) survive both compact and indented JSON.
body_matches() {
	local file="$1" pattern="$2"
	grep -Eq "$pattern" "$file" 2>/dev/null
}

# body_contains asserts a pattern against a file, printing the offending
# content on failure so evidence survives the workspace cleanup.
body_contains() {
	local file="$1" pattern="$2"
	if ! body_matches "$file" "$pattern"; then
		if [ -s "$file" ]; then
			note "$file does not match $pattern; content: $(body_excerpt "$(cat "$file")")"
		else
			note "$file is empty; wanted a match for $pattern"
		fi
		return 1
	fi
}

# body_excludes asserts a pattern is absent, printing the content that made
# the assertion fail.
body_excludes() {
	local file="$1" pattern="$2"
	if body_matches "$file" "$pattern"; then
		note "$file unexpectedly matches $pattern; content: $(body_excerpt "$(cat "$file")")"
		return 1
	fi
	return 0
}

# expect_http_status verifies the status captured by the last HTTP request.
expect_http_status() {
	local want="$1"
	if [ "$HTTP_STATUS" = "$want" ]; then
		return 0
	fi
	note "expected HTTP $want, got '$HTTP_STATUS'; body: $(body_excerpt "$HTTP_BODY")"
	return 1
}

# read_header_value extracts the last value of an HTTP response header from
# a curl header dump, stripping CR and surrounding whitespace.
read_header_value() {
	local file="$1" name="$2"
	tr -d '\r' < "$file" | grep -i "^$name:" | tail -n 1 | sed 's/^[^:]*:[[:space:]]*//' | tr -d '[:space:]'
}

# content_type_is compares the Content-Type of the last HTTP response,
# normalizing whitespace on both sides the same way read_header_value does.
content_type_is() {
	local want="$1" got
	got=$(read_header_value "$TMP_DIR/http.headers" "Content-Type")
	if [ "$got" = "$(printf '%s' "$want" | tr -d '[:space:]')" ]; then
		return 0
	fi
	note "Content-Type = '$got', want '$want'"
	return 1
}

# json_string_value prints the first string value of KEY in FILE, tolerating
# compact (API) and indented (CLI) JSON. Values must not span lines.
json_string_value() {
	local file="$1" key="$2"
	grep -Eo "\"$key\"[[:space:]]*:[[:space:]]*\"[^\"]*\"" "$file" 2>/dev/null |
		head -n 1 |
		sed "s/^\"$key\"[[:space:]]*:[[:space:]]*\"\(.*\)\"$/\1/"
}

# json_number_value prints the first numeric value of KEY in FILE, the same
# flexible extraction as json_string_value for numbers.
json_number_value() {
	local file="$1" key="$2"
	grep -Eo "\"$key\"[[:space:]]*:[[:space:]]*-?[0-9]+([.][0-9]+)?" "$file" 2>/dev/null |
		head -n 1 |
		sed "s/^\"$key\"[[:space:]]*:[[:space:]]*//"
}

# ordered_titles prints the stored display order of section titles from a
# sections listing, one per line, so move/delete effects are comparable.
ordered_titles() {
	local file="$1"
	grep -Eo '"title"[[:space:]]*:[[:space:]]*"[^"]*"' "$file" 2>/dev/null |
		sed 's/.*:[[:space:]]*"//;s/"$//'
}

# ---------------------------------------------------------------------------
# HTTP helpers

# http_call performs one HTTP call, storing the status in HTTP_STATUS, the
# body in HTTP_BODY and BODY_FILE, and the headers in TMP_DIR/http.headers.
# A non-empty PAYLOAD_FILE is sent as the request body.
http_call() {
	local method="$1" url="$2" body_file="$3" payload_file="${4:-}"
	local -a args=(-sS -o "$body_file" -w '%{http_code}' -X "$method" -D "$TMP_DIR/http.headers")
	if [ -n "$payload_file" ]; then
		args+=(-H 'Content-Type: application/json' --data-binary "@$payload_file")
	fi
	HTTP_STATUS=$(curl "${args[@]}" "$url" 2>"$TMP_DIR/curl.err") || {
		HTTP_STATUS=000
		note "curl failed: $(body_excerpt "$(cat "$TMP_DIR/curl.err")")"
		return 1
	}
	HTTP_BODY=$(cat "$body_file")
}

# http_get fetches a URL verb-free for readability.
http_get() {
	http_call GET "$1" "$2"
}

# rpc_request renders one JSON-RPC 2.0 request. An empty params argument
# omits the field, mirroring what real MCP clients do.
rpc_request() {
	local id="$1" method="$2" params="${3:-}"
	if [ -n "$params" ]; then
		printf '{"jsonrpc":"2.0","id":%s,"method":"%s","params":%s}\n' "$id" "$method" "$params"
	else
		printf '{"jsonrpc":"2.0","id":%s,"method":"%s"}\n' "$id" "$method"
	fi
}

# rpc_notification renders one JSON-RPC 2.0 notification (no id, no reply).
rpc_notification() {
	printf '{"jsonrpc":"2.0","method":"%s"}\n' "$1"
}

# mcp_post sends one JSON-RPC message to /mcp over Streamable HTTP. The
# session header is attached once MCP_SESSION_ID is set (skipped for the
# initialize handshake that obtains it). Response side effects: HTTP_STATUS,
# HTTP_BODY, and the body/header dump files under TMP_DIR.
mcp_post() {
	local payload="$1" session="${2:-}"
	local body_file="$TMP_DIR/mcp.body"
	local header_file="$TMP_DIR/mcp.headers"
	local -a curl_args=(-H "Content-Type: application/json" -H "Accept: application/json, text/event-stream")
	if [ -n "$session" ]; then
		curl_args+=(-H "Mcp-Session-Id: $session")
	fi
	HTTP_STATUS=$(curl -sS -D "$header_file" -o "$body_file" -w '%{http_code}' \
		"${curl_args[@]}" -d "$payload" "$MCP_URL" 2>"$TMP_DIR/curl.err") || {
		HTTP_STATUS=000
		note "curl failed: $(body_excerpt "$(cat "$TMP_DIR/curl.err")")"
		return 1
	}
	HTTP_BODY=$(cat "$body_file")
}

# mcp_delete terminates the MCP session; the server answers 204 on success.
mcp_delete() {
	local header_file="$TMP_DIR/mcp.headers"
	HTTP_STATUS=$(curl -sS -o "$TMP_DIR/mcp.body" -w '%{http_code}' -X DELETE \
		-H "Mcp-Session-Id: $MCP_SESSION_ID" "$MCP_URL" 2>"$TMP_DIR/curl.err") || {
		HTTP_STATUS=000
		note "curl failed: $(body_excerpt "$(cat "$TMP_DIR/curl.err")")"
		return 1
	}
	HTTP_BODY=$(cat "$TMP_DIR/mcp.body")
}

# ---------------------------------------------------------------------------
# Service lifecycle helpers

start_service() {
	"$TMP_DIR/bin/docs-library-mcp" serve --addr "$ACCEPT_ADDR" --db "$TMP_DIR/db/docs.db" \
		>>"$SERVER_LOG" 2>&1 &
	SERVER_PID=$!
	kill -0 "$SERVER_PID" 2>/dev/null
}

# wait_until_server_active polls the REST catalog until the service answers
# 200, failing fast when the process exits before that.
wait_until_server_active() {
	local attempts=$((ACCEPT_TIMEOUT * 5))
	local attempt=1
	while [ "$attempt" -le "$attempts" ]; do
		if curl -fsS -o "$TMP_DIR/api-list.json" "$BASE_URL/api/libraries" 2>/dev/null; then
			return 0
		fi
		if ! kill -0 "$SERVER_PID" 2>/dev/null; then
			note "the server process exited before answering; server.log:"
			dump_log "$SERVER_LOG"
			return 1
		fi
		sleep 0.2
		attempt=$((attempt + 1))
	done
	note "the server did not answer $BASE_URL/api/libraries within ${ACCEPT_TIMEOUT}s; server.log:"
	dump_log "$SERVER_LOG"
	return 1
}

stop_server_quietly() {
	if [ "$SERVER_PID" -eq 0 ]; then
		return 0
	fi
	if kill -0 "$SERVER_PID" 2>/dev/null; then
		kill -TERM "$SERVER_PID" 2>/dev/null || true
		wait "$SERVER_PID" 2>/dev/null || true
	fi
	SERVER_PID=0
}

cleanup() {
	local status=$?
	trap - EXIT INT TERM
	stop_server_quietly
	if [ -n "$ACCEPT_ROOT_CLEANUP" ]; then
		rm -rf "$ACCEPT_ROOT_CLEANUP"
	fi
	exit "$status"
}

# ---------------------------------------------------------------------------
# Fixture helpers

# write_sample_library creates the canonical import file: four sections (one
# nested), searchable terms, and no explicit id so the generated convention
# (name + version slug) is exercised.
write_sample_library() {
	cat > "$TMP_DIR/sample.md" <<'EOF'
---
name: Vue.js
version: "3.5"
description: Sample documentation for the progressive JavaScript framework
tags:
  - frontend
  - javascript
---
# Getting Started

Vue.js is a progressive JavaScript framework for building user interfaces. Mount the application on a DOM element to begin.

# Reactivity and the Composition API

The Composition API organizes component logic by feature instead of option groups.

## Computed Properties

Computed properties track their reactive dependencies and cache the derived result.

# Usage

Query the local MCP tools to look up sections by keyword through the search endpoint.
EOF
	[ -f "$TMP_DIR/sample.md" ]
}

# write_bulk_import_payload renders the two-document bulk submission the SPA
# import dialog would send: real newlines are escaped as \n so the JSON file
# stays a single valid line.
write_bulk_import_payload() {
	cat > "$TMP_DIR/payload-bulk-import.json" <<'EOF'
{"mode":"create","files":[{"filename":"vitest.md","content":"---\nname: Vitest\nversion: \"2.1\"\ndescription: Vite-native unit testing framework documentation\n---\n# Vitest Overview\n\nVitest is a blazing fast unit test framework powered by Vite with watch mode by default.\n\n# Running Tests\n\nRun the watch mode to execute suites on every saved change.\n"},{"filename":"vite.md","content":"---\nname: Vite\nversion: \"5.4\"\ndescription: Frontend tooling documentation\n---\n# Vite Basics\n\nVite serves frontend code over native ES modules during development.\n\n# Dev Server\n\nThe dev server starts instantly with hot module replacement.\n"}]}
EOF
	[ -f "$TMP_DIR/payload-bulk-import.json" ]
}

# ---------------------------------------------------------------------------
# Step 1: isolated workspace

step_setup_environment() {
	check "acceptance workspace is created" create_workspace || return 1
	check "runtime environment is isolated in the workspace" isolate_environment || return 1
}

create_workspace() {
	ACCEPT_ROOT_CLEANUP="$ACCEPT_ROOT"
	TMP_DIR="$ACCEPT_ROOT"
	SERVER_LOG="$TMP_DIR/server.log"
	rm -rf "$TMP_DIR"
	mkdir -p "$TMP_DIR/bin" "$TMP_DIR/db" "$TMP_DIR/payloads"
	: > "$SERVER_LOG"
	[ -d "$TMP_DIR/bin" ]
}

isolate_environment() {
	export HOME="$TMP_DIR/home"
	export XDG_DATA_HOME="$TMP_DIR/data"
	export XDG_CONFIG_HOME="$TMP_DIR/config"
	export XDG_STATE_HOME="$TMP_DIR/state"
	mkdir -p "$HOME"
	[ "$HOME" = "$TMP_DIR/home" ]
}

# ---------------------------------------------------------------------------
# Step 2: SPA bundle + binary

step_build_spans() {
	check "embedded SPA bundle is present or rebuilt in place" build_spa_if_needed || return 1
	check "CGO_ENABLED=0 go build produces the standalone binary" build_binary || return 1
}

# spa_index_assets_missing reports whether the committed dist/index.html
# references hashed assets that are absent on disk (a fresh checkout state).
spa_index_assets_missing() {
	local asset
	for asset in $(grep -Eo '/assets/[^"]+' "$REPO_ROOT/web/dist/index.html" 2>/dev/null | sort -u); do
		if [ ! -f "$REPO_ROOT/web/dist$asset" ]; then
			return 0
		fi
	done
	return 1
}

build_spa_if_needed() {
	if ! spa_index_assets_missing; then
		return 0
	fi
	if ! command -v npm >/dev/null 2>&1; then
		note "web/dist/index.html references missing assets and npm is unavailable"
		note "build the SPA manually: (cd web && npm ci && npm run build)"
		return 1
	fi
	if [ ! -d "$REPO_ROOT/web/node_modules" ]; then
		note "web/node_modules is missing; running npm ci (may need network access)"
		if ! (cd "$REPO_ROOT/web" && npm ci --silent) >"$TMP_DIR/npm-ci.log" 2>&1; then
			note "npm ci failed; output:"
			dump_log "$TMP_DIR/npm-ci.log"
			return 1
		fi
	fi
	if ! (cd "$REPO_ROOT/web" && npm run build --silent) >"$TMP_DIR/npm-build.log" 2>&1; then
		note "npm run build failed; output:"
		dump_log "$TMP_DIR/npm-build.log"
		return 1
	fi
	if spa_index_assets_missing; then
		note "the vite build left assets referenced by web/dist/index.html missing"
		dump_log "$TMP_DIR/npm-build.log"
		return 1
	fi
	note "the SPA was rebuilt in place (web/dist now carries its built index and hashed assets)"
	return 0
}

build_binary() {
	# Restore the developer's environment for the build only, so module and
	# build caches stay warm while the runtime steps use the isolated env.
	local build_env=()
	if [ -n "$REAL_HOME" ]; then
		build_env+=("HOME=$REAL_HOME")
	fi
	if [ -n "$REAL_XDG_DATA_HOME" ]; then
		build_env+=("XDG_DATA_HOME=$REAL_XDG_DATA_HOME")
	fi
	if [ -n "$REAL_XDG_CONFIG_HOME" ]; then
		build_env+=("XDG_CONFIG_HOME=$REAL_XDG_CONFIG_HOME")
	fi
	if [ -n "$REAL_XDG_STATE_HOME" ]; then
		build_env+=("XDG_STATE_HOME=$REAL_XDG_STATE_HOME")
	fi
	if ! env "${build_env[@]}" CGO_ENABLED=0 \
		go build -o "$TMP_DIR/bin/docs-library-mcp" \
		"$REPO_ROOT/cmd/docs-library-mcp" 2>"$TMP_DIR/build.err"; then
		dump_log "$TMP_DIR/build.err"
		return 1
	fi
	[ -x "$TMP_DIR/bin/docs-library-mcp" ]
}

# ---------------------------------------------------------------------------
# Step 3: service liveness

step_start_service() {
	check "server process starts running in the background" start_service || return 1
	check "service answers REST requests within ${ACCEPT_TIMEOUT}s" wait_until_server_active || return 1
	check "GET /api/libraries answers 200 with an empty catalog" api_lists_empty_catalog || return 1
}

api_lists_empty_catalog() {
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/api-empty.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/api-empty.json" '"libraries" *: *\[\]'
}

# ---------------------------------------------------------------------------
# Step 4: library CRUD + reorder through the REST API

step_library_crud() {
	check "POST /api/libraries creates Vue.js v3.5 with the generated id (201)" api_create_library || return 1
	check "GET /api/libraries lists the created library (200)" api_list_contains_library || return 1
	check "GET /api/libraries/$LIBRARY_ID returns the library (200)" api_get_library || return 1
	check "PUT /api/libraries/$LIBRARY_ID updates the description (200)" api_update_library || return 1
	check "PUT /api/libraries/$LIBRARY_ID/order reorders (200)" api_reorder_library || return 1
	check "PATCH active=false hides the library from the default list (200)" api_disable_library || return 1
	check "?all=true still shows the disabled library (200)" api_all_lists_disabled || return 1
	check "PATCH active=true restores the library (200)" api_enable_library || return 1
	check "DELETE /api/libraries/$LIBRARY_ID removes it (204, then 404)" api_delete_library || return 1
}

api_create_library() {
	printf '{"name":"Vue.js","version":"3.5","description":"Progressive JavaScript framework for building user interfaces.","tags":["frontend","javascript"]}\n' \
		> "$TMP_DIR/payload-create-lib.json"
	http_call POST "$BASE_URL/api/libraries" "$TMP_DIR/library-create.json" \
		"$TMP_DIR/payload-create-lib.json" || return 1
	expect_http_status 201 || return 1
	[ "$(json_string_value "$TMP_DIR/library-create.json" id)" = "$LIBRARY_ID" ] || {
		note "created library id = '$(json_string_value "$TMP_DIR/library-create.json" id)', want $LIBRARY_ID"
		return 1
	}
	body_contains "$TMP_DIR/library-create.json" '"is_active" *: *true'
}

api_list_contains_library() {
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/library-list.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-list.json" "$LIBRARY_ID" || return 1
	body_contains "$TMP_DIR/library-list.json" "\"name\" *: *\"$LIBRARY_NAME\""
}

api_get_library() {
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID" "$TMP_DIR/library-get.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-get.json" '"version" *: *"3.5"' || return 1
	body_contains "$TMP_DIR/library-get.json" "\"name\" *: *\"$LIBRARY_NAME\""
}

api_update_library() {
	printf '{"description":"Updated by the acceptance test."}\n' > "$TMP_DIR/payload-update-lib.json"
	http_call PUT "$BASE_URL/api/libraries/$LIBRARY_ID" "$TMP_DIR/library-update.json" \
		"$TMP_DIR/payload-update-lib.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-update.json" '"description" *: *"Updated by the acceptance test."'
}

api_reorder_library() {
	printf '{"sort_order":0}\n' > "$TMP_DIR/payload-reorder-lib.json"
	http_call PUT "$BASE_URL/api/libraries/$LIBRARY_ID/order" "$TMP_DIR/library-reorder.json" \
		"$TMP_DIR/payload-reorder-lib.json" || return 1
	expect_http_status 200 || return 1
	[ "$(json_number_value "$TMP_DIR/library-reorder.json" sort_order)" = "0" ] || {
		note "sort_order = '$(json_number_value "$TMP_DIR/library-reorder.json" sort_order)', want 0"
		return 1
	}
	return 0
}

api_disable_library() {
	printf '{"is_active":false}\n' > "$TMP_DIR/payload-toggle-off.json"
	http_call PATCH "$BASE_URL/api/libraries/$LIBRARY_ID/active" "$TMP_DIR/library-disable.json" \
		"$TMP_DIR/payload-toggle-off.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-disable.json" '"is_active" *: *false' || return 1
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/library-list-inactive.json" || return 1
	expect_http_status 200 || return 1
	body_excludes "$TMP_DIR/library-list-inactive.json" "$LIBRARY_ID"
}

api_all_lists_disabled() {
	http_get "$BASE_URL/api/libraries?all=true" "$TMP_DIR/library-list-all.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-list-all.json" "$LIBRARY_ID" || return 1
	body_contains "$TMP_DIR/library-list-all.json" '"is_active" *: *false'
}

api_enable_library() {
	printf '{"is_active":true}\n' > "$TMP_DIR/payload-toggle-on.json"
	http_call PATCH "$BASE_URL/api/libraries/$LIBRARY_ID/active" "$TMP_DIR/library-enable.json" \
		"$TMP_DIR/payload-toggle-on.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-enable.json" '"is_active" *: *true'
}

api_delete_library() {
	http_call DELETE "$BASE_URL/api/libraries/$LIBRARY_ID" "$TMP_DIR/library-delete.json" || return 1
	expect_http_status 204 || return 1
	[ -z "$(cat "$TMP_DIR/library-delete.json")" ] || {
		note "DELETE returned a body ($(body_excerpt "$HTTP_BODY")); 204 must be empty"
		return 1
	}
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID" "$TMP_DIR/library-after-delete.json" || return 1
	expect_http_status 404
}

# ---------------------------------------------------------------------------
# Step 5: CLI verify + import

step_import_sample_cli() {
	check "sample markdown document with frontmatter and sections exists" write_sample_library || return 1
	check "verify validates the sample document without touching the database" cli_verify_sample || return 1
	check "import stores the sample and reports library_id and section_count as JSON" cli_import_sample || return 1
	check "the imported library is visible through the REST API" api_sees_imported_library || return 1
}

cli_verify_sample() {
	if ! "$TMP_DIR/bin/docs-library-mcp" verify "$TMP_DIR/sample.md" --json \
		>"$TMP_DIR/verify-sample.json" 2>"$TMP_DIR/verify-sample.err"; then
		note "verify exited nonzero; stderr:"
		dump_log "$TMP_DIR/verify-sample.err"
		return 1
	fi
	body_contains "$TMP_DIR/verify-sample.json" '"ok" *: *true' || return 1
	[ "$(json_string_value "$TMP_DIR/verify-sample.json" id)" = "$LIBRARY_ID" ]
}

cli_import_sample() {
	if ! "$TMP_DIR/bin/docs-library-mcp" import "$TMP_DIR/sample.md" --db "$TMP_DIR/db/docs.db" --json \
		>"$TMP_DIR/import-sample.json" 2>"$TMP_DIR/import-sample.err"; then
		note "import exited nonzero; stderr:"
		dump_log "$TMP_DIR/import-sample.err"
		return 1
	fi
	body_contains "$TMP_DIR/import-sample.json" '"ok" *: *true' || return 1
	body_contains "$TMP_DIR/import-sample.json" "\"library_id\" *: *\"$LIBRARY_ID\"" || return 1
	local count
	count=$(json_number_value "$TMP_DIR/import-sample.json" section_count)
	[ "$count" = "4" ] || {
		note "section_count = ${count:-<missing>}, want 4; report: $(body_excerpt "$(cat "$TMP_DIR/import-sample.json")")"
		return 1
	}
	return 0
}

api_sees_imported_library() {
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID" "$TMP_DIR/library-after-import.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-after-import.json" '"section_count" *: *4'
}

# ---------------------------------------------------------------------------
# Step 6: bulk import through the REST API

step_import_bulk_api() {
	check "bulk import writes two libraries and reports per-file results (200)" api_bulk_import || return 1
	check "the reordered Vue.js library lands at display position 2 (200)" api_reorder_multi_library || return 1
}

api_bulk_import() {
	write_bulk_import_payload || return 1
	http_call POST "$BASE_URL/api/import" "$TMP_DIR/import-bulk.json" \
		"$TMP_DIR/payload-bulk-import.json" || return 1
	expect_http_status 200 || return 1
	local ok_count
	# The API answers compact single-line JSON, so count occurrences, not lines.
	ok_count=$(grep -Eo '"ok" *: *true' "$TMP_DIR/import-bulk.json" | wc -l | tr -d '[:space:]')
	[ "$ok_count" = "2" ] || {
		note "bulk import reported $ok_count successful file(s), want 2; body: $(body_excerpt "$(cat "$TMP_DIR/import-bulk.json")")"
		return 1
	}
	body_contains "$TMP_DIR/import-bulk.json" "\"library_id\" *: *\"$BULK_VITEST_ID\"" || return 1
	body_contains "$TMP_DIR/import-bulk.json" "\"library_id\" *: *\"$BULK_VITE_ID\""
}

api_reorder_multi_library() {
	printf '{"sort_order":2}\n' > "$TMP_DIR/payload-reorder-multi.json"
	http_call PUT "$BASE_URL/api/libraries/$LIBRARY_ID/order" "$TMP_DIR/library-reorder-multi.json" \
		"$TMP_DIR/payload-reorder-multi.json" || return 1
	expect_http_status 200 || return 1
	[ "$(json_number_value "$TMP_DIR/library-reorder-multi.json" sort_order)" = "2" ] || {
		note "sort_order = '$(json_number_value "$TMP_DIR/library-reorder-multi.json" sort_order)', want 2"
		return 1
	}
	return 0
}

# ---------------------------------------------------------------------------
# Step 7: section CRUD through the REST API

step_section_crud() {
	check "GET sections lists the imported document order (200)" api_list_sections || return 1
	check "POST sections appends the probe section (201)" api_create_section || return 1
	check "PUT sections updates the probe content (200)" api_update_section || return 1
	check "PATCH section active=false then true toggles state (200)" api_toggle_section || return 1
	check "PUT sections/{sid}/move up swaps the section with its predecessor (200)" api_move_section || return 1
	check "DELETE sections/{sid} removes the probe (204)" api_delete_section || return 1
}

SECTION_SID=""

api_list_sections() {
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID/sections" "$TMP_DIR/sections-list.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/sections-list.json" '"Getting Started"' || return 1
	body_contains "$TMP_DIR/sections-list.json" '"Computed Properties"'
}

api_create_section() {
	local sort_order
	printf '{"title":"%s","content":"Content for the acceptance probe section, written through the REST API.","heading_level":1}\n' \
		"$PROBE_TITLE" > "$TMP_DIR/payload-create-section.json"
	http_call POST "$BASE_URL/api/libraries/$LIBRARY_ID/sections" "$TMP_DIR/section-create.json" \
		"$TMP_DIR/payload-create-section.json" || return 1
	expect_http_status 201 || return 1
	SECTION_SID=$(json_number_value "$TMP_DIR/section-create.json" id)
	if [ -z "$SECTION_SID" ]; then
		note "the created section carries no numeric id; body: $(body_excerpt "$(cat "$TMP_DIR/section-create.json")")"
		return 1
	fi
	sort_order=$(json_number_value "$TMP_DIR/section-create.json" sort_order)
	[ "$sort_order" = "4" ] || {
		note "appended section sort_order = '$sort_order', want 4"
		return 1
	}
	return 0
}

api_update_section() {
	printf '{"content":"Updated probe content after the PUT edit."}\n' > "$TMP_DIR/payload-update-section.json"
	http_call PUT "$BASE_URL/api/libraries/$LIBRARY_ID/sections/$SECTION_SID" "$TMP_DIR/section-update.json" \
		"$TMP_DIR/payload-update-section.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/section-update.json" '"Updated probe content after the PUT edit."'
}

api_toggle_section() {
	printf '{"is_active":false}\n' > "$TMP_DIR/payload-section-off.json"
	http_call PATCH "$BASE_URL/api/libraries/$LIBRARY_ID/sections/$SECTION_SID/active" \
		"$TMP_DIR/section-disable.json" "$TMP_DIR/payload-section-off.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/section-disable.json" '"is_active" *: *false' || return 1
	printf '{"is_active":true}\n' > "$TMP_DIR/payload-section-on.json"
	http_call PATCH "$BASE_URL/api/libraries/$LIBRARY_ID/sections/$SECTION_SID/active" \
		"$TMP_DIR/section-enable.json" "$TMP_DIR/payload-section-on.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/section-enable.json" '"is_active" *: *true'
}

api_move_section() {
	# The probe starts as the last sibling; moving it up must make "Usage"
	# the last title in the stored display order.
	printf '{"direction":"up"}\n' > "$TMP_DIR/payload-move-section.json"
	http_call PUT "$BASE_URL/api/libraries/$LIBRARY_ID/sections/$SECTION_SID/move" \
		"$TMP_DIR/section-move.json" "$TMP_DIR/payload-move-section.json" || return 1
	expect_http_status 200 || return 1
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID/sections" "$TMP_DIR/sections-after-move.json" || return 1
	expect_http_status 200 || return 1
	local last
	last=$(ordered_titles "$TMP_DIR/sections-after-move.json" | tail -n 1)
	[ "$last" = "Usage" ] || {
		note "last displayed title after move = '$last', want Usage; order: $(ordered_titles "$TMP_DIR/sections-after-move.json" | tr '\n' ' ')"
		return 1
	}
	return 0
}

api_delete_section() {
	http_call DELETE "$BASE_URL/api/libraries/$LIBRARY_ID/sections/$SECTION_SID" \
		"$TMP_DIR/section-delete.json" || return 1
	expect_http_status 204 || return 1
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID/sections" "$TMP_DIR/sections-after-delete.json" || return 1
	expect_http_status 200 || return 1
	body_excludes "$TMP_DIR/sections-after-delete.json" "$PROBE_TITLE"
}

# ---------------------------------------------------------------------------
# Step 8: export through the REST API

step_export_api() {
	check "GET export answers 200 as text/markdown with frontmatter" api_export_library || return 1
}

api_export_library() {
	http_get "$BASE_URL/api/libraries/$LIBRARY_ID/export" "$TMP_DIR/api-export.md" || return 1
	expect_http_status 200 || return 1
	content_type_is 'text/markdown; charset=utf-8' || return 1
	body_contains "$TMP_DIR/http.headers" 'vue-js-3-5\.md' || return 1
	grep -q '^---$' "$TMP_DIR/api-export.md" || {
		note "$(head -n 1 "$TMP_DIR/api-export.md")": the export does not open with frontmatter
		return 1
	}
	body_contains "$TMP_DIR/api-export.md" "id: $LIBRARY_ID" || return 1
	body_contains "$TMP_DIR/api-export.md" 'Reactivity and the Composition API'
}

# ---------------------------------------------------------------------------
# Step 9: CLI export/import round trip

step_cli_round_trip() {
	check "CLI export writes the same document the API served" cli_export_matches_api || return 1
	check "the stored section order is snapshotted before the re-import" cli_snapshot_titles || return 1
	check "CLI import --upsert re-imports the exported document (ok, same id)" cli_import_upsert || return 1
	check "section titles and order survive the round trip unchanged" cli_titles_survive || return 1
}

cli_export_matches_api() {
	if ! "$TMP_DIR/bin/docs-library-mcp" export "$LIBRARY_ID" --db "$TMP_DIR/db/docs.db" \
		-o "$TMP_DIR/exported.md" 2>"$TMP_DIR/export.err"; then
		note "export exited nonzero; stderr:"
		dump_log "$TMP_DIR/export.err"
		return 1
	fi
	if ! cmp -s "$TMP_DIR/api-export.md" "$TMP_DIR/exported.md"; then
		note "CLI export differs from the API export; diff:"
		diff "$TMP_DIR/api-export.md" "$TMP_DIR/exported.md" | sed 's/^/      /' >&2
		return 1
	fi
	return 0
}

cli_snapshot_titles() {
	if ! "$TMP_DIR/bin/docs-library-mcp" section list "$LIBRARY_ID" --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/sections-before.json" 2>"$TMP_DIR/sections-before.err"; then
		note "section list exited nonzero; stderr:"
		dump_log "$TMP_DIR/sections-before.err"
		return 1
	fi
	ordered_titles "$TMP_DIR/sections-before.json" > "$TMP_DIR/titles-before.txt"
	[ "$(wc -l < "$TMP_DIR/titles-before.txt")" = "4" ] || {
		note "expected 4 stored sections before the re-import, got $(wc -l < "$TMP_DIR/titles-before.txt")"
		return 1
	}
	return 0
}

cli_import_upsert() {
	if ! "$TMP_DIR/bin/docs-library-mcp" import "$TMP_DIR/exported.md" --db "$TMP_DIR/db/docs.db" \
		--upsert --json >"$TMP_DIR/import-upsert.json" 2>"$TMP_DIR/import-upsert.err"; then
		note "import --upsert exited nonzero; stderr:"
		dump_log "$TMP_DIR/import-upsert.err"
		return 1
	fi
	body_contains "$TMP_DIR/import-upsert.json" '"ok" *: *true' || return 1
	body_contains "$TMP_DIR/import-upsert.json" "\"library_id\" *: *\"$LIBRARY_ID\"" || return 1
	local count
	count=$(json_number_value "$TMP_DIR/import-upsert.json" section_count)
	[ "$count" = "4" ] || {
		note "upsert section_count = ${count:-<missing>}, want 4"
		return 1
	}
	return 0
}

cli_titles_survive() {
	if ! "$TMP_DIR/bin/docs-library-mcp" section list "$LIBRARY_ID" --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/sections-after.json" 2>"$TMP_DIR/sections-after.err"; then
		note "section list exited nonzero; stderr:"
		dump_log "$TMP_DIR/sections-after.err"
		return 1
	fi
	ordered_titles "$TMP_DIR/sections-after.json" > "$TMP_DIR/titles-after.txt"
	if ! cmp -s "$TMP_DIR/titles-before.txt" "$TMP_DIR/titles-after.txt"; then
		note "section titles changed across the round trip:"
		diff "$TMP_DIR/titles-before.txt" "$TMP_DIR/titles-after.txt" | sed 's/^/      /' >&2
		return 1
	fi
	return 0
}

# ---------------------------------------------------------------------------
# Step 10: search through the REST API (playground ranking path)

step_search_api() {
	check "POST /api/search ranks matching sections with scores and markdown (200)" api_search_in_library || return 1
	check "a search without library_id spans every active library (200)" api_search_all_libraries || return 1
}

api_search_in_library() {
	printf '{"library_id":"%s","query":"%s","limit":5,"max_chars":4000}\n' \
		"$LIBRARY_ID" "$SEARCH_QUERY" > "$TMP_DIR/payload-search.json"
	http_call POST "$BASE_URL/api/search" "$TMP_DIR/search-result.json" "$TMP_DIR/payload-search.json" || return 1
	expect_http_status 200 || return 1
	local total
	total=$(json_number_value "$TMP_DIR/search-result.json" total_found)
	[ -n "$total" ] && [ "$total" -ge 1 ] || {
		note "total_found = ${total:-<missing>}, want >= 1; body: $(body_excerpt "$(cat "$TMP_DIR/search-result.json")")"
		return 1
	}
	body_contains "$TMP_DIR/search-result.json" '"score" *: *-?[0-9]' || return 1
	body_contains "$TMP_DIR/search-result.json" '"markdown" *: *"[^"]' || return 1
	body_contains "$TMP_DIR/search-result.json" '"truncated" *: *(true|false)' || return 1
	body_contains "$TMP_DIR/search-result.json" "$LIBRARY_ID"
}

api_search_all_libraries() {
	printf '{"library_id":"","query":"vitest","limit":5,"max_chars":4000}\n' \
		> "$TMP_DIR/payload-search-all.json"
	http_call POST "$BASE_URL/api/search" "$TMP_DIR/search-all-result.json" \
		"$TMP_DIR/payload-search-all.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/search-all-result.json" "\"library_id\" *: *\"$BULK_VITEST_ID\"" || return 1
	body_excludes "$TMP_DIR/search-all-result.json" "$LIBRARY_ID"
}

# ---------------------------------------------------------------------------
# Step 11: MCP over Streamable HTTP

step_mcp_http() {
	check "initialize returns the protocol version and a session id" mcp_http_initialize || return 1
	check "notifications/initialized is acknowledged with 202" mcp_http_initialized || return 1
	check "tools/list advertises search_libraries and query_docs" mcp_http_tools_list || return 1
	check "tools/call search_libraries returns the library catalog" mcp_http_search_call || return 1
	check "tools/call query_docs returns ranked sections for the query" mcp_http_query_call || return 1
	check "DELETE /mcp terminates the session with 204" mcp_http_delete_session || return 1
}

mcp_http_initialize() {
	if ! mcp_post "$(rpc_request 1 initialize "$(printf '{"protocolVersion":"%s","capabilities":{},"clientInfo":{"name":"acceptance-test","version":"1.0.0"}}' "$MCP_PROTOCOL")")"; then
		note "initialize POST to /mcp failed"
		return 1
	fi
	expect_http_status 200 || return 1
	MCP_SESSION_ID=$(read_header_value "$TMP_DIR/mcp.headers" "Mcp-Session-Id")
	if [ -z "$MCP_SESSION_ID" ]; then
		note "the initialize response carries no Mcp-Session-Id header"
		return 1
	fi
	body_contains "$TMP_DIR/mcp.body" "\"protocolVersion\" *: *\"$MCP_PROTOCOL\""
}

mcp_http_initialized() {
	if ! mcp_post "$(rpc_notification notifications/initialized)" "$MCP_SESSION_ID"; then
		return 1
	fi
	expect_http_status 202
}

mcp_http_tools_list() {
	if ! mcp_post "$(rpc_request 2 tools/list)" "$MCP_SESSION_ID"; then
		return 1
	fi
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/mcp.body" '"name" *: *"search_libraries"' || return 1
	body_contains "$TMP_DIR/mcp.body" '"name" *: *"query_docs"'
}

mcp_http_search_call() {
	if ! mcp_post "$(rpc_request 3 tools/call '{"name":"search_libraries","arguments":{}}')" "$MCP_SESSION_ID"; then
		return 1
	fi
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/mcp.body" '"id" *: *3' || return 1
	body_contains "$TMP_DIR/mcp.body" '"type" *: *"text"' || return 1
	body_contains "$TMP_DIR/mcp.body" "$LIBRARY_ID" || return 1
	body_contains "$TMP_DIR/mcp.body" "$BULK_VITEST_ID"
}

mcp_http_query_call() {
	if ! mcp_post "$(rpc_request 4 tools/call "$(printf '{"name":"query_docs","arguments":{"library_id":"%s","query":"%s"}}' "$LIBRARY_ID" "$SEARCH_QUERY")")" "$MCP_SESSION_ID"; then
		return 1
	fi
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/mcp.body" '"id" *: *4' || return 1
	body_contains "$TMP_DIR/mcp.body" 'section_id:' || return 1
	body_contains "$TMP_DIR/mcp.body" 'Composition API'
}

mcp_http_delete_session() {
	mcp_delete || return 1
	expect_http_status 204
}

# ---------------------------------------------------------------------------
# Step 12: MCP over stdio (one JSON-RPC message per line)

step_mcp_stdio() {
	check "stdio conversation produces four JSON-RPC responses" stdio_conversation || return 1
	check "stdio handshake reports the protocol version" \
		body_contains "$TMP_DIR/stdio-out.jsonl" "\"protocolVersion\" *: *\"$MCP_PROTOCOL\"" || return 1
	check "stdio tools/list advertises both tools" \
		body_contains "$TMP_DIR/stdio-out.jsonl" '"id" *: *2.*search_libraries.*query_docs' || return 1
	check "stdio search_libraries returns the same catalog as HTTP" \
		body_contains "$TMP_DIR/stdio-out.jsonl" "\"id\" *: *3.*$LIBRARY_ID" || return 1
	check "stdio query_docs returns the same ranked sections as HTTP" \
		body_contains "$TMP_DIR/stdio-out.jsonl" '"id" *: *4.*section_id:.*Composition API'
}

stdio_conversation() {
	: > "$TMP_DIR/stdio-out.jsonl"
	: > "$TMP_DIR/stdio-err.log"
	if ! {
		rpc_request 1 initialize "$(printf '{"protocolVersion":"%s","capabilities":{},"clientInfo":{"name":"acceptance-test","version":"1.0.0"}}' "$MCP_PROTOCOL")"
		rpc_notification notifications/initialized
		rpc_request 2 tools/list
		rpc_request 3 tools/call '{"name":"search_libraries","arguments":{}}'
		rpc_request 4 tools/call "$(printf '{"name":"query_docs","arguments":{"library_id":"%s","query":"%s"}}' "$LIBRARY_ID" "$SEARCH_QUERY")"
	} | "$TMP_DIR/bin/docs-library-mcp" stdio --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/stdio-out.jsonl" 2>"$TMP_DIR/stdio-err.log"; then
		note "the stdio conversation exited nonzero; stderr:"
		dump_log "$TMP_DIR/stdio-err.log"
		return 1
	fi
	local count
	count=$(grep -c '"jsonrpc"' "$TMP_DIR/stdio-out.jsonl" || true)
	[ "$count" = "4" ] || {
		note "expected 4 JSON-RPC responses (ids 1-4), got $count; stdout:"
		dump_log "$TMP_DIR/stdio-out.jsonl"
		return 1
	}
	return 0
}

# ---------------------------------------------------------------------------
# Step 13: SPA serving

step_spa_serving() {
	check "GET / serves the reader markup with an app mount" spa_serves_root || return 1
	check "GET /libraries/$LIBRARY_ID falls back to the SPA (200, not 404)" spa_serves_fallback || return 1
	check "referenced hashed assets answer with their declared MIME types" spa_serves_assets || return 1
}

spa_serves_root() {
	http_get "$BASE_URL/" "$TMP_DIR/spa-root.html" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/spa-root.html" '<div id="app">'
}

spa_serves_fallback() {
	http_get "$BASE_URL/libraries/$LIBRARY_ID" "$TMP_DIR/spa-fallback.html" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/spa-fallback.html" '<div id="app">'
}

# asset_mime maps the asset extension to the deterministic content type the
# spa handler assigns (internal/server/spa.go assetMimeTypes, whitespace
# normalized the same way read_header_value strips it).
asset_mime() {
	case "$1" in
		*.css) printf 'text/css;charset=utf-8' ;;
		*.js | *.mjs) printf 'text/javascript;charset=utf-8' ;;
		*.json | *.map) printf 'application/json' ;;
		*.svg) printf 'image/svg+xml' ;;
		*.png) printf 'image/png' ;;
		*.woff) printf 'font/woff' ;;
		*.woff2) printf 'font/woff2' ;;
		*) printf '*' ;;
	esac
}

spa_serves_assets() {
	local assets asset expected got
	assets=$(grep -Eo '/assets/[^"]+' "$TMP_DIR/spa-root.html" | sort -u || true)
	if [ -z "$assets" ]; then
		note "the served index.html references no /assets/ URLs; cannot verify asset serving"
		return 1
	fi
	for asset in $assets; do
		http_get "$BASE_URL$asset" "$TMP_DIR/asset.body" || return 1
		if [ "$HTTP_STATUS" != "200" ]; then
			note "asset $asset answered HTTP $HTTP_STATUS, want 200"
			return 1
		fi
		expected=$(asset_mime "$asset")
		if [ "$expected" != "*" ]; then
			got=$(read_header_value "$TMP_DIR/http.headers" "Content-Type")
			if [ "$got" != "$expected" ]; then
				note "asset $asset Content-Type = '$got', want '$expected'"
				return 1
			fi
		fi
	done
	return 0
}

# ---------------------------------------------------------------------------
# Step 14: CLI lib/section management

step_cli_manage() {
	check "lib list reports stored libraries through the CLI" cli_lib_list || return 1
	check "lib show --tree prints the metadata and nested section tree" cli_lib_show_tree || return 1
	check "lib disable hides the library from the CLI and the running server" cli_lib_disable || return 1
	check "lib enable restores the library for the CLI and the running server" cli_lib_enable || return 1
	check "section list prints the stored sections in display order" cli_section_list || return 1
}

cli_lib_list() {
	if ! "$TMP_DIR/bin/docs-library-mcp" lib list --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-list.txt" 2>"$TMP_DIR/lib-list.err"; then
		note "lib list exited nonzero; stderr:"
		dump_log "$TMP_DIR/lib-list.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-list.txt" "$LIBRARY_ID" || return 1
	if ! "$TMP_DIR/bin/docs-library-mcp" lib list --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-list.json" 2>"$TMP_DIR/lib-list.err"; then
		dump_log "$TMP_DIR/lib-list.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-list.json" "\"id\" *: *\"$LIBRARY_ID\""
}

cli_lib_show_tree() {
	if ! "$TMP_DIR/bin/docs-library-mcp" lib show "$LIBRARY_ID" --tree --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-show.txt" 2>"$TMP_DIR/lib-show.err"; then
		note "lib show exited nonzero; stderr:"
		dump_log "$TMP_DIR/lib-show.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-show.txt" 'Getting Started' || return 1
	body_contains "$TMP_DIR/lib-show.txt" 'Computed Properties'
}

cli_lib_disable() {
	if ! "$TMP_DIR/bin/docs-library-mcp" lib disable "$LIBRARY_ID" --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-disable.json" 2>"$TMP_DIR/lib-disable.err"; then
		note "lib disable exited nonzero; stderr:"
		dump_log "$TMP_DIR/lib-disable.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-disable.json" '"active" *: *false' || return 1
	if ! "$TMP_DIR/bin/docs-library-mcp" lib list --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-list-after-disable.json" 2>"$TMP_DIR/lib-disable.err"; then
		dump_log "$TMP_DIR/lib-disable.err"
		return 1
	fi
	body_excludes "$TMP_DIR/lib-list-after-disable.json" "$LIBRARY_ID" || return 1
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/library-list-cli-off.json" || return 1
	expect_http_status 200 || return 1
	body_excludes "$TMP_DIR/library-list-cli-off.json" "$LIBRARY_ID"
}

cli_lib_enable() {
	if ! "$TMP_DIR/bin/docs-library-mcp" lib enable "$LIBRARY_ID" --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-enable.json" 2>"$TMP_DIR/lib-enable.err"; then
		note "lib enable exited nonzero; stderr:"
		dump_log "$TMP_DIR/lib-enable.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-enable.json" '"active" *: *true' || return 1
	if ! "$TMP_DIR/bin/docs-library-mcp" lib list --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/lib-list-after-enable.json" 2>"$TMP_DIR/lib-enable.err"; then
		dump_log "$TMP_DIR/lib-enable.err"
		return 1
	fi
	body_contains "$TMP_DIR/lib-list-after-enable.json" "\"id\" *: *\"$LIBRARY_ID\"" || return 1
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/library-list-cli-on.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/library-list-cli-on.json" "$LIBRARY_ID"
}

cli_section_list() {
	if ! "$TMP_DIR/bin/docs-library-mcp" section list "$LIBRARY_ID" --json --db "$TMP_DIR/db/docs.db" \
		>"$TMP_DIR/sections-cli.json" 2>"$TMP_DIR/sections-cli.err"; then
		note "section list exited nonzero; stderr:"
		dump_log "$TMP_DIR/sections-cli.err"
		return 1
	fi
	body_contains "$TMP_DIR/sections-cli.json" '"Computed Properties"' || return 1
	body_contains "$TMP_DIR/sections-cli.json" '"active" *: *true'
}

# ---------------------------------------------------------------------------
# Runner

run_step() {
	local description="$1" step_fn="$2"
	STEP_NUM=$((STEP_NUM + 1))
	if "$step_fn"; then
		printf '[%2d/%2d] %sPASS%s %s\n' "$STEP_NUM" "$STEP_TOTAL" "$C_GREEN" "$C_RESET" "$description"
	else
		printf '[%2d/%2d] %sFAIL%s %s\n' "$STEP_NUM" "$STEP_TOTAL" "$C_RED" "$C_RESET" "$description"
		FAILURES=$((FAILURES + 1))
	fi
}

usage() {
	cat <<'EOF'
Cross-cutting acceptance test for docs-library-mcp (OpenSpec task 8.2).

Runs the complete user-facing lifecycle against one locally built binary in
an isolated workspace: builds the SPA (when the embedded dist lacks its
hashed assets) and the binary offline, serves it, exercises library CRUD and
reorder, CLI verify/import, bulk import, section CRUD, export through both
the REST API and the CLI with a byte-for-byte comparison and an upsert round
trip, search, MCP over Streamable HTTP and stdio, SPA fallback and asset
serving, and the CLI lib/section management commands — cross-checking CLI
state changes through the running server.

Every HTTP interaction is curl-based, so no browser is needed. The working
root is removed again on exit.

Usage:
  scripts/acceptance-test.sh [--help]

Environment knobs:
  ACCEPT_ROOT       working root for the binary, database, and artifacts
                    (/tmp/acceptance); it is removed again on exit
  ACCEPT_ADDR       listen address for the test server (127.0.0.1:18765)
  ACCEPT_TIMEOUT    seconds to wait for the server to come up (30)
  ACCEPT_VERBOSE=1  print every check outcome, not only failures
  NO_COLOR=1        disable colored output (also off on non-TTY)

Requires curl, node/npm (when the SPA needs rebuilding), and Go.
EOF
}

main() {
	setup_colors
	if [ "${1:-}" = "--help" ]; then
		usage
		exit 0
	fi
	if [ $# -gt 0 ]; then
		die "unexpected argument '$1' (see --help)"
	fi
	if ! command -v curl >/dev/null 2>&1; then
		die "curl is required"
	fi
	if ! command -v go >/dev/null 2>&1; then
		die "the Go toolchain is required to build the binary"
	fi
	if [ ! -f "$REPO_ROOT/cmd/docs-library-mcp/main.go" ]; then
		die "not inside the docs-library-mcp repository ($REPO_ROOT)"
	fi
	if [ ! -f "$REPO_ROOT/web/dist/index.html" ]; then
		die "web/dist/index.html is missing; the SPA embed layout is broken ($REPO_ROOT/web/dist)"
	fi

	STEP_NUM=0
	FAILURES=0

	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM

	cd "$REPO_ROOT"

	run_step "Set up an isolated acceptance workspace" step_setup_environment
	run_step "Build the SPA bundle and the standalone binary" step_build_spans
	run_step "Start the server and verify the empty catalog" step_start_service
	run_step "Exercise library CRUD and reorder through the REST API" step_library_crud
	run_step "Verify and import a sample library through the CLI" step_import_sample_cli
	run_step "Bulk import two libraries through the REST API" step_import_bulk_api
	run_step "Exercise section CRUD through the REST API" step_section_crud
	run_step "Export the library through the REST API" step_export_api
	run_step "Round trip the library through CLI export and import --upsert" step_cli_round_trip
	run_step "Search through the REST API (playground ranking path)" step_search_api
	run_step "Query MCP over Streamable HTTP" step_mcp_http
	run_step "Query MCP over stdio" step_mcp_stdio
	run_step "Serve the SPA with history fallback and hashed assets" step_spa_serving
	run_step "Manage libraries and sections through the CLI" step_cli_manage

	if [ "$FAILURES" -eq 0 ]; then
		printf '%sPASS%s: %d/%d acceptance steps passed; the build, SPA, REST API, CLI, and both MCP transports behave as specified.\n' \
			"$C_GREEN" "$C_RESET" "$((STEP_TOTAL - FAILURES))" "$STEP_TOTAL"
		exit 0
	fi
	printf '%sFAIL%s: %d of %d acceptance steps failed; see the details above.\n' \
		"$C_RED" "$C_RESET" "$FAILURES" "$STEP_TOTAL"
	exit 1
}

main "$@"
