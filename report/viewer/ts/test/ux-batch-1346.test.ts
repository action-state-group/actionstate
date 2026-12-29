// @vitest-environment jsdom
/** The behaviours capsule-viewer#1346 added, each at the unit that draws it. */
import { describe, expect, it } from "vitest";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import {
  fillCoreCounts,
  renderCoreCounts,
  renderCoreStrip,
} from "../src/core-strip.js";
import { conversationList } from "../src/report-view-panels.js";
import { spotCheckGaps } from "../src/spot-check.js";
import { countersignedWhole } from "../src/record-page.js";
import { splitJudgePins } from "../src/report-provenance.js";
import { rungCounts } from "../src/evidence-graph-view.js";
import PACK from "../../go/receipt/wording-en.json" with { type: "json" };
import { rungEnd } from "../src/technical-details-tree.js";

const link = (mock: number, standIn: number): string => {
  const node = renderCoreCounts(DEFAULT_WORDS.groups);
  fillCoreCounts(node, { passed: 1, failed: 0, notChecked: 0 }, [
    { text: "Rule", id: "r", count: 22, mock, standIn, open: () => {} },
  ]);
  // The count and its word are held together with no-break spaces (#1353).
  return node
    .querySelector(".counts-failed a")!
    .textContent!.replaceAll("\u00a0", " ");
};

describe("a placeholder judge's counts say so (evidencebook-skills#965)", () => {
  it("never draws a placeholder count unmarked", () => {
    expect(link(22, 0)).toBe("Rule · Mock judge · 22 not met");
    expect(link(0, 22)).toBe("Rule · Stand-in judge · 22 not met");
    expect(link(5, 0)).toBe("Rule · 22 not met (5 by a mock judge)");
    expect(link(2, 3)).toBe(
      "Rule · 22 not met (2 by a mock judge, 3 by a stand-in judge)",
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
    expect(link(0, 0)).toBe("Rule · 22 not met");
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
    // The EU page defines "met" itself, so it has no line about that (actionstate#3614).
    expect(lines(false)).toBe(2);
    expect(lines(true)).toBe(1);
  });
  it("lists cases by task number, as Proofs does", () => {
    const card = (name: string) => () => {
      const d = document.createElement("div");
      d.textContent = name;
      return d;
    };
    const list = conversationList(
      {
        requirements: [],
        claims: [],
        cases: ["d:task 10", "d:task 2", "d:task 6"].map((id) => ({
          id,
          name: id,
          card: card(id),
        })),
      } as never,
      DEFAULT_WORDS.lines,
    )!;
    expect(
      [...list.children]
        .filter((c) => c.tagName !== "H3")
        .map((c) => c.textContent),
    ).toEqual(["d:task 2", "d:task 6", "d:task 10"]);
  });
});

describe("a mixed row, the record page's rung 11 and the receipt's pointers", () => {
  it("splits real, mock and stand-in verdicts by their pins", () => {
    expect(
      splitJudgePins([
        { digest: "a", count: 2, mock: true },
        { digest: "b", count: 3, noModel: true },
        { digest: "c", count: 4, model: "m" },
        { digest: "d", count: 5 },
      ] as never),
    ).toEqual({ mock: 2, standIn: 3, model: 4 });
  });
  it("shows the record page's sentence only for a whole, passed countersignature", () => {
    expect(countersignedWhole("PASS", undefined)).toBe(true);
    expect(countersignedWhole("PASS", { k: 2, n: 2 } as never)).toBe(true);
    expect(countersignedWhole("PASS", { k: 1, n: 2 } as never)).toBe(false);
    for (const status of ["FAIL", "NOT_CHECKED", "NOT_PRESENT"] as const)
      expect(countersignedWhole(status, undefined)).toBe(false);
  });
  it("points the receipt's unanswered rows at Technical details", () => {
    const entries = JSON.stringify(PACK);
    expect(entries).toContain("How: under Technical details.");
    expect(entries).toContain("(see Technical details).");
    // A settled payment never reaches the going sentence, so its short name is held in the pack.
    expect(entries).toContain('"deal.term.short.paid_as_agreed":"Payment"');
  });
});

describe("a withheld producer signature is never counted as passed", () => {
  const section = (...rungs: [string, string][]): HTMLElement => {
    const root = document.createElement("div");
    root.innerHTML = `<div data-technical-details><ul>${rungs
      .map(
        ([n, states]) =>
          `<li data-rung="${n}" data-rung-status="${states}"></li>`,
      )
      .join("")}</ul></div>`;
    return root;
  };
  it("when only some records are signed", () => {
    expect(
      rungCounts(section(["1", "PASS"], ["3", "PASS NOT_PRESENT"]), "3"),
    ).toEqual({ passed: 1, failed: 0, notChecked: 1 });
  });
});

describe("mock and stand-in judges together are named as both", () => {
  it("never calls a stand-in's verdicts the mock's on a tile", () => {
    const result = {
      buckets: { met: [], notMet: [], notEvaluable: [], outOfScope: [] },
      claims: [],
      records: new Map(),
      statedCoverage: {
        evaluatedPopulation: 0,
        unknownCount: 0,
        excludedNotApplicable: 0,
        notYetInForce: 0,
      },
      countMismatches: [],
    };
    const strip = renderCoreStrip({
      result,
      imported: false,
      words: DEFAULT_WORDS.groups,
      judge: "both",
      notice: "both",
      pins: [],
      copy: "private",
    } as never);
    const tiles = [...strip.querySelectorAll(".agg-bucket")];
    expect(tiles.length).toBeGreaterThan(0);
    for (const tile of tiles)
      expect(tile.textContent).toContain("Mock and stand-in judges");
  });
});
