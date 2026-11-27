#!/usr/bin/env bash
#
# Surface change gate: fails when a commit range changes the frozen MCP
# surface without the owner's recorded approval. The frozen surface is
# every golden in core/internal/conformance/goldens/mcp whose name ends
# in schema.json, plus the default get_ui_tree golden.
#
# Usage:
#   surface-change-gate.sh [RANGE]
#
# RANGE is a git range. With a three dot range such as base...head the
# commits counted are those after the merge base, which matches a pull
# request. With a two dot range such as before..sha it is exactly that
# span, which matches a push. When RANGE is omitted the environment
# variable SURFACE_GATE_RANGE is used, and failing that main...HEAD.
# A range whose start is all zeros (a push that creates a branch) has no
# base to compare with, so the gate skips it and exits 0.
#
# A change is one of two kinds:
#   - name change: a top level key of a schema golden was added or
#     removed. Every such name needs a line "add <name>: <reason>"
#     added to the approval log within the range.
#   - schema change: the content under an existing name changed, or a
#     locked golden that is not a keyed map changed. It needs a line
#     "change: <reason>" added to the approval log within the range.
#
# The approval log is core/internal/conformance/goldens/mcp/surface-approvals.txt.
# Only the lines the range adds to it count, so an entry that existed
# before the range approves nothing new. A line that starts with a hash
# sign is a comment, and an entry without a reason does not count.
set -euo pipefail

readonly GOLDEN_DIR="core/internal/conformance/goldens/mcp"
readonly DEFAULT_TREE_GOLDEN="get-ui-tree-default.json"
readonly APPROVALS_FILE="$GOLDEN_DIR/surface-approvals.txt"
readonly ZERO_SHA_PATTERN='^0+$'

range="${1:-${SURFACE_GATE_RANGE:-main...HEAD}}"

if [[ "$range" == *...* ]]; then
  start="${range%%...*}"
  end="${range##*...}"
  three_dot=1
elif [[ "$range" == *..* ]]; then
  start="${range%%..*}"
  end="${range##*..}"
  three_dot=0
else
  echo "surface-change-gate: range must contain '..' or '...': $range" >&2
  exit 2
fi
end="${end:-HEAD}"

if [[ "$start" =~ $ZERO_SHA_PATTERN ]]; then
  echo "surface-change-gate: no base commit in '$range', skipping."
  exit 0
fi

for rev in "$start" "$end"; do
  if ! git rev-parse --verify --quiet "$rev^{commit}" >/dev/null; then
    echo "surface-change-gate: cannot resolve '$rev'. A shallow checkout lacks the history, so fetch full depth." >&2
    exit 2
  fi
done

if [ "$three_dot" -eq 1 ]; then
  base="$(git merge-base "$start" "$end")" || {
    echo "surface-change-gate: no merge base between '$start' and '$end'. Fetch full depth." >&2
    exit 2
  }
else
  base="$(git rev-parse "$start")"
fi
head="$(git rev-parse "$end")"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

is_locked() {
  case "$1" in
    *schema.json | "$DEFAULT_TREE_GOLDEN") return 0 ;;
    *) return 1 ;;
  esac
}

# show_at REV PATH writes the file as of REV, or an empty file when it
# does not exist there.
show_at() {
  git show "$1:$2" 2>/dev/null || true
}

# classify BASE_FILE HEAD_FILE prints one line per difference, either
# "ADDED name", "REMOVED name", or "CHANGED name". A file that is empty
# on one side counts as an empty map. A non-map document prints
# "CHANGED -" when its content differs.
classify() {
  node -e '
    const fs = require("fs");
    const parse = (p) => {
      const text = fs.readFileSync(p, "utf8").trim();
      return text === "" ? {} : JSON.parse(text);
    };
    const isMap = (v) => v !== null && typeof v === "object" && !Array.isArray(v);
    const a = parse(process.argv[1]);
    const b = parse(process.argv[2]);
    if (!isMap(a) || !isMap(b)) {
      if (JSON.stringify(a) !== JSON.stringify(b)) console.log("CHANGED -");
      process.exit(0);
    }
    for (const k of Object.keys(b)) {
      if (!(k in a)) console.log("ADDED " + k);
      else if (JSON.stringify(a[k]) !== JSON.stringify(b[k])) console.log("CHANGED " + k);
    }
    for (const k of Object.keys(a)) {
      if (!(k in b)) console.log("REMOVED " + k);
    }
  ' "$1" "$2"
}

added_names=()
changed_files=()
while IFS= read -r path; do
  [ -n "$path" ] || continue
  is_locked "$(basename "$path")" || continue
  show_at "$base" "$path" > "$work/base.json"
  show_at "$head" "$path" > "$work/head.json"
  while read -r kind name; do
    case "$kind" in
      ADDED | REMOVED) added_names+=("$kind $name $path") ;;
      CHANGED) changed_files+=("$name $path") ;;
    esac
  done < <(classify "$work/base.json" "$work/head.json")
done < <(git diff --no-renames --name-only "$base" "$head" -- "$GOLDEN_DIR")

if [ "${#added_names[@]}" -eq 0 ] && [ "${#changed_files[@]}" -eq 0 ]; then
  echo "surface-change-gate: no frozen surface change in $range."
  exit 0
fi

approvals_file="$work/approvals.txt"
git diff --no-renames -U0 "$base" "$head" -- "$APPROVALS_FILE" \
  | sed -n -e '/^+++/d' -e 's/^+//p' > "$approvals_file"

# trim STRING prints STRING without leading or trailing whitespace.
trim() {
  local value="$1"
  value="${value#"${value%%[![:space:]]*}"}"
  value="${value%"${value##*[![:space:]]}"}"
  printf '%s' "$value"
}

# has_change_approval succeeds when a "change: reason" line with a
# non-empty reason was added to the approval log.
has_change_approval() {
  local line reason
  while IFS= read -r line; do
    case "$line" in
      change:*) ;;
      *) continue ;;
    esac
    reason="$(trim "${line#change:}")"
    [ -z "$reason" ] || return 0
  done < "$approvals_file"
  return 1
}

# has_add_approval NAME succeeds when an "add NAME: reason" line with a
# non-empty reason was added to the approval log.
has_add_approval() {
  local line rest name reason
  while IFS= read -r line; do
    case "$line" in
      "add "*) ;;
      *) continue ;;
    esac
    rest="${line#add }"
    [ "$rest" != "${rest#*:}" ] || continue
    name="$(trim "${rest%%:*}")"
    reason="$(trim "${rest#*:}")"
    if [ "$name" = "$1" ] && [ -n "$reason" ]; then
      return 0
    fi
  done < "$approvals_file"
  return 1
}

failed=0
for entry in ${added_names[@]+"${added_names[@]}"}; do
  kind="${entry%% *}"
  rest="${entry#* }"
  name="${rest%% *}"
  path="${rest#* }"
  if ! has_add_approval "$name"; then
    echo "FAIL: name '$name' ($kind) in $path needs a line 'add $name: <reason>' added to $APPROVALS_FILE in $range" >&2
    failed=1
  fi
done

for entry in ${changed_files[@]+"${changed_files[@]}"}; do
  name="${entry%% *}"
  path="${entry#* }"
  [ "$name" != "-" ] || name="the whole document"
  if ! has_change_approval; then
    echo "FAIL: schema change of '$name' in $path needs a line 'change: <reason>' added to $APPROVALS_FILE in $range" >&2
    failed=1
  fi
done

if [ "$failed" -ne 0 ]; then
  exit 1
fi
echo "surface-change-gate: frozen surface change in $range is approved."
