// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#905, #909: a calendar drawn over a case set. The page knows
// it is one from the `caseDays` setting evidencebook gives it (case-day.ts),
// handed to the view as the days the Result's cases fall on. There a day with
// no run row, no case and no counted row reads "No cases", not "Not run"; and
// rows all dated by their day's start lose the day table's Time column, with
// "Records are dated by day." in its place. Without case days every view is
// drawn as before: "Not run" still means a missing run row and a real 00:00
// still prints.
import { describe, expect, it } from "vitest";
import { checkView } from "../src/report-view.js";
import {
  renderView,
  settleCaseLinks,
  type CaseSetDays,
} from "../src/report-view-render.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import type { ChartDataset } from "../src/chart-spec.js";
import { CASE_TYPE, datasetOf, datasetPlan } from "./helpers/chart-fixtures.js";
import {
  ADJUDICATION_TYPE,
  VIEW_RECORD_TYPES,
  viewCharts,
  viewHeaders,
  viewSpecs,
} from "./helpers/view-fixtures.js";

type Obj = Record<string, unknown>;

const WINDOW = { from: "2026-09-01", to: "2026-09-30" };

async function datasetFor(headers: Obj[]): Promise<ChartDataset> {
  const plan = datasetPlan(
    headers.length,
    [{ field: "event_time_claim", ...WINDOW }],
    [],
    VIEW_RECORD_TYPES,
  );
  const { rows } = await datasetOf(plan, headers);
  return {
    plan,
    rows: rows.map((r) => ({
      seq: r.seq as number,
      recordType: r.record_type as string,
      digest: r.digest as string,
      header: r.header as Obj,
    })),
  };
}

/** The view book with every row dated `{day}T00:00:00Z`, as run_case_set.py dates a case set's rows; `except` keeps one row's clock time. */
function dayStartHeaders(except?: number): Obj[] {
  return viewHeaders().map((h, i) =>
    i === except
      ? h
      : {
          ...h,
          event_time_claim: `${(h.event_time_claim as string).slice(0, 10)}T00:00:00Z`,
        },
  );
}

/** The case days of the view book: every day with a case (all but the 29th). */
function caseDays(headers: Obj[]): CaseSetDays {
  return {
    days: new Set(
      headers
        .filter((h) => h.record_type === CASE_TYPE)
        .map((h) => (h.event_time_claim as string).slice(0, 10)),
    ),
  };
}

function cellsCalendar(headers: Obj[]): Obj {
  const c = viewCharts(headers);
  return {
    view: "calendar",
    lanes: [
      { id: "cases", role: "activity", chart: c.perDay(CASE_TYPE) },
      {
        id: "verdicts",
        role: "judgment",
        classes: {
          met: "good",
          not_met: "bad",
          out_of_scope: "open",
          not_yet_in_force: "open",
        },
        chart: c.keyedPerDay(CASE_TYPE, "verdict"),
      },
      {
        id: "rulings",
        role: "adjudication",
        classes: { upheld: "good", overturned: "bad" },
        chart: c.keyedPerDay(ADJUDICATION_TYPE, "ruling"),
      },
    ],
  };
}

async function draw(
  spec: Obj,
  headers: Obj[],
  cases?: CaseSetDays,
  informational = false,
): Promise<HTMLElement> {
  return renderView(
    checkView(spec, await datasetFor(headers)),
    0,
    "0".repeat(64),
    DEFAULT_WORDS.lines,
    cases,
    informational,
  );
}

const cell = (figure: HTMLElement, day: string): HTMLElement =>
  figure.querySelector<HTMLElement>(`td[data-day="${day}"]`)!;

const timeHeads = (figure: HTMLElement): number =>
  [...figure.querySelectorAll("th")].filter(
    (th) => th.textContent === "Time (UTC)",
  ).length;

