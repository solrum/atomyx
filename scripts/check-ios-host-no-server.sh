#!/usr/bin/env bash
#
# iOS host no-server gate: the iOS host app never opens a listening socket
# or an HTTP server. iOS suspends an app process soon after it leaves the
# foreground, so a server in the app dies with it. The control plane runs in
# the XCUITest runner under platforms/ios-agent/Tests, which is not subject
# to that suspension and is therefore not scanned.
#
# Scans every Swift file under platforms/ios-agent/App for:
#   - the Network framework import and its listener type
#   - the socket calls bind( and listen(, and the CFSocket type
#   - the names of common embedded HTTP server libraries
#
# A pure comment line is skipped, since it cannot change behavior. A
# listener reached through a name this list does not know is not seen.
#
# Usage: check-ios-host-no-server.sh [repo-root]
# The root defaults to the git top level and is a parameter only so the
# self-test can point the gate at a fixture tree.
set -euo pipefail

root="${1:-$(git rev-parse --show-toplevel)}"
dir="$root/platforms/ios-agent/App"

if [ ! -d "$dir" ]; then
  echo "ios host no-server gate FAILED: directory not found: $dir" >&2
  exit 1
fi

pattern='import[[:space:]]+Network\b|\bNWListener\b|(^|[^A-Za-z0-9_])(bind|listen)\(|\bCFSocket|\bGCDWebServer\b|\bSwifter\b|\bHttpServer\b|\bVapor\b'

fail=0
while IFS= read -r -d '' file; do
  while IFS= read -r hit; do
    line="${hit%%:*}"
    text="${hit#*:}"
    trimmed="${text#"${text%%[![:space:]]*}"}"
    case "$trimmed" in //*|\**|/\**) continue ;; esac
    echo "${file#"$root"/}:$line: server code in the iOS host app: $trimmed" >&2
    fail=1
  done < <(grep -nE "$pattern" "$file" || true)
done < <(find "$dir" -type f -name '*.swift' -print0)

if [ "$fail" -ne 0 ]; then
  echo "ios host no-server gate FAILED: the control plane belongs in the XCUITest runner, not the host app." >&2
  exit 1
fi
echo "ios host no-server gate passed"
