import { ArgvError, parseArgv } from "./driver-argv.js";
import { printCommandHelp, printModuleHelp } from "./driver-help.js";
import { runListDevices } from "./driver-list-devices.js";
import { runScript } from "./driver-run-script.js";
import { runSuite } from "./driver-run-suite.js";
import type { DriverFactory } from "./driver.contract.js";
import type { ConfigApi } from "../config/index.js";
import type { SuiteDiscovery } from "../suite/index.js";
import type { Reporter } from "../report/index.js";

const VERSION = "0.1.0";

const KNOWN_COMMANDS = new Set(["list-devices", "run", "suite", "version", "help"]);

export async function executeDriver(
  factory: DriverFactory,
  config: ConfigApi,
  suiteDiscovery: SuiteDiscovery,
  reporter: Reporter,
  args: readonly string[],
): Promise<void> {
  let argv;
  try {
    argv = parseArgv(args);
  } catch (err) {
    if (err instanceof ArgvError) {
      process.stderr.write(`error: ${err.message}\n\n`);
      const attempted = args[0];
      if (attempted !== undefined && KNOWN_COMMANDS.has(attempted)) {
        printCommandHelp(attempted as "list-devices" | "run" | "suite" | "version" | "help");
      } else {
        printModuleHelp(process.stderr.write.bind(process.stderr));
      }
      process.exit(2);
    }
    throw err;
  }

  switch (argv.command) {
    case "list-devices":
      if (argv.help) {
        printCommandHelp("list-devices", process.stdout.write.bind(process.stdout));
        return;
      }
      await runListDevices({ json: !!argv.flags["--json"] });
      return;
    case "run":
      if (argv.help) {
        printCommandHelp("run", process.stdout.write.bind(process.stdout));
        return;
      }
      await runScript(factory, config, reporter, argv.flags);
      return;
    case "suite":
      if (argv.help) {
        printCommandHelp("suite", process.stdout.write.bind(process.stdout));
        return;
      }
      await runSuite(factory, config, suiteDiscovery, reporter, argv.flags, argv.positional);
      return;
    case "version":
      process.stdout.write(`atomyx ${VERSION}\n`);
      return;
    case "help":
      printModuleHelp(process.stdout.write.bind(process.stdout));
      return;
  }
}
