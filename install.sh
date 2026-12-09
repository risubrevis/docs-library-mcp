#!/usr/bin/env bash
#
# install.sh — one-command installer for docs-library-mcp.
#
# Typical usage (no root required):
#   curl -fsSL https://raw.githubusercontent.com/risubrevis/docs-library-mcp/main/install.sh | bash
#
# What the script does:
#   1. detects the machine architecture (x86_64 -> amd64, aarch64 -> arm64),
#   2. resolves the latest GitHub release (or a pinned tag),
#   3. downloads the matching binary and checksums.txt,
#   4. verifies the binary's SHA256 checksum (aborts on mismatch, system untouched),
#   5. installs the binary and a systemd service unit,
#   6. enables and starts the service, or explains how to run the server manually.
#
# Options:
#   --user       User-level install (the default; no root required).
#   --system     System-wide install (requires root or sudo).
#   -h, --help   Show help.

set -euo pipefail

REPO="${DOCS_LIBRARY_MCP_REPO:-risubrevis/docs-library-mcp}"
TAG="${DOCS_LIBRARY_MCP_TAG:-}"
DL_BASE_URL="${DOCS_LIBRARY_MCP_BASE_URL:-}"

BIN_NAME="docs-library-mcp"
SERVICE_NAME="${BIN_NAME}.service"
CHECKSUMS_ASSET="checksums.txt"
WEB_UI_URL="http://127.0.0.1:8765"
USER_NAME="${USER:-$(id -un)}"

MODE="user"
ARCH=""
ASSET=""
TMP_DIR=""
SERVICE_SET_UP=0

# --- Output helpers ---------------------------------------------------------
# Colored by default on a TTY; degrade to plain text when piped or NO_COLOR set.
CLR_INFO='\033[1;34m'; CLR_OK='\033[1;32m'; CLR_WARN='\033[1;33m'; CLR_ERR='\033[1;31m'; CLR_RESET='\033[0m'
if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ]; then
  CLR_INFO=''; CLR_OK=''; CLR_WARN=''; CLR_ERR=''; CLR_RESET=''
fi

log_info() { printf '%b[INFO]%b %s\n' "$CLR_INFO" "$CLR_RESET" "$*"; }
log_ok()   { printf '%b[ OK ]%b %s\n' "$CLR_OK" "$CLR_RESET" "$*"; }
log_warn() { printf '%b[WARN]%b %s\n' "$CLR_WARN" "$CLR_RESET" "$*" >&2; }
log_err()  { printf '%b[FAIL]%b %s\n' "$CLR_ERR" "$CLR_RESET" "$*" >&2; }
die()      { log_err "$*"; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || die "Required command '$1' not found in PATH. Please install it first."
}

fetch() {
  # fetch <url> <output-file>
  curl -fsSL --retry 3 --retry-delay 2 --connect-timeout 15 -o "$2" "$1" \
    || die "Download failed: $1"
  [ -s "$2" ] || die "Downloaded an empty file from: $1"
}

# --- Steps ------------------------------------------------------------------

detect_arch() {
  local machine
  machine="$(uname -m)"
  case "$machine" in
    x86_64)        ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *)
      die "Unsupported architecture '$machine'. Prebuilt binaries exist for x86_64 (amd64) and aarch64 (arm64) Linux only."
      ;;
  esac
  ASSET="${BIN_NAME}-linux-${ARCH}"
  log_info "Detected architecture: $machine -> $ARCH"
}

resolve_latest_release() {
  local api_url release_json
  api_url="https://api.github.com/repos/${REPO}/releases/latest"
  release_json="${TMP_DIR}/release.json"

  log_info "Resolving the latest release of ${REPO} from GitHub..."
  fetch "$api_url" "$release_json"

  if ! TAG="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$release_json" | head -n 1)"; then
    die "Could not parse the release tag from the GitHub API response (rate limits may apply; retry later)."
  fi
  [ -n "$TAG" ] || die "Could not parse the release tag from the GitHub API response (rate limits may apply; retry later)."
  log_ok "Latest release: ${TAG}"
}

download_binary() {
  [ -n "$DL_BASE_URL" ] || DL_BASE_URL="https://github.com/${REPO}/releases/download"

  log_info "Downloading ${ASSET} from release ${TAG}..."
  fetch "${DL_BASE_URL}/${TAG}/${ASSET}" "${TMP_DIR}/${ASSET}"
  fetch "${DL_BASE_URL}/${TAG}/${CHECKSUMS_ASSET}" "${TMP_DIR}/${CHECKSUMS_ASSET}"
  log_ok "Downloaded ${ASSET} and ${CHECKSUMS_ASSET}."
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    die "No SHA256 utility found (tried 'sha256sum' and 'shasum'). Install GNU coreutils or perl digest-sha."
  fi
}

