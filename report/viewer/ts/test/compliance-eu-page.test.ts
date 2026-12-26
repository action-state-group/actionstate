// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The EU AI Act report page's six blocks (capsule-viewer#943): the header
// card and its pins, the two reports over the same sessions, the four tiles,
// one card per decided obligation (each test split by tier), the judge
// blind-checked, and the month day by day. Every value is the sealed
// Result's or the producer's block; a value neither states reads "not
// stated". Drawn on a single Result (compliance-bundle.json) and on a case
// set: the real eu-week case set evidencebook-skills#854 seals
// (eu-case-set-week.*, quickstart RUNBOOK at 8b28b789, payloads none), with
// the producer's calendar, and a case set built over the single Result.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { fillPanels } from "../src/report-levels.js";
import { makeCaseSet } from "./helpers/case-set.js";
import { buildResultRoot } from "@action-state-group/agent-action-capsule";
import {
  buildComplianceModel,
  type ComplianceRegrades,
} from "../src/compliance.js";
import {
  shortLabel,
  statesRegrades,
  undecidedAllDay,
} from "../src/compliance-view.js";
import { packRefs } from "../src/core-strip.js";
import { readCompliancePresentation } from "./helpers/compliance-alias-reader.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { inlinePack } from "./helpers/contract-report-cases.js";
import { addRegrades, resultDoc, type Regrade } from "./helpers/regrades.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

// Each test's page is drawn into this file's one document; remove it after
// the test, or every later getComputedStyle scans all earlier pages and their
// styles, and the file's last tests run for tens of minutes (#1011).
afterEach(() => {
  document.body.replaceChildren();
});

/**
 * The page with every view built (capsule-viewer#801): the obligation cards
 * are in By obligation, one per requirement's pane, and the calendar in By
 * day / week.
 */
async function draw(bundle: unknown, options: Obj = {}): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, options);
  fillPanels(root);
  return root;
}

const text = (node: Element | null | undefined): string =>
  node?.textContent?.replace(/\s+/gu, " ").trim() ?? "";

const tiles = (root: HTMLElement): Record<string, string> =>
  Object.fromEntries(
    [
      ...root.querySelectorAll<HTMLElement>(
        '[data-section="tiles"] [data-tile]',
      ),
    ].map((t) => [t.dataset.tile!, text(t.querySelector(".v"))]),
  );

const pins = (root: HTMLElement): Record<string, string> =>
  Object.fromEntries(
    [...root.querySelectorAll<HTMLElement>("[data-pin]")].map((p) => [
      p.dataset.pin!,
      text(p.querySelector(".pv")),
    ]),
  );

/** The section names in page order, each once. */
const order = (root: HTMLElement): string[] => [
  ...new Set(
    [
      ...root.querySelectorAll<HTMLElement>(
        "[data-section], [data-charts-slot]",
      ),
    ].map((n) => n.dataset.section ?? "charts-slot"),
  ),
];

/** The single-Result fixture with the producer's re-grade shape (helpers/regrades.ts). */
function withRegrades(
  ratings: readonly Regrade[],
  state = "rated",
  /** The producer's case-set shape: each judged claim cites its case bundle, not the report (run_case_set.py). */
  caseSet = false,
): Obj {
  const source = testdata("compliance-bundle.json");
  if (caseSet) makeCaseSet(source);
  return addRegrades(source, ratings, state);
}

const ART5_S1 =
  "tau2:airline:task-0:trial-0::art5.no_manipulation_or_deception";
const ART5_S2 =
  "tau2:airline:task-1:trial-0::art5.no_manipulation_or_deception";
const ART50_S1 =
  "tau2:airline:task-0:trial-0::art50.disclosure_clear_or_obvious";

// The tile for re-grades this page cannot count as one figure (#1454 F2): the tables below carry each clause's own.
const UNREAD = "not counted here as one figure";

