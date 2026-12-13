// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// A calendar over a window that is not whole months (capsule-viewer#819;
// docs/design/report-views.md, Calendar): the checker accepts it, and the
// grid draws the days outside the window as outside the report, never as
// "not run", and never with a count, a link or a day section.
import { describe, expect, it } from "vitest";
import { checkView } from "../src/report-view.js";
import { renderView } from "../src/report-view-render.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import type { ChartDataset } from "../src/chart-spec.js";
import { CASE_TYPE, datasetOf, datasetPlan } from "./helpers/chart-fixtures.js";
import {
  ADJUDICATION_TYPE,
  VIEW_RECORD_TYPES,
  viewCharts,
  viewHeaders,
} from "./helpers/view-fixtures.js";

type Obj = Record<string, unknown>;
const headers = viewHeaders();

async function datasetFor(window: {
  from: string;
  to: string;
}): Promise<ChartDataset> {
  const plan = datasetPlan(
    headers.length,
    [{ field: "event_time_claim", ...window }],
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

// The two renderings of a calendar: lanes without roles, and the canvas's
// cells (lanes with roles, which also draw a section per day that ran).
function viewsOver(window: { from: string; to: string }): Record<string, Obj> {
  const c = viewCharts(headers, { window });
  return {
    plain: {
      view: "calendar",
      lanes: [
        { id: "activity", chart: c.perDay(CASE_TYPE) },
        { id: "adjudications", chart: c.perDay(ADJUDICATION_TYPE) },
      ],
    },
    cells: {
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
      ],
    },
  };
}

const days = (from: string, to: string): string[] => {
  const out: string[] = [];
  for (
    let ms = Date.parse(`${from}T00:00:00Z`);
    ms <= Date.parse(`${to}T00:00:00Z`);
    ms += 86_400_000
  )
    out.push(new Date(ms).toISOString().slice(0, 10));
  return out;
};

const WINDOWS: [string, { from: string; to: string }, string[]][] = [
  // A calendar-aligned week: Monday to Sunday, inside September.
  [
    "a calendar-aligned week",
    { from: "2026-09-07", to: "2026-09-13" },
    ["2026-09"],
  ],
  // A month open through a date.
  [
    "a month open through a date",
    { from: "2026-09-01", to: "2026-09-15" },
    ["2026-09"],
  ],
  [
    "a window from the 2nd",
    { from: "2026-09-02", to: "2026-09-30" },
    ["2026-09"],
  ],
  ["one day", { from: "2026-09-12", to: "2026-09-12" }, ["2026-09"]],
  [
    "a week across a month boundary",
    { from: "2026-08-31", to: "2026-09-06" },
    ["2026-08", "2026-09"],
  ],
  [
    "a week across a year boundary",
    { from: "2026-12-28", to: "2027-01-03" },
    ["2026-12", "2027-01"],
  ],
  [
    "a week over a leap day",
    { from: "2028-02-28", to: "2028-03-05" },
    ["2028-02", "2028-03"],
  ],
];

describe.each(WINDOWS)("%s", (_name, window, months) => {
  it("the figure's caption reads one date for one day, from to otherwise (#1460)", async () => {
    const dataset = await datasetFor(window);
    const checked = checkView(viewsOver(window).plain, dataset);
    const caption = renderView(
      checked,
      0,
      "0".repeat(64),
      DEFAULT_WORDS.lines,
    ).querySelector("figcaption")!.textContent;
    expect(caption).toBe(
      window.from === window.to
        ? `${window.from} (UTC)`
        : `${window.from} to ${window.to} (UTC)`,
    );
  });
  for (const kind of ["plain", "cells"] as const) {
    it(`the ${kind} calendar draws only the window's days, the rest of the grid outside the report`, async () => {
      const dataset = await datasetFor(window);
      const checked = checkView(viewsOver(window)[kind], dataset);
      expect(checked.view).toBe("calendar");
      const figure = renderView(
        checked,
        0,
        "0".repeat(64),
        DEFAULT_WORDS.lines,
      );
      expect(
        [...figure.querySelectorAll("table.cv-cal")].map(
          (t) => (t as HTMLElement).dataset.month,
        ),
      ).toEqual(months);
      const inside = new Set(days(window.from, window.to));
      const cells = [...figure.querySelectorAll<HTMLElement>("td[data-day]")];
      expect(cells.length).toBeGreaterThan(inside.size - 1);
      for (const cell of cells) {
        const day = cell.dataset.day!;
        if (inside.has(day)) {
          expect(cell.dataset.outside).toBeUndefined();
          continue;
        }
        // Outside the report: the muted day number and nothing else.
        expect(cell.dataset.outside).toBe("");
        expect(cell.dataset.notRun).toBeUndefined();
        expect(cell.textContent).toBe(day.slice(8));
        expect(cell.querySelector("a, .cv-nr, .cv-lane, .cv-act")).toBeNull();
        expect(figure.querySelector(`[data-day-section="${day}"]`)).toBeNull();
      }
      // Every day of the window has a cell, outside or not-run marks aside.
      expect(
        cells
          .filter((c) => inside.has(c.dataset.day!))
          .map((c) => c.dataset.day),
      ).toEqual([...inside]);
    });
  }
});

it("a day inside the window that did not run still reads Not run; the one outside it does not", async () => {
  // 2026-09-10 is one of the book's days that did not run.
  const window = { from: "2026-09-07", to: "2026-09-13" };
  const dataset = await datasetFor(window);
  const figure = renderView(
    checkView(viewsOver(window).plain, dataset),
    0,
    "0".repeat(64),
    DEFAULT_WORDS.lines,
  );
  const notRun = figure.querySelector<HTMLElement>(
    'td[data-day="2026-09-10"]',
  )!;
  expect(notRun.dataset.notRun).toBe("");
  expect(notRun.textContent).toContain("Not run");
  // 2026-09-20 is outside the window, in a week that holds no day of it,
  // so the grid draws no row for it at all (#942).
  expect(figure.querySelector('td[data-day="2026-09-20"]')).toBeNull();
});
