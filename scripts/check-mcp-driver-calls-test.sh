#!/usr/bin/env bash
#
# Self-test for check-mcp-driver-calls.sh. Builds a fixture Go module in a
# temp directory with a Driver interface, an Orchestra, and an MCP package,
# then asserts the gate passes the clean handler and fails each known
# direct-call shape with the file and line in its output.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-mcp-driver-calls.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-mcp-driver-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0

# new_fixture NAME: creates a fixture module and prints its root.
new_fixture() {
  local root="$work/$1"
  mkdir -p "$root/core/internal/driver" "$root/core/internal/orchestra" "$root/core/internal/mcp"
  printf 'module fixture.test\n\ngo 1.21\n' >"$root/core/go.mod"
  cat >"$root/core/internal/driver/driver.go" <<'GO'
package driver

type Driver interface {
	Tap(x, y int) error
}

type Extra interface {
	Poke() error
}
GO
  cat >"$root/core/internal/orchestra/orchestra.go" <<'GO'
package orchestra

import "fixture.test/internal/driver"

type Orchestra struct{ d driver.Driver }

func New(d driver.Driver) *Orchestra { return &Orchestra{d: d} }

func (o *Orchestra) TapAt(x, y int) error { return o.d.Tap(x, y) }
GO
  echo "$root"
}

# run_case NAME EXPECT BODY [ALLOWLIST]: writes BODY as the handler file
# and checks the gate exit status. On failure it also checks that the file
# and a line are named.
run_case() {
  local name="$1" expect="$2" body="$3" allow="${4:-}" root out status=0 allowfile
  root="$(new_fixture "$name")"
  printf '%s\n' "$body" >"$root/core/internal/mcp/handler.go"
  allowfile="$root/allowlist.txt"
  printf '%s\n' "$allow" >"$allowfile"
  out="$("$gate" "$root" "$allowfile" 2>&1)" || status=$?
  if [ "$expect" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$expect" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -qE 'internal/mcp/handler.go:[0-9]+: direct call|allowlist' <<<"$out"; then
      echo "FAIL: $name did not name file and line, got: $out"
      failures=$((failures + 1))
    fi
  fi
}

head=$'package mcp\n\nimport (\n\t"fixture.test/internal/driver"\n\t"fixture.test/internal/orchestra"\n)\n\nvar (\n\t_ driver.Driver\n\t_ *orchestra.Orchestra\n)\n'

run_case clean pass "$head"$'\nfunc f(o *orchestra.Orchestra) error { return o.TapAt(1, 2) }'
run_case type_only pass "$head"$'\ntype session struct{ D driver.Driver }\nfunc g(s session) bool { return s.D != nil }'
run_case param_call fail "$head"$'\nfunc f(d driver.Driver) error { return d.Tap(1, 2) }'
run_case field_call fail "$head"$'\ntype session struct{ D driver.Driver }\nfunc g(s session) error { return s.D.Tap(1, 2) }'
run_case capability_call fail "$head"$'\nfunc h(e driver.Extra) error { return e.Poke() }'
run_case embedded_call fail "$head"$'\ntype wrap struct{ driver.Driver }\nfunc k(w wrap) error { return w.Tap(1, 2) }'
run_case method_value fail "$head"$'\nfunc m(d driver.Driver) func(int, int) error { return d.Tap }'
run_case allowed pass "$head"$'\nfunc f(d driver.Driver) error { return d.Tap(1, 2) }' \
  'internal/mcp/handler.go:Tap # fixture reason'
run_case allowlist_no_reason fail "$head"$'\nfunc f(d driver.Driver) error { return d.Tap(1, 2) }' \
  'internal/mcp/handler.go:Tap'
run_case allowlist_stale fail "$head"$'\nfunc f(o *orchestra.Orchestra) error { return o.TapAt(1, 2) }' \
  'internal/mcp/handler.go:Tap # nothing calls this any more'

root="$(new_fixture testonly)"
printf 'package mcp\n\nimport "fixture.test/internal/driver"\n\nfunc f(d driver.Driver) error { return d.Tap(1, 2) }\n' >"$root/core/internal/mcp/handler_test.go"
printf 'package mcp\n' >"$root/core/internal/mcp/doc.go"
: >"$root/allowlist.txt"
if ! "$gate" "$root" "$root/allowlist.txt" >/dev/null 2>&1; then
  echo "FAIL: a _test.go file must not be scanned"
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "check-mcp-driver-calls self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-mcp-driver-calls self-test passed"
