// SPDX-License-Identifier: BSD-3-Clause

/**
 * Calendar and by-period views as DOM (capsule-viewer#120;
 * docs/design/report-views.md section 3), from the groups report-view.ts
 * recomputed. The grid is a `<table>`, so it is its own text alternative;
 * no SVG, no producer text (a lane's or column's id is drawn as code, like an
 * axis field), and every other word is a core wording key. Each count carries
 * Show evidence (chart-view.ts `valueEvidence`) or the `none` label.
 */
import { SECTION3_ENUMS } from "./contract-report-wording.js";
import type {
  CalibrationReading,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { utcDateOf } from "@action-state-group/agent-action-capsule";
import type { Words } from "./contract-report-wording.js";
import { shortDigest } from "./core-strip.js";
import { calibrationOf } from "./report-calibration.js";
import { compareScalar, resolveField } from "./chart-spec.js";
import type {
  ChartGroup,
  CheckedChart,
  ChartRow,
  Scalar,
} from "./chart-spec.js";
import { CHART_ATTRIBUTE, valueEvidence } from "./chart-view.js";
import {
  caseAddress,
  caseParts,
  caseHasHome,
  caseHref,
  recordAddress,
  revealCase,
  revealRecord,
} from "./report-levels.js";
import type {
  CheckedByPeriod,
  CheckedCalendar,
  CheckedCoFailure,
  CheckedTimeline,
  CheckedView,
  LaneRole,
  ValueClass,
  ViewChart,
} from "./report-view.js";

/**
 * Per word family, the key of the calendar's line that says a blank Week
 * cell is awaiting its week (capsule-viewer#1225): the EU frame says it in
 * the calibration section's own words. Words are keyed by family until
 * phase 2 moves them onto blocks (design note section 5.3).
 */
const CALENDAR_AWAITING_KEY: Readonly<Record<string, string>> = Object.freeze({
  lines: "calendar.awaiting",
  groups: "groups.eu.cal.awaiting",
  generic: "calendar.awaiting",
});

/** Dispatched on a card's `[data-charts-slot]` once the core has moved its charts into it (evidence-graph-view.ts `placeChartsInSlot`, #943). */
export const CHARTS_PLACED_EVENT = "cv-charts-placed";

/** The event's detail: each disclosed `case` record's case id (`statement.case`), read from the verified bundle. */
export interface ChartsPlaced {
  readonly caseOf: ReadonlyMap<string, string>;
}
const SVG = "http://www.w3.org/2000/svg";

function el(tag: string, className?: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== undefined) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

const code = (text: string): HTMLElement => el("code", undefined, text);

const scalarText = (value: Scalar | undefined): string =>
  value === undefined ? "" : String(value);

// Dates are ISO `YYYY-MM-DD`; arithmetic goes through Date with an explicit
// full year, since the constructor maps years 0 to 99 to 1900 to 1999.
function utcMs(day: string): number {
  const [y, m, d] = day.split("-").map(Number) as [number, number, number];
  const date = new Date(0);
  date.setUTCFullYear(y, m - 1, d);
  return date.getTime();
}
const DAY = 86_400_000;
const isoOf = (ms: number): string => new Date(ms).toISOString().slice(0, 10);
/** Monday = 0 … Sunday = 6. */
const weekdayOf = (day: string): number =>
  (new Date(utcMs(day)).getUTCDay() + 6) % 7;
export const mondayOf = (day: string): string =>
  isoOf(utcMs(day) - weekdayOf(day) * DAY);

function frame(
  view: CheckedView,
  index: number,
  sha256: string,
  w: Words,
  parts: readonly ViewChart[],
): HTMLElement {
  const figure = el("figure", "cv-view");
  figure.setAttribute(CHART_ATTRIBUTE, String(index));
  figure.dataset.view = view.view;
  figure.dataset.chartSha256 = sha256;
  const caption = el(
    "figcaption",
    undefined,
    w.t(
      view.window.from === view.window.to ? "chart.window.day" : "chart.window",
      { from: view.window.from, to: view.window.to },
    ),
  );
  figure.append(caption);
  figure.append(el("p", "cv-chart-derived", w.t("chart.derived")));
  const legend = el("ul", "cv-view-legend");
  for (const { id, chart } of parts) {
    const item = el("li");
    item.dataset.viewChart = id;
    item.append(
      laneLabel(id, w),
      ` ${w.p("chart.population", chart.population)}`,
    );
    legend.append(item);
  }
  figure.append(legend);
  if (view.unplaced > 0) {
    const note = el("p", "cv-unplaced", w.p("view.unplaced", view.unplaced));
    note.dataset.unplaced = String(view.unplaced);
    figure.append(note);
  }
  return figure;
}

// ---------------------------------------------------------------------------
// Calendar
// ---------------------------------------------------------------------------

function groupsOn(chart: CheckedChart, day: string): ChartGroup[] {
  return chart.groups.filter((g) => g.key.x === day);
}

function laneCell(
  lane: ViewChart,
  index: number,
  day: string,
  w: Words,
): HTMLElement {
  const wrap = el("div", "cv-lane");
  wrap.dataset.lane = lane.id;
  const label = laneLabel(lane.id, w);
  const named = typeof label === "string" ? label : lane.id;
  wrap.append(label, " ");
  const groups = groupsOn(lane.chart, day);
  const counted = groups.filter((g) => (g.value ?? 0) > 0);
  // Nothing counted that day: a single 0. A lane whose category domain is
  // empty has no group at all, so the 0 is a group of no rows.
  const shown =
    counted.length > 0
      ? counted
      : groups.length > 0
        ? groups.slice(0, 1)
        : [{ key: {}, value: 0, notRun: false, rows: [], runRows: [] }];
  shown.forEach((g, i) => {
    const key = `view-${String(index)}-${lane.id}-${day}-${String(i)}`;
    const extra = lane.chart.keys.filter((k) => k !== "x");
    // A verdict key reads in the page's words ("Not met"), the data ids as before.
    const name = extra
      .map((k) => {
        const said = scalarText(g.key[k]);
        return lane.chart.channels[k]?.field === "statement.verdict" &&
          (SECTION3_ENUMS.verdict as readonly string[]).includes(said)
          ? w.enumWord("verdict", said)
          : said;
      })
      .join(" · ");
    if (extra.length > 0 && (g.value ?? 0) > 0)
      wrap.append(el("span", "cv-lane-key", `${name} × `));
    const value = el("span", undefined, String(g.value));
    value.dataset.chartValue = key;
    wrap.append(value, " ", valueEvidence(key, `${named} ${day}`, g, w));
  });
  return wrap;
}

// ---------------------------------------------------------------------------
// Calendar cells (lanes with a role): the canvas's cell, its legend and the
// day's own section. Counts, classes and colours come from the checked groups
// alone; the nouns and verbs of a cell are wording-pack words.
// ---------------------------------------------------------------------------

const laneOf = (view: CheckedCalendar, role: LaneRole): ViewChart | undefined =>
  view.lanes.find((l) => l.role === role);

interface Tally {
  good: number;
  bad: number;
  open: number;
}

const keyOf = (chart: CheckedChart): "x" | "y" | "color" =>
  chart.keys.find((k) => k !== "x")!;

/** A keyed lane's day, summed by the class of each value. */
function tallyOf(lane: ViewChart, day: string): Tally {
  const tally: Tally = { good: 0, bad: 0, open: 0 };
  for (const g of groupsOn(lane.chart, day)) {
    const cls = lane.classes![String(g.key[keyOf(lane.chart)])] as ValueClass;
    tally[cls] += g.value ?? 0;
  }
  return tally;
}

const sumOf = (lane: ViewChart, day: string): number =>
  groupsOn(lane.chart, day).reduce((n, g) => n + (g.value ?? 0), 0);

type Scale = "good" | "some" | "most";

/**
 * Green when at most one judged case is not good and most are good, red when
 * more than half are bad, else amber. One judged case that was not met is
 * therefore red, never green.
 */
function scaleOf(t: Tally): Scale | undefined {
  const total = t.good + t.bad + t.open;
  if (total === 0) return undefined;
  if (total - t.good <= 1 && t.good * 2 > total) return "good";
  return t.bad * 2 > total ? "most" : "some";
}

const svgEl = (
  tag: string,
  attrs: Record<string, string | number>,
): SVGElement => {
  const node = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, String(v));
  return node;
};

