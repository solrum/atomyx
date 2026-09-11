import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import type { ReportBundle, ReportInput, ReportOptions, Reporter } from "./report.contract.js";
import { buildScreenshotIndex } from "./report.screenshot-index.js";
import { renderHtml } from "./report.render-html.js";
import { renderJson } from "./report.render-json.js";

/**
 * Filesystem-backed `Reporter`. Writes a report bundle under
 * `<outDir>/<runId>/`: `report.html` and `report.json` per the
 * requested formats, and every screenshot under a `screenshots/`
 * subdirectory, named to match the relative paths the HTML and JSON
 * renderers reference.
 */
export function createFsReporter(): Reporter {
  return {
    async generate(input: ReportInput, options: ReportOptions): Promise<ReportBundle> {
      const bundleDir = join(options.outDir, input.metadata.runId);
      await mkdir(bundleDir, { recursive: true });
      const files: string[] = [];

      const screenshotIndex = buildScreenshotIndex(input.screenshots);
      if (screenshotIndex.refs.length > 0) {
        const screenshotsDir = join(bundleDir, "screenshots");
        await mkdir(screenshotsDir, { recursive: true });
        for (let i = 0; i < input.screenshots.length; i++) {
          const screenshot = input.screenshots[i]!;
          const ref = screenshotIndex.refs[i]!;
          const filePath = join(screenshotsDir, ref.file);
          await writeFile(filePath, screenshot.data);
          files.push(filePath);
        }
      }

      if (options.formats.includes("html")) {
        const htmlPath = join(bundleDir, "report.html");
        await writeFile(htmlPath, renderHtml(input, screenshotIndex.byScope), "utf8");
        files.push(htmlPath);
      }

      if (options.formats.includes("json")) {
        const jsonPath = join(bundleDir, "report.json");
        const json = renderJson(input, screenshotIndex.byScope);
        await writeFile(jsonPath, JSON.stringify(json, null, 2) + "\n", "utf8");
        files.push(jsonPath);
      }

      return { bundleDir, files };
    },
  };
}
