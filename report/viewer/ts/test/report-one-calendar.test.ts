// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#942 (Ethan: "calendar 怎么有两个，而且每天的都不能 click"):
// a report page has one calendar. When the core draws the producer's
// checked calendar, the Outcomes module draws no Day by day beside it, and
// its footnotes leave the dating to the note under that calendar; with no
// calendar from the producer (none passed, or one the checker refused) the
// module's Day by day is the page's calendar, as before. On a case set the
// conversation tiles state each status's count once: the Result table
// keeps its rows, help and drills but repeats no tile's count, and the tiles
// take the percentage option the table's column had.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function draw(bundle: unknown, options: Obj): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, options);
  return root;
}

const week = (): { bundle: Obj; options: Obj } => ({
  bundle: testdata("airline-case-set-week.bundle.json"),
  options: testdata("airline-case-set-week.options.json"),
});

describe("one calendar on a report page (#942)", () => {
  it("the quickstart week: the producer's calendar is the one, with its dating note under it and none in the footnotes", async () => {
    const { bundle, options } = week();
    const root = await draw(bundle, options);
    expect(root.querySelectorAll("table.cv-cal").length).toBe(1);
    expect(root.querySelector('[data-section="calendar"]')).toBeNull();
    expect(root.querySelectorAll("[data-dating]").length).toBe(1);
    expect(root.querySelector(".date-note")).toBeNull();
    // Its adjudication lane records nothing: no tile draws a ◆ and the
    // legend names none.
    expect(root.querySelector("table.cv-cal .cv-adj")).toBeNull();
    expect(root.querySelector(".cv-legend .cv-diamond")).toBeNull();
    // Every case the page dates is listed under its day, once.
    const listed = [
      ...root.querySelectorAll<HTMLElement>(".cv-day-cases a"),
    ].map((a) => a.dataset.case);
    expect(listed.length).toBe(Object.keys(options.caseDays as Obj).length);
    expect(new Set(listed).size).toBe(listed.length);
    // The grid draws only the weeks that hold a day of the window (#942,
    // Sherlock2): every drawn row has an in-window day, and a day outside
    // the window in such a week is marked to be drawn muted.
    const rows = [...root.querySelectorAll("table.cv-cal tbody tr")];
    const inWindow = (tr: Element) =>
      tr.querySelector("td.cv-day:not([data-outside])") !== null;
    expect(rows.length).toBeGreaterThan(0);
    expect(rows.length).toBeLessThanOrEqual(2);
    expect(rows.every(inWindow)).toBe(true);
    expect(
      root.querySelectorAll("table.cv-cal td.cv-day:not([data-outside])")
        .length,
    ).toBe(7);
  }, 60000);

  it("the same week with no chart: the module's Day by day is the calendar and the footnotes say the dating", async () => {
    const { bundle, options } = week();
    const root = await draw(bundle, { caseDays: options.caseDays });
    expect(root.querySelectorAll("table.cv-cal").length).toBe(0);
    expect(root.querySelectorAll('[data-section="calendar"]').length).toBe(1);
    expect(root.querySelector(".date-note")).not.toBeNull();
    expect(root.querySelector("[data-dating]")).toBeNull();
    // Its tiles open their day's conversations: a tile with any is one link
    // to its day's list, whose conversations link to their cards.
    const cal = root.querySelector<HTMLElement>('[data-section="calendar"]')!;
    const linked = [...cal.querySelectorAll<HTMLElement>(".day[data-linked]")];
    expect(linked.length).toBeGreaterThan(0);
    for (const tile of linked) {
      const href = tile.querySelector("a.day-link")!.getAttribute("href")!;
      const list = cal.querySelector<HTMLElement>(`[id="${href.slice(1)}"]`)!;
      expect(list.dataset.dayList).toBe(tile.dataset.day);
      expect(list.querySelectorAll("a[data-case]").length).toBe(
        Number(tile.dataset.total),
      );
    }
    for (const tile of cal.querySelectorAll<HTMLElement>(
      ".day:not([data-linked])",
    ))
      expect(tile.querySelector("a")).toBeNull();
    const ids = [...cal.querySelectorAll<HTMLElement>("a[data-case]")].map(
      (a) => a.dataset.case,
    );
    expect(ids.length).toBe(Object.keys(options.caseDays as Obj).length);
    for (const a of cal.querySelectorAll<HTMLAnchorElement>("a[data-case]"))
      expect(a.getAttribute("href")).toBe(
        `#case-${encodeURIComponent(a.dataset.case!)}`,
      );
  }, 60000);

  it("a calendar the checker refuses draws no calendar: the module's Day by day stays", async () => {
    const { bundle, options } = week();
    const charts = structuredClone(options.charts) as Obj[];
    // A lane that names no chart the checker can draw.
    (charts[0]!.lanes as Obj[])[0]!.chart = { mark: "nonsense" };
    const root = await draw(bundle, { ...options, charts });
    expect(root.querySelectorAll("table.cv-cal").length).toBe(0);
    expect(
      root.querySelector("[data-chart-refused], .cv-chart-refused"),
    ).not.toBeNull();
    expect(root.querySelectorAll('[data-section="calendar"]').length).toBe(1);
  }, 60000);
});