describe("the EU page's six blocks on the real eu-week case set (#943)", () => {
  const week = async (): Promise<HTMLElement> =>
    draw(
      testdata("eu-case-set-week.bundle.json"),
      testdata("eu-case-set-week.options.json"),
    );

  it("a mock judge's headline says so; a live judge's does not (evidencebook-skills#965)", async () => {
    const mocked = await week();
    expect(text(mocked.querySelector('[data-headline="groups"]'))).toMatch(
      /^Mock judge: \d+ of 10 conversations met every requirement/u,
    );
    // The same Result with no mock in its judge pins reads plainly.
    const plain = await draw(testdata("compliance-bundle.json"), {});
    const line = text(plain.querySelector('[data-headline="groups"]'));
    expect(line).not.toMatch(/^Mock judge:/u);
  });

  it("one period: a calendar whose window is not the case set's period is refused; the matching one is drawn (#1282)", async () => {
    const bundle = testdata("eu-case-set-week.bundle.json");
    const options = testdata("eu-case-set-week.options.json");
    const drawn = await draw(bundle, options);
    expect(drawn.querySelector("[data-chart-refused]")).toBeNull();
    expect(drawn.querySelector('figure[data-view="calendar"]')).not.toBeNull();
    // The same calendar, its window moved one day: the case set's period no
    // longer matches it.
    const moved = JSON.parse(JSON.stringify(options)) as Obj;
    const spec = JSON.stringify(moved.charts).replace(
      /"date":3,"month":11/gu,
      '"date":4,"month":11',
    );
    expect(spec).not.toBe(JSON.stringify(moved.charts));
    moved.charts = JSON.parse(spec);
    const refused = await draw(bundle, moved);
    expect(
      refused.querySelector<HTMLElement>("[data-chart-refused]")?.dataset
        .chartRefused,
    ).toBe("chart-window-mismatch");
    expect(refused.querySelector('figure[data-view="calendar"]')).toBeNull();
  });

  it("draws header, reports, tiles, the judge; the cards in By obligation and the calendar in By day / week", async () => {
    const root = await week();
    expect(root.querySelector('[data-page="compliance"]')).not.toBeNull();
    const seen = order(root);
    const at = (name: string): number => seen.indexOf(name);
    for (const name of [
      "header",
      "pins",
      "reports",
      "tiles",
      "human-checks",
      "charts-slot",
    ])
      expect(at(name), name).toBeGreaterThanOrEqual(0);
    expect(at("header")).toBeLessThan(at("reports"));
    expect(at("reports")).toBeLessThan(at("tiles"));
    expect(at("tiles")).toBeLessThan(at("human-checks"));
    // The calendar is in By day / week's slot (capsule-viewer#801).
    expect(
      root.querySelector('[data-charts-slot="day"] table.cv-cal'),
    ).not.toBeNull();
    // The obligation cards are a permanent block at the head of the page's
    // Rules section, under the cards' heading (#2421); there is no By
    // obligation view.
    expect(
      root.querySelector(
        '[data-view-panel="all"] > div > [data-section="obligation-cards"] > h2',
      ),
    ).not.toBeNull();
    expect(
      root.querySelector(
        '[data-section="obligation-cards"] article[data-obligation]',
      ),
    ).not.toBeNull();
    expect(root.querySelector('[data-view-panel="obligation"]')).toBeNull();
    // One calendar, inside the slot: the core's own, moved, never a second.
    expect(root.querySelectorAll("table.cv-cal").length).toBe(1);
    expect(
      root.querySelector("[data-charts-slot] table.cv-cal"),
    ).not.toBeNull();
  });

  it("header pins: the suite, rubric and adjudication as stated; deployer and agent not stated", async () => {
    const root = await week();
    const p = pins(root);
    // The suite and, on a case set whose reports the page does not open, the
    // judge are the producer's x- statements, worded as such (#1193).
    expect(p.evaluation).toBe(
      "tau2-bench · revision c30d59aa…, as the producer states",
    );
    expect(p.judge).toMatch(/, as the producer states$/u);
    expect(p.agent).toBe("Not stated by the producer");
    expect(p.rubric).toBe("0.2, one for the whole pack");
    expect(p.adjudication).toBe("blind-v2, weekly");
    expect(text(root.querySelector('[data-deployer="not-stated"] .pv'))).toBe(
      "Not stated by the producer",
    );
    expect(text(root.querySelector("[data-in-effect]"))).toMatch(
      /^Obligations stated as in effect on \d{4}-\d{2}-\d{2}$/u,
    );
  });

  it("two reports: the producer's member-by-member comparison, never a shared seal", async () => {
    const root = await week();
    const line = root.querySelector<HTMLElement>("[data-comparison]")!;
    expect(line.dataset.comparison).toBe("same");
    expect(text(line)).toContain(
      "the same 10 conversations (the same case books)",
    );
    expect(text(line)).toContain("airline-support-outcomes");
    expect(text(line)).toContain(
      "Each report seals its own set of conversations",
    );
    expect(text(line)).not.toMatch(/shared seal|one seal/iu);
  });

  it("a pack's own tile label stays under the locked attribution in a producer-stated state (#1267)", async () => {
    const bundle = testdata("eu-case-set-week.bundle.json");
    const options = testdata("eu-case-set-week.options.json");
    const root = await draw(bundle, {
      ...options,
      wording: inlinePack({ "groups.eu.tile.agreement": "Re-check agreement" }),
    });
    expect(root.querySelector('[data-wording="refused"]')).toBeNull();
    expect(text(root.querySelector('[data-tile="agreement"] .k'))).toBe(
      "Re-check agreement, as the producer states · against placeholder verdicts",
    );
  });

  it("tiles: 10 conversations, no re-grade, the bundle's records; the 360 evaluations sit in the By obligation head, not in a tile (#1282)", async () => {
    const bundle = testdata("eu-case-set-week.bundle.json");
    const root = await draw(bundle, testdata("eu-case-set-week.options.json"));
    expect(tiles(root)).toEqual({
      sessions: "10",
      agreement: "no re-grades yet",
      records: String((bundle.records as unknown[]).length),
    });
    // The producer's attribution is the tile's label, never its value (#1267).
    expect(text(root.querySelector('[data-tile="agreement"] .k'))).toBe(
      "Blind-check agreement (judged rows), as the producer states · against placeholder verdicts",
    );
    expect(text(root.querySelector('[data-section="tiles"]'))).not.toContain(
      "%",
    );
    expect(
      text(
        root.querySelector(
          '[data-section="obligation-cards"] [data-evaluations]',
        ),
      ),
    ).toBe("360 rule checks sealed, including requirements not yet in force");
  });

  it("cards: one per in-force obligation decided in a session, each test split by its claims' signed tier", async () => {
    const root = await week();
    // One card per obligation; By obligation draws it with each of its
    // requirements (capsule-viewer#801).
    const cards = [
      ...new Set(
        [...root.querySelectorAll<HTMLElement>("article[data-obligation]")].map(
          (c) => c.dataset.obligation,
        ),
      ),
    ];
    expect(cards).toEqual([
      "art5",
      "art5b",
      "art50",
      "practice",
      "airline_rules",
    ]);
    // Art 86 is mapped `future` but its claims are out of scope: no card,
    // and it stays where the tests table puts it.
    expect(cards).not.toContain("art86");
    const row = (criterion: string, tier: string): HTMLElement | null =>
      root.querySelector(
        `.eu-row[data-criterion="${criterion}"][data-tier="${tier}"]`,
      );
    const allowed = row("airline_rules.allowed_action_rules", "recomputed")!;
    expect(allowed).not.toBeNull();
    // The producer's rule id, where the row carries one.
    expect(
      text(
        row("art5.no_manipulation_or_deception", "judged")!.querySelector(
          ".rule",
        ),
      ),
    ).toBe("Rule EU-05a");
    const counts = allowed.querySelector<HTMLElement>(".counts")!;
    const n =
      Number(counts.dataset.met) +
      Number(counts.dataset.notMet) +
      Number(counts.dataset.notEvaluable);
    expect(text(counts)).toMatch(
      new RegExp(`^\\d+ of ${n} conversations met · `, "u"),
    );
    // Calibration: no re-grade in the window this Result searched.
    expect(
      root
        .querySelector('article[data-obligation="art5"] [data-calibration]')
        ?.getAttribute("data-calibration"),
    ).toBe("none");
    // The drill lands on the obligation's heading in the tests below.
    const drill = root.querySelector<HTMLAnchorElement>(
      'a[data-drill-obligation="art5"]',
    )!;
    const target = root.ownerDocument.getElementById(
      drill.getAttribute("href")!.slice(1),
    )!;
    expect(target.dataset.obligation).toBe("art5");
  });

  it("the judge, blind-checked: the producer's empty state, no number", async () => {
    const root = await week();
    const section = root.querySelector<HTMLElement>(
      '[data-section="human-checks"]',
    )!;
    expect(section.querySelector("[data-matrix]")).toBeNull();
    expect(text(section)).toContain(
      "No blind re-grade of this Result's judged reports is in the searched window.",
    );
    expect(text(section)).not.toMatch(/\d+ of \d+/u);
  });

  it("calendar: each card obligation's sessions per day, each session once, and the weekly human check not stated", async () => {
    const root = await week();
    const marks = [
      ...root.querySelectorAll<HTMLElement>("td.cv-day .eu-dm .dm"),
    ];
    expect(marks.length).toBeGreaterThan(0);
    // Each day's mark for an obligation counts at most that day's cases.
    for (const mark of marks) {
      const cell = mark.closest<HTMLElement>("td.cv-day")!;
      const cases = Number(text(cell.querySelector(".cv-n")));
      const sum =
        Number(mark.dataset.met) +
        Number(mark.dataset.notMet) +
        Number(mark.dataset.notEvaluable);
      expect(sum).toBeLessThanOrEqual(cases);
    }
    expect(
      root.querySelector('[data-weekly-human-check="not-stated"]'),
    ).not.toBeNull();
  });

  it("keeps the lines evidencebook-skills' quickstart guide asserts on the eu-week page", async () => {
    const page = text(await week());
    expect(page).toContain("checked against 36 requirements");
    // A browser's text puts a space between the row's state and its note;
    // textContent does not.
    expect(page).toMatch(
      /Could not be checked ?Not evaluable against the agent on tau2 data/u,
    );
  });

  // capsule-viewer#1269: the top line counts only what is in force and says so,
  // beside the evaluations that are not yet in force.
  it("the top line says its requirements are in force, beside the evaluations not yet in force", async () => {
    const top = text(
      (await week()).querySelector('[data-section="aggregate"] .agg-line'),
    );
    expect(top).toContain(
      "190 rule checks (each is one rule checked on one conversation) of 19 requirements in force",
    );
    expect(top).toContain("170 rule checks not yet in force");
  });

  // capsule-viewer#801, #2421: the list sits in the permanent obligation block at the head of the
  // Rules section; the obligation keeps its row in All obligations.
  it("in-force obligations no session decided are listed in the obligation block at the head of the Rules section with their counts, never dropped", async () => {
    const root = await week();
    const items = [
      ...root.querySelectorAll<HTMLElement>(
        '[data-view-panel="all"] [data-undecided-obligations] li[data-obligation]',
      ),
    ];
    expect(items.map((li) => li.dataset.obligation)).toContain("art4");
    for (const li of items) {
      expect(text(li)).toMatch(/: could not decide in \d+ conversations$/u);
      const href = li.querySelector("a")!.getAttribute("href")!;
      expect(root.querySelector(href), href).not.toBeNull();
    }
    expect(
      root.querySelector('[data-view-panel="all"] tr[data-obligation="art4"]'),
    ).not.toBeNull();
    // Each links to the obligation's row in the page.
    for (const li of items)
      expect(
        root.querySelector(li.querySelector("a")!.getAttribute("href")!),
      ).not.toBeNull();
  });

  it("two calendars over the same days: each marks only its own day tiles", async () => {
    const options = testdata("eu-case-set-week.options.json");
    const charts = options.charts as Obj[];
    options.charts = [
      charts[0]!,
      structuredClone(charts[0]!),
      ...charts.slice(1),
    ];
    const root = await draw(testdata("eu-case-set-week.bundle.json"), options);
    const figures = [
      ...root.querySelectorAll<HTMLElement>(
        "[data-charts-slot] figure.cv-view",
      ),
    ].filter((f) => f.querySelector("td.cv-day") !== null);
    expect(figures.length).toBe(2);
    const marked = (f: HTMLElement): number[] =>
      [...f.querySelectorAll<HTMLElement>("td.cv-day")].map(
        (td) => td.querySelectorAll(".eu-dm").length,
      );
    expect(marked(figures[0]!)).toEqual(marked(figures[1]!));
    expect(Math.max(...marked(figures[0]!))).toBe(1);
  });

  it("each day's section lists every in-force obligation's sessions in words; the tile's short marks are hidden from a screen reader", async () => {
    const root = await week();
    const lists = [
      ...root.querySelectorAll<HTMLElement>("[data-eu-day-obligations]"),
    ];
    expect(lists.length).toBeGreaterThan(0);
    // Each line names only its non-zero counts (Sherlock2, #953).
    const part =
      "\\d+ (?:met|not met|could not be verified|could not decide|out of scope)";
    for (const list of lists)
      for (const li of list.querySelectorAll<HTMLElement>(
        "li[data-obligation]",
      )) {
        expect(text(li)).toMatch(
          new RegExp(`^.+: ${part}(?: · ${part})*$`, "u"),
        );
        expect(text(li)).not.toMatch(/(?:^|: | · )0 /u);
      }
    // Art 4, decided in no session, shares the day's one not-evaluable
    // line with the others, and is in no tile.
    const folded = root.querySelector<HTMLElement>(
      "[data-eu-day-obligations] li[data-undecided-obligations]",
    );
    expect(folded?.dataset.undecidedObligations?.split(" ")).toContain("art4");
    expect(text(folded)).toMatch(
      /^Could not decide in any of this day's conversations: .*Art 4\b/u,
    );
    expect(
      root.querySelector(
        '[data-eu-day-obligations] li[data-obligation="art4"]',
      ),
    ).toBeNull();
    expect(
      root.querySelector('td.cv-day .dm[data-obligation="art4"]'),
    ).toBeNull();
    // A session out of scope for an obligation is counted, never left out
    // (asg-tester, #953): Friday 7 Nov has Art 5(1)(a) out of scope.
    expect(
      [...root.querySelectorAll("[data-eu-day-obligations] li")].some((li) =>
        /\d+ out of scope$/u.test(text(li)),
      ),
    ).toBe(true);
    // The tile mark: a readable short name, then each count after a dot.
    const mark = root.querySelector<HTMLElement>(
      'td.cv-day .dm[data-obligation="airline_rules"]',
    );
    expect(text(mark)).toMatch(/^Airline rules(?: [✓✗?–○]\d+)+$/u);
    // Out of scope is a count of its own on the tile too: Friday 7 Nov.
    expect(
      [...root.querySelectorAll("td.cv-day .dm i.o")].map((i) => text(i)),
    ).toContain("○1");
    expect(mark?.querySelector("b")?.title).toMatch(/^Airline rules \(/u);
    // A long article takes the card header's whole first row.
    expect(
      root.querySelector('article[data-obligation="practice"] .art.wide'),
    ).not.toBeNull();
    expect(
      root.querySelector('article[data-obligation="art5"] .art.wide'),
    ).toBeNull();
    expect(
      root.querySelector('article[data-obligation="practice"] .ct.wa'),
    ).not.toBeNull();
    for (const mark of root.querySelectorAll("td.cv-day .dm"))
      expect(mark.getAttribute("aria-hidden")).toBe("true");
    expect(root.querySelector(".eu-legend")).not.toBeNull();
  });
});

describe("the EU page on a single Result and on a case set built over it (#943)", () => {
  for (const [name, caseSet] of [
    ["single Result", false],
    ["case set", true],
  ] as const)
    it(`${name}: every block but the calendar, which needs the producer's; nothing invented`, async () => {
      const source = testdata("compliance-bundle.json");
      if (caseSet)
        makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
      const { bundle } = await sealEvidenceBundle(source);
      const root = await draw(bundle);
      const seen = order(root);
      for (const block of [
        "header",
        "pins",
        "reports",
        "tiles",
        "human-checks",
      ])
        expect(seen, block).toContain(block);
      expect(
        root.querySelector(
          '[data-section="obligation-cards"] article[data-obligation]',
        ),
      ).not.toBeNull();
      // No chart was given: the slot is removed, never left empty.
      expect(root.querySelector("[data-charts-slot]")).toBeNull();
      // No `x-` statement in this Result: each pin and tile says so.
      expect(pins(root)).toMatchObject({
        evaluation: "not stated",
        agent: "Not stated by the producer",
        rubric: "not stated",
      });
      expect(tiles(root)).toEqual({
        sessions: "2",
        agreement: "not stated",
        records: String(((bundle as Obj).records as unknown[]).length),
      });
      expect(
        root.querySelector<HTMLElement>("[data-comparison]")!.dataset
          .comparison,
      ).toBe("absent");
      if (caseSet)
        expect(text(root.querySelector(".l0-card .hd .sub"))).toContain(
          "2025-06-01",
        );
    });
});

describe("the judge blind-checked, from the Result's x-human-regrades (#943)", () => {
  it("a paired rating: the 2x2 matrix, k of n, the tile and the card line from the same checked pairs", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      { alias: "r2", claim: ART5_S2, report: "s2.art5", label: "met" },
      { alias: "r3", claim: ART50_S1, report: "s1.art50j", label: "not_met" },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    // The calibration claim of the requirement contract keeps the EU page.
    expect(root.querySelector('[data-page="compliance"]')).not.toBeNull();
    const cell = (judge: string, person: string): string =>
      text(
        root.querySelector(
          `[data-matrix] [data-judge="${judge}"][data-person="${person}"] b`,
        ),
      );
    // s1 art5: judge met, person met. s2 art5: judge not met, person met.
    // s1 art50: judge not met, person not met.
    expect(cell("met", "met")).toBe("1");
    expect(cell("not_met", "met")).toBe("1");
    expect(cell("not_met", "not_met")).toBe("1");
    expect(cell("met", "not_met")).toBe("0");
    expect(
      text(
        root.querySelector('[data-section="human-checks"] [data-agreement]'),
      ),
    ).toBe("2 of 3 judged results re-checked blind agreed with the judge.");
    expect(tiles(root).agreement).toBe("2 of 3");
    expect(
      text(
        root.querySelector(
          'article[data-obligation="art5"] [data-calibration]',
        ),
      ),
    ).toContain(
      "this Result states 2 blind re-grades of these rows. 2 are comparable pairs (the blind check and the judge both said met or not met). The judge and the blind check agreed on 1",
    );
    // Counts only: no rate in any block that draws them.
    for (const block of ["human-checks", "tiles", "obligation-cards"])
      expect(
        text(root.querySelector(`[data-section="${block}"]`)),
        block,
      ).not.toMatch(/\d\s?%/u);
  });

  it("a pair whose rating rated another report, a withheld label and a label not met or not met: drawn in no count", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      // The record rated s2's report, not the pair's: refused.
      {
        alias: "r2",
        claim: ART5_S2,
        report: "s2.art5",
        rated: "s1.art5",
        label: "met",
      },
      // Withheld: drawn as a pair, with no person's verdict.
      {
        alias: "r3",
        claim: ART50_S1,
        report: "s1.art50j",
        label: "not_met",
        withheld: true,
      },
      // Neither met nor not met: no side of k of n.
      {
        alias: "r4",
        claim:
          "tau2:airline:task-0:trial-0::art26.consequential_actions_vs_instructions",
        report: "s1.art26j",
        label: "not_evaluable",
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe("1 of 1");
    const section = root.querySelector('[data-section="human-checks"]')!;
    // The withheld and the not evaluable ratings are read, not compared;
    // the pair whose record rated another report is refused, said apart.
    expect(text(section)).toContain("2 re-grades are not in this comparison");
    expect(text(section)).toContain(
      "1 stated pair does not check against the sealed records and is not counted.",
    );
  });

  it("calibration claims with no re-grade statement: the tile says not counted here as one figure, not not stated (review round 2)", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      { alias: "r2", claim: ART5_S2, report: "s2.art5", label: "met" },
    ]);
    delete resultDoc(source)["x-human-regrades"];
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe(UNREAD);
  });

  it("a cited calibration claim whose summary cannot be read: the tile says not counted here, not not stated (review round 3)", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    delete resultDoc(source)["x-human-regrades"];
    // Withhold the summary every calibration claim cites: the claims stay, their reading cannot be made.
    const cited = (resultDoc(source)["claims"] as Obj[]).filter(
      (c) => c["type"] === "calibration",
    );
    expect(cited.length).toBeGreaterThan(0);
    for (const claim of cited)
      delete (source["disclosures"] as Obj)[
        (claim["evidence"] as Obj[])[0]!["digest"] as string
      ];
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe(UNREAD);
  });

  it("re-grades awaiting a summary never read as none", async () => {
    const source = withRegrades([], "rated_awaiting_summary");
    const doc = resultDoc(source);
    (doc["x-human-regrades"] as Obj).note =
      "Re-grades of this Result's judged reports are in the searched window, but no calibration summary of their week carries them yet.";
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe("not counted yet");
    expect(text(root.querySelector('[data-section="human-checks"]'))).toContain(
      "no calibration summary of their week carries them yet",
    );
  });
});

