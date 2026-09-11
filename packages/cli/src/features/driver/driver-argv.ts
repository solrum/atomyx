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
  /** True when `--help` or `-h` was passed after the command name. */
  readonly help: boolean;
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
  "list-devices": {
    "--json": "boolean",
    "--help": "boolean",
    "-h": "boolean",
  },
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
    "--report": "value",
    "--report-dir": "value",
    "--help": "boolean",
    "-h": "boolean",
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
    "--report": "value",
    "--report-dir": "value",
    "--help": "boolean",
    "-h": "boolean",
  },
};

export function parseArgv(args: readonly string[]): ParsedArgv {
  if (args.length === 0) {
    return { command: "help", flags: {}, help: true };
  }

  const first = args[0]!;
  if (first === "--help" || first === "-h") {
    return { command: "help", flags: {}, help: true };
  }
  if (first === "--version" || first === "-v") {
    return { command: "version", flags: {}, help: false };
  }
  if (!VALID_COMMANDS.has(first)) {
    throw new ArgvError(
      `Unknown command "${first}". Valid commands: ${[...VALID_COMMANDS].join(", ")}. ` +
        `The MCP server is a separate command named atomyx-mcp.`,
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

  const help = !!(flags["--help"] || flags["-h"]);
  return { command, flags, positional, help };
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

