import type {
  BinaryExpressionNode,
  CastExpressionNode,
  ExprValue,
  ExpressionNode,
  IdentifierNode,
  UnaryExpressionNode,
} from "./expression.types.js";

export class ExpressionEvalError extends Error {
  readonly position: number;

  constructor(message: string, position: number) {
    super(`${message} at position ${position}`);
    this.name = "ExpressionEvalError";
    this.position = position;
  }
}

export type VariableLookup = (name: string) => ExprValue | undefined;

/**
 * Walks a parsed expression against a variable lookup and returns
 * the resulting value.
 *
 * A value keeps the type it was authored with or the type lookup
 * returned it as. The evaluator never coerces a string that looks
 * numeric, or a number that looks boolean, on its own: guessing
 * intent is how a mistyped variable turns into a silently wrong test
 * result instead of a loud failure. The only way a value changes
 * type is one of the three cast functions the expression source
 * names explicitly, so every type change is visible at the call site
 * that wrote it.
 */
export function evaluateNode(node: ExpressionNode, lookup: VariableLookup): ExprValue {
  switch (node.type) {
    case "NumberLiteral":
      return node.value;
    case "StringLiteral":
      return node.value;
    case "BooleanLiteral":
      return node.value;
    case "Identifier":
      return resolveIdentifier(node, lookup);
    case "UnaryExpression":
      return evaluateUnary(node, lookup);
    case "BinaryExpression":
      return evaluateBinary(node, lookup);
    case "CastExpression":
      return evaluateCast(node, lookup);
  }
}

function resolveIdentifier(node: IdentifierNode, lookup: VariableLookup): ExprValue {
  const value = lookup(node.name);
  if (value === undefined) {
    throw new ExpressionEvalError(`variable "${node.name}" is not defined`, node.start);
  }
  return value;
}

function evaluateUnary(node: UnaryExpressionNode, lookup: VariableLookup): ExprValue {
  const value = evaluateNode(node.argument, lookup);

  if (node.operator === "-") {
    if (typeof value !== "number") {
      throw new ExpressionEvalError(describeArithmeticRejection(value), node.start);
    }
    return -value;
  }

  if (typeof value !== "boolean") {
    throw new ExpressionEvalError(describeLogicalRejection(value), node.start);
  }
  return !value;
}

function evaluateBinary(node: BinaryExpressionNode, lookup: VariableLookup): ExprValue {
  const { operator, left: leftNode, right: rightNode } = node;

  if (operator === "and" || operator === "or") {
    return evaluateLogical(operator, leftNode, rightNode, lookup);
  }

  const left = evaluateNode(leftNode, lookup);
  const right = evaluateNode(rightNode, lookup);

  if (operator === "==" || operator === "!=") {
    return evaluateEquality(operator, left, right);
  }

  if (operator === "<" || operator === "<=" || operator === ">" || operator === ">=") {
    return evaluateComparison(operator, left, right, node.start);
  }

  return evaluateArithmetic(operator, left, right, leftNode.start, rightNode.start);
}

// Evaluates left to right and short-circuits, so the right operand is
// only evaluated when it can still change the result. This matters
// because evaluating it can throw, for example on a missing variable.
function evaluateLogical(
  operator: "and" | "or",
  leftNode: ExpressionNode,
  rightNode: ExpressionNode,
  lookup: VariableLookup,
): boolean {
  const left = evaluateNode(leftNode, lookup);
  if (typeof left !== "boolean") {
    throw new ExpressionEvalError(describeLogicalRejection(left), leftNode.start);
  }
  if (operator === "and" && !left) return false;
  if (operator === "or" && left) return true;

  const right = evaluateNode(rightNode, lookup);
  if (typeof right !== "boolean") {
    throw new ExpressionEvalError(describeLogicalRejection(right), rightNode.start);
  }
  return right;
}

/**
 * Equality table, compared by type first and then by value:
 *
 * - Same type on both sides: compare values normally.
 * - Different types on either side: "==" is always false and "!=" is
 *   always true.
 *
 * No coercion and no error ever happens here. A number and the
 * string that looks like it are different values by design, so
 * number("5") == 5 is true but 5 == "5" is false.
 */
function evaluateEquality(operator: "==" | "!=", left: ExprValue, right: ExprValue): boolean {
  // Strict equality already returns false whenever the two operands
  // have different primitive types, so a separate typeof check would
  // only repeat what "===" already guarantees.
  const equal = left === right;
  return operator === "==" ? equal : !equal;
}

