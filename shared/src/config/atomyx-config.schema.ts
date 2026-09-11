import { z } from "zod";

/**
 * Single source of truth for the shape of an Atomyx project config
 * file (`atomyx.config.yaml` / `atomyx.config.yml`). Runtime-enforced
 * via zod; the TypeScript type is derived with `z.infer` from the
 * same schema so the compile-time contract and the runtime validator
 * cannot drift.
 *
 * This file defines shape only: field types, defaults, and the
 * cross-field constraints that a config author must satisfy (every
 * environment references a declared app, every suite selects by tag
 * or glob). It does not load files, resolve `${ENV:NAME}` references,
 * or merge variable precedence — those are runtime concerns for the
 * config loader that consumes this schema.
 */

const AppPlatformSchema = z.enum(["android", "ios"]);

const AppEntrySchema = z
  .object({
    id: z
      .string()
      .min(1)
      .describe("Identifier used to reference this app from an environment."),
    platform: AppPlatformSchema.describe(
      "Target platform: 'android' or 'ios'.",
    ),
    appId: z
      .string()
      .min(1)
      .describe(
        "Package name (Android) or bundle id (iOS) of the app under test.",
      ),
    artifact: z
      .string()
      .optional()
      .describe("Path to the installable artifact for this app, if any."),
  })
  .strict();

const EnvironmentEntrySchema = z
  .object({
    app: z
      .string()
      .min(1)
      .describe("Id of the app entry this environment runs."),
    vars: z
      .record(z.string(), z.string())
      .optional()
      .describe("Variables available to scripts run under this environment."),
    device: z
      .string()
      .min(1)
      .optional()
      .describe(
        "Exact device identifier for this environment, as reported by " +
          "list-devices. The run's platform always comes from the " +
          "selected app, not from this field.",
      ),
    proxy: z
      .string()
      .optional()
      .describe("Proxy configuration reference for this environment."),
  })
  .strict();

const LaunchPolicySchema = z
  .object({
    mode: z
      .enum(["fresh", "attach"])
      .optional()
      .describe(
        "Default launch mode. 'fresh' force-stops the app before " +
          "launching a clean process; 'attach' reuses an already-" +
          "foreground instance instead of relaunching. Omit to keep " +
          "the platform's default launch behavior.",
      ),
    clearData: z
      .boolean()
      .optional()
      .describe(
        "When true and mode is 'fresh', reset the app's data to a " +
          "clean state before launching. Has no effect under 'attach' " +
          "or when mode is omitted. Omit or set false to keep the " +
          "app's existing data across a fresh launch.",
      ),
  })
  .strict();

const ReportSchema = z
  .object({
    formats: z
      .array(z.enum(["html", "json"]))
      .min(1, "report.formats requires at least one format")
      .describe("Output formats to produce for a run report."),
    outDir: z.string().min(1).describe("Directory to write reports into."),
  })
  .strict();

const SuiteEntrySchema = z
  .object({
    tags: z
      .array(z.string().min(1))
      .optional()
      .describe("Select tests whose tags include any of these values."),
    globs: z
      .array(z.string().min(1))
      .optional()
      .describe("Select tests whose file path matches any of these globs."),
  })
  .strict()
  .refine(
    (suite) => (suite.tags?.length ?? 0) > 0 || (suite.globs?.length ?? 0) > 0,
    { message: "a suite requires at least one of `tags` or `globs`" },
  );

export const AtomyxConfigSchema = z
  .object({
    project: z.string().min(1).describe("Human-readable project name."),
    apps: z
      .array(AppEntrySchema)
      .min(1, "apps requires at least one entry")
      .describe("App variants this project can run."),
    environments: z
      .record(z.string(), EnvironmentEntrySchema)
      .describe("Named environments, keyed by environment name."),
    launch: LaunchPolicySchema.optional().describe(
      "Default launch policy applied when a run does not override it.",
    ),
    preconditions: z
      .enum(["skip", "force"])
      .optional()
      .describe(
        "Project-wide precondition override. 'skip' does nothing for " +
          "every precondition in every run, and 'force' runs every " +
          "precondition's `setup` unconditionally. Omit to let each " +
          "precondition's own `policy` (and any scenario-level or CLI " +
          "override) decide. A scenario's own `preconditions` field " +
          "and the CLI's `--preconditions` flag both take precedence " +
          "over this project-wide default.",
      ),
    report: ReportSchema.optional().describe(
      "Default report output configuration.",
    ),
    suites: z
      .record(z.string(), SuiteEntrySchema)
      .optional()
      .describe("Named test selectors, keyed by suite name."),
    testRoots: z
      .array(z.string().min(1))
      .optional()
      .describe("Directories the CLI searches for test scripts."),
    dataRoots: z
      .array(z.string().min(1))
      .optional()
      .describe("Directories the CLI searches for data-driven fixtures."),
  })
  .strict()
  .superRefine((config, ctx) => {
    const appIds = new Set(config.apps.map((app) => app.id));
    for (const [name, environment] of Object.entries(config.environments)) {
      if (!appIds.has(environment.app)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          message: `environments.${name}.app references unknown app id "${environment.app}"`,
          path: ["environments", name, "app"],
        });
      }
    }
  })
  .describe(
    "Top-level Atomyx project config. A small, stable manifest of " +
      "project-level facts — apps, environments, launch policy, " +
      "report output, and suite selectors. It never enumerates the " +
      "test corpus directly.",
  );

export type AtomyxConfig = z.infer<typeof AtomyxConfigSchema>;