verify_checksum() {
  local actual expected
  actual="$(sha256_of "${TMP_DIR}/${ASSET}")"
  expected="$(awk -v asset="$ASSET" '
    tolower($2) == tolower(asset) || tolower(substr($2, 2)) == tolower(asset) { print tolower($1); exit }
  ' "${TMP_DIR}/${CHECKSUMS_ASSET}")"

  if [ -z "$expected" ]; then
    die "No checksum entry for '${ASSET}' found in ${CHECKSUMS_ASSET}. Aborting; system unchanged."
  fi
  if [ "$actual" != "$expected" ]; then
    log_err "SHA256 checksum mismatch for '${ASSET}'."
    log_err "  expected: ${expected}"
    log_err "  actual:   ${actual}"
    die "The downloaded binary may be corrupted or tampered with. Aborting; system unchanged."
  fi
  log_ok "SHA256 checksum verified."
}

render_unit() {
  # render_unit <exec-start-path> <wanted-by> <output-file>
  cat > "$3" <<EOF
[Unit]
Description=${BIN_NAME} — local documentation MCP server
After=network.target

[Service]
Type=simple
ExecStart=${1} serve
Restart=on-failure

[Install]
WantedBy=${2}
EOF
}

install_binary() {
  # install_binary <source-file> <destination-path>
  # Copy to a temp file next to the destination, then rename, so a service
  # running from the old inode is never disturbed by a half-written file.
  # mktemp creates unpredictable names from the start (no pre-deletion), and
  # the file is created inside the destination directory so the final rename
  # stays on the same filesystem.
  local src="$1" dest="$2" tmp
  tmp="$(mktemp -p "$(dirname -- "$dest")" ".${BIN_NAME}.install.XXXXXX")" \
    || die "Could not create a temporary file next to ${dest}."

  if install -m 0755 "$src" "$tmp" && mv -f -- "$tmp" "$dest"; then
    log_ok "Binary installed: ${dest}"
  else
    rm -f -- "$tmp"
    die "Could not install the binary to ${dest}."
  fi
}

systemd_usable() {
  # systemd_usable <user|system> — succeed when the matching systemd manager answers.
  command -v systemctl >/dev/null 2>&1 || return 1
  local status
  if [ "$1" = "user" ]; then
    status="$(systemctl --user is-system-running 2>/dev/null || true)"
  else
    status="$(systemctl is-system-running 2>/dev/null || true)"
  fi
  case "$status" in
    running|degraded|starting) return 0 ;;
    *)                         return 1 ;;
  esac
}

require_root_or_sudo() {
  [ "$(id -u)" -eq 0 ] && return 0
  command -v sudo >/dev/null 2>&1 \
    || die "The --system mode requires root privileges. Re-run as root, e.g.: sudo bash install.sh --system"
}

run_as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  else
    sudo "$@"
  fi
}

path_contains() {
  case ":$PATH:" in *":$1:"*) return 0 ;; *) return 1 ;; esac
}

hint_linger() {
  # On headless hosts the user manager stops when the session logs out unless
  # lingering is enabled, so tell the user when it is not yet active.
  if command -v loginctl >/dev/null 2>&1 \
    && loginctl show-user "$USER_NAME" --property=Linger --value 2>/dev/null | grep -qi '^yes$'; then
    return 0
  fi
  log_info "On headless hosts (e.g. SSH, no desktop session), enable lingering so the"
  log_info "service keeps running after logout:   sudo loginctl enable-linger ${USER_NAME}"
}

setup_user_service() {
  local bin_path="$1"
  if ! systemd_usable user; then
    log_warn "No systemd user session is available on this host."
    log_warn "The binary was installed, but the service could not be set up."
    log_warn "Start the server manually at any time with:"
    log_warn "  ${bin_path} serve"
    return 0
  fi

  if systemctl --user daemon-reload && systemctl --user enable --now "$SERVICE_NAME"; then
    SERVICE_SET_UP=1
    log_ok "Service enabled and started (systemd user scope)."
    hint_linger
  else
    log_warn "The service could not be enabled or started."
    log_warn "Inspect it with:"
    log_warn "  systemctl --user status ${SERVICE_NAME}"
    log_warn "  journalctl --user -u ${SERVICE_NAME}"
    log_warn "Or start the server manually with:"
    log_warn "  ${bin_path} serve"
  fi
}

setup_system_service() {
  local bin_path="$1"
  if ! systemd_usable system; then
    log_warn "The systemd system manager is not usable on this host."
    log_warn "The binary was installed, but the service could not be set up."
    log_warn "Start the server manually at any time with:"
    log_warn "  ${bin_path} serve"
    return 0
  fi

  if run_as_root systemctl daemon-reload && run_as_root systemctl enable --now "$SERVICE_NAME"; then
    SERVICE_SET_UP=1
    log_ok "Service enabled and started (system scope)."
  else
    log_warn "The service could not be enabled or started."
    log_warn "Inspect it with:"
    log_warn "  systemctl status ${SERVICE_NAME}"
    log_warn "  journalctl -u ${SERVICE_NAME}"
    log_warn "Or start the server manually with:"
    log_warn "  ${bin_path} serve"
  fi
}

