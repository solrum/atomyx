import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { environmentFromVariables, resolveVariables } from "./variable-resolver.js";

describe("resolveVariables", () => {
  it("substitutes a placeholder from the env map", () => {
    const result = resolveVariables("hello ${name}", { name: "world" });
    assert.equal(result, "hello world");
  });
});

describe("environmentFromVariables", () => {
  it("renders a number as its decimal string", () => {
    const env = environmentFromVariables(new Map([["retryCount", 3]]));
    assert.equal(env.retryCount, "3");
  });

  it("renders a boolean as \"true\" or \"false\"", () => {
    const env = environmentFromVariables(
      new Map([
        ["enabled", true],
        ["disabled", false],
      ]),
    );
    assert.equal(env.enabled, "true");
    assert.equal(env.disabled, "false");
  });

  it("leaves a string unchanged", () => {
    const env = environmentFromVariables(new Map([["name", "world"]]));
    assert.equal(env.name, "world");
  });

  it("yields an empty object for an empty map", () => {
    const env = environmentFromVariables(new Map());
    assert.deepEqual(env, {});
  });
});
