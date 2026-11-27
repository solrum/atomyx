#!/usr/bin/env bash
#
# Self-test for check-no-agent-launch.sh. Builds fixture trees in a temp
# directory and asserts the gate passes clean trees and fails each
# agent launch shape, naming the file and line.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-no-agent-launch.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-agent-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0

# new_root NAME prints a fresh fixture root with a core/ folder.
new_root() {
  mkdir -p "$work/$1/core/internal/cli"
  echo "$work/$1"
}

# expect NAME STATUS WANT_TEXT: runs the gate on the fixture NAME and
# checks the exit status (pass or fail) and, for fail, WANT_TEXT in the
# output.
expect() {
  local name="$1" want="$2" text="${3:-}" out status=0
  out="$("$gate" "$work/$name" 2>&1)" || status=$?
  if [ "$want" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$want" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -qF -- "$text" <<<"$out"; then
      echo "FAIL: $name output lacks '$text', got: $out"
      failures=$((failures + 1))
    fi
  fi
}

r="$(new_root clean)"
printf 'package cli\nvar clients = []string{"claude-code", "cursor"}\n' >"$r/core/internal/cli/a.go"
printf 'module dev.atomyx\n\nrequire github.com/google/uuid v1.0.0\n' >"$r/core/go.mod"
expect clean pass

r="$(new_root claude_literal)"
printf 'package cli\nvar x = run("claude", "-p")\n' >"$r/core/internal/cli/a.go"
expect claude_literal fail "core/internal/cli/a.go:2:"

for name in codex gemini cursor-agent aider opencode goose; do
  r="$(new_root "lit_$name")"
  printf 'package cli\nvar x = "%s"\n' "$name" >"$r/core/internal/cli/a.go"
  expect "lit_$name" fail "core/internal/cli/a.go:2:"
done

r="$(new_root raw_string)"
printf 'package cli\nvar x = `claude`\n' >"$r/core/internal/cli/a.go"
expect raw_string fail "core/internal/cli/a.go:2:"

r="$(new_root test_file)"
printf 'package cli\nvar x = "claude"\n' >"$r/core/internal/cli/a_test.go"
expect test_file pass

r="$(new_root comment)"
printf 'package cli\n// agents such as "claude" call the server\n' >"$r/core/internal/cli/a.go"
expect comment pass

for mod in github.com/anthropics/anthropic-sdk-go github.com/openai/openai-go google.golang.org/genai; do
  r="$(new_root "mod_$(basename "$mod")")"
  printf 'module dev.atomyx\n\nrequire %s v1.0.0\n' "$mod" >"$r/core/go.mod"
  expect "mod_$(basename "$mod")" fail "core/go.mod:3:"
done

if [ "$failures" -ne 0 ]; then
  echo "check-no-agent-launch self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-no-agent-launch self-test passed"
