import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { AtomyxConfigSchema } from "./atomyx-config.schema.js";

describe("AtomyxConfigSchema", () => {
  const baseConfig = {
    project: "Demo",
    apps: [{ id: "main", platform: "android" as const, appId: "com.example.app" }],
    environments: {
      staging: { app: "main" },
    },
  };

  it("accepts a valid minimal config", () => {
    const result = AtomyxConfigSchema.safeParse(baseConfig);
    assert.equal(result.success, true);
  });

  it("rejects an environment referencing an unknown app id", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      environments: {
        staging: { app: "does-not-exist" },
      },
    });
    assert.equal(result.success, false);
  });

  it("rejects a suite with neither tags nor globs", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      suites: {
        smoke: {},
      },
    });
    assert.equal(result.success, false);
  });

  it("accepts a suite with only tags", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      suites: {
        smoke: { tags: ["smoke"] },
      },
    });
    assert.equal(result.success, true);
  });

  it("rejects a report with empty formats", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      report: { formats: [], outDir: "reports" },
    });
    assert.equal(result.success, false);
  });

  it("accepts an environment with an exact device id", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      environments: {
        staging: { app: "main", device: "emulator-5554" },
      },
    });
    assert.equal(result.success, true);
  });

  it("rejects an environment device given as an object", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      environments: {
        staging: { app: "main", device: { platform: "android", match: "Pixel" } },
      },
    });
    assert.equal(result.success, false);
  });

  it("accepts a config with zero environments", () => {
    const result = AtomyxConfigSchema.safeParse({
      ...baseConfig,
      environments: {},
    });
    assert.equal(result.success, true);
  });
});
