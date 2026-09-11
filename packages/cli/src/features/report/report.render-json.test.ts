import { describe, it } from "node:test";
import assert from "node:assert/strict";
import type { ScriptArtifacts } from "@atomyx/shared/script";
import type { ReportInput } from "./report.contract.js";
import { renderJson } from "./report.render-json.js";
import { buildScreenshotIndex } from "./report.screenshot-index.js";

function artifacts(screenshots: readonly { label: string; data: Uint8Array }[]): ScriptArtifacts {
  return {
    addScreenshot() {
      /* not exercised by these fixtures */
    },
    getScreenshots: () => screenshots,
  };
}

/** Builds the same screenshot index `report.fs.ts` computes once per run, then renders. */
function renderJsonDoc(input: ReportInput): ReturnType<typeof renderJson> {
  return renderJson(input, buildScreenshotIndex(input.screenshots).byScope);
}

const METADATA = {
  runId: "run-1",
  label: "login flow",
  startedAt: "2026-09-11T00:00:00.000Z",
  finishedAt: "2026-09-11T00:00:01.000Z",
  durationMs: 1000,
  command: "run" as const,
};

describe("renderJson — versioned shape", () => {
  it("carries reportVersion, kind, and metadata", () => {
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

    const json = renderJsonDoc(input);

    assert.equal(json.reportVersion, 1);
    assert.equal(json.kind, "script");
    assert.deepEqual(json.metadata, METADATA);
  });
});

describe("renderJson — script input", () => {
  it("renders the full step tree and screenshot references", () => {
    const input: ReportInput = {
      kind: "script",
      metadata: METADATA,
      result: {
        scriptName: "login flow",
        ok: false,
        steps: [
          { stepIndex: 0, command: "tap", ok: true, durationMs: 12 },
          { stepIndex: 1, command: "assertVisible", ok: false, detail: "not found", durationMs: 8 },
        ],
        totalSteps: 2,
        passedSteps: 1,
        failedAtStep: 1,
        durationMs: 20,
        artifacts: artifacts([{ label: "home screen", data: new Uint8Array([1]) }]),
      },
      screenshots: [{ scope: "", label: "home screen", data: new Uint8Array([1]) }],
    };

    const json = renderJsonDoc(input);
    const result = json.result as { steps: unknown[]; screenshots: { label: string; file: string }[] };

    assert.equal(result.steps.length, 2);
    assert.deepEqual(result.screenshots, [{ label: "home screen", file: "01-home-screen.png" }]);
  });
});

describe("renderJson — scenario and suite input", () => {
  it("attaches a child script's screenshots by its own scope", () => {
    const input: ReportInput = {
      kind: "scenario",
      metadata: METADATA,
      result: {
        scenarioName: "onboarding",
        ok: true,
        totalScripts: 1,
        passedScripts: 1,
        durationMs: 50,
        scripts: [
          {
            scriptIndex: 0,
            scriptPath: "flows/step1.yml",
            status: "passed",
            durationMs: 50,
            result: {
              scriptName: "step1",
              ok: true,
              steps: [],
              totalSteps: 0,
              passedSteps: 0,
              durationMs: 50,
              artifacts: artifacts([{ label: "step1 shot", data: new Uint8Array([2]) }]),
            },
          },
        ],
      },
      screenshots: [{ scope: "0::flows/step1.yml", label: "step1 shot", data: new Uint8Array([2]) }],
    };

    const json = renderJsonDoc(input);
    const result = json.result as {
      scripts: { result?: { screenshots: { label: string; file: string }[] } }[];
    };

    assert.deepEqual(result.scripts[0]!.result!.screenshots, [
      { label: "step1 shot", file: "01-0-flows-step1-yml-step1-shot.png" },
    ]);
  });

  it("scopes a nested suite scenario entry's screenshots under entry path and script path", () => {
    const input: ReportInput = {
      kind: "suite",
      metadata: METADATA,
      result: {
        suiteName: "smoke",
        ok: true,
        total: 1,
        passed: 1,
        failed: 0,
        durationMs: 30,
        entries: [
          {
            path: "flows/onboarding.scenario.yml",
            kind: "scenario",
            status: "passed",
            durationMs: 30,
            result: {
              scenarioName: "onboarding",
              ok: true,
              totalScripts: 1,
              passedScripts: 1,
              durationMs: 30,
              scripts: [
                {
                  scriptIndex: 0,
                  scriptPath: "flows/step1.yml",
                  status: "passed",
                  durationMs: 30,
                  result: {
                    scriptName: "step1",
                    ok: true,
                    steps: [],
                    totalSteps: 0,
                    passedSteps: 0,
                    durationMs: 30,
                    artifacts: artifacts([{ label: "shot", data: new Uint8Array([3]) }]),
                  },
                },
              ],
            },
          },
        ],
      },
      screenshots: [
        {
          scope: "0::flows/onboarding.scenario.yml::0::flows/step1.yml",
          label: "shot",
          data: new Uint8Array([3]),
        },
      ],
    };

    const json = renderJsonDoc(input);
    const result = json.result as {
      entries: { result?: { scripts: { result?: { screenshots: { label: string; file: string }[] } }[] } }[];
    };

    assert.deepEqual(result.entries[0]!.result!.scripts[0]!.result!.screenshots, [
      { label: "shot", file: "01-0-flows-onboarding-scenario-yml-0-flows-step1-yml-shot.png" },
    ]);
  });

  it("keeps each scenario child's screenshots under its own scope when the same script path repeats", () => {
    const input: ReportInput = {
      kind: "scenario",
      metadata: METADATA,
      result: {
        scenarioName: "repeat login",
        ok: true,
        totalScripts: 2,
        passedScripts: 2,
        durationMs: 40,
        scripts: [
          {
            scriptIndex: 0,
            scriptPath: "flows/login.yml",
            status: "passed",
            durationMs: 20,
            result: {
              scriptName: "login",
              ok: true,
              steps: [],
              totalSteps: 0,
              passedSteps: 0,
              durationMs: 20,
              artifacts: artifacts([{ label: "first run", data: new Uint8Array([1]) }]),
            },
          },
          {
            scriptIndex: 1,
            scriptPath: "flows/login.yml",
            status: "passed",
            durationMs: 20,
            result: {
              scriptName: "login",
              ok: true,
              steps: [],
              totalSteps: 0,
              passedSteps: 0,
              durationMs: 20,
              artifacts: artifacts([{ label: "second run", data: new Uint8Array([2]) }]),
            },
          },
        ],
      },
      screenshots: [
        { scope: "0::flows/login.yml", label: "first run", data: new Uint8Array([1]) },
        { scope: "1::flows/login.yml", label: "second run", data: new Uint8Array([2]) },
      ],
    };

    const json = renderJsonDoc(input);
    const result = json.result as {
      scripts: { result?: { screenshots: { label: string; file: string }[] } }[];
    };

    assert.deepEqual(
      result.scripts[0]!.result!.screenshots.map((s) => s.label),
      ["first run"],
    );
    assert.deepEqual(
      result.scripts[1]!.result!.screenshots.map((s) => s.label),
      ["second run"],
    );
  });
});

describe("renderJson — writing rules", () => {
  it("never emits an em dash or en dash in its serialized form", () => {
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

    const serialized = JSON.stringify(renderJsonDoc(input));

    assert.ok(!serialized.includes("—"), "must not contain an em dash");
    assert.ok(!serialized.includes("–"), "must not contain an en dash");
  });
});
