import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { normalizeStep } from "./step-normalizer.js";
import { parseScript } from "./yaml-parser.js";
import { ScriptParseError } from "./selector-compiler.js";
import type { PointerAction, PointerStep } from "@atomyx/shared/script";

function pointerActions(step: ReturnType<typeof normalizeStep>): readonly PointerAction[] {
  const pointer = step as PointerStep;
  assert.equal(pointer.command, "pointer");
  assert.ok(pointer.actions);
  return pointer.actions;
}

describe("normalizeStep: pointer down/move shorthand", () => {
  it("normalizes a move shorthand carrying selector, anchor, and offset", () => {
    const step = normalizeStep(
      {
        pointer: {
          actions: [
            { down: { id: "handle" } },
            {
              move: {
                selector: { id: "target" },
                anchor: "bottomRight",
                offset: { dx: 24, dy: -12 },
              },
            },
            "up",
          ],
        },
      },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[1], {
      type: "move",
      target: {
        selector: { id: "target" },
        anchor: "bottomRight",
        offset: { dx: 24, dy: -12 },
      },
    });
  });

  it("normalizes a down shorthand carrying selector and anchor with no offset", () => {
    const step = normalizeStep(
      {
        pointer: {
          actions: [
            { down: { selector: { text: "Card" }, anchor: "topLeft" } },
            "up",
          ],
        },
      },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[0], {
      type: "down",
      target: {
        selector: { text: "Card", label: "Card" },
        anchor: "topLeft",
      },
    });
  });

  it("keeps a bare string target normalizing to a selector, unchanged", () => {
    const step = normalizeStep(
      { pointer: { actions: [{ down: { x: 0, y: 0 } }, { move: "Item" }, "up"] } },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[1], {
      type: "move",
      target: { selector: { text: "Item", label: "Item" } },
    });
  });

  it("keeps a bare selector object target normalizing without anchor/offset, unchanged", () => {
    const step = normalizeStep(
      { pointer: { actions: [{ down: { x: 0, y: 0 } }, { move: { id: "x" } }, "up"] } },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[1], {
      type: "move",
      target: { selector: { id: "x" } },
    });
  });

  it("keeps a coordinate target normalizing to a point, unchanged", () => {
    const step = normalizeStep(
      { pointer: { actions: [{ down: { x: 0, y: 0 } }, { move: { x: 10, y: 20 } }, "up"] } },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[1], { type: "move", target: { point: { x: 10, y: 20 } } });
  });

  it("rejects anchor/offset given without an explicit `selector:` key", () => {
    assert.throws(
      () =>
        normalizeStep(
          {
            pointer: {
              actions: [
                { down: { x: 0, y: 0 } },
                { move: { id: "x", anchor: "bottomRight" } },
                "up",
              ],
            },
          },
          0,
        ),
      ScriptParseError,
    );
  });

  it("rejects a non-finite offset value", () => {
    assert.throws(
      () =>
        normalizeStep(
          {
            pointer: {
              actions: [
                { down: { x: 0, y: 0 } },
                { move: { selector: { id: "x" }, offset: { dx: "far" } } },
                "up",
              ],
            },
          },
          0,
        ),
      ScriptParseError,
    );
  });

  it("rejects an offset object with an unknown key (x/y) instead of silently dropping it", () => {
    assert.throws(
      () =>
        normalizeStep(
          {
            pointer: {
              actions: [
                { down: { x: 0, y: 0 } },
                { move: { selector: { id: "x" }, offset: { x: 5, y: 10 } } },
                "up",
              ],
            },
          },
          0,
        ),
      (err: unknown) =>
        err instanceof ScriptParseError &&
        /offset\.x: unknown offset field\. Accepted fields: dx, dy\./.test(err.message),
    );
  });

  it("rejects an anchor value outside the 9 allowed anchors, naming the field", () => {
    assert.throws(
      () =>
        normalizeStep(
          {
            pointer: {
              actions: [
                { down: { x: 0, y: 0 } },
                { move: { selector: { id: "x" }, anchor: "middle" } },
                "up",
              ],
            },
          },
          0,
        ),
      (err: unknown) =>
        err instanceof ScriptParseError &&
        /actions\[1\]\.move\.anchor: unknown anchor "middle"\. Valid anchors: center, topLeft, topRight, bottomLeft, bottomRight, top, bottom, left, right\./.test(
          err.message,
        ),
    );
  });

  it("still accepts a valid anchor with offset { dx } only (dy omitted)", () => {
    const step = normalizeStep(
      {
        pointer: {
          actions: [
            { down: { x: 0, y: 0 } },
            { move: { selector: { id: "x" }, anchor: "left", offset: { dx: 5 } } },
            "up",
          ],
        },
      },
      0,
    );
    const actions = pointerActions(step);
    assert.deepEqual(actions[1], {
      type: "move",
      target: { selector: { id: "x" }, anchor: "left", offset: { dx: 5 } },
    });
  });
});

describe("parseScript: pointer move shorthand with anchor/offset", () => {
  it("parses and schema-validates a move step using the selector+anchor+offset shorthand", () => {
    const yaml = `
appId: com.example.app
---
- pointer:
    actions:
      - down: { id: "handle" }
      - move:
          selector: { id: "target" }
          anchor: bottomRight
          offset: { dx: 24, dy: -12 }
      - up
`;
    const script = parseScript(yaml);
    assert.equal(script.steps.length, 1);
    const actions = pointerActions(script.steps[0]!);
    assert.deepEqual(actions[1], {
      type: "move",
      target: {
        selector: { id: "target" },
        anchor: "bottomRight",
        offset: { dx: 24, dy: -12 },
      },
    });
  });
});
