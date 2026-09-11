import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import type { CommandResult } from "@atomyx/driver/script";
import type { Orchestra } from "@atomyx/driver/orchestra";
import type {
  Precondition,
  PreconditionCheck,
  PreconditionPolicy,
  ScriptSelector,
  ScriptStep,
  ScriptValue,
} from "@atomyx/shared/script";
import { compileScriptSelector } from "../parser/selector-compiler.js";
import { environmentFromVariables } from "../parser/variable-resolver.js";
import { parseScript } from "../parser/yaml-parser.js";

/**
 * Run-level override applied on top of every precondition's own
 * `policy`, set from the CLI `--preconditions` flag, a scenario's
 * `preconditions` field, or the project config's `preconditions`
 * field (highest precedence first). `undefined` means no override:
 * each precondition's own `policy` (default `ensure`) applies.
 */
export type PreconditionsOverride = "skip" | "force" | undefined;

export interface PreconditionRunnerDeps {
  readonly orchestra: Orchestra;
  /**
   * Execute `setup` steps in the shared execution context, the same
   * callback `handle`, `branch`, and `requires` use, so `setup` can
   * see and mutate the run's variables and captures like any other
   * flow.
   */
  readonly runSteps: (steps: readonly ScriptStep[]) => Promise<CommandResult>;
  /** Current run variables, used to resolve a file-reference `setup`. */
  readonly variables: ReadonlyMap<string, ScriptValue>;
  /**
   * Dedup state shared across the whole run, owned by the
   * `ScriptRunner` instance the same way `completedRequires` is.
   * Only an `always` (or run-level `force`) setup is recorded here,
   * because it runs unconditionally and must not repeat within one
   * run. An `ensure` setup is never recorded here: the check is its
   * own guard, and re-running it whenever the check currently fails
   * is required to recover from state that regressed mid-run.
   */
  readonly completedSetups: Set<string>;
  readonly overridePolicy: PreconditionsOverride;
  /**
   * Cooperative cancellation, threaded from `ScriptRunnerDeps.signal`.
   * Checked once per precondition, mirroring the per-step check in
   * `ScriptRunner`'s step loop.
   */
  readonly signal?: AbortSignal;
}

/**
 * Process a flow's `preconditions` in order, before its steps run.
 * Returns `{ ok: false }` on the first precondition that fails to
 * hold after its `setup` ran. The caller (the main script, a
 * required flow, or a `runFlow` sub-flow) then treats that exactly
 * like a failing step.
 *
 * Never throws for an ordinary script-authoring mistake (a missing
 * `setup` file, a check that fails to hold): every reachable path
 * returns a `CommandResult`, so a caller such as `ScriptRunner.run()`
 * always completes with a `ScriptResult` rather than an uncaught
 * exception.
 */
export async function runPreconditions(
  preconditions: readonly Precondition[] | undefined,
  deps: PreconditionRunnerDeps,
): Promise<CommandResult> {
  if (!preconditions || preconditions.length === 0) {
    return { ok: true, detail: "no preconditions" };
  }

  for (const precondition of preconditions) {
    deps.signal?.throwIfAborted();

    const effectivePolicy = resolveEffectivePolicy(
      deps.overridePolicy,
      precondition.policy,
    );

    if (effectivePolicy === "skip") continue;

    if (effectivePolicy === "always") {
      const setupResult = await runSetupDeduped(precondition, deps);
      if (!setupResult.ok) return setupResult;
      continue;
    }

    // "ensure": the check is the guard. Bypass setup entirely when
    // the check already holds.
    if (await evaluateCheck(precondition.check, deps.orchestra)) continue;

    // The check failed, so run setup now. Deliberately skip the
    // dedup set here: an earlier ensure precondition may have run
    // this exact setup already, but the device state can regress
    // between then and now (a later step navigated away, a flaky
    // gesture missed), and only re-running setup recovers it. Dedup
    // stays reserved for `always` / `force` setups, which run
    // unconditionally and therefore only need to run once.
    const setupResult = await runSetup(precondition, deps);
    if (!setupResult.ok) return setupResult;

    if (!(await evaluateCheck(precondition.check, deps.orchestra))) {
      return {
        ok: false,
        detail: `Precondition not met after setup: ${describeCheck(precondition.check)}`,
      };
    }
  }

  return { ok: true, detail: "preconditions satisfied" };
}

