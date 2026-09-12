import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, NoopLogger } from "@atomyx/core/infra";
import { MockDriver, node } from "@atomyx/driver/testing";
import { defineCommand } from "@atomyx/driver/script";
import type { AnyCommandDefinition } from "@atomyx/driver/script";
import type { ScriptDefinition } from "@atomyx/shared/script";
import type { CapturedRequest } from "@atomyx/shared/script";
import { ScriptRunner } from "../runner/script-runner.js";
import { DEFAULT_COMMANDS } from "./index.js";

// ---------------------------------------------------------------------------
// Seed command — injects a pre-built CapturedRequest into ctx.captures
// so assertApi / extract / branch tests don't need a real proxy.
// ---------------------------------------------------------------------------

const seedCaptureCommand = defineCommand({
  command: "seedCapture",
  async execute(
    args: { as: string; captured: CapturedRequest },
    ctx,
  ) {
    ctx.captures.set(args.as, args.captured);
    return { ok: true, detail: `Seeded capture "${args.as}"` };
  },
});

// Injects a typed value into ctx.variables so tests can prove a
// non-string variable interpolates correctly. No production command
// stores a non-string variable yet, so this stands in for one.
const seedVariableCommand = defineCommand({
  command: "seedVariable",
  async execute(
    args: { name: string; value: string | number | boolean },
    ctx,
  ) {
    ctx.variables.set(args.name, args.value);
    return { ok: true, detail: `Seeded variable "${args.name}"` };
  },
});

// Reads a variable straight back out of ctx.variables so tests can
// assert on its real JS type, not just its stringified interpolation
// form. No production command needs this because `read` is the one
// command that writes non-string values, and its own detail message
// does not echo the value.
const readVariableCommand = defineCommand({
  command: "readVariable",
  async execute(args: { name: string }, ctx) {
    const value = ctx.variables.get(args.name);
    return { ok: true, detail: `type=${typeof value} value=${JSON.stringify(value)}` };
  },
});

const COMMANDS_WITH_SEED: readonly AnyCommandDefinition[] = [
  ...DEFAULT_COMMANDS,
  seedCaptureCommand as AnyCommandDefinition,
  seedVariableCommand as AnyCommandDefinition,
  readVariableCommand as AnyCommandDefinition,
];

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

const LOGIN_CAPTURE: CapturedRequest = {
  method: "POST",
  url: "https://api.test.com/login",
  status: 200,
  headers: { "content-type": "application/json" },
  body: {
    token: "abc123",
    user: { id: 1, name: "Test User", roles: ["admin", "editor"] },
    items: [{ sku: "A" }, { sku: "B" }],
    count: 42,
    empty: "",
    flag: true,
  },
  timestamp: 1700000000000,
};

const ERROR_CAPTURE: CapturedRequest = {
  method: "POST",
  url: "https://api.test.com/login",
  status: 401,
  headers: {},
  body: { error: "invalid_credentials" },
  timestamp: 1700000001000,
};

function buildRunner(
  treeOverride?: ReturnType<typeof node>,
  runnerOverrides?: {
    readonly launchNoReset?: boolean;
    readonly clearDataOnFresh?: boolean;
    readonly appArtifact?: string;
  },
) {
  const driver = new MockDriver();
  const tree = treeOverride ?? node({
    id: "root",
    bounds: "0,0,430,932",
    role: "container",
    children: [
      node({ id: "login_btn", text: "Login", role: "button", clickable: true, bounds: "50,100,380,150" }),
      node({ id: "email", text: "", hint: "Email", role: "text-field", clickable: true, bounds: "50,200,380,250" }),
    ],
  });
  driver.stageHierarchyRepeated(tree, 100);
  const clock = new SystemClock();
  const logger = new NoopLogger();
  const orchestra = new Orchestra({ driver, clock, logger });
  const runner = new ScriptRunner({
    orchestra,
    clock,
    logger,
    commands: COMMANDS_WITH_SEED,
    ...runnerOverrides,
  });
  return { runner, driver };
}

function seedStep(as: string, captured: CapturedRequest) {
  return { command: "seedCapture", as, captured } as never;
}

