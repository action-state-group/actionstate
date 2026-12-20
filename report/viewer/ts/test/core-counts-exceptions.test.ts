// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// A case-set page's Not met links read as an exceptions table (#2416 D): the
// rules most missed first, each with its missed count and its share of the
// conversations, the judge named once in the head. A page with no conversation
// total, or a pack without the head words, keeps the plain links.

import { describe, expect, it } from "vitest";
import {
  backfillSome,
  fillCoreCounts,
  renderCoreCounts,
} from "../src/core-strip.js";
import type { FailedRowLink } from "../src/core-strip.js";
import type { Words } from "../src/contract-report-wording.js";

const PACK: Record<string, string> = {
  "front.counts.label": "Report checks:",
  "front.counts.passed": "passed",
  "front.counts.failed": "failed",
  "front.counts.not_checked": "not checked here",
  "front.counts.sep": " · ",
  "front.agg.bucket.not_met": "Not met",
  "front.chip.mock": "Mock judge",
  "front.chip.standin": "Stand-in judge",
  "front.chip.mock.part": "{n} by a mock judge",
  "front.chip.standin.part": "{n} by a stand-in judge",
  "lines.col.rule": "Rule",
  "lines.line.missed": "Missed",
  "lines.tile.of.other": "of {n} conversations",
};

function words(pack: Record<string, string>): Words {
  const t = (key: string, vars: Record<string, string | number> = {}) => {
    const text = pack[key];
    if (text === undefined) throw new Error(`no word ${key}`);
    return text.replace(/\{(\w+)\}/gu, (_, name: string) => String(vars[name]));
  };
  return {
    t,
    p: (key: string, _n: number, vars = {}) => t(key, vars),
  } as Words;
}

const row = (text: string, count: number, mock = count): FailedRowLink => ({
  text,
  id: `row-${text}`,
  count,
  mock,
  standIn: 0,
  open: () => undefined,
});

const draw = (
  pack: Record<string, string>,
  rows: readonly FailedRowLink[],
  conversations?: number,
): HTMLElement => {
  const node = renderCoreCounts(words(pack));
  document.body.replaceChildren(node);
  fillCoreCounts(
    node,
    { passed: 10, failed: 0, notChecked: 2 },
    rows,
    conversations,
  );
  return node;
};

