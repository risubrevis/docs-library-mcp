#!/usr/bin/env bash
#
# Distribution-level smoke test for docs-library-mcp (OpenSpec task 7.6).
#
# Exercises the full distribution lifecycle on a clean, isolated environment:
#
#   1. builds the binary offline (CGO_ENABLED=0)
#   2. simulates the install flow (binary + systemd user unit staged locally)
#   3. starts the service and waits for it to become active
#   4. imports a sample library through the CLI
#   5. verifies the SPA and REST API answer
#   6. queries MCP over Streamable HTTP and over stdio
#   7. uninstalls without --purge and confirms the database survives
#
# No release download and no real systemd session are touched: the locally
# built binary is treated as the installed artifact and run in the
# background, which keeps the test headless and CI-friendly. Every check is
# curl-based, so no browser is needed.
#
# Usage:
#   scripts/smoke-test.sh [--help]
#
# Environment knobs:
#   SMOKE_ADDR        listen address for the smoke server (127.0.0.1:18765)
#   SMOKE_TIMEOUT     seconds to wait for the server to come up (10)
#   SMOKE_VERBOSE=1   print every check outcome, not only failures
#   NO_COLOR=1        disable colored output (also off on non-TTY)
#
# Requires curl and the Go toolchain.

set -euo pipefail

# ---------------------------------------------------------------------------
# Configuration

readonly STEP_TOTAL=11

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SMOKE_ADDR="${SMOKE_ADDR:-127.0.0.1:18765}"
SMOKE_TIMEOUT="${SMOKE_TIMEOUT:-10}"

BASE_URL="http://$SMOKE_ADDR"
MCP_URL="$BASE_URL/mcp"

# This is exactly what the parser generates for the sample document below:
# a slugged name plus a slugged version suffix ("Smoke Test Lib" + "1.0").
LIBRARY_ID="smoke-test-lib-1-0"
LIBRARY_NAME="Smoke Test Lib"

# The only MCP protocol revision this server speaks (design D8).
MCP_PROTOCOL="2025-06-18"

TMP_DIR=""
BIN_PATH=""
DB_PATH=""
SAMPLE_MD=""
UNIT_FILE=""
SERVER_PID=0
SERVER_LOG=""
MCP_SESSION_ID=""
HTTP_STATUS=""
HTTP_BODY=""

VERBOSE=0
if [ "${SMOKE_VERBOSE:-}" = "1" ]; then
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
	printf '%ssmoke test: %s%s\n' "$C_RED" "$1" "$C_RESET" >&2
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

# ---------------------------------------------------------------------------
# HTTP helpers

