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

export async function runScript(
  factory: DriverFactory,
  flags: Readonly<Record<string, string | boolean | string[]>>,
): Promise<void> {
  const filePath = flags["--file"];
  if (typeof filePath !== "string") {
    process.stderr.write(
      "error: --file <path> is required for the run command.\n",
    );
    process.exit(2);
  }

  const platformFlag = (flags["--platform"] as string) ?? "android";
  const deviceId = flags["--device"] as string | undefined;
  const proxyFlag = flags["--proxy"] as string | undefined;
  const jsonOutput = !!flags["--json"];

  if (platformFlag !== "android" && platformFlag !== "ios") {
    process.stderr.write(
      `error: Unknown platform "${platformFlag}". Use --platform android or --platform ios.\n`,
    );
    process.exit(2);
  }

  let externalEnv: Record<string, string>;
  try {
    externalEnv = buildExternalEnv(flags);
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

  try {
    await driver.connect();
    await networkCapture.start();

    const orchestra = new Orchestra({ driver, clock, logger });

    let exitCode: number;
    if (isScenario) {
      const scenario = parseScenario(yamlContent);
      const cwd = dirname(absPath);
      const runner = new ScenarioRunner({
        orchestra,
        clock,
        logger,
        networkCapture,
        loadScript: (rel) => readFileSync(resolve(cwd, rel), "utf-8"),
        externalEnv,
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
      const runner = new ScriptRunner({
        orchestra,
        clock,
        logger,
        networkCapture,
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

function parseCaptureFlag(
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
 * Build the caller-supplied variable set for `parseScript`. Precedence,
 * highest first: `--env` > `--env-file` > the script's own inline `env:`
 * (the last one is applied inside `parseScript` itself, not here).
 */
function buildExternalEnv(
  flags: Readonly<Record<string, string | boolean | string[]>>,
): Record<string, string> {
  const envFileFlag = flags["--env-file"];
  const fromFile =
    typeof envFileFlag === "string" ? readEnvFile(envFileFlag) : {};

  const envFlag = flags["--env"];
  const pairs = Array.isArray(envFlag)
    ? envFlag
    : typeof envFlag === "string"
      ? [envFlag]
      : [];
  const fromCli: Record<string, string> = {};
  for (const pair of pairs) {
    const eqIdx = pair.indexOf("=");
    if (eqIdx <= 0) {
      throw new Error(
        `--env expects "KEY=VALUE", got "${pair}".`,
      );
    }
    fromCli[pair.slice(0, eqIdx)] = pair.slice(eqIdx + 1);
  }

  return { ...fromFile, ...fromCli };
}

function readEnvFile(path: string): Record<string, string> {
  const absPath = resolve(path);
  let raw: string;
  try {
    raw = readFileSync(absPath, "utf-8");
  } catch {
    throw new Error(`--env-file not found: ${absPath}`);
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error(`--env-file is not valid JSON: ${absPath}`);
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(
      `--env-file must contain a flat JSON object of string values: ${absPath}`,
    );
  }
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(parsed)) {
    if (typeof value !== "string") {
      throw new Error(
        `--env-file value for "${key}" must be a string: ${absPath}`,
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
