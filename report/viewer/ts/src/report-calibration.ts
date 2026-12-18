// SPDX-License-Identifier: Apache-2.0
/**
 * The judge-calibration section of a contract report (capsule-viewer#556,
 * ruling D4 of 2026-11-28: judge calibration is a section of the report, not
 * a tile and not a page of its own), drawn the same under every grouping.
 *
 * It reads agent-action-capsule's reading of the Result's calibration claims
 * (`calibration-summary/v1`, `human-rating/v1`): clause by clause, k of n as
 * the record states it, the recount from the ratings beside it. A summary the
 * reader did not read (it does not match its schema, or a claim cites more
 * than one) draws no counts and says why; no rate is computed or stored; a
 * report with no calibration claim says no blind check is sealed, and one
 * whose cited summary it cannot read says so instead (capsule-viewer#987).
 * Its words are the shared `front.cal.*` keys.
 */
import {
  buildOutcomeReportModel,
  type CalibrationReading,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import type { Words } from "./contract-report-wording.js";
import { sourced, sourcedList } from "./report-marks.js";

function element(tag: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

/**
 * The calibration readings of any Result, through the one reader
 * agent-action-capsule has (`buildOutcomeReportModel`, whose `calibration`
 * reads only the Result's calibration claims and the records they cite); the
 * grouping a page draws does not matter to it. A Result the model cannot be
 * built for draws as having no calibration records, never as an error.
 */
export function calibrationOf(
  result: ResultRoot,
): readonly CalibrationReading[] {
  try {
    return readable(
      buildOutcomeReportModel(result, { percentages: false }).calibration,
    );
  } catch {
    return [];
  }
}

/**
 * A claim the library fails (a cited record the bundle does not carry, a
 * second summary) is never drawn as read, whatever summary it cites (#1417):
 * it is drawn as one whose summary cannot be read.
 */
export function readable(
  readings: readonly CalibrationReading[],
): readonly CalibrationReading[] {
  return readings.filter((r) => !(r.state === "read" && r.claim.failed));
}

/** How many calibration claims `result` makes, read or not. */
export function calibrationClaimsOf(result: ResultRoot): number {
  return result.claims.filter((c) => c.type === "calibration").length;
}

/**
 * Draw the section. `cited` is the Result's calibration claim count
 * (`calibrationClaimsOf`). With no reading, a cited claim has a summary this
 * page cannot read: withheld, absent, or in a form the reader does not read.
 * The reader does not say which (agent-action-capsule's buildCalibration
 * drops such a claim), so one line covers all three and none is "none
 * sealed" (capsule-viewer#987). `weekColumn` says the page's calendar drew
 * its Week column, which already says "Blind check · none sealed" of every
 * week; a Result with no calibration claim then draws no section, so the
 * page says it once (Sherlock2 on #976).
 */
export function renderHumanChecks(
  host: HTMLElement,
  calibration: readonly CalibrationReading[],
  w: Words,
  cited: number,
  weekColumn = false,
  ruleName: (clauseRef: string) => string | undefined = (clauseRef) =>
    w.row(clauseRef, "label"),
  /** The page's records: a book-form record's payload is its carried capsule's, so no bundle pointer names its members. */
  records?: ReadonlyMap<string, { readonly carriedInput?: unknown }>,
): void {
  if (calibration.length === 0 && cited === 0 && weekColumn) return;
  const section = el("section", "sec");
  section.dataset.section = "human-checks";
  section.append(el("h2", "", w.t("front.cal.h")));
  section.append(el("p", "lede", w.t("front.cal.lede")));
  if (calibration.length === 0) {
    const none = el(
      "p",
      "",
      w.t(cited === 0 ? "front.cal.none" : "front.cal.unread"),
    );
    if (cited > 0) none.dataset.calibration = "unread";
    section.append(none);
    host.append(section);
    return;
  }
  // A cited claim with no reading at all (dropped by the reader, or failed)
  // is not silent beside the ones that were read.
  if (cited > calibration.length) {
    const unread = el("p", "", w.t("front.cal.unread"));
    unread.dataset.calibration = "unread";
    section.append(unread);
  }
  // One table for every calibration claim, one row per clause each summary tallies (#1457 F2).
  // Every figure is k of n as the record states it; no rate is computed. A
  // summary the reader did not read draws no counts and says why.
  // A cell's column name, for the stacked rows of a phone.
  const headed = (cell: HTMLElement, key: string): HTMLElement => {
    cell.dataset.head = w.t(key);
    return cell;
  };
  const table = document.createElement("table");
  // `pft`: on a phone each row stacks, its cells under their column's name,
  // rather than clipping the table at the page's edge (#1417).
  table.className = "hct pft";
  table.dataset.calibration = "read";
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  headRow.append(
    element("th", w.t("front.cal.col.clause")),
    element("th", w.t("front.cal.col.rater")),
    el("th", "n", w.t("front.cal.col.agreed")),
    el("th", "n", w.t("front.cal.col.drift")),
    element("th", w.t("front.cal.col.recount")),
  );
  thead.append(headRow);
  table.append(thead);
  const tbody = document.createElement("tbody");
  for (const reading of calibration) {
    if (reading.state !== "read") {
      const note = el(
        "p",
        "",
        w.t(
          reading.state === "ambiguous"
            ? "front.cal.ambiguous"
            : "front.cal.not-matching",
        ),
      );
      note.dataset.calibration = reading.state;
      section.append(note);
      continue;
    }
    // What the summary and the ratings state, marked with where they state it (#533).
    const marked = (digest: string, member: string, text: string): string =>
      records?.get(digest)?.carriedInput === undefined
        ? sourced(
            w,
            `bundle:/disclosures/${digest}/agent_input/${member}`,
            text,
          )
        : text;
    for (const [at, clause] of reading.clauses.entries()) {
      const stated = (
        field: "agreement" | "drift",
        part: "k" | "n",
        value: number,
      ): string =>
        marked(
          reading.summaryDigest,
          `clauses/${at}/${field}/${part}`,
          String(value),
        );
      const raters = new Map(
        reading.ratings
          .filter((r) => r.judged?.requirementRef === clause.clauseRef)
          .map((r) => [r.rating.raterRef, r.digest]),
      );
      const tr = document.createElement("tr");
      tr.dataset.clause = clause.clauseRef;
      tr.dataset.k = String(clause.agreement.k);
      tr.dataset.n = String(clause.agreement.n);
      tr.dataset.agreementCheck = clause.agreementCheck;
      tr.append(
        headed(
          el(
            "td",
            "",
            ruleName(clause.clauseRef) ??
              marked(
                reading.summaryDigest,
                `clauses/${at}/clause_ref`,
                clause.clauseRef,
              ),
          ),
          "front.cal.col.clause",
        ),
        headed(
          el(
            "td",
            "",
            raters.size === 0
              ? "\u2013"
              : sourcedList(
                  w,
                  [...raters].map(([ref, digest]) =>
                    marked(digest, "rater_ref", ref),
                  ),
                  ", ",
                ),
          ),
          "front.cal.col.rater",
        ),
        headed(
          el(
            "td",
            "n",
            clause.agreement.n === 0
              ? "\u2013"
              : w.t("front.cal.agreed", {
                  k: stated("agreement", "k", clause.agreement.k),
                  n: stated("agreement", "n", clause.agreement.n),
                }),
          ),
          "front.cal.col.agreed",
        ),
        headed(
          el(
            "td",
            "n",
            // Nothing to compare is a dash, as a signature row's is, never "0 of 0".
            clause.drift.n === 0
              ? "\u2013"
              : w.t("front.cal.drift", {
                  k: stated("drift", "k", clause.drift.k),
                  n: stated("drift", "n", clause.drift.n),
                }),
          ),
          "front.cal.col.drift",
        ),
        headed(
          el("td", "", w.t(`front.cal.recount.${clause.agreementCheck}`)),
          "front.cal.col.recount",
        ),
      );
      tbody.append(tr);
    }
  }
  if (tbody.childElementCount > 0) {
    table.dataset.clauses = String(tbody.childElementCount);
    table.append(tbody);
    section.append(table);
  }
  host.append(section);
}
