import type { ReportScreenshot } from "./report.contract.js";

/**
 * A screenshot's resolved location inside a written report bundle:
 * its owning scope (see `ReportScreenshot.scope`), its original
 * label, and the file name it is written under, relative to the
 * bundle's `screenshots` directory.
 */
export interface ScreenshotRef {
  readonly scope: string;
  readonly label: string;
  readonly file: string;
}

/** Every `ScreenshotRef` for a run, grouped by owning scope. */
export type ScreenshotsByScope = ReadonlyMap<string, readonly ScreenshotRef[]>;

/** The full screenshot index for a run: the flat, filename-assigned list and its grouping by scope. */
export interface ScreenshotIndex {
  readonly refs: readonly ScreenshotRef[];
  readonly byScope: ScreenshotsByScope;
}

/**
 * The scope every `ReportScreenshot` for a standalone script run
 * carries, since there is only one script in the result tree and no
 * position to key on.
 */
export const ROOT_SCRIPT_SCOPE = "";

/**
 * Builds the scope for one scenario child script, unique across
 * children that share the same `scriptPath` because it carries the
 * child's position in the scenario's `scripts` list. Pass
 * `parentScope` as `ROOT_SCRIPT_SCOPE` for a standalone scenario run,
 * or as the owning suite entry's own scope (see `suiteEntryScope`)
 * for a scenario nested inside a suite, so the child's scope stays
 * distinct from a same-path child in a sibling entry.
 */
export function scenarioChildScope(
  parentScope: string,
  scriptIndex: number,
  scriptPath: string,
): string {
  const own = `${scriptIndex}::${scriptPath}`;
  return parentScope ? `${parentScope}::${own}` : own;
}

/**
 * Builds the scope for one suite entry, unique across entries that
 * share the same `path` because it carries the entry's position in
 * the suite's entry list.
 */
export function suiteEntryScope(entryIndex: number, path: string): string {
  return `${entryIndex}::${path}`;
}

/**
 * Assigns every screenshot a stable, filesystem-safe file name and
 * groups the results by owning scope. The name is derived from the
 * screenshot's position in the array, so every caller that receives
 * the same `ReportInput.screenshots` array produces the same file
 * name for the same screenshot, without any caller needing to
 * coordinate with another. Compute this once per run and pass the
 * result into the writer and every renderer, rather than having each
 * one recompute it.
 */
export function buildScreenshotIndex(screenshots: readonly ReportScreenshot[]): ScreenshotIndex {
  const refs = indexScreenshots(screenshots);
  return { refs, byScope: groupScreenshotsByScope(refs) };
}

function indexScreenshots(screenshots: readonly ReportScreenshot[]): readonly ScreenshotRef[] {
  return screenshots.map((screenshot, index) => ({
    scope: screenshot.scope,
    label: screenshot.label,
    file: screenshotFileName(screenshot, index),
  }));
}

function groupScreenshotsByScope(refs: readonly ScreenshotRef[]): ScreenshotsByScope {
  const map = new Map<string, ScreenshotRef[]>();
  for (const ref of refs) {
    const existing = map.get(ref.scope);
    if (existing) {
      existing.push(ref);
    } else {
      map.set(ref.scope, [ref]);
    }
  }
  return map;
}

function screenshotFileName(screenshot: ReportScreenshot, index: number): string {
  const base = sanitizeSegment(
    screenshot.scope ? `${screenshot.scope}-${screenshot.label}` : screenshot.label,
  );
  const position = String(index + 1).padStart(2, "0");
  return `${position}-${base || "screenshot"}.png`;
}

function sanitizeSegment(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 80);
}