/**
 * Resolve a precondition's effective enforcement for this run. The
 * run-level override always wins: `skip` suppresses every
 * precondition regardless of its own `policy` (including one set to
 * `always`), and `force` runs every `setup` unconditionally
 * (including one whose own `policy` is `skip`). With no override,
 * the precondition's own `policy` applies, defaulting to `ensure`.
 */
function resolveEffectivePolicy(
  overridePolicy: PreconditionsOverride,
  ownPolicy: PreconditionPolicy | undefined,
): PreconditionPolicy {
  if (overridePolicy === "skip") return "skip";
  if (overridePolicy === "force") return "always";
  return ownPolicy ?? "ensure";
}

/**
 * Run `setup` unconditionally, resolving a file-referenced `setup`
 * into steps first. Returns a clean failure result (never throws)
 * when the referenced file is missing or the steps themselves fail.
 */
async function runSetup(
  precondition: Precondition,
  deps: PreconditionRunnerDeps,
): Promise<CommandResult> {
  const resolved = resolveSetupSteps(precondition.setup, deps.variables);
  if (!resolved.ok) return resolved;
  return deps.runSteps(resolved.steps);
}

/**
 * Run `setup` at most once per run, keyed by `setupDedupKey`. Used
 * only for `always` / run-level `force` setups, which run
 * unconditionally and therefore need the dedup guard so a setup
 * reached from two preconditions does not repeat.
 */
async function runSetupDeduped(
  precondition: Precondition,
  deps: PreconditionRunnerDeps,
): Promise<CommandResult> {
  const key = setupDedupKey(precondition.setup);
  if (deps.completedSetups.has(key)) {
    return { ok: true, detail: "setup already completed this run" };
  }

  const result = await runSetup(precondition, deps);
  if (result.ok) {
    deps.completedSetups.add(key);
  }
  return result;
}

type ResolvedSetupSteps =
  | { readonly ok: true; readonly steps: readonly ScriptStep[] }
  | { readonly ok: false; readonly detail: string };

function resolveSetupSteps(
  setup: readonly ScriptStep[] | string,
  variables: ReadonlyMap<string, ScriptValue>,
): ResolvedSetupSteps {
  if (typeof setup === "string") {
    const filePath = resolve(setup);
    let yaml: string;
    try {
      yaml = readFileSync(filePath, "utf-8");
    } catch {
      return { ok: false, detail: `Precondition setup file not found: ${filePath}` };
    }
    const parentEnv = environmentFromVariables(variables);
    return { ok: true, steps: parseScript(yaml, parentEnv).steps };
  }
  return { ok: true, steps: setup };
}

/**
 * Dedup key for a `setup`. A file reference keys on its resolved
 * absolute path, mirroring how `requires` dedups. An inline steps
 * list keys on its canonical JSON form so two preconditions that
 * author the identical inline setup coalesce onto the same key.
 * Every step object here already passed through the same parser and
 * schema, so structurally identical steps stringify identically.
 */
function setupDedupKey(setup: readonly ScriptStep[] | string): string {
  if (typeof setup === "string") {
    return `file:${resolve(setup)}`;
  }
  return `inline:${JSON.stringify(setup)}`;
}

function toSelector(value: string | ScriptSelector): ScriptSelector {
  // A bare string matches both text and label, because Flutter
  // exposes visible text as label.
  return typeof value === "string" ? { text: value, label: value } : value;
}

async function evaluateCheck(
  check: PreconditionCheck,
  orchestra: Orchestra,
): Promise<boolean> {
  if (check.visible !== undefined) {
    const selector = compileScriptSelector(toSelector(check.visible));
    const found = await orchestra.findOne(selector);
    return !!found;
  }
  if (check.notVisible !== undefined) {
    const selector = compileScriptSelector(toSelector(check.notVisible));
    const found = await orchestra.findOne(selector);
    return !found;
  }
  // The schema requires exactly one of `visible` / `notVisible`, so
  // every check built through `PreconditionSchema` already excludes
  // this branch. Fail closed rather than vacuously pass, in case a
  // caller constructs a `PreconditionCheck` outside the schema.
  return false;
}

function describeCheck(check: PreconditionCheck): string {
  if (check.visible !== undefined) {
    return `expected visible ${describeSelectorValue(check.visible)}`;
  }
  if (check.notVisible !== undefined) {
    return `expected not visible ${describeSelectorValue(check.notVisible)}`;
  }
  return "no check configured";
}

function describeSelectorValue(value: string | ScriptSelector): string {
  return typeof value === "string" ? `"${value}"` : JSON.stringify(value);
}
