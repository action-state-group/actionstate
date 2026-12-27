// SPDX-License-Identifier: Apache-2.0
/**
 * The views of one contract report (capsule-viewer#801,
 * docs/design/report-views.md section 6) other than All obligations, which
 * each grouping draws itself: By day / week, By contact and By obligation.
 * Each is built from what the grouping hands it (`ViewSource`): the claims
 * its requirement table counts, its requirements in that table's order, and
 * its cases, each with the grouping's own card builder. A view partitions
 * those claims into groups, a catch-all group included, so every view's
 * totals by verdict equal the table's; it names a case in a group as a
 * compact row that links to the case's one card in the view's own
 * conversation list, at the panel's foot.
 */
import { derivedText } from "./report-marks.js";
import type { Words } from "./contract-report-wording.js";
import { choiceGroup, type ViewName } from "./report-front.js";
import { byCaseNumber, caseAddress, caseHref } from "./report-levels.js";
import {
  calendarOf,
  mondayOf,
  renderCalendarWeeks,
} from "./report-view-render.js";
import type { SubjectHistory } from "./subject-history.js";

/**
 * All obligations' own region, which a grouping draws its L1 into in place
 * of the host's (capsule-viewer#801), the slot the core puts the By day /
 * week view's charts in, and the copy as the caller stated it.
 */
export interface ViewRegions {
  readonly L1: HTMLElement;
  readonly daySlot: HTMLElement;
  readonly statedCopy?: "private" | "shared";
}

/**
 * The producer's subject history as this page may group it (capsule-viewer#801,
 * Contacts): an operator-tier slice groups its conversations only on a page
 * stated to be the holder's own copy (the caller's `trust.copy` is
 * `private`); on any other page it is not drawn, so a page that does not
 * say whose copy it is never groups holder-only data. A shared slice salted
 * per share groups on every page, as `readSubjectHistory` reads it.
 */
export function gateSubjectHistory(
  slice: SubjectHistory | undefined,
  statedCopy: "private" | "shared" | undefined,
): SubjectHistory | undefined {
  if (slice === undefined) return undefined;
  if (slice.tier === "operator" && statedCopy !== "private") return undefined;
  return slice;
}

/** A claim as the views count it: its id, its case (none on the generic page), its requirement's key and its verdict. */
export interface ViewClaim {
  readonly id: string;
  readonly caseId?: string;
  readonly requirement: string;
  readonly verdict: string;
}

/** A requirement, keyed by (contract_ref, requirement_ref), as the requirement table names it. */
export interface ViewRequirement {
  readonly key: string;
  readonly label: string;
  /** The requirement's decided obligation card, where the grouping has one (the EU obligation card). */
  readonly card?: () => HTMLElement | undefined;
}

/** A case: its id, its name as its card names it, and the grouping's builder of its card. */
export interface ViewCase {
  readonly id: string;
  readonly name: string;
  readonly card: () => HTMLElement;
  /**
   * The case's status as the Conversations filter reads it (`caseFilter`):
   * the grouping's own conversation or session status. Absent on a page
   * that has no such status; the case then shows under "All" only.
   */
  readonly status?: string;
}

