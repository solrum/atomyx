#!/usr/bin/env bash
#
# Publishes a verified release: creates the GitHub release with every
# asset, then pushes the Homebrew cask to the tap.
#
# Usage: scripts/release-publish.sh TAG ASSETS_DIR CASK_FILE
#
# A tag with a hyphen, such as v1.2.0-rc.1, is a pre-release. It creates
# a pre-release on GitHub and never touches the tap, so brew users only
# see stable versions.
#
# Reads GH_TOKEN for the release and HOMEBREW_TAP_DEPLOY_KEY, the SSH
# private key with write access to the tap. With ATOMYX_RELEASE_DRY_RUN=1
# it prints what it would run and changes nothing.
set -euo pipefail

tag="${1:?usage: release-publish.sh TAG ASSETS_DIR CASK_FILE}"
assets="${2:?usage: release-publish.sh TAG ASSETS_DIR CASK_FILE}"
cask="${3:?usage: release-publish.sh TAG ASSETS_DIR CASK_FILE}"

repo="${GITHUB_REPOSITORY:-solrum/atomyx}"
tap_url="git@github.com:solrum/homebrew-atomyx.git"
dry_run="${ATOMYX_RELEASE_DRY_RUN:-0}"

case "$tag" in
  *-*) prerelease=1 ;;
  *) prerelease=0 ;;
esac

# run prints the command in a dry run and executes it otherwise.
run() {
  if [ "$dry_run" = "1" ]; then
    echo "DRY RUN: $*"
  else
    "$@"
  fi
}

release_args=(release create "$tag" --repo "$repo" --title "$tag" --generate-notes)
if [ "$prerelease" = "1" ]; then
  release_args+=(--prerelease)
fi
run gh "${release_args[@]}" "$assets"/*

if [ "$prerelease" = "1" ]; then
  echo "release-publish: $tag is a pre-release, the tap is not updated"
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

if [ "$dry_run" = "1" ]; then
  echo "DRY RUN: push $cask to $tap_url as Casks/atomyx.rb"
  exit 0
fi

: "${HOMEBREW_TAP_DEPLOY_KEY:?HOMEBREW_TAP_DEPLOY_KEY is not set}"
key="$work/tap-key"
printf '%s\n' "$HOMEBREW_TAP_DEPLOY_KEY" > "$key"
chmod 600 "$key"
export GIT_SSH_COMMAND="ssh -i $key -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"

git clone --quiet "$tap_url" "$work/tap"
mkdir -p "$work/tap/Casks"
cp "$cask" "$work/tap/Casks/atomyx.rb"
cd "$work/tap"
git add Casks/atomyx.rb
if git diff --cached --quiet; then
  echo "release-publish: the tap already holds this cask"
  exit 0
fi
git -c user.name=atomyx-release -c "user.email=atomyx-release@localhost" \
  commit --quiet -m "atomyx $tag"
git push --quiet origin HEAD
