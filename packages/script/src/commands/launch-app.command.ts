import { defineCommand } from "@atomyx/driver/script";
import type { LaunchAppStep } from "@atomyx/shared/script";

export const launchAppCommand = defineCommand<LaunchAppStep>({
  command: "launchApp",
  async execute(_args, ctx) {
    const appId = ctx.script.appId;
    if (!appId) {
      return { ok: false, detail: "No appId specified in script config" };
    }
    // Fresh mode (launchNoReset === false) is the only mode a clean-data
    // reset makes sense under, because attach reuses a running instance,
    // and a plain launch makes no promise about process state at all.
    if (ctx.launchNoReset === false && ctx.clearDataOnFresh) {
      await ctx.orchestra.clearAppData(appId, { source: ctx.appArtifact });
    }
    await ctx.orchestra.launchApp(appId, { noReset: ctx.launchNoReset });
    return { ok: true, detail: `Launched ${appId}` };
  },
});
