import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  evaluateExpression,
  evaluateNode,
  parseExpression,
  ExpressionEvalError,
  ExpressionParseError,
} from "./index.js";
import type { ExprValue } from "./index.js";

function lookupFrom(vars: Record<string, ExprValue>): (name: string) => ExprValue | undefined {
  return (name) => vars[name];
}

describe("evaluateExpression end to end", () => {
  it("parses once and evaluates against a lookup", () => {
    assert.equal(evaluateExpression("count + 1", lookupFrom({ count: 4 })), 5);
  });

  it("combines every precedence tier in one expression", () => {
    const result = evaluateExpression(
      '1 + 2 * 3 > 5 and not false or bool("false")',
      lookupFrom({}),
    );
    assert.equal(result, true);
  });

  it("resolves a variable through a nested cast", () => {
    const result = evaluateExpression('number(qty) * 2 == 10', lookupFrom({ qty: "5" }));
    assert.equal(result, true);
  });

  it("rejects string plus number instead of concatenating", () => {
    assert.throws(() => evaluateExpression('"5" + 1', lookupFrom({})), ExpressionEvalError);
  });

  it("treats 5 and the string 5 as unequal", () => {
    assert.equal(evaluateExpression('5 == "5"', lookupFrom({})), false);
  });

  it("rejects a truthy-looking string in a logical position", () => {
    assert.throws(() => evaluateExpression('"true" and true', lookupFrom({})), ExpressionEvalError);
  });

  it("rejects comparing a string-typed variable against a number", () => {
    assert.throws(
      () => evaluateExpression("count < 3", lookupFrom({ count: "1" })),
      ExpressionEvalError,
    );
  });

  it("names the missing variable when lookup returns undefined", () => {
    assert.throws(
      () => evaluateExpression("missing", lookupFrom({})),
      (err: unknown) => err instanceof ExpressionEvalError && /"missing"/.test(err.message),
    );
  });

  it("throws a parse error for an unknown function name", () => {
    assert.throws(() => evaluateExpression("upper(count)", lookupFrom({})), ExpressionParseError);
  });

  it("exposes parseExpression separately from evaluation", () => {
    const ast = parseExpression("1 + 1");
    assert.equal(ast.type, "BinaryExpression");
  });

  it("evaluates a parsed AST twice against two independent lookups", () => {
    const ast = parseExpression("count + 1");
    assert.equal(evaluateNode(ast, lookupFrom({ count: 4 })), 5);
    assert.equal(evaluateNode(ast, lookupFrom({ count: 10 })), 11);
  });
});
