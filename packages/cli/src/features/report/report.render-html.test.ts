import { describe, it } from "node:test";
import assert from "node:assert/strict";
import type { ScriptArtifacts } from "@atomyx/shared/script";
import type { ReportInput } from "./report.contract.js";
import { renderHtml } from "./report.render-html.js";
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
function renderHtmlDoc(input: ReportInput): string {
  return renderHtml(input, buildScreenshotIndex(input.screenshots).byScope);
}

const METADATA = {
  runId: "2026-09-11t00-00-00-000z-ab12cd",
  label: "login flow",
  startedAt: "2026-09-11T00:00:00.000Z",
  finishedAt: "2026-09-11T00:00:01.000Z",
  durationMs: 1000,
  command: "run" as const,
  env: "staging",
  platform: "android" as const,
  device: "emulator-5554",
};

describe("renderHtml — script input", () => {
  it("includes the summary header fields and a failed-step marker", () => {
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
        artifacts: artifacts([]),
      },
      screenshots: [],
    };

    const html = renderHtmlDoc(input);

    assert.match(html, /FAIL/);
    assert.match(html, /login flow/);
    assert.match(html, /2026-09-11t00-00-00-000z-ab12cd/);
    assert.match(html, /staging/);
    assert.match(html, /android/);
    assert.match(html, /emulator-5554/);
    assert.match(html, /1 of 2 steps passed/);
    assert.match(html, /class="step-failed"/);
    assert.match(html, /not found/);
  });

  it("renders a screenshot as a relative image reference", () => {
    const input: ReportInput = {
      kind: "script",
      metadata: METADATA,
      result: {
        scriptName: "login flow",
        ok: true,
        steps: [{ stepIndex: 0, command: "screenshot", ok: true, durationMs: 5 }],
        totalSteps: 1,
        passedSteps: 1,
        durationMs: 5,
        artifacts: artifacts([{ label: "home screen", data: new Uint8Array([1, 2, 3]) }]),
      },
      screenshots: [{ scope: "", label: "home screen", data: new Uint8Array([1, 2, 3]) }],
    };

    const html = renderHtmlDoc(input);

    assert.match(html, /<img src="screenshots\/01-home-screen\.png"/);
    assert.match(html, /home screen/);
  });
});

describe("renderHtml — scenario and suite input", () => {
  it("renders each scenario child with its own step table", () => {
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
              steps: [{ stepIndex: 0, command: "tap", ok: true, durationMs: 10 }],
              totalSteps: 1,
              passedSteps: 1,
              durationMs: 10,
              artifacts: artifacts([]),
            },
          },
        ],
      },
      screenshots: [],
    };

    const html = renderHtmlDoc(input);

    assert.match(html, /onboarding/);
    assert.match(html, /flows\/step1\.yml/);
    assert.match(html, /1 of 1 scripts passed/);
  });

  it("renders a suite with a nested scenario entry", () => {
    const input: ReportInput = {
      kind: "suite",
      metadata: METADATA,
      result: {
        suiteName: "smoke",
        ok: false,
        total: 1,
        passed: 0,
        failed: 1,
        durationMs: 30,
        entries: [
          {
            path: "flows/onboarding.scenario.yml",
            kind: "scenario",
            status: "failed",
            durationMs: 30,
            result: {
              scenarioName: "onboarding",
              ok: false,
              totalScripts: 1,
              passedScripts: 0,
              durationMs: 30,
              scripts: [
                {
                  scriptIndex: 0,
                  scriptPath: "flows/step1.yml",
                  status: "failed",
                  durationMs: 30,
                  result: {
                    scriptName: "step1",
                    ok: false,
                    steps: [{ stepIndex: 0, command: "tap", ok: false, detail: "timeout", durationMs: 30 }],
                    totalSteps: 1,
                    passedSteps: 0,
                    failedAtStep: 0,
                    durationMs: 30,
                    artifacts: artifacts([]),
                  },
                },
              ],
            },
          },
        ],
      },
      screenshots: [],
    };

    const html = renderHtmlDoc(input);

    assert.match(html, /smoke/);
    assert.match(html, /flows\/onboarding\.scenario\.yml/);
    assert.match(html, /flows\/step1\.yml/);
    assert.match(html, /timeout/);
    assert.match(html, /class="step-failed"/);
  });
});

describe("renderHtml — duplicate script paths", () => {
  it("keeps each scenario child's screenshot in its own section when the same script path repeats", () => {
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
              steps: [{ stepIndex: 0, command: "screenshot", ok: true, durationMs: 5 }],
              totalSteps: 1,
              passedSteps: 1,
              durationMs: 5,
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
              steps: [{ stepIndex: 0, command: "screenshot", ok: true, durationMs: 5 }],
              totalSteps: 1,
              passedSteps: 1,
              durationMs: 5,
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

    const html = renderHtmlDoc(input);
    const firstIndex = html.indexOf("[1] flows/login.yml");
    const secondIndex = html.indexOf("[2] flows/login.yml");
    const firstSection = html.slice(firstIndex, secondIndex);
    const secondSection = html.slice(secondIndex);

    assert.ok(firstSection.includes("first run"), "the first child's section must show its own screenshot");
    assert.ok(!firstSection.includes("second run"), "the first child's section must not show the second child's screenshot");
    assert.ok(secondSection.includes("second run"), "the second child's section must show its own screenshot");
    assert.ok(!secondSection.includes("first run"), "the second child's section must not show the first child's screenshot");
  });
});

describe("renderHtml — scenario child status styling", () => {
  it("does not render a skipped child with the failure style", () => {
    const input: ReportInput = {
      kind: "scenario",
      metadata: METADATA,
      result: {
        scenarioName: "stop on failure",
        ok: false,
        totalScripts: 2,
        passedScripts: 0,
        durationMs: 10,
        scripts: [
          {
            scriptIndex: 0,
            scriptPath: "flows/login.yml",
            status: "failed",
            durationMs: 10,
            result: {
              scriptName: "login",
              ok: false,
              steps: [{ stepIndex: 0, command: "tap", ok: false, detail: "timeout", durationMs: 10 }],
              totalSteps: 1,
              passedSteps: 0,
              failedAtStep: 0,
              durationMs: 10,
              artifacts: artifacts([]),
            },
          },
          {
            scriptIndex: 1,
            scriptPath: "flows/logout.yml",
            status: "skipped",
            durationMs: 0,
          },
        ],
      },
      screenshots: [],
    };

    const html = renderHtmlDoc(input);
    const skippedIndex = html.indexOf("[2] flows/logout.yml");
    const skippedHeader = html.slice(html.lastIndexOf("<h3", skippedIndex), html.indexOf("</h3>", skippedIndex));

    assert.match(skippedHeader, /class="status-skipped"/);
    assert.ok(!skippedHeader.includes("status-fail"), "a skipped child must not use the failure style");
  });
});

describe("renderHtml — writing rules", () => {
  it("never emits an em dash or en dash", () => {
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

    const html = renderHtmlDoc(input);

    assert.ok(!html.includes("—"), "must not contain an em dash");
    assert.ok(!html.includes("–"), "must not contain an en dash");
  });
});
