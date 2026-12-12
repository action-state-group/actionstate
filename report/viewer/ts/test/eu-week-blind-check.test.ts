// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The EU week page of a rated blind check (capsule-viewer#1004, #1005,
// #969 items 1-2, #834, #995), on the real bundle and options of round 3 of
// the capsule-cli#710 hand run (eu-case-set-week-rated.*: the quickstart's
// eu-week case set for 2025-11-03 to 2025-11-09, judged and sealed
// 2026-12-04, with one weekly calibration claim citing its summary,
// computed 2025-11-09T23:59:59Z, and 12 human-rating/v1 re-grades by
// `demo-model-session`, rated 2026-12-04, none comparable: 10 out of scope
// on one side or both, 2 where one side could not decide). Each count says
// what it counts, the zero says why, the Week cell names the rater in the
// week the summary covers, and each date says what it is.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { awaitingTwoWeeks } from "./helpers/awaiting-two-weeks.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/** The text a reader sees: no stylesheet or script text. */
const text = (node: Element | null | undefined): string => {
  if (node === null || node === undefined) return "";
  const copy = node.cloneNode(true) as Element;
  for (const hidden of copy.querySelectorAll("style, script")) hidden.remove();
  return copy.textContent?.replace(/\s+/gu, " ").trim() ?? "";
};

/** The notice evidencebook's markCaseSet puts first in <body> of a case-set page, which the calendar's Week column keys on. */
function caseSetNotice(): void {
  if (document.querySelector("body > .aac-banner[data-case-set]") !== null)
    return;
  const notice = document.createElement("details");
  notice.className = "aac-banner";
  notice.dataset.caseSet = "";
  document.body.prepend(notice);
}

async function draw(bundle: unknown, options: Obj): Promise<HTMLElement> {
  caseSetNotice();
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, options);
  // The calendar is placed after the first paint (CHARTS_PLACED_EVENT).
  for (let i = 0; i < 200 && root.querySelector("table.cv-cal") === null; i++)
    await new Promise((r) => setTimeout(r, 10));
  return root;
}

const AWAITING =
  "Calibration (judged rows): re-grades are in the window this Result searched, but no calibration summary carries them yet.";

/** Drawn at L2, so the report proofs' "What ran" is open. */
const rated = (): Promise<HTMLElement> =>
  draw(testdata("eu-case-set-week-rated.bundle.json"), {
    ...testdata("eu-case-set-week-rated.options.json"),
    depth: "L2",
  });

// #1352 F9: the tile is the page's summary; the sealed Result's own note under it reads as the record's quoted words,
// not as a second line from the page (Sherlock2, 2026-12-11).
describe("the Result's note on its re-grades", () => {
  it("is quoted", async () => {
    const root = await draw(testdata("eu-case-set-week.bundle.json"), {
      ...testdata("eu-case-set-week.options.json"),
      depth: "L2",
    });
    expect(text(root.querySelector("p[data-regrades] q"))).toBe(
      "No blind re-grade of this Result's judged reports is in the searched window.",
    );
  });
});

