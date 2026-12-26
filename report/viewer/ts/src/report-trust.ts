// SPDX-License-Identifier: Apache-2.0
/**
 * "How you can trust this report" (capsule-viewer#556, step C): the one trust
 * section every contract-report grouping draws, under the rows.
 *
 * Summary pills first, then one row per check, each in exactly one of four
 * states (`✓ passed`, `◐ reported, not checked here`, `○ not checked here`,
 * `✗ failed`), then the closing line: what the report proves and what it does
 * not. The pills and the rows are read from one list (`trustChecks`), so a
 * pill never disagrees with its row, and a check shows `✓ passed` only when
 * this page's verifier ran it (the verifier line names that code). The three
 * provenance lines (report-provenance.ts) stay the owner of what each row
 * says; this file only places them and gives each its state.
 *
 * The core strip stays first on the page and the core's own verification
 * section stays where the core puts it (core-strip.ts,
 * evidence-graph-view.ts): this section is module content under the strip.
 */
import { derivedText, plain } from "./report-marks.js";
import type {
  BundleVerificationResult,
  ResultClaim,
} from "@action-state-group/agent-action-capsule";
import type { Words } from "./contract-report-wording.js";
import { levelToggle, withheldCitations } from "./report-levels.js";
import type { ProvenanceLine } from "./report-provenance.js";

/** `none`: the file carries nothing to check (a witness row with no receipt in the bundle), which is not a check left undone. */
export type CheckState =
  | "passed"
  | "reported"
  | "not-checked"
  | "none"
  | "failed";

export const CHECK_STATES: readonly CheckState[] = [
  "passed",
  "reported",
  "not-checked",
  "none",
  "failed",
];

export interface TrustCheck {
  readonly key: "records" | "judge" | "witness";
  /**
   * The row's id in the markup contract the structure checks read
   * (`[data-trust-row]`, ts/test/helpers/page-structure-checks.ts). A row
   * shown passed names an id the core's own page-run list holds (V12): the
   * records row passes only when the strict verifier ran and every one of its
   * claims passed, which includes `producer-signatures`.
   */
  readonly id: "producer-signatures" | "witness-receipts" | "judge";
  readonly label: string;
  readonly state: CheckState;
  /** What the row says: the check's own line, as the page or the bundle states it. */
  readonly text: string;
  /** The provenance line behind the row's text, when it has one (the records row has none of its own). */
  readonly prov?: ProvenanceLine;
  /** The records row only: the strict verifier ran but could not finish a claim (so "no check" would be untrue). */
  readonly partial?: boolean;
}

/**
 * Who a copy was made for and when its checks ran (`checkedAt`; for a page
 * built without a script, the time of the build). A shared copy prints its
 * time in UTC and leaves out names, payees and contact, a private copy prints
 * the reader's zone, named (ruling D1).
 */
export interface TrustOptions {
  /** The algorithms of the records' signatures; Ed25519 where unsaid. */
  readonly signed?: "ed25519" | "mldsa" | "mixed" | undefined;
  readonly checkedAt?: Date;
  readonly copy?: "private" | "shared";
  /** A case-set page: its checked line says the time is this copy's own (#2416 I). */
  readonly caseSet?: boolean;
  /** A case-set copy's own carried conversation text: none of the cases', all, or some (#2416 A). */
  readonly carried?: "none" | "some" | "all" | undefined;
  /**
   * The report is over cases, whatever its layout: a shared copy says what it
   * carries (`carried`), and nothing where that cannot be read. It never takes
   * the sentence about names, payees and contact (#3241).
   */
  readonly cases?: boolean;
  /**
   * The host's command that re-checks the page (`RenderEvidenceGraphOptions.verifierHint`):
   * drawn once, as Technical details' "Re-check this file" line (#693).
   */
  readonly verifierHint?: string;
}

/**
 * The records row's state, from the strict verifier's own claims (records,
 * signatures, graph closure, checkpoint, interval coverage, per-record
 * membership, and whatever else it lists), never from the bundle's say-so:
 * passed only when it ran and every claim passed, failed when any claim
 * failed (the overall verdict is not read: a failed witness makes it INVALID
 * with every record claim passing, and the witness row says that), and otherwise not checked (a claim withheld, such as unsigned
 * records or a selection that cannot be checked as an interval).
 */
export function recordsState(verified: BundleVerificationResult): CheckState {
  const strict = verified.strict;
  if (strict === undefined || strict.claims.length === 0) return "not-checked";
  const statuses = strict.claims.map((claim) => claim.status);
  if (statuses.includes("fail")) return "failed";
  return statuses.every((status) => status === "pass")
    ? "passed"
    : "not-checked";
}

/** The judge row: a pin the bundle states is reported, never checked here. */
function judgeState(line: ProvenanceLine): CheckState {
  return line.state === "stated" || line.state === "mixed"
    ? "reported"
    : "not-checked";
}

