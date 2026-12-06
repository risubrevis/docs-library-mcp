#!/usr/bin/env bash
# Enforce per-package minimum statement coverage against a Go coverage profile.
#
# Usage (run from the repository root, after `go test ./... -coverprofile=...`):
#
#   check-coverage.sh [coverage.out]
#
# Only packages that actually have runnable tests are gated. A package is
# skipped with a warning when it does not exist yet, has no *_test.go files,
# or has no measured statements in the profile — the gate never fails on code
# that is not implemented yet. It fails (exit 1) as soon as an existing,
# tested package falls below its threshold.

set -euo pipefail

COVERAGE_FILE="${1:-coverage.out}"

if [[ ! -f "$COVERAGE_FILE" ]]; then
  echo "coverage gate: profile '$COVERAGE_FILE' not found" >&2
  exit 1
fi

MODULE_PATH="$(go list -m)"

# Package path relative to the module -> minimum coverage in percent.
declare -A MIN_COVERAGE=(
  ["internal/storage"]=80  # raise to 85 once M4–M6 add search/section-path tests
  ["internal/parser"]=90
  ["internal/core"]=85
  ["internal/mcp"]=80
  ["internal/api"]=80
  ["internal/cli"]=70
  ["internal/config"]=80
)

# Per-package statement totals aggregated from the profile.
declare -A PACKAGE_COVERED=()
declare -A PACKAGE_TOTAL=()

while read -r pkg covered total; do
  PACKAGE_COVERED["$pkg"]=$(( ${PACKAGE_COVERED["$pkg"]:-0} + covered ))
  PACKAGE_TOTAL["$pkg"]=$(( ${PACKAGE_TOTAL["$pkg"]:-0} + total ))
done < <(
  awk '
    /^mode:/   { next }
    NF != 3    { next }

    {
      file = $1
      sub(/:[0-9]+\.[0-9]+,[0-9]+\.[0-9]+$/, "", file)  # drop :line.col,line.col
      n = split(file, seg, "/")
      pkg = seg[1]
      for (i = 2; i < n; i++)
        pkg = pkg "/" seg[i]

      total[pkg] += $2
      if ($3 + 0 > 0)
        covered[pkg] += $2
    }

    END {
      for (pkg in total)
        if (total[pkg] > 0)
          printf "%s %d %d\n", pkg, covered[pkg], total[pkg]
    }
  ' "$COVERAGE_FILE"
)

check_failed=0

for pkg_suffix in $(printf '%s\n' "${!MIN_COVERAGE[@]}" | sort); do
  min="${MIN_COVERAGE[$pkg_suffix]}"
  pkg="${MODULE_PATH}/${pkg_suffix}"

  if [[ ! -d "$pkg_suffix" ]]; then
    echo "::warning::coverage gate: $pkg_suffix does not exist yet, skipping threshold check"
    continue
  fi

  if ! compgen -G "$pkg_suffix/*_test.go" >/dev/null; then
    echo "::warning::coverage gate: $pkg_suffix has no tests yet, skipping threshold check"
    continue
  fi

  covered="${PACKAGE_COVERED[$pkg]:-}"
  if [[ -z "$covered" ]]; then
    echo "::warning::coverage gate: $pkg_suffix has test files but no measured statements, skipping threshold check"
    continue
  fi

  total="${PACKAGE_TOTAL[$pkg]}"
  percent=$(( 100 * covered / total ))
  if (( percent < min )); then
    echo "::error::coverage gate: $pkg_suffix coverage is ${percent}% (below required ${min}%)"
    check_failed=1
  else
    echo "coverage gate: $pkg_suffix coverage is ${percent}% (meets required ${min}%)"
  fi
done

if (( check_failed )); then
  echo "coverage gate: FAILED" >&2
  exit 1
fi

echo "coverage gate: all measured packages meet their thresholds"
