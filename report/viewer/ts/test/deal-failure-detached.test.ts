// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * actionstate#3926: the phone rule of a failed deal copy is adopted, so a page
 * drawn into a detached element must not throw for want of a style root.
 */
import { readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";

const FAILURES = join(
  resolve(process.cwd(), ".."),
  "tests",
  "testdata",
  "deal-v1",
  "failures",
);

describe("a failed deal copy drawn into a detached host", () => {
  it("draws, and adopts the rule on the document", async () => {
    const adopted: unknown[] = [];
    Object.defineProperty(document, "adoptedStyleSheets", {
      configurable: true,
      get: () => adopted,
      set: (sheets: unknown[]) => {
        adopted.splice(0, adopted.length, ...sheets);
      },
    });
    Object.defineProperty(window.navigator, "userAgent", {
      configurable: true,
      get: () => "Mozilla/5.0 Chrome",
    });
    window.CSSStyleSheet.prototype.replaceSync = () => {};
    const root = document.createElement("div");
    const bundle = JSON.parse(
      readFileSync(join(FAILURES, "tampered.bundle.json"), "utf8"),
    ) as unknown;
    await renderEvidenceGraph(bundle, root, undefined, { depth: "L0" });
    expect(root.querySelector("[data-deal-failure]")).not.toBeNull();
    expect(adopted.length).toBeGreaterThan(0);
  });
});