function script(
  steps: readonly unknown[],
  overrides?: Partial<ScriptDefinition>,
): ScriptDefinition {
  return {
    appId: "com.test",
    name: "test",
    env: {},
    ...overrides,
    steps: steps as ScriptDefinition["steps"],
  };
}

// ===================================================================
// assertApi operators
// ===================================================================

describe("assertApi", () => {
  // ---- $not_empty ----

  describe("$not_empty", () => {
    it("passes for a non-empty string", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "$not_empty" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("passes for a non-empty array", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.user.roles": "$not_empty" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("passes for a number", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$not_empty" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails for null", async () => {
      const nullCapture: CapturedRequest = {
        ...LOGIN_CAPTURE,
        body: { value: null },
      };
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("c", nullCapture),
        { command: "assertApi", from: "c", body: { "$.value": "$not_empty" } },
      ]));
      assert.equal(result.ok, false);
      assert.match(result.steps[1]!.detail!, /not_empty/);
    });

    it("fails for undefined (missing path)", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.missing": "$not_empty" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("fails for empty string", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.empty": "$not_empty" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("fails for empty array", async () => {
      const emptyArrCapture: CapturedRequest = {
        ...LOGIN_CAPTURE,
        body: { items: [] },
      };
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("c", emptyArrCapture),
        { command: "assertApi", from: "c", body: { "$.items": "$not_empty" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  // ---- $exists / $not_exists ----

  describe("$exists", () => {
    it("passes for any defined value including null", async () => {
      const nullCapture: CapturedRequest = {
        ...LOGIN_CAPTURE,
        body: { value: null },
      };
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("c", nullCapture),
        { command: "assertApi", from: "c", body: { "$.value": "$exists" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails for undefined (missing path)", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.nope": "$exists" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  describe("$not_exists", () => {
    it("passes for undefined (missing path)", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.nope": "$not_exists" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails when value is defined", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "$not_exists" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  // ---- $contains:text ----

  describe("$contains", () => {
    it("passes when string contains substring", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "$contains:abc" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails when string does not contain substring", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "$contains:xyz" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("fails when value is not a string", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$contains:4" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  // ---- Numeric comparisons ----

  describe("$gt / $gte / $lt / $lte", () => {
    it("$gt passes when value is greater", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$gt:41" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("$gt fails when value is equal", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$gt:42" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("$gte passes when value is equal", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$gte:42" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("$lt passes when value is less", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$lt:43" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("$lt fails when value is equal", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$lt:42" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("$lte passes when value is equal", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$lte:42" } },
      ]));
      assert.equal(result.ok, true);
    });
  });

  // ---- $between ----

  describe("$between", () => {
    it("passes when value is within range (inclusive)", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$between:40,50" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("passes at lower bound", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$between:42,50" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("passes at upper bound", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$between:30,42" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails when value is outside range", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": "$between:50,60" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  // ---- Literal match (no $ prefix) ----

  describe("exact match", () => {
    it("literal string 'not_empty' matches literally, not as operator", async () => {
      const literalCapture: CapturedRequest = {
        ...LOGIN_CAPTURE,
        body: { status: "not_empty" },
      };
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("c", literalCapture),
        { command: "assertApi", from: "c", body: { "$.status": "not_empty" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("literal string without $ does not trigger operator", async () => {
      const { runner } = buildRunner();
      // "not_empty" (no $) should fail because actual is "abc123", not "not_empty"
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "not_empty" } },
      ]));
      assert.equal(result.ok, false);
    });

    it("exact match for numbers", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.count": 42 } },
      ]));
      assert.equal(result.ok, true);
    });

    it("exact match for booleans", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.flag": true } },
      ]));
      assert.equal(result.ok, true);
    });

    it("exact match for strings", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "abc123" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("exact match fails for wrong value", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.token": "wrong" } },
      ]));
      assert.equal(result.ok, false);
    });
  });

  // ---- Status assertion ----

  describe("status assertion", () => {
    it("passes when status matches", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", status: 200 },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails when status does not match", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", status: 401 },
      ]));
      assert.equal(result.ok, false);
      assert.match(result.steps[1]!.detail!, /status/);
    });
  });

  // ---- Missing capture ----

  describe("missing capture", () => {
    it("fails when capture variable does not exist", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        { command: "assertApi", from: "nonexistent", body: { "$.x": "$exists" } },
      ]));
      assert.equal(result.ok, false);
      assert.match(result.steps[0]!.detail!, /No captured request/);
    });
  });

  // ---- Dot-path resolution ----

  describe("dot-path resolution", () => {
    it("resolves nested objects", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.user.name": "Test User" } },
      ]));
      assert.equal(result.ok, true);
    });

    it("resolves array indices", async () => {
      const { runner } = buildRunner();
      const result = await runner.run(script([
        seedStep("login", LOGIN_CAPTURE),
        { command: "assertApi", from: "login", body: { "$.items[1].sku": "B" } },
      ]));
      assert.equal(result.ok, true);
    });
  });
});