/** The day's bar: good, bad and open shares of its judged cases, as SVG widths. */
function barOf(t: Tally): SVGElement {
  const total = t.good + t.bad + t.open;
  const root = svgEl("svg", {
    viewBox: "0 0 100 4",
    preserveAspectRatio: "none",
    class: "cv-bar",
    "aria-hidden": "true",
    focusable: "false",
  });
  let x = 0;
  for (const cls of ["good", "bad", "open"] as const) {
    if (t[cls] === 0) continue;
    const width = (100 * t[cls]) / total;
    root.append(
      svgEl("rect", {
        x: x.toFixed(2),
        y: 0,
        width: width.toFixed(2),
        height: 4,
        class: `cv-bar-${cls}`,
      }),
    );
    x += width;
  }
  return root;
}

/** "judged · 8 resolved · 1 missed": good and bad always, open when there is some. */
function judgedLine(t: Tally, w: Words): string {
  const parts = [
    w.t("calendar.judged"),
    w.t("calendar.class.good", { n: t.good }),
    w.t("calendar.class.bad", { n: t.bad }),
  ];
  if (t.open > 0) parts.push(w.t("calendar.class.open", { n: t.open }));
  return parts.join(" · ");
}

/** The adjudication chip: the count recorded, and how many concur or differ when the lane says. */
function adjudicationChip(
  lane: ViewChart,
  day: string,
  w: Words,
): HTMLElement | undefined {
  const keyed = lane.classes !== undefined;
  const t = keyed ? tallyOf(lane, day) : undefined;
  const n = t === undefined ? sumOf(lane, day) : t.good + t.bad + t.open;
  if (n === 0) return undefined;
  const parts = [w.p("calendar.adj.recorded", n)];
  if (t !== undefined) {
    if (t.bad === 0 && t.open === 0) parts.push(w.t("calendar.adj.concur"));
    if (t.bad > 0) parts.push(w.p("calendar.adj.differ", t.bad));
    if (t.open > 0) parts.push(w.t("calendar.adj.open", { n: t.open }));
  }
  const chip = el("div", "cv-adj");
  chip.dataset.adjudications = String(n);
  chip.append(el("span", "cv-diamond", "◆"), ` ${parts.join(" · ")}`);
  return chip;
}

const dayId = (index: number, day: string): string =>
  `cv-day-${String(index)}-${day}`;

/**
 * A day tile's number: a link to the day's section when the section lists
 * something to open (#942), stretched over the whole tile by the stylesheet
 * so a click anywhere on the tile, or Enter on the focused link, opens it;
 * otherwise the bare number, and the tile links nowhere.
 */
function dayNumber(
  index: number,
  day: string,
  linked: boolean,
  cell: HTMLElement,
): HTMLElement {
  const number = el("div", "cv-dn");
  if (!linked) {
    number.textContent = day.slice(8);
    return number;
  }
  const link = el("a", "cv-day-link", day.slice(8));
  link.setAttribute("href", `#${dayId(index, day)}`);
  // Named by the section it opens ("Monday, November 3 · 2 cases · ..."),
  // not by the bare day number a screen reader would say (#942).
  link.setAttribute("aria-labelledby", `${dayId(index, day)}-h`);
  number.append(link);
  cell.dataset.linked = "";
  return number;
}

function roleCell(
  view: CheckedCalendar,
  index: number,
  day: string,
  cell: HTMLElement,
  w: Words,
  linked: boolean,
): void {
  const activity = laneOf(view, "activity");
  const judgment = laneOf(view, "judgment");
  const adjudication = laneOf(view, "adjudication");
  cell.replaceChildren(dayNumber(index, day, linked, cell));
  if (activity !== undefined)
    cell.append(
      countLine(
        w.p("calendar.activity", sumOf(activity, day)),
        sumOf(activity, day),
      ),
    );
  if (judgment !== undefined) {
    const t = tallyOf(judgment, day);
    const scale = scaleOf(t);
    if (scale !== undefined) cell.dataset.scale = scale;
    cell.append(el("div", "cv-jdg", judgedLine(t, w)));
    if (t.good + t.bad + t.open > 0) cell.append(barOf(t));
  }
  if (adjudication !== undefined) {
    const chip = adjudicationChip(adjudication, day, w);
    if (chip !== undefined) cell.append(chip);
  }
}

/** The legend; the ◆ line only when some tile draws a ◆ (capsule-viewer#942: a legend names only marks the page draws). */
function legendOf(
  view: CheckedCalendar,
  w: Words,
  diamonds: boolean,
): HTMLElement {
  const legend = el("ul", "cv-legend");
  if (laneOf(view, "judgment") !== undefined)
    for (const scale of ["good", "some", "most"] as const) {
      const item = el("li");
      const swatch = el("span", "cv-swatch");
      swatch.dataset.scale = scale;
      item.append(swatch, ` ${w.t(`calendar.legend.${scale}`)}`);
      legend.append(item);
    }
  if (laneOf(view, "adjudication") !== undefined && diamonds) {
    const item = el("li");
    item.append(
      el("span", "cv-diamond", "◆"),
      ` ${w.t("calendar.legend.adjudication")}`,
    );
    legend.append(item);
  }
  return legend;
}

/** The time of day (UTC) of a row, from the chart's own time field. */
function timeOf(row: ChartRow, field: string): string {
  const v =
    row.header === undefined ? undefined : resolveField(row.header, field);
  const ms = typeof v === "string" ? Date.parse(v) : NaN;
  return Number.isNaN(ms) ? "" : new Date(ms).toISOString().slice(11, 16);
}

/**
 * capsule-viewer#905, #909: what a case-set page knows about a view's days.
 * The page is built over a case set when evidencebook gives it `caseDays`
 * (case-day.ts): `days` are the UTC days the Result's cases fall on, read
 * from that setting for the case_bundle records the claims cite. Undefined on
 * every other page, which is drawn as before.
 */

