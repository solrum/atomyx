#!/usr/bin/env bash
#
# Stages the share/atomyx tree that goreleaser puts into each release
# archive, so a Homebrew or archive install is self-contained.
#
# Usage: scripts/release-stage-share.sh EXTRA_DIR OUT_DIR
#
# EXTRA_DIR holds the files the earlier release jobs built: exactly one
# atomyx-agent-*.apk, the atomyx-ios-simulator-runner.zip and its
# atomyx-ios-simulator-runner.manifest.json. OUT_DIR receives one tree
# per archive operating system, laid out as the archive will hold it:
#
#   OUT_DIR/linux/share/atomyx/android/atomyx-agent.apk
#   OUT_DIR/darwin/share/atomyx/android/atomyx-agent.apk
#   OUT_DIR/darwin/share/atomyx/ios/simulator-runner/manifest.json
#   OUT_DIR/darwin/share/atomyx/ios/simulator-runner/<runner zip>
#   OUT_DIR/darwin/share/atomyx/ios/ios-agent/<tracked agent sources>
#
# The iOS agent sources are the files git tracks under
# platforms/ios-agent, limited to the entries a build needs, so a
# git-ignored file such as device.env can never reach an archive.
set -euo pipefail

extra="${1:?usage: release-stage-share.sh EXTRA_DIR OUT_DIR}"
out="${2:?usage: release-stage-share.sh EXTRA_DIR OUT_DIR}"

root="$(git rev-parse --show-toplevel)"
agent_dir="platforms/ios-agent"
agent_entries=(project.yml Makefile README.md App Tests scripts)

runner_zip="atomyx-ios-simulator-runner.zip"
runner_manifest="atomyx-ios-simulator-runner.manifest.json"

fail() {
  echo "release-stage-share: $*" >&2
  exit 1
}

shopt -s nullglob
apks=("$extra"/atomyx-agent-*.apk)
shopt -u nullglob
[ "${#apks[@]}" -eq 1 ] || fail "$extra must hold exactly one atomyx-agent-*.apk, found ${#apks[@]}"
[ -f "$extra/$runner_zip" ] || fail "$extra/$runner_zip is missing"
[ -f "$extra/$runner_manifest" ] || fail "$extra/$runner_manifest is missing"

# The host unpacks the archive the manifest names, so a manifest that
# names another file would pass here and fail on every user's machine.
named="$(sed -n 's/^[[:space:]]*"archive":[[:space:]]*"\([^"]*\)".*/\1/p' "$extra/$runner_manifest")"
[ "$named" = "$runner_zip" ] || fail "the manifest names the archive '$named', not $runner_zip"

rm -rf "$out"
for os in linux darwin; do
  mkdir -p "$out/$os/share/atomyx/android"
  cp "${apks[0]}" "$out/$os/share/atomyx/android/atomyx-agent.apk"
done

ios="$out/darwin/share/atomyx/ios"
mkdir -p "$ios/simulator-runner" "$ios/ios-agent"
cp "$extra/$runner_zip" "$ios/simulator-runner/$runner_zip"
cp "$extra/$runner_manifest" "$ios/simulator-runner/manifest.json"

for entry in "${agent_entries[@]}"; do
  git -C "$root" ls-files -z -- "$agent_dir/$entry" | while IFS= read -r -d '' file; do
    rel="${file#"$agent_dir"/}"
    mkdir -p "$ios/ios-agent/$(dirname "$rel")"
    cp -p "$root/$file" "$ios/ios-agent/$rel"
  done
done

[ -f "$ios/ios-agent/project.yml" ] || fail "no tracked project.yml under $agent_dir"
echo "Staged the share tree in $out"
