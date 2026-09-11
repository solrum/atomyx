import { defineCommand, type CommandResult } from "@atomyx/driver/script";
import { FindTimeoutError } from "@atomyx/driver/finder";
import type { ReadStep } from "@atomyx/shared/script";
import { ReadAttributeFields, ReadStateFields } from "@atomyx/shared/script";
import { compileScriptSelector } from "../parser/selector-compiler.js";

type ReadAttributeField = (typeof ReadAttributeFields)[number];
type ReadStateField = (typeof ReadStateFields)[number];

const ATTRIBUTE_FIELD_SET = new Set<string>(ReadAttributeFields);

function isAttributeField(field: string): field is ReadAttributeField {
  return ATTRIBUTE_FIELD_SET.has(field);
}

// The read command's own default wait window for locating the
// element before reading its field. Orchestra.waitFor and the
// Finder require an explicit timeout and carry no default of their
// own, so this value is not inherited from anywhere else.
const READ_TIMEOUT_MS = 5000;

export const readCommand = defineCommand<ReadStep>({
  command: "read",
  async execute(args, ctx): Promise<CommandResult> {
    const selector = compileScriptSelector(args.selector);
    const field = args.field ?? "value";

    let node;
    try {
      const matches = await ctx.orchestra.waitFor(selector, { timeoutMs: READ_TIMEOUT_MS });
      node = matches[0]!.node;
    } catch (err) {
      if (err instanceof FindTimeoutError) {
        return {
          ok: false,
          detail: `Cannot read "${field}": element not found within ${READ_TIMEOUT_MS}ms`,
        };
      }
      throw err;
    }

    if (isAttributeField(field)) {
      const value = node.attributes[field];
      if (value === undefined) {
        return {
          ok: false,
          detail: `Element has no "${field}" field`,
        };
      }
      ctx.variables.set(args.as, value);
      return { ok: true, detail: `Read ${field} into "${args.as}"` };
    }

    const value = node[field as ReadStateField];
    if (value === undefined) {
      return {
        ok: false,
        detail: `Element does not report the "${field}" field`,
      };
    }
    ctx.variables.set(args.as, value);
    return { ok: true, detail: `Read ${field} into "${args.as}"` };
  },
});
