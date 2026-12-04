// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#963, design note section 7 (Sherlock2's rulings): a case-set
// calendar ends each week row with a Week cell that names the sealed
// rater_ref of each blind check rated that week, or says "none sealed". The
// days come from the calibration readings the page already reads; when any
// reading could not be read in full the page cannot know a week holds none,
// so no Week column is drawn.
import type { CalibrationReading } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import type { ChartDataset } from "../src/chart-spec.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { checkView } from "../src/report-view.js";
import {
  blindChecksFrom,
  renderView,
  type CaseSetDays,
} from "../src/report-view-render.js";
import { CASE_TYPE, datasetOf, datasetPlan } from "./helpers/chart-fixtures.js";
import {
  VIEW_RECORD_TYPES,
  viewCharts,
  viewHeaders,
} from "./helpers/view-fixtures.js";

type Obj = Record<string, unknown>;

/** A calibration reading as the reader returns one, with the given ratings. */
function reading(
  ratings: { ratedAt: string; raterRef: string }[],
  over: Obj = {},
): CalibrationReading {
  return {
    state: "read",
    ratingsNotMatching: 0,
    ratings: ratings.map((rating, i) => ({
      digest: `r${i}`,
      rating,
    })),
    claim: {
      evidence: [
        { digest: "summary" },
        ...ratings.map((_, i) => ({ digest: `r${i}` })),
      ],
      missing: [],
    },
    ...over,
  } as unknown as CalibrationReading;
}

describe("the blind checks a page can read, by day (#963)", () => {
  it("each sealed rater_ref once on the UTC day it was rated", () => {
    const days = blindChecksFrom(
      [
        reading([
          { ratedAt: "2026-09-02T23:30:00Z", raterRef: "ana" },
          { ratedAt: "2026-09-02T08:00:00Z", raterRef: "ana" },
          { ratedAt: "2026-09-03T00:10:00+02:00", raterRef: "bo" },
        ]),
      ],
      1,
    )!;
    expect([...days.entries()]).toEqual([["2026-09-02", ["ana", "bo"]]]);
  });

  it("no calibration claim: every week has none", () => {
    expect(blindChecksFrom([], 0)?.size).toBe(0);
  });

  it("a calibration claim the reader gave no reading (its summary not disclosed): unknown", () => {
    expect(blindChecksFrom([], 1)).toBeUndefined();
    const one = reading([{ ratedAt: "2026-09-02T00:00:00Z", raterRef: "ana" }]);
    expect(blindChecksFrom([one], 2)).toBeUndefined();
  });

  it.each([
    ["a summary not read", { state: "not_read" }],
    ["a rating not matching its schema", { ratingsNotMatching: 1 }],
    [
      "a cited record the bundle lacks",
      { claim: { evidence: [{ digest: "summary" }], missing: ["x"] } },
    ],
    [
      "a cited record not read as a rating",
      {
        claim: {
          evidence: [{ digest: "summary" }, { digest: "r0" }, { digest: "y" }],
          missing: [],
        },
      },
    ],
  ])("%s: unknown, so no Week column", (_name, over) => {
    expect(
      blindChecksFrom(
        [reading([{ ratedAt: "2026-09-02T00:00:00Z", raterRef: "ana" }], over)],
        1,
      ),
    ).toBeUndefined();
  });

  it("a rating with no readable time: unknown", () => {
    expect(
      blindChecksFrom([reading([{ ratedAt: "soon", raterRef: "ana" }])], 1),
    ).toBeUndefined();
  });
});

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

async function calendar(raters?: CaseSetDays["raters"]): Promise<HTMLElement> {
  const headers = viewHeaders();
  const spec = {
    view: "calendar",
    lanes: [
      {
        id: "cases",
        role: "activity",
        chart: viewCharts(headers).perDay(CASE_TYPE),
      },
    ],
  };
  const cases: CaseSetDays = {
    days: new Set(
      headers
        .filter((h) => h.record_type === CASE_TYPE)
        .map((h) => (h.event_time_claim as string).slice(0, 10)),
    ),
    ...(raters === undefined ? {} : { raters }),
  };
  return renderView(
    checkView(spec, await datasetFor(headers)),
    0,
    "0".repeat(64),
    DEFAULT_WORDS.lines,
    cases,
  );
}

describe("the calendar's Week column (#963)", () => {
  it("a Week head, and each week row ends in one Week cell after its padded days", async () => {
    const figure = await calendar(new Map([["2026-09-09", ["ana", "bo"]]]));
    const head = figure.querySelector("table.cv-cal thead th.cv-wk")!;
    expect(head.querySelector(".cv-wk-long")!.textContent).toBe("Week");
    expect(head.querySelector(".cv-wk-short")!.textContent).toBe("Wk");
    const rows = [...figure.querySelectorAll("table.cv-cal tbody tr")];
    expect(rows.length).toBeGreaterThan(1);
    for (const row of rows) {
      expect(row.children).toHaveLength(8);
      expect(row.lastElementChild!.className).toBe("cv-wk");
      expect(row.querySelectorAll("td.cv-wk")).toHaveLength(1);
    }
    // the week holding 2026-09-09 names its raters; the others have none
    const named = rows.filter((r) =>
      r.querySelector('td[data-day="2026-09-09"]'),
    );
    expect(named).toHaveLength(1);
    const cell = named[0]!.querySelector<HTMLElement>("td.cv-wk")!;
    expect(cell.dataset.blindChecks).toBe("2");
    expect(cell.querySelector(".cv-wk-k")!.textContent).toBe("Blind check");
    expect(
      [...cell.querySelectorAll(".cv-wk-r")].map((r) => r.textContent),
    ).toEqual(["ana", "bo"]);
    for (const row of rows.filter((r) => r !== named[0])) {
      const other = row.querySelector<HTMLElement>("td.cv-wk")!;
      expect(other.dataset.blindChecks).toBe("0");
      expect(other.querySelector(".cv-wk-none")!.textContent).toBe(
        "none sealed",
      );
      expect(other.querySelector(".cv-wk-r")).toBeNull();
    }
    // the last week's short row is padded to seven days before its Week cell
    const last = rows[rows.length - 1]!;
    expect(last.children[6]!.localName).toBe("td");
  });

  it("a rating outside the window's days of a week is not that week's", async () => {
    const figure = await calendar(new Map([["2026-10-05", ["ana"]]]));
    for (const cell of figure.querySelectorAll<HTMLElement>("td.cv-wk"))
      expect(cell.dataset.blindChecks).toBe("0");
  });

  it("no readings the page can trust: no Week column at all", async () => {
    const figure = await calendar(undefined);
    expect(figure.querySelector(".cv-wk")).toBeNull();
    for (const row of figure.querySelectorAll("table.cv-cal tbody tr"))
      expect(row.querySelector("td.cv-wk")).toBeNull();
  });
});