export interface CaseSetDays {
  readonly days: ReadonlySet<string>;
  /** Each day's cases: the id a report card is addressed by, and the case_bundle record (#942). */
  readonly cases?: ReadonlyMap<
    string,
    readonly { readonly id: string; readonly record?: string }[]
  >;
  /**
   * The Result's dating, said once under the calendar (#942, Sherlock2:
   * the per-day source, time-zone and sealed marks are stated there, not on
   * each tile). Absent when the dates need no note.
   */
  readonly note?: string;
  /**
   * The calendar's Week column (capsule-viewer#963; Sherlock2's words in
   * docs/design/report-visual-redesign.md section 7): each Monday-to-Sunday
   * week's sealed `rater_ref`s, keyed by the week's Monday, from the blind
   * checks the Result's calibration claims cite (`blindChecksOf`). Absent
   * when a check could not be placed: the column would then say "none
   * sealed" of a week that may hold one, so it is not drawn.
   */
  readonly raters?: ReadonlyMap<string, readonly string[]>;
  /**
   * The Result states re-grades that no summary carries yet (its
   * `x-human-regrades` state `rated_awaiting_summary`): a week with no rater
   * may hold one of them, so its Week cell is left empty, and a calendar
   * with no rater in any drawn week has no Week column.
   */
  readonly awaiting?: boolean;
}

/**
 * The sealed blind checks of a Result, by the week each covers: a
 * calibration claim's cited ratings count for the Monday-to-Sunday UTC week
 * its cited `calibration-summary/v1` was computed in (`computed_at`), each
 * `rater_ref` once per week. A weekly check's summary is stamped in the week
 * it checks (evidencebook-skills scripts/run_weekly.py stamps the week's
 * last second), while its ratings can be rated any time after (round 3 of
 * capsule-cli#710: rated 2026-12-04 for a 2025-11-03 week, capsule-viewer
 * #1004), so `rated_at` does not say the week.
 *
 * Read through agent-action-capsule's one calibration reader
 * (`calibrationOf`), so only a rating a calibration claim cites, that
 * matches `human-rating/v1`, counts. Undefined when a check could not be
 * placed: any calibration claim's citations could not all be read (a
 * summary not read, a rating not matching its schema, a cited record the
 * bundle does not carry or withholds), a calibration claim gave no reading
 * at all (the reader skips a claim whose summary is not disclosed), a
 * summary's `computed_at` is not an RFC 3339 time with an offset on a real
 * calendar date (`utcDateOf`).
 */
export function blindChecksOf(
  result: ResultRoot,
): ReadonlyMap<string, readonly string[]> | undefined {
  const claims = result.claims.filter((c) => c.type === "calibration").length;
  return blindChecksFrom(calibrationOf(result), claims);
}

/** `blindChecksOf` over the page's calibration readings, of `claims` calibration claims. */
export function blindChecksFrom(
  readings: readonly CalibrationReading[],
  claims: number,
): ReadonlyMap<string, readonly string[]> | undefined {
  if (new Set(readings.map((r) => r.claim)).size !== claims) return undefined;
  const byWeek = new Map<string, string[]>();
  for (const reading of readings) {
    const cited = new Set(reading.claim.evidence.map((e) => e.digest)).size;
    // The UTC day of an RFC 3339 time with a stated offset, a real calendar
    // date, or undefined (agent-action-capsule's one reading of a time).
    const computed = reading.summary?.computedAt;
    const day = computed === undefined ? undefined : utcDateOf(computed);
    if (
      reading.state !== "read" ||
      reading.ratingsNotMatching > 0 ||
      reading.claim.missing.length > 0 ||
      cited > 1 + reading.ratings.length ||
      day === undefined
    )
      return undefined;
    const week = mondayOf(day);
    const raters = byWeek.get(week) ?? [];
    for (const { rating } of reading.ratings)
      if (!raters.includes(rating.raterRef)) raters.push(rating.raterRef);
    byWeek.set(week, raters);
  }
  return byWeek;
}

/**
 * A week row's Week cell: "Blind check" and each sealed `rater_ref` of the
 * row's week, or "none sealed", drawn plainly (Sherlock2: a week with none
 * is not a failure, and the rater is whoever the user chose, never "a
 * person"). The whole week counts, so a window that covers only part of it
 * still shows the check stamped on its Sunday. While re-grades await their
 * summary, a week with no rater says nothing (`CaseSetDays.awaiting`).
 */
function weekCell(
  days: readonly string[],
  raters: ReadonlyMap<string, readonly string[]>,
  awaiting: boolean,
  w: Words,
): HTMLElement {
  const cell = el("td", "cv-wk");
  const names = ratersOf(days, raters);
  if (names.length === 0 && awaiting) return cell;
  cell.dataset.blindChecks = String(names.length);
  cell.append(el("div", "cv-wk-k", w.t("calendar.blind")));
  if (names.length === 0)
    cell.append(el("div", "cv-wk-none", w.t("calendar.blind.none")));
  else for (const name of names) cell.append(el("div", "cv-wk-r", name));
  return cell;
}

/** Each sealed `rater_ref` of the weeks that hold the days, once. */
function ratersOf(
  days: readonly string[],
  raters: ReadonlyMap<string, readonly string[]>,
): string[] {
  return [
    ...new Set(
      [...new Set(days.map(mondayOf))].flatMap((m) => raters.get(m) ?? []),
    ),
  ];
}

/** Every row a view counts or reads as a run, each with the field it is dated by. */
function viewRows(parts: readonly ViewChart[]): [ChartRow, string][] {
  const out: [ChartRow, string][] = [];
  for (const { chart } of parts) {
    const field = chart.channels.x?.field;
    if (field === undefined) continue;
    for (const g of chart.groups)
      for (const row of [...g.rows, ...g.runRows]) out.push([row, field]);
  }
  return out;
}

const DAY_START = /^\d{4}-\d{2}-\d{2}T00:00:00Z$/u;

/**
 * Whether the view's rows are dated by day: a case-set page, and every row's
 * own time field is its day's start as written (`{day}T00:00:00Z`, as
 * evidencebook-skills run_case_set.py dates a case set's calendar rows). One
 * row with a clock time keeps the Time column for all, so the page never
 * hides a time a row carries (Sherlock2 on #909).
 */
function datedByDay(
  parts: readonly ViewChart[],
  cases: CaseSetDays | undefined,
): boolean {
  if (cases === undefined) return false;
  const rows = viewRows(parts);
  return (
    rows.length > 0 &&
    rows.every(([row, field]) => {
      const v =
        row.header === undefined ? undefined : resolveField(row.header, field);
      return typeof v === "string" && DAY_START.test(v);
    })
  );
}

/**
 * The days of a view that did not run and had no case: a case-set page, a
 * day with no run row, no case of the Result on it, and no row counted on it
 * by any of the view's charts. Any other day that did not run still reads
 * "not run" (a missing run row, capsule-viewer#120).
 */
function noCaseDays(
  parts: readonly ViewChart[],
  cases: CaseSetDays | undefined,
): Set<string> {
  const out = new Set<string>();
  if (cases === undefined) return out;
  for (const u of parts[0]?.chart.units ?? [])
    if (
      u.notRun &&
      !cases.days.has(u.unit) &&
      parts.every(({ chart }) =>
        chart.groups.every((g) => g.key.x !== u.unit || g.rows.length === 0),
      )
    )
      out.add(u.unit);
  return out;
}

/**
 * A tile's activity line ("2 cases"), its number in its own element: a phone
 * shows the number alone, as the target's tile does, the words kept for a
 * screen reader (#942).
 */
function countLine(text: string, n: number): HTMLElement {
  const line = el("div", "cv-act");
  const at = text.indexOf(String(n));
  if (at === -1) {
    line.textContent = text;
    return line;
  }
  if (at > 0) line.append(el("span", "cv-u", text.slice(0, at)));
  line.append(el("b", "cv-n", String(n)));
  const rest = text.slice(at + String(n).length);
  if (rest.length > 0) line.append(el("span", "cv-u", rest));
  return line;
}