function evaluateComparison(
  operator: "<" | "<=" | ">" | ">=",
  left: ExprValue,
  right: ExprValue,
  position: number,
): boolean {
  if (typeof left !== "number" || typeof right !== "number") {
    throw new ExpressionEvalError(
      `cannot compare ${describeValue(left)} and ${describeValue(right)}, both sides must be numbers`,
      position,
    );
  }
  switch (operator) {
    case "<":
      return left < right;
    case "<=":
      return left <= right;
    case ">":
      return left > right;
    case ">=":
      return left >= right;
  }
}

function evaluateArithmetic(
  operator: "+" | "-" | "*" | "/" | "%",
  left: ExprValue,
  right: ExprValue,
  leftStart: number,
  rightStart: number,
): number {
  if (typeof left !== "number" || typeof right !== "number") {
    const leftIsOffending = typeof left !== "number";
    const offending = leftIsOffending ? left : right;
    const offendingStart = leftIsOffending ? leftStart : rightStart;
    throw new ExpressionEvalError(describeArithmeticRejection(offending), offendingStart);
  }
  switch (operator) {
    case "+":
      return left + right;
    case "-":
      return left - right;
    case "*":
      return left * right;
    case "/":
      if (right === 0) {
        throw new ExpressionEvalError("division by zero", rightStart);
      }
      return left / right;
    case "%":
      if (right === 0) {
        throw new ExpressionEvalError("modulo by zero", rightStart);
      }
      return left % right;
  }
}

function evaluateCast(node: CastExpressionNode, lookup: VariableLookup): ExprValue {
  const value = evaluateNode(node.argument, lookup);
  switch (node.func) {
    case "number":
      return castToNumber(value, node.argument.start);
    case "string":
      return castToString(value);
    case "bool":
      return castToBool(value, node.argument.start);
  }
}

const STRICT_NUMBER_PATTERN = /^[+-]?\d+(\.\d+)?$/;

function castToNumber(value: ExprValue, position: number): number {
  if (typeof value === "number") return value;
  if (typeof value === "string") {
    if (!STRICT_NUMBER_PATTERN.test(value)) {
      throw new ExpressionEvalError(`cannot convert "${value}" to a number`, position);
    }
    return Number(value);
  }
  throw new ExpressionEvalError(
    "cannot convert a boolean to a number, compare it directly instead",
    position,
  );
}

function castToString(value: ExprValue): string {
  if (typeof value === "string") return value;
  if (typeof value === "number") return String(value);
  return value ? "true" : "false";
}

function castToBool(value: ExprValue, position: number): boolean {
  if (typeof value === "boolean") return value;
  if (typeof value === "string") {
    if (value === "true") return true;
    if (value === "false") return false;
    throw new ExpressionEvalError(
      `cannot convert "${value}" to a boolean, expected "true" or "false"`,
      position,
    );
  }
  throw new ExpressionEvalError(
    "cannot convert a number to a boolean, compare it directly instead",
    position,
  );
}

// A boolean has no valid numeric conversion, so unlike a numeric
// string it must not suggest number(...): that call would itself be
// rejected by castToNumber. A plain string keeps the number(...)
// suggestion because that conversion genuinely works for a numeric
// string.
function describeArithmeticRejection(value: ExprValue): string {
  if (typeof value === "boolean") {
    return `cannot use ${describeValue(value)} in arithmetic, a boolean has no valid numeric conversion`;
  }
  return `cannot use ${describeValue(value)} in arithmetic, convert it with number(...)`;
}

// A number has no valid boolean conversion, so unlike a string it
// must not suggest bool(...): that call would itself be rejected by
// castToBool. A plain string keeps the bool(...) suggestion because
// that conversion genuinely works for the strings "true" and "false".
function describeLogicalRejection(value: ExprValue): string {
  if (typeof value === "number") {
    return `cannot use ${describeValue(value)} in a logical operation, a number cannot be used as a boolean`;
  }
  return `cannot use ${describeValue(value)} in a logical operation, convert it with bool(...)`;
}

function describeValue(value: ExprValue): string {
  if (typeof value === "string") return `string value "${value}"`;
  if (typeof value === "boolean") return `boolean value ${value ? "true" : "false"}`;
  return `number value ${value}`;
}
