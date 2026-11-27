#!/usr/bin/env bash
#
# MCP platform branch gate: no MCP handler decides behavior from the
# platform of the current device. When behavior must differ, the driver
# adapter or the device package owns the difference and the handler
# calls one platform-neutral method.
#
# Scans the non-test Go files under core/internal/mcp for:
#   - a platform constant of the device or driver package
#   - a Platform() call used in an if, switch, case, or comparison
#   - a comparison against the string literal "ios" or "android"
#
# There is no allowlist. A pure comment line is skipped, since it cannot
# change behavior.
#
# Usage: check-mcp-platform-branch.sh [repo-root]
# The root defaults to the git top level and is a parameter only so the
# self-test can point the gate at a fixture tree.
set -euo pipefail

root="${1:-$(git rev-parse --show-toplevel)}"
dir="$root/core/internal/mcp"

if [ ! -d "$dir" ]; then
  echo "mcp platform branch gate FAILED: directory not found: $dir" >&2
  exit 1
fi

patterns=(
  'Platform(IOS|Android)\b'
  '\b(if|switch|case)\b.*\.Platform\(\)'
  '\.Platform\(\)[[:space:]]*[=!]='
  '[=!]=[[:space:]]*"(ios|android)"'
  '"(ios|android)"[[:space:]]*[=!]='
  '\bcase[[:space:]]+"(ios|android)"'
)
combined="$(IFS='|'; echo "${patterns[*]}")"

fail=0
while IFS= read -r -d '' file; do
  while IFS= read -r hit; do
    line="${hit%%:*}"
    text="${hit#*:}"
    trimmed="${text#"${text%%[![:space:]]*}"}"
    case "$trimmed" in //*) continue ;; esac
    echo "${file#"$root"/}:$line: platform branch in an MCP handler: $trimmed" >&2
    fail=1
  done < <(grep -nE "$combined" "$file" || true)
done < <(find "$dir" -type f -name '*.go' ! -name '*_test.go' -print0)

if [ "$fail" -ne 0 ]; then
  echo "mcp platform branch gate FAILED: move the platform difference into the driver adapter or the device package." >&2
  exit 1
fi
echo "mcp platform branch gate passed"
