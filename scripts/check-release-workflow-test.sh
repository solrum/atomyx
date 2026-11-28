#!/usr/bin/env bash
#
# Behavior test for scripts/check-release-workflow.mjs. It writes
# fixture workflows into a temporary directory and asserts that the
# gate passes when no release workflow exists, passes for a complete
# one, and fails when the notarization check is missing, when publish
# does not depend on verify, when the verify job is absent, and when a
# required command appears only in a comment. It also covers the
# main-guard job: missing, not wired into build, or without the check.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
gate="$root/scripts/check-release-workflow.mjs"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

failures=0

# write_workflow NAME NOTARIZE NEEDS [GUARD] writes a release workflow
# into a fresh directory. NOTARIZE is "yes" or "no". NEEDS is the
# publish needs line, or "none" to omit it. GUARD is "yes" (default)
# for a main-guard job that build depends on, "unwired" for a guard
# build does not depend on, "nocheck" for a guard without the ancestry
# check, or "none" for no guard job.
write_workflow() {
  local dir="$work/$1" notarize="$2" needs="$3" guard="${4:-yes}"
  rm -rf "$dir"
  mkdir -p "$dir"
  {
    echo "name: release"
    echo "jobs:"
    if [ "$guard" != "none" ]; then
      echo "  main-guard:"
      echo "    runs-on: ubuntu-latest"
      echo "    steps:"
      if [ "$guard" = "nocheck" ]; then
        echo "      - run: echo skipped"
      else
        echo "      - run: git merge-base --is-ancestor \"\$GITHUB_SHA\" origin/main"
      fi
    fi
    for producer in android-apk ios-runner; do
      echo "  $producer:"
      if [ "$guard" = "yes" ] || [ "$guard" = "nocheck" ]; then
        echo "    needs: [main-guard]"
      fi
      echo "    runs-on: ubuntu-latest"
      echo "    steps:"
      echo "      - run: echo $producer"
    done
    echo "  build:"
    if [ "$guard" = "yes" ] || [ "$guard" = "nocheck" ]; then
      echo "    needs: [main-guard, android-apk, ios-runner]"
    else
      echo "    needs: [android-apk, ios-runner]"
    fi
    echo "    runs-on: macos-latest"
    echo "    steps:"
    echo "      - uses: actions/download-artifact@v1"
    echo "        with:"
    echo "          path: release-extra"
    echo "      - run: scripts/release-stage-share.sh release-extra release-share"
    echo "      - uses: goreleaser/goreleaser-action@v1"
    echo "  verify:"
    echo "    needs: [build]"
    echo "    runs-on: macos-latest"
    echo "    steps:"
    echo "      - run: codesign --verify --strict atomyx"
    echo "      - run: codesign -dv atomyx 2>&1 | grep 'Authority=Developer ID Application'"
    if [ "$notarize" = "yes" ]; then
      echo "      - run: xcrun notarytool info \"\$ID\" | grep Accepted"
    fi
    echo "      - run: apksigner verify agent.apk"
    echo "      - run: shasum -a 256 -c SHA256SUMS"
    echo "      - run: cmp release/agent.apk share/atomyx/android/atomyx-agent.apk"
    echo "  publish:"
    if [ "$needs" != "none" ]; then
      echo "    needs: $needs"
    fi
    echo "    runs-on: ubuntu-latest"
    echo "    steps:"
    echo "      - run: gh release create"
  } > "$dir/release.yml"
}

# expect NAME WANT DIR runs the gate and compares its exit status.
expect() {
  local name="$1" want="$2" dir="$3" got=0
  node "$gate" "$dir" >/dev/null 2>&1 || got=$?
  if [ "$got" -ne "$want" ]; then
    echo "FAIL: $name (exit $got, want $want)" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

mkdir -p "$work/empty"
expect "passes when no release workflow exists" 0 "$work/empty"
expect "passes when the workflows directory is missing" 0 "$work/missing"

write_workflow complete yes "[verify]"
expect "passes for a complete release workflow" 0 "$work/complete"

write_workflow list-needs yes "[build, verify]"
expect "passes when needs lists several jobs" 0 "$work/list-needs"

write_workflow no-notarize no "[verify]"
expect "fails without the notarization check" 1 "$work/no-notarize"

write_workflow no-needs yes none
expect "fails when publish has no needs" 1 "$work/no-needs"

write_workflow wrong-needs yes "[build]"
expect "fails when publish needs another job but not verify" 1 "$work/wrong-needs"

write_workflow no-verify yes "[verify]"
sed -i.bak 's/^  verify:/  checks:/' "$work/no-verify/release.yml"
expect "fails when the verify job is absent" 1 "$work/no-verify"

write_workflow comment-only no "[verify]"
awk '{print} /^    steps:$/ && !done {print "      # xcrun notarytool info | grep Accepted"; done=1}' \
  "$work/comment-only/release.yml" > "$work/comment-only/tmp.yml"
mv "$work/comment-only/tmp.yml" "$work/comment-only/release.yml"
expect "fails when the check appears only in a comment" 1 "$work/comment-only"

write_workflow no-guard yes "[verify]" none
expect "fails without the main-guard job" 1 "$work/no-guard"

write_workflow unwired-guard yes "[verify]" unwired
expect "fails when a job does not depend on main-guard" 1 "$work/unwired-guard"

write_workflow no-ancestry yes "[verify]" nocheck
expect "fails when main-guard lacks the ancestry check" 1 "$work/no-ancestry"

write_workflow no-producer yes "[verify]"
sed -i.bak 's/needs: \[main-guard, android-apk, ios-runner\]/needs: [main-guard, android-apk]/' "$work/no-producer/release.yml"
expect "fails when build does not need the iOS runner job" 1 "$work/no-producer"

write_workflow no-stage yes "[verify]"
sed -i.bak '/release-stage-share/d' "$work/no-stage/release.yml"
expect "fails when build does not stage the share tree" 1 "$work/no-stage"

write_workflow stage-after yes "[verify]"
sed -i.bak '/release-stage-share/d;s#^      - uses: goreleaser/goreleaser-action@v1#&\n      - run: scripts/release-stage-share.sh release-extra release-share#' "$work/stage-after/release.yml"
expect "fails when the share tree is staged after goreleaser" 1 "$work/stage-after"

write_workflow no-bundle-check yes "[verify]"
sed -i.bak '/cmp release/d' "$work/no-bundle-check/release.yml"
expect "fails when verify does not check the bundled files" 1 "$work/no-bundle-check"

if [ "$failures" -ne 0 ]; then
  echo "release workflow gate test: $failures failure(s)" >&2
  exit 1
fi
echo "release workflow gate test: all cases passed"
