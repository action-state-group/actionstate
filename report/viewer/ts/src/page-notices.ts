// SPDX-License-Identifier: BSD-3-Clause

// Page notices (capsule-viewer#846): the three banners a host adds around the
// viewer's mount point, drawn here with the host's data escaped and the
// sentences from the viewer's wording pack (wording/page-notices.en.json, the
// file Go's emitter.Notices embeds), so no host string-inserts HTML into the
// shell. A host passes raw facts, never words or markup. This is the
// TypeScript twin of go/emitter/notices.go: for the same notices both write
// the same bytes (go/emitter/testdata/notices-vectors.json).

import { fmt } from "./core-strip.js";
import PACK from "./wording/page-notices.en.json" with { type: "json" };

const ENTRIES = PACK.entries as Readonly<Record<string, string>>;

/** A report's coverage over windows, a banner before the mount point. */
export interface CoverageNotice {
  /** The covered period, as the builder states it. */
  readonly from: string;
  readonly to: string;
  /** How many windows the report holds (at least one). */
  readonly windows: number;
  /** Set when every window's final checkpoint carried a receipt that verified under the witness directory the build was given. */
  readonly witnessed?: boolean;
  /** The report's limit, one sentence, kept next to the coverage. */
  readonly limit: string;
  /** The lines of the deals placed in the windows, in order; caller data. */
  readonly deals?: readonly string[];
}

/** One case of a case set. */
export interface CaseSetNoticeCase {
  /** What the case carries; caller data. */
  readonly line: string;
  /** True when the case's payloads are withheld by digest. */
  readonly textWithheld?: boolean;
  /** True when the case's book is not in this copy: only its signed payload commitment is carried. */
  readonly notCarried?: boolean;
}

/** A checked case set, a banner after the mount point. */
export interface CaseSetNotice {
  /** Omitted (the holder's shelf as sealed) or `"person"` (cases whose source names one person). */
  readonly selection?: "" | "person";
  /** The UTC days (YYYY-MM-DD) the set states, both or neither. */
  readonly periodFrom?: string;
  readonly periodTo?: string;
  /** The case lines in order (at least one). */
  readonly cases: readonly CaseSetNoticeCase[];
  /** True when every case is imported after the fact. */
  readonly backfillOnly?: boolean;
  /** True when every case holds at least one such record; `own` is then the number of published records no case marks as imported. */
  readonly sourceBackfillOnly?: boolean;
  readonly own?: number;
  /** The number of cases whose book is not in this copy; it must equal the number of cases marked `notCarried`. */
  readonly notCarried?: number;
  /**
   * The rules (caller data) no carried case shows failed, or shows met; empty
   * when every case is carried.
   */
  readonly noExampleFailed?: readonly string[];
  readonly noExamplePassed?: readonly string[];
  /**
   * The holder's origin a reader fetches a left-out case from (caller data);
   * omitted when the page names none. Only for a set that leaves cases out.
   */
  readonly fetchEndpoint?: string;
  /** The report's limit, one sentence. */
  readonly limit: string;
}

/** The notices a built html page carries (the html packaging only). */
export interface PageNotices {
  /**
   * The page was built from a bundle that did not verify: a banner before
   * the mount point, and the tab title DIAGNOSTIC PAGE, which wins over
   * `title`.
   */
  readonly diagnostic?: boolean;
  readonly coverage?: CoverageNotice;
  readonly caseSet?: CaseSetNotice;
}

function word(key: string, slots: Record<string, string> = {}): string {
  const text = ENTRIES[key];
  if (text === undefined)
    throw new Error(`page notice ${key} is not in the pack`);
  // One pass over the sentence: a value put into one slot is never read for
  // slots again, so caller data that looks like {to} stays as written.
  return text.replace(/\{([a-z]+)\}/gu, (slot: string, name: string) =>
    Object.hasOwn(slots, name) ? (slots[name] as string) : slot,
  );
}

// The tiles' formatter; "+ 0" turns -0 into 0, as Go's integer formatting and
// the String() it replaced both write it (the shared vectors pin Go to this).
const count = (n: number): string => fmt(n + 0);

const plural = (
  key: string,
  n: number,
  slots: Record<string, string> = {},
): string =>
  word(`${key}.${n === 1 ? "one" : "other"}`, { ...slots, n: count(n) });

