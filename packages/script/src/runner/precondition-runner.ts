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
} from "@atomyx/shared/script";
import { compileScriptSelector } from "../parser/selector-compiler.js";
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
  readonly variables: ReadonlyMap<string, string>;
  /**
   * Dedup state shared across the whole run, owned by the
   * `ScriptRunner` instance the same way `completedRequires` is, so
   * a `setup` reached from two different preconditions or flows runs
   * at most once.
   */
  readonly completedSetups: Set<string>;
  readonly overridePolicy: PreconditionsOverride;
}

/**
 * Process a flow's `preconditions` in order, before its steps run.
 * Returns `{ ok: false }` on the first precondition that fails to
 * hold after its `setup` ran. The caller (the main script, a
 * required flow, or a `runFlow` sub-flow) then treats that exactly
 * like a failing step.
 */
export async function runPreconditions(
  preconditions: readonly Precondition[] | undefined,
  deps: PreconditionRunnerDeps,
): Promise<CommandResult> {
  if (!preconditions || preconditions.length === 0) {
    return { ok: true, detail: "no preconditions" };
  }

  for (const precondition of preconditions) {
    const effectivePolicy = resolveEffectivePolicy(
      deps.overridePolicy,
      precondition.policy,
    );

    if (effectivePolicy === "skip") continue;

    if (effectivePolicy === "always") {
      const setupResult = await runSetupOnce(precondition, deps);
      if (!setupResult.ok) return setupResult;
      continue;
    }

    // "ensure": bypass setup when the check already holds.
    if (await evaluateCheck(precondition.check, deps.orchestra)) continue;

    const setupResult = await runSetupOnce(precondition, deps);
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

async function runSetupOnce(
  precondition: Precondition,
  deps: PreconditionRunnerDeps,
): Promise<CommandResult> {
  const key = setupDedupKey(precondition.setup);
  if (deps.completedSetups.has(key)) {
    return { ok: true, detail: "setup already completed this run" };
  }

  const steps = resolveSetupSteps(precondition.setup, deps.variables);
  const result = await deps.runSteps(steps);
  if (result.ok) {
    deps.completedSetups.add(key);
  }
  return result;
}

function resolveSetupSteps(
  setup: readonly ScriptStep[] | string,
  variables: ReadonlyMap<string, string>,
): readonly ScriptStep[] {
  if (typeof setup === "string") {
    const filePath = resolve(setup);
    const yaml = readFileSync(filePath, "utf-8");
    const parentEnv = Object.fromEntries(variables);
    return parseScript(yaml, parentEnv).steps;
  }
  return setup;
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
  // Neither field is set. The schema allows both to be optional, so
  // treat a malformed check as vacuously holding rather than
  // blocking every flow that reaches it.
  return true;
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
