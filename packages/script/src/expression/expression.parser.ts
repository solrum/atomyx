import { tokenize, ExpressionParseError, type Token } from "./expression.tokenizer.js";
import type { BinaryOperator, CastFunction, ExpressionNode } from "./expression.types.js";

const CAST_FUNCTIONS: ReadonlySet<string> = new Set<CastFunction>(["number", "string", "bool"]);

/**
 * Parses expression source into an AST, following precedence from
 * lowest to highest: or, and, not, equality, comparison, additive,
 * multiplicative, unary, primary. Every node carries a start
 * position, the character index of its own leading token, so a
 * downstream evaluation error can name where in the source it
 * happened.
 *
 * Throws ExpressionParseError on any malformed input, including a
 * lexical error from the tokenizer, unbalanced parentheses, trailing
 * tokens after a complete expression, empty source, or a call to a
 * name outside the number, string, bool whitelist.
 */
export function parseExpression(source: string): ExpressionNode {
  const tokens = tokenize(source);
  let pos = 0;

  function current(): Token {
    return tokens[pos]!;
  }

  function advance(): Token {
    const token = tokens[pos]!;
    if (token.type !== "eof") pos++;
    return token;
  }

  function isPunct(value: string): boolean {
    const token = current();
    return token.type === "punct" && token.value === value;
  }

  function isKeyword(value: string): boolean {
    const token = current();
    return token.type === "identifier" && token.value === value;
  }

  function expectPunct(value: string): void {
    if (!isPunct(value)) {
      throw new ExpressionParseError(
        `expected "${value}" but found "${describeToken(current())}"`,
        current().position,
      );
    }
    advance();
  }

  function parseOr(): ExpressionNode {
    let left = parseAnd();
    while (isKeyword("or")) {
      advance();
      const right = parseAnd();
      left = { type: "BinaryExpression", operator: "or", left, right, start: left.start };
    }
    return left;
  }

  function parseAnd(): ExpressionNode {
    let left = parseNot();
    while (isKeyword("and")) {
      advance();
      const right = parseNot();
      left = { type: "BinaryExpression", operator: "and", left, right, start: left.start };
    }
    return left;
  }

  // "not" binds looser than equality and comparison, so "not a == b"
  // groups as "not (a == b)" and "not 1 < 2" evaluates the comparison
  // instead of erroring on a non-boolean unary operand. It binds
  // tighter than "and" and "or", so "not x and y" groups as
  // "(not x) and y". Recursing into itself, not parsePrimary, lets
  // repeated "not" keywords stack right-associatively.
  function parseNot(): ExpressionNode {
    if (isKeyword("not")) {
      const token = advance();
      return { type: "UnaryExpression", operator: "not", argument: parseNot(), start: token.position };
    }
    return parseEquality();
  }

  function parseEquality(): ExpressionNode {
    let left = parseComparison();
    while (isPunct("==") || isPunct("!=")) {
      const operator = advance().value as BinaryOperator;
      const right = parseComparison();
      left = { type: "BinaryExpression", operator, left, right, start: left.start };
    }
    return left;
  }

  function parseComparison(): ExpressionNode {
    let left = parseAdditive();
    while (isPunct("<") || isPunct("<=") || isPunct(">") || isPunct(">=")) {
      const operator = advance().value as BinaryOperator;
      const right = parseAdditive();
      left = { type: "BinaryExpression", operator, left, right, start: left.start };
    }
    return left;
  }

  function parseAdditive(): ExpressionNode {
    let left = parseMultiplicative();
    while (isPunct("+") || isPunct("-")) {
      const operator = advance().value as BinaryOperator;
      const right = parseMultiplicative();
      left = { type: "BinaryExpression", operator, left, right, start: left.start };
    }
    return left;
  }

  function parseMultiplicative(): ExpressionNode {
    let left = parseUnary();
    while (isPunct("*") || isPunct("/") || isPunct("%")) {
      const operator = advance().value as BinaryOperator;
      const right = parseUnary();
      left = { type: "BinaryExpression", operator, left, right, start: left.start };
    }
    return left;
  }

  function parseUnary(): ExpressionNode {
    if (isPunct("-")) {
      const token = advance();
      return { type: "UnaryExpression", operator: "-", argument: parseUnary(), start: token.position };
    }
    return parsePrimary();
  }

  function parsePrimary(): ExpressionNode {
    const token = current();

    if (token.type === "number") {
      advance();
      return { type: "NumberLiteral", value: Number(token.value), start: token.position };
    }

    if (token.type === "string") {
      advance();
      return { type: "StringLiteral", value: token.value, start: token.position };
    }

    if (token.type === "identifier") {
      return parseIdentifierLike(token);
    }

    if (isPunct("(")) {
      advance();
      const inner = parseOr();
      expectPunct(")");
      return inner;
    }

    throw new ExpressionParseError(
      `expected an expression but found "${describeToken(token)}"`,
      token.position,
    );
  }

  function parseIdentifierLike(token: Token): ExpressionNode {
    if (token.value === "true" || token.value === "false") {
      advance();
      return { type: "BooleanLiteral", value: token.value === "true", start: token.position };
    }

    const followedByCall = tokens[pos + 1]?.type === "punct" && tokens[pos + 1]?.value === "(";

    if (CAST_FUNCTIONS.has(token.value) && followedByCall) {
      const func = token.value as CastFunction;
      advance();
      advance();
      const argument = parseOr();
      expectPunct(")");
      return { type: "CastExpression", func, argument, start: token.position };
    }

    if (followedByCall) {
      throw new ExpressionParseError(
        `unknown function "${token.value}", only number, string, and bool are callable`,
        token.position,
      );
    }

    advance();
    return { type: "Identifier", name: token.value, start: token.position };
  }

  function describeToken(token: Token): string {
    return token.type === "eof" ? "end of input" : token.value;
  }

  if (current().type === "eof") {
    throw new ExpressionParseError("expression source is empty", 0);
  }

  const result = parseOr();

  if (current().type !== "eof") {
    throw new ExpressionParseError(
      `unexpected trailing input "${describeToken(current())}"`,
      current().position,
    );
  }

  return result;
}
