import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, NoopLogger } from "@atomyx/core/infra";
import { MockDriver } from "@atomyx/driver/testing";
import {
  autoInstallIfMissing,
  launchModeToNoReset,
  resolveCliPreconditionsFlag,
  resolvePreconditionsOverride,
  validateClearDataRequiresArtifact,
} from "./driver-run-script.js";

describe("resolveCliPreconditionsFlag", () => {
  it("returns undefined when neither flag is set", () => {
    assert.equal(resolveCliPreconditionsFlag({}), undefined);
  });

  it("returns the --preconditions value", () => {
    assert.equal(resolveCliPreconditionsFlag({ "--preconditions": "skip" }), "skip");
    assert.equal(resolveCliPreconditionsFlag({ "--preconditions": "force" }), "force");
  });

  it("returns 'skip' for --skip-preconditions", () => {
    assert.equal(resolveCliPreconditionsFlag({ "--skip-preconditions": true }), "skip");
  });

  it("accepts --skip-preconditions alongside --preconditions skip", () => {
    assert.equal(
      resolveCliPreconditionsFlag({
        "--skip-preconditions": true,
        "--preconditions": "skip",
      }),
      "skip",
    );
  });

  it("throws for an invalid --preconditions value", () => {
    assert.throws(
      () => resolveCliPreconditionsFlag({ "--preconditions": "always" }),
      /expects "skip" or "force"/,
    );
  });

  it("throws when --skip-preconditions conflicts with --preconditions force", () => {
    assert.throws(
      () =>
        resolveCliPreconditionsFlag({
          "--skip-preconditions": true,
          "--preconditions": "force",
        }),
      /conflicts/,
    );
  });
});

describe("resolvePreconditionsOverride", () => {
  it("returns undefined when no source sets a value", () => {
    assert.equal(resolvePreconditionsOverride(undefined, undefined, undefined), undefined);
  });

  it("the CLI flag wins over the scenario field and the config field", () => {
    assert.equal(resolvePreconditionsOverride("force", "skip", "skip"), "force");
  });

  it("the scenario field wins over the config field when the CLI flag is unset", () => {
    assert.equal(resolvePreconditionsOverride(undefined, "force", "skip"), "force");
  });

  it("falls back to the config field when neither CLI nor scenario set a value", () => {
    assert.equal(resolvePreconditionsOverride(undefined, undefined, "force"), "force");
  });
});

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
