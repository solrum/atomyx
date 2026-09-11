/**
 * Compiles a glob pattern into a `RegExp` matched against a
 * forward-slash relative path.
 *
 * Supported syntax:
 *   - `*` matches any run of characters within one path segment.
 *   - `**` matches any run of characters across segments, including
 *     zero segments, so `**\/*.yml` also matches a file directly
 *     under the search root.
 *   - `?` matches exactly one character within one path segment.
 *   - Any other character is matched literally.
 */
export function compileGlob(pattern: string): RegExp {
  const normalized = pattern.replace(/\\/g, "/");
  let source = "";
  let i = 0;
  while (i < normalized.length) {
    const ch = normalized[i]!;

    if (ch === "*" && normalized[i + 1] === "*") {
      const followedBySlash = normalized[i + 2] === "/";
      // A "**/" prefix may also match nothing, so "**/*.yml" reaches
      // files at the search root, not only nested ones.
      source += followedBySlash ? "(?:.*/)?" : ".*";
      i += followedBySlash ? 3 : 2;
      continue;
    }

    if (ch === "*") {
      source += "[^/]*";
      i++;
      continue;
    }

    if (ch === "?") {
      source += "[^/]";
      i++;
      continue;
    }

    source += ch.replace(/[.+^${}()|[\]\\]/g, "\\$&");
    i++;
  }
  return new RegExp(`^${source}$`);
}

/** Tests one forward-slash relative path against one glob pattern. */
export function matchesGlob(relativePath: string, pattern: string): boolean {
  return compileGlob(pattern).test(relativePath);
}
