import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { parseArgv, ArgvError } from "./driver-argv.js";

describe("parseArgv — commands", () => {
  it("empty args → help", () => {
    assert.equal(parseArgv([]).command, "help");
  });

  it("--help → help", () => {
    assert.equal(parseArgv(["--help"]).command, "help");
    assert.equal(parseArgv(["-h"]).command, "help");
  });

  it("--version → version", () => {
    assert.equal(parseArgv(["--version"]).command, "version");
    assert.equal(parseArgv(["-v"]).command, "version");
  });

  it("list-devices → list-devices", () => {
    const result = parseArgv(["list-devices"]);
    assert.equal(result.command, "list-devices");
    assert.equal(result.flags["--json"], undefined);
  });

  it("run → run", () => {
    assert.equal(
      parseArgv(["run", "--file", "test.yml"]).command,
      "run",
    );
  });

  it("unknown command throws", () => {
    assert.throws(() => parseArgv(["nonsense"]), ArgvError);
  });

  it("unknown command error points at atomyx-mcp for MCP use case", () => {
    assert.throws(
      () => parseArgv(["mcp", "--platform", "android"]),
      /atomyx-mcp/,
    );
  });

  it("rejects unknown positional/flag noise", () => {
    assert.throws(() => parseArgv(["list-devices", "foo"]), ArgvError);
  });
});

describe("parseArgv — boolean flags", () => {
  it("list-devices --json sets json flag", () => {
    const result = parseArgv(["list-devices", "--json"]);
    assert.equal(result.flags["--json"], true);
  });

  it("rejects --json for commands that don't accept it", () => {
    assert.throws(() => parseArgv(["version", "--json"]), ArgvError);
  });

  it("rejects unknown flags for list-devices", () => {
    assert.throws(() => parseArgv(["list-devices", "--bogus"]), ArgvError);
  });
});

describe("parseArgv — value flags", () => {
  it("run --file parses value", () => {
    const result = parseArgv(["run", "--file", "test.yml"]);
    assert.equal(result.flags["--file"], "test.yml");
  });

  it("run --file=value parses equals form", () => {
    const result = parseArgv(["run", "--file=test.yml"]);
    assert.equal(result.flags["--file"], "test.yml");
  });

  it("run with all flags", () => {
    const result = parseArgv([
      "run",
      "--file", "flow.yml",
      "--platform", "ios",
      "--device", "ABC-123",
      "--proxy", "file:/tmp/cap.jsonl",
      "--json",
    ]);
    assert.equal(result.flags["--file"], "flow.yml");
    assert.equal(result.flags["--platform"], "ios");
    assert.equal(result.flags["--device"], "ABC-123");
    assert.equal(result.flags["--proxy"], "file:/tmp/cap.jsonl");
    assert.equal(result.flags["--json"], true);
  });

  it("value flag without value throws", () => {
    assert.throws(() => parseArgv(["run", "--file"]), /requires a value/);
  });

  it("value flag with next flag as value throws", () => {
    assert.throws(
      () => parseArgv(["run", "--file", "--json"]),
      /requires a value/,
    );
  });
});

describe("parseArgv — repeatable --var flag", () => {
  it("single --var parses to a one-element array", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--var", "FOO=bar"]);
    assert.deepEqual(result.flags["--var"], ["FOO=bar"]);
  });

  it("repeated --var accumulates into an array in order", () => {
    const result = parseArgv([
      "run",
      "--file", "x.yml",
      "--var", "FOO=bar",
      "--var", "BAZ=qux",
    ]);
    assert.deepEqual(result.flags["--var"], ["FOO=bar", "BAZ=qux"]);
  });

  it("--var=KEY=VALUE equals form keeps the value's own '=' intact", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--var=FOO=bar=baz"]);
    assert.deepEqual(result.flags["--var"], ["FOO=bar=baz"]);
  });

  it("--var-file parses as a plain value flag", () => {
    const result = parseArgv([
      "run",
      "--file", "x.yml",
      "--var-file", "vars.json",
    ]);
    assert.equal(result.flags["--var-file"], "vars.json");
  });

  it("run accepts --var and --var-file together with other flags", () => {
    const result = parseArgv([
      "run",
      "--file", "x.yml",
      "--var-file", "vars.json",
      "--var", "FOO=bar",
      "--json",
    ]);
    assert.equal(result.flags["--file"], "x.yml");
    assert.equal(result.flags["--var-file"], "vars.json");
    assert.deepEqual(result.flags["--var"], ["FOO=bar"]);
    assert.equal(result.flags["--json"], true);
  });
});

describe("parseArgv — config flags", () => {
  it("run --config parses a path", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--config", "atomyx.config.yaml"]);
    assert.equal(result.flags["--config"], "atomyx.config.yaml");
  });

  it("run --env parses a single environment name, not a repeatable list", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--env", "staging"]);
    assert.equal(result.flags["--env"], "staging");
  });

  it("run accepts --config and --env together with --var", () => {
    const result = parseArgv([
      "run",
      "--file", "x.yml",
      "--config", "atomyx.config.yaml",
      "--env", "staging",
      "--var", "FOO=bar",
    ]);
    assert.equal(result.flags["--config"], "atomyx.config.yaml");
    assert.equal(result.flags["--env"], "staging");
    assert.deepEqual(result.flags["--var"], ["FOO=bar"]);
  });
});

