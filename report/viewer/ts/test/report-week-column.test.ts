// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#963, design note section 7 (Sherlock2's rulings): a case-set
// calendar ends each week row with a Week cell that names the sealed
// rater_ref of each blind check of that week, or says "none sealed". A check
// is placed in the Monday-to-Sunday UTC week its calibration summary was
// computed, not the day its ratings were rated (#1004: a week's ratings can
// be rated long after it). The weeks come from the calibration readings the
// page already reads; when any reading could not be read in full, or its
// summary's time cannot be placed, the page cannot know a week holds none,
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

/** A calibration reading as the reader returns one, its summary computed at `computedAt`, with the given raters. */
function reading(
  computedAt: string | undefined,
  raters: string[],
  over: Obj = {},
): CalibrationReading {
  return {
    state: "read",
    ratingsNotMatching: 0,
    ...(computedAt === undefined ? {} : { summary: { computedAt } }),
    ratings: raters.map((raterRef, i) => ({
      digest: `r${i}`,
      // Rated long after the week, as round 3 of capsule-cli#710 was.
      rating: { ratedAt: "2026-12-04T15:55:33-06:00", raterRef },
    })),
    claim: {
      evidence: [
        { digest: "summary" },
        ...raters.map((_, i) => ({ digest: `r${i}` })),
      ],
      missing: [],
    },
    ...over,
  } as unknown as CalibrationReading;
}

