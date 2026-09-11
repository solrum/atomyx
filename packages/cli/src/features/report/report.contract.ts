import type { ScenarioResult, ScriptResult, SuiteResult } from "@atomyx/script";

/** Which CLI command produced the run this report describes. */
export type ReportCommand = "run" | "suite";

/**
 * Facts about a run that exist outside any individual script,
 * scenario, or suite result: identity, timing, and the environment
 * the run targeted. Every report format renders the same metadata.
 */
export interface ReportMetadata {
  /** Unique identifier for this run. Also the report bundle's directory name. */
  readonly runId: string;
  /** Human-readable name for the run: a script name, a scenario name, or a suite name. */
  readonly label: string;
  /** ISO 8601 timestamp captured before the run started. */
  readonly startedAt: string;
  /** ISO 8601 timestamp captured after the run finished. */
  readonly finishedAt: string;
  readonly durationMs: number;
  readonly command: ReportCommand;
  /** Name of the selected project config environment, when one applied. */
  readonly env?: string;
  readonly platform?: "android" | "ios";
  readonly device?: string;
}

/**
 * One screenshot captured during a run, carried alongside the
 * `ScriptResult` it belongs to but flattened out of the run's
 * per-script `ScriptArtifacts` for reporting.
 */
export interface ReportScreenshot {
  /**
   * Identifies which script inside the result tree captured this
   * screenshot, built by the scope-key functions in
   * `report.screenshot-index.ts` so a scope stays unique even when
   * two runs in the same tree share an identical script path. Empty
   * string for a standalone script run, since there is only one
   * script and no position to key on. A scenario child's scope
   * carries its position in the scenario's `scripts` list. A suite
   * entry's scope carries its position in the suite's entry list,
   * and a scenario nested inside a suite entry nests its children's
   * scopes inside that entry's own scope, so they stay distinct from
   * a same-path child in a sibling entry.
   */
  readonly scope: string;
  readonly label: string;
  readonly data: Uint8Array;
}

/**
 * The input a `Reporter` renders. Discriminated by `kind`, matching
 * which runner produced the result: a standalone script, a
 * standalone scenario, or a suite (which may itself contain
 * scenario entries).
 */
export type ReportInput =
  | {
      readonly kind: "script";
      readonly metadata: ReportMetadata;
      readonly result: ScriptResult;
      readonly screenshots: readonly ReportScreenshot[];
    }
  | {
      readonly kind: "scenario";
      readonly metadata: ReportMetadata;
      readonly result: ScenarioResult;
      readonly screenshots: readonly ReportScreenshot[];
    }
  | {
      readonly kind: "suite";
      readonly metadata: ReportMetadata;
      readonly result: SuiteResult;
      readonly screenshots: readonly ReportScreenshot[];
    };

export type ReportFormat = "html" | "json";

export interface ReportOptions {
  readonly formats: readonly ReportFormat[];
  readonly outDir: string;
}

/** Where a generated report bundle landed, and every file written into it. */
export interface ReportBundle {
  readonly bundleDir: string;
  readonly files: readonly string[];
}

/**
 * Port for turning a run's in-memory result into a persisted report
 * bundle. Implementations decide the storage backend; callers only
 * see the bundle directory and the files it contains.
 */
export interface Reporter {
  generate(input: ReportInput, options: ReportOptions): Promise<ReportBundle>;
}