/**
 * A day's cases (#942): each links to its card on the report (`caseHref`),
 * opened on every click, a repeated one too; where the page draws no card
 * for it, the click opens the case's record instead.
 */
function dayCases(
  cases: readonly { readonly id: string; readonly record?: string }[],
  w: Words,
): HTMLElement {
  const wrap = el("div", "cv-day-cases");
  wrap.append(el("p", "cv-k", w.p("calendar.day.cases", cases.length)));
  wrap.append(caseLinks(cases, w));
  return wrap;
}

/**
 * The cases as a list of links to their cards (dayCases), each named as its
 * card names it ("task 6, trial 0", `caseParts`), its id kept as the title.
 */
function caseLinks(
  cases: readonly { readonly id: string; readonly record?: string }[],
  w: Words,
): HTMLElement {
  const list = el("ul");
  for (const c of cases) {
    const item = el("li");
    const link = el("a");
    link.setAttribute("href", caseHref(c.id));
    link.dataset.case = c.id;
    if (c.record !== undefined) link.dataset.record = c.record;
    // The model beside the label, as the card's header has it, so two runs
    // of one task and trial on two models read apart (#942).
    const { label, model } = caseParts(c.id, w);
    if (label === c.id) link.append(code(c.id));
    else {
      link.append(label);
      if (model !== undefined)
        link.append(" ", el("span", "cv-case-model", model));
      link.title = c.id;
    }
    link.addEventListener("click", (event) => {
      revealCase(link, c.id);
      if (link.ownerDocument.getElementById(caseAddress(c.id)) !== null) return;
      // No card for this case (a case with only rules not yet in force): its
      // record when one names it, else the page stays where it is rather
      // than jump to an address that holds nothing.
      event.preventDefault();
      if (c.record !== undefined) revealRecord(link, c.record);
    });
    item.append(link);
    list.append(item);
  }
  return list;
}

/** One day's section: its heading, its cases, its counts with Show evidence, and the records it counts. */
function daySection(
  view: CheckedCalendar,
  index: number,
  day: string,
  w: Words,
  dated: boolean,
  cases: readonly { readonly id: string; readonly record?: string }[] = [],
  /** A Not run day that holds a case: its section says so and counts nothing. */
  notRun = false,
): HTMLElement {
  const activity = laneOf(view, "activity");
  const judgment = laneOf(view, "judgment");
  const section = el("section", "cv-day-section");
  section.id = dayId(index, day);
  section.dataset.daySection = day;
  const [, m, d] = day.split("-").map(Number) as [number, number, number];
  const heading = [
    w.t("calendar.day.heading", {
      weekday: w.t(`calendar.weekday.long.${String(weekdayOf(day) + 1)}`),
      month: w.t(`calendar.month.${String(m)}`),
      day: d,
    }),
  ];
  if (notRun) heading.push(w.t("chart.not_run"));
  else {
    if (activity !== undefined)
      heading.push(w.p("calendar.activity", sumOf(activity, day)));
    if (judgment !== undefined)
      heading.push(judgedLine(tallyOf(judgment, day), w));
  }
  const h3 = el("h3", undefined, heading.join(" · "));
  h3.id = `${dayId(index, day)}-h`;
  section.append(h3);
  if (cases.length > 0) section.append(dayCases(cases, w));
  if (notRun) return section;

  const counts = el("div", "cv-day-counts");
  counts.append(el("p", "cv-k", w.t("calendar.day.counts")));
  for (const lane of view.lanes) counts.append(laneCell(lane, index, day, w));
  section.append(counts);

  const field = (activity ?? view.lanes[0]!).chart.channels.x!.field!;
  const rows = new Map<number, ChartRow>();
  if (activity !== undefined)
    for (const g of groupsOn(activity.chart, day))
      for (const row of g.rows) rows.set(row.seq, row);
  if (rows.size > 0) {
    const table = el("table", "cv-day-table");
    const head = el("tr");
    // Rows dated by day carry no time: no Time column (#909).
    for (const key of dated
      ? ["calendar.day.record"]
      : ["calendar.day.time", "calendar.day.record"]) {
      const th = el("th", undefined, w.t(key));
      th.setAttribute("scope", "col");
      head.append(th);
    }
    const thead = el("thead");
    thead.append(head);
    const tbody = el("tbody");
    const ordered = [...rows.values()].sort(
      (a, b) =>
        timeOf(a, field).localeCompare(timeOf(b, field)) || a.seq - b.seq,
    );
    for (const row of ordered) {
      const tr = el("tr");
      if (!dated) tr.append(el("td", undefined, timeOf(row, field)));
      const td = el("td");
      if (row.recordId === undefined) td.append(code(`seq ${String(row.seq)}`));
      else {
        const a = el("a");
        a.setAttribute("href", `#${recordAddress(row.recordId)}`);
        // A short id with the whole one on hover, never 64 hex characters in a list (#1356).
        const shown = code(shortDigest(row.recordId));
        shown.title = row.recordId;
        a.append(shown);
        td.append(a);
      }
      tr.append(td);
      tbody.append(tr);
    }
    table.append(thead, tbody);
    const wrap = el("div", "cv-view-table");
    wrap.append(table);
    section.append(wrap);
  }
  return section;
}

