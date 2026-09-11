import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, NoopLogger } from "@atomyx/core/infra";
import { MockDriver } from "@atomyx/driver/testing";
import type { ScenarioResult, ScriptResult } from "@atomyx/script";
import type { ScriptArtifacts } from "@atomyx/shared/script";
import {
  autoInstallIfMissing,
  buildReportMetadata,
  collectScenarioScreenshots,
  collectScriptScreenshots,
  generateRunId,
  launchModeToNoReset,
  parseReportFormats,
  resolveCliPreconditionsFlag,
  resolvePreconditionsOverride,
  resolveReportOptions,
  validateClearDataRequiresArtifact,
} from "./driver-run-script.js";

function artifacts(screenshots: readonly { label: string; data: Uint8Array }[]): ScriptArtifacts {
  return {
    addScreenshot() {
      /* not exercised by these fixtures */
    },
    getScreenshots: () => screenshots,
  };
}

describe("resolveCliPreconditionsFlag", () => {
  it("returns undefined when neither flag is set", () => {
    assert.equal(resolveCliPreconditionsFlag({}), undefined);
  });

  it("returns the --preconditions value", () => {
    assert.equal(resolveCliPreconditionsFlag({ "--preconditions": "skip" }), "skip");
    assert.equal(resolveCliPreconditionsFlag({ "--preconditions": "force" }), "force");
  });

  it("returns 'skip' for --skip-preconditions", () => {
    assert.equal(resolveCliPreconditionsFlag({ "--skip-preconditions": true }), "skip");
  });

  it("accepts --skip-preconditions alongside --preconditions skip", () => {
    assert.equal(
      resolveCliPreconditionsFlag({
        "--skip-preconditions": true,
        "--preconditions": "skip",
      }),
      "skip",
    );
  });

  it("throws for an invalid --preconditions value", () => {
    assert.throws(
      () => resolveCliPreconditionsFlag({ "--preconditions": "always" }),
      /expects "skip" or "force"/,
    );
  });

  it("throws when --skip-preconditions conflicts with --preconditions force", () => {
    assert.throws(
      () =>
        resolveCliPreconditionsFlag({
          "--skip-preconditions": true,
          "--preconditions": "force",
        }),
      /conflicts/,
    );
  });
});

describe("resolvePreconditionsOverride", () => {
  it("returns undefined when no source sets a value", () => {
    assert.equal(resolvePreconditionsOverride(undefined, undefined, undefined), undefined);
  });

  it("the CLI flag wins over the scenario field and the config field", () => {
    assert.equal(resolvePreconditionsOverride("force", "skip", "skip"), "force");
  });

  it("the scenario field wins over the config field when the CLI flag is unset", () => {
    assert.equal(resolvePreconditionsOverride(undefined, "force", "skip"), "force");
  });

  it("falls back to the config field when neither CLI nor scenario set a value", () => {
    assert.equal(resolvePreconditionsOverride(undefined, undefined, "force"), "force");
  });
});

describe("launchModeToNoReset", () => {
  it("maps 'fresh' to noReset: false", () => {
    assert.equal(launchModeToNoReset("fresh"), false);
  });

  it("maps 'attach' to noReset: true", () => {
    assert.equal(launchModeToNoReset("attach"), true);
  });

  it("maps undefined (no config, or config with no launch section) to undefined so the runner's own attach default applies", () => {
    assert.equal(launchModeToNoReset(undefined), undefined);
  });
});

describe("validateClearDataRequiresArtifact", () => {
  it("fails fast when clearData is enabled with no artifact", () => {
    const error = validateClearDataRequiresArtifact(true, undefined);
    assert.ok(error);
    assert.match(error, /launch\.clearData/);
    assert.match(error, /artifact/);
  });

  it("passes when clearData is enabled and an artifact is configured", () => {
    assert.equal(validateClearDataRequiresArtifact(true, "/builds/app.apk"), null);
  });

  it("passes when clearData is disabled, regardless of artifact", () => {
    assert.equal(validateClearDataRequiresArtifact(false, undefined), null);
    assert.equal(validateClearDataRequiresArtifact(false, "/builds/app.apk"), null);
  });
});

