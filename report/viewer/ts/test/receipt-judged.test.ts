// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import { drawJudged } from "../src/evidence-graph-view.js";

const RECEIPT = {
  dealV1: true,
  ownPage: true,
  shared: false,
  reading: { verdict: "VALID" },
} as never;
const JUDGED = {
  model: "claude-cli:m",
  rows: [
    {
      label: "One",
      verdict: "met",
      answered_by: "model",
      rationale: "<b>why</b>",
    },
    {
      label: "Two",
      verdict: "not_met",
      answered_by: "code_check",
      rationale: "",
    },
    { label: "Three", verdict: "not_evaluable", answered_by: "not_judged" },
    { label: "Four", verdict: "maybe", answered_by: "model" },
  ],
};

function page(topLine = "ok"): HTMLElement {
  const root = document.createElement("div");
  const headline = document.createElement("h1");
  headline.dataset["headline"] = "";
  headline.dataset["topLine"] = topLine;
  root.append(headline);
  return root;
}

describe("the judged rows of a receipt page (#2876)", () => {
  it("puts each row under who answered it, as text", () => {
    const root = page();
    drawJudged(root, RECEIPT, JUDGED);
    const text = root.querySelector("[data-judged]")?.textContent ?? "";
    expect(root.querySelector("[data-judged] h2")?.textContent).toBe(
      "How a model judged this deal",
    );
    expect(text).toContain(
      "Judged by claude-cli:m after the deal, because you asked.",
    );
    expect(text).toContain("Answered by code checksTwo: Not met.");
    expect(text).toContain("Not judgedThree.");
    expect(text).not.toContain("Could not tell");
    expect(text).not.toContain("Four");
    expect(root.querySelector("b")).toBeNull();
  });

  it("draws nothing without rows, on a failed first screen or off an x-deal-v1 receipt", () => {
    for (const [root, receipt, judged] of [
      [page(), RECEIPT, undefined],
      [page(), RECEIPT, { model: "m", rows: [] }],
      [page("failed"), RECEIPT, JUDGED],
      [page(), undefined, JUDGED],
      [
        page(),
        { dealV1: true, ownPage: false, shared: false } as never,
        JUDGED,
      ],
      [page(), { dealV1: true, ownPage: true, shared: true } as never, JUDGED],
    ] as const) {
      drawJudged(root, receipt, judged);
      expect(root.querySelector("[data-judged]")).toBeNull();
    }
  });

  it("says beside the box what was checked, and the same book only where it holds (#3799)", () => {
    const said = (judged: object) => {
      const root = page();
      drawJudged(root, RECEIPT, judged);
      expect(
        root.querySelector("[data-judged] [data-judged-scope]"),
      ).toBeNull();
      return [...root.querySelectorAll("[data-judged-scope]")].map(
        (p) => p.textContent,
      );
    };
    const checked =
      "The records on this page were checked: valid. That check covers this copy only. The model's answers are not part of it: its result does not say which file the model read.";
    expect(said({ ...JUDGED, records: "valid", same_book: false })).toEqual([
      checked,
    ]);
    expect(said({ ...JUDGED, records: "valid", same_book: true })).toEqual([
      checked,
      "The model's result names the same deal book as this copy.",
    ]);
    expect(said({ ...JUDGED, records: "invalid", same_book: true })).toEqual(
      [],
    );
    expect(said(JUDGED)).toEqual([]);
    // Page data that says valid where the bound reading did not pass says nothing.
    for (const reading of [null, { verdict: "INCOMPLETE" }]) {
      const root = page();
      drawJudged(
        root,
        { dealV1: true, ownPage: true, shared: false, reading } as never,
        { ...JUDGED, records: "valid", same_book: true },
      );
      expect(root.querySelector("[data-judged-scope]")).toBeNull();
    }
  });
});
