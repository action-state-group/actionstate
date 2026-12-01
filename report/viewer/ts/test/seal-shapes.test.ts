// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The harbour seal's three moods (capsule-viewer#677): the History page draws the design's shapes, shape for shape,
// from the one list go/receipt/seal-shapes.json holds, which the receipt scripts carry too
// (js-tests/seal_shapes.test.js holds the receipt's drawing to the same design markup).
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { sealSvg, type HistoryElement } from "../src/history-view.js";
import { SEAL_SHAPES, sealShapes } from "../src/seal-shapes.js";

const root = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const design = JSON.parse(
  readFileSync(join(root, "js-tests", "seal-design-markup.json"), "utf8"),
) as Record<string, string>;
const MOODS = ["done", "waiting", "not_as_agreed"];

const shapesOf = (svg: Element): [string, Record<string, string>][] =>
  [...svg.children].map((n) => [
    n.tagName.toLowerCase(),
    Object.fromEntries([...n.attributes].map((a) => [a.name, a.value])),
  ]);
const designShapes = (mood: string): [string, Record<string, string>][] => {
  const doc = new DOMParser().parseFromString(design[mood]!, "image/svg+xml");
  return shapesOf(doc.documentElement);
};

describe("the History page's seal", () => {
  for (const mood of MOODS) {
    it(`draws the design's ${mood} shape for shape`, () => {
      const svg = sealSvg(mood);
      expect(Object.fromEntries(svg.attrs)["data-seal"]).toBe(mood);
      expect(
        svg.children.map((c) => {
          const n = c as HistoryElement;
          return [n.tag, Object.fromEntries(n.attrs)];
        }),
      ).toEqual(designShapes(mood));
    });
  }

  it("draws the bare seal, shadow, body, belly and head, for no mood", () => {
    expect(sealShapes("")).toHaveLength(4);
    expect(sealShapes("")).toEqual([...SEAL_SHAPES.back, ...SEAL_SHAPES.head]);
  });
});

describe("the one shape list", () => {
  const read = (rel: string): string => readFileSync(join(root, rel), "utf8");
  const list = JSON.parse(read("go/receipt/seal-shapes.json")) as unknown;

  it("the generated TypeScript list is go/receipt/seal-shapes.json", () => {
    expect(SEAL_SHAPES).toEqual(list);
  });

  for (const kind of [
    "unilateral",
    "seller",
    "bilateral",
    "deal",
    "provider",
  ]) {
    it(`the ${kind} receipt script carries the same list`, () => {
      const line = /^ {2}var SEAL = (.*); \/\/ @generated SEAL$/mu.exec(
        read(`go/receipt/receipt_${kind}.js`),
      );
      expect(line).not.toBeNull();
      expect(JSON.parse(line![1]!)).toEqual(list);
    });
  }
});