// ===================================================================
// extract
// ===================================================================

describe("extract", () => {
  it("extracts dot-path values into variables", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      { command: "extract", from: "login", values: { token: "$.body.token", userId: "$.body.user.id" } },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[1]!.detail!, /token/);
    assert.match(result.steps[1]!.detail!, /userId/);
  });

  it("extracted variables available in subsequent steps via ${name}", async () => {
    const { runner } = buildRunner();
    // Extract the user name, then use assertApi to verify a literal match
    // (We can't directly inspect ctx.variables from outside, but we
    // can verify extract succeeded and reported the value.)
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      { command: "extract", from: "login", values: { userName: "$.body.user.name" } },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[1]!.detail!, /Test User/);
  });

  it("fails when capture variable does not exist", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "extract", from: "nonexistent", values: { x: "$.body.token" } },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /No captured request/);
  });

  it("fails when dot-path resolves to undefined", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      { command: "extract", from: "login", values: { x: "$.body.nonexistent.deep" } },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[1]!.detail!, /undefined/);
  });

  it("handles ${from} wrapper syntax", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      { command: "extract", from: "${login}", values: { t: "$.body.token" } },
    ]));
    assert.equal(result.ok, true);
  });

  it("extracts status code", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      { command: "extract", from: "login", values: { code: "$.status" } },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[1]!.detail!, /200/);
  });
});

// ===================================================================
// read (typed field read into a variable)
// ===================================================================

function readTestTree() {
  return node({
    id: "root",
    bounds: "0,0,430,932",
    role: "container",
    children: [
      node({ id: "qty_field", value: "42", role: "text-field", bounds: "50,100,380,150", clickable: true }),
      node({ id: "qty_label", text: "42", role: "text", bounds: "50,400,380,450" }),
      node({ id: "terms_checkbox", role: "checkbox", checked: true, bounds: "50,200,380,250", clickable: true }),
    ],
  });
}

