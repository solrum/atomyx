import type {
  ScenarioResult,
  ScenarioScriptResult,
  ScriptResult,
  StepResult,
  SuiteEntryResult,
  SuiteResult,
} from "@atomyx/script";
import type { ReportInput, ReportMetadata } from "./report.contract.js";
import {
  ROOT_SCRIPT_SCOPE,
  scenarioChildScope,
  suiteEntryScope,
  type ScreenshotRef,
  type ScreenshotsByScope,
} from "./report.screenshot-index.js";

/**
 * Renders one self-contained HTML report document for a run: a
 * summary header, then a section per script, scenario child, or
 * suite entry, listing every step with its outcome. The document
 * inlines its own styling and references screenshot files through a
 * relative `screenshots/` path, so it opens correctly as a plain
 * file with no network access and no script framework.
 *
 * `byScope` is the run's screenshot index, grouped by owning scope
 * (see `buildScreenshotIndex`). The caller computes it once per run
 * and passes it here, so the html and json renderers always resolve
 * the same screenshots for the same scope.
 */
export function renderHtml(input: ReportInput, byScope: ScreenshotsByScope): string {
  const summary = summarize(input);

  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Atomyx report: ${escapeHtml(input.metadata.label)}</title>
<style>${STYLE}</style>
</head>
<body>
${renderHeader(input.metadata, summary)}
${renderBody(input, byScope)}
</body>
</html>
`;
}

interface Summary {
  readonly ok: boolean;
  readonly totals: string;
}

function summarize(input: ReportInput): Summary {
  switch (input.kind) {
    case "script":
      return {
        ok: input.result.ok,
        totals: `${input.result.passedSteps} of ${input.result.totalSteps} steps passed`,
      };
    case "scenario":
      return {
        ok: input.result.ok,
        totals: `${input.result.passedScripts} of ${input.result.totalScripts} scripts passed`,
      };
    case "suite":
      return {
        ok: input.result.ok,
        totals: `${input.result.passed} of ${input.result.total} flows passed, ${input.result.failed} failed`,
      };
  }
}

function renderHeader(metadata: ReportMetadata, summary: Summary): string {
  const status = summary.ok ? "PASS" : "FAIL";
  const statusClass = summary.ok ? "status-pass" : "status-fail";
  const rows: string[] = [
    metaRow("Run id", metadata.runId),
    metaRow("Command", metadata.command),
  ];
  if (metadata.env) rows.push(metaRow("Environment", metadata.env));
  if (metadata.platform) rows.push(metaRow("Platform", metadata.platform));
  if (metadata.device) rows.push(metaRow("Device", metadata.device));
  rows.push(metaRow("Started", metadata.startedAt));
  rows.push(metaRow("Finished", metadata.finishedAt));
  rows.push(metaRow("Duration", `${metadata.durationMs} ms`));
  rows.push(metaRow("Totals", summary.totals));

  return `<header class="report-header">
  <h1><span class="${statusClass}">${status}</span> ${escapeHtml(metadata.label)}</h1>
  <dl class="meta">
    ${rows.join("\n    ")}
  </dl>
</header>`;
}

function metaRow(term: string, value: string): string {
  return `<div><dt>${escapeHtml(term)}</dt><dd>${escapeHtml(value)}</dd></div>`;
}

function renderBody(input: ReportInput, byScope: ScreenshotsByScope): string {
  switch (input.kind) {
    case "script":
      return renderScriptSection(input.result, ROOT_SCRIPT_SCOPE, byScope);
    case "scenario":
      return renderScenarioSection(input.result, byScope);
    case "suite":
      return renderSuiteSection(input.result, byScope);
  }
}

function renderScriptSection(
  result: ScriptResult,
  scope: string,
  byScope: ScreenshotsByScope,
): string {
  const status = result.ok ? "PASS" : "FAIL";
  const statusClass = result.ok ? "status-pass" : "status-fail";
  return `<section class="script-result">
  <h2><span class="${statusClass}">${status}</span> ${escapeHtml(result.scriptName)}</h2>
  <p>${result.passedSteps} of ${result.totalSteps} steps passed, ${result.durationMs} ms</p>
  ${renderStepsTable(result.steps)}
  ${renderInlineScreenshots(byScope.get(scope))}
</section>`;
}

function renderStepsTable(steps: readonly StepResult[]): string {
  if (steps.length === 0) {
    return "<p>No steps ran.</p>";
  }
  const rows = steps
    .map((step) => {
      const rowClass = step.ok ? "step-passed" : "step-failed";
      const status = step.ok ? "PASS" : "FAIL";
      return `<tr class="${rowClass}">
      <td>${step.stepIndex + 1}</td>
      <td>${escapeHtml(step.command)}</td>
      <td>${status}</td>
      <td>${step.detail ? escapeHtml(step.detail) : ""}</td>
      <td>${step.durationMs} ms</td>
    </tr>`;
    })
    .join("\n");
  return `<table class="steps">
    <thead><tr><th>Index</th><th>Command</th><th>Status</th><th>Detail</th><th>Duration</th></tr></thead>
    <tbody>
${rows}
    </tbody>
  </table>`;
}

function renderScenarioSection(result: ScenarioResult, byScope: ScreenshotsByScope): string {
  const status = result.ok ? "PASS" : "FAIL";
  const statusClass = result.ok ? "status-pass" : "status-fail";
  const children = result.scripts
    .map((child) =>
      renderScenarioChild(
        child,
        byScope,
        scenarioChildScope(ROOT_SCRIPT_SCOPE, child.scriptIndex, child.scriptPath),
      ),
    )
    .join("\n");
  return `<section class="scenario-result">
  <h2><span class="${statusClass}">${status}</span> ${escapeHtml(result.scenarioName)}</h2>
  <p>${result.passedScripts} of ${result.totalScripts} scripts passed, ${result.durationMs} ms</p>
  ${children}
</section>`;
}

function renderScenarioChild(
  child: ScenarioScriptResult,
  byScope: ScreenshotsByScope,
  scope: string,
): string {
  const statusClass = scenarioChildStatusClass(child.status);
  const header = `<h3><span class="${statusClass}">${escapeHtml(child.status)}</span> [${child.scriptIndex + 1}] ${escapeHtml(child.scriptPath)}</h3>`;
  if (child.error) {
    return `<article class="scenario-child">
  ${header}
  <p class="error">${escapeHtml(child.error)}</p>
</article>`;
  }
  if (!child.result) {
    return `<article class="scenario-child">
  ${header}
</article>`;
  }
  return `<article class="scenario-child">
  ${header}
  ${renderStepsTable(child.result.steps)}
  ${renderInlineScreenshots(byScope.get(scope))}
</article>`;
}

/**
 * Maps a scenario child's run status to its style class. Skipped and
 * errored each get their own class, distinct from a plain failure:
 * skipped means the child never ran (an earlier sibling stopped the
 * scenario), and errored means the run attempt itself threw before
 * producing a pass or fail result.
 */
function scenarioChildStatusClass(status: ScenarioScriptResult["status"]): string {
  switch (status) {
    case "passed":
      return "status-pass";
    case "failed":
      return "status-fail";
    case "skipped":
      return "status-skipped";
    case "errored":
      return "status-errored";
  }
}

function renderSuiteSection(result: SuiteResult, byScope: ScreenshotsByScope): string {
  const status = result.ok ? "PASS" : "FAIL";
  const statusClass = result.ok ? "status-pass" : "status-fail";
  const entries = result.entries
    .map((entry, entryIndex) => renderSuiteEntry(entry, entryIndex, byScope))
    .join("\n");
  return `<section class="suite-result">
  <h2><span class="${statusClass}">${status}</span> ${escapeHtml(result.suiteName ?? "suite")}</h2>
  <p>${result.passed} of ${result.total} flows passed, ${result.failed} failed, ${result.durationMs} ms</p>
  ${entries}
</section>`;
}

function renderSuiteEntry(
  entry: SuiteEntryResult,
  entryIndex: number,
  byScope: ScreenshotsByScope,
): string {
  const scope = suiteEntryScope(entryIndex, entry.path);
  const statusClass = entry.status === "passed" ? "status-pass" : "status-fail";
  const header = `<h3><span class="${statusClass}">${escapeHtml(entry.status)}</span> [${escapeHtml(entry.kind)}] ${escapeHtml(entry.path)}</h3>`;
  if (entry.error) {
    return `<article class="suite-entry">
  ${header}
  <p class="error">${escapeHtml(entry.error)}</p>
</article>`;
  }
  if (!entry.result) {
    return `<article class="suite-entry">
  ${header}
</article>`;
  }
  if (entry.kind === "scenario") {
    const scenario = entry.result as ScenarioResult;
    const children = scenario.scripts
      .map((child) =>
        renderScenarioChild(
          child,
          byScope,
          scenarioChildScope(scope, child.scriptIndex, child.scriptPath),
        ),
      )
      .join("\n");
    return `<article class="suite-entry">
  ${header}
  <p>${scenario.passedScripts} of ${scenario.totalScripts} scripts passed, ${scenario.durationMs} ms</p>
  ${children}
</article>`;
  }
  const script = entry.result as ScriptResult;
  return `<article class="suite-entry">
  ${header}
  ${renderStepsTable(script.steps)}
  ${renderInlineScreenshots(byScope.get(scope))}
</article>`;
}

function renderInlineScreenshots(refs: readonly ScreenshotRef[] | undefined): string {
  if (!refs || refs.length === 0) {
    return "";
  }
  const figures = refs
    .map(
      (ref) => `<figure>
      <img src="screenshots/${encodeURIComponent(ref.file)}" alt="${escapeHtml(ref.label)}">
      <figcaption>${escapeHtml(ref.label)}</figcaption>
    </figure>`,
    )
    .join("\n");
  return `<div class="screenshots">
${figures}
  </div>`;
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

const STYLE = `
body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  margin: 0;
  padding: 24px;
  background: #f7f7f8;
  color: #1a1a1a;
}
h1, h2, h3 { margin: 0 0 8px; }
.status-pass { color: #0a7d34; font-weight: 700; }
.status-fail { color: #b3261e; font-weight: 700; }
.status-skipped { color: #6b6b6b; font-weight: 700; font-style: italic; }
.status-errored { color: #b35c00; font-weight: 700; }
.report-header {
  background: #ffffff;
  border-radius: 8px;
  padding: 16px 20px;
  margin-bottom: 20px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}
.meta {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 8px 16px;
  margin: 12px 0 0;
}
.meta dt { font-size: 12px; text-transform: uppercase; color: #666666; }
.meta dd { margin: 0; font-size: 14px; }
section, article {
  background: #ffffff;
  border-radius: 8px;
  padding: 16px 20px;
  margin-bottom: 16px;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}
article.scenario-child, article.suite-entry { margin-top: 12px; }
table.steps { width: 100%; border-collapse: collapse; margin-top: 8px; }
table.steps th, table.steps td {
  text-align: left;
  padding: 6px 8px;
  border-bottom: 1px solid #e5e5e5;
  font-size: 13px;
}
tr.step-failed { background: #fdecea; }
p.error { color: #b3261e; }
.screenshots { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 12px; }
.screenshots figure { margin: 0; width: 200px; }
.screenshots img { max-width: 100%; border-radius: 4px; border: 1px solid #dddddd; }
.screenshots figcaption { font-size: 12px; color: #555555; margin-top: 4px; word-break: break-word; }
`;
