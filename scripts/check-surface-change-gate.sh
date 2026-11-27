#!/usr/bin/env bash
#
# Behavior test for scripts/surface-change-gate.sh. It builds throwaway
# git repositories with a golden directory, commits changes of each
# kind, and asserts that the gate passes or fails on the range, with and
# without the approval trailers, for both the pull request and the push
# range shapes.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
gate="$root/scripts/surface-change-gate.sh"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

readonly DIR="core/internal/conformance/goldens/mcp"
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
  git -C "$repo" add -A
  git -C "$repo" commit -q -m base
}

# write FILE CONTENT overwrites a golden in the fixture repo.
write() {
  printf '%s\n' "$2" > "$repo/$DIR/$1"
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
expect "schema change without trailer fails" 1 "HEAD~1..HEAD" "Surface-Change"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap

Surface-Change: clarify the tap description"
expect "schema change with trailer passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool"
expect "new tool without trailer fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool

Surface-Add: probe_tool: owner approved the probe"
expect "new tool with matching trailer passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool

Surface-Add: other_tool: wrong name"
expect "new tool with another name fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"},"swipe":{"description":"b"},"probe_tool":{"description":"p"}}'
commit "add tool

Surface-Add: probe_tool:"
expect "trailer without a reason fails" 1 "HEAD~1..HEAD" "probe_tool"

new_repo
write tool-schema.json '{"tap":{"description":"a"}}'
commit "remove tool"
expect "removed tool without trailer fails" 1 "HEAD~1..HEAD" "swipe"

new_repo
write tool-schema.json '{"tap":{"description":"a"}}'
commit "remove tool

Surface-Add: swipe: owner approved the removal"
expect "removed tool with trailer passes" 0 "HEAD~1..HEAD"

new_repo
write prompt-schema.json '{"explore_app":{"description":"x","arguments":null}}'
commit "add prompt"
expect "new prompt without trailer fails" 1 "HEAD~1..HEAD" "explore_app"

new_repo
write get-ui-tree-default.json '[{"nodes":[1]}]'
commit "change default tree"
expect "default tree change without trailer fails" 1 "HEAD~1..HEAD" "get-ui-tree-default.json"

new_repo
write get-ui-tree-default.json '[{"nodes":[1]}]'
commit "change default tree

Surface-Change: owner approved the new default"
expect "default tree change with trailer passes" 0 "HEAD~1..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap

Surface-Change: clarify the tap description"
echo x > "$repo/other.txt"
commit "later commit without trailer"
expect "trailer on an earlier commit in range passes" 0 "HEAD~2..HEAD"

new_repo
write tool-schema.json '{"tap":{"description":"changed"},"swipe":{"description":"b"}}'
commit "tighten tap

Surface-Change: this line is in the body.

Closes nothing"
expect "trailer text outside the final block fails" 1 "HEAD~1..HEAD" "Surface-Change"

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
expect "pull request range charges a feature schema change" 1 "main...feature" "Surface-Change"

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
