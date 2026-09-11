import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, ConsoleLogger } from "@atomyx/core/infra";
import type { Driver } from "@atomyx/driver/driver";
import type { CaptureConfig } from "@atomyx/shared/script";
import {
  parseScript,
  parseScenario,
  isScenarioYaml,
  ScriptRunner,
  ScenarioRunner,
  createCapture,
} from "@atomyx/script";
import type { ScenarioResult } from "@atomyx/script";
import type { DriverFactory } from "./driver.contract.js";
import type { ConfigApi, LoadedConfig, ResolvedEnvironment } from "../config/index.js";

export async function runScript(
  factory: DriverFactory,
  config: ConfigApi,
  flags: Readonly<Record<string, string | boolean | string[]>>,
): Promise<void> {
  const filePath = flags["--file"];
  if (typeof filePath !== "string") {
    process.stderr.write(
      "error: --file <path> is required for the run command.\n",
    );
    process.exit(2);
  }

  let resolvedEnvironment: ResolvedEnvironment | undefined;
  let loadedConfig: LoadedConfig | null = null;
  try {
    const loadResult = await loadResolvedEnvironment(config, flags);
    resolvedEnvironment = loadResult.resolvedEnvironment;
    loadedConfig = loadResult.loaded;
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  const launchNoReset = launchModeToNoReset(loadedConfig?.config.launch?.mode);

  let cliPreconditionsFlag: "skip" | "force" | undefined;
  try {
    cliPreconditionsFlag = resolveCliPreconditionsFlag(flags);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  const platformFlag =
    (flags["--platform"] as string) ?? resolvedEnvironment?.platform ?? "android";
  const deviceId = (flags["--device"] as string | undefined) ?? resolvedEnvironment?.deviceId;
  const proxyFlag = (flags["--proxy"] as string | undefined) ?? resolvedEnvironment?.proxy;
  const jsonOutput = !!flags["--json"];

  if (platformFlag !== "android" && platformFlag !== "ios") {
    process.stderr.write(
      `error: Unknown platform "${platformFlag}". Use --platform android or --platform ios.\n`,
    );
    process.exit(2);
  }

  let externalEnv: Record<string, string>;
  try {
    externalEnv = buildExternalEnv(flags, resolvedEnvironment);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  const absPath = resolve(filePath);
  const yamlContent = readFileSync(absPath, "utf-8");
  const isScenario = isScenarioYaml(yamlContent);

  const driver: Driver = factory.forPlatform(platformFlag, deviceId);
  const clock = new SystemClock();
  const logger = new ConsoleLogger();

  const captureConfig = parseCaptureFlag(proxyFlag);
  const networkCapture = createCapture(captureConfig);

  const clearDataOnFresh = loadedConfig?.config.launch?.clearData === true;
  const appArtifact = resolvedEnvironment?.artifact;

  const clearDataError = validateClearDataRequiresArtifact(clearDataOnFresh, appArtifact);
  if (clearDataError) {
    process.stderr.write(`error: ${clearDataError}\n`);
    process.exit(2);
  }

  try {
    await driver.connect();
    await networkCapture.start();

    const orchestra = new Orchestra({ driver, clock, logger });

    if (resolvedEnvironment?.appId) {
      await autoInstallIfMissing(orchestra, resolvedEnvironment.appId, appArtifact);
    }

    let exitCode: number;
    if (isScenario) {
      const scenario = parseScenario(yamlContent);
      const preconditionsOverride = resolvePreconditionsOverride(
        cliPreconditionsFlag,
        scenario.preconditions,
        loadedConfig?.config.preconditions,
      );
      const cwd = dirname(absPath);
      const runner = new ScenarioRunner({
        orchestra,
        clock,
        logger,
        networkCapture,
        loadScript: (rel) => readFileSync(resolve(cwd, rel), "utf-8"),
        externalEnv,
        launchNoReset,
        clearDataOnFresh,
        appArtifact,
        preconditionsOverride,
      });
      const result = await runner.run(scenario);
      if (jsonOutput) {
        process.stdout.write(JSON.stringify(stripScenarioBuffers(result), null, 2) + "\n");
      } else {
        printScenarioResult(result);
      }
      exitCode = result.ok ? 0 : 1;
    } else {
      const script = parseScript(yamlContent, externalEnv);
      const preconditionsOverride = resolvePreconditionsOverride(
        cliPreconditionsFlag,
        undefined,
        loadedConfig?.config.preconditions,
      );
      const runner = new ScriptRunner({
        orchestra,
        clock,
        logger,
        networkCapture,
        launchNoReset,
        clearDataOnFresh,
        appArtifact,
        preconditionsOverride,
      });
      const result = await runner.run(script);
      if (jsonOutput) {
        // Replace screenshot buffers with size-only metadata so the
        // JSON surface stays a reasonable size regardless of how
        // many screenshots the script captured.
        const output = {
          ...result,
          artifacts: {
            screenshots: result.artifacts
              .getScreenshots()
              .map((s) => ({ label: s.label, sizeBytes: s.data.length })),
          },
        };
        process.stdout.write(JSON.stringify(output, null, 2) + "\n");
      } else {
        printTextResult(result);
      }
      exitCode = result.ok ? 0 : 1;
    }

    await networkCapture.stop();
    await driver.disconnect();
    process.exit(exitCode);
  } catch (err) {
    await networkCapture.stop().catch(() => {});
    await driver.disconnect().catch(() => {});
    throw err;
  }
}

function stripScenarioBuffers(result: ScenarioResult): unknown {
  return {
    ...result,
    scripts: result.scripts.map((s) => ({
      ...s,
      result: s.result
        ? {
            ...s.result,
            artifacts: {
              screenshots: s.result.artifacts
                .getScreenshots()
                .map((sh) => ({ label: sh.label, sizeBytes: sh.data.length })),
            },
          }
        : undefined,
    })),
  };
}

function printScenarioResult(result: ScenarioResult): void {
  const out = process.stdout.write.bind(process.stdout);
  out(`\n${result.ok ? "PASS" : "FAIL"} — scenario "${result.scenarioName}"\n`);
  out(`  ${result.passedScripts}/${result.totalScripts} scripts passed`);
  out(` (${result.durationMs}ms)\n\n`);
  for (const s of result.scripts) {
    const icon =
      s.status === "passed"
        ? "✓"
        : s.status === "skipped"
          ? "·"
          : s.status === "errored"
            ? "!"
            : "✗";
    out(`  ${icon} [${s.scriptIndex + 1}] ${s.scriptPath} — ${s.status}`);
    if (s.durationMs > 0) out(` (${s.durationMs}ms)`);
    const failedAtStep = s.result?.failedAtStep;
    if (failedAtStep !== undefined) out(` — failed at step ${failedAtStep + 1}`);
    if (s.error) out(` — ${s.error}`);
    out("\n");
  }
  out("\n");
}

export function parseCaptureFlag(
  flag: string | undefined,
): CaptureConfig | undefined {
  if (!flag) return undefined;
  const colonIdx = flag.indexOf(":");
  if (colonIdx <= 0) {
    return { type: "file", path: flag };
  }
  return {
    type: flag.slice(0, colonIdx),
    path: flag.slice(colonIdx + 1),
  };
}

/**
 * Loads the project config, when one exists, and resolves it down to
 * the environment the run should use.
 *
 * `resolvedEnvironment` is undefined when no environment applies, in
 * which case device, platform, proxy, and variables come from CLI
 * flags alone. `loaded` is null when no config file was found at
 * all, independent of whether an environment resolved, so callers
 * that only need project-level settings (like `launch.mode`) read it
 * directly rather than through the environment. Throws when `--env`
 * cannot be honored: see `ConfigApi.selectEnvironment` for the exact
 * rules.
 */
export async function loadResolvedEnvironment(
  config: ConfigApi,
  flags: Readonly<Record<string, string | boolean | string[]>>,
): Promise<{ resolvedEnvironment: ResolvedEnvironment | undefined; loaded: LoadedConfig | null }> {
  const configPathFlag = flags["--config"] as string | undefined;
  const envNameFlag = flags["--env"] as string | undefined;

  const loaded = await config.load({ cwd: process.cwd(), configPath: configPathFlag });
  const resolvedEnvironment = config.selectEnvironment(loaded, envNameFlag);
  return { resolvedEnvironment, loaded };
}

/**
 * Maps a project config's `launch.mode` to the `noReset` value the
 * run threads into every `launchApp` step. `undefined` (no config,
 * no `launch` section, or no `mode` set) keeps the runner's own
 * built-in default, which is a plain launch — no force-stop, no
 * foreground skip — preserving the behavior a project had before
 * this mapping existed.
 */
export function launchModeToNoReset(mode: "fresh" | "attach" | undefined): boolean | undefined {
  if (mode === "fresh") return false;
  if (mode === "attach") return true;
  return undefined;
}

/**
 * Combines `--preconditions <skip|force>` and its `--skip-preconditions`
 * shorthand into a single CLI-level value. Throws when `--preconditions`
 * carries a value other than "skip" or "force", or when the shorthand
 * is combined with a `--preconditions` value that isn't "skip". The
 * caller reports the error the same way it reports every other
 * flag-validation error, writing to stderr and exiting with code 2.
 */
export function resolveCliPreconditionsFlag(
  flags: Readonly<Record<string, string | boolean | string[]>>,
): "skip" | "force" | undefined {
  const shorthand = !!flags["--skip-preconditions"];
  const valueFlag = flags["--preconditions"];

  if (valueFlag !== undefined && valueFlag !== "skip" && valueFlag !== "force") {
    throw new Error(`--preconditions expects "skip" or "force", got "${String(valueFlag)}".`);
  }
  if (shorthand && valueFlag !== undefined && valueFlag !== "skip") {
    throw new Error(`--skip-preconditions conflicts with --preconditions "${String(valueFlag)}".`);
  }
  if (shorthand) return "skip";
  if (valueFlag === "skip" || valueFlag === "force") return valueFlag;
  return undefined;
}

/**
 * Resolves the run-level precondition override from every source
 * that can set one, highest precedence first: the CLI flag, the
 * scenario's own `preconditions` field, then the project config's
 * `preconditions` field. `undefined` when none of the three sets a
 * value, which leaves every precondition's own `policy` in effect.
 */
export function resolvePreconditionsOverride(
  cli: "skip" | "force" | undefined,
  scenario: "skip" | "force" | undefined,
  config: "skip" | "force" | undefined,
): "skip" | "force" | undefined {
  return cli ?? scenario ?? config;
}

/**
 * Checks the precondition `clearAppData` needs before a run starts,
 * instead of letting the failure surface mid-launch. Clearing app
 * data requires an artifact on every platform this CLI supports: iOS
 * has no in-place clear primitive and reinstalls from the artifact,
 * and Android's clear primitive needs the app already present, which
 * an artifact is what guarantees across a fresh run. Returns the
 * error message to report when the precondition is not met, or
 * `null` when the run may proceed.
 */
export function validateClearDataRequiresArtifact(
  clearDataOnFresh: boolean,
  appArtifact: string | undefined,
): string | null {
  if (!clearDataOnFresh || appArtifact) {
    return null;
  }
  return (
    "launch.clearData is enabled, but the selected app has no artifact configured. " +
    "Clearing app data requires an artifact, because iOS reinstalls the app from it " +
    "and Android needs the app installed first. Set an artifact for this environment, " +
    "or disable launch.clearData in the config."
  );
}

/**
 * Installs `appId` from `artifact` before a run, but only when the
 * selected environment declares an artifact AND the app is not
 * already installed. Skips silently when `artifact` is undefined,
 * because a project that never configured an artifact is assumed
 * to manage installation itself (manual install, a separate CI step).
 */
export async function autoInstallIfMissing(
  orchestra: Pick<Orchestra, "isAppInstalled" | "installApp">,
  appId: string,
  artifact: string | undefined,
): Promise<void> {
  if (!artifact) return;
  const installed = await orchestra.isAppInstalled(appId);
  if (!installed) {
    await orchestra.installApp(artifact);
  }
}

/**
 * Build the caller-supplied variable set for `parseScript`. Precedence,
 * highest first: `--var` > `--var-file` > the selected config
 * environment's `vars` (plus its app id, exposed as `appId`) > the
 * script's own inline `env:` (applied inside `parseScript` itself,
 * not here).
 */
export function buildExternalEnv(
  flags: Readonly<Record<string, string | boolean | string[]>>,
  resolvedEnvironment: ResolvedEnvironment | undefined,
): Record<string, string> {
  const fromConfig: Record<string, string> = resolvedEnvironment
    ? { ...resolvedEnvironment.vars, appId: resolvedEnvironment.appId }
    : {};

  const varFileFlag = flags["--var-file"];
  const fromFile =
    typeof varFileFlag === "string" ? readVarFile(varFileFlag) : {};

  const varFlag = flags["--var"];
  const pairs = Array.isArray(varFlag)
    ? varFlag
    : typeof varFlag === "string"
      ? [varFlag]
      : [];
  const fromCli: Record<string, string> = {};
  for (const pair of pairs) {
    const eqIdx = pair.indexOf("=");
    if (eqIdx <= 0) {
      throw new Error(
        `--var expects "KEY=VALUE", got "${pair}".`,
      );
    }
    fromCli[pair.slice(0, eqIdx)] = pair.slice(eqIdx + 1);
  }

  return { ...fromConfig, ...fromFile, ...fromCli };
}

function readVarFile(path: string): Record<string, string> {
  const absPath = resolve(path);
  let raw: string;
  try {
    raw = readFileSync(absPath, "utf-8");
  } catch {
    throw new Error(`--var-file not found: ${absPath}`);
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error(`--var-file is not valid JSON: ${absPath}`);
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(
      `--var-file must contain a flat JSON object of string values: ${absPath}`,
    );
  }
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(parsed)) {
    if (typeof value !== "string") {
      throw new Error(
        `--var-file value for "${key}" must be a string: ${absPath}`,
      );
    }
    out[key] = value;
  }
  return out;
}

function printTextResult(
  result: import("@atomyx/script").ScriptResult,
): void {
  const out = process.stdout.write.bind(process.stdout);
  out(`\n${result.ok ? "PASS" : "FAIL"} — ${result.scriptName}\n`);
  out(`  ${result.passedSteps}/${result.totalSteps} steps passed`);
  out(` (${result.durationMs}ms)\n\n`);

  for (const step of result.steps) {
    const icon = step.ok ? "✓" : "✗";
    const time = `${step.durationMs}ms`;
    out(
      `  ${icon} [${step.stepIndex + 1}] ${step.command} (${time})${step.detail ? ` — ${step.detail}` : ""}\n`,
    );
  }

  if (result.failedAtStep !== undefined) {
    out(`\n  Failed at step ${result.failedAtStep + 1}\n`);
  }

  const screenshots = result.artifacts.getScreenshots();
  if (screenshots.length > 0) {
    out(`\n  Screenshots: ${screenshots.map((s) => s.label).join(", ")}\n`);
  }
  out("\n");
}
