export class ArgvError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ArgvError";
  }
}

export interface ParsedArgv {
  readonly command: "list-devices" | "run" | "suite" | "version" | "help";
  readonly flags: Readonly<Record<string, string | boolean | string[]>>;
  /** The leading positional argument, for commands that accept one (currently `suite`). */
  readonly positional?: string;
}

const VALID_COMMANDS = new Set(["list-devices", "run", "suite", "version", "help"]);

/** Commands that accept one leading positional argument before their flags. */
const COMMANDS_WITH_POSITIONAL = new Set(["suite"]);

/**
 * How a flag consumes argv tokens:
 * - "boolean": present/absent, no value.
 * - "value": consumes the next token (or the `--flag=value` suffix);
 *   a repeated occurrence overwrites the previous one.
 * - "repeatable": same token consumption as "value", but every
 *   occurrence accumulates into a `string[]` instead of overwriting.
 *   Used by `--var`, which a caller passes once per KEY=VALUE pair.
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
    "--var": "repeatable",
    "--var-file": "value",
    "--config": "value",
    "--env": "value",
    "--preconditions": "value",
    "--skip-preconditions": "boolean",
  },
  suite: {
    "--tag": "repeatable",
    "--glob": "repeatable",
    "--config": "value",
    "--env": "value",
    "--var": "repeatable",
    "--var-file": "value",
    "--preconditions": "value",
    "--skip-preconditions": "boolean",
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

  let argStart = 1;
  let positional: string | undefined;
  if (COMMANDS_WITH_POSITIONAL.has(command)) {
    const candidate = args[1];
    if (candidate !== undefined && !candidate.startsWith("--")) {
      positional = candidate;
      argStart = 2;
    }
  }

  for (let i = argStart; i < args.length; i++) {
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

  return { command, flags, positional };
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
  suite [name] [flags]     Run a named suite from the project config, or an
                           ad-hoc suite selected by --tag or --glob.
  version                  Print version and exit.
  help                     Print this usage and exit.

RUN FLAGS
  --file <path>            Path to the YML test script (required).
  --platform <ios|android> Target platform.
  --device <id>            Device identifier as reported by list-devices.
  --proxy <type:path>      Network capture (e.g. "file:/tmp/capture.jsonl").
                           Defaults to the selected config environment's
                           proxy, when one is configured.
  --config <path>          Path to an Atomyx project config file. When
                           omitted, the CLI looks for atomyx.config.yaml
                           or atomyx.config.yml starting at the current
                           directory and walking up.
  --env <name>             Select a named environment from the project
                           config. Not needed when the config declares
                           exactly one environment, which is applied
                           automatically. When the config declares zero
                           or several environments, omitting --env runs
                           with CLI flags alone.
  --var <KEY=VALUE>        Inject a variable, available to the script as
                           \${KEY}. Repeatable. Overrides the same key
                           from --var-file, from the selected config
                           environment's variables, and from the
                           script's own env.
  --var-file <path>        JSON file of flat key-value string variables,
                           merged in before --var is applied.
  --preconditions <skip|force>
                           Override every precondition's own policy for
                           this run. "skip" does nothing for every
                           precondition, and "force" runs every
                           precondition's setup unconditionally. Takes
                           precedence over the scenario's and the
                           project config's preconditions field.
  --skip-preconditions     Shorthand for --preconditions skip.
  --json                   Output results as JSON.

SUITE FLAGS
  atomyx driver suite [name] [flags]

  A suite name selects config.suites.<name> from the project config.
  Omit the name and pass --tag or --glob instead to select an ad-hoc suite.
  A name and --tag or --glob cannot be combined.

  --tag <name>             Select flows carrying this tag. Repeatable; a
                           flow matches when it carries at least one of the
                           given tags.
  --glob <pattern>         Select flows whose path matches this glob,
                           resolved against each testRoots directory in the
                           project config, or against the current directory
                           when testRoots is not set. Repeatable; a flow
                           matches when it matches at least one glob.
  --config <path>          Path to an Atomyx project config file. Same
                           discovery rule as the run command.
  --env <name>             Select a named environment from the project
                           config. Same selection rule as the run command.
  --var <KEY=VALUE>        Inject a variable, available to every flow in
                           the suite. Repeatable. Same precedence rule as
                           the run command.
  --var-file <path>        JSON file of flat key-value string variables,
                           merged in before --var is applied.
  --preconditions <skip|force>
                           Override every precondition's own policy for
                           every flow in the suite.
  --skip-preconditions     Shorthand for --preconditions skip.

  Selecting by tag alone requires testRoots in the project config, or a
  --glob to narrow the search, because a tag-only selector has no other
  way to bound which directory to scan.

  Exit codes: 0 when every flow passed, 1 when the suite ran and at least
  one flow failed, 2 when the selector matched no flows or the command was
  misused (same code as every other usage or config error).

MCP STDIO SERVER
  The MCP server ships as a separate binary — run \`atomyx mcp\`.

SEE ALSO
  https://atomyx.dev — documentation
`);
}
