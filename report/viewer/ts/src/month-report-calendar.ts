// SPDX-License-Identifier: Apache-2.0
/**
 * The month page's calendar (actionstate#3655): one tile a day of the stated
 * period with its conversation count and, per tier, one dot a group, and the
 * day's conversations under it. A day the report does not say ran or not is
 * drawn by what its records hold; nothing is filled in.
 */
import type { ComplianceModel } from "./compliance.js";
import type { OutcomeReportModel } from "@action-state-group/agent-action-capsule";
import {
  criterionState,
  type Period,
  type State,
  conversationsOf,
} from "./month-report-rows.js";
import { monthWord } from "./month-report-wording.js";
import {
  renderCasePanel,
  type BlindPair,
  type PanelCase,
  type PanelCheck,
} from "./month-report-checks.js";

/** One rule checked in one conversation. */
export interface DayCheck extends PanelCheck {
  readonly group: string;
}

export interface DayCase extends PanelCase {
  readonly id: string;
  readonly checks: readonly DayCheck[];
}

export interface CalendarModel {
  readonly period: Period;
  readonly cases: readonly DayCase[];
  /** The groups a dot can stand for, in page order, with the short name each is known by. */
  readonly groups: readonly { readonly key: string; readonly name: string }[];
  /** A week column counting the checks not met: drawn where the rows are rules. */
  readonly weekTotals: boolean;
  /** Days the report says did not run. */
  readonly notRun?: ReadonlySet<string>;
  /** Blind checks sealed for a day. */
  readonly blind?: ReadonlyMap<string, number>;
  /** The re-grade pairs, shown in a conversation's panel. */
  readonly pairs?: readonly BlindPair[];
}

export function casesOfObligations(model: ComplianceModel): readonly DayCase[] {
  const rules = new Map(
    model.obligations.flatMap((o) =>
      o.rows.map((row) => [row.criterionId, { group: o.key, row }]),
    ),
  );
  return model.sessions.map((session) => ({
    id: session.conversationId,
    label: session.conversationId,
    day: session.day,
    transcript: session.transcript,
    checks: session.tests.flatMap((test) => {
      const found = rules.get(test.criterionId);
      const state = criterionState(test.verdict, test.tier);
      return found === undefined || state === undefined
        ? []
        : [
            {
              group: found.group,
              rule: found.row.name,
              tier: test.tier,
              state,
              ...(test.claim === undefined ? {} : { claimId: test.claim.id }),
              ...(test.rationale === undefined
                ? {}
                : { rationale: test.rationale }),
            },
          ];
    }),
  }));
}

export function casesOfLines(model: OutcomeReportModel): readonly DayCase[] {
  const labels = new Map(
    model.terms.checks.flatMap((check) =>
      check.criteria.map((c) => [`${check.id}.${c.id}`, c.label]),
    ),
  );
  return conversationsOf(model).map((conversation) => ({
    id: conversation.conversationId,
    label: conversation.conversationId,
    day: conversation.day,
    transcript: conversation.transcript,
    checks: conversation.criteria.flatMap((criterion) => {
      const tier = String(criterion.claim?.tier ?? "");
      const state = criterionState(criterion.verdict, tier);
      const label = labels.get(`${criterion.checkId}.${criterion.criterionId}`);
      return state === undefined || label === undefined
        ? []
        : [
            {
              group: criterion.checkId,
              rule: label,
              tier,
              state,
              ...(criterion.claim === undefined
                ? {}
                : { claimId: criterion.claim.id }),
              ...(criterion.rationale === undefined
                ? {}
                : { rationale: criterion.rationale }),
            },
          ];
    }),
  }));
}

/**
 * The blind checks each day holds, from the adjudication records' own times.
 * The Result carries no claim for them, so they are read from the bundle's
 * disclosures, which the page's verification checks against the records.
 */
export function blindDaysOf(bundle: {
  readonly disclosures?: unknown;
}): ReadonlyMap<string, number> {
  const days = new Map<string, number>();
  for (const disclosed of Object.values(bundle.disclosures ?? {})) {
    const record = (disclosed as { agent_input?: unknown }).agent_input as {
      record_type?: unknown;
      event_time_claim?: unknown;
    } | null;
    if (record?.record_type !== "adjudication") continue;
    const at = record.event_time_claim;
    if (typeof at !== "string" || !/^\d{4}-\d{2}-\d{2}/u.test(at)) continue;
    const day = at.slice(0, 10);
    days.set(day, (days.get(day) ?? 0) + 1);
  }
  return days;
}

