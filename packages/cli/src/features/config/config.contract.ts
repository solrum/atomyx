import type { AtomyxConfig } from "@atomyx/shared/config";

/**
 * A project config file that was found and validated, plus the
 * absolute path it was read from. Every `${ENV:NAME}` placeholder
 * inside an environment's `vars` has already been substituted from
 * the process environment by the time this is returned.
 */
export interface LoadedConfig {
  readonly path: string;
  readonly config: AtomyxConfig;
}

export interface LoadConfigOptions {
  readonly cwd: string;
  /** Explicit config file path. Bypasses discovery when given. */
  readonly configPath?: string;
}

/**
 * One config environment resolved to concrete values a run can use
 * directly: the app id it targets, its variables, and the device
 * and proxy defaults it declares.
 *
 * `platform` always comes from the selected app's own `platform`
 * field, never from the environment. An environment has no platform
 * override.
 */
export interface ResolvedEnvironment {
  readonly name: string;
  readonly appId: string;
  readonly vars: Readonly<Record<string, string>>;
  readonly platform: "android" | "ios";
  readonly deviceId?: string;
  readonly proxy?: string;
  /**
   * Path to the selected app's installable artifact, when its
   * config entry declares one. Undefined when the app has no
   * `artifact` field. A run against such an app skips auto-install
   * and clear-on-fresh rather than failing.
   */
  readonly artifact?: string;
}

/**
 * Port for locating, validating, and reading an Atomyx project
 * config. A project is not required to have one: `load` returns
 * null when discovery finds nothing, and callers keep working from
 * flags alone in that case.
 */
export interface ConfigApi {
  load(opts: LoadConfigOptions): Promise<LoadedConfig | null>;
  /**
   * Pick one environment out of a loaded config, or out of the
   * absence of one (`config` is null when no config file was found).
   *
   * When `name` is given, that environment is selected. It throws
   * when: `name` contains `=`, which signals the old `KEY=VALUE`
   * variable-injection syntax that `--var` now owns; no config was
   * found at all; or the named environment is not declared in the
   * config that was found.
   *
   * When `name` is omitted, a config with exactly one environment
   * resolves to it. No config, or a config with zero or several
   * environments, returns undefined instead of throwing, so a run
   * that never asked for an environment falls back to CLI flags.
   */
  selectEnvironment(config: LoadedConfig | null, name?: string): ResolvedEnvironment | undefined;
}
