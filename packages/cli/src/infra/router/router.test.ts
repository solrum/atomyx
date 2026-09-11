import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createMockDriverFactory } from "../../features/driver/index.js";
import { createMockSkills } from "@atomyx/skills";
import { createFsConfig } from "../../features/config/index.js";
import { createFsSuiteDiscovery } from "../../features/suite/index.js";
import { createFsReporter } from "../../features/report/index.js";
import { modules, shortcuts } from "./router.js";

function testContext() {
  return {
    driverFactory: createMockDriverFactory(),
    skills: createMockSkills(),
    config: createFsConfig(),
    suiteDiscovery: createFsSuiteDiscovery(),
    reporter: createFsReporter(),
  };
}

describe("router — modules", () => {
  it("has driver module registered", () => {
    const mods = modules(testContext());
    assert.ok(mods.driver);
    assert.equal(typeof mods.driver.execute, "function");
  });

  it("has skills module registered", () => {
    const mods = modules(testContext());
    assert.ok(mods.skills);
    assert.equal(typeof mods.skills.execute, "function");
  });
});

describe("router — shortcuts", () => {
  it("run → driver run", () => {
    const result = shortcuts.run!(["--file", "test.yml"]);
    assert.equal(result.module, "driver");
    assert.deepStrictEqual(result.args, ["run", "--file", "test.yml"]);
  });

  it("suite → driver suite", () => {
    const result = shortcuts.suite!(["smoke", "--tag", "regression"]);
    assert.equal(result.module, "driver");
    assert.deepStrictEqual(result.args, ["suite", "smoke", "--tag", "regression"]);
  });

  it("devices → driver list-devices", () => {
    const result = shortcuts.devices!(["--json"]);
    assert.equal(result.module, "driver");
    assert.deepStrictEqual(result.args, ["list-devices", "--json"]);
  });

  it("devices without flags", () => {
    const result = shortcuts.devices!([]);
    assert.equal(result.module, "driver");
    assert.deepStrictEqual(result.args, ["list-devices"]);
  });

  it("init → skills init", () => {
    const result = shortcuts.init!(["--force"]);
    assert.equal(result.module, "skills");
    assert.deepStrictEqual(result.args, ["init", "--force"]);
  });

  it("update-skills → skills update-skills", () => {
    const result = shortcuts["update-skills"]!(["--target=/tmp/foo"]);
    assert.equal(result.module, "skills");
    assert.deepStrictEqual(result.args, ["update-skills", "--target=/tmp/foo"]);
  });
});
