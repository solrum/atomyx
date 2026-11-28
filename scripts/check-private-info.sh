#!/usr/bin/env bash
#
# Private information guard for a public repository. It scans the
# lines a commit range adds, plus each commit message and the author
# and committer emails, and exits 1 when anything private shows up.
#
# Usage: scripts/check-private-info.sh [--ci] <git log revision args>
#
# The revision args are handed to `git log`, so `base..head` and
# `head --not --remotes` both work.
#
# Two detectors run:
#
#   Patterns, always. A physical iPhone UDID, a legacy 40 hex UDID on a
#   line that names a UDID or device, an Apple signing identity, a
#   10 character Apple team id next to DEVELOPMENT_TEAM, DEV_TEAM or
#   ATOMYX_DEV_TEAM, and an email address outside the built-in allowed
#   set.
#
#   Exact local values, only outside CI. Values read from the ignored
#   device.env, from ATOMYX_* environment variables, from connected
#   iPhones and adb devices, and from the untracked denylist at
#   .git/info/private-denylist. CI never has these values, so it runs
#   the patterns only. Values shorter than 6 characters, empty values,
#   the default bundle id, generic signing identity names and emulator
#   serials are not used.
#
# Values listed in scripts/private-info-allowlist.txt pass. Every entry
# needs a reason comment. Findings print the commit, file, line and a
# masked value, never the full value.
set -euo pipefail

readonly MIN_VALUE_LEN=6
readonly DEFAULT_BUNDLE_ID="dev.atomyx.driver.host"

ci=0
if [ -n "${CI:-}" ]; then
  ci=1
fi
if [ "${1:-}" = "--ci" ]; then
  ci=1
  shift
fi
if [ "$#" -eq 0 ]; then
  echo "usage: check-private-info.sh [--ci] <git log revision args>" >&2
  exit 2
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
allowlist="$script_dir/private-info-allowlist.txt"
top="$(git rev-parse --show-toplevel)"
cd "$top"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
meta="$work/meta"
text="$work/text"
values="$work/values"
allowed="$work/allowed"
matches="$work/matches"
: > "$values"
: > "$allowed"
: > "$matches"