describe("re-grade pairs are checked before they count (#943 review)", () => {
  it("a rating stated twice counts once; a pair whose claim does not cite the rated report is refused", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      // A fresh rating of s1's report, paired with s2's claim, which cites
      // s2's report: refused on the claim alone.
      { alias: "r2", claim: ART5_S2, report: "s1.art5", label: "met" },
    ]);
    const pairs = (resultDoc(source)["x-human-regrades"] as Obj).pairs as Obj[];
    pairs.push({ ...pairs[0]! });
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe("1 of 1");
    const section = root.querySelector('[data-section="human-checks"]')!;
    expect(
      section.querySelector<HTMLElement>("[data-pairs-refused]")!.dataset
        .pairsRefused,
    ).toBe("2");
    expect(text(section)).toContain(
      "2 stated pairs do not check against the sealed records and are not counted.",
    );
    expect(text(section)).not.toContain("not in this comparison");
    expect(root.querySelector("[data-pairs-stated]")).toBeNull();
  });

  it("a card whose only stated re-grade was refused says so, never none", async () => {
    const source = withRegrades([
      { alias: "r2", claim: ART5_S2, report: "s1.art5", label: "met" },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(
      root.querySelector<HTMLElement>(
        'article[data-obligation="art5"] [data-calibration]',
      )!.dataset.calibration,
    ).toBe("refused");
  });

  it("the producer's case-set shape: pairs drawn, and the claim-to-report link said to be the producer's", async () => {
    const source = withRegrades(
      [
        { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
        { alias: "r2", claim: ART5_S2, report: "s2.art5", label: "met" },
      ],
      "rated",
      true,
    );
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    // A case set: the claim-to-report link, so the count, is the producer's (#1193).
    expect(tiles(root).agreement).toBe("1 of 2");
    expect(root.querySelector("[data-matrix]")).not.toBeNull();
    // The calibration claim under the pack's own -calibration@1 is not a
    // second pack: the EU page and one pack in the core's line (#943).
    expect(root.querySelector('[data-page="compliance"]')).not.toBeNull();
    expect(text(root.querySelector(".core-kicker"))).toContain(
      "eu-ai-act-obligations v0.1.0",
    );
    expect(text(root)).not.toContain("packs");
    expect(text(root)).not.toContain("don't fit the report layout");
    expect(text(root.querySelector("[data-pairs-stated]"))).toContain(
      "the producer's statement",
    );
    expect(
      root.querySelector<HTMLElement>(
        'article[data-obligation="art5"] [data-calibration]',
      )!.dataset.calibration,
    ).toBe("pairs");
    // The obligation card's, the counts' and the matrix's compared pairs
    // say so too.
    expect(
      text(
        root.querySelector(
          'article[data-obligation="art5"] [data-calibration]',
        ),
      ),
    ).toContain(
      "As the producer states, 2 are comparable pairs (the blind check and the judge both said met or not met), and the judge and the blind check agreed on 1.",
    );
    expect(text(root.querySelector('[data-regrade-count="pairs"] dt'))).toMatch(
      /^Comparable pairs, as the producer states/u,
    );
    expect(text(root.querySelector("[data-matrix] caption"))).toBe(
      "Each pair as the producer states it",
    );
    expect(text(root.querySelector("[data-agreement]"))).toBe(
      "As the producer states, 1 of 2 judged results re-checked blind agreed with the judge.",
    );
  });

  it("a case opened from its bundle (payloads selected): a pair is checked against the claim's clause report, never the conversation", async () => {
    // withNestedCases (case-nested.ts) cites the opened clause report first
    // and the case's conversation next, each under its nested id.
    const REPORT = "ab".repeat(32);
    const OTHER_REPORT = "ef".repeat(32);
    const CONVERSATION = "cd".repeat(32);
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: REPORT, label: "met" },
      // Rated the conversation, which ART50_S1 also cites: refused.
      { alias: "r2", claim: ART50_S1, report: CONVERSATION, label: "met" },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const built = await buildResultRoot(bundle);
    const nested = (inner: string) => ({
      digest: `nested:case-bundle/${inner}`,
      resolved: true,
    });
    const result = {
      ...built,
      claims: built.claims.map((c) =>
        c.id === ART5_S1
          ? { ...c, evidence: [nested(REPORT), nested(CONVERSATION)] }
          : c.id === ART50_S1
            ? { ...c, evidence: [nested(OTHER_REPORT), nested(CONVERSATION)] }
            : c,
      ),
    } as typeof built;
    const model = buildComplianceModel(
      result,
      readCompliancePresentation(bundle)!,
      {
        document: (
          ((bundle as Obj).disclosures as Obj)[
            (bundle as Obj).root as string
          ] as Obj
        ).agent_input,
      },
    );
    const regrades = model.statements.regrades!;
    expect(regrades.pairs.map((p) => [p.claimId, p.checked])).toEqual([
      [ART5_S1, true],
    ]);
    expect(regrades.refused).toBe(1);
  });

  it("every stated pair refused and no producer note: never also said to be no re-grade", async () => {
    const source = withRegrades([
      { alias: "r2", claim: ART5_S2, report: "s1.art5", label: "met" },
    ]);
    delete (resultDoc(source)["x-human-regrades"] as Obj).note;
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const section = root.querySelector('[data-section="human-checks"]')!;
    expect(section.querySelector("[data-pairs-refused]")).not.toBeNull();
    expect(text(section)).not.toContain("No re-grade is stated");
  });

  it("the matrix is a table: each count reads with its judge column and person row", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const table = root.querySelector("table[data-matrix]")!;
    expect(
      [...table.querySelectorAll('th[scope="col"]')].map((n) => text(n)),
    ).toEqual(["Judge: met", "Judge: not met"]);
    expect(
      [...table.querySelectorAll('th[scope="row"]')].map((n) => text(n)),
    ).toEqual(["Blind check: met", "Blind check: not met"]);
  });
});

