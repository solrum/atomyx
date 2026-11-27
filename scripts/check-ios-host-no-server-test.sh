#!/usr/bin/env bash
#
# Self-test for check-ios-host-no-server.sh. Builds fixture trees in a temp
# directory and asserts the gate passes the clean ones and fails each known
# server shape with the file and line in its output.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-ios-host-no-server.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-ios-host-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0

# run_case NAME EXPECT BODY: writes BODY as a host app file and checks the
# gate exit status (pass or fail) and, on failure, that the file and line 2
# are named.
run_case() {
  local name="$1" expect="$2" body="$3" root out status=0
  root="$work/$name"
  mkdir -p "$root/platforms/ios-agent/App"
  printf '%s\n' "$body" >"$root/platforms/ios-agent/App/Host.swift"
  out="$("$gate" "$root" 2>&1)" || status=$?
  if [ "$expect" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$expect" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -q 'platforms/ios-agent/App/Host.swift:2:' <<<"$out"; then
      echo "FAIL: $name did not name file and line 2, got: $out"
      failures=$((failures + 1))
    fi
  fi
}

head=$'import SwiftUI'
run_case clean pass "$head"$'\nstruct HostView: View { var body: some View { Text("ok") } }'
run_case comment pass "$head"$'\n// never call listen(fd, 1) or import Network here'
run_case word_inside_name pass "$head"$'\nfunc unbind() {}\nfunc relisten() {}'
run_case import_network fail "$head"$'\nimport Network'
run_case listener fail "$head"$'\nlet l = try NWListener(using: .tcp)'
run_case bind_call fail "$head"$'\nlet r = bind(fd, addr, len)'
run_case listen_call fail "$head"$'\nlet r = listen(fd, 5)'
run_case cfsocket fail "$head"$'\nlet s: CFSocket? = nil'
run_case gcdwebserver fail "$head"$'\nlet s = GCDWebServer()'
run_case swifter fail "$head"$'\nlet s = Swifter.HttpServer()'
run_case vapor fail "$head"$'\nlet app = Vapor.Application()'

mkdir -p "$work/runner/platforms/ios-agent/App" "$work/runner/platforms/ios-agent/Tests"
printf 'import SwiftUI\n' >"$work/runner/platforms/ios-agent/App/Host.swift"
printf 'import Network\nlet l = try NWListener(using: .tcp)\n' >"$work/runner/platforms/ios-agent/Tests/Runner.swift"
if ! "$gate" "$work/runner" >/dev/null 2>&1; then
  echo "FAIL: the XCUITest runner under Tests must not be scanned"
  failures=$((failures + 1))
fi

mkdir -p "$work/missing"
if "$gate" "$work/missing" >/dev/null 2>&1; then
  echo "FAIL: a missing host directory must fail"
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "check-ios-host-no-server self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-ios-host-no-server self-test passed"
