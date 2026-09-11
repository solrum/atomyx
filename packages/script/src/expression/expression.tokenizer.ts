export type TokenType = "number" | "string" | "identifier" | "punct" | "eof";

export interface Token {
  readonly type: TokenType;
  readonly value: string;
  readonly position: number;
}

export class ExpressionParseError extends Error {
  readonly position: number;

  constructor(message: string, position: number) {
    super(`${message} at position ${position}`);
    this.name = "ExpressionParseError";
    this.position = position;
  }
}

const TWO_CHAR_PUNCT = new Set(["==", "!=", "<=", ">="]);
const ONE_CHAR_PUNCT = new Set(["(", ")", "+", "-", "*", "/", "%", "<", ">"]);

/**
 * Splits expression source into tokens for the parser.
 *
 * A number token is unsigned digits with an optional single decimal
 * point, because a leading sign is grammar for unary minus, not part
 * of the literal. String tokens resolve backslash escapes inline so
 * the parser sees the final string value directly.
 */
export function tokenize(source: string): Token[] {
  const tokens: Token[] = [];
  const length = source.length;
  let i = 0;

  while (i < length) {
    const ch = source[i]!;

    if (ch === " " || ch === "\t" || ch === "\n" || ch === "\r") {
      i++;
      continue;
    }

    if (isDigit(ch)) {
      const start = i;
      i = consumeDigits(source, i);
      if (source[i] === "." && isDigit(source[i + 1] ?? "")) {
        i = consumeDigits(source, i + 1);
      }
      tokens.push({ type: "number", value: source.slice(start, i), position: start });
      continue;
    }

    if (ch === '"' || ch === "'") {
      const start = i;
      const [value, endIndex] = readStringLiteral(source, i);
      tokens.push({ type: "string", value, position: start });
      i = endIndex;
      continue;
    }

    if (isIdentifierStart(ch)) {
      const start = i;
      i++;
      while (i < length && isIdentifierPart(source[i]!)) i++;
      tokens.push({ type: "identifier", value: source.slice(start, i), position: start });
      continue;
    }

    const two = source.slice(i, i + 2);
    if (TWO_CHAR_PUNCT.has(two)) {
      tokens.push({ type: "punct", value: two, position: i });
      i += 2;
      continue;
    }

    if (ONE_CHAR_PUNCT.has(ch)) {
      tokens.push({ type: "punct", value: ch, position: i });
      i++;
      continue;
    }

    throw new ExpressionParseError(`unexpected character "${ch}" in expression`, i);
  }

  tokens.push({ type: "eof", value: "", position: length });
  return tokens;
}

function isDigit(ch: string): boolean {
  return ch >= "0" && ch <= "9";
}

function isIdentifierStart(ch: string): boolean {
  return (ch >= "a" && ch <= "z") || (ch >= "A" && ch <= "Z") || ch === "_";
}

function isIdentifierPart(ch: string): boolean {
  return isIdentifierStart(ch) || isDigit(ch);
}

function consumeDigits(source: string, start: number): number {
  let i = start;
  while (i < source.length && isDigit(source[i]!)) i++;
  return i;
}

function readStringLiteral(source: string, start: number): [value: string, endIndex: number] {
  const quote = source[start]!;
  let i = start + 1;
  let value = "";

  while (i < source.length) {
    const ch = source[i]!;
    if (ch === quote) {
      return [value, i + 1];
    }
    if (ch === "\\") {
      const escaped = source[i + 1];
      if (escaped === undefined) break;
      value += unescape(escaped, i);
      i += 2;
      continue;
    }
    value += ch;
    i++;
  }

  throw new ExpressionParseError("unterminated string literal", start);
}

function unescape(escaped: string, backslashPosition: number): string {
  switch (escaped) {
    case "\\":
      return "\\";
    case '"':
      return '"';
    case "'":
      return "'";
    case "n":
      return "\n";
    case "t":
      return "\t";
    default:
      throw new ExpressionParseError(
        `unknown escape sequence "\\${escaped}" in string literal`,
        backslashPosition,
      );
  }
}
