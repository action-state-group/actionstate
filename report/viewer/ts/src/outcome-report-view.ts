// SPDX-License-Identifier: BSD-3-Clause
import {
  STATUS_FILTERS,
  caseFilter,
  gateSubjectHistory,
  type ViewClaim,
  type ViewRegions,
  type ViewRequirement,
  type ViewSource,
} from "./report-view-panels.js";
import {
  modelDerived,
  modelRef,
  modelSelf,
  modelText,
  registerModel,
  sourced,
  sourcedDerived,
  plain,
  sourcedList,
  recordSplitText,
  expandMarksIn,
} from "./report-marks.js";
import { stripMarks, upperFirstVisible } from "./history-marks.js";
import {
  caseNotCarriedNote,
  caseTextNote,
  caseTextWithheld,
  withheldCaseOf,
  withheldSealedDay,
} from "./case-text-withheld.js";
import { casePeriodOf, caseDaysOf, isCaseSet, isDay } from "./case-day.js";
import { renderCaseTiles } from "./case-tiles.js";
import type { BundleVerificationResult } from "@action-state-group/agent-action-capsule";
import {
  disclosureOf,
  utcDateOf,
  verifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import {
  buildOutcomeReportModel,
  type CalibrationReading,
  type Conversation,
  type ConversationVerdict,
  type CriterionTierReading,
  type CriterionWording,
  type MissedReasonGroup,
  type ConversationDate,
  type OutcomeReportModel,
  type OutcomeReportOptions,
  type OutcomeReportRunInfo,
  NOT_STATED,
  verifyJudgePin,
} from "@action-state-group/agent-action-capsule";
import { OUTCOME_REPORT_CSS } from "./outcome-report-styles.js";
import {
  PLACEHOLDER_CLAIMS,
  ruleHelp,
  judgedOf,
  caseCard,
  foldCase,
  levelToggle,
  listsCases,
  proofList,
  conversationFold,
  evidenceAction,
  ruleWord,
  wordPill,
  byCaseNumber,
  caseParts,
  judgeNote,
  isJudgeLine,
  assuranceRow,
  withheldMark,
  reportSummary,
  caseHref,
  ruleAddress,
  type Worded,
} from "./report-levels.js";
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { renderLegend, tagSource } from "./report-legend.js";
import { idText, reasonAmbiguous, reportContradicts } from "./case-nested.js";
import {
  caseJudgmentLines,
  differingJudgmentCounts,
  differingJudgmentLines,
} from "./case-other-judgments.js";
import {
  placeholderClaims,
  headlinePlaceholder,
  provenanceLines,
  statedJudgePin,
} from "./report-provenance.js";
import { expandableRow } from "./report-front.js";
import { markNotMetRow } from "./core-strip.js";
import {
  renderHumanChecks,
  calibrationClaimsOf,
  readable,
} from "./report-calibration.js";
import {
  renderTrustSection,
  trustChecks,
  type TrustOptions,
} from "./report-trust.js";
import { installScrollCues } from "./report-view-render.js";
import {
  allWordingWithheld as everyRuleWithheld,
  spotCheckEmpty,
  spotCheckToggle,
  type SpotCheck,
} from "./spot-check.js";
import {
  readSubjectHistory,
  renderSubjectHistory,
  shortHandle,
  type SubjectHistory,
  type SubjectConversation,
} from "./subject-history.js";
import type { Words } from "./contract-report-wording.js";
import { ROW_TIERS, type RowTier, type TierOf } from "./evidence-contract.js";

/**
 * The contract-report module's `lines` grouping (contract-report.ts): a
 * report read as result lines, results rule by rule, day by day and human
 * spot checks, rendered from a verified `ResultRoot`. The Outcomes report is
 * this grouping with the Outcomes wording pack. Drawn by the module in place
 * of `renderResultPage` when the bundle opts in to `contract-report/v1` and
 * the pack names the `lines` layout -- after the same verify-first
 * gate every other root family goes through: nothing here ever runs on a
 * bundle that did not verify.
 *
 * Every word on it is the wording pack's (`w`); nothing here chooses a word.
 *
 * The card renders into the host's three regions, one `.oi`-classed
 * wrapper in each; the L0 wrapper holds its `<style>` (`OUTCOME_REPORT_CSS`)
 * as its first child. Every selector in that stylesheet is scoped under
 * `.oi`, so it can never affect, or be affected by, the rest of the page
 * (the core's verification section, which opens L2 before the card's own
 * L2 detail, or the generic Result page this bundle opted out of).
 * No external reference of any kind: no `<link>`, no web font, no image.
 */

function element(tag: string, text?: string): HTMLElement {
  const value = document.createElement(tag);
  if (text !== undefined) value.textContent = text;
  return value;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const value = element(tag, text);
  value.className = className;
  return value;
}

// ---------------------------------------------------------------------------
// Icons: inline SVG line drawings, never emoji. An emoji glyph renders as an
// empty box ("tofu") wherever no colour-emoji font is installed -- headless
// Chromium on a server, most CI images -- and a report is read exactly there.
// Built with createElementNS from fixed path data (no markup string, no
// external reference); stroke follows the surrounding text colour.
// ---------------------------------------------------------------------------

// The SVG namespace is a URI that happens to begin with a scheme; it is never
// fetched. Assembled at run time so the emitted runtime contains no literal
// "http://" -- capsule-cli's report tests assert an offline report.html has
// none, as a cheap guard that the page loads nothing from the network.
const SVG_NS = ["http", "://www.w3.org/2000/svg"].join("");

const ICON_PATHS: Readonly<Record<string, readonly string[]>> = {
  // an open rulebook
  book: [
    "M4 5.5C4 4.7 4.7 4 5.5 4H11v15H5.5C4.7 19 4 18.3 4 17.5Z",
    "M20 5.5C20 4.7 19.3 4 18.5 4H13v15h5.5c.8 0 1.5-.7 1.5-1.5Z",
    "M6.5 8h2.5M6.5 11h2.5M15 8h2.5M15 11h2.5",
  ],
  // a ticked circle
  check: ["M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18Z", "M7.5 12.5l3 3l6-6.5"],
  // a receipt with a torn foot
  receipt: [
    "M6 3h12v18l-2-1.5l-2 1.5l-2-1.5l-2 1.5l-2-1.5L6 21Z",
    "M9 8h6M9 11.5h6M9 15h4",
  ],
  // a target
  target: [
    "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18Z",
    "M12 7a5 5 0 1 0 0 10a5 5 0 1 0 0-10Z",
    "M12 11a1 1 0 1 0 0 2a1 1 0 1 0 0-2Z",
  ],
};

/** The named icon as an inline SVG, or `undefined` for a name with no drawing (the slot then stays empty, never a raw name or glyph). */
function icon(name: string): SVGSVGElement | undefined {
  const paths = ICON_PATHS[name];
  if (paths === undefined) return undefined;
  const svg = document.createElementNS(SVG_NS, "svg") as SVGSVGElement;
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("width", "20");
  svg.setAttribute("height", "20");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.6");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.setAttribute("aria-hidden", "true");
  svg.dataset.icon = name;
  for (const d of paths) {
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", d);
    svg.append(path);
  }
  return svg;
}

const fmtCount = (n: number): string => n.toLocaleString();

function fmtShare(
  count: number,
  total: number,
  percentages: boolean,
  w: Words,
  /** The count and the total as drawn, with their sources where the caller names them (#533). */
  shown?: { readonly count: string; readonly total: string },
): string {
  if (percentages)
    return total === 0
      ? "–"
      : w.t("lines.share.percent", {
          p: String(Math.round((count / total) * 100)),
        });
  return w.t("lines.share", {
    count: shown?.count ?? fmtCount(count),
    total: shown?.total ?? fmtCount(total),
  });
}

const tierLabel = (tier: CriterionTierReading, w: Words): string =>
  w.t(`lines.tier.${tier}`);

/**
 * A rule's name and wording. The name is the pack's `row.<check>.<rule>.label`
 * when it sets one (contract-report/v1 section 3), else the contract's label.
 */
function criterionLabel(
  model: LinesModel,
  checkId: string,
  criterionId: string,
  w: Words,
): {
  label: string;
  text: string;
  question: string;
  source: CriterionWording["source"];
} {
  const check = model.terms.checks.find((c) => c.id === checkId);
  const criterion = check?.criteria.find((c) => c.id === criterionId);
  const wording = model.criterionWording.get(`${checkId}.${criterionId}`);
  // Each part names the model field it is read from (#533).
  return {
    label:
      w.row(`${checkId}.${criterionId}`, "label") ??
      (criterion === undefined
        ? `${checkId}.${criterionId}`
        : modelText(w, criterion, "label", criterion.label)),
    text:
      wording !== undefined
        ? modelText(w, wording, "text", wording.text)
        : criterion !== undefined
          ? modelText(w, criterion, "text", criterion.text)
          : "",
    question:
      check === undefined
        ? checkId
        : modelText(w, check, "question", check.question),
    source: wording?.source ?? "unstated",
  };
}

/** The label a criterion's wording carries when it is NOT the sealed text. */
const wordingFallback = (
  source: Exclude<CriterionWording["source"], "sealed">,
  w: Words,
): string => w.t(`lines.wording.${source}`);

/**
 * Every claim the page draws, the not-yet-in-force ones included: one shown
 * claim keeps the old wording (#931 review round 4), and the trust section's
 * judge line names the judge of a later claim too (#1602).
 */
export function everyClaim(model: LinesModel): ResultClaim[] {
  return [...model.conversations, ...model.notYetInForce].flatMap((c) =>
    [...c.criteria, ...c.notYetInForce].flatMap((k) =>
      k.claim === undefined ? [] : [k.claim],
    ),
  );
}

/** Whether every claim on the page was judged on text this copy withholds,
 * so the reports that would state the rule wording are not carried (#889). */
function allWordingWithheld(model: LinesModel): boolean {
  const claims = everyClaim(model);
  return claims.length > 0 && claims.every((c) => caseTextWithheld(c));
}

/** One sentence on where the criterion wording on this page comes from. */
function wordingNote(model: LinesModel, w: Words): string {
  const sources = new Set(
    [...model.criterionWording.values()].map((c) => c.source),
  );
  // The model's wording sources the sentence is picked for (#533).
  const when = modelSelf(model.criterionWording);
  if (sources.size === 1 && sources.has("sealed"))
    return w.t("lines.wording-note.sealed", {}, when);
  if (!sources.has("sealed"))
    // Judged on text this copy withholds: the reports that would state
    // the wording are not carried (#889).
    return allWordingWithheld(model)
      ? w.t("lines.gap.wording.withheld")
      : w.t("lines.wording-note.unstated", {}, when);
  return w.t("lines.wording-note.partly", {}, when);
}

const fmtP = (p: number): string => p.toFixed(2);

/** The probability the judge gave the verdict it returned, from the sealed rationale text; undefined when the text carries none. */
function verdictProbability(
  criterion: Conversation["criteria"][number],
): number | undefined {
  const probs = criterion.probabilities;
  if (probs === undefined) return undefined;
  const key = criterion.claim?.verdict ?? criterion.verdict;
  return probs[key];
}

// ---------------------------------------------------------------------------
// Two levels, no more (see report-levels.ts): every summary line opens
// (toggle 1) into the conversations behind it, listed in place and each
// readable as it stands -- its result rule by rule and the conversation with
// its tool calls -- and each conversation's proofs are toggle 2. Read ONLY
// from the model, which reads only from the verified bundle.
// ---------------------------------------------------------------------------

type DrawnVerdict = Conversation["criteria"][number]["verdict"];
type DrawnCriterion = Conversation["criteria"][number];

/** The raw verdict names, kept for the proofs (what the sealed record says). */
const verdictText = (
  verdict: DrawnVerdict,
  w: Words,
  /** The criterion whose verdict this is (#533). */
  from?: object,
): string =>
  w.t(
    `lines.pf.verdict.${verdict}`,
    {},
    from === undefined ? undefined : modelSelf(from),
  );

/** A rule result the judge returned as not met. A failed or unsupported claim is not one: its verdict was never drawn (see `isUnverified`). */
function isMiss(verdict: DrawnVerdict): boolean {
  return verdict === "not_met";
}

/** A claim that failed verification, or whose cited evidence this bundle does not resolve: the records do not say whether the rule was met or not. */
function isUnverified(verdict: DrawnVerdict): boolean {
  return verdict === "failed" || verdict === "unsupported";
}

/**
 * A conversation's result. `nothing-applied`: it has rules and every one was
 * not applicable, so nothing was checked -- never "missed". A conversation
 * with no rule result at all is undecided, never "no rule applied".
 * `unverified`: the model rolls it up as not met only because a claim
 * failed verification or its evidence is missing, with no rule result "not
 * met" -- its own state, never counted as missed.
 * `none-counted`: with a contract, no must-have or not-stated rule applied
 * and an informational rule has a result (a verdict other than not
 * applicable, out of scope or no claim): the rules that applied are shown
 * but never decide the result, so it is neither resolved nor missed, and
 * never "no rule applied" (capsule-viewer#1044).
 */
export type ConversationStatus =
  | "resolved"
  | "missed"
  | "unverified"
  | "undecided"
  | "nothing-applied"
  | "none-counted";

/** A rule that did not apply: not applicable, or judged out of scope ("did not arise", Result v0 section 4.2). Never met; out of scope is still counted on its own. */
function notApplying(verdict: DrawnVerdict): boolean {
  return verdict === "not_applicable" || verdict === "out_of_scope";
}

/**
 * How the page reads requirement tiers, when it was built with a contract
 * (contract-report/v1 section 2): each rule's tier, and each conversation
 * as the derived lines read it, its informational rules left out and its
 * result rolled up again over the rest, so an informational rule changes no
 * conversation's result. A conversation not in `counted` is read as it is.
 * Rules whose tier is not stated stay in: only a rule the contract marks
 * informational is left out.
 */
export interface Gating {
  readonly tierOf: TierOf;
  readonly counted: ReadonlyMap<Conversation, Conversation>;
}

/** The model the `lines` grouping draws: AAC's, and the tiers when the page has a contract. */
type LinesModel = OutcomeReportModel & {
  readonly gating?: Gating;
  /**
   * With a contract, every rule drawn is must-have: the page then draws no
   * tier chips and no tier sections, as without a contract (`everyRuleMustHave`).
   */
  readonly singleTier?: true;
};

/** A conversation as the derived lines read it (`Gating`). */
function counted(conversation: Conversation, gating?: Gating): Conversation {
  return gating?.counted.get(conversation) ?? conversation;
}

/** A row's requirement tier chip (contract-report/v1 section 3, `requirement_tier.*`). */
function tierChip(tier: RowTier, w: Words): HTMLElement {
  const chip = el("span", "rtier", w.t(`requirement_tier.${tier}`));
  chip.dataset.requirementTier = tier;
  return chip;
}

/**
 * Whether every rule the page draws is must-have under the contract (module
 * spec section 2): read by each row's own claim, so a rule whose tier is not
 * stated for one contract's claims, or informational, is never hidden behind
 * another's must-have. A contract whose drawn rules are all informational,
 * or any other mix, is not single-tier.
 */
export function everyRuleMustHave(
  model: OutcomeReportModel,
  tierOf: TierOf,
): boolean {
  const all = [...model.conversations, ...model.notYetInForce];
  const rows = all.flatMap((c) => [...c.criteria, ...c.notYetInForce]);
  const seen = new Set(rows.map((c) => `${c.checkId}.${c.criterionId}`));
  const claimed = rows.every(
    (c) =>
      tierOf(c.claim?.contractRef, `${c.checkId}.${c.criterionId}`) ===
      "must_have",
  );
  return (
    claimed &&
    model.terms.checks.every((check) =>
      check.criteria.every(
        (criterion) =>
          seen.has(`${check.id}.${criterion.id}`) ||
          tierOf(undefined, `${check.id}.${criterion.id}`) === "must_have",
      ),
    )
  );
}

/** A rule's requirement tier, when the page has a contract. */
function criterionTier(
  c: DrawnCriterion,
  gating: Gating | undefined,
): RowTier | undefined {
  return gating?.tierOf(c.claim?.contractRef, `${c.checkId}.${c.criterionId}`);
}

/**
 * The roll-up agent-action-capsule's outcome model applies to a
 * conversation (outcome-report.js `rollUp`), over the rules left in.
 */
function rollUp(verdicts: readonly DrawnVerdict[]): Conversation["verdict"] {
  if (verdicts.length === 0) return "not_evaluable";
  if (verdicts.some((v) => v === "not_met" || isUnverified(v)))
    return "not_met";
  if (verdicts.some((v) => v === "not_evaluable" || v === "no_claim"))
    return "not_evaluable";
  if (!verdicts.some((v) => v === "met")) return "not_evaluable";
  return "met";
}

export function gating(
  conversations: readonly Conversation[],
  tierOf: TierOf,
): Gating {
  const map = new Map<Conversation, Conversation>();
  const out: Gating = { tierOf, counted: map };
  for (const conversation of conversations) {
    const kept = conversation.criteria.filter(
      (c) => criterionTier(c, out) !== "informational",
    );
    if (kept.length === conversation.criteria.length) continue;
    map.set(conversation, {
      ...conversation,
      criteria: kept,
      verdict: rollUp(kept.map((c) => c.verdict)),
    });
  }
  return out;
}

export function conversationStatus(
  given: Conversation,
  gating?: Gating,
): ConversationStatus {
  const conversation = counted(given, gating);
  // Informational rules are out of the answer and no rule that applied is
  // left: with an informational result those rules are shown but decide
  // nothing (`none-counted`); with none, the generic reading below says
  // nothing applied.
  if (
    conversation !== given &&
    conversation.criteria.every((c) => notApplying(c.verdict)) &&
    given.criteria.some(
      (c) =>
        criterionTier(c, gating) === "informational" &&
        c.verdict !== "not_applicable" &&
        c.verdict !== "out_of_scope" &&
        c.verdict !== "no_claim",
    )
  )
    return "none-counted";
  // Every rule it has is informational: none of them is in its answer.
  if (conversation !== given && conversation.criteria.length === 0)
    return "nothing-applied";
  if (conversation.verdict === "met") return "resolved";
  if (conversation.criteria.some((c) => isMiss(c.verdict))) return "missed";
  if (conversation.criteria.some((c) => isUnverified(c.verdict)))
    return "unverified";
  if (conversation.verdict === "not_met") return "missed";
  return conversation.criteria.length > 0 &&
    conversation.criteria.every((c) => notApplying(c.verdict))
    ? "nothing-applied"
    : "undecided";
}

// Result words never come from the bundle (presentation contract section
// 6): they are the card's wording pack's.
export function statusWord(
  status: ConversationStatus,
  conversation: Conversation,
  w: Words,
  gating?: Gating,
): Worded {
  // The conversation the word is picked for (#533).
  const when = modelSelf(conversation);
  if (status === "resolved")
    return { word: w.t("lines.status.resolved", {}, when), tone: "ok" };
  if (status === "missed")
    return { word: w.t("lines.status.missed", {}, when), tone: "bad" };
  if (status === "unverified")
    return { word: w.t("lines.status.unverified", {}, when), tone: "ne" };
  if (status === "nothing-applied")
    return { word: w.t("lines.status.nothing-applied", {}, when), tone: "na" };
  if (status === "none-counted")
    return { word: w.t("lines.status.none-counted", {}, when), tone: "na" };
  // Three-valued: a judge ran on an undecided rule, none did, or the
  // withheld reports cannot say which. Since e1a44e0 the default pack gives
  // all of these the same plain word ("could not decide"); only the key
  // tells them apart.
  // A `no_claim` rule is undecided with no judge run on it (no claim, so no
  // report): it counts as unjudged.
  const judged = counted(conversation, gating)
    .criteria.filter(
      (c) => c.verdict === "not_evaluable" || c.verdict === "no_claim",
    )
    .map((c) =>
      c.verdict === "no_claim"
        ? "no"
        : judgedOf(c.reportState, c.judgePinDigest, c.claim?.tier),
    )
    .filter((j) => j !== "recomputed");
  if (judged.includes("yes"))
    return { word: w.t("lines.status.undecided.judged", {}, when), tone: "ne" };
  if (judged.length > 0 && judged.every((j) => j === "no"))
    return {
      word: w.t("lines.status.undecided.unjudged", {}, when),
      tone: "ne",
    };
  // No rule result at all for this conversation (no not_evaluable criterion
  // to point to a report state): the plain word set's own bare "could not
  // decide", never a report-specific claim this conversation's records
  // don't support.
  if (judged.length === 0)
    return { word: w.t("lines.status.undecided.none", {}, when), tone: "ne" };
  // "withheld" only when every report that would say is withheld; a report
  // in the bundle that cannot be read as sealed is never called withheld.
  return judged.every((j) => j === "withheld" || j === "no")
    ? { word: w.t("lines.status.undecided.withheld", {}, when), tone: "ne" }
    : { word: w.t("lines.status.undecided.unavailable", {}, when), tone: "ne" };
}

function criterionWord(c: DrawnCriterion, w: Words): Worded {
  // agent-action-capsule 0.8.0's `no_claim` (a missing claim the Result's
  // exclusions do not account for) is a gap that rolls up as not_evaluable,
  // so it takes not_evaluable's words. It carries no claim and so no report:
  // no judge ran on it, which is not_evaluable's unjudged word.
  return c.verdict === "no_claim"
    ? ruleWord("not_evaluable", "no", w)
    : ruleWord(
        c.verdict,
        judgedOf(c.reportState, c.judgePinDigest, c.claim?.tier),
        w,
      );
}

/** The plain note for a rule whose report carries no rationale: why there is none. */
function noNoteText(c: DrawnCriterion, w: Words): string {
  // A report that contradicts the claim is said for either tier.
  if (reportContradicts(c.claim)) return w.t("lines.no-note.contradicted");
  // A recomputed rule has no judge whose notes could be missing (#1353).
  if (c.claim?.tier === "recomputed") return "";
  if (reasonAmbiguous(c.claim)) return w.t("lines.no-note.ambiguous");
  if (caseTextWithheld(c.claim)) return w.t("lines.no-note.case-withheld");
  switch (c.reportState) {
    case "withheld":
    case "mismatch":
    case "unreadable":
    case "invalid":
      return w.t(`lines.no-note.${c.reportState}`);
    default:
      return w.t("lines.no-note.none");
  }
}

function names(model: LinesModel, list: readonly DrawnCriterion[], w: Words) {
  return sourcedList(
    w,
    list.map((c) => criterionLabel(model, c.checkId, c.criterionId, w).label),
    ", ",
  );
}

const HELD = new WeakMap<LinesModel, ReadonlySet<Conversation>>();

/**
 * The conversations a blind check holds for a person: the judge said met and the rater not met, in a calibration claim
 * the page draws. Worked out once per report.
 */
function heldConversations(model: LinesModel): ReadonlySet<Conversation> {
  const known = HELD.get(model);
  if (known !== undefined) return known;
  const claims = new Set<string>();
  for (const reading of readable(model.calibration)) {
    if (reading.state !== "read") continue;
    for (const { rating, judged } of reading.ratings)
      if (judged?.verdict === "met" && rating.label === "not_met")
        claims.add(judged.claimId);
  }
  const held = new Set(
    model.conversations.filter((c) =>
      c.criteria.some(
        (cr) => cr.claim !== undefined && claims.has(cr.claim.id),
      ),
    ),
  );
  HELD.set(model, held);
  return held;
}

/** A count in words up to twelve, in digits above. */
function countWord(n: number, w: Words): string {
  return Number.isInteger(n) && n >= 0 && n <= 12
    ? w.t(`lines.count.${n}`)
    : String(n);
}

/** The rules whose claim failed verification or whose evidence is missing, as one sentence: their verdict was never drawn. */
function unverifiedClause(
  model: LinesModel,
  list: readonly DrawnCriterion[],
  w: Words,
  lower = false,
): string {
  const failed = list.filter((c) => c.verdict === "failed");
  const unsupported = list.filter((c) => c.verdict === "unsupported");
  const parts: string[] = [];
  if (failed.length > 0)
    parts.push(
      w.t("lines.sentence.unverified.failed", {
        names: names(model, failed, w),
      }),
    );
  if (unsupported.length > 0)
    parts.push(
      w.t("lines.sentence.unverified.unsupported", {
        names: names(model, unsupported, w),
      }),
    );
  const text = `${parts.join(", and ")}, so the records do not say whether ${w.p("lines.word.that-rule-was", list.length)} met.`;
  // The first letter a reader sees, past any source marks (#533).
  return lower ? text : upperFirstVisible(text);
}

/** One plain sentence: the conversation's result and the rules behind it. */
function resultSentence(
  conversation: Conversation,
  model: LinesModel,
  w: Words,
): string {
  // The conversation each picked sentence is picked for (#533).
  const when = modelSelf(conversation);
  const all = counted(conversation, model.gating).criteria;
  const applied = all.filter((c) => !notApplying(c.verdict));
  const outOfScope = all.filter((c) => c.verdict === "out_of_scope").length;
  const na = all.length - applied.length - outOfScope;
  // Each count names the conversation whose rules it counts, and the rule that picks them (#533).
  const oc = (kind: string, n: number): string =>
    modelDerived(w, `outcome:${kind}`, [[conversation]], String(n));
  const misses = all.filter((c) => isMiss(c.verdict));
  const unverified = all.filter((c) => isUnverified(c.verdict));
  // Undecided rules a judge could not decide, and gaps (`no_claim`): rules
  // the Result holds no claim for, which no judge ran on.
  const undecided = all.filter((c) => c.verdict === "not_evaluable");
  const gaps = all.filter((c) => c.verdict === "no_claim");
  const gapNote =
    gaps.length > 0
      ? w.t("lines.sentence.undecided.gap-note", {
          names: names(model, gaps, w),
        })
      : "";
  const naText = `${
    na > 0 ? ` ${w.t("lines.sentence.na", { n: oc("na", na) })}` : ""
  }${
    outOfScope > 0
      ? ` ${w.t("lines.sentence.out-of-scope", { n: oc("outofscope", outOfScope) })}`
      : ""
  }`;
  const unverifiedText =
    unverified.length > 0 ? ` ${unverifiedClause(model, unverified, w)}` : "";
  switch (conversationStatus(conversation, model.gating)) {
    case "resolved":
      return `${w.p("lines.sentence.resolved", applied.length, { n: oc("applied", applied.length) }, when)}${naText}`;
    case "missed":
      return `${w.t(
        "lines.sentence.missed",
        {
          misses: oc("misses", misses.length),
          applied: oc("applied", applied.length),
          rule: w.p("lines.word.rule", applied.length),
          was: w.p("lines.word.was", misses.length),
          names: names(model, misses, w),
        },
        when,
      )}${unverifiedText}${naText}`;
    case "unverified":
      return `${w.t(
        "lines.sentence.unverified",
        {
          clause: unverifiedClause(model, unverified, w, true),
          undecidedNote: `${
            undecided.length > 0
              ? w.t("lines.sentence.unverified.undecided-note", {
                  names: names(model, undecided, w),
                })
              : ""
          }${gapNote}`,
        },
        when,
      )}${naText}`;
    case "undecided":
      return undecided.length > 0
        ? `${w.t(
            "lines.sentence.undecided",
            {
              names: names(model, undecided, w),
              thatRuleWas: w.p("lines.word.that-rule-was", undecided.length),
            },
            when,
          )}${gapNote}${naText}`
        : gaps.length > 0
          ? `${w.t(
              "lines.sentence.undecided.gaps",
              { names: names(model, gaps, w) },
              when,
            )}${naText}`
          : w.t("lines.sentence.undecided.none", {}, when);
    case "nothing-applied":
      return w.t("lines.sentence.nothing-applied", {}, when);
    case "none-counted":
      return w.t("lines.sentence.none-counted", {}, when);
  }
}

/**
 * One conversation, a card inside a level-1 toggle: the level-2 toggle
 * whose summary is its header line (case, result, why, model) and whose
 * body, built when it first opens, holds the rules, the spot check and the
 * conversation in place (capsule-viewer#963, `caseCard`).
 */
function renderConversation(
  conversation: Conversation,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
  caseSet: boolean,
): HTMLElement {
  const status = conversationStatus(conversation, model.gating);
  const item = caseCard("conv");
  item.dataset.conversation = conversation.conversationId;
  // The card a `#case-` address names (report-levels.ts caseAddress).
  item.dataset.case = conversation.conversationId;
  // The header's line is a derived one: it reads the rules in the answer.
  const inAnswer = counted(conversation, model.gating);
  item.dataset.conversationVerdict = inAnswer.verdict;
  item.dataset.status = status;
  const head = el("div", "conv-h");
  // The conversation each picked phrase of its header and body is picked for (#533).
  const convWhen = modelSelf(conversation);
  const parts = caseParts(
    conversation.conversationId,
    w,
    modelRef(conversation, "conversationId"),
  );
  head.append(el("span", "cid", parts.label));
  head.append(
    wordPill(statusWord(status, conversation, w, model.gating), status),
  );
  const misses = inAnswer.criteria.filter((c) => isMiss(c.verdict));
  const unverified = inAnswer.criteria.filter((c) => isUnverified(c.verdict));
  const undecided = inAnswer.criteria.filter(
    (c) => c.verdict === "not_evaluable" || c.verdict === "no_claim",
  );
  const outOfScope = inAnswer.criteria.filter(
    (c) => c.verdict === "out_of_scope",
  );
  // The conversation's own counts, seen before it is opened (#2416 G):
  // met / missed / could not decide / out of scope, in the pack's own words.
  const metCount = inAnswer.criteria.filter((c) => c.verdict === "met").length;
  const counts = el("span", "ccounts");
  counts.dataset.rowCounts = [
    metCount,
    misses.length,
    undecided.length,
    outOfScope.length,
  ].join("/");
  const tally = (cls: string, n: number, word: string): HTMLElement => {
    const part = el("span", `cc cc-${cls}`);
    // Each count is derived from the conversation's own rule results.
    part.append(
      el(
        "b",
        "",
        modelDerived(
          w,
          `criteriacount:${cls}`,
          [[conversation, "criteria"]],
          fmtCount(n),
        ),
      ),
      ` ${word}`,
    );
    return part;
  };
  counts.append(
    tally("met", metCount, w.t("lines.tile.resolved")),
    tally("missed", misses.length, w.t("lines.tile.missed")),
    tally(
      "undecided",
      undecided.length,
      w.p("lines.row.undecided", undecided.length),
    ),
    tally("oos", outOfScope.length, w.t("front.agg.bucket.out_of_scope")),
  );
  if (caseSet) head.append(counts);
  head.append(
    el(
      "span",
      "cwhy",
      status === "missed"
        ? w.t("lines.why.missed", { names: names(model, misses, w) }, convWhen)
        : status === "unverified"
          ? w.t(
              "lines.why.unverified",
              { names: names(model, unverified, w) },
              convWhen,
            )
          : status === "undecided"
            ? undecided.length === 0
              ? w.t("lines.why.undecided.none", {}, convWhen)
              : w.t(
                  "lines.why.undecided",
                  { names: names(model, undecided, w) },
                  convWhen,
                )
            : status === "nothing-applied"
              ? w.t("lines.why.nothing-applied", {}, convWhen)
              : status === "none-counted"
                ? w.t("lines.why.none-counted", {}, convWhen)
                : outOfScope.length === 0
                  ? w.t("lines.why.resolved", {}, convWhen)
                  : w.p(
                      "lines.why.resolved-out-of-scope",
                      inAnswer.criteria.length - outOfScope.length,
                      {
                        n: fmtCount(
                          inAnswer.criteria.length - outOfScope.length,
                        ),
                        oos: fmtCount(outOfScope.length),
                      },
                      convWhen,
                    ),
    ),
  );
  if (heldConversations(model).has(conversation))
    head
      .querySelector(".cwhy")!
      .append(" ", el("span", "pill held", w.t("lines.line.held")));
  head.append(el("span", "cmodel", parts.model ?? ""));
  const notCarried = caseNotCarriedNote(
    ...conversation.criteria.map((c) => c.claim),
  );
  if (notCarried !== undefined) head.append(notCarried);
  // One note for the conversation's judged rules, in the header: seen with
  // the block folded, and with the block however a rule is reached.
  const withheldNote = caseTextNote(
    "conversation",
    ...conversation.criteria.map((c) => c.claim),
  );
  // A case left out already says its text is not here: one sentence, not two.
  if (withheldNote !== undefined && notCarried === undefined)
    head.append(withheldNote);
  foldCase(item, head, () =>
    conversationBody(conversation, model, runInfo, w, caseSet),
  );
  return item;
}

function conversationBody(
  conversation: Conversation,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
  /** A case-set page draws the conversation once, in the spot check. */
  caseSet: boolean,
): HTMLElement {
  const body = el("div", "conv-b");
  const sentence = el(
    "p",
    "verdict-line",
    resultSentence(conversation, model, w),
  );
  sentence.dataset.why = conversationStatus(conversation, model.gating);
  body.append(sentence);
  // Rule by rule, in plain words
  body.append(el("h4", "", w.t("lines.h.rule-by-rule")));
  // The judge's notes and the rule wording are shown per rule only when the
  // bundle carries them; otherwise one line says so, not one per rule.
  const hasNotes = conversation.criteria.some((c) => c.rationale !== undefined);
  const wordings = conversation.criteria.map(
    (c) => criterionLabel(model, c.checkId, c.criterionId, w).source,
  );
  const anyWording = wordings.some((source) => source === "sealed");
  // The rules the card's spot check draws, wording and all (#1281): the rule
  // table below does not say their wording again.
  const spotRules = new Set(
    conversation.criteria.flatMap((c) =>
      c.claim === undefined ? [] : [`${c.checkId}.${c.criterionId}`],
    ),
  );
  // `pft`: on a phone each rule stacks, its result and note under their column's name.
  const table = el("table", "crit pft");
  table.dataset.criteriaTable = conversation.conversationId;
  const head = element("thead");
  const headRow = element("tr");
  headRow.append(
    element("th", w.t("lines.col.rule")),
    element("th", w.t("lines.col.result")),
  );
  if (hasNotes) headRow.append(element("th", w.t("lines.col.note")));
  head.append(headRow);
  table.append(head);
  const tbody = element("tbody");
  for (const criterion of conversation.criteria) {
    const ref = `${criterion.checkId}.${criterion.criterionId}`;
    const tr = element("tr");
    tr.dataset.crit = ref;
    tr.id = ruleAddress(conversation.conversationId, ref);
    tr.dataset.critVerdict = criterion.verdict;
    // Where the first screen's counts land on this claim (6.2, #769).
    if (criterion.claim !== undefined) tr.dataset.claimRef = criterion.claim.id;
    const label = criterionLabel(
      model,
      criterion.checkId,
      criterion.criterionId,
      w,
    );
    const nameCell = el("td", "cn");
    nameCell.append(el("b", "", label.label));
    // The rule's tier, so a conversation resolved over an informational
    // rule not met says why that rule did not count.
    const tier = model.singleTier
      ? undefined
      : criterionTier(criterion, model.gating);
    if (tier !== undefined) {
      tr.dataset.requirementTier = tier;
      nameCell.append(tierChip(tier, w));
    }
    if (label.source === "sealed" && spotRules.has(ref)) {
      // The card's spot check says the rule's wording beside its verdict (#1281).
    } else if (label.source === "sealed") {
      const wording = tagSource(el("small", "", label.text), "producer");
      wording.dataset.wording = label.source;
      nameCell.append(wording);
    } else if (anyWording) {
      const wording = el("small", "wsrc", wordingFallback(label.source, w));
      wording.dataset.wording = label.source;
      nameCell.append(wording);
    }
    tr.append(nameCell);
    const verdictCell = element("td");
    verdictCell.dataset.head = w.t("lines.col.result");
    verdictCell.append(
      wordPill(criterionWord(criterion, w), criterion.verdict),
    );
    const help = ruleHelp(
      criterion.verdict,
      {
        tier: criterion.claim?.tier,
        judged: judgedOf(
          criterion.reportState,
          criterion.judgePinDigest,
          criterion.claim?.tier,
        ),
        reportState: criterion.reportState,
        placeholder:
          PLACEHOLDER_CLAIMS.get(model)?.has(criterion.claim?.id ?? "") ??
          false,
      },
      w,
    );
    // A withheld claim is marked on its rule's row, as in its proof.
    const mark =
      criterion.claim === undefined
        ? undefined
        : withheldMark(criterion.claim, w);
    // Nothing opens from a row, so it has no opening triangle.
    if (mark !== undefined) mark.dataset.row = "";
    if (mark !== undefined) verdictCell.append(mark);
    if (help !== undefined) verdictCell.append(el("small", "vhelp", help));
    // Every other judgment of the rule sealed in its case, beside the result (#3585).
    if (criterion.claim !== undefined)
      verdictCell.append(...caseJudgmentLines(criterion.claim));
    tr.append(verdictCell);
    if (!hasNotes) {
      tbody.append(tr);
      continue;
    }
    const noteCell = el("td", "rat");
    noteCell.dataset.head = w.t("lines.col.note");
    if (criterion.verdict === "not_applicable")
      noteCell.append(el("span", "muted", w.t("lines.note.not-applicable")));
    else if (criterion.rationale !== undefined)
      noteCell.append(
        el(
          "span",
          "sealed",
          judgeNote(
            criterion.rationale,
            criterion.claim?.verdict ?? criterion.verdict,
            w,
            criterion,
          ),
        ),
      );
    else noteCell.append(el("span", "muted", noNoteText(criterion, w)));
    tr.append(noteCell);
    tbody.append(tr);
  }
  table.append(tbody);
  const scroll = el("div", "tscroll");
  scroll.append(table);
  body.append(scroll);
  const spotInput: SpotCheck = {
    transcript: conversation.transcript,
    caseRecord: conversation.sourceCapsuleId,
    withheldCaseRecord: withheldCaseRecord(conversation),
    recordLink: caseSet,
    rules: conversation.criteria.flatMap((criterion) => {
      if (criterion.claim === undefined) return [];
      const label = criterionLabel(
        model,
        criterion.checkId,
        criterion.criterionId,
        w,
      );
      return [
        {
          name: label.label,
          ref: `${criterion.checkId}.${criterion.criterionId}`,
          worded: criterionWord(criterion, w),
          verdict: criterion.verdict,
          drawnVerdict: criterion.claim.verdict,
          wording: { text: label.text, source: label.source },
          rationale: criterion.rationale,
          rationaleFrom: criterion,
          noNote: noNoteText(criterion, w),
          judgePinDigest: criterion.judgePinDigest,
          reportState: criterion.reportState,
          wordingWithheld: caseTextWithheld(criterion.claim),
          ...(criterion.claim.tier === "recomputed"
            ? {
                recomputed: true,
                ...(reportContradicts(criterion.claim) ? {} : { noNote: "" }),
              }
            : {}),
        },
      ];
    }),
  };
  // A case with nothing to draw says so once (#1281).
  const empty =
    spotCheckEmpty(spotInput) &&
    !anyWording &&
    !wordings.includes("mixed") &&
    !hasNotes &&
    !conversation.criteria.some(
      (c) => reasonAmbiguous(c.claim) || reportContradicts(c.claim),
    );
  const gaps: string[] = [];
  // A recomputed rule has no judge wording or notes to be missing (#1353).
  const judgedCriteria = conversation.criteria.filter(
    (c) => c.claim?.tier !== "recomputed",
  );
  if (empty) gaps.push(w.t("spot.empty"));
  else if (
    !anyWording &&
    judgedCriteria.length > 0 &&
    // The spot check says it once above its first box.
    !everyRuleWithheld(spotInput.rules)
  )
    gaps.push(
      w.t(
        wordings.includes("mixed")
          ? "lines.gap.wording.mixed"
          : // Judged on text this copy withholds: the reports that would
            // state the wording are not carried (#889).
            conversation.criteria.some((c) => c.claim !== undefined) &&
              conversation.criteria.every(
                (c) => c.claim === undefined || caseTextWithheld(c.claim),
              )
            ? "lines.gap.wording.withheld"
            : "lines.gap.wording.none",
      ),
    );
  if (!hasNotes && !empty && judgedCriteria.length > 0)
    gaps.push(
      notesGap(
        judgedCriteria.flatMap((c) =>
          c.claim === undefined ? [] : [c.reportState],
        ),
        w,
        judgedCriteria.map((c) => c.claim),
      ),
    );
  if (gaps.length > 0) {
    const gap = el("p", "small", gaps.join(" "));
    gap.dataset.gaps = "true";
    body.append(gap);
  }

  // The conversation beside each rule's wording and verdict (spot-check.ts)
  const spot = empty ? undefined : spotCheckToggle(spotInput, w);
  if (spot !== undefined) body.append(spot);

  // The conversation itself: on a case-set page the spot check's first
  // column is its one copy (capsule-viewer#1079); a case with no claimed
  // rule, and any other report, draws it here.
  if (!empty && !(caseSet && spot !== undefined))
    body.append(
      conversationFold(
        conversation.transcript,
        conversation.sourceCapsuleId,
        w,
        withheldCaseRecord(conversation),
      ),
    );

  // The conversation's record ids and digests are not in the card: they are
  // in the report's Proofs in L2, under the trust section (#594, V5).
  return body;
}

/** Why a conversation or session shows no judge's notes, from its reports' states. */
export function notesGap(
  states: readonly (string | undefined)[],
  w: Words,
  claims: readonly (ResultClaim | undefined)[] = [],
): string {
  // The holder withheld the conversations, so the judge's reasons with them.
  const own = claims.filter((c) => c !== undefined);
  if (own.length > 0 && own.every((c) => caseTextWithheld(c)))
    return w.t("card.gap.notes.case-withheld");
  if (own.some((c) => reasonAmbiguous(c)))
    return w.t("card.gap.notes.ambiguous");
  if (own.some((c) => reportContradicts(c)))
    return w.t("card.gap.notes.contradicted");
  const set = new Set(states);
  return w.t(
    set.size === 1 && set.has("withheld")
      ? "card.gap.notes.withheld"
      : set.has("mismatch") || set.has("unreadable") || set.has("invalid")
        ? "card.gap.notes.unread"
        : set.has("withheld")
          ? "card.gap.notes.some-withheld"
          : "card.gap.notes.none",
  );
}

/** The proofs rows for a case's transcript, shared by both groupings. */
/**
 * Whether the record holding the transcript is the case record itself, as on
 * a case set, where both are the case's `case_bundle` record: the proofs then
 * show one row, the case record, said to hold the transcript
 * (capsule-viewer#888). agent-action-capsule's `findTranscript` names both
 * records by their own ids.
 */
export function caseHoldsTranscript(t: Conversation["transcript"]): boolean {
  return (
    (t.state === "verified" || t.state === "cited") &&
    t.caseRecordId !== undefined &&
    t.transcriptRecordId === t.caseRecordId
  );
}

/** The case record row's value with the words saying it holds the transcript, when it does. */
export function caseRecordText(
  text: string,
  t: Conversation["transcript"],
  w: Words,
): string {
  return caseHoldsTranscript(t)
    ? w.t("card.pf.case-record.holds-transcript", { record: text })
    : text;
}

export function transcriptRows(
  t: Conversation["transcript"],
  w: Words,
): [string, string][] {
  // The case record row already names this record (caseRecordText).
  const record: [string, string][] = caseHoldsTranscript(t)
    ? []
    : [
        [
          w.t("card.pf.transcript-record"),
          idText(w, t, "transcriptRecordId", t.transcriptRecordId ?? ""),
        ],
      ];
  if (t.state === "verified")
    return [
      ...record,
      [
        w.t("card.pf.input-digest"),
        w.t("card.pf.input-digest.verified", {
          digest: modelText(w, t, "inputDigest", t.inputDigest!),
        }),
      ],
    ];
  if (t.state === "cited")
    return [
      ...record,
      [
        w.t("card.pf.input-digest"),
        w.t("card.pf.input-digest.cited", {
          digest: modelText(w, t, "inputDigest", t.inputDigest!),
        }),
      ],
    ];
  return [
    [
      w.t("card.pf.transcript"),
      t.state === "absent"
        ? w.t("card.pf.transcript.absent")
        : w.t("card.pf.transcript.not-shown", {
            reason: t.reason ?? w.t("card.pf.transcript.default-reason"),
          }),
    ],
  ];
}

/** How a case is dated, in the proofs: the date as given, its zone, and the basis. */
export function datedText(dated: ConversationDate, w: Words): string {
  return w.t(
    dated.zone === "not-stated" ? "card.pf.dated.no-zone" : "card.pf.dated",
    {
      date:
        dated.stated !== undefined
          ? modelText(w, dated, "stated", dated.stated)
          : modelText(w, dated, "date", dated.date),
      basis: basisText(dated.basis, w),
    },
  );
}

/** Each conversation's record ids and digests, named by its case, once, where hashes belong (#594). */
function renderConversationProofs(
  host: HTMLElement,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
): void {
  const part = el("div", "rp-s");
  part.dataset.section = "conversation-proofs";
  part.append(el("h3", "", w.t("card.proofs.toggle")));
  const cases = [...model.conversations].sort((a, b) =>
    byCaseNumber(a.conversationId, b.conversationId),
  );
  for (const conversation of cases) {
    const box = el("div", "cp");
    box.dataset.conversationProofs = conversation.conversationId;
    box.append(
      el(
        "h5",
        "",
        caseParts(
          conversation.conversationId,
          w,
          modelRef(conversation, "conversationId"),
        ).label,
      ),
      conversationProofs(conversation, model, runInfo, w),
    );
    part.append(box);
  }
  conversationNotes(part, model.conversations, w);
  host.append(part);
}

/**
 * How to read and recompute the cases above, said once after the last case
 * (capsule-viewer#1092). "Derived from its probabilities" holds only when
 * every sealed rationale is the judge backend's own synthesized line; any
 * other rationale is shown as sealed, and `judgeNote` passes it through
 * unchanged. With both kinds, both are said.
 */
function conversationNotes(
  host: HTMLElement,
  conversations: readonly Conversation[],
  w: Words,
): void {
  if (conversations.length === 0) return;
  const note = (text: string, label?: string): void => {
    const p = el("p", "", text);
    if (label !== undefined) p.dataset.rationaleLabel = label;
    host.append(p);
  };
  const rationales = conversations
    .flatMap((c) => c.criteria.map((cr) => cr.rationale))
    .filter((r): r is string => r !== undefined);
  const lines = rationales.filter(isJudgeLine).length;
  if (lines > 0 && lines === rationales.length)
    note(w.t("lines.pf.derived"), "derived");
  else if (rationales.length > 0) {
    note(w.t("lines.pf.sealed-rationale"), "sealed");
    if (lines > 0) note(w.t("lines.pf.derived-lines"), "derived");
  }
  const counts = new Set(conversations.map((c) => c.criteria.length));
  const [count] = counts;
  note(
    counts.size === 1
      ? w.t("lines.pf.recompute", {
          verdicts: w.p("lines.pf.verdicts", count!, {
            n: countWord(count!, w),
          }),
        })
      : w.t("lines.pf.recompute.each"),
  );
}

/**
 * The pins this case's own reports state, when they are not the page's one
 * pin (two cases judged under different pins have none): each case says its
 * own, never the other's.
 */
function caseOwnPins(
  conversation: Conversation,
  runInfo: OutcomeReportRunInfo,
): string[] | undefined {
  const own = new Set(
    conversation.criteria.flatMap((c) =>
      c.judgePinDigest === undefined ? [] : [c.judgePinDigest],
    ),
  );
  if (own.size === 0) return undefined;
  return own.size === 1 && [...own][0] === runInfo.judgePinDigest
    ? undefined
    : [...own];
}

/**
 * Whether a report of this case states the page's judge pin: the run's pin is
 * the report's, so a case none of whose reports is read does not show it.
 */
function caseReadsPin(conversation: Conversation): boolean {
  return (
    conversation.criteria.length === 0 ||
    conversation.criteria.some((c) => c.judgePinDigest !== undefined)
  );
}

/** The pin digests the claims of a case state themselves, when no report of the case states one. */
function producerOnlyPins(conversation: Conversation): string[] | undefined {
  if (conversation.criteria.some((c) => c.judgePinDigest !== undefined))
    return undefined;
  const digests = new Set(
    conversation.criteria.flatMap((c) => {
      // A recomputed claim never takes a pin from the producer, as in
      // tallyJudges (module spec §2, capsule-viewer#1193).
      const pin =
        c.claim === undefined || c.claim.tier === "recomputed"
          ? undefined
          : statedJudgePin(c.claim);
      return pin === undefined ? [] : [pin.digest];
    }),
  );
  return digests.size === 0 ? undefined : [...digests];
}

function conversationProofs(
  conversation: Conversation,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
): HTMLElement {
  const box = el("div", "pf-b");
  box.dataset.proofsFor = conversation.conversationId;
  const rows: ([string, string] | [string, string, Record<string, string>])[] =
    [];
  rows.push([
    w.t("lines.pf.case"),
    modelText(w, conversation, "conversationId", conversation.conversationId),
  ]);
  const withheldRecord = withheldCaseRecord(conversation);
  rows.push([
    w.t("card.pf.case-record"),
    conversation.sourceCapsuleId === undefined
      ? withheldRecord === undefined
        ? w.t("card.pf.case-record.not-stated")
        : w.t("card.pf.case-record.withheld", {
            record: modelText(
              w,
              conversation,
              "withheldCaseId",
              withheldRecord,
            ),
          })
      : caseRecordText(
          conversation.caseFrom === "claims"
            ? w.t("lines.pf.case-record.from-claims", {
                record: modelText(
                  w,
                  conversation,
                  "sourceCapsuleId",
                  conversation.sourceCapsuleId,
                ),
              })
            : modelText(
                w,
                conversation,
                "sourceCapsuleId",
                conversation.sourceCapsuleId,
              ),
          conversation.transcript,
          w,
        ),
  ]);
  const dated = conversation.dated;
  if (dated.basis !== "judged") {
    rows.push([
      w.t("lines.pf.dated-by"),
      datedText(dated, w),
      { dated: dated.basis },
    ]);
    if (dated.importedAt !== undefined)
      rows.push([
        w.t("card.pf.imported"),
        modelText(w, dated, "importedAt", dated.importedAt),
      ]);
    rows.push([
      w.t("card.pf.judged-sealed"),
      sealedByCase.has(conversation)
        ? w.t("card.pf.judged-sealed.case-record", {
            day: modelText(
              w,
              conversation,
              "judgedDay",
              conversation.judgedDay,
            ),
          })
        : modelText(w, conversation, "judgedDay", conversation.judgedDay),
    ]);
  }
  rows.push(...transcriptRows(conversation.transcript, w));
  // A case none of whose reports states a pin, but whose claims carry the
  // producer's own: said as the producer's, never as a pin read from a report
  // (capsule-viewer#862).
  const producerPins = producerOnlyPins(conversation);
  rows.push([
    w.t("lines.pf.judge-pin"),
    producerPins !== undefined
      ? w.t("lines.pf.judge-pin.producer", {
          digest: producerPins.join(", "),
        })
      : caseOwnPins(conversation, runInfo) !== undefined
        ? w.t(
            caseOwnPins(conversation, runInfo)!.length > 1
              ? "lines.pf.judge-pin.reports"
              : "lines.pf.judge-pin.report",
            { digest: caseOwnPins(conversation, runInfo)!.join(", ") },
          )
        : runInfo.judgePinDigest === undefined || !caseReadsPin(conversation)
          ? pinNotShown(runInfo, w)
          : runInfo.judgePinRecomputes === true &&
              runInfo.judgePin !== undefined
            ? w.t("lines.pf.judge-pin.recomputed", {
                digest: modelText(
                  w,
                  model.runInfo,
                  "judgePinDigest",
                  runInfo.judgePinDigest,
                ),
                model: modelText(
                  w,
                  runInfo.judgePin,
                  "modelId",
                  runInfo.judgePin.modelId,
                ),
                prompt: modelText(
                  w,
                  runInfo.judgePin,
                  "promptDigest",
                  runInfo.judgePin.promptDigest,
                ),
                axes: modelText(
                  w,
                  runInfo.judgePin,
                  "axesDigest",
                  runInfo.judgePin.axesDigest,
                ),
              })
            : modelText(
                w,
                model.runInfo,
                "judgePinDigest",
                runInfo.judgePinDigest,
              ),
  ]);
  const dl = proofList(rows);
  dl.dataset.checkIt = conversation.conversationId;
  box.append(dl);

  box.append(el("h5", "", w.t("lines.pf.h.each-report")));
  const table = el("table", "crit pft");
  const head = element("thead");
  const headRow = element("tr");
  const columns = [
    w.t("lines.pf.col.rule"),
    w.t("lines.pf.col.verdict"),
    w.t("lines.pf.col.p"),
    w.t("lines.pf.col.report"),
    w.t("lines.pf.col.rationale"),
    w.t("card.pf.assurance"),
  ];
  headRow.append(
    ...columns.map((column, i) => el("th", i === 2 ? "n" : "", column)),
  );
  head.append(headRow);
  table.append(head);
  const tbody = element("tbody");
  for (const criterion of conversation.criteria) {
    const tr = element("tr");
    tr.dataset.proofCrit = `${criterion.checkId}.${criterion.criterionId}`;
    // The sealed verdict as data, whatever the pack's word for it.
    tr.dataset.verdict = criterion.verdict;
    tr.append(
      element(
        "td",
        criterionLabel(model, criterion.checkId, criterion.criterionId, w)
          .label,
      ),
      element("td", verdictText(criterion.verdict, w, criterion)),
    );
    const p = verdictProbability(criterion);
    const pCell = el(
      "td",
      "n",
      p === undefined
        ? "–"
        : modelDerived(w, "verdictprob", [[criterion]], fmtP(p)),
    );
    if (p !== undefined) pCell.dataset.p = fmtP(p);
    tr.append(pCell);
    tr.append(
      el(
        "td",
        "mono",
        criterion.claim === undefined
          ? w.t("lines.pf.no-claim")
          : `${criterion.reportCapsuleId === undefined ? w.t("lines.pf.not-cited") : idText(w, criterion, "reportCapsuleId", criterion.reportCapsuleId)}${criterion.reportRecordId === undefined ? "" : ` (${idText(w, criterion, "reportRecordId", criterion.reportRecordId)})`}`,
      ),
    );
    const rationale = el("td", "rat");
    if (criterion.rationale !== undefined) {
      const sealed = el(
        "code",
        "sealed",
        modelText(w, criterion, "rationale", criterion.rationale),
      );
      sealed.dataset.rationale = "sealed";
      const note = judgeNote(
        criterion.rationale,
        criterion.verdict,
        w,
        criterion,
      );
      // A judge backend's synthesized line reads as words; the line itself
      // stays in the report's sealed record (actionstate#4139).
      if (note === modelText(w, criterion, "rationale", criterion.rationale))
        rationale.append(sealed);
      else {
        const words = el("p", "", note);
        words.dataset.rationale = "words";
        rationale.append(words);
      }
    } else rationale.append(el("span", "muted", "–"));
    tr.append(rationale);
    // contract-report/v1 section 2: assurance stays on the claim.
    if (criterion.claim === undefined) tr.append(el("td", "muted", "–"));
    else {
      const [, text, data] = assuranceRow(criterion.claim, w);
      const cell = el("td", "asc", text);
      for (const [key, value] of Object.entries(data))
        cell.dataset[key] = value;
      const mark = withheldMark(criterion.claim, w);
      if (mark !== undefined) cell.append(el("br", ""), mark);
      tr.append(cell);
    }
    tbody.append(tr);
  }
  table.append(tbody);
  // A phone stacks each row (outcome-report-styles.ts), so each cell carries
  // its column's head, and the roles keep the table's meaning once the boxes
  // are blocks (capsule-viewer#1222).
  table.setAttribute("role", "table");
  for (const group of [head, tbody]) group.setAttribute("role", "rowgroup");
  for (const tr of table.querySelectorAll("tr")) tr.setAttribute("role", "row");
  for (const th of headRow.children) th.setAttribute("role", "columnheader");
  for (const tr of tbody.children)
    [...tr.children].forEach((td, i) => {
      td.setAttribute("role", "cell");
      (td as HTMLElement).dataset.head = columns[i]!;
    });
  const scroll = el("div", "tscroll");
  scroll.append(table);
  box.append(scroll);
  return box;
}

/**
 * The reasons a judge pin is not in the bundle, shared by both groupings:
 * withheld reports are not the same as an unstated pin, and a mismatched
 * report is neither. Empty when there is no such reason.
 */
export function pinAbsence(
  info: {
    readonly reportsMismatched?: number;
    readonly reportsUnreadable?: number;
    readonly reportsInvalid?: number;
    readonly reportsCited?: number;
    readonly reportsWithheld?: number;
  },
  w: Words,
): string | undefined {
  const unread =
    (info.reportsMismatched ?? 0) +
    (info.reportsUnreadable ?? 0) +
    (info.reportsInvalid ?? 0);
  // Each figure is the run info's own, where the card registered its model (#533).
  const cited =
    info.reportsCited === undefined
      ? fmtCount(0)
      : modelText(
          w,
          info,
          "reportsCited",
          fmtCount(info.reportsCited),
          "number",
        );
  const parts: string[] = [];
  if (info.reportsWithheld !== undefined)
    parts.push(
      w.t("card.pin.withheld", {
        count: modelText(
          w,
          info,
          "reportsWithheld",
          fmtCount(info.reportsWithheld),
          "number",
        ),
        total: cited,
      }),
    );
  if (unread > 0)
    parts.push(
      w.t("card.pin.unread", { count: fmtCount(unread), total: cited }),
    );
  return parts.length === 0
    ? undefined
    : w.t("card.pin.not-in-bundle", { reasons: parts.join("; ") });
}

/** What a page says when no judge pin is drawn. */
function pinNotShown(runInfo: OutcomeReportRunInfo, w: Words): string {
  if (!runInfo.pinned) return w.t("lines.pin.differs");
  return pinAbsence(runInfo, w) ?? w.t("lines.pin.not-stated");
}

function renderConversationList(
  conversations: readonly Conversation[],
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  key: string,
  w: Words,
): HTMLElement {
  const list = el("div", "convs");
  list.dataset.conversationsFor = key;
  list.dataset.conversationCount = String(conversations.length);
  if (conversations.length === 0)
    list.append(el("p", "small", w.t("lines.list.empty")));
  // A case-set rule cell's key ends in its column; the rule is what comes before it.
  const rule = key.startsWith("rule:")
    ? key
        .slice("rule:".length)
        .replace(/:(met|not_met|undecided|unverified|out_of_scope)$/u, "")
    : undefined;
  // A compact row, never the card: each view draws a case's card once, in
  // its conversation list (capsule-viewer#801, One card home per view).
  // By task and trial number, the order the Proofs list and the case cards use
  // (actionstate#4141): a sort as text reads 0, 1, 12, 27, 3.
  for (const conversation of [...conversations].sort((a, b) =>
    byCaseNumber(a.conversationId, b.conversationId),
  ))
    list.append(conversationRow(conversation, model, w, rule));
  return list;
}

/**
 * A conversation named where a list or drawer names it (capsule-viewer#801):
 * its name as its card names it, its result for the row's rule (or its own
 * status), and a link to its card in All obligations' conversation list.
 */
function conversationRow(
  conversation: Conversation,
  model: LinesModel,
  w: Words,
  rule?: string,
): HTMLElement {
  const row = el("div", "conv-row vs-row");
  row.dataset.rowCase = conversation.conversationId;
  const parts = caseParts(
    conversation.conversationId,
    w,
    modelRef(conversation, "conversationId"),
  );
  const link = el("a", "cid", parts.label);
  const own =
    rule === undefined
      ? undefined
      : conversation.criteria.find(
          (c) => `${c.checkId}.${c.criterionId}` === rule,
        );
  link.setAttribute(
    "href",
    caseHref(conversation.conversationId, own === undefined ? undefined : rule),
  );
  row.append(link);
  if (parts.model !== undefined) row.append(el("span", "cmodel", parts.model));
  // A differing judgment is said beside the result wherever a row shows it (#3585).
  const beside = (rule === undefined ? conversation.criteria : own ? [own] : [])
    .flatMap((c) => (c.claim === undefined ? [] : [c.claim]))
    .flatMap(differingJudgmentLines);
  if (own !== undefined) {
    row.dataset.ruleResult = rule!;
    row.append(wordPill(criterionWord(own, w), own.verdict), ...beside);
  } else {
    const status = conversationStatus(conversation, model.gating);
    row.append(
      wordPill(statusWord(status, conversation, w, model.gating), status),
      ...beside,
    );
  }
  return row;
}

/** Toggle 1 on a summary line: the conversations behind it, listed in place, built on open. */
function drill(
  label: string,
  build: () => Node,
  key: string,
): HTMLDetailsElement {
  const details = levelToggle(1, label, build, { className: "line" });
  details.dataset.drill = key;
  return details;
}

function conversationsDrill(
  label: string,
  conversations: readonly Conversation[],
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  key: string,
  w: Words,
  records?: HTMLElement,
): HTMLDetailsElement {
  // The supporting records are mounted with the closed drill, not built when it
  // opens (#2416 E, #2424): the record's "Cited by" list counts them at the
  // default depth. Only the conversation rows wait for the drill to open, and
  // they go before the records, where the reader reads them.
  const details = drill(
    label,
    () => {
      const list = renderConversationList(
        conversations,
        model,
        runInfo,
        key,
        w,
      );
      if (records === undefined) return list;
      details.insertBefore(expandMarksIn(list), records);
      return document.createDocumentFragment();
    },
    key,
  );
  if (records !== undefined) details.append(records);
  listsCases(
    details,
    conversations.map((c) => c.conversationId),
  );
  return details;
}

/** A criterion's label for a missed-reason group, from the terms; the id itself when the terms don't name it. */
function missedReasonLabel(
  terms: OutcomeReportModel["terms"],
  checkId: string,
  criterionId: string,
  w?: Words,
): string {
  const check = terms.checks.find((c) => c.id === checkId);
  const criterion = check?.criteria.find((c) => c.id === criterionId);
  return check === undefined || criterion === undefined
    ? `${checkId}.${criterionId}`
    : `${w?.row(`${checkId}.${criterionId}`, "label") ?? criterion.label} (${w === undefined ? check.question : groupTitle(check, w)})`;
}

/** A rule group's heading: the pack's `group.<check>.title` when it sets one (contract-report/v1 section 3), else the contract's question. */
function groupTitle(
  check: OutcomeReportModel["terms"]["checks"][number],
  w: Words,
): string {
  return w.group(check.id) ?? modelText(w, check, "question", check.question);
}

/**
 * Group missed conversations by THIS view's own reason: the first criterion
 * where `isMiss` is true -- never AAC's `missedReasonGroups`, whose notion of
 * "missed" still includes `failed`/`unsupported` (0.5.0's `missedReasonGroups`
 * picks the first not_met/failed/unsupported criterion in criteria order, so
 * a conversation with [c1 failed, c2 not_met] files under c1, though this
 * view counts it missed only for c2's sake -- see `isMiss`, `isUnverified`).
 * A reason is the producer's sealed reason code when the terms give it a
 * label (`terms.reasonCodes`), else the first rule not met; a raw code is
 * never shown.
 */
export function groupMissedReasons(
  missed: readonly Conversation[],
  terms: OutcomeReportModel["terms"],
  w?: Words,
  gating?: Gating,
): readonly MissedReasonGroup[] {
  const labelledReasonCode = (code: string | undefined): string | undefined =>
    code === undefined ? undefined : terms.reasonCodes[code];
  const groups = new Map<string, Conversation[]>();
  const structured = new Map<string, boolean>();
  const labels = new Map<string, string>();
  for (const conversation of missed) {
    const first = counted(conversation, gating).criteria.find((c) =>
      isMiss(c.verdict),
    );
    if (first === undefined) continue;
    const label = labelledReasonCode(first.reasonCode);
    const key =
      label !== undefined
        ? first.reasonCode!
        : `${first.checkId}.${first.criterionId}`;
    const list = groups.get(key) ?? [];
    list.push(conversation);
    groups.set(key, list);
    structured.set(key, label !== undefined);
    labels.set(
      key,
      label ?? missedReasonLabel(terms, first.checkId, first.criterionId, w),
    );
  }
  return [...groups.entries()]
    .map(([key, conversations]) => ({
      key,
      label: labels.get(key)!,
      structured: structured.get(key)!,
      conversations,
    }))
    .sort((a, b) => b.conversations.length - a.conversations.length);
}

/**
 * The missed line's toggle: why conversations missed, then the missed
 * conversations under each reason, in place. A reason is the producer's
 * sealed reason code when the terms give it a label (`terms.reasonCodes`),
 * else the first rule not met; a raw code is never shown. Content of the
 * one level-1 toggle, never a level of its own.
 */
function whyMissed(
  missed: readonly Conversation[],
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
): HTMLElement {
  const box = el("div", "why-missed");
  box.dataset.section = "why-missed";
  const groups = groupMissedReasons(missed, model.terms, w, model.gating);
  // A reason is the page's own grouping of the model's conversations: its label and count name that rule (#533).
  const reasonLabel = (group: MissedReasonGroup): string =>
    modelDerived(
      w,
      `missedreasonlabel:${group.key}`,
      [[model.conversations]],
      plain(group.label),
    );
  const reasonCount = (group: MissedReasonGroup): string =>
    modelDerived(
      w,
      `missedreason:${group.key}`,
      [[model.conversations]],
      fmtCount(group.conversations.length),
    );
  box.dataset.reasons = String(groups.length);
  box.append(el("h5", "", w.t("lines.why-missed.h")));
  const table = element("table");
  const tbody = element("tbody");
  for (const group of groups) {
    const tr = element("tr");
    tr.dataset.reasonKey = group.key;
    tr.dataset.reasonStructured = String(group.structured);
    tr.dataset.count = String(group.conversations.length);
    tr.append(
      element("td", reasonLabel(group)),
      el("td", "n", reasonCount(group)),
    );
    tbody.append(tr);
  }
  table.append(tbody);
  const anyStructured = groups.some((g) => g.structured);
  box.append(
    el(
      "p",
      "small",
      w.t(
        anyStructured
          ? "lines.why-missed.structured"
          : "lines.why-missed.unstructured",
      ),
    ),
  );
  box.append(table);
  for (const group of groups) {
    const head = el(
      "div",
      "rsn-h",
      w.t("lines.why-missed.reason", {
        reason: reasonLabel(group),
        count: reasonCount(group),
      }),
    );
    head.dataset.reasonFor = group.key;
    box.append(head);
    box.append(
      renderConversationList(
        group.conversations,
        model,
        runInfo,
        `reason:${group.key}`,
        w,
      ),
    );
  }
  return box;
}

// ---------------------------------------------------------------------------
// The sheet: header meta, report lines, stamp, tamper note
// ---------------------------------------------------------------------------

/** The pack and version as one line: both come from the claims' `contract_ref` (see `readOutcomeReportTerms`), or read "not stated". */
function packLine(model: LinesModel, w: Words): string {
  const { id, version } = model.terms.pack;
  if (id === NOT_STATED) return w.t("card.not-stated");
  // An id that ends in its version says it once (#1457 F6).
  return id.endsWith(`/v${version}`)
    ? modelText(w, model.terms.pack, "id", id)
    : w.t("lines.pack-line", {
        id: modelText(w, model.terms.pack, "id", id),
        version: modelText(w, model.terms.pack, "version", version),
      });
}

// ---------------------------------------------------------------------------
// Dating: which date the calendar and period count a conversation under, and
// the plain label that says so (see `ConversationDate`)
// ---------------------------------------------------------------------------

export function span(
  days: readonly string[],
  w: Words,
  /** A day as drawn, with its source where the caller names one (#533): the first (0) or the last (1). */
  mark: (end: 0 | 1, day: string) => string = (_end, day) => day,
): string {
  const first = days[0];
  const last = days[days.length - 1];
  if (first === undefined || last === undefined)
    return w.t("card.span.unknown");
  return first === last
    ? mark(0, first)
    : w.t("card.span", { from: mark(0, first), to: mark(1, last) });
}

/** The marks of a span over a model's own list of days: its first and last entries. */
export const spanOf =
  (w: Words, days: readonly string[]) =>
  (end: 0 | 1, day: string): string =>
    modelText(w, days, String(end === 0 ? 0 : days.length - 1), day);

/** What a case's date is, in words. */
export const basisText = (basis: ConversationDate["basis"], w: Words): string =>
  w.t(`card.basis.${basis}`);

/** The page's one plain statement of what its dates are, or undefined when every conversation is dated by the day it was judged (the card's behaviour before record dating). */
function datingNote(model: LinesModel, w: Words): string | undefined {
  return datingStatement(model.dating, model.totalCount, w);
}

/** `datingNote` over any card's dating (both groupings share it), `total` being the conversations it counts. */
export function datingStatement(
  dating: SealedDating,
  total: number,
  w: Words,
): string | undefined {
  const { basis, counts, zoneNotStated } = dating;
  if (basis === "judged") return undefined;
  const date = sealedDateOf(dating, w);
  const sealed =
    date === undefined
      ? w.t("card.dating.sealed.none")
      : w.t("card.dating.sealed", { date });
  const parts: string[] = [];
  if (basis === "source") parts.push(w.t("card.dating.source"));
  else if (basis === "record") parts.push(w.t("card.dating.record"));
  else {
    parts.push(w.t("card.dating.mixed"));
    if (counts.source > 0)
      parts.push(w.t("card.dating.mixed.source", { n: String(counts.source) }));
    if (counts.record > 0)
      parts.push(w.t("card.dating.mixed.record", { n: String(counts.record) }));
    if (counts.judged > 0)
      parts.push(w.t("card.dating.mixed.judged", { n: String(counts.judged) }));
  }
  parts.push(sealed);
  if (counts.source > 0) parts.push(w.t("card.dating.self-attested"));
  if (zoneNotStated > 0)
    parts.push(
      w.t("card.dating.tz", {
        count: String(zoneNotStated),
        total: String(total),
      }),
    );
  return parts.join(" ");
}

/**
 * The canvas's H1 names the month ("Outcome report: conversations of October 2026", #834). The month
 * is the calendar month of the dates the report covers, drawn only when
 * every dated conversation falls in the one month; a report over a longer or
 * dateless period keeps the plain title, never a guessed month. When the
 * case set states its period, the month title needs that period to be the
 * whole month: a week's page keeps the plain title (#931 hand run).
 */
function reportTitle(
  model: LinesModel,
  w: Words,
  stated?: { readonly from: string; readonly to: string },
): string {
  const title = w.section3("report.title") ?? w.t("lines.title");
  // A host's own report name (contract-report/v1 section 3) is drawn as
  // given: the month title is a built-in pack's wording of its default name.
  if (w.section3("report.title") !== undefined) return title;
  const first = model.days[0]?.date;
  const last = model.days[model.days.length - 1]?.date;
  if (first === undefined || last === undefined) return title;
  const month = /^(\d{4})-(\d{2})-\d{2}/.exec(first);
  if (month === null || last.slice(0, 7) !== first.slice(0, 7)) return title;
  const n = Number(month[2]);
  if (n < 1 || n > 12) return title;
  if (stated !== undefined && !wholeMonth(stated, month[1]!, month[2]!))
    return title;
  return w.t("lines.title.month", {
    month: w.t(`calendar.month.${n}`),
    year: modelDerived(w, "firstyear", [[model.days]], month[1]!),
  });
}

/** Whether a stated period is exactly the calendar month `year`-`month`. */
function wholeMonth(
  stated: { readonly from: string; readonly to: string },
  year: string,
  month: string,
): boolean {
  const last = new Date(Date.UTC(Number(year), Number(month), 0)).getUTCDate();
  return (
    stated.from === `${year}-${month}-01` &&
    stated.to === `${year}-${month}-${String(last).padStart(2, "0")}`
  );
}

/** The report's title, its one-line summary and when its terms were locked. */
function titleBlock(
  model: LinesModel,
  w: Words,
  stated?: { readonly from: string; readonly to: string },
  /** The core's header already holds the title (#868): only what goes under it. */
  coreTitle = false,
): HTMLElement {
  const title = el("div", "ih-title");
  if (!coreTitle)
    title.append(el("h1", "inv-title", reportTitle(model, w, stated)));
  const summary = reportSummary(w);
  if (summary !== undefined) title.append(summary);
  // No Evidence Contract field states when the terms were locked; the line
  // is drawn only when one does, never as a standing "not stated".
  if (model.terms.pack.locked !== NOT_STATED)
    title.append(
      el(
        "div",
        "inv-sub",
        w.t("lines.meta.locked", { locked: model.terms.pack.locked }),
      ),
    );
  return title;
}

/**
 * A case-set page draws its title before the calendar and the pack card, as
 * the site sample's title stands before them (capsule-viewer#862).
 */
function renderTitle(
  host: HTMLElement,
  model: LinesModel,
  w: Words,
  stated?: { readonly from: string; readonly to: string },
  coreTitle = false,
): void {
  const block = titleBlock(model, w, stated, coreTitle);
  if (!block.hasChildNodes()) return;
  const section = el("section", "");
  section.dataset.section = "title";
  const row = el("div", "ih-row");
  row.append(block);
  section.append(row);
  host.append(section);
}

function renderMeta(
  host: HTMLElement,
  model: LinesModel,
  w: Words,
  notes: HTMLElement,
  /** The period the Result's case set states, when it states one (case-day.ts): the header shows it, not the span of the days that hold a conversation. */
  stated?: { readonly from: string; readonly to: string },
  /** A page that draws its title elsewhere (renderTitle) leaves it out of the pack card. */
  titleApart = false,
  /** The core's calendar states the dating under its grid (#942): the footnotes say it no second time. */
  datedElsewhere = false,
): void {
  const section = el("section", "");
  section.dataset.section = "meta";

  const row1 = el("div", "ih-row");
  const bill = el("div", "party");
  bill.append(el("div", "k", w.t("lines.meta.pack")));
  bill.append(el("div", "v", packLine(model, w)));
  row1.append(bill);
  if (!titleApart) row1.append(titleBlock(model, w, stated));
  section.append(row1);

  const row2 = el("div", "ih-row");
  const details = el("div", "meta");
  const first = model.days[0]?.date;
  const last = model.days[model.days.length - 1]?.date;
  // The first and last day of the model's days, as its own fields (#533).
  const firstShown =
    first === undefined ? "" : modelText(w, model.days[0]!, "date", first);
  const lastShown =
    last === undefined
      ? ""
      : modelText(w, model.days[model.days.length - 1]!, "date", last);
  const metaRow = (label: string, value: string): void => {
    const line = element("div");
    line.append(element("span", label), element("span", value));
    details.append(line);
  };
  // Each date row says what its date is (#834; Sherlock2, ops u337 and
  // u338): a period the case set states is the one its conversations were
  // selected from, not judged in; a span of days no conversation dates
  // itself is the days they were judged; otherwise the conversations' own
  // dates (a mix is explained by the dating note).
  metaRow(
    w.t(
      stated !== undefined
        ? "lines.meta.period.selection"
        : model.dating.basis === "judged"
          ? "lines.meta.period.judged"
          : "lines.meta.period.conversations",
    ),
    stated !== undefined
      ? stated.from === stated.to
        ? stated.from
        : w.t("card.span", { from: stated.from, to: stated.to })
      : first === undefined || last === undefined
        ? w.t("lines.meta.no-conversations")
        : first === last
          ? firstShown
          : w.t("card.span", { from: firstShown, to: lastShown }),
  );
  if (stated !== undefined)
    details.lastElementChild!.setAttribute("data-period", "case-set");
  const note = datingNote(model, w);
  // When the Result itself was sealed, on every page (u338).
  metaRow(
    w.t("lines.meta.sealed"),
    sealedDateOf(model.dating, w) ?? w.t("card.sealed.none"),
  );
  details.lastElementChild!.setAttribute("data-sealed", "");
  metaRow(
    w.t("lines.meta.conversations"),
    modelText(w, model, "totalCount", fmtCount(model.totalCount), "number"),
  );
  const checked = el("div", "party");
  const rules = model.terms.checks.reduce((n, c) => n + c.criteria.length, 0);
  checked.append(el("div", "k", w.t("lines.meta.what-checked")));
  const groups = model.terms.checks.length;
  const what = el(
    "div",
    "d",
    w.t("lines.meta.what-checked.text", {
      rules: w.p("lines.meta.rules", rules, {
        n: modelDerived(w, "rulecount", [[model.terms.checks]], String(rules)),
      }),
      groups: w.p("lines.meta.groups", groups, {
        n: modelText(w, model.terms, "checks", String(groups), "len"),
      }),
      questions: sourcedList(
        w,
        model.terms.checks.map((c) => groupTitle(c, w)),
        " · ",
      ),
    }),
  );
  what.dataset.whatChecked = String(rules);
  checked.append(what);
  // What the report covers and leaves out (#640).
  const covers = el(
    "div",
    "d",
    w.t("lines.meta.covers", {
      conversations: w.p("lines.meta.covers.conversations", model.totalCount, {
        n: modelText(
          w,
          model,
          "totalCount",
          fmtCount(model.totalCount),
          "number",
        ),
      }),
      transcripts: transcriptsLeftOut(model.conversations)
        ? w.t("lines.meta.covers.transcripts")
        : "",
    }),
  );
  covers.dataset.covers = String(model.totalCount);
  checked.append(covers);
  row2.append(checked, details);
  section.append(row2);
  if (note !== undefined && !datedElsewhere) {
    const label = el("p", "date-note", note);
    label.dataset.dateNote = model.dating.basis;
    notes.append(label);
  }
  host.append(section);
}

/**
 * True when no listed conversation shows its transcript (each is absent or
 * not shown), so the scope line may say the transcripts are left out. A
 * conversation whose turns are shown (verified, or cited by every claim)
 * makes that false, so a mixed bundle says nothing about them (#640).
 */
export function transcriptsLeftOut(
  conversations: readonly { readonly transcript: { readonly state: string } }[],
): boolean {
  return conversations.every(
    (c) => c.transcript.state !== "verified" && c.transcript.state !== "cited",
  );
}

/**
 * A case-set page's tiles (case-tiles.ts): conversations by status, the same
 * classification the headline sentence and the result table use.
 */
function renderLinesTiles(
  host: HTMLElement,
  model: LinesModel,
  w: Words,
  placeholder?: Awaited<ReturnType<typeof headlinePlaceholder>>,
): void {
  const count = (status: ConversationStatus): number =>
    model.conversations.filter(
      (c) => conversationStatus(c, model.gating) === status,
    ).length;
  const of = w.p("lines.tile.of", model.totalCount, {
    n: modelText(w, model, "totalCount", fmtCount(model.totalCount), "number"),
  });
  const tile = (status: ConversationStatus, always: boolean) => {
    const n = count(status);
    const shown = modelDerived(
      w,
      `convstatus:${status}`,
      [[model.conversations]],
      fmtCount(n),
    );
    return {
      status,
      label: w.t(`lines.tile.${status}`),
      // The Result table below states no count a tile states (#942), so a
      // tile carries the percentage option the table's column did.
      shown: model.options.percentages
        ? fmtShare(n, model.totalCount, true, w)
        : shown,
      count: n,
      of,
      always,
    };
  };
  host.append(
    renderCaseTiles(
      [
        tile("resolved", true),
        tile("missed", true),
        tile("unverified", false),
        tile("undecided", false),
        tile("nothing-applied", false),
        tile("none-counted", false),
      ],
      "conversations",
      model.totalCount,
      placeholder === undefined ? undefined : w.t(`front.chip.${placeholder}`),
    ),
  );
}

// ---------------------------------------------------------------------------
// Summary: report lines
// ---------------------------------------------------------------------------

/**
 * The conversations of each status the headline sentence and the result
 * table both count (the same classification as the case tiles).
 */
function statusGroups(model: LinesModel) {
  const byStatus = (status: ConversationStatus) =>
    model.conversations.filter(
      (c) => conversationStatus(c, model.gating) === status,
    );
  const judgedUndecided = byStatus("undecided");
  const nothingApplied = byStatus("nothing-applied");
  return {
    resolved: byStatus("resolved"),
    missed: byStatus("missed"),
    unverified: byStatus("unverified"),
    undecided: [...judgedUndecided, ...nothingApplied],
    judgedUndecided,
    nothingApplied,
    noneCounted: byStatus("none-counted"),
  };
}

/** The shown counts the headline and the table share, each naming the conversations it counts and the total its model field (#533). */
function lineFigures(model: LinesModel, w: Words) {
  const sc = (kinds: string, n: number): string =>
    modelDerived(
      w,
      `convstatus:${kinds}`,
      [[model.conversations]],
      fmtCount(n),
    );
  const heldShown = (n: number): string =>
    modelDerived(w, "heldconversations", [[model.conversations]], fmtCount(n));
  const totalShown = modelText(
    w,
    model,
    "totalCount",
    fmtCount(model.totalCount),
    "number",
  );
  return { sc, heldShown, totalShown };
}

/**
 * The one line stating the Result, before the banner (#769): the same counts
 * as the table below, as the Terms Pack canvas opens with them: whole
 * numbers, never a share. The first carries the total the rest are of. A
 * conversation no rule applied to is not "could not be decided": the judge
 * had nothing to decide, and the table says so in its own words.
 */
function renderHeadline(
  opening: HTMLElement,
  model: LinesModel,
  w: Words,
  /** Every counted judged verdict is a mock or stand-in judge's (evidencebook-skills#965). */
  placeholder?: Awaited<ReturnType<typeof headlinePlaceholder>>,
): void {
  const headline = el("p", "headline");
  headline.dataset.headline = "lines";
  opening.append(headline);
  const {
    resolved,
    missed,
    unverified,
    judgedUndecided,
    nothingApplied,
    noneCounted,
  } = statusGroups(model);
  const { sc, totalShown } = lineFigures(model, w);
  const headlineParts = [
    w.p("lines.headline", model.totalCount, {
      resolved: sc("resolved", resolved.length),
      n: totalShown,
    }),
    w.t("lines.headline.missed", { n: sc("missed", missed.length) }),
  ];
  if (unverified.length > 0)
    headlineParts.push(
      w.t("lines.headline.unverified", {
        n: sc("unverified", unverified.length),
      }),
    );
  if (judgedUndecided.length > 0)
    headlineParts.push(
      w.p("lines.headline.undecided", judgedUndecided.length, {
        n: sc("undecided", judgedUndecided.length),
      }),
    );
  if (nothingApplied.length > 0)
    headlineParts.push(
      w.t("lines.headline.nothing-applied", {
        n: sc("nothing-applied", nothingApplied.length),
      }),
    );
  if (noneCounted.length > 0)
    headlineParts.push(
      w.t("lines.headline.none-counted", {
        n: sc("none-counted", noneCounted.length),
      }),
    );
  // No conversation, no sentence: "0 of 0 resolved" says nothing true.
  // A mock or stand-in judge's counts say so in the sentence itself (evidencebook-skills#965).
  if (placeholder !== undefined)
    headlineParts.unshift(w.t(`front.headline.${placeholder}`));
  headline.textContent = model.totalCount === 0 ? "" : headlineParts.join(" ");
  headline.hidden = model.totalCount === 0;
}

function renderLines(
  host: HTMLElement,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
  notes: HTMLElement,
  /**
   * The case tiles above state each status's count (a case-set page), so
   * the table states them no second time (#942): its status rows keep their
   * label, help and drill, and only the rows no tile counts (held, added)
   * keep a count.
   */
  tiled = false,
): void {
  const section = el("section", "");
  section.dataset.section = "lines";
  const table = document.createElement("table");
  table.className = "lines";
  table.dataset.rows = "report-lines";
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  headRow.append(element("th", w.t("lines.col.result")));
  thead.append(headRow);
  table.append(thead);
  const tbody = document.createElement("tbody");
  const { resolved, missed, unverified, undecided, noneCounted } =
    statusGroups(model);
  const { sc, heldShown, totalShown } = lineFigures(model, w);
  const share = (n: number, kinds: string) =>
    fmtShare(n, model.totalCount, model.options.percentages, w, {
      count: sc(kinds, n),
      total: totalShown,
    });
  // held is read from the calibration claim's cited ratings, resolved from claim rollups --
  // two independent sources this card shows side by side and never
  // subtracts one from the other.
  type Line = {
    key: string;
    label: string;
    help: string;
    count: number;
    shown: string;
    behind?: readonly Conversation[];
  };
  const line = (
    key: string,
    count: number,
    shown: string,
    behind?: readonly Conversation[],
  ): Line => ({
    key,
    label: w.t(`lines.line.${key}`),
    help: w.t(`lines.line.${key}.help`),
    count,
    shown,
    ...(behind === undefined ? {} : { behind }),
  });
  const lines: Line[] = [
    line(
      "resolved",
      resolved.length,
      share(resolved.length, "resolved"),
      resolved,
    ),
    line("missed", missed.length, share(missed.length, "missed"), missed),
  ];
  if (unverified.length > 0)
    lines.push(
      line(
        "unverified",
        unverified.length,
        share(unverified.length, "unverified"),
        unverified,
      ),
    );
  if (undecided.length > 0)
    lines.push(
      line(
        "undecided",
        undecided.length,
        share(undecided.length, "undecided+nothing-applied"),
        undecided,
      ),
    );
  if (noneCounted.length > 0)
    lines.push(
      line(
        "none-counted",
        noneCounted.length,
        share(noneCounted.length, "none-counted"),
        noneCounted,
      ),
    );
  // A person's re-grades are lines only when this bundle has one; their
  // absence is said where the re-grade records are (renderHumanChecks).
  const held = [...heldConversations(model)];
  if (held.length > 0)
    lines.push(
      line(
        "held",
        held.length,
        w.p("lines.line.held.share", model.totalCount, {
          n: heldShown(held.length),
          total: totalShown,
        }),
        held,
      ),
    );
  if (model.addedCount > 0)
    lines.push(
      line(
        "added",
        model.addedCount,
        modelText(w, model, "addedCount", fmtCount(model.addedCount), "number"),
      ),
    );
  const tiledKeys = new Set([
    "resolved",
    "missed",
    "unverified",
    "undecided",
    "none-counted",
  ]);
  const counted = (key: string): boolean => !tiled || !tiledKeys.has(key);
  const columns = lines.some((l) => counted(l.key)) ? 2 : 1;
  if (columns === 2)
    headRow.append(el("th", "n", w.t("lines.lines.col.conversations")));
  for (const line of lines) {
    const tr = document.createElement("tr");
    tr.dataset.line = line.key;
    tr.dataset.count = String(line.count);
    const desc = el("td", "desc");
    desc.append(el("b", "", line.label));
    desc.append(el("small", "", line.help));
    if (line.behind !== undefined && line.behind.length > 0) {
      const label = w.p("lines.drill.show", line.behind.length, {
        n:
          line.key === "held"
            ? heldShown(line.behind.length)
            : sc(
                line.key === "undecided"
                  ? "undecided+nothing-applied"
                  : line.key,
                line.behind.length,
              ),
      });
      const behind = line.behind;
      let details: HTMLDetailsElement;
      if (line.key === "missed") {
        details = drill(
          label,
          () => whyMissed(behind, model, runInfo, w),
          line.key,
        );
        listsCases(
          details,
          behind.map((c) => c.conversationId),
        );
      } else
        details = conversationsDrill(
          label,
          behind,
          model,
          runInfo,
          line.key,
          w,
        );
      desc.append(details);
    }
    if (counted(line.key)) tr.append(desc, el("td", "n", line.shown));
    else {
      if (columns === 2) (desc as HTMLTableCellElement).colSpan = 2;
      tr.dataset.countIn = "tiles";
      tr.append(desc);
    }
    tbody.append(tr);
  }
  table.append(tbody);
  section.append(table);
  // Under the counts: the results with a judgment that differs, each line opening their cases (#3585).
  // The claims counted above: none not yet in force.
  const current = model.conversations.flatMap((c) =>
    c.criteria.flatMap((cr) => (cr.claim === undefined ? [] : [cr.claim])),
  );
  differingJudgmentCounts(current).forEach((count, i) => {
    const held = new Set(count.claims);
    section.append(
      conversationsDrill(
        count.line,
        model.conversations.filter((c) =>
          c.criteria.some((cr) => cr.claim !== undefined && held.has(cr.claim)),
        ),
        model,
        runInfo,
        `other-judgments-${i}`,
        w,
      ),
    );
  });
  if (model.notApplicableCount > 0) {
    const na = el(
      "p",
      "na-note",
      w.p("lines.na-note", model.notApplicableCount, {
        n: modelText(
          w,
          model,
          "notApplicableCount",
          fmtCount(model.notApplicableCount),
          "number",
        ),
      }),
    );
    na.dataset.line = "not-applicable";
    na.dataset.count = String(model.notApplicableCount);
    notes.append(na);
  }
  // Result v0 section 4.2: out of scope is counted on its own, never as not
  // applicable and never as met; said only when a bundle has one.
  if (model.outOfScopeCount > 0) {
    const oos = el(
      "p",
      "na-note",
      w.p("lines.oos-note", model.outOfScopeCount, {
        n: modelText(
          w,
          model,
          "outOfScopeCount",
          fmtCount(model.outOfScopeCount),
          "number",
        ),
      }),
    );
    oos.dataset.line = "out-of-scope";
    oos.dataset.count = String(model.outOfScopeCount);
    notes.append(oos);
  }
  host.append(section);
}

// ---------------------------------------------------------------------------
// Summary: results rule by rule
// ---------------------------------------------------------------------------

/**
 * The not-yet-in-force section (module spec section 2, Applicability): the
 * later criteria of every conversation, in their own section after the
 * rules, never merged with them and counted in no tally above. A conversation
 * whose every claim is later appears only here, never as "could not decide".
 * Each criterion's result carries the readiness label, so a later not_met is
 * never read as a violation.
 */
function renderNotYetInForce(
  host: HTMLElement,
  model: LinesModel,
  w: Words,
): void {
  const entries = [
    ...model.conversations.map((c) => ({ c, later: c.notYetInForce })),
    ...model.notYetInForce.map((c) => ({ c, later: c.notYetInForce })),
  ].filter((e) => e.later.length > 0);
  if (entries.length === 0) return;
  const total = entries.reduce((sum, e) => sum + e.later.length, 0);
  const section = el("section", "sec");
  section.dataset.section = "not-yet-in-force";
  section.dataset.count = String(total);
  section.append(
    el(
      "h2",
      "",
      w.t("applicability.not_yet_in_force.title", { n: fmtCount(total) }),
    ),
    el("p", "lede", w.t("applicability.not_yet_in_force.note")),
  );
  const list = el("ul", "later-list");
  for (const { c, later } of entries) {
    for (const cr of later) {
      const label = criterionLabel(model, cr.checkId, cr.criterionId, w);
      const item = el("li", "later-item");
      item.dataset.conversation = c.conversationId;
      item.dataset.rule = `${cr.checkId}.${cr.criterionId}`;
      item.append(
        el("b", "", label.label),
        document.createTextNode(" · "),
        // The conversation's id is a value of the model, so it carries its source (#1610).
        el("span", "cid", modelText(w, c, "conversationId", c.conversationId)),
        document.createTextNode(" · "),
        el(
          "span",
          "readiness",
          `${w.t("lines.later.readiness")}: ${w.enumWord("verdict", cr.verdict)}`,
        ),
      );
      // Assurance stays on the claim (module spec section 2).
      if (cr.claim !== undefined) {
        const [, line, data] = assuranceRow(cr.claim, w);
        const assurance = el("small", "assurance", ` · ${line}`);
        Object.assign(assurance.dataset, data);
        item.append(assurance);
      }
      list.append(item);
    }
  }
  section.append(list);
  host.append(section);
}

function renderRules(
  host: HTMLElement,
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  result: ResultRoot,
  w: Words,
  caseSet: boolean,
): void {
  const tierOf = model.singleTier ? undefined : model.gating?.tierOf;
  const section = el("section", "sec");
  section.dataset.section = "rules";
  section.append(el("h2", "", w.t("lines.rules.h")));
  section.append(el("p", "lede", w.t("lines.rules.lede")));
  for (const key of ["lines.defs.rule", "lines.defs.met"] as const)
    section.append(el("p", "lede", w.t(key)));
  const ofNote = el(
    "p",
    "lede",
    w.p("lines.rules.of.note", model.totalCount, {
      total: modelText(
        w,
        model,
        "totalCount",
        fmtCount(model.totalCount),
        "number",
      ),
    }),
  );
  ofNote.dataset.note = "rule-counts";
  section.append(ofNote);
  // `pft`: on a phone each rule stacks, its counts under their column's name, rather than the table scrolling sideways
  // with the Met and Could not decide columns off the screen (#1457 F1).
  const table = el("table", "rules pft");
  table.dataset.rows = "rules";
  const thead = element("thead");
  const headRow = element("tr");
  // Not met leads; "did not apply" is in each row's expansion, and "could
  // not decide" stays on the row as its own count (Result v0 section 3).
  const columnWord = {
    not_met: ruleWord("not_met", "yes", w).word,
    met: ruleWord("met", "yes", w).word,
    undecided: w.t("lines.rules.col.undecided"),
    unverified: w.t("lines.rules.col.unverified"),
    out_of_scope: ruleWord("out_of_scope", "yes", w).word,
  };
  headRow.append(
    element("th", w.t("lines.col.rule")),
    el("th", "n", columnWord.not_met),
    el("th", "n", columnWord.met),
    el("th", "n", columnWord.undecided),
  );
  // A claim that failed verification or whose evidence is missing has its
  // own column, never folded into "not met"; drawn only when a bundle has
  // one.
  const anyUnverified = model.conversations.some((c) =>
    c.criteria.some((cr) => isUnverified(cr.verdict)),
  );
  if (anyUnverified) headRow.append(el("th", "n", columnWord.unverified));
  // Judged out of scope (Result v0 section 4.2) is its own column, never
  // folded into "did not apply" or "met"; drawn only when a bundle has one.
  const anyOutOfScope = model.outOfScopeCount > 0;
  if (anyOutOfScope) headRow.append(el("th", "n", columnWord.out_of_scope));
  const columns = String(4 + (anyUnverified ? 1 : 0) + (anyOutOfScope ? 1 : 0));
  thead.append(headRow);
  table.append(thead);
  const tbody = element("tbody");
  // With a contract, each rule's requirement tier (contract-report/v1
  // section 2), read by the contract_ref of the rule's claims: rules are
  // drawn in tier sections, must-have first, then informational, then
  // those whose tier is not stated. Without one, one section, as before.
  // A rule takes a tier only when every claim its row counts reads that
  // one: claims citing different contracts can read different tiers, and
  // then the rule's tier is not stated.
  const mixed = new Set<string>();
  const ruleTier = (ref: string): RowTier | undefined => {
    if (tierOf === undefined) return undefined;
    const read = new Set(
      model.conversations
        .flatMap((c) => c.criteria)
        .flatMap((c) =>
          `${c.checkId}.${c.criterionId}` === ref && c.claim
            ? [tierOf(c.claim.contractRef, ref)]
            : [],
        ),
    );
    if (read.size > 1) {
      mixed.add(ref);
      return "unstated";
    }
    const [only] = read;
    return only ?? tierOf(undefined, ref);
  };
  // A rule whose every claim is not yet in force has no in-force row: it is
  // drawn only in the not-yet-in-force section (module spec section 2).
  const inForceRefs = new Set(
    model.conversations.flatMap((c) =>
      c.criteria.map((cr) => `${cr.checkId}.${cr.criterionId}`),
    ),
  );
  const whollyLater = new Set(
    [...model.conversations, ...model.notYetInForce]
      .flatMap((c) => c.notYetInForce)
      .map((cr) => `${cr.checkId}.${cr.criterionId}`)
      .filter((ref) => !inForceRefs.has(ref)),
  );
  const tiers = new Map<string, RowTier | undefined>();
  for (const check of model.terms.checks)
    for (const criterion of check.criteria) {
      const ref = `${check.id}.${criterion.id}`;
      if (!whollyLater.has(ref)) tiers.set(ref, ruleTier(ref));
    }
  const sections: readonly (RowTier | undefined)[] =
    tierOf === undefined
      ? [undefined]
      : ROW_TIERS.filter((tier) => [...tiers.values()].includes(tier));
  for (const tier of sections) {
    if (tier !== undefined) {
      const inTier = [...tiers.values()].filter((t) => t === tier).length;
      const heading = el("tr", "tier");
      heading.dataset.requirementTier = tier;
      const cell = el("td", "");
      cell.setAttribute("colspan", columns);
      cell.append(
        el("b", "", w.t(`lines.rtier.${tier}.title`, { n: fmtCount(inTier) })),
        el(
          "small",
          "",
          // Only the unstated section can hold a rule with differing claims,
          // and the contract may state a tier for some of those.
          tier === "unstated" && mixed.size > 0
            ? w.t("lines.rtier.unstated.note.mixed")
            : w.t(`lines.rtier.${tier}.note`),
        ),
      );
      heading.append(cell);
      tbody.append(heading);
    }
    for (const check of model.terms.checks) {
      const criteria = check.criteria.filter(
        (criterion) =>
          tiers.has(`${check.id}.${criterion.id}`) &&
          tiers.get(`${check.id}.${criterion.id}`) === tier,
      );
      if (criteria.length === 0) continue;
      const group = el("tr", "grp");
      group.dataset.checkId = check.id;
      group.dataset.passCount = String(
        model.checkPassCounts.get(check.id) ?? 0,
      );
      const cell = el("td", "", groupTitle(check, w));
      cell.setAttribute("colspan", columns);
      group.append(cell);
      tbody.append(group);
      for (const criterion of criteria) {
        const ref = `${check.id}.${criterion.id}`;
        const of = (pick: (v: DrawnVerdict) => boolean) =>
          model.conversations.filter((c) =>
            c.criteria.some(
              (cr) =>
                cr.checkId === check.id &&
                cr.criterionId === criterion.id &&
                pick(cr.verdict),
            ),
          );
        // Each count column's verdicts, read once: a cell's number and the
        // claims its Show-evidence action lists come from the same pick.
        const picks: Record<
          keyof typeof columnWord,
          (v: DrawnVerdict) => boolean
        > = {
          not_met: isMiss,
          met: (v) => v === "met",
          undecided: (v) => v === "not_evaluable" || v === "no_claim",
          unverified: isUnverified,
          out_of_scope: (v) => v === "out_of_scope",
        };
        const met = of(picks.met);
        const notMet = of(picks.not_met);
        const unverifiedHere = of(picks.unverified);
        const na = of((v) => v === "not_applicable");
        const outOfScopeHere = of(picks.out_of_scope);
        const undecided = of(picks.undecided);
        // One count cell: the number, and its Show-evidence action (or the
        // label that stands in for one) over the claims behind it on this rule.
        const countCell = (
          className: string,
          column: keyof typeof columnWord,
          counted: readonly Conversation[],
        ): HTMLElement => {
          const pick = picks[column];
          const cell = el("td", className);
          cell.dataset.column = column;
          cell.dataset.head = columnWord[column];
          cell.append(
            el(
              "span",
              "nv",
              modelDerived(
                w,
                `rulecount:${column}:${ref}`,
                [[model.conversations]],
                fmtCount(counted.length),
              ),
            ),
            el(
              "span",
              "nof",
              ` ${w.t("lines.rules.of", { total: modelText(w, model, "totalCount", fmtCount(model.totalCount), "number") })}`,
            ),
          );
          const action = evidenceAction(
            `rule:${ref}:${column}`,
            `${label.label} · ${columnWord[column]}: ${fmtCount(counted.length)}`,
            counted.map(
              (c) =>
                c.criteria.find(
                  (cr) =>
                    cr.checkId === check.id &&
                    cr.criterionId === criterion.id &&
                    pick(cr.verdict),
                )?.claim,
            ),
            result,
            w,
            undefined,
            // The conversations of the cell that hold no claim have no record to cite; the count is the cell's own, less the claims.
            (n) =>
              modelDerived(
                w,
                `ruleuncited:${column}:${ref}`,
                [[model.conversations]],
                n,
              ),
            caseSet,
            columnWord[column],
          );
          // A case-set page counts in its own unit: the action opens the
          // conversations behind the number, and the records they cite are listed inside (#2416 E).
          if (caseSet) {
            if (counted.length > 0)
              cell.append(
                conversationsDrill(
                  w.p("lines.drill.show", counted.length, {
                    n: modelDerived(
                      w,
                      `rulecount:${column}:${ref}`,
                      [[model.conversations]],
                      fmtCount(counted.length),
                    ),
                  }),
                  counted,
                  model,
                  runInfo,
                  `rule:${ref}:${column}`,
                  w,
                  action,
                ),
              );
            return cell;
          }
          if (action !== undefined) cell.append(action);
          return cell;
        };
        const tr = el("tr", "rule");
        tr.dataset.rule = ref;
        if (notMet.length > 0)
          markNotMetRow(
            tr,
            // The counts' link says an informational rule is one (#1044):
            // its Not met decides nothing.
            [
              criterionLabel(model, check.id, criterion.id, w).label,
              ...(tier === "informational"
                ? [stripMarks(w.t(`requirement_tier.${tier}`))]
                : []),
            ].join(" · "),
            notMet.flatMap((c) =>
              c.criteria.flatMap((cr) =>
                cr.checkId === check.id &&
                cr.criterionId === criterion.id &&
                isMiss(cr.verdict) &&
                cr.claim !== undefined
                  ? [
                      {
                        id: cr.claim.id,
                        // The claim is in its conversation's card.
                        caseId: c.conversationId,
                      },
                    ]
                  : [],
              ),
            ),
          );
        tr.dataset.tier = model.criterionTiers.get(ref) ?? "unknown";
        const label = criterionLabel(model, check.id, criterion.id, w);
        const nameCell = el("td", "cn");
        const ruleName = el("b", "", label.label);
        nameCell.append(ruleName);
        if (tier !== undefined) {
          tr.dataset.requirementTier = tier;
          nameCell.append(tierChip(tier, w));
        }
        // The canvas's Recomputed / Judged chip: how the rule's results were
        // reached, read from its claims' tier. A rule whose claims differ, or
        // that has none, carries no chip rather than a guessed one.
        const how = model.criterionTiers.get(ref);
        if (how === "judged" || how === "recomputed") {
          const chip = el(
            "span",
            "rtier",
            w.t(
              `lines.rules.kind.${how}`,
              {},
              modelRef(model.criterionTiers, ref),
            ),
          );
          chip.dataset.kind = how;
          nameCell.append(" ", chip);
        }
        // A rule that did not apply to some conversation counts them in no
        // column; say so, so a short row is not read as a lost conversation.
        // The same count the row's expansion states, so a rule not yet in
        // force or a missing claim is never called "did not apply".
        if (na.length > 0) {
          const gap = el(
            "small",
            "rdet",
            w.t("lines.rules.not_applied", {
              k: modelDerived(
                w,
                `rulecount:na:${ref}`,
                [[model.conversations]],
                fmtCount(na.length),
              ),
            }),
          );
          gap.dataset.note = "not-applied";
          nameCell.append(gap);
        }
        // A criterion not yet in force is outside the population (never a
        // count); name those conversations too, so every one a short row
        // leaves out has a label.
        const laterHere = model.conversations.filter((c) =>
          c.notYetInForce.some(
            (cr) => cr.checkId === check.id && cr.criterionId === criterion.id,
          ),
        );
        if (laterHere.length > 0) {
          const later = el(
            "small",
            "rdet",
            w.t("lines.rules.not_in_force", { k: fmtCount(laterHere.length) }),
          );
          later.dataset.note = "not-in-force";
          nameCell.append(later);
        }
        if (label.source === "sealed")
          nameCell.append(el("small", "", label.text));
        // contract-report/v1 section 3: the pack's explanation of the rule,
        // and its note for a rule whose claims could not be decided.
        const detail = w.row(ref, "detail");
        if (detail !== undefined) {
          const line = el("small", "rdet", detail);
          line.dataset.wording = "pack";
          nameCell.append(line);
        }
        const undecidedNote = w.row(ref, "not_evaluable");
        if (undecidedNote !== undefined && undecided.length > 0) {
          const line = el("small", "rdet", undecidedNote);
          line.dataset.wording = "pack";
          line.dataset.note = "not-evaluable";
          nameCell.append(line);
        }
        const problems = [
          ...notMet,
          ...unverifiedHere.filter((c) => !notMet.includes(c)),
          ...undecided.filter(
            (c) => !notMet.includes(c) && !unverifiedHere.includes(c),
          ),
        ];
        tr.append(
          nameCell,
          countCell(`n${notMet.length > 0 ? " bad" : ""}`, "not_met", notMet),
          countCell("n ok", "met", met),
          countCell("n", "undecided", undecided),
        );
        if (anyUnverified)
          tr.append(countCell("n", "unverified", unverifiedHere));
        if (anyOutOfScope)
          tr.append(countCell("n", "out_of_scope", outOfScopeHere));
        tbody.append(tr);
        // The row opens: a full-width row below it holds how many
        // conversations the rule did not apply to and the conversations
        // behind its problems, each read at the table's width. A rule with
        // neither has nothing to open.
        if (problems.length === 0 && na.length === 0) continue;
        const drillRow = el("tr", "drill-row");
        drillRow.dataset.drillFor = ref;
        const cell = element("td");
        cell.setAttribute("colspan", columns);
        drillRow.append(cell);
        // The not-applicable count is drawn now, so a static page (which runs
        // no script to build a body) still shows it when the row opens.
        if (na.length > 0) {
          const naLine = el(
            "p",
            "rule-na",
            w.p("lines.rules.expand.na", na.length, {
              n: fmtCount(na.length),
            }),
          );
          naLine.dataset.count = String(na.length);
          cell.append(naLine);
        }
        const toggle = expandableRow(
          tr,
          ruleName,
          drillRow,
          () =>
            problems.length > 0
              ? renderConversationList(
                  problems,
                  model,
                  runInfo,
                  `rule:${ref}`,
                  w,
                )
              : document.createDocumentFragment(),
          `rule-${ref}`,
        );
        toggle.dataset.drill = `rule:${ref}`;
        listsCases(
          toggle,
          problems.map((c) => c.conversationId),
        );
        tbody.append(drillRow);
      }
    }
  }
  // Requirements of the cited contract the run did not cover (Result v0
  // section 3, `requirements_covered`): one row each, "not covered", under a group
  // of their own. They are in no conversation, count or column above: the
  // run never judged them, so no number on this page speaks for them.
  if (model.notRun.length > 0) {
    const group = el("tr", "grp");
    group.dataset.group = "not-run";
    const heading = el("td", "", w.t("lines.rules.not-run.h"));
    heading.setAttribute("colspan", columns);
    group.append(heading);
    tbody.append(group);
    for (const ref of model.notRun) {
      const [checkId = "", ...rest] = ref.split(".");
      const label = criterionLabel(model, checkId, rest.join("."), w);
      const tr = el("tr", "rule not-run");
      tr.dataset.rule = ref;
      tr.dataset.notRun = "true";
      const nameCell = el("td", "cn");
      nameCell.append(el("b", "", label.label));
      const status = el("td", "nr", w.t("lines.rules.not-run"));
      status.setAttribute("colspan", String(Number(columns) - 1));
      tr.append(nameCell, status);
      tbody.append(tr);
    }
  }
  table.append(tbody);
  const scroll = el("div", "tscroll");
  scroll.append(table);
  section.append(scroll);
  host.append(section);
}

// ---------------------------------------------------------------------------
// The terms
// ---------------------------------------------------------------------------

function renderTerms(host: HTMLElement, model: LinesModel, w: Words): void {
  const section = el("div", "rp-s");
  section.dataset.section = "terms";
  section.append(el("h3", "", w.t("lines.terms.h")));
  const lede = el(
    "p",
    "lede",
    model.terms.pack.agreement === NOT_STATED
      ? w.t("lines.terms.lede")
      : w.t("lines.terms.lede.agreed", {
          agreement: modelText(
            w,
            model.terms.pack,
            "agreement",
            model.terms.pack.agreement,
          ),
        }),
  );
  lede.dataset.termsSource = "bundle";
  section.append(lede);

  const pack = el("div", "pack");
  const packField = (label: string, value: string): void => {
    const box = el("div", "pk");
    box.append(el("div", "k", label), el("div", "v", value));
    pack.append(box);
  };
  packField(
    w.t("lines.meta.pack"),
    modelText(w, model.terms.pack, "id", model.terms.pack.id),
  );
  packField(
    w.t("lines.terms.version"),
    model.terms.pack.version === NOT_STATED
      ? w.t("card.not-stated")
      : w.t("lines.terms.version.value", {
          version: modelText(
            w,
            model.terms.pack,
            "version",
            model.terms.pack.version,
          ),
        }),
  );
  if (model.terms.pack.locked !== NOT_STATED)
    packField(
      w.t("lines.terms.locked"),
      modelText(w, model.terms.pack, "locked", model.terms.pack.locked),
    );
  section.append(pack);

  const outcome = el("div", "outcome");
  const outcomeIcon = el("div", "oic");
  const target = icon("target");
  if (target !== undefined) outcomeIcon.append(target);
  outcome.append(outcomeIcon);
  const outcomeBody = element("div");
  outcomeBody.append(el("div", "t", w.t("lines.terms.outcome")));
  outcomeBody.append(
    el(
      "div",
      "v",
      modelText(
        w,
        model.terms.pack,
        "outcomeStatement",
        model.terms.pack.outcomeStatement,
      ),
    ),
  );
  outcome.append(outcomeBody);
  section.append(outcome);

  const checks = el("div", "checks");
  checks.dataset.checks = String(model.terms.checks.length);
  // The reports that would state each rule's wording are withheld (#889).
  const withheld = allWordingWithheld(model);
  for (const check of model.terms.checks) {
    const card = el("section", "check");
    card.dataset.checkId = check.id;
    const checkIcon = el("div", "ic");
    const drawn = icon(check.icon);
    if (drawn !== undefined) checkIcon.append(drawn);
    card.append(checkIcon);
    card.append(el("div", "q", groupTitle(check, w)));
    card.append(
      el("div", "d", modelText(w, check, "description", check.description)),
    );
    const criteria = el("ul", "subs");
    for (const criterion of check.criteria) {
      const ref = `${check.id}.${criterion.id}`;
      const tier = model.criterionTiers.get(ref) ?? "unknown";
      const item = element("li");
      item.dataset.criterionId = criterion.id;
      item.dataset.tier = tier;
      const wording = model.criterionWording.get(ref) ?? {
        text: criterion.text,
        source: "unstated" as const,
      };
      item.dataset.wording = wording.source;
      const label = el(
        "b",
        "",
        w.row(ref, "label") ??
          modelText(w, criterion, "label", criterion.label),
      );
      item.append(label);
      // A wording the withheld reports would state is said once, by the
      // withheld line below: the rule keeps its tier, never "not stated"
      // before that line (#940).
      const wordingWithheld = wording.source === "unstated" && withheld;
      item.append(
        element(
          "span",
          wordingWithheld
            ? tierLabel(tier, w)
            : w.t("lines.terms.criterion", {
                text: modelText(w, wording, "text", wording.text),
                tier: tierLabel(tier, w),
              }),
        ),
      );
      if (tier === "mixed")
        item.append(el("small", "wsrc", w.t("lines.tier.mixed.note")));
      if (wording.source !== "sealed")
        item.append(
          el(
            "small",
            "wsrc",
            wordingWithheld
              ? w.t("lines.gap.wording.withheld")
              : wordingFallback(wording.source, w),
          ),
        );
      criteria.append(item);
    }
    card.append(criteria);
    checks.append(card);
  }
  section.append(checks);
  const note = el("p", "small", wordingNote(model, w));
  note.dataset.wordingNote = "true";
  section.append(note);
  section.append(
    el(
      "div",
      "rule",
      modelText(
        w,
        model.terms.pack,
        "resolutionRule",
        model.terms.pack.resolutionRule,
      ),
    ),
  );
  host.append(section);
}

// ---------------------------------------------------------------------------
// What ran
// ---------------------------------------------------------------------------

function renderWhatRan(
  host: HTMLElement,
  runInfo: OutcomeReportRunInfo,
  w: Words,
  /** The model's own run info, which `runInfo` was verified from: the values name its fields (#533). */
  src: OutcomeReportRunInfo = runInfo,
): void {
  const section = el("div", "rp-s");
  section.dataset.section = "what-ran";
  section.append(el("h3", "", w.t("lines.ran.h")));
  const ran = el("div", "ran");
  ran.dataset.pinned = String(runInfo.pinned);
  if (runInfo.judgePinRecomputes !== undefined)
    ran.dataset.pinRecomputes = String(runInfo.judgePinRecomputes);
  const box = (label: string, value: string, key: string): void => {
    const item = el("div", "it");
    item.dataset.ran = key;
    item.append(el("div", "k", label));
    item.append(el("div", "v", value));
    ran.append(item);
  };
  // The pin's components are drawn only when they recompute to the sealed
  // digest (verifyJudgePin); otherwise they are "not stated", never shown
  // beside a digest they do not produce.
  const pin =
    runInfo.judgePinRecomputes === true ? runInfo.judgePin : undefined;
  const notStated = w.t("card.not-stated");
  box(
    w.t("lines.ran.contract"),
    runInfo.contract === undefined
      ? notStated
      : modelText(w, src, "contract", runInfo.contract),
    "contract",
  );
  box(
    w.t("lines.ran.judge-model"),
    pin === undefined
      ? notStated
      : pin.modelVersion === undefined
        ? modelText(w, pin, "modelId", pin.modelId)
        : `${modelText(w, pin, "modelId", pin.modelId)} ${modelText(w, pin, "modelVersion", pin.modelVersion)}`,
    "judge-model",
  );
  box(
    w.t("lines.ran.judge-pin"),
    runInfo.judgePinDigest === undefined
      ? pinNotShown(runInfo, w)
      : pin === undefined
        ? modelText(w, src, "judgePinDigest", runInfo.judgePinDigest)
        : w.t("lines.ran.judge-pin.recomputed", {
            digest: modelText(w, src, "judgePinDigest", runInfo.judgePinDigest),
          }),
    "judge-pin-digest",
  );
  box(
    w.t("lines.ran.judge-prompt"),
    pin === undefined
      ? notStated
      : modelText(w, pin, "promptDigest", pin.promptDigest),
    "judge-prompt-digest",
  );
  box(
    w.t("lines.ran.judge-axes"),
    pin === undefined
      ? notStated
      : modelText(w, pin, "axesDigest", pin.axesDigest),
    "judge-axes-digest",
  );
  box(w.t("lines.ran.agent"), w.t("lines.ran.agent.value"), "agent");
  section.append(ran);
  if (runInfo.judgePinRecomputes === false) {
    const warning = el("p", "", w.t("lines.ran.components-mismatch"));
    warning.dataset.pinComponentsMismatch = "true";
    section.append(warning);
  }
  const lock = el("div", "lock", w.t("lines.ran.lock"));
  section.append(lock);
  if (!runInfo.pinned) {
    const warning = el("p", "", w.t("lines.ran.pin-mismatch"));
    warning.dataset.pinMismatch = "true";
    section.append(warning);
  }
  host.append(section);
}

// ---------------------------------------------------------------------------
// Proofs for the whole report: one toggle at the foot of the page
// ---------------------------------------------------------------------------

/**
 * Which wording pack drew this card, in its report proofs: every layer
 * applied, by digest, not only the final one -- the base layer's digest is
 * named even on a default-only page (contract-report/v1 §3 records every
 * layer applied).
 */
export function wordingRow(w: Words): [string, string] {
  const refused = w.source.refused;
  // The wording layers the page was given (#533): the check reads them from the same input.
  const s = (field: string, text: string): string =>
    sourced(w, `words:${field}`, text);
  return [
    w.t("card.pf.wording"),
    refused !== undefined
      ? w.t("card.pf.wording.refused", {
          sha256: s("refused.sha256", refused.sha256),
          reason: w.t(`card.wording.refused.${refused.reason}`),
          baseId:
            w.source.base === undefined
              ? s("id", w.source.id)
              : s("base.id", w.source.base.id),
          baseSha256:
            w.source.base === undefined
              ? s("sha256", w.source.sha256 ?? "")
              : s("base.sha256", w.source.base.sha256),
        })
      : w.source.base === undefined
        ? w.t("card.pf.wording.default", {
            id: s("id", w.source.id),
            sha256: s("sha256", w.source.sha256 ?? ""),
          })
        : w.t("card.pf.wording.supplied.layered", {
            id: s("id", w.source.id),
            sha256: s("sha256", w.source.sha256 ?? ""),
            baseId: s("base.id", w.source.base.id),
            baseSha256: s("base.sha256", w.source.base.sha256),
          }),
  ];
}

/**
 * The proofs drawer's toggle: one `details` that the `proofs.*` blocks fill,
 * each adding its section to the body, built on first open like every other
 * toggle. The tamper note closes it, whichever sections the layout places.
 */
interface ProofsDrawer {
  readonly parts: ((box: HTMLElement) => void)[];
}

function proofsDrawer(host: HTMLElement, w: Words): ProofsDrawer {
  const section = el("section", "sec rp");
  section.dataset.section = "report-proofs";
  const parts: ((box: HTMLElement) => void)[] = [];
  section.append(
    levelToggle(
      2,
      w.t("lines.rp.toggle"),
      () => {
        const box = el("div", "pf-b");
        for (const part of parts) part(box);
        const tamper = el("p", "tamper-note", w.t("lines.rp.tamper"));
        tamper.dataset.tamperNote = "verify-first";
        box.append(tamper);
        return box;
      },
      { className: "proofs" },
    ),
  );
  host.append(section);
  return { parts };
}

/**
 * The Result document the root carries, from the verified disclosures: the
 * member itself, or a book header's statement. Undefined when it is withheld
 * or is not an object.
 */
async function resultDocument(
  result: ResultRoot,
  bundle: unknown,
): Promise<unknown> {
  try {
    const context = await verifiedBundleContext(bundle);
    const member = disclosureOf(context, result.capsuleId, result.member);
    if (member.state !== "disclosed") return undefined;
    const payload: unknown = member.payload;
    return result.form === "book" &&
      payload !== null &&
      typeof payload === "object"
      ? (payload as Record<string, unknown>).statement
      : payload;
  } catch {
    return undefined;
  }
}

/** Each conversation as Same customer in this report draws it (subject-history.ts). */
function subjectConversations(
  model: LinesModel,
  w: Words,
): SubjectConversation[] {
  return model.conversations.map((c) => {
    const status = conversationStatus(c, model.gating);
    const outcome = statusWord(status, c, w, model.gating);
    const time = /T(\d{2}:\d{2})/u.exec(c.dated.stated ?? "")?.[1];
    const turns =
      c.transcript.state === "verified" || c.transcript.state === "cited"
        ? c.transcript.turns
        : undefined;
    return {
      id: c.conversationId,
      date: c.day,
      ...(time === undefined ? {} : { time }),
      status,
      outcome,
      terms: c.criteria.map((cr) => ({
        ref: `${cr.checkId}.${cr.criterionId}`,
        label: criterionLabel(model, cr.checkId, cr.criterionId, w).label,
        tone: criterionWord(cr, w).tone,
      })),
      open: c.criteria
        .filter((cr) => cr.verdict !== "met" && cr.verdict !== "not_applicable")
        .map((cr) => {
          const label = criterionLabel(model, cr.checkId, cr.criterionId, w);
          const worded = criterionWord(cr, w);
          return {
            label: label.label,
            wording: label.source === "sealed" ? label.text : "",
            verdict: worded.word,
            tone: worded.tone,
            note:
              cr.rationale === undefined
                ? noNoteText(cr, w)
                : judgeNote(
                    cr.rationale,
                    cr.claim?.verdict ?? cr.verdict,
                    w,
                    cr,
                  ),
          };
        }),
      ...(turns === undefined
        ? {}
        : {
            turns: turns.length,
            calls: turns.reduce((n, t) => n + t.toolCalls.length, 0),
          }),
    };
  });
}

/** The `lines` grouping's page wrapper: its element, class, page name and stylesheet. */
export const LINES_FRAME = {
  tag: "section",
  className: "oi",
  page: "outcome-report",
  css: OUTCOME_REPORT_CSS,
} as const;

/**
 * The canvas's footnotes 1-3 (Terms Pack Outcomes frame 1): what a record
 * and a conversation are, what resolved means, and that the page is
 * read-only. The canvas's fourth, "the only percentage is concurrence", is
 * not said: this page also prints the judge's probability as a percentage.
 * A bundle that carries no records list leaves the first without a record
 * count rather than guessing.
 */
function renderCanvasNotes(
  notes: HTMLElement,
  model: LinesModel,
  bundle: unknown,
  w: Words,
): void {
  const records = (bundle as { records?: unknown } | null)?.records;
  const note = (key: string, text: string): void => {
    const p = el("p", "", text);
    p.dataset.footnote = key;
    notes.append(p);
  };
  if (Array.isArray(records))
    note(
      "records",
      w.t("lines.fn.records", {
        records: sourcedDerived(
          w,
          "len",
          ["bundle:/records"],
          fmtCount(records.length),
        ),
        n: modelText(
          w,
          model,
          "totalCount",
          fmtCount(model.totalCount),
          "number",
        ),
      }) + recordSplitText(w, "lines.fn.records.split", bundle),
    );
  note(
    "resolved",
    w.t(
      model.gating === undefined || model.singleTier
        ? "lines.fn.resolved"
        : "lines.fn.resolved.tiered",
    ),
  );
  note("readonly", w.t("lines.fn.readonly"));
}

/**
 * Whether the contract given states any tier for the rules drawn: a contract
 * that states none reads every rule as not stated, and nothing is counted
 * as a must-have.
 */
function statesTiers(model: LinesModel): boolean {
  return model.conversations.some((c) =>
    c.criteria.some((cr) => {
      const tier = criterionTier(cr, model.gating);
      return tier === "must_have" || tier === "informational";
    }),
  );
}

/** The conversations whose sealed day is their case record's, since their reports are withheld. */
const sealedByCase = new WeakSet<Conversation>();

/**
 * The case record of a conversation whose reports are withheld (#889), when
 * what travels names it: `outcomeModelOf` sets it on the model's own
 * conversation, so the page marks it as the model's field.
 */
export const withheldCaseRecord = (c: Conversation): string | undefined =>
  (c as { withheldCaseId?: string }).withheldCaseId;

/**
 * The page's Outcomes model: agent-action-capsule's, with what a
 * `--payloads none` case-set page reads from the case records that travel
 * (capsule-viewer#889). A conversation no report names a case record for
 * names its one cited none case_bundle record; one dated by its case
 * (caseDays) whose reports date no judging takes that record's sealed day as
 * the day sealed. Nothing else changes, and a report always wins.
 */
export function outcomeModelOf(
  result: ResultRoot,
  options: OutcomeReportOptions,
): OutcomeReportModel {
  // A case-set Result: each conversation is dated by its case's first source
  // day, which the page was given (case-day.ts); the grouping into days is
  // agent-action-capsule's, so the day is handed to it, never re-dated here.
  const caseDays = caseDaysOf(result);
  const built = buildOutcomeReportModel(
    result,
    caseDays === undefined
      ? options
      : // `caseDays` is agent-action-capsule's option for this (the pinned
        // release that has it is the one this page needs).
        ({
          ...options,
          caseDays: Object.fromEntries(caseDays),
        } as OutcomeReportOptions),
  );
  let changed = false;
  for (const c of [...built.conversations, ...built.notYetInForce]) {
    const claims = [...c.criteria, ...c.notYetInForce].flatMap((cr) =>
      cr.claim === undefined ? [] : [cr.claim],
    );
    const found = withheldCaseOf(result, claims, c.conversationId);
    if (found === undefined) continue;
    if (c.sourceCapsuleId === undefined)
      (c as { withheldCaseId?: string }).withheldCaseId = found.recordId;
    const sealed = withheldSealedDay(result, claims, found);
    if (
      sealed !== undefined &&
      // Dated by this case record's caseDays entry, so the day the case was
      // sealed belongs to the same case the conversation is grouped under.
      c.dated.basis === "source" &&
      c.dated.date === caseDaysOf(result)?.get(found.recordId) &&
      !isDay(c.judgedDay)
    ) {
      (c as { judgedDay: string }).judgedDay = sealed;
      sealedByCase.add(c);
      changed = true;
    }
  }
  if (!changed) return withSeal(built, result);
  const daysOf = (list: readonly Conversation[]): string[] =>
    [...new Set(list.map((c) => c.judgedDay))].sort();
  return withSeal(
    {
      ...built,
      dating: { ...built.dating, judgedDays: daysOf(built.conversations) },
      days: built.days.map((d) => ({
        ...d,
        judgedDays: daysOf(d.conversations),
      })),
    },
    result,
  );
}

/** A dating with the Result's own seal time (`RecordTimes.sealTime`, the capsule's `timestamp`), as written. */
export type SealedDating = OutcomeReportModel["dating"] & {
  readonly sealTime?: string;
};

/** `built` with the Result's seal time on its dating (#834): when the report was sealed, apart from the days it judged. */
function withSeal(
  built: OutcomeReportModel,
  result: ResultRoot,
): OutcomeReportModel {
  if (result.sealTime === undefined) return built;
  const dating: SealedDating = { ...built.dating, sealTime: result.sealTime };
  return { ...built, dating };
}

/**
 * When the Result was sealed, as the UTC date of its own seal time and
 * marked "(UTC)" (Sherlock2, #993 ruling item 9 and ops u337), or undefined
 * when the bundle states none this page can read. Never the judged days: a
 * case set can be judged and sealed long after its conversations, and its
 * reports are dated by the day they judged (#834).
 */
export function sealedDateOf(
  dating: SealedDating,
  w: Words,
): string | undefined {
  const date =
    dating.sealTime === undefined ? undefined : utcDateOf(dating.sealTime);
  return date === undefined
    ? undefined
    : w.t("card.sealed.date", {
        date: modelText(w, dating, "sealTime", date, "sealedday"),
      });
}

/** The region wrappers contract-report.ts made and put the stylesheet in. */
type LinesLevels = {
  readonly L0: HTMLElement;
  /** Before the banner: the one line stating the Result (#769). */
  readonly L0open: HTMLElement;
  readonly L1: HTMLElement;
  readonly L2: HTMLElement;
};

/**
 * What one Outcomes block reads and shares: the page's inputs, the model, and
 * the sheet the L0 blocks draw into. `pad` and `notes` are the sheet's: the
 * footnotes always close it, whichever blocks drew into them.
 */
interface LinesDraw {
  readonly levels: LinesLevels;
  readonly result: ResultRoot;
  readonly bundle: unknown;
  readonly verified: BundleVerificationResult;
  readonly w: Words;
  readonly trust: TrustOptions | undefined;
  readonly model: LinesModel;
  readonly runInfo: OutcomeReportRunInfo;
  /** The claims of the model's conversations, as the trust section reads them. */
  readonly claims: readonly ResultClaim[];
  readonly caseSet: boolean;
  readonly placeholder: Awaited<ReturnType<typeof headlinePlaceholder>>;
  readonly coreWeek: boolean;
  readonly coreTitle: boolean;
  /** The dating note the core drew under its calendar, when it said the one this page would (#942). */
  readonly datedElsewhere: boolean;
  /** The views' region (All obligations' L1 and the calendar slot). */
  readonly views: ViewRegions;
  readonly pad: HTMLElement;
  readonly notes: HTMLElement;
  /** The names the layout places for this Result: a block reads whether a neighbour it leans on is there. */
  readonly names: ReadonlySet<string>;
  /** The proofs drawer, made by the first `proofs.*` block placed. */
  proofs: ProofsDrawer | undefined;
}

/** The proofs drawer, made where the first `proofs.*` block draws. */
function proofsOf(d: LinesDraw): ProofsDrawer {
  d.proofs ??= proofsDrawer(d.levels.L2, d.w);
  return d.proofs;
}

/**
 * The Outcomes body's parts (catalog v1, capsule-viewer#1232), each keyed by
 * its block name. The module places them in the layout's order, level by
 * level; nothing here reads which layout placed them. A case-set page follows
 * the site sample's order for what the viewer draws: the conversation tiles,
 * the title, the pack card, what happened (capsule-viewer#862, #887).
 */
const LINES_DRAW: Readonly<Record<string, (d: LinesDraw) => void>> = {
  "tiles.cases": (d) => {
    renderLinesTiles(d.pad, d.model, d.w, d.placeholder);
  },
  "outcomes.title": (d) => {
    renderTitle(d.pad, d.model, d.w, casePeriodOf(d.result), d.coreTitle);
  },
  "meta.pack": (d) => {
    renderMeta(
      d.pad,
      d.model,
      d.w,
      d.notes,
      casePeriodOf(d.result),
      // A page that draws its title as a block of its own leaves it out of the pack card.
      d.names.has("outcomes.title"),
      d.datedElsewhere,
    );
  },
  "outcomes.headline.counts": (d) => {
    renderHeadline(d.levels.L0open, d.model, d.w, d.placeholder);
  },
  "lines.report": (d) => {
    renderLines(
      d.pad,
      d.model,
      d.runInfo,
      d.w,
      d.notes,
      // The tiles state each status's count: the table says it no second time.
      d.names.has("tiles.cases"),
    );
  },
  "canvas-notes": (d) => {
    renderCanvasNotes(d.notes, d.model, d.bundle, d.w);
  },
  rules: (d) => {
    renderRules(d.views.L1, d.model, d.runInfo, d.result, d.w, d.caseSet);
  },
  "outcomes.not-yet-in-force": (d) => {
    renderNotYetInForce(d.views.L1, d.model, d.w);
  },
  "outcomes.human-checks": (d) => {
    const { model, w } = d;
    renderHumanChecks(
      d.views.L1,
      readable(model.calibration),
      w,
      calibrationClaimsOf(d.result),
      d.coreWeek,
      (clauseRef) => {
        const dot = clauseRef.indexOf(".");
        return dot < 0
          ? undefined
          : criterionLabel(
              model,
              clauseRef.slice(0, dot),
              clauseRef.slice(dot + 1),
              w,
            ).label;
      },
      d.result.records,
    );
  },
  "outcomes.trust": async (d) => {
    const checks = trustChecks(
      await provenanceLines(
        d.result.records,
        everyClaim(d.model),
        d.bundle,
        d.verified,
        d.w,
        "lines",
      ),
      d.verified,
      d.w,
    );
    d.levels.L1.append(
      renderTrustSection(checks, d.bundle, d.w, d.trust, d.claims),
    );
  },
  // The card home of the All view, and the views' sources, are the module's
  // (contract-report.ts and linesViewSource), which read these blocks' places.
  "outcomes.conversation-list": () => undefined,
  "outcomes.obligation.rows": () => undefined,
  "contact.history": () => undefined,
  // The proofs drawer's sections, in the drawer's order.
  "proofs.cases": (d) => {
    const { model, runInfo, w } = d;
    proofsOf(d).parts.push((box) => {
      // The legends are machinery: they wait in the drawer (#1282).
      box.append(renderLegend(w));
      box.append(
        el("p", "na", w.t("proofs.terms.case_book")),
        el("p", "na", w.t("proofs.terms.not_applicable")),
      );
      renderConversationProofs(box, model, runInfo, w);
    });
  },
  "proofs.terms": (d) => {
    const { model, w } = d;
    proofsOf(d).parts.push((box) => {
      const ids = proofList([
        [
          w.t("card.pf.result-capsule"),
          modelText(w, model, "capsuleId", model.capsuleId),
        ],
        [w.t("lines.meta.pack"), packLine(model, w)],
        wordingRow(w),
      ]);
      ids.dataset.reportIds = "true";
      box.append(ids);
      renderTerms(box, model, w);
    });
  },
  "outcomes.proofs.what-ran": (d) => {
    const { model, runInfo, w } = d;
    proofsOf(d).parts.push((box) => {
      renderWhatRan(box, runInfo, w, model.runInfo);
    });
  },
};

/** The names this body draws a step for: the catalog's Outcomes blocks, no more and no fewer (contract-report-layout-blocks.test.ts). */
export const LINES_DRAWN: readonly string[] = Object.keys(LINES_DRAW);

const LINES_LEVEL_ORDER = ["L0open", "L0", "L1", "L2"] as const;

/**
 * Draw the `lines` grouping into the region wrappers (contract-report.ts
 * made them and put its stylesheet in them): each placed block of the
 * layout, level by level and in the layout's order within a level. A view
 * block supplies that view's part of the source; a view with no block placed
 * supplies none and draws its empty-state words. Every word is `w`'s.
 */
export async function drawLines(
  levels: LinesLevels,
  result: ResultRoot,
  options: OutcomeReportOptions,
  bundle: unknown,
  verified: BundleVerificationResult,
  w: Words,
  tierOf: TierOf | undefined,
  trust: TrustOptions | undefined,
  /**
   * The core drew the producer's checked calendar on this page (#942): the
   * page's one calendar is that one, so Day by day is not drawn beside it.
   */
  coreCalendar = false,
  /** The dating note the core drew under its calendar: the footnote drops the same statement (#942). */
  coreDating: string | undefined,
  /**
   * That calendar drew its Week column, which says each week's sealed blind
   * checks (#963): an empty calibration section is then not drawn (#987).
   */
  coreWeek = false,
  /** All obligations' own regions (capsule-viewer#801): what the view holds goes there. */
  views: ViewRegions,
  /** The core's header already holds the page's title (#868). */
  coreTitle = false,
  /** The layout's active blocks of this body, in its order, each with the level it is placed at ("" for a view). */
  placed: readonly { readonly name: string; readonly level: string }[] = [],
): Promise<ViewSource> {
  installScrollCues(levels.L0.ownerDocument);
  const built = outcomeModelOf(result, options);
  const model: LinesModel =
    tierOf === undefined
      ? built
      : {
          ...built,
          gating: gating(built.conversations, tierOf),
          ...(everyRuleMustHave(built, tierOf)
            ? { singleTier: true as const }
            : {}),
        };
  PLACEHOLDER_CLAIMS.set(model, await placeholderClaims(result));
  // Each model object's place, so a value the card reads from one names its source (#533).
  registerModel(model);
  const runInfo = await verifyJudgePin(model.runInfo);
  const claims = model.conversations.flatMap((c) =>
    c.criteria.flatMap((cr) => (cr.claim === undefined ? [] : [cr.claim])),
  );
  const caseSet = isCaseSet(result);
  const notes = el("aside", "footnotes");
  // Notes that explain a figure sit under the sheet, in small type, never
  // between the reader and the figures.
  notes.dataset.section = "footnotes";
  const draw: LinesDraw = {
    levels,
    result,
    bundle,
    verified,
    w,
    trust,
    model,
    runInfo,
    claims,
    caseSet,
    placeholder: await headlinePlaceholder(result),
    coreWeek,
    coreTitle,
    // Dropped only when the core said this same statement under its
    // calendar (evidence-graph-view.ts caseDatingNote): said once, never lost.
    datedElsewhere:
      coreDating !== undefined &&
      coreDating === stripMarks(datingNote(model, w) ?? ""),
    views,
    pad: el("div", "pad"),
    notes,
    names: new Set(placed.map((b) => b.name)),
    proofs: undefined,
  };
  for (const level of LINES_LEVEL_ORDER) {
    for (const block of placed)
      if (block.level === level) await LINES_DRAW[block.name]!(draw);
    // L0, what matters, after the core's strip: the blocks drew into the
    // sheet's pad (the toggle legend and the source strip are in the proofs
    // drawer, #1282); the footnotes close it. Days are the By day / week
    // view's, from the producer's checked calendar only: the page dates no
    // conversation by its records' times (capsule-viewer#801).
    if (level === "L0") {
      if (notes.childElementCount > 0) draw.pad.append(notes);
      if (draw.pad.childElementCount > 0) {
        const sheet = el("div", "sheet");
        sheet.append(draw.pad);
        levels.L0.append(sheet);
      }
    }
  }
  // The Status filter hides every conversation of another status: a status
  // none has would leave the list blank (actionstate#4141). Its line follows
  // the views' L1, and the stylesheet shows it, after the list, while that
  // filter is chosen.
  if (model.conversations.length > 0)
    for (const filter of STATUS_FILTERS) {
      const has = model.conversations.some(
        (c) => caseFilter(conversationStatus(c, model.gating)) === filter,
      );
      if (has) continue;
      const none = el("p", "vs-none", w.t("lines.list.empty"));
      none.dataset.filterNone = filter;
      none.setAttribute("role", "status");
      views.L1.after(none);
    }
  // Same customer in this report (Outcomes frame 5), when the Result carries
  // the producer's slice; every count in it is of this report's
  // conversations. It is the By contact view's (capsule-viewer#801).
  const recorded = readSubjectHistory(await resultDocument(result, bundle));
  const slice = gateSubjectHistory(recorded, views.statedCopy);
  const subject = (): HTMLElement | undefined =>
    slice === undefined
      ? undefined
      : renderSubjectHistory(
          subjectConversations(model, w),
          slice,
          model.totalCount,
          w,
          statesTiers(model),
        );
  // The page's last text (#593): after the core's section and the detail.
  return linesViewSource(model, runInfo, w, slice, recorded, subject, caseSet, {
    obligation: draw.names.has("outcomes.obligation.rows"),
    contact: draw.names.has("contact.history"),
  });
}

/**
 * What the Outcomes page hands its views (capsule-viewer#801): each judged
 * rule's claims, the rules in the order they are first judged, each
 * conversation with its card, and its contact from the producer's
 * subject history where the slice groups it (else whether one is recorded
 * but not grouped on this copy).
 */
function linesViewSource(
  model: LinesModel,
  runInfo: OutcomeReportRunInfo,
  w: Words,
  slice: SubjectHistory | undefined,
  /** The Result's subject history as recorded, before this copy's gate. */
  recorded: SubjectHistory | undefined,
  subject: () => HTMLElement | undefined,
  caseSet: boolean,
  /** The view blocks the layout places: a view with none is supplied nothing. */
  supplies: { readonly obligation: boolean; readonly contact: boolean },
): ViewSource {
  const requirements = new Map<string, ViewRequirement>();
  const claims: ViewClaim[] = [];
  // The claims and requirements are the By obligation view's source
  // (`outcomes.obligation.rows`).
  if (supplies.obligation)
    for (const c of model.conversations)
      for (const cr of c.criteria) {
        if (cr.claim === undefined) continue;
        const key = `${cr.checkId}.${cr.criterionId}`;
        if (!requirements.has(key))
          requirements.set(key, {
            key,
            label: stripMarks(
              criterionLabel(model, cr.checkId, cr.criterionId, w).label,
            ),
          });
        claims.push({
          id: cr.claim.id,
          caseId: c.conversationId,
          requirement: key,
          // The verdict the lines table draws (failed verification and
          // missing evidence are not the stated verdict).
          verdict: cr.verdict,
        });
      }
  const byId = new Map(everyClaim(model).map((c) => [c.id, c] as const));
  return {
    requirements: [...requirements.values()],
    claims,
    caseNotes: (id) => {
      const claim = byId.get(id);
      return claim === undefined ? [] : differingJudgmentLines(claim);
    },
    ruleRows: true,
    // In number order, so the By day and By contact groups list them so too
    // (actionstate#4141).
    cases: [...model.conversations]
      .sort((a, b) => byCaseNumber(a.conversationId, b.conversationId))
      .map((c) => ({
        id: c.conversationId,
        name: stripMarks(caseParts(c.conversationId, w).label),
        status: conversationStatus(c, model.gating),
        card: () => renderConversation(c, model, runInfo, w, caseSet),
      })),
    // The By contact view's source (`contact.history`): the producer's
    // subject history where the slice groups it.
    ...(supplies.contact
      ? {
          contactOf: (caseId: string) =>
            slice?.grouped === true
              ? slice.entries.get(caseId)?.handle
              : undefined,
          contactLabel: shortHandle,
          // Recorded in the Result's subject history, but not grouped on this
          // copy (a tier it may not group, or one the copy's scope holds back).
          contactWithheld: (caseId: string) =>
            recorded?.entries.get(caseId)?.recordsHandle === true &&
            slice?.grouped !== true,
          contactExtra: subject,
        }
      : {}),
    verdictWord: (verdict) => w.t(`lines.verdict.${verdict}`),
  };
}

export type {
  CalibrationReading,
  Conversation,
  ConversationVerdict,
  CriterionTierReading,
  MissedReasonGroup,
  OutcomeReportModel,
  OutcomeReportOptions,
};
