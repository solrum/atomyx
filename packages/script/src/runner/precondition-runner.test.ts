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
import { ScriptRunner } from "./script-runner.js";
import { DEFAULT_COMMANDS } from "../commands/index.js";

/**
 * These tests exercise `precondition-runner.ts` through `ScriptRunner`
 * rather than in isolation, because dedup and the run-level override
 * are threaded end to end (main script, `requires`, and `runFlow` all
 * share one `ScriptRunner` instance's dedup set) and that wiring is
 * exactly what these tests need to guard.
 */

function treeWithout(): ReturnType<typeof node> {
  return node({ id: "root", bounds: "0,0,430,932", role: "container", children: [] });
}

function treeWith(label: string): ReturnType<typeof node> {
  return node({
    id: "root",
    bounds: "0,0,430,932",
    role: "container",
    children: [
      node({ id: "el", text: label, role: "button", clickable: true, bounds: "50,100,380,150" }),
    ],
  });
}

/** Records every invocation in `calls`; optionally runs a side effect. */
function trackedCommand(
  name: string,
  calls: string[],
  onExecute?: () => void,
): AnyCommandDefinition {
  return defineCommand({
    command: name,
    async execute() {
      calls.push(name);
      onExecute?.();
      return { ok: true, detail: `${name} ran` };
    },
  }) as AnyCommandDefinition;
}

function buildRunner(
  driver: MockDriver,
  extraCommands: readonly AnyCommandDefinition[] = [],
  overrides?: { readonly preconditionsOverride?: "skip" | "force" },
): ScriptRunner {
  const clock = new SystemClock();
  const logger = new NoopLogger();
  const orchestra = new Orchestra({ driver, clock, logger });
  return new ScriptRunner({
    orchestra,
    clock,
    logger,
    commands: [...DEFAULT_COMMANDS, ...extraCommands],
    ...overrides,
  });
}

function script(overrides: Partial<ScriptDefinition>): ScriptDefinition {
  return {
    appId: "com.test",
    name: "test",
    env: {},
    steps: [{ command: "sleep", ms: 0 }],
    ...overrides,
  } as ScriptDefinition;
}

describe("preconditions — ensure (default policy)", () => {
  it("bypasses setup when check already passes", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWith("Home"), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)]);

    const result = await runner.run(
      script({
        preconditions: [
          { check: { visible: "Home" }, setup: [{ command: "setupA" } as never] },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, []);
  });

  it("runs setup when check fails, then proceeds once check passes", async () => {
    const driver = new MockDriver();
    driver.stageHierarchy(treeWithout());
    const calls: string[] = [];
    const runner = buildRunner(driver, [
      trackedCommand("setupA", calls, () => driver.stageHierarchy(treeWith("Home"))),
    ]);

    const result = await runner.run(
      script({
        preconditions: [
          { check: { visible: "Home" }, setup: [{ command: "setupA" } as never] },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, ["setupA"]);
  });

  it("fails with a clear, specific error when check is still unmet after setup ran", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWithout(), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)]);

    const result = await runner.run(
      script({
        preconditions: [
          { check: { visible: "Home" }, setup: [{ command: "setupA" } as never] },
        ],
      }),
    );

    assert.equal(result.ok, false);
    assert.deepEqual(calls, ["setupA"]);
    assert.match(result.steps[0]!.detail!, /Precondition not met after setup/);
    assert.match(result.steps[0]!.detail!, /Home/);
  });
});

describe("preconditions — always policy and run-level force", () => {
  it("always runs setup even when check would already pass", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWith("Home"), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)]);

    const result = await runner.run(
      script({
        preconditions: [
          {
            check: { visible: "Home" },
            setup: [{ command: "setupA" } as never],
            policy: "always",
          },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, ["setupA"]);
  });

  it("run-level force runs setup even for a precondition whose own policy is skip", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWith("Home"), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)], {
      preconditionsOverride: "force",
    });

    const result = await runner.run(
      script({
        preconditions: [
          {
            check: { visible: "Home" },
            setup: [{ command: "setupA" } as never],
            policy: "skip",
          },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, ["setupA"]);
  });
});

describe("preconditions — skip policy / run-level skip", () => {
  it("a precondition with its own policy 'skip' does nothing", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWithout(), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)]);

    const result = await runner.run(
      script({
        preconditions: [
          {
            check: { visible: "Home" },
            setup: [{ command: "setupA" } as never],
            policy: "skip",
          },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, []);
  });

  it("run-level skip overrides every precondition, including one whose own policy is 'always'", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWithout(), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)], {
      preconditionsOverride: "skip",
    });

    const result = await runner.run(
      script({
        preconditions: [
          {
            check: { visible: "Home" },
            setup: [{ command: "setupA" } as never],
            policy: "always",
          },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, []);
  });
});

