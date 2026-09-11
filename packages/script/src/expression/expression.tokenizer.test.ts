import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { tokenize, ExpressionParseError } from "./expression.tokenizer.js";

describe("tokenize", () => {
  it("tokenizes a number literal", () => {
    const tokens = tokenize("42");
    assert.equal(tokens[0]!.type, "number");
    assert.equal(tokens[0]!.value, "42");
    assert.equal(tokens[1]!.type, "eof");
  });

  it("tokenizes a decimal number literal", () => {
    const tokens = tokenize("3.14");
    assert.equal(tokens[0]!.type, "number");
    assert.equal(tokens[0]!.value, "3.14");
  });

  it("tokenizes a double quoted string with escapes", () => {
    const tokens = tokenize('"line1\\nline2 say \\"hi\\""');
    assert.equal(tokens[0]!.type, "string");
    assert.equal(tokens[0]!.value, 'line1\nline2 say "hi"');
  });

  it("tokenizes a single quoted string with an escaped apostrophe", () => {
    const tokens = tokenize("'it\\'s ok'");
    assert.equal(tokens[0]!.type, "string");
    assert.equal(tokens[0]!.value, "it's ok");
  });

  it("tokenizes identifiers and keywords the same way", () => {
    const tokens = tokenize("count and ready");
    assert.equal(tokens[0]!.type, "identifier");
    assert.equal(tokens[0]!.value, "count");
    assert.equal(tokens[1]!.type, "identifier");
    assert.equal(tokens[1]!.value, "and");
    assert.equal(tokens[2]!.type, "identifier");
    assert.equal(tokens[2]!.value, "ready");
  });

  it("tokenizes two-character operators before one-character prefixes", () => {
    const tokens = tokenize("a <= b");
    assert.equal(tokens[1]!.type, "punct");
    assert.equal(tokens[1]!.value, "<=");
  });

  it("tokenizes every punctuation form", () => {
    const tokens = tokenize("( ) + - * / % < <= > >= == !=");
    const values = tokens.filter((t) => t.type === "punct").map((t) => t.value);
    assert.deepEqual(values, ["(", ")", "+", "-", "*", "/", "%", "<", "<=", ">", ">=", "==", "!="]);
  });

  it("records token position", () => {
    const tokens = tokenize("  count");
    assert.equal(tokens[0]!.position, 2);
  });

  it("throws on an unterminated string", () => {
    assert.throws(() => tokenize('"unterminated'), ExpressionParseError);
  });

  it("throws on an unknown escape sequence", () => {
    assert.throws(() => tokenize('"bad \\q escape"'), ExpressionParseError);
  });

  it("throws on an invalid character", () => {
    assert.throws(() => tokenize("count @ 1"), ExpressionParseError);
  });

  it("throws on a lone equals sign", () => {
    assert.throws(() => tokenize("a = b"), ExpressionParseError);
  });
});
