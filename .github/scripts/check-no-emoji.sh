#!/usr/bin/env bash
# Emoji gate for the SPA (design D11): every icon must come from
# lucide-vue-next, so emoji characters anywhere under web/src are a defect.
#
# Usage (from the repository root):
#
#   check-no-emoji.sh [directory]
#
# Scans every file under the target directory (default: web/src) for emoji
# Unicode characters and fails (exit 1) when any are found. The character
# classes mirror web/eslint-rules/no-emoji.js so the ESLint rule (lint-time)
# and this CI gate agree on the ban list; the gate additionally covers file
# types ESLint does not parse, such as CSS and markdown.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TARGET="${1:-$ROOT/web/src}"

if [[ ! -d "$TARGET" ]]; then
  echo "no-emoji gate: target directory '$TARGET' not found" >&2
  exit 1
fi

# Identical alternation to web/eslint-rules/no-emoji.js. Quotes are written
# as hex escapes so the pattern survives the shell without extra quoting.
readonly EMOJI_PATTERN=(
  '\x{1F004}'
  '\x{1F0CF}'
  '[\x{1F100}-\x{1F1FF}]'
  '[\x{1F200}-\x{1F2FF}]'
  '[\x{1F300}-\x{1F5FF}]'
  '[\x{1F600}-\x{1F64F}]'
  '[\x{1F680}-\x{1F6FF}]'
  '[\x{1F7E0}-\x{1F7EB}]'
  '\x{1F7F0}'
  '[\x{1F900}-\x{1F9FF}]'
  '[\x{1FA00}-\x{1FAFF}]'
  '[\x{2600}-\x{27BF}]'
  '[\x{2700}-\x{27BF}]'
  '[\x{2B00}-\x{2BFF}]'
  '\x{203C}'
  '\x{2049}'
  '\x{2122}'
  '\x{2139}'
  '\x{24C2}'
  '[\x{2934}-\x{2935}]'
  '\x{3030}'
  '\x{303D}'
  '\x{3297}'
  '\x{3299}'
  '\x{FE0F}'
)
EMOJI_RE="$(printf '%s|' "${EMOJI_PATTERN[@]}")"
EMOJI_RE="(${EMOJI_RE%|})"

# grep -P must treat the input as UTF-8 to match multi-byte characters as a
# single column; C.UTF-8 is shipped by glibc on both GitHub runners and Arch.
if locale -a 2>/dev/null | grep -qi 'c\.utf'; then
  UTF8_LOCALE=C.UTF-8
else
  UTF8_LOCALE=en_US.UTF-8
fi

check_failed=0

while IFS= read -r -d '' file; do
  # Binary files carry no emoji to lint (nor grep-able text); skip them.
  if ! grep -Iq . "$file" 2>/dev/null; then
    continue
  fi
  matches="$(LC_ALL="$UTF8_LOCALE" grep -Pn --color=never "$EMOJI_RE" -- "$file" || true)"
  if [[ -n "$matches" ]]; then
    echo "::error file=$file::no-emoji gate: emoji characters are banned; use lucide-vue-next icons instead"
    printf '%s\n' "$matches" | sed 's/^/  /'
    check_failed=1
  fi
done < <(find "$TARGET" -type f -print0 | sort -z)

if (( check_failed )); then
  echo "no-emoji gate: FAILED" >&2
  exit 1
fi

file_count="$(find "$TARGET" -type f | wc -l)"
echo "no-emoji gate: passed ($file_count files scanned, no emoji found)"
