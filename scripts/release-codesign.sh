#!/usr/bin/env bash
#
# Signs one darwin binary for a release build. goreleaser calls it as a
# post-build hook, before archiving, so the archives and the checksum
# file hold the signed bytes.
#
# Usage: scripts/release-codesign.sh OS BINARY
#
# MACOS_SIGN_IDENTITY names the Developer ID Application identity in the
# default keychain search list. When it is unset the script does nothing
# unless ATOMYX_REQUIRE_SIGNING is 1, so a local snapshot build still
# works while the release workflow can never ship an unsigned binary.
set -euo pipefail

os="${1:?usage: release-codesign.sh OS BINARY}"
binary="${2:?usage: release-codesign.sh OS BINARY}"

if [ "$os" != "darwin" ]; then
  exit 0
fi

if [ -z "${MACOS_SIGN_IDENTITY:-}" ]; then
  if [ "${ATOMYX_REQUIRE_SIGNING:-0}" = "1" ]; then
    echo "release-codesign: MACOS_SIGN_IDENTITY is not set" >&2
    exit 1
  fi
  echo "release-codesign: no signing identity, leaving $binary unsigned"
  exit 0
fi

codesign --force --options runtime --timestamp --sign "$MACOS_SIGN_IDENTITY" "$binary"
