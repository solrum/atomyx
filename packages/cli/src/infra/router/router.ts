import type { DriverFactory } from "../../features/driver/index.js";
import type { SkillsApi } from "@atomyx/skills";
import type { ConfigApi } from "../../features/config/index.js";
import type { SuiteDiscovery } from "../../features/suite/index.js";
import type { Reporter } from "../../features/report/index.js";
import { executeDriver } from "../../features/driver/index.js";
import { executeSkills } from "../../features/skills/index.js";

export interface RouterContext {
  readonly driverFactory: DriverFactory;
  readonly skills: SkillsApi;
  readonly config: ConfigApi;
  readonly suiteDiscovery: SuiteDiscovery;
  readonly reporter: Reporter;
}

interface ModuleExecutor {
  execute(args: readonly string[]): Promise<void>;
}

export interface Shortcut {
  (args: readonly string[]): { module: string; args: readonly string[] };
}

export const modules = (ctx: RouterContext): Record<string, ModuleExecutor> => ({
  driver: {
    execute: (args) =>
      executeDriver(ctx.driverFactory, ctx.config, ctx.suiteDiscovery, ctx.reporter, args),
  },
  skills: { execute: (args) => executeSkills(ctx.skills, args) },
});

export const shortcuts: Record<string, Shortcut> = {
  run: (args) => ({ module: "driver", args: ["run", ...args] }),
  suite: (args) => ({ module: "driver", args: ["suite", ...args] }),
  devices: (args) => ({ module: "driver", args: ["list-devices", ...args] }),
  init: (args) => ({ module: "skills", args: ["init", ...args] }),
  "update-skills": (args) => ({ module: "skills", args: ["update-skills", ...args] }),
};