/** What a grouping hands the views. */
export interface ViewSource {
  readonly requirements: readonly ViewRequirement[];
  readonly claims: readonly ViewClaim[];
  /** In the order the grouping lists them; empty on the generic page. */
  readonly cases: readonly ViewCase[];
  /** The generic page's row for a claim, which each view draws once; undefined on a page with cases. */
  readonly claimRow?: (claim: ViewClaim) => HTMLElement;
  /** Lines a case row draws beside a claim's verdict (a differing second judgment, actionstate#3585). */
  readonly caseNotes?: (claimId: string) => readonly HTMLElement[];
  /**
   * The cards draw a rule row per case whose id is `ruleAddress(case,
   * requirement)`, so a By-rule row's case link lands on that rule (#1281).
   */
  readonly ruleRows?: boolean;
  /** The page shows sealed re-grades of these verdicts. */
  readonly regraded?: boolean;
  /**
   * Each case's contact (Contacts, below) as its full key, which groups the
   * view and never reaches the page, or undefined: the case records no
   * contact. `contactLabel` gives what the page prints for it.
   */
  readonly contactOf?: (caseId: string) => string | undefined;
  /** The pseudonymous label a contact's key prints as (its short form). */
  readonly contactLabel?: (key: string) => string;
  /**
   * Whether the case's contact is recorded but this copy does not group it
   * (a subject history the copy may not group): such a case reads "Contact
   * withheld in this copy", never "No contact recorded" (Sherlock2,
   * capsule-viewer#801 wording review).
   */
  readonly contactWithheld?: (caseId: string) => boolean;
  /** What the By contact view shows above its groups (the Same customer timeline), if anything. */
  readonly contactExtra?: () => HTMLElement | undefined;
  /** What the By obligation view shows above its pick (the EU cards' heading and the obligations no session decided), if anything. */
  readonly obligationHead?: () => HTMLElement | undefined;
  /**
   * The module's word for a verdict its requirement table draws beyond the
   * four the views name (failed verification, evidence missing, not yet in
   * force), so each view says what that table says of the same claim.
   */
  readonly verdictWord?: (verdict: string) => string | undefined;
}

/**
 * The Conversations Status filter's choices after "All" (#2421): the
 * conversation-level statuses a reader asks for. A conversation that is
 * unverified counts as one the page could not decide; one where nothing
 * applied (or only informational rules did) is in "All" only.
 */
export const STATUS_FILTERS = ["met", "missed", "undecided"] as const;
export type StatusFilter = (typeof STATUS_FILTERS)[number];

/** The `data-case-status` of a conversation no filter names: shown under "All" only, hidden by every other. */
export const ALL_ONLY = "all-only";

/** The filter a conversation or session status falls under, or undefined for "All" only. */
export function caseFilter(
  status: string | undefined,
): StatusFilter | undefined {
  switch (status) {
    case "resolved":
    case "met":
      return "met";
    case "missed":
      return "missed";
    case "undecided":
    case "unverified":
      return "undecided";
    default:
      return undefined;
  }
}

/** The verdicts in the order every view counts them; any other verdict follows, by the module's word for it (`ViewSource.verdictWord`). */
const VERDICTS = ["met", "not_met", "not_evaluable", "out_of_scope"];

