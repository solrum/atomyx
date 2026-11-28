#!/usr/bin/env bash
#
# Writes the manifest that travels with a prebuilt iOS Simulator runner.
# A host reads it to decide whether the prebuilt products fit the local
# Xcode and simulator runtime before using them.
#
# Usage: write-runner-manifest.sh PRODUCTS_DIR ARCHIVE_NAME OUTPUT_FILE
#
# PRODUCTS_DIR is the Build/Products directory that xcodebuild
# build-for-testing produced. ARCHIVE_NAME is the file name of the zip
# that holds those products. The agent protocol version is read from the
# same Swift declaration the agent protocol gate checks, so the manifest
# and the runner cannot disagree.
set -euo pipefail

products="${1:?usage: write-runner-manifest.sh PRODUCTS_DIR ARCHIVE_NAME OUTPUT_FILE}"
archive="${2:?usage: write-runner-manifest.sh PRODUCTS_DIR ARCHIVE_NAME OUTPUT_FILE}"
output="${3:?usage: write-runner-manifest.sh PRODUCTS_DIR ARCHIVE_NAME OUTPUT_FILE}"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
agent_dir="$(cd "$here/.." && pwd)"

protocol_file="$agent_dir/Tests/AgentProtocol.swift"
protocol_pattern='^[[:space:]]+static let version = [0-9]+$'

protocol_count="$(grep -Ec "$protocol_pattern" "$protocol_file" || true)"
if [ "$protocol_count" != "1" ]; then
  echo "write-runner-manifest: $protocol_file must declare the version exactly once" >&2
  exit 1
fi
protocol_version="$(grep -E "$protocol_pattern" "$protocol_file" | sed -E 's/.*= ([0-9]+)$/\1/')"

target="$(sed -nE "s/^[[:space:]]+IPHONEOS_DEPLOYMENT_TARGET: '([0-9.]+)'$/\1/p" "$agent_dir/project.yml" | sort -u)"
if [ "$(printf '%s\n' "$target" | grep -c .)" != "1" ]; then
  echo "write-runner-manifest: project.yml must declare one deployment target" >&2
  exit 1
fi

# The runner executable inside the xctest bundle is the file whose
# architectures decide which simulators can load the runner.
bundle="$(find "$products" -type d -name '*.xctest' -print -quit)"
if [ -z "$bundle" ]; then
  echo "write-runner-manifest: no .xctest bundle under $products" >&2
  exit 1
fi
executable="$bundle/$(basename "$bundle" .xctest)"
architectures="$(lipo -archs "$executable")"

xcode_version="$(xcodebuild -version | sed -n 's/^Xcode //p')"
xcode_build="$(xcodebuild -version | sed -n 's/^Build version //p')"
sdk_version="$(xcrun --sdk iphonesimulator --show-sdk-version)"
sdk_build="$(xcrun --sdk iphonesimulator --show-sdk-build-version)"

arch_json="$(printf '%s' "$architectures" | tr ' ' '\n' | sed 's/.*/"&"/' | paste -sd, -)"

mkdir -p "$(dirname "$output")"
cat > "$output" <<JSON
{
  "schemaVersion": 1,
  "archive": "$archive",
  "xcodeVersion": "$xcode_version",
  "xcodeBuild": "$xcode_build",
  "sdk": "iphonesimulator$sdk_version",
  "sdkBuild": "$sdk_build",
  "deploymentTarget": "$target",
  "architectures": [$arch_json],
  "agentProtocolVersion": $protocol_version
}
JSON