describe("the case-set tiles and the Result table state each count once (#942)", () => {
  async function caseSet(percentages = false): Promise<HTMLElement> {
    const source = testdata("outcome-report-bundle.json");
    if (percentages)
      ((source.extensions as Obj)["outcome-report/v1"] as Obj).percentages =
        true;
    const conversations = conversationsOf(source);
    makeCaseSet(source);
    const { bundle, ids } = await sealEvidenceBundle(source);
    const caseDays: Record<string, string> = {};
    conversations.forEach((c, i) => {
      caseDays[ids[caseBundleId(c)]!] =
        i % 2 === 0 ? "2025-06-03" : "2025-06-04";
    });
    return draw(bundle, { caseDays });
  }

  it("the tiles count each status; the table's status rows keep label, help and drill but no count", async () => {
    const root = await caseSet();
    const tiles = root.querySelector('[data-surface="case-tiles"]')!;
    expect(tiles.querySelectorAll(".case-tile").length).toBeGreaterThan(1);
    const table = root.querySelector<HTMLElement>(
      '[data-rows="report-lines"]',
    )!;
    for (const row of table.querySelectorAll<HTMLElement>("tbody tr")) {
      expect(row.dataset.countIn).toBe("tiles");
      expect(row.querySelector("td.n")).toBeNull();
      expect(row.querySelector("b")!.textContent).not.toBe("");
    }
    expect(table.querySelector("th.n")).toBeNull();
    expect(table.querySelector('[data-line="missed"] details')).not.toBeNull();
  });

  it("with the percentage flag the tiles say a share, as the table's column did", async () => {
    const root = await caseSet(true);
    const shown = [...root.querySelectorAll<HTMLElement>(".case-tile b")].map(
      (b) => b.textContent,
    );
    expect(shown.length).toBeGreaterThan(0);
    for (const s of shown) expect(s).toMatch(/^\d+%$/u);
  });

  it("a single Result has no tiles and its table keeps every count", async () => {
    const source = testdata("outcome-report-bundle.json");
    const { bundle } = await sealEvidenceBundle(source);
    const root = await draw(bundle, {});
    expect(root.querySelector('[data-surface="case-tiles"]')).toBeNull();
    const table = root.querySelector<HTMLElement>(
      '[data-rows="report-lines"]',
    )!;
    expect(table.querySelector("th.n")).not.toBeNull();
    for (const row of table.querySelectorAll<HTMLElement>("tbody tr"))
      expect(row.querySelector("td.n")).not.toBeNull();
  });
});
