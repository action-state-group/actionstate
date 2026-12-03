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
import { renderView, type CaseSetDays } from "../src/report-view-render.js";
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
): Promise<HTMLElement> {
  return renderView(
    checkView(spec, await datasetFor(headers)),
    0,
    "0".repeat(64),
    DEFAULT_WORDS.lines,
    cases,
  );
}

const cell = (figure: HTMLElement, day: string): HTMLElement =>
  figure.querySelector<HTMLElement>(`td[data-day="${day}"]`)!;

const timeHeads = (figure: HTMLElement): number =>
  [...figure.querySelectorAll("th")].filter(
    (th) => th.textContent === "Time (UTC)",
  ).length;

describe("the calendar over a case set (#905)", () => {
  it("a day with no run, no case and no row reads No cases; a day that did not run but has a case still reads Not run", async () => {
    const headers = viewHeaders();
    const figure = await draw(
      cellsCalendar(headers),
      headers,
      caseDays(headers),
    );
    expect(cell(figure, "2026-09-29").dataset.noCases).toBe("");
    expect(cell(figure, "2026-09-29").textContent).toContain("No cases");
    expect(cell(figure, "2026-09-29").textContent).not.toContain("Not run");
    // The 10th did not run and holds a case: still a missing run.
    expect(cell(figure, "2026-09-10").dataset.notRun).toBe("");
    expect(cell(figure, "2026-09-10").textContent).toContain("Not run");
  });

  it("without case days the same day still reads Not run (a report.sh page)", async () => {
    const headers = viewHeaders();
    const figure = await draw(cellsCalendar(headers), headers);
    expect(cell(figure, "2026-09-29").dataset.notRun).toBe("");
    expect(cell(figure, "2026-09-29").textContent).toContain("Not run");
    expect(figure.textContent).not.toContain("No cases");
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
    expect(notes(after, "data-no-case-days")).toContain("1 day with no cases");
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
    expect(after.textContent).toContain("1 day with no cases");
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
