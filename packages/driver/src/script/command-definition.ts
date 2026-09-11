import type { Orchestra } from "../orchestra/orchestra.js";
import type { Clock } from "@atomyx/core/infra";
import type { Logger } from "@atomyx/core/infra";
import type {
  CapturedRequest,
  NetworkCapture,
  Precondition,
  ScriptArtifacts,
  ScriptDefinition,
  ScriptStep,
  ScriptValue,
} from "@atomyx/shared/script";

/**
 * Context passed to every command during script execution.
 * Mirrors `ToolContext` from core-driver-mcp but scoped to
 * the script engine's needs.
 */
export interface CommandContext {
  /** The Orchestra instance bound to the current device. */
  readonly orchestra: Orchestra;
  /** Clock for timing and sleep. */
  readonly clock: Clock;
  /** Logger for debug output. */
  readonly logger: Logger;
  /**
   * Runtime variables. Starts with env vars from script config.
   * `extract` command adds variables at runtime (API response data).
   * Available via `${name}` in subsequent steps.
   */
  readonly variables: Map<string, ScriptValue>;
  /**
   * Mutable map of captured API responses, keyed by the
   * variable name from `capture ... as: varName`. Commands
   * like `assertApi` read from this.
   */
  readonly captures: Map<string, CapturedRequest>;
  /** Network capture adapter (null when no proxy configured). */
  readonly networkCapture: NetworkCapture | null;
  /** Zero-based index of the current step. */
  readonly stepIndex: number;
  /** The full script definition (for appId, name access). */
  readonly script: ScriptDefinition;
  /**
   * The `noReset` value the `launchApp` command passes to
   * `orchestra.launchApp` when the step itself carries no override.
   * Resolved once per run from the host's launch-mode default
   * (config `launch.mode`), or `undefined` when the host sets none —
   * which is the runner's built-in default and dispatches a plain
   * launch, matching `LaunchArgs.noReset`'s tri-state. This is a
   * run-level default, not a per-step script field.
   */
  readonly launchNoReset: boolean | undefined;
  /**
   * When true, the `launchApp` command calls `orchestra.clearAppData`
   * immediately before a fresh launch (`launchNoReset === false`).
   * Resolved once per run from the host's `launch.clearData` config
   * field. Has no effect on a plain or attach launch. Defaults to
   * `false` when the host sets no override.
   */
  readonly clearDataOnFresh: boolean;
  /**
   * Installable artifact path for the script's app, when the host's
   * config declares one. Passed as `clearAppData`'s `source` option,
   * which is required on platforms with no direct data-clear
   * primitive (see `Driver.clearAppData`'s platform notes).
   * `undefined` when the host config declares no artifact for this
   * app.
   */
  readonly appArtifact: string | undefined;
  /** Artifact collector for screenshots and evidence. */
  readonly artifacts: ScriptArtifacts;
  /**
   * Execute nested steps (used by handle/branch do blocks).
   * Provided by the runner — commands should not implement this.
   */
  readonly runSteps: (steps: readonly ScriptStep[]) => Promise<CommandResult>;
  /**
   * Process a flow's preconditions before running its steps: evaluate
   * each `check`, run `setup` when needed, and re-check afterward.
   * Dedup and the run-level skip-or-force override are owned by the
   * runner and shared across the whole run, so a `setup` referenced
   * from more than one flow still runs at most once. Used by
   * `runFlow` to gate a sub-flow's steps the same way the runner
   * gates the main script's own steps. Provided by the runner,
   * because commands should not implement this themselves.
   */
  readonly runPreconditions: (
    preconditions: readonly Precondition[] | undefined,
  ) => Promise<CommandResult>;
}

/**
 * Result of executing a single script command.
 */
export interface CommandResult {
  /** Whether the command succeeded. */
  readonly ok: boolean;
  /** Human-readable detail (reason on failure, info on success). */
  readonly detail?: string;
}

/**
 * Definition of a script command. Each command is one file in
 * `commands/` + one entry in `DEFAULT_COMMANDS`.
 *
 * Adding a new command:
 * 1. Create `commands/my-command.command.ts` with `defineCommand`.
 * 2. Append to `DEFAULT_COMMANDS` in `commands/index.ts`.
 */
export interface CommandDefinition<TArgs = unknown> {
  /** Command name — must match `ScriptStep.command`. */
  readonly command: string;
  /** Execute the command against the current device. */
  execute(args: TArgs, ctx: CommandContext): Promise<CommandResult>;
}

/**
 * Identity function for type inference — returns its argument
 * unchanged but forces TypeScript to infer TArgs from the
 * execute callback. Same pattern as `defineTool` in
 * core-driver-mcp.
 */
export function defineCommand<TArgs>(
  def: CommandDefinition<TArgs>,
): CommandDefinition<TArgs> {
  return def;
}

/** Type-erased command for use in registry arrays. */
export type AnyCommandDefinition = CommandDefinition<unknown>;
