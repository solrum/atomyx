#!/usr/bin/env bash
#
# Android node cache gate: the Kotlin main sources of the Android agent
# never keep an AccessibilityNodeInfo beyond one call. A node reference goes
# stale as soon as the view tree changes, so bounds are captured at dump time
# and a fresh node is resolved for every action that needs one.
#
# Fails on a member declaration (class property, object property, companion
# field, or primary constructor property) that:
#   - mentions AccessibilityNodeInfo anywhere in its line, which covers
#     direct types, nullable types, and collections or maps of nodes
#   - or is initialized from a node-producing call (rootInActiveWindow,
#     findFocus, getChild, findAccessibilityNodeInfosBy) with no declared type
#
# Local variables and function parameters are allowed.
#
# Limits: the scan is line based with a brace stack, not a Kotlin parser.
#   - A member whose type sits on a different line than its val or var
#     keyword is not seen.
#   - A line holding a function declaration is skipped, so a property
#     declared on the same line as a fun is not seen.
#   - A node stored through a type alias or a wrapper class that does not
#     name AccessibilityNodeInfo is not seen.
#   - A custom getter (get() =) is treated as no storage, which is correct.
#   - A brace or quote inside a multi-line raw string can confuse the stack.
#
# Usage: check-android-node-cache.sh [repo-root]
# The root defaults to the git top level and is a parameter only so the
# self-test can point the gate at a fixture tree.
set -euo pipefail

root="${1:-$(git rev-parse --show-toplevel)}"
dir="$root/platforms/android-agent/app/src/main"

if [ ! -d "$dir" ]; then
  echo "android node cache gate FAILED: directory not found: $dir" >&2
  exit 1
fi

fail=0
while IFS= read -r -d '' file; do
  out="$(awk '
    BEGIN { incomment = 0; depth = 0 }
    {
      line = $0
      if (incomment) {
        i = index(line, "*/")
        if (i == 0) next
        line = substr(line, i + 2)
        incomment = 0
      }
      while ((i = index(line, "/*")) > 0) {
        rest = substr(line, i + 2)
        j = index(rest, "*/")
        if (j == 0) { line = substr(line, 1, i - 1); incomment = 1; break }
        line = substr(line, 1, i - 1) " " substr(rest, j + 2)
      }
      gsub(/"([^"\\]|\\.)*"/, "\"\"", line)
      sub(/\/\/.*/, "", line)

      ctx = (depth == 0) ? "type" : stack[depth]
      text = line
      if (ctx == "type" && line !~ /(^|[^A-Za-z0-9_])fun([^A-Za-z0-9_]|$)/ \
          && line ~ /(^|[^A-Za-z0-9_])(val|var)([^A-Za-z0-9_]|$)/ \
          && line !~ /(^|[^A-Za-z0-9_])get\(\)/) {
        if (line ~ /AccessibilityNodeInfo/ \
            || (line ~ /=/ && line !~ /(val|var)[^=]*:[^=]*=/ \
                && line ~ /(rootInActiveWindow|findFocus\(|getChild\(|findAccessibilityNodeInfosBy)/)) {
          t = text
          sub(/^[ \t]+/, "", t)
          print NR ": " t
        }
      }

      n = length(line)
      for (k = 1; k <= n; k++) {
        c = substr(line, k, 1)
        if (c == "{") {
          head = substr(line, 1, k - 1)
          depth++
          if (head ~ /(^|[^A-Za-z0-9_])(class|object|interface)([^A-Za-z0-9_]|$)/ \
              && head !~ /(^|[^A-Za-z0-9_])fun([^A-Za-z0-9_]|$)/) stack[depth] = "type"
          else stack[depth] = "code"
        } else if (c == "}") {
          if (depth > 0) depth--
        }
      }
    }
  ' "$file")"
  if [ -n "$out" ]; then
    while IFS= read -r hit; do
      echo "${file#"$root"/}:${hit%%:*}: AccessibilityNodeInfo kept in a member:${hit#*:}" >&2
    done <<<"$out"
    fail=1
  fi
done < <(find "$dir" -type f -name '*.kt' -print0)

if [ "$fail" -ne 0 ]; then
  echo "android node cache gate FAILED: capture bounds at dump time and resolve a fresh node per action." >&2
  exit 1
fi
echo "android node cache gate passed"
