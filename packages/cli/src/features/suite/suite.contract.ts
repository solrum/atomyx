/**
 * Selects a subset of the test corpus. `tags` and `globs` combine
 * with AND when both are given: a candidate must match at least one
 * glob (when globs are given) and carry at least one matching tag
 * (when tags are given). Giving only one of the two selects purely
 * by that dimension.
 */
export interface SuiteSelector {
  readonly tags?: readonly string[];
  readonly globs?: readonly string[];
}

/** One flow file resolved by discovery, ready to be loaded and run. */
export interface ResolvedFlow {
  /** Absolute filesystem path to the script or scenario file. */
  readonly path: string;
}

export interface SuiteDiscoveryOptions {
  /** Base directory glob patterns resolve against when `testRoots` is empty. */
  readonly cwd: string;
  /**
   * Directories to search for candidate files. Takes precedence over
   * `cwd` whenever it is non-empty.
   */
  readonly testRoots?: readonly string[];
}

/**
 * Port for resolving a `SuiteSelector` against the on-disk test
 * corpus. Implementations decide how candidates are enumerated
 * (filesystem walk, an index, a remote catalog); callers only see the
 * resolved, deduplicated, path-sorted list.
 *
 * `resolve` rejects when the selector cannot be honored: an empty
 * selector, or a tags-only selector with no `testRoots` and no glob
 * to narrow the search.
 */
export interface SuiteDiscovery {
  resolve(
    selector: SuiteSelector,
    options: SuiteDiscoveryOptions,
  ): Promise<ResolvedFlow[]>;
}
