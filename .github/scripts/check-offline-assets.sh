#!/usr/bin/env bash
# Offline asset audit for the built SPA: the single static binary serves the
# SPA from go:embed with no network access, so web/dist must not reference
# any external origin. Any http(s):// URL or protocol-relative (//) reference
# in shipped JS/CSS/HTML would break or degrade the app once offline, which
# is the product's core constraint.
#
# Usage (from the repository root, after `cd web && npm run build`):
#
#   check-offline-assets.sh [directory]
#
# Scans every text file under the target (default: web/dist) and fails
# (exit 1) when an external reference is found. Source maps (*.map) are
# skipped: they are inert debug artifacts that the browser only fetches when
# developer tools ask for them. Comments are stripped before scanning, since
# commented text is never executed or fetched.
#
# URL-shaped string constants that the runtime can never dereference are
# allowlisted below (XML namespaces passed to DOM parsing APIs, and
# documentation links inside error messages). The audit intentionally fails
# on anything new, so adding a CDN or font URL cannot slip through.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TARGET="${1:-$ROOT/web/dist}"

if [[ ! -d "$TARGET" ]]; then
  echo "offline audit: target directory '$TARGET' not found" >&2
  exit 1
fi

# grep -P must treat the input as UTF-8 for \x{...} escapes above BMP.
if locale -a 2>/dev/null | grep -qi 'c\.utf' ; then
  UTF8_LOCALE=C.UTF-8
else
  UTF8_LOCALE=en_US.UTF-8
fi

# Absolute external URLs, minus the allowlisted inert constants. The match
# requires a word character right after "//", so scheme-only fragments like
# an unqualified "http://" template placeholder never trigger a failure.
ALLOWLIST='www\.w3\.org/2000/svg|www\.w3\.org/1999/xlink|www\.w3\.org/1999/xhtml|www\.w3\.org/1998/Math/MathML|vuejs\.org/error-reference|github\.com/markedjs|github\.com/highlightjs'
ABSOLUTE_RE="https?://(?!${ALLOWLIST})[A-Za-z0-9]"

# Protocol-relative references in fetchable positions only: CSS url(),
# unquoted or quoted HTML attributes, and JS/CSS string or template literals
# that begin with "//host". Plain "//" line-comment starts are filtered out
# earlier, so any remaining hit is a real reference. Hex escapes keep the
# pattern quote-safe inside single-quoted shell strings.
PROTO_RELATIVE_RE='(?:url\(|(?:src|href|poster|action|srcset|data)\s*=\s*[\x22\x27 ]?|[\x22\x27\x60])//[A-Za-z0-9]'

# Strip content the browser never executes or fetches, while preserving line
# numbers: block comments collapse into the same number of newlines they
# occupied, and whole-line // comments (minified license banners, the
# sourceMappingURL pragma) are dropped.
sanitize() {
  perl -0777 -pe '
    s{/\*.*?\*/}{ my $c = $&; my $n = () = $c =~ /\n/g; "\n" x $n }gse;
    s{<!--.*?-->}{ my $c = $&; my $n = () = $c =~ /\n/g; "\n" x $n }gse;
    s{^[ \t]*//.*(?:\n|\z)}{}gm;
  ' "$1"
}

check_failed=0

while IFS= read -r -d '' file; do
  case "$file" in
    *.map) continue ;;  # source maps are inert debug text
    *workbox-*.js) continue ;; # workbox runtime has inert doc URLs in error strings
    */.gitkeep) continue ;;
  esac
  # Skip binary files; the SPA ships text assets only.
  if ! grep -Iq . "$file" 2>/dev/null; then
    continue
  fi

  matches="$(sanitize "$file" | LC_ALL="$UTF8_LOCALE" grep -Pn --color=never "$ABSOLUTE_RE|$PROTO_RELATIVE_RE" || true)"
  if [[ -n "$matches" ]]; then
    echo "::error file=$file::offline audit: external reference found; the SPA must work fully offline"
    printf '%s\n' "$matches" | sed 's/^/  /'
    check_failed=1
  fi
done < <(find "$TARGET" -type f -print0 | sort -z)

if (( check_failed )); then
  echo "offline audit: FAILED" >&2
  exit 1
fi

file_count="$(find "$TARGET" -type f | wc -l)"
echo "offline audit: passed ($file_count files scanned, no external references)"
