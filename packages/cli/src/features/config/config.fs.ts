import { access, readFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { parse as parseYaml } from "yaml";
import { AtomyxConfigSchema, type AtomyxConfig } from "@atomyx/shared/config";
import type {
  ConfigApi,
  LoadConfigOptions,
  LoadedConfig,
  ResolvedEnvironment,
} from "./config.contract.js";

const CONFIG_FILE_NAMES = ["atomyx.config.yaml", "atomyx.config.yml"];

const ENV_REF_PATTERN = /\$\{ENV:([A-Za-z_][A-Za-z0-9_]*)\}/g;

export function createFsConfig(): ConfigApi {
  return {
    async load(opts: LoadConfigOptions): Promise<LoadedConfig | null> {
      const path = opts.configPath
        ? resolve(opts.cwd, opts.configPath)
        : await discoverConfigPath(resolve(opts.cwd));
      if (path === null) return null;

      const raw = await readConfigFile(path);
      const parsed: unknown = parseYaml(raw);
      const result = AtomyxConfigSchema.safeParse(parsed);
      if (!result.success) {
        const issues = result.error.issues
          .map((issue) => `${issue.path.join(".") || "(root)"}: ${issue.message}`)
          .join("; ");
        throw new Error(`Invalid Atomyx config at ${path}: ${issues}`);
      }

      return { path, config: resolveEnvRefs(result.data, path) };
    },

    selectEnvironment(
      loaded: LoadedConfig | null,
      name?: string,
    ): ResolvedEnvironment | undefined {
      if (name !== undefined && name.includes("=")) {
        throw new Error(
          `--env now selects a named environment from the project config, ` +
            `and no longer injects a variable. Use --var ${name} to inject a variable.`,
        );
      }

      if (loaded === null) {
        if (name !== undefined) {
          throw new Error(
            `--env "${name}" was given, but no atomyx.config.yaml or ` +
              `atomyx.config.yml was found.`,
          );
        }
        return undefined;
      }

      const names = Object.keys(loaded.config.environments);
      let selected: string;
      if (name !== undefined) {
        if (!(name in loaded.config.environments)) {
          throw new Error(
            `Environment "${name}" not found in ${loaded.path}. ` +
              `Available environments: ${names.join(", ") || "(none)"}.`,
          );
        }
        selected = name;
      } else if (names.length === 1) {
        selected = names[0]!;
      } else {
        // Zero or several environments with no --env: apply none and
        // let the run fall back to CLI flags, rather than forcing the
        // caller to disambiguate a choice they never asked for.
        return undefined;
      }

      const environment = loaded.config.environments[selected]!;
      const app = loaded.config.apps.find((candidate) => candidate.id === environment.app)!;

      return {
        name: selected,
        appId: app.appId,
        vars: environment.vars ?? {},
        platform: app.platform,
        deviceId: environment.device,
        proxy: environment.proxy,
        artifact: app.artifact,
      };
    },
  };
}

async function discoverConfigPath(startDir: string): Promise<string | null> {
  let dir = startDir;
  for (;;) {
    for (const name of CONFIG_FILE_NAMES) {
      const candidate = join(dir, name);
      if (await fileExists(candidate)) return candidate;
    }
    const parent = dirname(dir);
    if (parent === dir) return null;
    dir = parent;
  }
}

async function fileExists(path: string): Promise<boolean> {
  try {
    await access(path);
    return true;
  } catch {
    return false;
  }
}

async function readConfigFile(path: string): Promise<string> {
  try {
    return await readFile(path, "utf8");
  } catch {
    throw new Error(`Config file not found: ${path}`);
  }
}

/**
 * Substitutes every `${ENV:NAME}` occurrence inside each
 * environment's `vars` values with `process.env.NAME`. Fields
 * outside `vars` are not scanned: those are structural config, not
 * user-authored strings, so silently rewriting them would hide
 * misconfiguration instead of failing loudly.
 */
function resolveEnvRefs(config: AtomyxConfig, path: string): AtomyxConfig {
  const environments = Object.fromEntries(
    Object.entries(config.environments).map(([name, environment]) => {
      if (!environment.vars) return [name, environment];
      return [name, { ...environment, vars: resolveVars(environment.vars, name, path) }];
    }),
  );
  return { ...config, environments };
}

function resolveVars(
  vars: Readonly<Record<string, string>>,
  environmentName: string,
  path: string,
): Record<string, string> {
  const resolved: Record<string, string> = {};
  for (const [key, value] of Object.entries(vars)) {
    resolved[key] = value.replace(ENV_REF_PATTERN, (_match, varName: string) => {
      const fromEnv = process.env[varName];
      if (fromEnv === undefined) {
        throw new Error(
          `${path} references environment variable "${varName}" in ` +
            `environments.${environmentName}.vars.${key}, but it is not set.`,
        );
      }
      return fromEnv;
    });
  }
  return resolved;
}