describe("round 3's EU week page: 12 sealed re-grades, 0 comparable pairs", () => {
  it("keeps the counts apart, each with what it counts (#969 items 1-2)", async () => {
    const root = await rated();
    const section = root.querySelector('[data-section="human-checks"]')!;
    const counts = Object.fromEntries(
      [...section.querySelectorAll<HTMLElement>("[data-regrade-count]")].map(
        (row) => [row.dataset.regradeCount!, text(row.querySelector("dd"))],
      ),
    );
    expect(counts).toEqual({ claims: "1", ratings: "12", pairs: "0" });
    expect(text(section)).toContain(
      "Calibration checks of the judge (weekly blind checks, not counted as rule checks)",
    );
    expect(text(section)).toContain("Re-grades sealed in those checks");
  });

  it("says why none compares, each re-grade under one reason (#969 R3-3)", async () => {
    const root = await rated();
    const section = root.querySelector('[data-section="human-checks"]')!;
    const reasons = Object.fromEntries(
      [...section.querySelectorAll<HTMLElement>("li[data-reason]")].map(
        (li) => [li.dataset.reason!, Number(li.dataset.count)],
      ),
    );
    expect(reasons).toEqual({ out_of_scope: 10, undecided: 2 });
    expect(text(section)).toContain("12 re-grades are not in this comparison:");
    expect(text(section)).toContain("10 out of scope on one side or both");
    expect(text(section)).toContain("2 where one side could not decide");
    // No pair statement over 0 pairs, and the pack never calls the rater a
    // person (#993): the section's own words, not the obligations' texts.
    expect(text(section)).not.toContain("Each pair is");
    expect(text(section)).not.toMatch(/\b(person|people|human)\b/iu);
  });

  it("the agreement tile is a final zero, not one still awaiting (#1005)", async () => {
    const root = await rated();
    expect(text(root.querySelector('[data-tile="agreement"] .v'))).toBe(
      "no comparable pair",
    );
  });

  it("the calendar's adjudication zero is said against the section's counts (#1004)", async () => {
    const root = await rated();
    const note = root.querySelector<HTMLElement>(".eu-adj-note");
    expect(note?.dataset.adjudicationRecords).toBe("0");
    expect(text(note)).toBe(
      "This calendar counts a blind-check pair only when it is comparable and was rated inside this calendar's dates: 0 here. The section above counts every re-grade sealed for this report.",
    );
  });

  it("the Week cell names the rater for the week the summary covers, never none sealed (#1004)", async () => {
    const root = await rated();
    const cells = [...root.querySelectorAll<HTMLElement>("td.cv-wk")];
    expect(cells.length).toBeGreaterThan(0);
    expect(cells.map((c) => c.dataset.blindChecks)).toContain("1");
    expect(text(root.querySelector("td.cv-wk .cv-wk-r"))).toBe(
      "demo-model-session",
    );
    expect(text(root)).not.toContain("Blind check: none sealed.");
  });

  it("awaiting a summary: the sealed rater's week names it, another week stays empty (#1200)", async () => {
    const { bundle, options } = await awaitingTwoWeeks();
    const root = await draw(bundle, options);
    const cells = [...root.querySelectorAll("td.cv-wk")];
    expect(cells).toHaveLength(2);
    expect(text(cells[0]!.querySelector(".cv-wk-r"))).toBe(
      "demo-model-session",
    );
    expect(cells[1]!.textContent).toBe("");
    expect(text(root)).not.toContain("none sealed");
    // The blank cell says why, once under the calendar (#1225).
    const notes = root.querySelectorAll("[data-week-awaiting]");
    expect(notes).toHaveLength(1);
    expect(text(notes[0])).toBe(AWAITING);
    expect(notes[0]!.closest('figure[data-view="calendar"]')).not.toBeNull();
  });

  it("no summary awaited: no line under the calendar (#1225)", async () => {
    const root = await rated();
    expect(root.querySelector("[data-week-awaiting]")).toBeNull();
  });

  it("each date says what it is (#834)", async () => {
    const root = await rated();
    const ran = text(root.querySelector('[data-ran="true"]'));
    expect(ran).toContain("Selection period");
    expect(ran).toContain("2025-11-03");
    expect(ran).toContain("Report sealed");
    expect(ran).toContain("2026-12-04 (UTC)");
    expect(ran).not.toMatch(/\bPeriod judged\b/u);
    expect(text(root)).toContain("The report was sealed 2026-12-04 (UTC).");
  });
});