describe("the calendar over a case set (#905)", () => {
  it("a day with no run, no case and no row reads None; a day that did not run but has a case still reads Not run", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(cell(figure, "2026-09-29").dataset.noCases).toBe("");
    expect(cell(figure, "2026-09-29").textContent).toContain("None");
    expect(cell(figure, "2026-09-29").textContent).not.toContain("Not run");
    // The 10th did not run and holds a case: still a missing run.
    expect(cell(figure, "2026-09-10").dataset.notRun).toBe("");
    expect(cell(figure, "2026-09-10").textContent).toContain("Not run");
  });

  it("the legend says a case with only informational rules is drawn as could not decide, only on a page whose contract marks a rule informational (#1044)", async () => {
    const headers = viewHeaders();
    const sentence =
      "A conversation where only informational rules applied is drawn as could not decide.";
    const plain = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(plain.querySelector("[data-informational-only]")).toBeNull();
    expect(plain.textContent).not.toContain(sentence);
    const tiered = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
      true,
    );
    expect(tiered.querySelector("[data-informational-only]")?.textContent).toBe(
      sentence,
    );
  });

  it("without case days the same day still reads Not run (a report.sh page)", async () => {
    const headers = viewHeaders();
    const figure = await draw(cellsCalendar(headers), headers);
    expect(cell(figure, "2026-09-29").dataset.notRun).toBe("");
    expect(cell(figure, "2026-09-29").textContent).toContain("Not run");
    expect(figure.textContent).not.toContain("None");
  });

  it("a day with no run and no row, but one of the Result's case days, still reads Not run", async () => {
    const headers = viewHeaders();
    const days = new Set(caseDays(headers).days);
    days.add("2026-09-29");
    const figure = await draw(cellsCalendar(headers), headers, { days });
    expect(cell(figure, "2026-09-29").dataset.notRun).toBe("");
  });

  it("by-period counts days with no cases apart from days not run", async () => {
    const headers = viewHeaders();
    const spec = viewSpecs(headers).byPeriod;
    const before = await draw(spec, headers);
    const after = await draw(spec, headers, caseDays(headers));
    const notes = (f: HTMLElement, attr: string): string[] =>
      [...f.querySelectorAll<HTMLElement>(`[${attr}]`)].map(
        (n) => n.textContent!,
      );
    // The month's window cell: four days did not run, the 29th with no case.
    expect(notes(before, "data-not-run-days")).toContain("4 days not run");
    expect(notes(before, "data-no-case-days")).toEqual([]);
    expect(notes(after, "data-not-run-days")).not.toContain("4 days not run");
    expect(notes(after, "data-not-run-days")).toContain("3 days not run");
    expect(notes(after, "data-no-case-days")).toContain(
      "1 day with no conversations",
    );
    // The last week (28th to 30th) ran on none of its days, two of which had
    // cases: still Not run.
    expect(after.querySelector("[data-no-cases]")).toBeNull();
  });

  it("the timeline marks the day with no cases apart and says so under each lane", async () => {
    const headers = viewHeaders();
    const spec = viewSpecs(headers).timeline;
    const before = await draw(spec, headers);
    const after = await draw(spec, headers, caseDays(headers));
    expect(before.querySelector("[data-no-cases]")).toBeNull();
    expect(after.querySelector('[data-no-cases="2026-09-29"]')).not.toBeNull();
    expect(after.querySelector('[data-not-run="2026-09-29"]')).toBeNull();
    expect(after.textContent).toContain("1 day with no conversations");
    expect(after.textContent).toContain("3 days not run");
    expect(before.textContent).toContain("4 days not run");
  });
});

describe("the day table over a case set (#909)", () => {
  it("rows all dated by their day's start: no Time column, and Records are dated by day.", async () => {
    const headers = dayStartHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(
      figure.querySelectorAll("[data-day-section]").length,
    ).toBeGreaterThan(0);
    expect(timeHeads(figure)).toBe(0);
    expect(figure.textContent).not.toContain("00:00");
    expect(figure.querySelector("[data-dated-by-day]")!.textContent).toBe(
      "Records are dated by day.",
    );
  });

  it("without case days a genuine 00:00 still prints in its Time column", async () => {
    const headers = dayStartHeaders();
    const figure = await draw(cellsCalendar(headers), headers);
    expect(timeHeads(figure)).toBeGreaterThan(0);
    expect(figure.textContent).toContain("00:00");
    expect(figure.querySelector("[data-dated-by-day]")).toBeNull();
  });

  it("one row with a clock time keeps the Time column for every row: the page never hides a time", async () => {
    const headers = dayStartHeaders(
      viewHeaders().findIndex((h) => h.record_type === CASE_TYPE),
    );
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(timeHeads(figure)).toBeGreaterThan(0);
    expect(figure.textContent).toContain("09:15");
    expect(figure.querySelector("[data-dated-by-day]")).toBeNull();
  });

  it("a day start written with fractional seconds is not the producer's day-only form: the Time column stays", async () => {
    const headers = dayStartHeaders().map((h) => ({
      ...h,
      event_time_claim: (h.event_time_claim as string).replace(
        "T00:00:00Z",
        "T00:00:00.000Z",
      ),
    }));
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(timeHeads(figure)).toBeGreaterThan(0);
    expect(figure.querySelector("[data-dated-by-day]")).toBeNull();
  });

  it("the view book's own clock times keep the Time column on a case set too", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(timeHeads(figure)).toBeGreaterThan(0);
    expect(figure.querySelector("[data-dated-by-day]")).toBeNull();
  });
});

