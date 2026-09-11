import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, NoopLogger } from "@atomyx/core/infra";
import { MockDriver } from "@atomyx/driver/testing";
import {
  autoInstallIfMissing,
  launchModeToNoReset,
  validateClearDataRequiresArtifact,
} from "./driver-run-script.js";

describe("launchModeToNoReset", () => {
  it("maps 'fresh' to noReset: false", () => {
    assert.equal(launchModeToNoReset("fresh"), false);
  });

  it("maps 'attach' to noReset: true", () => {
    assert.equal(launchModeToNoReset("attach"), true);
  });

  it("maps undefined (no config, or config with no launch section) to undefined so the runner's own attach default applies", () => {
    assert.equal(launchModeToNoReset(undefined), undefined);
  });
});

describe("validateClearDataRequiresArtifact", () => {
  it("fails fast when clearData is enabled with no artifact", () => {
    const error = validateClearDataRequiresArtifact(true, undefined);
    assert.ok(error);
    assert.match(error, /launch\.clearData/);
    assert.match(error, /artifact/);
  });

  it("passes when clearData is enabled and an artifact is configured", () => {
    assert.equal(validateClearDataRequiresArtifact(true, "/builds/app.apk"), null);
  });

  it("passes when clearData is disabled, regardless of artifact", () => {
    assert.equal(validateClearDataRequiresArtifact(false, undefined), null);
    assert.equal(validateClearDataRequiresArtifact(false, "/builds/app.apk"), null);
  });
});

describe("autoInstallIfMissing", () => {
  function buildOrchestra() {
    const driver = new MockDriver();
    const orchestra = new Orchestra({ driver, clock: new SystemClock(), logger: new NoopLogger() });
    return { driver, orchestra };
  }

  it("installs when an artifact is configured and the app is not installed", async () => {
    const { driver, orchestra } = buildOrchestra();

    await autoInstallIfMissing(orchestra, "com.example.app", "/builds/app.apk");

    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["isAppInstalled", "installApp"],
    );
    assert.ok(driver.installedApps.has("/builds/app.apk"));
  });

  it("does not install when the app is already installed", async () => {
    const { driver, orchestra } = buildOrchestra();
    driver.installedApps.add("com.example.app");

    await autoInstallIfMissing(orchestra, "com.example.app", "/builds/app.apk");

    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["isAppInstalled"],
    );
  });

  it("skips silently when no artifact is configured", async () => {
    const { driver, orchestra } = buildOrchestra();

    await autoInstallIfMissing(orchestra, "com.example.app", undefined);

    assert.deepEqual(driver.calls, []);
  });
});
