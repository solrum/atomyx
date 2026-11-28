#!/usr/bin/env bash
#
# Creates or deletes the temporary keychain that holds the Developer ID
# certificate on a release runner.
#
# Usage:
#   scripts/release-keychain.sh create
#   scripts/release-keychain.sh delete
#
# create reads MACOS_CERT_P12_BASE64 and MACOS_CERT_PASSWORD, generates
# the keychain password inside the job, and exports KEYCHAIN_PATH to the
# later steps through GITHUB_ENV. delete removes the keychain that
# KEYCHAIN_PATH names and succeeds when there is nothing to remove, so
# an always() cleanup step never fails the job.
set -euo pipefail

action="${1:?usage: release-keychain.sh create|delete}"

case "$action" in
  create)
    : "${MACOS_CERT_P12_BASE64:?MACOS_CERT_P12_BASE64 is not set}"
    : "${MACOS_CERT_PASSWORD:?MACOS_CERT_PASSWORD is not set}"
    runner_temp="${RUNNER_TEMP:?RUNNER_TEMP is not set}"
    keychain="$runner_temp/atomyx-release.keychain-db"
    certificate="$runner_temp/atomyx-release-cert.p12"
    password="$(openssl rand -hex 24)"
    echo "::add-mask::$password"

    security create-keychain -p "$password" "$keychain"
    security set-keychain-settings -lut 21600 "$keychain"
    security unlock-keychain -p "$password" "$keychain"
    printf '%s' "$MACOS_CERT_P12_BASE64" | base64 --decode > "$certificate"
    security import "$certificate" -P "$MACOS_CERT_PASSWORD" -A -t cert -f pkcs12 -k "$keychain"
    rm -f "$certificate"
    security set-key-partition-list -S apple-tool:,apple: -k "$password" "$keychain" > /dev/null

    existing="$(security list-keychains -d user | tr -d '"' | tr -s ' \n' ' ')"
    # shellcheck disable=SC2086
    security list-keychains -d user -s "$keychain" $existing
    echo "KEYCHAIN_PATH=$keychain" >> "${GITHUB_ENV:?GITHUB_ENV is not set}"
    ;;
  delete)
    if [ -n "${KEYCHAIN_PATH:-}" ] && [ -e "$KEYCHAIN_PATH" ]; then
      security delete-keychain "$KEYCHAIN_PATH"
    fi
    rm -f "${RUNNER_TEMP:-/nonexistent}/atomyx-release-cert.p12" "${RUNNER_TEMP:-/nonexistent}/atomyx-notary-key.p8"
    ;;
  *)
    echo "usage: release-keychain.sh create|delete" >&2
    exit 2
    ;;
esac
