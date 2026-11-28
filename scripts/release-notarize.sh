#!/usr/bin/env bash
#
# Submits the signed darwin binaries of a goreleaser dist directory to
# Apple for notarization and waits for the verdict.
#
# Usage: scripts/release-notarize.sh DIST_DIR SUBMISSION_ID_FILE
#
# Notarization registers the code directory hash of each signed binary
# and does not change the file, so the archives already built from the
# dist directory stay valid. The submission id is written to
# SUBMISSION_ID_FILE so the verify job can read the verdict again.
#
# Reads NOTARY_API_KEY_P8_BASE64, NOTARY_API_KEY_ID and
# NOTARY_API_ISSUER_ID. Exits non-zero unless Apple answers Accepted.
set -euo pipefail

dist="${1:?usage: release-notarize.sh DIST_DIR SUBMISSION_ID_FILE}"
id_file="${2:?usage: release-notarize.sh DIST_DIR SUBMISSION_ID_FILE}"
: "${NOTARY_API_KEY_P8_BASE64:?NOTARY_API_KEY_P8_BASE64 is not set}"
: "${NOTARY_API_KEY_ID:?NOTARY_API_KEY_ID is not set}"
: "${NOTARY_API_ISSUER_ID:?NOTARY_API_ISSUER_ID is not set}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

key="$work/notary-key.p8"
printf '%s' "$NOTARY_API_KEY_P8_BASE64" | base64 --decode > "$key"

# One directory per build target keeps the three binaries of the same
# architecture apart from the other architecture's copies.
stage="$work/stage"
mkdir -p "$stage"
count=0
for dir in "$dist"/*_darwin_*; do
  [ -d "$dir" ] || continue
  mkdir -p "$stage/$(basename "$dir")"
  cp "$dir"/* "$stage/$(basename "$dir")/"
  count=$((count + 1))
done
if [ "$count" -eq 0 ]; then
  echo "release-notarize: no darwin build directories under $dist" >&2
  exit 1
fi

ditto -c -k --keepParent "$stage" "$work/darwin-binaries.zip"

result="$work/result.json"
xcrun notarytool submit "$work/darwin-binaries.zip" \
  --key "$key" --key-id "$NOTARY_API_KEY_ID" --issuer "$NOTARY_API_ISSUER_ID" \
  --wait --output-format json > "$result"

submission_id="$(jq -r '.id' "$result")"
status="$(jq -r '.status' "$result")"
mkdir -p "$(dirname "$id_file")"
printf '%s\n' "$submission_id" > "$id_file"

if [ "$status" != "Accepted" ]; then
  echo "release-notarize: Apple answered $status for submission $submission_id" >&2
  xcrun notarytool log "$submission_id" \
    --key "$key" --key-id "$NOTARY_API_KEY_ID" --issuer "$NOTARY_API_ISSUER_ID" >&2 || true
  exit 1
fi
echo "release-notarize: submission $submission_id Accepted"
