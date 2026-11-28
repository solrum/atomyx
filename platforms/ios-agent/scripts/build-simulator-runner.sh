#!/usr/bin/env bash
#
# Builds the iOS runner for any iOS Simulator and packages it.
#
# Usage: build-simulator-runner.sh OUTPUT_DIR
#
# Writes two files into OUTPUT_DIR: the zip of the build-for-testing
# products, and the manifest that describes the toolchain they were
# built with. No signing is involved, because a simulator runner needs
# none.
set -euo pipefail

out="${1:?usage: build-simulator-runner.sh OUTPUT_DIR}"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
agent_dir="$(cd "$here/.." && pwd)"

archive_name="atomyx-ios-simulator-runner.zip"
manifest_name="atomyx-ios-simulator-runner.manifest.json"

mkdir -p "$out"
out="$(cd "$out" && pwd)"
derived="$(mktemp -d)"
trap 'rm -rf "$derived"' EXIT

cd "$agent_dir"
BUNDLE_ID="dev.atomyx.driver.host" \
CODE_SIGN_STYLE="Automatic" \
PROVISIONING_PROFILE_SPECIFIER="" \
DEV_TEAM="" \
  xcodegen generate

xcodebuild build-for-testing \
  -project AtomyxDriver.xcodeproj \
  -scheme AtomyxDriver \
  -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath "$derived"

products="$derived/Build/Products"
rm -f "$out/$archive_name"
(cd "$derived/Build" && zip -qry "$out/$archive_name" Products)

"$here/write-runner-manifest.sh" "$products" "$archive_name" "$out/$manifest_name"
echo "Wrote $out/$archive_name and $out/$manifest_name"
