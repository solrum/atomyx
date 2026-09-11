import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { parseExpression } from "./expression.parser.js";
import { evaluateNode, ExpressionEvalError } from "./expression.evaluator.js";
import type { ExprValue } from "./expression.types.js";

function evaluate(source: string, vars: Record<string, ExprValue> = {}): ExprValue {
  return evaluateNode(parseExpression(source), (name) => vars[name]);
}

describe("evaluateNode arithmetic", () => {
  it("adds two numbers", () => {
    assert.equal(evaluate("1 + 2"), 3);
  });

  it("subtracts two numbers", () => {
    assert.equal(evaluate("5 - 2"), 3);
  });

  it("multiplies two numbers", () => {
    assert.equal(evaluate("4 * 3"), 12);
  });

  it("divides two numbers", () => {
    assert.equal(evaluate("9 / 2"), 4.5);
  });

  it("computes modulo", () => {
    assert.equal(evaluate("9 % 4"), 1);
  });

  it("negates a number with unary minus", () => {
    assert.equal(evaluate("-(3 + 2)"), -5);
  });

  it("throws on division by zero", () => {
    assert.throws(() => evaluate("1 / 0"), ExpressionEvalError);
  });

  it("throws on modulo by zero", () => {
    assert.throws(() => evaluate("1 % 0"), ExpressionEvalError);
  });

  it("rejects a string operand instead of concatenating", () => {
    assert.throws(
      () => evaluate('"5" + 1'),
      (err: unknown) => err instanceof ExpressionEvalError && /string value "5"/.test(err.message),
    );
  });

  it("rejects a boolean operand in arithmetic", () => {
    assert.throws(() => evaluate("true + 1"), ExpressionEvalError);
  });

  it("rejects a string operand in unary minus", () => {
    assert.throws(() => evaluate('-"5"'), ExpressionEvalError);
  });
});

describe("evaluateNode comparison", () => {
  it("compares two numbers with every operator", () => {
    assert.equal(evaluate("1 < 2"), true);
    assert.equal(evaluate("2 <= 2"), true);
    assert.equal(evaluate("3 > 2"), true);
    assert.equal(evaluate("2 >= 2"), true);
  });

  it("rejects a string operand on either side", () => {
    assert.throws(() => evaluate("count < 3", { count: "1" }), ExpressionEvalError);
  });

  it("uses a number-typed variable directly with no coercion", () => {
    assert.equal(evaluate("count < 3", { count: 1 }), true);
  });
});

describe("evaluateNode equality", () => {
  it("compares equal values of the same type", () => {
    assert.equal(evaluate("5 == 5"), true);
    assert.equal(evaluate('"a" == "a"'), true);
    assert.equal(evaluate("true == true"), true);
  });

  it("compares unequal values of the same type", () => {
    assert.equal(evaluate("5 != 6"), true);
  });

  it("treats a number and the string that looks like it as unequal, never erroring", () => {
    assert.equal(evaluate('5 == "5"'), false);
    assert.equal(evaluate('5 != "5"'), true);
  });

  it("treats a boolean and a matching string as unequal", () => {
    assert.equal(evaluate('true == "true"'), false);
  });

  it("treats a cast number and a plain number as equal once both are numbers", () => {
    assert.equal(evaluate('number("5") == 5'), true);
  });

  it("uses a boolean-typed variable directly with no coercion", () => {
    assert.equal(evaluate("ready == true", { ready: true }), true);
  });
});

describe("evaluateNode logical operators", () => {
  it("evaluates and, or, not on booleans", () => {
    assert.equal(evaluate("true and false"), false);
    assert.equal(evaluate("true or false"), true);
    assert.equal(evaluate("not false"), true);
  });

  it("evaluates not 1 < 2 to false instead of throwing", () => {
    assert.equal(evaluate("not 1 < 2"), false);
  });

  it("short-circuits and without evaluating the right operand", () => {
    assert.equal(evaluate("false and undefinedVar == undefinedVar"), false);
  });

  it("short-circuits or without evaluating the right operand", () => {
    assert.equal(evaluate("true or undefinedVar == undefinedVar"), true);
  });

  it("rejects a string operand instead of treating it as truthy", () => {
    assert.throws(() => evaluate('"true" and true'), ExpressionEvalError);
  });

  it("rejects a number operand in a logical expression", () => {
    assert.throws(() => evaluate("1 and true"), ExpressionEvalError);
  });
});

describe("evaluateNode casts", () => {
  it("parses a numeric string with number()", () => {
    assert.equal(evaluate('number("5") + 1'), 6);
  });

  it("passes a number through number() unchanged", () => {
    assert.equal(evaluate("number(5)"), 5);
  });

  it("throws when number() gets a non-numeric string", () => {
    assert.throws(
      () => evaluate('number("5 shares")'),
      (err: unknown) => err instanceof ExpressionEvalError && /"5 shares"/.test(err.message),
    );
  });

  it("throws when number() gets a boolean", () => {
    assert.throws(() => evaluate("number(true)"), ExpressionEvalError);
  });

  it("converts a number to its decimal text with string()", () => {
    assert.equal(evaluate("string(5)"), "5");
  });

  it("converts a boolean to its canonical text with string()", () => {
    assert.equal(evaluate("string(true)"), "true");
  });

  it("passes a string through string() unchanged", () => {
    assert.equal(evaluate('string("hi")'), "hi");
  });

  it("parses the exact strings true and false with bool()", () => {
    assert.equal(evaluate('bool("true")'), true);
    assert.equal(evaluate('bool("false")'), false);
  });

  it("passes a boolean through bool() unchanged", () => {
    assert.equal(evaluate("bool(true)"), true);
  });

  it("throws when bool() gets a number", () => {
    assert.throws(() => evaluate("bool(1)"), ExpressionEvalError);
  });

  it("throws when bool() gets a non true or false string", () => {
    assert.throws(() => evaluate('bool("yes")'), ExpressionEvalError);
  });
});

describe("evaluateNode variable lookup", () => {
  it("throws and names the missing variable", () => {
    assert.throws(
      () => evaluate("missing + 1"),
      (err: unknown) => err instanceof ExpressionEvalError && /"missing"/.test(err.message),
    );
  });

  it("returns a looked up value unchanged", () => {
    assert.equal(evaluate("count", { count: 7 }), 7);
  });

  it("names the position of a missing variable in its message", () => {
    assert.throws(
      () => evaluate("x + missing", { x: 1 }),
      (err: unknown) => err instanceof ExpressionEvalError && /at position 4/.test(err.message),
    );
  });
});
