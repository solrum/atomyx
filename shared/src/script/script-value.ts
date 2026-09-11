/**
 * A runtime variable value carried through script execution: an
 * `env` entry, a value the `extract` command stores, or a value
 * substituted into `${name}` interpolation. A value keeps whichever
 * of these three types it started as until it crosses the `${...}`
 * interpolation boundary, where it renders to its string form.
 */
export type ScriptValue = string | number | boolean;
