#!/usr/bin/env bash
#
# Self-test for check-driver-port-names.sh. Builds fixture driver packages
# in a temp directory and asserts the gate passes the clean one and fails
# each known platform-word shape with the file and line in its output.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-driver-port-names.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-port-names-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0

# run_case NAME EXPECT BODY: writes BODY as driver.go in a fixture tree and
# checks the gate exit status (pass or fail) and, on failure, that the file
# and a line are named. The fixture always declares Driver and Capabilities
# unless BODY replaces them.
run_case() {
  local name="$1" expect="$2" body="$3" root out status=0
  root="$work/$name"
  mkdir -p "$root/core/internal/driver"
  printf 'package driver\n\n%s\n' "$body" >"$root/core/internal/driver/driver.go"
  out="$("$gate" "$root" 2>&1)" || status=$?
  if [ "$expect" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$expect" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -qE 'driver.go:[0-9]+: |holds no Driver interface' <<<"$out"; then
      echo "FAIL: $name did not name file and line, got: $out"
      failures=$((failures + 1))
    fi
  fi
}

caps=$'type Capabilities struct {\n\tCanScreenshot bool\n}'
drv=$'type Driver interface {\n\tTap() error\n}'

run_case clean pass "$drv"$'\n'"$caps"
run_case unexported_method pass $'type Driver interface {\n\tTap() error\n\tiosOnly()\n}\n'"$caps"
run_case comment_only pass $'type Driver interface {\n\t// Android and iOS behave differently here.\n\tTap() error\n}\n'"$caps"
run_case ios_method fail $'type Driver interface {\n\tTapIOSKeyboard() error\n}\n'"$caps"
run_case android_method fail $'type Driver interface {\n\tAndroidBack() error\n}\n'"$caps"
run_case adb_method fail $'type Driver interface {\n\tAdbShell() error\n}\n'"$caps"
run_case accessibility_method fail $'type Driver interface {\n\tAccessibilityDump() error\n}\n'"$caps"
run_case flutter_method fail $'type Driver interface {\n\tFlutterTree() error\n}\n'"$caps"
run_case capability_field fail "$drv"$'\ntype Capabilities struct {\n\tCanUseSimulator bool\n}'
run_case other_interface fail "$drv"$'\n'"$caps"$'\ntype Extra interface {\n\tXCTestRun() error\n}'
run_case missing_capabilities fail "$drv"
run_case missing_driver fail "$caps"

mkdir -p "$work/testonly/core/internal/driver"
printf 'package driver\n\n%s\n%s\n' "$drv" "$caps" >"$work/testonly/core/internal/driver/driver.go"
printf 'package driver\n\ntype probe interface {\n\tAndroidProbe() error\n}\n' >"$work/testonly/core/internal/driver/probe_test.go"
if ! "$gate" "$work/testonly" >/dev/null 2>&1; then
  echo "FAIL: a _test.go file must not be scanned"
  failures=$((failures + 1))
fi

mkdir -p "$work/missing"
if "$gate" "$work/missing" >/dev/null 2>&1; then
  echo "FAIL: a missing driver directory must fail"
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "check-driver-port-names self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-driver-port-names self-test passed"