// Go's html.EscapeString.
const esc = (text: string): string =>
  text
    .replaceAll("&", "&amp;")
    .replaceAll("'", "&#39;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&#34;");

// A calendar day, as Go's time.Parse("2006-01-02") reads it (proleptic
// Gregorian), without going through Date, which throws on a month of 13.
function isDay(day: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/u.exec(day);
  if (m === null) return false;
  const [year, month, date] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const length = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][
    month - 1
  ];
  return length !== undefined && date >= 1 && date <= length;
}

// An https origin with nothing a shell expands or splits: the notice prints it
// inside a command.
const fetchOrigin = /^https:\/\/[A-Za-z0-9.-]+(:[0-9]+)?\/?$/u;

/** Refuse a notice that cannot be drawn, before any page is written; mirrors Go's checkNotices. */
export function checkPageNotices(
  n: PageNotices | undefined,
  fail: (message: string) => never,
): void {
  if (n === undefined) return;
  const c = n.coverage;
  if (
    c !== undefined &&
    (c.from === "" ||
      c.to === "" ||
      !Number.isInteger(c.windows) ||
      c.windows < 1 ||
      c.limit === "")
  )
    fail(
      "coverage notice needs a period, at least one window and a limit; no page is written",
    );
  const s = n.caseSet;
  if (s === undefined) return;
  if (
    s.selection !== undefined &&
    s.selection !== "" &&
    s.selection !== "person"
  )
    fail('case set notice selection is not "" or person; no page is written');
  const from = s.periodFrom ?? "";
  const to = s.periodTo ?? "";
  if ((from === "") !== (to === ""))
    fail("case set notice gives one end of its period; no page is written");
  for (const day of [from, to])
    if (day !== "" && !isDay(day))
      fail(
        `case set notice day ${JSON.stringify(day)} is not a YYYY-MM-DD date; no page is written`,
      );
  const own = s.own ?? 0;
  if (s.cases.length < 1 || s.limit === "" || !Number.isInteger(own) || own < 0)
    fail(
      "case set notice needs at least one case, a limit and a count of 0 or more; no page is written",
    );
  const flagged = s.cases.filter((c) => c.notCarried === true).length;
  const notCarried = s.notCarried ?? 0;
  if (notCarried !== flagged)
    fail(
      `case set notice counts ${notCarried} cases not carried but marks ${flagged}; no page is written`,
    );
  if ((s.fetchEndpoint ?? "") !== "" && notCarried === 0)
    fail(
      "case set notice names a fetch endpoint but carries every case; no page is written",
    );
  if (
    (s.fetchEndpoint ?? "") !== "" &&
    !fetchOrigin.test(s.fetchEndpoint ?? "")
  )
    fail(
      "case set notice's fetch endpoint is not an https origin a shell reads as one word; no page is written",
    );
  for (const rules of [s.noExampleFailed ?? [], s.noExamplePassed ?? []]) {
    if (rules.length > 0 && notCarried === 0)
      fail(
        "case set notice names rules with no carried example but carries every case; no page is written",
      );
    if (rules.some((rule) => rule === ""))
      fail("case set notice names a rule with no name; no page is written");
  }
}

/** The tab title a diagnostic page carries, undefined when none. */
export const noticeTitle = (n: PageNotices | undefined): string | undefined =>
  n?.diagnostic === true ? word("notice.diagnostic.title") : undefined;

