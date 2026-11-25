# Device Setup Guide

One-time setup to get Atomyx ready for testing on Android or iOS.

## Quick Start

```bash
# Build everything
make build

# Android, then plug device + run
make ready-android

# iOS simulator, then boot sim + run
make ready-ios-sim

# iOS physical device, setup once, then run
make ready-ios

# With API capture (mitmproxy)
make ready-ios-capture
```

---

## Android

### Prerequisites
- `adb` installed (Android SDK)
- USB debugging enabled on device
- Atomyx agent APK installed:
  ```bash
  cd platforms/android-agent
  ./gradlew :app:assembleDebug
  adb install -r app/build/outputs/apk/debug/app-debug.apk
  ```

`atomyx setup --platform android --device <serial>` checks each of these
and installs the agent and enables its accessibility service for you.
`atomyx setup --check` only reports. Enabling the Atomyx accessibility
service disables any other enabled accessibility service. See
[`atomyx driver setup`](cli.md#driver-setup) for the steps.

### Run
```bash
make ready-android
atomyx run \
  --file examples/test-login-flow.yml \
  --platform android --device <serial>
```

---

## iOS Simulator

### Prerequisites
- Xcode installed
- Simulator booted (`xcrun simctl boot <UDID>`)

`atomyx setup --platform ios --device <UDID>` checks the Xcode tools. A
simulator needs no `iproxy` and no signing.

### Run
```bash
make ready-ios-sim
# In another terminal:
atomyx run \
  --file examples/test-login-flow.yml \
  --platform ios --device <UDID>
```

---

## iOS Physical Device

`--device <UDID>` selects either a booted simulator or a paired
physical device: the CLI looks the UDID up through the same scan
`atomyx list-devices` prints, so no separate flag marks a device as
physical. A UDID that scan does not list fails with `DEVICE_NOT_FOUND`.

### One-time setup

`atomyx setup --platform ios --device <UDID>` prepares the host:

- It checks the Xcode command line tools.
- It generates the driver's Xcode project with the bundle id in
  `ATOMYX_BUNDLE_ID`, `dev.atomyx.driver.host` when unset. Generation
  needs `xcodegen`, installed with `brew install xcodegen`.
- It checks `iproxy`.
- It checks the signing team and prints the exact
  `export ATOMYX_DEV_TEAM=<id>` line when it finds one team.
- It checks the signing style in `ATOMYX_CODE_SIGN_STYLE` and, for
  `Manual`, `ATOMYX_PROVISIONING_PROFILE_SPECIFIER`.

It never writes `device.env`, so steps 1 and 2 below stay manual. See
[`atomyx driver setup`](cli.md#driver-setup) for the steps.

1. **Create config file:**
   ```bash
   cd platforms/ios-agent
   cp device.env.example device.env
   ```

2. **Edit `device.env`:**
   ```bash
   DEVICE_UDID=<your-device-udid>    # idevice_id -l
   DEV_TEAM=<your-team-id>           # developer.apple.com, then Membership
   BUNDLE_ID=com.example.atomyx      # any bundle id under your team
   ```

3. **Build + install (first time, no proxy):**
   ```bash
   cd platforms/ios-agent
   make build-device
   make install-device
   ```

4. **Trust developer cert on device:**
   Settings, then General, then VPN & Device Management, then Trust

### Run
```bash
make ready-ios
# In another terminal:
atomyx run \
  --file examples/test-login-flow.yml \
  --platform ios --device <UDID>
```

---

## API Capture (mitmproxy)

Capture HTTP/HTTPS traffic from the app under test to validate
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
   - Settings, then General, then VPN & Device Management, then Install profile
   - Settings, then General, then About, then Certificate Trust Settings, then Enable "mitmproxy"

3. **Configure proxy on device:**
   Settings, then Wi-Fi, then [network], then HTTP Proxy, then Manual
   - Server: `<your-mac-ip>` (find via `ifconfig en0`)
   - Port: `8889`

4. **For iOS physical device, manual signing:**

   Edit `device.env`:
   ```bash
   CODE_SIGN_STYLE=Manual
   PROVISIONING_PROFILE_SPECIFIER=<your-wildcard-profile-name>
   ```

   Download a wildcard provisioning profile from
   developer.apple.com, then Profiles, if you don't have one.

### Run with capture
```bash
# Start everything (mitmdump + driver):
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

## Stop everything
```bash
make stop
```

---

## Troubleshooting

### "No devices found"
- Android: check `adb devices`, enable USB debugging
- iOS: check `idevice_id -l`, trust Mac on device

### "Developer cert not trusted"
- Turn proxy OFF, then Settings, then VPN & Device Management, then Trust, then proxy ON
- Only needed once per device per signing identity

### "capture timeout with 0 requests"
- Check proxy configured on device (Wi-Fi, then HTTP Proxy, then Manual)
- Check mitmproxy CA trusted on device
- Check `mitmdump` is running (`make mitm` or `make ready-*-capture`)

### iOS "ECONNRESET"
- Restart iproxy: `pkill iproxy && iproxy -u <UDID> 22087:22087 &`
- Or: `make stop && make ready-ios`
