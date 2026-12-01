// The receipt's harbour seal draws the design's three moods shape for shape (capsule-viewer#677; inks from the Evidence Layer Library seal(), #713 step 7): the shapes are
// go/receipt/seal-shapes.json, the one list the History page draws too (ts/test/seal-shapes.test.ts).
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { JSDOM } from "jsdom";
import { loadScript, ROOT } from "./receiptScripts.js";

const DESIGN = JSON.parse(readFileSync(join(ROOT, "js-tests", "seal-design-markup.json"), "utf8"));
const shapesOf = (svg) => [...svg.children].map((n) => [n.tagName.toLowerCase(), Object.fromEntries([...n.attributes].map((a) => [a.name, a.value]))]);
const designShapes = (mood) => shapesOf(new JSDOM(DESIGN[mood], { contentType: "image/svg+xml" }).window.document.documentElement);

describe("the receipt's seal", () => {
  for (const kind of ["deal", "seller", "bilateral", "unilateral", "provider"]) {
    for (const mood of ["done", "waiting", "not_as_agreed"]) {
      it(`${kind} script: ${mood} equals the design's shapes, shape for shape`, () => {
        const lib = loadScript(kind);
        const svg = lib.api.drawSeal(lib.document, mood);
        expect(svg.getAttribute("data-seal")).toBe(mood);
        expect(shapesOf(svg)).toEqual(designShapes(mood));
      });
    }
  }

  it("a mood the list does not hold draws the bare seal (shadow, body, belly and head)", () => {
    const lib = loadScript("deal");
    expect(shapesOf(lib.api.drawSeal(lib.document, ""))).toHaveLength(4);
  });
});
