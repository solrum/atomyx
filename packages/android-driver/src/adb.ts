import { execFile, type ExecFileException } from "node:child_process";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);

/**
 * Minimal wrapper around the `adb` CLI for the lifecycle operations
 * this driver needs: port forwarding and device enumeration. Kept
 * tiny on purpose — anything beyond forwarding belongs in the
 * Kotlin APK or the platform test layer, not the host adapter.
 *
 * Error handling convention: the functions here throw a plain
 * `Error` with a descriptive message when `adb` is missing or
 * fails. Callers catch at the Driver boundary and convert into a
 * connect-time failure the consumer can report.
 */

export class AdbError extends Error {
  constructor(
    message: string,
    public readonly stderr?: string,
  ) {
    super(message);
    this.name = "AdbError";
  }
}

async function adb(
  args: string[],
  opts?: { signal?: AbortSignal },
): Promise<{ stdout: string; stderr: string }> {
  try {
    const { stdout, stderr } = await execFileAsync("adb", args, { signal: opts?.signal });
    return { stdout, stderr };
  } catch (err) {
    // Preserve AbortError identity. Callers threading `CallOptions.signal`
    // (see the Driver port contract) rely on `err.name === "AbortError"`
    // to distinguish a caller-initiated cancellation from an adb failure.
    if (err instanceof Error && err.name === "AbortError") {
      throw err;
    }
    const e = err as ExecFileException & { stderr?: string };
    if (e.code === "ENOENT") {
      throw new AdbError(
        "adb not found on PATH. Install Android platform-tools " +
          "(brew install --cask android-platform-tools) and ensure " +
          "`adb` is reachable.",
      );
    }
    throw new AdbError(
      `adb ${args.join(" ")} failed: ${e.message}`,
      e.stderr ?? undefined,
    );
  }
}

/**
 * Spawn `adb -s <serial> forward tcp:<hostPort> tcp:<devicePort>`.
 * Idempotent on the adb side — re-running with the same ports is a
 * no-op, not an error.
 */
export async function adbForward(
  serial: string,
  hostPort: number,
  devicePort: number,
): Promise<void> {
  await adb(["-s", serial, "forward", `tcp:${hostPort}`, `tcp:${devicePort}`]);
}

/**
 * Remove a previously established forward. Best-effort — any
 * failure (e.g. forward already removed) is swallowed because
 * disconnect paths should not throw.
 */
export async function adbForwardRemove(serial: string, hostPort: number): Promise<void> {
  try {
    await adb(["-s", serial, "forward", "--remove", `tcp:${hostPort}`]);
  } catch {
    // best effort
  }
}

/**
 * Enumerate currently-connected Android devices (including
 * emulators). Parses the output of `adb devices -l`:
 *
 *   List of devices attached
 *   emulator-5554          device product:sdk_gphone64_arm64 model:sdk_gphone64_arm64
 *   R3CT909XYZ             device product:a23xq model:SM_A235F
 *
 * Returns entries only for lines ending with `device` (skip
 * `offline`, `unauthorized`, `no device` rows).
 */
export interface AdbDeviceEntry {
  readonly serial: string;
  readonly state: "device" | "offline" | "unauthorized";
  readonly model?: string;
  readonly product?: string;
}

/**
 * Argv builders for the app-lifecycle `adb` invocations. Kept as
 * pure functions, separate from the functions that actually shell
 * out, so command construction is unit-testable without spawning a
 * process or requiring a connected device.
 */
export function installArgs(serial: string, source: string): string[] {
  return ["-s", serial, "install", "-r", source];
}

export function uninstallArgs(serial: string, appId: string): string[] {
  return ["-s", serial, "uninstall", appId];
}

export function clearAppDataArgs(serial: string, appId: string): string[] {
  return ["-s", serial, "shell", "pm", "clear", appId];
}

export function listPackagesArgs(serial: string, appId: string): string[] {
  return ["-s", serial, "shell", "pm", "list", "packages", appId];
}

/** Install the APK at `source` (a host-side path), replacing an existing install. */
export async function adbInstall(
  serial: string,
  source: string,
  opts?: { signal?: AbortSignal },
): Promise<void> {
  await adb(installArgs(serial, source), opts);
}

/** Uninstall `appId`. Errors when the package is not installed propagate as `AdbError`. */
export async function adbUninstall(
  serial: string,
  appId: string,
  opts?: { signal?: AbortSignal },
): Promise<void> {
  await adb(uninstallArgs(serial, appId), opts);
}

/** Clear `appId`'s data in place via `pm clear`. The app stays installed. */
export async function adbClearAppData(
  serial: string,
  appId: string,
  opts?: { signal?: AbortSignal },
): Promise<void> {
  await adb(clearAppDataArgs(serial, appId), opts);
}

/**
 * True when `appId` is installed. `pm list packages <filter>` can
 * return more than one line when `filter` is a prefix of several
 * package ids, so this requires an exact match on the
 * `package:<appId>` line rather than treating any output as a hit.
 */
export async function adbIsAppInstalled(
  serial: string,
  appId: string,
  opts?: { signal?: AbortSignal },
): Promise<boolean> {
  const { stdout } = await adb(listPackagesArgs(serial, appId), opts);
  return parsePackageListOutput(stdout, appId);
}

/** Pure parser for `pm list packages` output. See `adbIsAppInstalled`. */
export function parsePackageListOutput(stdout: string, appId: string): boolean {
  return stdout
    .split("\n")
    .map((line) => line.trim())
    .some((line) => line === `package:${appId}`);
}

export async function adbListDevices(): Promise<AdbDeviceEntry[]> {
  const { stdout } = await adb(["devices", "-l"]);
  const lines = stdout.trim().split("\n").slice(1);
  const out: AdbDeviceEntry[] = [];
  for (const line of lines) {
    const parts = line.trim().split(/\s+/);
    if (parts.length < 2) continue;
    const [serial, state, ...extras] = parts;
    if (!serial || !state) continue;
    const entry: AdbDeviceEntry = {
      serial,
      state: state === "device" ? "device" : state === "offline" ? "offline" : "unauthorized",
      model: extras.find((e) => e.startsWith("model:"))?.slice("model:".length),
      product: extras.find((e) => e.startsWith("product:"))?.slice("product:".length),
    };
    out.push(entry);
  }
  return out;
}