export function renderCalendar(
  view: CheckedCalendar,
  index: number,
  sha256: string,
  w: Words,
  cases?: CaseSetDays,
  /** The page's contract marks a rule informational: the legend says what that does to a day (capsule-viewer#1044). */
  informational = false,
): HTMLElement {
  const figure = frame(view, index, sha256, w, view.lanes);
  const first = view.lanes[0]!;
  const notRun = new Set(
    (first.chart.units ?? []).filter((u) => u.notRun).map((u) => u.unit),
  );
  const noCases = noCaseDays(view.lanes, cases);
  const dated = datedByDay(view.lanes, cases);
  // The days the window holds, each a unit of every lane. A grid day that is
  // not one of them is outside the report (capsule-viewer#819).
  const inWindow = new Set((first.chart.units ?? []).map((u) => u.unit));
  const hasRoles = view.lanes.some((l) => l.role !== undefined);
  const casesOn = (day: string) => cases?.cases?.get(day) ?? [];
  const activity = laneOf(view, "activity");
  const recordsOn = (day: string): number =>
    activity === undefined
      ? 0
      : groupsOn(activity.chart, day).reduce((n, g) => n + g.rows.length, 0);
  // A tile links only to a section that lists something: a case or a
  // record (#942). A role-less tile keeps its Show evidence controls in
  // place and links nowhere, since a link cannot hold them.
  const linked = (day: string): boolean =>
    hasRoles &&
    inWindow.has(day) &&
    (casesOn(day).length > 0 || (!notRun.has(day) && recordsOn(day) > 0));
  const months: string[] = [];
  for (
    let ms = utcMs(view.window.from);
    ms <= utcMs(view.window.to);
    ms += DAY
  ) {
    const month = isoOf(ms).slice(0, 7);
    if (months[months.length - 1] !== month) months.push(month);
  }
  const awaiting = cases?.awaiting === true;
  const raters =
    awaiting && ratersOf([...inWindow], cases.raters ?? new Map()).length === 0
      ? undefined
      : cases?.raters;
  const scroll = el("div", "cv-view-table");
  let blankWeek = false;
  for (const month of months) {
    const table = el("table", "cv-cal");
    table.dataset.month = month;
    table.append(el("caption", undefined, month));
    const head = el("tr");
    for (let d = 1; d <= 7; d++) {
      const th = el("th", undefined, w.t(`calendar.weekday.${String(d)}`));
      th.setAttribute("scope", "col");
      head.append(th);
    }
    if (raters !== undefined) {
      // The long word, and the short one a phone shows (the stylesheet picks).
      const th = el("th", "cv-wk");
      th.setAttribute("scope", "col");
      th.append(
        el("span", "cv-wk-long", w.t("calendar.week")),
        el("span", "cv-wk-short", w.t("calendar.week.short")),
      );
      head.append(th);
    }
    const thead = el("thead");
    thead.append(head);
    const tbody = el("tbody");
    const first1 = `${month}-01`;
    const last = (() => {
      const [y, m] = month.split("-").map(Number) as [number, number];
      const d = new Date(0);
      d.setUTCFullYear(y, m, 0);
      return d.getUTCDate();
    })();
    // Only the weeks that hold a day of the report's window are drawn, so a
    // week report is one row, not its whole month (#942, Sherlock2); a day
    // outside the window in such a week is drawn muted.
    let row = el("tr");
    let rowInWindow = false;
    for (let pad = 0; pad < weekdayOf(first1); pad++)
      row.append(el("td", "cv-pad"));
    for (let n = 1; n <= last; n++) {
      const day = `${month}-${String(n).padStart(2, "0")}`;
      const cell = el("td", "cv-day");
      cell.dataset.day = day;
      cell.append(dayNumber(index, day, linked(day), cell));
      if (!inWindow.has(day)) {
        cell.dataset.outside = "";
      } else if (noCases.has(day)) {
        cell.dataset.noCases = "";
        cell.append(el("div", "cv-nr", w.t("chart.no_cases")));
      } else if (notRun.has(day)) {
        cell.dataset.notRun = "";
        cell.append(el("div", "cv-nr", w.t("chart.not_run")));
      } else if (hasRoles) roleCell(view, index, day, cell, w, linked(day));
      else
        for (const lane of view.lanes)
          cell.append(laneCell(lane, index, day, w));
      row.append(cell);
      if (inWindow.has(day)) rowInWindow = true;
      if (weekdayOf(day) === 6 || n === last) {
        if (rowInWindow) {
          if (raters !== undefined) {
            // A month that ends midweek: the row's empty days first, so the
            // Week cell is always the eighth column.
            for (let pad = weekdayOf(day) + 1; pad < 7; pad++)
              row.append(el("td", "cv-pad"));
            const days = [...row.querySelectorAll<HTMLElement>("td[data-day]")]
              .map((c) => c.dataset.day!)
              .filter((d) => inWindow.has(d));
            const cell = weekCell(days, raters, awaiting, w);
            blankWeek ||= !cell.hasChildNodes();
            row.append(cell);
          }
          tbody.append(row);
        }
        rowInWindow = false;
        row = el("tr");
      }
    }
    // A month with no day of the report's window draws no table.
    if (tbody.childElementCount === 0) continue;
    table.append(thead, tbody);
    scroll.append(table);
  }
  figure.append(scroll);
  // A blank Week cell beside a named one can read as missing data
  // (capsule-viewer#1225): the line says why, on a `groups` page in the
  // calibration section's own words.
  if (blankWeek) {
    const note = el("p", "cv-k", w.t(CALENDAR_AWAITING_KEY[w.grouping]!));
    note.dataset.weekAwaiting = "";
    figure.append(note);
  }
  // Said once under the grid, never on each tile (#942, Sherlock2): how the
  // days are dated, and the cases the window leaves out, of how many.
  if (cases?.note !== undefined) {
    // A date in it never breaks at its hyphens (#942, a phone's line).
    const note = el("p", "cv-k");
    for (const [i, part] of cases.note.split(/(\d{4}-\d{2}-\d{2})/u).entries())
      if (part.length > 0)
        note.append(i % 2 === 1 ? el("span", "cv-date", part) : part);
    note.dataset.dating = "";
    figure.append(note);
  }
  const all = [...(cases?.cases?.values() ?? [])].flat();
  // The cases the window leaves out, listed so each still opens (#942).
  const outside = [...(cases?.cases?.entries() ?? [])]
    .filter(([day]) => !inWindow.has(day))
    .flatMap(([, list]) => list);
  if (outside.length > 0) {
    const wrap = el("div", "cv-day-cases");
    wrap.dataset.casesOutside = String(outside.length);
    wrap.append(
      el(
        "p",
        "cv-k",
        w.p("calendar.cases-outside", outside.length, {
          n: String(outside.length),
          total: String(all.length),
        }),
      ),
      caseLinks(outside, w),
    );
    figure.append(wrap);
  }
  if (hasRoles) {
    figure.append(legendOf(view, w, figure.querySelector(".cv-adj") !== null));
    // A case with only informational results reads "not evaluable" in the
    // calendar, which has no value of its own for it (#1044).
    if (informational && laneOf(view, "judgment") !== undefined) {
      const note = el("p", "cv-k", w.t("calendar.legend.informational"));
      note.dataset.informationalOnly = "";
      figure.append(note);
    }
    if (dated) {
      const note = el("p", "cv-k", w.t("calendar.day.dated-by-day"));
      note.dataset.datedByDay = "";
      figure.append(note);
    }
    for (const u of first.chart.units ?? []) {
      if (!u.notRun)
        figure.append(
          daySection(view, index, u.unit, w, dated, casesOn(u.unit)),
        );
      else if (casesOn(u.unit).length > 0)
        figure.append(
          daySection(view, index, u.unit, w, dated, casesOn(u.unit), true),
        );
    }
  }
  return figure;
}

// ---------------------------------------------------------------------------
// By period
// ---------------------------------------------------------------------------

interface Sum {
  value: number;
  rows: ChartRow[];
}

/** A synthetic group: the sum of several, for one Show evidence action. */
const groupOf = (sum: Sum): ChartGroup => ({
  key: {},
  value: sum.value,
  notRun: false,
  rows: sum.rows,
  runRows: [],
});

/** A week of a temporal chart's window: its days, those that did not run, and those with no case. */
interface WeekBucket {
  readonly days: string[];
  readonly notRun: Set<string>;
  readonly noCases: Set<string>;
}

/**
 * A temporal chart's window by Monday-start UTC week, in order, each week
 * with its days and which of them did not run or had no case (By period,
 * and the By day / week view's Week, capsule-viewer#801).
 */
function weeksOf(
  chart: CheckedChart,
  noCases: ReadonlySet<string>,
): Map<string, WeekBucket> {
  const weeks = new Map<string, WeekBucket>();
  for (const u of chart.units ?? []) {
    const monday = mondayOf(u.unit);
    const week = weeks.get(monday) ?? {
      days: [],
      notRun: new Set<string>(),
      noCases: new Set<string>(),
    };
    week.days.push(u.unit);
    if (u.notRun) week.notRun.add(u.unit);
    if (noCases.has(u.unit)) week.noCases.add(u.unit);
    weeks.set(monday, week);
  }
  return new Map([...weeks].sort(([a], [b]) => a.localeCompare(b)));
}

