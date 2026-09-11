import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { parseExpression } from "./expression.parser.js";
import { ExpressionParseError } from "./expression.tokenizer.js";
import type { BinaryExpressionNode, CastExpressionNode, UnaryExpressionNode } from "./expression.types.js";

describe("parseExpression precedence", () => {
  it("binds multiplicative tighter than additive", () => {
    const ast = parseExpression("1 + 2 * 3") as BinaryExpressionNode;
    assert.equal(ast.operator, "+");
    assert.equal(ast.right.type, "BinaryExpression");
    assert.equal((ast.right as BinaryExpressionNode).operator, "*");
  });

  it("binds additive tighter than comparison", () => {
    const ast = parseExpression("1 + 2 < 5") as BinaryExpressionNode;
    assert.equal(ast.operator, "<");
    assert.equal(ast.left.type, "BinaryExpression");
  });

  it("binds comparison tighter than equality", () => {
    const ast = parseExpression("1 < 2 == true") as BinaryExpressionNode;
    assert.equal(ast.operator, "==");
    assert.equal(ast.left.type, "BinaryExpression");
    assert.equal((ast.left as BinaryExpressionNode).operator, "<");
  });

  it("binds equality tighter than and", () => {
    const ast = parseExpression("1 == 1 and true") as BinaryExpressionNode;
    assert.equal(ast.operator, "and");
    assert.equal(ast.left.type, "BinaryExpression");
    assert.equal((ast.left as BinaryExpressionNode).operator, "==");
  });

  it("binds and tighter than or", () => {
    const ast = parseExpression("true or false and false") as BinaryExpressionNode;
    assert.equal(ast.operator, "or");
    assert.equal(ast.right.type, "BinaryExpression");
    assert.equal((ast.right as BinaryExpressionNode).operator, "and");
  });

  it("binds unary tighter than multiplicative", () => {
    const ast = parseExpression("-2 * 3") as BinaryExpressionNode;
    assert.equal(ast.operator, "*");
    assert.equal(ast.left.type, "UnaryExpression");
  });

  it("lets parentheses override precedence", () => {
    const ast = parseExpression("(1 + 2) * 3") as BinaryExpressionNode;
    assert.equal(ast.operator, "*");
    assert.equal(ast.left.type, "BinaryExpression");
    assert.equal((ast.left as BinaryExpressionNode).operator, "+");
  });

  it("parses \"not a == b\" as not applied to the full equality expression", () => {
    const ast = parseExpression("not a == b") as UnaryExpressionNode;
    assert.equal(ast.type, "UnaryExpression");
    assert.equal(ast.operator, "not");
    assert.equal(ast.argument.type, "BinaryExpression");
    assert.equal((ast.argument as BinaryExpressionNode).operator, "==");
  });

  it("parses \"not x and y\" with not binding tighter than and", () => {
    const ast = parseExpression("not x and y") as BinaryExpressionNode;
    assert.equal(ast.type, "BinaryExpression");
    assert.equal(ast.operator, "and");
    assert.equal(ast.left.type, "UnaryExpression");
    assert.equal((ast.left as UnaryExpressionNode).operator, "not");
  });
});

describe("parseExpression primaries", () => {
  it("parses a number literal", () => {
    assert.deepEqual(parseExpression("42"), { type: "NumberLiteral", value: 42, start: 0 });
  });

  it("parses a string literal", () => {
    assert.deepEqual(parseExpression('"hello"'), { type: "StringLiteral", value: "hello", start: 0 });
  });

  it("parses boolean literals", () => {
    assert.deepEqual(parseExpression("true"), { type: "BooleanLiteral", value: true, start: 0 });
    assert.deepEqual(parseExpression("false"), { type: "BooleanLiteral", value: false, start: 0 });
  });

  it("parses an identifier", () => {
    assert.deepEqual(parseExpression("count"), { type: "Identifier", name: "count", start: 0 });
  });

  it("parses a not expression", () => {
    const ast = parseExpression("not true") as UnaryExpressionNode;
    assert.equal(ast.type, "UnaryExpression");
    assert.equal(ast.operator, "not");
  });

  it("parses each cast function", () => {
    for (const func of ["number", "string", "bool"] as const) {
      const ast = parseExpression(`${func}(count)`) as CastExpressionNode;
      assert.equal(ast.type, "CastExpression");
      assert.equal(ast.func, func);
      assert.deepEqual(ast.argument, { type: "Identifier", name: "count", start: func.length + 1 });
    }
  });

  it("parses a cast function around a full sub expression", () => {
    const ast = parseExpression("number(a + b)") as CastExpressionNode;
    assert.equal(ast.argument.type, "BinaryExpression");
  });
});

describe("parseExpression malformed input", () => {
  it("throws on empty source", () => {
    assert.throws(() => parseExpression(""), ExpressionParseError);
  });

  it("throws on whitespace-only source", () => {
    assert.throws(() => parseExpression("   "), ExpressionParseError);
  });

  it("throws on an unbalanced open parenthesis", () => {
    assert.throws(() => parseExpression("(1 + 2"), ExpressionParseError);
  });

  it("throws on an unbalanced close parenthesis", () => {
    assert.throws(() => parseExpression("1 + 2)"), ExpressionParseError);
  });

  it("throws on trailing tokens after a complete expression", () => {
    assert.throws(() => parseExpression("1 + 2 3"), ExpressionParseError);
  });

  it("throws on an invalid character", () => {
    assert.throws(() => parseExpression("1 & 2"), ExpressionParseError);
  });

  it("throws on an unterminated string", () => {
    assert.throws(() => parseExpression('"unterminated'), ExpressionParseError);
  });

  it("throws on a call to an unknown function", () => {
    assert.throws(
      () => parseExpression("upper(count)"),
      (err: unknown) => err instanceof ExpressionParseError && /unknown function "upper"/.test(err.message),
    );
  });

  it("throws when a cast call is missing its closing parenthesis", () => {
    assert.throws(() => parseExpression("number(1"), ExpressionParseError);
  });
});
