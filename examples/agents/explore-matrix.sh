#!/usr/bin/env bash
#
# Explore one app on every ready device with headless agents, one agent
# per device, then group the bugs they found.
#
# Each device gets its own atomyx-mcp server, written by
# "atomyx mcp-config --devices auto --print", and its own agent process
# that sees only that server. The personas of one device run one after
# another, and the devices run in parallel. Every run is named
# <prefix>-<server>-<persona>, so "atomyx runs summary --name-prefix"
# reads the whole exploration as one list of distinct bugs.
#
# Environment:
#   ATOMYX_APP_ID         required, the application id to explore
#   ATOMYX_BIN            atomyx executable, default atomyx
#   ATOMYX_DEVICES        --devices value for mcp-config, default auto
#   ATOMYX_RUN_PREFIX     shared run name prefix, default matrix-<timestamp>
#   ATOMYX_PERSONAS_DIR   directory of persona files, default personas/
#                         next to this script
#   ATOMYX_PERSONA_NAMES  space separated persona names to run, default
#                         every file in the personas directory
#   ATOMYX_MAX_STEPS      tool call budget stated in the prompt, default 60
#   ATOMYX_AGENT_CMD      the command that starts one agent, run with
#                         bash -c. The prompt arrives on standard input.
#                         These variables are set for it:
#                           ATOMYX_MCP_CONFIG  path of the MCP config file
#                                              that holds this device's server
#                           ATOMYX_SERVER      the server name in that file
#                           ATOMYX_RUN_NAME    the run name the agent must use
#                         The default starts Claude Code headless:
#                           claude -p --mcp-config "$ATOMYX_MCP_CONFIG"
#                             --strict-mcp-config
#                             --allowedTools "mcp__$ATOMYX_SERVER"
#
# Exit code: 0 when every agent exited 0, 1 when an agent failed, 2 on
# misuse. The summary is printed in every case that got as far as
# starting agents.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

atomyx_bin="${ATOMYX_BIN:-atomyx}"
devices="${ATOMYX_DEVICES:-auto}"
prefix="${ATOMYX_RUN_PREFIX:-matrix-$(date +%Y%m%d-%H%M%S)}"
personas_dir="${ATOMYX_PERSONAS_DIR:-$here/personas}"
max_steps="${ATOMYX_MAX_STEPS:-60}"
default_cmd='claude -p --mcp-config "$ATOMYX_MCP_CONFIG" --strict-mcp-config --allowedTools "mcp__$ATOMYX_SERVER"'
agent_cmd="${ATOMYX_AGENT_CMD:-$default_cmd}"

die() {
  echo "explore-matrix: $*" >&2
  exit 2
}

[ -n "${ATOMYX_APP_ID:-}" ] || die "set ATOMYX_APP_ID to the application id to explore"
command -v jq >/dev/null 2>&1 || die "jq is required"
command -v "$atomyx_bin" >/dev/null 2>&1 || die "atomyx not found, set ATOMYX_BIN"
[ -d "$personas_dir" ] || die "personas directory not found: $personas_dir"

persona_names=()
if [ -n "${ATOMYX_PERSONA_NAMES:-}" ]; then
  read -r -a persona_names <<<"$ATOMYX_PERSONA_NAMES"
else
  for f in "$personas_dir"/*.md; do
    [ -e "$f" ] || continue
    persona_names+=("$(basename "$f" .md)")
  done
fi
[ "${#persona_names[@]}" -gt 0 ] || die "no personas found in $personas_dir"
for p in "${persona_names[@]}"; do
  [ -f "$personas_dir/$p.md" ] || die "persona file not found: $personas_dir/$p.md"
done

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

"$atomyx_bin" mcp-config --devices "$devices" --print >"$workdir/servers.json"
servers=()
while IFS= read -r name; do
  servers+=("$name")
done < <(jq -r '.mcpServers | keys[]' "$workdir/servers.json")
[ "${#servers[@]}" -gt 0 ] || die "no devices found"

build_prompt() {
  local run_name="$1" persona_file="$2"
  cat <<PROMPT
Explore the application "$ATOMYX_APP_ID" on the one device your atomyx
server drives.

1. Call start_run with the name "$run_name", exactly as written.
2. Launch the application and explore it for at most $max_steps tool calls.
3. Call report_bug for every defect you confirm on the device.
4. Call finish_run with a short summary, then stop.

Persona:

$(cat "$persona_file")
PROMPT
}

run_device() {
  local server="$1" persona run_name config
  config="$workdir/$server.json"
  jq --arg s "$server" '{mcpServers: {($s): .mcpServers[$s]}}' "$workdir/servers.json" >"$config"
  for persona in "${persona_names[@]}"; do
    run_name="$prefix-$server-$persona"
    echo "start $run_name" >&2
    build_prompt "$run_name" "$personas_dir/$persona.md" |
      ATOMYX_MCP_CONFIG="$config" ATOMYX_SERVER="$server" ATOMYX_RUN_NAME="$run_name" \
        bash -c "$agent_cmd" >"$workdir/$server-$persona.log" 2>&1 || {
      echo "failed $run_name" >&2
      tail -n 20 "$workdir/$server-$persona.log" >&2
      return 1
    }
    echo "done $run_name" >&2
  done
}

pids=()
for server in "${servers[@]}"; do
  run_device "$server" &
  pids+=("$!")
done

failures=0
for pid in "${pids[@]}"; do
  wait "$pid" || failures=$((failures + 1))
done

echo >&2
echo "Findings for runs named $prefix-*" >&2
"$atomyx_bin" runs summary --name-prefix "$prefix"

[ "$failures" -eq 0 ] || {
  echo "explore-matrix: $failures device(s) had a failed agent" >&2
  exit 1
}