/** The small notes on a cell: days not run, and days with no case. */
function weekNotes(td: HTMLElement, all: number, none: number, w: Words): void {
  if (all - none > 0) {
    const note = el("small", "cv-nr", w.p("period.not_run_days", all - none));
    note.dataset.notRunDays = String(all - none);
    td.append(" ", note);
  }
  if (none > 0) {
    const note = el("small", "cv-nr", w.p("period.no_case_days", none));
    note.dataset.noCaseDays = String(none);
    td.append(" ", note);
  }
}

/** An empty cell: "No cases" when every day of it had none, else "Not run". */
function emptyWeekCell(
  td: HTMLElement,
  all: number,
  none: number,
  w: Words,
): void {
  if (all === none) {
    td.dataset.noCases = "";
    td.textContent = w.t("chart.no_cases");
  } else {
    td.dataset.notRun = "";
    td.textContent = w.t("chart.not_run");
  }
}

/**
 * A checked calendar by week (the By day / week view's Week,
 * capsule-viewer#801, docs/design/report-views.md section 6): one row per
 * lane, one column per Monday-start UTC week of its window, each cell the
 * lane's count summed over the week's days that ran, with Show evidence for
 * the records it counts and its days not run or with no case; a week none of
 * whose days ran reads "Not run", one every day of which had no case "No
 * cases". `noCases` is the calendar's own no-case days, as its figure marks
 * them.
 */
export function renderCalendarWeeks(
  view: CheckedCalendar,
  index: number,
  w: Words,
  noCases: ReadonlySet<string>,
): HTMLElement {
  const first = view.lanes[0]?.chart;
  const weeks =
    first === undefined
      ? new Map<string, WeekBucket>()
      : weeksOf(first, noCases);
  const mondays = [...weeks.keys()];
  const table = el("table", "cv-period");
  table.dataset.calendarWeeks = String(index);
  const head = el("tr");
  head.append(el("th"));
  for (const monday of mondays) {
    const th = el("th", undefined, w.t("period.week", { date: monday }));
    th.setAttribute("scope", "col");
    th.dataset.week = monday;
    head.append(th);
  }
  const thead = el("thead");
  thead.append(head);
  const tbody = el("tbody");
  view.lanes.forEach((lane, l) => {
    const tr = el("tr");
    tr.dataset.lane = lane.id;
    const th = el("th");
    th.setAttribute("scope", "row");
    th.append(laneLabel(lane.id, w));
    tr.append(th);
    mondays.forEach((monday, m) => {
      const week = weeks.get(monday)!;
      const td = el("td");
      td.dataset.week = monday;
      if (week.notRun.size === week.days.length)
        emptyWeekCell(td, week.notRun.size, week.noCases.size, w);
      else {
        const live = new Set(week.days.filter((d) => !week.notRun.has(d)));
        const sum: Sum = { value: 0, rows: [] };
        for (const g of lane.chart.groups) {
          if (g.notRun || !live.has(g.key.x as string)) continue;
          sum.value += g.value ?? 0;
          sum.rows.push(...g.rows);
        }
        const key = `week-${String(index)}-l${String(l)}-w${String(m)}`;
        const value = el("span", undefined, String(sum.value));
        value.dataset.chartValue = key;
        td.append(
          value,
          " ",
          valueEvidence(key, `${lane.id} ${monday}`, groupOf(sum), w),
        );
        weekNotes(td, week.notRun.size, week.noCases.size, w);
      }
      tr.append(td);
    });
    tbody.append(tr);
  });
  table.append(thead, tbody);
  // In the chart frame, whose table scrolls inside it: a long window never
  // pushes a phone's page sideways.
  const frame = el("div", "cv-view");
  const scroll = el("div", "cv-view-table");
  scroll.append(table);
  frame.append(scroll);
  return frame;
}

export function renderByPeriod(
  view: CheckedByPeriod,
  index: number,
  sha256: string,
  w: Words,
  cases?: CaseSetDays,
): HTMLElement {
  const parts = [view.count, ...view.columns];
  const figure = frame(view, index, sha256, w, parts);
  const noCases = noCaseDays(parts, cases);
  // The requirement is each chart's one key channel besides x: y on a rect,
  // color on a bar, line or point. The checker holds them to one field.
  const keyOf = (chart: CheckedChart): "x" | "y" | "color" =>
    chart.keys.find((k) => k !== "x")!;
  const field = view.count.chart.channels[keyOf(view.count.chart)]!.field!;
  // Rows are the checked values themselves (the checker holds the charts to
  // one type), ordered as the checker orders a domain.
  const requirements: Scalar[] = [];
  for (const p of parts)
    for (const g of p.chart.groups) {
      const v = g.key[keyOf(p.chart)]!;
      if (!requirements.some((r) => r === v)) requirements.push(v);
    }
  requirements.sort(compareScalar);

  // The weeks that have a day in the window, Monday first; per week, the
  // window's days in it and which of those did not run.
  // On a case-set page a day with no case is counted apart from one that did
  // not run (noCaseDays).
  const weeks = weeksOf(view.count.chart, noCases);
  const windowNotRun = (view.count.chart.units ?? []).filter(
    (u) => u.notRun,
  ).length;
  const windowNoCases = noCases.size;
  const dayNotes = (td: HTMLElement, all: number, none: number): void =>
    weekNotes(td, all, none, w);
  const emptyCell = (td: HTMLElement, all: number, none: number): void =>
    emptyWeekCell(td, all, none, w);
  const windowDays = (view.count.chart.units ?? []).length;
  const mondays = [...weeks.keys()].sort();

  const table = el("table", "cv-period");
  const top = el("tr");
  const reqHead = el("th");
  reqHead.setAttribute("scope", "col");
  reqHead.setAttribute("rowspan", "2");
  reqHead.append(code(field));
  const countHead = el("th");
  countHead.setAttribute("scope", "colgroup");
  countHead.setAttribute("colspan", String(mondays.length));
  countHead.append(code(view.count.id));
  top.append(reqHead, countHead);
  for (const col of view.columns) {
    const th = el("th");
    th.setAttribute("scope", "col");
    th.setAttribute("rowspan", "2");
    th.append(code(col.id));
    top.append(th);
  }
  const second = el("tr");
  for (const monday of mondays) {
    const th = el("th", undefined, w.t("period.week", { date: monday }));
    th.setAttribute("scope", "col");
    th.dataset.week = monday;
    second.append(th);
  }
  const thead = el("thead");
  thead.append(top, second);

  const sumOver = (
    chart: CheckedChart,
    requirement: Scalar,
    days: ReadonlySet<string> | undefined,
  ): Sum => {
    const sum: Sum = { value: 0, rows: [] };
    for (const g of chart.groups) {
      if (g.key[keyOf(chart)] !== requirement || g.notRun) continue;
      if (days !== undefined && !days.has(g.key.x as string)) continue;
      sum.value += g.value ?? 0;
      sum.rows.push(...g.rows);
    }
    return sum;
  };
  const tbody = el("tbody");
  requirements.forEach((requirement, r) => {
    const tr = el("tr");
    tr.dataset.requirement = String(requirement);
    const th = el("th", undefined, String(requirement));
    th.setAttribute("scope", "row");
    tr.append(th);
    mondays.forEach((monday, m) => {
      const week = weeks.get(monday)!;
      const td = el("td");
      td.dataset.week = monday;
      if (week.notRun.size === week.days.length) {
        emptyCell(td, week.notRun.size, week.noCases.size);
      } else {
        const key = `view-${String(index)}-r${String(r)}-w${String(m)}`;
        const live = new Set(week.days.filter((d) => !week.notRun.has(d)));
        const sum = sumOver(view.count.chart, requirement, live);
        const value = el("span", undefined, String(sum.value));
        value.dataset.chartValue = key;
        td.append(
          value,
          " ",
          valueEvidence(
            key,
            `${String(requirement)} ${monday}`,
            groupOf(sum),
            w,
          ),
        );
        dayNotes(td, week.notRun.size, week.noCases.size);
      }
      tr.append(td);
    });
    view.columns.forEach((col, c) => {
      const td = el("td");
      td.dataset.column = col.id;
      if (windowNotRun === windowDays) {
        emptyCell(td, windowNotRun, windowNoCases);
      } else {
        const key = `view-${String(index)}-r${String(r)}-c${String(c)}`;
        const sum = sumOver(col.chart, requirement, undefined);
        const value = el("span", undefined, String(sum.value));
        value.dataset.chartValue = key;
        td.append(
          value,
          " ",
          valueEvidence(
            key,
            `${String(requirement)} ${col.id}`,
            groupOf(sum),
            w,
          ),
        );
        dayNotes(td, windowNotRun, windowNoCases);
      }
      tr.append(td);
    });
    tbody.append(tr);
  });
  table.append(thead, tbody);
  const scroll = el("div", "cv-view-table");
  scroll.append(table);
  figure.append(scroll);
  return figure;
}

