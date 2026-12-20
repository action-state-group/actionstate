// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#828: a page built over a case set (one Result over many case
// books, evidencebook's `report.Build`) dates a conversation by the day its
// case's first source row falls on, which evidencebook decides
// (`report.CaseLine.FirstSource`, UTC) and hands the page as the `caseDays`
// render option, by the id of the `case_bundle` record a claim cites. The
// viewer draws that day and invents none. The Result's own period is the
// `case_set` record's `selection.period`, which the claims cite (evidencebook
// report/caseset.go, `CaseSetSelection`). Both are read for a Result whose
// claims cite those records; every other Result is dated as before.
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";

/** Each case's UTC day (YYYY-MM-DD), by the id of the case_bundle record a claim cites. */
export type CaseDays = ReadonlyMap<string, string>;

const DAY = /^(\d{4})-(\d{2})-(\d{2})$/u;

/** Whether `value` is a real calendar date written YYYY-MM-DD. */
export function isDay(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const m = DAY.exec(value);
  if (m === null) return false;
  const date = new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])));
  return date.toISOString().slice(0, 10) === value;
}

/**
 * The page's `caseDays` option as the builder wrote it. An entry that is not
 * a calendar day, or whose key is `__proto__`, is dropped: the page never
 * draws a day it cannot read. Undefined when nothing usable is given.
 */
export function readCaseDays(value: unknown): CaseDays | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value))
    return undefined;
  const days = new Map<string, string>();
  for (const [record, day] of Object.entries(value))
    if (record !== "__proto__" && isDay(day)) days.set(record, day);
  return days.size === 0 ? undefined : days;
}

const registered = new WeakMap<ResultRoot, CaseDays>();

/** Remember the page's case days for this render's Result root (a copy made per render, so renders never share them). */
export function registerCaseDays(
  result: ResultRoot,
  days: CaseDays | undefined,
): void {
  if (days === undefined) registered.delete(result);
  else registered.set(result, days);
}

export function caseDaysOf(result: ResultRoot): CaseDays | undefined {
  return registered.get(result);
}

const recordTypeOf = (header: unknown): unknown =>
  typeof header === "object" && header !== null
    ? (header as Record<string, unknown>).record_type
    : undefined;

/**
 * The one day the case_bundle records these claims cite give, or undefined
 * when they cite none the page was given a day for, or cite cases on
 * different days (a conversation is one case).
 */
export function caseDayOf(
  result: ResultRoot,
  claims: readonly ResultClaim[],
): string | undefined {
  const days = registered.get(result);
  return days === undefined ? undefined : oneDayOf(result, claims, days);
}

function oneDayOf(
  result: ResultRoot,
  claims: readonly ResultClaim[],
  days: ReadonlyMap<string, string>,
): string | undefined {
  const found = new Set<string>();
  for (const claim of claims)
    for (const ref of claim.evidence) {
      const day = days.get(ref.digest);
      if (day === undefined) continue;
      // The builder keys a day by a case_bundle record: its disclosed header
      // must say so (a report, the case_set, a withheld or missing record is
      // not one).
      const record = result.records.get(ref.digest);
      if (
        record?.agentInput.state !== "disclosed" ||
        recordTypeOf(record.agentInput.payload) !== "case_bundle"
      )
        continue;
      found.add(day);
    }
  return found.size === 1 ? [...found][0] : undefined;
}

/**
 * The period the Result's case set states (`selection.period`, UTC days, both
 * ends inclusive), read from the one `case_set` record the claims cite. A
 * set sealed without a period, no disclosed header, a period that is not two
 * calendar days in order, or two case sets that state different periods,
 * state none.
 */
export function casePeriodOf(
  result: ResultRoot,
): { readonly from: string; readonly to: string } | undefined {
  const obj = (v: unknown): Record<string, unknown> =>
    typeof v === "object" && v !== null && !Array.isArray(v)
      ? (v as Record<string, unknown>)
      : {};
  let found: { from: string; to: string } | undefined;
  const seen = new Set<string>();
  for (const claim of result.claims)
    for (const ref of claim.evidence) {
      if (seen.has(ref.digest)) continue;
      seen.add(ref.digest);
      const record = result.records.get(ref.digest);
      if (record === undefined || record.agentInput.state !== "disclosed")
        continue;
      const header = obj(record.agentInput.payload);
      if (header.record_type !== "case_set") continue;
      const period = obj(obj(obj(header.statement).selection).period);
      const { from, to } = period;
      if (!isDay(from) || !isDay(to) || from > to) return undefined;
      if (found !== undefined && (found.from !== from || found.to !== to))
        return undefined;
      found = { from, to };
    }
  return found;
}

/**
 * How many conversations a case-set page is over: the distinct disclosed
 * `case_bundle` records its claims cite, whether or not the builder keyed a
 * day to each. The caller says whether the page is a case set
 * (`isCaseSetWith`, which has this render's days).
 */
