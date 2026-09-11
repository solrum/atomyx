import { describe, it, beforeEach, afterEach } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, mkdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createFsConfig } from "./config.fs.js";
import type { LoadedConfig } from "./config.contract.js";

function makeTempDir(): string {
  return mkdtempSync(join(tmpdir(), "atomyx-config-test-"));
}

const BASE_CONFIG = `
project: Demo
apps:
  - id: main
    platform: android
    appId: com.example.app
environments:
  staging:
    app: main
`;

describe("createFsConfig — discovery", () => {
  let root: string;

  beforeEach(() => {
    root = makeTempDir();
  });

  afterEach(() => {
    rmSync(root, { recursive: true, force: true });
  });

  it("finds atomyx.config.yaml by walking up from a nested cwd", async () => {
    writeFileSync(join(root, "atomyx.config.yaml"), BASE_CONFIG, "utf8");
    const nested = join(root, "a", "b", "c");
    mkdirSync(nested, { recursive: true });

    const config = createFsConfig();
    const loaded = await config.load({ cwd: nested });

    assert.ok(loaded);
    assert.equal(loaded!.path, join(root, "atomyx.config.yaml"));
    assert.equal(loaded!.config.project, "Demo");
  });

  it("returns null when no config file exists anywhere above cwd", async () => {
    const nested = join(root, "a", "b");
    mkdirSync(nested, { recursive: true });

    const config = createFsConfig();
    const loaded = await config.load({ cwd: nested });

    assert.equal(loaded, null);
  });

  it("uses an explicit configPath instead of discovery", async () => {
    const explicitDir = join(root, "elsewhere");
    mkdirSync(explicitDir, { recursive: true });
    const explicitPath = join(explicitDir, "custom.yaml");
    writeFileSync(explicitPath, BASE_CONFIG, "utf8");

    const config = createFsConfig();
    const loaded = await config.load({ cwd: root, configPath: explicitPath });

    assert.ok(loaded);
    assert.equal(loaded!.path, explicitPath);
  });
});

describe("createFsConfig — validation", () => {
  let root: string;

  beforeEach(() => {
    root = makeTempDir();
  });

  afterEach(() => {
    rmSync(root, { recursive: true, force: true });
  });

  it("names the offending field path when the config is invalid", async () => {
    writeFileSync(
      join(root, "atomyx.config.yaml"),
      `
project: Demo
apps:
  - id: main
    platform: android
    appId: com.example.app
environments:
  staging:
    app: does-not-exist
`,
      "utf8",
    );

    const config = createFsConfig();
    await assert.rejects(
      () => config.load({ cwd: root }),
      /environments\.staging\.app/,
    );
  });
});

describe("createFsConfig — ${ENV:NAME} resolution", () => {
  let root: string;
  const ORIGINAL = process.env.ATOMYX_TEST_TOKEN;

  beforeEach(() => {
    root = makeTempDir();
  });

  afterEach(() => {
    rmSync(root, { recursive: true, force: true });
    if (ORIGINAL === undefined) delete process.env.ATOMYX_TEST_TOKEN;
    else process.env.ATOMYX_TEST_TOKEN = ORIGINAL;
  });

  it("substitutes ${ENV:NAME} from the process environment", async () => {
    process.env.ATOMYX_TEST_TOKEN = "secret-value";
    writeFileSync(
      join(root, "atomyx.config.yaml"),
      `
project: Demo
apps:
  - id: main
    platform: android
    appId: com.example.app
environments:
  staging:
    app: main
    vars:
      token: \${ENV:ATOMYX_TEST_TOKEN}
`,
      "utf8",
    );

    const config = createFsConfig();
    const loaded = await config.load({ cwd: root });

    assert.equal(loaded!.config.environments.staging!.vars!.token, "secret-value");
  });

  it("throws naming the missing variable when it is unset", async () => {
    delete process.env.ATOMYX_TEST_TOKEN;
    writeFileSync(
      join(root, "atomyx.config.yaml"),
      `
project: Demo
apps:
  - id: main
    platform: android
    appId: com.example.app
environments:
  staging:
    app: main
    vars:
      token: \${ENV:ATOMYX_TEST_TOKEN}
`,
      "utf8",
    );

    const config = createFsConfig();
    await assert.rejects(
      () => config.load({ cwd: root }),
      /ATOMYX_TEST_TOKEN/,
    );
  });
});

describe("createFsConfig — selectEnvironment", () => {
  const config = createFsConfig();

  function loaded(environments: string): LoadedConfig {
    return {
      path: "/fake/atomyx.config.yaml",
      config: {
        project: "Demo",
        apps: [
          { id: "main", platform: "android", appId: "com.example.app" },
          { id: "alt", platform: "ios", appId: "com.example.alt" },
        ],
        environments: JSON.parse(environments),
      },
    };
  }

  it("returns the named environment", () => {
    const result = config.selectEnvironment(
      loaded(
        JSON.stringify({
          staging: { app: "main" },
          prod: { app: "alt" },
        }),
      ),
      "prod",
    );
    assert.equal(result.name, "prod");
    assert.equal(result.appId, "com.example.alt");
  });

  it("throws naming available environments when the requested one is absent", () => {
    assert.throws(
      () =>
        config.selectEnvironment(
          loaded(JSON.stringify({ staging: { app: "main" } })),
          "missing",
        ),
      /staging/,
    );
  });

  it("returns the only environment when name is omitted and exactly one exists", () => {
    const result = config.selectEnvironment(
      loaded(JSON.stringify({ staging: { app: "main" } })),
    );
    assert.equal(result.name, "staging");
    assert.equal(result.appId, "com.example.app");
  });

  it("throws telling the caller to pick one when several environments exist and name is omitted", () => {
    assert.throws(
      () =>
        config.selectEnvironment(
          loaded(
            JSON.stringify({
              staging: { app: "main" },
              prod: { app: "alt" },
            }),
          ),
        ),
      /--env/,
    );
  });
});
