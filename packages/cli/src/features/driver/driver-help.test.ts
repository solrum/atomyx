import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { printCommandHelp, printModuleHelp } from "./driver-help.js";

describe("printCommandHelp", () => {
  it("prints run usage with its flags", () => {
    const lines: string[] = [];
    printCommandHelp("run", (s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver run --file"), "should include usage line");
    assert.ok(out.includes("--file <path>"), "should include --file flag");
    assert.ok(out.includes("--platform <ios|android>"), "should include --platform flag");
    assert.ok(out.includes("--device <id>"), "should include --device flag");
    assert.ok(out.includes("--proxy <type:path>"), "should include --proxy flag");
    assert.ok(out.includes("--config <path>"), "should include --config flag");
    assert.ok(out.includes("--env <name>"), "should include --env flag");
    assert.ok(out.includes("--var <KEY=VALUE>"), "should include --var flag");
    assert.ok(out.includes("--var-file <path>"), "should include --var-file flag");
    assert.ok(out.includes("--preconditions <skip|force>"), "should include --preconditions flag");
    assert.ok(out.includes("--skip-preconditions"), "should include --skip-preconditions flag");
    assert.ok(out.includes("--report <formats>"), "should include --report flag");
    assert.ok(out.includes("--report-dir <path>"), "should include --report-dir flag");
    assert.ok(out.includes("--json"), "should include --json flag");
    assert.ok(out.includes("--help, -h"), "should include --help flag");
  });

  it("prints suite usage with its flags", () => {
    const lines: string[] = [];
    printCommandHelp("suite", (s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver suite [name] [flags]"), "should include usage line");
    assert.ok(out.includes("--tag <name>"), "should include --tag flag");
    assert.ok(out.includes("--glob <pattern>"), "should include --glob flag");
    assert.ok(out.includes("--config <path>"), "should include --config flag");
    assert.ok(out.includes("--env <name>"), "should include --env flag");
    assert.ok(out.includes("--var <KEY=VALUE>"), "should include --var flag");
    assert.ok(out.includes("--var-file <path>"), "should include --var-file flag");
    assert.ok(out.includes("--preconditions <skip|force>"), "should include --preconditions flag");
    assert.ok(out.includes("--skip-preconditions"), "should include --skip-preconditions flag");
    assert.ok(out.includes("--report <formats>"), "should include --report flag");
    assert.ok(out.includes("--report-dir <path>"), "should include --report-dir flag");
    assert.ok(out.includes("--help, -h"), "should include --help flag");
    assert.ok(!out.includes("--file <path>"), "suite should not document --file, which it does not accept");
  });

  it("prints list-devices usage with its flags", () => {
    const lines: string[] = [];
    printCommandHelp("list-devices", (s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver list-devices [flags]"), "should include usage line");
    assert.ok(out.includes("--json"), "should include --json flag");
    assert.ok(out.includes("--help, -h"), "should include --help flag");
  });

  it("prints version usage", () => {
    const lines: string[] = [];
    printCommandHelp("version", (s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver version"), "should include command name");
    assert.ok(out.includes("USAGE"), "should include a usage section");
  });

  it("prints help usage", () => {
    const lines: string[] = [];
    printCommandHelp("help", (s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver help"), "should include command name");
  });
});

describe("printModuleHelp", () => {
  it("prints combined driver-module usage listing every command", () => {
    const lines: string[] = [];
    printModuleHelp((s) => lines.push(s));
    const out = lines.join("");
    assert.ok(out.includes("atomyx driver"), "should include module name");
    assert.ok(out.includes("atomyx driver <command> [flags]"), "should include usage line");
    assert.ok(out.includes("run [flags]"), "should list run subcommand");
    assert.ok(out.includes("suite [name] [flags]"), "should list suite subcommand");
    assert.ok(out.includes("list-devices [--json]"), "should list list-devices subcommand");
    assert.ok(out.includes("version"), "should list version subcommand");
    assert.ok(out.includes("help"), "should list help subcommand");
  });
});