describe("preconditions — setup dedup", () => {
  it("a setup referenced by two preconditions in the same script runs only once", async () => {
    const driver = new MockDriver();
    driver.stageHierarchyRepeated(treeWith("Home"), 5);
    const calls: string[] = [];
    const runner = buildRunner(driver, [trackedCommand("setupA", calls)]);
    const buildSetup = () => [{ command: "setupA" } as never];

    const result = await runner.run(
      script({
        preconditions: [
          { check: { visible: "Home" }, setup: buildSetup(), policy: "always" },
          { check: { visible: "Home" }, setup: buildSetup(), policy: "always" },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(calls, ["setupA"]);
  });

  it("a file-referenced setup reached via a required flow and the main script runs only once", async () => {
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-precondition-"));
    try {
      const setupPath = join(tmpDir, "setup.yml");
      const requiredPath = join(tmpDir, "required.yml");
      writeFileSync(setupPath, "- pressKey: back\n", "utf-8");
      writeFileSync(
        requiredPath,
        [
          "appId: com.test",
          "name: required",
          "preconditions:",
          `  - check: { visible: "Home" }`,
          `    setup: ${setupPath}`,
          "    policy: always",
          "---",
          "- sleep: 0",
        ].join("\n"),
        "utf-8",
      );

      const driver = new MockDriver();
      const runner = buildRunner(driver);

      const result = await runner.run(
        script({
          requires: [requiredPath],
          preconditions: [{ check: { visible: "Home" }, setup: setupPath, policy: "always" }],
        }),
      );

      assert.equal(result.ok, true);
      assert.equal(driver.calls.filter((c) => c.method === "pressKey").length, 1);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

describe("preconditions — missing setup file", () => {
  it("a missing setup file produces a clean failure instead of a thrown exception", async () => {
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-precondition-missing-"));
    try {
      const missingPath = join(tmpDir, "does-not-exist.yml");
      const driver = new MockDriver();
      driver.stageHierarchyRepeated(treeWithout(), 5);
      const runner = buildRunner(driver);

      const result = await runner.run(
        script({
          preconditions: [{ check: { visible: "Home" }, setup: missingPath }],
        }),
      );

      assert.equal(result.ok, false);
      assert.equal(result.steps.length, 1);
      assert.match(result.steps[0]!.detail!, /Precondition setup file not found/);
      assert.ok(result.steps[0]!.detail!.includes(missingPath));
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

describe("preconditions — ensure setups are never deduped", () => {
  it("a setup shared by two ensure preconditions re-runs when the later check fails after state regresses", async () => {
    const driver = new MockDriver();
    driver.stageHierarchy(treeWithout());
    const calls: string[] = [];
    const runner = buildRunner(driver, [
      trackedCommand("setupA", calls, () => driver.stageHierarchy(treeWith("Home"))),
      trackedCommand("regress", calls, () => driver.stageHierarchy(treeWithout())),
    ]);

    const result = await runner.run(
      script({
        preconditions: [
          { check: { visible: "Home" }, setup: [{ command: "setupA" } as never] },
          {
            // Runs unconditionally (policy: always) and puts the
            // device back into the state the first setup was meant
            // to fix, modeling state that regressed mid-run.
            check: { visible: "Unrelated" },
            setup: [{ command: "regress" } as never],
            policy: "always",
          },
          { check: { visible: "Home" }, setup: [{ command: "setupA" } as never] },
        ],
      }),
    );

    assert.equal(result.ok, true);
    assert.deepEqual(
      calls.filter((c) => c === "setupA"),
      ["setupA", "setupA"],
    );
  });
});

describe("preconditions — setup path resolution matches runFlow and requires", () => {
  it("resolves a relative setup path against the current working directory", async () => {
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-precondition-cwd-"));
    const originalCwd = process.cwd();
    try {
      writeFileSync(join(tmpDir, "setup.yml"), "- pressKey: back\n", "utf-8");
      process.chdir(tmpDir);

      const driver = new MockDriver();
      driver.stageHierarchy(treeWithout());
      driver.stageHierarchyRepeated(treeWith("Home"), 5);
      const runner = buildRunner(driver);

      const result = await runner.run(
        script({
          preconditions: [{ check: { visible: "Home" }, setup: "setup.yml" }],
        }),
      );

      assert.equal(result.ok, true);
      assert.equal(driver.calls.filter((c) => c.method === "pressKey").length, 1);
    } finally {
      process.chdir(originalCwd);
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});

describe("preconditions — in-flow state change", () => {
  it("an earlier step changes device state so a later runFlow sub-flow's check passes without its setup running", async () => {
    const tmpDir = mkdtempSync(join(tmpdir(), "atomyx-test-precondition-runflow-"));
    try {
      const subFlowPath = join(tmpDir, "sub.yml");
      const missingSetupPath = join(tmpDir, "does-not-exist.yml");
      writeFileSync(
        subFlowPath,
        [
          "appId: com.test",
          "name: sub",
          "preconditions:",
          `  - check: { visible: "Home" }`,
          `    setup: ${missingSetupPath}`,
          "---",
          "- sleep: 0",
        ].join("\n"),
        "utf-8",
      );

      const driver = new MockDriver();
      const revealTree = treeWith("Home");
      const runner = buildRunner(driver, [
        trackedCommand("revealHome", [], () => driver.stageHierarchy(revealTree)),
      ]);

      const result = await runner.run(
        script({
          steps: [
            { command: "revealHome" } as never,
            { command: "runFlow", file: subFlowPath },
          ],
        }),
      );

      // If the precondition's setup had run, the missing path would
      // fail the run (see "preconditions — missing setup file"), so
      // a passing result here proves the sub-flow's check already
      // held and setup never ran.
      assert.equal(result.ok, true);
    } finally {
      rmSync(tmpDir, { recursive: true, force: true });
    }
  });
});