/** What one dot says of a group's checks of one tier on one day. */
export type Dot = "void" | "miss" | "pass" | "limit";

/** Neither met nor not met: what turns a dot amber, and what a day's line counts as "other". */
const isOther = (c: DayCheck): boolean =>
  c.state !== "met" && c.state !== "not-met";

export function dotOf(checks: readonly DayCheck[]): Dot {
  if (checks.length === 0) return "void";
  if (checks.some((c) => c.state === "not-met")) return "miss";
  return checks.some(isOther) ? "limit" : "pass";
}

const DAY = 86_400_000;
const WEEKDAYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const TIERS = ["recomputed", "judged"];

function make<K extends keyof HTMLElementTagNameMap>(
  doc: Document,
  tag: K,
  className = "",
  ...kids: (Node | string | undefined)[]
): HTMLElementTagNameMap[K] {
  const e = doc.createElement(tag);
  if (className !== "") e.className = className;
  for (const kid of kids) if (kid !== undefined) e.append(kid);
  return e;
}

const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);

/** Every month the period touches, as `YYYY-MM`. */
function monthsOf(period: Period): string[] {
  const months: string[] = [];
  const to = Date.parse(`${period.to}T00:00:00Z`);
  for (let ms = Date.parse(`${period.from}T00:00:00Z`); ms <= to; ms += DAY) {
    const month = iso(ms).slice(0, 7);
    if (months.at(-1) !== month) months.push(month);
  }
  return months;
}

function caseLine(entry: DayCase, group: string): string {
  const checks = entry.checks.filter((c) => group === "" || c.group === group);
  const notMet = checks.filter((c) => c.state === "not-met").length;
  // The checks neither met nor failed are counted too, so "0 not met" never
  // reads as clean.
  const other = checks.filter(isOther).length;
  const said =
    checks.length === 1
      ? monthWord(`state.${checks[0]!.state}`)
      : [
          monthWord("month-calendar.case.not-met", { n: String(notMet) }),
          ...(other > 0
            ? [monthWord("month-calendar.case.other", { n: String(other) })]
            : []),
        ].join(" · ");
  return `${entry.label} · ${said}`;
}

export { MONTH_CALENDAR_CSS } from "./month-report-styles.js";

/**
 * Whether every day of the period reads the same: conversations on each, the
 * same checks with the same results, no day that did not run and no blind
 * mark (actionstate#2374). Such a grid says nothing the report's figures do not.
 */
function everyDayTheSame(model: CalendarModel): boolean {
  const seen = new Set<string>();
  const to = Date.parse(`${model.period.to}T00:00:00Z`);
  for (
    let ms = Date.parse(`${model.period.from}T00:00:00Z`);
    ms <= to;
    ms += DAY
  ) {
    const day = iso(ms);
    if (model.notRun?.has(day) === true || (model.blind?.get(day) ?? 0) > 0)
      return false;
    const cases = model.cases.filter((c) => c.day === day);
    if (cases.length === 0) return false;
    const checks = cases
      .flatMap((c) => c.checks)
      .map((c) => JSON.stringify([c.group, c.rule, c.tier, c.state]))
      .sort();
    seen.add(JSON.stringify([cases.length, checks]));
  }
  return seen.size === 1;
}