// capsule-viewer#942: the calendar is the page's one calendar. A whole tile
// links to its day's section only when the section lists something (a case
// or a record); the section lists the day's cases, each linking to its card;
// a Not run day that holds a case gets a section that says Not run and
// counts nothing; the cases dated outside the window are counted under the
// grid, of how many; and the Result's dating is said once, under the grid.
describe("the calendar's day links and day cases (#942)", () => {
  /** The view book's case days, each case named `case-<day>-<n>` and keyed by a record id. */
  function withCases(
    headers: Obj[],
    extra: Record<string, number> = {},
  ): CaseSetDays {
    const base = caseDays(headers);
    const cases = new Map<string, { id: string; record: string }[]>();
    for (const day of base.days)
      cases.set(day, [{ id: `case-${day}-1`, record: `rec-${day}-1` }]);
    for (const [day, n] of Object.entries(extra))
      cases.set(
        day,
        Array.from({ length: n }, (_, i) => ({
          id: `case-${day}-x${String(i)}`,
          record: `rec-${day}-x${String(i)}`,
        })),
      );
    return {
      days: new Set([...base.days, ...Object.keys(extra)]),
      cases,
      note: "Dates are the source's own timestamps.",
    };
  }

  it("a tile with a case or a record links its whole tile to the day's section; one with neither links nowhere", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    const linked = [...figure.querySelectorAll<HTMLElement>("td[data-linked]")];
    expect(linked.length).toBeGreaterThan(0);
    for (const td of linked) {
      const a = td.querySelector<HTMLAnchorElement>("a.cv-day-link")!;
      const id = a.getAttribute("href")!.slice(1);
      expect(figure.querySelector(`[id="${id}"]`)).not.toBeNull();
    }
    // No cases: no link.
    expect(cell(figure, "2026-09-29").querySelector("a")).toBeNull();
    expect(cell(figure, "2026-09-29").dataset.linked).toBeUndefined();
  });

  it("a day's section lists its cases, each linking to its card by the Result's case id", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    const section = figure.querySelector<HTMLElement>(
      '[data-day-section="2026-09-02"]',
    )!;
    const links = [
      ...section.querySelectorAll<HTMLAnchorElement>(".cv-day-cases a"),
    ];
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "#case-case-2026-09-02-1",
    ]);
    expect(section.querySelector(".cv-day-cases .cv-k")!.textContent).toBe(
      "Conversation this day",
    );
  });

  it("a Not run day that holds a case gets a linked tile and a section saying Not run, with no counts", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    const td = cell(figure, "2026-09-10");
    expect(td.dataset.notRun).toBe("");
    expect(td.textContent).toContain("Not run");
    expect(td.dataset.linked).toBe("");
    const section = figure.querySelector<HTMLElement>(
      '[data-day-section="2026-09-10"]',
    )!;
    expect(section.querySelector("h3")!.textContent).toContain("Not run");
    expect(section.querySelector(".cv-day-counts")).toBeNull();
    expect(section.querySelectorAll(".cv-day-cases a").length).toBe(1);
  });

  it("without case days a Not run day has no section and no link, as before", async () => {
    const headers = viewHeaders();
    const figure = await draw(cellsCalendar(headers), headers);
    expect(figure.querySelector('[data-day-section="2026-09-10"]')).toBeNull();
    expect(cell(figure, "2026-09-10").querySelector("a")).toBeNull();
  });

  it("counts the cases dated outside the window, of all the cases, under the grid", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers, { "2026-10-02": 2 }),
    );
    const total = [
      ...withCases(headers, { "2026-10-02": 2 }).cases!.values(),
    ].flat().length;
    const note = figure.querySelector<HTMLElement>("[data-cases-outside]")!;
    expect(note.dataset.casesOutside).toBe("2");
    expect(note.querySelector(".cv-k")!.textContent).toBe(
      `2 of the ${String(total)} dated conversations fall outside this calendar's window:`,
    );
    // Each is listed, so it still opens its card.
    expect(
      [...note.querySelectorAll<HTMLElement>("a[data-case]")].map(
        (a) => a.dataset.case,
      ),
    ).toEqual(["case-2026-10-02-x0", "case-2026-10-02-x1"]);
    const inside = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    expect(inside.querySelector("[data-cases-outside]")).toBeNull();
  });

  it("says the Result's dating once, under the grid, and on no tile", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    expect(figure.querySelectorAll("[data-dating]").length).toBe(1);
    expect(figure.querySelector("[data-dating]")!.textContent).toBe(
      "Dates are the source's own timestamps.",
    );
    expect(figure.querySelector("td [data-dating]")).toBeNull();
  });

  it("a calendar with no lane role keeps its Show evidence controls in its tiles and links no tile", async () => {
    const headers = viewHeaders();
    const spec = cellsCalendar(headers);
    const lanes = (spec.lanes as Obj[]).map(
      ({ role: _role, classes: _c, ...rest }) => rest,
    );
    const figure = await draw({ ...spec, lanes }, headers, withCases(headers));
    expect(figure.querySelectorAll("td[data-linked]").length).toBe(0);
    // Each tile keeps its lanes' counts and their evidence controls in place.
    expect(
      figure.querySelectorAll("td.cv-day .cv-lane").length,
    ).toBeGreaterThan(0);
    expect(
      figure.querySelectorAll("td.cv-day [data-evidence-for]").length,
    ).toBeGreaterThan(0);
  });

  it("names the ◆ in its legend only when some tile draws one", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      withCases(headers),
    );
    expect(figure.querySelector(".cv-adj")).not.toBeNull();
    expect(figure.querySelector(".cv-legend .cv-diamond")).not.toBeNull();
    // A view whose ◆ lane draws nothing names no ◆: report-one-calendar.test.ts.
  });
  it("a case with no card and no record to fall back on stays put when clicked", async () => {
    const headers = viewHeaders();
    const days = withCases(headers);
    const cases = new Map(days.cases);
    cases.set("2026-09-02", [{ id: "no-card" }]);
    const figure = await draw(cellsCalendar(headers), headers, {
      ...days,
      cases,
    });
    document.body.append(figure);
    const link = figure.querySelector<HTMLAnchorElement>(
      '[data-day-section="2026-09-02"] a[data-case="no-card"]',
    )!;
    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    link.dispatchEvent(click);
    expect(click.defaultPrevented).toBe(true);
    figure.remove();
  });
  it("after the page draws its cards, a case with no card links to its record, or to nothing", async () => {
    const headers = viewHeaders();
    const days = withCases(headers);
    const cases = new Map(days.cases);
    cases.set("2026-09-02", [
      { id: "has-card", record: "r1" },
      { id: "no-card", record: "r2" },
      { id: "nowhere" },
    ]);
    const figure = await draw(cellsCalendar(headers), headers, {
      ...days,
      cases,
    });
    const card = document.createElement("article");
    card.id = "case-has-card";
    document.body.append(figure, card);
    settleCaseLinks(document.body);
    const section = figure.querySelector('[data-day-section="2026-09-02"]')!;
    const href = (id: string) =>
      section.querySelector(`a[data-case="${id}"]`)?.getAttribute("href");
    expect(href("has-card")).toBe("#case-has-card");
    expect(href("no-card")).toBe("#record-r2");
    expect(href("nowhere")).toBeUndefined();
    expect(section.querySelector(".cv-day-cases")!.textContent).toContain(
      "nowhere",
    );
    figure.remove();
    card.remove();
  });
  it("names each case as its card does, with the model when the id has one, so two models' runs read apart", async () => {
    const headers = viewHeaders();
    const days = withCases(headers);
    const cases = new Map(days.cases);
    cases.set("2026-09-02", [
      { id: "tau2:airline:model-a:task-6:trial-0" },
      { id: "tau2:airline:model-b:task-6:trial-0" },
      { id: "tau2:airline:task-7:trial-1" },
    ]);
    const figure = await draw(cellsCalendar(headers), headers, {
      ...days,
      cases,
    });
    const names = [
      ...figure.querySelectorAll<HTMLAnchorElement>(
        '[data-day-section="2026-09-02"] .cv-day-cases a[data-case]',
      ),
    ].map((a) => [a.textContent, a.title]);
    expect(names).toEqual([
      ["Conversation 6 model-a", "tau2:airline:model-a:task-6:trial-0"],
      ["Conversation 6 model-b", "tau2:airline:model-b:task-6:trial-0"],
      ["Conversation 7, trial 1", "tau2:airline:task-7:trial-1"],
    ]);
  });
  it("a day link is named by the heading of the section it opens, not by its bare number", async () => {
    const headers = viewHeaders();
    const days = withCases(headers);
    const figure = await draw(cellsCalendar(headers), headers, days);
    const links = [
      ...figure.querySelectorAll<HTMLAnchorElement>("a.cv-day-link"),
    ];
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) {
      const name = figure.querySelector(
        `[id="${link.getAttribute("aria-labelledby")}"]`,
      );
      expect(name?.tagName).toBe("H3");
      expect(name!.closest("section")!.id).toBe(
        link.getAttribute("href")!.slice(1),
      );
      expect(name!.textContent).toContain(String(Number(link.textContent)));
    }
  });
});
