import type { ExprValue } from "./expression.types.js";
import { parseExpression } from "./expression.parser.js";
import { evaluateNode } from "./expression.evaluator.js";

/**
 * Parses and evaluates expression source against a variable lookup
 * in one call. A missing variable, meaning lookup returns undefined,
 * throws ExpressionEvalError naming it. Malformed source throws
 * ExpressionParseError. See ExpressionNode and evaluateNode's own
 * comment for the strict typing rules this engine enforces.
 *
 * A caller that evaluates the same source against many lookups
 * should call parseExpression once and pass the resulting AST to
 * evaluateNode directly, so the source is tokenized and parsed only
 * once.
 */
export function evaluateExpression(
  source: string,
  lookup: (name: string) => ExprValue | undefined,
): ExprValue {
  return evaluateNode(parseExpression(source), lookup);
}

export { parseExpression } from "./expression.parser.js";
export { evaluateNode } from "./expression.evaluator.js";
export { ExpressionParseError } from "./expression.tokenizer.js";
export { ExpressionEvalError } from "./expression.evaluator.js";

export type {
  ExprValue,
  ExpressionNode,
  NumberLiteralNode,
  StringLiteralNode,
  BooleanLiteralNode,
  IdentifierNode,
  UnaryExpressionNode,
  BinaryExpressionNode,
  CastExpressionNode,
  BinaryOperator,
  UnaryOperator,
  CastFunction,
} from "./expression.types.js";
