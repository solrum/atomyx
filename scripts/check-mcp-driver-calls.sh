#!/usr/bin/env bash
#
# MCP driver calls gate: a non-test file in core/internal/mcp never calls a
# method on a driver value. Handlers orchestrate Orchestra methods, or the
# runner for run_script, so behavior stays testable and shared with the
# CLI. The detection lives in check-mcp-driver-calls.go and works on a type
# checked package, so it follows the value through variables, fields, and
# embedded structs. Existing exceptions are listed in
# mcp-driver-calls-allowlist.txt, each with a reason.
#
# Usage: check-mcp-driver-calls.sh [repo-root] [allowlist-file]
# The root defaults to the git top level. Both parameters exist so the
# self-test can point the gate at a fixture module.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="${1:-$(git rev-parse --show-toplevel)}"
allowlist="${2:-$here/mcp-driver-calls-allowlist.txt}"
module="$root/core"

if [ ! -f "$module/go.mod" ]; then
  echo "mcp driver calls gate FAILED: no go.mod under $module" >&2
  exit 1
fi

# The program type checks the package from source, so it needs the module
# root as its working directory. The Go distribution comes from the real
# core module so the toolchain pinned by its go.mod is used for fixtures too.
goroot="$(cd "$here/../core" && go env GOROOT)"
modpath="$(awk '$1 == "module" { print $2; exit }' "$module/go.mod")"

cd "$module"
GOTOOLCHAIN=local "$goroot/bin/go" run "$here/check-mcp-driver-calls.go" \
  . internal/mcp "$modpath/internal/driver" "$allowlist"