export function renderMonthCalendar(
  doc: Document,
  model: CalendarModel,
): HTMLElement {
  const root = make(doc, "section", "cv-month-cal");
  // A conversation dated outside the period is still said below a grid.
  const inside = model.cases.every(
    (c) => c.day >= model.period.from && c.day <= model.period.to,
  );
  if (inside && everyDayTheSame(model)) return root;
  const picker = make(doc, "select");
  picker.setAttribute("aria-label", monthWord("month-calendar.focus"));
  picker.append(make(doc, "option", "", monthWord("month-calendar.focus.all")));
  for (const group of model.groups)
    picker.append(make(doc, "option", "", group.name));
  const guide = make(doc, "div", "cv-month-guide");
  const grid = make(doc, "div", "cv-month-grid");
  const tray = make(doc, "div", "cv-month-tray");
  if (model.weekTotals) grid.classList.add("weekly");
  // A group with no verdict of met or not met in the month takes a dot only when picked.
  const main = model.groups.filter((g) =>
    model.cases.some((c) =>
      c.checks.some(
        (k) =>
          k.group === g.key && (k.state === "met" || k.state === "not-met"),
      ),
    ),
  );
  const dotted: ((keys: CalendarModel["groups"]) => void)[] = [];
  const focus = () =>
    picker.selectedIndex > 0 ? model.groups[picker.selectedIndex - 1]!.key : "";

  function open(day: string, from: HTMLElement): void {
    const back = make(doc, "button", "", monthWord("month-calendar.back"));
    back.type = "button";
    back.addEventListener("click", () => {
      tray.replaceChildren();
      from.focus();
    });
    const group = focus();
    const cases = model.cases.filter(
      (c) =>
        c.day === day &&
        (group === "" || c.checks.some((k) => k.group === group)),
    );
    tray.replaceChildren(
      back,
      make(doc, "h3", "", day),
      cases.length === 0
        ? make(
            doc,
            "p",
            "",
            monthWord(
              group === ""
                ? "month-calendar.no-check"
                : "month-calendar.no-check.rule",
            ),
          )
        : make(doc, "ul", "", ...cases.map((c) => caseItem(c, group))),
    );
  }

  // A conversation's line opens its panel in place of the day's list.
  function caseItem(entry: DayCase, group: string): HTMLElement {
    const link = make(doc, "button", "cv-month-link", caseLine(entry, group));
    link.type = "button";
    link.addEventListener("click", () => {
      const list = [...tray.childNodes];
      tray.replaceChildren(
        renderCasePanel(
          doc,
          entry,
          model.pairs ?? [],
          () => {
            tray.replaceChildren(...list);
            link.focus();
          },
          undefined,
          (check) => group !== "" && (check as DayCheck).group === group,
        ),
      );
    });
    return make(doc, "li", "", link);
  }

  function tile(day: string, n: number): HTMLElement {
    if (day < model.period.from || day > model.period.to)
      return make(doc, "div", "cv-month-day out", String(n));
    const cases = model.cases.filter((c) => c.day === day);
    const notRun = model.notRun?.has(day) === true;
    const button = make(doc, "button", "cv-month-day", String(n));
    button.type = "button";
    button.dataset.day = day;
    button.append(
      make(doc, "b", "", cases.length === 0 ? "—" : String(cases.length)),
    );
    if (notRun) button.classList.add("off");
    if ((model.blind?.get(day) ?? 0) > 0) {
      const mark = make(doc, "span", "cv-month-blind", "◆");
      mark.title = monthWord("month-calendar.blind");
      button.append(mark);
    }
    button.addEventListener("click", () => open(day, button));
    const checks = cases.flatMap((c) => c.checks);
    if (checks.length === 0) return button;
    const dots = make(doc, "span", "cv-month-dots");
    button.append(dots);
    dotted.push((keys) => {
      dots.replaceChildren();
      // Both tiers' rows are always drawn, so a row's place says its tier. A
      // check with no tier (a rule with no claim) gets a row of its own: it is
      // neither tier's, and its group never reads as all met without it.
      const untiered = checks.some((c) => !TIERS.includes(c.tier));
      for (const tier of untiered ? ["recomputed", "", "judged"] : TIERS) {
        const of = checks.filter((c) =>
          tier === "" ? !TIERS.includes(c.tier) : c.tier === tier,
        );
        const band = make(doc, "span", `cv-month-band ${tier || "untiered"}`);
        for (const g of keys) {
          const set = of.filter((c) => c.group === g.key);
          const mark = make(doc, "span", `cv-month-dot ${dotOf(set)}`);
          const states = [
            ...new Set(set.map((c) => monthWord(`state.${c.state}`))),
          ];
          mark.setAttribute("role", "img");
          // "No claim" is said of a group that has the gap, never of the
          // empty place beside it.
          mark.title = [
            g.name,
            ...(tier !== ""
              ? [monthWord(`tier.${tier}`)]
              : set.length > 0
                ? [monthWord("month-calendar.no-claim")]
                : []),
            states.join(", ") || monthWord("month-calendar.no-row"),
          ].join(" · ");
          mark.setAttribute("aria-label", mark.title);
          band.append(mark);
        }
        dots.append(band);
      }
    });
    return button;
  }

  // A conversation the report dates on no day of its period has no tile: it is
  // said, and never placed.
  const undated = model.cases.filter(
    (c) => !(c.day >= model.period.from && c.day <= model.period.to),
  ).length;
  if (undated > 0 && undated === model.cases.length) {
    root.append(
      make(doc, "h2", "", monthWord("month-calendar.title")),
      make(
        doc,
        "p",
        "cv-month-undated",
        monthWord("month-calendar.undated.all"),
      ),
    );
    return root;
  }

  const months = monthsOf(model.period);
  for (const month of months) {
    // With more than one month, the day numbers say which only under a name.
    if (months.length > 1) grid.append(make(doc, "b", "cv-month-name", month));
    for (const day of WEEKDAYS)
      grid.append(make(doc, "small", "", monthWord(`month-calendar.${day}`)));
    if (model.weekTotals)
      grid.append(make(doc, "small", "", monthWord("state.not-met")));
    const first = Date.parse(`${month}-01T00:00:00Z`);
    const lead = (new Date(first).getUTCDay() + 6) % 7;
    for (let i = 0; i < lead; i++) grid.append(make(doc, "span"));
    let week: string[] = [];
    let column = lead;
    for (let ms = first; iso(ms).startsWith(month); ms += DAY) {
      const day = iso(ms);
      grid.append(tile(day, new Date(ms).getUTCDate()));
      week.push(day);
      column += 1;
      const last = !iso(ms + DAY).startsWith(month);
      if (column < 7 && !last) continue;
      if (column < 7)
        for (; column < 7; column++) grid.append(make(doc, "span"));
      if (model.weekTotals) {
        const inside = week.filter(
          (d) => d >= model.period.from && d <= model.period.to,
        );
        const misses = model.cases
          .filter((c) => inside.includes(c.day))
          .flatMap((c) => c.checks)
          .filter((c) => c.state === "not-met").length;
        grid.append(
          make(
            doc,
            "b",
            "cv-month-week",
            inside.length === 0 ? "" : String(misses),
          ),
        );
      }
      week = [];
      column = 0;
    }
  }

  function refresh(): void {
    const key = focus();
    const keys = key === "" ? main : model.groups.filter((g) => g.key === key);
    guide.replaceChildren(
      make(doc, "small", "", monthWord("month-calendar.dots")),
      ...keys.map((g, i) =>
        make(doc, "span", "", make(doc, "b", "", String(i + 1)), ` ${g.name}`),
      ),
    );
    for (const draw of dotted) draw(keys);
  }
  picker.addEventListener("change", () => {
    tray.replaceChildren();
    refresh();
  });
  refresh();
  root.append(
    make(doc, "h2", "", monthWord("month-calendar.title")),
    picker,
    guide,
    // Each line names only what this calendar can draw.
    ...[
      grid.querySelector(".cv-month-band.untiered") !== null
        ? "rows.no-claim"
        : "rows",
      "colors",
    ].map((line) =>
      make(
        doc,
        "p",
        "cv-month-legend",
        monthWord(`month-calendar.legend.${line}`),
      ),
    ),
    // The blind mark is explained only where a tile carries it.
    make(
      doc,
      "p",
      "cv-month-legend",
      [
        ...(grid.querySelector(".cv-month-blind") === null
          ? []
          : [monthWord("month-calendar.legend.blind")]),
        monthWord("month-calendar.legend.empty"),
      ].join(" · "),
    ),
    ...(grid.querySelector(".cv-month-day.off") === null
      ? []
      : [
          make(
            doc,
            "p",
            "cv-month-legend",
            monthWord("month-calendar.legend.off"),
          ),
        ]),
    grid,
    tray,
  );
  if (undated > 0)
    root.append(
      make(
        doc,
        "p",
        "cv-month-undated",
        monthWord("month-calendar.undated", { n: String(undated) }),
      ),
    );
  return root;
}
