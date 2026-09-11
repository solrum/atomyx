export type DriverHelpCommand = "run" | "suite" | "list-devices" | "version" | "help";

export function printCommandHelp(
  command: DriverHelpCommand,
  write: (s: string) => void = (s) => process.stderr.write(s),
): void {
  switch (command) {
    case "run":
      write(`atomyx driver run
  Run a single YML test script against a device.

USAGE
  atomyx driver run --file <path> [flags]

FLAGS
  --file <path>            Path to the YML test script. Required.
  --platform <ios|android> Target platform. Defaults to the selected
                           config environment's platform, or android
                           when no config environment applies.
  --device <id>            Device identifier, as reported by
                           atomyx driver list-devices.
  --proxy <type:path>      Network capture target, for example
                           file:/tmp/capture.jsonl. Defaults to the
                           selected config environment's proxy, when
                           one is configured.
  --config <path>          Path to an Atomyx project config file.
                           When omitted, the CLI looks for
                           atomyx.config.yaml or atomyx.config.yml
                           starting at the current directory and
                           walking up.
  --env <name>             Select a named environment from the
                           project config. Not needed when the config
                           declares exactly one environment, which is
                           applied automatically. When the config
                           declares zero or several environments,
                           omitting --env runs with CLI flags alone.
  --var <KEY=VALUE>        Inject a variable, available to the script
                           as \${KEY}. Repeatable. Overrides the same
                           key from --var-file, from the selected
                           config environment's variables, and from
                           the script's own env block, in that order.
  --var-file <path>        JSON file of flat key-value string
                           variables, merged in before --var is
                           applied.
  --preconditions <skip|force>
                           Override every precondition's own policy
                           for this run.
                           skip does nothing for every precondition.
                           force runs every precondition's setup
                           unconditionally.
                           Takes precedence over the scenario's and
                           the project config's preconditions field.
  --skip-preconditions     Shorthand for --preconditions skip.
  --report <formats>       Enable report generation and select its
                           output formats: html, json, or both,
                           separated by a comma. Defaults to the
                           project config's report.formats, or html
                           when neither the flag nor the config sets
                           a format but --report-dir enables
                           reporting on its own. Overrides the
                           project config's report block.
  --report-dir <path>      Directory to write the report bundle into.
                           Defaults to the project config's
                           report.outDir. Required when reporting is
                           enabled and the config sets no outDir.
  --json                   Output the result as JSON instead of text.
  --help, -h               Show this message.

EXAMPLES
  atomyx driver run --file test.yml --platform ios --device <UDID>
  atomyx driver run --file flow.yml --proxy file:/tmp/capture.jsonl
  atomyx driver run --file test.yml --report html,json --report-dir ./reports

EXIT CODES
  0    the script passed
  1    the script ran and failed
  2    the command was misused, or a usage or config error occurred
`);
      return;
    case "suite":
      write(`atomyx driver suite
  Run a named suite from the project config, or an ad-hoc suite
  selected by --tag or --glob.

USAGE
  atomyx driver suite [name] [flags]

  A suite name selects config.suites.<name> from the project config.
  Omit the name and pass --tag or --glob instead to select an ad-hoc
  suite. A name and --tag or --glob cannot be combined.

FLAGS
  --tag <name>             Select flows carrying this tag. Repeatable.
                           A flow matches when it carries at least one
                           of the given tags.
  --glob <pattern>         Select flows whose path matches this glob,
                           resolved against each testRoots directory
                           in the project config, or against the
                           current directory when testRoots is not
                           set. Repeatable. A flow matches when it
                           matches at least one glob.
  --config <path>          Path to an Atomyx project config file. Same
                           discovery rule as atomyx driver run.
  --env <name>             Select a named environment from the
                           project config. Same selection rule as
                           atomyx driver run.
  --var <KEY=VALUE>        Inject a variable, available to every flow
                           in the suite. Repeatable. Same precedence
                           rule as atomyx driver run.
  --var-file <path>        JSON file of flat key-value string
                           variables, merged in before --var is
                           applied.
  --preconditions <skip|force>
                           Override every precondition's own policy
                           for every flow in the suite.
  --skip-preconditions     Shorthand for --preconditions skip.
  --report <formats>       Enable report generation and select its
                           output formats: html, json, or both,
                           separated by a comma. Defaults to the
                           project config's report.formats, or html
                           when neither the flag nor the config sets
                           a format but --report-dir enables
                           reporting on its own. Overrides the
                           project config's report block.
  --report-dir <path>      Directory to write the report bundle into.
                           Defaults to the project config's
                           report.outDir. Required when reporting is
                           enabled and the config sets no outDir.
  --help, -h               Show this message.

  Selecting by tag alone requires testRoots in the project config, or
  a --glob to narrow the search, because a tag-only selector has no
  other way to bound which directory to scan.

EXAMPLES
  atomyx driver suite smoke
  atomyx driver suite --tag smoke --tag regression
  atomyx driver suite smoke --report html --report-dir ./reports

EXIT CODES
  0    every flow passed
  1    the suite ran and at least one flow failed
  2    the selector matched no flows, or the command was misused (the
       same code as every other usage or config error)
`);
      return;
    case "list-devices":
      write(`atomyx driver list-devices
  Enumerate devices Atomyx can currently see: Android devices and
  emulators through adb, booted iOS simulators, and iOS physical
  devices connected over USB.

USAGE
  atomyx driver list-devices [flags]

FLAGS
  --json                   Output the device list as JSON instead of
                           a formatted list.
  --help, -h               Show this message.

EXAMPLES
  atomyx driver list-devices
  atomyx driver list-devices --json
`);
      return;
    case "version":
      write(`atomyx driver version
  Print the driver module's version and exit.

USAGE
  atomyx driver version

EXAMPLES
  atomyx driver version
`);
      return;
    case "help":
      write(`atomyx driver help
  Print the driver module usage and exit. Equivalent to running
  atomyx driver with no command.

USAGE
  atomyx driver help

EXAMPLES
  atomyx driver help
`);
      return;
  }
}

export function printModuleHelp(
  write: (s: string) => void = (s) => process.stdout.write(s),
): void {
  write(`atomyx driver
  Device-interaction subcommands: run scripts, run suites, and list
  connected devices.

USAGE
  atomyx driver <command> [flags]

COMMANDS
  run [flags]              Run a single YML test script.
  suite [name] [flags]     Run a named suite from the project config,
                           or an ad-hoc suite selected by --tag or
                           --glob.
  list-devices [--json]    Enumerate connected devices.
  version                  Print the driver module's version and exit.
  help                     Print this usage and exit.

Run atomyx driver <command> --help for the full flag reference of
that command.

SHORTCUTS
  atomyx run ...            same as atomyx driver run ...
  atomyx suite ...          same as atomyx driver suite ...
  atomyx devices            same as atomyx driver list-devices

SEE ALSO
  https://atomyx.dev (documentation)
`);
}