describe("one word for a state no side could decide, on the quickstart case-set pages (#996)", () => {
  // The quickstart's case-set pages this repository carries (the EU week
  // with no blind check and with round 3's, the airline week); the month
  // pages are drawn by the same packs over more days.
  const pages: [string, string, string][] = [
    [
      "EU week",
      "eu-case-set-week.bundle.json",
      "eu-case-set-week.options.json",
    ],
    [
      "EU week, blind-checked",
      "eu-case-set-week-rated.bundle.json",
      "eu-case-set-week-rated.options.json",
    ],
    [
      "airline week",
      "airline-case-set-week.bundle.json",
      "airline-case-set-week.options.json",
    ],
  ];
  it.each(pages)(
    "%s: no 'not evaluable' or 'undecided' anywhere a reader sees, opened to L2",
    async (_name, bundle, options) => {
      const root = await draw(testdata(bundle), {
        ...testdata(options),
        depth: "L2",
      });
      // The page's own words: a value the bundle states (a sealed note, a
      // producer's method or row text, or a word of the producer's wording pack) is drawn as given and is not this
      // page's to reword.
      const own = root.cloneNode(true) as HTMLElement;
      for (const given of own.querySelectorAll(
        '[data-src="value"], [data-src="producer"], [data-src="payload"], [data-src="field"], [data-src="pack"]',
      ))
        given.remove();
      const seen = text(own);
      expect(seen.length).toBeGreaterThan(1000);
      expect(seen).not.toMatch(/not evaluable/iu);
      expect(seen).not.toMatch(/\bundecided\b/iu);
      // The rater is the blind check, never a person (#993).
      for (const part of root.querySelectorAll(
        '[data-section="human-checks"], td.cv-wk, [data-weekly-human-check]',
      ))
        expect(text(part)).not.toMatch(/\b(person|people|human)\b/iu);
    },
  );
});

describe("re-grades awaiting their summary on an Outcomes page with no calibration claim (#1004 review)", () => {
  const outcome = async (state: string | undefined): Promise<unknown> => {
    const source = testdata("outcome-report-bundle.json");
    const result = (source.disclosures as Obj).result as Obj;
    const doc = result.agent_input as Obj;
    if (state !== undefined)
      doc["x-human-regrades"] = {
        state,
        pairs: [],
        summaries: [],
        unpaired_ratings: 0,
      };
    return (await sealEvidenceBundle(source)).bundle;
  };
  const section = (root: HTMLElement): Element | null =>
    root.querySelector('[data-section="human-checks"]');

  it("states none: the empty calibration section says so", async () => {
    const root = await draw(await outcome(undefined), {});
    expect(text(section(root))).toContain("No blind check sealed");
  });

  it.each([
    ["without charts", {}],
    [
      "with charts",
      { charts: testdata("airline-case-set-week.options.json").charts },
    ],
  ])(
    "awaiting, %s: no section says no blind check was sealed",
    async (_name, options) => {
      const root = await draw(
        await outcome("rated_awaiting_summary"),
        options as Obj,
      );
      expect(section(root)).toBeNull();
      expect(text(root)).not.toContain("No blind check sealed");
    },
  );
});

describe("the calendar note needs a count the section above can give (#969 review)", () => {
  it("summary withheld: the calendar's adjudication lane is drawn, and no note points to a count the section cannot give", async () => {
    const bundle = testdata("eu-case-set-week-rated.bundle.json");
    // The round 3 calibration summary, withheld from this copy.
    delete (bundle.disclosures as Obj)[
      "25af0ed43e8ffc43aacb8efdc4cadf01f0161d6194ab5fa962a83877f25893e6"
    ];
    const root = await draw(bundle, {
      ...testdata("eu-case-set-week-rated.options.json"),
      depth: "L2",
    });
    const calendar = root.querySelector('figure[data-view="calendar"]');
    expect(calendar).not.toBeNull();
    expect(
      root.querySelector(
        '[data-section="human-checks"] [data-regrade-count="ratings"] dd',
      )?.textContent,
    ).toBe("not stated");
    expect(root.querySelector(".eu-adj-note")).toBeNull();
    // The page says why on the same page (R13: withheld shown as withheld).
    expect(
      text(
        root.querySelector(
          '[data-section="human-checks"] [data-summary-unknown="unread"]',
        ),
      ),
    ).toContain(
      "A blind check is cited, but this page cannot read its summary: it is withheld",
    );
  });
});