function el(tag: string, className = "", text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

/**
 * A verdict's count, with its word. "Could not decide" names what it counts,
 * rule checks, since the page's headline counts conversations.
 */
const verdictCount = (
  verdict: string,
  n: number,
  w: Words,
  source: ViewSource,
): string =>
  verdict === "not_evaluable"
    ? w.p("front.agg.count.not_evaluable", n, { n: String(n) })
    : `${verdictWord(verdict, w, source)} ${String(n)}`;

const verdictWord = (verdict: string, w: Words, source: ViewSource): string =>
  VERDICTS.includes(verdict)
    ? w.t(`front.agg.bucket.${verdict}`)
    : capitalized(source.verdictWord?.(verdict) ?? verdict);

/** A module's verdict word at the head of a count, as the views' own words are ("Met 3"). */
const capitalized = (word: string): string =>
  word.charAt(0).toLocaleUpperCase("en-US") + word.slice(1);

/** Each verdict and how many of `claims` carry it, in the views' order. */
export function tally(
  claims: readonly ViewClaim[],
): readonly (readonly [string, number])[] {
  const counts = new Map<string, number>();
  for (const claim of claims)
    counts.set(claim.verdict, (counts.get(claim.verdict) ?? 0) + 1);
  return [...counts].sort(
    ([a], [b]) =>
      (VERDICTS.includes(a) ? VERDICTS.indexOf(a) : VERDICTS.length) -
        (VERDICTS.includes(b) ? VERDICTS.indexOf(b) : VERDICTS.length) ||
      a.localeCompare(b),
  );
}

/**
 * The id of a case's card: `case-<id>`, in All obligations. Another view draws
 * no card of its own, so its rows link to this one (#1281).
 */
export function viewCaseAddress(_view: ViewName, caseId: string): string {
  return caseAddress(caseId);
}

/**
 * The rows of a group: one compact row per case (its name, its claims'
 * verdicts, a link to its card in this view), in the source's case order;
 * on the generic page, the grouping's row for each claim.
 */
export function compactRows(
  view: ViewName,
  claims: readonly ViewClaim[],
  source: ViewSource,
  w: Words,
): HTMLElement {
  const list = el("ul", "vs-rows");
  if (source.claimRow !== undefined) {
    for (const claim of claims) {
      const item = el("li", "vs-row");
      item.dataset.rowClaim = claim.id;
      item.dataset.rowVerdicts = claim.verdict;
      item.append(source.claimRow(claim));
      list.append(item);
    }
    return list;
  }
  const byCase = new Map<string, ViewClaim[]>();
  for (const claim of claims) {
    const key = claim.caseId ?? "";
    byCase.set(key, [...(byCase.get(key) ?? []), claim]);
  }
  const names = new Map(source.cases.map((c) => [c.id, c.name] as const));
  const order = [
    ...source.cases.map((c) => c.id).filter((id) => byCase.has(id)),
    ...[...byCase.keys()].filter((id) => !names.has(id)),
  ];
  for (const caseId of order) {
    const own = byCase.get(caseId)!;
    const item = el("li", "vs-row");
    item.dataset.rowCase = caseId;
    const known = source.cases.find((c) => c.id === caseId);
    if (known !== undefined)
      item.dataset.caseStatus = caseFilter(known.status) ?? ALL_ONLY;
    item.dataset.rowClaims = own.map((c) => c.id).join(" ");
    item.dataset.rowVerdicts = [...new Set(own.map((c) => c.verdict))].join(
      " ",
    );
    if (names.has(caseId)) {
      const link = el("a", "", names.get(caseId));
      const rule = own[0]!.requirement;
      link.setAttribute(
        "href",
        view === "obligation" &&
          source.ruleRows === true &&
          rule !== undefined &&
          own.every((c) => c.requirement === rule)
          ? caseHref(caseId, rule)
          : `#${encodeURIComponent(viewCaseAddress(view, caseId))}`,
      );
      item.append(link);
    } else item.append(el("code", "", caseId === "" ? own[0]!.id : caseId));
    item.append(
      el(
        "span",
        "vs-verdicts",
        tally(own)
          .map(([v, n]) =>
            own.length === 1
              ? verdictWord(v, w, source)
              : verdictCount(v, n, w, source),
          )
          .join(" · "),
      ),
      ...own.flatMap((c) => source.caseNotes?.(c.id) ?? []),
    );
    list.append(item);
  }
  return list;
}

/**
 * One group of a view: its heading, a status line when it has one (Not
 * run, No cases), its counts by verdict, each non-zero count a link to the
 * rows it counts, and those rows. `id` names the group on the page.
 */
export function claimGroup(
  view: ViewName,
  id: string,
  title: string,
  claims: readonly ViewClaim[],
  source: ViewSource,
  w: Words,
  status?: string,
): HTMLElement {
  const group = el("div", "vs-group");
  group.id = `cv-${view}-${id}`;
  group.dataset.group = id;
  group.dataset.groupClaims = String(claims.length);
  group.append(el("h3", "", title));
  if (status !== undefined) group.append(el("p", "vs-status", status));
  if (claims.length > 0) {
    const counts = el("p", "vs-counts");
    const rows = compactRows(view, claims, source, w);
    rows.id = `cv-${view}-${id}-rows`;
    tally(claims).forEach(([verdict, n], i) => {
      if (i > 0) counts.append(" · ");
      // Each count lands on the first row that holds a claim it counts.
      const first = [...rows.children].find((row) =>
        (row as HTMLElement).dataset.rowVerdicts?.split(" ").includes(verdict),
      );
      const at = el("span", "vs-at");
      at.id = `cv-${view}-${id}-${verdict}`;
      first?.prepend(at);
      const link = el("a", "", verdictCount(verdict, n, w, source));
      link.setAttribute("href", `#${first === undefined ? rows.id : at.id}`);
      link.dataset.verdict = verdict;
      counts.append(link);
    });
    // A day with one case: its row already says the same counts.
    const repeated =
      view === "day" &&
      source.claimRow === undefined &&
      rows.children.length === 1;
    group.append(...(repeated ? [rows] : [counts, rows]));
  }
  return group;
}

/**
 * All obligations' conversation list, at its panel's foot: every case's card,
 * once on the page, under its heading and count (#1353). Not a fold: each
 * card is a toggle already, and no toggle sits inside more than one.
 */
export function conversationList(
  source: ViewSource,
  w: Words,
): HTMLElement | undefined {
  if (source.cases.length === 0) return undefined;
  const list = el("div", "vs-convs");
  list.dataset.viewConversations = "";
  list.append(
    el(
      "h3",
      "",
      w.t("viewset.conversations", {
        n: w.marked
          ? derivedText("casecards", ["bundle:"], String(source.cases.length))
          : String(source.cases.length),
      }),
    ),
  );
  // The order the Proofs list uses (capsule-viewer#1346): by task and trial
  // number, whatever order the grouping lists them in.
  for (const c of [...source.cases].sort((x, y) => byCaseNumber(x.id, y.id))) {
    const card = c.card();
    card.dataset.caseStatus = caseFilter(c.status) ?? ALL_ONLY;
    list.append(card);
  }
  return list;
}

const DAY = /^\d{4}-\d{2}-\d{2}$/u;

function sundayOf(day: string): string {
  const d = new Date(`${mondayOf(day)}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + 6);
  return d.toISOString().slice(0, 10);
}

function dayHeading(day: string, w: Words): string {
  const d = new Date(`${day}T00:00:00Z`);
  return w.t("calendar.day.heading", {
    weekday: w.t(
      `calendar.weekday.long.${String(((d.getUTCDay() + 6) % 7) + 1)}`,
    ),
    month: w.t(`calendar.month.${String(d.getUTCMonth() + 1)}`),
    day: d.getUTCDate(),
  });
}

/**
 * What the first calendar the checker accepted says (its drawn figure, in
 * the By day / week panel's chart slot): each day of its window and whether
 * it ran or had no case, and the day it dates each case on.
 */
interface CalendarReading {
  readonly days: readonly {
    readonly day: string;
    readonly notRun: boolean;
    readonly noCases: boolean;
  }[];
  readonly dayOf: ReadonlyMap<string, string>;
}

/** Exported for its tests. */
export function readCalendar(
  figure: Element,
  caseOfRecord: ReadonlyMap<string, string>,
): CalendarReading {
  const days: { day: string; notRun: boolean; noCases: boolean }[] = [];
  const seen = new Set<string>();
  for (const cell of figure.querySelectorAll<HTMLElement>(
    "td[data-day]:not([data-outside])",
  )) {
    const day = cell.dataset.day!;
    if (!DAY.test(day) || seen.has(day)) continue;
    seen.add(day);
    days.push({
      day,
      notRun: cell.dataset.notRun !== undefined,
      noCases: cell.dataset.noCases !== undefined,
    });
  }
  days.sort((a, b) => a.day.localeCompare(b.day));
  const dayOf = new Map<string, string>();
  // A day section names its cases (a case-set calendar's day list) or the
  // records its counts cite, each read back to its case by the disclosed
  // `case` record the core read (`ChartsPlaced`).
  const place = (caseId: string | undefined, day: string): void => {
    if (caseId !== undefined && !dayOf.has(caseId)) dayOf.set(caseId, day);
  };
  for (const section of figure.querySelectorAll<HTMLElement>(
    "[data-day-section]",
  )) {
    const day = section.dataset.daySection!;
    for (const link of section.querySelectorAll<HTMLElement>("a[data-case]"))
      place(link.dataset.case, day);
    for (const link of section.querySelectorAll<HTMLElement>(
      'a[href^="#record-"], a[data-record-link]',
    )) {
      let record: string;
      try {
        record = decodeURIComponent(
          // A copy's href names its own render (#1152); the record is this.
          (
            link.dataset.recordLink ?? link.getAttribute("href")!.slice(1)
          ).slice("record-".length),
        );
      } catch {
        continue;
      }
      place(caseOfRecord.get(record), day);
    }
  }
  return { days, dayOf };
}

/**
 * By day / week. Claims are placed by the first calendar the checker
 * accepted; a claim whose case it does not date goes under "Not in the day
 * calendar". With no accepted calendar the view says why (a refused one's
 * notice is already in the chart slot) and lists every claim under "Not
 * dated". It never dates a claim by its claims' or records' times.
 */
export function buildDayView(
  panel: HTMLElement,
  source: ViewSource,
  w: Words,
  noScript: boolean,
  afterBuild: (pane: HTMLElement) => void,
  /** Each disclosed `case` record's case, as the core read it when it placed the charts. */
  caseOfRecord: ReadonlyMap<string, string> = new Map(),
): HTMLElement {
  const body = el("div", "vs-body");
  const figure = panel.querySelector('figure[data-view="calendar"]');
  if (figure === null) {
    if (panel.querySelector("[data-chart-refused]") === null) {
      const none = el("p", "vs-none", w.t("viewset.day.none"));
      none.dataset.viewNone = "day";
      body.append(none);
    }
    body.append(
      claimGroup(
        "day",
        "undated",
        w.t("viewset.day.undated.none"),
        source.claims,
        source,
        w,
      ),
    );
  } else {
    const calendar = readCalendar(figure, caseOfRecord);
    const dated = new Map<string, ViewClaim[]>();
    const undated: ViewClaim[] = [];
    for (const claim of source.claims) {
      const day =
        claim.caseId === undefined
          ? undefined
          : calendar.dayOf.get(claim.caseId);
      if (day === undefined) undated.push(claim);
      else dated.set(day, [...(dated.get(day) ?? []), claim]);
    }
    const status = (notRun: boolean, noCases: boolean): string | undefined =>
      noCases
        ? w.t("chart.no_cases")
        : notRun
          ? w.t("chart.not_run")
          : undefined;
    const last = calendar.days.at(-1)?.day;
    const byDay = (): Node => {
      const out = el("div");
      for (const { day, notRun, noCases } of calendar.days)
        out.append(
          claimGroup(
            "day",
            `d-${day}`,
            dayHeading(day, w),
            dated.get(day) ?? [],
            source,
            w,
            // Only what the calendar marks: a day that ran and dates no
            // claim here says nothing (its cases may be counted elsewhere).
            (dated.get(day) ?? []).length > 0
              ? undefined
              : status(notRun, noCases),
          ),
        );
      return out;
    };
    const byWeek = (): Node => {
      const out = el("div");
      // Each checked calendar by week, its own lanes and evidence (a second
      // calendar included); then the claims, placed by the first.
      panel
        .querySelectorAll<HTMLElement>('figure[data-view="calendar"]')
        .forEach((drawn, i) => {
          const checked = calendarOf(drawn);
          if (checked === undefined) return;
          const noCases = new Set(
            [
              ...drawn.querySelectorAll<HTMLElement>(
                "td[data-day][data-no-cases]",
              ),
            ].map((cell) => cell.dataset.day!),
          );
          out.append(renderCalendarWeeks(checked, i, w, noCases));
        });
      const weeks = new Map<string, (typeof calendar.days)[number][]>();
      for (const d of calendar.days) {
        const monday = mondayOf(d.day);
        weeks.set(monday, [...(weeks.get(monday) ?? []), d]);
      }
      for (const [monday, days] of weeks) {
        const claims = days.flatMap((d) => dated.get(d.day) ?? []);
        let title = w.t("period.week", { date: monday });
        if (
          last !== undefined &&
          sundayOf(monday) > last &&
          days.at(-1)!.day === last
        )
          title += ` (${w.t("viewset.week.partial", { date: last })})`;
        const notRun = days.filter((d) => d.notRun && !d.noCases).length;
        const noCases = days.filter((d) => d.noCases).length;
        const notes: string[] = [];
        // As a by-period week cell reads (renderCalendarWeeks): a week none
        // of whose days ran is "No cases" when every day had none, else
        // "Not run".
        if (noCases === days.length) notes.push(w.t("chart.no_cases"));
        else if (notRun + noCases === days.length)
          notes.push(w.t("chart.not_run"));
        else {
          if (notRun > 0) notes.push(w.p("period.not_run_days", notRun));
          if (noCases > 0) notes.push(w.p("period.no_case_days", noCases));
        }
        out.append(
          claimGroup(
            "day",
            `w-${monday}`,
            title,
            claims,
            source,
            w,
            notes.length === 0 ? undefined : notes.join(" · "),
          ),
        );
      }
      return out;
    };
    body.append(
      choiceGroup(
        "cv-day",
        w.t("viewset.day"),
        [
          { key: "day", label: w.t("viewset.day.day"), build: byDay },
          { key: "week", label: w.t("viewset.day.week"), build: byWeek },
        ],
        noScript,
        "choice",
        afterBuild,
      ).node,
    );
    // Claims the calendars do not date, listed only when there are some.
    if (undated.length > 0)
      body.append(
        claimGroup(
          "day",
          "undated",
          w.t("viewset.day.undated"),
          undated,
          source,
          w,
        ),
      );
  }
  return body;
}

/**
 * A contact's counts across the requirements, in the table's order: each
 * verdict's count links to the first of the group's rows holding such a
 * claim; a requirement none of the contact's conversations reached reads
 * "Not run", never 0 (docs/design/report-views.md, By contact).
 */
function requirementCounts(
  group: HTMLElement,
  id: string,
  claims: readonly ViewClaim[],
  source: ViewSource,
  w: Words,
): HTMLElement {
  const list = el("ul", "vs-reqs");
  const byId = new Map(claims.map((c) => [c.id, c] as const));
  const rows = [...group.querySelectorAll<HTMLElement>(".vs-row")];
  const holds = (row: HTMLElement, test: (c: ViewClaim) => boolean): boolean =>
    (row.dataset.rowClaims ?? row.dataset.rowClaim ?? "")
      .split(" ")
      .some((claimId) => {
        const claim = byId.get(claimId);
        return claim !== undefined && test(claim);
      });
  source.requirements.forEach((r, i) => {
    const item = el("li");
    item.dataset.requirement = r.key;
    item.append(el("span", "vs-req", r.label), " ");
    const own = claims.filter((c) => c.requirement === r.key);
    if (own.length === 0) {
      const status = el("span", "vs-status", w.t("chart.not_run"));
      item.append(status);
    } else
      tally(own).forEach(([verdict, count], k) => {
        if (k > 0) item.append(" · ");
        const first = rows.find((row) =>
          holds(row, (c) => c.requirement === r.key && c.verdict === verdict),
        );
        const at = el("span", "vs-at");
        at.id = `cv-contact-${id}-r${String(i + 1)}-${verdict}`;
        first?.prepend(at);
        const link = el("a", "", verdictCount(verdict, count, w, source));
        link.setAttribute("href", `#${at.id}`);
        link.dataset.verdict = verdict;
        item.append(link);
      });
    list.append(item);
  });
  return list;
}