// ---------------------------------------------------------------------------
// Timeline: one row per lane, a mark on each day that has a count
// ---------------------------------------------------------------------------

const TL = { left: 150, right: 12, top: 22, row: 44, w: 760 };

/** A lane's row label: the wording pack's `lane.<id>.title` when it has one, else the id as code. */
function laneLabel(id: string, w: Words): HTMLElement | string {
  const word = w.section3(`lane.${id}.title`);
  return word ?? code(id);
}

export function renderTimeline(
  view: CheckedTimeline,
  index: number,
  sha256: string,
  w: Words,
  cases?: CaseSetDays,
): HTMLElement {
  const figure = frame(view, index, sha256, w, view.lanes);
  const noCases = noCaseDays(view.lanes, cases);
  const units = view.lanes[0]!.chart.units ?? [];
  const plotW = TL.w - TL.left - TL.right;
  const band = plotW / Math.max(1, units.length);
  const height = TL.top + TL.row * view.lanes.length + 6;
  const root = svgEl("svg", {
    viewBox: `0 0 ${String(TL.w)} ${String(height)}`,
    class: "cv-timeline",
    "aria-hidden": "true",
    focusable: "false",
  });
  const dayAt = new Map(units.map((u, i) => [u.unit, i]));
  const text = (
    label: string,
    attrs: Record<string, string | number>,
  ): void => {
    const t = svgEl("text", { class: "cv-tl-text", ...attrs });
    t.textContent = label;
    root.append(t);
  };
  // Not-run days: a hatched band the height of the plot, no mark in it.
  units.forEach((u, i) => {
    if (!u.notRun) return;
    const rect = svgEl("rect", {
      x: (TL.left + band * i).toFixed(2),
      y: TL.top - 6,
      width: band.toFixed(2),
      height: TL.row * view.lanes.length,
      class: "cv-tl-notrun",
    });
    rect.setAttribute(
      noCases.has(u.unit) ? "data-no-cases" : "data-not-run",
      u.unit,
    );
    root.append(rect);
  });
  if (units.length > 0)
    for (const at of [0, Math.floor((units.length - 1) / 2), units.length - 1])
      text(units[at]!.unit, {
        x: (TL.left + band * at + band / 2).toFixed(2),
        y: 12,
        "text-anchor":
          at === 0 ? "start" : at === units.length - 1 ? "end" : "middle",
      });
  view.lanes.forEach((lane, row) => {
    const mid = TL.top + TL.row * row + TL.row / 2;
    root.append(
      svgEl("line", {
        x1: TL.left,
        x2: TL.w - TL.right,
        y1: mid,
        y2: mid,
        class: "cv-tl-axis",
      }),
    );
    const word = w.section3(`lane.${lane.id}.title`);
    text(word ?? lane.id, {
      x: 0,
      y: mid + 4,
      class: word === undefined ? "cv-tl-text cv-tl-lane" : "cv-tl-text",
    });
    const key = lane.classes === undefined ? undefined : keyOf(lane.chart);
    // One mark per day and class, its size the day's total in that class, so
    // two values of one class never draw over each other.
    const totals = new Map<string, number>();
    for (const g of lane.chart.groups) {
      if (g.notRun || (g.value ?? 0) === 0 || !dayAt.has(String(g.key.x)))
        continue;
      const cls =
        key === undefined ? "open" : lane.classes![String(g.key[key])]!;
      const id = `${String(g.key.x)}|${cls}`;
      totals.set(id, (totals.get(id) ?? 0) + g.value!);
    }
    for (const [id, total] of totals) {
      const [day, cls] = id.split("|") as [string, ValueClass];
      // The classes present on that day, spread about the day's centre.
      const present = (["good", "bad", "open"] as const).filter((c) =>
        totals.has(`${day}|${c}`),
      );
      const slot = present.indexOf(cls) - (present.length - 1) / 2;
      const cx = TL.left + band * dayAt.get(day)! + band / 2 + 8 * slot;
      const n = Math.min(total, 5);
      const mark =
        lane.mark === "diamond"
          ? svgEl("path", {
              d: `M${cx.toFixed(2)} ${String(mid - 6)} l6 6 l-6 6 l-6 -6 z`,
              class: `cv-tl-mark cv-tl-${cls}`,
            })
          : svgEl("line", {
              x1: cx.toFixed(2),
              x2: cx.toFixed(2),
              y1: mid - 4 - 3 * n,
              y2: mid + 4 + 3 * n,
              class: `cv-tl-mark cv-tl-tick cv-tl-${cls}`,
            });
      mark.setAttribute("data-day", day);
      root.append(mark);
    }
  });
  const scroll = el("div", "cv-view-table");
  scroll.append(root);
  figure.append(scroll);

  // The text alternative: each lane's marks as a list, each count with Show evidence.
  const lists = el("div", "cv-tl-lists");
  view.lanes.forEach((lane) => {
    const block = el("div", "cv-tl-lane");
    block.dataset.lane = lane.id;
    const head = el("p", "cv-k");
    head.append(laneLabel(lane.id, w));
    block.append(head);
    const list = el("ul");
    const key = keyOf(lane.chart);
    lane.chart.groups.forEach((g, gi) => {
      if (g.notRun || (g.value ?? 0) === 0) return;
      const item = el("li");
      const evidenceKey = `view-${String(index)}-${lane.id}-g${String(gi)}`;
      const name = [g.key.x, g.key[key]]
        .filter((v) => v !== undefined)
        .join(" · ");
      const value = el("span", undefined, String(g.value));
      value.dataset.chartValue = evidenceKey;
      item.append(
        `${String(g.key.x)} `,
        ...(lane.chart.keys.some((k) => k !== "x")
          ? [el("span", "cv-lane-key", `${String(g.key[key])} × `)]
          : []),
        value,
        " ",
        valueEvidence(evidenceKey, `${lane.id} ${name}`, g, w),
      );
      list.append(item);
    });
    block.append(list);
    if (list.children.length === 0)
      block.append(el("p", "cv-nr", w.t("chart.evidence.none")));
    const notRun = (lane.chart.units ?? []).filter(
      (u) => u.notRun && !noCases.has(u.unit),
    ).length;
    if (notRun > 0)
      block.append(el("p", "cv-nr", w.p("period.not_run_days", notRun)));
    if (noCases.size > 0)
      block.append(el("p", "cv-nr", w.p("period.no_case_days", noCases.size)));
    lists.append(block);
  });
  figure.append(lists);
  return figure;
}

