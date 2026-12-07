#!/usr/bin/env bash
#
# uninstall.sh — remove docs-library-mcp, its systemd service(s), and optionally
# all stored data.
#
# Usage:
#   bash uninstall.sh [--purge]
#
# Stops and disables the systemd service(s) as found (user scope always,
# system scope when running as root), removes the unit file(s) and the binary,
# and preserves the database, config, and state directories by default.
#
# Options:
#   --purge      Also remove data, config, and state directories.
#   -h, --help   Show help.
#
# Without --purge, an interactive run (TTY on stdin) asks whether the data
# should be removed; non-interactive runs always preserve the data.
# The script is idempotent: already-removed components are skipped.

set -euo pipefail

BIN_NAME="docs-library-mcp"
SERVICE_NAME="${BIN_NAME}.service"

USER_BIN_PATH="$HOME/.local/bin/${BIN_NAME}"
USER_UNIT_PATH="$HOME/.config/systemd/user/${SERVICE_NAME}"
SYSTEM_BIN_PATH="/usr/local/bin/${BIN_NAME}"
SYSTEM_UNIT_PATH="/etc/systemd/system/${SERVICE_NAME}"

DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/${BIN_NAME}"
CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/${BIN_NAME}"
STATE_DIR="${XDG_STATE_HOME:-$HOME/.local/state}/${BIN_NAME}"

IS_ROOT=0
PURGE=0
REMOVED=""

# --- Output helpers ---------------------------------------------------------
CLR_INFO='\033[1;34m'; CLR_OK='\033[1;32m'; CLR_WARN='\033[1;33m'; CLR_ERR='\033[1;31m'; CLR_RESET='\033[0m'
if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ]; then
  CLR_INFO=''; CLR_OK=''; CLR_WARN=''; CLR_ERR=''; CLR_RESET=''
fi

log_info() { printf '%b[INFO]%b %s\n' "$CLR_INFO" "$CLR_RESET" "$*"; }
log_ok()   { printf '%b[ OK ]%b %s\n' "$CLR_OK" "$CLR_RESET" "$*"; }
log_warn() { printf '%b[WARN]%b %s\n' "$CLR_WARN" "$CLR_RESET" "$*" >&2; }
log_err()  { printf '%b[FAIL]%b %s\n' "$CLR_ERR" "$CLR_RESET" "$*" >&2; }
die()      { log_err "$*"; exit 1; }

note_removed() {
  REMOVED="${REMOVED}  - $1\n"
}

# --- Steps ------------------------------------------------------------------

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

stop_service() {
  if [ -f "$USER_UNIT_PATH" ]; then
    if systemd_usable user; then
      log_info "Stopping and disabling user service..."
      if systemctl --user disable --now "$SERVICE_NAME" 2>/dev/null; then
        log_ok "User service stopped and disabled."
      else
        log_warn "Could not stop/disable the user service (already stopped?)."
      fi
    else
      log_warn "User unit exists but no systemd user session is available; skipping service stop."
    fi
  fi

  if [ -f "$SYSTEM_UNIT_PATH" ]; then
    if [ "$IS_ROOT" -ne 1 ]; then
      log_warn "System unit exists but you are not root; re-run with sudo to stop and remove it."
    elif systemd_usable system; then
      log_info "Stopping and disabling system service..."
      if systemctl disable --now "$SERVICE_NAME" 2>/dev/null; then
        log_ok "System service stopped and disabled."
      else
        log_warn "Could not stop/disable the system service (already stopped?)."
      fi
    else
      log_warn "System unit exists but the systemd system manager is not usable; skipping service stop."
    fi
  fi
}

remove_unit() {
  local reloaded_user=0 reloaded_system=0

  if [ -f "$USER_UNIT_PATH" ]; then
    if rm -f -- "$USER_UNIT_PATH"; then
      log_ok "Removed unit file: ${USER_UNIT_PATH}"
      note_removed "$USER_UNIT_PATH"
      reloaded_user=1
    else
      log_warn "Could not remove ${USER_UNIT_PATH} (permissions?)."
    fi
  fi

  if [ "$IS_ROOT" -eq 1 ] && [ -f "$SYSTEM_UNIT_PATH" ]; then
    if rm -f -- "$SYSTEM_UNIT_PATH"; then
      log_ok "Removed unit file: ${SYSTEM_UNIT_PATH}"
      note_removed "$SYSTEM_UNIT_PATH"
      reloaded_system=1
    else
      log_warn "Could not remove ${SYSTEM_UNIT_PATH}."
    fi
  fi

  if [ "$reloaded_user" -eq 1 ] && systemd_usable user; then
    systemctl --user daemon-reload 2>/dev/null \
      || log_warn "systemctl --user daemon-reload failed; run it manually later."
  fi
  if [ "$reloaded_system" -eq 1 ] && systemd_usable system; then
    systemctl daemon-reload 2>/dev/null \
      || log_warn "systemctl daemon-reload failed; run it manually later."
  fi
}

