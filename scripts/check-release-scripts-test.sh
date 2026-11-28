#!/usr/bin/env bash
#
# Behavior test for the release helper scripts that run without
# credentials: the codesign hook and the publish script in dry-run mode.
# The keychain and notarization scripts need a macOS runner with real
# secrets, so only their argument handling is covered here.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

failures=0

# expect NAME WANT_EXIT WANT_OUTPUT_PATTERN COMMAND... runs the command
# and compares its exit status and output.
expect() {
  local name="$1" want="$2" pattern="$3" out got=0
  shift 3
  out="$("$@" 2>&1)" || got=$?
  if [ "$got" -ne "$want" ] || ! grep -Eq -- "$pattern" <<< "$out"; then
    echo "FAIL: $name (exit $got, want $want)" >&2
    printf "  %s\n" "${out//$'\n'/$'\n  '}" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

# expect_absent NAME PATTERN COMMAND... fails when the output matches.
expect_absent() {
  local name="$1" pattern="$2" out
  shift 2
  out="$("$@" 2>&1)" || true
  if grep -Eq -- "$pattern" <<< "$out"; then
    echo "FAIL: $name" >&2
    failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

codesign_hook="$root/scripts/release-codesign.sh"
publish="$root/scripts/release-publish.sh"

touch "$work/binary"
expect "codesign skips a linux binary" 0 '^$' env -u MACOS_SIGN_IDENTITY ATOMYX_REQUIRE_SIGNING=1 "$codesign_hook" linux "$work/binary"
expect "codesign leaves a darwin binary unsigned without an identity" 0 'unsigned' env -u MACOS_SIGN_IDENTITY "$codesign_hook" darwin "$work/binary"
expect "codesign refuses an unsigned darwin binary when signing is required" 1 'MACOS_SIGN_IDENTITY is not set' env -u MACOS_SIGN_IDENTITY ATOMYX_REQUIRE_SIGNING=1 "$codesign_hook" darwin "$work/binary"

mkdir -p "$work/assets"
touch "$work/assets/SHA256SUMS" "$work/cask.rb"
dry() { env ATOMYX_RELEASE_DRY_RUN=1 GITHUB_REPOSITORY=example/repo "$publish" "$@"; }

expect "publish creates a stable release and updates the tap" 0 'DRY RUN: push .* to git@github.com:solrum/homebrew-atomyx.git' dry v1.2.0 "$work/assets" "$work/cask.rb"
expect_absent "publish marks a stable release as not a pre-release" '--prerelease' dry v1.2.0 "$work/assets" "$work/cask.rb"
expect "publish marks a hyphenated tag as a pre-release" 0 '--prerelease' dry v1.2.0-rc.1 "$work/assets" "$work/cask.rb"
expect_absent "publish leaves the tap alone for a pre-release" 'homebrew-atomyx' dry v1.2.0-rc.1 "$work/assets" "$work/cask.rb"
cat > "$work/CHANGELOG.md" <<'EOF'
# Changelog

## [Unreleased]

Pending work.

## [1.2.0] - 2026-01-01

### Added
- First line.

- Second line after a blank.

## 1.1.0

Older notes.
EOF
notes() { ATOMYX_CHANGELOG="$work/CHANGELOG.md" "$@"; }

expect "publish uses the matching changelog section as notes" 0 '--notes-file' notes dry v1.2.0 "$work/assets" "$work/cask.rb"
expect_absent "publish skips generated notes when a section matches" '--generate-notes' notes dry v1.2.0 "$work/assets" "$work/cask.rb"
section="$(notes dry v1.2.0 "$work/assets" "$work/cask.rb" | sed -n '/^DRY RUN: release notes/,/^DRY RUN: gh/p' | sed '1d;$d')"
want=$'### Added\n- First line.\n\n- Second line after a blank.'
if [ "$section" = "$want" ]; then
  echo "PASS: publish extracts exactly the matching section"
else
  echo "FAIL: publish extracts exactly the matching section" >&2
  printf "  got: %s\n" "$section" >&2
  failures=$((failures + 1))
fi
expect "publish matches an unbracketed heading without a date" 0 'Older notes' notes dry v1.1.0 "$work/assets" "$work/cask.rb"
expect_absent "publish never matches the Unreleased section" 'Pending work' notes dry v1.2.0 "$work/assets" "$work/cask.rb"
expect "publish falls back to generated notes without a section" 0 '--generate-notes' notes dry v1.3.0 "$work/assets" "$work/cask.rb"
expect_absent "publish passes no notes file without a section" '--notes-file' notes dry v1.3.0 "$work/assets" "$work/cask.rb"
expect "publish falls back for a pre-release without its own section" 0 '--generate-notes' notes dry v1.2.0-rc.1 "$work/assets" "$work/cask.rb"
expect "publish requires its arguments" 1 'usage' dry v1.2.0

stage="$root/scripts/release-stage-share.sh"
extra="$work/extra"
mkdir -p "$extra"
touch "$extra/atomyx-agent-v1.0.0.apk" "$extra/atomyx-ios-simulator-runner.zip"
printf '{\n  "archive": "atomyx-ios-simulator-runner.zip",\n  "schemaVersion": 1\n}\n' > "$extra/atomyx-ios-simulator-runner.manifest.json"
expect "stage lays out the share tree" 0 'Staged' "$stage" "$extra" "$work/share"
expect "stage puts the APK in every archive tree" 0 'atomyx-agent.apk' ls "$work/share/linux/share/atomyx/android" "$work/share/darwin/share/atomyx/android"
expect "stage puts the runner and sources in the darwin tree" 0 'manifest.json' ls "$work/share/darwin/share/atomyx/ios/simulator-runner" "$work/share/darwin/share/atomyx/ios/ios-agent/project.yml"
expect_absent "stage never copies device.env" 'device.env' find "$work/share" -type f
expect_absent "stage keeps iOS files out of the linux tree" 'ios' find "$work/share/linux" -type f
touch "$extra/atomyx-agent-v1.0.1.apk"
expect "stage refuses two APKs" 1 'exactly one' "$stage" "$extra" "$work/share2"
rm "$extra/atomyx-agent-v1.0.1.apk"
printf '{\n  "archive": "other.zip"\n}\n' > "$extra/atomyx-ios-simulator-runner.manifest.json"
expect "stage refuses a manifest that names another archive" 1 'names the archive' "$stage" "$extra" "$work/share3"
rm "$extra/atomyx-ios-simulator-runner.zip"
expect "stage refuses a missing runner archive" 1 'is missing' "$stage" "$extra" "$work/share4"

if [ "$failures" -ne 0 ]; then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "release scripts test passed"
