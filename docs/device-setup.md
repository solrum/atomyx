# Device Setup Guide

## Purpose

For an end user preparing an Android device, an iOS simulator, or a
physical iPhone to run Atomyx, and for anyone troubleshooting that
setup or adding API capture. It does not cover building the core
runtime or the MCP client, see
[`getting-started.md`](./getting-started.md), or every setup step and
flag, see [`cli.md`](./cli.md#driver-setup).

## Quick Start

The main path is the same on every platform: install the CLI, or build
it from source, run `atomyx setup` once for the device, then `atomyx run`.

```bash
make build-core                                           # from source only
core/bin/atomyx devices                                   # list serials and UDIDs
core/bin/atomyx setup --platform <android|ios> --device <id>
core/bin/atomyx run --file <script.yml> --platform <android|ios> --device <id>
```

`atomyx setup` runs the platform's setup steps in order, applies the
fixes it can make from this machine, and prints the exact action for
everything else. `atomyx setup --check` only reports. `atomyx run`
connects to the device itself, so nothing else needs to run first.

The `make ready-*` targets are an optional advanced path that keeps a
driver serving in its own terminal, see
[Serving a driver with make](#serving-a-driver-with-make).

---

## Environment variables

`atomyx setup` and `atomyx run` read the iOS signing settings from the
environment. Export them before the first `setup`.

| Variable | Meaning |
|---|---|
| `ATOMYX_DEV_TEAM` | Apple development team id. Required for a physical iPhone. |
| `ATOMYX_BUNDLE_ID` | Bundle id of the driver's host app, unique to your team. Defaults to `dev.atomyx.driver.host`. |
| `ATOMYX_CODE_SIGN_STYLE` | `Automatic`, the default, or `Manual`. |
| `ATOMYX_PROVISIONING_PROFILE_SPECIFIER` | Provisioning profile name. Required when the style is `Manual`. |

`ATOMYX_LOG_LEVEL` sets the console log level, see
[Console log level](./cli.md#console-log-level).

Two more variables locate files. `ATOMYX_ANDROID_APK` names an agent
APK, see [Agent APK](#agent-apk). `ATOMYX_SHARE_DIR` names the bundled
files, see [Cache and share directory](#cache-and-share-directory).

A simulator needs none of the signing variables. The authoritative description of how
each setup step reads them is in [`cli.md`](./cli.md#ios-steps).

---

## Android

### Prerequisites
- `adb` installed (Android SDK)
- USB debugging enabled on device
- The Atomyx agent APK, from a release or built from source, see
  [Agent APK](#agent-apk)

`atomyx setup --platform android --device <serial>` checks each of these,
installs the agent, enables its accessibility service, and starts the
agent. `atomyx setup --check` only reports. Enabling the Atomyx
accessibility service disables any other enabled accessibility service.
See [`atomyx driver setup`](cli.md#driver-setup) for the steps.

### Agent APK

`atomyx setup` picks the agent APK in this order:

1. The path in `ATOMYX_ANDROID_APK`.
2. The debug build in a source tree, found by looking upward from the
   binary and from the current directory.
3. The APK bundled with a release install, at
   `share/atomyx/android/atomyx-agent.apk` next to the binaries.

So a release install needs no variable and no build. The release page
also lists the same signed APK as `atomyx-agent-v<version>.apk`, which
you can point `ATOMYX_ANDROID_APK` at. From a source checkout, build
the agent instead:

```bash
(cd platforms/android-agent && ./gradlew :app:assembleDebug)
```

The release APK is signed with the project release key, and a locally
built debug agent is signed with a debug key. Android refuses to
install one over the other, so `atomyx setup` fails with
`APP_INSTALL_FAILED` and a remedy that tells you to uninstall the
agent already on the device. Atomyx never removes it for you:

```bash
adb -s <serial> uninstall dev.atomyx.agent
```

Then run `atomyx setup` again.

To start an emulator, run `atomyx devices boot <AVD name>`, which
waits until it is ready.

### Run
```bash
core/bin/atomyx setup --platform android --device <serial>
core/bin/atomyx run \
  --file examples/test-login-flow.yml \
  --platform android --device <serial>
```

`examples/test-login-flow.yml` needs the demo app `dev.atomyx.demo`
installed. Build it as described in
[`../examples/README.md`](../examples/README.md#fixture-app).

---

## iOS Simulator

### Prerequisites
- Xcode installed, and `xcodegen` (`brew install xcodegen`) whenever
  the runner is built from sources, see
  [Where the runner comes from](#where-the-runner-comes-from)
- Simulator booted, for example `atomyx devices boot "iPhone 16"`

`atomyx setup --platform ios --device <UDID>` checks the Xcode tools and
prepares the runner. A simulator needs no `iproxy` and no signing, so
the signing variables can stay unset.

#### Where the runner comes from

Atomyx chooses the iOS runner for each target in this order:

1. A source checkout, found through `ATOMYX_IOS_DRIVER_DIR` or by
   looking upward from the binary and from the current directory.
2. The prebuilt simulator runner of a release install, when its
   manifest matches your machine: the exact Xcode build, the agent
   protocol version, the host architecture, and a simulator runtime at
   or above the runner's deployment target. It is unpacked once and
   used as it is, with no build.
3. The bundled sources at `share/atomyx/ios/ios-agent`, copied once
   into the cache and built there. This needs Xcode and `xcodegen`.
   The Homebrew cask installs `xcodegen`, and a manual archive user
   runs `brew install xcodegen`.

A physical iPhone never uses the prebuilt runner, because only your
own team can sign one. It builds from a checkout or from the bundled
sources, with the signing variables set as in
[iOS Physical Device](#ios-physical-device).

The choice is logged as one line. `using the prebuilt iOS simulator
runner` says the manifest matched. `building the iOS runner from the
bundled sources` says it did not, and its `reason` field names the
mismatch, for example the selected Xcode build differs from the one
that built the runner. `atomyx setup --check` reports the source
without unpacking, copying or building anything.

#### Cache and share directory

Unpacked and copied files live under the per-user cache directory, in
`atomyx/<version>/<kind>-<fingerprint>`, which is `~/Library/Caches/atomyx`
on macOS. The install prefix is never written to. The fingerprint is a
hash of the bundled content, so a changed bundle gets a new directory.
To clear the cache, delete that folder, and the next command recreates
what it needs:

```bash
rm -rf ~/Library/Caches/atomyx
```

Atomyx finds the bundled files in `share/atomyx` next to the real path
of the binary, or one level above a `bin` directory, so a Homebrew
symlink works. Set `ATOMYX_SHARE_DIR` to a `share/atomyx` directory to
use another one. When it is set, nothing else is tried, so a wrong
path means no bundled files.

### Run
```bash
core/bin/atomyx setup --platform ios --device <UDID>
core/bin/atomyx run \
  --file examples/ios-settings.yml \
  --platform ios --device <UDID>
```

`examples/ios-settings.yml` drives the stock Settings app and needs
nothing else installed.

---

## iOS Physical Device

`--device <UDID>` selects either a booted simulator or a paired
physical device: the CLI looks the UDID up through the same scan
`atomyx devices` prints, so no separate flag marks a device as
physical. A UDID that scan does not list fails with `DEVICE_NOT_FOUND`.

### Prerequisites
- Xcode installed, and `xcodegen` (`brew install xcodegen`)
- `iproxy` (`brew install libusbmuxd`)
- `idevice_id`, so `atomyx devices` lists the iPhone
  (`brew install libimobiledevice`)
- An Apple development team

### One-time setup

Export the signing variables, then run setup:

```bash
export ATOMYX_DEV_TEAM=<team id>
export ATOMYX_BUNDLE_ID=<a bundle id unique to your team>
core/bin/atomyx setup --platform ios --device <UDID>
```

`atomyx setup` runs these steps in order:

1. `ios-xcode` checks the Xcode command line tools.
2. `ios-project` generates the driver's Xcode project with the bundle id
   in `ATOMYX_BUNDLE_ID`. Running setup again after changing the bundle
   id regenerates the project. With `ATOMYX_BUNDLE_ID` unset, an
   existing project is never regenerated, and only a missing project is
   generated, with `dev.atomyx.driver.host`.
3. `ios-iproxy` checks `iproxy`.
4. `ios-signing-team` checks the signing team and prints the exact
   `export ATOMYX_DEV_TEAM=<id>` line when it finds one team.
5. `ios-signing-style` checks the signing style in
   `ATOMYX_CODE_SIGN_STYLE` and, for `Manual`,
   `ATOMYX_PROVISIONING_PROFILE_SPECIFIER`.
6. `ios-signing-profile` proves automatic signing can sign the build.
   With no Apple account signed in to Xcode, it fails unless a current
   Xcode-managed profile of the team lists the device and allows a
   certificate in the keychain. Its remedy names signing in to Xcode,
   or `ATOMYX_CODE_SIGN_STYLE=Manual` with a profile specifier.

On first use, the first `atomyx run` installs the driver, and the
iPhone refuses to launch it until its developer certificate is trusted:
Settings, then General, then VPN and Device Management, then Trust.
Trust it, then run again.

### Run
```bash
core/bin/atomyx run \
  --file examples/ios-settings.yml \
  --platform ios --device <UDID>
```

`atomyx run` builds, installs, and starts the driver and the USB tunnel
itself.

If Automatic signing fails at `run` with a provisioning profile or
certificate mismatch, the error names the xcodebuild line that failed.
Switch to Manual signing, then rerun `setup --check` and `run`:

```bash
export ATOMYX_CODE_SIGN_STYLE=Manual
export ATOMYX_PROVISIONING_PROFILE_SPECIFIER=<profile name>
```

---

## Serving a driver with make

The `make ready-*` targets keep a driver or agent connection up in its
own terminal, for repeated runs against one device. They are optional:
`atomyx run` does not need them.

```bash
make ready-android       # Android device or emulator
make ready-ios-sim       # first booted iOS simulator
make ready-ios           # physical iPhone, reads platforms/ios-agent/device.env
make ready-ios-capture   # physical iPhone and mitmproxy
```

With several Android devices or emulators attached, `make ready-android`
fails with "more than one device/emulator". Run
`export ANDROID_SERIAL=<serial>` first to pick one. `adb devices` lists
the serials.

<!-- atomyx-allow-path: platforms/ios-agent/device.env -->

`make ready-ios` does not read the `ATOMYX_` variables. It reads
`platforms/ios-agent/device.env` instead:

```bash
cp platforms/ios-agent/device.env.example platforms/ios-agent/device.env
$EDITOR platforms/ios-agent/device.env   # DEVICE_UDID, DEV_TEAM, BUNDLE_ID
```

Leave the target running, then run scripts from another terminal:

```bash
core/bin/atomyx run \
  --file <script.yml> \
  --platform ios --device <UDID>
```

Stop everything with `make stop`.

---

## API Capture (mitmproxy)

Capture HTTP and HTTPS traffic from the app under test to validate
API responses in your test scripts.

### One-time setup

1. **Install mitmproxy:**
   ```bash
   brew install mitmproxy
   ```

2. **Install mitmproxy CA cert on device:**

   Start a temp HTTP server:
   ```bash
   cd ~/.mitmproxy && python3 -m http.server 9999
   ```

   On device (proxy OFF):
   - Safari, then `http://<your-mac-ip>:9999/mitmproxy-ca-cert.pem`
   - Settings, then General, then VPN and Device Management, then Install profile
   - Settings, then General, then About, then Certificate Trust Settings, then Enable "mitmproxy"

3. **Configure proxy on device:**
   Settings, then Wi-Fi, then [network], then HTTP Proxy, then Manual
   - Server: `<your-mac-ip>` (find via `ifconfig en0`)
   - Port: `8889`

4. **For iOS physical device, manual signing:**

   Automatic signing needs Apple servers, which the proxy can block, so
   use Manual signing with a downloaded profile. For `atomyx run`,
   export `ATOMYX_CODE_SIGN_STYLE=Manual` and
   `ATOMYX_PROVISIONING_PROFILE_SPECIFIER=<your-wildcard-profile-name>`.
   For `make ready-ios-capture`, edit `device.env`:
   ```bash
   CODE_SIGN_STYLE=Manual
   PROVISIONING_PROFILE_SPECIFIER=<your-wildcard-profile-name>
   ```

   Download a wildcard provisioning profile from
   developer.apple.com, then Profiles, if you don't have one.

### Run with capture
```bash
# Start everything (mitmdump and the driver):
make ready-ios-capture

# In another terminal:
atomyx run \
  --file script.yml \
  --platform ios --device <UDID> \
  --proxy mitmproxy:/tmp/atomyx-capture.jsonl
```

### How it works

```
Device app -> HTTP proxy (mitmproxy on Mac:8889)
                v
         JSON-lines file <- Atomyx FileCapture reads
                v
         capture + assertApi commands validate
```

Apple domains (`*.apple.com`) are automatically bypassed
(`--ignore-hosts`) so code signing verification works through
the proxy.

### Example script with capture
```yaml
appId: com.example.app
name: Login API validation
---
- launchApp
- waitFor: "Login"
- capture: "POST /api/login as: login"
- assertApi:
    from: login
    status: 200
    body:
      $.token: not_empty
```

---

## Troubleshooting

### "No devices found"
- Android: check `adb devices`, enable USB debugging
- iOS: check `idevice_id -l`, trust Mac on device

### "Developer cert not trusted"
- Turn proxy OFF, then Settings, then VPN and Device Management, then Trust, then proxy ON
- Only needed once per device per signing identity

### Detailed logs for a bug report
- Set `ATOMYX_LOG_LEVEL=info` or `debug`, then run the command again.
- The `atomyx` command writes only warnings and errors by default.
- See [Console log level](./cli.md#console-log-level).

### "capture timeout with 0 requests"
- Check proxy configured on device (Wi-Fi, then HTTP Proxy, then Manual)
- Check mitmproxy CA trusted on device
- Check `mitmdump` is running (`make mitm` or `make ready-*-capture`)

### iOS "ECONNRESET"
- With `atomyx run`, run the command again.
- With `make ready-ios`: `make stop && make ready-ios`
