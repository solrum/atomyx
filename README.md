# Atomyx

> AI agents driving real mobile apps: cross-platform, selector-first,
> open source.

![License](https://img.shields.io/badge/license-MIT-blue)
![Status](https://img.shields.io/badge/status-in%20development-orange)

Atomyx lets an AI agent, or a plain YAML script, test a real iOS or
Android app through one small runtime that leaves a reviewable record
of every run and every bug it finds.

By [Solrum](https://atomyx.dev). MIT.

## What sets Atomyx apart

| Atomyx | Proof |
|---|---|
| Drives a physical iPhone over USB, not only the iOS Simulator, from the same CLI and the same scripts | [`docs/device-setup.md`](./docs/device-setup.md#ios-physical-device) |
| Speaks MCP natively: 29 tools, including run tracking, bug reports, and pass, fail, and flaky statistics persisted on disk for later review | [`docs/mcp-tools.md`](./docs/mcp-tools.md#run-tracking) |
| Asserts on the app's network traffic inside a UI script: capture a request, check its response, extract values into variables, and branch on the result | [`docs/yml-script-reference.md`](./docs/yml-script-reference.md#api-capture) |
| Runs the same YAML script from the CLI in CI or from an agent through `run_script`, with no agent required | [`docs/mcp-tools.md`](./docs/mcp-tools.md#run_script) |

## Install

Homebrew, on macOS:

```bash
brew install --cask solrum/atomyx/atomyx
```

The cask installs `atomyx`, `atomyx-mcp`, and `atomyx-runtime`, and it
depends on `xcodegen`, which the iOS runner build uses.

Manual download, on macOS or Linux, arm64 or amd64. Get
`atomyx_<version>_<os>_<arch>.tar.gz` and `SHA256SUMS` from the
[GitHub Releases](https://github.com/solrum/atomyx/releases) page,
then:

```bash
shasum -a 256 -c SHA256SUMS --ignore-missing
tar -xzf atomyx_<version>_<os>_<arch>.tar.gz
```

Put the three binaries on your `PATH`, and keep the `share/atomyx`
directory next to them. The macOS binaries are signed with a Developer
ID and notarized. There is no Windows build.

A release install drives devices without a source checkout:

- Android: `atomyx setup` installs the bundled agent APK.
- iOS Simulator: Atomyx uses the bundled prebuilt runner when it fits
  your Xcode and simulator, and otherwise builds the bundled sources.
  Both need Xcode. Building needs `xcodegen`, which the cask installs
  and a manual archive user installs with `brew install xcodegen`.
- Physical iPhone: Atomyx builds the bundled sources, and you supply
  your own signing team.

To work on Atomyx itself, build from source as described next.

## Quick start

With a release install, use `atomyx` and `atomyx-mcp` in place of
`core/bin/atomyx` and `core/bin/atomyx-mcp` below, and skip the build
step, and skip the Gradle build of the Android agent. The bundled
Android agent and iOS runner are covered in
[`docs/device-setup.md`](./docs/device-setup.md).

Prerequisites for building from source:

- Go and Git, for every platform.
- For iOS: Xcode and `xcodegen` (`brew install xcodegen`). A physical
  iPhone also needs an Apple development team, `iproxy`
  (`brew install libusbmuxd`), and `idevice_id` to list it
  (`brew install libimobiledevice`).
- For Android: `adb` on `PATH` and a JDK.

The full list is in
[`docs/getting-started.md`](./docs/getting-started.md#prerequisites).

Build the CLI once, when working from source:

```bash
git clone https://github.com/solrum/atomyx.git
cd atomyx
make build-core                    # builds core/bin/atomyx and atomyx-mcp
```

**Physical iPhone**, connected over USB, with its UDID from
`core/bin/atomyx devices`:

```bash
export ATOMYX_DEV_TEAM=<team id>
export ATOMYX_BUNDLE_ID=<a bundle id unique to your team>
core/bin/atomyx setup --platform ios --device <UDID>
core/bin/atomyx run --file examples/ios-settings.yml --platform ios --device <UDID>
```

Set both variables before the first `setup`, because `setup` generates
the driver's Xcode project with the bundle id in effect. Running
`setup` again after changing `ATOMYX_BUNDLE_ID` regenerates it.
Unsetting the variable keeps the existing project as it is. When no
team is set, `setup` prints the `export ATOMYX_DEV_TEAM=<id>` line to
run.

On first use, the first `run` installs the driver, and the iPhone
refuses to launch it until its developer certificate is trusted:
Settings, General, VPN and Device Management, then Trust. Trust it,
then run again.

`atomyx run` builds, installs, and starts the driver and the USB tunnel
itself. If Automatic signing fails with a provisioning profile or
certificate mismatch, set `ATOMYX_CODE_SIGN_STYLE=Manual` and
`ATOMYX_PROVISIONING_PROFILE_SPECIFIER=<profile name>`, then rerun
`setup --check` and `run`.

**iOS Simulator**, booted: use the simulator UDID that
`core/bin/atomyx devices` prints in the same two commands. A simulator
needs no signing variables. When the runner is built from sources,
`setup --check` reports the driver project as not generated until
`setup` generates it.

`examples/ios-settings.yml` drives the stock Settings app, so it needs
nothing else installed.

**Android**, with a device connected over USB debugging or an emulator
running:

```bash
(cd platforms/android-agent && ./gradlew :app:assembleDebug)
core/bin/atomyx devices            # note the device serial
core/bin/atomyx setup --platform android --device <serial>
core/bin/atomyx run --file examples/test-login-flow.yml --platform android --device <serial>
```

`examples/test-login-flow.yml` needs the demo app `dev.atomyx.demo`
installed first. Build it from `examples/atomyx-demo` as described in
[`examples/README.md`](./examples/README.md#fixture-app).

`atomyx setup` installs the agent APK, enables its accessibility
service, starts the agent, and checks that its protocol matches the
host. Enabling the Atomyx accessibility service turns off any other
enabled accessibility service. Add `--check` to any `setup` command to
only report.

Every setup step and environment variable is listed in
[`docs/cli.md`](./docs/cli.md#driver-setup).

## How it works

```
            +-----------+     +-----------+
AI agent -> | atomyx-mcp|     | atomyx CLI| <- YAML script or CI job
            +-----------+     +-----------+
                    \             /
                     v           v
                  +---------------+
                  |  core runtime  |
                  |  (driver port, |
                  |  script engine)|
                  +---------------+
                     /           \
                    v             v
          +----------------+  +----------------+
          | Android agent  |  |   iOS agent    |
          | (Kotlin APK)   |  | (XCUITest bundle)|
          +----------------+  +----------------+
```

One core runtime, one `Driver` port. `atomyx-mcp` exposes it as an MCP
tool surface for AI agents, and the `atomyx` CLI exposes it for scripts
and CI. A native agent per platform does the actual on-device work
(accessibility tree dump, tap, swipe, screenshot), speaking a small
wire protocol back to the core.

## What it feels like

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

One YAML format for iOS and Android. Device selection,
selector resolution, scroll-into-view, and gesture dispatch are handled
for you.

## Use with an AI agent (MCP)

Install a release, or build from source with `make build-core`, which
produces `core/bin/atomyx-mcp`. Then point your MCP client at the
binary:

```json
{
  "mcpServers": {
    "atomyx": { "type": "stdio", "command": "/absolute/path/to/atomyx/core/bin/atomyx-mcp" }
  }
}
```

Restart the client. See [`docs/mcp-tools.md`](./docs/mcp-tools.md) for
what each tool does.

## Documentation

| Audience | Entry point |
|---|---|
| End users (install, run, script) | [`docs/`](./docs/) |
| Contributors (architecture, internals, pitfalls) | [`.claude/docs/`](./.claude/docs/) |
| YAML script authors | [`docs/yml-script-reference.md`](./docs/yml-script-reference.md) |
| Device setup (Android and iOS) | [`docs/device-setup.md`](./docs/device-setup.md) |
| MCP tool behavior | [`docs/mcp-tools.md`](./docs/mcp-tools.md) |
| Known limitations and workarounds | [`docs/known-limitations.md`](./docs/known-limitations.md) |
| Module status and how to check it | [`docs/status.md`](./docs/status.md) |

A separate desktop IDE, Atomyx Studio, is a developer preview with
feature work paused, and is not covered by these docs.

## Contributing

Issues and pull requests are welcome. Start with
[`.claude/docs/development.md`](./.claude/docs/development.md) for
build, test, and extension workflows, and
[`.claude/docs/architecture.md`](./.claude/docs/architecture.md) for
the design contract.

## License

MIT. See [`LICENSE`](./LICENSE).
