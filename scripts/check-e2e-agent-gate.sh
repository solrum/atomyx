#!/usr/bin/env bash
#
# Behavior test for the Android agent gate in scripts/e2e.sh. It runs a
# copy of the script inside a scratch tree with adb, curl, and go
# replaced by stubs, and asserts that the android leg stops with the
# setup instruction before any test runs when the agent does not answer
# its health route as ready, and that it reaches the test run when the
# agent does, including when the agent answers only on a later read.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/tree/scripts" "$work/tree/core" "$work/bin"
cp "$root/scripts/e2e.sh" "$work/tree/scripts/e2e.sh"
printf '#!/usr/bin/env bash\necho "skip gate: ok"\n' > "$work/tree/scripts/e2e-skip-gate.sh"

# The adb stub fails the forward when STUB_FORWARD_FAILS is set and
# otherwise prints a host port. The curl stub counts its calls in
# STUB_CURL_COUNT and fails while the count is below STUB_HEALTH_AFTER,
# then prints STUB_HEALTH, or fails when it is empty. The sleep stub
# returns at once so retries cost no time. The go stub records that the
# suite started.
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
count=1
if [ -f "$STUB_CURL_COUNT" ]; then
  count=$(( $(cat "$STUB_CURL_COUNT") + 1 ))
fi
echo "$count" > "$STUB_CURL_COUNT"
[ "$count" -ge "${STUB_HEALTH_AFTER:-1}" ] || exit 7
[ -n "${STUB_HEALTH:-}" ] || exit 7
printf '%s' "$STUB_HEALTH"
STUB
cat > "$work/bin/sleep" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB
cat > "$work/bin/go" <<'STUB'
#!/usr/bin/env bash
touch "$STUB_GO_MARKER"
STUB
chmod +x "$work/tree/scripts/e2e-skip-gate.sh" "$work/bin/adb" "$work/bin/curl" "$work/bin/sleep" "$work/bin/go"

failures=0

fail() {
  echo "FAIL: $1" >&2
  failures=$((failures + 1))
}

# expect NAME WANT_EXIT WANT_SUITE [ENV=VALUE ...]
expect() {
  local name="$1" want="$2" want_suite="$3" out status marker="$work/go-ran" count="$work/curl-count"
  shift 3
  rm -f "$marker" "$count"
  set +e
  out="$(env PATH="$work/bin:$PATH" ATOMYX_ANDROID_SERIAL=s1 STUB_GO_MARKER="$marker" STUB_CURL_COUNT="$count" "$@" \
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
expect "serving after a retry" 0 yes STUB_HEALTH_AFTER=3 'STUB_HEALTH={"ok":true,"accessibilityConnected":true}'
expect "still starting past the last attempt" 1 no STUB_HEALTH_AFTER=99 'STUB_HEALTH={"ok":true,"accessibilityConnected":true}'

if [ "$failures" -ne 0 ]; then
  echo "check-e2e-agent-gate: ${failures} failure(s)" >&2
  exit 1
fi
echo "check-e2e-agent-gate: ok"
