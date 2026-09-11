import { readFile, readdir } from "node:fs/promises";
import { join, relative, resolve, sep } from "node:path";
import { parse as parseYaml } from "yaml";
import type {
  ResolvedFlow,
  SuiteDiscovery,
  SuiteDiscoveryOptions,
  SuiteSelector,
} from "./suite.contract.js";
import { matchesGlob } from "./suite.glob.js";

const YAML_EXTENSIONS = new Set([".yml", ".yaml"]);
const SKIPPED_DIR_NAMES = new Set(["node_modules"]);

/**
 * Filesystem-backed `SuiteDiscovery`. Reads only the top-level `tags`
 * field out of each candidate file to test suite membership; it never
 * validates a file's full schema, because a file that only needs a
 * membership check may still fail full validation for reasons
 * unrelated to tags, and that failure belongs to the run step, not
 * discovery.
 */
export function createFsSuiteDiscovery(): SuiteDiscovery {
  return {
    async resolve(
      selector: SuiteSelector,
      options: SuiteDiscoveryOptions,
    ): Promise<ResolvedFlow[]> {
      const tags = selector.tags ?? [];
      const globs = selector.globs ?? [];
      const testRoots = options.testRoots ?? [];

      if (tags.length === 0 && globs.length === 0) {
        throw new Error(
          "A suite selector requires at least one of tags or globs.",
        );
      }
      if (tags.length > 0 && globs.length === 0 && testRoots.length === 0) {
        throw new Error(
          "Selecting a suite by tags alone requires testRoots in the " +
            "project config, or at least one glob to narrow the search.",
        );
      }

      const searchDirs =
        testRoots.length > 0
          ? testRoots.map((root) => resolve(options.cwd, root))
          : [resolve(options.cwd)];

      const matches = new Set<string>();
      for (const dir of searchDirs) {
        for (const file of await walkYamlFiles(dir)) {
          if (globs.length > 0) {
            const relativePath = toPosixRelative(dir, file);
            if (!globs.some((glob) => matchesGlob(relativePath, glob))) {
              continue;
            }
          }
          matches.add(file);
        }
      }

      let candidates = [...matches];
      if (tags.length > 0) {
        const withMatchingTag: string[] = [];
        for (const file of candidates) {
          const fileTags = await readTopLevelTags(file);
          if (fileTags.some((tag) => tags.includes(tag))) {
            withMatchingTag.push(file);
          }
        }
        candidates = withMatchingTag;
      }

      return candidates.sort().map((path) => ({ path }));
    },
  };
}

async function walkYamlFiles(dir: string): Promise<string[]> {
  let entries;
  try {
    entries = await readdir(dir, { withFileTypes: true });
  } catch {
    // A testRoots entry that does not exist contributes no candidates.
    // The caller reports an empty overall selection rather than
    // failing the whole suite over one missing directory.
    return [];
  }

  const files: string[] = [];
  for (const entry of entries) {
    if (entry.name.startsWith(".") || SKIPPED_DIR_NAMES.has(entry.name)) {
      continue;
    }
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...(await walkYamlFiles(full)));
    } else if (entry.isFile() && hasYamlExtension(entry.name)) {
      files.push(full);
    }
  }
  return files;
}

function hasYamlExtension(name: string): boolean {
  const dotIdx = name.lastIndexOf(".");
  return dotIdx >= 0 && YAML_EXTENSIONS.has(name.slice(dotIdx));
}

function toPosixRelative(dir: string, file: string): string {
  return relative(dir, file).split(sep).join("/");
}

async function readTopLevelTags(filePath: string): Promise<readonly string[]> {
  let raw: unknown;
  try {
    raw = parseYaml(await readFile(filePath, "utf8"));
  } catch {
    return [];
  }
  if (raw === null || typeof raw !== "object" || Array.isArray(raw)) {
    return [];
  }
  const tags = (raw as { tags?: unknown }).tags;
  if (!Array.isArray(tags)) return [];
  return tags.filter((tag): tag is string => typeof tag === "string");
}