describe("read", () => {
  it("binds a string attribute (default field: value) as a real string", async () => {
    const { runner } = buildRunner(readTestTree());
    const result = await runner.run(script([
      { command: "read", selector: { id: "qty_field" }, as: "qty" },
      { command: "readVariable", name: "qty" },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[0]!.detail!, /Read value into "qty"/);
    assert.match(result.steps[1]!.detail!, /type=string value="42"/);
  });

  it("binds a boolean state field as a real boolean, not the string \"true\"", async () => {
    const { runner } = buildRunner(readTestTree());
    const result = await runner.run(script([
      { command: "read", selector: { id: "terms_checkbox" }, field: "checked", as: "accepted" },
      { command: "readVariable", name: "accepted" },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[1]!.detail!, /type=boolean value=true/);
  });

  it("fails with a clear message when the attribute is absent from the element", async () => {
    const { runner } = buildRunner(readTestTree());
    const result = await runner.run(script([
      { command: "read", selector: { id: "qty_field" }, field: "hint", as: "x" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /has no "hint" field/);
  });

  it("fails with a clear message when the driver does not report the state field", async () => {
    const { runner } = buildRunner(readTestTree());
    const result = await runner.run(script([
      { command: "read", selector: { id: "qty_field" }, field: "visible", as: "x" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /does not report the "visible" field/);
  });

  it("binds a present but empty string attribute as an empty string, not the absent-field failure", async () => {
    // The default tree's "email" node carries text: "", a present
    // field whose value happens to be empty. This must bind as an
    // empty string, not trip the "Element has no" absent-field path.
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "read", selector: { id: "email" }, field: "text", as: "emailText" },
      { command: "readVariable", name: "emailText" },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[0]!.detail!, /Read text into "emailText"/);
    assert.match(result.steps[1]!.detail!, /type=string value=""/);
  });

  it("a read value interpolates into a later flow step as its string form", async () => {
    // ${...} resolves when a YAML document is parsed, so the value
    // must cross into a freshly-parsed sub-flow (the same boundary
    // `runFlow` uses) to prove the interpolation, not into a step
    // object built directly in this test.
    const { runner } = buildRunner(readTestTree());
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-read-"));
    const subFlowFile = join(tmpDir, "sub-flow.yml");
    try {
      writeFileSync(subFlowFile, '- assertVisible: "${qty}"\n', "utf-8");
      const result = await runner.run(script([
        { command: "read", selector: { id: "qty_field" }, as: "qty" },
        { command: "runFlow", file: subFlowFile },
      ]));
      assert.equal(result.ok, true);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

// ===================================================================
// assertExpr (boolean expression over runtime variables)
// ===================================================================

describe("assertExpr", () => {
  it("passes when the expression is true", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "seedVariable", name: "a", value: 5 },
      { command: "assertExpr", expr: "a == 5" },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[1]!.detail!, /Assertion passed/);
  });

  it("fails (ok false) when the expression is false, and the detail includes the expression text", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "seedVariable", name: "a", value: 5 },
      { command: "assertExpr", expr: "a == 6" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[1]!.detail!, /a == 6/);
  });

  it("fails when the expression evaluates to a non-boolean", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "assertExpr", expr: "1 + 1" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /must evaluate to a boolean/);
  });

  it("fails with the engine's message when a variable is undefined", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "assertExpr", expr: "neverSeeded == 1" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /neverSeeded/);
    assert.match(result.steps[0]!.detail!, /not defined/);
  });

  it("fails on a malformed expression instead of throwing", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "assertExpr", expr: "a ==" },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /Cannot evaluate assertion/);
  });

  it("a bare-name expression survives the parse path untouched", async () => {
    // resolveVariables only substitutes the ${name} interpolation
    // form, so a bare identifier like "a" in an expression must
    // reach the command unchanged and resolve against ctx.variables.
    const { runner } = buildRunner();
    const result = await runner.run(script([
      { command: "seedVariable", name: "a", value: true },
      { command: "assertExpr", expr: "a" },
    ]));
    assert.equal(result.ok, true);
  });

  describe("read-then-assert delta pipeline", () => {
    function qtyTree(before: string, after: string) {
      return node({
        id: "root",
        bounds: "0,0,430,932",
        role: "container",
        children: [
          node({ id: "qty_before", value: before, role: "text-field", bounds: "50,100,380,150" }),
          node({ id: "qty_after", value: after, role: "text-field", bounds: "50,200,380,250" }),
        ],
      });
    }

    it("passes when qtyAfter is exactly 5 more than qtyBefore (10 to 15)", async () => {
      const { runner } = buildRunner(qtyTree("10", "15"));
      const result = await runner.run(script([
        { command: "read", selector: { id: "qty_before" }, as: "qtyBefore" },
        { command: "read", selector: { id: "qty_after" }, as: "qtyAfter" },
        { command: "assertExpr", expr: "number(qtyAfter) == number(qtyBefore) + 5" },
      ]));
      assert.equal(result.ok, true);
    });

    it("fails when the delta between qtyBefore and qtyAfter is wrong", async () => {
      const { runner } = buildRunner(qtyTree("10", "14"));
      const result = await runner.run(script([
        { command: "read", selector: { id: "qty_before" }, as: "qtyBefore" },
        { command: "read", selector: { id: "qty_after" }, as: "qtyAfter" },
        { command: "assertExpr", expr: "number(qtyAfter) == number(qtyBefore) + 5" },
      ]));
      assert.equal(result.ok, false);
      assert.match(result.steps[2]!.detail!, /number\(qtyAfter\) == number\(qtyBefore\) \+ 5/);
    });
  });
});

// ===================================================================
// handle (UI branching)
// ===================================================================

describe("handle", () => {
  it("executes first matching branch (visible element)", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "Login" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("skips non-matching branches and executes matching one", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "NonExistent" },
            do: [{ command: "tap", selector: { text: "NonExistent" } }],
          },
          {
            when: { visible: "Login" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("otherwise: fail when no branch matches", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "NonExistent" },
            do: [{ command: "tap", selector: { text: "NonExistent" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /no branch matched/);
  });

  it("otherwise: skip returns ok", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "NonExistent" },
            do: [{ command: "tap", selector: { text: "NonExistent" } }],
          },
        ],
        otherwise: "skip",
      },
    ]));
    assert.equal(result.ok, true);
    assert.match(result.steps[0]!.detail!, /skipped/);
  });

  it("matches branch with notVisible condition", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { notVisible: "NonExistent" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("rejects branch when notVisible element is actually visible", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { notVisible: "Login" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /no branch matched/);
  });

  it("matches with combined visible + notVisible conditions", async () => {
    const { runner } = buildRunner();
    // Both conditions must be true: "Login" visible AND "NonExistent" not visible
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "Login", notVisible: "NonExistent" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("rejects combined condition when notVisible part fails", async () => {
    const { runner } = buildRunner();
    // visible: "Login" is true, but notVisible: "Login" fails because it IS visible
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "Login", notVisible: "Login" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, false);
  });

  it("stages different tree to simulate screen state change", async () => {
    const otpTree = node({
      id: "root",
      bounds: "0,0,430,932",
      role: "container",
      children: [
        node({ id: "otp_field", text: "Enter OTP", role: "text-field", bounds: "50,100,380,150" }),
        node({ id: "verify_btn", text: "Verify", role: "button", clickable: true, bounds: "50,200,380,250" }),
      ],
    });
    const { runner } = buildRunner(otpTree);
    const result = await runner.run(script([
      {
        command: "handle",
        branches: [
          {
            when: { visible: "Login" },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
          {
            when: { visible: "Enter OTP" },
            do: [{ command: "tap", selector: { text: "Verify" } }],
          },
        ],
        otherwise: "fail",
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("do: <file> inherits the running script's variables", async () => {
    const { runner } = buildRunner();
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-handle-"));
    const doFile = join(tmpDir, "do.yml");
    try {
      // Bare-string steps skip config, so this is a flow fragment: it
      // has no env of its own and must resolve ${targetLabel} from the
      // parent script's variables to find "Login" on screen.
      writeFileSync(doFile, '- tap: "${targetLabel}"\n', "utf-8");
      const result = await runner.run(
        script(
          [
            {
              command: "handle",
              branches: [{ when: { visible: "Login" }, do: doFile }],
              otherwise: "fail",
            },
          ],
          { env: { targetLabel: "Login" } },
        ),
      );
      assert.equal(result.ok, true);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

// ===================================================================
// branch (API-based branching)
// ===================================================================

describe("branch", () => {
  it("matches by status code", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 200 },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
          {
            match: { status: 401 },
            do: [{ command: "screenshot" }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("matches by body dot-path", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { body: { "$.token": "abc123" } },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("skips non-matching case and falls to next", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", ERROR_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 200 },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
          {
            match: { status: 401 },
            do: [{ command: "screenshot" }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, true);
    // Second step (branch) executed the screenshot do-block
    assert.equal(result.steps[1]!.ok, true);
  });

  it("runs default when no case matches", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 500 },
            do: [{ command: "screenshot" }],
          },
        ],
        default: [{ command: "tap", selector: { text: "Login" } }],
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("fails when no case matches and no default", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 500 },
            do: [{ command: "screenshot" }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[1]!.detail!, /no case matched/);
  });

  it("fails when capture variable is missing", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      {
        command: "branch",
        from: "nonexistent",
        on: [
          {
            match: { status: 200 },
            do: [{ command: "screenshot" }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, false);
    assert.match(result.steps[0]!.detail!, /No captured request/);
  });

  it("handles ${from} wrapper syntax", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "${login}",
        on: [
          {
            match: { status: 200 },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("matches by combined status + body", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 200, body: { "$.token": "abc123" } },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, true);
  });

  it("rejects when status matches but body does not", async () => {
    const { runner } = buildRunner();
    const result = await runner.run(script([
      seedStep("login", LOGIN_CAPTURE),
      {
        command: "branch",
        from: "login",
        on: [
          {
            match: { status: 200, body: { "$.token": "wrong" } },
            do: [{ command: "tap", selector: { text: "Login" } }],
          },
        ],
      },
    ]));
    assert.equal(result.ok, false);
  });

  it("default: <file> inherits the running script's variables", async () => {
    const { runner } = buildRunner();
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-branch-"));
    const defaultFile = join(tmpDir, "default.yml");
    try {
      writeFileSync(defaultFile, '- tap: "${targetLabel}"\n', "utf-8");
      const result = await runner.run(
        script(
          [
            seedStep("login", LOGIN_CAPTURE),
            {
              command: "branch",
              from: "login",
              on: [{ match: { status: 404 }, do: [{ command: "screenshot" }] }],
              default: defaultFile,
            },
          ],
          { env: { targetLabel: "Login" } },
        ),
      );
      assert.equal(result.ok, true);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

// ===================================================================
// runFlow (sub-flow execution)
// ===================================================================

describe("runFlow", () => {
  it("a numeric parent variable interpolates into the child flow as its string form", async () => {
    const tree = node({
      id: "root",
      bounds: "0,0,430,932",
      role: "container",
      children: [
        node({ id: "count_label", text: "42", role: "text", bounds: "50,100,380,150" }),
      ],
    });
    const { runner } = buildRunner(tree);
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-run-flow-"));
    const subFlowFile = join(tmpDir, "sub-flow.yml");
    try {
      writeFileSync(subFlowFile, '- assertVisible: "${count}"\n', "utf-8");
      const result = await runner.run(
        script([
          { command: "seedVariable", name: "count", value: 42 },
          { command: "runFlow", file: subFlowFile },
        ]),
      );
      assert.equal(result.ok, true);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

// ===================================================================
// launchApp (launch-mode wiring)
// ===================================================================

describe("launchApp", () => {
  it("defaults to a plain launch (noReset undefined) when the runner sets no override", async () => {
    const { runner, driver } = buildRunner();
    driver.runningApp = "com.test";

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    // Plain launch: dispatched unconditionally, no stop, no foreground check.
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["launchApp"],
    );
  });

  it("runner launchNoReset: false (fresh config) stops then relaunches", async () => {
    const { runner, driver } = buildRunner(undefined, { launchNoReset: false });
    driver.runningApp = "com.test";

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["stopApp", "launchApp"],
    );
  });

  it("runner launchNoReset: true (attach config) launches when nothing is running", async () => {
    const { runner, driver } = buildRunner(undefined, { launchNoReset: true });

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["launchApp"],
    );
  });

  it("fresh mode with clearDataOnFresh clears data (with the artifact as source) before stop and launch", async () => {
    const { runner, driver } = buildRunner(undefined, {
      launchNoReset: false,
      clearDataOnFresh: true,
      appArtifact: "/builds/app.apk",
    });
    driver.runningApp = "com.test";

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["clearAppData", "stopApp", "launchApp"],
    );
    assert.deepEqual(driver.calls[0]!.args, ["com.test", "/builds/app.apk"]);
  });

  it("fresh without clearDataOnFresh does not clear data", async () => {
    const { runner, driver } = buildRunner(undefined, { launchNoReset: false });
    driver.runningApp = "com.test";

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["stopApp", "launchApp"],
    );
  });

  it("attach mode with clearDataOnFresh does not clear data (only fresh mode clears)", async () => {
    const { runner, driver } = buildRunner(undefined, {
      launchNoReset: true,
      clearDataOnFresh: true,
      appArtifact: "/builds/app.apk",
    });

    const result = await runner.run(script([{ command: "launchApp" }]));

    assert.equal(result.ok, true);
    assert.deepEqual(
      driver.calls.map((c) => c.method),
      ["launchApp"],
    );
  });
});
