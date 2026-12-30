// SPDX-License-Identifier: BSD-3-Clause
import { wordTier, isUnreadable, UNREADABLE_LINE } from "./chart-dataset.js";
import type {
  ViewRegions,
  ViewRequirement,
  ViewSource,
} from "./report-view-panels.js";
import {
  breakName,
  claimText,
  claimsDerived,
  expandMarksIn,
} from "./report-marks.js";
import {
  caseJudgmentLines,
  differingJudgmentCounts,
  differingJudgmentLines,
} from "./case-other-judgments.js";
import { markNotMetRow } from "./core-strip.js";
import { stripMarks } from "./history-marks.js";
import { caseTextNote } from "./case-text-withheld.js";
import { firstScreenWord } from "./first-screen-wording.js";
import {
  subjectBundleBinding,
  type BundleVerificationResult,
  type ResultClaim,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import type { ClaimReason } from "./claim-reasons.js";
import { unusableLine } from "./not-evaluable.js";
import type { Words } from "./contract-report-wording.js";
import { ROW_TIERS, type RowTier, type TierOf } from "./evidence-contract.js";
import { GENERIC_REPORT_CSS } from "./generic-report-styles.js";
import {
  assuranceRow,
  levelToggle,
  proofList,
  reportSummary,
  withheldMark,
  wordPill,
  type Tone,
  claimCase,
  noteClaimCases,
} from "./report-levels.js";
import { tagSource } from "./report-legend.js";
import {
  pinModelNotShown,
  provenanceLines,
  tallyJudges,
} from "./report-provenance.js";
import {
  renderHumanChecks,
  calibrationOf,
  calibrationClaimsOf,
} from "./report-calibration.js";
import {
  renderTrustSection,
  trustChecks,
  type TrustOptions,
} from "./report-trust.js";

/**
 * The `generic` grouping of the contract-report module (contract-report.ts):
 * the view of a Result that opts into `contract-report/v1` and carries
 * neither Outcomes `lines` nor EU `groups` data (contract-report/v1 module
 * spec section 2). It reads the Result alone: a row is one (`contract_ref`,
 * `requirement_ref`) pair with its claims, its group is the part of the
 * `requirement_ref` before the first `.`, and every tally shows its
 * denominator ("2 of 5 claims"), never a percentage. A requirement tier
 * (from the page's contract), a claim not yet in force, and a claim that
 * failed verification keep the places the spec gives them.
 *
 * Every word is the pack's (`generic.*` and the section 3 keys, layered over
 * `wording/contract-report-generic.en.json`); a name no layer has is the raw
 * identifier. Page layout: L0 the title, summary and counts after the core's
 * strip; L1 the rows (a group is a heading, a row is a level-1 toggle);
 * L2 each claim's assurance and "Check this report yourself".
 */

/** The `generic` grouping's page wrapper: its element, class, page name and stylesheet. */
export const GENERIC_FRAME = {
  tag: "div",
  className: "gr",
  page: "contract-report",
  css: GENERIC_REPORT_CSS,
} as const;

const VERDICT_TONE: Readonly<Record<string, Tone>> = {
  met: "ok",
  not_met: "bad",
  not_evaluable: "ne",
  out_of_scope: "na",
  failed: "bad",
  unsupported: "ne",
};

/** What the claim shows as its verdict: failed verification and unsupported claims are not the producer's stated verdict (ER section 4). */
function shownVerdict(claim: ResultClaim): string {
  if (claim.failed) return "failed";
  return claim.support === "supported" ? claim.verdict : "unsupported";
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

interface Row {
  readonly contractRef: string;
  readonly requirementRef: string;
  readonly claims: ResultClaim[];
}

/** The rows of `claims`, keyed by (contract_ref, requirement_ref), in order of first claim. */
function rowsOf(claims: readonly ResultClaim[]): Row[] {
  const rows = new Map<string, Row>();
  for (const claim of claims) {
    const key = JSON.stringify([claim.contractRef, claim.requirementRef]);
    const row = rows.get(key);
    if (row === undefined)
      rows.set(key, {
        contractRef: claim.contractRef,
        requirementRef: claim.requirementRef,
        claims: [claim],
      });
    else row.claims.push(claim);
  }
  return [...rows.values()];
}

/** The group a row sits in: the part of its `requirement_ref` before the first `.`, or none. */
function groupOf(requirementRef: string): string | undefined {
  const dot = requirementRef.indexOf(".");
  return dot <= 0 ? undefined : requirementRef.slice(0, dot);
}

/** An undecided claim a code check made: the page could not check it, and nobody decided anything (#2910). */
const isUnchecked = (claim: ResultClaim): boolean =>
  shownVerdict(claim) === "not_evaluable" && wordTier(claim) === "recomputed";

function verdictPill(
  verdict: string,
  w: Words,
  unchecked = false,
): HTMLElement {
  // The same words the tiles count such claims under (Sherlock, #2910).
  const word = unchecked
    ? w.t("front.agg.bucket.not_checked")
    : w.enumWord("verdict", verdict);
  // `failed` and `unsupported` are this grouping's own verdicts (section 3
  // defines four), so they read through the grouping's key.
  const shown =
    verdict === "failed" || verdict === "unsupported"
      ? w.t(`generic.verdict.${verdict}`)
      : word;
  const pill = wordPill(
    { word: shown, tone: VERDICT_TONE[verdict] ?? "na" },
    verdict,
  );
  pill.dataset.verdict = verdict;
  return pill;
}

/** The row's tally: its claims counted by shown verdict, each with its denominator. */
function tally(row: Row, w: Words, later: boolean): HTMLElement {
  const counts = new Map<string, number>();
  for (const claim of row.claims) {
    const key = isUnchecked(claim) ? "not_checked" : shownVerdict(claim);
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const box = el("div", "tally");
  for (const [key, n] of counts) {
    const unchecked = key === "not_checked";
    const verdict = unchecked ? "not_evaluable" : key;
    const part = el("span", "");
    part.dataset.tally = key;
    // A later claim's verdict is readiness only (ER section 4.3): its
    // tally says so, so a later not_met never reads as a violation.
    if (later) part.append(w.t("generic.later.readiness"), " ");
    part.append(verdictPill(verdict, w, unchecked), " ");
    part.append(
      w.t("generic.tally", {
        // Each count names the row's claims it counts (#533).
        n: claimsDerived(
          w,
          `verdict:${verdict}`,
          row.claims,
          n.toLocaleString(),
        ),
        total: claimsDerived(
          w,
          "count",
          row.claims,
          row.claims.length.toLocaleString(),
        ),
      }),
    );
    box.append(part);
  }
  return box;
}

function claimProofs(claim: ResultClaim, w: Words): HTMLElement {
  const body = el("div", "pf-b");
  const rows: (
    | readonly [string, string]
    | readonly [string, string, Record<string, string>]
  )[] = [
    [
      w.t("generic.claim.contract"),
      claimText(w, claim, "contract_ref", claim.contractRef),
    ],
    [
      w.t("generic.claim.requirement"),
      claimText(w, claim, "requirement_ref", claim.requirementRef),
    ],
    assuranceRow(claim, w),
  ];
  if (claim.type !== "requirement")
    rows.push([
      w.t("generic.claim.type"),
      claim.recognized
        ? claimText(w, claim, "type", claim.type)
        : w.t("generic.claim.unrecognized", {
            type: claimText(w, claim, "type", claim.type),
          }),
    ]);
  if (claim.failed && claim.failure !== undefined)
    rows.push([
      w.t("generic.claim.failure"),
      isUnreadable(claim) ? UNREADABLE_LINE : claim.failure,
    ]);
  body.append(proofList(rows));
  const mark = withheldMark(claim, w);
  if (mark !== undefined) body.append(mark);
  return body;
}

/** The reasons the Result's producer gives for claims, by claim id (claim-reasons.ts). */
type ReasonsOf = ReadonlyMap<string, ClaimReason>;

/**
 * A claim's reason, one line beside its verdict and grade (module spec
 * section 2, Reasons): the pack's sentence for the code, else a core line
 * naming the raw code; both said to be the producer's. A finding is drawn in
 * the warning tone, never as fine print. On a decided claim the reason
 * explains the grade, so the line names the grade.
 */
function reasonLines(
  claim: ResultClaim,
  w: Words,
  reasons?: ReasonsOf,
): HTMLElement[] {
  const found = reasons?.get(claim.id);
  if (found === undefined) return [];
  const { code } = found;
  const packText = found.keyable
    ? w.reason(claim.requirementRef, code)
    : undefined;
  const coreText =
    packText === undefined && found.core
      ? w.t(`generic.reason.token.${code}`)
      : undefined;
  const text = packText ?? coreText;
  const line = el("p", "rreason");
  line.dataset.reasonCode = code;
  line.dataset.reasonKind = found.kind;
  line.dataset.tone = found.kind === "finding" ? "warn" : "note";
  // A later claim's reason shows under its readiness label (ER section 4.4).
  if (claim.later) line.append(w.t("generic.later.readiness"), " ");
  if (claim.verdict !== "not_evaluable")
    line.append(
      w.t("generic.reason.grade", { grade: w.enumWord("grade", claim.grade) }),
      " ",
    );
  line.append(
    tagSource(
      el(
        "span",
        "",
        text !== undefined
          ? w.t("generic.reason.says", { text })
          : w.t("generic.reason.unworded", { code }),
      ),
      packText !== undefined ? "pack" : "core",
    ),
  );
  return [line];
}

/** What opening a carried receipt came to: drawn, no module for it, not readable, or read but not passing its checks. */
export type ReceiptOpen = "opened" | "no-module" | "unreadable" | "unverified";

/**
 * A deal that had no settlement or delivery recorded when the page was built:
 * it has no receipt yet, which is not a fault of the page and not a holder's
 * choice (capsule-viewer#358, Sherlock2's what). Any other object is read as
 * an entry nothing here understands, and reads as not carried.
 */
export interface ReceiptNotClosed {
  readonly state: "not-closed";
}

/** Why a deal is unsealed, as far as the records show it; none when they show no more. */
export const UNSEALED_REASONS = [
  "paid",
  "missed",
  "served",
  "no_invoice",
  "records_only",
] as const;
export type UnsealedReason = (typeof UNSEALED_REASONS)[number];

/**
 * A deal the node sealed no deal for, so no receipt can exist for it
 * (evidencebook#2481). It is neither a page built wrong (a sealed deal with no
 * entry reads "not carried") nor the holder's choice.
 */
export interface ReceiptUnsealed {
  readonly state: "unsealed";
  readonly reason?: UnsealedReason;
}

/** The sentence of an unsealed deal's claim; a paid one adds nothing to the base. */
function unsealedKey(reason: UnsealedReason | undefined): string {
  return reason === "missed" ||
    reason === "served" ||
    reason === "no_invoice" ||
    reason === "records_only"
    ? `generic.receipt.unsealed_${reason}`
    : "generic.receipt.unsealed";
}

/** One deal's entry in the `receipts` option: a receipt bundle's JSON text, `null` (kept off the page by the holder's policy), {@link ReceiptNotClosed} or {@link ReceiptUnsealed}. */
export type DealReceiptEntry =
  | string
  | null
  | ReceiptNotClosed
  | ReceiptUnsealed;

/**
 * The deal receipts a report page carries (the page's `receipts` option):
 * each deal's receipt bundle as the JSON text the node served, by deal id, and
 * the runtime's way to draw one into a panel. The page never reads a
 * receipt's content itself; the receipt module the page also carries draws it.
 */
export interface ReceiptsInput {
  readonly texts: Readonly<Record<string, DealReceiptEntry>>;
  readonly open: (text: string, panel: HTMLElement) => Promise<ReceiptOpen>;
  /**
   * Each claim's deal by claim id, as the page's builder decided it
   * (`RenderEvidenceGraphOptions.receiptDeals`); a claim not here has none.
   * Absent, a claim's deal is its id's part before `::` ({@link dealIdOf}).
   */
  readonly deals?: Readonly<Record<string, string>>;
}

/**
 * The receipts as {@link drawGeneric} draws them: the page's, with the claims
 * whose carried receipt is a different Bundle from the one their
 * `subject_bundle` names (Evidence Result §4.5), by claim id. Internal: a
 * caller gives {@link ReceiptsInput}, and drawGeneric computes `different`.
 */
type DrawnReceipts = ReceiptsInput & {
  readonly different?: ReadonlySet<string>;
};

/** The deal a claim belongs to: its id before the first `::`, as the inference-deals Result writes it, or none. */
export function dealIdOf(claimId: string): string | undefined {
  const at = claimId.indexOf("::");
  return at > 0 ? claimId.slice(0, at) : undefined;
}

/**
 * A claim's deal on this page: the builder's when it gave them (the report
 * that checked the receipts reads it from the subject of the records the
 * claim cites, evidencebook#116), else its id's part before `::`.
 */
function dealOf(
  claim: ResultClaim,
  receipts: DrawnReceipts,
): string | undefined {
  if (receipts.deals === undefined) return dealIdOf(claim.id);
  return Object.prototype.hasOwnProperty.call(receipts.deals, claim.id)
    ? receipts.deals[claim.id]
    : undefined;
}

/**
 * The claims whose carried receipt is not the Bundle their `subject_bundle`
 * names (Evidence Result §4.5): the carried bundle's bundle digest differs.
 * A claim with no `subject_bundle` binds nothing and is never here, and a
 * text that is not a JSON object is left to opening, which says it could not
 * be read: a different Bundle is never worded as a load error, nor a load
 * error as a different Bundle.
 */
async function differentReceipts(
  claims: readonly ResultClaim[],
  receipts: DrawnReceipts,
): Promise<Set<string>> {
  const different = new Set<string>();
  for (const claim of claims) {
    if (claim.subjectBundle === undefined) continue;
    const deal = dealOf(claim, receipts);
    if (deal === undefined) continue;
    const text = Object.prototype.hasOwnProperty.call(receipts.texts, deal)
      ? receipts.texts[deal]
      : undefined;
    if (typeof text !== "string") continue;
    let carried: unknown;
    try {
      carried = JSON.parse(text);
    } catch {
      continue;
    }
    if (
      typeof carried !== "object" ||
      carried === null ||
      Array.isArray(carried)
    )
      continue;
    let binding: string;
    try {
      binding = await subjectBundleBinding(
        claim.subjectBundle,
        carried as Record<string, unknown>,
      );
    } catch {
      // JSON with no JCS form (a fraction, an integer past 2^53, a lone
      // surrogate) has no bundle digest, while the named Bundle's digest is
      // over its JCS form: it cannot be the named Bundle, so it is a
      // different one. It parsed, so it is not a load error, and the throw
      // stays on this claim's line: the report still draws.
      different.add(claim.id);
      continue;
    }
    if (binding === "different") different.add(claim.id);
  }
  return different;
}

/**
 * The deal's receipt line under a claim. Only a page that carries a
 * `receipts` option draws one (a Result whose ids merely contain `::` is not
 * a deal report). A deal whose receipt is not carried says so and opens
 * nothing: it is a fault of how the page was built, never "no record". A deal
 * marked not closed says it has no receipt because it had not closed when the
 * page was built, and is not a fault; one marked unsealed says the node sealed
 * no deal for it, and why where the records show it.
 */
function receiptLine(
  claim: ResultClaim,
  w: Words,
  receipts: DrawnReceipts,
): HTMLElement[] {
  const deal = dealOf(claim, receipts);
  if (deal === undefined) return [];
  const line = el("div", "rcpt");
  line.dataset.receiptDeal = deal;
  const text = Object.prototype.hasOwnProperty.call(receipts.texts, deal)
    ? receipts.texts[deal]
    : undefined;
  if (typeof text !== "string") {
    // `null` is a receipt the holder's disclosure policy kept off the page on
    // purpose; the not-closed marker is a deal with no receipt yet. No entry,
    // or one this page does not know, is a page built without it, a fault.
    const kind =
      text === null
        ? "withheld"
        : text !== undefined && text.state === "not-closed"
          ? "not-closed"
          : text !== undefined && text.state === "unsealed"
            ? "unsealed"
            : "not-carried";
    const note = el(
      "p",
      "rcpt-note",
      w.t(
        kind === "withheld"
          ? "generic.receipt.withheld"
          : kind === "not-closed"
            ? "generic.receipt.not_closed"
            : kind === "unsealed"
              ? unsealedKey((text as ReceiptUnsealed).reason)
              : "generic.receipt.not_carried",
      ),
    );
    note.dataset.receipt = kind;
    line.append(note);
    return [line];
  }
  if (receipts.different?.has(claim.id) === true) {
    // Another Bundle than the one this Result names for the claim: never
    // shown as this claim's, and no control to open it (§4.5).
    const note = el("p", "rcpt-note", w.t("generic.receipt.different"));
    note.dataset.receipt = "different";
    line.append(note);
    return [line];
  }
  const button = el(
    "button",
    "",
    w.t("generic.receipt.open"),
  ) as HTMLButtonElement;
  button.setAttribute("type", "button");
  button.setAttribute("aria-expanded", "false");
  button.dataset.receipt = "open";
  const panel = el("div", "rcpt-panel");
  panel.hidden = true;
  let state: "closed" | "shown" | "hidden" = "closed";
  button.addEventListener("click", () => {
    if (state === "shown") {
      panel.hidden = true;
      state = "hidden";
      button.setAttribute("aria-expanded", "false");
      button.textContent = w.t("generic.receipt.open");
      // Words set after the page was drawn carry their marks too (#533).
      expandMarksIn(button);
      return;
    }
    panel.hidden = false;
    button.setAttribute("aria-expanded", "true");
    button.textContent = w.t("generic.receipt.close");
    expandMarksIn(button);
    if (state === "hidden") {
      state = "shown";
      return;
    }
    state = "shown";
    button.disabled = true;
    const showOutcome = (outcome: ReceiptOpen): void => {
      button.disabled = false;
      panel.dataset.receiptState = outcome;
      if (outcome === "opened") return;
      panel.replaceChildren(
        expandMarksIn(
          el(
            "p",
            "rcpt-note",
            w.t(
              outcome === "no-module"
                ? "generic.receipt.no_module"
                : outcome === "unverified"
                  ? "generic.receipt.unverified"
                  : "generic.receipt.unreadable",
            ),
          ),
        ),
      );
    };
    // A receipt that cannot be drawn leaves the report as it was and says
    // why under the claim; a rejection never reaches the page.
    receipts
      .open(text, panel)
      .then(showOutcome, () => showOutcome("unreadable"));
  });
  line.append(button, panel);
  return [line];
}

function noConversationNote(): HTMLElement {
  const note = el("p", "small", firstScreenWord("claim.no-conversation"));
  note.dataset.noConversation = "claim";
  return note;
}

const claimRowId = (claim: ResultClaim): string =>
  `claim-row-${encodeURIComponent(claim.id)}`;

/** A link from a count's list to the claim's own row, opening the row it is in (#3585). */
function claimRowLink(claim: ResultClaim, label: HTMLElement): HTMLElement {
  const link = el("a", "");
  link.setAttribute("href", `#${claimRowId(claim)}`);
  link.append(label);
  link.addEventListener("click", (event) => {
    event.preventDefault();
    const page = link.getRootNode() as Document | ShadowRoot;
    for (const row of page.querySelectorAll<HTMLDetailsElement>(
      "details[data-row]",
    ))
      if (
        row.dataset.row === claim.requirementRef &&
        row.dataset.contract === claim.contractRef
      ) {
        row.open = true;
        row.dispatchEvent(new Event("toggle"));
      }
    const target = page.querySelector<HTMLElement>(
      `[id="${claimRowId(claim)}"]`,
    );
    for (let node = target?.parentElement; node; node = node.parentElement)
      if (node.tagName === "DETAILS") (node as HTMLDetailsElement).open = true;
    target?.scrollIntoView?.({ block: "center" });
  });
  return link;
}

/** A claim id's code element: `expandMarksIn` gives a long one places to break (#4187). */
function claimIdCode(claim: ResultClaim, w: Words): HTMLElement {
  const code = el("code", "cid", claimText(w, claim, "id", claim.id));
  code.dataset.breakable = "";
  return code;
}

function claimItem(
  claim: ResultClaim,
  w: Words,
  reasons?: ReasonsOf,
  receipts?: DrawnReceipts,
): HTMLElement {
  const item = el("li", "");
  item.dataset.claimRef = claim.id;
  // Where the line under the counts lands (#3585).
  if (differingJudgmentLines(claim).length > 0) item.id = claimRowId(claim);
  const head = el("span", "");
  const id = tagSource(claimIdCode(claim, w), "producer");
  head.append(id, " ", verdictPill(shownVerdict(claim), w, isUnchecked(claim)));
  // The claim's proofs sit in the row's own body, not behind a second toggle
  // of their own: a row opens one level (#556, V2).
  const claimBox = el("div", "claim");
  claimBox.append(el("div", "claim-head", ""), claimProofs(claim, w));
  claimBox.firstElementChild!.append(head);
  // These words draw no conversation: a claim about one says so (#3307), unless
  // it already says the holder withheld the text.
  const withheldNote =
    caseTextNote("claim", claim) ??
    (claimCase(claim) === undefined ? undefined : noConversationNote());
  item.append(
    claimBox,
    ...(withheldNote === undefined ? [] : [withheldNote]),
    // Every other judgment of the rule sealed in its case, beside the result (#3585).
    ...caseJudgmentLines(claim),
    ...reasonLines(claim, w, reasons),
    ...unusableLine(claim, w),
    ...(receipts === undefined ? [] : receiptLine(claim, w, receipts)),
  );
  return item;
}

function rowItem(
  row: Row,
  w: Words,
  later: boolean,
  tierOf?: TierOf,
  reasons?: ReasonsOf,
  receipts?: DrawnReceipts,
): HTMLElement {
  const label = w.row(row.requirementRef, "label");
  const name = el("span", "rname");
  if (label !== undefined)
    name.append(tagSource(el("span", "", label), "pack"));
  else
    name.append(
      tagSource(
        el(
          "code",
          "",
          claimText(w, row.claims[0]!, "requirement_ref", row.requirementRef),
        ),
        "producer",
      ),
    );
  const summary = el("span", "");
  summary.append(name);
  const tier = tierOf?.(row.contractRef, row.requirementRef);
  if (tier !== undefined) {
    const chip = el("span", "rtier", w.t(`requirement_tier.${tier}`));
    chip.dataset.requirementTier = tier;
    summary.append(" ", chip);
  }
  summary.append(tally(row, w, later));
  const given = row.claims.filter((claim) => reasons?.has(claim.id));
  if (given.length > 0) {
    const flag = el("span", "rflag", w.p("generic.reason.flag", given.length));
    flag.dataset.tone = given.some(
      (claim) => reasons!.get(claim.id)!.kind === "finding",
    )
      ? "warn"
      : "note";
    summary.append(" ", flag);
  }
  const toggle = levelToggle(
    1,
    summary,
    () => {
      const body = el("div", "row-b");
      const detail = w.row(row.requirementRef, "detail");
      if (detail !== undefined) body.append(el("p", "", detail));
      const undecided = row.claims.some(
        (claim) => !claim.failed && claim.verdict === "not_evaluable",
      );
      const note = w.row(row.requirementRef, "not_evaluable");
      if (undecided && note !== undefined) body.append(el("p", "rnote", note));
      if (later)
        for (const date of new Set(
          row.claims.flatMap((claim) =>
            claim.appliesFrom === undefined ? [] : [claim.appliesFrom],
          ),
        ))
          body.append(el("p", "rnote", w.t("generic.later.note", { date })));
      const list = el("ul", "claims");
      for (const claim of row.claims)
        list.append(claimItem(claim, w, reasons, receipts));
      body.append(el("h3", "", w.t("generic.claims.h")), list);
      return body;
    },
    { className: "row" },
  );
  toggle.dataset.row = row.requirementRef;
  toggle.dataset.contract = row.contractRef;
  // A later claim's verdict is readiness only, never a Not met result.
  const notMet = later
    ? []
    : row.claims.filter((claim) => shownVerdict(claim) === "not_met");
  if (notMet.length > 0)
    markNotMetRow(
      toggle,
      // The counts' link says an informational rule is one (#1163).
      [
        label ?? row.requirementRef,
        ...(tier === "informational"
          ? [stripMarks(w.t(`requirement_tier.${tier}`))]
          : []),
      ].join(" · "),
      notMet.map((claim) => ({ id: claim.id })),
    );
  return toggle;
}

/** The groups unsealed deals are counted in, in the order drawn. */
const UNSEALED_GROUPS = ["missed", "paid", "rest"] as const;

/** The group of the claim's unsealed deal, or undefined when its deal is not unsealed (evidencebook#2481). */
function unsealedGroup(
  claim: ResultClaim,
  receipts: DrawnReceipts | undefined,
): (typeof UNSEALED_GROUPS)[number] | undefined {
  if (receipts === undefined) return undefined;
  const deal = dealOf(claim, receipts);
  if (deal === undefined) return undefined;
  const entry = Object.prototype.hasOwnProperty.call(receipts.texts, deal)
    ? receipts.texts[deal]
    : undefined;
  if (typeof entry !== "object" || entry === null || entry.state !== "unsealed")
    return undefined;
  return entry.reason === "missed" || entry.reason === "paid"
    ? entry.reason
    : "rest";
}

/** A contract's rows as groups: a heading per group, the rows under it, a group with no title last. */
function groupedRows(
  rows: readonly Row[],
  w: Words,
  later: boolean,
  tierOf?: TierOf,
  reasons?: ReasonsOf,
  receipts?: DrawnReceipts,
): HTMLElement {
  const box = el("div", "groups");
  const order: (string | undefined)[] = [];
  const byGroup = new Map<string | undefined, Row[]>();
  for (const row of rows) {
    const group = groupOf(row.requirementRef);
    if (!byGroup.has(group)) {
      byGroup.set(group, []);
      order.push(group);
    }
    byGroup.get(group)!.push(row);
  }
  // A requirement_ref with no `.` is in a final group with no title.
  order.sort((a, b) => Number(a === undefined) - Number(b === undefined));
  for (const group of order) {
    const part = el("div", "group");
    if (group !== undefined) {
      part.dataset.group = group;
      const title = w.group(group);
      const heading = el("h3", "");
      heading.append(
        title !== undefined
          ? tagSource(el("span", "", title), "pack")
          : tagSource(el("span", "", group), "producer"),
      );
      part.append(heading);
    }
    for (const row of byGroup.get(group)!)
      part.append(rowItem(row, w, later, tierOf, reasons, receipts));
    box.append(part);
  }
  return box;
}

function contractHeading(contract: string, w: Words): HTMLElement {
  const heading = el("h2", "", w.t("generic.contract.h"));
  heading.append(" ", tagSource(el("code", "", contract), "producer"));
  return heading;
}

/** Rows by contract first, in order of first appearance (module spec section 2: several contracts). */
function byContract(
  rows: readonly Row[],
  w: Words,
  later: boolean,
  tierOf?: TierOf,
  reasons?: ReasonsOf,
  receipts?: DrawnReceipts,
  /** Keep each contract's heading though these rows hold one: the page has several, and another part of it draws the rest. */
  headed = false,
): HTMLElement {
  const contracts = [...new Set(rows.map((row) => row.contractRef))];
  if (!headed && contracts.length <= 1)
    return groupedRows(rows, w, later, tierOf, reasons, receipts);
  const box = el("div", "contracts");
  for (const contract of contracts) {
    const part = el("div", "contract");
    part.dataset.contract = contract;
    part.append(
      contractHeading(contract, w),
      groupedRows(
        rows.filter((row) => row.contractRef === contract),
        w,
        later,
        tierOf,
        reasons,
        receipts,
      ),
    );
    box.append(part);
  }
  return box;
}

/**
 * What one generic block reads and shares: the page's inputs, the claims cut
 * the way every part of the body cuts them, and the rows card (`rows`,
 * `not-yet-in-force` and `notes.producer` draw into one card, made by the
 * first of them the layout places).
 */
interface GenericDraw {
  readonly levels: GenericLevels;
  readonly result: ResultRoot;
  readonly bundle: unknown;
  readonly verified: BundleVerificationResult;
  readonly w: Words;
  readonly tierOf: TierOf | undefined;
  readonly reasons: ReasonsOf | undefined;
  readonly receipts: DrawnReceipts | undefined;
  readonly trust: TrustOptions | undefined;
  readonly views: ViewRegions;
  readonly inForce: readonly ResultClaim[];
  readonly later: readonly ResultClaim[];
  /** The in-force claims the derived counts include: informational rows are left out (module spec section 2). */
  readonly counted: readonly ResultClaim[];
  card: HTMLElement | undefined;
}

type GenericLevels = {
  readonly L0: HTMLElement;
  /** Before the banner: the one line stating the Result (#769). */
  readonly L0open: HTMLElement;
  readonly L1: HTMLElement;
  readonly L2: HTMLElement;
};

/** The rows card, made once, at the head of the All obligations panel's L1 where the first block that needs it draws. */
function rowsCard(d: GenericDraw): HTMLElement {
  if (d.card === undefined) {
    d.card = el("section", "front-card");
    d.card.dataset.section = "rows";
    d.views.L1.append(d.card);
  }
  return d.card;
}

/**
 * The generic body's parts (catalog v1, capsule-viewer#1232), each keyed by
 * its block name. The module places them in the layout's order, level by
 * level; nothing here reads which layout placed them.
 */
const GENERIC_DRAW: Readonly<
  Record<string, (d: GenericDraw) => void | Promise<void>>
> = {
  title: (d) => {
    const sheet = el("div", "l0-card front-card");
    sheet.append(el("h1", "", d.w.t("generic.title")));
    const summary = reportSummary(d.w);
    if (summary !== undefined) sheet.append(summary);
    d.levels.L0.append(sheet);
  },
  "headline.counts": (d) => {
    const { w, counted } = d;
    const counts = el(
      "p",
      "counts",
      `${w.p("generic.counts.claims", counted.length, {
        n: claimsDerived(
          w,
          "counted",
          counted,
          counted.length.toLocaleString(),
        ),
      })} · ${w.p("generic.counts.rows", rowsOf(counted).length, {
        n: claimsDerived(
          w,
          "rows",
          counted,
          rowsOf(counted).length.toLocaleString(),
        ),
      })}`,
    );
    counts.dataset.counts = "";
    // The one line stating the Result comes before the banner (#769).
    d.levels.L0open.append(counts);
    // Under the counts: the results with a judgment that differs, each line opening them (#3585).
    differingJudgmentCounts(counted).forEach((count, i) => {
      const details = levelToggle(
        1,
        count.line,
        () => {
          const list = el("ul", "claims");
          for (const claim of count.claims) {
            const item = el("li", "");
            item.append(
              claimRowLink(claim, tagSource(claimIdCode(claim, w), "producer")),
              " ",
              verdictPill(shownVerdict(claim), w, isUnchecked(claim)),
              ...differingJudgmentLines(claim),
            );
            list.append(item);
          }
          return list;
        },
        { className: "line" },
      );
      details.dataset.drill = `other-judgments-${i}`;
      d.levels.L0.append(details);
    });
  },
  rows: (d) => {
    const { w, tierOf, reasons, receipts } = d;
    const section = rowsCard(d);
    // The deals the node sealed no deal for are drawn apart from the sealed
    // deals, with their own rows and a count of deals (evidencebook#2481): the
    // sealed deals' rows first, so their lines are not mixed with lines that
    // can never open a receipt. Paid deals are counted on their own, so they
    // are not mixed with deals never paid.
    const sealed = d.inForce.filter(
      (claim) => unsealedGroup(claim, receipts) === undefined,
    );
    // Whether the page has several contracts decides the contract headings,
    // so a part holding one of them keeps its heading (module spec section 2).
    const headed =
      sealed.length < d.inForce.length &&
      new Set(d.inForce.map((claim) => claim.contractRef)).size > 1;
    const drawRows = (into: HTMLElement, claims: readonly ResultClaim[]) => {
      const rows = rowsOf(claims);
      if (tierOf === undefined)
        into.append(
          byContract(rows, w, false, undefined, reasons, receipts, headed),
        );
      else
        for (const tier of ROW_TIERS) {
          const inTier = rows.filter(
            (row) => tierOf(row.contractRef, row.requirementRef) === tier,
          );
          if (inTier.length === 0) continue;
          const part = el("div", "tier-section");
          part.dataset.tierSection = tier;
          part.append(
            el(
              "h2",
              "",
              w.t(`generic.rtier.${tier}.title`, {
                n: inTier.length.toLocaleString(),
              }),
            ),
            el("p", "rnote", w.t(`generic.rtier.${tier}.note`)),
            byContract(inTier, w, false, tierOf, reasons, receipts, headed),
          );
          into.append(part);
        }
    };
    drawRows(section, sealed);
    let others = false;
    for (const group of UNSEALED_GROUPS) {
      const apart = d.inForce.filter(
        (claim) => unsealedGroup(claim, receipts) === group,
      );
      if (apart.length === 0) continue;
      const deals = new Set(apart.map((claim) => dealOf(claim, receipts!)));
      const part = el("div", "unsealed-section");
      part.dataset.section = "unsealed-deals";
      part.dataset.unsealedGroup = group;
      // After another group, "other" keeps a count from reading as the total.
      const base =
        group === "rest"
          ? "generic.receipt.unsealed_group"
          : `generic.receipt.unsealed_group_${group}`;
      const key = others && group !== "missed" ? `${base}_other` : base;
      others = true;
      part.append(
        el("h2", "", w.p(key, deals.size, { n: deals.size.toLocaleString() })),
      );
      drawRows(part, apart);
      section.append(part);
    }
  },
  // Claims not yet in force: their own section after the in-force rows,
  // never merged with them, and counted in no total above (ER section 4.3).
  "not-yet-in-force": (d) => {
    const { w, later, tierOf, reasons, receipts } = d;
    if (later.length === 0) return;
    const part = el("div", "later-section");
    part.dataset.section = "not-yet-in-force";
    part.append(
      el(
        "h2",
        "",
        w.t("generic.later.title", { n: later.length.toLocaleString() }),
      ),
      byContract(rowsOf(later), w, true, tierOf, reasons, receipts),
    );
    rowsCard(d).append(part);
  },
  "notes.producer": (d) => {
    rowsCard(d).append(
      tagSource(el("p", "rnote", d.w.t("generic.producer.note")), "core"),
    );
  },
  "human-checks": (d) => {
    const calibration = calibrationOf(d.result);
    const cited = calibrationClaimsOf(d.result);
    // A blind check re-grades a judge's rows: with no judged claim, no summary
    // and none cited, there is nothing for the block to be about (#4187).
    if (
      calibration.length === 0 &&
      cited === 0 &&
      !d.result.claims.some((claim) => claim.tier === "judged")
    )
      return;
    renderHumanChecks(
      d.views.L1,
      calibration,
      d.w,
      cited,
      false,
      undefined,
      d.result.records,
    );
  },
  trust: async (d) => {
    const checks = trustChecks(
      await provenanceLines(
        d.result.records,
        d.result.claims,
        d.bundle,
        d.verified,
        d.w,
        "all",
      ),
      d.verified,
      d.w,
    );
    d.levels.L1.append(
      renderTrustSection(checks, d.bundle, d.w, d.trust, d.result.claims),
    );
  },
  // The card home of the All view and the view's source are the module's
  // (contract-report.ts), which reads these blocks' places: nothing is drawn here.
  "conversation-list": () => undefined,
  "obligation.rows": () => undefined,
  "proofs.what-ran": (d) => renderWhatRan(d.levels.L2, d.result, d.w),
};

/** The names this body draws a step for: the catalog's generic blocks, no more and no fewer (contract-report-layout-builtin.test.ts). */
export const GENERIC_DRAWN: readonly string[] = Object.keys(GENERIC_DRAW);

/** The blocks that draw into the rows card. */
const ROWS_CARD_BLOCKS: ReadonlySet<string> = new Set([
  "rows",
  "not-yet-in-force",
  "notes.producer",
]);

const LEVEL_ORDER = ["L0open", "L0", "L1", "L2"] as const;

/**
 * Draw the generic body into the three region wrappers
 * (contract-report.ts made them and put the stylesheet in L0): each placed
 * block of the layout, level by level and in the layout's order within a
 * level. A view block supplies that view's source (the obligation view's
 * requirements, from the claims in force); a view with no block placed
 * supplies none and draws its empty-state words.
 */
export async function drawGeneric(
  levels: GenericLevels,
  result: ResultRoot,
  bundle: unknown,
  verified: BundleVerificationResult,
  w: Words,
  tierOf: TierOf | undefined,
  reasons: ReasonsOf | undefined,
  given: ReceiptsInput | undefined,
  trust: TrustOptions | undefined,
  /** All obligations' own regions (capsule-viewer#801): what the view holds goes there. */
  views: ViewRegions,
  /** The layout's active blocks of this body, in its order, each with the level it is placed at ("" for a view). */
  placed: readonly { readonly name: string; readonly level: string }[],
): Promise<ViewSource> {
  const receipts: DrawnReceipts | undefined =
    given === undefined
      ? undefined
      : { ...given, different: await differentReceipts(result.claims, given) };
  const tierFor = (claim: ResultClaim): RowTier =>
    tierOf === undefined
      ? "unstated"
      : tierOf(claim.contractRef, claim.requirementRef);
  const inForce = result.claims.filter((claim) => !claim.later);
  noteClaimCases(result);
  const draw: GenericDraw = {
    levels,
    result,
    bundle,
    verified,
    w,
    tierOf,
    reasons,
    receipts,
    trust,
    views,
    inForce,
    later: result.claims.filter((claim) => claim.later),
    // The derived counts leave informational rows out (module spec section 2);
    // contract-report.ts says so above, whenever the Result has one.
    counted: inForce.filter(
      (claim) => !(tierOf !== undefined && tierFor(claim) === "informational"),
    ),
    card: undefined,
  };
  for (const level of LEVEL_ORDER)
    for (const block of placed)
      if (block.level === level) {
        await GENERIC_DRAW[block.name]!(draw);
        // The rows card is shared only by the blocks drawn one after another:
        // a block between two of them (the human checks) keeps its own place.
        if (!ROWS_CARD_BLOCKS.has(block.name)) draw.card = undefined;
      }
  // The page's last text (#593): after the core's section and the detail.
  return genericViewSource(
    placed.some((b) => b.name === "obligation.rows") ? inForce : [],
    w,
  );
}

/**
 * What ran, whenever the Result has a judged claim (the layout obligation
 * `run.what-ran`, capsule-viewer#1231): each judge pin the reports carry, with
 * its whole digest (the trust line shows it shortened) and the model it
 * names, or that none is stated.
 */
async function renderWhatRan(
  host: HTMLElement,
  result: ResultRoot,
  w: Words,
): Promise<void> {
  if (!result.claims.some((c) => c.tier === "judged")) return;
  const tally = await tallyJudges(result.records, result.claims);
  const section = el("div", "rp-s");
  section.dataset.section = "what-ran";
  section.append(el("h3", "", w.t("generic.ran.h")));
  if (tally.pins.length === 0) {
    section.append(el("p", "", w.t("generic.ran.pin.none")));
  } else {
    const list = el("ul", "ran");
    const derived = (field: string, text: string): string =>
      claimsDerived(w, `judge@all:${field}`, result.claims, text);
    for (const [i, pin] of tally.pins.entries()) {
      const model =
        pin.model === undefined
          ? pinModelNotShown(w, pin)
          : derived(`pin.${i}.model`, pin.model);
      list.append(
        el(
          "li",
          "",
          w.t("generic.ran.pin", {
            model,
            pin: derived(`pin.${i}.fulldigest`, pin.digest),
          }) +
            // As the trust line says it: some of these are the producer's
            // own statement on a claim, not read from a report.
            (pin.producerStated === undefined
              ? ""
              : ` ${w.t("prov.judge.producer-stated", {
                  n: derived(
                    `pin.${i}.producerStated`,
                    pin.producerStated.toLocaleString(),
                  ),
                })}`),
        ),
      );
    }
    section.append(list);
  }
  host.append(section);
}

/**
 * What the generic page hands its views (capsule-viewer#801): its in-force
 * claims, each counted by its own id, its requirements keyed by
 * (contract_ref, requirement_ref) in the rows' order, and, as it has no
 * conversation card, a row per claim: its id and verdict.
 */
function genericViewSource(
  claims: readonly ResultClaim[],
  w: Words,
): ViewSource {
  const keyOf = (claim: ResultClaim): string =>
    `${claim.contractRef}\u0000${claim.requirementRef}`;
  const contracts = new Set(claims.map((c) => c.contractRef));
  const requirements = new Map<string, ViewRequirement>();
  for (const claim of claims)
    if (!requirements.has(keyOf(claim)))
      requirements.set(keyOf(claim), {
        key: keyOf(claim),
        label:
          contracts.size > 1
            ? `${claim.contractRef} · ${claim.requirementRef}`
            : claim.requirementRef,
      });
  // The verdict the rows draw: a claim that failed verification or cites
  // nothing disclosed is not counted under the verdict it states.
  const verdictOf = new Map(
    claims.map((c) => [c.id, shownVerdict(c)] as const),
  );
  const byId = new Map(claims.map((c) => [c.id, c] as const));
  return {
    requirements: [...requirements.values()],
    claims: claims.map((claim) => ({
      id: claim.id,
      requirement: keyOf(claim),
      verdict: shownVerdict(claim),
    })),
    verdictWord: (verdict) => w.t(`generic.verdict.${verdict}`),
    cases: [],
    claimRow: (claim) => {
      const row = el("span", "vs-claim");
      const id = el("code", "", claim.id);
      breakName(id);
      row.append(id);
      const verdict = verdictOf.get(claim.id) ?? claim.verdict;
      row.append(
        " ",
        el(
          "span",
          "vs-verdicts",
          ["met", "not_met", "not_evaluable", "out_of_scope"].includes(verdict)
            ? w.t(`front.agg.bucket.${verdict}`)
            : verdict,
        ),
      );
      // A differing judgment is said beside the result here too (#3585).
      const own = byId.get(claim.id);
      if (own !== undefined) row.append(...differingJudgmentLines(own));
      return row;
    },
  };
}
