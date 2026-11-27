#!/usr/bin/env bash
#
# Self-test for check-mcp-platform-branch.sh. Builds fixture trees in a
# temp directory and asserts the gate passes the clean one and fails each
# known branch shape with the file and line in its output.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-mcp-platform-branch.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-platform-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0

# run_case NAME EXPECT BODY: writes BODY as a handler file and checks the
# gate exit status (pass or fail) and, on failure, that the file and line
# are named.
run_case() {
  local name="$1" expect="$2" body="$3" root out status=0
  root="$work/$name"
  mkdir -p "$root/core/internal/mcp"
  printf '%s\n' "$body" >"$root/core/internal/mcp/handler.go"
  out="$("$gate" "$root" 2>&1)" || status=$?
  if [ "$expect" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$expect" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -q 'core/internal/mcp/handler.go:2:' <<<"$out"; then
      echo "FAIL: $name did not name file and line 2, got: $out"
      failures=$((failures + 1))
    fi
  fi
}

head=$'package mcp\n'
run_case clean pass "$head"$'func f(p string, d device.Descriptor) { use(p, d.ID) }'
run_case comment pass "$head"$'// a handler never compares against device.PlatformIOS'
run_case constant fail "$head"$'var x = device.PlatformIOS'
run_case android_constant fail "$head"$'var x = driver.PlatformAndroid'
run_case compare_constant fail "$head"$'func f(a Active) bool { return a.Platform == device.PlatformIOS }'
run_case method_in_if fail "$head"$'func f(d driver.Driver) { if d.Platform() != "x" { return } }'
run_case method_in_switch fail "$head"$'func f(d driver.Driver) { switch d.Platform() { } }'
run_case literal_eq fail "$head"$'func f(p string) bool { return p == "ios" }'
run_case literal_ne fail "$head"$'func f(p string) bool { return "android" != p }'
run_case literal_case fail "$head"$'func f(p string) { switch p { case "ios": } }'

mkdir -p "$work/testonly/core/internal/mcp"
printf 'package mcp\nvar x = device.PlatformIOS\n' >"$work/testonly/core/internal/mcp/handler_test.go"
if ! "$gate" "$work/testonly" >/dev/null 2>&1; then
  echo "FAIL: a _test.go file must not be scanned"
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "check-mcp-platform-branch self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-mcp-platform-branch self-test passed"
