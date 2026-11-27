#!/usr/bin/env bash
#
# Behavior test for scripts/hooks/commit-msg. It builds a throwaway git
# repository, stages changes of known size, and asserts that the hook
# passes under the limit, fails over it, passes over it with a
# ATOMYX_LARGE_COMMIT reason, ignores binary files and generated
# schema files, rejects a blank reason, and does nothing during a merge, a cherry-pick or a revert. One case also
# drives a real `git commit` through core.hooksPath to prove the
# wiring.
#
# It also checks that the hook's list of generated schema files equals
# the set of schema files core/scripts/check-schema-fresh.sh
# regenerates, so the two lists cannot drift apart.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
hook="$root/scripts/hooks/commit-msg"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

failures=0

new_repo() {
  rm -rf "$work/repo"
  mkdir "$work/repo"
  git -C "$work/repo" init -q
  git -C "$work/repo" config user.email test@example.com
  git -C "$work/repo" config user.name test
  git -C "$work/repo" config commit.gpgsign false
}

# stage_lines FILE COUNT stages a new text file of COUNT lines.
stage_lines() {
  mkdir -p "$(dirname "$work/repo/$1")"
  seq 1 "$2" > "$work/repo/$1"
  git -C "$work/repo" add "$1"
}

# expect NAME WANT MESSAGE [REASON] runs the hook in the repo and
# compares its exit status with WANT (0 or 1). ATOMYX_LARGE_COMMIT is
# unset unless REASON is given, and then it is set to REASON.
expect() {
  local name="$1" want="$2" message="$3" got=0
  printf '%s\n' "$message" > "$work/msg"
  if [ "$#" -ge 4 ]; then
    (cd "$work/repo" && ATOMYX_LARGE_COMMIT="$4" "$hook" "$work/msg") >/dev/null 2>&1 || got=$?
  else
    (cd "$work/repo" && env -u ATOMYX_LARGE_COMMIT "$hook" "$work/msg") >/dev/null 2>&1 || got=$?
  fi
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $name (exit $got, want $want)" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

new_repo
stage_lines a.txt 400
expect "passes at the limit" 0 "subject"

new_repo
stage_lines a.txt 401
expect "fails over the limit" 1 "subject"

new_repo
stage_lines a.txt 401
expect "passes over the limit with a reason" 0 "subject" "one generated table"

new_repo
stage_lines a.txt 401
expect "fails when the reason is empty" 1 "subject" ""

new_repo
stage_lines a.txt 401
expect "fails when the reason is only whitespace" 1 "subject" "   "

new_repo
stage_lines a.txt 10
head -c 100000 /dev/urandom > "$work/repo/blob.bin"
printf '\0' >> "$work/repo/blob.bin"
git -C "$work/repo" add blob.bin
expect "skips binary files" 0 "subject"

new_repo
stage_lines core/internal/script/atomyx-script.schema.json 900
expect "skips generated schema files" 0 "subject"

new_repo
stage_lines core/internal/script/other.schema.json 900
expect "counts schema files that are not generated" 1 "subject"

new_repo
stage_lines a.txt 401
touch "$(cd "$work/repo" && git rev-parse --absolute-git-dir)/MERGE_HEAD"
expect "skips during a merge" 0 "subject"

new_repo
stage_lines a.txt 401
touch "$(cd "$work/repo" && git rev-parse --absolute-git-dir)/CHERRY_PICK_HEAD"
expect "skips during a cherry-pick" 0 "subject"

new_repo
stage_lines a.txt 401
touch "$(cd "$work/repo" && git rev-parse --absolute-git-dir)/REVERT_HEAD"
expect "skips during a revert" 0 "subject"

new_repo
stage_lines a.txt 401
expect "ignores a reason written in the message" 1 "$(printf 'subject\n\nLarge-Commit: one generated table')"

# The hook's generated file list must equal the schema files the schema
# freshness gate regenerates.
hook_list="$(sed -n '/^readonly GENERATED_FILES=(/,/^)/p' "$hook" | grep -Eo '"[^"]+"' | tr -d '"' | sort)"
gate_list="$(grep -E '^[A-Z_]*SCHEMA="' "$root/core/scripts/check-schema-fresh.sh" | sed -E 's/^[A-Z_]*SCHEMA="([^"]+)"$/core\/\1/' | sort)"
if [ -z "$gate_list" ] || [ "$hook_list" != "$gate_list" ]; then
  echo "FAIL: the hook's generated file list differs from the schema freshness gate's list" >&2
  echo "  hook: $(echo $hook_list)" >&2
  echo "  gate: $(echo $gate_list)" >&2
  failures=$((failures + 1))
else
  echo "PASS: the hook's generated file list matches the schema freshness gate"
fi

new_repo
mkdir "$work/repo/hooks"
cp "$hook" "$work/repo/hooks/commit-msg"
git -C "$work/repo" config core.hooksPath hooks
stage_lines a.txt 401
if git -C "$work/repo" commit -q -m "subject" >/dev/null 2>&1; then
  echo "FAIL: installed hook rejects an oversized commit" >&2
  failures=$((failures + 1))
elif ATOMYX_LARGE_COMMIT="test" git -C "$work/repo" commit -q -m "subject" >/dev/null 2>&1; then
  echo "PASS: installed hook rejects an oversized commit and accepts a stated reason"
else
  echo "FAIL: installed hook rejects the commit that states a reason" >&2
  failures=$((failures + 1))
fi

if [ "$failures" -ne 0 ]; then
  echo "commit size hook test FAILED: $failures case(s)" >&2
  exit 1
fi

echo "commit size hook test passed."