describe("autoInstallIfMissing", () => {
  function buildOrchestra() {
    const driver = new MockDriver();
    const orchestra = new Orchestra({ driver, clock: new SystemClock(), logger: new NoopLogger() });
    return { driver, orchestra };
  }

  it("installs when an artifact is configured and the app is not installed", async () => {
    const { driver, orchestra } = buildOrchestra();

    await autoInstallIfMissing(orchestra, "com.example.app", "/builds/app.apk");

    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["isAppInstalled", "installApp"],
    );
    assert.ok(driver.installedApps.has("/builds/app.apk"));
  });

  it("does not install when the app is already installed", async () => {
    const { driver, orchestra } = buildOrchestra();
    driver.installedApps.add("com.example.app");

    await autoInstallIfMissing(orchestra, "com.example.app", "/builds/app.apk");

    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["isAppInstalled"],
    );
  });

  it("skips silently when no artifact is configured", async () => {
    const { driver, orchestra } = buildOrchestra();

    await autoInstallIfMissing(orchestra, "com.example.app", undefined);

    assert.deepEqual(driver.calls, []);
  });
});

describe("resolveReportOptions", () => {
  it("returns undefined when neither the CLI nor the config requests a report", () => {
    assert.equal(resolveReportOptions({}, undefined), undefined);
  });

  it("uses the config's report block when the CLI sets nothing", () => {
    const options = resolveReportOptions({}, { formats: ["html"], outDir: "./reports" });
    assert.deepEqual(options, { formats: ["html"], outDir: "./reports" });
  });

  it("the CLI --report flag overrides the config's formats", () => {
    const options = resolveReportOptions(
      { "--report": "json" },
      { formats: ["html"], outDir: "./reports" },
    );
    assert.deepEqual(options, { formats: ["json"], outDir: "./reports" });
  });

  it("the CLI --report-dir flag overrides the config's outDir", () => {
    const options = resolveReportOptions(
      { "--report-dir": "./out" },
      { formats: ["html"], outDir: "./reports" },
    );
    assert.deepEqual(options, { formats: ["html"], outDir: "./out" });
  });

  it("--report-dir alone enables reporting with a default html format", () => {
    const options = resolveReportOptions({ "--report-dir": "./out" }, undefined);
    assert.deepEqual(options, { formats: ["html"], outDir: "./out" });
  });

  it("throws when reporting is enabled but no output directory is set", () => {
    assert.throws(
      () => resolveReportOptions({ "--report": "html" }, undefined),
      /no output directory is set/,
    );
  });
});

describe("parseReportFormats", () => {
  it("parses a single format", () => {
    assert.deepEqual(parseReportFormats("html"), ["html"]);
  });

  it("parses a comma-separated list and dedupes", () => {
    assert.deepEqual(parseReportFormats("html,json,html"), ["html", "json"]);
  });

  it("trims whitespace around each format", () => {
    assert.deepEqual(parseReportFormats(" html , json "), ["html", "json"]);
  });

  it("throws for an unrecognized format", () => {
    assert.throws(() => parseReportFormats("xml"), /not recognized/);
  });

  it("throws when the flag was given with no value", () => {
    assert.throws(() => parseReportFormats(true), /expects a comma-separated list/);
  });
});

describe("generateRunId", () => {
  it("is filesystem-safe and stable in shape", () => {
    const id = generateRunId(new Date("2026-09-11T00:00:00.000Z"));
    assert.match(id, /^2026-09-11t00-00-00-000z-[a-z0-9]+$/);
  });

  it("produces distinct ids for the same instant across calls", () => {
    const at = new Date("2026-09-11T00:00:00.000Z");
    const a = generateRunId(at);
    const b = generateRunId(at);
    assert.notEqual(a, b);
  });
});

describe("buildReportMetadata", () => {
  it("assembles metadata from a run's known facts", () => {
    const runStartedAt = new Date("2026-09-11T00:00:00.000Z");
    const finishedAt = new Date("2026-09-11T00:00:01.000Z");
    const metadata = buildReportMetadata({
      runStartedAt,
      finishedAt,
      durationMs: 1000,
      label: "login flow",
      command: "run",
      resolvedEnvironment: undefined,
      platform: "android",
      deviceId: "emulator-5554",
    });

    assert.equal(metadata.label, "login flow");
    assert.equal(metadata.command, "run");
    assert.equal(metadata.startedAt, runStartedAt.toISOString());
    assert.equal(metadata.finishedAt, finishedAt.toISOString());
    assert.equal(metadata.durationMs, 1000);
    assert.equal(metadata.platform, "android");
    assert.equal(metadata.device, "emulator-5554");
    assert.equal(metadata.env, undefined);
    assert.match(metadata.runId, /^2026-09-11t00-00-00-000z-/);
  });
});