export function caseCount(result: ResultRoot): number {
  const seen = new Set<string>();
  for (const claim of result.claims)
    for (const ref of claim.evidence) {
      const record = result.records.get(ref.digest);
      if (
        record?.agentInput.state === "disclosed" &&
        recordTypeOf(record.agentInput.payload) === "case_bundle"
      )
        seen.add(ref.digest);
    }
  return seen.size;
}

/**
 * Whether the page is built over a case set: a claim cites, directly, a
 * disclosed `case_bundle` record the page was given a day for (as
 * `caseDayOf` reads days), or a claim cites a disclosed `case_set` record
 * (a set sealed without a period, or a page built without days, is still
 * one). A day keyed to no record a claim cites, or to a case record reached
 * only through a report, does not make an ordinary report a case set. A
 * case-set page follows the site sample's layout (capsule-viewer#887); every
 * other Result is drawn as before.
 */
export function isCaseSet(result: ResultRoot): boolean {
  const days = registered.get(result);
  if (
    days !== undefined &&
    result.claims.some((claim) =>
      claim.evidence.some((ref) => {
        if (!days.has(ref.digest)) return false;
        const record = result.records.get(ref.digest);
        return (
          record?.agentInput.state === "disclosed" &&
          recordTypeOf(record.agentInput.payload) === "case_bundle"
        );
      }),
    )
  )
    return true;
  return result.claims.some((claim) =>
    claim.evidence.some((ref) => {
      const record = result.records.get(ref.digest);
      return (
        record?.agentInput.state === "disclosed" &&
        recordTypeOf(record.agentInput.payload) === "case_set"
      );
    }),
  );
}

/**
 * capsule-viewer#905, #909: the UTC days the Result's cases fall on, for the
 * page's calendar views (report-view-render.ts `CaseSetDays`): each day the
 * page was given for a disclosed `case_bundle` record a claim cites, as
 * `caseDayOf` reads them. Undefined when the page was given no case days or
 * none of them keys a cited case_bundle record: the page is then not drawn
 * as a case set's, and its views are drawn as before. The same one signal
 * (`caseDays`) the Result's own cards read, so the two can never disagree.
 */
export function caseSetDaysOf(
  result: ResultRoot,
  days: CaseDays | undefined,
):
  | {
      readonly days: ReadonlySet<string>;
      /**
       * Each day's cases (#942), in claim order: the case id is the one the
       * Result's claims carry before `::` (the id the report cards are
       * addressed by, `caseHref`), and `record` the case_bundle record that
       * dates it.
       */
      readonly cases: ReadonlyMap<
        string,
        readonly { readonly id: string; readonly record?: string }[]
      >;
    }
  | undefined {
  if (days === undefined) return undefined;
  const found = new Set<string>();
  // A claim id with no `::` names no conversation (agent-action-capsule's
  // parseClaimGrouping); the rest are grouped by the case they name.
  const byCase = new Map<string, ResultClaim[]>();
  for (const claim of result.claims) {
    for (const ref of claim.evidence) {
      const day = days.get(ref.digest);
      const record = result.records.get(ref.digest);
      if (
        day !== undefined &&
        record?.agentInput.state === "disclosed" &&
        recordTypeOf(record.agentInput.payload) === "case_bundle"
      )
        found.add(day);
    }
    const sep = typeof claim.id === "string" ? claim.id.indexOf("::") : -1;
    if (sep === -1) continue;
    const id = claim.id.slice(0, sep);
    byCase.set(id, [...(byCase.get(id) ?? []), claim]);
  }
  const cases = new Map<string, { id: string; record?: string }[]>();
  for (const [id, claims] of byCase) {
    // The card's own rule (caseDayOf): one day, or none when the case's
    // records give two, so the calendar never dates a case the card does not.
    const day = oneDayOf(result, claims, days);
    if (day === undefined) continue;
    const record = caseRecordOf(result, claims, id, day, days);
    const list = cases.get(day) ?? [];
    list.push(record === undefined ? { id } : { id, record });
    cases.set(day, list);
  }
  return found.size === 0 ? undefined : { days: found, cases };
}

/**
 * The case_bundle record that dates a case on `day` and names it
 * (`statement.case`, bare or `urn:`): the record a calendar's case link
 * opens when the page draws no card for the case (#942). Undefined when
 * none, or more than one, does.
 */
function caseRecordOf(
  result: ResultRoot,
  claims: readonly ResultClaim[],
  id: string,
  day: string,
  days: ReadonlyMap<string, string>,
): string | undefined {
  const named = new Set<string>();
  for (const claim of claims)
    for (const ref of claim.evidence) {
      if (days.get(ref.digest) !== day) continue;
      const record = result.records.get(ref.digest);
      if (record?.agentInput.state !== "disclosed") continue;
      const payload = record.agentInput.payload;
      if (recordTypeOf(payload) !== "case_bundle") continue;
      const statement = (payload as { statement?: { case?: unknown } })
        .statement;
      const said = statement?.case;
      if (said === id || said === `urn:${id}`) named.add(ref.digest);
    }
  return named.size === 1 ? [...named][0] : undefined;
}
