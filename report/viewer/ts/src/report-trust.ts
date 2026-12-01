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
import {
  FOR_CHECKERS_HEADING,
  forCheckersToolLine,
  toolOfHint,
} from "./for-checkers.js";
import { renderCheckYourself } from "./report-front.js";
import { levelToggle, withheldCitations } from "./report-levels.js";
import type { ProvenanceLine } from "./report-provenance.js";

export type CheckState = "passed" | "reported" | "not-checked" | "failed";

export const CHECK_STATES: readonly CheckState[] = [
  "passed",
  "reported",
  "not-checked",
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
  /** The line that names who ran the check (the verifier line): drawn under "For checkers" in the "Check it yourself" row, never in the row (#600). */
  readonly ran?: ProvenanceLine;
  /** The records row only: the strict verifier ran but could not finish a claim (so "no check" would be untrue). */
  readonly partial?: boolean;
}

/**
 * Who a copy was made for and when this page last ran. A page drawn without
 * a script (a static file) ran no check, and says so by leaving `checkedAt`
 * out; a shared copy prints its time in UTC and leaves out names, payees and
 * contact, a private copy prints the reader's zone, named (ruling D1).
 */
export interface TrustOptions {
  readonly checkedAt?: Date;
  readonly copy?: "private" | "shared";
  /**
   * The host's command that re-checks the page (`RenderEvidenceGraphOptions.verifierHint`):
   * drawn under "For checkers" in the "Check it yourself" row (#600).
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
    default:
      return "not-checked";
  }
}

/**
 * The report's checks, one list for the pills and the rows. The records row
 * carries the line that names the code that ran the check (`ran`); it is drawn
 * under "For checkers", so a row shown passed still says who ran it, there.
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
  const verifier = find("verifier");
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
      ...(verifier === undefined ? {} : { ran: verifier }),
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
 * The closing line: what the report proves and what it does not. It follows
 * the records row's state, never the host's say-so alone (Sherlock2): a line
 * that says the results are unchanged and signed is printed only when this
 * page's check of the records passed; a page that did not check them says
 * so, and one whose check failed says the results may have been changed. A
 * passed check with a time (`checkedAt`) names it ("Checked by this page
 * <time>"); a shared copy ends with what it leaves out.
 */
export function closingLine(
  w: Words,
  options: TrustOptions,
  records: CheckState,
  partial = false,
): string {
  const copy = options.copy ?? "private";
  const shared = copy === "shared";
  const tail = shared ? ` ${w.t("front.trust.close.shared-tail")}` : "";
  if (records === "failed") return `${w.t("front.trust.close.failed")}${tail}`;
  // A verifier that ran but could not finish: not "no check" (Sherlock2's
  // line says what a full check would show, and that this page does not).
  if (records !== "passed")
    return `${w.t(partial ? "front.trust.close.partial" : "front.trust.close.not-checked")}${tail}`;
  if (options.checkedAt === undefined)
    return `${w.t("front.trust.close.passed")}${tail}`;
  // The checked line, then (for a shared copy) the same tail the other
  // shared lines end with, so every shared line limits the same claims.
  return `${w.t("front.trust.close.checked", {
    time: copyTime(options.checkedAt, copy),
  })}${tail}`;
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

  const pills = el("div", "trust-pills");
  for (const state of CHECK_STATES) {
    const n = checks.filter((check) => check.state === state).length;
    if (n === 0) continue;
    // The state word starts with its mark ("✓ passed"); a pill reads mark,
    // count, word ("✓ 2 passed").
    // Split as text: the state word's mark and words are worked out from that one pack entry (#533).
    const stateKey = `front.trust.state.${state}`;
    const said = w.t(stateKey);
    const [mark = "", ...rest] = plain(said).split(" ");
    // Plain words (a caller that marks none) stay plain.
    const part = (how: string, text: string): string =>
      said === plain(said)
        ? text
        : derivedText(how, [`entry:${stateKey}`], text);
    const symbol = part("firstword", mark);
    const pill = el(
      "span",
      `trust-pill ${state}`,
      w.t("front.trust.pill", {
        symbol,
        // The rows below in this state, which the check counts on the page (#533).
        n:
          said === plain(said)
            ? String(n)
            : derivedText(`trustrows:${state}`, ["bundle:"], String(n)),
        word: part("restwords", rest.join(" ")),
      }),
    );
    pill.dataset.state = state;
    pills.append(pill);
  }
  section.append(pills);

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
        if (check.prov !== undefined) {
          text.dataset.prov = check.prov.key;
          text.dataset.state = check.prov.state;
          if (check.prov.witness !== undefined)
            text.dataset.witness = check.prov.witness;
        }
        body.append(text);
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
  list.append(
    (() => {
      const yourself = levelToggle(
        1,
        w.t("front.trust.row.yourself"),
        () => {
          const body = renderCheckYourself(bundle, w);
          // The digests a withheld claim cites: a hash is printed here only.
          const cites = withheldCitations(claims, w);
          if (cites !== undefined) body.append(cites);
          const checkers = forCheckers(checks, options, w);
          if (checkers !== undefined) body.append(checkers);
          return body;
        },
        { className: "trust-row", eager: true },
      );
      yourself.dataset.trustExtra = "yourself";
      return yourself;
    })(),
  );
  section.append(list);
  return section;
}

/**
 * "For checkers", the one place a contract report names a tool (#600; one-viewer.md
 * 2.2 point 1): the heading, the line that names the tool, the host's command, then
 * who ran each check (the code and verifier versions).
 */
function forCheckers(
  checks: readonly TrustCheck[],
  options: TrustOptions,
  w: Words,
): HTMLElement | undefined {
  const hint = options.verifierHint;
  const tool = hint === undefined ? undefined : toolOfHint(hint);
  const ran = checks.flatMap((check) =>
    check.ran === undefined ? [] : [check.ran],
  );
  if ((hint === undefined || hint.trim() === "") && ran.length === 0)
    return undefined;
  const block = el("section", "for-checkers");
  block.dataset.section = "for-checkers";
  block.append(el("h4", "", FOR_CHECKERS_HEADING));
  if (tool !== undefined)
    block.append(el("p", "trust-text", forCheckersToolLine(tool)));
  if (hint !== undefined && hint.trim() !== "") {
    const pre = el("pre", "", hint);
    pre.dataset.verifierHint = "";
    block.append(pre);
  }
  for (const line of ran) {
    const p = el("p", "trust-text", line.text);
    p.dataset.prov = line.key;
    p.dataset.state = line.state;
    block.append(p);
  }
  return block;
}

/**
 * The closing line as its own node, for the end of the page: after the
 * core's verification section and the module's detail, so it is the last
 * text a reader meets (presentation contract section 9.1 lets a module
 * append after the core's part of L2). It reads the records row's state
 * from the same checks list as the trust section's pills and rows.
 */
export function renderClosingLine(
  checks: readonly TrustCheck[],
  w: Words,
  options: TrustOptions = {},
): HTMLElement {
  const records = checks.find((check) => check.key === "records");
  const recordsCheck = records?.state ?? "not-checked";
  const closing = el(
    "p",
    "trust-close",
    closingLine(w, options, recordsCheck, records?.partial === true),
  );
  // What the line rests on: the records row's state, and whether a time names the check.
  closing.dataset.close = records?.partial === true ? "partial" : recordsCheck;
  if (options.checkedAt !== undefined) closing.dataset.timed = "";
  return closing;
}