describe("the exceptions table", () => {
  it("sorts by missed count, gives each share, and names the judge once", () => {
    const node = draw(PACK, [row("B", 11), row("A", 18), row("C", 15)], 50);
    expect(node.hasAttribute("data-exceptions")).toBe(true);
    const items = [...node.querySelectorAll(".counts-failed li")];
    expect(items[0]!.className).toBe("ex-head");
    expect(items[0]!.textContent).toBe(
      "RuleMissedMock judgeof 50 conversations",
    );
    expect(
      items.slice(1).map((li) => li.querySelector("a")!.textContent),
    ).toEqual(["A", "C", "B"]);
    expect(
      items.slice(1).map((li) => li.querySelector(".ex-n")!.textContent),
    ).toEqual(["18", "15", "11"]);
    expect(
      items.slice(1).map((li) => li.querySelector(".ex-share")!.textContent),
    ).toEqual(["36%", "30%", "22%"]);
    // The judge is in the head once, not on any row.
    expect(node.querySelectorAll(".ex-head small")).toHaveLength(1);
    expect(node.querySelectorAll(".ex-n small")).toHaveLength(0);
    expect(node.querySelector(".counts-notmet")).toBeNull();
  });

  it("keeps the link's target and a row's own judge when the judges differ", () => {
    const node = draw(PACK, [row("A", 4, 4), row("B", 3, 0)], 10);
    expect(node.querySelector(".ex-head small")).toBeNull();
    expect(node.querySelectorAll(".ex-n small")).toHaveLength(1);
    expect(node.querySelector("a")!.getAttribute("href")).toBe("#row-A");
  });

  it("caps a share at 100%", () => {
    const node = draw(PACK, [row("A", 9)], 5);
    expect(node.querySelector(".ex-share")!.textContent).toBe("100%");
  });

  it("names no judge unless the page says every verdict is a placeholder's, and still marks a clean page", () => {
    const node = renderCoreCounts(words(PACK));
    document.body.replaceChildren(node);
    fillCoreCounts(node, { passed: 3, failed: 0, notChecked: 0 }, [], 50);
    expect(node.hasAttribute("data-exceptions")).toBe(true);
    expect(
      [...node.querySelectorAll(".evidence-status li b")].map(
        (b) => b.textContent,
      ),
    ).toEqual(["Record integrity", "Outside witness"]);
    expect(node.querySelector(".cv-label")).toBeNull();
    const both = renderCoreCounts(words(PACK));
    document.body.replaceChildren(both);
    fillCoreCounts(both, { passed: 3, failed: 0, notChecked: 0 }, [], 50, {
      judge: "both",
    });
    expect(both.querySelector(".cv-label")!.textContent).toBe(
      "Evaluation Mock judge · Stand-in judge",
    );
  });

  it("keeps the plain links without a conversation total", () => {
    const node = draw(PACK, [row("A", 4)]);
    expect(node.hasAttribute("data-exceptions")).toBe(false);
    expect(node.querySelector(".counts-failed a")!.textContent).toBe(
      "A · Mock judge · 4 not met",
    );
  });

  it("keeps the plain links when the pack lacks the head words", () => {
    const { "lines.col.rule": _drop, ...bare } = PACK;
    const node = draw(bare, [row("A", 4)], 50);
    expect(node.hasAttribute("data-exceptions")).toBe(false);
    expect(node.querySelector(".counts-failed a")!.textContent).toContain(
      "A · Mock judge",
    );
  });

  it("folds record integrity, outside witness and evaluation into one evidence status", () => {
    const node = renderCoreCounts(words(PACK));
    document.body.replaceChildren(node);
    fillCoreCounts(
      node,
      { passed: 10, failed: 0, notChecked: 2 },
      [row("A", 4)],
      50,
      { judge: "mock" },
    );
    const status = node.querySelector("details.evidence-status")!;
    expect(status.querySelector("summary")!.textContent).toBe(
      "Evidence status",
    );
    expect(
      [...status.querySelectorAll("li b")].map((b) => b.textContent),
    ).toEqual(["Record integrity", "Outside witness", "Evaluation"]);
    expect(status.textContent).toContain(
      "10 passed · 0 failed · 2 not checked here",
    );
    expect(status.textContent).toContain("Mock judge");
    expect(
      [...node.querySelectorAll(".cv-label")].map((c) => c.textContent),
    ).toEqual(["Evaluation Mock judge"]);
    // The plain counts line is replaced, not drawn twice.
    expect(node.querySelector(".counts-line")).toBeNull();
  });

  it("says the witness notice the page itself drew, and keeps the plain line without conversations", () => {
    const node = renderCoreCounts(words(PACK));
    document.body.replaceChildren(node);
    fillCoreCounts(node, { passed: 1, failed: 0, notChecked: 0 }, [], 50, {
      witness: "No outside witness has vouched for this log",
      imported: true,
    });
    expect(node.querySelector(".evidence-status")!.textContent).toContain(
      "No outside witness has vouched for this log",
    );
    // The origin label comes from the holder's backfill mark; with no
    // judged rows there is no evaluation label.
    expect(
      [...node.querySelectorAll(".cv-label")].map((c) => c.textContent),
    ).toEqual(["Origin Imported records (holder's mark)"]);
    const plain = draw(PACK, [row("A", 4)]);
    expect(plain.querySelector(".evidence-status")).toBeNull();
    expect(plain.querySelector(".counts-line")).not.toBeNull();
  });

  it("opens the evidence status when a check failed, and keeps it folded otherwise", () => {
    const failed = renderCoreCounts(words(PACK));
    document.body.replaceChildren(failed);
    fillCoreCounts(
      failed,
      { passed: 8, failed: 2, notChecked: 0 },
      [row("A", 4)],
      50,
    );
    const open = failed.querySelector<HTMLDetailsElement>(
      "details.evidence-status",
    )!;
    expect(open.open).toBe(true);
    expect(open.textContent).toContain("8 passed · 2 failed");
    const passed = draw(PACK, [row("A", 4)], 50);
    expect(
      passed.querySelector<HTMLDetailsElement>("details.evidence-status")!.open,
    ).toBe(false);
  });

  it("draws the data and origin labels only from what the page states", () => {
    const labels = (facts: Record<string, unknown>): string[] => {
      const node = renderCoreCounts(words(PACK));
      document.body.replaceChildren(node);
      fillCoreCounts(
        node,
        { passed: 1, failed: 0, notChecked: 0 },
        [],
        50,
        facts,
      );
      return [...node.querySelectorAll(".cv-label")].map(
        (c) => c.textContent ?? "",
      );
    };
    expect(labels({ sample: true })).toEqual([
      "Data Sample data (marked by the publisher)",
    ]);
    expect(labels({ importedSome: true })).toEqual([
      "Origin Includes imported records (holder's mark)",
    ]);
    // Backfill-only says the whole of it, and wins over "includes".
    expect(labels({ imported: true, importedSome: true })).toEqual([
      "Origin Imported records (holder's mark)",
    ]);
    expect(labels({})).toEqual([]);
  });
});

describe("backfillSome", () => {
  const doc = (sources: unknown[]) => ({
    coverage_report: { requirements: [{ sources }] },
  });
  it("is true for a mix of live and later-added records, false for all-live, all-added or no report", () => {
    const mixed = {
      record_count: 4,
      contemporaneous_count: 3,
      backfilled_count: 1,
    };
    const live = {
      record_count: 4,
      contemporaneous_count: 4,
      backfilled_count: 0,
    };
    const added = {
      record_count: 4,
      contemporaneous_count: 0,
      backfilled_count: 4,
    };
    expect(backfillSome(doc([mixed]))).toBe(true);
    expect(backfillSome(doc([live, mixed]))).toBe(true);
    expect(backfillSome(doc([live]))).toBe(false);
    expect(backfillSome(doc([added]))).toBe(false);
    expect(backfillSome({})).toBe(false);
    expect(backfillSome(null)).toBe(false);
  });
});
