# Getting started with Atomyx

## Purpose

For a new end user: from an install to an AI agent driving your
phone, or a YAML script running against a device.

This guide covers installing Atomyx, MCP client setup, a first smoke
run, and where to go next. It does not cover device prerequisites, see
[`device-setup.md`](./device-setup.md), or the full YAML command
reference, see [`yml-script-reference.md`](./yml-script-reference.md).

Commands below use the installed names `atomyx` and `atomyx-mcp`. When
you build from source, use `core/bin/atomyx` and `core/bin/atomyx-mcp`
instead.

## Prerequisites

- For Android: `adb` on `PATH` (Android platform-tools).
- For iOS simulator or physical device: **Xcode 15+** and
  **xcodegen** (`brew install xcodegen`).
- For iOS physical device: an **Apple Developer team**, `iproxy`
  (`brew install libusbmuxd`), and `idevice_id` so `atomyx devices`
  lists the device (`brew install libimobiledevice`).

Building from source also needs **Go 1.25+**, **Git**, and for the
Android agent a JDK for Gradle. An older Go version also works: with
`GOTOOLCHAIN=auto`, the default, Go downloads the 1.25 toolchain on
first build, which needs network access.

## 1. Install Atomyx

Homebrew, on macOS:

```bash
brew install --cask solrum/atomyx/atomyx
```

