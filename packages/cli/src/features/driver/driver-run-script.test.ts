import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { launchModeToNoReset } from "./driver-run-script.js";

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
