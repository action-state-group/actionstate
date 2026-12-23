// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom

// A person's re-grade on the judged row it belongs to (actionstate#1551): the judge's grade first, both
// labelled. Only grades and labels: the rating's free text is never drawn, and no count or verdict moves.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { fillPanels } from "../src/report-levels.js";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { makeCaseSet } from "./helpers/case-set.js";
import { addRegrades, resultDoc, type Regrade } from "./helpers/regrades.js";

type Obj = Record<string, unknown>;

const ART5_S1 =
  "tau2:airline:task-0:trial-0::art5.no_manipulation_or_deception";
const ART5_S2 =
  "tau2:airline:task-1:trial-0::art5.no_manipulation_or_deception";
const ART50_S1 =
  "tau2:airline:task-0:trial-0::art50.disclosure_clear_or_obvious";
const REASON = "REASON-9f3c the reviewer's own words";

afterEach(() => {
  document.body.replaceChildren();
});

/** The single-Result EU page with *ratings*, every case card opened. */
async function page(
  ratings: readonly Regrade[],
  {
    stated = true,
    caseSet = false,
    reportTier,
  }: {
    readonly stated?: boolean;
    readonly caseSet?: boolean;
    /** A record whose report is made to read recomputed. */
    readonly reportTier?: string;
  } = {},
): Promise<HTMLElement> {
  let source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  if (caseSet) makeCaseSet(source);
  source = addRegrades(source, ratings);
  // Every disclosed rating carries a reason the page must never draw.
  const disclosures = source.disclosures as Record<string, Obj>;
  for (const r of ratings) {
    const input = disclosures[r.alias]?.agent_input as Obj | undefined;
    if (input !== undefined) input.reason = REASON;
  }
  if (reportTier !== undefined)
    (disclosures[reportTier]!.agent_input as Obj).epistemic_type =
      "recomputed_determination";
  if (!stated) delete resultDoc(source)["x-human-regrades"];
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {});
  fillPanels(root);
  for (let round = 0; round < 3; round += 1)
    for (const d of root.querySelectorAll<HTMLDetailsElement>("details")) {
      if (d.open) continue;
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  return root;
}

const text = (node: Element | null | undefined): string =>
  node?.textContent?.replace(/\s+/gu, " ").trim() ?? "";

/** The re-grade lines of the judged rows of *claim*, once per row that draws the claim. */
function lines(root: ParentNode, claim: string): string[][] {
  return [...root.querySelectorAll(`.ck[data-claim-ref="${claim}"]`)].map(
    (row) => [...row.querySelectorAll("[data-regrade-row]")].map(text),
  );
}

const counts = (root: ParentNode): string[] =>
  [
    '[data-section="tiles"] [data-tile]:not([data-tile="agreement"])',
    "[data-headline]",
    "[data-crit-verdict] .h",
  ].flatMap((s) => [...root.querySelectorAll(s)].map(text));

const RATINGS: readonly Regrade[] = [
  { alias: "r1", claim: ART5_S2, report: "s2.art5", label: "met" },
  { alias: "r2", claim: ART5_S2, report: "s2.art5", label: "not_evaluable" },
  {
    alias: "r3",
    claim: ART50_S1,
    report: "s1.art50j",
    label: "not_met",
    withheld: true,
  },
  // The record rated another report: refused, so drawn on no row.
  {
    alias: "r4",
    claim: ART5_S1,
    report: "s1.art5",
    rated: "s2.art5",
    label: "not_met",
  },
];

describe("a person's re-grade on its judged row (#1551)", () => {
  it("draws the judge's grade first, then the person's, every accepted rating, on that row only", async () => {
    const root = await page(RATINGS);
    const drawn = lines(root, ART5_S2);
    expect(drawn.length).toBeGreaterThan(0);
    for (const row of drawn)
      expect(row).toEqual([
        "Judge: not met · Blind check: met",
        "Judge: not met · Blind check: could not decide",
      ]);
    expect(lines(root, ART50_S1).length).toBeGreaterThan(0);
    for (const row of lines(root, ART50_S1))
      expect(row).toEqual([
        "Judge: not met · Blind check: not shown in this copy",
      ]);
    expect(lines(root, ART5_S1).length).toBeGreaterThan(0);
    for (const row of lines(root, ART5_S1)) expect(row).toEqual([]);
  });

  it("says a case set's pairing is the producer's statement", async () => {
    const root = await page(RATINGS.slice(0, 1), { caseSet: true });
    const drawn = lines(root, ART5_S2);
    expect(drawn.length).toBeGreaterThan(0);
    for (const row of drawn)
      expect(row).toEqual([
        "As the producer states, judge: not met · blind check: met",
      ]);
  });

  it("says when a re-grade's record cannot be read", async () => {
    const root = await page([
      { alias: "r1", claim: ART5_S2, report: "s2.art5", label: "maybe" },
    ]);
    const drawn = lines(root, ART5_S2);
    expect(drawn.length).toBeGreaterThan(0);
    for (const row of drawn)
      expect(row).toEqual([
        "Judge: not met · Blind check: this page cannot read its record",
      ]);
  });

  it("draws none on a row it reads as recomputed, whatever the claim states", async () => {
    // The claim says judged and the cited report says recomputed: the report's tier is the row's.
    const root = await page(RATINGS.slice(0, 1), { reportTier: "s2.art5" });
    const drawn = lines(root, ART5_S2);
    expect(drawn.length).toBeGreaterThan(0);
    for (const row of drawn) expect(row).toEqual([]);
  });

  // human-rating/v1 has no free-text member (judge/human_rating.py); one planted in the body must not be read into
  // the report. The records list in "How this page was checked" prints every disclosed record's bytes as they are,
  // with or without this change, so it is left out of the search.
  it("puts the judge's reason before the re-grade lines, never after them", async () => {
    const root = await page(RATINGS);
    for (const row of root.querySelectorAll(
      `.ck[data-claim-ref="${ART5_S2}"]`,
    )) {
      const why = row.querySelector(".why")!;
      const first = row.querySelector("[data-regrade-row]")!;
      expect(why.compareDocumentPosition(first)).toBe(
        Node.DOCUMENT_POSITION_FOLLOWING,
      );
    }
  });

  it("never draws the re-grade's reason", async () => {
    const root = await page(RATINGS);
    expect(root.innerHTML).toContain("REASON-9f3c");
    for (const records of root.querySelectorAll(".td-recs")) records.remove();
    expect(root.innerHTML).not.toContain("REASON-9f3c");
  });

  it("moves no count and no verdict: the same records, with and without the pairs", async () => {
    const without = counts(await page(RATINGS, { stated: false }));
    document.body.replaceChildren();
    const with_ = counts(await page(RATINGS));
    expect(with_).toEqual(without);
  });
});
