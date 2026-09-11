/**
 * A value the expression engine can hold. A value keeps whichever of
 * these three types it started as, because the engine never guesses
 * a caller's intent by converting between them on its own.
 */
export type ExprValue = string | number | boolean;

export type BinaryOperator =
  | "or"
  | "and"
  | "=="
  | "!="
  | "<"
  | "<="
  | ">"
  | ">="
  | "+"
  | "-"
  | "*"
  | "/"
  | "%";

export type UnaryOperator = "-" | "not";

/** The closed whitelist of callable names in expression source. */
export type CastFunction = "number" | "string" | "bool";

export interface NumberLiteralNode {
  readonly type: "NumberLiteral";
  readonly value: number;
  readonly start: number;
}

export interface StringLiteralNode {
  readonly type: "StringLiteral";
  readonly value: string;
  readonly start: number;
}

export interface BooleanLiteralNode {
  readonly type: "BooleanLiteral";
  readonly value: boolean;
  readonly start: number;
}

export interface IdentifierNode {
  readonly type: "Identifier";
  readonly name: string;
  readonly start: number;
}

export interface UnaryExpressionNode {
  readonly type: "UnaryExpression";
  readonly operator: UnaryOperator;
  readonly argument: ExpressionNode;
  readonly start: number;
}

export interface BinaryExpressionNode {
  readonly type: "BinaryExpression";
  readonly operator: BinaryOperator;
  readonly left: ExpressionNode;
  readonly right: ExpressionNode;
  readonly start: number;
}

export interface CastExpressionNode {
  readonly type: "CastExpression";
  readonly func: CastFunction;
  readonly argument: ExpressionNode;
  readonly start: number;
}

export type ExpressionNode =
  | NumberLiteralNode
  | StringLiteralNode
  | BooleanLiteralNode
  | IdentifierNode
  | UnaryExpressionNode
  | BinaryExpressionNode
  | CastExpressionNode;