Or download `atomyx_<version>_<os>_<arch>.tar.gz` and `SHA256SUMS` from
the [GitHub Releases](https://github.com/solrum/atomyx/releases) page
(macOS or Linux, arm64 or amd64), then verify, extract, and put the
three binaries `atomyx`, `atomyx-mcp`, and `atomyx-runtime` on your
`PATH`:

```bash
shasum -a 256 -c SHA256SUMS --ignore-missing
tar -xzf atomyx_<version>_<os>_<arch>.tar.gz
```

Keep the `share/atomyx` directory of the archive next to the binaries.
It holds the signed Android agent APK, and on macOS the iOS runner. A
release install drives devices without a source checkout, see
[`device-setup.md`](./device-setup.md). The release page also lists the
APK as `atomyx-agent-v<version>.apk`.

On iOS, a release install uses the prebuilt simulator runner when it
fits your Xcode and simulator, and otherwise builds the bundled
sources, which needs Xcode and `xcodegen`. The Homebrew cask installs
`xcodegen`, and a manual archive user runs `brew install xcodegen`.

Alternative, build from source:

```bash
git clone https://github.com/solrum/atomyx.git
cd atomyx
make build-core
```

This produces `core/bin/atomyx` and `core/bin/atomyx-mcp`, along with
a sidecar binary and two schema generators. Add `core/bin` to your
`PATH`, or reference the binaries by their full path in the steps
below.

Full build and test commands, including how to work on the core
runtime itself, are in
[`../.claude/docs/development.md`](../.claude/docs/development.md).

## 2. Set up the MCP server in your agent

Atomyx exposes its capabilities through a stdio MCP server, the
`atomyx-mcp` binary. The tool surface groups into device and app
lifecycle, UI inspection, interaction, run and bug reporting, case
studies, and script execution. See
[`mcp-tools.md`](./mcp-tools.md) for what each tool does and how it
behaves.

Add to your MCP client config (Claude Desktop, Claude Code, Cursor,
or similar):

```json
{
  "mcpServers": {
    "atomyx": {
      "type": "stdio",
      "command": "/absolute/path/to/atomyx-mcp",
      "args": []
    }
  }
}
```

Restart the client. Atomyx tools should appear, so try listing them
or ask the agent: "what atomyx tools do you have?"

## 3. Prepare a device

Prepare at least one device before asking the agent to drive it, or
before running a script. `atomyx devices` lists the serials
of Android devices and the UDIDs of booted simulators and connected
iPhones. Every command takes the device through `--device`. Without
it, a command uses the one ready device it finds. With none it fails
with `DEVICE_NOT_FOUND`, and with several it fails with
`INVALID_ARGUMENT` and lists them, so pass `--device` or `--platform`.

`atomyx setup` runs the platform's setup steps in order, applies the
fixes it can make from this machine, and prints the exact action for
everything else. Add `--check` to only report.

**Android**:

```bash
# release install: nothing to do, setup installs the bundled agent APK
# from source: (cd platforms/android-agent && ./gradlew :app:assembleDebug)
atomyx devices                                  # confirm the device shows up
atomyx setup --platform android --device <serial>
```

`atomyx setup` installs the agent APK, enables its accessibility
service, starts the agent, and checks that its protocol matches the
host. Enabling the Atomyx accessibility service turns off any other
enabled accessibility service.

To start an emulator first, run `atomyx devices boot <AVD name>`. See
[`device-setup.md`](./device-setup.md#agent-apk) for how the APK is
chosen.

**iOS physical device**:

```bash
export ATOMYX_DEV_TEAM=<team id>
export ATOMYX_BUNDLE_ID=<a bundle id unique to your team>
atomyx setup --platform ios --device <UDID>
```

The steps run in this order: `ios-xcode`, `ios-project`, `ios-iproxy`,
`ios-signing-team`, `ios-signing-style`, and `ios-signing-profile`. `ios-project` generates
the driver's Xcode project with `xcodegen`, using the bundle id in
effect, `dev.atomyx.driver.host` when `ATOMYX_BUNDLE_ID` is unset. Set
both variables before the first `setup`. Running `setup` again after
changing `ATOMYX_BUNDLE_ID` regenerates the project. Unsetting the
variable keeps the existing project as it is. Until `setup` generates
the project, `setup --check` reports it as not generated. When no team is
set, `ios-signing-team` prints the `export ATOMYX_DEV_TEAM=<id>` line
to run.

On first use, the first `run` installs the driver, and the iPhone
refuses to launch it until its developer certificate is trusted:
Settings, General, VPN and Device Management, then Trust. Trust it,
then run again.

**iOS simulator**:

```bash
atomyx devices boot "iPhone 16"                  # boots it, or succeeds if already booted
atomyx devices                                  # note the simulator UDID
atomyx setup --platform ios --device <UDID>
```

A simulator needs no `iproxy` and no signing, so `ios-iproxy`,
`ios-signing-team`, `ios-signing-style`, and `ios-signing-profile` pass
without any signing variable set.

Full setup details, troubleshooting, and proxy capture are in
[`device-setup.md`](./device-setup.md). Every setup step and
environment variable is listed in [`cli.md`](./cli.md#driver-setup).

## 4. First smoke: ask the agent

In a chat with your MCP-connected agent:

> Drive my device: list the devices you see, pick the one that says
> "android", launch the Settings app, take a screenshot, and describe
> what's on screen.

The agent calls a device tool, then an app-launch tool, then a
screenshot tool. You see the screenshot in the response.

## 5. Run a YAML script directly

Scripts run without an agent, which is useful for CI or regression
runs.

Create `test.yml`:

```yaml
format: atomyx/v1
appId: com.android.settings
name: Settings smoke
tags:
  - smoke
---
- launchApp:
    stopApp: true
- scrollUntilVisible: "Notifications"
- assertVisible: "Notifications"
- screenshot: settings_home
- back
```

Run it:

```bash
atomyx run --file test.yml --platform android --device <serial>
```

`<serial>` comes from `atomyx devices` or `adb devices`. For iOS use
`--platform ios --device <UDID>`. The script above targets the Android
Settings app. On iOS, start with `examples/ios-settings.yml`, which
drives the stock iOS Settings app and needs nothing else installed:

```bash
atomyx run --file examples/ios-settings.yml --platform ios --device <UDID>
```

For iOS, `atomyx run` builds, installs, and starts the driver, and for
a physical iPhone also the USB tunnel, and stops the driver when the
command ends. No other command needs to run first. A physical iPhone uses the
signing variables exported for `setup`.

If Automatic signing fails at `run` with a provisioning profile or
certificate mismatch, the run fails with `AGENT_SETUP_FAILED` and the
error names the xcodebuild line that failed.
Set the Manual signing variables, then rerun `setup --check` and `run`:

```bash
export ATOMYX_CODE_SIGN_STYLE=Manual
export ATOMYX_PROVISIONING_PROFILE_SPECIFIER=<profile name>
```

The first launch on a machine compiles the driver, which can take
several minutes, and progress lines are written to stderr. The compile
happens before the command takes the device, and it is bounded at 300
seconds. A compile that outlasts that fails with `RUNNER_BUILD_TIMEOUT`.

`ATOMYX_IOS_DRIVER_DIR=/absolute/path/to/atomyx/platforms/ios-agent` is
is for contributors, to point a binary that does not run from inside a
checkout at one. A release install needs no checkout and does not set
it. The same variables apply to `atomyx-mcp`.

To keep a driver serving across many commands instead, see the
optional `make ready-*` path in [`device-setup.md`](./device-setup.md).

Only one Atomyx process can drive a device at a time. A second command
against a device that is already in use fails with `DEVICE_HELD` and names
the process holding it. `atomyx doctor` reports the holder and exits `0`
instead of failing. See [`cli.md`](./cli.md) for the details.

To check that a device is reachable and healthy without running a
script, use `atomyx doctor --platform android --device <serial>`.

To look at a device's live UI tree and test selectors in a browser, run
`atomyx inspect --platform android --device <serial>` and open the URL it
prints. See [`cli.md`](./cli.md) for the idle release and Ctrl-C behavior.

Scripts can also express any W3C-style pointer gesture, including
long-press, drag, press-and-drag, and multi-finger pinch, through the
`pointer` command:

```yaml
- pointer:
    touches:
      - actions:
          - down: "Item A"
          - wait: 800
          - move: "Drop zone"
          - up
```

See [`yml-script-reference.md`](./yml-script-reference.md) for the
full form, including multiple concurrent touches, pressure, and
validation rules, and [`pointer.md`](./pointer.md) for a dedicated
gesture-authoring guide.

## 6. Run a suite of scripts

`atomyx suite` discovers and runs many scripts in one pass, selected
by tag or glob. A tag alone needs `testRoots` in the project config, so
this command adds a glob that searches the current directory. It runs
the `test.yml` from step 5, which carries the `smoke` tag:

```bash
atomyx suite --tag smoke --glob "*.yml" --platform android --device <serial>
```

Each script in a suite runs in its own clean execution context: `env`
variables and `capture` results from one script never leak into the
next. See [`yml-script-reference.md`](./yml-script-reference.md) for
scenario files that compose multiple scripts explicitly.

## Where to go next

| Want to | Read |
|---|---|
| Get a demo app to try scripts against | [`../examples/README.md`](../examples/README.md) |
| Write more complex flows: waiting, branching, API capture | [`yml-script-reference.md`](./yml-script-reference.md) |
| Every `atomyx` command and flag | [`cli.md`](./cli.md) |
| Troubleshoot device setup | [`device-setup.md`](./device-setup.md) |
| Understand the architecture | [`../.claude/docs/architecture.md`](../.claude/docs/architecture.md) |
| Extend the tool surface | [`../.claude/docs/tools.md`](../.claude/docs/tools.md) |
| Learn what traps the team already hit | [`../.claude/docs/pitfalls.md`](../.claude/docs/pitfalls.md) |
