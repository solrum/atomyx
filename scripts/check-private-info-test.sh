#!/usr/bin/env bash
#
# Behavior test for scripts/check-private-info.sh and
# scripts/hooks/pre-push. It builds a throwaway git repository with a
# fake platforms/ios-agent/device.env and proves that an exact local
# value is blocked, a UDID pattern is blocked, an allowlisted synthetic
# value passes, an email outside the allowlist is blocked, a signing
# identity and a team id are blocked, output is masked, CI mode ignores
# local values but still blocks patterns, and the pre-push hook blocks a
# real `git push` to a local bare remote.
#
# The private looking strings are assembled at run time so this file
# does not itself contain a match for any pattern.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
check="$root/scripts/check-private-info.sh"
hooks="$root/scripts/hooks"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE CI
unset ATOMYX_DEV_TEAM ATOMYX_BUNDLE_ID ATOMYX_PROVISIONING_PROFILE_SPECIFIER

at="@"
exact_udid="ZQ-fake-device-98765"
exact_profile="Fixture Profile Name With Spaces"
pattern_udid="0000""8099-AABBCCDD11223344"
allowed_udid="00008110-000A1B2C3D4E5F60"
foreign_email="alice${at}acme-corp.io"
identity="Apple Dev""elopment: Jane Roe (ZZ99XX88YY)"
team_line="DEV_""TEAM=ZZ99XX88YY"

failures=0

new_repo() {
  rm -rf "$work/repo" "$work/remote.git"
  mkdir -p "$work/repo/platforms/ios-agent"
  git -C "$work/repo" init -q
  git -C "$work/repo" config user.email "test${at}example.com"
  git -C "$work/repo" config user.name test
  git -C "$work/repo" config commit.gpgsign false
  {
    echo "DEVICE_UDID=$exact_udid"
    echo "PROVISIONING_PROFILE_SPECIFIER=$exact_profile"
    echo "IPROXY_PORT=22087"
  } > "$work/repo/platforms/ios-agent/device.env"
  echo base > "$work/repo/base.txt"
  git -C "$work/repo" add base.txt
  git -C "$work/repo" commit -q -m "base"
  git -C "$work/repo" tag base
}

# commit_line CONTENT MESSAGE commits one added line.
commit_line() {
  printf '%s\n' "$1" >> "$work/repo/notes.txt"
  git -C "$work/repo" add notes.txt
  git -C "$work/repo" commit -q -m "${2:-change}"
}

# run_check NAME WANT [ARGS...] runs the check over base..HEAD and
# compares the exit status. Output lands in $work/out.
run_check() {
  local name="$1" want="$2" got=0
  shift 2
  (cd "$work/repo" && "$check" "$@" base..HEAD) > "$work/out" 2>&1 || got=$?
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $name (exit $got, want $want)" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

expect_output() {
  local name="$1" needle="$2"
  if ! grep -qF -- "$needle" "$work/out"; then
    echo "FAIL: $name (output lacks the expected text)" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

expect_no_output() {
  local name="$1" needle="$2"
  if grep -qF -- "$needle" "$work/out"; then
    echo "FAIL: $name (output leaks the full value)" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

new_repo
commit_line "an ordinary line"
run_check "passes a clean range" 0

new_repo
commit_line "see $exact_udid here"
run_check "blocks an exact device.env value" 1
expect_output "masks the exact value to four characters" "ZQ-f****"
expect_no_output "never prints the exact value" "$exact_udid"
expect_output "names the file and line" "notes.txt:1"
run_check "ci mode ignores exact local values" 0 --ci
CI=1 run_check "the CI environment variable selects ci mode" 0

new_repo
commit_line "profile $exact_profile used"
run_check "blocks a device.env value that contains spaces" 1

new_repo
commit_line "udid $pattern_udid"
run_check "blocks a UDID pattern" 1
expect_no_output "never prints the pattern value" "$pattern_udid"
run_check "ci mode still blocks a UDID pattern" 1 --ci

new_repo
commit_line "udid $allowed_udid"
run_check "passes an allowlisted synthetic UDID" 0

new_repo
commit_line "contact $foreign_email"
run_check "blocks an email outside the allowlist" 1
expect_no_output "never prints the email" "$foreign_email"

new_repo
commit_line "ok" "reach me at $foreign_email"
run_check "blocks an email in a commit message" 1
expect_output "labels the commit message" "(commit message)"

new_repo
commit_line "contact noreply${at}anthropic.com and user${at}example.com"
run_check "passes noreply and example.com emails" 0

new_repo
commit_line "ok" "owner identities hieunn${at}solrum.dev and hieunn201${at}gmail.com"
run_check "passes the owner commit identities" 0

new_repo
git -C "$work/repo" config user.email "$foreign_email"
commit_line "fine"
run_check "blocks an author email outside the allowlist" 1
expect_output "labels the author email" "(author email)"

new_repo
commit_line "sign with $identity"
run_check "blocks an Apple signing identity" 1

new_repo
commit_line "$team_line"
run_check "blocks a team id next to DEV_TEAM" 1
run_check "ci mode blocks a team id" 1 --ci

new_repo
commit_line "ABCDE12345 stands alone"
run_check "passes a bare ten character word" 0

new_repo
commit_line "$pattern_udid"
commit_line "removed again"
sed -i.bak '$d' "$work/repo/notes.txt"
rm -f "$work/repo/notes.txt.bak"
git -C "$work/repo" add notes.txt
git -C "$work/repo" commit -q -m "drop it"
run_check "blocks a value added and removed inside the range" 1

# pre-push hook against a real local bare remote.
new_repo
git init -q --bare "$work/remote.git"
git -C "$work/repo" remote add origin "$work/remote.git"
git -C "$work/repo" config core.hooksPath "$hooks"
git -C "$work/repo" push -q origin HEAD:main 2>/dev/null
commit_line "clean change"
got=0
git -C "$work/repo" push -q origin HEAD:main >/dev/null 2>&1 || got=$?
if [ "$got" -eq 0 ]; then
  echo "PASS: pre-push lets a clean push through"
else
  echo "FAIL: pre-push blocked a clean push" >&2
  failures=$((failures + 1))
fi

commit_line "udid $pattern_udid"
before="$(git -C "$work/remote.git" rev-parse main)"
got=0
git -C "$work/repo" push origin HEAD:main > "$work/out" 2>&1 || got=$?
after="$(git -C "$work/remote.git" rev-parse main)"
if [ "$got" -ne 0 ] && [ "$before" = "$after" ]; then
  echo "PASS: pre-push blocks a push that adds a UDID pattern"
else
  echo "FAIL: pre-push did not block (exit $got)" >&2
  failures=$((failures + 1))
fi
expect_no_output "pre-push output never prints the value" "$pattern_udid"

git -C "$work/repo" reset -q --hard HEAD~1
commit_line "exact $exact_udid"
got=0
git -C "$work/repo" push origin HEAD:newbranch > "$work/out" 2>&1 || got=$?
if [ "$got" -ne 0 ] && ! git -C "$work/remote.git" rev-parse -q --verify refs/heads/newbranch >/dev/null; then
  echo "PASS: pre-push blocks a new branch that adds an exact local value"
else
  echo "FAIL: pre-push let a new branch through (exit $got)" >&2
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "private info guard test: $failures failure(s)" >&2
  exit 1
fi
echo "private info guard test: all cases passed"
