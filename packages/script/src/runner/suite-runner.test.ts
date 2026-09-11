import { describe, it, after } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, NoopLogger } from "@atomyx/core/infra";
import { MockDriver, node } from "@atomyx/driver/testing";
import type { CapturedRequest, NetworkCapture } from "@atomyx/shared/script";
import { SuiteRunner } from "./suite-runner.js";
import type { SuiteEntry } from "./suite-runner.js";
import { memoryScriptLoader } from "./scenario-runner.js";
import type { LoadScript } from "./scenario-runner.js";

function buildOrchestra() {
  const driver = new MockDriver();
  const tree = node({
    id: "root",
    bounds: "0,0,430,932",
    role: "container",
    children: [
      node({
        id: "login_btn",
        text: "Login",
        role: "button",
        clickable: true,
        bounds: "50,100,380,150",
      }),
    ],
  });
  driver.stageHierarchyRepeated(tree, 200);
  const clock = new SystemClock();
  const logger = new NoopLogger();
  const orchestra = new Orchestra({ driver, clock, logger });
  return { orchestra, clock, logger, driver };
}

const PASSING_SCRIPT = `
appId: com.test
name: Passing
env: {}
---
- launchApp
- tap: "Login"
`;

const FAILING_SCRIPT = `
appId: com.test
name: Failing
env: {}
---
- launchApp
- tap: "DoesNotExist"
`;

const SCENARIO_YAML = `
name: Mini scenario
scripts:
  - child.yml
`;

const doDir = mkdtempSync(join(tmpdir(), "atomyx-suite-runner-test-"));
after(() => rmSync(doDir, { recursive: true, force: true }));

/**
 * Real `createLoadScript` factory, the same shape `driver-run-suite.ts`
 * builds: bound to one scenario entry's own directory, reading its
 * child scripts from disk relative to that directory.
 */
function fsCreateLoadScript(scenarioBaseDir: string): LoadScript {
  return (relativePath: string): string =>
    readFileSync(resolve(scenarioBaseDir, relativePath), "utf-8");
}