/**
 * By contact: one group per contact, by its label, headed with the
 * person-field wording ("Contact ...", never possessive),
 * then "No contact recorded" for every claim whose case records none. A
 * Result with no contact for any case says so.
 */
export function buildContactView(source: ViewSource, w: Words): HTMLElement {
  const body = el("div", "vs-body");
  const extra = source.contactExtra?.();
  if (extra !== undefined) body.append(extra);
  const groups = new Map<string, ViewClaim[]>();
  const withheld: ViewClaim[] = [];
  const unknown: ViewClaim[] = [];
  for (const claim of source.claims) {
    const contact =
      claim.caseId === undefined ? undefined : source.contactOf?.(claim.caseId);
    if (contact !== undefined)
      groups.set(contact, [...(groups.get(contact) ?? []), claim]);
    else if (
      claim.caseId !== undefined &&
      source.contactWithheld?.(claim.caseId) === true
    )
      withheld.push(claim);
    else unknown.push(claim);
  }
  if (groups.size === 0) {
    // The page says only what it knows: a copy that holds contacts back
    // says so, never that none is recorded.
    const none = el(
      "p",
      "vs-none",
      w.t(
        withheld.length > 0
          ? "viewset.contact.ungrouped"
          : "viewset.contact.none",
      ),
    );
    none.dataset.viewNone = "contact";
    body.append(none);
  }
  // Two keys whose short forms agree are still two contacts: the later
  // ones' labels take a number, so the page never merges two people.
  const labels = new Map<string, number>();
  let n = 0;
  for (const [key, claims] of groups) {
    const short = source.contactLabel?.(key) ?? key;
    const seen = (labels.get(short) ?? 0) + 1;
    labels.set(short, seen);
    const id = `c-${++n}`;
    const group = claimGroup(
      "contact",
      id,
      w.t("viewset.contact.group", {
        contact: seen === 1 ? short : `${short} (${String(seen)})`,
      }),
      claims,
      source,
      w,
    );
    group
      .querySelector(":scope > .vs-counts")
      ?.after(requirementCounts(group, id, claims, source, w));
    body.append(group);
  }
  if (withheld.length > 0)
    body.append(
      claimGroup(
        "contact",
        "withheld",
        w.t("viewset.contact.withheld"),
        withheld,
        source,
        w,
      ),
    );
  body.append(
    claimGroup(
      "contact",
      "unknown",
      w.t("viewset.contact.unknown"),
      unknown,
      source,
      w,
    ),
  );
  return body;
}

/**
 * By obligation: one requirement at a time, picked from the requirements in
 * the table's order (the first is shown on open): its obligation card where
 * the grouping has one, its counts and its claims as compact rows.
 */
export function buildObligationView(
  source: ViewSource,
  w: Words,
  noScript: boolean,
  afterBuild: (pane: HTMLElement) => void,
): HTMLElement {
  const body = el("div", "vs-body");
  const head = source.obligationHead?.();
  if (head !== undefined) body.append(head);
  if (source.requirements.length > 0)
    body.append(
      choiceGroup(
        "cv-obligation",
        w.t("viewset.obligation.pick"),
        source.requirements.map((r, i) => ({
          key: r.key,
          label: r.label,
          build: () => {
            const pane = el("div");
            const card = r.card?.();
            if (card !== undefined) pane.append(card);
            pane.append(
              claimGroup(
                "obligation",
                `r-${String(i + 1)}`,
                r.label,
                source.claims.filter((c) => c.requirement === r.key),
                source,
                w,
              ),
            );
            return pane;
          },
        })),
        noScript,
        "choice",
        afterBuild,
      ).node,
    );
  return body;
}
