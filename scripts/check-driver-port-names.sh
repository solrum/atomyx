#!/usr/bin/env bash
#
# Driver port names gate: the exported method names of every interface in
# core/internal/driver, and the field names of driver.Capabilities, carry no
# platform word. The downstream agent must never know which platform it
# drives, so the port names stay platform-neutral. The detection lives in
# check-driver-port-names.go and works on the parsed syntax tree.
#
# Usage: check-driver-port-names.sh [repo-root]
# The root defaults to the git top level and is a parameter only so the
# self-test can point the gate at a fixture tree.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="${1:-$(git rev-parse --show-toplevel)}"
dir="$root/core/internal/driver"

if [ ! -d "$dir" ]; then
  echo "driver port names gate FAILED: directory not found: $dir" >&2
  exit 1
fi

# Run inside the real core module so the toolchain pinned by its go.mod is the
# one used, even when the scanned root is a fixture tree.
cd "$here/../core"
go run "$here/check-driver-port-names.go" "$dir"