describe("SuiteRunner", () => {
  it("keeps running later entries after an earlier one fails", async () => {
    const { orchestra, clock, logger } = buildOrchestra();
    const runner = new SuiteRunner({ orchestra, clock, logger });
    const entries: SuiteEntry[] = [
      { path: "fail.yml", content: FAILING_SCRIPT },
      { path: "pass.yml", content: PASSING_SCRIPT },
    ];

    const result = await runner.run(entries);

    assert.equal(result.ok, false);
    assert.equal(result.total, 2);
    assert.equal(result.passed, 1);
    assert.equal(result.failed, 1);
    assert.deepEqual(
      result.entries.map((e) => e.status),
      ["failed", "passed"],
    );
  });

  it("dispatches a script entry and a scenario entry to their matching kind", async () => {
    const { orchestra, clock, logger } = buildOrchestra();
    const runner = new SuiteRunner({
      orchestra,
      clock,
      logger,
      createLoadScript: () =>
        memoryScriptLoader({ "child.yml": PASSING_SCRIPT }),
    });
    const entries: SuiteEntry[] = [
      { path: "script.yml", content: PASSING_SCRIPT },
      { path: "scenario.yml", content: SCENARIO_YAML },
    ];

    const result = await runner.run(entries);

    assert.equal(result.ok, true);
    assert.deepEqual(
      result.entries.map((e) => e.kind),
      ["script", "scenario"],
    );
    assert.deepEqual(
      result.entries.map((e) => e.status),
      ["passed", "passed"],
    );
  });

  it("does not leak a runtime variable extracted in one entry into the next", async () => {
    const { orchestra, clock, logger, driver } = buildOrchestra();
    const stubCapture: NetworkCapture = {
      async start() {},
      async stop() {},
      async waitForRequest(): Promise<CapturedRequest> {
        return {
          method: "POST",
          url: "https://api.test.com/login",
          status: 200,
          headers: {},
          body: { token: "abc123" },
          timestamp: 0,
        };
      },
      getAll: () => [],
    };
    const runner = new SuiteRunner({
      orchestra,
      clock,
      logger,
      networkCapture: stubCapture,
    });

    // handle's inline `do:` steps are resolved against the script's own
    // env at parse time, before any step runs, so they cannot observe a
    // variable extracted at runtime. A `do:` given as a file path is the
    // one case the runner re-resolves against the run's current runtime
    // variables (see handle.command.ts), so it is the only way to prove
    // whether a later entry can see an earlier entry's extracted value.
    const flowFile = join(doDir, "type-secret.yml");
    writeFileSync(flowFile, '- type: "${secret}"\n');
    const doBlock = JSON.stringify(flowFile);

    // Entry A captures a request and extracts its token into the
    // runtime variable "secret", then types it once "Login" is visible.
    const entryA = `
appId: com.test
name: EntryA
env: {}
---
- launchApp
- capture: { pattern: "POST /login", as: login }
- extract:
    from: login
    values:
      secret: $.body.token
- handle:
    - when: { visible: "Login" }
      do: ${doBlock}
`;
    // Entry B never extracts anything, so "${secret}" must stay
    // unresolved here if entries do not share runtime variables.
    const entryB = `
appId: com.test
name: EntryB
env: {}
---
- launchApp
- handle:
    - when: { visible: "Login" }
      do: ${doBlock}
`;

    const result = await runner.run([
      { path: "a.yml", content: entryA },
      { path: "b.yml", content: entryB },
    ]);

    assert.equal(result.ok, true);
    const typedTexts = driver.calls
      .filter((c) => c.method === "inputText")
      .map((c) => c.args[0]);
    assert.deepEqual(typedTexts, ["abc123", "${secret}"]);
  });

  it("returns ok:true and no entries for an empty selection", async () => {
    const { orchestra, clock, logger } = buildOrchestra();
    const runner = new SuiteRunner({ orchestra, clock, logger });

    const result = await runner.run([]);

    assert.equal(result.ok, true);
    assert.equal(result.total, 0);
    assert.deepEqual(result.entries, []);
  });

  it("resolves each scenario entry's child scripts relative to that entry's own directory, not a shared base", async () => {
    const { orchestra, clock, logger } = buildOrchestra();

    const dirA = join(doDir, "dir-a");
    const dirB = join(doDir, "dir-b");
    mkdirSync(dirA, { recursive: true });
    mkdirSync(dirB, { recursive: true });
    // Same child filename in both directories, but different content,
    // so a resolver that silently reused one directory for every
    // entry (instead of each entry's own directory) would prove it
    // by running the wrong script for one of the two entries.
    writeFileSync(join(dirA, "child.yml"), PASSING_SCRIPT);
    writeFileSync(join(dirB, "child.yml"), FAILING_SCRIPT);

    const runner = new SuiteRunner({
      orchestra,
      clock,
      logger,
      createLoadScript: fsCreateLoadScript,
    });

    const entries: SuiteEntry[] = [
      { path: join(dirA, "scenario.yml"), content: SCENARIO_YAML },
      { path: join(dirB, "scenario.yml"), content: SCENARIO_YAML },
    ];

    const result = await runner.run(entries);

    assert.deepEqual(
      result.entries.map((e) => e.status),
      ["passed", "failed"],
    );
  });

  it("folds a scenario entry's own preconditions field into the override applied to its child scripts", async () => {
    const { orchestra, clock, logger, driver } = buildOrchestra();

    // The precondition's own policy is "skip", so its `setup` (a tap
    // on "Login") only runs when a run-level override forces it. The
    // scenario's own `preconditions: force` field is the only source
    // of that override here, which proves it reached the child script.
    const childWithSkippedPrecondition = `
appId: com.test
name: Child
env: {}
preconditions:
  - check: { visible: "NotThere" }
    setup:
      - tap: "Login"
    policy: skip
---
- launchApp
`;
    const scenarioForcingPreconditions = `
name: Force scenario
preconditions: force
scripts:
  - child.yml
`;

    const runner = new SuiteRunner({
      orchestra,
      clock,
      logger,
      createLoadScript: () =>
        memoryScriptLoader({ "child.yml": childWithSkippedPrecondition }),
    });

    const result = await runner.run(
      [{ path: "scenario.yml", content: scenarioForcingPreconditions }],
      { resolvePreconditions: (flowLevel) => flowLevel },
    );

    assert.equal(result.ok, true);
    assert.equal(driver.calls.filter((c) => c.method === "tap").length, 1);
  });
});