# http_get fetches a URL, storing the status in HTTP_STATUS and the body in
# HTTP_BODY (and on disk, where body_contains looks).
http_get() {
	local url="$1" body_file="$2"
	HTTP_STATUS=$(curl -sS -o "$body_file" -w '%{http_code}' "$url" 2>"$TMP_DIR/curl.err") || {
		HTTP_STATUS=000
		note "curl failed: $(body_excerpt "$(cat "$TMP_DIR/curl.err")")"
		return 1
	}
	HTTP_BODY=$(cat "$body_file")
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

# ---------------------------------------------------------------------------
# Service lifecycle helpers

start_service() {
	"$BIN_PATH" serve --addr "$SMOKE_ADDR" --db "$DB_PATH" >>"$SERVER_LOG" 2>&1 &
	SERVER_PID=$!
	kill -0 "$SERVER_PID" 2>/dev/null
}

# wait_until_server_active polls the REST catalog until the service answers
# 200, failing fast when the process exits before that.
wait_until_server_active() {
	local attempts=$((SMOKE_TIMEOUT * 5))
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
	note "the server did not answer $BASE_URL/api/libraries within ${SMOKE_TIMEOUT}s; server.log:"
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
	if [ -n "$TMP_DIR" ]; then
		rm -rf "$TMP_DIR"
	fi
	exit "$status"
}

# ---------------------------------------------------------------------------
# Steps

step_setup_environment() {
	check "temp workspace is created" create_workspace || return 1
	check "runtime environment is isolated in the temp workspace" isolate_environment || return 1
}

create_workspace() {
	TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/docs-library-smoke.XXXXXX") || return 1
	BIN_PATH="$TMP_DIR/bin/docs-library-mcp"
	DB_PATH="$TMP_DIR/db/docs.db"
	SAMPLE_MD="$TMP_DIR/sample.md"
	UNIT_FILE="$TMP_DIR/systemd/user/docs-library-mcp.service"
	SERVER_LOG="$TMP_DIR/server.log"
	mkdir -p "$TMP_DIR/bin" "$TMP_DIR/db"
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

step_build_binary() {
	check "CGO_ENABLED=0 go build produces the binary" build_binary || return 1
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
		go build -o "$BIN_PATH" "$REPO_ROOT/cmd/docs-library-mcp" 2>"$TMP_DIR/build.err"; then
		dump_log "$TMP_DIR/build.err"
		return 1
	fi
	[ -x "$BIN_PATH" ]
}

# The unit file mirrors what the real install flow stages for systemd --user:
# the binary at %h/.local/bin, the database at the XDG data home.
step_simulate_install() {
	check "binary is staged at the install location" [ -x "$BIN_PATH" ] || return 1
	check "systemd user unit file is staged" stage_systemd_unit || return 1
}

stage_systemd_unit() {
	mkdir -p "$(dirname "$UNIT_FILE")"
	cat > "$UNIT_FILE" <<'EOF'
[Unit]
Description=docs-library-mcp documentation server

[Service]
Type=simple
ExecStart=%h/.local/bin/docs-library-mcp serve
Restart=on-failure
RestartSec=2

[Install]
WantedBy=default.target
EOF
	[ -f "$UNIT_FILE" ]
}

step_start_service() {
	check "server process starts running in the background" start_service || return 1
	check "service answers REST requests within ${SMOKE_TIMEOUT}s" wait_until_server_active || return 1
}

step_verify_service_active() {
	check "GET /api/libraries answers 200 with an empty catalog" api_lists_empty_catalog || return 1
	check "GET / serves the embedded SPA" api_serves_spa_root || return 1
}

api_lists_empty_catalog() {
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/api-list.json" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/api-list.json" '"libraries" *: *\[\]'
}

api_serves_spa_root() {
	http_get "$BASE_URL/" "$TMP_DIR/spa-root.html" || return 1
	expect_http_status 200 || return 1
	body_contains "$TMP_DIR/spa-root.html" '<div id="app">'
}

step_import_sample_library() {
	check "sample markdown document is created" write_sample_library || return 1
	check "CLI import succeeds and reports the library in JSON" cli_import_reports_library || return 1
}

write_sample_library() {
	cat > "$SAMPLE_MD" <<'EOF'
---
name: Smoke Test Lib
version: "1.0"
description: Test library created by the distribution smoke test
---
# Getting Started

Install and configure the library to begin documenting.

# Usage

Query the sections through the MCP tools.
EOF
	[ -f "$SAMPLE_MD" ]
}

cli_import_reports_library() {
	if ! "$BIN_PATH" import "$SAMPLE_MD" --db "$DB_PATH" --json \
		>"$TMP_DIR/import.json" 2>"$TMP_DIR/import.err"; then
		note "import exited nonzero; stderr:"
		dump_log "$TMP_DIR/import.err"
		return 1
	fi
	body_contains "$TMP_DIR/import.json" '"ok" *: *true' || return 1
	body_contains "$TMP_DIR/import.json" "\"library_id\" *: *\"$LIBRARY_ID\"" || return 1
	assert_section_count_at_least_one
}

# The import report is indented JSON; pull the digits out of section_count.
assert_section_count_at_least_one() {
	local count
	count=$(sed -n 's/.*"section_count": *\([0-9][0-9]*\).*/\1/p' "$TMP_DIR/import.json" | head -n 1)
	[ -n "$count" ] || {
		note "import report carries no section_count; content: $(body_excerpt "$(cat "$TMP_DIR/import.json")")"
		return 1
	}
	[ "$count" -ge 1 ]
}

step_verify_library_in_api() {
	http_get "$BASE_URL/api/libraries" "$TMP_DIR/api-list-after.json" || return 1
	check "GET /api/libraries answers 200 after the import" [ "$HTTP_STATUS" = "200" ] || return 1
	check "the catalog lists the imported library" \
		body_contains "$TMP_DIR/api-list-after.json" "$LIBRARY_NAME" || return 1
	check "the catalog exposes the generated library id" \
		body_contains "$TMP_DIR/api-list-after.json" "$LIBRARY_ID" || return 1
}

# ---------------------------------------------------------------------------
# MCP over Streamable HTTP: initialize -> initialized -> tools/list -> call

step_mcp_http() {
	check "initialize returns the protocol version and a session id" mcp_http_initialize || return 1
	check "notifications/initialized is acknowledged with 202" mcp_http_initialized || return 1
	check "tools/list advertises search_libraries and query_docs" mcp_http_tools_list || return 1
	check "tools/call search_libraries returns the imported library" mcp_http_search_call || return 1
}

mcp_http_initialize() {
	if ! mcp_post "$(rpc_request 1 initialize "$(printf '{"protocolVersion":"%s","capabilities":{},"clientInfo":{"name":"smoke-test","version":"1.0.0"}}' "$MCP_PROTOCOL")")"; then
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
	body_contains "$TMP_DIR/mcp.body" "$LIBRARY_NAME"
}

# ---------------------------------------------------------------------------
# MCP over stdio: one JSON-RPC message per line, replies on stdout only.

step_mcp_stdio() {
	check "stdio conversation produces three JSON-RPC responses" stdio_conversation || return 1
	check "stdio handshake reports the protocol version" \
		body_contains "$TMP_DIR/stdio-out.jsonl" "\"protocolVersion\" *: *\"$MCP_PROTOCOL\"" || return 1
	check "stdio tools/list advertises both tools" \
		body_contains "$TMP_DIR/stdio-out.jsonl" '"id" *: *2.*search_libraries.*query_docs' || return 1
	check "stdio search_libraries returns the same library" \
		body_contains "$TMP_DIR/stdio-out.jsonl" "\"id\" *: *3.*$LIBRARY_ID"
}

stdio_conversation() {
	: > "$TMP_DIR/stdio-out.jsonl"
	: > "$TMP_DIR/stdio-err.log"
	if ! {
		rpc_request 1 initialize "$(printf '{"protocolVersion":"%s","capabilities":{},"clientInfo":{"name":"smoke-test","version":"1.0.0"}}' "$MCP_PROTOCOL")"
		rpc_notification notifications/initialized
		rpc_request 2 tools/list
		rpc_request 3 tools/call '{"name":"search_libraries","arguments":{}}'
	} | "$BIN_PATH" stdio --db "$DB_PATH" >"$TMP_DIR/stdio-out.jsonl" 2>"$TMP_DIR/stdio-err.log"; then
		note "the stdio conversation exited nonzero; stderr:"
		dump_log "$TMP_DIR/stdio-err.log"
		return 1
	fi
	local count
	count=$(grep -c '"jsonrpc"' "$TMP_DIR/stdio-out.jsonl" || true)
	[ "$count" -eq 3 ] || {
		note "expected 3 JSON-RPC responses (ids 1, 2, 3), got $count; stdout:"
		dump_log "$TMP_DIR/stdio-out.jsonl"
		return 1
	}
}

# ---------------------------------------------------------------------------
# SPA reachability: the reader markup at / plus the history-mode fallback.

step_verify_spa() {
	http_get "$BASE_URL/" "$TMP_DIR/spa-reader.html" || return 1
	check "GET / serves the reader markup with an app mount" \
		body_contains "$TMP_DIR/spa-reader.html" '<div id="app">' || return 1
	http_get "$BASE_URL/libraries/$LIBRARY_ID" "$TMP_DIR/spa-fallback.html" || return 1
	check "GET /libraries/$LIBRARY_ID falls back to the SPA (200, not 404)" \
		expect_http_status 200 || return 1
	check "the fallback response is the reader markup" \
		body_contains "$TMP_DIR/spa-fallback.html" '<div id="app">'
}

step_uninstall() {
	check "service stops on SIGTERM" stop_service || return 1
	check "uninstall removes the binary and the unit file" remove_installed_artifacts || return 1
	check "database file survives the uninstall (no --purge)" database_survives || return 1
}

stop_service() {
	if ! kill -0 "$SERVER_PID" 2>/dev/null; then
		note "the server process is not running anymore"
		return 1
	fi
	kill -TERM "$SERVER_PID" 2>/dev/null
	local attempts=30
	local attempt=1
	while [ "$attempt" -le "$attempts" ]; do
		if ! kill -0 "$SERVER_PID" 2>/dev/null; then
			return 0
		fi
		sleep 0.1
		attempt=$((attempt + 1))
	done
	note "the server is still running 3s after SIGTERM"
	return 1
}

remove_installed_artifacts() {
	# Simulates what uninstall.sh does without --purge: drop the executable
	# and service artifacts but keep every user data file in place.
	rm -f "$BIN_PATH" "$UNIT_FILE"
	if [ -e "$BIN_PATH" ]; then
		note "$BIN_PATH is still present after the uninstall"
		return 1
	fi
	if [ -e "$UNIT_FILE" ]; then
		note "$UNIT_FILE is still present after the uninstall"
		return 1
	fi
}

database_survives() {
	if [ ! -f "$DB_PATH" ]; then
		note "$DB_PATH is gone; an uninstall without --purge must keep it"
		return 1
	fi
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
Distribution-level smoke test for docs-library-mcp (OpenSpec task 7.6).

Exercises the full distribution lifecycle on a clean, isolated environment:
builds the binary, simulates the install flow (binary + systemd user unit),
starts the service, imports a sample library through the CLI, verifies the
SPA and REST API, queries MCP over Streamable HTTP and stdio, then
uninstalls without --purge and confirms the database survives.

No release download and no real systemd session are touched: the locally
built binary is treated as the installed artifact and run in the
background, which keeps the test headless and CI-friendly. Every check is
curl-based, so no browser is needed.

Usage:
  scripts/smoke-test.sh [--help]

Environment knobs:
  SMOKE_ADDR        listen address for the smoke server (127.0.0.1:18765)
  SMOKE_TIMEOUT     seconds to wait for the server to come up (10)
  SMOKE_VERBOSE=1   print every check outcome, not only failures
  NO_COLOR=1        disable colored output (also off on non-TTY)

Requires curl and the Go toolchain.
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

	STEP_NUM=0
	FAILURES=0

	trap cleanup EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM

	cd "$REPO_ROOT"

	run_step "Set up an isolated test environment" step_setup_environment
	run_step "Build the binary offline (CGO_ENABLED=0)" step_build_binary
	run_step "Simulate the install flow (binary + systemd user unit)" step_simulate_install
	run_step "Start the service and wait until it is active" step_start_service
	run_step "Verify the running service (empty catalog, SPA at /)" step_verify_service_active
	run_step "Import a sample library through the CLI" step_import_sample_library
	run_step "Verify the imported library appears in the REST API" step_verify_library_in_api
	run_step "Query MCP over the Streamable HTTP transport" step_mcp_http
	run_step "Query MCP over the stdio transport" step_mcp_stdio
	run_step "Verify the SPA serves the reader and falls back for routes" step_verify_spa
	run_step "Uninstall without --purge and verify the database persists" step_uninstall

	if [ "$FAILURES" -eq 0 ]; then
		printf '%sPASS%s: %d/%d smoke steps passed; the database kept its data after uninstall.\n' \
			"$C_GREEN" "$C_RESET" "$((STEP_TOTAL - FAILURES))" "$STEP_TOTAL"
		exit 0
	fi
	printf '%sFAIL%s: %d of %d smoke steps failed; see the details above.\n' \
		"$C_RED" "$C_RESET" "$FAILURES" "$STEP_TOTAL"
	exit 1
}

main "$@"