install_user() {
  local bin_path="$HOME/.local/bin/${BIN_NAME}"
  local unit_path="$HOME/.config/systemd/user/${SERVICE_NAME}"

  log_info "Installing for user '${USER_NAME}' (no root required)..."

  mkdir -p "$HOME/.local/bin" "$HOME/.config/systemd/user"

  install_binary "${TMP_DIR}/${ASSET}" "$bin_path"

  render_unit "%h/.local/bin/${BIN_NAME}" "default.target" "${TMP_DIR}/${SERVICE_NAME}"
  install -m 0644 "${TMP_DIR}/${SERVICE_NAME}" "$unit_path"
  log_ok "Service unit installed: ${unit_path}"

  if ! path_contains "$HOME/.local/bin"; then
    log_warn "'$HOME/.local/bin' is not in your PATH."
    log_warn "Add it to your shell profile, e.g.:"
    log_warn "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.bashrc"
  fi

  setup_user_service "$bin_path"
  print_post_install "user"
}

install_system() {
  local bin_path="/usr/local/bin/${BIN_NAME}"
  local unit_path="/etc/systemd/system/${SERVICE_NAME}"

  log_info "Installing system-wide (root privileges required)..."

  run_as_root mkdir -p /usr/local/bin /etc/systemd/system

  install_binary "${TMP_DIR}/${ASSET}" "$bin_path"

  render_unit "$bin_path" "multi-user.target" "${TMP_DIR}/${SERVICE_NAME}"
  run_as_root install -m 0644 "${TMP_DIR}/${SERVICE_NAME}" "$unit_path"
  log_ok "Service unit installed: ${unit_path}"

  setup_system_service "$bin_path"
  print_post_install "system"
}

print_service_status() {
  # print_service_status <user|system>
  if [ "$1" = "user" ]; then
    systemctl --user status "$SERVICE_NAME" --no-pager --lines=5 || true
  else
    systemctl status "$SERVICE_NAME" --no-pager --lines=5 || true
  fi
}

print_post_install() {
  echo
  log_ok "Installation finished."
  echo
  if [ "$SERVICE_SET_UP" -eq 1 ]; then
    log_info "Service status:"
    print_service_status "$1"
    echo
  fi
  log_info "Web UI:                   ${WEB_UI_URL}"
  log_info "MCP endpoint (HTTP):      ${WEB_UI_URL}/mcp"
  echo
  log_info "Paste this into your MCP client configuration:"
  cat <<EOF
{
  "mcpServers": {
    "docs-library": {
      "url": "${WEB_UI_URL}/mcp"
    }
  }
}
EOF
  echo
}

# --- Entry point ------------------------------------------------------------

cleanup() {
  if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
    rm -rf -- "$TMP_DIR"
  fi
}

usage() {
  cat <<'EOF'
install.sh — one-command installer for docs-library-mcp.

Usage:
  curl -fsSL https://raw.githubusercontent.com/risubrevis/docs-library-mcp/main/install.sh | bash
  bash install.sh [--user|--system]

Options:
  --user       Install for the current user only (the default; no root required).
               Binary: ~/.local/bin/docs-library-mcp
               Unit:   ~/.config/systemd/user/docs-library-mcp.service
  --system     Install system-wide (requires root or sudo).
               Binary: /usr/local/bin/docs-library-mcp
               Unit:   /etc/systemd/system/docs-library-mcp.service
  -h, --help   Show this help and exit.

Environment overrides (useful for testing):
  DOCS_LIBRARY_MCP_REPO       GitHub repository slug
                              (default: risubrevis/docs-library-mcp)
  DOCS_LIBRARY_MCP_TAG        Pin a specific release tag (default: latest release)
  DOCS_LIBRARY_MCP_BASE_URL   Download base URL, e.g. a local release mirror
                              (default: https://github.com/<repo>/releases/download)

After installation:
  Web UI:      http://127.0.0.1:8765
  MCP (HTTP):  http://127.0.0.1:8765/mcp
EOF
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --user)   MODE="user" ;;
      --system) MODE="system" ;;
      -h|--help) usage; exit 0 ;;
      *) die "Unknown option '$1'. See --help for usage." ;;
    esac
    shift
  done
}

main() {
  parse_args "$@"

  TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/docs-library-mcp-install.XXXXXX")"
  trap cleanup EXIT

  need curl
  detect_arch

  if [ "$MODE" = "system" ]; then
    require_root_or_sudo
  fi

  if [ -n "$TAG" ]; then
    log_info "Using pinned release tag: ${TAG}"
  else
    resolve_latest_release
  fi

  download_binary
  verify_checksum

  if [ "$MODE" = "system" ]; then
    install_system
  else
    install_user
  fi
}

# Run main only when executed directly (file or piped stdin); skip when sourced.
_src="${BASH_SOURCE[0]:-}"
if [ -z "$_src" ] || [ "$_src" = "$0" ]; then
  main "$@"
fi