/** The HTML placed before the mount point and the HTML placed after it. */
export function renderPageNotices(n: PageNotices | undefined): {
  before: string;
  after: string;
} {
  let before = "";
  let after = "";
  if (n === undefined) return { before, after };
  if (n.diagnostic === true)
    before += `<div class="aac-banner" data-state="failed" role="alert"><strong>${word("notice.diagnostic.lead")}</strong>${word("notice.diagnostic.body")}</div>`;
  const c = n.coverage;
  if (c !== undefined) {
    const dealLines = c.deals ?? [];
    let deals = "";
    let list = "";
    if (dealLines.length > 0) {
      deals = plural("notice.coverage.deals", dealLines.length);
      list = `<details><summary>${plural("notice.coverage.deal-list", dealLines.length)}</summary><ul>${dealLines.map((line) => `<li>${esc(line)}</li>`).join("")}</ul></details>`;
    }
    const continuity = word(
      c.witnessed === true
        ? "notice.coverage.continuity.witnessed"
        : "notice.coverage.continuity.unwitnessed",
    );
    before += `<div class="aac-banner" data-state="verified" role="status"><strong>${word("notice.coverage.lead", { from: esc(c.from), to: esc(c.to) })}</strong>${plural("notice.coverage.windows", c.windows)}${deals}${word("notice.checked-by-builder")} ${continuity} ${esc(c.limit)}${list}</div>`;
  }
  const s = n.caseSet;
  if (s !== undefined) {
    const books = plural("notice.case-set.books", s.cases.length);
    const person = s.selection === "person";
    let lead = word("notice.case-set.lead.shelf", { books });
    let tail = "";
    if (person) {
      lead = word("notice.case-set.lead.person", { books });
      tail = word("notice.case-set.after.person");
    }
    if ((s.periodFrom ?? "") !== "") {
      const days = { from: esc(s.periodFrom ?? ""), to: esc(s.periodTo ?? "") };
      // One day reads as one day, not "to" itself (evidencebook#1683).
      const oneDay = s.periodFrom === s.periodTo ? ".day" : "";
      lead = person
        ? word("notice.case-set.lead.person-period", {
            books,
            when: word(`notice.case-set.period.person${oneDay}`, days),
          })
        : word("notice.case-set.lead.period", {
            books,
            when: word(`notice.case-set.period${oneDay}`, days),
          });
    }
    const notCarried = s.cases.filter((c) => c.notCarried === true).length;
    const withheld = s.cases.filter((c) => c.textWithheld === true).length;
    const carried = s.cases.length - notCarried;
    const carriedWithheld = s.cases.filter(
      (c) => c.notCarried !== true && c.textWithheld === true,
    ).length;
    const total = count(s.cases.length);
    // With no case left out of the copy the sentences are the ones every
    // earlier page carried, word for word.
    let eachCase = word("notice.case-set.each-case");
    let text = "";
    if (notCarried === 0) {
      if (withheld === s.cases.length) text = word("notice.case-set.text.all");
      else if (withheld > 0)
        text = word("notice.case-set.text.some", {
          withheld: count(withheld),
          n: total,
        });
    } else {
      eachCase =
        carried > 0
          ? plural("notice.case-set.each-case.carried", carried, { total }) +
            plural("notice.case-set.each-case.not-carried", notCarried)
          : plural("notice.case-set.each-case.none", s.cases.length);
      // With no carried case's text withheld, the sentence above already says
      // only the payload commitments of the others are here.
      if (carriedWithheld > 0 && withheld === s.cases.length)
        text = word("notice.case-set.text.carried.all");
      else if (carriedWithheld > 0)
        text = word("notice.case-set.text.carried.some", {
          withheld: count(withheld),
          n: total,
        });
    }
    if (notCarried > 0)
      eachCase +=
        (s.fetchEndpoint ?? "") !== ""
          ? word("notice.case-set.fetch", {
              endpoint: esc(s.fetchEndpoint ?? ""),
            })
          : word("notice.case-set.no-endpoint");
    for (const [key, rules] of [
      ["notice.case-set.no-example.failed", s.noExampleFailed ?? []],
      ["notice.case-set.no-example.passed", s.noExamplePassed ?? []],
    ] as const)
      if (rules.length > 0)
        text += word(key, { rules: rules.map(esc).join(", ") });
    let imported = "";
    if (s.backfillOnly === true)
      imported = word("notice.case-set.imported.all");
    else if (s.sourceBackfillOnly === true)
      imported = plural("notice.case-set.imported.source", s.own ?? 0, {
        own: count(s.own ?? 0),
      });
    const list = `<details><summary>${plural("notice.case-set.list", s.cases.length)}</summary><ul>${s.cases.map((c) => `<li>${esc(c.line)}</li>`).join("")}</ul></details>`;
    // The one source of the Origin label: the same fields the sentence above is written from (#2416 B).
    const importedMark =
      s.backfillOnly === true
        ? ' data-imported="all"'
        : s.sourceBackfillOnly === true
          ? ' data-imported="source"'
          : "";
    after += `<div class="aac-banner" data-state="verified" data-case-set="${s.cases.length}"${importedMark} role="status"><strong>${lead}</strong>${tail}${eachCase}${text}${imported}${word("notice.checked-by-builder")} ${esc(s.limit)} ${list}</div>`;
  }
  return { before, after };
}
