#!/usr/bin/env bash
#
# Behavior test for the Android agent gate in scripts/e2e.sh. It runs a
# copy of the script inside a scratch tree with adb, curl, and go
# replaced by stubs, and asserts that the android leg stops with the
# setup instruction before any test runs when the agent does not answer
# its health route as ready, and that it reaches the test run when the
# agent does.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/tree/scripts" "$work/tree/core" "$work/bin"
cp "$root/scripts/e2e.sh" "$work/tree/scripts/e2e.sh"
printf '#!/usr/bin/env bash\necho "skip gate: ok"\n' > "$work/tree/scripts/e2e-skip-gate.sh"

# The adb stub fails the forward when STUB_FORWARD_FAILS is set and
# otherwise prints a host port. The curl stub prints STUB_HEALTH, or
# fails when it is empty. The go stub records that the suite started.
cat > "$work/bin/adb" <<'STUB'
#!/usr/bin/env bash
if [ "$3" = "forward" ] && [ "$4" = "tcp:0" ]; then
  [ -z "${STUB_FORWARD_FAILS:-}" ] || exit 1
  echo 41234
fi
exit 0
STUB
cat > "$work/bin/curl" <<'STUB'
#!/usr/bin/env bash
[ -n "${STUB_HEALTH:-}" ] || exit 7
printf '%s' "$STUB_HEALTH"
STUB
cat > "$work/bin/go" <<'STUB'
#!/usr/bin/env bash
touch "$STUB_GO_MARKER"
STUB
chmod +x "$work/tree/scripts/e2e-skip-gate.sh" "$work/bin/adb" "$work/bin/curl" "$work/bin/go"

failures=0

fail() {
  echo "FAIL: $1" >&2
  failures=$((failures + 1))
}

# expect NAME WANT_EXIT WANT_SUITE [ENV=VALUE ...]
expect() {
  local name="$1" want="$2" want_suite="$3" out status marker="$work/go-ran"
  shift 3
  rm -f "$marker"
  set +e
  out="$(env PATH="$work/bin:$PATH" ATOMYX_ANDROID_SERIAL=s1 STUB_GO_MARKER="$marker" "$@" \
    bash "$work/tree/scripts/e2e.sh" android 2>&1)"
  status=$?
  set -e
  if [ "$status" -ne "$want" ]; then
    fail "$name: exit $status, want $want"
  fi
  if [ "$want_suite" = "no" ]; then
    [ ! -e "$marker" ] || fail "$name: the suite ran"
    printf '%s\n' "$out" | grep -qF -- "core/bin/atomyx setup --platform android --device <serial>" ||
      fail "$name: output lacks the setup instruction"
  else
    [ -e "$marker" ] || fail "$name: the suite did not run"
  fi
}

expect "forward fails" 1 no STUB_FORWARD_FAILS=1
expect "no reply" 1 no STUB_HEALTH=
expect "not ready" 1 no 'STUB_HEALTH={"ok":false,"accessibilityConnected":true}'
expect "accessibility not connected" 1 no 'STUB_HEALTH={"ok":true,"accessibilityConnected":false}'
expect "serving" 0 yes 'STUB_HEALTH={"ok":true,"accessibilityConnected":true}'

if [ "$failures" -ne 0 ]; then
  echo "check-e2e-agent-gate: ${failures} failure(s)" >&2
  exit 1
fi
echo "check-e2e-agent-gate: ok"
