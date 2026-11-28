# Changelog

All notable changes to Atomyx will be documented in this file.

Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Atomyx is in development. Notable changes are recorded under Unreleased.

## [Unreleased]

## [0.1.1] - 2026-11-29

### Fixed

- The `atomyx` command line writes only warnings and errors to the console by default, so a failure such as `AGENT_SETUP_FAILED` for a driver project that setup has not generated is no longer preceded by a raw JSON progress line. Set `ATOMYX_LOG_LEVEL=info` to see every entry.
- `atomyx setup --platform ios` on a physical device no longer reports complete when automatic signing cannot work. With no Apple account signed in to Xcode, the new `ios-signing-profile` step fails unless an Xcode-managed provisioning profile of the team is current, covers the runner, lists the device and allows a certificate in the keychain, and its remedy names signing in to Xcode or `ATOMYX_CODE_SIGN_STYLE=Manual` with `ATOMYX_PROVISIONING_PROFILE_SPECIFIER`, instead of the first `atomyx run` failing with `AGENT_SETUP_FAILED`.
- `atomyx doctor --bundle` masks device serials and UDIDs, keeping their last four characters, in `devices.json` and in the run files, so the zip is safe to share.
- `atomyx setup --platform ios` with no ready iOS device or simulator now fails with `DEVICE_NOT_FOUND` before any step runs. Setup and iOS build failures show a signing team id as `****` and its last four characters, and the remedy names the command that prints the full Team ID.
- `atomyx run` on a scenario prints why a script did not pass under its line, such as the `PROXY_REQUIRED` abort with its remedy or the detail of the failed step, instead of only `failed`. `examples/README.md` now shows the `--proxy` flag that `checkout-regression.scenario.yml` needs.
- With no device and no `adb` on PATH, `atomyx doctor`, `atomyx setup` and `atomyx run` without `--platform` now scan iOS too and fail with `DEVICE_NOT_FOUND` when nothing is ready, with a remedy that says `adb` is only needed for Android and names `atomyx devices boot`, instead of `AGENT_SETUP_FAILED`. `--platform android` still reports the missing `adb`.
- A command that names no device, such as a bare `atomyx doctor`, uses the one ready device it finds instead of assuming `emulator-5554`, so a physical Android phone works on the first command. With no ready device it fails with `DEVICE_NOT_FOUND`, and with several it fails with `INVALID_ARGUMENT` and lists them.
- `atomyx doctor` and device selection report an Android device that adb lists but cannot read, such as an emulator shutting down, with the coded error `AGENT_UNREACHABLE` and a remedy, instead of `UNKNOWN`.
- `atomyx doctor` and `atomyx run` with `--platform ios` and no `--device` now pick the one booted simulator or connected iPhone and provision its runner, instead of failing with `DEVICE_NOT_FOUND` and a remedy that asks for `make serve` in a source checkout. Several devices fail with `INVALID_ARGUMENT` and none with `DEVICE_NOT_FOUND`.
- A bare `atomyx setup` or `atomyx setup --check` follows the same device rule as `atomyx doctor`: the one ready device decides the platform, so a lone simulator no longer runs the Android steps. Several ready devices fail with `INVALID_ARGUMENT` and none with `DEVICE_NOT_FOUND`. `atomyx doctor` also reports the platform of the device it picked.
- `atomyx --help` lists `inspect`, and `atomyx skills --help` and `atomyx runs --help` print the group help and exit 0 instead of reporting an unknown command and exiting 2.
- An MCP tool call with invalid arguments reports the failing argument and the rule it broke, without the server's working directory as a `file://` path.

## [0.1.0] - 2026-11-28

First release. Atomyx is a cross-platform runtime that lets a human QA
engineer or an AI agent drive a real Android or iOS app. Humans use the
`atomyx` CLI and YAML scripts, and agents use the `atomyx-mcp` MCP
server, both over the same runtime. The release ships macOS binaries
signed with a Developer ID and notarized, Linux binaries, a signed
Android agent APK, an iOS Simulator runner, and a Homebrew cask, all on
GitHub Releases.