describe("parseArgv — suite command", () => {
  it("suite with no positional and no flags parses with an undefined positional", () => {
    const result = parseArgv(["suite"]);
    assert.equal(result.command, "suite");
    assert.equal(result.positional, undefined);
  });

  it("suite <name> parses the name as a positional", () => {
    const result = parseArgv(["suite", "smoke"]);
    assert.equal(result.command, "suite");
    assert.equal(result.positional, "smoke");
  });

  it("suite <name> followed by flags parses both", () => {
    const result = parseArgv(["suite", "smoke", "--env", "staging"]);
    assert.equal(result.positional, "smoke");
    assert.equal(result.flags["--env"], "staging");
  });

  it("suite with only flags leaves the positional undefined", () => {
    const result = parseArgv(["suite", "--tag", "smoke"]);
    assert.equal(result.positional, undefined);
    assert.deepEqual(result.flags["--tag"], ["smoke"]);
  });

  it("suite --tag is repeatable", () => {
    const result = parseArgv(["suite", "--tag", "smoke", "--tag", "regression"]);
    assert.deepEqual(result.flags["--tag"], ["smoke", "regression"]);
  });

  it("suite --glob is repeatable", () => {
    const result = parseArgv([
      "suite",
      "--glob", "flows/*.yml",
      "--glob", "regression/*.yml",
    ]);
    assert.deepEqual(result.flags["--glob"], ["flows/*.yml", "regression/*.yml"]);
  });

  it("suite accepts --config, --env, --var, --var-file alongside --tag/--glob", () => {
    const result = parseArgv([
      "suite",
      "--tag", "smoke",
      "--glob", "flows/*.yml",
      "--config", "atomyx.config.yaml",
      "--env", "staging",
      "--var", "FOO=bar",
      "--var-file", "vars.json",
    ]);
    assert.deepEqual(result.flags["--tag"], ["smoke"]);
    assert.deepEqual(result.flags["--glob"], ["flows/*.yml"]);
    assert.equal(result.flags["--config"], "atomyx.config.yaml");
    assert.equal(result.flags["--env"], "staging");
    assert.deepEqual(result.flags["--var"], ["FOO=bar"]);
    assert.equal(result.flags["--var-file"], "vars.json");
  });

  it("suite accepts --preconditions and --skip-preconditions", () => {
    const withValue = parseArgv(["suite", "--preconditions", "force"]);
    assert.equal(withValue.flags["--preconditions"], "force");

    const withShorthand = parseArgv(["suite", "--skip-preconditions"]);
    assert.equal(withShorthand.flags["--skip-preconditions"], true);
  });

  it("suite rejects a flag run does not share, like --file", () => {
    assert.throws(() => parseArgv(["suite", "--file", "test.yml"]), ArgvError);
  });

  it("suite rejects --platform, which is not part of the suite surface", () => {
    assert.throws(() => parseArgv(["suite", "--platform", "ios"]), ArgvError);
  });
});

describe("parseArgv — per-command --help", () => {
  it("run --help sets help:true instead of throwing", () => {
    const result = parseArgv(["run", "--help"]);
    assert.equal(result.command, "run");
    assert.equal(result.help, true);
  });

  it("run -h sets help:true instead of throwing", () => {
    const result = parseArgv(["run", "-h"]);
    assert.equal(result.command, "run");
    assert.equal(result.help, true);
  });

  it("suite --help sets help:true instead of throwing", () => {
    const result = parseArgv(["suite", "--help"]);
    assert.equal(result.command, "suite");
    assert.equal(result.help, true);
  });

  it("suite <name> --help sets help:true alongside the positional", () => {
    const result = parseArgv(["suite", "smoke", "--help"]);
    assert.equal(result.command, "suite");
    assert.equal(result.positional, "smoke");
    assert.equal(result.help, true);
  });

  it("list-devices --help sets help:true instead of throwing", () => {
    const result = parseArgv(["list-devices", "--help"]);
    assert.equal(result.command, "list-devices");
    assert.equal(result.help, true);
  });

  it("run without --help leaves help:false", () => {
    const result = parseArgv(["run", "--file", "x.yml"]);
    assert.equal(result.help, false);
  });
});

describe("parseArgv — report flags", () => {
  it("run --report parses a comma-separated format list", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--report", "html,json"]);
    assert.equal(result.flags["--report"], "html,json");
  });

  it("run --report-dir parses a path", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--report-dir", "./reports"]);
    assert.equal(result.flags["--report-dir"], "./reports");
  });

  it("suite --report and --report-dir parse alongside --tag", () => {
    const result = parseArgv([
      "suite",
      "--tag", "smoke",
      "--report", "html",
      "--report-dir", "./reports",
    ]);
    assert.deepEqual(result.flags["--tag"], ["smoke"]);
    assert.equal(result.flags["--report"], "html");
    assert.equal(result.flags["--report-dir"], "./reports");
  });
});

describe("parseArgv for preconditions flags", () => {
  it("run --preconditions parses a value", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--preconditions", "skip"]);
    assert.equal(result.flags["--preconditions"], "skip");
  });

  it("run --preconditions=value parses the equals form", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--preconditions=force"]);
    assert.equal(result.flags["--preconditions"], "force");
  });

  it("run --skip-preconditions sets a boolean flag", () => {
    const result = parseArgv(["run", "--file", "x.yml", "--skip-preconditions"]);
    assert.equal(result.flags["--skip-preconditions"], true);
  });

  it("run accepts neither preconditions flag (both undefined)", () => {
    const result = parseArgv(["run", "--file", "x.yml"]);
    assert.equal(result.flags["--preconditions"], undefined);
    assert.equal(result.flags["--skip-preconditions"], undefined);
  });
});
