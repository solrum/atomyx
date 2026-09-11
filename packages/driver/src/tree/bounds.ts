/**
 * Axis-aligned rectangle in logical points (not pixels).
 *
 * Stored on {@link TreeNode.attributes} as the string "l,t,r,b" under
 * the {@link AttrKeys.Bounds} key. Keeping geometry serialized as a
 * string lets the attribute bag stay flat and JSON-friendly without
 * forcing a typed field on every node.
 */
export interface Bounds {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

export function parseBounds(s: string | undefined): Bounds | null {
  if (!s) return null;
  const parts = s.split(",");
  if (parts.length !== 4) return null;
  const [l, t, r, b] = parts.map((p) => Number(p.trim()));
  if (!Number.isFinite(l) || !Number.isFinite(t)) return null;
  if (!Number.isFinite(r) || !Number.isFinite(b)) return null;
  return { left: l, top: t, right: r, bottom: b };
}

export function formatBounds(b: Bounds): string {
  return `${b.left},${b.top},${b.right},${b.bottom}`;
}

export function boundsCenter(b: Bounds): { x: number; y: number } {
  return {
    x: (b.left + b.right) / 2,
    y: (b.top + b.bottom) / 2,
  };
}

/**
 * The 9 standard rect anchors, used to target a point on an
 * element's rect other than its centre (e.g. a corner adjacent to
 * off-tree content reachable only by a relative offset).
 */
export type Anchor =
  | "center"
  | "topLeft"
  | "topRight"
  | "bottomLeft"
  | "bottomRight"
  | "top"
  | "bottom"
  | "left"
  | "right";

/**
 * Resolve one of the 9 standard anchors to a point on `bounds`.
 *
 * The default branch assigns `anchor` to `never`, so adding a
 * member to the `Anchor` union without a matching case fails the
 * build. It also throws at runtime for a caller that builds an
 * anchor value outside the type system (for example a pointer step
 * assembled programmatically and never passed through schema
 * validation), rather than returning `undefined` and letting the
 * caller fail on a property access with no indication of the cause.
 */
export function boundsAnchor(bounds: Bounds, anchor: Anchor): { x: number; y: number } {
  switch (anchor) {
    case "center":
      return boundsCenter(bounds);
    case "topLeft":
      return { x: bounds.left, y: bounds.top };
    case "topRight":
      return { x: bounds.right, y: bounds.top };
    case "bottomLeft":
      return { x: bounds.left, y: bounds.bottom };
    case "bottomRight":
      return { x: bounds.right, y: bounds.bottom };
    case "top":
      return { x: (bounds.left + bounds.right) / 2, y: bounds.top };
    case "bottom":
      return { x: (bounds.left + bounds.right) / 2, y: bounds.bottom };
    case "left":
      return { x: bounds.left, y: (bounds.top + bounds.bottom) / 2 };
    case "right":
      return { x: bounds.right, y: (bounds.top + bounds.bottom) / 2 };
    default: {
      const exhaustiveCheck: never = anchor;
      throw new Error(
        `Unknown anchor "${String(exhaustiveCheck)}". Valid anchors: ` +
          "center, topLeft, topRight, bottomLeft, bottomRight, top, bottom, left, right.",
      );
    }
  }
}

export function boundsContain(b: Bounds, x: number, y: number): boolean {
  return x >= b.left && x < b.right && y >= b.top && y < b.bottom;
}

export function boundsIntersect(a: Bounds, b: Bounds): boolean {
  return !(a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top);
}

export function boundsWidth(b: Bounds): number {
  return b.right - b.left;
}

export function boundsHeight(b: Bounds): number {
  return b.bottom - b.top;
}
