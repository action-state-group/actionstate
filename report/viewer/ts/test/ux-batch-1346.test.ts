// @vitest-environment jsdom
/** The behaviours capsule-viewer#1346 added, each at the unit that draws it. */
import { describe, expect, it } from "vitest";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { fillCoreCounts, renderCoreCounts } from "../src/core-strip.js";
import { conversationList } from "../src/report-view-panels.js";
import { spotCheckGaps } from "../src/spot-check.js";
import { rungEnd } from "../src/technical-details-tree.js";

const link = (mock: number, standIn: number): string => {
  const node = renderCoreCounts(DEFAULT_WORDS.groups);
  fillCoreCounts(node, { passed: 1, failed: 0, notChecked: 0 }, [
    { text: "Rule", id: "r", count: 22, mock, standIn, open: () => {} },
  ]);
  return node.querySelector(".counts-failed a")!.textContent!;
};

describe("a placeholder judge's counts say so (evidencebook-skills#965)", () => {
  it("never draws a placeholder count unmarked", () => {
    expect(link(22, 0)).toBe("Rule · Mock judge · 22 Not met");
    expect(link(0, 22)).toBe("Rule · Stand-in judge · 22 Not met");
    expect(link(5, 0)).toBe("Rule · 22 Not met (5 by a mock judge)");
    expect(link(2, 3)).toBe(
      "Rule · 22 Not met (2 by a mock judge, 3 by a stand-in judge)",
    );
    for (const [m, s] of [
      [22, 0],
      [0, 22],
      [5, 0],
      [2, 3],
    ])
      expect(link(m!, s!)).toMatch(/mock judge|stand-in judge/iu);
  });
  it("leaves a model's counts unmarked", () => {
    expect(link(0, 0)).toBe("Rule · 22 Not met");
  });
});

describe("countersign, blind check and case order", () => {
  const h = (
    tag: string,
    attrs: Record<string, string>,
    ...kids: unknown[]
  ): unknown => ({ tag, attrs, kids });
  const proves = (accepted: boolean): number =>
    rungEnd(h as never, (k) => k, 11, "own", {} as never, accepted).filter(
      (n) => (n as { attrs: { class?: string } }).attrs.class === "td-proves",
    ).length;
  it("says rung 11's sentence only where a countersignature passed", () => {
    expect(proves(true)).toBe(1);
    expect(proves(false)).toBe(0);
  });
  it("drops the blind-check gap line where re-grades are shown", () => {
    const lines = (regraded: boolean): number =>
      spotCheckGaps(DEFAULT_WORDS.groups, regraded).querySelectorAll(".sc-gap")
        .length;
    expect(lines(false)).toBe(3);
    expect(lines(true)).toBe(2);
  });
  it("lists cases by task number, as Proofs does", () => {
    const card = (name: string) => () => {
      const d = document.createElement("div");
      d.textContent = name;
      return d;
    };
    const list = conversationList({
      requirements: [],
      claims: [],
      cases: ["d:task 10", "d:task 2", "d:task 6"].map((id) => ({
        id,
        name: id,
        card: card(id),
      })),
    } as never)!;
    expect([...list.children].map((c) => c.textContent)).toEqual([
      "d:task 2",
      "d:task 6",
      "d:task 10",
    ]);
  });
});
