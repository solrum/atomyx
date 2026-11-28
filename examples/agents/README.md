# Explore with several agents

`explore-matrix.sh` explores one app on every ready device with
headless agents, then prints the bugs they found grouped by signature.
It is a template. Atomyx core never starts an agent, so this script
owns that part and you are free to change it.

## What it does

1. Runs `atomyx mcp-config --devices auto --print` to get one MCP server
   per ready device.
2. Starts one headless agent per device. The agent sees only that
   device's server, so it cannot touch another device.
3. Runs the personas of one device one after another. Devices run in
   parallel.
4. Names every run `<prefix>-<server>-<persona>`.
5. Waits for all agents, then runs
   `atomyx runs summary --name-prefix <prefix>-`, with the trailing
   separator so a prefix never matches a longer one such as `matrix-10`.
6. Keeps each agent's full output in
   `.atomyx/explore-matrix-<prefix>/<server>-<persona>.log` under the
   current directory and prints that directory. A failed persona is
   recorded and the remaining personas still run. The exit code is 0 when
   every agent succeeded, 1 when one failed, and 2 on misuse or when no
   device is found.

## Requirements

- `atomyx` on the path, or `ATOMYX_BIN` set.
- `jq`.
- Claude Code (`claude`) for the default agent command.
- One or more ready devices, see `atomyx devices`.

## Run it

```bash
ATOMYX_APP_ID=com.example.app examples/agents/explore-matrix.sh
```

## Environment

| Variable | Default | Meaning |
|---|---|---|
| `ATOMYX_APP_ID` | none, required | Application id to explore |
| `ATOMYX_BIN` | `atomyx` | The atomyx executable |
| `ATOMYX_DEVICES` | `auto` | The `--devices` value for `mcp-config` |
| `ATOMYX_RUN_PREFIX` | `matrix-<timestamp>` | Shared run name prefix |
| `ATOMYX_PERSONAS_DIR` | `personas/` beside the script | Persona files |
| `ATOMYX_PERSONA_NAMES` | every file in the directory | Space separated subset |
| `ATOMYX_MAX_STEPS` | `60` | Tool call budget stated in the prompt |
| `ATOMYX_AGENT_CMD` | Claude Code headless | The command that starts one agent |

## Swap the agent

`ATOMYX_AGENT_CMD` runs with `bash -c`. The prompt arrives on standard
input, and these variables are set:

- `ATOMYX_MCP_CONFIG` is the config file that holds this device's server.
- `ATOMYX_SERVER` is the server name in that file.
- `ATOMYX_RUN_NAME` is the run name the agent must pass to `start_run`.

The default is:

```bash
claude -p --mcp-config "$ATOMYX_MCP_CONFIG" --strict-mcp-config --allowedTools "mcp__$ATOMYX_SERVER"
```

To check the wiring without spending tokens, use a stub:

```bash
ATOMYX_AGENT_CMD='cat >/dev/null; echo "$ATOMYX_RUN_NAME"' \
  ATOMYX_APP_ID=com.example.app examples/agents/explore-matrix.sh
```

## Personas

Each file in `personas/` holds instructions for the agent and nothing
else. A persona never sets a device condition. Add a file to add a
persona, and the name of the file is the persona name.

## Cost and load

Each agent pays for its own context, so cost grows with devices times
personas. Keep the default of one agent per device, because several
simulators on one host compete for CPU. Lower `ATOMYX_MAX_STEPS` and
use one persona for a cheap trial.

## Summary

Findings group when the lowercased title with digits replaced, the
application id, and the error code all match. An agent that ignores the
run name leaves its findings out of the summary. See
`atomyx runs summary --help`.