remove_binary() {
  if [ -f "$USER_BIN_PATH" ]; then
    if rm -f -- "$USER_BIN_PATH"; then
      log_ok "Removed binary: ${USER_BIN_PATH}"
      note_removed "$USER_BIN_PATH"
    else
      log_warn "Could not remove ${USER_BIN_PATH} (permissions?)."
    fi
  fi

  if [ -f "$SYSTEM_BIN_PATH" ]; then
    if [ "$IS_ROOT" -ne 1 ]; then
      log_warn "System binary exists but you are not root; re-run with sudo to remove it."
    elif rm -f -- "$SYSTEM_BIN_PATH"; then
      log_ok "Removed binary: ${SYSTEM_BIN_PATH}"
      note_removed "$SYSTEM_BIN_PATH"
    else
      log_warn "Could not remove ${SYSTEM_BIN_PATH}."
    fi
  fi
}

purge_path() {
  # purge_path <dir> <label> — remove a directory, but only under docs-library-mcp.
  local dir="$1" label="$2"
  case "$dir" in
    */docs-library-mcp) ;;
    *)
      log_warn "Refusing to remove unexpected path: ${dir}"
      return 0
      ;;
  esac
  if [ ! -d "$dir" ]; then
    log_info "No ${label} found, nothing to remove: ${dir}"
  elif rm -rf -- "$dir"; then
    log_ok "Removed ${label}: ${dir}"
  else
    log_warn "Could not remove ${label}: ${dir}"
  fi
}

purge_data() {
  purge_path "$DATA_DIR" "data directory (database)"
  purge_path "$CONFIG_DIR" "config directory"
  purge_path "$STATE_DIR" "state directory"
}

prompt_purge() {
  [ -t 0 ] || return 0
  local reply=""
  printf '%s' "Do you want to also remove all data (database, config, state)? [y/N] "
  if read -r reply; then
    case "$reply" in
      [yY]|[yY][eE][sS]) PURGE=1 ;;
      *) ;;
    esac
  fi
}

print_summary() {
  echo
  log_ok "Uninstall finished."
  echo
  if [ -n "$REMOVED" ]; then
    log_info "Removed:"
    printf '%b' "$REMOVED"
  else
    log_info "Nothing to remove; docs-library-mcp was not installed for this user."
  fi
  echo
  if [ "$PURGE" -eq 1 ]; then
    log_ok "All data (database, config, state) was removed."
  else
    log_info "Preserved data directories (remove them with --purge):"
    log_info "  data:   ${DATA_DIR}"
    log_info "  config: ${CONFIG_DIR}"
    log_info "  state:  ${STATE_DIR}"
  fi
}

# --- Entry point ------------------------------------------------------------

usage() {
  cat <<'EOF'
uninstall.sh — remove docs-library-mcp and its systemd service(s).

Usage:
  bash uninstall.sh [--purge]

Options:
  --purge      Also remove data, config, and state directories
               (this includes the documentation database).
  -h, --help   Show this help and exit.

What is removed:
  User scope:   ~/.local/bin/docs-library-mcp
                ~/.config/systemd/user/docs-library-mcp.service
  System scope: /usr/local/bin/docs-library-mcp
                /etc/systemd/system/docs-library-mcp.service
                (system scope applies only when running as root)

What is preserved by default (removed only with --purge or a confirmed prompt):
  data:   ${XDG_DATA_HOME:-~/.local/share}/docs-library-mcp
  config: ${XDG_CONFIG_HOME:-~/.config}/docs-library-mcp
  state:  ${XDG_STATE_HOME:-~/.local/state}/docs-library-mcp

Notes:
  - Without --purge, an interactive session asks whether to purge the data
    directories; non-interactive runs preserve them.
  - Run user-level uninstall WITHOUT sudo: sudo replaces $HOME with /root.
  - Lingering enabled via 'loginctl enable-linger' is left untouched, since it
    may serve other user services.
EOF
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --purge) PURGE=1 ;;
      -h|--help) usage; exit 0 ;;
      *) die "Unknown option '$1'. See --help for usage." ;;
    esac
    shift
  done
}

main() {
  parse_args "$@"

  if [ "$(id -u)" -eq 0 ]; then
    IS_ROOT=1
  fi

  stop_service
  remove_unit
  remove_binary

  if [ "$PURGE" -eq 0 ]; then
    prompt_purge
  fi
  if [ "$PURGE" -eq 1 ]; then
    purge_data
  fi

  print_summary
}

# Run main only when executed directly (file or piped stdin); skip when sourced.
_src="${BASH_SOURCE[0]:-}"
if [ -z "$_src" ] || [ "$_src" = "$0" ]; then
  main "$@"
fi
