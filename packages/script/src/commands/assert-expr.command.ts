import { defineCommand, type CommandResult } from "@atomyx/driver/script";
import type { AssertExprStep } from "@atomyx/shared/script";
import {
  evaluateExpression,
  ExpressionEvalError,
  ExpressionParseError,
} from "../expression/index.js";

export const assertExprCommand = defineCommand<AssertExprStep>({
  command: "assertExpr",
  async execute(args, ctx): Promise<CommandResult> {
    let result: unknown;
    try {
      result = evaluateExpression(args.expr, (name) => ctx.variables.get(name));
    } catch (err) {
      if (err instanceof ExpressionParseError || err instanceof ExpressionEvalError) {
        return {
          ok: false,
          detail: `Cannot evaluate assertion "${args.expr}": ${err.message}`,
        };
      }
      throw err;
    }

    if (typeof result !== "boolean") {
      return {
        ok: false,
        detail:
          `Assertion "${args.expr}" must evaluate to a boolean, ` +
          `got ${typeof result} (${JSON.stringify(result)})`,
      };
    }

    if (!result) {
      return {
        ok: false,
        detail: `Assertion failed: "${args.expr}" did not hold`,
      };
    }

    return { ok: true, detail: `Assertion passed: "${args.expr}"` };
  },
});