describe("the blind checks a page can read, by week (#963, #1004)", () => {
  it("each sealed rater_ref once, in the week its summary was computed, whenever it was rated", () => {
    const weeks = blindChecksFrom(
      [
        // Sunday's last second: the producer's stamp for the week of Sep 7.
        reading("2026-09-13T23:59:59Z", ["ana", "ana"]),
        // Monday 00:30 at +02:00 is still Sunday in UTC: the same week.
        reading("2026-09-14T00:30:00+02:00", ["bo"]),
        reading("2026-09-14T00:00:00Z", ["cy"]),
      ],
      3,
    )!;
    expect([...weeks.entries()]).toEqual([
      ["2026-09-07", ["ana", "bo"]],
      ["2026-09-14", ["cy"]],
    ]);
  });

  it("no calibration claim: every week has none", () => {
    expect(blindChecksFrom([], 0)?.size).toBe(0);
  });

  it("a calibration claim the reader gave no reading (its summary not disclosed): unknown", () => {
    expect(blindChecksFrom([], 1)).toBeUndefined();
    const one = reading("2026-09-13T23:59:59Z", ["ana"]);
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
      blindChecksFrom([reading("2026-09-13T23:59:59Z", ["ana"], over)], 1),
    ).toBeUndefined();
  });

  it.each([
    ["no computed_at", undefined],
    ["a time with no zone", "2026-09-13T23:59:59"],
    ["a bare date", "2026-09-13"],
    ["not a time", "soon"],
    ["a day no calendar has", "2026-02-30T12:00:00Z"],
    ["a UTC day past year 9999", "9999-12-31T23:00:00-02:00"],
  ])("a summary with %s: unknown", (_name, at) => {
    expect(blindChecksFrom([reading(at, ["ana"])], 1)).toBeUndefined();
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

async function calendar(
  raters?: CaseSetDays["raters"],
  awaiting = false,
  words = DEFAULT_WORDS.lines,
): Promise<HTMLElement> {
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
    ...(awaiting ? { awaiting } : {}),
  };
  return renderView(
    checkView(spec, await datasetFor(headers)),
    0,
    "0".repeat(64),
    words,
    cases,
  );
}

describe("the calendar's Week column (#963)", () => {
  it("a Week head, and each week row ends in one Week cell after its padded days", async () => {
    // The week of Monday 2026-09-07, which holds 2026-09-09.
    const figure = await calendar(new Map([["2026-09-07", ["ana", "bo"]]]));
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

  it("a check of a week the window does not reach is no row's", async () => {
    const figure = await calendar(new Map([["2026-10-05", ["ana"]]]));
    for (const cell of figure.querySelectorAll<HTMLElement>("td.cv-wk"))
      expect(cell.dataset.blindChecks).toBe("0");
  });

  it("a week the window covers only part of still shows its check", async () => {
    // The window ends 2026-09-30, a Wednesday: its last row is the week of
    // Monday 2026-09-28, whose summary is stamped on Sunday 2026-10-04.
    const figure = await calendar(new Map([["2026-09-28", ["ana"]]]));
    const rows = [...figure.querySelectorAll("table.cv-cal tbody tr")];
    const last = rows[rows.length - 1]!;
    expect(last.querySelector('td[data-day="2026-09-30"]')).not.toBeNull();
    expect(last.querySelector('td[data-day="2026-10-04"]')).toBeNull();
    const cell = last.querySelector<HTMLElement>("td.cv-wk")!;
    expect(cell.dataset.blindChecks).toBe("1");
    expect(cell.querySelector(".cv-wk-r")!.textContent).toBe("ana");
  });

  it("re-grades awaiting a summary: sealed raters are named, and no other week says none sealed (#1200)", async () => {
    const figure = await calendar(new Map([["2026-09-07", ["ana"]]]), true);
    const cells = [...figure.querySelectorAll<HTMLElement>("td.cv-wk")];
    expect(cells.length).toBeGreaterThan(1);
    const named = cells.filter((c) => c.dataset.blindChecks === "1");
    expect(named).toHaveLength(1);
    expect(named[0]!.querySelector(".cv-wk-r")!.textContent).toBe("ana");
    for (const other of cells.filter((c) => c !== named[0]))
      expect(other.textContent).toBe("");
    expect(figure.textContent).not.toContain("none sealed");
  });

  it.each([
    ["no sealed check", new Map<string, string[]>()],
    ["a sealed check of no drawn week", new Map([["2026-10-05", ["ana"]]])],
  ])("awaiting with %s: no Week column (#1200)", async (_name, raters) => {
    const figure = await calendar(raters, true);
    expect(figure.querySelector("table.cv-cal")).not.toBeNull();
    expect(figure.querySelector(".cv-wk")).toBeNull();
  });

  it.each([
    ["lines", "Re-grades are in the window"],
    ["generic", "Re-grades are in the window"],
    ["groups", "Calibration (judged rows): re-grades are in the window"],
  ] as const)(
    "%s: a blank cell beside a named one says why, once (#1225)",
    async (grouping, start) => {
      const figure = await calendar(
        new Map([["2026-09-07", ["ana"]]]),
        true,
        DEFAULT_WORDS[grouping],
      );
      const notes = figure.querySelectorAll("[data-week-awaiting]");
      expect(notes).toHaveLength(1);
      expect(notes[0]!.textContent).toBe(
        `${start} this Result searched, but no calibration summary carries them yet.`,
      );
    },
  );

  it.each([
    ["every cell named", true, 1],
    ["no state", false, 0],
    ["the column omitted", true, 2],
  ])("%s: no awaiting line (#1225)", async (_name, awaiting, variant) => {
    const every = new Map(
      ["08-31", "09-07", "09-14", "09-21", "09-28"].map((d) => [
        `2026-${d}`,
        ["ana"],
      ]),
    );
    const raters = [new Map([["2026-09-07", ["ana"]]]), every, new Map()];
    const figure = await calendar(raters[variant], awaiting);
    expect(figure.querySelector("[data-week-awaiting]")).toBeNull();
  });

  it("no readings the page can trust: no Week column at all", async () => {
    const figure = await calendar(undefined);
    expect(figure.querySelector(".cv-wk")).toBeNull();
    for (const row of figure.querySelectorAll("table.cv-cal tbody tr"))
      expect(row.querySelector("td.cv-wk")).toBeNull();
  });
});
