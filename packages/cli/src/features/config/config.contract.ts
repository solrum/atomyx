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
 */
export interface ResolvedEnvironment {
  readonly name: string;
  readonly appId: string;
  readonly vars: Readonly<Record<string, string>>;
  readonly platform?: "android" | "ios";
  readonly deviceMatch?: string;
  readonly proxy?: string;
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
   * Pick one environment out of a loaded config. When `name` is
   * omitted, a config with exactly one environment resolves to it;
   * a config with zero or several environments throws, because the
   * caller must disambiguate.
   */
  selectEnvironment(config: LoadedConfig, name?: string): ResolvedEnvironment;
}