# Allowlist entries are `value  # reason`. An entry without a reason is
# a configuration error, because the reason is what keeps real values
# out of the file.
if [ -f "$allowlist" ]; then
  line_no=0
  while IFS= read -r raw || [ -n "$raw" ]; do
    line_no=$((line_no + 1))
    case "$raw" in
      ''|'#'*) continue ;;
    esac
    case "$raw" in
      *' #'*) ;;
      *)
        echo "private info guard: $allowlist line $line_no has no reason comment" >&2
        exit 2
        ;;
    esac
    entry="${raw%% #*}"
    entry="${entry%"${entry##*[![:space:]]}"}"
    [ -n "$entry" ] && printf '%s\n' "$entry" >> "$allowed"
  done < "$allowlist"
fi

# Flatten the range into two aligned files. meta holds commit, file and
# line per record, text holds the matching content, so a match found by
# grep in text maps back to its location by line number.
git log --no-merges -p --unified=0 --no-color --no-ext-diff \
  --format='@@COMMIT %H%n@@AE %ae%n@@CE %ce%n@@MSG%n%B%n@@ENDMSG' "$@" \
  | awk -v meta="$meta" -v text="$text" '
    function emit(f, l, t) {
      print commit "\t" f "\t" l > meta
      print t > text
    }
    {
      if (inmsg) {
        if ($0 == "@@ENDMSG") { inmsg = 0; next }
        mline++
        emit("(commit message)", mline, $0)
        next
      }
      if ($0 ~ /^@@COMMIT /) { commit = substr($0, 10, 8); file = ""; hdr = 0; next }
      if ($0 ~ /^@@AE /) { emit("(author email)", 0, substr($0, 6)); next }
      if ($0 ~ /^@@CE /) { emit("(committer email)", 0, substr($0, 6)); next }
      if ($0 == "@@MSG") { inmsg = 1; mline = 0; next }
      if ($0 ~ /^diff --git /) { hdr = 1; file = ""; next }
      if (hdr) {
        if ($0 ~ /^\+\+\+ /) {
          f = substr($0, 5)
          if (f == "/dev/null") f = ""
          sub(/^b\//, "", f)
          file = f
        } else if ($0 ~ /^@@ /) {
          hdr = 0
          match($0, /\+[0-9]+/)
          lineno = substr($0, RSTART + 1, RLENGTH - 1) + 0
        }
        next
      }
      if ($0 ~ /^@@ /) {
        match($0, /\+[0-9]+/)
        lineno = substr($0, RSTART + 1, RLENGTH - 1) + 0
        next
      }
      if (file != "" && substr($0, 1, 1) == "+") {
        emit(file, lineno, substr($0, 2))
        lineno++
      }
    }
  '
: >> "$meta"
: >> "$text"

# scan_pattern LABEL EXTRACT_SED GREP_FLAGS REGEX appends one line per
# match to the matches file: record number, label, secret part.
scan_pattern() {
  local label="$1" extract="$2" flags="$3" regex="$4"
  grep "$flags" "$regex" "$text" 2>/dev/null \
    | while IFS= read -r hit; do
        n="${hit%%:*}"
        value="$(printf '%s' "${hit#*:}" | sed -E "$extract")"
        printf '%s\t%s\t%s\n' "$n" "$label" "$value"
      done >> "$matches" || true
}

add_value() {
  local v="${1%$'\r'}"
  v="${v#\"}"; v="${v%\"}"; v="${v#\'}"; v="${v%\'}"
  [ "${#v}" -ge "$MIN_VALUE_LEN" ] || return 0
  case "$v" in
    "$DEFAULT_BUNDLE_ID"|"Apple Development"|"Apple Distribution"|"iPhone Developer"|"iPhone Distribution"|"Developer ID Application"|emulator-*) return 0 ;;
  esac
  printf '%s\n' "$v" >> "$values"
}

env_file_value() {
  grep -E "^[[:space:]]*(export[[:space:]]+)?$2=" "$1" 2>/dev/null | tail -n 1 | cut -d= -f2- || true
}

collect_local_values() {
  local env_file="$top/platforms/ios-agent/device.env" key var
  if [ -f "$env_file" ]; then
    for key in DEVICE_UDID DEV_TEAM BUNDLE_ID CODE_SIGN_IDENTITY PROVISIONING_PROFILE_SPECIFIER; do
      add_value "$(env_file_value "$env_file" "$key")"
    done
  fi
  for var in ATOMYX_DEV_TEAM ATOMYX_BUNDLE_ID ATOMYX_PROVISIONING_PROFILE_SPECIFIER; do
    add_value "${!var:-}"
  done
  if command -v idevice_id >/dev/null 2>&1; then
    while IFS= read -r udid; do add_value "$udid"; done < <(idevice_id -l 2>/dev/null || true)
  fi
  if command -v adb >/dev/null 2>&1; then
    while IFS= read -r serial; do add_value "$serial"; done \
      < <(adb devices 2>/dev/null | awk 'NR > 1 && $2 == "device" { print $1 }' || true)
  fi
  local denylist
  denylist="$(git rev-parse --git-path info/private-denylist)"
  if [ -f "$denylist" ]; then
    while IFS= read -r entry || [ -n "$entry" ]; do
      case "$entry" in ''|'#'*) continue ;; esac
      add_value "$entry"
    done < "$denylist"
  fi
}

keep='s/.*/&/'
scan_pattern "iPhone UDID" "$keep" -noE '0000[0-9A-Fa-f]{4}-[0-9A-Fa-f]{16}'
scan_pattern "legacy iPhone UDID" 's/^.*[^0-9A-Fa-f]([0-9A-Fa-f]{40})$/\1/' -noiE \
  '(udid|device)[^[:space:]]*[[:space:]"'"'"'=:]+[0-9A-Fa-f]{40}'
scan_pattern "Apple signing identity" "$keep" -noE \
  '(Apple Development|Apple Distribution|iPhone Developer|iPhone Distribution|Developer ID Application|Mac Developer): [^()]+ \([A-Z0-9]{10}\)'
scan_pattern "Apple team id" 's/^.*[=:][[:space:]]*"?//; s/[^A-Za-z0-9]$//' -noE \
  '(DEVELOPMENT_TEAM|DEV_TEAM|ATOMYX_DEV_TEAM)[[:space:]]*[=:][[:space:]]*"?[A-Z0-9]{10}($|[^A-Za-z0-9])'
scan_pattern "email" "$keep" -noE '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'

if [ "$ci" -eq 0 ]; then
  collect_local_values
  if [ -s "$values" ]; then
    grep -noF -f "$values" "$text" 2>/dev/null \
      | while IFS= read -r hit; do
          printf '%s\tlocal value\t%s\n' "${hit%%:*}" "${hit#*:}"
        done >> "$matches" || true
  fi
fi

report="$work/report"
awk -F'\t' -v allowed="$allowed" -v meta="$meta" '
  BEGIN {
    while ((getline e < allowed) > 0) allow[++na] = e
    nm = 0
    while ((getline m < meta) > 0) { nm++; rec[nm] = m }
  }
  function mask(v) { return (length(v) > 4 ? substr(v, 1, 4) : "") "****" }
  function listed(v,   i) {
    for (i = 1; i <= na; i++) if (index(v, allow[i]) > 0) return 1
    return 0
  }
  function builtin_email(v,   l) {
    l = tolower(v)
    if (l == "hieunn@solrum.dev" || l == "hieunn201@gmail.com") return 1
    if (l ~ /^no-?reply[^@]*@/) return 1
    if (l ~ /^[^@]*\+?[^@]*@users\.noreply\.github\.com$/) return 1
    if (l ~ /@(example\.(com|org|net)|localhost)$/) return 1
    if (l ~ /@[a-z0-9.-]*\.(test|invalid|example)$/) return 1
    if (l ~ /\.(png|jpe?g|gif|svg|webp|ico|icns|pdf)$/) return 1
    return 0
  }
  {
    n = $1; label = $2; value = $3
    if (listed(value)) next
    if (label == "email" && builtin_email(value)) next
    split(rec[n], r, "\t")
    where = r[2] (r[3] > 0 ? ":" r[3] : "")
    print "  " r[1] " " where "  " label " " mask(value)
  }
' "$matches" | sort -u > "$report"

if [ -s "$report" ]; then
  echo "private info guard FAILED: this range adds values that must not be public." >&2
  echo "  commit file:line  kind masked-value" >&2
  cat "$report" >&2
  echo "Fix: remove the value from the file or the commit message, then rewrite the commit." >&2
  echo "Keep real values in the ignored platforms/ios-agent/device.env, in ATOMYX_* environment" >&2
  echo "variables, or in .git/info/private-denylist. A synthetic value that must stay in a test" >&2
  echo "goes in scripts/private-info-allowlist.txt with a reason comment." >&2
  echo "Pattern matches are also rejected by CI, so --no-verify only delays the failure." >&2
  exit 1
fi
echo "PASS: no private information in the checked range"
