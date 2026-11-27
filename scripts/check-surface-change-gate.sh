#!/usr/bin/env bash
#
# Behavior test for scripts/surface-change-gate.sh. It builds throwaway
# git repositories with a golden directory, commits changes of each
# kind, and asserts that the gate passes or fails on the range, with and
# without lines added to the approval log, for both the pull request and
# the push range shapes.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
gate="$root/scripts/surface-change-gate.sh"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

readonly DIR="core/internal/conformance/goldens/mcp"
readonly LOG="surface-approvals.txt"
failures=0
repo="$work/repo"

new_repo() {
  rm -rf "$repo"
  mkdir "$repo"
  git -C "$repo" init -q -b main
  git -C "$repo" config user.email test@example.com
  git -C "$repo" config user.name test
  git -C "$repo" config commit.gpgsign false
  mkdir -p "$repo/$DIR"
  echo '{"tap":{"description":"a"},"swipe":{"description":"b"}}' > "$repo/$DIR/tool-schema.json"
  echo '{}' > "$repo/$DIR/prompt-schema.json"
  echo '[{"nodes":[]}]' > "$repo/$DIR/get-ui-tree-default.json"
  echo '[1]' > "$repo/$DIR/device-selection.json"
  printf '# approvals\n' > "$repo/$DIR/$LOG"
  git -C "$repo" add -A
  git -C "$repo" commit -q -m base
}

# write FILE CONTENT overwrites a golden in the fixture repo.
write() {
  printf '%s\n' "$2" > "$repo/$DIR/$1"
}

# approve LINE appends LINE to the approval log in the fixture repo.
approve() {
  printf '%s\n' "$1" >> "$repo/$DIR/$LOG"
}

# commit MESSAGE commits every pending change.
commit() {
  git -C "$repo" add -A
  git -C "$repo" commit -q -m "$1"
}

# expect NAME WANT RANGE [OUTPUT_PATTERN] runs the gate and compares its
# exit status with WANT. When OUTPUT_PATTERN is given, the combined
# output must contain it.
expect() {
  local name="$1" want="$2" range="$3" pattern="${4:-}" got=0 out
  out="$(cd "$repo" && bash "$gate" "$range" 2>&1)" || got=$?
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $name (exit $got, want $want)" >&2
    echo "$out" >&2
    failures=$((failures + 1))
    return
  fi
  if [ -n "$pattern" ] && ! grep -q -- "$pattern" <<< "$out"; then
    echo "FAIL: $name (output lacks '$pattern')" >&2
    echo "$out" >&2
    failures=$((failures + 1))
    return
  fi
  echo "PASS: $name"
}

new_repo
expect "empty range" 0 "HEAD..HEAD"

new_repo
write device-selection.json '[2]'
commit "unlocked golden"
expect "unlocked golden change passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap"
expect "schema change without an approval fails" 1 "HEAD~1..HEAD" "change:"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change: clarify the tap description"
commit "tighten tap"
expect "schema change with an approval passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change:"
commit "tighten tap"
expect "change entry without a reason fails" 1 "HEAD~1..HEAD" "change:"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change:   "
commit "tighten tap"
expect "change entry with a blank reason fails" 1 "HEAD~1..HEAD" "change:"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "# change: clarify the tap description"
commit "tighten tap"
expect "commented entry does not count" 1 "HEAD~1..HEAD" "change:"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool"
expect "new tool without an approval fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
approve "add probe_tool: owner approved the probe"
commit "add tool"
expect "new tool with a matching entry passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
approve "add other_tool: wrong name"
commit "add tool"
expect "new tool with another name fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
approve "add probe_tool:"
commit "add tool"
expect "add entry without a reason fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
approve "change: owner approved the probe"
commit "add tool"
expect "change entry does not approve a new name" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"}}'
commit "remove tool"
expect "removed tool without an approval fails" 1 "HEAD~1..HEAD" "swipe"

new_repo
write tool-schema.json '{"tap":{"description":"a"}}'
approve "add swipe: owner approved the removal"
commit "remove tool"
expect "removed tool with a matching entry passes" 0 "HEAD~1..HEAD"

new_repo
write prompt-schema.json '{"explore_app":{"description":"x","arguments":null}}'
commit "add prompt"
expect "new prompt without an approval fails" 1 "HEAD~1..HEAD" "explore_app"

new_repo
write get-ui-tree-default.json '[{"nodes":[1]}]'
commit "change default tree"
expect "default tree change without an approval fails" 1 "HEAD~1..HEAD" "get-ui-tree-default.json"

new_repo
write get-ui-tree-default.json '[{"nodes":[1]}]'
approve "change: owner approved the new default"
commit "change default tree"
expect "default tree change with an approval passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change: clarify the tap description"
commit "tighten tap"
echo x > "$repo/other.txt"
commit "later commit without an approval"
expect "approval on an earlier commit in range passes" 0 "HEAD~2..HEAD"

new_repo
approve "change: approved before the range"
commit "earlier approval"
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap"
expect "entry that existed before the range does not count" 1 "HEAD~1..HEAD" "change:"

new_repo
approve "add probe_tool: approved before the range"
commit "earlier approval"
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool"
expect "add entry that existed before the range does not count" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change: clarify the tap description"
commit "tighten tap"
write tool-schema.json '{"tap":{"description":"changed again"},"swipe":{"description":"b"}}'
commit "tighten tap again"
expect "range with an approval and a later change passes" 0 "HEAD~2..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap"
expect "push range with zero before skips" 0 "0000000000000000000000000000000000000000..HEAD" "skipping"

new_repo
git -C "$repo" checkout -q -b feature
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap"
git -C "$repo" checkout -q main
write device-selection.json '[3]'
commit "main moves on"
expect "pull request range charges a feature schema change" 1 "main...feature" "change:"

new_repo
git -C "$repo" checkout -q -b feature
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
approve "change: clarify the tap description"
commit "tighten tap"
git -C "$repo" checkout -q main
write device-selection.json '[3]'
commit "main moves on"
expect "pull request range accepts a feature approval" 0 "main...feature"

new_repo
git -C "$repo" checkout -q -b feature
echo y > "$repo/other.txt"
commit "feature touches nothing frozen"
git -C "$repo" checkout -q main
write tool-schema.json '{"tap":{"description":"changed on main"},"swipe":{"description":"b"}}'
commit "main changes the schema"
expect "base side schema change is not charged to the pull request" 0 "main...feature"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap"
got=0
out="$(cd "$repo" && SURFACE_GATE_RANGE="HEAD~1..HEAD" bash "$gate" 2>&1)" || got=$?
if [ "$got" -ne 1 ]; then
  echo "FAIL: range from the environment (exit $got, want 1)" >&2
  failures=$((failures + 1))
else
  echo "PASS: range from the environment"
fi

new_repo
expect "unresolvable revision is a usage error" 2 "nope..HEAD"
expect "range without dots is a usage error" 2 "HEAD"

if [ "$failures" -ne 0 ]; then
  echo "$failures surface change gate case(s) failed" >&2
  exit 1
fi
echo "surface change gate behavior verified"