// ---------------------------------------------------------------------------
// Co-failure: which requirements fail together
// ---------------------------------------------------------------------------

export function renderCoFailure(
  view: CheckedCoFailure,
  index: number,
  sha256: string,
  w: Words,
): HTMLElement {
  const figure = frame(view, index, sha256, w, [view.count]);
  figure.append(
    el("p", "cv-cofail-total", w.p("cofail.failing", view.failing)),
  );
  const table = el("table", "cv-cofail");
  const head = el("tr");
  const corner = el("th");
  corner.append(code(view.subject));
  head.append(corner);
  for (const req of view.requirements) {
    const th = el("th", undefined, String(req));
    th.setAttribute("scope", "col");
    head.append(th);
  }
  const thead = el("thead");
  thead.append(head);
  const tbody = el("tbody");
  view.requirements.forEach((req, a) => {
    const tr = el("tr");
    const th = el("th", undefined, String(req));
    th.setAttribute("scope", "row");
    tr.append(th);
    view.requirements.forEach((other, b) => {
      const cell = view.cells[a]![b]!;
      const td = el("td");
      if (a === b) td.dataset.diagonal = "";
      td.dataset.cofail = `${String(req)}|${String(other)}`;
      const key = `view-${String(index)}-co-${String(a)}-${String(b)}`;
      const value = el("span", undefined, String(cell.subjects));
      value.dataset.chartValue = key;
      td.append(
        value,
        " ",
        valueEvidence(
          key,
          `${String(req)} · ${String(other)}`,
          {
            key: {},
            value: cell.subjects,
            notRun: false,
            rows: cell.rows,
            runRows: [],
          },
          w,
        ),
      );
      tr.append(td);
    });
    tbody.append(tr);
  });
  table.append(thead, tbody);
  const scroll = el("div", "cv-view-table");
  scroll.append(table);
  figure.append(scroll);
  return figure;
}

/** Each drawn calendar's checked view, by its figure: read by a module that decorates the calendar by lane role (#943), never drawn. */
const calendars = new WeakMap<HTMLElement, CheckedCalendar>();

/** The checked calendar a figure `renderView` drew, or undefined. */
export const calendarOf = (figure: HTMLElement): CheckedCalendar | undefined =>
  calendars.get(figure);

export function renderView(
  view: CheckedView,
  index: number,
  sha256: string,
  w: Words,
  cases?: CaseSetDays,
  informational = false,
): HTMLElement {
  switch (view.view) {
    case "calendar": {
      const figure = renderCalendar(
        view,
        index,
        sha256,
        w,
        cases,
        informational,
      );
      calendars.set(figure, view);
      return figure;
    }
    case "timeline":
      return renderTimeline(view, index, sha256, w, cases);
    case "co-failure":
      return renderCoFailure(view, index, sha256, w);
    case "by-period":
      return renderByPeriod(view, index, sha256, w, cases);
  }
}

/**
 * Once the page's modules have drawn their cards (#942): a calendar case
 * link whose case has no card on the page points at the record that names
 * the case instead, or, with none, becomes the plain case id, so no link
 * on the page, followed or copied, leads to an address that holds nothing.
 */
export function settleCaseLinks(root: ParentNode): void {
  for (const link of root.querySelectorAll<HTMLAnchorElement>(
    ".cv-day-cases a[data-case]",
  )) {
    if (caseHasHome(link, link.dataset.case!)) continue;
    const record = link.dataset.record;
    if (record !== undefined)
      link.setAttribute("href", `#${recordAddress(record)}`);
    else link.replaceWith(...link.childNodes);
  }
}

/**
 * The report frames' sideways scrollers (capsule-viewer#994), in a frame or
 * in the core's charts beside it (`.cv-charts`): a rules table's `.tscroll`,
 * a view's table box, a chart's table, and a table the shell made a scroller
 * under 760 px (emitter-shell.html). A scroller is one of these only while
 * its computed overflow-x scrolls.
 */
const SCROLLERS =
  ":is(.oi, .cc, .cv-charts) :is(.tscroll, .cv-view-table, .cv-chart-table, table)";

/** Each document's scan, once its listeners are in, so a later report draw only asks for a scan. */
const cueing = new WeakMap<Document, () => void>();

/**
 * Keep `data-scroll-cue` on each report scroller that hides content sideways
 * (capsule-viewer#994): `right`, `left right` or `left`, naming the sides
 * with hidden content, and no attribute when nothing is hidden. The frame
 * stylesheets fade those edges (report-front-styles.ts `scrollCss`), so a
 * phone reader sees that a table goes on; a page whose tables fit (1280 px)
 * carries none.
 *
 * One set of listeners per document, put in by the first call; every call
 * asks for a scan. A scan re-reads every report frame, so a frame drawn,
 * moved into its slot or replaced after this call needs nothing of its own,
 * and no listener holds a removed subtree. A scan runs, one per frame, after
 * nodes are added or removed under the body (a report drawn or replaced, a
 * row's or card's body built), a resize of the page or the body (a row or
 * card opening grows it), a toggle, a click and a hash change (a calendar
 * day's records shown by `:target`); a scroll updates only the scroller that
 * moved. No-op where nothing is laid out (no ResizeObserver, as in jsdom).
 */
export function installScrollCues(doc: Document): void {
  const view = doc.defaultView;
  if (view === null || typeof view.ResizeObserver !== "function") return;
  const known = cueing.get(doc);
  if (known !== undefined) {
    known();
    return;
  }
  const mark = (node: HTMLElement): void => {
    const hidden = node.scrollWidth - node.clientWidth;
    const overflow = view.getComputedStyle(node).overflowX;
    const sides: string[] = [];
    if (hidden > 1 && (overflow === "auto" || overflow === "scroll")) {
      if (node.scrollLeft > 1) sides.push("left");
      if (node.scrollLeft < hidden - 1) sides.push("right");
    }
    const cue = sides.join(" ");
    if (cue === "") node.removeAttribute("data-scroll-cue");
    else if (node.getAttribute("data-scroll-cue") !== cue)
      node.setAttribute("data-scroll-cue", cue);
  };
  let queued = false;
  const scan = (): void => {
    queued = false;
    for (const node of doc.querySelectorAll<HTMLElement>(SCROLLERS)) mark(node);
  };
  const queue = (): void => {
    if (queued) return;
    queued = true;
    view.requestAnimationFrame(scan);
  };
  cueing.set(doc, queue);
  doc.addEventListener(
    "scroll",
    (event) => {
      const target = event.target;
      if (target instanceof view.HTMLElement && target.matches(SCROLLERS))
        mark(target);
    },
    { capture: true, passive: true },
  );
  for (const type of ["toggle", "click"])
    doc.addEventListener(type, queue, { capture: true, passive: true });
  view.addEventListener("hashchange", queue);
  view.addEventListener("resize", queue);
  if (doc.body !== null) {
    new view.ResizeObserver(queue).observe(doc.body);
    // Only added and removed nodes: the cue's own attribute changes no list.
    new view.MutationObserver(queue).observe(doc.body, {
      childList: true,
      subtree: true,
    });
  }
  queue();
}