### Added
- Self-contained release archives. Each archive carries a
  `share/atomyx` directory with the Android agent APK, and on macOS the
  iOS agent sources and a prebuilt iOS Simulator runner. A release
  install installs the agent and builds or unpacks the runner without
  a source checkout. The prebuilt runner is used when its manifest
  matches the selected Xcode build, the agent protocol version, the host
  architecture and the simulator runtime, and otherwise the bundled
  sources are built from a per-version cache.
- Release artifacts for tags `v*`: `atomyx`, `atomyx-mcp`, and
  `atomyx-runtime` archives for macOS and Linux on arm64 and amd64, a
  `SHA256SUMS` file, the signed Android agent APK, and the iOS
  Simulator runner with a manifest. The macOS binaries are signed with
  a Developer ID and notarized. Install with
  `brew install --cask solrum/atomyx/atomyx`.
- `atomyx devices boot` (also `atomyx driver boot`) boots an iOS
  simulator or an Android emulator AVD and waits until it is ready.
- `get_ui_tree` accepts `interactiveOnly` and compact output modes.
  The default output is unchanged.
- `press_key` works with the same keys on Android and iOS.
- The `explore_app` MCP prompt, and example agent scripts under
  `examples/agents`.
- `atomyx mcp-config` writes one MCP server entry per device into an
  MCP client configuration file.
- `atomyx runs summary` groups the bug findings of agent runs into
  distinct bugs.
- CI templates for an Android emulator and an iOS Simulator under
  `examples/ci`.
- `atomyx` CLI: a `driver` module (`run`, `suite`, `list-devices`,
  `doctor`) and a `skills` module (`init`, `update-skills`), plus
  top-level shortcuts `atomyx run`, `atomyx suite`, `atomyx devices`,
  `atomyx doctor`, `atomyx init`, and `atomyx update-skills`.
- `atomyx-mcp`: a stdio MCP server exposing tools for device and app
  lifecycle, UI inspection, interaction, run and bug reporting, case
  studies, and script execution.
- Suite discovery: `atomyx suite` runs a named suite declared in
  project config, or an ad-hoc selection of flows by tag or glob,
  with each script executing in its own clean context.
- Project configuration: a config file with environment profiles,
  loaded via `--config` and selected via `--env`, resolving platform,
  device, proxy, and variables ahead of a run.
- Script engine: an expression engine with typed variables (string,
  number, boolean), a `read` command that binds an element field to a
  variable, `assertExpr` for boolean expressions over variables, and
  `assertExists` for an occlusion-independent presence check.
- Script engine flow control: `handle` polls a set of conditions
  until one becomes visible, `branch` routes deterministically on a
  captured API response, `runFlow` invokes a sub-flow inline, and
  `requires` runs setup flows before a script's own steps.
- Script engine preconditions: a script declares a precondition, and
  a run applies a skip or force policy with per-flow deduplication.
- API capture: `capture` and `assertApi` against network traffic
  recorded through a proxy, with `extract` binding a captured value
  into a variable.
- A unified `pointer` step expressing arbitrary multi-finger touch
  sequences through a single `touches` list, with `longPress`,
  `pinch`, and `rotate` as sugar steps for the common cases, and a
  `capture` primitive inside a pointer sequence for a mid-gesture
  screenshot on both Android and iOS.
- A per-run report bundle in HTML and JSON, and a per-command help
  reference for the CLI.
- `run_script` flags the failed step and the top-level result with
  `deviceLost` when a run aborts because the device or agent went
  unreachable.

### Changed
- Breaking: the `pointer` step takes a single `touches` list. A
  script written against the previous multi-shape pointer form must
  migrate its steps to the `touches` form described in
  `docs/yml-script-reference.md`.
- Report screenshots are named by their content type.

### Fixed
- Typing waits for the target field to hold focus before sending
  text, closing a race that could land input in the wrong field.
- A reset launch on Android fails when the app cannot actually be
  force-stopped, instead of reporting a successful reset.
- Android dispatches a multi-pointer gesture as per-segment
  continued strokes, so gestures with independent per-finger timing,
  such as pinch and rotate, land correctly.
- `select_device` reports the kind of the device actually bound,
  taken from the driver, instead of echoing back the caller's kind
  argument.
