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
 * report with no calibration claim says there are no human re-grade records.
 * Its words are the shared `front.cal.*` keys.
 */
import {
  buildOutcomeReportModel,
  type CalibrationReading,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import type { Words } from "./contract-report-wording.js";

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
    return buildOutcomeReportModel(result, { percentages: false }).calibration;
  } catch {
    return [];
  }
}

export function renderHumanChecks(
  host: HTMLElement,
  calibration: readonly CalibrationReading[],
  w: Words,
): void {
  const section = el("section", "sec");
  section.dataset.section = "human-checks";
  section.append(el("h2", "", w.t("front.cal.h")));
  section.append(el("p", "lede", w.t("front.cal.lede")));
  if (calibration.length === 0) {
    section.append(el("p", "", w.t("front.cal.none")));
    host.append(section);
    return;
  }
  // One table per calibration claim, one row per clause the summary tallies.
  // Every figure is k of n as the record states it; no rate is computed. A
  // summary the reader did not read draws no counts and says why.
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
    const table = document.createElement("table");
    table.className = "hct";
    table.dataset.calibration = "read";
    table.dataset.clauses = String(reading.clauses.length);
    const thead = document.createElement("thead");
    const headRow = document.createElement("tr");
    headRow.append(
      element("th", w.t("front.cal.col.clause")),
      el("th", "n", w.t("front.cal.col.agreed")),
      el("th", "n", w.t("front.cal.col.drift")),
      element("th", w.t("front.cal.col.recount")),
    );
    thead.append(headRow);
    table.append(thead);
    const tbody = document.createElement("tbody");
    for (const clause of reading.clauses) {
      const tr = document.createElement("tr");
      tr.dataset.clause = clause.clauseRef;
      tr.dataset.k = String(clause.agreement.k);
      tr.dataset.n = String(clause.agreement.n);
      tr.dataset.agreementCheck = clause.agreementCheck;
      tr.append(
        el("td", "", clause.clauseRef),
        el(
          "td",
          "n",
          w.t("front.cal.agreed", {
            k: String(clause.agreement.k),
            n: String(clause.agreement.n),
          }),
        ),
        el(
          "td",
          "n",
          w.t("front.cal.drift", {
            k: String(clause.drift.k),
            n: String(clause.drift.n),
          }),
        ),
        el("td", "", w.t(`front.cal.recount.${clause.agreementCheck}`)),
      );
      tbody.append(tr);
    }
    table.append(tbody);
    section.append(table);
  }
  host.append(section);
}
