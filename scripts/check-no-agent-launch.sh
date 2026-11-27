#!/usr/bin/env bash
#
# Agent launch gate: core never starts an AI agent process or binds an
# agent vendor SDK. Atomyx is the runtime agents call, so orchestrating
# agents belongs in recipe templates outside core/.
#
# Fails when:
#   - a non-test Go file under core/ holds a string literal that is
#     exactly the name of a known agent CLI executable
#   - core/go.mod requires a module under a known agent vendor prefix
#
# A literal that merely contains an agent name, such as the client name
# "claude-code" that mcp-config writes, does not match, because only the
# whole literal is compared. The denylist grows when a new agent CLI
# becomes common.
#
# Usage: check-no-agent-launch.sh [repo-root]
# The root defaults to the git top level and is a parameter only so the
# self-test can point the gate at a fixture tree.
set -euo pipefail

root="${1:-$(git rev-parse --show-toplevel)}"
core="$root/core"

if [ ! -d "$core" ]; then
  echo "agent launch gate FAILED: directory not found: $core" >&2
  exit 1
fi

executables=(claude codex gemini cursor-agent aider opencode goose)
module_prefixes=(github.com/anthropics/ github.com/openai/ google.golang.org/genai)

exec_alt="$(IFS='|'; echo "${executables[*]}")"
literal_pattern="\"($exec_alt)\"|\`($exec_alt)\`"

fail=0

while IFS= read -r -d '' file; do
  while IFS= read -r hit; do
    line="${hit%%:*}"
    text="${hit#*:}"
    trimmed="${text#"${text%%[![:space:]]*}"}"
    case "$trimmed" in //*) continue ;; esac
    echo "${file#"$root"/}:$line: agent CLI executable literal in core: $trimmed" >&2
    fail=1
  done < <(grep -nE "$literal_pattern" "$file" || true)
done < <(find "$core" -type f -name '*.go' ! -name '*_test.go' ! -path '*/node_modules/*' -print0)

gomod="$core/go.mod"
if [ -f "$gomod" ]; then
  for prefix in "${module_prefixes[@]}"; do
    while IFS= read -r hit; do
      [ -n "$hit" ] || continue
      echo "core/go.mod:${hit%%:*}: agent vendor SDK module required: ${hit#*:}" >&2
      fail=1
    done < <(grep -nF -- "$prefix" "$gomod" || true)
  done
fi

if [ "$fail" -ne 0 ]; then
  echo "agent launch gate FAILED: core must not start agent processes. Put orchestration in a recipe under examples/." >&2
  exit 1
fi
echo "agent launch gate passed"
