import { describe, it, before, after } from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createFsSuiteDiscovery } from "./suite.fs.js";

describe("createFsSuiteDiscovery — resolve", () => {
  let root: string;

  before(async () => {
    root = await mkdtemp(join(tmpdir(), "atomyx-suite-discovery-"));
    await mkdir(join(root, "flows"), { recursive: true });
    await mkdir(join(root, "other"), { recursive: true });

    await writeFile(
      join(root, "flows", "login.yml"),
      "name: login\ntags: [smoke]\nsteps: []\n",
    );
    await writeFile(
      join(root, "flows", "checkout.yml"),
      "name: checkout\ntags: [regression]\nsteps: []\n",
    );
    await writeFile(
      join(root, "flows", "no-tags.yml"),
      "name: no-tags\nsteps: []\n",
    );
    await writeFile(
      join(root, "other", "random.yml"),
      "name: random\ntags: [smoke, nightly]\nsteps: []\n",
    );
    await writeFile(join(root, "flows", "notes.txt"), "not a yaml file\n");
  });

  after(async () => {
    await rm(root, { recursive: true, force: true });
  });

  it("only globs: resolves relative to cwd when testRoots is unset", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { globs: ["flows/*.yml"] },
      { cwd: root },
    );
    assert.deepEqual(
      result.map((flow) => flow.path).sort(),
      [
        join(root, "flows", "checkout.yml"),
        join(root, "flows", "login.yml"),
        join(root, "flows", "no-tags.yml"),
      ].sort(),
    );
  });

  it("only tags: matches every yaml file under testRoots carrying the tag", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { tags: ["smoke"] },
      { cwd: root, testRoots: [root] },
    );
    assert.deepEqual(
      result.map((flow) => flow.path).sort(),
      [join(root, "flows", "login.yml"), join(root, "other", "random.yml")].sort(),
    );
  });

  it("both tags and globs: ANDs the two selectors", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { tags: ["smoke"], globs: ["flows/*.yml"] },
      { cwd: root, testRoots: [root] },
    );
    assert.deepEqual(
      result.map((flow) => flow.path),
      [join(root, "flows", "login.yml")],
    );
  });

  it("deduplicates overlapping globs and returns paths sorted", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { globs: ["flows/*.yml", "flows/l*.yml"] },
      { cwd: root },
    );
    const paths = result.map((flow) => flow.path);
    assert.deepEqual(paths, [...paths].sort());
    assert.equal(
      paths.filter((p) => p === join(root, "flows", "login.yml")).length,
      1,
    );
  });

  it("ignores non-yaml files", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { globs: ["flows/*"] },
      { cwd: root },
    );
    assert.equal(
      result.some((flow) => flow.path.endsWith("notes.txt")),
      false,
    );
  });

  it("tags-only without testRoots rejects with a clear message", async () => {
    const discovery = createFsSuiteDiscovery();
    await assert.rejects(
      () => discovery.resolve({ tags: ["smoke"] }, { cwd: root }),
      /testRoots/,
    );
  });

  it("an empty selector rejects", async () => {
    const discovery = createFsSuiteDiscovery();
    await assert.rejects(() => discovery.resolve({}, { cwd: root }));
  });

  it("a missing testRoots directory contributes no candidates", async () => {
    const discovery = createFsSuiteDiscovery();
    const result = await discovery.resolve(
      { tags: ["smoke"] },
      { cwd: root, testRoots: [join(root, "does-not-exist")] },
    );
    assert.deepEqual(result, []);
  });
});
