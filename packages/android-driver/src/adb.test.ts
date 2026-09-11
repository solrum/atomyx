import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  clearAppDataArgs,
  installArgs,
  listPackagesArgs,
  parsePackageListOutput,
  uninstallArgs,
} from "./adb.js";

/**
 * Unit tests for the pure argv builders behind the app-lifecycle
 * `adb` commands, plus the `pm list packages` output parser. These
 * don't shell out to a real `adb` binary. Instead they assert the
 * exact command shape and the exact-match parsing rule, which is
 * what the adapter (`android.driver.ts`) depends on.
 */

describe("adb argv builders", () => {
  it("installArgs: adb -s <serial> install -r <source>", () => {
    assert.deepEqual(installArgs("emulator-5554", "/tmp/app.apk"), [
      "-s",
      "emulator-5554",
      "install",
      "-r",
      "/tmp/app.apk",
    ]);
  });

  it("uninstallArgs: adb -s <serial> uninstall <appId>", () => {
    assert.deepEqual(uninstallArgs("emulator-5554", "com.example.app"), [
      "-s",
      "emulator-5554",
      "uninstall",
      "com.example.app",
    ]);
  });

  it("clearAppDataArgs: adb -s <serial> shell pm clear <appId>", () => {
    assert.deepEqual(clearAppDataArgs("emulator-5554", "com.example.app"), [
      "-s",
      "emulator-5554",
      "shell",
      "pm",
      "clear",
      "com.example.app",
    ]);
  });

  it("listPackagesArgs: adb -s <serial> shell pm list packages <appId>", () => {
    assert.deepEqual(listPackagesArgs("emulator-5554", "com.example.app"), [
      "-s",
      "emulator-5554",
      "shell",
      "pm",
      "list",
      "packages",
      "com.example.app",
    ]);
  });
});

describe("parsePackageListOutput", () => {
  it("matches an exact package: line", () => {
    assert.equal(parsePackageListOutput("package:com.example.app\n", "com.example.app"), true);
  });

  it("does not match a different package sharing the filter as a prefix", () => {
    // `pm list packages com.example.app` can also return
    // `com.example.app.debug` when both are installed, so an exact
    // match guards against reporting the wrong one as installed.
    assert.equal(
      parsePackageListOutput("package:com.example.app.debug\n", "com.example.app"),
      false,
    );
  });

  it("returns false for empty output", () => {
    assert.equal(parsePackageListOutput("", "com.example.app"), false);
  });

  it("matches when the target line is among several", () => {
    const stdout = "package:com.example.other\npackage:com.example.app\n";
    assert.equal(parsePackageListOutput(stdout, "com.example.app"), true);
  });
});
