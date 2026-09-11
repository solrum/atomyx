import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { ScriptArtifacts } from "@atomyx/shared/script";
import type { ReportInput } from "./report.contract.js";
import { createFsReporter } from "./report.fs.js";

function artifacts(screenshots: readonly { label: string; data: Uint8Array }[]): ScriptArtifacts {
  return {
    addScreenshot() {
      /* not exercised by these fixtures */
    },
    getScreenshots: () => screenshots,
  };
}

async function withTempDir<T>(fn: (dir: string) => Promise<T>): Promise<T> {
  const dir = await mkdtemp(join(tmpdir(), "atomyx-report-"));
  try {
    return await fn(dir);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

const METADATA = {
  runId: "run-fs-1",
  label: "login flow",
  startedAt: "2026-09-11T00:00:00.000Z",
  finishedAt: "2026-09-11T00:00:01.000Z",
  durationMs: 1000,
  command: "run" as const,
};

describe("createFsReporter — script input", () => {
  it("writes report.html, report.json, and each screenshot into the bundle dir", async () => {
    await withTempDir(async (outDir) => {
      const reporter = createFsReporter();
      const input: ReportInput = {
        kind: "script",
        metadata: METADATA,
        result: {
          scriptName: "login flow",
          ok: true,
          steps: [{ stepIndex: 0, command: "tap", ok: true, durationMs: 5 }],
          totalSteps: 1,
          passedSteps: 1,
          durationMs: 5,
          artifacts: artifacts([{ label: "home screen", data: new Uint8Array([9, 9, 9]) }]),
        },
        screenshots: [{ scope: "", label: "home screen", data: new Uint8Array([9, 9, 9]) }],
      };

      const bundle = await reporter.generate(input, { formats: ["html", "json"], outDir });

      assert.equal(bundle.bundleDir, join(outDir, "run-fs-1"));
      assert.equal(bundle.files.length, 3);

      const html = await readFile(join(bundle.bundleDir, "report.html"), "utf8");
      assert.match(html, /login flow/);

      const json = JSON.parse(await readFile(join(bundle.bundleDir, "report.json"), "utf8"));
      assert.equal(json.reportVersion, 1);

      const screenshot = await readFile(join(bundle.bundleDir, "screenshots", "01-home-screen.png"));
      assert.deepEqual([...screenshot], [9, 9, 9]);
    });
  });

  it("writes only the requested format", async () => {
    await withTempDir(async (outDir) => {
      const reporter = createFsReporter();
      const input: ReportInput = {
        kind: "script",
        metadata: METADATA,
        result: {
          scriptName: "login flow",
          ok: true,
          steps: [],
          totalSteps: 0,
          passedSteps: 0,
          durationMs: 0,
          artifacts: artifacts([]),
        },
        screenshots: [],
      };

      const bundle = await reporter.generate(input, { formats: ["json"], outDir });

      assert.deepEqual(bundle.files, [join(bundle.bundleDir, "report.json")]);
    });
  });
});

describe("createFsReporter — scenario input", () => {
  it("writes a bundle with the scenario's child screenshots", async () => {
    await withTempDir(async (outDir) => {
      const reporter = createFsReporter();
      const input: ReportInput = {
        kind: "scenario",
        metadata: METADATA,
        result: {
          scenarioName: "onboarding",
          ok: true,
          totalScripts: 1,
          passedScripts: 1,
          durationMs: 20,
          scripts: [
            {
              scriptIndex: 0,
              scriptPath: "flows/step1.yml",
              status: "passed",
              durationMs: 20,
              result: {
                scriptName: "step1",
                ok: true,
                steps: [],
                totalSteps: 0,
                passedSteps: 0,
                durationMs: 20,
                artifacts: artifacts([{ label: "shot", data: new Uint8Array([1]) }]),
              },
            },
          ],
        },
        screenshots: [{ scope: "0::flows/step1.yml", label: "shot", data: new Uint8Array([1]) }],
      };

      const bundle = await reporter.generate(input, { formats: ["html", "json"], outDir });

      const files = await readFile(
        join(bundle.bundleDir, "screenshots", "01-0-flows-step1-yml-shot.png"),
      );
      assert.deepEqual([...files], [1]);

      const html = await readFile(join(bundle.bundleDir, "report.html"), "utf8");
      assert.match(html, /onboarding/);
    });
  });
});

describe("createFsReporter — suite input", () => {
  it("writes a bundle for a suite of script and scenario entries", async () => {
    await withTempDir(async (outDir) => {
      const reporter = createFsReporter();
      const input: ReportInput = {
        kind: "suite",
        metadata: METADATA,
        result: {
          suiteName: "smoke",
          ok: true,
          total: 1,
          passed: 1,
          failed: 0,
          durationMs: 15,
          entries: [
            {
              path: "flows/tap.yml",
              kind: "script",
              status: "passed",
              durationMs: 15,
              result: {
                scriptName: "tap",
                ok: true,
                steps: [],
                totalSteps: 0,
                passedSteps: 0,
                durationMs: 15,
                artifacts: artifacts([]),
              },
            },
          ],
        },
        screenshots: [],
      };

      const bundle = await reporter.generate(input, { formats: ["html", "json"], outDir });

      const json = JSON.parse(await readFile(join(bundle.bundleDir, "report.json"), "utf8"));
      assert.equal(json.kind, "suite");
      assert.equal(json.result.suiteName, "smoke");
    });
  });
});