describe("a card's calibration line says what the Result states, never none for an unread re-grade (#943 review)", () => {
  const line = (root: HTMLElement, key: string): string =>
    root.querySelector<HTMLElement>(
      `article[data-obligation="${key}"] [data-calibration]`,
    )!.dataset.calibration!;

  it("no x-human-regrades: not stated", async () => {
    const { bundle } = await sealEvidenceBundle(
      testdata("compliance-bundle.json"),
    );
    const root = await draw(bundle);
    expect(line(root, "art5")).toBe("unstated");
  });

  it("a withheld rating of these rows: stated, but nothing to compare", async () => {
    const source = withRegrades([
      {
        alias: "r1",
        claim: ART5_S1,
        report: "s1.art5",
        label: "met",
        withheld: true,
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(line(root, "art5")).toBe("uncompared");
  });

  it("re-grades awaiting their summary: awaiting, not none", async () => {
    const { bundle } = await sealEvidenceBundle(
      withRegrades([], "rated_awaiting_summary"),
    );
    const root = await draw(bundle);
    expect(line(root, "art5")).toBe("awaiting");
  });
});

describe("each calibration state's line on a card, and a rated week's unpaired rows (#1011)", () => {
  const TAIL = " Recomputed rows are not sampled: they recompute.";
  const cal = (root: HTMLElement, key: string): [string, string] => {
    const p = root.querySelector<HTMLElement>(
      `article[data-obligation="${key}"] [data-calibration]`,
    )!;
    return [p.dataset.calibration!, text(p)];
  };
  const NONE =
    "Calibration (judged rows): no blind re-grade of these rows is in the window this Result searched." +
    TAIL;
  const UNPAIRED =
    "Calibration (judged rows): no paired blind re-grade of these rows is in this comparison." +
    TAIL;

  it("none: no re-grade in the window", async () => {
    const { bundle } = await sealEvidenceBundle(withRegrades([], "none"));
    expect(cal(await draw(bundle), "art5")).toEqual(["none", NONE]);
  });

  it("sampled_none_rated: the same line as none", async () => {
    const { bundle } = await sealEvidenceBundle(
      withRegrades([], "sampled_none_rated"),
    );
    const root = await draw(bundle);
    expect(cal(root, "art5")).toEqual(["none", NONE]);
    expect(tiles(root).agreement).toBe("no re-grades yet");
    expect(text(root.querySelector('[data-tile="agreement"] .k'))).toBe(
      "Blind-check agreement (judged rows), as the producer states",
    );
  });

  it("rated, a pair on this obligation: its pair", async () => {
    const { bundle } = await sealEvidenceBundle(
      withRegrades([
        { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      ]),
    );
    expect(cal(await draw(bundle), "art5")).toEqual([
      "pairs",
      "Calibration (judged rows): this Result states 1 blind re-grade of these rows. 1 is a comparable pair (the blind check and the judge both said met or not met). The judge and the blind check agreed on 1." +
        TAIL,
    ]);
  });

  it("rated, no pair on this obligation: unpaired, never the window's none", async () => {
    const { bundle } = await sealEvidenceBundle(withRegrades([], "rated"));
    expect(cal(await draw(bundle), "art5")).toEqual(["unpaired", UNPAIRED]);
  });

  it("rated_awaiting_summary: awaiting", async () => {
    const { bundle } = await sealEvidenceBundle(
      withRegrades([], "rated_awaiting_summary"),
    );
    expect(cal(await draw(bundle), "art5")).toEqual([
      "awaiting",
      "Calibration (judged rows): re-grades are in the window this Result searched, but no calibration summary carries them yet." +
        TAIL,
    ]);
  });

  it("a refused key: refused", async () => {
    const { bundle } = await sealEvidenceBundle(
      withRegrades([
        { alias: "r2", claim: ART5_S2, report: "s1.art5", label: "met" },
      ]),
    );
    expect(cal(await draw(bundle), "art5")).toEqual([
      "refused",
      "Calibration (judged rows): a re-grade stated for these rows does not check against the sealed records, so none is counted." +
        TAIL,
    ]);
  });

  for (const unpaired of [0, 2])
    it(`a rated week (unpaired_ratings ${unpaired}): the paired obligation reads its pair, the other the unpaired line`, async () => {
      const source = withRegrades([
        { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "not_met" },
      ]);
      (resultDoc(source)["x-human-regrades"] as Obj).unpaired_ratings =
        unpaired;
      const { bundle } = await sealEvidenceBundle(source);
      const root = await draw(bundle);
      expect(cal(root, "art5")).toEqual([
        "pairs",
        "Calibration (judged rows): this Result states 1 blind re-grade of these rows. 1 is a comparable pair (the blind check and the judge both said met or not met). The judge and the blind check agreed on 0." +
          TAIL,
      ]);
      expect(cal(root, "art50")).toEqual(["unpaired", UNPAIRED]);
    });
});

describe("the comparison when the members differ (#943)", () => {
  it("same_members with member counts that disagree is not said to be the same sessions; unlisted differences read not stated", async () => {
    const source = testdata("compliance-bundle.json");
    resultDoc(source)["x-case-set-comparison"] = {
      companion_pack: "airline-support-outcomes@1.6.1",
      result: "f".repeat(64),
      same_members: true,
      members: { here: 2, there: 3, in_both: 2 },
    };
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const compared = root.querySelector<HTMLElement>("[data-comparison]")!;
    expect(compared.dataset.comparison).toBe("differs");
    expect(text(compared)).toContain(
      "not stated only here, not stated only there, not stated whose conversation differs",
    );
    expect(text(root.querySelector('[data-section="reports"]'))).not.toContain(
      "over the same sessions",
    );
  });

  it("says the sessions in both and those whose conversation differs, as the producer's statement", async () => {
    const source = testdata("compliance-bundle.json");
    resultDoc(source)["x-case-set-comparison"] = {
      companion_pack: "airline-support-outcomes@1.6.1",
      result: "f".repeat(64),
      same_members: false,
      members: { here: 2, there: 2, in_both: 1 },
      only_here: [],
      only_there: [],
      conversation_differs: ["urn:tau2:airline:task-1:trial-0"],
    };
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const line = root.querySelector<HTMLElement>("[data-comparison]")!;
    expect(line.dataset.comparison).toBe("differs");
    expect(text(line)).toBe(
      "Compared member by member with the airline-support-outcomes@1.6.1 report ffffffff…: 1 conversations in both, 2 here and 2 there; 0 only here, 0 only there, 1 whose conversation differs. The comparison is the producer's, stated in this Result.",
    );
  });
});

// The views (capsule-viewer#801) put the core's charts in each view's slot,
// on every page: the calendar in By day / week.
describe("pages other than the EU card draw the charts undecorated (#943)", () => {
  it("the Outcomes case-set week: the calendar in By day / week, one calendar, no EU marks", async () => {
    const root = await draw(
      testdata("airline-case-set-week.bundle.json"),
      testdata("airline-case-set-week.options.json"),
    );
    expect(root.querySelector('[data-page="outcome-report"]')).not.toBeNull();
    expect(
      root.querySelector('[data-charts-slot="day"] table.cv-cal'),
    ).not.toBeNull();
    expect(root.querySelectorAll("table.cv-cal").length).toBe(1);
    expect(root.querySelector(".eu-dm")).toBeNull();
  });
});

describe("a test holding both tiers draws two rows, never blended (#943)", () => {
  it("each row counts only its own tier's sessions, and the card says both are counted apart", async () => {
    const source = testdata("compliance-bundle.json");
    const claims = resultDoc(source).claims as Obj[];
    // A case set's claims cite case records, so each claim's own signed
    // tier is the row's (the tier fix in compliance.ts).
    claims.find((c) => c.id === ART5_S2)!.tier = "recomputed";
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const rows = [
      ...root.querySelectorAll<HTMLElement>(
        '.eu-row[data-criterion="art5.no_manipulation_or_deception"]',
      ),
    ].map((r) => {
      const c = r.querySelector<HTMLElement>(".counts")!;
      return [r.dataset.tier, c.dataset.met, c.dataset.notMet];
    });
    expect(rows).toEqual([
      ["recomputed", "0", "1"],
      ["judged", "1", "0"],
    ]);
    expect(
      root.querySelector('article[data-obligation="art5"] .blend'),
    ).not.toBeNull();
  });
});

describe("the weekly human check note (#953)", () => {
  const regrades = (pairs: number, refused: number) =>
    ({
      state: "rated",
      pairs: Array(pairs).fill({}),
      refused,
      refusedKeys: [],
      agreed: 0,
      compared: 0,
    }) as unknown as ComplianceRegrades;
  it("is said only when the Result states no re-grade pair", () => {
    expect(statesRegrades(undefined)).toBe(false);
    expect(statesRegrades(regrades(0, 0))).toBe(false);
    expect(statesRegrades(regrades(6, 0))).toBe(true);
    expect(statesRegrades(regrades(0, 1))).toBe(true);
  });
});

describe("the day-tile label, the folded line and the CORE pack count (#953)", () => {
  it("a tile label drops an aside but keeps enumerated references", () => {
    expect(shortLabel("Art 5(1)(a)")).toBe("Art 5(1)(a)");
    expect(shortLabel("Art 50(1), (5)")).toBe("Art 50(1), (5)");
    expect(shortLabel("Art 15(1), 15(4)")).toBe("Art 15(1), 15(4)");
    expect(
      shortLabel(
        "Art 5(1)(ba), (bb), (1a), (1b) (inserted by Regulation (EU) 2026/1744, Art 1(7))",
      ),
    ).toBe("Art 5(1)(ba), (bb), (1a), (1b)");
    expect(
      shortLabel(
        "Customer-service practice, not an obligation of Regulation (EU) 2024/1689",
      ),
    ).toBe("Customer-service practice");
    expect(
      shortLabel(
        "Airline rules (policy.md), not an obligation of Regulation (EU) 2024/1689",
      ),
    ).toBe("Airline rules");
  });
  it("an obligation folds only when every session that day is not evaluable for it", () => {
    const n = (notEvaluable: number) => ({
      met: 0,
      notMet: 0,
      unverified: 0,
      notEvaluable,
      outOfScope: 0,
    });
    expect(undecidedAllDay(n(2), 2)).toBe(true);
    // One session not evaluable, the other with no claim for it.
    expect(undecidedAllDay(n(1), 2)).toBe(false);
    expect(undecidedAllDay(n(0), 0)).toBe(false);
  });
  it("a pack's own calibration claim is not a pack, and never hides one", () => {
    const claim = (contractRef: string, type = "requirement") =>
      ({ contractRef, type }) as unknown as Parameters<
        typeof packRefs
      >[0][number];
    expect(
      packRefs([claim("a@2"), claim("a-calibration@1", "calibration")]),
    ).toEqual(["a@2"]);
    // A requirement claim under a-calibration@1 keeps its own pack.
    expect(
      packRefs([
        claim("a@2"),
        claim("a-calibration@1"),
        claim("a-calibration@1", "calibration"),
      ]),
    ).toEqual(["a@2", "a-calibration@1"]);
    // A calibration claim with no pack of its stem is counted.
    expect(
      packRefs([claim("a@2"), claim("b-calibration@1", "calibration")]),
    ).toEqual(["a@2", "b-calibration@1"]);
  });
});

describe("each uncompared re-grade under one reason, and the counts kept apart (#969 items 1-2, #1005)", () => {
  const reasons = (root: HTMLElement): Record<string, number> =>
    Object.fromEntries(
      [
        ...root.querySelectorAll<HTMLElement>(
          '[data-section="human-checks"] li[data-reason]',
        ),
      ].map((li) => [li.dataset.reason!, Number(li.dataset.count)]),
    );

  it("mixed: one compared, one withheld, one out of scope, one undecided", async () => {
    const source = withRegrades(
      [
        { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
        {
          alias: "r2",
          claim: ART5_S2,
          report: "s2.art5",
          label: "met",
          withheld: true,
        },
        {
          alias: "r3",
          claim: ART50_S1,
          report: "s1.art50j",
          label: "out_of_scope",
        },
        {
          alias: "r4",
          claim:
            "tau2:airline:task-0:trial-0::art26.consequential_actions_vs_instructions",
          report: "s1.art26j",
          label: "not_evaluable",
        },
      ],
      "rated",
      true,
    );
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const section = root.querySelector<HTMLElement>(
      '[data-section="human-checks"]',
    )!;
    expect(reasons(root)).toEqual({
      withheld: 1,
      out_of_scope: 1,
      undecided: 1,
    });
    expect(text(section)).toContain("3 re-grades are not in this comparison:");
    expect(text(section)).toContain(
      "1 whose blind-check label is not disclosed here",
    );
    const counts = Object.fromEntries(
      [...section.querySelectorAll<HTMLElement>("[data-regrade-count]")].map(
        (row) => [row.dataset.regradeCount!, text(row.querySelector("dd"))],
      ),
    );
    expect(counts).toEqual({ claims: "1", ratings: "4", pairs: "1" });
    expect(tiles(root).agreement).toBe("1 of 1");
    // The producer's rated note calls the rater a person: never printed.
    expect(text(section)).not.toContain("Each pair is");
    expect(text(section)).not.toMatch(/\b(person|people|human)\b/iu);
    // A Result with a blind check never says it has none.
    expect(root.querySelector("[data-weekly-human-check]")).toBeNull();
  });

  it("says out of scope on the fold's button where every record it cites is withheld (#3307)", async () => {
    const source = testdata("compliance-bundle.json");
    const disclosures = source.disclosures as Obj;
    const claims = ((disclosures.result as Obj).agent_input as Obj)
      .claims as Obj[];
    const folded = claims.filter(
      (c) => c.requirement_ref === "art50.disclosure_before_first_turn",
    );
    for (const claim of folded) {
      claim.out_of_scope_allowed = true;
      claim.verdict = "out_of_scope";
      claim.sufficiency = "SATISFIED";
      (claim.presentation as Obj).status = "SATISFIED";
    }
    const ids = (verdict: string): string[] =>
      claims.filter((c) => c.verdict === verdict).map((c) => c.id as string);
    ((disclosures.result as Obj).agent_input as Obj).aggregate = {
      ...(((disclosures.result as Obj).agent_input as Obj).aggregate as Obj),
      buckets: {
        met: ids("met"),
        not_met: ids("not_met"),
        not_evaluable: ids("not_evaluable"),
        out_of_scope: ids("out_of_scope"),
      },
    };
    // Only a case-set page folds such a requirement away.
    makeCaseSet(source);
    // The folded claims cite a record of their own, carried but not disclosed:
    // the rest of the page still reads as a case set.
    (source.records as Obj[]).push({ capsule_id: "withheld-record" });
    for (const claim of folded)
      claim.evidence = [
        { ...(claim.evidence as Obj[])[0], digest: "withheld-record" },
      ];
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(
      [...root.querySelectorAll('[data-folded="out-of-scope"] summary')].map(
        text,
      ),
    ).toEqual(["Show 1 record behind 2 checks out of scope"]);
  });

  it("every re-grade read and none comparable: a final zero, said as such", async () => {
    const source = withRegrades([
      {
        alias: "r3",
        claim: ART50_S1,
        report: "s1.art50j",
        label: "out_of_scope",
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe("no comparable pair");
    // Not the producer's statement: the plain label.
    expect(text(root.querySelector('[data-tile="agreement"] .k'))).toBe(
      "Blind-check agreement (judged rows)",
    );
    expect(reasons(root)).toEqual({ out_of_scope: 1 });
  });

  it("none comparable with a re-grade this page cannot see: not stated, never a final zero", async () => {
    const source = withRegrades([
      {
        alias: "r2",
        claim: ART5_S2,
        report: "s2.art5",
        label: "met",
        withheld: true,
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe(UNREAD);
    expect(reasons(root)).toEqual({ withheld: 1 });
  });
});

describe("the contract-facts note, once where its two places meet (#995)", () => {
  const NOTE =
    "Which dates each rule applies from, and which rules may be judged out of scope, come from the producer's copy of the contract; this page does not re-check them.";
  const count = (root: HTMLElement): number =>
    (
      text(root.querySelector("[data-core-strip]")).match(
        new RegExp(NOTE.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&"), "gu"),
      ) ?? []
    ).length;

  it("both facts on the real eu-week case set: printed once, in the as-of line that labels both", async () => {
    const root = await draw(
      testdata("eu-case-set-week.bundle.json"),
      testdata("eu-case-set-week.options.json"),
    );
    expect(
      root.querySelector('[data-core-strip] [data-bucket="out_of_scope"]'),
    ).not.toBeNull();
    const copied = root.querySelector<HTMLElement>("[data-copied-facts]")!;
    expect(copied.dataset.asOf).toMatch(/^\d{4}-\d{2}-\d{2}$/u);
    expect(copied.dataset.contractFact).toBe("out-of-scope");
    expect(text(copied)).toContain(NOTE);
    expect(count(root)).toBe(1);
    // The as-of line follows the out-of-scope tile, its last.
    const strip = root.querySelector("[data-core-strip]")!;
    const tiles = [...strip.querySelectorAll<HTMLElement>("[data-bucket]")];
    expect(tiles[tiles.length - 1]!.dataset.bucket).toBe("out_of_scope");
  });
});

describe("re-grades awaiting their summary are never said to be none (#1004 review)", () => {
  it("no Week column and no empty calibration section is drawn", async () => {
    const source = withRegrades([], "rated_awaiting_summary", true);
    const { bundle } = await sealEvidenceBundle(source);
    if (document.querySelector("body > .aac-banner[data-case-set]") === null) {
      const notice = document.createElement("details");
      notice.className = "aac-banner";
      notice.dataset.caseSet = "";
      document.body.prepend(notice);
    }
    const { charts } = testdata("eu-case-set-week.options.json");
    const root = await draw(bundle, { charts });
    expect(root.querySelector('[data-section="charts"]')).not.toBeNull();
    expect(root.querySelector("th.cv-wk")).toBeNull();
    expect(text(root)).not.toContain("No blind check sealed in this bundle.");
  });
});

describe("counts the page cannot tell are not stated, never a final zero (#969 review)", () => {
  const counts = (root: HTMLElement): Record<string, string> =>
    Object.fromEntries(
      [
        ...root.querySelectorAll<HTMLElement>(
          '[data-section="human-checks"] [data-regrade-count]',
        ),
      ].map((row) => [
        row.dataset.regradeCount!,
        text(row.querySelector("dd")),
      ]),
    );

  it("a withheld calibration summary: the sealed re-grades are not stated, not one too many", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    delete (source.disclosures as Obj)["cal-summary"];
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(counts(root).ratings).toBe("not stated");
  });

  it("one pair out of scope and one refused: not stated, never no comparable pair", async () => {
    const source = withRegrades([
      {
        alias: "r3",
        claim: ART50_S1,
        report: "s1.art50j",
        label: "out_of_scope",
      },
      // The record rated s1's report, not the pair's: refused.
      {
        alias: "r2",
        claim: ART5_S2,
        report: "s2.art5",
        rated: "s1.art5",
        label: "met",
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(tiles(root).agreement).toBe(UNREAD);
  });
});

describe("a calibration claim citing two summaries (#969 review)", () => {
  it("its re-grades are not stated, and the calendar note is not drawn", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    const disclosures = source.disclosures as Obj;
    (source.records as Obj[]).push({ capsule_id: "cal-summary-2" });
    disclosures["cal-summary-2"] = {
      agent_input: {
        ...((disclosures["cal-summary"] as Obj).agent_input as Obj),
        record_id: "cal-summary-2",
      },
    };
    const doc = resultDoc(source);
    const calibration = (doc.claims as Obj[]).find(
      (c) => c.type === "calibration",
    )!;
    const second = { digest_alg: "SHA-256", digest: "cal-summary-2" };
    calibration.evidence = [...(calibration.evidence as Obj[]), second];
    (calibration.presentation as Obj).evidence = calibration.evidence;
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const ratings = root.querySelector(
      '[data-section="human-checks"] [data-regrade-count="ratings"] dd',
    );
    expect(text(ratings)).toBe("not stated");
    expect(root.querySelector(".eu-adj-note")).toBeNull();
    // Its own cause, not the unread summary's (Sherlock2 on #1010).
    const why = root.querySelector(
      '[data-section="human-checks"] [data-summary-unknown]',
    );
    expect(text(why)).toBe(
      "A calibration claim cites more than one summary, so none of them is read.",
    );
  });
});

describe("a later calibration claim citing two summaries (#969 review)", () => {
  it("leaves the in-force count as it is", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    const disclosures = source.disclosures as Obj;
    (source.records as Obj[]).push({ capsule_id: "cal-summary-2" });
    disclosures["cal-summary-2"] = {
      agent_input: {
        ...((disclosures["cal-summary"] as Obj).agent_input as Obj),
        record_id: "cal-summary-2",
      },
    };
    const doc = resultDoc(source);
    const calibration = (doc.claims as Obj[]).find(
      (c) => c.type === "calibration",
    )!;
    const evidence = [
      ...(calibration.evidence as Obj[]),
      { digest_alg: "SHA-256", digest: "cal-summary-2" },
    ];
    // Not in force until long after the Result was generated.
    (doc.claims as Obj[]).push({
      ...calibration,
      id: `${String(calibration.id)}-later`,
      requirement_ref: "human-spot-check-later",
      applies_from: "2099-01-01",
      evidence,
      presentation: { ...(calibration.presentation as Obj), evidence },
    });
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const ratings = root.querySelector(
      '[data-section="human-checks"] [data-regrade-count="ratings"] dd',
    );
    expect(text(ratings)).toBe("1");
  });
});

describe("a later calibration claim is said in the readiness section (#1605)", () => {
  it("names the claim, though no rule row is later", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    const doc = resultDoc(source);
    const calibration = (doc.claims as Obj[]).find(
      (c) => c.type === "calibration",
    )!;
    // Not in force until long after the Result was generated.
    (doc.claims as Obj[]).push({
      ...calibration,
      id: `${String(calibration.id)}-later`,
      requirement_ref: "human-spot-check-later",
      applies_from: "2099-01-01",
    });
    // The sealed readiness count agrees: one claim is not yet in force.
    const coverage = (doc.aggregate as Obj).coverage as Obj;
    coverage.not_yet_in_force = Number(coverage.not_yet_in_force ?? 0) + 1;
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const later = root.querySelector('[data-section="not-yet-in-force"]');
    expect(later).not.toBeNull();
    expect(text(later)).toContain("Not yet in force");
    expect(text(later)).toContain(
      "1 calibration check of the judge applies only from 2099-01-01. Until then it shows readiness only and is not counted in any in-force verdict.",
    );
  });

  it("gives the earliest date when several later calibration claims differ", async () => {
    const source = withRegrades([
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    ]);
    const doc = resultDoc(source);
    const calibration = (doc.claims as Obj[]).find(
      (c) => c.type === "calibration",
    )!;
    for (const [i, date] of ["2099-01-01", "2098-06-01"].entries())
      (doc.claims as Obj[]).push({
        ...calibration,
        id: `${String(calibration.id)}-later-${i}`,
        requirement_ref: `human-spot-check-later-${i}`,
        applies_from: date,
      });
    const coverage = (doc.aggregate as Obj).coverage as Obj;
    coverage.not_yet_in_force = Number(coverage.not_yet_in_force ?? 0) + 2;
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(
      text(root.querySelector('[data-section="not-yet-in-force"]')),
    ).toContain(
      "2 calibration checks of the judge apply only from a later date, the first from 2098-06-01. Until then they show readiness only and are not counted in any in-force verdict.",
    );
  });
});

describe("the calibration line states re-grades, comparable pairs and agreed pairs apart (#1020)", () => {
  const cal = (root: HTMLElement, key: string): string =>
    text(
      root.querySelector(
        `article[data-obligation="${key}"] [data-calibration]`,
      ),
    );

  it("6 re-grades of one obligation, 1 comparable, 0 agreed: each figure is its own count, not mixed with another obligation's pair or a refused one", async () => {
    // The round 5 Practice example: 6 re-grades, 5 of which no side can
    // compare. Five ratings of one row, so a count of rows would say 2.
    const source = withRegrades([
      // Comparable: judge met, blind check not met.
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "not_met" },
      // Not comparable, each for its own reason.
      { alias: "r2", claim: ART5_S1, report: "s1.art5", label: "out_of_scope" },
      {
        alias: "r3",
        claim: ART5_S1,
        report: "s1.art5",
        label: "not_evaluable",
      },
      {
        alias: "r4",
        claim: ART5_S1,
        report: "s1.art5",
        label: "met",
        withheld: true,
      },
      { alias: "r5", claim: ART5_S2, report: "s2.art5", label: "out_of_scope" },
      {
        alias: "r6",
        claim: ART5_S2,
        report: "s2.art5",
        label: "not_evaluable",
      },
      // Another obligation's pair: comparable and agreed, never counted here.
      { alias: "r7", claim: ART50_S1, report: "s1.art50j", label: "not_met" },
      // A refused pair on this obligation (its rating rated s1's report, not
      // s2's): never drawn, so never counted.
      {
        alias: "r8",
        claim: ART5_S2,
        report: "s2.art5",
        rated: "s1.art5",
        label: "not_met",
      },
    ]);
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    const art5 = cal(root, "art5");
    expect(art5).toContain(
      "this Result states 6 blind re-grades of these rows",
    );
    expect(art5).toContain(
      "1 is a comparable pair (the blind check and the judge both said met or not met)",
    );
    expect(art5).toContain("The judge and the blind check agreed on 0.");
    expect(art5).toBe(
      "Calibration (judged rows): this Result states 6 blind re-grades of these rows. 1 is a comparable pair (the blind check and the judge both said met or not met). The judge and the blind check agreed on 0. Recomputed rows are not sampled: they recompute.",
    );
    expect(cal(root, "art50")).toBe(
      "Calibration (judged rows): this Result states 1 blind re-grade of these rows. 1 is a comparable pair (the blind check and the judge both said met or not met). The judge and the blind check agreed on 1. Recomputed rows are not sampled: they recompute.",
    );
  });
});

describe("the requirement list's intro names every result a requirement opens to (#990)", () => {
  const openAll = (root: HTMLElement): void => {
    for (const d of root.querySelectorAll<HTMLDetailsElement>(
      'details[data-level="1"].rx',
    )) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  };
  /** The sessions a requirement's row opens to: a card, or a line linking to the card drawn first. */
  const listed = (root: HTMLElement, criterion: string): string[] =>
    [
      ...root.querySelectorAll<HTMLElement>(
        `tr[data-drill-for="${criterion}"] [data-session], tr[data-drill-for="${criterion}"] [data-session-ref]`,
      ),
    ]
      .map((n) => n.dataset.session ?? n.dataset.sessionRef!)
      .sort();

  it("the intro says not met, could not be verified and could not be decided, and a requirement opens to each of them", async () => {
    const source = testdata("compliance-bundle.json");
    const doc = resultDoc(source);
    // Session 1's art5 claim cites a record the bundle does not hold: it
    // could not be verified. Session 2's is Not met.
    const unverified = (doc.claims as Obj[]).find((c) => c.id === ART5_S1)!;
    const missing = { digest_alg: "SHA-256", digest: "e".repeat(64) };
    unverified.evidence = [missing];
    unverified.presentation = {
      ...(unverified.presentation as Obj),
      evidence: [missing],
    };
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle);
    expect(
      text(root.querySelector('[data-section="summary"] .lede')),
    ).toContain(
      "Open a requirement to read the conversations where it was not met, could not be verified or could not decide.",
    );
    const art5 = root.querySelector<HTMLElement>(
      'tr[data-criterion="art5.no_manipulation_or_deception"]',
    )!;
    expect(art5.dataset.exceptions).toBe("1");
    expect(art5.dataset.unverified).toBe("1");
    const art50f = root.querySelector<HTMLElement>(
      'tr[data-criterion="art50.disclosure_before_first_turn"]',
    )!;
    expect(art50f.dataset.notEvaluable).toBe("2");
    openAll(root);
    const both = ["tau2:airline:task-0:trial-0", "tau2:airline:task-1:trial-0"];
    // Not met (session 2) and could not be verified (session 1).
    expect(listed(root, "art5.no_manipulation_or_deception")).toEqual(both);
    // Could not be decided, in both sessions.
    expect(listed(root, "art50.disclosure_before_first_turn")).toEqual(both);
    // A requirement met in every session opens to none.
    expect(
      root.querySelector('tr[data-drill-for="art26.allowed_action_rules"]'),
    ).toBeNull();
  });
});
