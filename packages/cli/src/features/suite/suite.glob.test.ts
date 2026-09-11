import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { matchesGlob } from "./suite.glob.js";

describe("matchesGlob — literal and single-segment wildcards", () => {
  it("matches an exact literal path", () => {
    assert.equal(matchesGlob("flows/login.yml", "flows/login.yml"), true);
  });

  it("rejects a path that differs", () => {
    assert.equal(matchesGlob("flows/logout.yml", "flows/login.yml"), false);
  });

  it("* matches any run of characters within one segment", () => {
    assert.equal(matchesGlob("flows/login.yml", "flows/*.yml"), true);
  });

  it("* does not cross a path separator", () => {
    assert.equal(matchesGlob("flows/nested/login.yml", "flows/*.yml"), false);
  });

  it("? matches exactly one character", () => {
    assert.equal(matchesGlob("flows/a1.yml", "flows/a?.yml"), true);
    assert.equal(matchesGlob("flows/a12.yml", "flows/a?.yml"), false);
  });
});

describe("matchesGlob — ** across segments", () => {
  it("**/ matches nested directories", () => {
    assert.equal(matchesGlob("flows/nested/login.yml", "**/*.yml"), true);
  });

  it("**/ also matches a file directly at the root", () => {
    assert.equal(matchesGlob("login.yml", "**/*.yml"), true);
  });

  it("** in the middle of a pattern spans any number of segments", () => {
    assert.equal(matchesGlob("flows/a/b/c/login.yml", "flows/**/login.yml"), true);
    assert.equal(matchesGlob("flows/login.yml", "flows/**/login.yml"), true);
  });

  it("rejects a path outside the ** pattern's fixed segments", () => {
    assert.equal(matchesGlob("other/login.yml", "flows/**/login.yml"), false);
  });
});
