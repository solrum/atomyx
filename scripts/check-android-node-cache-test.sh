#!/usr/bin/env bash
#
# Self-test for check-android-node-cache.sh. Builds fixture trees in a temp
# directory and asserts the gate passes the clean ones and fails each known
# retention shape with the file and line in its output.
set -euo pipefail

gate="$(cd "$(dirname "$0")" && pwd)/check-android-node-cache.sh"
work="$(mktemp -d "${TMPDIR:-/tmp}/atomyx-node-cache-gate.XXXXXX")"
trap 'rm -rf "$work"' EXIT

failures=0
rel="platforms/android-agent/app/src/main/java/dev/atomyx/agent/Probe.kt"

# run_case NAME EXPECT BODY: writes BODY as a Kotlin file and checks the gate
# exit status (pass or fail) and, on failure, that the file and a line are
# named. The package line and a blank line precede BODY.
run_case() {
  local name="$1" expect="$2" body="$3" root out status=0
  root="$work/$name"
  mkdir -p "$(dirname "$root/$rel")"
  printf 'package dev.atomyx.agent\n\n%s\n' "$body" >"$root/$rel"
  out="$("$gate" "$root" 2>&1)" || status=$?
  if [ "$expect" = pass ] && [ "$status" -ne 0 ]; then
    echo "FAIL: $name should pass, got: $out"
    failures=$((failures + 1))
  elif [ "$expect" = fail ]; then
    if [ "$status" -eq 0 ]; then
      echo "FAIL: $name should fail"
      failures=$((failures + 1))
    elif ! grep -qE 'Probe.kt:[0-9]+: AccessibilityNodeInfo kept' <<<"$out"; then
      echo "FAIL: $name did not name file and line, got: $out"
      failures=$((failures + 1))
    fi
  fi
}

run_case clean_local pass $'class A {\n    fun f(s: Svc) {\n        val n: AccessibilityNodeInfo? = s.rootInActiveWindow\n        val all = mutableListOf<AccessibilityNodeInfo>()\n    }\n}'
run_case clean_param pass $'class A {\n    fun f(n: AccessibilityNodeInfo): Int = 1\n}'
run_case clean_getter pass $'class A(private val s: Svc) {\n    private val root get() = s.rootInActiveWindow\n}'
run_case clean_comment pass $'// val lastNode: AccessibilityNodeInfo? = null\n/* var x: AccessibilityNodeInfo */\nclass A'
run_case clean_string pass $'class A { val s = "val x: AccessibilityNodeInfo" }'
run_case list_field fail $'class A {\n    val nodes = mutableListOf<AccessibilityNodeInfo>()\n}'
run_case nullable_field fail $'class A {\n    private var lastNode: AccessibilityNodeInfo? = null\n}'
run_case map_field fail $'class A {\n    val byId: MutableMap<String, AccessibilityNodeInfo> = mutableMapOf()\n}'
run_case companion_field fail $'class A {\n    companion object {\n        var cached: AccessibilityNodeInfo? = null\n    }\n}'
run_case object_field fail $'object Holder {\n    lateinit var node: AccessibilityNodeInfo\n}'
run_case top_level fail $'var node: AccessibilityNodeInfo? = null'
run_case ctor_property fail $'class A(\n    private val node: AccessibilityNodeInfo,\n)'
run_case inferred fail $'class A(s: Svc) {\n    private val root = s.rootInActiveWindow\n}'

root="$work/missing"
mkdir -p "$root"
if "$gate" "$root" >/dev/null 2>&1; then
  echo "FAIL: a missing source directory must fail"
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "check-android-node-cache self-test FAILED: $failures case(s)" >&2
  exit 1
fi
echo "check-android-node-cache self-test passed"
