/**
 * Atomyx dependency-cruiser config
 *
 * Enforces the cross-package boundary rules from ARCHITECTURE.md
 * §4 — packages may import each other ONLY through public entry
 * points (the package's `index.ts` re-exports). Reaching into
 * another package's internal source files is forbidden.
 *
 * Module ownership is encoded in package NAME PREFIXES:
 *
 *   core-driver-*  → "core-driver" module (Persona: Pure Developer)
 *   test-mgmt-*    → "test-mgmt" module   (Persona: QC Manager)
 *   studio-*       → "studio" module      (Persona: Power User)
 *   cloud-*        → "cloud" module       (Persona: Scale Operator)
 *
 * The cross-module rule (a stricter form of the cross-package
 * rule) says: packages from one module may only import the PUBLIC
 * MAIN package of another module — never sibling sub-packages.
 * E.g. `studio-desktop` may import `@atomyx/test-mgmt` (the main)
 * but not `@atomyx/test-mgmt-storage-file` (an internal of the
 * test-mgmt module).
 *
 * Currently runs in WARN mode for the cross-module rule, ERROR
 * mode for the cross-package deep-import rule. After a baseline
 * scan with no violations, flip the warn rules to error.
 *
 * Usage:
 *
 *   npx depcruise --config .dependency-cruiser.cjs packages/
 */
module.exports = {
  forbidden: [
    {
      name: "no-cross-package-deep-imports",
      severity: "error",
      comment:
        "Packages may only import each other's public entry points " +
        "(@atomyx/<package>) — never reach into another package's " +
        "src/ paths. Use the exported API surface.",
      from: { path: "^packages/([^/]+)/" },
      to: {
        // The negative lookahead on $1 confines this rule to
        // CROSS-package imports: same-package imports are allowed
        // to deep-link freely. Without it, an intra-package
        // import of `./foo.ts` would also trip the rule.
        path: "^packages/(?!$1)([^/]+)/src/",
        pathNot: "/index\\.ts$",
      },
    },
    {
      name: "no-relative-cross-package",
      severity: "error",
      comment:
        "Cross-package imports MUST go through @atomyx/<package> " +
        "package names, not relative paths. Relative ../ paths " +
        "across package directories bypass the boundary entirely. " +
        "The path match alone cannot distinguish a bare @atomyx/<package> " +
        "specifier from a literal relative path, because both resolve to " +
        "the same file, so this rule also constrains the dependency type. " +
        "dependency-cruiser tags every import resolved through a package " +
        "alias (tsconfig path, npm workspace, or subpath import) as " +
        "'aliased', which excludes those here. A bare package specifier " +
        "that has no tsconfig path entry resolves through plain Node " +
        "module resolution and is tagged 'undetermined' rather than " +
        "'local', so requiring 'local' excludes that case too without " +
        "excluding genuinely relative imports, which are always tagged " +
        "'local' and never 'aliased'.",
      from: { path: "^packages/([^/]+)/" },
      to: {
        path: "^packages/(?!$1)([^/]+)/",
        dependencyTypes: ["local"],
        dependencyTypesNot: ["aliased"],
      },
    },
    {
      name: "no-dead-cli-driver-tree",
      severity: "error",
      comment:
        "The CLI entry point at packages/cli/src/main.ts wires " +
        "packages/cli/src/infra/router and packages/cli/src/features/driver. " +
        "The path packages/cli/src/driver and the file " +
        "packages/cli/src/router.ts are unwired dead code that must stay " +
        "deleted, so no module may import from either location.",
      from: {},
      to: {
        path: "^packages/cli/src/(driver/|router\\.ts$)",
      },
    },
    {
      name: "feature-impl-is-private-cross-feature",
      severity: "error",
      comment:
        "Concrete feature implementations (*.zustand.ts, *.tauri.ts, " +
        "*.fs.ts, *.node.ts, *.impl.ts) are private to their own " +
        "feature folder. A file in one feature must not reach another " +
        "feature's impl file. Instead go through that feature's " +
        "index.ts and take only the contract type plus factory function.",
      from: {
        path: "^packages/([^/]+)/src/features/([^/]+)/",
        pathNot: "\\.test\\.(ts|tsx)$",
      },
      to: {
        path: "^packages/$1/src/features/[^/]+/.+\\.(zustand|tauri|fs|node|impl)\\.(ts|js)$",
        pathNot: "^packages/$1/src/features/$2/",
      },
    },
    {
      name: "feature-impl-is-private-outside-features",
      severity: "error",
      comment:
        "Only a package's composition root (main.ts) may see a " +
        "feature's impl file directly. Every other file in the " +
        "package must go through features/<name>/index.ts instead.",
      from: {
        path: "^packages/([^/]+)/src/",
        pathNot: [
          "^packages/[^/]+/src/main\\.ts$",
          "^packages/[^/]+/src/features/",
          "\\.test\\.(ts|tsx)$",
        ],
      },
      to: {
        path: "^packages/$1/src/features/[^/]+/.+\\.(zustand|tauri|fs|node|impl)\\.(ts|js)$",
      },
    },
    {
      name: "no-cross-module-internals",
      severity: "warn",
      comment:
        "Cross-module imports must use the main package only. " +
        "E.g. studio-* may import @atomyx/test-mgmt but NOT " +
        "@atomyx/test-mgmt-storage-file. Internals of one module " +
        "are not part of the public surface of that module.",
      from: { path: "^packages/(studio|cloud|test-mgmt)" },
      to: {
        // matches imports of @atomyx/<other-module>-<sub>
        path: "^packages/(core-driver|test-mgmt|studio|cloud)-",
      },
    },
    {
      name: "not-to-test-from-prod",
      severity: "warn",
      comment:
        "Production code should not import test-only utilities. " +
        "MockDriver belongs in test files only.",
      from: {
        path: "^packages/.+/src/(?!.*\\.test\\.ts$)",
        pathNot: "/testing/",
      },
      to: { path: "/testing/mock-driver" },
    },
    {
      name: "not-to-deprecated-src",
      severity: "warn",
      comment:
        "The legacy `src/` MCP server is being phased out. New " +
        "code in packages/* should not import from it.",
      from: { path: "^packages/" },
      to: { path: "^src/" },
    },
  ],

  options: {
    doNotFollow: {
      path: "node_modules",
    },
    tsPreCompilationDeps: true,
    tsConfig: {
      fileName: "tsconfig.json",
    },
    enhancedResolveOptions: {
      exportsFields: ["exports"],
      conditionNames: ["import", "require", "node", "default"],
    },
    reporterOptions: {
      text: { highlightFocused: true },
    },
  },
};