describe("collectScriptScreenshots", () => {
  it("flattens a script's screenshots at the given scope", () => {
    const result: ScriptResult = {
      scriptName: "login flow",
      ok: true,
      steps: [],
      totalSteps: 0,
      passedSteps: 0,
      durationMs: 0,
      artifacts: artifacts([{ label: "home", data: new Uint8Array([1]) }]),
    };

    assert.deepEqual(collectScriptScreenshots(result, "flows/a.yml"), [
      { scope: "flows/a.yml", label: "home", data: new Uint8Array([1]) },
    ]);
  });

  it("defaults to an empty scope", () => {
    const result: ScriptResult = {
      scriptName: "login flow",
      ok: true,
      steps: [],
      totalSteps: 0,
      passedSteps: 0,
      durationMs: 0,
      artifacts: artifacts([{ label: "home", data: new Uint8Array([1]) }]),
    };

    assert.equal(collectScriptScreenshots(result)[0]!.scope, "");
  });
});

describe("collectScenarioScreenshots", () => {
  it("scopes each child's screenshots by its own position with no parent scope", () => {
    const result: ScenarioResult = {
      scenarioName: "onboarding",
      ok: true,
      totalScripts: 1,
      passedScripts: 1,
      durationMs: 10,
      scripts: [
        {
          scriptIndex: 0,
          scriptPath: "flows/step1.yml",
          status: "passed",
          durationMs: 10,
          result: {
            scriptName: "step1",
            ok: true,
            steps: [],
            totalSteps: 0,
            passedSteps: 0,
            durationMs: 10,
            artifacts: artifacts([{ label: "shot", data: new Uint8Array([2]) }]),
          },
        },
      ],
    };

    assert.deepEqual(collectScenarioScreenshots(result), [
      { scope: "0::flows/step1.yml", label: "shot", data: new Uint8Array([2]) },
    ]);
  });

  it("nests each child's scope inside the given parent scope", () => {
    const result: ScenarioResult = {
      scenarioName: "onboarding",
      ok: true,
      totalScripts: 1,
      passedScripts: 1,
      durationMs: 10,
      scripts: [
        {
          scriptIndex: 0,
          scriptPath: "flows/step1.yml",
          status: "passed",
          durationMs: 10,
          result: {
            scriptName: "step1",
            ok: true,
            steps: [],
            totalSteps: 0,
            passedSteps: 0,
            durationMs: 10,
            artifacts: artifacts([{ label: "shot", data: new Uint8Array([2]) }]),
          },
        },
      ],
    };

    assert.deepEqual(
      collectScenarioScreenshots(result, "0::flows/onboarding.scenario.yml"),
      [
        {
          scope: "0::flows/onboarding.scenario.yml::0::flows/step1.yml",
          label: "shot",
          data: new Uint8Array([2]),
        },
      ],
    );
  });

  it("gives two children that share the same scriptPath distinct scopes", () => {
    const result: ScenarioResult = {
      scenarioName: "repeat login",
      ok: true,
      totalScripts: 2,
      passedScripts: 2,
      durationMs: 20,
      scripts: [
        {
          scriptIndex: 0,
          scriptPath: "flows/login.yml",
          status: "passed",
          durationMs: 10,
          result: {
            scriptName: "login",
            ok: true,
            steps: [],
            totalSteps: 0,
            passedSteps: 0,
            durationMs: 10,
            artifacts: artifacts([{ label: "first run", data: new Uint8Array([1]) }]),
          },
        },
        {
          scriptIndex: 1,
          scriptPath: "flows/login.yml",
          status: "passed",
          durationMs: 10,
          result: {
            scriptName: "login",
            ok: true,
            steps: [],
            totalSteps: 0,
            passedSteps: 0,
            durationMs: 10,
            artifacts: artifacts([{ label: "second run", data: new Uint8Array([2]) }]),
          },
        },
      ],
    };

    const screenshots = collectScenarioScreenshots(result);

    assert.deepEqual(
      screenshots.map((s) => s.scope),
      ["0::flows/login.yml", "1::flows/login.yml"],
    );
  });

  it("skips a child with no result", () => {
    const result: ScenarioResult = {
      scenarioName: "onboarding",
      ok: false,
      totalScripts: 1,
      passedScripts: 0,
      durationMs: 10,
      scripts: [
        {
          scriptIndex: 0,
          scriptPath: "flows/step1.yml",
          status: "skipped",
          durationMs: 0,
        },
      ],
    };

    assert.deepEqual(collectScenarioScreenshots(result), []);
  });
});