/** The witness row, from AAC's own status for the receipts (witnessStatus). */
function witnessCheckState(line: ProvenanceLine): CheckState {
  switch (line.witness) {
    case "verified":
      return "passed";
    case "invalid":
      return "failed";
    case "not-checked":
      return "reported";
    case "absent":
      // No receipt in the file: "none in this file", not "not checked here" (Sherlock2, #1454 F3).
      // Unless the file carries a witness chain this page does not check (a parent log's): then it is not checked here.
      return line.witnessEvidenceCarried === true ? "not-checked" : "none";
    default:
      return "not-checked";
  }
}

/**
 * The report's checks, one list for the pills and the rows. The records row
 * is the verifier's: the line that names the code that ran it is Technical
 * details' "Verified by" row (#693).
 */
export function trustChecks(
  lines: readonly ProvenanceLine[],
  verified: BundleVerificationResult,
  w: Words,
): TrustCheck[] {
  const find = (key: ProvenanceLine["key"]): ProvenanceLine | undefined =>
    lines.find((line) => line.key === key);
  const judge = find("judge");
  const witness = find("witness");
  const records = recordsState(verified);
  const checks: TrustCheck[] = [
    {
      key: "records",
      id: "producer-signatures",
      label: w.t("front.trust.row.records"),
      state: records,
      // A strict verifier that ran but could not finish some claim is not
      // "no check": say which.
      text: w.t(
        `front.trust.records.${
          records === "not-checked" && (verified.strict?.claims.length ?? 0) > 0
            ? "partial"
            : records
        }`,
      ),
      ...(records === "not-checked" && (verified.strict?.claims.length ?? 0) > 0
        ? { partial: true }
        : {}),
    },
  ];
  if (witness !== undefined)
    checks.push({
      key: "witness",
      id: "witness-receipts",
      label: witness.label,
      state: witnessCheckState(witness),
      text: witness.text,
      prov: witness,
    });
  if (judge !== undefined)
    checks.push({
      key: "judge",
      id: "judge",
      label: judge.label,
      state: judgeState(judge),
      text: judge.text,
      prov: judge,
    });
  return checks;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

/**
 * A time as a copy prints it (R6, docs/design/receipt-presentation.md): a
 * shared copy says it month-first in named UTC ("Nov 28, 2026, 02:21 UTC"),
 * a private copy in the reader's own zone, named; never seconds. The one
 * owner of the format for the strip, the closing line and the trust section.
 */
export function copyTime(at: Date, copy: "private" | "shared"): string {
  try {
    return copy === "shared"
      ? `${new Intl.DateTimeFormat("en-US", {
          year: "numeric",
          month: "short",
          day: "numeric",
          hour: "2-digit",
          minute: "2-digit",
          hourCycle: "h23",
          timeZone: "UTC",
        }).format(at)} UTC`
      : new Intl.DateTimeFormat(undefined, {
          year: "numeric",
          month: "short",
          day: "numeric",
          hour: "numeric",
          minute: "2-digit",
          timeZoneName: "short",
        }).format(at);
  } catch {
    return `${at.toISOString()} UTC`;
  }
}

/**
 * What the top statement adds on a report (#1299): what this page's own check
 * of the seals shows and does not show. Core-held, never from a wording pack,
 * so no host or producer can change it (Sherlock2's words, 2026-12-11).
 */
const NOT_THAT =
  "Not that the judgement was right, that items outside its scope were met, or who owns each key.";
const NOT_CHECKED_NOT_THAT =
  "not that the judgement was right, that items outside its scope were met, or who owns each key.";

/** The four statements over ML-DSA records, by the keys their signatures match. */
function statements(matched: string, untimed: string) {
  return {
    timed: `Checked by this page {time}: the sealed results are unchanged${matched}. ${NOT_THAT}`,
    // The same line on a case-set page, where the time is when this copy was checked (#2416 I).
    timedCopy: `This copy was checked by this page {time}: the sealed results are unchanged${matched}. ${NOT_THAT}`,
    untimed: `This report's sealed results are unchanged${untimed}. ${NOT_THAT}`,
    notChecked: `This page has not checked the seals. A check shows only that the sealed results are unchanged${matched}, ${NOT_CHECKED_NOT_THAT}`,
  };
}

// actionstate#2566: an ML-DSA record names its key only by thumbprint.
const GIVEN = ", and their signatures match the public keys given to this page";
const BOTH =
  ", and their signatures match the public keys named in this report or given to this page";

export const CHECKED_LINE_WORDS = Object.freeze({
  timed:
    "Checked by this page {time}: the sealed results are unchanged and signed by the keys named in this report. Not that the judgement was right, that items outside its scope were met, or who owns each key.",
  // The same line on a case-set page, where the time is when this copy was checked (#2416 I).
  timedCopy:
    "This copy was checked by this page {time}: the sealed results are unchanged and signed by the keys named in this report. Not that the judgement was right, that items outside its scope were met, or who owns each key.",
  untimed:
    "This report's sealed results are unchanged and signed by the keys named in it. Not that the judgement was right, that items outside its scope were met, or who owns each key.",
  notChecked:
    "This page has not checked the seals. A check shows only that the sealed results are unchanged and signed by the keys named in this report, not that the judgement was right, that items outside its scope were met, or who owns each key.",
  mldsa: Object.freeze(statements(GIVEN, GIVEN)),
  mixed: Object.freeze(statements(BOTH, BOTH)),
  copyNote: "This copy leaves out names, payees and contact.",
  // A case-set copy says what its own payload mode carries (eb-2416-part-a-export, #2419).
  copyNoteCarried: Object.freeze({
    none: "This copy leaves out the conversation text, and with it the names and contact details in it.",
    all: "This copy keeps the conversation text as it was judged, including any names and contact details in it.",
    some: "This copy keeps the conversation text of some cases and leaves it out for the rest; where kept, it includes any names and contact details in it.",
  }),
});

/**
 * The line under the report's trust statement. `check` is what the page's
 * check of the seals did: "passed" (all of it passed; a page with no time of
 * its own, a static file, names none), "not-run" (no verifier ran), or "unfinished" (failed or could not finish: the
 * statement above already says so, so only a shared copy's note is left).
 * Undefined when there is nothing to add.
 */
export function checkedLine(
  check: "passed" | "not-run" | "unfinished",
  options: TrustOptions = {},
): string | undefined {
  const copy = options.copy ?? "private";
  const words =
    options.signed === undefined || options.signed === "ed25519"
      ? CHECKED_LINE_WORDS
      : CHECKED_LINE_WORDS[options.signed];
  const said =
    check === "not-run"
      ? words.notChecked
      : check === "unfinished"
        ? undefined
        : options.checkedAt === undefined
          ? words.untimed
          : (options.caseSet === true ? words.timedCopy : words.timed).replace(
              "{time}",
              copyTime(options.checkedAt, copy),
            );
  const note =
    copy !== "shared"
      ? undefined
      : !(options.cases ?? options.caseSet === true)
        ? CHECKED_LINE_WORDS.copyNote
        : options.carried === undefined
          ? undefined
          : CHECKED_LINE_WORDS.copyNoteCarried[options.carried];
  const line = [said, note].filter((part) => part !== undefined).join(" ");
  return line === "" ? undefined : line;
}

/**
 * The section: heading, pills, one row per check and "Check it yourself" (the
 * bundle's anchors and the steps to re-check them, the only place a key or a
 * hash is printed). The closing line is not part of it: it is the last text
 * of the page (`renderClosingLine`, placed by each view at the end of L2).
 */
export function renderTrustSection(
  checks: readonly TrustCheck[],
  bundle: unknown,
  w: Words,
  options: TrustOptions = {},
  claims: readonly ResultClaim[] = [],
): HTMLElement {
  const section = el("section", "trust front-card");
  section.dataset.section = "trust";
  section.append(el("h2", "", w.t("front.trust.h")));

  const list = el("div", "trust-rows");
  for (const check of checks) {
    const row = levelToggle(
      1,
      (() => {
        const head = el("span", "trust-head");
        const state = el(
          "span",
          `trust-state ${check.state}`,
          w.t(`front.trust.state.${check.state}`),
        );
        state.dataset.state = check.state;
        head.append(el("span", "trust-label", check.label), " ", state);
        return head;
      })(),
      () => {
        const body = document.createDocumentFragment();
        const text = el("p", "trust-text", check.text);
        const lead = check.prov?.coreLead;
        if (lead !== undefined)
          text.replaceChildren(
            el("span", "core-lead", lead),
            check.text.slice(lead.length),
          );
        if (check.prov !== undefined) {
          text.dataset.prov = check.prov.key;
          text.dataset.state = check.prov.state;
          if (check.prov.witness !== undefined)
            text.dataset.witness = check.prov.witness;
        }
        body.append(text);
        // Whose statement a "reported, not checked here" row is (#2995 B).
        if (check.state === "reported" && check.key !== "records")
          body.append(
            el("p", "trust-text", w.t(`front.trust.reported.${check.key}`)),
          );
        // The line that names who ran the check names the tool, so it is drawn under "For checkers", not here.
        return body;
      },
      { className: "trust-row", eager: true },
    );
    row.dataset.trustRow = check.id;
    row.dataset.state = check.state;
    // Who ran a passed check: this page's verifier, whose own list the core
    // draws (V12). A check that is not passed names no one.
    if (check.state === "passed") row.dataset.by = "page";
    list.append(row);
  }
  section.append(list);
  // What the chip means, said once where a row shows it (#2995 B).
  if (checks.some((c) => c.state === "reported"))
    section.append(el("p", "trust-text", w.t("front.trust.reported.note")));
  // The digests a withheld claim cites: a hash is printed here only.
  const cites = withheldCitations(claims, w);
  if (cites !== undefined) section.append(cites);
  return section;
}
