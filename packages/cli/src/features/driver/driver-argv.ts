export class ArgvError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ArgvError";
  }
}

export interface ParsedArgv {
  readonly command: "list-devices" | "run" | "version" | "help";
  readonly flags: Readonly<Record<string, string | boolean | string[]>>;
}

const VALID_COMMANDS = new Set(["list-devices", "run", "version", "help"]);

/**
 * How a flag consumes argv tokens:
 * - "boolean": present/absent, no value.
 * - "value": consumes the next token (or the `--flag=value` suffix);
 *   a repeated occurrence overwrites the previous one.
 * - "repeatable": same token consumption as "value", but every
 *   occurrence accumulates into a `string[]` instead of overwriting.
 *   Used by `--env`, which a caller passes once per KEY=VALUE pair.
 */
type FlagKind = "boolean" | "value" | "repeatable";

const COMMAND_FLAGS: Record<string, Record<string, FlagKind>> = {
  "list-devices": { "--json": "boolean" },
  run: {
    "--file": "value",
    "--platform": "value",
    "--device": "value",
    "--proxy": "value",
    "--json": "boolean",
    "--env": "repeatable",
    "--env-file": "value",
  },
};

export function parseArgv(args: readonly string[]): ParsedArgv {
  if (args.length === 0) {
    return { command: "help", flags: {} };
  }

  const first = args[0]!;
  if (first === "--help" || first === "-h") {
    return { command: "help", flags: {} };
  }
  if (first === "--version" || first === "-v") {
    return { command: "version", flags: {} };
  }
  if (!VALID_COMMANDS.has(first)) {
    throw new ArgvError(
      `Unknown command "${first}". Valid commands: ${[...VALID_COMMANDS].join(", ")}. ` +
        `For the MCP server, run \`atomyx mcp\` — see ` +
        `@atomyx/mcp package.`,
    );
  }

  const command = first as ParsedArgv["command"];
  const defs = COMMAND_FLAGS[command] ?? {};
  const flags: Record<string, string | boolean | string[]> = {};

  for (let i = 1; i < args.length; i++) {
    const arg = args[i]!;

    const eqIdx = arg.indexOf("=");
    if (eqIdx > 0) {
      const key = arg.slice(0, eqIdx);
      const kind = defs[key];
      if (kind === undefined) {
        throw new ArgvError(
          `Command "${command}" does not accept "${key}". ` +
            `Valid flags: ${Object.keys(defs).join(", ") || "(none)"}.`,
        );
      }
      setFlag(flags, key, kind, arg.slice(eqIdx + 1));
      continue;
    }

    const kind = defs[arg];
    if (kind === undefined) {
      throw new ArgvError(
        `Command "${command}" does not accept "${arg}". ` +
          `Valid flags: ${Object.keys(defs).join(", ") || "(none)"}.`,
      );
    }

    if (kind === "boolean") {
      flags[arg] = true;
    } else {
      const nextArg = args[i + 1];
      if (nextArg === undefined || nextArg.startsWith("--")) {
        throw new ArgvError(`Flag "${arg}" requires a value.`);
      }
      setFlag(flags, arg, kind, nextArg);
      i++;
    }
  }

  return { command, flags };
}

function setFlag(
  flags: Record<string, string | boolean | string[]>,
  key: string,
  kind: FlagKind,
  value: string,
): void {
  if (kind !== "repeatable") {
    flags[key] = value;
    return;
  }
  const existing = flags[key];
  if (Array.isArray(existing)) {
    existing.push(value);
  } else {
    flags[key] = [value];
  }
}

export function printHelp(
  write: (s: string) => void = (s) => process.stderr.write(s),
): void {
  write(`atomyx driver — device-interaction subcommands

USAGE
  atomyx driver <command> [flags]

COMMANDS
  list-devices [--json]    Enumerate connected devices.
  run [flags]              Run a YML test script.
  version                  Print version and exit.
  help                     Print this usage and exit.

RUN FLAGS
  --file <path>            Path to the YML test script (required).
  --platform <ios|android> Target platform.
  --device <id>            Device identifier as reported by list-devices.
  --proxy <type:path>      Network capture (e.g. "file:/tmp/capture.jsonl").
  --env <KEY=VALUE>        Inject a variable, available to the script as
                           \${KEY}. Repeatable. Overrides the same key
                           from --env-file and from the script's own env.
  --env-file <path>        JSON file of flat key-value string variables,
                           merged in before --env is applied.
  --json                   Output results as JSON.

MCP STDIO SERVER
  The MCP server ships as a separate binary — run \`atomyx mcp\`.

SEE ALSO
  https://atomyx.dev — documentation
`);
}
