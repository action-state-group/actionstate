// SPDX-License-Identifier: BSD-3-Clause
import { monthLayoutOf, renderMonthPage } from "./month-report-page.js";
import { monthWitness, monthWitnessFacts } from "./month-report-rows.js";
import { paintCaseGlyphs } from "./report-levels.js";
import { derivedText, expandMarksIn } from "./report-marks.js";
import {
  TRUST_GLYPH_WORDS,
  trustBall,
  trustGlyphState,
  CHECKS_PASSED_LIMIT,
  DEAL_PARTIAL_COMMAND,
  DEAL_PARTIAL_LINE,
  DEAL_PARTIAL_LINE_RUN,
  trustSeal,
  type TrustGlyphState,
} from "./trust-glyph.js";
import { dealBookFailure } from "./deal-book-check.js";
import {
  dealSaleClaimUnmet,
  dealStandaloneReportFailures,
  type StandaloneReportFailure,
} from "./deal-standalone-report.js";
import {
  memberOptions,
  rememberCandidateKeys,
  snapshotCandidateKeys,
} from "./candidate-keys.js";
import {
  addReaderKeyControl,
  otherSideSignatures,
  withOtherSide,
  signedWith,
} from "./reader-keys.js";
import {
  checkCounterpartyHalfLines,
  payloadsMismatched,
} from "./counterparty-half.js";
import {
  checkCountersignedCopy,
  type CountersignedCopyInput,
  type CountersignedCopyStamp,
} from "./countersigned-copy.js";
import {
  copyStampTime,
  countersignedStamps,
  pageCountersignatureStamps,
  PROVIDER_RECEIPT,
  providerReceiptContext,
  verifierReportReading,
  reportNamesAnotherBundle,
  withVerifierReport,
  bookWitnessOf,
  REPORTED_CHECKS,
  sealedAudience,
  type BookWitness,
  type VerifierReading,
} from "./verifier-report.js";
import { RECEIPT_CORE } from "./receipt-core.generated.js";
import {
  RECEIPT_PAGE_WORDS,
  RECEIPT_RECORD_PACK,
} from "./receipt-core-words.generated.js";
import {
  utcDateOf,
  AGENT_INPUT_ORIGINALS_EXTENSION,
  BOOK_PAYLOADS_EXTENSION,
  buildVerifiedBundleContext,
  carriedCapsuleCommitment,
  committedDigest,
  disclosureOf,
  logCoordinates,
  PUBLISHED_CAPSULE_RECORD_TYPE,
  recordTimes,
  resolveCarriedInput,
  isVerifiedBundleContext,
  REQUIREMENT_CLAIM,
  readOutcomeReportTerms,
  withCountersigners,
  type BundleVerificationResult,
  type VerifiedBundleContext,
  type VerifiedBundleContextOptions,
} from "@action-state-group/agent-action-capsule";
import type { PresentationManifest } from "./presentation-registry.js";
import type {
  DealReceiptEntry,
  ReceiptOpen,
  ReceiptsInput,
} from "./generic-report-view.js";
import {
  BUILTIN_MANIFEST_COMPOSED,
  BUILTIN_MANIFEST_EVALUATION_SUMMARY_GRAPH,
  BUILTIN_MANIFEST_NO_AGGREGATE,
  BUILTIN_MANIFEST_REPORT_ROWS,
  BUILTIN_MANIFEST_RESULT,
  BUILTIN_MANIFEST_RESULT_CONTRACT_REPORT,
} from "./builtin-manifests.js";
import {
  type CountersignatureStamp,
  type CountersignerSource,
  type CountersignStatementView,
} from "@action-state-group/agent-action-capsule";
import {
  buildEvidenceGraph,
  EvidenceGraphError,
  type ActNode,
  type AxisJudgment,
  type CalibrationNode,
  type CaseNode,
  type DisclosureState,
  type EvidenceGraph,
  type ExtensionInterpreterId,
  type RecordTimes,
  type ReportNode,
  zoneStatement,
} from "@action-state-group/agent-action-capsule";
import {
  digestCapability,
  JcsFloatError,
  JcsUnsafeIntegerError,
  jsonDigest,
} from "@action-state-group/agent-action-capsule";
import {
  chartDatasetOf,
  readResultRoot,
  resultDocument,
  wordTier,
  isUnreadable,
  UNREADABLE_LINE,
  unreadableCountedLine,
} from "./chart-dataset.js";
import { markUnusableValues, unusableLine } from "./not-evaluable.js";
import { claimReasons } from "./claim-reasons.js";
import { ChartRefusal, checkChart, type ChartDataset } from "./chart-spec.js";
import {
  CHART_ATTRIBUTE,
  CHART_CSS,
  renderChart,
  renderChartRefused,
  renderCharts,
} from "./chart-view.js";
import { checkView, isView } from "./report-view.js";
import {
  blindChecksOf,
  CHARTS_PLACED_EVENT,
  type ChartsPlaced,
  renderView,
  settleCaseLinks,
} from "./report-view-render.js";
import { otherContract } from "./contract-pack-text.js";
import {
  citesOneContract,
  layoutOfInput,
  renderContractReport,
  tierReader,
  type ContractReportInput,
  type PageViews,
} from "./contract-report.js";
import {
  bodyTraitsOf,
  defaultLayout,
  layoutNotesOf,
  pairsCalibration,
  planPage,
  statementOf,
  type FrameTraits,
  type PagePlan,
} from "./contract-report-layouts.js";
import { copyTime, type TrustOptions } from "./report-trust.js";
import {
  FOR_CHECKERS_HEADING,
  forCheckersToolLine,
  toolOfHint,
  commandForOpenedFile,
} from "./for-checkers.js";
import type {
  PresentationDepth,
  WordingPackInput,
} from "./presentation-fragment.js";
import {
  bodyInput,
  packChoice,
  type PackChoice,
} from "./contract-pack-text.js";
import { composedSectionModule } from "./composed-view.js";
import {
  DEFAULT_PACKS,
  DEFAULT_WORDS,
  contractReportWords,
  markWords,
  readWordingPack,
  wordsOf,
  type ContractReportGrouping,
  type Words,
} from "./contract-report-wording.js";
import {
  checkContractInput,
  ContractError,
  type CheckedContract,
  type ContractInput,
} from "./evidence-contract.js";
import {
  RECORD_PAGE_CSS,
  anatomyNote,
  countersignRungStatus,
  renderRecordPage,
  shortHex,
  withoutRecordTimes,
  type RecordVoice,
  type RungStatus,
  type PageLadderInput,
  type PageLadderWords,
} from "./record-page.js";
import {
  CORE_COUNTS_ATTRIBUTE,
  CORE_STRIP_ATTRIBUTE,
  coreStripModel,
  drawStatusLine,
  fillCoreCounts,
  eachUnitIsACase,
  fillStatusLine,
  type NotMetClaimMark,
  NOT_MET_ROW_ATTRIBUTE,
  renderCoreCounts,
  renderCoreIdentity,
  renderCoreResultIds,
  renderCoreStrip,
  packRefs,
  notMetClaimIds,
  type CoreStripModel,
  type FailedRowLink,
} from "./core-strip.js";
import { RECORD_CONTENT_CSS, renderContent } from "./record-content.js";
import { addRecordScope, addressOf } from "./record-scope.js";
import {
  renderLadderRows,
  renderTechnicalDetails,
  TECHNICAL_DETAILS_REPORT_CSS,
  layoutCheckedOverview,
  layoutLadderOverview,
  type TechnicalDetailsSections,
} from "./technical-details.js";
import {
  allowBreaks,
  countLines,
  countLineTexts,
  OWN_ROW_RUNGS,
  rungOutcome,
  type CountLines,
} from "./technical-details-tree.js";
import {
  checkAnchorRows,
  claimDepthAddress,
  installDepthControl,
  readDepthView,
  type DepthView,
} from "./report-front.js";
import {
  parentWitnessLine,
  registerStatedJudgePins,
  verifierLine,
  WITNESS_NOTICE_LINES,
  witnessNotice,
  type WitnessNotice,
  witnessStatus,
  judgedCounted,
  tallyJudges,
  splitJudgePins,
  WITNESS_CHAIN_EXTENSIONS,
  type WitnessStatus,
} from "./report-provenance.js";
import { besideEarlierForm, selectionOnly } from "./receipt-selection.js";
import REPORT_PAGE_PACK from "./wording/report-page.en.json" with { type: "json" };
import { REPORT_PAGE_CSS } from "./report-page-styles.js";
import {
  caseAddress,
  deferBody,
  fillPendingBodies,
  openCasesIn,
  revealCase,
  recordAddress,
  revealDepth,
  revealRecord,
  revealRecordsByHash,
  citedCase,
} from "./report-levels.js";
import { readPresentationBlock } from "@action-state-group/agent-action-capsule";
import {
  bundleDrawable,
  bundleVerified,
  PresentationAmbiguityError,
  PresentationRegistry,
  type PresentationBadgeState,
  type PresentationFormat,
  type PresentationHost,
  type PresentationModule,
  type PresentationRefusal,
  type PresentationRegistration,
  type PresentationResolution,
  type PresentationResolver,
  type PresentationRuntime,
  type PresentationServices,
  presentationExtensionRows,
  presentationRefusalNotices,
  type PresentationExtensionRow,
  type PresentationRefusalNotice,
} from "./presentation-registry.js";
import {
  buildReportRows,
  type ReportRow,
  type ReportRowCitation,
  type ReportRows,
} from "@action-state-group/agent-action-capsule";
import {
  isResultRoot,
  UNVERIFIED_KEY_LABEL,
  type CountField,
  type CountMismatch,
  type ResultClose,
  type CitedRecord,
  type ResultClaim,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import {
  caseCount,
  caseSetDaysOf,
  isCaseSet,
  readCaseDays,
  registerCaseDays,
  type CaseDays,
  casePeriodOf,
} from "./case-day.js";
import { datingStatement, outcomeModelOf } from "./outcome-report-view.js";
import {
  caseTextNote,
  caseTextWithheld,
  markCaseTextWithheld,
} from "./case-text-withheld.js";
import {
  caseNotCarried,
  isNestedRecord,
  shownRecordId,
  signedEvidence,
  resultHasNotCarried,
  withNestedCases,
  carriedCaseRecords,
  payloadNamesOutsideCases,
} from "./case-nested.js";
import {
  checkedValue,
  checkpointEarlierForm,
  EARLIER_TITLE,
  markUncheckedCheckpoint,
  relabelBuilt,
} from "./checkpoint-checked.js";
import { EARLIER_FORM_SENTENCE } from "@action-state-group/cll";
import { titleParts } from "./title-dates.js";
import { checkedLine } from "./report-trust.js";
import {
  foldBehind,
  renderFirstScreen,
  ruleHeadline,
  stripTiles,
  withUnreadable,
  type FirstScreenLimit,
  type FirstScreenModel,
} from "./first-screen.js";
import { firstScreenWord } from "./first-screen-wording.js";
import {
  buildVerificationPageModel,
  CHECKED_ON_THIS_PAGE,
  CHECKS_SCOPE_LINE,
  FAILED_ON_THIS_PAGE,
  FULL_VERIFIER_LINE,
  NOT_CHECKED_ON_THIS_PAGE,
  RECEIPT_GRADE_DISPLAY,
  UNVERIFIED_BUNDLE_REFUSAL,
  VERIFICATION_BANNER_LINES,
  verificationBanner,
  verificationCheckLists,
  verificationCheckWords,
  type VerificationBanner,
  type VerificationCheckLists,
  type CheckSummary,
  type CompletenessStatement,
  type CoverageStatement,
  type ParentWitnessEntry,
  type ReceiptEntry,
  type RecordCoverage,
  type RecordCoverageStatus,
} from "@action-state-group/agent-action-capsule";

import {
  DEAL_FAILURE_WORDS,
  dealAlteredPaymentStep,
  dealAlteredSteps,
  dealBannerDetail,
  dealFailureCauses,
  dealFailureHeading,
  dealRecordsWord,
  unconfirmedWords,
  valueMismatch,
  dealHolderRole,
  isDealReceipt,
} from "./deal-failure-notice.js";

/** The banner's line for carried cases that do not match their records (#3799), in the page's word for them. */
export const alteredCasesLine = (
  names: readonly string[],
  of: number,
  noun: string,
): string =>
  names.length === 1
    ? `1 of ${of} carried ${noun} does not match what its record sealed, so it is not shown: ${names[0]}.`
    : `${names.length} of ${of} carried ${noun} do not match what their records sealed, so they are not shown: ${names.join(", ")}.`;

/**
 * The word the page's tiles count in, from the pack that draws them; "case records" where one judged unit is not one
 * case, as the page then drops the share column (#3496).
 */
export function caseNoun(
  words: Pick<Words, "t"> | undefined,
  oneUnitPerCase: boolean,
): string {
  if (!oneUnitPerCase) return "case records";
  for (const key of [
    "groups.count.session.other",
    "lines.meta.covers.conversations.other",
  ]) {
    try {
      const noun = words?.t(key, { n: "" }).trim();
      if (noun !== undefined && noun !== "") return noun;
    } catch {
      /* this pack does not count in that key */
    }
  }
  return "conversations";
}

/** A sentence that a producer or library wrote without its first capital (#1316). */
function startWithCapital(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

function element(tag: string, text?: string): HTMLElement {
  const value = document.createElement(tag);
  if (text !== undefined) value.textContent = text;
  return value;
}

/**
 * The report page's own words (#756-#762): what each of the ten checks
 * tests, what each identifier identifies, the scope of the checks, what the
 * file does not carry, and how to read the row, axis and day views. Drawn
 * only on this view's own pages (report rows, the evaluation graph, the
 * no-aggregate page), never on a receipt or a contract report.
 */
const REPORT_PAGE_ENTRIES = readWordingPack(REPORT_PAGE_PACK).entries;

/** The case-set notice evidencebook adds to a case-set page's <body> (the case-set scope, report-tokens.generated.ts). */
const CASE_SET_NOTICE = "body > .aac-banner[data-case-set]";
const REPORT_PAGE_WORDS = {
  /** Entry `key`, its `{placeholders}` filled from `vars`; a missing entry or value throws, so no page shows a raw key. */
  t(key: string, vars: Readonly<Record<string, string | number>> = {}): string {
    const text = REPORT_PAGE_ENTRIES[key];
    if (text === undefined)
      throw new Error(`report page wording: no entry ${key}`);
    return text.replace(
      /\{([a-zA-Z][a-zA-Z0-9_]*)\}/gu,
      (_whole, name: string) => {
        if (!Object.hasOwn(vars, name))
          throw new Error(
            `report page wording: ${key} has no value for {${name}}`,
          );
        return String(vars[name]);
      },
    );
  },
  /** `key.one` when `count` is 1, else `key.other`. */
  p(
    key: string,
    n: number,
    vars: Readonly<Record<string, string | number>> = {},
  ): string {
    return this.t(`${key}.${n === 1 ? "one" : "other"}`, vars);
  },
};

/** The pack key of each of AAC's ten check names; a name it does not list gets no description. */
const CHECK_DESCRIPTION_KEY: Readonly<Record<string, string>> = Object.freeze({
  "Required fields": "check.required-fields",
  "Capsule ID matches contents": "check.capsule-id-matches-contents",
  "Effect consistency": "check.effect-consistency",
  "Verdict conflict": "check.verdict-conflict",
  "Chain parent": "check.chain-parent",
  "Assurance claims": "check.assurance-claims",
  "Bundle digest": "check.bundle-digest",
  "Graph closure": "check.graph-closure",
  "Interval coverage": "check.interval-coverage",
  "Per-record membership": "check.per-record-membership",
});

/**
 * An identifier or count on a report page: the value as written (a string
 * without JSON's quote marks), with a line saying what it identifies.
 */
function appendLabelled(
  parent: HTMLElement,
  label: string,
  value: unknown,
  hintKey: string,
): void {
  parent.append(element("dt", label));
  const cell = element(
    "dd",
    typeof value === "string" || typeof value === "number"
      ? String(value)
      : display(value),
  );
  const hint = element("span", REPORT_PAGE_WORDS.t(hintKey));
  hint.className = "cv-hint";
  hint.dataset.hint = hintKey;
  cell.append(document.createElement("br"), hint);
  parent.append(cell);
}

function display(value: unknown): string {
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

function appendValue(parent: HTMLElement, label: string, value: unknown): void {
  parent.append(element("dt", label));
  parent.append(element("dd", display(value)));
}

// A written time is printed exactly as the source wrote it. When it states no
// zone, a visible marker follows it; no zone is ever assigned and no `Z` or
// UTC label is ever printed on a time that did not carry one.
function renderTime(value: string): HTMLElement {
  const zone = zoneStatement(value);
  const time = element("span", value);
  time.dataset.tz = zone;
  if (zone === "not-stated") {
    const marker = element("span", " (timezone not stated)");
    marker.dataset.tzMarker = "not-stated";
    time.append(marker);
  }
  return time;
}

function sectionTimeNode(
  at: Date,
  sealed: string,
  copy: "shared" | "private",
): HTMLElement {
  const time = element("time", copyTime(at, copy));
  time.setAttribute("datetime", sealed);
  time.dataset.tz = "stated";
  return time;
}

// A zoned time as a Date, or undefined where `Date` would move it to another
// instant (a 31st of February, an hour 24).
export function sealedInstant(written: string): Date | undefined {
  const day = written.slice(0, 10);
  const at = new Date(written);
  // `Date` reads some forms ("2026-11-6") whose first ten characters are no day.
  // A year before 1000 (0000 reads as "1") would be written as another year.
  return day < "1000" ||
    Number.isNaN(at.getTime()) ||
    Number.isNaN(Date.parse(`${day}T00:00:00Z`)) ||
    written.slice(11, 13) > "23" ||
    new Date(`${day}T00:00:00Z`).toISOString().slice(0, 10) !== day
    ? undefined
    : at;
}

// Technical details' own forms (capsule-viewer#1171), over what the shared
// renderers drew: a time that states its zone reads in R6's forms (`copyTime`), with
// the sealed value in `datetime`, and a Provenance string drops its JSON
// quotes. A date, or a time with no zone, stays as written.
function inSectionForm<T extends Node>(root: T, shared: boolean): T {
  const host = root as Node as Element;
  // A record's Provenance list leads its entry; its plain cells hold JSON.
  for (const cell of host.querySelectorAll<HTMLElement>(
    ":scope > section:first-child > dl > dd",
  ))
    if (cell.childElementCount === 0 && cell.textContent!.startsWith('"'))
      cell.textContent = JSON.parse(cell.textContent!) as string;
  for (const span of host.querySelectorAll<HTMLElement>(
    'span[data-tz="stated"]',
  )) {
    const written = span.textContent ?? "";
    const at = sealedInstant(written);
    if (at === undefined) continue;
    span.replaceWith(
      sectionTimeNode(at, written, shared ? "shared" : "private"),
    );
  }
  return root;
}

function appendTime(
  parent: HTMLElement,
  label: string,
  value: string | undefined,
  absent: string,
): void {
  parent.append(element("dt", label));
  const cell = element("dd");
  if (value === undefined) {
    cell.textContent = absent;
    cell.dataset.time = "not-stated";
  } else {
    cell.append(renderTime(value));
  }
  parent.append(cell);
}

const recordsWord = (count: number): string =>
  `${count} ${count === 1 ? "record" : "records"}`;

const topLevelRecordsWord = (count: number): string =>
  `${count} top-level ${count === 1 ? "record" : "records"}`;

// The banner is drawn from AAC's banner model alone (presentation contract
// section 6.2) and precedes every row in the DOM; a bundle that fails the
// page's own checks gets the refusal line here and no rows at all, so a
// reader never meets a payload before the verdict on the bundle that carries
// it. It is a pill in the page's top bar: `data-verify` is the state the
// reader is told (`verified` only for a `valid` verdict), `data-verdict` the
// strict verdict and `data-checkpoint` what became of the checkpoint
// signature. Its line is the core's fixed text for the state; the details
// line under the bar names the findings. The bar also says, from the
// verification section, how many checks passed, and links down to it.
// `witness` is the notice drawn under the bar when no witness receipt was
// checked (bannerWitnessNotice): the pill alone would read as checked.
/**
 * Whose copy a page is (D1, #595): the builder of a shared copy, one that
 * scoped the bundle for its audience, says so with `trust.copy`; a page that
 * says nothing is the holder's own copy. The runtime never infers it.
 */
function copyOf(options: RenderEvidenceGraphOptions): "private" | "shared" {
  return options.trust?.copy ?? "private";
}

/**
 * The banner's details line in plain words, for a page that draws a trust
 * section (#593): the verifier's sentence names each finding with its token
 * in parentheses ("(producer_signature_unclaimed)"); a token belongs in the
 * checks the verification section lists, never above the trust section
 * (#556, V5). The sentence reads whole without them; a token the sentence
 * leans on reads as words.
 */
export function plainBannerDetail(detail: string): string {
  return (
    detail
      .replace(/\s*\([a-z][a-z0-9]*(?:_[a-z0-9]+)+(?::[^)]*)?\)/gu, "")
      // A token the sentence leans on ("are checkpoint_unverified: relative to ...") reads as words.
      .replace(/\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b/gu, (token) =>
        token.replaceAll("_", " "),
      )
  );
}

/**
 * The missing outside witness is all that keeps the page incomplete: every
 * record is under the checkpoint and nothing was refused. The one test for
 * saying it passed, on the first screen and in the full record (#3307).
 */
export function onlyWitnessMissing(
  model: { readonly line: string; readonly refusal?: string | undefined },
  uncheckpointed: number,
): boolean {
  return (
    model.line === VERIFICATION_BANNER_LINES.noWitness &&
    uncheckpointed === 0 &&
    model.refusal === undefined
  );
}

/** The Outcomes report's status box, where only the witness is missing (#3446). */
const OUTCOMES_NO_WITNESS_LINE =
  "Incomplete: no outside witness has registered these records.";

function renderVerificationBanner(
  root: HTMLElement,
  model: VerificationBanner,
  coverage: { uncheckpointed: number; total: number },
  witness: WitnessNotice | undefined,
  bookWitness?: BookWitness,
  shared = false,
  receiptPage = false,
  trust?: TrustGlyphState,
  drawSeal = true,
  checked?: string,
  compact = false,
  /** The word beside the ball where the glyph's own word says too little (a deal copy that failed, #3984). */
  trustWord?: string,
): HTMLElement {
  const bar = element("div");
  // A failed bundle's bar is a callout on every page, with or without a
  // report's frame (the shell's .cv-failed); in a report's frame an
  // incomplete one takes its own colours (.cv-incomplete). data-verify
  // stays the banner's.
  bar.className =
    model.state === "failed"
      ? "cv-shell-bar cv-failed"
      : model.state === "incomplete"
        ? "cv-shell-bar cv-incomplete"
        : "cv-shell-bar";
  // The Action State seal and its ball (#1285): the character in the posture that agrees with the ball, which stands
  // before the trust line. A receipt page draws its own seal, so only the ball there.
  if (trust !== undefined) {
    const doc = root.ownerDocument;
    if (drawSeal) bar.append(trustSeal(doc, trust, 36), " ");
    bar.append(trustBall(doc, trust, 22, false), " ");
    const word = element("span", trustWord ?? TRUST_GLYPH_WORDS[trust]);
    word.className = "cv-trust-word";
    word.dataset.trustWord = trust;
    bar.append(word, " ");
  }
  const banner = element("span", model.line);
  // A deal copy's line says what was not run, in place of a passing line (actionstate#4117), and where the command that
  // runs it is: the command is in the technical details, not in the first thing on the page (actionstate#4572 finding 4).
  if (trust === "partial") {
    banner.textContent = DEAL_PARTIAL_LINE;
    banner.dataset.dealPartial = "";
  }
  banner.className = "cv-pill";
  banner.dataset.verify = model.state;
  banner.dataset.verdict = model.verdict;
  banner.dataset.checkpoint = model.checkpoint;
  banner.dataset.uncheckpointed = String(model.uncheckpointed);
  bar.append(banner);
  // The verification section's own summary line, filled in once that
  // section is drawn (at the end of renderEvidenceGraph), and a link down
  // to the section.
  const summary = element("span");
  summary.className = "cv-shell-detail";
  summary.dataset.verifySummary = "";
  // A space before each part: the bar is a flex row, so it draws nothing,
  // and the page's text reads the parts apart (#1201).
  bar.append(" ", summary);
  if (model.refusal === undefined && coverage.uncheckpointed > 0) {
    const note = element(
      "span",
      `${coverage.uncheckpointed} of ${recordsWord(coverage.total)} not in the checkpoint`,
    );
    note.className = "cv-shell-note";
    note.dataset.uncheckpointedNote = "";
    bar.append(" ", note);
  }
  const link = element("a", CHECKED_SECTION_TITLE);
  link.className = "cv-shell-link";
  link.setAttribute("href", `#${CHECKED_SECTION_ID}`);
  link.addEventListener("click", () => {
    const id = link.getAttribute("href")!.slice(1);
    openWithAncestors(root.ownerDocument.getElementById(id));
  });
  bar.append(" ", link);
  // The deal receipt is one narrow centred card (#814); the bar and its details line above it are the card's width, as the targets
  // draw them (the width of --cv-rcpt-card-width in go/receipt/receipt.css; keep the two equal). Set on the element itself: a module's style may not restyle the bars (the frame check).
  const cardWidth = (node: HTMLElement): void => {
    if (!receiptPage) return;
    node.style.maxWidth = "37.5rem";
    node.style.marginInline = "auto";
  };
  cardWidth(bar);
  // "Checked in part" adds lines above a receipt, and its first screen at phone width must still hold the item: the
  // link shares the headline's row, the line takes its own under them, and the gaps close up (actionstate#4117).
  const tight = receiptPage && trust === "partial";
  if (tight) {
    banner.style.order = "1";
    banner.style.flexBasis = "100%";
    bar.style.rowGap = "0.25rem";
    bar.style.marginBottom = "0.375rem";
  }
  root.append(bar);
  // The detail paragraph under it. Under "Checked in part" it starts with what the line it replaced said of the witness:
  // the missing one, or whose check found one.
  const witnessLine =
    trust !== "partial" || model.line === VERIFICATION_BANNER_LINES.verified
      ? ""
      : model.line === VERIFICATION_BANNER_LINES.noWitness
        ? CHECKS_PASSED_LIMIT
        : model.line;
  if (witnessLine !== "" || model.detail !== "") {
    const detail = element("p", witnessLine === "" ? model.detail : "");
    if (witnessLine !== "") {
      const witnessSaid = element("span", witnessLine);
      witnessSaid.dataset.bannerWitnessLine = "";
      detail.append(witnessSaid);
      // Some of those lines end without a stop; the sentence after them must not run on.
      if (model.detail !== "")
        detail.append(
          `${/[.!?]$/u.test(witnessLine) ? "" : "."} ${model.detail}`,
        );
    }
    detail.className = "cv-banner-detail";
    detail.dataset.bannerDetail = "";
    cardWidth(detail);
    if (tight) detail.style.marginBottom = "0.5rem";
    root.append(detail);
  }
  // On a receipt page, capsulectl's verified witness time of the holder's
  // own book, on the holder's own page: the core's one witness line, in
  // capsulectl's voice, in place of the file's notice (#489, u219, u561).
  // A receipt page (#682) keeps its witness out of the banner: the Witnessed circle's tip and the trust list say it, where
  // the v14 and v11 mocks put it, so nothing stands above the headline.
  if (receiptPage) {
    // no notice above the headline
  } else if (
    bookWitness !== undefined &&
    (model.state === "verified" || model.state === "incomplete")
  ) {
    const notice = bookWitnessLine(bookWitness, shared);
    notice.className = "cv-banner-detail cv-witness-notice";
    notice.dataset.witnessNotice = "book-witnessed";
    root.append(notice);
  } else if (witness !== undefined) {
    const notice = element("p", WITNESS_NOTICE_LINES[witness]);
    // In the warning colour, as an incomplete banner: the bundle checks,
    // but only against its holder's own signatures.
    notice.className = "cv-banner-detail cv-witness-notice";
    notice.dataset.witnessNotice = witness;
    root.append(notice);
  }
  // What this page's check of a report shows and does not show (#1299).
  if (checked !== undefined) {
    const line = element("p", checked);
    line.className = "cv-banner-detail";
    line.dataset.bannerChecked = "";
    root.append(line);
  }
  // The Outcomes report's evidence status: one compact line in place of the
  // full-width banner (#2434). A failed bundle never gets one.
  if (compact && model.state !== "failed") {
    // The Outcomes report's status box says what is missing (#3446, Sherlock): where the missing witness is the only
    // reason, it reads Incomplete and says so; any other reason keeps the box's own words.
    if (trust === "checked") {
      const box = bar.querySelector(".cv-trust-word") as HTMLElement | null;
      if (box !== null) {
        box.textContent = OUTCOMES_NO_WITNESS_LINE;
        box.dataset.trustWord = "incomplete";
      }
      bar
        .querySelector("[data-trust-glyph]")
        ?.setAttribute("aria-label", TRUST_GLYPH_WORDS.incomplete);
      root.dataset.trustState = "incomplete";
    }
    const noWitness = model.line === VERIFICATION_BANNER_LINES.noWitness;
    // "Passed" only where the verification passed: a page that is incomplete for another reason says it, never "Passed".
    const onlyWitness = onlyWitnessMissing(model, coverage.uncheckpointed);
    drawStatusLine(bar, {
      integrity:
        model.state === "verified" || onlyWitness ? "Passed" : "Incomplete",
      witness: noWitness
        ? "Not provided"
        : model.state === "verified"
          ? "Checked"
          : "See details",
      // The statement the banner made, said once in the detail.
      sentence: onlyWitness || model.state !== "verified" ? model.line : "",
    });
  }
  if (model.refusal === undefined) return bar;
  const refusal = element("p", model.refusal);
  refusal.dataset.refusal = "unverified-bundle";
  root.append(refusal);
  return bar;
}

/**
 * The witness notice a banner carries (capsule-viewer#162, from
 * evidencebook#209): only on a verified or incomplete banner whose
 * checkpoint signature verified, since a failed banner already says the
 * witness check failed and with no signed checkpoint there is nothing for a
 * witness to cover. Which notice, from AAC's strict witness status, is
 * `witnessNotice`'s, the decision the "Witnessed by" line draws from too.
 */
/**
 * The banner's line on a receipt whose verifier reported its witness check as withheld (it was given no witness
 * directory, or found no stamp it could accept): the page did not check, so it says that, never that none vouched.
 */
export const WITNESS_NOT_CHECKED_LINE =
  "This page did not check whether a witness vouched for this log";

/**
 * The same place on the holder's own x-deal-v1 receipt (#3457, Sherlock's words): the file carries no witness receipt,
 * and the holder's records, which may hold one, are not part of it.
 */
export const OWN_COPY_NO_WITNESS_RECEIPT_LINE =
  "This file carries no witness receipt. Your own records may hold one; this page did not look there.";

const uncheckedWitnessLine = (receipt: ReceiptCore | undefined): string =>
  receipt?.dealV1 === true
    ? OWN_COPY_NO_WITNESS_RECEIPT_LINE
    : WITNESS_NOT_CHECKED_LINE;

/**
 * The holder's own page where the verifier reported no answer for the book's witness check, or withheld it:
 * `deal report --html` without a witness directory leaves the field out, so absent is the same answer as withheld.
 */
function witnessCheckWithheld(receipt: ReceiptCore | undefined): boolean {
  return (
    receipt?.ownPage === true &&
    receipt.reading !== null &&
    (receipt.bookWitness === undefined ||
      receipt.bookWitness.status === "withheld")
  );
}

/**
 * The line for a witness check capsulectl made and reported withheld (#1463): said as its answer, with its reason where
 * it gives one, and that this page did not check it. A report with no witnessed member keeps WITNESS_NOT_CHECKED_LINE.
 */
function withheldWitnessLine(
  book: BookWitness,
  where: "banner" | "rung",
): string {
  const reason = book.status === "verified" ? undefined : book.reason;
  return receiptWord(
    `${where === "banner" ? "rung.book_witness_banner_withheld" : "rung.book_witness_withheld"}.deal_v1${reason === undefined ? "" : ".reason"}`,
    reason === undefined ? {} : { reason },
  );
}

/** AAC's banner sentence for a log with no witness receipt (verification-page `witnessSentence`); a test holds it to AAC's own words. */
export const AAC_NO_WITNESS_SENTENCE =
  "No witness receipt covers this log's checkpoint, so only its producer vouches for it.";

/**
 * On the holder's own receipt, whose Witnessed check is the holder's book's
 * time-stamp, kept beside the file (#1374): the same two facts, each with
 * what it is about.
 */
// The file's records are the book's own entries: capsulectl accepts a stamp only for this copy's log and checkpoint
// (evidencebook, deal_v1_witnessed.go stampProofOfCopy). The receipt for it stays in the book (Sherlock2, 2026-12-11).
const BOOK_WITNESS_SCOPE_WORDS =
  "The witness's receipt is in your own book, not in this file. \u201cWitnessed\u201d below is your book's time-stamp, as your verifier checked it.";
const scopedWitnessDetail = (detail: string): string =>
  detail.replace(AAC_NO_WITNESS_SENTENCE, BOOK_WITNESS_SCOPE_WORDS);
const AAC_SELECTION_SENTENCE =
  "This page did not check interval coverage (selection_not_checkable).";
const SELECTION_WORDS =
  "This page did not check whether anything was left out, because the producer chose which records this file holds.";

/** The top line where the witness's time stamp did not verify (Sherlock2, approved for #3927). */
const WITNESS_FAILED_LINE =
  "The witness's signature did not verify, so this page cannot say when these records existed.";

function bannerWitnessNotice(
  model: VerificationBanner,
  bundle: unknown,
  verification: BundleVerificationResult,
  bookWitnessed = false,
): WitnessNotice | undefined {
  if (model.state !== "verified" && model.state !== "incomplete")
    return undefined;
  // The receipt says the witness time capsulectl verified, and that this
  // file carries no receipt, in one line (#424).
  if (bookWitnessed) return undefined;
  if (!checkedValue(model.checkpoint)) return undefined;
  return witnessNotice(bundle, verification);
}

/**
 * Draw the `checking` state into `root`, replacing what it held: the
 * banner alone, with no verdict and no row, until the checks finish
 * (presentation contract section 6.2). Returns that banner's bar.
 */
export function renderChecking(root: HTMLElement): HTMLElement {
  const bar = element("div");
  bar.className = "cv-shell-bar";
  const banner = element("span", VERIFICATION_BANNER_LINES.checking);
  banner.className = "cv-pill";
  banner.dataset.verify = "checking";
  bar.append(banner);
  root.replaceChildren(bar);
  return bar;
}

/** The words a page says when this viewer cannot verify the bundle at all. */
export const UNABLE_TO_VERIFY_LINES = {
  banner: VERIFICATION_BANNER_LINES.unable,
  reason:
    "This viewer cannot compute the SHA-256 digests the checks need, so nothing was checked and no records are shown. This is not a failed check: the file may well be valid.",
  command: "To check this file, run:",
  noCommand:
    "To check this file, open it from a secure (https) page, or check it with a verifier outside this viewer.",
} as const;

/**
 * Render the "unable to verify in this viewer" state into `root`: drawn,
 * in place of any verification result, when this runtime has no SHA-256
 * (`digestCapability() === "none"`). It never says the bundle failed, and
 * it shows no record. `verifyCommand` is the exact command a reader runs
 * to check the file elsewhere; without one, the page says where to check
 * it instead.
 */
export function renderUnableToVerify(
  root: HTMLElement,
  options: { readonly verifyCommand?: string } = {},
): void {
  root.replaceChildren();
  const banner = element("p", UNABLE_TO_VERIFY_LINES.banner);
  banner.dataset.verify = "unable";
  // Nothing was checked, so the ball is incomplete (#1285); its line follows the banner, so the banner's own text and place are unchanged.
  const trustLine = element("p");
  trustLine.append(
    trustBall(root.ownerDocument, "incomplete", 20, false),
    " ",
    TRUST_GLYPH_WORDS.incomplete,
  );
  const reason = element("p", UNABLE_TO_VERIFY_LINES.reason);
  reason.dataset.refusal = "unable-to-verify";
  root.append(banner, trustLine, reason);
  if (options.verifyCommand === undefined) {
    root.append(element("p", UNABLE_TO_VERIFY_LINES.noCommand));
    return;
  }
  const command = element("code", options.verifyCommand);
  command.dataset.verifyCommand = "";
  const block = element("pre");
  block.append(command);
  root.append(element("p", UNABLE_TO_VERIFY_LINES.command), block);
}

/** What `countChecks` reads: the page's numbered checks and its own check lists. */
interface CheckedModel {
  readonly checks: readonly {
    readonly status: string;
    readonly name?: string;
  }[];
  readonly checkLists: {
    readonly failed: readonly string[];
    readonly notChecked: readonly string[];
  };
}

/**
 * The one count of the page's checks, read by the folded section's summary
 * line and by the first screen's counts (#605): never recomputed from either
 * one's words.
 */
function countChecks(model: CheckedModel) {
  const total = model.checks.filter((c) => c.status !== SHOWN).length;
  const failed = model.checks.filter((c) => c.status === "fail").length;
  const passed = model.checks.filter((c) => c.status === "pass").length;
  const unanchored = model.checks.filter((c) => c.status === UNANCHORED);
  const notRun = total - failed - passed - unanchored.length;
  // A failure can sit outside the numbered checks (a disclosure that does not
  // match its digest, say, or a provenance error outside both counts): a
  // bundle that did not verify never reads as passed.
  // The page's own lists repeat the numbered checks' ground (digests,
  // record rules, closure, range, membership); a failure there is counted
  // only once, as the numbered check it shows up in.
  const pageFailedIds = model.checkLists.failed.filter(
    (id) => !NUMBERED_CHECK_GROUND.has(id),
  );
  const pageFailed = pageFailedIds.length;
  return {
    total,
    failed,
    passed,
    unanchored,
    notRun,
    pageFailed,
    pageFailedIds,
  };
}

/**
 * The numbered check a trust row answers (report-trust.ts `TrustCheck.id`): its ladder rung. The records row has none: it
 * rolls up the strict verifier's record checks (signatures, checkpoint, coverage, membership), which the counts already
 * name one by one, so it adds nothing of its own.
 */
const REPORT_TRUST_ROW_RUNG: Readonly<Record<string, string>> = {
  "witness-receipts": "7",
  judge: "10",
};

type Counts = { passed: number; failed: number; notChecked: number };

/** "(Technical details says why)", its first words a link that opens that section. */
function notRunWhy(root: HTMLElement, w: Words): HTMLElement {
  const why = document.createElement("span");
  why.className = "counts-why";
  const marked = markWords(w);
  why.textContent = marked.t("front.counts.not_run", {
    link: marked.t("front.counts.not_run.link"),
  });
  expandMarksIn(why);
  const words = why.querySelector('[data-ph="link"]');
  const target = root.querySelector<HTMLElement>("[data-technical-details]");
  if (words !== null && target !== null) {
    target.id ||= "technical-details";
    const link = document.createElement("a");
    // A plain fragment link: a page that runs no script still reaches it, the
    // browser opening the closed <details> around it.
    link.setAttribute("href", `#${target.id}`);
    link.addEventListener("click", (event) => {
      event.preventDefault();
      revealDepth(target);
      openWithAncestors(target);
      target.scrollIntoView?.({ block: "start" });
    });
    words.replaceWith(link);
    link.append(words);
  }
  return why;
}

function bundleRecord(
  bundle: unknown,
  capsuleId: string,
): Record<string, unknown> | undefined {
  const records = object(bundle).records;
  return (Array.isArray(records) ? records : [])
    .map((r) => object(r))
    .find((r) => r["capsule_id"] === capsuleId);
}

/** Whether each rule check is one rule on one case: every claim cites one case, and no rule that case twice. */
function oneRuleOneCase(result: ResultRoot): boolean {
  const seen = new Set<string>();
  for (const claim of result.claims) {
    const name = citedCase(claim, result);
    if (name === undefined) return false;
    seen.add(JSON.stringify([claim.requirementRef, name]));
  }
  return result.claims.length > 0 && seen.size === result.claims.length;
}

/** The selection period a case set states, as calendar days (no time zone shift), the year said once where both days share it. */
function periodWords({ from, to }: { from: string; to: string }): string {
  const day = (iso: string, year: boolean): string =>
    new Intl.DateTimeFormat("en-US", {
      month: "short",
      day: "numeric",
      ...(year ? { year: "numeric" } : {}),
      timeZone: "UTC",
    }).format(new Date(`${iso}T00:00:00Z`));
  return from === to
    ? firstScreenWord("subject.period.day", { day: day(to, true) })
    : firstScreenWord("subject.period", {
        from: day(from, from.slice(0, 4) !== to.slice(0, 4)),
        to: day(to, true),
      });
}

/** A rule report's first-screen model, from the Result and what the page's own checks said. */
/**
 * A month report under a layout the month page draws (actionstate#3655), with
 * the Result dated by the page's case days.
 */
/** The witness and judge rows counted in one state, by label. */
function trustRowNames(
  root: HTMLElement,
  which: "failed" | "notChecked",
): readonly string[] {
  return [
    ...root.querySelectorAll<HTMLElement>(
      '[data-section="trust"] [data-trust-row]',
    ),
  ]
    .filter((row) => rowState(root, row) === which)
    .map((row) => row.querySelector(".trust-label")!.textContent!.trim());
}

/** The checks the page lists under one heading, in its own words. */
function checkNames(root: HTMLElement, which: string): readonly string[] {
  return [...root.querySelectorAll(`ul[data-checks="${which}"] > li`)].map(
    (item) => {
      const own = item.cloneNode(true) as HTMLElement;
      own.querySelector("details")?.remove();
      return own.textContent!.trim();
    },
  );
}

async function ruleReportFirstScreen(
  root: HTMLElement,
  input: {
    readonly result: ResultRoot;
    readonly bundle: unknown;
    readonly context: VerifiedBundleContext;
    readonly totals: { readonly passed: number; readonly failed: number };
    readonly failed: boolean;
    readonly seal: FirstScreenModel["seal"];
    readonly witnessOnly: boolean;
    readonly copy: "private" | "shared";
    readonly notice: string | undefined;
    /** The headline's opening where every judged verdict is a placeholder's. */
    readonly qualifier: string | undefined;
    readonly imported: string | undefined;
    readonly notes: readonly string[];
    /** The page verified a countersignature by a key that signed no record. */
    readonly countersigned: boolean;
    /** A part of the Result cannot be read (#3541). */
    readonly unreadable?: boolean;
    /** The report's title as the caller's wording pack gives it, where it gives one. */
    readonly title?: string | undefined;
  },
): Promise<FirstScreenModel> {
  const { result, totals } = input;
  const operator = bundleRecord(input.bundle, result.capsuleId)?.["operator"];
  // A pack's plain name reads as words; a namespaced reference stays as it is.
  const spoken = (id: string): string =>
    id.includes(":") ? id : id.replaceAll("-", " ");
  // The producer's own statement, and the period the Result's case set states (#3749).
  const deployer = object(
    object(resultDocument(input.context, result))["x-deployment"],
  )["deployer"];
  const period = casePeriodOf(result);
  const tiles = stripTiles(root);
  const plain = ruleHeadline(tiles);
  // The caller's title names the report in place of the one rules pack's id
  // spoken as words, which may name a host the log is not from (#4186); the
  // id stays in Technical details. A namespaced reference stays as it is, and a
  // blank title is no title.
  const refs = packRefs(result.claims);
  const [only] = refs;
  const title =
    refs.length === 1 &&
    only!.lastIndexOf("@") > 0 &&
    !only!.slice(0, only!.lastIndexOf("@")).includes(":")
      ? input.title?.trim() || undefined
      : undefined;
  const subject = [
    ...refs.flatMap((ref) => {
      const at = ref.lastIndexOf("@");
      if (at <= 0) return [ref];
      const version = firstScreenWord("subject.version", {
        version: ref.slice(at + 1),
      });
      return [title ?? spoken(ref.slice(0, at)), version];
    }),
    ...(typeof operator === "string" && operator !== "" ? [operator] : []),
  ].join(" · ");
  const stated = [
    ...(typeof deployer === "string" && deployer.trim() !== ""
      ? [firstScreenWord("subject.deployer", { name: deployer })]
      : []),
    ...(period === undefined ? [] : [periodWords(period)]),
  ].join(" · ");
  const limits: FirstScreenLimit[] = [];
  const witness = witnessStatus(input.bundle, withStrict(input.context));
  if (witness !== "verified") {
    const kind =
      witness === "invalid"
        ? "failed"
        : witness === "not-checked"
          ? "not-run"
          : "missing";
    limits.push({ kind, text: firstScreenWord(`limit.witness.${kind}`) });
  }
  // Said of a file with no witness receipt and no countersignature this page
  // verified from another key (#3440). A re-grade is the holder's own member,
  // and a second key is not known to be a second party, so neither ends it.
  const records = object(input.bundle).records;
  const keys = new Set(
    (Array.isArray(records) ? records : [])
      .map((r) => object(r)["key_id"])
      .filter((key) => typeof key === "string"),
  ).size;
  const alone =
    witness !== "absent" || input.countersigned
      ? undefined
      : keys > 1
        ? firstScreenWord("alone.keys", { n: String(keys) })
        : firstScreenWord("alone");
  const tally = await tallyJudges(result.records, result.claims);
  // A yes is said on the Judged by line only; anything short of one is said here too (actionstate#3944).
  if (tally.approval !== undefined && tally.approval !== "approved")
    limits.push({
      kind: "approval",
      text: firstScreenWord(`limit.judge.approval.${tally.approval}`),
    });
  const models = [
    ...new Set(
      tally.pins.flatMap((pin) =>
        pin.model === undefined ? [] : [pin.model.replace(/^"(.*)"$/u, "$1")],
      ),
    ),
  ];
  // The judge is said once: by its model where the file names one (#3307).
  if (models.length === 0 && result.claims.some((c) => c.tier === "judged"))
    limits.push({ kind: "not-run", text: firstScreenWord("limit.judge") });
  // A placeholder judge's counts never read as findings (evidencebook-skills#965).
  const headline =
    plain === undefined || input.qualifier === undefined
      ? plain
      : // What names the judge leaves the sentence in lower case (#3497).
        `${input.qualifier} ${plain.charAt(0).toLowerCase()}${plain.slice(1)}`;
  const generated = new Date(result.generatedAt);
  const failed = input.failed || totals.failed > 0;
  const model: FirstScreenModel = {
    subject,
    ...(stated === "" ? {} : { stated }),
    ...(headline === undefined ? {} : { headline }),
    limits,
    counts: tiles,
    ...(input.notice === undefined ? {} : { story: input.notice }),
    ...(input.imported === undefined ? {} : { imported: input.imported }),
    notes: input.notes,
    ...(alone === undefined ? {} : { alone }),
    ...(models.length === 0
      ? {}
      : {
          facts: firstScreenWord("judge", { model: models.join(", ") }),
        }),
    ...(Number.isNaN(generated.getTime())
      ? {}
      : {
          date: firstScreenWord("generated", {
            time: copyTime(generated, input.copy),
          }),
        }),
    check: {
      failed,
      line: failed
        ? firstScreenWord(
            totals.failed === 1 ? "check.failed.one" : "check.failed",
            { failed: totals.failed, passed: totals.passed },
          )
        : firstScreenWord(
            totals.passed === 1 ? "check.passed.one" : "check.passed",
            { n: totals.passed },
          ),
    },
    seal: input.seal,
    witnessOnly: input.witnessOnly,
  };
  return input.unreadable === true ? withUnreadable(model, totals) : model;
}

/**
 * Under the headline: who produced the report and when, as its records state,
 * and, where the copy carries no countersignature or re-grade, that no one
 * else's check of the result is in it (#2995 D).
 */
function producedBy(
  root: HTMLElement,
  bundle: unknown,
  result: ResultRoot,
  /** The Result's own document states a person's re-grades. */
  regraded: boolean,
  w: Words,
  prefix: string,
): void {
  const headline = root.querySelector("[data-headline]");
  const records = (bundle as { records?: unknown }).records;
  const list: readonly unknown[] = Array.isArray(records) ? records : [];
  const at = list.findIndex(
    (r) =>
      (r as { capsule_id?: unknown } | null)?.capsule_id === result.capsuleId,
  );
  const own = list[at] as
    | { operator?: unknown; timestamp?: unknown }
    | undefined;
  const date =
    typeof own?.timestamp === "string" ? utcDateOf(own.timestamp) : undefined;
  if (
    headline === null ||
    typeof own?.operator !== "string" ||
    own.operator === "" ||
    date === undefined
  )
    return;
  // Marked, as the report views' words are, so each part names its source (#533).
  const words = markWords(w);
  const marked = (src: string, how: string, text: string): string =>
    derivedText(how, [src], text);
  const lines = [
    words.t(`${prefix}.produced`, {
      producer: marked(`bundle:/records/${at}/operator`, "text", own.operator),
      date: marked(`bundle:/records/${at}/timestamp`, "sealedday", date),
    }),
  ];
  // Said only where the checks list shows there is no countersignature.
  if (rungStates(root, "11").includes("NOT_PRESENT") && !regraded)
    lines.push(words.t(`${prefix}.unchecked-by-others`));
  const note = document.createElement("p");
  note.className = "produced-by";
  note.textContent = lines.join(" ");
  headline.after(expandMarksIn(note));
}

/** A rung's row in one state: what the Technical details ladder says about it. */
function rungStates(root: HTMLElement, rung: string): string[] {
  return (
    root.querySelector<HTMLElement>(`[data-rung="${rung}"]`)?.dataset
      .rungStatus ?? ""
  ).split(" ");
}

type RowState = keyof Counts;

/** A rung as the first screen's three counts have it. */
function rungState(root: HTMLElement, rung: string): RowState | undefined {
  const li = root.querySelector<HTMLElement>(`li[data-rung="${rung}"]`);
  const outcome = li === null ? undefined : rungOutcome(li);
  return outcome === "partial" ? "notChecked" : outcome;
}

/** The one count a witness or judge row is in: its rung and what the row says, the worse of the two. */
function rowState(root: HTMLElement, row: HTMLElement): RowState | undefined {
  const rung = REPORT_TRUST_ROW_RUNG[row.dataset.trustRow ?? ""];
  if (rung === undefined) return undefined;
  const state = row.querySelector<HTMLElement>(".trust-state")?.dataset.state;
  const own = rungState(root, rung);
  if (state === "failed" || own === "failed") return "failed";
  if (state !== "passed" || own === "notChecked") return "notChecked";
  return "passed";
}

/** The first screen's counts over a page with a ladder: the two lines, and the witness and judge each once. */
function lineTotals(root: HTMLElement, lines: CountLines): Counts {
  const totals: Counts = { passed: 0, failed: 0, notChecked: 0 };
  for (const line of [lines.signatures, lines.structure]) {
    totals.passed += line.passed;
    totals.failed += line.failed;
    totals.notChecked += line.partial.length + line.notChecked.length;
  }
  for (const rung of OWN_ROW_RUNGS) {
    const state = rungState(root, rung);
    if (state !== undefined) totals[state] += 1;
  }
  return totals;
}

/** A trust row's own words for its counts. */
function rowCounts(share: Readonly<Counts>, w: Words): HTMLElement | undefined {
  const parts = (["passed", "failed", "notChecked"] as const)
    .filter((key) => share[key] > 0)
    .map(
      (key) =>
        `${String(share[key])} ${w.t(`front.counts.${key === "notChecked" ? "not_checked" : key}`)}`,
    );
  if (parts.length === 0) return undefined;
  const said = document.createElement("span");
  said.className = "trust-counts";
  for (const key of ["passed", "failed", "notChecked"] as const)
    said.dataset[key] = String(share[key]);
  said.textContent = `: ${parts.join(w.t("front.counts.sep"))}`;
  return said;
}

/**
 * Each row of the trust section says its counts (#1457 F5, actionstate#3612): the records row the two lines Technical
 * details shows, and the witness and judge rows their own one check, counted nowhere else.
 */
export function annotateTrustRows(
  root: HTMLElement,
  lines: CountLines,
  w: Words,
): void {
  for (const row of root.querySelectorAll<HTMLElement>(
    '[data-section="trust"] [data-trust-row]',
  )) {
    const label = row.querySelector<HTMLElement>(".trust-label");
    if (label === null) continue;
    if (row.dataset.trustRow === "producer-signatures") {
      const said = document.createElement("span");
      said.className = "trust-count-lines";
      for (const { key, text } of countLineTexts(lines)) {
        const line = document.createElement("span");
        line.dataset.countLine = key;
        line.textContent = text;
        said.append(line);
      }
      label.after(said);
      continue;
    }
    const state = rowState(root, row);
    if (state === undefined) continue;
    const share: Counts = { passed: 0, failed: 0, notChecked: 0 };
    share[state] = 1;
    const said = rowCounts(share, w);
    if (said !== undefined) label.after(said);
  }
}

/**
 * A report page's counts line and its "How you can trust this report" section say one count (hand run 0.36.0, F5): a
 * witness or judge row is counted on the line once, as the row has it, in place of its ladder rung.
 */
export function withTrustRows(
  root: HTMLElement,
  counts: Readonly<Counts>,
  /**
   * The page's own lists where `counts` were read from them: a row with no rung that they already name is counted
   * there, and a passed one not at all. None where the counts are the two lines', which hold no witness or judge row
   * (a parent log's witness has a row and no rung 7).
   */
  listed?: {
    readonly notChecked: readonly string[];
    readonly failed: readonly string[];
  },
): Counts {
  const totals: Counts = { ...counts };
  for (const row of root.querySelectorAll<HTMLElement>(
    '[data-section="trust"] [data-trust-row]',
  )) {
    const state = rowState(root, row);
    if (state === undefined) continue;
    const rung = rungState(
      root,
      REPORT_TRUST_ROW_RUNG[row.dataset.trustRow ?? ""]!,
    );
    const id = row.dataset.trustRow ?? "";
    if (
      rung === undefined &&
      listed !== undefined &&
      (state === "passed" ||
        (state === "notChecked" && listed.notChecked.includes(id)) ||
        (state === "failed" && listed.failed.includes(id)))
    )
      continue;
    if (rung !== undefined) totals[rung] -= 1;
    totals[state] += 1;
  }
  return totals;
}

/**
 * The first screen's three counts (#605): checks that passed, checks that
 * failed, and checks not checked here, meaning the numbered checks that did
 * not run, the ones that hold only against a checkpoint this page could not
 * authenticate (#542: never a pass), and each check the page lists as not
 * checked here. Failed counts the numbered checks and the page's own
 * failures once each.
 */
export function checkCounts(model: CheckedModel): {
  readonly passed: number;
  readonly failed: number;
  readonly notChecked: number;
} {
  const c = countChecks(model);
  return {
    passed: c.passed,
    failed: c.failed + c.pageFailed,
    notChecked:
      c.notRun + c.unanchored.length + notCheckedBeyondNumbered(model).length,
  };
}

/**
 * The one line a closed "How this page was checked" section shows, so what
 * this page did not check stays in view with it folded: how many of the
 * checks passed (or failed), how many records the file carries, and the
 * signatures or other checks this page did not run.
 */
export function checkedSummaryLine(
  verified: boolean,
  model: {
    readonly checks: readonly {
      readonly status: string;
      readonly name?: string;
    }[];
    readonly records: readonly unknown[];
    readonly checkLists: {
      readonly failed: readonly string[];
      readonly notChecked: readonly string[];
    };
    /**
     * The page's own words for the record count (the Outcomes report's, from
     * its wording pack, #640), where the generic "N top-level records" says
     * nothing a report reader can use. Absent: the generic word.
     */
    readonly recordsWord?: string;
    /**
     * Leave the record count out: the first-screen banner of the Outcomes
     * report, where the count is verifier vocabulary a consumer page keeps
     * in its Verify layer (#650).
     */
    readonly omitRecords?: boolean;
    /**
     * Say no count of the numbered checks when none failed: a deal or provider receipt (#1027), whose Checks section is
     * the page's one count. Its numbers count the ten numbered checks, not the section's rows, so a count here would be a
     * second tally that disagrees, and "N of M checks passed" is the refused form (u672 item 1, u332 item 2). A check that
     * holds only against an unauthenticated checkpoint is still said (#542); a failure keeps its count.
     */
    readonly omitCounts?: boolean;
    /** The other side's signatures passed: one more check, passed (actionstate#2566). */
    readonly otherSidePassed?: boolean;
  },
): string {
  const counts = countChecks(model);
  const { failed, unanchored, notRun, pageFailed } = counts;
  const extra = model.otherSidePassed === true ? 1 : 0;
  const total = counts.total + extra;
  const passed = counts.passed + extra;
  // A check that ran but holds only against a checkpoint the page could not
  // authenticate is not a pass (#542): counted apart and named.
  const unanchoredNote =
    unanchored.length > 0
      ? `, ${unanchored.length} hold${unanchored.length === 1 ? "s" : ""} only against a checkpoint this page could not authenticate (${unanchored
          .map((c) => c.name ?? "unnamed check")
          .join(", ")})`
      : "";
  const notRunNote = (notRun > 0 ? `, ${notRun} not run` : "") + unanchoredNote;
  const leads: string[] = [];
  if (failed > 0)
    leads.push(`${failed} of ${total} checks failed${notRunNote}`);
  if (pageFailed > 0)
    leads.push(
      `${pageFailed} ${pageFailed === 1 ? "check" : "checks"} on this page failed`,
    );
  if (failed === 0 && pageFailed === 0 && verified && model.omitCounts === true)
    leads.push(...(unanchoredNote === "" ? [] : [unanchoredNote.slice(2)]));
  else if (failed === 0 && pageFailed === 0)
    leads.push(
      verified
        ? `${passed} of ${total} checks passed${notRunNote}`
        : SUMMARY_NOT_VERIFIED,
    );
  if (failed === 0 && (pageFailed > 0 || !verified)) {
    if (notRun > 0) leads.push(`${notRun} of ${total} checks not run`);
    // A failed page still says which checks hold only against an unauthenticated checkpoint, in the words used elsewhere.
    if (unanchoredNote !== "") leads.push(unanchoredNote.slice(2));
  }
  // "Top-level": the count is the file's own records, each checked and
  // checkpointed on its own. Capsules a record carries inside it (a History's
  // picked deals, say) are not separate records here, and the bare word read
  // as a contradiction beside a module's own count of them (#274).
  const parts = [
    ...leads,
    ...(model.omitRecords === true
      ? []
      : [model.recordsWord ?? topLevelRecordsWord(model.records.length)]),
  ];
  // Only the signature checks that are in the not-checked list are named, each
  // by its own words: a signature check that ran (or failed) is never said to
  // be unchecked, so the summary cannot contradict the lists under it.
  const signatures = model.checkLists.notChecked.flatMap((id) => {
    const words = SIGNATURE_CHECKS.get(id);
    return words === undefined ? [] : [words];
  });
  const others = notCheckedBeyondNumbered(model).length - signatures.length;
  if (signatures.length > 0)
    parts.push(
      `${
        signatures.length === 1
          ? signatures[0]
          : `${signatures.slice(0, -1).join(", ")} and ${signatures.at(-1)}`
      } not checked here`,
    );
  if (others > 0)
    parts.push(
      `${others} other ${others === 1 ? "check" : "checks"} not run here`,
    );
  return parts.join(" · ");
}

/**
 * The counts of the rungs the section draws, so the title and the ladder under it have one source. A rung counts once,
 * by the worst status any record has: failed, else not checked, else passed. A rung with nothing to check is not counted.
 */
/**
 * `withheld` names a rung the verifier did not run for every record: it never
 * counts as passed, whatever the records it did run on say (capsule-viewer#1346).
 */
export function rungCounts(
  section: HTMLElement,
  withheld?: string,
): ReturnType<typeof checkCounts> {
  const counts = { passed: 0, failed: 0, notChecked: 0 };
  for (const rung of section.querySelectorAll<HTMLElement>(
    "[data-technical-details] li[data-rung]",
  )) {
    const states = (rung.dataset.rungStatus ?? "").split(" ");
    if (states.includes("FAIL")) counts.failed++;
    else if (
      (rung.dataset.rung === withheld && states.includes("PASS")) ||
      states.includes("NOT_CHECKED") ||
      states.includes("INCONCLUSIVE")
    )
      counts.notChecked++;
    else if (states.includes("PASS")) counts.passed++;
  }
  return counts;
}

// The pass mark only where nothing failed and nothing went unchecked.
const pageCountsLine = (counts: ReturnType<typeof checkCounts>): string =>
  `${counts.failed === 0 && counts.notChecked === 0 ? "✓ " : ""}${counts.passed} passed · ${counts.failed} failed · ${counts.notChecked} not checked`;

/** The status of a value the page computes and has nothing to compare with. */
const SHOWN = "shown";
const SHOWN_RESULT = "computed here; nothing to compare it with";

/** The status of a check that ran and passed, but only against a checkpoint the page could not authenticate (#542). */
export const UNANCHORED = "unanchored";

/** The ten-check list's words for an unanchored check. */
export const UNANCHORED_RESULT =
  "holds only against a checkpoint this page could not authenticate";

/**
 * The core's ten checks with the two that rest on the checkpoint moved out
 * of "pass" when the core itself found them `checkpoint_unverified`: the
 * core ran them, but they hold only against a checkpoint nobody signed or
 * this page could not authenticate. A failed or withheld check keeps its
 * status.
 */
export function withUnanchoredChecks<
  T extends { readonly name: string; readonly status: string },
>(
  checks: readonly T[],
  verified: {
    readonly intervalCoverage: { readonly findings: readonly string[] };
    readonly perRecordMembership: { readonly findings: readonly string[] };
  },
  /** The bundle's `completeness.closure_depth`: at 0 no linked record is followed, so the closure walk passes trivially. */
  closureDepth?: unknown,
): (Omit<T, "status" | "result"> & {
  readonly status: string;
  readonly result: string;
})[] {
  const claimOf = (name: string) =>
    name === "Interval coverage"
      ? verified.intervalCoverage
      : name === "Per-record membership"
        ? verified.perRecordMembership
        : undefined;
  return checks.map((check) => {
    // The digest is computed and compared with nothing: a value, never a pass (actionstate#3612).
    if (check.name === "Bundle digest" && check.status === "pass")
      return { ...check, status: SHOWN, result: SHOWN_RESULT };
    // The AAC spec: a closure declaration says nothing beyond its stated depth. At depth 0 the walk follows no link, so
    // "Graph closure: pass" is not a check that ran, and no count may say it passed (evidencebook#2502).
    if (
      check.name === "Graph closure" &&
      check.status === "pass" &&
      closureDepth === 0
    )
      return { ...check, status: "withheld", result: NOT_FOLLOWED_RESULT };
    const claim = claimOf(check.name);
    const result = (check as { result?: string }).result ?? "";
    // "pass" before agent-action-capsule 0.21.0; since then the library withholds both checks once their proofs hold, with the
    // same finding. Both ran and rest on a checkpoint nobody signed, so both carry the caveat (#758).
    // A withheld check with any other finding (a producer selection whose interval cannot be checked, say) did not run, and
    // keeps its status.
    const ranOnUnanchored =
      check.status === "pass"
        ? claim?.findings.includes("checkpoint_unverified") === true
        : check.status === "withheld" &&
          claim !== undefined &&
          claim.findings.length > 0 &&
          claim.findings.every((f) => f === "checkpoint_unverified");
    return ranOnUnanchored
      ? { ...check, status: UNANCHORED, result: UNANCHORED_RESULT }
      : { ...check, result };
  });
}

/** Whether the bundle declares `completeness.closure_depth` 0: no linked record is followed. */
export function closureNotFollowed(bundle: unknown): boolean {
  return object(object(bundle).completeness).closure_depth === 0;
}

/** The check lists with the closure check moved from "checked on this page" to "not checked". */
export function moveClosureToNotChecked<
  L extends {
    readonly page: readonly string[];
    readonly notChecked: readonly string[];
  },
>(lists: L): L {
  if (!lists.page.includes("closure")) return lists;
  return {
    ...lists,
    page: lists.page.filter((id) => id !== "closure"),
    notChecked: lists.notChecked.includes("closure")
      ? lists.notChecked
      : [...lists.notChecked, "closure"],
  };
}

/**
 * The not-checked list's entries that are not a numbered check's own ground: a numbered check (the closure walk at depth
 * 0, say) is already counted once as not run, so counting its list entry too would say it twice (evidencebook#2502).
 */
function notCheckedBeyondNumbered(model: CheckedModel): readonly string[] {
  return model.checkLists.notChecked.filter(
    (id) => !NUMBERED_CHECK_GROUND.has(id),
  );
}

/** What the ten checks list says of the closure check at closure_depth 0. */
const NOT_FOLLOWED_RESULT = "not run: no linked record was followed";

/** The summary's lead for a bundle that failed outside every counted check. */
export const SUMMARY_NOT_VERIFIED = "the bundle did not verify";

const NUMBERED_CHECK_GROUND: ReadonlySet<string> = new Set([
  "record-digests",
  "record-rules",
  "closure",
  "range",
  "membership",
]);

const SIGNATURE_CHECKS: ReadonlyMap<string, string> = new Map([
  ["checkpoint-signature", "checkpoint signature"],
  ["producer-signatures", "producer signatures"],
  ["cited-signers", "cited signers' signatures"],
  ["countersignatures", "countersignatures"],
  ["other-side-signatures", "the other side's signatures"],
]);

/**
 * Open `target` if it is a toggle, and every toggle around it: a link into a
 * closed <details> does not open it, and the receipt's check card sits inside
 * Technical details (#549).
 */
function openWithAncestors(target: Element | null): void {
  revealDepth(target);
  for (let at = target; at !== null; at = at.parentElement) {
    if (at.tagName === "DETAILS") (at as HTMLDetailsElement).open = true;
  }
}

/**
 * How much conversation text a case-set copy carries, read from its own
 * claims: none when every claim was judged on withheld text, all when none
 * was, else some (#2416 A). Never from the pack.
 */
function carriedText(result: ResultRoot): "none" | "some" | "all" | undefined {
  // Each statement needs a case record the page can see: a claim with none
  // says nothing, so unknown coverage makes no statement at all.
  const isCase = (c: ResultClaim): boolean =>
    c.evidence.some((ref) => {
      const record = result.records.get(ref.digest);
      return (
        record?.agentInput.state === "disclosed" &&
        (record.agentInput.payload as { record_type?: unknown } | null)
          ?.record_type === "case_bundle"
      );
    });
  const total = result.claims.length;
  // Withheld, or in a case this copy leaves out.
  const left = (c: ResultClaim): boolean =>
    caseTextWithheld(c) || caseNotCarried(c);
  const withheld = result.claims.filter(left).length;
  const carried = result.claims.filter((c) => !left(c) && isCase(c)).length;
  if (total === 0) return undefined;
  if (carried === total) return "all";
  if (withheld === 0) return undefined;
  // No claim the page can see was judged on text this copy carries.
  return carried === 0 ? "none" : "some";
}

/**
 * A case-set page's one navigation (#2416 F): where on the page each of its
 * four parts is, found when the link is used so the parts the module draws
 * later are reached too. Core-held words, like the checked line.
 */
const CASE_SET_NAV: readonly (readonly [string, string])[] = [
  ["Overview", "[data-opening]"],
  ["Conversations", "[data-conversation]"],
  ["Rules", "[data-rule]"],
  ["Evidence", `#${"cv-checked"}`],
];

function caseSetNav(root: HTMLElement): HTMLElement {
  const nav = element("nav");
  nav.className = "cv-nav";
  nav.setAttribute("aria-label", "Report sections");
  for (const [name, selector] of CASE_SET_NAV) {
    const link = element("a", name);
    link.setAttribute("href", "#");
    link.addEventListener("click", (event) => {
      event.preventDefault();
      const target = root.querySelector(selector);
      if (target === null) return;
      openWithAncestors(target);
      target.scrollIntoView({ block: "start" });
    });
    nav.append(link);
  }
  return nav;
}

/**
 * The deal copy's partial-check line points to the receipt's “Check it yourself” section. Where the drawn page has no
 * such section, the line carries the command instead, so the page still shows it (PR #4633 review, finding 4). Run once
 * the whole page is drawn.
 */
function pointDealPartialLine(root: HTMLElement): void {
  const line = root.querySelector<HTMLElement>(".cv-pill[data-deal-partial]");
  // The section is the receipt's check surface, under its title, wherever the host placed it (technicalPartsOf).
  if (line === null || root.querySelector('[data-surface="check"]') !== null)
    return;
  line.textContent = DEAL_PARTIAL_LINE_RUN;
  // Its flag stays with its dashes on a phone (actionstate#4296).
  line.append(allowBreaks(element("code", DEAL_PARTIAL_COMMAND)));
}

/** The folded verification section's heading. */
export const CHECKED_SECTION_TITLE = "How this page was checked";

/** The folded verification section's id, the banner link's target. */
const CHECKED_SECTION_ID = "cv-checked";
/**
 * Numbers a drawn page's or receipt's record fold group. The count is held on
 * the host's document, which every embedded copy of the runtime shares (#1173).
 */
const RECORD_GROUPS = Symbol.for("capsuleviewer.recordGroups");
function nextRecordGroup(doc: Document & { [RECORD_GROUPS]?: number }): number {
  return (doc[RECORD_GROUPS] = (doc[RECORD_GROUPS] ?? 0) + 1);
}

/**
 * Ends a successful draw on `root` (#1166): where another element of the
 * document already has the id of this render's check section, of one of its
 * rungs, or of a deal receipt's jump target (its fixed bar's, actionstate#4599),
 * this one takes the lowest free `-<n>`, and its links follow. What a
 * render nested inside `root` drew is its own. The document is the only state
 * for ids. Two hosts both drawn while detached, or one removed and put back
 * without a redraw, can share an id. Exported for its test.
 */
// The mark of a drawn host is on the element, so each embedded copy of the
// runtime sees the others'.
const DRAWN = Symbol.for("capsuleviewer.drawnHost");
type Host = Element & { [DRAWN]?: true };
export function keepIdsOwn(root: HTMLElement): void {
  (root as Host)[DRAWN] = true;
  const own = (node: Element): boolean => {
    let at: Host | null = node;
    while (at !== null && at[DRAWN] !== true) at = at.parentElement;
    return at === root;
  };
  // Ids and links are compared as strings: a module's id need not be a selector.
  const ids = [...root.ownerDocument.querySelectorAll("[id]")];
  if (!root.isConnected) ids.push(...root.querySelectorAll("[id]"));
  const links = [...root.querySelectorAll("a[href]")].filter(own);
  for (const node of root.querySelectorAll<HTMLElement>(
    "[data-checked], .td-rb[id], [data-technical-details][id], [data-jump-target][id]",
  )) {
    if (!own(node)) continue;
    const old = node.id;
    const taken = (id: string): boolean =>
      ids.some((other) => other !== node && other.id === id);
    if (!taken(old)) continue;
    let n = 2;
    while (taken(`${old}-${n}`)) n++;
    node.id = `${old}-${n}`;
    for (const link of links)
      if (link.getAttribute("href") === `#${old}`)
        link.setAttribute("href", `#${node.id}`);
  }
}

// presentation/v1 is rendered here, in the header only, and nowhere else in
// this module. Only readPresentationBlock's three known fields ever reach
// the DOM -- the chrome rule holds structurally, not by a rendering-site
// convention that a future edit could bypass.
function renderPresentationHeader(
  root: HTMLElement,
  bundle: unknown,
  /**
   * The case-set report's label above the title (capsule-viewer#963): the
   * viewer's own words, from the report's wording pack, never a
   * presentation/v1 field, so it carries no field marker.
   */
  bandLabel?: string,
  /** The title is the page's main heading, and the report draws none of its own (capsule-viewer#868). */
  titleIsHeading = false,
): void {
  const presentation = readPresentationBlock(bundle);
  if (presentation === undefined) return;
  const header = element("header");
  header.dataset.presentation = "header";
  if (bandLabel !== undefined) {
    const label = element("span", bandLabel);
    label.className = "cv-band-label";
    header.append(label);
  }
  if (presentation.logoDataUrl !== undefined) {
    const logo = document.createElement("img");
    logo.src = presentation.logoDataUrl;
    logo.alt = presentation.producerDisplayName ?? "producer logo";
    header.append(logo);
  }
  if (presentation.producerDisplayName !== undefined) {
    const name = element("span", presentation.producerDisplayName);
    name.dataset.presentationField = "producer-display-name";
    header.append(name);
    // The producer's name and the report's title are two things: said apart,
    // never run together (#640).
    if (presentation.title !== undefined) {
      const separator = element("span", " · ");
      separator.dataset.presentationField = "separator";
      header.append(separator);
    }
  }
  if (presentation.title !== undefined) {
    const title = element(titleIsHeading ? "h1" : "strong");
    // A date in the title stays on one line (#1353).
    for (const part of titleParts(presentation.title)) {
      if (!part.date) {
        title.append(part.text);
        continue;
      }
      const date = element("span", part.text);
      date.className = "cv-title-date";
      title.append(date);
    }
    title.dataset.presentationField = "title";
    header.append(title);
  }
  root.append(header);
}

// A signer that matches no record key is never called independent, or another
// party: a key match can only downgrade it, and a countersigner list only names
// its key (the agent-action-capsule#929 ruling; words from capsule-viewer#1482).
function stampText(stamp: CountersignatureStamp, rung: RungStatus): string {
  // The stamps that carry a statement (not-independent, unresolved-signer,
  // resolved) end " · not checked here" exactly when the stamps leave the
  // Countersign rung NOT_CHECKED (record-page.ts countersignRungStatus), never
  // by one stamp alone, and carry nothing under PASS or FAIL. An unverified or
  // hollow stamp says its own words at any rung. A record a countersigned copy
  // covers can still read PASS (#559).
  const qualifier = rung === "NOT_CHECKED" ? " · not checked here" : "";
  switch (stamp.kind) {
    case "none":
      return "Countersigned: none";
    case "unverified":
      return stamp.reason === "no-ed25519"
        ? `a ${stamp.type} countersignature is present; its signature is not checked in this viewer`
        : `a ${stamp.type} countersignature is present; this viewer does not verify that type`;
    case "invalid":
      return "a countersignature is present but failed to verify";
    case "not_independent":
      return `not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's · recomputed ${stamp.statement.recomputedAt}${qualifier}`;
    case "unresolved_signer":
      return `Countersigned by an unlisted key · not tied to any record key in this bundle · recomputed ${stamp.statement.recomputedAt}${qualifier}`;
    case "resolved":
      return `Countersigned by ${stamp.name} · key not tied to any record key in this bundle · recomputed ${stamp.statement.recomputedAt}${qualifier}`;
  }
}

// Each check and result is the signer's statement, listed as the signer gave
// it: never totalled, never presented as this viewer's own finding.
function renderSignerStatement(
  item: HTMLElement,
  signer: string,
  statement: CountersignStatementView,
): void {
  const label = element("p", `${signer}'s statement of what it recomputed:`);
  item.append(label);
  const checks = element("ul");
  checks.dataset.countersignStatement = "checks";
  statement.checks.forEach((check) => {
    const row = element("li", `${check.name}: ${check.result}`);
    row.dataset.checkResult = check.result;
    checks.append(row);
  });
  item.append(checks);
  if (statement.receipt === "unverified") {
    const receipt = element("p", "receipt present, not checked by this viewer");
    receipt.dataset.countersignReceipt = "unverified";
    item.append(receipt);
  }
}

function renderStamps(
  host: HTMLElement,
  stamps: readonly CountersignatureStamp[],
  copy?: CountersignedCopyStamp,
  shared = false,
): void {
  host.append(element("h4", "Countersignatures"));
  const list = element("ul");
  // On a receipt page whose countersigned copy the page checked itself, that
  // copy's line comes first, as the COUNTERSIGNED stamp says it (#518,
  // receipt view-model note section 2, `countersigned`): the shown file's own
  // "none" is then not said, and any countersignature it does carry is still
  // listed below.
  const copyLine =
    copy === undefined ? null : countersignedCopyLine(copy, shared);
  if (copyLine !== null) list.append(copyLine);
  const rung = countersignRungStatus(stamps);
  stamps.forEach((stamp) => {
    if (copyLine !== null && stamp.kind === "none") return;
    const item = element("li");
    item.dataset.stampKind = stamp.kind;
    item.append(element("span", stampText(stamp, rung)));
    if (stamp.kind === "resolved") {
      renderSignerStatement(item, stamp.name, stamp.statement);
    } else if (stamp.kind === "not_independent") {
      renderSignerStatement(item, "This signer", stamp.statement);
    } else if (stamp.kind === "unresolved_signer") {
      renderSignerStatement(item, "The unlisted signer", stamp.statement);
    }
    list.append(item);
  });
  host.append(list);
}

// The countersigned copy's line in the receipt pack's words, its time drawn
// as the stamp draws it, or null when the stamp would not fill from it (a
// time the module does not read as one).
function countersignedCopyLine(
  copy: CountersignedCopyStamp,
  shared = false,
): HTMLElement | null {
  const at = copyStampTime(copy.at);
  if (at === null) return null;
  const item = element("li");
  item.dataset.stampKind = "countersigned-copy";
  if (!copy.independent) item.dataset.countersignerListed = "not";
  const mark = "\u0000";
  // A copy that covers only some records is a partial stamp (#481), worded as such.
  const form = copy.k < copy.n ? "partial_copy" : "filled_copy";
  const [before, ...after] = receiptWord(
    copy.independent
      ? `deal.stamp.countersigned.${form}`
      : `deal.stamp.countersigned.${form}_not_listed`,
    { signer: copy.name, at: mark, k: copy.k, n: copy.n },
  ).split(mark);
  const time = element("span", localTime(at, shared));
  time.dataset.time = at;
  const text = element("span");
  text.append(before ?? "", time, after.join(mark));
  item.append(text);
  return item;
}

function renderReceipts(
  host: HTMLElement,
  receipts: readonly ReceiptEntry[],
): void {
  host.append(element("h4", "Receipts"));
  if (receipts.length === 0) {
    host.append(element("p", "no receipts disclosed"));
    return;
  }
  const list = element("ul");
  receipts.forEach((receipt) => {
    const item = element(
      "li",
      `${receipt.witness} · ${RECEIPT_GRADE_DISPLAY[receipt.grade]} · `,
    );
    item.append(renderTime(receipt.time));
    list.append(item);
  });
  host.append(list);
}

export { parentWitnessLine };

/**
 * *status*, but never "absent" for a file that carries any witness evidence, which the "Checks passed" line says it
 * does not (#3418): a receipt, a checkpoint witness or a witness chain, its own or a composed member's.
 */
export function glyphWitness(
  bundle: unknown,
  status: WitnessStatus,
): WitnessStatus {
  type Bundle = {
    receipts?: unknown;
    checkpoint?: { witnesses?: unknown } | null;
    extensions?: Record<string, unknown> | null;
  };
  const held = (v: unknown): boolean =>
    v !== undefined && v !== null && !(Array.isArray(v) && v.length === 0);
  const carries = (value: unknown): boolean => {
    const b = value as Bundle | null | undefined;
    if (held(b?.receipts) || held(b?.checkpoint?.witnesses)) return true;
    const e = b?.extensions;
    if (e === undefined || e === null) return false;
    if (WITNESS_CHAIN_EXTENSIONS.some((name) => e[name] !== undefined))
      return true;
    const composed = e["composed/v1"] as { members?: unknown } | undefined;
    const members = composed?.members;
    return (
      Array.isArray(members) &&
      members.some((m) => carries((m as { bundle?: unknown } | null)?.bundle))
    );
  };
  return status === "absent" && carries(bundle) ? "not-checked" : status;
}

// The time the witness recorded the parent checkpoint, seconds since the
// epoch, as "2026-11-04 23:22:21 UTC". AAC accepts any integer up to 2^53-1,
// beyond what a Date holds: that is said, never thrown.
export function parentWitnessTime(seconds: number | null): string {
  if (seconds === null) return "time not stated";
  const date = new Date(seconds * 1000);
  if (Number.isNaN(date.getTime()))
    return `time not a valid date (signed as ${seconds} seconds since 1970)`;
  return `recorded ${date
    .toISOString()
    .replace("T", " ")
    .replace(/\.\d+Z$/u, "")} UTC`;
}

function renderParentWitness(
  host: HTMLElement,
  parent: ParentWitnessEntry,
  /** Set inside Technical details: its time form, in UTC or the reader's zone. */
  section?: "shared" | "private",
): void {
  const line = element("p", parentWitnessLine(parent));
  line.dataset.witness = "parent";
  line.dataset.whole = String(parent.whole);
  host.append(line);
  const list = element("ul");
  parent.receipts.forEach((receipt) => {
    const seconds = receipt.registrationTime;
    const at = new Date((seconds ?? NaN) * 1000);
    const item = element("li", `${receipt.witness} \u00b7 `);
    if (section === undefined || Number.isNaN(at.getTime()))
      item.append(parentWitnessTime(seconds));
    else
      item.append("recorded ", sectionTimeNode(at, at.toISOString(), section));
    list.append(item);
  });
  host.append(list);
}

const COVERAGE_LABEL: Readonly<Record<RecordCoverageStatus, string>> =
  Object.freeze({
    checkpointed: "checkpointed",
    uncheckpointed: "Sealed, not yet checkpointed",
    checkpoint_not_checked: "checkpoint not checked here",
    membership_invalid: "membership invalid",
    unverified: "membership unverified",
  });

// One row per supplied record, in bundle order, each with its own standing
// under the checkpoint. When the claim established coverage the count is
// stated in words above the list. When it did not, the line says so and
// names the verifier's reason -- never "0 records uncheckpointed" on a
// bundle whose memberships were never verified -- and when the claim was
// withheld (no checkpoint to stand under) there are no counts by status.
// The records list follows either way: it is where every link to a record
// lands.
function renderCheckpointCoverage(
  host: HTMLElement,
  records: readonly RecordCoverage[],
  uncheckpointed: number,
  coverage: CoverageStatement,
  entries: RecordEntries,
): void {
  host.append(element("h4", "Checkpoint coverage"));
  host.append(coverageLine(records, uncheckpointed, coverage));
  if (coverage.status !== "withheld")
    host.append(renderCoverageStatusCounts(records));
  host.append(renderRecordsList(records, entries));
}

/**
 * The deal section's records table, with the coverage line under it where the column does not say it all: coverage
 * not established, or a record of this log left uncovered.
 */
function coveredRecords(records: HTMLElement, line: HTMLElement): HTMLElement {
  if (line.dataset.count !== "0") records.append(line);
  return records;
}

/** How many records no checkpoint covers, or why coverage is not established. */
function coverageLine(
  records: readonly RecordCoverage[],
  uncheckpointed: number,
  coverage: CoverageStatement,
): HTMLElement {
  if (coverage.status === "established") {
    const count = element(
      "p",
      `${COVERAGE_LABEL.uncheckpointed}: ${uncheckpointed} of ${recordsWord(records.length)} supplied`,
    );
    count.dataset.coverage = "uncheckpointed";
    count.dataset.count = String(uncheckpointed);
    return count;
  }
  const line = element("p", `coverage not established: ${coverage.reason}`);
  line.dataset.coverage = "not-established";
  line.dataset.claim = coverage.status;
  return line;
}

/** The one witness line (#693 step 5): capsulectl's report of the holder's own book's time stamp, said on rung 7. */
function witnessLineOf(
  receipt: ReceiptCore,
  shared: boolean,
): { witnessLine?: NonNullable<PageLadderInput["witnessLine"]> } {
  const book = receipt.bookWitness;
  if (book === undefined) {
    // The verifier gave no answer for the book's witness check: rung 7 says the page did not check, not that none is present.
    if (!witnessCheckWithheld(receipt)) return {};
    return {
      witnessLine: {
        node: element("p", uncheckedWitnessLine(receipt)),
        status: "NOT_CHECKED",
        answer: "withheld",
      },
    };
  }
  return {
    witnessLine: {
      node: bookWitnessLine(book, shared),
      // The holder's own capsulectl checked the stamp on the holder's own book (#790 item 4).
      status:
        book.status === "failed"
          ? "FAIL"
          : book.status === "verified"
            ? "PASS"
            : "NOT_CHECKED",
      answer:
        book.status === "verified"
          ? "pass"
          : book.status === "failed"
            ? "fail"
            : "withheld",
    },
  };
}

/**
 * The deal receipt's Technical details (#693): the v15 section through the shared renderer, from the module's parts
 * (receipt_core.js technicalParts) and the page core's own checks. The module's nodes are moved, never redrawn, so
 * every word keeps the source the module marked it with.
 */
function renderDealTechnicalDetails(
  receipt: ReceiptCore,
  parts: HTMLElement,
  input: PageLadderInput,
  w: Words,
  ladderWords: PageLadderWords,
  core: {
    readonly records: HTMLElement;
    /** The record rows' shared name: one record is open at a time. */
    readonly group: string;
    readonly stamps: readonly CountersignatureStamp[];
    readonly completeness: CompletenessStatement | undefined;
    readonly extensions: readonly PresentationExtensionRow[];
    readonly notices: readonly PresentationRefusalNotice[];
    readonly witness: readonly (readonly [string, HTMLElement])[];
    readonly verifier: HTMLElement;
    readonly independent: string;
    readonly fingerprint: string | undefined;
    readonly shared: boolean;
    readonly failures: (host: HTMLElement) => void;
    /** A v0 receipt's own: the fingerprint and anchor rows its module draws no facts for. */
    readonly anchors: (
      notes: HTMLElement | null,
    ) => (readonly [string, string | Node])[];
    /** A bilateral receipt's carried copies, each listed under section 2. */
    readonly members: readonly MemberRecords[];
  },
): HTMLElement {
  const part = (name: string): HTMLElement | null =>
    parts.querySelector<HTMLElement>(`:scope > [data-td-part="${name}"]`);
  /** A part's content without its own title, which the section's heading says. */
  const content = (name: string): Node[] => {
    const node = part(name);
    if (node === null) return [];
    const title = node.querySelector(":scope > .cv-section__title");
    const out = [...node.childNodes].filter((child) => child !== title);
    node.remove();
    return out;
  };
  const termsHeading =
    part("terms")?.querySelector(":scope > .cv-section__title")?.firstChild ??
    "";
  const recordsPart = part("records");
  const records = dealRecordRows(core.records, recordsPart, core.group);
  recordsPart?.remove();
  const terms = content("terms");
  // Countersignatures, as the stamp above says them (#518), under rung 11; the half's own check lines under rung 9.
  const countersigned = element("div");
  countersigned.dataset.countersignatures = "";
  renderStamps(
    countersigned,
    core.stamps,
    receipt.countersignedCopy,
    core.shared,
  );
  const extra = new Map<number, Node[]>([[11, [countersigned]]]);
  content("verification");
  const half = content("half");
  if (half.length > 0) extra.set(9, half);
  const about: (readonly [string | Node, string | Node])[] = [];
  const aboutNodes = content("about");
  const holder = element("div");
  holder.append(...aboutNodes);
  const facts = holder.querySelector('[data-inventory="facts"]');
  const notes = holder.querySelector<HTMLElement>("[data-td-notes]");
  // A v0 module's own records table and verification block: sections 1 and 2 say them. A carried copy's table goes
  // only when section 2 lists that copy.
  for (const node of holder.querySelectorAll<HTMLElement>(
    "[data-td-records], [data-td-verification]",
  )) {
    const party = node.closest<HTMLElement>("[data-party]")?.dataset.party;
    const member = core.members.find((m) => m.id === party);
    const list = party === undefined ? records.node : member?.records;
    // A table that names a record the file does not carry stays: section 2 has no row for it.
    if (list !== undefined && listsAll(list, node)) node.remove();
  }
  // A v0 module's titled sections stand closed under their own titles, so the section stays short (#693).
  if (facts === null)
    for (const node of notes?.querySelectorAll<HTMLElement>(
      "section.cv-section",
    ) ?? []) {
      const title = node.querySelector(":scope > .cv-section__title");
      if (title === null || node.parentElement?.closest("section.cv-section"))
        continue;
      const fold = document.createElement("details");
      fold.className = "td-term";
      const head = element("summary");
      head.append(title);
      fold.append(head, ...node.childNodes);
      node.append(fold);
    }
  // Fingerprint and what it was checked against first, under the names every page gives them; the deal's own rows
  // (its log, producer and wording pack) follow the shared ones.
  const own: (readonly [string | Node, string | Node])[] = [];
  // The books come first, as v15 has them (#1293); each value is one node, since only the first child is taken.
  const books: (readonly [string | Node, string | Node])[] = [];
  for (const field of facts?.querySelectorAll<HTMLElement>(".cv-rcpt-field") ??
    []) {
    const value = field.querySelector("dd")!.firstChild ?? "";
    const shared = field.dataset.about;
    const label = field.querySelector("dt")!.firstChild ?? "";
    if (field.dataset.aboutBook !== undefined) books.push([label, value]);
    else if (shared === undefined) own.push([label, value]);
    else about.push([w.t(`technical.about.${shared}`), value]);
  }
  about.unshift(...books);
  // Each copy under the name its module gives it ("buyer copy (party-a)"), read before the notes leave the holder.
  const names = new Map(
    core.members.map((m) => [
      m.id,
      holder.querySelector(`[data-party="${m.id}"] .cv-section__title`)
        ?.textContent ?? m.id,
    ]),
  );
  // A v0 module's record roles (a seller copy's offers and legs), in place of the row's kind (#1170). A carried
  // copy's roles name rows of that copy's list only (#1177).
  for (const role of holder.querySelectorAll<HTMLElement>("[data-td-role]")) {
    const party = role.closest<HTMLElement>("[data-party]")?.dataset.party;
    const list =
      party === undefined
        ? records.node
        : core.members.find((m) => m.id === party)?.records;
    const name = list?.querySelector(
      `li[data-capsule-id="${role.dataset.tdRole}"] > details > summary > :first-child`,
    );
    if (name?.firstChild?.nodeType !== Node.TEXT_NODE) continue;
    name.firstChild.replaceWith(...role.childNodes);
  }
  for (const used of holder.querySelectorAll("[data-td-roles]")) used.remove();
  if (facts === null) {
    const anchors = core.anchors(notes);
    // Section 2 counts the carried copies' records too, so the bundle's own count says theirs beside it.
    for (const [, value] of anchors)
      if (value instanceof HTMLElement && value.dataset.anchor === "records")
        value.append(
          ...core.members.map((m) => ` · ${names.get(m.id)}: ${m.count}`),
        );
    about.push(...anchors);
  }
  about.push(
    [
      w.t("technical.about.completeness"),
      w.t("technical.about.completeness.value", {
        depth: core.completeness?.closureDepth ?? "unstated",
        records: core.completeness?.recordsMode ?? "unstated",
        payloads: core.completeness?.payloadsMode ?? "unstated",
        suppressed:
          (core.completeness?.suppressedFields ?? []).join(", ") || "nothing",
      }),
    ],
    ...(core.extensions.length === 0
      ? []
      : ([
          [
            w.t("technical.about.extensions"),
            extensionsValue(core.extensions, core.notices, w),
          ],
        ] as const)),
    ...core.witness,
    [w.t("technical.about.verifier"), core.verifier],
    ...own,
  );
  const closing = element("div");
  // An older deal module (a host's own copy of it) still draws the books as chips; with no book rows they stay (#1293).
  const chips = holder.querySelector('[data-surface="books"]');
  if (chips !== null && books.length === 0) closing.append(chips);
  if (notes !== null) closing.append(notes);
  const failures = element("div");
  core.failures(failures);
  const recheck = [...failures.childNodes, ...content("recheck")];
  // A v0 receipt says where to verify independently in its re-check box (#1170). The section itself ends on no
  // such line (v15, #1210).
  // The library's line starts in lower case and reads as the note under a list; drawn as a sentence in the muted note style (#1316).
  const independent = element("p", startWithCapital(core.independent));
  independent.className = "cv-muted";
  const box =
    facts === null
      ? recheck.find(
          (node): node is HTMLElement =>
            node instanceof HTMLElement && node.dataset.surface === "check",
        )
      : undefined;
  if (box !== undefined) {
    // What the downloaded file's fingerprint should read; no verdict, since the page has none for that command.
    const download = box.querySelector("a[data-proof-download]");
    if (download !== null && core.fingerprint !== undefined) {
      const expected = element(
        "p",
        receiptWord("receipt_page.recheck.expect", {
          // As the deal receipt shortens it (v15).
          fingerprint: `${core.fingerprint.slice(0, 8)}…${core.fingerprint.slice(-4)}`,
        }),
      );
      expected.className = "cv-muted";
      expected.dataset.expect = core.fingerprint;
      download.before(expected);
    }
    box.append(independent);
  }
  const total = core.members.reduce((n, m) => n + m.count, records.count);
  return renderTechnicalDetails(input, w, ladderWords, {
    ladderHeading: w.t("technical.ladder.h"),
    // The ladder reads this file; a copy it carries is verified apart, and its records are only listed (#693).
    ladderLede:
      core.members.length === 0
        ? w.t("technical.ladder.lede")
        : `${w.t("technical.ladder.lede")} ${receiptWord("receipt_page.ladder.outer_only")}`,
    recordsHeading: w.t("technical.records.h"),
    recordsLede: w.p("technical.records.lede", total, { n: total }),
    records: records.node,
    ...(core.members.length === 0
      ? {}
      : {
          recordsExtra: core.members.flatMap((m) => {
            const head = element("h4");
            head.append(names.get(m.id)!);
            return [head, m.records];
          }),
        }),
    ...(terms.length === 0
      ? {}
      : {
          terms: {
            heading:
              typeof termsHeading === "string"
                ? document.createTextNode(termsHeading)
                : termsHeading,
            nodes: terms,
          },
        }),
    aboutHeading: w.t("technical.about.h"),
    aboutNote: w.t("technical.about.bundle"),
    about,
    closing,
    ...(recheck.length === 0 ? {} : { recheckNodes: recheck }),
    rungExtra: extra,
  });
}

/**
 * What a page that is neither a receipt nor a report keeps inside its Technical details (#693), placed as the
 * receipt places them: the countersignature stamps under rung 11, and what failed or was not checked beside the
 * re-check line. `pointIntoChecks`: nothing else outside the folded rows says how to check the file without this
 * page, so the section ends on a line that points at them (#1210). It names no command: the neutral core names
 * none (#532).
 */
function pageTailExtras(
  stamps: readonly CountersignatureStamp[],
  shared: boolean,
  failures: (host: HTMLElement) => void,
  checkpoint: readonly HTMLElement[],
  pointIntoChecks: boolean,
): Pick<TechnicalDetailsSections, "rungExtra" | "recheckNodes" | "closing"> {
  const countersigned = element("div");
  countersigned.dataset.countersignatures = "";
  renderStamps(countersigned, stamps, undefined, shared);
  const listed = element("div");
  failures(listed);
  return {
    rungExtra: new Map<number, Node[]>([
      [5, [...checkpoint]],
      [11, [countersigned]],
    ]),
    ...(listed.childNodes.length === 0
      ? {}
      : { recheckNodes: [...listed.childNodes] }),
    ...(pointIntoChecks ? { closing: ledeLine(CHECK_WITHOUT_PAGE_LINE) } : {}),
  };
}

const CHECK_WITHOUT_PAGE_LINE =
  "To check this file without this page, open the checks above. A check that shows a command can be run with it; one that shows none has no command here yet.";

function ledeLine(text: string): HTMLElement {
  const line = element("p", text);
  line.className = "td-lede";
  return line;
}

/** Section 2 opens one record at a time (v15): the rows share a name, unique per drawn section. */
function oneAtATime(records: HTMLElement, name: string): HTMLElement {
  for (const fold of records.querySelectorAll("details.td-rec"))
    fold.setAttribute("name", name);
  return records;
}

/**
 * The checkpoint checks this page ran, in the core list's words, for rung 5: a page with no SubtleCrypto verifies the
 * checkpoint signature where the rung, which needs strict verification, does not pass. One that holds only against an
 * unauthenticated checkpoint says so (#758).
 */
function checkpointLines(
  lists: VerificationCheckLists,
  checks: readonly { readonly name: string; readonly status: string }[],
): HTMLElement[] {
  const unanchored = unanchoredListIds(checks);
  return lists.page
    .filter((id) =>
      ["range", "membership", "checkpoint-signature"].includes(id),
    )
    .map((id) => {
      // A statement of its own: the core's list words hang under a heading this rung does not draw.
      const line = element("p", REPORT_PAGE_WORDS.t(`rung5.${id}`));
      line.dataset.ranHere = id;
      if (unanchored.has(id)) {
        line.dataset.checkpoint = UNANCHORED;
        line.append(
          " (holds only against a checkpoint this page could not authenticate)",
        );
      }
      return line;
    });
}

/**
 * Section 2 of a deal: the core's record rows (their addresses, and the anatomy built only when a row opens), each
 * named and placed as the module says, in the module's order, with a row for each record only another book holds.
 */
function dealRecordRows(
  records: HTMLElement,
  part: HTMLElement | null,
  group: string,
): { readonly node: HTMLElement; readonly count: number } {
  records.classList.add("td-deal");
  const list = records.querySelector<HTMLElement>('[data-records="coverage"]')!;
  const own = new Map(
    [...list.querySelectorAll<HTMLElement>(":scope > li")].map((li) => [
      li.dataset.capsuleId!,
      li,
    ]),
  );
  const ordered: HTMLElement[] = [];
  for (const line of part?.querySelectorAll<HTMLElement>("[data-td-record]") ??
    []) {
    const id = line.dataset.tdRecord!;
    const cell = (name: string): HTMLElement =>
      line.querySelector<HTMLElement>(`:scope > [data-td-cell="${name}"]`)!;
    let item = own.get(id);
    let fold = item?.querySelector<HTMLDetailsElement>(":scope > details");
    if (item === undefined || !fold) {
      item = element("li");
      item.dataset.capsuleId = id;
      fold = document.createElement("details");
      fold.className = "cv-record td-rec";
      const head = element("summary");
      const cov = element("span", "-");
      cov.className = "td-cov";
      const chev = element("span");
      chev.className = "td-chev";
      head.append(element("span"), cov, chev);
      fold.append(head);
      item.append(fold);
    }
    own.delete(id);
    const head = fold.querySelector("summary")!;
    const cov = head.querySelector(".td-cov")!;
    head.firstElementChild!.replaceWith(cell("name"));
    head.insertBefore(cell("place"), cov);
    // The module's own lines stand in the row; the anatomy is appended after them when the row opens.
    fold.append(cell("body"));
    ordered.push(item);
  }
  // A record the file carries that is no step of the deal (its sealed report) keeps the core's own row.
  for (const item of own.values()) {
    const head = item.querySelector("summary");
    if (head !== null)
      head.insertBefore(element("span"), head.querySelector(".td-cov"));
    ordered.push(item);
  }
  list.replaceChildren(...ordered);
  for (const fold of list.querySelectorAll("details.td-rec"))
    fold.setAttribute("name", group);
  // The module's own header names the record column; the other two columns are the row's place and its coverage.
  const header = part?.querySelector<HTMLElement>(".td-head") ?? element("p");
  // A list with no module part names its own record column.
  if (header.childElementCount === 0)
    header.append(element("span", RECEIPT_CORE.WORDS["deal.col.record"]!));
  header.className = "td-head";
  header.append(
    element("span"),
    element("span", "Checkpoint coverage"),
    element("span"),
  );
  records.prepend(header);
  return { node: records, count: ordered.length };
}

/** Whether `list` has a row for every record a module's records table names (each row's full capsule id). */
function listsAll(list: HTMLElement, table: HTMLElement): boolean {
  const idsIn = (root: HTMLElement): string[] =>
    [...root.querySelectorAll<HTMLElement>("[data-capsule-id]")].map(
      (node) => node.dataset.capsuleId!,
    );
  const listed = new Set(idsIn(list));
  return idsIn(table).every((id) => listed.has(id));
}

/** One carried copy's records, as section 2 lists them. */
interface MemberRecords {
  readonly id: string;
  readonly records: HTMLElement;
  readonly count: number;
}

/**
 * The carried copies of a composed (bilateral) bundle, each verified on its own and listed with its own disclosure
 * and coverage; the page's own checks are never read onto them. A copy that does not verify is not listed.
 */
async function memberRecords(
  context: VerifiedBundleContext,
  words: Words,
  voice: RecordVoice,
  shared: boolean,
  group: string,
): Promise<MemberRecords[]> {
  const composed = object(
    object(object(context.bundle).extensions)["composed/v1"],
  );
  const out: MemberRecords[] = [];
  for (const raw of Array.isArray(composed.members) ? composed.members : []) {
    const { id, bundle } = object(raw);
    if (typeof id !== "string" || bundle === undefined) continue;
    const member = await buildVerifiedBundleContext(
      bundle,
      memberOptions(context.bundle),
    );
    if (!bundleDrawable(member.verification)) continue;
    // A copy made for someone else shows no record time, as its own page would not (#482).
    const hidden =
      shared ||
      ["counterparty", "adjudicator", "audit"].includes(
        String(sealedAudience(member)),
      );
    const model = buildVerificationPageModel(
      bundle,
      member.verification,
      new Set(),
      { stamps: [], citedSigners: false },
    );
    const read = await recordEntries(member, undefined);
    const rows = renderRecordsList(
      model.records,
      {
        verified: true,
        read,
        kind: (capsuleId) =>
          recordKind(
            member.records.find((r) => r.capsule_id === capsuleId),
            read.get(capsuleId),
          ),
        build: (capsuleId, record) => {
          const body = renderRecordEntry(capsuleId, record, hidden, false);
          if (member.recordIndex.has(capsuleId))
            body.append(
              renderRecordPage(
                {
                  context: member,
                  capsuleId,
                  stamps: [],
                  result: undefined,
                  voice,
                  ...(hidden ? { timesWithheld: true } : {}),
                },
                words,
                // The record body above already shows the payload in full.
                { ladder: false, fullPayload: false },
              ),
            );
          return allowBreaks(body);
        },
      },
      "rows",
    );
    const listed = dealRecordRows(
      coveredRecords(
        rows,
        coverageLine(model.records, model.uncheckpointedCount, model.coverage),
      ),
      null,
      group,
    );
    // A copy's rows also follow the receipt carrying it: under its unchecked checkpoint no row reads "checkpointed" (#1398).
    // An earlier form is the carrying file's own: a verified copy keeps "checkpointed" under it (#3710).
    markUncheckedCheckpoint(
      listed.node,
      member,
      checkpointEarlierForm(context),
      true,
      true,
    );
    out.push({ id, records: listed.node, count: listed.count });
  }
  return out;
}

/** What the records list draws each record from (see `recordEntries`). */
interface RecordEntries {
  /** False for a bundle that did not verify: no record content is drawn. */
  readonly verified: boolean;
  /** Each record's reading, by bundle record id; empty when not verified. */
  readonly read: ReadonlyMap<string, CitedRecord>;
  /** Each record's kind, as the record (or its disclosed book header) names it. */
  readonly kind: (capsuleId: string) => string | undefined;
  readonly build: (capsuleId: string, record: CitedRecord) => Node;
  /** A shared copy: Technical details writes its times in UTC. */
  readonly shared?: boolean;
}

// Records in this bundle: one entry per capsule id, each with its own address
// (`record-<capsule id>`, from the id alone, so every packaging of the page
// gives the same one), and, for an evidence-book record, a second address
// under the id of the capsule it carries, so a link by either id lands
// here. An id the bundle repeats is one entry with one address. The address sits
// inside the entry, not on it: a browser following a link opens every
// closed <details> around its target, so the entry itself opens too, with
// no script (and, where script runs, its body is built on that toggle).
// The list is a titled section, not a toggle of its own: it sits inside the
// folded "How this page was checked" card, so a record's own toggle is the
// second level of nesting at most (the receipt page checks, #548). Each
// entry is closed until a link lands on it or the reader opens it; its body
// is built when it opens, or before a static page is written. Other parts of the page link
// here and never draw a record themselves. For a bundle that did not
// verify, the list names each record, its kind and its standing, and draws
// no content.
function renderRecordsList(
  records: readonly RecordCoverage[],
  entries: RecordEntries,
  /** "rows": Technical details' section 2 (a row per record, v15's); "list": the core's list. */
  layout: "list" | "rows" = "list",
): HTMLElement {
  const details = element("section");
  details.dataset.records = "coverage-detail";
  if (layout === "rows") details.className = "td-recs";
  // One entry per capsule id, in first-listed order: a repeated id is one
  // record listed more than once, so it gets one entry, one address and a
  // note of how many times the bundle lists it, with each listing's status.
  const listings = new Map<string, RecordCoverage[]>();
  for (const record of records)
    listings.set(record.capsuleId, [
      ...(listings.get(record.capsuleId) ?? []),
      record,
    ]);
  const count =
    listings.size === records.length
      ? recordsWord(listings.size)
      : `${recordsWord(listings.size)} (${records.length} listings)`;
  const summary = element(
    "h5",
    `Records in this bundle: ${count}, by capsule id`,
  );
  // Technical details names the count in section 2's own line.
  if (layout === "list") details.append(summary);
  if (!entries.verified) {
    const note = element(
      "p",
      "Record content is not shown: this bundle did not verify.",
    );
    note.dataset.records = "not-shown";
    details.append(note);
  }
  const list = element("ul");
  list.dataset.records = "coverage";
  // Addresses in two passes, as AAC's Result reader resolves ids: every
  // record's own id first, then a carried capsule's id only where no record
  // has that id (and only once), so a book record listed before the capsule
  // it carries never takes that capsule's address.
  const owners = new Map<string, string>();
  for (const record of records)
    if (entries.verified && entries.read.has(record.capsuleId))
      if (!owners.has(record.capsuleId))
        owners.set(record.capsuleId, record.capsuleId);
  const own = new Set(records.map((record) => record.capsuleId));
  for (const record of records) {
    const carried = entries.read.get(record.capsuleId)?.carriedCapsuleId;
    if (
      entries.verified &&
      carried !== undefined &&
      !own.has(carried) &&
      !owners.has(carried)
    )
      owners.set(carried, record.capsuleId);
  }
  const used = new Set<string>();
  const address = (id: string, holder: string): HTMLElement | undefined => {
    const name = recordAddress(id);
    if (owners.get(id) !== holder || used.has(name)) return undefined;
    used.add(name);
    const anchor = element("span");
    anchor.className = "cv-record-anchor";
    anchor.id = name;
    return anchor;
  };
  for (const [capsuleId, listed] of listings) {
    const record = listed[0]!;
    const item = element("li");
    item.dataset.capsuleId = capsuleId;
    const kind = entries.kind(capsuleId);
    const status = element("span");
    listed.forEach((one, i) => {
      if (i > 0) status.append(" / ");
      const word = element("span", COVERAGE_LABEL[one.status]);
      word.dataset.recordStatus = one.status;
      word.className = `seal-${one.status}`;
      status.append(word);
    });
    if (listed.length > 1) {
      item.dataset.listed = String(listed.length);
      status.append(` · listed ${listed.length} times in this bundle`);
    }
    // A set's case list is named in words, its type behind them.
    const said =
      kind === "case_set"
        ? `${firstScreenWord("records.case-list.item")} · `
        : "";
    const label = said
      ? `${said}${kind} · ${capsuleId} · `
      : `${capsuleId} · ${kind ?? "kind not stated"} · `;
    const read = entries.read.get(capsuleId);
    if (!entries.verified || read === undefined) {
      item.append(document.createTextNode(label), status);
      list.append(item);
      continue;
    }
    const fold = document.createElement("details");
    fold.className = "cv-record";
    fold.dataset.record = record.capsuleId;
    const head = element("summary");
    if (layout === "rows") {
      // v15's row: what the record is and its short id, its standing under the checkpoint, the chevron.
      fold.classList.add("td-rec");
      status.className = "td-cov";
      const name = element(
        "span",
        entries.kind(capsuleId) ?? "kind not stated",
      );
      // The space before "·" never breaks, so a line breaks only before the id (#1229).
      const dot = element("span", " ·");
      dot.className = "td-dot";
      if (said) name.prepend(said);
      name.append(dot, " ", element("code", shortHex(capsuleId)));
      head.append(name, status, element("span"));
      head.lastElementChild!.className = "td-chev";
    } else {
      head.append(document.createTextNode(label), status);
    }
    fold.append(head);
    const anchors = [record.capsuleId, read.carriedCapsuleId]
      .filter((id): id is string => id !== undefined)
      .map((id) => address(id, record.capsuleId))
      .filter((a): a is HTMLElement => a !== undefined);
    fold.append(...anchors);
    deferBody(fold, () => {
      const body = entries.build(record.capsuleId, read);
      return layout === "rows"
        ? inSectionForm(body, entries.shared === true)
        : body;
    });
    // Where script runs, the body is built after the browser scrolled to
    // the address; bring it back into view once the body is in place.
    fold.addEventListener("toggle", () => {
      const hash = fold.ownerDocument.defaultView?.location?.hash;
      const target = anchors.find((a) => hash === `#${a.id}`);
      if (fold.open && target !== undefined) target.scrollIntoView?.();
    });
    item.append(fold);
    list.append(item);
  }
  details.append(list);
  return details;
}

/**
 * Each record's reading for the records list, from the verifier's resolved
 * context: the Result's reading where a claim reaches the record, otherwise
 * the record's own times, log position, committed digests and disclosed
 * members, and, for an evidence-book record, the capsule it carries,
 * checked as the Result reader checks it (`carriedCapsuleCommitment`,
 * `resolveCarriedInput`).
 */
async function recordEntries(
  context: VerifiedBundleContext,
  result: ResultRoot | undefined,
): Promise<Map<string, CitedRecord>> {
  const read = new Map<string, CitedRecord>();
  for (const record of result?.records.values() ?? []) {
    const id = record.bookRecordId ?? record.capsuleId;
    if (!read.has(id)) read.set(id, record);
  }
  const bundle = object(context.bundle);
  const memberships = context.completeness.memberships;
  const extensions = object(bundle.extensions);
  const payloads = object(extensions[BOOK_PAYLOADS_EXTENSION]);
  const originals = object(extensions[AGENT_INPUT_ORIGINALS_EXTENSION]);
  for (const raw of context.records) {
    const id = raw.capsule_id;
    if (read.has(id)) continue;
    const agentInput = disclosureOf(context, id, "agent_input");
    const header =
      agentInput.state === "disclosed" &&
      object(agentInput.payload).record_type === PUBLISHED_CAPSULE_RECORD_TYPE
        ? agentInput.payload
        : undefined;
    const carried =
      header === undefined
        ? undefined
        : await carriedCapsuleCommitment(header, payloads);
    const carriedInput =
      header === undefined
        ? undefined
        : await resolveCarriedInput(header, payloads, originals);
    const references = Array.isArray(raw.references) ? raw.references : [];
    const agentInputDigest = committedDigest(raw, "agent_input");
    const agentOutputDigest = committedDigest(raw, "agent_output");
    const coordinates = logCoordinates(memberships, id);
    read.set(id, {
      ...recordTimes(raw),
      capsuleId: id,
      agentInput,
      agentOutput: disclosureOf(context, id, "agent_output"),
      ...(agentInputDigest === undefined ? {} : { agentInputDigest }),
      ...(agentOutputDigest === undefined ? {} : { agentOutputDigest }),
      ...(coordinates === undefined ? {} : { logCoordinates: coordinates }),
      ...(carriedInput === undefined ? {} : { carriedInput }),
      ...(carried === undefined
        ? {}
        : {
            carriedCapsuleId: carried.capsuleId,
            carriedInputDigest: carried.inputDigest,
          }),
      cites: references.flatMap((ref) => {
        const r = object(ref);
        return r.citation_purpose === "acted_on" && typeof r.digest === "string"
          ? [r.digest]
          : [];
      }),
    });
  }
  return read;
}

/** A record's kind: its disclosed book header's `record_type`, else its own `action_type`. */
function recordKind(
  raw: unknown,
  read: CitedRecord | undefined,
): string | undefined {
  const header =
    read?.agentInput.state === "disclosed"
      ? object(read.agentInput.payload).record_type
      : undefined;
  if (typeof header === "string") return header;
  const own = object(raw).action_type;
  return typeof own === "string" ? own : undefined;
}

// Counts by seal status -- the line a reader actually needs (how many of
// each) without scrolling a list that is one row per record (500+ rows on a
// real day's book: 50 cases x 9 criteria + 50 cases + 1 Close). The full,
// per-capsule-id list stays available (renderCheckpointCoverage wraps it in
// a collapsed <details>), never removed, just not the first thing rendered.
function renderCoverageStatusCounts(
  records: readonly RecordCoverage[],
): HTMLElement {
  const counts = new Map<RecordCoverageStatus, number>();
  for (const record of records) {
    counts.set(record.status, (counts.get(record.status) ?? 0) + 1);
  }
  const list = element("ul");
  list.dataset.records = "coverage-summary";
  for (const status of Object.keys(COVERAGE_LABEL) as RecordCoverageStatus[]) {
    const count = counts.get(status) ?? 0;
    if (count === 0) continue;
    const item = element(
      "li",
      `${recordsWord(count)} ${COVERAGE_LABEL[status]}`,
    );
    item.dataset.coverageStatus = status;
    item.dataset.count = String(count);
    list.append(item);
  }
  return list;
}

function renderCompletenessStatement(
  host: HTMLElement,
  completeness?: CompletenessStatement,
  /** A check of what the file holds failed: the records statement is said as the maker's claim alone. */
  unconfirmed = false,
): void {
  host.append(element("h4", "Completeness statement"));
  const details = element("dl");
  const claim = unconfirmed
    ? unconfirmedWords(completeness?.recordsMode)
    : undefined;
  if (claim !== undefined) host.append(element("p", claim));
  else {
    appendValue(
      details,
      "closure depth",
      completeness?.closureDepth ?? "unstated",
    );
    appendValue(
      details,
      "records mode",
      completeness?.recordsMode ?? "unstated",
    );
  }
  appendValue(
    details,
    "payloads mode",
    completeness?.payloadsMode ?? "unstated",
  );
  appendValue(
    details,
    "suppressed fields",
    completeness?.suppressedFields ?? [],
  );
  host.append(details);
}

function renderChecks(
  host: HTMLElement,
  checks: readonly {
    readonly name: string;
    readonly status: string;
    readonly result: string;
  }[],
  explain = false,
  oneMore?: string,
): void {
  host.append(element("h4", "The ten checks"));
  // A check outside the ten failed: the list below must not read as all passed (#3924).
  if (oneMore !== undefined) {
    const line = element("p", oneMore);
    line.dataset.checkOneMore = "";
    host.append(line);
  }
  const list = element("ol");
  checks.forEach((check) => {
    const item = element("li");
    item.dataset.checkStatus = check.status;
    item.append(element("strong", check.name));
    item.append(element("span", `: ${check.result}`));
    // What the check tests, in one sentence (#756); a name this page does
    // not know gets none rather than a guess.
    const key = CHECK_DESCRIPTION_KEY[check.name];
    if (explain && key !== undefined) {
      const what = element("span", REPORT_PAGE_WORDS.t(key));
      what.className = "cv-hint";
      what.dataset.checkWhat = "";
      item.append(document.createElement("br"), what);
    }
    list.append(item);
  });
  host.append(list);
}

// One row per extension: id, integrity, semantics. The id is the bundle's
// own member name, set as text only. Integrity and semantics are separate
// cells so "covered" can never read as "understood": an uninterpreted block
// says so in words (EXTENSION_NOT_INTERPRETED). A row whose meaning a refused
// presentation module would have applied says that instead (presentation
// contract section 3.2), and names the module and the reason. A refused
// module with no extension of its own gets one line after the table. Nothing
// is drawn for a bundle with no extensions and no refusal.
function renderExtensions(
  host: HTMLElement,
  rows: readonly PresentationExtensionRow[],
  refusals: readonly PresentationRefusalNotice[],
): void {
  renderExtensionTable(host, rows);
  for (const notice of refusals) {
    const line = element("p", notice.line);
    line.dataset.presentationRefused = notice.id;
    line.dataset.refusal = notice.reason;
    host.append(line);
  }
}

/**
 * "Extensions" in Technical details' "About this file": the blocks the file
 * carries by id, each marked with the integrity and semantics the page read
 * for it (tests and tools read the marks), then the line that says what they
 * are not: covered by the fingerprint, not read by these checks.
 */
/** The "Verified by" line as a marked node: who ran the checks, in the provenance line's words. */
function verifierNode(line: {
  key: string;
  text: string;
  state: string;
}): HTMLElement {
  const node = element("span", line.text);
  node.dataset.prov = line.key;
  node.dataset.state = line.state;
  return node;
}

/**
 * A checkpoint with no transparency-service receipt was witnessed by nobody but the log that produced it, stated in those
 * words; on the holder's own page whose verifier gave no witness answer the page cannot say that, so it says it did not
 * check (hand run of #1444, point 3).
 */
function selfWitnessedLine(receipt: ReceiptCore | undefined): HTMLElement {
  const unchecked = witnessCheckWithheld(receipt);
  const line = element(
    "p",
    unchecked
      ? receipt?.bookWitness?.status === "withheld" &&
        receipt.bookWitness.r1 === true
        ? withheldWitnessLine(receipt.bookWitness, "rung")
        : uncheckedWitnessLine(receipt)
      : "self-witnessed: no transparency-service receipt",
  );
  line.dataset.witness = unchecked ? "not-checked" : "self";
  return line;
}

/**
 * The witnesses of the checkpoint, as one "About this file" row: the receipts the file carries, the parent log
 * that witnessed it, or the plain statement that nobody but the log did (kept from the old verification body).
 */
function witnessRows(
  w: Words,
  model: ReturnType<typeof buildVerificationPageModel>,
  receipt: ReceiptCore | undefined,
  shared: boolean,
): (readonly [string, HTMLElement])[] {
  const book = receipt?.bookWitness;
  const box = element("div");
  if (model.receipts.length > 0) {
    const list = element("ul");
    for (const receipt of model.receipts) {
      const item = element(
        "li",
        `${receipt.witness} · ${RECEIPT_GRADE_DISPLAY[receipt.grade]} · `,
      );
      item.append(renderTime(receipt.time));
      list.append(item);
    }
    box.append(list);
  }
  if (model.parentWitness !== undefined)
    renderParentWitness(
      box,
      model.parentWitness,
      shared ? "shared" : "private",
    );
  if (model.selfWitnessed && book?.status !== "verified")
    box.append(selfWitnessedLine(receipt));
  return box.childElementCount === 0
    ? []
    : [[w.t("technical.about.witness"), inSectionForm(box, shared)]];
}

function extensionsValue(
  rows: readonly PresentationExtensionRow[],
  refusals: readonly PresentationRefusalNotice[],
  w: Words,
): HTMLElement {
  const box = element("div");
  const list = element("ul");
  list.dataset.extensions = "";
  for (const row of rows) {
    const item = element("li");
    item.dataset.extensionId = row.id;
    item.dataset.integrity = row.integrity;
    item.dataset.semantics =
      row.refusal !== undefined
        ? "refused"
        : row.interpreter === undefined
          ? "uninterpreted"
          : "interpreted";
    if (row.interpreter !== undefined)
      item.dataset.interpreter = row.interpreter;
    if (row.refusal !== undefined) {
      item.dataset.refusedModule = row.refusal.id;
      item.dataset.refusal = row.refusal.reason;
    }
    item.append(
      element("code", row.id),
      " · ",
      // row.semantics already says whether the block is covered, in words.
      element("span", row.semantics),
    );
    list.append(item);
  }
  box.append(list);
  for (const notice of refusals) {
    const line = element("p", notice.line);
    line.dataset.presentationRefused = notice.id;
    line.dataset.refusal = notice.reason;
    box.append(line);
  }
  return box;
}

/** On a phone the extension table's sentence goes under its row, not into a narrow column (#3926). */
const DEAL_FAILURE_CSS =
  "@media (max-width:760px){table[data-extensions] thead{display:none}table[data-extensions] tbody,table[data-extensions] tr{display:block}table[data-extensions] td{display:inline-block;padding-right:.6em}table[data-extensions] td:last-child{display:block}}";

/** A constructed sheet, adopted once: the offline page's policy allows no new style element. */
const dealFailureSheets = new WeakSet<CSSStyleSheet>();
function adoptDealFailureStyle(root: HTMLElement): void {
  const view = root.ownerDocument.defaultView;
  if (view === null || view.navigator.userAgent.includes("jsdom")) return;
  // A detached host's root is itself, which adopts nothing: its document does.
  const node = root.getRootNode();
  const at = ("adoptedStyleSheets" in node ? node : root.ownerDocument) as
    | Document
    | ShadowRoot;
  if (at.adoptedStyleSheets.some((s) => dealFailureSheets.has(s))) return;
  const sheet = new view.CSSStyleSheet();
  sheet.replaceSync(DEAL_FAILURE_CSS);
  dealFailureSheets.add(sheet);
  at.adoptedStyleSheets = [...at.adoptedStyleSheets, sheet];
}

function renderExtensionTable(
  host: HTMLElement,
  rows: readonly PresentationExtensionRow[],
): void {
  if (rows.length === 0) return;
  host.append(element("h4", "Extensions"));
  const table = element("table");
  table.dataset.extensions = "";
  const head = element("tr");
  for (const label of ["extension", "integrity", "semantics"])
    head.append(element("th", label));
  const thead = element("thead");
  thead.append(head);
  const body = element("tbody");
  for (const row of rows) {
    const tr = element("tr");
    tr.dataset.extensionId = row.id;
    tr.dataset.integrity = row.integrity;
    tr.dataset.semantics =
      row.refusal !== undefined
        ? "refused"
        : row.interpreter === undefined
          ? "uninterpreted"
          : "interpreted";
    // The interpreter that showed the block, as AAC's renderer wrote it.
    if (row.interpreter !== undefined) tr.dataset.interpreter = row.interpreter;
    if (row.refusal !== undefined) {
      tr.dataset.refusedModule = row.refusal.id;
      tr.dataset.refusal = row.refusal.reason;
    }
    tr.append(
      element("td", row.id),
      element("td", row.integrity),
      element("td", row.semantics),
    );
    body.append(tr);
  }
  table.append(thead, body);
  host.append(table);
}

// A deal copy's standalone report that failed this page's own check
// (#398, #412): one line per failed condition, in Sherlock2's words, in the
// list of what failed on this page.
/** What failed on the page: its own report check's conditions, or capsulectl's reading (verifier-report.ts). */
type PageReportFailure =
  | StandaloneReportFailure
  | "verifier"
  | "half"
  | "verdict"
  | "deal"
  | "countersign"
  | "unbound"
  | "payloads"
  | "book"
  | "other-side-signature";
/** capsulectl's reading, not a check this page ran: never under "Failed on this page" (Sherlock2). */
const REPORTED_BY_CAPSULECTL = "Reported by the verifier";
const isCapsulectlReading = (f: PageReportFailure): boolean =>
  f === "verifier" ||
  f === "half" ||
  f === "verdict" ||
  f === "deal" ||
  f === "countersign";
const STANDALONE_REPORT_FAILED: Readonly<Record<PageReportFailure, string>> = {
  "other-side-signature":
    "The other side's signed agreement in this file did not pass this page's check. If this is your own copy, your records are still in your book: make a new copy from there.",
  verifier:
    "Didn't verify: capsulectl deal verify reported that the deal report carried outside the log did not pass.",
  // The copy's counterparty half, the other side's signed agreement, did not verify (#557): its own line, so the
  // page never says the deal report failed when the agreement did.
  half: "Didn't verify: capsulectl deal verify reported that the other side's signed agreement carried in this copy does not verify.",
  // An x-deal-v0 copy (CV3b): capsulectl's x-deal-v0 entry did not pass, in
  // whatever form the copy carries its report.
  deal: "Didn't verify: capsulectl deal verify reported that this deal's records did not pass.",
  // An x-deal-v0 copy: capsulectl reported a countersignature on this copy
  // that does not verify, which it refuses to show.
  countersign:
    "Didn't verify: capsulectl deal verify reported a countersignature on this file that does not verify.",
  // Filled with the verdict capsulectl reported (standaloneReportLine).
  verdict:
    "Didn't verify: capsulectl deal verify reported this bundle as {verdict}.",
  report:
    "Didn't verify: the deal report carried outside the log is not a report of this deal.",
  second:
    "Didn't verify: this file carries more than one deal report, so the page can't tell which report counts.",
  signer:
    "Didn't verify: the deal report carried outside the log was not signed by the deal's last step.",
  capsule:
    "Didn't verify: the deal report carried outside the log does not match its Capsule.",
  checkpoint:
    "Didn't verify: the deal report carried outside the log was not made at this deal's checkpoint.",
  // A copy without the report its section names, or naming none (actionstate#4165).
  absent: "Didn't verify: this file names a deal report it does not carry.",
  unnamed:
    "The receipt's text is not shown: this copy names no sealed report, so its text could not be checked.",
  // A sale's copy, as `deal verify` reads its threads (actionstate#4259).
  threads:
    "Didn't verify: the sale threads this file carries are not the ones it lists as present.",
  // A carried check report naming another file (#1135).
  unbound:
    "Didn't verify: the check report this page carries does not match this file.",
  // A part of the x-deal-v1 book that is not what its record sealed, or cannot be read (actionstate#4117).
  book: "Didn't verify: this file holds contents that do not match what a step sealed.",
  // Carried payloads that miss their hash (#3799).
  payloads:
    "Didn't verify: this file holds contents that do not match what a step sealed.",
};
/** The one module that draws under a failed banner (#3799). */
const DEAL_RECEIPT = "capsuleviewer.receipt.deal/v1";
const STANDALONE_REPORT_CHECK = "deal-report-";
/** The other side's signatures, checked or not (actionstate#2566). */
// Not one of AAC's ids: the list words it itself.
const OTHER_SIDE_SIGNATURES =
  "other-side-signatures" as VerificationCheckLists["page"][number];
const OTHER_SIDE_LINE =
  "The producer signatures on the other side's records that this file carries.";
/** The page's check that every claim's body can be read; its detail lines name each one that cannot. */
const UNREADABLE_CHECK =
  "unreadable-claims" as VerificationCheckLists["page"][number];
const standaloneReportLine = (
  failure: PageReportFailure,
  verdict: string | undefined,
): string =>
  // A function replacement, so no "$" in the verdict is read as a pattern.
  STANDALONE_REPORT_FAILED[failure].replace(
    "{verdict}",
    () => verdict ?? "not valid",
  );

// The page's own checks in up to three lists (presentation contract section
// 6.1): what ran here and passed, what ran here and failed, and what the
// bundle calls for that this page did not run. A list with no entries is not
// drawn. The not-checked list ends with the neutral pointer to a full
// verifier and, when the host supplied one, its own verifier text (shown as
// text, never markup).
function renderCheckLists(
  host: HTMLElement,
  lists: VerificationCheckLists,
  verifierHint: string | undefined,
  reportFailed: readonly PageReportFailure[] = [],
  verdict?: string,
  reported: readonly ReportedRow[] = [],
  labelHint = false,
  unanchored: ReadonlySet<string> = new Set(),
  receiptPage = false,
  unreadable: readonly string[] = [],
  /** "Checked on this page" lists every check the page ran with its result, the failed ones too (#3987). */
  withResults = false,
): void {
  const failedIds = [
    ...lists.failed,
    ...reportFailed
      .filter((f) => !isCapsulectlReading(f))
      .map((f) => `${STANDALONE_REPORT_CHECK}${f}`),
  ] as readonly string[];
  const groups = [
    ["page", CHECKED_ON_THIS_PAGE, lists.page as readonly string[]],
    ["failed", FAILED_ON_THIS_PAGE, failedIds],
    // A heading names only what the page itself checked: capsulectl's
    // reading has its own, and "Failed on this page" is left out when it is
    // the only reason (Sherlock2, #417).
    [
      "capsulectl",
      REPORTED_BY_CAPSULECTL,
      reportFailed
        .filter(isCapsulectlReading)
        .map((f) => `${STANDALONE_REPORT_CHECK}${f}`) as readonly string[],
    ],
    [
      "not-checked",
      NOT_CHECKED_ON_THIS_PAGE,
      lists.notChecked as readonly string[],
    ],
  ] as const;
  for (const [which, heading, own] of groups) {
    const ids = withResults && which === "page" ? [...own, ...failedIds] : own;
    // capsulectl's own answers on a receipt page (#489) join its group.
    const extra = which === "capsulectl" ? reported : [];
    if (ids.length === 0 && extra.length === 0) continue;
    // A receipt page's checks are said once, in the trust rows on its face
    // and the ladder below (#693 step 5): the list of what passed, and of
    // capsulectl's answers when none failed, would repeat them. What failed
    // or was not checked stays.
    if (receiptPage && which === "page") continue;
    if (
      receiptPage &&
      which === "capsulectl" &&
      ids.length === 0 &&
      !extra.some((row) => row.status === "fail")
    )
      continue;
    host.append(element("h4", heading));
    const list = element("ul");
    list.dataset.checks = which;
    for (const row of extra) {
      const item = row.node();
      item.dataset.check = `capsulectl-${row.name}`;
      item.dataset.checkStatus = row.status;
      list.append(item);
    }
    for (const [index, id] of ids.entries()) {
      // Past the group's own ids, the "page" group repeats the failed ones with their result.
      const state = index < own.length ? which : "failed";
      const words = id.startsWith(STANDALONE_REPORT_CHECK)
        ? standaloneReportLine(
            id.slice(STANDALONE_REPORT_CHECK.length) as PageReportFailure,
            verdict,
          )
        : id === OTHER_SIDE_SIGNATURES
          ? OTHER_SIDE_LINE
          : id === UNREADABLE_CHECK
            ? UNREADABLE_LINE
            : verificationCheckWords(
                id as VerificationCheckLists["page"][number],
                state === "not-checked"
                  ? "notChecked"
                  : (state as "page" | "failed"),
                lists,
              );
      const result =
        !withResults || which !== "page"
          ? ""
          : state === "failed"
            ? "Failed: "
            : unanchored.has(id)
              ? `${startWithCapital(UNANCHORED_RESULT)}: `
              : "Passed: ";
      const item = element("li", `${result}${words}`);
      item.dataset.check = id;
      if (id === UNREADABLE_CHECK) {
        const detail = element("details");
        detail.append(element("summary", "Technical details"));
        for (const line of unreadable) detail.append(element("p", line));
        item.append(detail);
      }
      if (which === "page" && unanchored.has(id))
        item.dataset.checkpoint = UNANCHORED;
      list.append(item);
    }
    host.append(list);
    // A range or membership line whose check passed only against a
    // checkpoint this page could not authenticate is qualified right under
    // the list, in the words the ten checks and the banner use (#758). The
    // lines themselves stay the core text vectors' words.
    const qualified = UNANCHORED_LIST_IDS.filter(([, listId]) =>
      unanchored.has(listId),
    ).map(([name]) => name);
    if (which === "page" && qualified.length > 0) {
      const note = element(
        "p",
        `${qualified.join(" and ")}: ${qualified.length === 1 ? "holds" : "hold"} only against a checkpoint this page could not authenticate.`,
      );
      note.dataset.checks = UNANCHORED;
      host.append(note);
    }
    if (which === "not-checked") {
      const pointer = element("p", FULL_VERIFIER_LINE);
      pointer.dataset.checks = "full-verifier";
      host.append(pointer);
    }
  }
  // The host's own verifier text is how a page names a command that re-checks it without the page (one-viewer.md
  // section 2.2 point 2; the neutral core names none itself, Sherlock2 2026-11-28, #532). It shows whether or not
  // anything is left unchecked: a page that checked everything still says how to re-check it.
  // A contract report draws the hint in its trust section's "Check it yourself" row.
  if (verifierHint !== undefined && verifierHint !== "") {
    const hint = element("pre", verifierHint);
    hint.dataset.verifierHint = "";
    // On a page that is not a receipt the hint sits under its own heading
    // (#600; one-viewer.md section 2.2 point 1): the one line that names the
    // tool, taken from the host's own command, comes before the command. A
    // receipt page's module draws its own "For checkers" section.
    const tool = toolOfHint(verifierHint);
    if (labelHint && tool !== undefined) {
      const checkers = element("section");
      checkers.dataset.section = "for-checkers";
      checkers.append(
        element("h4", FOR_CHECKERS_HEADING),
        element("p", forCheckersToolLine(tool)),
        hint,
      );
      host.append(checkers);
    } else host.append(hint);
  }
  const scope = element("p", CHECKS_SCOPE_LINE);
  scope.dataset.checks = "scope";
  host.append(scope);
}

/**
 * True when every record the file carries is the Result itself or a record
 * one of its claims cites as evidence, which is what the Outcomes summary
 * says the count is (#640). A file with any other record keeps the generic
 * count, so the page never describes a record it cannot place.
 */
function recordsAreReportAndItsEvidence(
  records: readonly { readonly capsuleId: string }[],
  result: ResultRoot | undefined,
): boolean {
  if (result === undefined) return false;
  const cited = new Set<string>([result.capsuleId]);
  for (const claim of result.claims)
    for (const ref of signedEvidence(claim)) cited.add(ref.digest);
  return records.every((r) => cited.has(r.capsuleId));
}

// The viewer-owned verification page: the last page of the rendering, drawn
// entirely from VERIFIED data (the already-computed BundleVerificationResult
// and the countersignature stamp classification), never from bundle-supplied
// markup. It is never labeled a certificate.
//
// `styled` (true only when the outcome-report card rendered above it) draws
// this same page in that card's look: the section takes the card's `.oi`
// scope plus `.oi-vp`, and its content goes inside one `.sec` panel like
// every card section. Content, order and data attributes are identical
// either way, and it stays the last element of the rendering.
//
// `applied` is the set of extension interpreters this rendering ran; an
// extension row says "interpreted by" only for one of them. `refused` is
// every module this runtime refused that matched (page, then section).
async function renderVerificationPage(
  root: HTMLElement,
  context: VerifiedBundleContext,
  styled: boolean,
  applied: ReadonlySet<ExtensionInterpreterId>,
  refused: readonly PresentationRefusal[],
  citedSigners: boolean,
  verifierHint: string | undefined,
  depth: "L0" | "L1" | "L2",
  stamps: readonly CountersignatureStamp[],
  charts: readonly ChartDigest[],
  contract: PageContract,
  l3: { readonly words: Words; readonly voice: RecordVoice } | undefined,
  checkedId: string,
  reportFailed: readonly PageReportFailure[] = [],
  verdict?: string,
  receipt?: ReceiptCore,
  shared = false,
  /** This view's own report pages (#756-#762): the explanations around the checks; never a receipt or contract report. */
  explain = false,
  checkedAt?: Date,
  /**
   * Where the tail is the Technical details section (#693). "report": an Outcomes or EU report (the contract report
   * template), whatever its checks said. "page": any other page that is not a receipt, once its bundle verified and it
   * has a record to draw the ladder over; otherwise it keeps the check lists, so what failed stays said.
   */
  tail?: "report" | "page",
  /** The receipt module refused the file (#1135): no count of checks that passed. */
  moduleRefused = false,
  noScript = false,
  /** The frame of the report's layout (the page's own when no pack named one). */
  reportFrame: FrameTraits = defaultLayout().frame,
  /** The page's own notice, outside the section, names the command that checks the file. */
  noticeNamesCommand = false,
  /** Which layout drew the page, stated under Technical details (design note section 4.5). */
  layoutPlan?: PagePlan,
  /** The other side's signatures where the page counted them; a failed one is `reportFailed`'s. */
  otherSide?: "passed" | "unchecked",
  /** A detail line per claim the page cannot read (#3541): one failed check of the page's. */
  unreadable: readonly string[] = [],
  /** A deal copy that did not verify: its page speaks to the copy's holder (#3983-#3987). */
  refusedDeal = false,
  /** A report's page, drawn by a report module: it offers no command for a record's contents (#4105). */
  reportPage = false,
): Promise<{
  /** The banner's summary line. */
  readonly line: string;
  /** The check counts the first screen shows (#605). */
  readonly counts: ReturnType<typeof checkCounts>;
  /** The page's own checks the counts name, by id, so a row that answers the same check is not counted twice (hand run 0.36.0, F5). */
  readonly onlyNotRun: boolean;
  /** The two counts lines over a ladder's rows (actionstate#3612); none where the scope has no ladder or nothing is counted. */
  readonly linesOf: (scope: ParentNode) => CountLines | undefined;
  readonly listed: {
    readonly notChecked: readonly string[];
    readonly failed: readonly string[];
  };
  /** On a report page, the scope of the checks and what the file does not carry, for under the banner (#757). */
  readonly scope?: HTMLElement;
}> {
  const { bundle, verification: verified } = context;
  // The bundle's own checks passed but its standalone report did not: the
  // page refuses it (#412), and says so wherever it says the bundle verified.
  const passed = bundleDrawable(verified) && reportFailed.length === 0;
  const technical =
    tail === "report" ||
    (tail === "page" &&
      passed &&
      l3 !== undefined &&
      (Array.isArray(object(bundle).records)
        ? (object(bundle).records as unknown[])
        : []
      ).some((r) => context.recordIndex.has(object(r).capsule_id as string)));
  const section = element("section");
  section.dataset.page = "verification";
  let page = section;
  if (styled) {
    section.className = "oi oi-vp";
    page = element("div");
    page.className = "sec";
    section.append(page);
  }
  // A receipt page's checked card is its ladder: the card's own title says
  // what it is, and the digests are in the checkers' part and the ladder
  // (#693 step 5), so no second "Verification" heading and list stand over it.
  if (receipt === undefined && !technical)
    page.append(element("h2", "Verification"));
  // Who ran the checks and when (#756): this page's own code and the
  // verifier it runs, and the time the checks ran when the page has it (a
  // supplied verified context with no time omits it, never the render time).
  if (explain || (tail === "page" && technical)) {
    const by = element("p");
    by.dataset.checkedBy = checkedAt === undefined ? "no-time" : "time";
    if (tail === "page") by.className = "td-lede";
    by.append(
      element("strong", `${REPORT_PAGE_WORDS.t("checked-by.label")}: `),
      `${verifierLine(bundle).text} `,
      checkedAt === undefined
        ? REPORT_PAGE_WORDS.t("checked-by.no-time")
        : REPORT_PAGE_WORDS.t("checked-by.at", {
            // Named UTC on every packaging, like the page's other times
            // (D1, #1640); the raw ISO text it replaces was UTC too.
            at: copyTime(checkedAt, "shared"),
          }),
    );
    page.append(by);
  }
  // The strict result too, so these lists are the ones the banner's line
  // points at (verificationBanner reads the same lists).
  const builtModel = buildVerificationPageModel(bundle, verified, applied, {
    stamps,
    citedSigners,
    ...(context.strict === undefined ? {} : { strict: context.strict }),
  });
  // At closure_depth 0 the closure walk follows no link: the page did not check it, so its lists say so too, beside the
  // ten checks' own row (evidencebook#2502).
  const walked = closureNotFollowed(bundle)
    ? {
        ...builtModel,
        checkLists: moveClosureToNotChecked(builtModel.checkLists),
      }
    : builtModel;
  const closed =
    unreadable.length === 0
      ? walked
      : {
          ...walked,
          checkLists: {
            ...walked.checkLists,
            failed: [...walked.checkLists.failed, UNREADABLE_CHECK],
          },
        };
  // The other side's line stands in the list that says what became of it.
  const listed = otherSide === "passed" ? "page" : "notChecked";
  const model =
    otherSide === undefined
      ? closed
      : {
          ...closed,
          checkLists: {
            ...closed.checkLists,
            [listed]: [...closed.checkLists[listed], OTHER_SIDE_SIGNATURES],
          },
        };

  // AAC's page model carries no presentation refusals: this registry lays
  // its refusal rows over AAC's extension rows (the integrity words from
  // each row's own integrity) and adds a notice for each refused module
  // with no row (presentation contract section 3.2).
  const { bad, of } = await payloadsMismatched(bundle);
  const extensions = presentationExtensionRows(model.extensions, refused).map(
    (row): PresentationExtensionRow =>
      bad > 0 && row.id === "evidencebook/payloads"
        ? {
            ...row,
            integrity: "does not match",
            semantics:
              bad === 1
                ? `1 of ${of} contents here does not match what its step sealed.`
                : `${bad} of ${of} contents here do not match what their steps sealed.`,
          }
        : row,
  );
  const summary = element("dl");
  // On a report page each identifier says what it identifies, without
  // JSON's quote marks (#756); a value that is not there says so plainly.
  const identifier = (
    label: string,
    value: string | number | undefined,
    absent: string,
    hint: string,
  ): void => {
    if (!explain) appendValue(summary, label, value ?? absent);
    else if (value === undefined) {
      summary.append(element("dt", label), element("dd", absent));
    } else appendLabelled(summary, label, value, hint);
  };
  identifier(
    "bundle digest",
    model.bundleDigest,
    "uncomputable",
    "hash.bundle-digest",
  );
  // The overview moves this row by its mark (actionstate#3307).
  summary.lastElementChild?.setAttribute("data-bundle-digest", "");
  identifier(
    "checkpoint root",
    model.checkpointRoot,
    "absent",
    "hash.checkpoint-root",
  );
  // The checkpoint's size is its MMR size in tree nodes (AAC reads
  // `checkpoint.mmr_size`); a report page also gives the entries it holds.
  const entries =
    model.checkpointSize === undefined
      ? undefined
      : mmrLeafCount(model.checkpointSize);
  identifier(
    "checkpoint size",
    explain && model.checkpointSize !== undefined && entries !== undefined
      ? REPORT_PAGE_WORDS.t("checkpoint-size.value", {
          nodes: REPORT_PAGE_WORDS.p(
            "checkpoint-size.nodes",
            model.checkpointSize,
            { n: model.checkpointSize },
          ),
          entries: REPORT_PAGE_WORDS.p("checkpoint-size.entries", entries, {
            n: entries,
          }),
        })
      : model.checkpointSize,
    "absent",
    "hash.checkpoint-size",
  );
  // Each chart spec the page was built with, by the SHA-256 of its JCS, and
  // whether it was drawn (docs/design/chart-spec.md section 1).
  charts.forEach((chart, i) =>
    appendValue(
      summary,
      `chart spec ${i + 1} sha256`,
      chart.refused === undefined
        ? chart.sha256
        : `${chart.sha256} (not drawn: ${chart.refused})`,
    ),
  );
  // The contract the page read requirement tiers from, by its id, version
  // and the SHA-256 of its exact bytes (presentation-builder-v0 section 1).
  if (contract.checked !== undefined) {
    appendValue(
      summary,
      "contract",
      `${contract.checked.id}@${contract.checked.version}`,
    );
    appendValue(summary, "contract sha256", contract.checked.sha256);
  } else if (contract.refused !== undefined)
    appendValue(
      summary,
      "contract sha256",
      `${contract.refused.sha256} (not read: ${contract.refused.reason})`,
    );
  if (receipt === undefined && !technical) page.append(summary);
  const fileIdentifiers = summary.cloneNode(true) as HTMLElement;
  fileIdentifiers.dataset.fileIdentifiers = "";
  // On a page that ends with Technical details it reads as the section's label and value box.
  if (technical) fileIdentifiers.className = "td-foot";
  // A receipt page says a file with no receipt once, in "What this copy
  // carries" (Sherlock2's ruling on #518); a receipt it discloses is listed.
  if (
    !technical &&
    receipt?.parts === undefined &&
    (receipt === undefined || model.receipts.length > 0)
  )
    renderReceipts(page, model.receipts);
  if (
    !technical &&
    receipt?.parts === undefined &&
    model.parentWitness !== undefined
  )
    renderParentWitness(page, model.parentWitness);
  // On a receipt page whose holder's book capsulectl reported witnessed,
  // its line (under the banner, and its row in the check list below) says
  // the file carries no receipt itself, so "self-witnessed" is not said
  // beside it (#489).
  const book = receipt?.bookWitness;
  if (
    !technical &&
    receipt?.parts === undefined &&
    model.selfWitnessed &&
    book?.status !== "verified"
  ) {
    page.append(selfWitnessedLine(receipt));
  }
  // A copy made for someone else shows no record's own time (u239, #482).
  if (receipt?.shared === true) {
    const withheld = element("p", receiptWord("receipt_page.times.withheld"));
    withheld.dataset.times = "withheld";
    page.append(withheld);
  }
  // The content block's own styles: the records list is the core's, inside
  // no module's frame (record-content.ts RECORD_CONTENT_CSS).
  const contentStyle = element("style");
  contentStyle.textContent = RECORD_CONTENT_CSS;
  page.append(contentStyle);
  // The lowest level's own styles (record-page.ts), a stylesheet of its own.
  const recordPageStyle = element("style");
  recordPageStyle.textContent = RECORD_PAGE_CSS;
  page.append(recordPageStyle);
  let result: ResultRoot | undefined;
  try {
    result = passed ? await resultRootOf(context) : undefined;
  } catch {
    result = undefined;
  }
  const read = passed
    ? await recordEntries(context, result)
    : new Map<string, CitedRecord>();
  const rawRecords = new Map<string, unknown>();
  for (const raw of Array.isArray(object(bundle).records)
    ? (object(bundle).records as unknown[])
    : [])
    if (typeof object(raw).capsule_id === "string")
      rawRecords.set(object(raw).capsule_id as string, raw);
  // A receipt page says its checks once, in the check lists below (#489).
  const pageChecks = withUnanchoredChecks(
    model.checks,
    verified,
    closureNotFollowed(bundle) ? 0 : undefined,
  );
  // Technical details says UTC on a copy made for others, and on a page that
  // runs no script, which cannot know the reader's zone (R6). A report is made
  // to send, so its shared copy says named UTC too (Steven D1, evidencebook#1170).
  const utc = shared || receipt?.shared === true || noScript;
  // Technical details says what an envelope and a capsule are once, above its
  // records; each record then shows only its own values (#1281).
  const sayAnatomyOnce =
    technical &&
    l3 !== undefined &&
    passed &&
    model.records.some((r) => context.recordIndex.has(r.capsuleId));
  const listEntries: RecordEntries = {
    verified: passed,
    read,
    kind: (id) => recordKind(rawRecords.get(id), read.get(id)),
    shared: utc,
    build: (id, record) => {
      const body = renderRecordEntry(
        id,
        record,
        receipt?.shared === true,
        explain,
        // A plain record's page only: not a receipt or a report.
        receipt === undefined &&
          result === undefined &&
          !reportPage &&
          tail !== "report" &&
          !moduleRefused,
      );
      // The lowest level: this record's envelope, its capsule JSON and the
      // ladder of proofs, in the entry every link to the record lands on.
      // On a receipt page and in Technical details the ladder is drawn once,
      // for the whole page, so an opened row draws only its own anatomy.
      if (l3 !== undefined && context.recordIndex.has(id))
        body.append(
          renderRecordPage(
            {
              context,
              capsuleId: id,
              stamps,
              result,
              voice: l3.voice,
              ...(receipt?.shared === true ? { timesWithheld: true } : {}),
            },
            l3.words,
            {
              ladder: receipt === undefined && !technical,
              explained: sayAnatomyOnce,
              // The entry's own body already shows the payload in full.
              fullPayload: false,
            },
          ),
        );
      // This view's own pages explain the file's identifiers beside the anatomy, where v15 does not (#756, #693).
      if (explain && technical) body.append(fileIdentifiers.cloneNode(true));
      return allowBreaks(body);
    },
  };
  // The page's one ladder counts each rung over every record the page shows.
  const ladderIds = model.records
    .map((r) => r.capsuleId)
    .filter((id) => context.recordIndex.has(id));
  const ladderWords = {
    lede: (n: number) => receiptWord("receipt_page.ladder.lede", { n }),
    count: (k: number, n: number) =>
      receiptWord(
        n === 1 ? "receipt_page.ladder.count.one" : "receipt_page.ladder.count",
        { k, n },
      ),
    records: (list: string) =>
      receiptWord("receipt_page.ladder.records", { ids: list }),
    inclusionSub: () => receiptWord("receipt_page.ladder.inclusion"),
  };
  if (technical) {
    const tdStyle = element("style");
    tdStyle.textContent = TECHNICAL_DETAILS_REPORT_CSS;
    page.append(tdStyle);
    // An Outcomes or EU report ends with Technical details (#693): the same
    // renderer the receipt's ladder uses, for sections 1, 2 and 4 (3, Terms,
    // is a deal's). A report that fails only for altered nested cases still draws, so its details are kept (#3799).
    const drawsDetails =
      passed ||
      (bundleDrawable(verified) && reportFailed.every((f) => f === "payloads"));
    if (l3 !== undefined && drawsDetails && ladderIds.length > 0) {
      const w = l3.words;
      const check = contract.checked;
      const unread = contract.refused;
      const about: (readonly [string, string | Node])[] = [
        [
          w.t("technical.about.fingerprint"),
          model.bundleDigest ?? "uncomputable",
        ],
        ...checkAnchorRows(bundle, w),
        ...(layoutPlan === undefined ? [] : layoutRow(w, layoutPlan)),
        // The contract the page read requirement tiers from, by its id, version and the SHA-256 of
        // its exact bytes; one it did not read says why.
        ...(check !== undefined
          ? ([
              [
                w.t("technical.about.contract"),
                `${check.id}@${check.version} · ${check.sha256}`,
              ],
            ] as const)
          : unread !== undefined
            ? ([
                [
                  w.t("technical.about.contract"),
                  `${unread.sha256} (not read: ${unread.reason})`,
                ],
              ] as const)
            : []),
        [
          w.t("technical.about.completeness"),
          w.t("technical.about.completeness.value", {
            depth: model.completeness?.closureDepth ?? "unstated",
            records: model.completeness?.recordsMode ?? "unstated",
            payloads: model.completeness?.payloadsMode ?? "unstated",
            suppressed:
              (model.completeness?.suppressedFields ?? []).join(", ") ||
              "nothing",
          }),
        ],
        ...(extensions.length === 0
          ? []
          : ([
              [
                w.t("technical.about.extensions"),
                extensionsValue(
                  extensions,
                  presentationRefusalNotices(refused),
                  w,
                ),
              ],
            ] as const)),
        // Each chart spec the page was built with, by the SHA-256 of its JCS, and whether it was drawn
        // (docs/design/chart-spec.md section 1).
        ...charts.map(
          (chart, i) =>
            [
              w.t("technical.about.chart", { n: i + 1 }),
              chart.refused === undefined
                ? chart.sha256
                : `${chart.sha256} (not drawn: ${chart.refused})`,
            ] as const,
        ),
        ...witnessRows(w, model, receipt, utc),
        // A missing receipt is said, not left to a blank rung (Sherlock2 on #693): the witness row says it for a
        // self-witnessed checkpoint, and this line wherever it draws none.
        ...(tail === "page" &&
        model.receipts.length === 0 &&
        model.parentWitness === undefined &&
        context.strict?.witnesses?.status !== "pass" &&
        !model.selfWitnessed
          ? ([
              [w.t("technical.about.witness"), "no receipts disclosed"],
            ] as const)
          : []),
        // A core page says who ran the checks once, under the title.
        ...(tail === "page"
          ? []
          : [
              [
                w.t("technical.about.verifier"),
                verifierNode(verifierLine(bundle)),
              ] as [string, Node],
            ]),
      ];
      page.append(
        renderTechnicalDetails(
          { context, capsuleIds: ladderIds, stamps, result, voice: l3.voice },
          w,
          ladderWords,
          {
            ladderHeading: w.t("technical.ladder.h"),
            ladderLede: w.t("technical.ladder.lede"),
            recordsHeading: w.t("technical.records.h"),
            // The Outcomes report says what its records are in its own words; every
            // other page keeps the generic count.
            recordsLede:
              styled &&
              reportFrame.recordsSummaryKey !== undefined &&
              recordsAreReportAndItsEvidence(model.records, result)
                ? w.p(reportFrame.recordsSummaryKey, model.records.length, {
                    n: String(model.records.length),
                  })
                : w.p("technical.records.lede", ladderIds.length, {
                    n: ladderIds.length,
                  }),
            ...(sayAnatomyOnce
              ? { recordsNote: anatomyNote(w, l3.voice) }
              : {}),
            records:
              tail === "page"
                ? coveredRecords(
                    oneAtATime(
                      renderRecordsList(model.records, listEntries, "rows"),
                      `${checkedId}-records-${nextRecordGroup(root.ownerDocument)}`,
                    ),
                    coverageLine(
                      model.records,
                      model.uncheckpointedCount,
                      model.coverage,
                    ),
                  )
                : renderRecordsList(model.records, listEntries, "rows"),
            aboutHeading: w.t("technical.about.h"),
            aboutNote: w.t("technical.about.bundle"),
            about,
            // The locked line on what the checkpoint is, and (EU) what a tampered bundle draws (kept from the
            // proofs' "Verification details", #693).
            ...(tail === "page"
              ? pageTailExtras(
                  stamps,
                  shared,
                  (host) =>
                    renderCheckLists(
                      host,
                      model.checkLists,
                      verifierHint,
                      reportFailed,
                      verdict,
                      [],
                      false,
                      explain ? unanchoredListIds(pageChecks) : new Set(),
                      true,
                      unreadable,
                    ),
                  checkpointLines(model.checkLists, pageChecks),
                  // A host's hint is that route when it passes one.
                  !noticeNamesCommand && (verifierHint ?? "").trim() === "",
                )
              : {}),
            // A report's tail lists no checks of its own: what it could not
            // read, and why, is listed here (#3541).
            ...(tail !== "page" && unreadable.length > 0
              ? {
                  unreadableNodes: ((host: HTMLElement) => {
                    renderCheckLists(
                      host,
                      {
                        ...model.checkLists,
                        page: [],
                        failed: [UNREADABLE_CHECK],
                        notChecked: [],
                      },
                      // The command is said once, by the section's own line.
                      undefined,
                      [],
                      undefined,
                      [],
                      false,
                      new Set(),
                      true,
                      unreadable,
                    );
                    return [...host.childNodes];
                  })(element("div")),
                }
              : {}),
            ...(tail === "page" || reportFrame.closingNoteKey === undefined
              ? {}
              : {
                  closing: element("p", w.t(reportFrame.closingNoteKey)),
                }),
            ...(tail === "page" ||
            verifierHint === undefined ||
            verifierHint.trim() === ""
              ? {}
              : {
                  recheck: {
                    label: w.t("technical.recheck"),
                    command: verifierHint,
                  },
                }),
          },
        ),
      );
      for (const drawn of page.querySelectorAll<HTMLElement>(
        "[data-technical-details]",
      ))
        allowBreaks(drawn);
    } else
      renderCheckpointCoverage(
        page,
        model.records,
        model.uncheckpointedCount,
        model.coverage,
        listEntries,
      );
  } else if (
    receipt?.parts !== undefined &&
    l3 !== undefined &&
    passed &&
    ladderIds.length > 0
  ) {
    const tdStyle = element("style");
    tdStyle.textContent = TECHNICAL_DETAILS_REPORT_CSS;
    page.append(tdStyle);
    // Unique per drawn receipt: two on one document never share a group.
    // "records", so no name an earlier runtime drew ("-record-<n>") is taken.
    const group = `${checkedId}-records-${nextRecordGroup(root.ownerDocument)}`;
    const members = await memberRecords(
      context,
      l3.words,
      l3.voice,
      receipt.shared,
      group,
    );
    page.append(
      renderDealTechnicalDetails(
        receipt,
        receipt.parts,
        {
          context,
          capsuleIds: ladderIds,
          stamps,
          countersignedCopy: receipt.countersignedCopy,
          result,
          voice: l3.voice,
          ...witnessLineOf(receipt, shared),
        },
        l3.words,
        ladderWords,
        {
          records: coveredRecords(
            renderRecordsList(model.records, listEntries, "rows"),
            coverageLine(
              model.records,
              model.uncheckpointedCount,
              model.coverage,
            ),
          ),
          group,
          members,
          anchors: (notes) => {
            const own = notes?.querySelector(
              ":scope > p > [data-bundle-digest]",
            );
            const line = own?.parentElement;
            const value = own ?? model.bundleDigest ?? "uncomputable";
            line?.remove();
            return [
              [l3.words.t("technical.about.fingerprint"), value],
              ...checkAnchorRows(bundle, l3.words),
            ];
          },
          stamps,
          completeness: model.completeness,
          extensions,
          notices: presentationRefusalNotices(refused),
          witness: witnessRows(l3.words, model, receipt, utc),
          verifier: verifierNode(verifierLine(bundle)),
          independent: model.verifyIndependentlyLine,
          fingerprint: model.bundleDigest,
          shared,
          // What failed or was not checked stays listed (#693 step 5).
          failures: (host) =>
            renderCheckLists(
              host,
              model.checkLists,
              verifierHint,
              reportFailed,
              verdict,
              reportedRows(receipt, model.checkLists, shared),
              false,
              new Set(),
              true,
              unreadable,
            ),
        },
      ),
    );
  } else {
    renderCheckpointCoverage(
      page,
      model.records,
      model.uncheckpointedCount,
      model.coverage,
      listEntries,
    );
    // A receipt page's one ladder, over every record it shows (#489).
    if (receipt !== undefined && l3 !== undefined && passed) {
      if (ladderIds.length > 0) {
        // The rows are the report's (#693), so they carry its stylesheet.
        const tdStyle = element("style");
        tdStyle.textContent = TECHNICAL_DETAILS_REPORT_CSS;
        page.append(tdStyle);
        page.append(
          renderLadderRows(
            {
              context,
              capsuleIds: ladderIds,
              stamps,
              countersignedCopy: receipt.countersignedCopy,
              result,
              voice: l3.voice,
              ...witnessLineOf(receipt, shared),
            },
            l3.words,
            ladderWords,
            {
              title: l3.words.t("record.ladder.title"),
              open: receipt.inline !== true,
            },
          ),
        );
      }
    }
    renderStamps(page, stamps, receipt?.countersignedCopy, shared);
    renderCompletenessStatement(
      page,
      model.completeness,
      // The maker's claim is not repeated as a value where a check that would bear it out failed (#3983).
      refusedDeal &&
        ["closure", "range", "membership"].some((id) =>
          (model.checkLists.failed as readonly string[]).includes(id),
        ),
    );
    if (receipt === undefined)
      renderChecks(
        page,
        pageChecks,
        explain,
        reportFailed.includes("half")
          ? "One more check failed: the other side's signed agreement does not verify."
          : undefined,
      );
    renderExtensions(page, extensions, presentationRefusalNotices(refused));
    renderCheckLists(
      page,
      model.checkLists,
      verifierHint,
      reportFailed,
      verdict,
      receipt === undefined
        ? []
        : reportedRows(receipt, model.checkLists, shared),
      receipt === undefined,
      explain || refusedDeal ? unanchoredListIds(pageChecks) : new Set(),
      receipt !== undefined,
      unreadable,
      refusedDeal,
    );
    const independentLine = element(
      "p",
      startWithCapital(model.verifyIndependentlyLine),
    );
    independentLine.className = "cv-muted";
    page.append(independentLine);
    if (receipt === undefined)
      layoutCheckedOverview(page, {
        digest: model.bundleDigest,
        command: verifierHint,
        covered: NUMBERED_CHECK_GROUND,
        pageFailed: countChecks({
          ...model,
          checks: pageChecks,
          checkLists: {
            ...model.checkLists,
            failed: [
              ...model.checkLists.failed,
              ...reportFailed
                .filter((f) => !isCapsulectlReading(f))
                .map((f) => `${STANDALONE_REPORT_CHECK}${f}`),
            ],
          },
        }).pageFailed,
      });
  }
  // Folded into one section, closed for a bundle that verified; its summary
  // line keeps the counts and what was not checked in view.
  // The deal receipt's v15 section needs no title of its own over it: Technical details is the disclosure around it.
  const dealSection =
    section.querySelector("[data-technical-details]") !== null;
  // On a receipt whose module left a slot for it (`receipt.inline`) the card is a plain
  // section inside Technical details, which is the one disclosure around it: a toggle of
  // its own would be a third level (#548, #549).
  const inline = receipt?.inline === true;
  const folded = document.createElement(inline ? "section" : "details");
  // A receipt page's checked section is a card (#489; its rules are in
  // RECORD_PAGE_CSS, which every verification section carries).
  folded.className =
    receipt === undefined ? "cv-checked" : "cv-checked cv-checked--card";
  folded.id = checkedId;
  folded.dataset.checked = "";
  // Open when the bundle did not verify, and at depth L2, where everything
  // is open (presentation contract section 9.1).
  if (!inline) (folded as HTMLDetailsElement).open = !passed || depth === "L2";
  const summaryModel = {
    ...model,
    // The Outcomes report says what its records are in its own words; every
    // other page keeps the generic count.
    ...(styled &&
    l3 !== undefined &&
    reportFrame.recordsSummaryKey !== undefined &&
    recordsAreReportAndItsEvidence(model.records, result)
      ? {
          recordsWord: l3.words.p(
            reportFrame.recordsSummaryKey,
            model.records.length,
            { n: String(model.records.length) },
          ),
        }
      : {}),
    ...(moduleRefused ? { omitCounts: true } : {}),
    ...(refusedDeal
      ? { recordsWord: dealRecordsWord(bundle, model.records.length) }
      : {}),
    checks: pageChecks,
    checkLists: {
      ...model.checkLists,
      // capsulectl's reading is not a check on this page: never counted as one.
      failed: [
        ...model.checkLists.failed,
        ...reportFailed
          .filter((f) => !isCapsulectlReading(f))
          .map((f) => `${STANDALONE_REPORT_CHECK}${f}`),
      ],
    },
  };
  // A count-free receipt that drew its Checks section says no count of the numbered checks here either (#1027).
  const countFree =
    receipt?.countFreeBanner === true && receipt.checksDrawn === true;
  // A page with no count strip says its counts by themselves, never "N of M" (Sherlock2 on #693, u672 item 1).
  // The verifier withholds the producer signatures where none is claimed, and
  // the banner says that check was not run: the summary model's list takes it
  // once, so every count agrees (capsule-viewer#1346).
  const signaturesWithheld =
    context.strict?.claims.some(
      (c) => c.name === "signatures" && c.status === "withheld",
    ) === true;
  // Only where the other counts would say nothing was left unchecked, under a
  // banner saying something was.
  const unlisted =
    signaturesWithheld &&
    context.strict?.verdict === "INCOMPLETE" &&
    checkCounts(summaryModel).notChecked === 0;
  const counted = unlisted
    ? {
        ...summaryModel,
        checkLists: {
          ...summaryModel.checkLists,
          notChecked: [
            ...summaryModel.checkLists.notChecked,
            "producer-signatures",
          ],
        },
      }
    : summaryModel;
  // Rung 3 is the producer signatures'.
  const rungs =
    tail === "page" && technical && !moduleRefused
      ? rungCounts(section, signaturesWithheld ? "3" : undefined)
      : undefined;
  // The overview counts that rung as this line does (actionstate#3307).
  if (signaturesWithheld)
    section
      .querySelector<HTMLElement>('[data-technical-details] li[data-rung="3"]')
      ?.setAttribute("data-withheld", "");
  // The same repair for the ladder's count: unsigned records leave rung 3
  // with nothing to count.
  const pageCounts =
    rungs !== undefined &&
    signaturesWithheld &&
    context.strict?.verdict === "INCOMPLETE" &&
    rungs.notChecked === 0
      ? { ...rungs, notChecked: 1 }
      : rungs;
  const linesOf = (scope: ParentNode): CountLines | undefined => {
    const drawn = [
      ...scope.querySelectorAll<HTMLElement>(
        "[data-technical-details] li[data-rung]",
      ),
    ].filter((li) => li.querySelector("[data-rung-reported]") === null);
    if (drawn.length === 0 || moduleRefused) return undefined;
    const lines = countLines(drawn, pageChecks, {
      otherSide,
      pageFailed: countChecks(counted).pageFailedIds,
    });
    // A withheld signature where rung 3 has nothing to count is still a check not made (capsule-viewer#1346).
    const rung3 = drawn.find((li) => li.dataset.rung === "3");
    if (
      signaturesWithheld &&
      context.strict?.verdict === "INCOMPLETE" &&
      (rung3 === undefined || rungOutcome(rung3) === undefined)
    )
      lines.signatures.notChecked.push("producer signatures");
    return lines;
  };
  // Neither count knows the other side's records: they are one more check,
  // which `checkCounts` already has where the list says it was not run.
  const shownCounts = () => {
    const lines = linesOf(section);
    if (lines !== undefined) return lineTotals(section, lines);
    const counts = pageCounts ?? checkCounts(counted);
    if (otherSide === "passed") return { ...counts, passed: counts.passed + 1 };
    if (otherSide === "unchecked" && pageCounts !== undefined)
      return { ...counts, notChecked: counts.notChecked + 1 };
    return counts;
  };
  // Whether every check counted as not checked is one that did not run: not a
  // rung that ran and could not decide, nor one that holds only against a
  // checkpoint this page could not authenticate (#2995 B).
  // Technical details gives no reason for a named check on how the records are built, so the page says none is given there.
  const onlyNotRun =
    (linesOf(section)?.structure.notChecked.length ?? 0) === 0 &&
    countChecks(counted).unanchored.length === 0 &&
    (pageCounts === undefined ||
      (!signaturesWithheld &&
        section.querySelector(
          "[data-technical-details] li[data-rung-status~=INCONCLUSIVE]",
        ) === null));
  const countedLists = () => ({
    notChecked: counted.checkLists.notChecked,
    failed: counted.checkLists.failed,
  });
  const summarized = {
    ...counted,
    otherSidePassed: otherSide === "passed",
  };
  const line =
    pageCounts !== undefined ||
    (tail === "report" && linesOf(section) !== undefined)
      ? pageCountsLine(shownCounts())
      : checkedSummaryLine(passed, {
          ...summarized,
          ...(countFree ? { omitCounts: true } : {}),
        });
  const heading = element(inline ? "h4" : "summary");
  // A count-free receipt whose section is a toggle of its own (the provider's, which leaves no slot in Technical
  // details) keeps the count off the closed toggle, which a reader sees beside the Checks section's own count (#1027):
  // the count opens with the section, as its first line.
  const countInside = countFree && !inline;
  // An Outcomes or EU report's toggle is "Technical details", with no count: the strip above has the counts (#693).
  heading.append(
    element(
      "strong",
      technical && l3 !== undefined
        ? l3.words.t("technical.title")
        : CHECKED_SECTION_TITLE,
    ),
  );
  // The verifier's own details line, its finding tokens included, which the count-free banner says in words: kept here,
  // where checkers read the page's checks.
  const verifierDetail =
    receipt?.countFreeBanner === true &&
    receipt.bannerDetail !== undefined &&
    plainBannerDetail(receipt.bannerDetail) !== receipt.bannerDetail
      ? receipt.bannerDetail
      : undefined;
  if (verifierDetail !== undefined) {
    // The reader gets words; the verifier's own line, tokens included, stays on the attribute for checkers.
    const said = element(
      "p",
      plainBannerDetail(
        receipt?.bookWitness?.status === "verified"
          ? scopedWitnessDetail(verifierDetail)
          : witnessCheckWithheld(receipt)
            ? verifierDetail.replace(AAC_NO_WITNESS_SENTENCE, "").trim()
            : verifierDetail,
      ),
    );
    said.dataset.checkedDetail = verifierDetail;
    // On a v0 receipt it is a line of section 1, under its heading (#1170).
    const first =
      receipt?.dealV1 === true
        ? null
        : section.querySelector("[data-technical-details] > .td-h");
    if (first !== null) first.after(said);
    else section.prepend(said);
  }
  // A page with no count strip above it keeps the counts on its closed title (Sherlock2 on #693).
  if (
    (technical && tail === "report" && l3 !== undefined) ||
    (dealSection && inline)
  ) {
    // no count beside the title
  } else if (!countInside)
    heading.append(document.createTextNode(` · ${line}`));
  else {
    const opened = element("p", line);
    opened.dataset.checkedLine = "";
    section.prepend(opened);
  }
  if (dealSection && inline && !technical) folded.append(section);
  else folded.append(heading, section);
  root.append(folded);
  // The banner repeats this line on the first screen. The Outcomes report's
  // first screen keeps only its scope line: the record count stays here, in
  // the Verify layer (#650).
  // A deal or provider receipt's first screen carries no count at all (#682, #1027): its Checks section counts what ran, by
  // who ran it; a number here would be a second count that the section does not show. The section's own line keeps the
  // full count.
  if (receipt?.countFreeBanner === true)
    return {
      line: "",
      counts: shownCounts(),
      listed: countedLists(),
      onlyNotRun,
      linesOf,
    };
  return {
    // Where the withheld signature is counted, the banner says the same three
    // figures as the Checks line, never "10 of 10" beside "1 not checked".
    line: unlisted
      ? pageCountsLine(shownCounts())
      : styled && pageCounts === undefined
        ? checkedSummaryLine(passed, { ...summarized, omitRecords: true })
        : line,
    counts: shownCounts(),
    listed: countedLists(),
    onlyNotRun,
    linesOf,
    ...(explain && passed
      ? {
          scope: reportScope(
            model.checkLists,
            model.receipts.length > 0 || model.parentWitness !== undefined,
            stamps,
            // A page with the ladder under it does not count the checks as ten.
            pageCounts !== undefined ? "scope.checks.ladder" : "scope.checks",
            producerSignaturesPartial(context, model.records.length),
          ),
        }
      : {}),
  };
}

/**
 * Whether the verifier left the producer signature of some records unchecked or unclaimed, but not of every record: the
 * records it checked are not among the findings of the "signatures" claim (producer_signature_unchecked / _unclaimed).
 */
function producerSignaturesPartial(
  context: VerifiedBundleContext,
  records: number,
): boolean {
  const claim = context.strict?.claims.find((c) => c.name === "signatures");
  if (claim === undefined) return false;
  const left = new Set(
    claim.findings
      .filter(
        (f) =>
          f.startsWith("producer_signature_unchecked:") ||
          f.startsWith("producer_signature_unclaimed:"),
      )
      .map((f) => f.slice(f.indexOf(":") + 1)),
  );
  return left.size > 0 && left.size < records;
}

/**
 * Under a report page's banner (#757): what the checks cover, what
 * "passed" means, and what this file does not carry, each from this page's
 * own check lists and classified stamps. It says what the file carries and
 * what this page verified, never that nobody reviewed the report elsewhere
 * (plan review, finding 1).
 */
function reportScope(
  lists: VerificationCheckLists,
  carriesWitness: boolean,
  stamps: readonly CountersignatureStamp[],
  checksKey: "scope.checks" | "scope.checks.ladder",
  signaturesPartial = false,
): HTMLElement {
  const W = REPORT_PAGE_WORDS;
  const ran = (id: string): boolean =>
    (lists.page as readonly string[]).includes(id);
  const listed = (id: string): boolean =>
    ran(id) ||
    (lists.failed as readonly string[]).includes(id) ||
    (lists.notChecked as readonly string[]).includes(id);
  const scope = element("section");
  scope.className = "cv-report-scope";
  scope.dataset.reportScope = "";
  if (carriesWitness) scope.dataset.witnessCarried = "";
  for (const key of [checksKey, "scope.passed"] as const) {
    const line = element("p", W.t(key));
    line.dataset.scope = key === "scope.passed" ? "passed" : "checks";
    scope.append(line);
  }
  const missing: string[] = [];
  // A witness this page verified, over the checkpoint itself or through a
  // parent log, is said by the verification section; only a missing or
  // unverified one is listed here.
  if (ran("witness-receipts") || ran("parent-log-witness")) {
    // witnessed, and verified here
  } else if (
    carriesWitness ||
    listed("witness-receipts") ||
    listed("parent-log-witness")
  )
    missing.push("not-shown.witness.unchecked");
  else missing.push("not-shown.witness.none");
  const present = stamps.filter((stamp) => stamp.kind !== "none");
  if (present.length === 0) missing.push("not-shown.countersign.none");
  else if (
    present.every(
      (stamp) => stamp.kind === "unverified" || stamp.kind === "invalid",
    )
  )
    missing.push("not-shown.countersign.unverified");
  // Absent from every list says only that this page checked none: AAC lists
  // a signature from a record's own field or the strict claim, so absence is
  // no proof that no record is signed.
  // Where only some records' signatures were left unchecked, the banner names how many of how many: "no record's" would
  // say the others were not checked either (#1066 iOS: 1 of 3).
  if (!ran("producer-signatures") && !signaturesPartial)
    missing.push("not-shown.signature.unchecked");
  if (missing.length > 0) {
    scope.append(element("h2", W.t("not-shown.title")));
    const list = element("ul");
    list.dataset.notShown = "";
    for (const key of missing) {
      const item = element("li", W.t(key));
      item.dataset.notShown = key.slice("not-shown.".length);
      list.append(item);
    }
    scope.append(list);
  }
  return scope;
}

/** The two checks that can hold only against an unauthenticated checkpoint, by their name and their check-list id. */
const UNANCHORED_LIST_IDS: readonly (readonly [string, string])[] = [
  ["Interval coverage", "range"],
  ["Per-record membership", "membership"],
];

/**
 * The number of leaves (log entries) in a Merkle Mountain Range of `size`
 * nodes: the sum of its peaks' leaves, each peak a perfect tree of
 * 2^h - 1 nodes taken largest first. Undefined for a size no MMR has.
 */
export function mmrLeafCount(size: number): number | undefined {
  if (!Number.isSafeInteger(size) || size < 0) return undefined;
  let left = size;
  let leaves = 0;
  let peak = 1;
  while (peak * 2 + 1 <= left) peak = peak * 2 + 1;
  for (; peak >= 1; peak = (peak - 1) / 2)
    if (peak <= left) {
      left -= peak;
      leaves += (peak + 1) / 2;
    }
  return left === 0 ? leaves : undefined;
}

/** The check-list ids of the range and membership checks that hold only against an unauthenticated checkpoint (#758). */
function unanchoredListIds(
  checks: readonly { readonly name: string; readonly status: string }[],
): ReadonlySet<string> {
  const ids = new Map(UNANCHORED_LIST_IDS);
  return new Set(
    checks.flatMap((check) => {
      const id = ids.get(check.name);
      return id !== undefined && check.status === UNANCHORED ? [id] : [];
    }),
  );
}

/**
 * The requirement rows a module marked as having Not met results
 * (`markNotMetRow`), as the links the first screen's counts carry: each gets
 * an id of this render's (a render nested in another keeps its own), and a
 * click opens every toggle around the row, as the banner's link does.
 */
async function notMetRowLinks(
  root: HTMLElement,
  base: string,
  result: ResultRoot,
): Promise<FailedRowLink[]> {
  const doc = root.ownerDocument;
  // The claims the counts speak of: the strip's own not_met figure's claims.
  const eligible = new Set(notMetClaimIds(result));
  const judged = judgedCounted(result);
  // How many of `ids`' judged verdicts a mock, or another stand-in, judged.
  const placeholders = async (ids: ReadonlySet<string>) => {
    const { pins } = await tallyJudges(
      result.records,
      judged.filter((claim) => ids.has(claim.id)),
    );
    const { mock, standIn } = splitJudgePins(pins);
    return { mock, standIn };
  };
  const rows = [
    ...root.querySelectorAll<HTMLElement>(`[${NOT_MET_ROW_ATTRIBUTE}]`),
  ].map(async (row, at): Promise<FailedRowLink[]> => {
    const claims = (
      JSON.parse(row.dataset.notMetClaims ?? "[]") as NotMetClaimMark[]
    ).filter((mark) => eligible.has(mark.id));
    // A row whose not_met results are none of the strip's claims (a
    // calibration check) has nothing to link to.
    if (claims.length === 0) return [];
    // Unique in the document: a second report mounted beside this one keeps
    // its own ids, so its links reach its own rows.
    if (row.id === "") {
      let id = `${base}-notmet-${at + 1}`;
      for (let n = 2; doc.getElementById(id) !== null; n++)
        id = `${base}-notmet-${at + 1}-${n}`;
      row.id = id;
    }
    const first = claims[0]!;
    const placeholder = await placeholders(new Set(claims.map((c) => c.id)));
    return [
      {
        text: row.dataset.rowName ?? row.id,
        id: row.id,
        count: claims.length,
        ...placeholder,
        // The row opens with its not_met claims visible and focus lands on
        // the first (6.2, #769): the row's own toggle builds its body, every
        // case card in it that holds one of the row's not_met claims opens
        // (#963: a card folds), and a task later the first claim takes
        // focus, in the clicked row's own card before any other copy.
        open: () => {
          openWithAncestors(row);
          // A table row's own toggle builds the body its claims are in.
          const own =
            row.localName === "details"
              ? (row as HTMLDetailsElement)
              : row.querySelector<HTMLDetailsElement>("details");
          openWithAncestors(own);
          const caseIds = claims.flatMap((c) =>
            c.caseId === undefined ? [] : [c.caseId],
          );
          const cards =
            own === null
              ? caseIds.flatMap((id) => {
                  revealCase(doc, id);
                  return [];
                })
              : openCasesIn(own, caseIds);
          const land = (): void => {
            const find = (): HTMLElement | undefined => {
              const inCard =
                first.caseId === undefined
                  ? undefined
                  : (cards.find((c) => c.dataset.case === first.caseId) ??
                    doc.getElementById(caseAddress(first.caseId)));
              return [inCard ?? null, row, root]
                .flatMap((from) =>
                  from === null
                    ? []
                    : [
                        ...from.querySelectorAll<HTMLElement>(
                          "[data-claim-ref]",
                        ),
                      ],
                )
                .find((node) => node.dataset.claimRef === first.id);
            };
            // A claim in a body no toggle has built yet: build the pending
            // bodies, then look.
            let drawn = find();
            if (drawn === undefined) {
              fillPendingBodies(root);
              drawn = find();
            }
            if (drawn === undefined) return;
            openWithAncestors(drawn);
            if (!drawn.hasAttribute("tabindex")) drawn.tabIndex = -1;
            drawn.focus?.({ preventScroll: true });
            // The claim's case card shows its header line too (which case,
            // its result), above the claim, as long as the claim itself
            // stays in view (#976's hand look: the header scrolled off).
            const head = drawn
              .closest("details[data-case-card]")
              ?.querySelector<HTMLElement>(":scope > summary");
            (head ?? drawn).scrollIntoView?.({ block: "start" });
            const height = doc.defaultView?.innerHeight;
            if (
              head !== null &&
              head !== undefined &&
              height !== undefined &&
              drawn.getBoundingClientRect().bottom > height
            )
              drawn.scrollIntoView?.({ block: "nearest" });
          };
          const view = doc.defaultView;
          if (view === null) land();
          else view.setTimeout(land, 0);
        },
      },
    ];
  });
  return (await Promise.all(rows)).flat();
}

function metRate(report: ReportNode): string {
  const required = report.outcomes.filter(
    (outcome) => outcome.role === "required",
  );
  if (required.length === 0) return "met rate unavailable";
  const passed = required.filter(
    (outcome) => outcome.aggregate === "pass",
  ).length;
  return `met rate ${passed}/${required.length}`;
}

function renderCalibration(calibration?: CalibrationNode): HTMLElement {
  const section = element("section");
  section.append(element("h2", "Human check"));
  if (calibration === undefined) {
    section.append(element("p", "no human-check data"));
    return section;
  }
  if (!calibration.matchesSchema) {
    section.append(element("p", "does not match calibration-summary/v1"));
    return section;
  }
  // The record's own figures, per clause, each printed as "k of n"; no rate
  // is computed from them here.
  const details = element("dl");
  for (const clause of calibration.summary.clauses) {
    appendCount(details, `${clause.clauseRef} agreement`, clause.agreement);
    appendCount(details, `${clause.clauseRef} drift`, clause.drift);
  }
  section.append(details);
  return section;
}

function appendCount(
  parent: HTMLElement,
  label: string,
  count: { readonly k: number; readonly n: number },
): void {
  parent.append(element("dt", label));
  const cell = element("dd", `${count.k} of ${count.n}`);
  cell.dataset.k = String(count.k);
  cell.dataset.n = String(count.n);
  parent.append(cell);
}

// Both of a record's times are shown, each labelled and each as written. The
// action time is the source's own; when the record states none it says so --
// the seal time (the capsule's registration timestamp) never stands in for it.
function renderProvenance(
  capsuleId: string,
  coordinates: ActNode["logCoordinates"],
  times: RecordTimes,
  timesWithheld = false,
  explain = false,
): HTMLElement {
  const panel = element("section");
  panel.append(element("h4", "Provenance"));
  const details = element("dl");
  if (explain)
    appendLabelled(details, "capsule ID", capsuleId, "hash.capsule-id");
  else appendValue(details, "capsule ID", capsuleId);
  if (times.provenanceMode !== undefined)
    appendValue(details, "provenance", times.provenanceMode);
  // A shared receipt copy shows neither (u239, #482): the records section
  // says once why.
  if (!timesWithheld) {
    appendTime(details, "action time", times.actionTime, "not stated");
    appendTime(details, "seal time", times.sealTime, "not stated");
  }
  // The seal status is this record's own: coordinates exist only for a
  // record whose inclusion proof verified (the bundle renders only then), so
  // a record without them sits outside the checkpoint and says so.
  details.append(element("dt", "seal status"));
  const seal = element(
    "dd",
    coordinates === undefined ? COVERAGE_LABEL.uncheckpointed : "checkpointed",
  );
  seal.dataset.seal =
    coordinates === undefined ? "uncheckpointed" : "checkpointed";
  seal.className = `seal-${seal.dataset.seal}`;
  details.append(seal);
  if (coordinates !== undefined && explain) {
    appendLabelled(details, "log ID", coordinates.logId, "hash.log-id");
    appendLabelled(details, "sequence", coordinates.seq, "hash.sequence");
    appendLabelled(details, "leaf", coordinates.leafIndex, "hash.leaf");
  } else if (coordinates !== undefined) {
    appendValue(details, "log ID", coordinates.logId);
    appendValue(details, "sequence", coordinates.seq);
    appendValue(details, "leaf", coordinates.leafIndex);
  }
  panel.append(details);
  return panel;
}

function renderJudgment(judgment: AxisJudgment): HTMLElement {
  const item = element("li");
  item.append(element("strong", `${judgment.axisId}: ${judgment.status}`));
  item.append(element("p", judgment.rationale));
  item.append(element("p", `evidence: ${judgment.evidenceIds.join(", ")}`));
  return item;
}

function renderAct(act: ActNode): HTMLElement {
  const section = element("section");
  section.append(element("h4", `Turn ${act.turnIdx}`));
  if (act.agentInput !== undefined)
    section.append(element("pre", display(act.agentInput)));
  if (act.agentOutput !== undefined)
    section.append(element("pre", display(act.agentOutput)));
  section.append(
    renderProvenance(act.capsuleId, act.logCoordinates, act, false, true),
  );
  return section;
}

function object(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function renderWithheldActs(acts: ActNode[], host: HTMLElement): void {
  for (const act of acts) {
    if (act.agentInput !== undefined && act.agentOutput !== undefined) continue;
    const committed = object({
      agent_input_digest: act.agentInputDigest,
      agent_output_digest: act.agentOutputDigest,
    });
    const evidence = element("section");
    evidence.append(element("h4", "Undisclosed payload evidence"));
    const details = element("dl");
    appendValue(details, "capsule ID", act.capsuleId);
    for (const field of ["agent_input_digest", "agent_output_digest"]) {
      if (typeof committed[field] === "string")
        appendValue(details, field, committed[field]);
    }
    evidence.append(details);
    // A supplied value that does not hash to the committed digest is never
    // shown; the reader sees the digest above and this note, nothing else.
    for (const [field, state] of [
      ["agent_input", act.agentInputDisclosure],
      ["agent_output", act.agentOutputDisclosure],
    ] as const) {
      if (state !== "disclosure_mismatch") continue;
      const note = element(
        "p",
        `${field}: the disclosed value does not match the committed digest and is withheld`,
      );
      note.dataset.disclosure = state;
      evidence.append(note);
    }
    host.append(evidence);
  }
}

function renderCase(caseNode: CaseNode, host: HTMLElement): void {
  host.replaceChildren();
  host.append(element("h3", `Case ${caseNode.caseId}`));
  const judgments = element("ul");
  caseNode.judgments.forEach((judgment) =>
    judgments.append(renderJudgment(judgment)),
  );
  host.append(element("h4", "Axis judgments"), judgments);
  host.append(element("h4", "Disclosed transcript"));
  caseNode.acts.forEach((act) => host.append(renderAct(act)));
  renderWithheldActs(caseNode.acts, host);
}

function renderReport(
  report: ReportNode,
  host: HTMLElement,
  _records: unknown[],
): void {
  host.replaceChildren();
  const heading = element("h2", "Cases for ");
  heading.append(renderTime(report.date));
  host.append(heading);
  const outcomes = element("ul");
  report.outcomes.forEach((outcome) => {
    outcomes.append(
      element(
        "li",
        `${outcome.outcomeId} (${outcome.role}): ${outcome.aggregate ?? "unrated"}`,
      ),
    );
  });
  host.append(element("h3", "Outcome rollup"), outcomes);
  renderWithheldActs(report.withheldActs, host);

  const cases = element("section");
  const detail = element("section");
  detail.dataset.caseDetail = "";
  let open: HTMLElement | undefined;
  report.cases.forEach((caseNode) => {
    const item = element(
      "button",
      `${caseNode.taskId}, trial ${caseNode.trial}: ${caseNode.aggregate ?? "unrated"}`,
    );
    item.setAttribute("type", "button");
    item.setAttribute("aria-expanded", "false");
    item.dataset.caseId = caseNode.caseId;
    // The case's detail opens directly under the case clicked (#759).
    item.addEventListener("click", () => {
      open?.setAttribute("aria-expanded", "false");
      if (open === item) {
        open = undefined;
        detail.remove();
        return;
      }
      open = item;
      item.setAttribute("aria-expanded", "true");
      renderCase(caseNode, detail);
      item.after(detail);
    });
    cases.append(item);
  });
  host.append(
    cases,
    renderProvenance(
      report.capsuleId,
      report.logCoordinates,
      report,
      false,
      true,
    ),
  );
}

// report/v1: the generic row path. Every row is rendered from its own data
// -- label, status, reason, citations -- never from report-specific markup,
// so a pack this module has never heard of (obligations, Consumer Duty,
// anything else) renders the same way an outcomes report does.
function renderCitation(citation: ReportRowCitation): HTMLElement {
  const section = element("section");
  section.append(
    renderProvenance(
      citation.capsuleId,
      citation.logCoordinates,
      citation,
      false,
      true,
    ),
  );
  if (citation.disclosure === "disclosed") {
    section.append(element("pre", display(citation.disclosedPayload)));
  } else {
    const note = element(
      "p",
      citation.disclosure === "disclosure_mismatch"
        ? "withheld: the disclosed value does not match the committed digest"
        : "withheld",
    );
    note.dataset.disclosure = citation.disclosure;
    section.append(note);
  }
  return section;
}

function renderReportRow(row: ReportRow, host: HTMLElement): void {
  host.replaceChildren();
  host.append(element("h3", row.label));
  const status = element("p", row.status.replaceAll("_", " "));
  status.dataset.rowStatus = row.status;
  host.append(status);
  if (row.reason !== undefined) host.append(element("p", row.reason));
  // The records the row was judged on, by capsule ID, or that it cites none
  // (#759): the reader sees what the row rests on before its evidence.
  const judged = element("p");
  judged.dataset.judgedOn = String(row.citations.length);
  if (row.citations.length === 0)
    judged.textContent = REPORT_PAGE_WORDS.t("rows.judged-on.none");
  else {
    judged.append(
      element("strong", REPORT_PAGE_WORDS.t("rows.judged-on")),
      document.createTextNode(": "),
    );
    row.citations.forEach((citation, i) => {
      if (i > 0) judged.append(", ");
      if (isNestedRecord(citation.capsuleId)) {
        // A record inside a case bundle: the page's record list holds the
        // bundle's record, not this one, so it is named, not linked.
        judged.append(element("code", shownRecordId(citation.capsuleId)));
        return;
      }
      const link = element("a", citation.capsuleId);
      link.setAttribute("href", `#${recordAddress(citation.capsuleId)}`);
      link.addEventListener("click", () =>
        revealRecord(link, citation.capsuleId),
      );
      judged.append(link);
    });
  }
  host.append(judged);
  host.append(element("h4", "Evidence"));
  row.citations.forEach((citation) => host.append(renderCitation(citation)));
}

/** "11 rows: 2 established, 8 not checked, 1 context": the row statuses, counted in first-seen order (#757). */
export function reportRowCountLine(rows: readonly ReportRow[]): string {
  if (rows.length === 0) return REPORT_PAGE_WORDS.t("rows.count.none");
  const counts = new Map<string, number>();
  for (const row of rows)
    counts.set(row.status, (counts.get(row.status) ?? 0) + 1);
  return REPORT_PAGE_WORDS.p("rows.count", rows.length, {
    n: rows.length,
    counts: [...counts]
      .map(([status, n]) => `${n} ${status.replaceAll("_", " ")}`)
      .join(", "),
  });
}

/** The three status sets a report/v1 page shows, and which one gives the rule's outcome (#760, Sherlock2's what answer). */
function renderReportLegend(): HTMLElement {
  const legend = element("section");
  legend.dataset.legend = "statuses";
  legend.className = "cv-legend";
  legend.append(element("h2", REPORT_PAGE_WORDS.t("legend.title")));
  const list = element("ul");
  for (const key of [
    "legend.rows",
    "legend.not-checked",
    "legend.checks",
    "legend.ladder",
  ]) {
    const item = element("li", REPORT_PAGE_WORDS.t(key));
    item.dataset.legend = key.slice("legend.".length);
    list.append(item);
  }
  legend.append(list);
  return legend;
}

// A row opens its detail in a table row of its own directly under it
// (#759): opening another row moves the detail there, and opening the same
// row again closes it. The button says which row is open (aria-expanded).
function renderReportRowsTable(
  reportRows: ReportRows,
  root: HTMLElement,
): void {
  const section = element("section");
  section.dataset.page = "report-rows";
  section.append(element("h1", reportRows.title ?? "Report"));
  const count = element("p", reportRowCountLine(reportRows.rows));
  count.dataset.rowCounts = String(reportRows.rows.length);
  section.append(count, renderReportLegend());
  const table = document.createElement("table");
  table.className = "cv-rows";
  const head = document.createElement("thead");
  const headRow = document.createElement("tr");
  for (const key of ["rows.heading.requirement", "rows.heading.status"])
    headRow.append(element("th", REPORT_PAGE_WORDS.t(key)));
  head.append(headRow);
  const body = document.createElement("tbody");
  table.append(head, body);
  const detailRow = document.createElement("tr");
  detailRow.dataset.rowDetail = "";
  const detailCell = document.createElement("td");
  detailCell.colSpan = 2;
  const detail = element("section");
  detailCell.append(detail);
  detailRow.append(detailCell);
  let open: HTMLButtonElement | undefined;
  reportRows.rows.forEach((row) => {
    const tr = document.createElement("tr");
    const labelCell = document.createElement("td");
    const button = element("button", row.label) as HTMLButtonElement;
    button.setAttribute("type", "button");
    button.setAttribute("aria-expanded", "false");
    button.dataset.rowId = row.rowId;
    button.addEventListener("click", () => {
      open?.setAttribute("aria-expanded", "false");
      if (open === button) {
        open = undefined;
        detailRow.remove();
        return;
      }
      open = button;
      button.setAttribute("aria-expanded", "true");
      renderReportRow(row, detail);
      tr.after(detailRow);
    });
    labelCell.append(button);
    const statusCell = element("td", row.status.replaceAll("_", " "));
    statusCell.dataset.rowStatus = row.status;
    tr.append(labelCell, statusCell);
    body.append(tr);
  });
  section.append(
    table,
    renderProvenance(
      reportRows.capsuleId,
      reportRows.logCoordinates,
      reportRows,
      false,
      true,
    ),
  );
  root.append(section);
}

// Result v0 root: headlines from the root Result, drill-downs from the
// records it cites. A cited record is drawn from its own data -- provenance,
// each committed member as disclosed or as `withheld · <digest>`, and the
// records it cites in turn -- so aggregate → daily → case → act is a walk
// over citations, never report-specific markup.
function renderCitedMember(
  host: HTMLElement,
  field: "agent_input" | "agent_output",
  resolution: CitedRecord["agentInput"],
  committed: string | undefined,
  label: string = field,
  timesWithheld = false,
): void {
  // A value that does not match its commitment is always noted, even where
  // the caller has no committed digest to name (a record no claim reaches).
  if (
    resolution.state !== "disclosed" &&
    resolution.state !== "disclosure_mismatch" &&
    committed === undefined
  )
    return;
  const heading = element("h5", label);
  host.append(heading);
  if (resolution.state === "disclosed") {
    // A disclosed member is headed in words, its key on a second line (#1156).
    const key = element("span", label);
    key.className = "cv-member-key";
    heading.textContent = "Disclosed body";
    heading.append(key);
    // The core states what it established, once, beside the block; the
    // content module only draws the content (presentation contract 6.1).
    const checked = element(
      "p",
      "The content shown matches the digest the record commits to.",
    );
    checked.dataset.contentCheck = "digest";
    if (!timesWithheld) {
      host.append(
        checked,
        renderContent(resolution.payload, DEFAULT_WORDS.lines),
      );
      return;
    }
    // A shared receipt copy (#482, u239): the content with its record
    // times left out, which is no longer exactly what the digest covers,
    // and says so.
    const content = renderContent(
      withoutRecordTimes(resolution.payload),
      DEFAULT_WORDS.lines,
    );
    for (const exact of content.querySelectorAll<HTMLElement>("[data-exact]"))
      exact.dataset.exact = "times-withheld";
    if (content.dataset.exact !== undefined)
      content.dataset.exact = "times-withheld";
    // The digest check is of the content as recorded, not of what is shown.
    checked.textContent = receiptWord("receipt_page.content.times_withheld");
    checked.dataset.contentCheck = "digest-times-withheld";
    host.append(checked, content);
    return;
  }
  // A withheld member shows the digest the record committed to; a supplied
  // value that does not hash to it is never shown, only noted.
  const note = element(
    "p",
    resolution.state === "disclosure_mismatch"
      ? committed === undefined
        ? "withheld: the disclosed value does not match the committed digest"
        : `withheld · ${committed}: the disclosed value does not match the committed digest`
      : `withheld · ${committed}`,
  );
  note.dataset.disclosure = resolution.state;
  host.append(note);
}

function renderCitedRecord(
  record: CitedRecord,
  records: ReadonlyMap<string, CitedRecord>,
  host: HTMLElement,
): void {
  const section = element("section");
  section.dataset.citedRecord = record.capsuleId;
  section.append(
    renderProvenance(record.capsuleId, record.logCoordinates, record),
  );
  renderCitedMember(
    section,
    "agent_input",
    record.agentInput,
    record.agentInputDigest,
  );
  renderCitedMember(
    section,
    "agent_output",
    record.agentOutput,
    record.agentOutputDigest,
  );
  renderCarriedInput(section, record);
  if (record.cites.length > 0) {
    section.append(element("h5", "Cites"));
    renderCitationList(record.cites, records, section);
  }
  host.append(section);
}

// An evidence-book record's agent_input is the book's header; what the
// capsule it carries sealed is the carried input, drawn the same way.
function renderCarriedInput(
  host: HTMLElement,
  record: CitedRecord,
  timesWithheld = false,
): void {
  if (record.carriedInput === undefined) return;
  renderCitedMember(
    host,
    "agent_input",
    record.carriedInput,
    record.carriedInputDigest,
    "agent_input of the capsule it carries",
    timesWithheld,
  );
}

// The command that writes a page showing this record's content
// (actionstate#4105); the words between backticks are drawn as code.
function howToGetLine(capsuleId: string): HTMLElement {
  const line = element("p");
  line.dataset.howToGet = "";
  receiptWord("receipt_page.content.get_it", { id: capsuleId })
    .split("`")
    .forEach((part, i) => {
      if (i % 2 === 0) return line.append(part);
      const code = element("code", part);
      code.className = "cv-mono";
      line.append(code);
    });
  return line;
}

// A record's entry in the records section: its provenance (times, seal
// status, log position), each committed member as disclosed or withheld,
// the capsule it carries, and the records it cites as links to their
// entries.
function renderRecordEntry(
  capsuleId: string,
  record: CitedRecord,
  timesWithheld = false,
  explain = false,
  /** Say how to get a page showing an absent member: a plain record's page only. */
  sayHowToGet = false,
): HTMLElement {
  const body = element("div");
  body.className = "cv-record-body";
  body.append(
    renderProvenance(
      capsuleId,
      record.logCoordinates,
      record,
      timesWithheld,
      explain,
    ),
  );
  renderCitedMember(
    body,
    "agent_input",
    record.agentInput,
    record.agentInputDigest,
    "agent_input",
    timesWithheld,
  );
  renderCitedMember(
    body,
    "agent_output",
    record.agentOutput,
    record.agentOutputDigest,
    "agent_output",
    timesWithheld,
  );
  renderCarriedInput(body, record, timesWithheld);
  const absent =
    (record.agentInput.state === "withheld" &&
      record.agentInputDigest !== undefined) ||
    (record.agentOutput.state === "withheld" &&
      record.agentOutputDigest !== undefined);
  if (sayHowToGet && absent) body.append(howToGetLine(capsuleId));
  if (record.cites.length > 0) {
    body.append(element("h5", "Cites"));
    const list = element("ul");
    for (const id of record.cites) {
      const item = element("li");
      const link = element("a", id);
      link.setAttribute("href", `#${recordAddress(id)}`);
      link.addEventListener("click", () => revealRecord(link, id));
      item.append(link);
      list.append(item);
    }
    body.append(list);
  }
  return body;
}

// One row per cited id, in citation order: a record supplied in this bundle
// opens under the list on click; one that is not says so and stays.
function renderCitationList(
  ids: readonly string[],
  records: ReadonlyMap<string, CitedRecord>,
  host: HTMLElement,
): HTMLElement {
  const list = element("ul");
  const detail = element("section");
  for (const id of ids) {
    const item = element("li");
    const target = records.get(id);
    if (target === undefined) {
      item.textContent = `${id} · not in this bundle`;
      item.dataset.citation = "missing";
    } else {
      const button = element("button", id);
      button.setAttribute("type", "button");
      button.dataset.citedId = id;
      button.addEventListener("click", () => {
        detail.replaceChildren();
        renderCitedRecord(target, records, detail);
      });
      item.append(button);
    }
    list.append(item);
  }
  host.append(list, detail);
  return list;
}

const CLAIM_TYPE_LABEL = (claim: ResultClaim): string =>
  claim.recognized ? claim.type : `unrecognized (${claim.type})`;

// A recomputed headline number never wears the producer's value. When the
// two disagree the recomputed value is drawn and a `count mismatch` marker
// sits beside it; the stated value is kept on the marker's data attribute,
// never in the text a reader takes as the number.
function countMismatchMarker(
  result: ResultRoot,
  field: CountMismatch["field"],
): HTMLElement | undefined {
  const mismatch = result.countMismatches.find(
    (entry) => entry.field === field,
  );
  if (mismatch === undefined) return undefined;
  const marker = element("span", "count mismatch");
  marker.dataset.countMismatch = field;
  marker.dataset.stated = String(mismatch.stated);
  marker.dataset.recomputed = String(mismatch.recomputed);
  return marker;
}

// The close state a reader sees is the one this bundle's links read
// whenever the cited Close is supplied; the Result's own value is drawn
// only when it is not, and then under a `producer-asserted` marker. When
// the two disagree the recomputed state is drawn with a `state mismatch`
// marker; the asserted value stays on the data attribute, never in the
// text. AGREED carries no mark of its own -- its label and the
// acknowledging peer's record are the whole affordance.
function appendCloseState(
  parent: HTMLElement,
  close: ResultClose,
  tag: "span" | "dd",
): HTMLElement {
  const cell = element(tag, close.state);
  cell.dataset.closeState = close.state;
  cell.dataset.closeDerivation = close.derivation;
  cell.dataset.assertedState = close.asserted;
  if (close.stateMismatch) {
    const marker = element("span", "state mismatch");
    marker.dataset.stateMismatch = "close_state";
    marker.dataset.asserted = close.asserted;
    marker.dataset.recomputed = close.state;
    cell.append(" ", marker);
  } else if (close.derivation === "producer-asserted") {
    const marker = element("span", "producer-asserted");
    marker.dataset.producerAsserted = "close_state";
    cell.append(" ", marker);
  }
  if (close.peerRefMismatch) {
    const marker = element("span", "peer_close_ref carries no such link");
    marker.dataset.peerRefMismatch = "peer_close_ref";
    cell.append(" ", marker);
  }
  parent.append(cell);
  return cell;
}

function renderClose(
  close: ResultClose,
  result: ResultRoot,
  host: HTMLElement,
): void {
  host.append(element("h4", "Close"));
  const details = element("dl");
  if (close.period !== undefined)
    appendValue(
      details,
      "period",
      `${close.period.start} → ${close.period.end}`,
    );
  details.append(element("dt", "state"));
  appendCloseState(details, close, "dd");
  details.append(element("dt", "derivation"));
  const derivation = element(
    "dd",
    close.derivation === "recomputed"
      ? `recomputed from ${close.links.length} counterparty ${close.links.length === 1 ? "link" : "links"} to the cited Close in this bundle${close.ignored.length === 0 ? "" : ` (${close.ignored.length} other ${close.ignored.length === 1 ? "link" : "links"} ignored)`}`
      : "producer-asserted: the cited Close is not a record in this bundle, so its links could not be read",
  );
  derivation.dataset.closeDerivationNote = close.derivation;
  details.append(derivation);
  if (close.peer !== undefined) appendValue(details, "peer", close.peer);
  if (close.bookId !== undefined) appendValue(details, "book", close.bookId);
  // A signer is drawn as verified only when its Producer Envelope verified
  // under the key_id (result-root.ts `signerOf`); otherwise it carries the
  // label, never a bare key.
  if (close.keyId !== undefined) {
    details.append(element("dt", "signer"));
    const signer = element(
      "dd",
      close.keyVerified === true
        ? `${close.keyId} (verified)`
        : `${close.keyId} · ${UNVERIFIED_KEY_LABEL}`,
    );
    signer.dataset.keyVerified = String(close.keyVerified === true);
    details.append(signer);
  }
  host.append(details);
  host.append(element("h5", "Cited Close"));
  renderCitationList([close.closeRef], result.records, host);
  if (close.peerCloseRef !== undefined) {
    host.append(element("h5", "Peer record"));
    renderCitationList([close.peerCloseRef], result.records, host);
  }
  if (close.links.length > 0) {
    host.append(element("h5", "Links to the cited Close"));
    const list = element("ul");
    for (const link of close.links) {
      const item = element(
        "li",
        `${link.type} · ${link.recordId} · signer ${link.keyId} (verified)`,
      );
      item.dataset.closeLink = link.type;
      item.dataset.linkRecord = link.recordId;
      list.append(item);
    }
    host.append(list);
  }
  // Inbound links that made no state -- from the Close's own book, a book
  // that is not the named peer, or the Close's own key -- are listed with
  // the reason, never counted: a reader sees why AGREED was not read.
  if (close.ignored.length > 0) {
    host.append(element("h5", "Links ignored (not from the counterparty)"));
    const list = element("ul");
    for (const link of close.ignored) {
      const item = element(
        "li",
        `${link.type} · ${link.recordId} · ${link.reason}`,
      );
      item.dataset.ignoredLink = link.type;
      item.dataset.linkRecord = link.recordId;
      list.append(item);
    }
    host.append(list);
  }
}

// The verdict a reader sees is the Result's own only when every cited id
// resolves in this bundle and the claim stands. A claim that FAILED
// verification (its close state is not what the links read) reads
// `failed` -- never `met`, never its stated verdict, which is kept on
// `data-stated-verdict` only. Otherwise an unresolved citation reads
// `unsupported`. The row stays in every case.
// The verdict a reader may see: never the producer's word for a claim that
// failed verification or whose evidence is not in the bundle.
/** A claim axis value in words (#1549): the producer's code stays in the cell's data attribute; an unknown code reads as itself. */
function claimWord(axis: string, value: string, tier?: string): string {
  const key = `claims.${axis}.${value.toLowerCase()}`;
  // not_evaluable names two states (Sherlock2): a rule that could not be checked, a judge that did not decide.
  return (
    (tier === undefined ? undefined : REPORT_PAGE_ENTRIES[`${key}.${tier}`]) ??
    REPORT_PAGE_ENTRIES[key] ??
    value
  );
}

function shownVerdict(claim: ResultClaim): string {
  return claim.failed
    ? "failed"
    : claim.support === "supported"
      ? claim.verdict
      : "unsupported";
}

/**
 * The heading of the not_evaluable group, from the claims in it: the word of
 * the one tier they all have, and both words for a mix, an empty group or a
 * claim whose tier the page cannot tell.
 */
function notEvaluableLabel(
  ids: readonly string[],
  byId: ReadonlyMap<string, ResultClaim>,
): string {
  // A failed claim stays listed but is not counted, so it names nothing here.
  const tiers = new Set<string | undefined>(
    ids
      .filter((id) => !byId.get(id)?.failed)
      .map((id) => {
        const claim = byId.get(id);
        return claim === undefined ? undefined : wordTier(claim);
      }),
  );
  const [tier] = tiers;
  return tiers.size === 1 && (tier === "recomputed" || tier === "judged")
    ? claimWord("verdict", "not_evaluable", tier)
    : "could not decide or could not be checked";
}

function appendVerdict(parent: HTMLElement, claim: ResultClaim): HTMLElement {
  const shown = shownVerdict(claim);
  // A later claim's verdict is readiness only (ER section 4.3): never read
  // as a result that counts.
  const cell = element(
    parent.tagName === "TR" ? "td" : "dd",
    claim.later
      ? `${claimWord("verdict", shown, wordTier(claim))} (readiness)`
      : claimWord("verdict", shown, wordTier(claim)),
  );
  cell.dataset.verdict = shown;
  cell.dataset.support = claim.support;
  if (claim.later) cell.dataset.later = "true";
  if (claim.failed) {
    cell.dataset.statedVerdict = claim.verdict;
    cell.className = "claim-failed";
  } else if (claim.support === "unsupported")
    cell.className = "claim-unsupported";
  parent.append(cell);
  return cell;
}

// A failed claim's sufficiency is the producer's word too: the cell reads
// `failed`, the stated value on `data-stated-sufficiency` only.
function appendSufficiency(
  parent: HTMLElement,
  claim: ResultClaim,
): HTMLElement {
  const shown = claim.failed ? "failed" : claim.sufficiency;
  const cell = element(
    parent.tagName === "TR" ? "td" : "dd",
    claim.failed ? "failed" : claimWord("sufficiency", shown),
  );
  cell.dataset.sufficiency = shown;
  if (claim.failed) {
    cell.dataset.statedSufficiency = claim.sufficiency;
    cell.className = "claim-failed";
  }
  parent.append(cell);
  return cell;
}

function renderClaim(
  claim: ResultClaim,
  result: ResultRoot,
  host: HTMLElement,
): void {
  host.replaceChildren();
  host.append(element("h3", `Claim ${claim.id}`));
  const details = element("dl");
  appendValue(details, "contract", claim.contractRef);
  appendValue(details, "requirement", claim.requirementRef);
  details.append(element("dt", "type"));
  const type = element("dd", CLAIM_TYPE_LABEL(claim));
  type.dataset.claimType = claim.recognized ? claim.type : "unrecognized";
  if (!claim.recognized) type.className = "claim-unrecognized";
  details.append(type);
  appendValue(details, "tier", claimWord("tier", claim.tier));
  appendValue(details, "grade", claimWord("grade", claim.grade));
  details.append(element("dt", "sufficiency"));
  appendSufficiency(details, claim);
  details.append(element("dt", "verdict"));
  appendVerdict(details, claim);
  host.append(details);
  if (claim.failed) {
    const note = element(
      "p",
      isUnreadable(claim)
        ? UNREADABLE_LINE
        : `failed: ${claim.failure ?? "verification failed"}; sufficiency and verdict withheld`,
    );
    note.dataset.claimFailed = claim.failedOn ?? "close_state";
    host.append(note);
  }
  if (claim.close !== undefined) renderClose(claim.close, result, host);
  if (claim.support === "unsupported") {
    const note = element(
      "p",
      claim.missing.length === 0
        ? "unsupported: this claim cites no evidence"
        : `unsupported: cited evidence not in this bundle: ${claim.missing.join(", ")}`,
    );
    note.dataset.claimMissing = String(claim.missing.length);
    host.append(note);
  }
  const withheldNote = caseTextNote("claim", claim);
  if (withheldNote !== undefined) host.append(withheldNote);
  host.append(element("h4", "Presentation"));
  const carrier = element("dl");
  appendValue(carrier, "carrier", claim.presentation.kind);
  appendValue(carrier, "status", claim.presentation.status);
  if (claim.presentation.summary !== undefined)
    appendValue(carrier, "summary", claim.presentation.summary);
  if (claim.presentation.narrative !== undefined)
    appendValue(carrier, "narrative", claim.presentation.narrative);
  host.append(carrier);
  // A disclosure carrier names the digests it discloses. They are drawn in
  // the same row shape as any other citation, resolved against this bundle;
  // the claim's own `evidence[]` below is the list the verdict rests on.
  if (claim.presentation.evidence !== undefined) {
    host.append(element("h5", "Carrier evidence"));
    const list = renderCitationList(
      claim.presentation.evidence,
      result.records,
      host,
    );
    list.dataset.carrierEvidence = String(claim.presentation.evidence.length);
  }
  host.append(element("h4", "Proofs"));
  if (claim.proofs.length === 0) {
    host.append(element("p", "no proof cited"));
  } else {
    const proofs = element("ul");
    for (const proof of claim.proofs)
      proofs.append(
        element("li", `${proof.kind} · ${proof.digest} · not resolved here`),
      );
    host.append(proofs);
  }
  host.append(element("h4", "Evidence"));
  for (const ref of signedEvidence(claim)) {
    const record = result.records.get(ref.digest);
    if (record === undefined) {
      const missing = element("p", `${ref.digest} · not in this bundle`);
      missing.dataset.evidence = "missing";
      host.append(missing);
    } else {
      renderCitedRecord(record, result.records, host);
    }
  }
}

const BUCKETS: ReadonlyArray<
  readonly [keyof ResultRoot["buckets"], string, CountField]
> = [
  ["met", "met", "buckets.met"],
  ["notMet", "not met", "buckets.not_met"],
  ["notEvaluable", "not evaluable", "buckets.not_evaluable"],
  // ER section 4.2: drawn only when the Result carries the fourth bucket.
  ["outOfScope", "out of scope", "buckets.out_of_scope"],
];

/**
 * The marks the core puts on a Result's counts: the strip, the bucket tallies
 * and lists, and the count-mismatch markers. A page whose root is no Result
 * shows none of them; a module that draws one there is discarded for the
 * refusal (renderVerifiedContext).
 */
const RESULT_COUNT_MARKS = `[${CORE_STRIP_ATTRIBUTE}], .cv-strip, [${CORE_COUNTS_ATTRIBUTE}], .cv-counts, [data-bucket], [data-bucket-count], [data-count-mismatch]`;

/** Said above the generic Result page when a Result opted into a card whose layout cannot hold its claims (`claimsFitCard`). */
export const CARD_UNFIT_NOTE =
  "This Result's claims don't fit the report layout, so every claim is listed below instead.";

// The Result page lists the claims by verdict, after the core strip, which
// draws coverage first and then the buckets, never a single figure
// (core-strip.ts). Every count drawn here is the recomputed one
// (`result.bucketCounts`); a producer figure the claims do not bear out
// shows as a `count mismatch` marker beside it. Each claim keeps its own
// tier and grade on its row.
/** The claims table's columns, in order. */
const CLAIM_COLUMNS = [
  "claim",
  "requirement",
  "sufficiency",
  "verdict",
  "tier",
  "grade",
  "type",
] as const;

function renderResultPage(result: ResultRoot, root: HTMLElement): void {
  markCaseTextWithheld(result);
  const section = element("section");
  section.dataset.page = "result";
  section.append(element("h1", "Evidence result"));
  const later = result.claims.filter((claim) => claim.later);
  const byId = new Map(result.claims.map((claim) => [claim.id, claim]));
  const buckets = element("section");
  buckets.dataset.buckets = "verdict";
  buckets.append(element("h2", "Claims by verdict"));
  for (const [key, label, field] of BUCKETS) {
    const ids = result.buckets[key];
    if (ids === undefined) continue;
    const count = result.bucketCounts[key] ?? 0;
    const named = key === "notEvaluable" ? notEvaluableLabel(ids, byId) : label;
    const heading = element("h3", `${named}: ${count === 0 ? "none" : count}`);
    heading.dataset.bucketCount = String(count);
    heading.dataset.bucketOf = key;
    const marker = countMismatchMarker(result, field);
    if (marker !== undefined) heading.append(" ", marker);
    buckets.append(heading);
    if (ids.length === 0) {
      buckets.append(element("p", "none"));
      continue;
    }
    const list = element("ul");
    list.dataset.bucket = key;
    for (const id of ids) {
      const claim = byId.get(id);
      const item = element(
        "li",
        claim?.failed
          ? `${id} · failed`
          : claim?.support === "unsupported"
            ? `${id} · unsupported`
            : id,
      );
      item.dataset.claimRef = id;
      if (claim?.failed) item.className = "claim-failed";
      else if (claim?.support === "unsupported")
        item.className = "claim-unsupported";
      list.append(item);
    }
    buckets.append(list);
  }
  // The verifier's own state, after the producer's buckets: claims
  // that failed verification (a close state the links contradict). Drawn
  // always, `none` when empty, so a reader never has to infer from an
  // absent heading that nothing failed. Not a verdict bucket: a failed
  // claim is counted here and under no verdict, whatever bucket the
  // producer listed it in (that listing stays above, marked).
  const failedHeading = element(
    "h3",
    `failed: ${result.bucketCounts.failed === 0 ? "none" : result.bucketCounts.failed}`,
  );
  failedHeading.dataset.bucketCount = String(result.bucketCounts.failed);
  failedHeading.dataset.bucketOf = "failed";
  buckets.append(failedHeading);
  const failedIds = result.claims
    .filter((claim) => claim.failed)
    .map((claim) => claim.id);
  if (failedIds.length === 0) buckets.append(element("p", "none"));
  else {
    const list = element("ul");
    list.dataset.bucket = "failed";
    for (const id of failedIds) {
      const item = element("li", id);
      item.dataset.claimRef = id;
      item.className = "claim-failed";
      list.append(item);
    }
    buckets.append(list);
  }
  // ER section 4.3: claims not yet in force, their verdicts readiness only,
  // in no bucket above.
  if (later.length > 0) {
    const heading = element("h3", `not yet in force: ${later.length}`);
    heading.dataset.bucketOf = "notYetInForce";
    heading.dataset.bucketCount = String(later.length);
    buckets.append(heading);
    const list = element("ul");
    list.dataset.bucket = "notYetInForce";
    for (const claim of later) {
      const item = element(
        "li",
        `${claim.id} · applies from ${claim.appliesFrom ?? ""} · readiness: ${shownVerdict(claim)}`,
      );
      item.dataset.claimRef = claim.id;
      if (claim.failed) item.className = "claim-failed";
      else if (claim.support === "unsupported")
        item.className = "claim-unsupported";
      list.append(item);
    }
    buckets.append(list);
  }
  section.append(buckets);

  // The claims stack on a phone (#3104). The stylesheet is one the page's CSP
  // already lists; its other rules match nothing here.
  const phone = element("style");
  phone.textContent = REPORT_PAGE_CSS;
  section.append(phone);
  const table = document.createElement("table");
  table.dataset.claims = "rows";
  // The roles keep it a table to a screen reader where the phone stacks it.
  table.setAttribute("role", "table");
  const plainWords = wordsOf(DEFAULT_PACKS.generic);
  const detail = element("section");
  // Each column says which field it is (#3657), in the words the stacked
  // phone rows use (report-page-styles.ts).
  const head = document.createElement("tr");
  head.setAttribute("role", "row");
  for (const name of CLAIM_COLUMNS) {
    const th = element("th", name);
    th.setAttribute("role", "columnheader");
    th.setAttribute("scope", "col");
    head.append(th);
  }
  const thead = document.createElement("thead");
  thead.append(head);
  table.append(thead);
  for (const claim of result.claims) {
    const tr = document.createElement("tr");
    tr.dataset.claimRow = claim.id;
    tr.dataset.support = claim.support;
    if (claim.support === "unsupported") tr.className = "claim-unsupported";
    if (claim.failed) {
      tr.classList.add("claim-failed");
      tr.dataset.failed = claim.failedOn ?? "close_state";
    }
    const idCell = document.createElement("td");
    const button = element("button", claim.id);
    button.setAttribute("type", "button");
    button.dataset.claimId = claim.id;
    button.addEventListener("click", () => renderClaim(claim, result, detail));
    idCell.append(button);
    tr.append(idCell, element("td", claim.requirementRef));
    appendSufficiency(tr, claim);
    const verdictCell = appendVerdict(tr, claim);
    const reason = unusableLine(claim, plainWords);
    // The sentence says "could not be checked" itself: it stands alone.
    if (reason.length > 0) {
      if (
        claimWord("verdict", shownVerdict(claim), wordTier(claim)) ===
        "could not be checked"
      )
        verdictCell.textContent = "";
      verdictCell.append(...reason);
    }
    const tier = element("td", claimWord("tier", claim.tier));
    tier.dataset.tier = claim.tier;
    const grade = element("td", claimWord("grade", claim.grade));
    grade.dataset.grade = claim.grade;
    const type = element("td", CLAIM_TYPE_LABEL(claim));
    type.dataset.claimType = claim.recognized ? claim.type : "unrecognized";
    if (!claim.recognized) type.className = "claim-unrecognized";
    if (claim.close !== undefined) {
      type.append(" · ");
      appendCloseState(type, claim.close, "span");
    }
    const withheldNote = caseTextNote("claim", claim);
    if (withheldNote !== undefined) type.append(withheldNote);
    tr.append(tier, grade, type);
    tr.setAttribute("role", "row");
    for (const cell of tr.children) cell.setAttribute("role", "cell");
    table.append(tr);
  }
  section.append(
    table,
    detail,
    renderProvenance(result.capsuleId, result.logCoordinates, result),
  );
  root.append(section);
}

/** One axis of an evaluation summary's `per_axis`, as the summary states it; undefined for an entry that is not one. */
interface AxisCounts {
  readonly axis: string;
  readonly pass?: number;
  readonly fail?: number;
  readonly notApplicable?: number;
  readonly unjudgeable?: number;
  readonly rate?: string;
}

const count = (value: unknown): number | undefined =>
  typeof value === "number" && Number.isSafeInteger(value) && value >= 0
    ? value
    : undefined;

/**
 * The summary's `per_axis`, one entry per axis, read defensively (#761): a
 * missing or malformed block gives no axes, and a count the summary does
 * not state stays unstated, never zero.
 */
export function axisCounts(perAxis: unknown): AxisCounts[] {
  if (perAxis === null || typeof perAxis !== "object" || Array.isArray(perAxis))
    return [];
  return Object.entries(perAxis as Record<string, unknown>).flatMap(
    ([axis, value]) => {
      if (value === null || typeof value !== "object" || Array.isArray(value))
        return [];
      const v = value as Record<string, unknown>;
      const counts = {
        pass: count(v.pass),
        fail: count(v.fail),
        notApplicable: count(v.not_applicable),
        unjudgeable: count(v.unjudgeable),
        rate:
          typeof v.pass_rate === "string" || typeof v.pass_rate === "number"
            ? String(v.pass_rate)
            : undefined,
      };
      return [
        Object.fromEntries(
          Object.entries({ axis, ...counts }).filter(
            ([, x]) => x !== undefined,
          ),
        ) as unknown as AxisCounts,
      ];
    },
  );
}

/** Per-axis results as a table: one labelled row per axis, its counts and its rate as the summary reports it (#761). */
function renderAxes(
  perAxis: unknown,
  counts: unknown,
  judges: readonly string[],
  notes: readonly string[] = [],
): HTMLElement {
  const W = REPORT_PAGE_WORDS;
  const section = element("section");
  section.dataset.axes = "";
  section.append(element("h2", W.t("axes.title")));
  const axes = axisCounts(perAxis);
  const c = object(counts);
  const reports = count(c.reports);
  const cases = count(c.uniqueCases ?? c.unique_cases);
  if (reports !== undefined && cases !== undefined) {
    const line = element("p", W.t("axes.counts", { reports, cases }));
    line.dataset.counts = "";
    section.append(line);
  }
  if (axes.length > 0) {
    section.append(element("p", W.t("axes.lede")));
    const table = document.createElement("table");
    table.className = "cv-axes";
    const head = document.createElement("tr");
    for (const key of [
      "axes.heading.axis",
      "axes.heading.pass",
      "axes.heading.fail",
      "axes.heading.not-applicable",
      "axes.heading.unjudgeable",
      "axes.heading.rate",
    ])
      head.append(element("th", W.t(key)));
    const thead = document.createElement("thead");
    thead.append(head);
    const body = document.createElement("tbody");
    for (const axis of axes) {
      const row = document.createElement("tr");
      row.dataset.axis = axis.axis;
      const name = document.createElement("th");
      name.setAttribute("scope", "row");
      name.textContent = axis.axis.replaceAll("_", " ");
      row.append(name);
      for (const value of [
        axis.pass,
        axis.fail,
        axis.notApplicable,
        axis.unjudgeable,
      ])
        row.append(element("td", value === undefined ? "—" : String(value)));
      row.append(element("td", axis.rate ?? "—"));
      body.append(row);
    }
    table.append(thead, body);
    // Six columns do not fit a phone: the table scrolls in its own box,
    // never the page.
    const scroll = element("div");
    scroll.className = "cv-axes-scroll";
    scroll.append(table);
    section.append(scroll);
    // No summary this page reads states which cases a rate counts, so the
    // page names no formula (plan review, finding 3).
    for (const key of ["axes.rate.unstated", "axes.definition.none"]) {
      const note = element("p", W.t(key));
      note.dataset.note = key;
      section.append(note);
    }
  }
  // The summary's own disclosed notes (its `limitations`), as written: they
  // may say what its rates count, which this page does not state itself.
  if (notes.length > 0) {
    const said = element("section");
    said.dataset.summaryNotes = String(notes.length);
    said.append(element("p", W.t("axes.notes")));
    const list = element("ul");
    for (const note of notes) list.append(element("li", note));
    said.append(list);
    section.append(said);
  }
  const judged = element(
    "p",
    judges.length === 0
      ? W.t("axes.judged-by.none")
      : W.t("axes.judged-by", { judges: judges.join(", ") }),
  );
  judged.dataset.judgedBy = String(judges.length);
  section.append(judged);
  return section;
}

function renderGraph(
  graph: EvidenceGraph,
  root: HTMLElement,
  records: unknown[],
  judges: ReadonlyMap<string, string> = new Map(),
  notes: readonly string[] = [],
): void {
  const W = REPORT_PAGE_WORDS;
  const aggregate = element("section");
  aggregate.append(element("h1", "Evidence graph"));
  aggregate.append(
    renderAxes(
      graph.aggregate.perAxis,
      graph.aggregate.counts,
      [...new Set(judges.values())],
      notes,
    ),
  );
  root.append(aggregate, renderCalibration(graph.calibration));

  const calendar = element("section");
  calendar.append(element("h2", W.t("days.title")));
  const defined = element("p", W.t("days.met-rate"));
  defined.dataset.metRate = "defined";
  calendar.append(defined);
  const detail = element("section");
  detail.dataset.dayDetail = "";
  let open: HTMLElement | undefined;
  [...graph.reports]
    .sort((left, right) => left.date.localeCompare(right.date))
    .forEach((report) => {
      // The label is the report's date as the producer wrote it -- a bare
      // day stays a day, a timestamp stays a timestamp, and one that states
      // no zone is marked so rather than tiled under an assigned one.
      const tile = element("button");
      const opens = element("span", ` · ${W.t("days.open")}`);
      opens.className = "cv-opens";
      tile.append(renderTime(report.date), `: ${metRate(report)}`, opens);
      const judge = judges.get(report.capsuleId);
      if (judge !== undefined) tile.dataset.judge = judge;
      tile.setAttribute("type", "button");
      tile.setAttribute("aria-expanded", "false");
      tile.dataset.reportDate = report.date;
      // The day's detail opens directly under the day clicked (#759).
      tile.addEventListener("click", () => {
        open?.setAttribute("aria-expanded", "false");
        if (open === tile) {
          open = undefined;
          detail.remove();
          return;
        }
        open = tile;
        tile.setAttribute("aria-expanded", "true");
        renderReport(report, detail, records);
        // Who judged this day, from its own report, beside its cases.
        if (judge !== undefined) {
          const by = element("p", W.t("axes.judged-by", { judges: judge }));
          by.dataset.judgedBy = "day";
          detail.firstElementChild?.after(by);
        }
        tile.after(detail);
      });
      calendar.append(tile);
    });
  root.append(calendar);
}

// ---------------------------------------------------------------------------
// The built-in presentations (spec/presentation-contract-v0.md appendix A).
// Which one renders is decided by their manifests (builtin-manifests.ts),
// never here: each module only builds its model and draws it.
// ---------------------------------------------------------------------------

// A model built by canRender is kept for buildModel, per context, so a
// module never builds twice and canRender stays the one place that decides.
function memo<T>(
  build: (context: VerifiedBundleContext) => Promise<T>,
): (context: VerifiedBundleContext) => Promise<T> {
  const cache = new WeakMap<VerifiedBundleContext, Promise<T>>();
  return (context) => {
    let value = cache.get(context);
    if (value === undefined) {
      value = build(context);
      cache.set(context, value);
    }
    return value;
  };
}

/**
 * `memo` for a build whose result also depends on the keys the context's
 * bundle is drawn with: a case-set Result opens its nested bundles under them,
 * so one context drawn again with other keys is built again (#3110). The keys
 * are read once and handed to the build: a later draw cannot change the keys
 * an earlier build verifies with.
 */
function memoByKeys<T>(
  build: (
    context: VerifiedBundleContext,
    keys: VerifiedBundleContextOptions,
  ) => Promise<T>,
): (context: VerifiedBundleContext) => Promise<T> {
  const none = {};
  const cache = new WeakMap<
    object,
    (context: VerifiedBundleContext) => Promise<T>
  >();
  return (context) => {
    const keys = memberOptions(context.bundle);
    const by = keys.candidateKeys ?? none;
    let forKeys = cache.get(by);
    if (forKeys === undefined) {
      forKeys = memo((context) => build(context, keys));
      cache.set(by, forKeys);
    }
    return forKeys(context);
  };
}

const reportRowsOf = memo(buildReportRows);
// A Result root whose document is malformed makes buildResultRoot throw. The
// throw rejects renderEvidenceGraph before anything is written, exactly as
// before the registry: a malformed Result is refused, never rendered as one.
const resultRootOf = memoByKeys(async (context, keys) => {
  if (!(await isResultRoot(context))) return undefined;
  const built = await readResultRoot(context);
  // A case-set Result cites each case's `case_bundle`: its reports and
  // conversation are read from the nested bundle (case-nested.ts, #862).
  const root = markCaseTextWithheld(
    await withNestedCases(
      built,
      context.bundle,
      keys,
      resultDocument(context, built),
    ),
  );
  registerStatedJudgePins(root, resultDocument(context, built));
  return root;
});
// EvidenceGraphError means "no evaluation-summary graph here" (the module
// declines and the fallback renders); any other error propagates.
const evidenceGraphOf = memo(async (context: VerifiedBundleContext) => {
  try {
    return await buildEvidenceGraph(context);
  } catch (err) {
    if (!(err instanceof EvidenceGraphError)) throw err;
    return undefined;
  }
});

function defined<T>(value: T | undefined, id: string): T {
  if (value === undefined)
    throw new Error(`${id}: buildModel called although canRender was false`);
  return value;
}

/** The modules whose pages carry the report page's explanations (#756-#762). */
const REPORT_PAGE_MODULES: ReadonlySet<string> = new Set([
  BUILTIN_MANIFEST_REPORT_ROWS.id,
  BUILTIN_MANIFEST_EVALUATION_SUMMARY_GRAPH.id,
  BUILTIN_MANIFEST_NO_AGGREGATE.id,
]);

const reportRowsModule: PresentationModule<ReportRows> = {
  manifest: BUILTIN_MANIFEST_REPORT_ROWS,
  canRender: async (context) => (await reportRowsOf(context)) !== undefined,
  buildModel: async (context) =>
    defined(await reportRowsOf(context), BUILTIN_MANIFEST_REPORT_ROWS.id),
  render: (model, host) => renderReportRowsTable(model, host.L1),
};

/**
 * The host the page hands its module: the contract's host, plus the page's
 * wording pack when one was given (`RenderEvidenceGraphOptions.wording`),
 * which the contract-report module draws its words from.
 */
type WordedHost = PresentationHost & {
  readonly wording?: WordingPackInput;
  /** The page's contract, checked (`RenderEvidenceGraphOptions.contract`). */
  readonly contract?: CheckedContract;
  /** The deal receipts the page carries (`RenderEvidenceGraphOptions.receipts`), with the way to draw one. */
  readonly receipts?: ReceiptsInput;
  /** When this page ran its check, and whose copy it is (`RenderEvidenceGraphOptions.trust`). */
  readonly trust?: TrustOptions;
  /** The case days of a case-set Result (`RenderEvidenceGraphOptions.caseDays`, read), for this render alone. */
  readonly caseDays?: CaseDays;
  /**
   * The core drew a checked calendar view on this page (#942): the report
   * module then draws no calendar of its own beside it, so the page has the
   * producer's calendar and no second one.
   */
  readonly coreCalendar?: boolean;
  /**
   * The dating note the core drew under that calendar (#942), so a module
   * drops its own statement only when it says the same thing.
   */
  readonly coreDating?: string;
  /**
   * That calendar drew its Week column (#963), which says each week's sealed
   * blind checks; `coreCalendar` alone does not say so (#987).
   */
  readonly coreWeek?: boolean;
  /** A guest run, which takes no dispute (`RenderEvidenceGraphOptions.guestRun`). */
  readonly guestRun?: boolean;
  /** How the report's views are drawn (capsule-viewer#801). */
  readonly views?: PageViews;
  /** Which layout draws the page, decided once for it (contract-report-layouts.ts `planPage`). */
  readonly plan?: PagePlan;
};

/**
 * The context's verification with AAC's strict result in its `strict`
 * member, where this runtime reached one: the contract report's "Witnessed
 * by" line reads AAC's witness status from it (report-provenance.ts), the
 * same result the banner reads.
 */
function withStrict(context: VerifiedBundleContext): BundleVerificationResult {
  return context.strict === undefined
    ? context.verification
    : { ...context.verification, strict: context.strict };
}

/**
 * The contract-report module's manifest (agent-action-capsule
 * spec/contract-report-v1.md section 4): the same match as
 * `aac.builtin.result-contract-report/v0`, which it replaces in this
 * registry. Registering both would be an ambiguity error (presentation
 * contract section 4.5). It carries no `executable.wording_sha256`: the pack
 * is a builder input, recorded as provenance.
 */
export const CONTRACT_REPORT_MANIFEST: PresentationManifest = Object.freeze({
  ...BUILTIN_MANIFEST_RESULT_CONTRACT_REPORT,
  id: "capsuleviewer.contract-report/v0",
}) as PresentationManifest;

interface ContractReportModel {
  readonly result: ResultRoot;
  /** The verified Result document (`resultDocument`), for its own `x-` statements (#943). */
  readonly document?: unknown;
  readonly bundle: unknown;
  readonly verification: BundleVerificationResult;
}

/**
 * The contract-report module (contract-report.ts), resolved on
 * `contract-report/v1`. `canRender` is the generic Result page's, whatever
 * the pack or the number of contracts (section 4), so every Result root that
 * opts in reaches it. A Result whose pack names no layout draws the default
 * pack's (rows from its claims, the generic layout); one whose claims do not
 * fit the layout that would draw it draws the generic Result page
 * (contract-report-layouts.ts `planPage`, which fits a layout from its
 * blocks: a card never merges a claim into another or leaves one out,
 * contract-report/v1 section 2).
 */
const contractReportModule: PresentationModule<ContractReportModel> = {
  manifest: CONTRACT_REPORT_MANIFEST,
  canRender: (context) => isResultRoot(context),
  buildModel: async (context) => {
    const result = defined(
      await resultRootOf(context),
      CONTRACT_REPORT_MANIFEST.id,
    );
    const document = resultDocument(context, result);
    markUnusableValues(result, document);
    return {
      result,
      bundle: context.bundle,
      verification: withStrict(context),
      document,
    };
  },
  render: async (built, host) => {
    const worded = host as WordedHost;
    const choice = await packChoice(worded.wording, built.bundle);
    // Decided once per page by the core (`worded.plan`); a host that did not
    // hand one decides here, from the same function.
    const plan =
      worded.plan ??
      planPage(
        choice?.layout,
        choice?.own ?? true,
        built.result,
        isCaseSetWith(built.result, worded.caseDays),
      );
    if (plan.drawn === undefined) {
      const note = element("p", CARD_UNFIT_NOTE);
      note.dataset.notice = "card-unfit";
      host.L1.append(note);
      renderResultPage(built.result, host.L1);
      return;
    }
    // A pack whose layout was set aside is dropped as a whole.
    const used = plan.dropHostPack ? undefined : choice;
    // The report's banner takes its frame's look (a callout at the top);
    // the outcome report's verification page takes its look too. The
    // generic report shares the EU frame's tokens, so it takes that look and
    // the report column with it (#942).
    host.setChromeClass(plan.drawn.frame.chrome);
    await renderContractReport(
      built.result,
      bodyInput(plan.drawn, used, built.result, layoutNotesOf(plan)),
      built.bundle,
      built.verification,
      { L0: host.L0, L1: host.L1, L2: host.L2, depth: host.depth },
      plan.dropHostPack ? undefined : worded.wording,
      worded.contract,
      worded.receipts,
      worded.trust,
      worded.caseDays,
      worded.coreCalendar === true,
      worded.coreDating,
      built.document,
      worded.coreWeek === true,
      worded.views,
    );
  },
};

const resultModule: PresentationModule<ResultRoot> = {
  manifest: BUILTIN_MANIFEST_RESULT,
  canRender: (context) => isResultRoot(context),
  buildModel: async (context) => {
    const result = defined(
      await resultRootOf(context),
      BUILTIN_MANIFEST_RESULT.id,
    );
    markUnusableValues(result, resultDocument(context, result));
    return result;
  },
  render: (model, host) => renderResultPage(model, host.L1),
};

const evaluationSummaryGraphModule: PresentationModule<{
  readonly graph: EvidenceGraph;
  readonly records: unknown[];
  readonly judges: ReadonlyMap<string, string>;
  readonly notes: readonly string[];
}> = {
  manifest: BUILTIN_MANIFEST_EVALUATION_SUMMARY_GRAPH,
  canRender: async (context) => (await evidenceGraphOf(context)) !== undefined,
  buildModel: async (context) => {
    const records = object(context.bundle).records;
    const graph = defined(
      await evidenceGraphOf(context),
      BUILTIN_MANIFEST_EVALUATION_SUMMARY_GRAPH.id,
    );
    // Who judged each day: its own report's disclosed evaluation_identity
    // (#761), read through the verified context, by the report's capsule ID.
    const judges = new Map<string, string>();
    for (const report of graph.reports) {
      const input = disclosureOf(context, report.capsuleId, "agent_input");
      if (input.state !== "disclosed") continue;
      const evaluator = object(
        object(input.payload).evaluation_identity,
      ).evaluator;
      if (typeof evaluator === "string" && evaluator !== "")
        judges.set(report.capsuleId, evaluator);
    }
    // The summary's own notes, from its disclosed payload.
    const summary = disclosureOf(
      context,
      graph.aggregate.capsuleId,
      "agent_input",
    );
    const limitations =
      summary.state === "disclosed"
        ? object(summary.payload).limitations
        : undefined;
    const notes = Array.isArray(limitations)
      ? limitations.filter(
          (note): note is string => typeof note === "string" && note !== "",
        )
      : [];
    return {
      graph,
      records: Array.isArray(records) ? records : [],
      judges,
      notes,
    };
  },
  render: (model, host) =>
    renderGraph(model.graph, host.L1, model.records, model.judges, model.notes),
};

// The evaluation-summary/v1 aggregate is optional: a verified bundle whose
// root is none of the other families (a deal root, for example) renders
// without the aggregate panel and says so, instead of rendering nothing.
/** A top-level record as the no-aggregate page lists it (#762): its action, its time and whether it sits under the checkpoint. */
interface ListedRecord {
  readonly capsuleId: string;
  readonly action: string;
  readonly time?: string;
  readonly checkpointed: boolean;
}

/** The records the no-aggregate page lists, in bundle order, one per capsule ID. */
function listedRecords(context: VerifiedBundleContext): ListedRecord[] {
  const seen = new Set<string>();
  return context.records.flatMap((raw) => {
    const id = raw.capsule_id;
    if (seen.has(id)) return [];
    seen.add(id);
    const r = object(raw);
    const action = [r.action_type, r.action_id]
      .filter((x): x is string => typeof x === "string" && x !== "")
      .join(" · ");
    const time = recordTimes(raw).sealTime;
    return [
      {
        capsuleId: id,
        action: action === "" ? id : action,
        ...(time === undefined ? {} : { time }),
        checkpointed:
          logCoordinates(context.completeness.memberships, id) !== undefined,
      },
    ];
  });
}

// The evaluation-summary/v1 aggregate is optional: a verified bundle whose
// root is none of the other families (a deal root, for example) renders
// without the aggregate panel and says so, instead of rendering nothing.
// It lists the bundle's records (#762): what each did, when it was sealed
// and whether it sits under the checkpoint, each linking to its full entry
// under "How this page was checked", so no sentence points at a record the
// page does not show.
const noAggregateModule: PresentationModule<readonly ListedRecord[]> = {
  manifest: BUILTIN_MANIFEST_NO_AGGREGATE,
  canRender: () => true,
  buildModel: (context) => listedRecords(context),
  render: (records, host) => {
    const W = REPORT_PAGE_WORDS;
    // A file of plain records just lists them (#4106): the missing summary is said only where there is nothing to list.
    if (records.length === 0) {
      const note = document.createElement("p");
      note.setAttribute("data-notice", "no-aggregate");
      note.textContent = W.t("no-aggregate.lede");
      host.L1.append(note);
      return;
    }
    const section = element("section");
    section.dataset.records = "listed";
    // Still the built-in no-aggregate view, though it no longer says a sentence about it.
    section.dataset.notice = "no-aggregate";
    section.append(
      element(
        "p",
        W.p("no-aggregate.records", records.length, { n: records.length }),
      ),
    );
    const list = element("ul");
    for (const record of records) {
      const item = element("li");
      item.dataset.capsuleId = record.capsuleId;
      const status = record.checkpointed ? "checkpointed" : "uncheckpointed";
      const seal = element("span", COVERAGE_LABEL[status]);
      seal.className = `seal-${status}`;
      seal.dataset.seal = status;
      item.append(
        element("strong", record.action),
        " · ",
        record.time === undefined
          ? W.t("no-aggregate.time.none")
          : `${W.t("no-aggregate.sealed")} `,
        ...(record.time === undefined ? [] : [renderTime(record.time)]),
        " · ",
        seal,
        " · ",
      );
      const link = element("a", W.t("no-aggregate.record.details"));
      link.setAttribute("href", `#${recordAddress(record.capsuleId)}`);
      link.addEventListener("click", () =>
        revealRecord(item, record.capsuleId),
      );
      item.append(link);
      list.append(item);
    }
    section.append(list, element("p", W.t("no-aggregate.more")));
    host.L1.append(section);
  },
};

// The extension interpreters each built-in module runs when it renders: a
// Result page reads the book payload extensions, and each card reads its own
// block. The rows table, the graph and the no-aggregate note read none.
const BUILTIN_MODULE_INTERPRETERS: Readonly<
  Record<string, readonly ExtensionInterpreterId[]>
> = Object.freeze({
  [BUILTIN_MANIFEST_RESULT.id]: ["result-root"],
  [BUILTIN_MANIFEST_COMPOSED.id]: ["aac.builtin.composed/v0"],
});

/**
 * The extension interpreters a module ran on `bundle`. The contract-report
 * module applies the `contract-report/v1` block it resolved on
 * (contract-report/v1 section 4) and runs the Result reader.
 */
function moduleInterpreters(id: string): readonly ExtensionInterpreterId[] {
  if (id === CONTRACT_REPORT_MANIFEST.id)
    return ["contract-report", "result-root"];
  return BUILTIN_MODULE_INTERPRETERS[id] ?? [];
}

/**
 * The seven built-in modules, registered by default: agent-action-capsule's
 * seven built-in shapes, with the contract-report module in place of
 * `aac.builtin.result-contract-report/v0` (contract-report/v1 section 4).
 */
export const BUILTIN_PRESENTATIONS: readonly PresentationModule[] =
  Object.freeze([
    reportRowsModule,
    contractReportModule,
    resultModule,
    evaluationSummaryGraphModule,
    noAggregateModule,
  ] as PresentationModule[]);

/** A fresh registry holding the seven built-in modules. */
export function createPresentationRegistry(): PresentationRegistry {
  const registry = new PresentationRegistry();
  for (const module of BUILTIN_PRESENTATIONS) registry.register(module);
  return registry;
}

const defaultRegistry = createPresentationRegistry();

/**
 * The built-in sections: modules resolved after the page module, in their
 * own registry, and rendered after its content. One today, the composition
 * section; see BUILTIN_MANIFEST_COMPOSED for why it is not a page module.
 */
export const BUILTIN_SECTIONS: readonly PresentationModule[] = Object.freeze([
  composedSectionModule,
] as PresentationModule[]);

/**
 * A fresh section registry holding the built-in sections. The section
 * registry applies the presentation ABI as the page registry does: under a
 * `runtime` that refuses a section, the section is registered as refused,
 * never drawn, and every page it matches names it.
 */
export function createSectionRegistry(
  runtime?: PresentationRuntime,
): PresentationRegistry {
  const registry = new PresentationRegistry(runtime);
  for (const module of BUILTIN_SECTIONS) registry.register(module);
  return registry;
}

const defaultSections = createSectionRegistry();

/**
 * Register a module with the registry `renderEvidenceGraph` uses by default
 * (the module-slot entry point). Throws when its manifest is malformed,
 * dead, a duplicate, or co-matchable with a registered module of its tier.
 * A module whose `presentation_api` this runtime does not implement (or
 * whose `runtime_min` it does not meet) is registered as refused: it is
 * never selected, and every page it would have rendered names it.
 */
export function registerPresentation(
  module: PresentationModule,
): PresentationRegistration {
  return defaultRegistry.register(module);
}

/** Resolve over the default registry (spec section 4.3). */
export function resolvePresentation(
  context: VerifiedBundleContext,
  audience: string = DEFAULT_AUDIENCE,
  format: PresentationFormat = DEFAULT_FORMAT,
): Promise<PresentationResolution> {
  return defaultRegistry.resolve(context, audience, format);
}

/** `"*"`: no particular audience, so only modules serving every audience. */
const DEFAULT_AUDIENCE = "*";
const DEFAULT_FORMAT: PresentationFormat = "html";

export interface RenderEvidenceGraphOptions {
  /**
   * The reader's COSE_Key public keys for ML-DSA records, passed to the
   * verifier, a receipt opened from the page included. Without the key such a
   * record's signature reads not checked, never failed (#1066).
   */
  readonly candidateKeys?: VerifiedBundleContextOptions["candidateKeys"];
  /** Who supplied `candidateKeys`, when the page says so (actionstate#2566). */
  readonly candidateKeysSource?: "page" | "reader";
  /** Resolves the presentation; the default registry when omitted. */
  readonly registry?: PresentationResolver;
  /** Resolves the section after the page; the built-in sections when omitted. */
  readonly sections?: PresentationResolver;
  readonly audience?: string;
  readonly format?: PresentationFormat;
  /** The opening depth handed to the module's host; "L0" when omitted. */
  readonly depth?: PresentationDepth;
  /**
   * The wording pack the page was built with, carried so the page holds
   * the exact words it was built with (presentation only; contract I3).
   * The contract-report module (the outcome and EU AI Act reports) draws
   * its words from it, over its default pack; the other built-in modules
   * use the core's own labels and do not read it.
   */
  readonly wording?: WordingPackInput;
  /**
   * For the line under a report's trust statement and Technical details:
   * when the checks ran (`checkedAt`; the runtime stamps the time of this
   * draw when none is given, so a page built without a script names the
   * time it was built) and whose copy it is (`copy`: a private copy prints
   * the reader's zone, a shared one UTC; default private).
   */
  readonly trust?: TrustOptions;
  /**
   * The compiled Evidence Contract the page was built with (its exact text
   * and `contract_sha256`). The contract-report module reads each row's
   * requirement tier from it; the verification page states its id, version
   * and digest. Checked again here: a contract that does not check is not
   * read, the module draws the page as it does with none, and the
   * verification page says why.
   */
  readonly contract?: ContractInput;
  /**
   * Chart specs (docs/design/chart-spec.md), drawn in L1 in this order. Each
   * is checked against the dataset the Result names before it is drawn; a
   * spec that fails is replaced by the core's notice, never drawn.
   */
  readonly charts?: readonly unknown[];
  /**
   * The page is serialized to run no script (the `static` packaging,
   * presentation-builder.ts): a report draws its views as native toggles,
   * not radios (capsule-viewer#801, docs/design/report-views.md section 6).
   */
  readonly noScript?: boolean;
  /**
   * The deal receipts the page carries, for a report whose claims are deals
   * (capsule-viewer#228): each deal's receipt bundle as the JSON text the node
   * served, by deal id (`receiptDeals`); `null` for a deal whose
   * receipt the holder's disclosure policy keeps off the page on purpose;
   * `{ state: "not-closed" }` for a deal that had no settlement or delivery
   * when the page was built, so it has no receipt yet (capsule-viewer#358). The contract-report
   * module's `generic` grouping puts an "Open receipt" control under each such
   * claim whose deal is here, and says "receipt not carried with this page"
   * for one whose deal is not. Opening one verifies that bundle with the
   * runtime's verifier and draws it with the receipt module the page also
   * carries (`capsulectl.deal-view/v0` or its composed variant); a bundle no
   * such module accepts is not drawn. Absent, no claim gets a receipt line.
   */
  readonly receipts?: Readonly<Record<string, DealReceiptEntry>>;
  /**
   * Each claim's deal, by claim id, as the page's builder decided it:
   * evidencebook's report reads a claim's deal from the subject of the
   * records it cites, else its id's part before `::` (evidencebook#116,
   * subject convention v0; evidencebook report.dealOf owns the rule).
   * Given, a claim gets the receipt line of its deal here and none when it is
   * not here; absent, a claim's deal is its id's part before `::`, as pages
   * built before it read. Read only with `receipts`.
   */
  readonly receiptDeals?: Readonly<Record<string, string>>;
  /**
   * capsulectl's own report of this bundle (`capsulectl deal verify --bundle`,
   * `capsule-cli-result/v1`), for an x-deal-v1 copy whose report this page
   * cannot check itself (#405). Read only when it is this bundle's
   * (verifier-report.ts): a pass lets the receipt draw, saying capsulectl
   * reported it and the page did not check it; a fail refuses the copy, and
   * so does a report naming another bundle digest (#1135).
   */
  readonly verifierReport?: unknown;
  /**
   * What the holder chose, one full phrase for each answer ("you chose Buy anyway"), as `deal report --html` hands it
   * over (evidencebook `capsulectlDealPage.you_chose`, capsule-viewer#1438). Drawn on the holder's own x-deal-v1 receipt
   * only: a shared copy, a carried copy or any other page draws none of it. An empty list draws nothing, and does not
   * say that no act is sealed (a standing intent seals an act with no choice).
   */
  readonly youChose?: readonly string[];
  /**
   * The person's latest answer is a no (`choice: hold`, `approver: user`) and nothing is sealed, as `deal report --html`
   * knows it (Sherlock, Buzz 5462c23d). On the holder's own receipt still on "Not started" the headline then says "You said
   * no" and the "you chose" lines give way to one line, "No order or payment is recorded."; a shared copy keeps "Not started".
   */
  readonly youSaidNo?: boolean;
  /**
   * Whole sentences the producer words and chooses per copy (how the rules were approved, why a shop was admitted), as
   * `deal report --html` hands them over (`capsulectlDealPage.approval_notes`, #2706). Each non-empty string is drawn as
   * its own note under the heading of an x-deal-v1 receipt, own and shared copies, as text; the page words nothing.
   */
  readonly approvalNotes?: readonly string[];
  /**
   * The rows a model judged over this deal's bundle, as `deal report --html --judged` hands them over
   * (`capsulectlDealPage.judged`, actionstate#2876): `{model, rows: [{label, verdict, answered_by, rationale}]}`.
   * Drawn as text on the holder's own x-deal-v1 receipt only, labelled by who answered; unsigned, and it changes nothing.
   */
  readonly judged?: unknown;
  /**
   * The deal terms pack the signed offer names, `{id, version, definition_digest}`, as evidencebook passes it through
   * `boot` (capsule-viewer#1647, Sherlock2's ruling in evidencebook#1727): present only when the offer names a pack.
   * An x-deal-v1 receipt says it on one line, on a shared copy too. Anything else (a missing or empty id or version, a
   * digest that is not 64 lowercase hex) draws nothing.
   */
  readonly termsPack?: unknown;
  /**
   * A countersigned copy of the holder's own deal book and the countersigner
   * rows to resolve its signer under (`{bundle, countersigners}`), for an
   * x-deal-v1 copy capsulectl passed (#456). The page checks it itself
   * (countersigned-copy.ts) and fills the receipt's COUNTERSIGNED stamp only
   * when every check passes; otherwise it is ignored.
   */
  readonly countersignedCopy?: CountersignedCopyInput;
  /**
   * The holder's own sealed offer record for an x-deal-v1 copy capsulectl
   * passed (`{"x-deal-v1": block, "body": ...}`, as evidencebook seals it),
   * for the receipt's item (#461). It is passed to the receipt module
   * unchecked; the module draws the offer's `terms.item` only when the
   * record's SHA-256 over its JCS bytes is the digest the copy's own sealed
   * agreement cites as its `offer`. Otherwise it is ignored.
   */
  readonly dealOffer?: unknown;
  /**
   * On the holder's own x-deal-v1 page: the orders a check paused (`{check_id, at, action, result, reasons, limits,
   * amount_minor, currency, answer}` each), from the holder's journal and signed by nothing (#2395). Drawn as the
   * holder's own note; never on a shared copy.
   */
  readonly heldOrders?: unknown;
  /**
   * The exact command that checks this file outside the page, shown when
   * this viewer cannot verify it (see {@link renderUnableToVerify}).
   */
  readonly verifyCommand?: string;
  /**
   * A guest run, which takes no dispute (#1110): the x-deal-v1 deal receipt
   * then announces no window and offers no dispute or challenge, and
   * says so in their place. What the records carry is still shown, and the
   * records themselves are unchanged. Any value that is not a boolean or
   * undefined is refused: `renderEvidenceGraph` rejects and draws nothing.
   */
  readonly guestRun?: boolean;
  /**
   * The host's own text for running a full verifier (for example its
   * command line), shown as plain text at the end of the verification page's
   * check lists, after the core's neutral pointer when there is one. It is how
   * a page names a command that re-checks it without the page: the neutral
   * core names none itself (#532). Presentation only: it changes no list and
   * no result. Omitted, only the pointer is shown, and only when something
   * was not checked.
   */
  readonly verifierHint?: string;
  /**
   * For a Result over a case set (capsule-viewer#828): each case's UTC day
   * (`YYYY-MM-DD`) by the id of the `case_bundle` record a claim cites, as
   * evidencebook's report build decides it (the day of the case's first
   * source row). A conversation is drawn under its case's day in place of
   * the day its cited reports state; the page invents no day. An entry that
   * is not a calendar day is ignored; a Result whose claims cite none of
   * these records is dated as before.
   */
  readonly caseDays?: Readonly<Record<string, string>>;
  /**
   * The page builder's statement that this page's data is a sample (#2416 B),
   * the one flag the history pages read as `input.holder.demo`, as a page
   * option for a case-set page: the page draws "Sample data (marked by the
   * publisher)" and never infers it from anything sealed.
   */
  readonly demo?: boolean;
  /**
   * Whose copy the record pages (level 3) are written for: `own` is the
   * holder's own preview, in the second person; `shared` (the default) is a
   * copy that was shared, in the third person.
   */
  readonly voice?: RecordVoice;
}

/** The page's contract: checked, refused with its reason, or not given. */
interface PageContract {
  readonly checked?: CheckedContract;
  readonly refused?: { readonly sha256: string; readonly reason: string };
}

async function pageContract(
  given: ContractInput | undefined,
): Promise<PageContract> {
  if (given === undefined) return {};
  try {
    return { checked: await checkContractInput(given) };
  } catch (err) {
    if (!(err instanceof ContractError)) throw err;
    return {
      refused: {
        sha256: /^[0-9a-f]{64}$/u.test(given.sha256)
          ? given.sha256
          : "(not a SHA-256)",
        reason: err.message,
      },
    };
  }
}

interface ChartDigest {
  readonly sha256: string;
  /** The refusal reason, once the chart was checked and not drawn. */
  refused?: string;
}

async function chartDigestsOf(
  charts: readonly unknown[] | undefined,
): Promise<ChartDigest[]> {
  const out: ChartDigest[] = [];
  for (const spec of charts ?? []) {
    try {
      out.push({ sha256: await jsonDigest(spec) });
    } catch (err) {
      // A number JCS has no form for: the checker refuses that spec, and the
      // page goes on with the rest.
      if (
        !(err instanceof JcsFloatError || err instanceof JcsUnsafeIntegerError)
      )
        throw err;
      out.push({ sha256: "uncomputable" });
    }
  }
  return out;
}

/**
 * Check every chart against the Result's dataset and draw it, or the core's
 * notice for a chart that fails (chart-spec.ts). The page runtime checks
 * again here even when the builder already did: a page that reaches a reader
 * with a mismatch never shows the chart.
 */
/** The dating note the core drew under its first checked calendar, if any (#942). */
function coreDatingOf(charts: Element | undefined | null): string | undefined {
  return (
    charts?.querySelector('figure[data-view="calendar"] [data-dating]')
      ?.textContent ?? undefined
  );
}

/** `isCaseSet` with this render's case days, on its own copy of the root. */
function isCaseSetWith(
  sealed: ResultRoot,
  caseDays: CaseDays | undefined,
): boolean {
  const result: ResultRoot = { ...sealed };
  registerCaseDays(result, caseDays);
  return isCaseSet(result);
}

/** The total the exceptions table's shares are of: the headline's conversations, or null where one is not one case (#3496). */
function shareTotalOf(result: ResultRoot): number | null {
  const model = outcomeModelOf(result, { percentages: false });
  const judged = new Set(model.conversations.map((c) => c.conversationId));
  return eachUnitIsACase(result, judged) ? model.totalCount : null;
}

/** The Result's dating statement on a case-set page, or undefined when its days need none. */
function caseDatingNote(
  sealed: ResultRoot,
  caseDays: CaseDays | undefined,
  words: Words,
): string | undefined {
  // This render's own root, as renderContractReport makes one: case days
  // are registered per render, never on the root a context caches.
  const result: ResultRoot = { ...sealed };
  registerCaseDays(result, caseDays);
  const model = outcomeModelOf(result, { percentages: false });
  return datingStatement(model.dating, model.totalCount, words);
}

/** The Technical details row that names the layout, its digest, and what was set aside or did not fit. */
function layoutRow(
  w: Words,
  plan: PagePlan,
): readonly (readonly [string, string])[] {
  const said = statementOf(plan);
  const base = { id: said.layout.layout.id, sha256: said.layout.layout.sha256 };
  const value =
    said.kind === "drew"
      ? w.t("technical.about.layout.value", base)
      : said.kind === "unfit"
        ? w.t("technical.about.layout.unfit", base)
        : w.t("technical.about.layout.set-aside", {
            ...base,
            namedId: said.named.layout.id,
            namedSha256: said.named.layout.sha256,
            reason: said.reason,
          });
  // The obligation a drawn layout leaves out is named here: the card's line gives no raw id.
  const left =
    plan.outcome.kind === "layout" ? plan.outcome.missing : undefined;
  return [
    [w.t("technical.about.layout"), value],
    ...(left === undefined
      ? []
      : [
          [
            w.t("technical.about.layout.missing"),
            left.obligation ?? left.code,
          ] as const,
        ]),
  ];
}

/** The plan for the page this render draws, when its chosen module is the contract report; none for any other page. */
function pagePlanOf(
  selected: { module: PresentationModule; model: unknown } | undefined,
  choice: PackChoice | undefined,
  caseSet: boolean,
): PagePlan | undefined {
  if (selected === undefined) return undefined;
  if (selected.module !== contractReportModule) return undefined;
  const model = selected.model as ContractReportModel;
  return planPage(choice?.layout, choice?.own ?? true, model.result, caseSet);
}

/** The Result cites a rule the page's contract marks informational. */
function informationalClaims(
  result: ResultRoot | undefined,
  contract: CheckedContract | undefined,
): boolean {
  const tierOf =
    result === undefined ? undefined : tierReader(result, contract);
  return (
    result !== undefined &&
    tierOf !== undefined &&
    result.claims.some(
      (c) => tierOf(c.contractRef, c.requirementRef) === "informational",
    )
  );
}

async function drawCharts(
  context: VerifiedBundleContext,
  result: ResultRoot | undefined,
  charts: readonly unknown[],
  digests: ChartDigest[],
  words: Words,
  caseSet: boolean,
  caseDays?: CaseDays,
  /** The page's contract marks a rule the Result cites informational (the calendar's legend says what that does to a day). */
  informational = false,
): Promise<HTMLElement> {
  // A case-set page's days (case-day.ts): its calendar says "No cases" on a
  // day with none and drops the Time column of rows dated by day.
  const found =
    result === undefined ? undefined : caseSetDaysOf(result, caseDays);
  // How the days are dated, said once under a calendar (#942): the same
  // statement the report cards make, from the same Result and case days.
  const dated =
    found === undefined ? undefined : caseDatingNote(result!, caseDays, words);
  // The calendar's Week column: each week's sealed blind checks (#963), on
  // a page that carries the case-set notice, as the case-set look is.
  // Re-grades the Result states as awaiting their summary are sealed but
  // not yet in a calibration claim: the sealed raters are still named, and
  // no other week says "none sealed" (#1004, #1200).
  const awaiting = result !== undefined && regradesAwaiting(context, result);
  const raters =
    found === undefined || !caseSet ? undefined : blindChecksOf(result!);
  const cases =
    found === undefined
      ? found
      : {
          ...found,
          ...(dated === undefined ? {} : { note: dated }),
          ...(raters === undefined ? {} : { raters, awaiting }),
        };
  let dataset: ChartDataset | undefined;
  let invalid: ChartRefusal | undefined;
  try {
    dataset =
      result === undefined ? undefined : await chartDatasetOf(context, result);
  } catch (err) {
    if (!(err instanceof ChartRefusal)) throw err;
    invalid = err;
  }
  const parts = charts.map((spec, i) => {
    try {
      if (invalid !== undefined) throw invalid;
      return isView(spec)
        ? renderView(
            checkView(spec, dataset),
            i,
            digests[i]!.sha256,
            words,
            cases,
            informational,
          )
        : renderChart(checkChart(spec, dataset), i, digests[i]!.sha256, words);
    } catch (err) {
      if (!(err instanceof ChartRefusal)) throw err;
      digests[i]!.refused = err.reason;
      return renderChartRefused(i, err.reason, words);
    }
  });
  return renderCharts(parts);
}

/**
 * Whether the Result states re-grades awaiting their calibration summary
 * (evidencebook-skills' `x-human-regrades` state `rated_awaiting_summary`):
 * sealed ratings no calibration claim cites yet, so the page never says no
 * blind check was sealed (#1004).
 */
function regradesAwaiting(
  context: VerifiedBundleContext,
  result: ResultRoot,
): boolean {
  const regrades = resultDocument(context, result)?.["x-human-regrades"];
  return (
    typeof regrades === "object" &&
    regrades !== null &&
    (regrades as { state?: unknown }).state === "rated_awaiting_summary"
  );
}

/**
 * True when the rendered page module checked the producer signature of the
 * records it cites as signers: the built-in Result page, on a Close (or a
 * record linking to it) that carries a `key_id` (result-root.ts `signerOf`).
 */
function citesCheckedSigners(
  selected: { module: PresentationModule; model: unknown } | undefined,
): boolean {
  if (selected === undefined || selected.module !== resultModule) return false;
  return (selected.model as ResultRoot).claims.some(
    (claim) =>
      claim.close !== undefined &&
      (claim.close.keyId !== undefined ||
        [...claim.close.links, ...claim.close.ignored].some(
          (link) => link.keyId !== undefined,
        )),
  );
}

const OUTCOME_CHROME = "oi";
const COMPLIANCE_CHROME = "cc";

/**
 * A report that leaves slots for the core's charts gets them there, and
 * each slot that receives charts is told, so it can add its own marks to
 * the calendar's day cells (the EU obligations page, #943). A page of views
 * (capsule-viewer#801) leaves one slot per view, `all`, `day` and
 * `obligation`, and each chart goes to the view of its kind; a page with one
 * unnamed slot gets every chart there. A page with no slot keeps its charts
 * at the head of L1; with no charts, every slot is removed.
 */
function placeChartsInSlot(
  host: { readonly L0: HTMLElement; readonly L1: HTMLElement },
  charts: HTMLElement | undefined,
  context: VerifiedBundleContext,
  specs: readonly unknown[] = [],
): void {
  const slots = [
    ...host.L0.querySelectorAll<HTMLElement>("[data-charts-slot]"),
    ...host.L1.querySelectorAll<HTMLElement>("[data-charts-slot]"),
  ];
  if (slots.length === 0) return;
  if (charts === undefined || charts.parentElement === null) {
    for (const slot of slots) slot.remove();
    return;
  }
  // Each disclosed `case` record's case: what a calendar's activity count
  // cites on a case-set page (evidencebook-skills run_case_set.py).
  const caseOf = new Map<string, string>();
  for (const record of context.records) {
    const header = disclosureOf(context, record.capsule_id, "agent_input");
    if (header.state !== "disclosed") continue;
    const payload = header.payload as Record<string, unknown> | null;
    const statement = payload?.["statement"] as Record<string, unknown> | null;
    if (
      payload?.["record_type"] === "case" &&
      typeof statement?.["case"] === "string"
    )
      caseOf.set(record.capsule_id, statement["case"]);
  }
  const placed = (slot: HTMLElement): void => {
    slot.dispatchEvent(
      new CustomEvent<ChartsPlaced>(CHARTS_PLACED_EVENT, {
        detail: { caseOf },
      }),
    );
  };
  const byView = new Map(
    slots.map((slot) => [slot.dataset.chartsSlot ?? "", slot] as const),
  );
  if (!byView.has("all")) {
    // One slot (the EU obligations page with no views): every chart there.
    const slot = slots[0]!;
    slot.append(charts);
    placed(slot);
    return;
  }
  // A page of views (capsule-viewer#801): each chart in the view of its
  // kind, by its figure's kind or, for a refused entry, its spec's; a
  // plain chart, and an entry whose kind cannot be read, in All obligations.
  const viewOf = (part: HTMLElement): string => {
    let kind = part.dataset.view;
    if (kind === undefined) {
      const spec = specs[Number(part.getAttribute(CHART_ATTRIBUTE))];
      const view =
        typeof spec === "object" && spec !== null
          ? (spec as Record<string, unknown>)["view"]
          : undefined;
      if (typeof view === "string") kind = view;
    }
    return kind === "calendar" || kind === "timeline" || kind === "by-period"
      ? "day"
      : kind === "co-failure"
        ? "obligation"
        : "all";
  };
  const style = charts.querySelector(":scope > style");
  const sections = new Map<string, HTMLElement>();
  for (const part of [...charts.children] as HTMLElement[]) {
    if (part === style) continue;
    const view = viewOf(part);
    let section = sections.get(view);
    if (section === undefined) {
      section = charts.cloneNode(false) as HTMLElement;
      if (style !== null) section.append(style.cloneNode(true));
      sections.set(view, section);
    }
    section.append(part);
  }
  charts.remove();
  // A view the page does not offer (the Outcomes and EU pages have no By
  // obligation view, #2421) has no slot: its charts go to the All slot, so a
  // chart is never dropped for lack of a view.
  for (const [view, section] of sections) {
    const slot = byView.get(view) ?? byView.get("all")!;
    slot.append(section);
    placed(slot);
  }
}

function presentationServices(
  context: VerifiedBundleContext,
): PresentationServices {
  return Object.freeze({
    details(summary: string, open = false): HTMLDetailsElement {
      const details = document.createElement("details");
      if (open) details.open = true;
      details.append(element("summary", summary));
      return details;
    },
    badge(state: PresentationBadgeState): HTMLElement {
      const badge = element("span", state);
      badge.dataset.badge = state;
      return badge;
    },
    firstScreen(model: FirstScreenModel): HTMLElement {
      return renderFirstScreen(document, model);
    },
    disclosure(
      capsuleId: string,
      member: "agent_input" | "agent_output",
    ): DisclosureState {
      return disclosureOf(context, capsuleId, member).state;
    },
  });
}

// The refusal for a verified bundle whose presentation could not be resolved
// (an ambiguity) or failed (a module threw while rendering): the core's
// words, no module content, the verification page below (contract I1).
const PRESENTATION_REFUSALS = {
  "presentation-unresolved":
    "The presentation for this bundle could not be resolved. No presentation content is shown; the verification page below lists the checks.",
  "presentation-failed":
    "The presentation for this bundle failed. No presentation content is shown; the verification page below lists the checks.",
} as const;

/**
 * Render a bundle into `root`. `countersigners` is the stamp's countersigner
 * source: the only way a verified, independent countersignature gets a name.
 * Omitted, the context's own source is used (see
 * `buildVerifiedBundleContext`); with neither, every independent signer
 * renders as unlisted. The emitted report.html shell passes a bare bundle
 * and no list; a host page that holds a list passes it here or builds the
 * context with it (see `pinnedCountersignerSource` to load one against a
 * pinned digest).
 *
 * Given a bundle, it is verified once here; given a context, its one
 * verification run is reused. The page shape comes from the presentation
 * registry: `resolve(context, audience, format)` picks one module by its
 * manifest, and the page is the header, the banner, that module's content
 * and the verification page.
 */
export async function renderEvidenceGraph(
  context: VerifiedBundleContext,
  root: HTMLElement,
  countersigners?: CountersignerSource,
  options?: RenderEvidenceGraphOptions,
): Promise<void>;
export async function renderEvidenceGraph(
  bundle: unknown,
  root: HTMLElement,
  countersigners?: CountersignerSource,
  options?: RenderEvidenceGraphOptions,
): Promise<void>;
export async function renderEvidenceGraph(
  input: unknown,
  root: HTMLElement,
  countersigners?: CountersignerSource,
  options: RenderEvidenceGraphOptions = {},
): Promise<void> {
  // Read once and handed down on its own, so no later read can differ from the one checked; and refused before anything
  // is drawn: a bad value must never fall back to the page that offers a dispute.
  const { guestRun } = options;
  if (guestRun !== undefined && typeof guestRun !== "boolean")
    throw new TypeError("guestRun must be true, false or undefined");
  // With no SHA-256 nothing can be verified: say so, never "failed".
  if (!isVerifiedBundleContext(input) && digestCapability() === "none") {
    renderUnableToVerify(
      root,
      options.verifyCommand === undefined
        ? {}
        : { verifyCommand: options.verifyCommand },
    );
    addRecordScope(root);
    return;
  }
  // The re-check command names the file the reader has open (actionstate#3331).
  const hint = options.verifierHint;
  const opened =
    typeof hint === "string"
      ? commandForOpenedFile(hint, root.ownerDocument.defaultView?.location)
      : hint;
  const candidateKeys = snapshotCandidateKeys(options.candidateKeys);
  // Everything below, the half check and an embedded receipt included, reads this snapshot, never the caller's array.
  // The options with the snapshot in place of the caller's array. Own properties are copied as descriptors, not read, so a
  // getter (guestRun's, read once above) is not called again; guestRun itself travels as the argument.
  const given = options.verifyCommand;
  const command =
    typeof given === "string"
      ? commandForOpenedFile(given, root.ownerDocument.defaultView?.location)
      : given;
  if (candidateKeys !== undefined || opened !== hint || command !== given) {
    const { guestRun: _read, ...own } =
      Object.getOwnPropertyDescriptors(options);
    options = Object.defineProperties(
      Object.create(
        Object.getPrototypeOf(options),
      ) as RenderEvidenceGraphOptions,
      {
        ...own,
        ...(candidateKeys === undefined
          ? {}
          : { candidateKeys: { value: candidateKeys, enumerable: true } }),
        ...(opened === hint
          ? {}
          : { verifierHint: { value: opened, enumerable: true } }),
        ...(command === given
          ? {}
          : { verifyCommand: { value: command, enumerable: true } }),
      },
    );
  }
  if (isVerifiedBundleContext(input)) {
    // A context built by the caller: the keys it is drawn with reach its carried copies too.
    rememberCandidateKeys(input.bundle, candidateKeys);
    return renderVerifiedContext(
      countersigners === undefined
        ? input
        : withCountersigners(input, countersigners),
      root,
      options,
      guestRun === true,
    ).then(() =>
      offerReaderKey(
        input,
        root,
        countersigners,
        options,
        guestRun === true,
        false,
      ),
    );
  }
  // Verify first. Until the verification result is in hand the page shows
  // `checking` and nothing else, and no module is consulted for a bundle
  // that did not verify. A render that rejects while its own `checking` is
  // still shown puts back what `root` held before the first of the renders
  // still checking on it began, so it still draws nothing. When another
  // render on the same root is still checking, its `checking` is put back
  // instead; another render's `checking` that has ended never is.
  const group = checkingRenders.get(root) ?? {
    before: [...root.childNodes],
    active: new Set<HTMLElement>(),
  };
  checkingRenders.set(root, group);
  const { active } = group;
  const checking = renderChecking(root);
  active.add(checking);
  try {
    const verifiedContext = await buildVerifiedBundleContext(input, {
      ...(countersigners === undefined ? {} : { countersigners }),
      ...(candidateKeys === undefined ? {} : { candidateKeys }),
    });
    rememberCandidateKeys(verifiedContext.bundle, candidateKeys);
    // This runtime ran the checks just now: the report's closing line names
    // that time (#595). A host that gives its own `checkedAt` keeps it.
    const checkedAt =
      options.trust?.checkedAt instanceof Date
        ? options.trust.checkedAt
        : new Date();
    // As `{ ...options }`, but without reading guestRun again: any binding or spread of it would.
    const rest = Object.fromEntries(
      Object.keys(options)
        .filter((key) => key !== "guestRun")
        .map((key) => [key, options[key as keyof RenderEvidenceGraphOptions]]),
    ) as RenderEvidenceGraphOptions;
    await renderVerifiedContext(
      verifiedContext,
      root,
      { ...rest, trust: { ...options.trust, checkedAt } },
      guestRun === true,
    );
    await offerReaderKey(
      verifiedContext,
      root,
      countersigners,
      options,
      guestRun === true,
      true,
    );
  } catch (err) {
    if (checking.parentNode === root) {
      const other = [...active].find((node) => node !== checking);
      if (other !== undefined) root.replaceChildren(other);
      else root.replaceChildren(...group.before);
    }
    throw err;
  } finally {
    active.delete(checking);
    if (active.size === 0) checkingRenders.delete(root);
  }
}

const rootsWithPageKeys = new WeakSet<HTMLElement>();

/** The reader's own ML-DSA keys: the page is drawn again with them in place of the page's (actionstate#2566). */
async function offerReaderKey(
  context: VerifiedBundleContext,
  root: HTMLElement,
  countersigners: CountersignerSource | undefined,
  options: RenderEvidenceGraphOptions,
  guestRun: boolean,
  /** The keys in `options` are the ones `context` was verified with. */
  verifiedHere: boolean,
): Promise<void> {
  if (guestRun) return;
  // A context the caller verified may have used other keys: say nothing of whose.
  const source = verifiedHere ? options.candidateKeysSource : undefined;
  if (source === "page") rootsWithPageKeys.add(root);
  const pageHadKeys = rootsWithPageKeys.has(root);
  const used = options.candidateKeys && [...options.candidateKeys];
  await addReaderKeyControl(
    context,
    root,
    source,
    pageHadKeys,
    used,
    options.noScript === true
      ? undefined
      : async (keys) => {
          const next: RenderEvidenceGraphOptions = {
            ...options,
            guestRun,
            // A second load adds to the reader's keys: a deal has one per party.
            candidateKeys: [
              ...(source === "reader" ? (options.candidateKeys ?? []) : []),
              ...keys,
            ],
            candidateKeysSource: "reader",
          };
          await renderEvidenceGraph(context.bundle, root, countersigners, next);
        },
  );
}

// The side margins are not in FRAME_LOOK: the shell centres the page root and
// the bar with `auto` margins, and a computed `auto` margin is its used
// width, which moves by half a classic scrollbar when a module's content
// makes the page scroll. They are compared to within SIDE_MARGIN_SLACK
// instead, a constant no module's stylesheet can change: a module that moves
// the banner by more is still caught. It assumes a classic scrollbar of up to
// 18 CSS px (a native 17px at zoom 100%); at a very low page zoom the
// scrollbar is wider in CSS px, and an honest module that makes the page
// scroll is then discarded, which fails closed.
const SIDE_MARGINS = ["margin-left", "margin-right"] as const;
const SIDE_MARGIN_SLACK = 9;
// The paddings and border widths: a module that widens them pushes the words
// inside out of view.
const BOX_EDGES = ["top", "right", "bottom", "left"].flatMap((side) => [
  `padding-${side}`,
  `border-${side}-width`,
]);
// On the root's ancestors, which in the embedded format are the host page's
// own elements, the offsets, paddings, border widths and a transform's
// translation are compared to within the same slack: a host that places its
// widget with `left: 50%`, `translateX(-50%)` or a percentage margin or
// padding resolves them to used px that move with the scrollbar too. A
// positioned element's `top` and `left` resolve to where it is, whichever of
// its offsets set that, so they stand for `right` and `bottom`, whose used px
// follow the height of the module's content and are not compared. A module can
// therefore still shift the banner by up to SIDE_MARGIN_SLACK per offset of
// each ancestor; `position` and a transform that was `none` are compared
// exactly. Those shifts add up, so where the bar sits in the document is
// bounded too: it may not rise by more than SIDE_MARGIN_SLACK, nor move
// sideways by more than one assumed classic scrollbar, twice
// SIDE_MARGIN_SLACK (a widget a host floats right moves by all of it).
// Downward is left to the per-ancestor caps, since a scrollbar only narrows
// the page and so pushes reflowing host content above the widget down; the
// caps keep a module from pushing the banner off the first screen, under
// fixed content of its own, through an ancestor. A host that centres a
// growing widget vertically lifts the banner by itself; an honest module there
// is discarded, which fails closed.
const ANCESTOR_OFFSETS = [
  "top",
  "left",
  "margin-top",
  "margin-bottom",
  ...BOX_EDGES,
] as const;
const ANCESTOR_UNCOMPARED = ["right", "bottom"];
type FrameLook = {
  readonly look: string;
  readonly offsets: readonly number[];
  readonly place: readonly [number, number];
  /** How far below the top of L0 the core strip starts, in viewport px; 0 with no strip. */
  readonly below: number;
  readonly readable: "yes" | "no" | "unseen";
  readonly clips: readonly {
    readonly width: number;
    readonly height: number;
    readonly bar: number;
  }[];
};
// `a` is the frame now, `b` as it was before the module rendered. Words a
// reader sees where the page is now must not be covered or clipped (see
// readable), unless they already were before the module rendered: a host
// that covered or clipped the widget itself is no module's doing.
const sameLook = (a: FrameLook, b: FrameLook): boolean =>
  a.look === b.look &&
  (a.readable !== "no" || b.readable === "no") &&
  a.clips.length === b.clips.length &&
  a.clips.every(
    (box, i) =>
      box.width >= b.clips[i]!.width - 2 * SIDE_MARGIN_SLACK &&
      box.height >=
        b.clips[i]!.height - Math.max(0, box.bar - b.clips[i]!.bar) - 1,
  ) &&
  Math.abs(a.place[0] - b.place[0]) <= 2 * SIDE_MARGIN_SLACK &&
  Math.abs(a.below - b.below) <= SIDE_MARGIN_SLACK &&
  a.place[1] - b.place[1] >= -SIDE_MARGIN_SLACK &&
  a.offsets.length === b.offsets.length &&
  a.offsets.every((m, i) => Math.abs(m - b.offsets[i]!) <= SIDE_MARGIN_SLACK);

// The computed properties of the banner frame a module's stylesheet must not
// change (see looks in renderVerifiedContext): what decides whether the
// banner and its details line are shown, where, and whether their words can
// be read. Layout sizes are left out, since a module's content can change
// them without touching the frame.
const FRAME_LOOK = [
  "display",
  "visibility",
  "opacity",
  "color",
  "background-color",
  "background-image",
  "font-size",
  "text-indent",
  "position",
  "top",
  "left",
  "right",
  "bottom",
  "transform",
  "scale",
  "translate",
  "rotate",
  "zoom",
  "margin-top",
  "margin-bottom",
  ...BOX_EDGES,
  "font-family",
  "-webkit-text-fill-color",
  "clip",
  "clip-path",
  "mask-image",
  "-webkit-mask-image",
  "filter",
  "mix-blend-mode",
  "overflow",
  "max-height",
  "max-width",
  "z-index",
  "content-visibility",
  "contain",
] as const;
const ANCESTOR_LOOK = FRAME_LOOK.filter(
  (name) =>
    name !== "transform" &&
    !(ANCESTOR_OFFSETS as readonly string[]).includes(name) &&
    !ANCESTOR_UNCOMPARED.includes(name),
);

// A computed transform split into its linear part, compared exactly, and its
// translation in px, compared within the slack. Anything else (`none`) is
// compared whole.
function splitTransform(value: string): [string, number[]] {
  const m = /^matrix(3d)?\((.*)\)$/.exec(value);
  if (m === null) return [value, []];
  const n = m[2]!.split(",").map(Number);
  const moves = m[1] === undefined ? [4, 5] : [12, 13, 14];
  return [
    `matrix${m[1] ?? ""}(${n.filter((_, i) => !moves.includes(i)).join(",")})`,
    moves.map((i) => n[i]!),
  ];
}

// Whether a reader sees every word of each part where the page is now: for
// each character other than white space whose box is in the viewport, the
// elements a hit test finds at the box's centre (`elementsFromPoint`) reach
// the character's own element before anything of the root's or in <head>
// that paints over it (see seeThrough): a module's content, or a module's
// rule laying out <head> or <style>. Nothing is scrolled to look. A
// character clipped where the page is now (a hit on an element around it
// first) is passed over: a reader may have scrolled it out of a scrolling
// host, and a module that shrinks a clipping box is caught by its size (see
// clips in looks). The host's other elements are passed over too, so a
// host's own fixed header a reader scrolls under is no module's doing. A set
// of parts none of whose words is seen is "unseen", as is any off a
// laid-out document (jsdom). For the test's duration a
// constructed stylesheet in a layer, which adds no element a module's rule
// could show, makes everything hit-testable, so an overlay with
// `pointer-events: none` is still found, even with an unlayered `!important`;
// one set important inline, or in the module's own layer, is not. Paint the
// browser does not hit-test (an outline, a shadow, a reflection) is not
// found either; see #125 for why this check targets a module's mistakes and
// not a module that sets out to hide the banner.
function readable(
  parts: readonly Element[],
  root: HTMLElement,
): "yes" | "no" | "unseen" {
  const doc = root.ownerDocument;
  const view = doc.defaultView;
  if (view === null || view.navigator.userAgent.includes("jsdom"))
    return "unseen";
  const tree = root.getRootNode() as Document | ShadowRoot;
  const scope = tree === doc ? [doc] : [doc, tree];
  const sheet = new view.CSSStyleSheet();
  sheet.replaceSync(
    "@layer cv-hit-test{*,*::before,*::after{pointer-events:auto!important}}",
  );
  for (const at of scope)
    at.adoptedStyleSheets = [...at.adoptedStyleSheets, sheet];
  // The viewport less its scrollbars: a point under a scrollbar hits nothing.
  const port = doc.scrollingElement ?? doc.documentElement;
  const [width, height] = [port.clientWidth, port.clientHeight];
  const range = doc.createRange();
  let seen = 0;
  try {
    for (const part of parts) {
      const text = doc.createTreeWalker(part, view.NodeFilter.SHOW_TEXT);
      for (let node = text.nextNode(); node !== null; node = text.nextNode()) {
        const own = node.parentElement!;
        let i = 0;
        for (const char of node.textContent ?? "") {
          range.setStart(node, i);
          i += char.length;
          range.setEnd(node, i);
          if (/\s/.test(char)) continue;
          for (const box of range.getClientRects()) {
            const x = box.left + box.width / 2;
            const y = box.top + box.height / 2;
            if (box.width <= 0 || box.height <= 0) continue;
            if (x < 0 || y < 0 || x >= width || y >= height) continue;
            let shown = false;
            for (const hit of tree.elementsFromPoint(x, y)) {
              if (own.contains(hit)) {
                shown = true;
                break;
              }
              // Clipped where it is now, by the host or inside the banner:
              // see clips in looks.
              if (hit.contains(own)) break;
              if (
                (root.contains(hit) || doc.head?.contains(hit) === true) &&
                !seeThrough(hit, view)
              )
                return "no";
            }
            if (shown) seen++;
          }
        }
      }
    }
  } finally {
    for (const at of scope)
      at.adoptedStyleSheets = at.adoptedStyleSheets.filter(
        (other) => other !== sheet,
      );
  }
  return seen > 0 ? "yes" : "unseen";
}

// Whether a hit-tested element paints nothing of its own over what is under
// it: it is transparent (opacity 0, on it or an ancestor), or it has no
// background, border, shadow, backdrop filter, text of its own or generated
// content and is not replaced content, like a module's empty full-page
// container for toasts. A child that does paint is hit-tested on its own.
function seeThrough(element: Element, view: Window): boolean {
  for (let at: Element | null = element; at !== null; at = at.parentElement)
    if (view.getComputedStyle(at).opacity === "0") return true;
  const style = view.getComputedStyle(element);
  const clear = (color: string): boolean =>
    color === "transparent" || /^rgba\(.*,\s*0\)$/.test(color);
  return (
    clear(style.backgroundColor) &&
    style.backgroundImage === "none" &&
    style.boxShadow === "none" &&
    style.backdropFilter === "none" &&
    ["top", "right", "bottom", "left"].every(
      (side) => style.getPropertyValue(`border-${side}-width`) === "0px",
    ) &&
    !REPLACED.has(element.localName) &&
    ![...element.childNodes].some(
      (child) =>
        child.nodeType === 3 && (child.textContent ?? "").trim() !== "",
    ) &&
    ["::before", "::after"].every((pseudo) =>
      ["none", "normal"].includes(
        view.getComputedStyle(element, pseudo).content,
      ),
    )
  );
}
const REPLACED = new Set([
  "img",
  "video",
  "canvas",
  "iframe",
  "object",
  "embed",
  "svg",
  "input",
  "textarea",
  "select",
  "button",
  "meter",
  "progress",
]);

// The linear part of the transforms applied to `element`'s content in the
// viewport: its own and every ancestor's `transform`, `rotate`, `scale` and
// `zoom`. A scroll offset is in its container's own px; this maps it into the
// viewport px the bar's box is in. Every one of these properties is compared
// exactly on the root's ancestors (see looks), so no module can change it.
function linearTransform(element: Element, view: Window): DOMMatrix {
  let matrix = new DOMMatrix();
  for (let at: Element | null = element; at !== null; at = at.parentElement) {
    const style = view.getComputedStyle(at);
    const zoom = Number.parseFloat(style.zoom) || 1;
    const rotate = style.rotate === "none" ? "" : rotateFunction(style.rotate);
    const scale =
      style.scale === "none" ? "" : `scale3d(${scaleArgs(style.scale)})`;
    const transform = style.transform === "none" ? "" : style.transform;
    const local = new DOMMatrix(
      `${rotate} ${scale} ${transform}`.trim() || "none",
    ).scale(zoom, zoom);
    local.m41 = local.m42 = local.m43 = 0;
    matrix = local.multiply(matrix);
  }
  return matrix;
}
function rotateFunction(value: string): string {
  const parts = value.split(/\s+/);
  if (parts.length === 1) return `rotate(${value})`;
  const angle = parts.pop()!;
  const axis =
    parts.length === 1
      ? ({ x: "1 0 0", y: "0 1 0", z: "0 0 1" }[parts[0]!] ?? parts[0]!)
      : parts.join(" ");
  return `rotate3d(${axis.split(" ").join(",")},${angle})`;
}
function scaleArgs(value: string): string {
  const [x, y = x, z = "1"] = value.split(/\s+/);
  return `${x},${y},${z}`;
}

// Whether a box is the containing block of a `position: fixed` box inside
// it, in place of the viewport.
function holdsFixed(style: CSSStyleDeclaration): boolean {
  return (
    style.transform !== "none" ||
    style.translate !== "none" ||
    style.rotate !== "none" ||
    style.scale !== "none" ||
    style.perspective !== "none" ||
    style.filter !== "none" ||
    style.backdropFilter !== "none" ||
    /paint|layout|strict|content/.test(style.contain) ||
    /transform|perspective|filter/.test(style.willChange) ||
    style.containerType !== "normal" ||
    style.contentVisibility === "auto"
  );
}

// Resolves after the next frame and then the timers already due. A frame
// runs its callbacks in the order they were asked for, so this one runs
// after any a module asked for while it rendered, however late a busy page
// draws that frame (#500). A hidden page draws no frames, so while the page
// is hidden a timer stands in for the frame; a page shown again before the
// timer fires waits for its frame after all.
function settled(view: Window): Promise<void> {
  const page = view.document;
  return new Promise((done) => {
    let waiting = true;
    const next = (): void => {
      if (!waiting) return;
      waiting = false;
      page.removeEventListener("visibilitychange", hidden);
      view.setTimeout(done, 0);
    };
    const stillHidden = (): void => {
      if (page.visibilityState === "hidden") next();
    };
    const hidden = (): void => {
      if (page.visibilityState === "hidden")
        view.setTimeout(stillHidden, HIDDEN_MS);
    };
    view.requestAnimationFrame(next);
    page.addEventListener("visibilitychange", hidden);
    hidden();
  });
}
// How long a hidden page's settle waits in place of a frame.
const HIDDEN_MS = 100;

// By root, the renders still verifying on it: their `checking` bars, and
// what the root held before the first of them began.
const checkingRenders = new WeakMap<
  HTMLElement,
  { readonly before: readonly ChildNode[]; readonly active: Set<HTMLElement> }
>();

/**
 * The receipt modules a deal line may open: capsule-viewer's own (go/receipt,
 * the one receipt renderer, #383) and, until evidencebook's pages have moved
 * to them, evidencebook's deal view (`capsulectl/internal/deal/assets`).
 */
const RECEIPT_MODULE_IDS: ReadonlySet<string> = new Set([
  "capsuleviewer.receipt.unilateral/v0",
  "capsuleviewer.receipt.seller/v0",
  "capsuleviewer.receipt.bilateral/v0",
  "capsuleviewer.receipt.deal/v1",
  "capsulectl.deal-view/v0",
  "capsulectl.deal-view-composed/v0",
]);

/**
 * The receipt modules this viewer ships (go/receipt), every kind: on a page
 * one of them draws, the core draws as a receipt page's core (#489). This is
 * not RECEIPT_MODULE_IDS, which admits a receipt carried in a report.
 */
const RECEIPT_PAGE_MODULE_IDS: ReadonlySet<string> = new Set([
  "capsuleviewer.receipt.unilateral/v0",
  "capsuleviewer.receipt.seller/v0",
  "capsuleviewer.receipt.bilateral/v0",
  "capsuleviewer.receipt.deal/v1",
  "capsuleviewer.receipt.provider/v0",
]);

/**
 * The mark a carried receipt's panel bears, so the receipt module draws the
 * copy as one shared in a report rather than as the owner's private file
 * (Sherlock2, ops bc71ecae, #383): the module reads it from its host's
 * ancestors when it renders.
 */
const RECEIPT_CARRIER_ATTRIBUTE = "data-receipt-carrier";

/**
 * The receipt modules that draw capsulectl's witness time of the holder's
 * own book as one line: the x-deal-v1 module, and the x-deal-v0 buyer
 * receipt and seller copy (CV3b).
 */
const BOOK_WITNESS_MODULES: ReadonlySet<string> = new Set([
  "capsuleviewer.receipt.deal/v1",
  "capsuleviewer.receipt.unilateral/v0",
  "capsuleviewer.receipt.seller/v0",
]);

/**
 * The receipt modules whose banner carries no count of checks (#682, #1027):
 * their Checks section is the page's one count ("✓ n passed"), so a second
 * tally above it, in the refused "N of M checks passed" form, would read as
 * a different count. Their banner's details line says its findings in words,
 * never as a verifier token. The frozen x-deal-v0 receipts keep their banner.
 */
const COUNT_FREE_BANNER_MODULES: ReadonlySet<string> = new Set([
  "capsuleviewer.receipt.deal/v1",
  "capsuleviewer.receipt.provider/v0",
]);

/**
 * What the core draws differently on a receipt page (capsule-viewer#489,
 * row 3 of section 7 of docs/design/receipt-view-model.md): capsulectl's
 * answers in its one check list, the one witness line, the ladder once, the
 * receipt pack's record words, and no record time on a copy made for someone
 * else. A page with no receipt module has none of this.
 */
interface ReceiptCore {
  /** capsulectl's passing report of this copy, or null. */
  readonly reading: Extract<VerifierReading, { kind: "pass" }> | null;
  /** capsulectl's book witness, on the holder's own copy drawn for the holder only. */
  readonly bookWitness?: BookWitness;
  /** A copy made for the counterparty or the adjudicator (#482). */
  readonly shared: boolean;
  /**
   * The module left a slot in its Technical details for the core's check card
   * (`data-core-slot`): the card is drawn as a section there, not a toggle (#549).
   */
  readonly inline?: boolean;
  /** The deal receipt's Technical details parts (`data-td-parts`, receipt_core.js technicalParts). */
  readonly parts?: HTMLElement;
  /**
   * The countersigned copy the page checked itself (#456), the same finding
   * the receipt's COUNTERSIGNED stamp reads, so Technical details say what
   * the stamp says (#518).
   */
  readonly countersignedCopy?: CountersignedCopyStamp;
  /**
   * The x-deal-v1 receipt (#682): its first screen draws no witness notice above the headline and no record count in
   * the banner; the Witnessed circle's tip, the check list and Technical details say them. The frozen x-deal-v0
   * receipts keep their banner.
   */
  readonly dealV1?: boolean;
  /** The holder's own copy drawn for the holder: the only page that reads the book's witness check from the verifier's report. */
  readonly ownPage?: boolean;
  /** A receipt whose banner carries no count of checks and no token (COUNT_FREE_BANNER_MODULES). */
  readonly countFreeBanner?: boolean;
  /**
   * The banner's details line as the verifier gave it, tokens and all: on a count-free receipt the banner says it in
   * words, and the checked section keeps this sentence for checkers (#1027).
   */
  readonly bannerDetail?: string;
  /**
   * The receipt module drew its Checks section (`data-surface="trust"`), the page's one count; a receipt that drew only
   * its can't-check line has none, so the checked section keeps its count in view (#1027).
   */
  readonly checksDrawn?: boolean;
}

/** The receipt page's core, or undefined when `module` is no receipt module. */
function receiptCoreOf(
  module: PresentationModule | undefined,
  context: VerifiedBundleContext,
  reading: VerifierReading | null,
  root: HTMLElement,
  countersignedCopy: CountersignedCopyStamp | null,
): ReceiptCore | undefined {
  if (module === undefined || !RECEIPT_PAGE_MODULE_IDS.has(module.manifest.id))
    return undefined;
  const pass = reading?.kind === "pass" ? reading : null;
  const audience = sealedAudience(context);
  // The holder's own copy drawn for the holder: the conditions the module's
  // own line had (#424, receipt_core.js ownPage), so no shared copy and no
  // copy carried in a report or shown as a page shows the holder's time.
  const ownPage =
    BOOK_WITNESS_MODULES.has(module.manifest.id) &&
    audience === "keep" &&
    !sharedCarrierOf(root);
  const book = ownPage ? bookWitnessOf(pass) : undefined;
  return {
    reading: pass,
    ...(ownPage ? { ownPage } : {}),
    // Marked for the x-deal-v1 receipt, whose witness line says one zone (D1); the frozen x-deal-v0 receipts keep theirs.
    ...(book === undefined
      ? {}
      : {
          bookWitness:
            module.manifest.id === "capsuleviewer.receipt.deal/v1"
              ? { ...book, r1: true }
              : book,
        }),
    shared:
      audience === "counterparty" ||
      audience === "adjudicator" ||
      audience === "audit" ||
      // A deal copy carried in a report or shown as a page is made for others too: no record's own time.
      (module.manifest.id === "capsuleviewer.receipt.deal/v1" &&
        sharedCarrierOf(root)),
    ...(countersignedCopy === null ? {} : { countersignedCopy }),
    ...(module.manifest.id === "capsuleviewer.receipt.deal/v1"
      ? { dealV1: true }
      : {}),
    ...(COUNT_FREE_BANNER_MODULES.has(module.manifest.id)
      ? { countFreeBanner: true }
      : {}),
  };
}

/**
 * The holder's choices on their own x-deal-v1 receipt, one line each, straight under the headline (#1438). Each phrase is
 * the producer's own words and is set as text. The bundle says whether an act or payment is sealed: a page still on
 * "Not started" says none is, and the line says so beside the choice.
 */
export function drawYouChose(
  root: HTMLElement,
  receipt: ReceiptCore | undefined,
  youChose: readonly string[] | undefined,
  youSaidNo?: boolean,
): void {
  if (
    receipt?.dealV1 !== true ||
    receipt.ownPage !== true ||
    receipt.shared ||
    (youChose === undefined && youSaidNo !== true)
  )
    return;
  // An answer the timeline already shows is not said a second time under the headline (#2395, #2385).
  const shown = [...root.querySelectorAll<HTMLElement>("[data-held-answer]")];
  // One line per answer the timeline shows: a second answer with the same label is still said.
  const said = shown.map((e) => `you chose ${e.dataset["heldAnswer"]}`);
  const phrases = (youChose ?? []).filter((phrase): phrase is string => {
    if (typeof phrase !== "string" || phrase === "") return false;
    const at = said.indexOf(phrase);
    if (at === -1) return true;
    said.splice(at, 1);
    return false;
  });
  const headline = root.querySelector<HTMLElement>("[data-headline]");
  if (headline === null) return;
  const notStarted = headline.dataset["topLine"] === "state.not_started";
  if (youSaidNo === true && notStarted) {
    headline.textContent = receiptWord("receipt_page.you_said_no.state");
    const no = element("div");
    no.dataset["youChose"] = "";
    const said = element("p", receiptWord("receipt_page.you_said_no.line"));
    said.dataset["youChoseLine"] = "";
    no.append(said);
    headline.after(no);
    return;
  }
  if (phrases.length === 0) return;
  const box = element("div");
  box.dataset["youChose"] = "";
  for (const phrase of phrases) {
    const line = element(
      "p",
      notStarted
        ? `${phrase} ${receiptWord("receipt_page.you_chose.none_sealed")}`
        : phrase,
    );
    line.dataset["youChoseLine"] = "";
    box.append(line);
  }
  headline.after(box);
}

/**
 * The producer's notes under the heading of an x-deal-v1 receipt, one paragraph per string, set as text (#2706). A failed
 * first screen draws none: nothing there rests on a record that did not verify.
 */
export function drawApprovalNotes(
  root: HTMLElement,
  receipt: ReceiptCore | undefined,
  approvalNotes: unknown,
): void {
  if (receipt?.dealV1 !== true || !Array.isArray(approvalNotes)) return;
  const notes = approvalNotes.filter(
    (note): note is string => typeof note === "string" && note.trim() !== "",
  );
  const headline = root.querySelector<HTMLElement>("[data-headline]");
  if (
    notes.length === 0 ||
    headline === null ||
    headline.dataset["topLine"] === "failed"
  )
    return;
  const box = element("div");
  box.dataset["approvalNotes"] = "";
  for (const note of notes) {
    const line = element("p");
    // A date stays on one line: the split parts at odd places are the dates.
    note.split(/(\d{4}-\d{2}-\d{2})/).forEach((part, i) => {
      const piece = i % 2 === 1 ? element("span", part) : part;
      if (typeof piece !== "string") piece.style.whiteSpace = "nowrap";
      line.append(piece);
    });
    line.dataset["approvalNote"] = "";
    box.append(line);
  }
  // Under the heading, after the holder's choices and the terms pack where they are drawn (those keep their places).
  const anchor =
    root.querySelector<HTMLElement>("[data-terms-pack]") ??
    root.querySelector<HTMLElement>("[data-you-chose]") ??
    headline;
  anchor.after(box);
}

/**
 * The re-check command in Technical details is the receipt's own command for
 * this page, so it names the key an ML-DSA copy needs where that one does.
 */
function keyVerifierHint(root: HTMLElement, hint: string | undefined): void {
  const page = root.querySelector('[data-verify-command="page"]')?.textContent;
  if (hint === undefined || !page?.startsWith(`${hint} `)) return;
  for (const pre of root.querySelectorAll("[data-verifier-hint]"))
    if (pre.textContent === hint) pre.textContent = page;
}

const JUDGED_VERDICTS: Record<string, string> = {
  met: "Met",
  not_met: "Not met",
  not_evaluable: "Could not tell",
  out_of_scope: "Does not apply",
};

/**
 * The judged rows of the holder's own x-deal-v1 receipt (#2876), at the end of the page's first screen: one group per
 * who answered. A row the model did not answer is never under its name. A failed first screen draws none.
 */
export function drawJudged(
  root: HTMLElement,
  receipt: ReceiptCore | undefined,
  judged: unknown,
): void {
  // The holder's own page only, by what the receipt itself says of the copy, never the caller's word alone.
  if (
    receipt?.dealV1 !== true ||
    receipt.ownPage !== true ||
    receipt.shared ||
    typeof judged !== "object" ||
    judged === null
  )
    return;
  const { model, rows, records, same_book } = judged as {
    model?: unknown;
    rows?: unknown;
    records?: unknown;
    same_book?: unknown;
  };
  const headline = root.querySelector<HTMLElement>("[data-headline]");
  if (
    !Array.isArray(rows) ||
    headline === null ||
    headline.dataset["topLine"] === "failed"
  )
    return;
  const name = typeof model === "string" && model !== "" ? model : "a model";
  const groups: [string, string][] = [
    ["model", "The model's answers"],
    ["code_check", "Answered by code checks"],
    ["not_judged", "Not judged"],
  ];
  const box = element("section");
  box.dataset["judged"] = "";
  box.append(
    element("h2", "How a model judged this deal"),
    element(
      "p",
      `Judged by ${name} after the deal, because you asked. This is the model's opinion. It changes no result and no record.`,
    ),
  );
  let drawn = 0;
  for (const [by, heading] of groups) {
    const list = element("ul");
    for (const row of rows as unknown[]) {
      if (typeof row !== "object" || row === null) continue;
      const r = row as Record<string, unknown>;
      const verdict = JUDGED_VERDICTS[String(r["verdict"])];
      if (r["answered_by"] !== by || typeof r["label"] !== "string" || !verdict)
        continue;
      const why =
        typeof r["rationale"] === "string" && r["rationale"] !== ""
          ? ` ${r["rationale"]}`
          : "";
      // A row the model never read gets no verdict, only why (Sherlock, #2876).
      const said = by === "not_judged" ? "." : `: ${verdict}.`;
      const item = element("li", `${r["label"]}${said}${why}`);
      item.dataset["judgedBy"] = by;
      list.append(item);
      drawn += 1;
    }
    if (list.childElementCount > 0) box.append(element("h3", heading), list);
  }
  if (drawn === 0) return;
  // What was checked, beside the model's answers and outside their box, so
  // the "valid" never reads as theirs (evidencebook#3799).
  // Never on the page data's word alone: the page's own bound reading of the
  // verifier's report passed too.
  if (records === "valid" && receipt.reading?.verdict === "VALID") {
    const lines = [
      "The records on this page were checked: valid. That check covers this copy only. The model's answers are not part of it: its result does not say which file the model read.",
      ...(same_book === true
        ? ["The model's result names the same deal book as this copy."]
        : []),
    ];
    for (const line of lines) {
      const said = element("p", line);
      said.dataset["judgedScope"] = "";
      root.append(said);
    }
  }
  root.append(box);
}

/**
 * The deal terms pack as one line on an x-deal-v1 receipt (#1647): "Terms pack: <id> <version>, digest <digest>". It
 * rests on the signed offer's own words, which the page does not recheck, so a failed first screen (nothing there rests
 * on a record that did not verify) draws none. It goes after the "you chose" lines when they are there, else under the
 * headline; values are set as text.
 */
export function drawTermsPack(
  root: HTMLElement,
  receipt: ReceiptCore | undefined,
  termsPack: unknown,
): void {
  if (receipt?.dealV1 !== true) return;
  const pack = termsPack as Record<string, unknown> | null;
  if (pack === null || typeof pack !== "object" || Array.isArray(pack)) return;
  const { id, version, definition_digest: digest } = pack;
  if (
    typeof id !== "string" ||
    id === "" ||
    typeof version !== "string" ||
    version === "" ||
    typeof digest !== "string" ||
    !/^[0-9a-f]{64}$/u.test(digest)
  )
    return;
  const headline = root.querySelector<HTMLElement>("[data-headline]");
  if (headline === null || headline.dataset["topLine"] === "failed") return;
  const line = element(
    "p",
    receiptWord("receipt_page.terms_pack", { id, version, digest }),
  );
  line.dataset["termsPack"] = "";
  (root.querySelector("[data-you-chose]") ?? headline).after(line);
}

/** A receipt pack line the core draws, its `{placeholders}` filled. */
function receiptWord(
  key: string,
  vars: Readonly<Record<string, string | number>> = {},
): string {
  const text = RECEIPT_PAGE_WORDS[key];
  if (text === undefined) throw new Error(`no receipt word ${key}`);
  return text.replace(/\{(\w+)\}/gu, (whole, name: string) =>
    Object.hasOwn(vars, name) ? String(vars[name]) : whole,
  );
}

/** "14:31:31 UTC" from a UTC time, as the receipt module's utcClock writes it. */
function utcClock(at: string): string {
  return `${at.slice(11, 19)} UTC`;
}

const MONTHS = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "May",
  "Jun",
  "Jul",
  "Aug",
  "Sep",
  "Oct",
  "Nov",
  "Dec",
] as const;

/** The reader's local time of `at`, as the receipt module's localTimes writes it; `at` itself where Intl cannot. */
function localTime(at: string, shared = false): string {
  // A copy made to send says its times in UTC, as its receipt module does, so
  // the recipient reads the time the sender saw (evidencebook#1156).
  if (shared) {
    const date = new Date(at);
    if (Number.isNaN(date.getTime())) return at;
    // Without Intl, so a shared copy reads the same where Intl is missing.
    const month = MONTHS[date.getUTCMonth()];
    return `${month} ${date.getUTCDate()}, ${date.getUTCFullYear()}, ${date.toISOString().slice(11, 16)} UTC`;
  }
  try {
    return new Intl.DateTimeFormat(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short",
    }).format(new Date(at));
  } catch {
    return at;
  }
}

/**
 * capsulectl's "via" for a time-stamp given for the host's log: when it only says "host log" the sentence already says
 * it, so the raw value is not set beside it (Sherlock2, capsule-viewer#1465 H3); a different path is shown.
 */
const viaIsHostLog = (via: string): boolean =>
  /^host[ _-]?log$/iu.test(via.trim());

/**
 * capsulectl's book-witness line, in the receipt pack's words
 * (rung.book_witness*): the witness named where capsulectl names it, and,
 * for a time stamp, that its directory entry does not list it as
 * independent of the parties when the page read that row so (#508).
 */
function bookWitnessLine(book: BookWitness, shared = false): HTMLElement {
  const line = element("p");
  // The witness's name where the line says it, as a mention: nameWitnesses
  // decides once per page how each is said (#607).
  const mention = (): HTMLElement => {
    // An own witness may carry a name of its own while `witness` stays the host (Sherlock, Buzz 1e2fc1c0).
    const name =
      book.own === true && book.own_witness_name !== undefined
        ? book.own_witness_name
        : (book.witness as string);
    const node = element("span", name);
    node.dataset.witnessMention = "";
    node.dataset.witnessName = name;
    node.dataset.witnessOwn = book.own === true ? "true" : "false";
    // The domain the host's directory gave with the own mark, said beside the first mention (#782).
    if (book.own === true && book.own_witness_domain !== undefined)
      node.dataset.witnessDomain = book.own_witness_domain;
    return node;
  };
  const fillNodes = (
    key: string,
    vars: Readonly<Record<string, string | number>>,
    node: (mark: string) => Node | undefined,
  ): void => {
    // Each mark stands where the node it names goes; the rest is the pack's own text.
    const text = receiptWord(key, vars);
    for (const part of text.split(/(\u0000|\u0001)/u)) {
      const made =
        part === "\u0000" || part === "\u0001" ? node(part) : undefined;
      line.append(made ?? part);
    }
  };
  if (book.status !== "verified") {
    const key =
      book.status === "failed"
        ? "rung.book_witness_failed"
        : "rung.book_witness_withheld";
    // The x-deal-v1 receipt says it in the holder's own capsulectl's voice (#693 step 5, Sherlock2 on #790).
    const v1 = book.r1 === true ? ".deal_v1" : "";
    if (book.status === "withheld" && book.r1 === true)
      line.textContent = withheldWitnessLine(book, "rung");
    else if (book.witness === undefined)
      line.textContent = receiptWord(`${key}${v1}`);
    else
      fillNodes(
        `${key}${book.independent === false ? "_named_not_listed" : "_named"}${v1}`,
        { witness: "\u0001" },
        () => mention(),
      );
    line.dataset.bookWitness = book.status;
    if (book.witness !== undefined && book.independent === false)
      line.dataset.witnessListed = "not";
    return line;
  }
  const time = element("span", localTime(book.at, shared));
  time.dataset.time = book.at;
  fillNodes(
    // The x-deal-v1 receipt says one zone (D1, ruled u660): no UTC clock beside the reader's own time.
    `${
      book.independent === false
        ? "rung.book_witnessed_not_listed"
        : "rung.book_witnessed"
    }${book.r1 === true ? ".deal_v1" : ""}${book.r1 === true && book.via !== undefined ? (viaIsHostLog(book.via) ? ".host_only" : ".host") : ""}`,
    {
      witness: "\u0001",
      utc: utcClock(book.at),
      at: "\u0000",
      via: book.via ?? "",
    },
    (mark) => (mark === "\u0000" ? time : mention()),
  );
  line.dataset.bookWitness = "verified";
  if (book.independent === false) line.dataset.witnessListed = "not";
  // The report's own words on the fork check and on what a prefix-only receipt covers, said as its (#1462).
  if (book.r1 === true && book.via !== undefined) {
    line.dataset.bookWitnessVia = "host";
    for (const [key, name, value] of [
      ["rung.book_witness.fork", "fork", book.forkDetection],
      ["rung.book_witness.bounds", "bounds", book.atBounds],
    ] as const) {
      if (value === undefined) continue;
      // Its own line: the fork check is not part of the time-stamp claim (Sherlock2, Buzz b5a2e2fe).
      const own = element("span", receiptWord(key, { [name]: value }));
      own.style.display = "block";
      own.dataset.bookWitnessDetail = name;
      line.append(own);
    }
  }
  return line;
}

/** One of capsulectl's answers in the core's check list on a receipt page. */
interface ReportedRow {
  readonly name: string;
  readonly status: "pass" | "fail" | "withheld";
  readonly node: () => HTMLElement;
}

/** The page's own check (VerificationCheckLists) that is the same test as capsulectl's, by capsulectl's name. */
const SAME_CHECK: Readonly<Record<string, string>> = {
  producer_signatures: "producer-signatures",
  interval_coverage: "range",
  graph_closure: "closure",
  per_record_membership: "membership",
  checkpoint: "checkpoint-signature",
};

/**
 * capsulectl's answers, each attributed, for the core's one check list on a
 * receipt page (#489): each bundle check it reported, the other side's
 * signed agreement, and the outside time stamp (on the holder's own page,
 * capsulectl's book witness line; else its `witnesses` answer). A check
 * capsulectl did not answer is not listed; the page's own lists stay as
 * they are.
 */
function reportedRows(
  receipt: ReceiptCore,
  lists: VerificationCheckLists,
  shared = false,
): ReportedRow[] {
  const reading = receipt.reading;
  if (reading === null) return [];
  const rows: ReportedRow[] = [];
  const statusOf = (value: unknown): ReportedRow["status"] | undefined =>
    value === "pass" || value === "fail" || value === "withheld"
      ? value
      : undefined;
  const ranHere = new Set<string>(lists.page as readonly string[]);
  // A test the verifier did not run reads "not checked here: <reason>" (Sherlock2, #661), the card's words, so it has its
  // own sentence instead of a status word before "as the verifier reported it".
  const say = (name: string, label: string, status: ReportedRow["status"]) => {
    const also =
      Object.hasOwn(SAME_CHECK, name) && ranHere.has(SAME_CHECK[name]!);
    const base = also
      ? "receipt_page.check.reported.also"
      : "receipt_page.check.reported";
    return status === "withheld"
      ? receiptWord(`${base}.withheld`, { check: label })
      : receiptWord(base, {
          check: label,
          status: receiptWord(`deal.proof.status.${status}`),
        });
  };
  for (const name of REPORTED_CHECKS) {
    if (name === "witnesses") continue;
    const status = statusOf(reading.checks?.[name]?.status);
    if (status === undefined) continue;
    rows.push({
      name,
      status,
      node: () =>
        element("li", say(name, receiptWord(`deal.proof.${name}`), status)),
    });
  }
  const half =
    reading.counterpartyHalf === "verified"
      ? "pass"
      : reading.counterpartyHalf === "failed"
        ? "fail"
        : undefined;
  if (half !== undefined)
    rows.push({
      name: "counterparty_half",
      status: half,
      node: () =>
        element(
          "li",
          say(
            "counterparty_half",
            receiptWord("deal.proof.counterparty_half.report"),
            half,
          ),
        ),
    });
  // The holder's own book's time stamp is said once, on the ladder's rung 7
  // (#693 step 5), so a book witness line is no row here; capsulectl's
  // `witnesses` answer is a row only when the file carries no such line.
  if (receipt.bookWitness === undefined) {
    const status = statusOf(reading.checks?.["witnesses"]?.status);
    if (status !== undefined)
      rows.push({
        name: "witnesses",
        status,
        node: () =>
          element(
            "li",
            say(
              "witnesses",
              receiptWord("receipt_page.check.witnesses"),
              status,
            ),
          ),
      });
  }
  return rows;
}

/**
 * A receipt page's record words (#489): the generic record words with the
 * receipt pack's `record.rung.*` entries laid over them. A host's pack may
 * not reword what a rung proves (LOCKED_ENTRIES); these entries are not a
 * host's but the receipt pack this viewer ships, generated from
 * go/receipt/wording-en.json, so a receipt's rungs 10 and 11 say what they
 * prove for a receipt rather than for a contract report's Result.
 */
const RECEIPT_RECORD_WORDS_PACK = readWordingPack(
  JSON.parse(RECEIPT_RECORD_PACK.pack),
);
function receiptRecordWords(
  grouping: ContractReportGrouping,
  root: HTMLElement,
): Words {
  // The receipt module marks a mesh payment's title (#1372): rung 10's words
  // that say "deal" have a ".payment" wording.
  const entries = { ...RECEIPT_RECORD_WORDS_PACK.entries };
  // Rungs 10 and 11 name the file the receipt's own button saves, where the page has one.
  const proof = root.querySelector<HTMLElement>("[data-proof-download]")
    ?.dataset["proofDownload"];
  if (proof !== undefined && /^[A-Za-z0-9._-]+$/.test(proof))
    for (const n of [10, 11])
      entries[`record.rung.${n}.check`] = entries[
        `record.rung.${n}.check`
      ]!.replace(/FILE$/, proof);
  // An ML-DSA copy's commands name a key; rung 10 takes the same one.
  // `--profile` is capsulectl's own flag, so it comes before `verify`.
  const key = root
    .querySelector('[data-verify-command="download"]')
    ?.textContent?.match(/ (--profile NAME|--trusted-cose-key KEY)$/)?.[1];
  const rung10 = entries["record.rung.10.check"]!;
  if (key === "--profile NAME")
    entries["record.rung.10.check"] = rung10.replace(
      /^capsulectl /,
      `capsulectl ${key} `,
    );
  else if (key !== undefined)
    entries["record.rung.10.check"] = `${rung10} ${key}`;
  if (root.querySelector("[data-payment]") !== null)
    for (const side of ["own", "shared"]) {
      entries[`record.rung.10.proves.${side}`] =
        RECEIPT_PAGE_WORDS[`receipt_page.payment.rung10.${side}`]!;
    }
  return wordsOf(DEFAULT_PACKS[grouping], {
    pack: { ...RECEIPT_RECORD_WORDS_PACK, entries },
    sha256: RECEIPT_RECORD_PACK.sha256,
  });
}

/** Whether `root` is drawn as a shared carrier (a report or a page), as the receipt module reads it. */
function sharedCarrierOf(root: HTMLElement): boolean {
  const mark = root
    .closest?.(`[${RECEIPT_CARRIER_ATTRIBUTE}]`)
    ?.getAttribute(RECEIPT_CARRIER_ATTRIBUTE);
  return mark === "report" || mark === "page";
}

/**
 * Draw one carried receipt bundle into `panel`: verified once here, resolved
 * in the page's registry, and drawn only when the module that takes it is a
 * receipt module (a deal view); otherwise the built-in fallback page would
 * draw a receipt-shaped page that is not the receipt. A bundle that is not
 * JSON is "unreadable", one that does not pass its checks "unverified"; a
 * rejection is turned into "unreadable" by the caller.
 */
async function openReceipt(
  text: string,
  panel: HTMLElement,
  options: RenderEvidenceGraphOptions,
  guestRun: boolean,
): Promise<ReceiptOpen> {
  let bundle: unknown;
  try {
    bundle = JSON.parse(text);
  } catch {
    return "unreadable";
  }
  const candidateKeys = snapshotCandidateKeys(options.candidateKeys);
  const context = await buildVerifiedBundleContext(
    bundle,
    candidateKeys === undefined ? {} : { candidateKeys },
  );
  rememberCandidateKeys(context.bundle, candidateKeys);
  // A deal copy whose standalone report fails the page's own check did not
  // pass its checks: said as such, never as a kind with no viewer.
  if (((await dealStandaloneReportFailures(bundle)) ?? []).length > 0)
    return "unverified";
  const registry = options.registry ?? defaultRegistry;
  const resolution = await registry.resolve(
    context,
    DEFAULT_AUDIENCE,
    DEFAULT_FORMAT,
  );
  if (
    resolution.kind !== "module" ||
    !RECEIPT_MODULE_IDS.has(resolution.module.manifest.id)
  )
    // A bundle that does not pass its checks is a finding, not a receipt this
    // page merely lacks a viewer for.
    return bundleDrawable(context.verification) ? "no-module" : "unverified";
  panel.setAttribute(RECEIPT_CARRIER_ATTRIBUTE, "report");
  await renderEvidenceGraph(context, panel, undefined, {
    audience: DEFAULT_AUDIENCE,
    format: DEFAULT_FORMAT,
    ...(options.registry === undefined ? {} : { registry: options.registry }),
    // A receipt inside a sent copy is part of that copy: it says its times
    // in UTC like the page around it (evidencebook#1156).
    ...(options.trust?.copy === undefined
      ? {}
      : { trust: { copy: options.trust.copy } }),
    ...(guestRun ? { guestRun } : {}),
    // The embedded receipt's own copies are verified with the keys its parent was.
    ...(candidateKeys === undefined ? {} : { candidateKeys }),
  });
  return "opened";
}

/** Which rung of the ladder each of the deal receipt's trust rows is about (#693: the rows open there). */
const TRUST_ROW_RUNG: Readonly<Record<string, readonly number[]>> = {
  words_sealed: [1, 2],
  producer_signatures: [3],
  checkpoint: [5],
  interval_coverage: [5],
  per_record_membership: [5],
  history: [6],
  witnesses: [7],
  key_owner: [8],
  // "Each step links to the one before" is the chain (rung 4) and also covers the records referred to (#1107).
  graph_closure: [4, 9],
  counterparty_half: [9],
  countersigned: [11],
};

/**
 * Each trust row of a deal receipt ends with a link, in the rung's own title, to its rung in section 1; following it
 * opens every disclosure around the rung and the rung itself.
 */
function linkTrustRows(root: HTMLElement, slot: HTMLElement): void {
  const base =
    slot.querySelector("details.td-rec[name]")?.getAttribute("name") ??
    CHECKED_SECTION_ID;
  for (const row of root.querySelectorAll<HTMLElement>("[data-trust-row]")) {
    const more = row.querySelector<HTMLElement>(".cv-rcpt-proof__more");
    if (more === null) continue;
    let linked = 0;
    for (const n of TRUST_ROW_RUNG[row.dataset.trustRow!] ?? []) {
      const body = slot.querySelector<HTMLElement>(
        `[data-technical-details] li[data-rung="${n}"] .td-rb`,
      );
      if (body === null) continue;
      body.id = `${base}-rung-${n}`;
      const link = document.createElement("a");
      link.href = `#${body.id}`;
      link.dataset.opensRung = String(n);
      link.textContent = body
        .closest("li")!
        .querySelector(".td-t")!.firstChild!.textContent;
      link.addEventListener("click", () => openWithAncestors(body));
      if (linked++ > 0) more.append(" ");
      more.append(link);
    }
  }
}

/**
 * A v0 receipt (unilateral, seller, bilateral, provider) draws no slot of its own (#693): the host makes one, and the
 * parts, in the module's L2 disclosure, titled as the deal receipt's. What the module drew there goes under "About
 * this file" and its re-check block to the end of the section; the module's nodes are moved, never redrawn. A receipt
 * that drew only its can't-check line is left as it is.
 */
function v0TechnicalSlot(
  root: ParentNode,
  open: boolean,
): { readonly slot: HTMLElement; readonly parts: HTMLElement } | null {
  const level = root.querySelector<HTMLElement>('[data-level="L2"]');
  // A module with no title for the section (an older one) is left as it draws itself.
  const title = level?.querySelector("[data-td-title]");
  if (level === null || !title) return null;
  let drill = level.querySelector<HTMLDetailsElement>(":scope > details");
  if (drill === null) {
    drill = document.createElement("details");
    drill.className = "cv-drilldown";
    drill.dataset.cv = "drilldown";
    drill.open = open;
    const body = element("div");
    body.className = "cv-drilldown__body";
    drill.append(element("summary"), body);
    level.append(drill);
  }
  title.remove();
  drill.querySelector(":scope > summary")!.replaceChildren(...title.childNodes);
  const body = drill.querySelector<HTMLElement>(":scope > div")!;
  const part = (name: string): HTMLElement => {
    const node = element("section");
    node.dataset.tdPart = name;
    return node;
  };
  const notes = element("div");
  notes.dataset.tdNotes = "";
  notes.append(...body.childNodes);
  const about = part("about");
  about.append(notes);
  const recheck = part("recheck");
  const check = root.querySelector('[data-surface="check"]');
  if (check !== null) recheck.append(check);
  const slot = element("div");
  slot.dataset.coreSlot = "";
  const parts = element("div");
  parts.dataset.tdParts = "";
  parts.append(about, recheck);
  body.append(slot, parts);
  return { slot, parts };
}

/**
 * The deal receipt's Technical details for a host that draws the receipt module itself (`renderReceipt`): the same
 * section the full page draws, into the module's slot. `root` holds the receipt; a receipt with no parts (any other
 * receipt module) is left as it is.
 */
export async function renderReceiptTechnicalDetails(
  root: HTMLElement,
  context: VerifiedBundleContext,
  module: PresentationModule,
  reading: VerifierReading | null,
  depth: "L0" | "L1" | "L2",
): Promise<void> {
  const receipt = receiptCoreOf(module, context, reading, root, null);
  if (receipt === undefined) return;
  let slot = root.querySelector<HTMLElement>("[data-core-slot]");
  let parts = root.querySelector<HTMLElement>("[data-td-parts]");
  if (slot === null && receipt.dealV1 !== true)
    ({ slot, parts } = v0TechnicalSlot(root, depth === "L2") ?? {
      slot,
      parts,
    });
  if (slot === null || parts === null) return;
  const host = root.ownerDocument.createElement("div");
  host.dataset.region = "core";
  await renderVerificationPage(
    host,
    context,
    false,
    new Set<ExtensionInterpreterId>([
      "presentation-header",
      "countersignature-stamp",
      ...moduleInterpreters(module.manifest.id),
    ]),
    [],
    false,
    undefined,
    depth,
    await pageCountersignatureStamps(context),
    [],
    {},
    {
      words: receiptRecordWords("generic", root),
      voice: "shared",
    },
    CHECKED_SECTION_ID,
    [],
    undefined,
    { ...receipt, inline: true, parts },
    receipt.shared,
  );
  slot.append(host);
  linkTrustRows(root, slot);
  keepIdsOwn(root);
  markUncheckedCheckpoint(root, context);
}

/**
 * Where a module's stylesheets are, for the late frame guard (#2450): the `<style>` and stylesheet `<link>` elements of the
 * root's document and shadow tree, and the constructed sheets adopted there. Owners are held as elements, not as their
 * CSSStyleSheet objects, which the browser replaces when the core moves the element.
 */
interface StyleInventory {
  readonly owners: ReadonlySet<Element>;
  readonly adopted: ReadonlySet<CSSStyleSheet>;
}

function styleInventory(root: HTMLElement): StyleInventory {
  const doc = root.ownerDocument;
  const tree = root.getRootNode() as Document | ShadowRoot;
  const owners = new Set<Element>();
  const adopted = new Set<CSSStyleSheet>();
  for (const at of tree === doc ? [doc] : [doc, tree]) {
    for (const el of at.querySelectorAll("style, link[rel~=stylesheet]"))
      owners.add(el);
    // jsdom has no constructed stylesheets.
    for (const sheet of at.adoptedStyleSheets ?? []) adopted.add(sheet);
  }
  return { owners, adopted };
}

/** What the late guard needs of the page: whether a module's stylesheets change the held parts, and a way to drop them. */
interface LateGuard {
  /** True when the held parts look different with the module's stylesheets on than off, in the page as it now is. */
  /** `release` gives the page back its scrollbar's width, once both sides of the comparison are measured. */
  violated(release: () => void): boolean;
  /** Takes the module's stylesheets out of the page. */
  drop(): void;
}

// The late guard's comparison (#2450): both looks are of the same final page, with the module's sheets on and off, so the
// core's own folded, filled and opened state is in both and cancels. What the sheets lay out around the frame (the box's
// place, the strip's gap) differs legitimately with a module's styled opening, so only the computed look, what a reader
// sees of the words and the clipping boxes (their count and their visible size, as sameLook compares them) are compared.
const sameLateLook = (on: FrameLook, off: FrameLook): boolean =>
  on.look === off.look &&
  (on.readable !== "no" || off.readable === "no") &&
  on.clips.length === off.clips.length &&
  on.clips.every(
    (box, i) =>
      box.width >= off.clips[i]!.width - 2 * SIDE_MARGIN_SLACK &&
      box.height >=
        off.clips[i]!.height - Math.max(0, box.bar - off.clips[i]!.bar) - 1,
  ) &&
  on.offsets.length === off.offsets.length &&
  on.offsets.every(
    (m, i) => Math.abs(m - off.offsets[i]!) <= SIDE_MARGIN_SLACK,
  );

async function renderVerifiedContext(
  checkedContext: VerifiedBundleContext,
  root: HTMLElement,
  options: RenderEvidenceGraphOptions,
  guestRun: boolean,
): Promise<void> {
  // The new draw's rows only: what `root` shows now stays as it is if this draw fails.
  const restoreMark = markUncheckedCheckpoint(
    root,
    checkedContext,
    undefined,
    false,
  );
  const release = holdGutter(root, options);
  try {
    const late = await drawVerifiedContext(
      checkedContext,
      root,
      options,
      guestRun,
    );
    relabelBuilt(root);
    // The last synchronous core write is done: a module stylesheet keyed to any state the core wrote after the frame was
    // last checked (counts, the status line's fold, an opened record, a relabelled row) is caught here (#2450). The page
    // is refused as the frame check refuses it: drawn again with no module, the core's words and checks below.
    if (late?.violated(release) === true) {
      late.drop();
      await drawVerifiedContext(checkedContext, root, options, guestRun, true);
      relabelBuilt(root);
    }
  } catch (error) {
    restoreMark();
    throw error;
  } finally {
    release();
  }
}

/**
 * Reserves the page's scrollbar until the returned call. The banner is compared before and after a module renders: a
 * module's content that makes the page scroll would otherwise narrow it by a classic scrollbar, move what an auto margin
 * places and read as the module altering it (actionstate#3785). A constructed sheet, so the page gains no element or
 * attribute; none under jsdom, which lays nothing out. A page that embeds the report, or a receipt opened inside one,
 * keeps its scrollbar as it is.
 */
function holdGutter(
  root: HTMLElement,
  options: RenderEvidenceGraphOptions,
): () => void {
  const doc = root.ownerDocument;
  const view = doc.defaultView;
  if (
    options.format === "embedded" ||
    root.closest(`[${RECEIPT_CARRIER_ATTRIBUTE}="report"]`) !== null ||
    view === null ||
    view.navigator.userAgent.includes("jsdom")
  )
    return () => {};
  const sheet = new view.CSSStyleSheet();
  sheet.replaceSync(":root{scrollbar-gutter:stable!important}");
  doc.adoptedStyleSheets = [...doc.adoptedStyleSheets, sheet];
  return () => {
    doc.adoptedStyleSheets = doc.adoptedStyleSheets.filter((s) => s !== sheet);
  };
}

async function drawVerifiedContext(
  checkedContext: VerifiedBundleContext,
  root: HTMLElement,
  options: RenderEvidenceGraphOptions,
  guestRun: boolean,
  /** Draw the refusal: the module is not rendered (the late frame guard found its stylesheet changed the frame, #2450). */
  refuseModule = false,
): Promise<LateGuard | undefined> {
  // capsulectl's report of an x-deal-v1 copy (#405 route 1): a pass is shown
  // as capsulectl's, a fail refuses the copy; a report naming another bundle
  // refuses it too (#1135, below); any other report is ignored.
  const reading =
    options.verifierReport === undefined ||
    // capsulectl's report is relied on only for a bundle whose own checks all passed: a draw-only bundle (an
    // unchecked checkpoint) is shown as the page's own incomplete finding, never as capsulectl's pass or fail.
    !bundleVerified(checkedContext.verification)
      ? null
      : await verifierReportReading(checkedContext, options.verifierReport);
  // The page's own verification is the checked context's; only the receipt
  // module reads capsulectl's passing report (resolution and its model).
  const context = checkedContext;
  // The host pack that selects a contract report's layout, when there is one.
  const choice = await packChoice(options.wording, context.bundle);
  // Which layout draws the page, decided once the Result is read (below).
  let plan: PagePlan | undefined;
  /** The key prefix of the page's words: the layout's frame, or the default pack's. */
  const wordsOf = (): ContractReportGrouping =>
    (plan?.frame ?? choice?.layout.frame ?? defaultLayout().frame).words;
  /** The pack the page's words layer over the default: none once its layout was set aside. */
  const effectiveWording = (): WordingPackInput | undefined =>
    plan?.dropHostPack === true ? undefined : options.wording;
  // The countersignatures as this page classifies them, for its banner and,
  // on an x-deal-v1 copy capsulectl passed, the receipt's COUNTERSIGNED stamp.
  const stamps = await pageCountersignatureStamps(context);
  // The countersigned copy the page carries, checked by the page itself.
  const countersignedCopy =
    reading?.kind === "pass" && options.countersignedCopy !== undefined
      ? await checkCountersignedCopy(context, options.countersignedCopy)
      : null;
  // The other side's half the copy carries, checked by the page itself (#701)
  // only for a copy capsulectl passed.
  const counterpartyHalfResult =
    reading?.kind === "pass"
      ? await checkCounterpartyHalfLines(context, options.candidateKeys)
      : null;
  const counterpartyHalfPage = counterpartyHalfResult?.finding ?? null;
  const moduleContext =
    reading?.kind === "pass"
      ? withVerifierReport(
          context,
          reading,
          options.verifyCommand,
          countersignedStamps(stamps),
          countersignedCopy ?? undefined,
          options.dealOffer,
          counterpartyHalfPage ?? undefined,
          counterpartyHalfResult?.lines,
          copyOf(options) === "shared" ? undefined : options.heldOrders,
        )
      : context;
  const verdictLine =
    reading?.kind === "fail" && reading.why === "verdict"
      ? reading.verdict
      : undefined;
  const { bundle, verification } = context;
  // A bundle whose own checks pass but whose deal copy's standalone report
  // fails this page's check is refused like one that did not verify: no
  // module, no fallback page, AAC's refused banner, and the failed
  // conditions in the checks (#412).
  // The other side's producer signatures count on every page that draws, a copy read with capsulectl's report
  // included (#3079); a report that failed has failed the page already. What the carried half says beside them is
  // `checkCounterpartyHalfLines`' (#701).
  const otherSideSigned =
    bundleDrawable(verification) && reading?.kind !== "fail"
      ? await otherSideSignatures(
          context,
          options.candidateKeys && [...options.candidateKeys],
        )
      : undefined;
  const reportFailed: PageReportFailure[] = bundleDrawable(verification)
    ? [
        ...(otherSideSigned === "failed"
          ? (["other-side-signature"] as const)
          : []),
        ...(reading?.kind === "fail"
          ? ([
              reading.why === "report"
                ? reading.counterpartyHalf === "failed"
                  ? "half"
                  : "verifier"
                : reading.why === "verdict"
                  ? "verdict"
                  : reading.why,
            ] as const)
          : []),
        ...((await dealStandaloneReportFailures(bundle)) ?? []),
        ...((await dealBookFailure(bundle, options.candidateKeys)) === null
          ? []
          : (["book"] as const)),
        ...(options.verifierReport !== undefined &&
        reportNamesAnotherBundle(context, options.verifierReport)
          ? (["unbound"] as const)
          : []),
      ]
    : [];
  // Whether a receipt module may draw the file. Carried contents that miss their hash (#3799) fail the page but
  // do not stop it: the receipt names the step and still shows the others.
  // Only a deal receipt, whose module names the step: every other page with such contents is refused as before.
  // A nested case is checked against its commitment as it is opened, and one that fails is dropped on its own,
  // so it does not refuse the case set's page: the page fails and the banner names it (below).
  const mismatched = new Set((await payloadsMismatched(bundle)).names);
  const cases =
    mismatched.size === 0
      ? []
      : carriedCaseRecords(bundle, await resultRootOf(context));
  // A payload any other record names too is not only a case's, so it is not excused.
  const shared = payloadNamesOutsideCases(bundle);
  const caseNames = new Set(
    cases.map((c) => c.commitment).filter((name) => !shared.has(name)),
  );
  const altered = [...mismatched].some((name) => !caseNames.has(name));
  const alteredCases = cases
    .filter((c) => mismatched.has(c.commitment))
    .map((c) => c.name);
  const drawable =
    bundleDrawable(verification) &&
    reportFailed.length === 0 &&
    (!altered || isDealReceipt(bundle));
  // The only page failure is in nested cases: the page fails and still draws.
  const onlyCases =
    !altered && alteredCases.length > 0 && reportFailed.length === 0;
  if (altered || alteredCases.length > 0) reportFailed.push("payloads");
  const verified = drawable && !altered;
  const registry = options.registry ?? defaultRegistry;
  let refusal: keyof typeof PRESENTATION_REFUSALS | undefined;
  let selected: { module: PresentationModule; model: unknown } | undefined;
  let resolution: PresentationResolution;
  try {
    resolution =
      reportFailed.length > 0 && !(altered && drawable) && !onlyCases
        ? { kind: "refusal" }
        : await registry.resolve(
            moduleContext,
            options.audience ?? DEFAULT_AUDIENCE,
            options.format ?? DEFAULT_FORMAT,
          );
  } catch (err) {
    if (!(err instanceof PresentationAmbiguityError)) throw err;
    resolution = { kind: "no-presentation", refused: [] };
    refusal = "presentation-unresolved";
  }
  // A module this runtime refused (spec section 3.2) is never silent: the
  // page root names every one that matched, page and section alike, and the
  // verification page shows the contract's words in the extension rows
  // (presentationRefusalRow) or, for a module requiring no extension, in a
  // line after them (presentationRefusalLine).
  // Under a failed banner only the deal receipt draws: it names the step (#3799). Any other module is refused.
  if (
    altered &&
    resolution.kind === "module" &&
    resolution.module.manifest.id !== DEAL_RECEIPT
  )
    resolution = { kind: "refusal" };
  const refused: PresentationRefusal[] =
    resolution.kind === "refusal" ? [] : [...resolution.refused];

  if (resolution.kind === "refusal" && verified)
    throw new Error("resolver refused a bundle that verified");
  if (resolution.kind === "module" && !drawable)
    throw new Error("resolver selected a module for an unverified bundle");
  // A module's model is built before the page is written, so a model that
  // cannot be built rejects with nothing drawn (as it always has).
  if (resolution.kind === "module")
    selected = {
      module: resolution.module,
      // The provider receipt's trust section (#832) reads the page's own classification of each countersignature
      // (providerReceiptContext). Only its model gets that copy: the context the page resolved with stays the one
      // every other module and section sees (a report module keys its built rows by it).
      model: await resolution.module.buildModel(
        resolution.module.manifest.id === PROVIDER_RECEIPT
          ? await providerReceiptContext(moduleContext, stamps)
          : moduleContext,
      ),
    };
  // The section registry is resolved the same way, after the page and only
  // for a verified bundle whose page resolved: a section never stands in for
  // a refusal (contract I1), and its ambiguity is the page's refusal too.
  let section: { module: PresentationModule; model: unknown } | undefined;
  if (verified && refusal === undefined) {
    let sectionResolution: PresentationResolution;
    try {
      sectionResolution = await (options.sections ?? defaultSections).resolve(
        context,
        options.audience ?? DEFAULT_AUDIENCE,
        options.format ?? DEFAULT_FORMAT,
      );
    } catch (err) {
      if (!(err instanceof PresentationAmbiguityError)) throw err;
      sectionResolution = { kind: "no-presentation", refused: [] };
      selected = undefined;
      refusal = "presentation-unresolved";
    }
    // A refused section is named like a refused page module, never skipped.
    if (sectionResolution.kind !== "refusal")
      refused.push(...sectionResolution.refused);
    if (sectionResolution.kind === "module")
      section = {
        module: sectionResolution.module,
        model: await sectionResolution.module.buildModel(context),
      };
  }
  if (refuseModule) refusal = "presentation-failed";
  // A receipt module that took the file and refuses it (#1135): nothing on
  // the page may say the file is unchanged or that all its checks passed.
  // The same holds for a file claiming a sale section: of `deal verify`'s checks
  // of a sale's threads the page makes only one (actionstate#4259).
  const moduleRefused =
    "x-deal-sale/v0" in object(object(bundle)["extensions"]) ||
    (selected !== undefined &&
      RECEIPT_PAGE_MODULE_IDS.has(selected.module.manifest.id) &&
      (selected.model as { cannot_check?: unknown } | undefined)
        ?.cannot_check === true);
  let bannerModel: VerificationBanner =
    reportFailed.length > 0
      ? {
          ...verificationBanner(context, stamps),
          // AAC's own banner for a bundle that did not verify.
          state: "failed" as const,
          line: VERIFICATION_BANNER_LINES.refused,
          verdict: "invalid" as const,
          detail: "",
          // A file whose only failure is carried contents keeps its records on the page (#3799).
          ...(drawable ? {} : { refusal: UNVERIFIED_BUNDLE_REFUSAL }),
        }
      : verificationBanner(context, stamps);
  // The checks ran and the records show, so the state is not `unable` (#1214);
  // `verified` would claim all of them passed. A display override: AAC's
  // verdict is unchanged, and an incomplete or failed one keeps its own banner.
  // A sale section the records do not support is never read as passed.
  const saleUnmet = await dealSaleClaimUnmet(bundle);
  if ((moduleRefused || saleUnmet) && bannerModel.state === "verified") {
    const notChecked = verificationCheckLists(
      context.bundle,
      context.verification,
      {
        stamps,
        ...(context.strict === undefined ? {} : { strict: context.strict }),
      },
    ).notChecked;
    bannerModel = {
      ...bannerModel,
      state: "incomplete",
      verdict: "incomplete",
      line:
        notChecked.length > 0
          ? VERIFICATION_BANNER_LINES.incomplete
          : VERIFICATION_BANNER_LINES.incompleteNoList,
      detail: "",
    };
  }
  // A failed one is already `reportFailed`'s.
  if (otherSideSigned === "unchecked")
    bannerModel = withOtherSide(bannerModel, otherSideSigned);
  // A part of the report this page cannot read is a failed check of the page's
  // (#3541): the page never reads as passed, or as only incomplete.
  const unreadableClaims = (
    verified ? ((await resultRootOf(context))?.claims ?? []) : []
  ).filter(isUnreadable);
  const unreadableLines = unreadableClaims.map(
    (c) => `${c.id}: ${c.failure ?? "verification failed"}`,
  );
  let countedLine: string | undefined;
  if (unreadableLines.length > 0 && bannerModel.state !== "failed")
    bannerModel = {
      ...bannerModel,
      state: "failed",
      verdict: "invalid",
      line: VERIFICATION_BANNER_LINES.failed,
      detail: UNREADABLE_LINE,
    };
  const records = object(bundle).records;
  const coverage = {
    uncheckpointed: bannerModel.uncheckpointed,
    total: Array.isArray(records) ? records.length : 0,
  };

  // The core's strip opens L0 on a verified bundle whose root is an
  // Evidence Result (core-strip.ts; presentation contract section 9.1). Its
  // words are the contract report's, in the grouping the module draws and
  // the page's wording pack; a page with no Result draws no strip.
  let strip: CoreStripModel | undefined;
  let bandLabel: string | undefined;
  let chartsNode: HTMLElement | undefined;
  let awaiting = false;
  // An Outcomes case-set page whose header has a title takes it as the
  // page's one title, ahead of the headline (capsule-viewer#868).
  let coreTitle = false;
  const chartDigests = await chartDigestsOf(options.charts);
  const contract = await pageContract(options.contract);
  const charted = options.charts !== undefined && options.charts.length > 0;
  if (verified) {
    const result = await resultRootOf(context);
    if (result !== undefined)
      plan = pagePlanOf(
        selected,
        choice,
        isCaseSetWith(result, readCaseDays(options.caseDays)),
      );
    // The generic Result page draws its tiles under the banner's line, so the
    // line names what they leave out (#3665).
    const generic =
      selected?.module === resultModule ||
      (selected?.module.manifest.id === CONTRACT_REPORT_MANIFEST.id &&
        plan?.drawn === undefined);
    if (generic && bannerModel.detail === UNREADABLE_LINE) {
      countedLine = unreadableCountedLine(unreadableClaims.map((c) => c.id));
      bannerModel = { ...bannerModel, detail: countedLine };
    }
    const words =
      result === undefined && !charted
        ? undefined
        : await contractReportWords(
            wordsOf(),
            effectiveWording(),
            {
              // A pack written for another contract names none of these
              // rules, on the strip as in the report body.
              singleContract:
                result !== undefined &&
                (await otherContract(effectiveWording(), result)) ===
                  undefined &&
                citesOneContract(
                  result,
                  pairsCalibration(
                    plan?.shown ?? choice?.layout ?? defaultLayout(),
                  ),
                ),
            },
            choice?.internal === true,
          );
    // A carried case whose bytes are not the ones its record sealed (#3799) is named under the banner, its id as
    // written; the case itself shows nothing and the others are read.
    if (alteredCases.length > 0 && result !== undefined) {
      let oneUnitPerCase = false;
      try {
        oneUnitPerCase = shareTotalOf(result) !== null;
      } catch {
        /* not a Result the unit count reads */
      }
      countedLine = alteredCasesLine(
        alteredCases,
        cases.length,
        caseNoun(words, oneUnitPerCase),
      );
      bannerModel = { ...bannerModel, detail: countedLine };
    }
    // The case-set label of the title band, on a report whose page carries
    // the case-set notice. It is shown only by the rule that draws the band
    // (core-strip.ts, under REPORT_ROOT), so the two show together: not on
    // a frame redrawn after a refusal, nor on a Result page without the
    // report's chrome.
    const caseSet = root.ownerDocument.querySelector(CASE_SET_NOTICE) !== null;
    if (result !== undefined && caseSet)
      bandLabel = words!.t("page.band.label");
    if (result !== undefined) awaiting = regradesAwaiting(context, result);
    if (result !== undefined && plan?.drawn?.frame.coreTitle === true)
      coreTitle =
        (readPresentationBlock(bundle)?.title?.trim() ?? "") !== "" &&
        isCaseSetWith(result, readCaseDays(options.caseDays));
    if (result !== undefined)
      strip = await coreStripModel(
        result,
        words!,
        resultDocument(context, result),
        copyOf(options),
      );
    // The strip's sealed figures count informational rules; a report's
    // derived figures leave them out, so the card says so itself (#1044,
    // #1163). Only when a report is drawn, never the generic Result page.
    const drawn = plan?.drawn;
    // Only the frames whose default pack words the note have a headline that
    // counts conversations; a host's own key of that name is not one.
    const frameWords = drawn?.frame.words;
    const unitsKey = `${frameWords}.units-note`;
    if (
      strip !== undefined &&
      frameWords !== undefined &&
      DEFAULT_PACKS[frameWords].entries[unitsKey] !== undefined
    )
      strip = { ...strip, unitsNote: words!.t(unitsKey) };
    if (
      strip !== undefined &&
      drawn !== undefined &&
      informationalClaims(result, contract.checked)
    )
      strip = {
        ...strip,
        sealedNote: words!.t(`${drawn.frame.words}.rtier.sealed-note`),
      };
    // With no Result there is no dataset: each chart shows its notice
    // (chart-no-dataset), never nothing.
    if (charted)
      chartsNode = await drawCharts(
        context,
        result,
        options.charts!,
        chartDigests,
        words!,
        caseSet,
        readCaseDays(options.caseDays),
        plan?.frame.chartsMarkInformational === true &&
          informationalClaims(result, contract.checked),
      );
  } else
    // A failed bundle has no L1 (contract I1); the verification page says
    // why no chart was drawn.
    for (const digest of chartDigests)
      digest.refused = "the bundle did not verify";

  // The host's three regions, in order after the banner and the header
  // (presentation contract section 9.1). L2 opens with the core's
  // verification section, drawn last but placed first; a module's L2 detail
  // follows it.
  const depth = options.depth ?? "L0";
  const region = (name: string): HTMLElement => {
    const node = document.createElement("div");
    node.dataset.region = name;
    return node;
  };
  let regions = {
    L0: root,
    L1: root,
    L2: root,
    core: root,
  };
  let bar!: HTMLElement;
  // A refused deal receipt's finding codes, taken out of the banner (#3923).
  let failureCodes: string | null = null;
  let earlierFormDetail: string | null = null;
  // The level-2 wrapper of the drawn frame, which the depth control closes on screen.
  let l2Wrap!: HTMLElement;
  let stripNode: HTMLElement | undefined;
  // On a Result page the strip and the counts sit in their own region after
  // the banner (presentation contract 9.1, #1282): the page opens with the
  // module's one line, the banner follows, then the sealed aggregate.
  let stripRegion: HTMLElement | undefined;
  // After the strip on a Result page: the core's identity line first, then
  // the rest of L0 (verification-display 6.2, #769).
  let restNode: HTMLElement | undefined;
  let identityNode: HTMLElement | undefined;
  // The first screen's check counts, right under the strip (#605).
  let countsNode: HTMLElement | undefined;
  // A receipt page's core (#489): capsulectl's answers in its one check
  // list, its witness line, one ladder and the receipt pack's words.
  const receipt = verified
    ? receiptCoreOf(selected?.module, context, reading, root, countersignedCopy)
    : undefined;
  // The one witness line on the holder's own receipt page is the core's,
  // in capsulectl's voice (#424, #489): drawn under the banner in place of
  // the file's notice, on every frame.
  const bannerBook =
    receipt?.bookWitness?.status === "verified"
      ? receipt.bookWitness
      : undefined;
  // A drawn receipt keeps its witness out of the banner (#682); a receipt module that failed and was discarded brings it back.
  let receiptQuiet = receipt?.dealV1 === true && !refuseModule;
  // A count-free receipt's banner (#1027) holds only while its module's Checks section is on the page; a receipt module that
  // failed and was discarded brings back the banner's count and its details line as the verifier gave it.
  let receiptCountFree = receipt?.countFreeBanner === true && !refuseModule;
  // A witness time stamp that failed is not "no receipt": the top says what the receipt below says (#3927), and the
  // page takes no passing look.
  const bookFailed = receipt?.bookWitness?.status === "failed";
  // The trust glyph's state, from the facts the banner and the witness line draw from (#1285).
  const trust = trustGlyphState({
    bannerState: bannerModel.state,
    witness: glyphWitness(bundle, witnessStatus(bundle, withStrict(context))),
    bookWitnessVerified: bannerBook !== undefined,
    verdict: bannerModel.verdict,
    open:
      bannerModel.refusal !== undefined ||
      bookFailed ||
      moduleRefused ||
      coverage.uncheckpointed > 0 ||
      saleUnmet,
    dealRules: isDealReceipt(bundle),
  });
  // A deal receipt that did not verify and draws no receipt: its page says so in the reader's words (#557).
  const refusedDeal =
    !verified && selected === undefined && isDealReceipt(bundle);
  const drawFrame = (): void => {
    root.dataset.trustState = trust;
    // An earlier draw's view: a redraw without the depth control must not stay on Summary.
    delete root.dataset.depthShown;
    root.replaceChildren();
    root.classList.remove("cv-shell-chrome");
    renderPresentationHeader(root, bundle, bandLabel, coreTitle);
    const witnessSaid = bannerWitnessNotice(
      bannerModel,
      bundle,
      withStrict(context),
      bannerBook !== undefined || bookFailed,
    );
    // The notice below the banner says no witness covers the log, so AAC's
    // own sentence for it is not said again (capsule-viewer#1346).
    let detail = bannerModel.detail;
    if (
      !receiptQuiet &&
      (witnessSaid === "not-witnessed" || witnessSaid === "file-no-receipt")
    )
      detail = detail.replace(AAC_NO_WITNESS_SENTENCE, "").trim();
    // A time-stamp the witness gave for the host's log says so in the banner too (Sherlock2, Buzz 08e5e680, host-log-witness-v0 4.3).
    const viaHost =
      bannerBook?.status === "verified" &&
      bannerBook.r1 === true &&
      bannerBook.via !== undefined;
    if (receipt !== undefined && bannerBook?.status === "verified")
      detail = viaHost
        ? detail.replace(
            AAC_NO_WITNESS_SENTENCE,
            receiptWord("rung.book_witness_banner_host_detail"),
          )
        : scopedWitnessDetail(detail);
    // The verifier was not given the witness's directory (or found no stamp it could accept), so the page cannot say none
    // vouched, and "only its producer vouches" would be a claim it did not check (hand run 0.36.0, N1).
    const bookWitnessWithheld = witnessCheckWithheld(receipt);
    const witnessUnchecked =
      bookWitnessWithheld &&
      bannerModel.line === VERIFICATION_BANNER_LINES.noWitness;
    if (bookFailed) detail = detail.replace(AAC_NO_WITNESS_SENTENCE, "").trim();
    if (bookWitnessWithheld)
      detail = detail.replace(AAC_NO_WITNESS_SENTENCE, "").trim();
    // A producer's selection with nothing else unchecked is said in words,
    // not in the verifier's reason code (capsule-viewer#1346).
    if (selectionOnly(besideEarlierForm(context)))
      detail = detail.replace(AAC_SELECTION_SENTENCE, SELECTION_WORDS);
    // An earlier-form checkpoint's library sentences are long, and a receipt already says it in one sentence under what was
    // bought: they move under the checks, so the answer stays on a phone's first screen. A refused deal page draws no such
    // sentence and never says "proof" (#3927), so it says that one sentence in their place.
    if (
      (receipt !== undefined || refusedDeal) &&
      detail.includes(EARLIER_FORM_SENTENCE)
    ) {
      detail = detail
        .replace(EARLIER_FORM_SENTENCE, refusedDeal ? EARLIER_TITLE : "")
        .trim();
      if (!refusedDeal) earlierFormDetail = EARLIER_FORM_SENTENCE;
    }
    // A refused deal receipt says what failed in plain words; the sentence with the codes moves under the checks (#3923).
    if (refusedDeal) {
      const spoken = dealBannerDetail(detail);
      detail = spoken.plain;
      failureCodes = spoken.codes;
    }
    const said = { ...bannerModel, detail };
    // Only the holder's own receipt, with their verifier's pass on the stamp.
    const line =
      bookFailed && said.line === VERIFICATION_BANNER_LINES.noWitness
        ? WITNESS_FAILED_LINE
        : said.line === VERIFICATION_BANNER_LINES.noWitness &&
            bannerBook !== undefined &&
            copyOf(options) !== "shared"
          ? viaHost
            ? receiptWord("rung.book_witness_banner_host")
            : VERIFICATION_BANNER_LINES.witnessCheckedByVerifier
          : witnessUnchecked
            ? receipt?.bookWitness?.status === "withheld" &&
              receipt.bookWitness.r1 === true
              ? withheldWitnessLine(receipt.bookWitness, "banner")
              : uncheckedWitnessLine(receipt)
            : said.line;
    bar = renderVerificationBanner(
      root,
      // An Evidence Result page and a count-free receipt draw a trust section: their banner carries no token.
      strip === undefined && !receiptCountFree
        ? { ...said, line }
        : {
            ...said,
            line,
            detail:
              // The claims it names keep their ids as written (#3665).
              said.detail === countedLine
                ? said.detail
                : plainBannerDetail(said.detail),
          },
      coverage,
      // The banner's own line already names the missing witness: one
      // statement, not two (#1298, presentation contract 6.2).
      said.line === VERIFICATION_BANNER_LINES.noWitness &&
        witnessSaid === "not-witnessed"
        ? undefined
        : witnessSaid,
      bannerBook,
      copyOf(options) === "shared",
      receiptQuiet,
      trust,
      // A receipt page draws its own seal for the business outcome, so the trust character is not added there.
      receipt === undefined,
      // A report: a Result page that is not a receipt. A failed one says so in the statement alone.
      strip === undefined || receipt !== undefined
        ? undefined
        : checkedLine(
            context.strict === undefined
              ? "not-run"
              : said.state !== "failed" && said.verdict === "valid"
                ? "passed"
                : "unfinished",
            {
              ...options.trust,
              copy: copyOf(options),
              signed: signedWith(context.bundle),
              // Any report over cases says what its copy carries (#3241).
              cases:
                caseCount(strip.result) > 0 ||
                isCaseSetWith(strip.result, readCaseDays(options.caseDays)),
              // Only the Outcomes report calls itself a copy in the timed sentence.
              caseSet:
                plan?.drawn?.frame.statesCopyCarried === true &&
                readCaseDays(options.caseDays) !== undefined,
              carried: carriedText(strip.result),
            },
          ),
      // A refused presentation draws the full banner (the frame check failed).
      refusal === undefined &&
        strip !== undefined &&
        receipt === undefined &&
        isCaseSetWith(strip.result, readCaseDays(options.caseDays)) &&
        caseCount(strip.result) > 0,
      refusedDeal && trust === "conflicting" ? "Checks failed" : undefined,
    );
    const L2 = region("L2");
    const core = region("L2-core");
    // On a receipt page the receipt module reads where the core's check
    // list is, to point at it in place of drawing its own (#489).
    if (receipt !== undefined) core.dataset.checkedId = CHECKED_SECTION_ID;
    const L2module = region("L2-module");
    L2.append(core, L2module);
    l2Wrap = L2;
    // On a failed bundle L0 and L1 are not created (presentation contract
    // section 9.1, I1): no module renders, and a notice goes before L2.
    // A deal receipt with replaced contents keeps its regions under the failed
    // banner (#3799).
    if (drawable) {
      regions = { L0: region("L0"), L1: region("L1"), L2: L2module, core };
      // A refused report draws no lines, so the card says nothing of them.
      stripNode =
        strip === undefined
          ? undefined
          : renderCoreStrip(
              refusal === undefined
                ? strip
                : { ...strip, sealedNote: undefined, unitsNote: undefined },
            );
      countsNode = undefined;
      identityNode = undefined;
      restNode = undefined;
      stripRegion = undefined;
      if (stripNode !== undefined) {
        countsNode = renderCoreCounts(strip!.words);
        stripRegion = region("L0-strip");
        stripRegion.append(stripNode, countsNode);
        identityNode = renderCoreIdentity(strip!);
        restNode = region("L0-rest");
        restNode.append(identityNode);
      }
      // The charts open L1, in the order the build gave them (chart-view.ts).
      if (chartsNode !== undefined) regions.L1.append(chartsNode);
      // A Result page opens with its answer: L0 (the module's one line)
      // comes before the banner, then the banner, then the strip and the
      // counts (presentation contract section 9.1, #1282). Every other page
      // keeps the banner first: while the checks run (checking), a refused,
      // failed or unable-to-verify bundle, and any page with no Result strip.
      if (stripNode !== undefined) {
        root.insertBefore(regions.L0, bar);
        root.append(stripRegion!, restNode!, regions.L1, L2);
      } else root.append(regions.L0, regions.L1, L2);
    } else {
      regions = { L0: root, L1: root, L2: L2module, core };
      root.append(L2);
    }
  };
  /** A page-level notice: first in L1, or before L2 on a failed bundle. */
  const notice = (note: HTMLElement): void => {
    if (drawable) regions.L1.append(note);
    else root.insertBefore(note, regions.core.parentElement);
  };
  drawFrame();
  // The banner, its details line and its witness notice are the core's
  // (contract sections 3 and 6.2). A module that, while it renders, changes
  // their words, structure or attributes, hides or moves them, puts anything
  // before them but the core's own header, or draws a second banner, is
  // discarded for the
  // refusal like one that throws. The bar's summary line is empty until the
  // verification section fills it, after every module has rendered. These
  // checks catch a module's mistakes; they do not hold against module code
  // written to hide the banner, which the builder's pin governs (#125).
  const snapshot = (parts: readonly Element[]): string =>
    JSON.stringify(parts.map((part) => part.outerHTML));
  // How the frame looks: the computed properties that decide whether its
  // words can be read, for every element of each part, the root and the
  // root's ancestors, with the root's chrome class as given (the one
  // restyling a module may ask for, setChromeClass). A stylesheet a module adds that changes any of
  // them, hiding the banner included, is caught by comparing with this as it
  // was before the module rendered, so a host that was already hidden (an
  // inactive tab) is no module's doing. Empty off a document, where no
  // styles apply; the static builder renders on a root in its document for
  // this reason.
  const looks = (parts: readonly Element[], chromed: boolean): FrameLook => {
    const view = root.ownerDocument.defaultView;
    if (!root.isConnected || view === null)
      return {
        look: "",
        offsets: [],
        place: [0, 0],
        below: 0,
        readable: "unseen",
        clips: [],
      };
    const had = root.classList.contains("cv-shell-chrome");
    root.classList.toggle("cv-shell-chrome", chromed);
    // The root's ancestors too, up to <html>: a transform, opacity, filter,
    // clip or offset on any of them scales, hides or moves the banner while
    // every value on the banner itself stays the same.
    const ancestors: Element[] = [];
    for (let at = root.parentElement; at !== null; at = at.parentElement)
      ancestors.push(at);
    // The L0 region's own box too, but not what a module writes in it: a
    // module that hides or moves the region hides the strip.
    const elements = [
      ...ancestors,
      root,
      ...(stripNode === undefined ? [] : [regions.L0]),
      ...(stripRegion === undefined ? [] : [stripRegion]),
      ...(restNode === undefined ? [] : [restNode]),
      ...parts.flatMap((part) => [part, ...part.querySelectorAll("*")]),
    ];
    // A browser also computes each element's ::before and ::after, whose
    // content can add words to the banner; jsdom computes no pseudo-element.
    const jsdom = view.navigator.userAgent.includes("jsdom");
    const pseudos = jsdom ? [null] : [null, "::before", "::after"];
    const offsets: number[] = [];
    const seen = JSON.stringify(
      elements.flatMap((element, at) =>
        pseudos.map((pseudo) => {
          const style = view.getComputedStyle(element, pseudo);
          // A ::before or ::after whose content is none or normal generates
          // no box, so nothing else about it can show or hide a word; only
          // that it has none is compared. WebKit (Safari 18) reports some of
          // such a pseudo's properties as "" after a relayout, at some
          // widths only, which read as a change (capsule-viewer#976).
          const content =
            pseudo === null ? "" : style.getPropertyValue("content");
          if (pseudo !== null && (content === "none" || content === "normal"))
            return ["no-box"];
          const ancestor = at < ancestors.length;
          const [transform, moves] = ancestor
            ? splitTransform(style.getPropertyValue("transform"))
            : [undefined, []];
          offsets.push(...moves);
          return [
            ...(ancestor ? ANCESTOR_LOOK : FRAME_LOOK).map((name) =>
              style.getPropertyValue(name),
            ),
            ...(transform === undefined ? [] : [transform]),
            ...[...SIDE_MARGINS, ...(ancestor ? ANCESTOR_OFFSETS : [])].flatMap(
              (name) => {
                const value = style.getPropertyValue(name);
                const px = Number.parseFloat(value);
                offsets.push(Number.isNaN(px) ? 0 : px);
                return Number.isNaN(px) ? [value] : [];
              },
            ),
            ...(pseudo === null ? [] : [style.getPropertyValue("content")]),
          ];
        }),
      ),
    );
    // Where the bar sits in the document: its box plus every scroll offset
    // above it, so a reader's scrolling moves nothing. A scroll offset is in
    // its container's own px, mapped into viewport px by the transforms on
    // and above the container (linearTransform), which no module can
    // change; the viewport's own is in viewport px already.
    const box = parts[0]!.getBoundingClientRect();
    const place: [number, number] = [box.left, box.top];
    // A box with `position: fixed` stays put while the boxes between it and
    // its containing block scroll (the viewport, or the nearest ancestor that
    // makes one for it), so their offsets are left out.
    let fixed = false;
    for (let at = parts[0]!.parentElement; at !== null; at = at.parentElement) {
      const style = jsdom ? undefined : view.getComputedStyle(at);
      if (fixed && style !== undefined && holdsFixed(style)) fixed = false;
      if (!fixed && (at.scrollLeft !== 0 || at.scrollTop !== 0)) {
        const move =
          at === root.ownerDocument.scrollingElement || jsdom
            ? { x: at.scrollLeft, y: at.scrollTop }
            : linearTransform(at, view).transformPoint({
                x: at.scrollLeft,
                y: at.scrollTop,
              });
        place[0] += move.x;
        place[1] += move.y;
      }
      if (style?.position === "fixed") fixed = true;
    }
    // Every word of the banner and the strip: a module's content laid over
    // the strip is caught as one laid over the banner is.
    const words = readable(parts, root);
    // The strip stays at the top of its region, where the core puts it:
    // nothing a module draws, laid out ahead of it (a flex or grid `order`,
    // a float), pushes it down. (The banner precedes the strip's region on a
    // Result page, #1282, so the strip is measured against its region, not
    // against the bar.)
    const strip = parts.find((part) => part === stripNode);
    // The gap from the banner's last part to the strip's region, and from the
    // region to the rest of L0, are the core's own margins and stay the same
    // whatever a module draws; a module that orders the rest of L0 (or the
    // answer's region) across the strip makes one of them jump, and is caught
    // here with the strip's own offset in its region.
    // The banner's own last part (its witness notice, details line or bar),
    // not the identity line that ends the held parts.
    const lastBannerPart =
      [...parts]
        .reverse()
        .find(
          (part) =>
            part === bar ||
            part.hasAttribute("data-banner-detail") ||
            part.hasAttribute("data-witness-notice") ||
            part.hasAttribute("data-banner-checked"),
        ) ?? bar;
    const below =
      jsdom ||
      strip === undefined ||
      stripRegion === undefined ||
      restNode === undefined
        ? 0
        : Math.abs(
            strip.getBoundingClientRect().top -
              stripRegion.getBoundingClientRect().top,
          ) +
          Math.abs(
            stripRegion.getBoundingClientRect().top -
              lastBannerPart.getBoundingClientRect().bottom,
          ) +
          Math.abs(
            restNode.getBoundingClientRect().top -
              stripRegion.getBoundingClientRect().bottom,
          );
    // The visible size of every box that clips the banner, from <html> down
    // to the banner's own elements: a module that shrinks one (a scrolling
    // host's height set to 0) clips the banner wherever the reader has
    // scrolled. Which boxes clip is compared exactly (`overflow` and
    // `contain` are in the looks). A width may shrink by one assumed classic
    // scrollbar, as when the page or the box itself grows one, and a height
    // by as much as the box's own scrollbar across its bottom grew. The size is
    // mapped into viewport px through the transforms on and above the box,
    // which no module can change.
    const clips = jsdom
      ? []
      : elements.flatMap((element) => {
          const style = view.getComputedStyle(element);
          if (
            style.overflowX === "visible" &&
            style.overflowY === "visible" &&
            !/paint|strict|content/.test(style.contain) &&
            style.contentVisibility !== "auto"
          )
            return [];
          // In viewport px, as the slack is: under a page zoom a scrollbar
          // takes more of a box's own px.
          const matrix = linearTransform(element, view);
          const across = matrix.transformPoint({ x: element.clientWidth });
          const down = matrix.transformPoint({ y: element.clientHeight });
          // The scrollbar across the box's bottom, in viewport px: the box's
          // height may shrink by only as much as that grows. A page's own
          // scrollbar leaves any other height alone. The viewport's is what
          // its height lacks of the window's.
          // The viewport's size is in viewport px already, as its scroll
          // offsets are.
          const viewport = element === root.ownerDocument.scrollingElement;
          const width = viewport
            ? element.clientWidth
            : Math.hypot(across.x, across.y);
          const height = viewport
            ? element.clientHeight
            : Math.hypot(down.x, down.y);
          const own = matrix.transformPoint({
            y:
              element instanceof view.HTMLElement && !viewport
                ? Math.max(
                    0,
                    element.offsetHeight -
                      element.clientHeight -
                      Number.parseFloat(style.borderTopWidth) -
                      Number.parseFloat(style.borderBottomWidth),
                  )
                : 0,
          });
          const bar = viewport
            ? Math.max(0, view.innerHeight - height)
            : Math.hypot(own.x, own.y);
          return [
            {
              width,
              height,
              bar,
            },
          ];
        });
    root.classList.toggle("cv-shell-chrome", had);
    return { look: seen, offsets, place, below, readable: words, clips };
  };
  // The core strip (core-strip.ts) is held to the same rules as the
  // banner: its words, structure and look are the core's, and it opens its
  // own region, right after the banner (#1282).
  // The frame is the bar, then its details line and its witness notice
  // when it has them, in that order.
  const frameOf = () => {
    const parts: Element[] = [bar];
    for (const mark of [
      "data-banner-detail",
      "data-witness-notice",
      "data-banner-checked",
    ]) {
      const next = parts[parts.length - 1]!.nextElementSibling;
      if (next?.hasAttribute(mark)) parts.push(next);
    }
    const held = [
      ...parts,
      ...(stripNode === undefined ? [] : [stripNode]),
      ...(countsNode === undefined ? [] : [countsNode]),
      ...(identityNode === undefined ? [] : [identityNode]),
    ];
    return {
      parts,
      held,
      // What comes before the page's first part: the header chrome, or none.
      header:
        stripNode === undefined
          ? bar.previousElementSibling
          : regions.L0.previousElementSibling,
      words: snapshot(held),
      looks: {
        plain: looks(held, false),
        chrome: looks(held, true),
      },
    };
  };
  // Measured only when a module will render: it lays out the page.
  let frame =
    selected !== undefined || section !== undefined ? frameOf() : undefined;
  // The strip opens its region, which follows the banner (#1282); L0 (the
  // module's one line) follows the header chrome directly, before the banner; no
  // other node on the page carries the strip's marker. On a page with no
  // Result, nothing on it may carry the marks of the Result's counts
  // (RESULT_COUNT_MARKS): a module or layout there draws no claim counts,
  // tallies or coverage (the 2026-10-25 ruling on #81, condition 2).
  // What L0 holds before the banner besides the strip and the counts
  // (verification-display 6.2, #769): style elements and blank text draw
  // nothing; every other node is the module's, and at most one may stay.
  const isElement = (node: Node): node is Element => node.nodeType === 1;
  const drawsNothing = (node: ChildNode): boolean =>
    (isElement(node) && node.tagName === "STYLE") ||
    (node.nodeType === 3 && (node.textContent ?? "").trim() === "");
  const openingNodes = (): ChildNode[] => {
    const nodes: ChildNode[] = [];
    for (let at = regions.L0.firstChild; at !== null; at = at.nextSibling)
      if (!drawsNothing(at)) nodes.push(at);
    return nodes;
  };
  // A module's one line (6.2): the wrapper the module marks `data-opening`
  // holds at most one element, a paragraph whose every descendant is inline,
  // so no table, list, card or second block can hide inside it.
  const INLINE = new Set([
    "SPAN",
    "DATA",
    "B",
    "I",
    "EM",
    "STRONG",
    "A",
    "SMALL",
    "SUP",
    "SUB",
    "ABBR",
    "CODE",
    "TIME",
    "MARK",
  ]);
  const openingIntact = (node: ChildNode): boolean => {
    if (!isElement(node) || !node.hasAttribute("data-opening")) return false;
    const inner = [...node.childNodes].filter((child) => !drawsNothing(child));
    if (inner.length === 0) return true;
    const line = inner[0]!;
    return (
      inner.length === 1 &&
      isElement(line) &&
      line.tagName === "P" &&
      [...line.querySelectorAll("*")].every(
        (part) =>
          INLINE.has(part.tagName) &&
          // Not turned into a block or a box with a height by CSS (jsdom
          // computes no default display and says "").
          ["inline", ""].includes(
            part.ownerDocument.defaultView?.getComputedStyle(part).display ??
              "",
          ),
      )
    );
  };
  // After a module has rendered: the node it marked `data-opening`, first in
  // L0, is its one line and stays before the banner; whatever else it wrote
  // goes after the banner, in order, behind the core's identity line. A
  // module that marks none has nothing before the banner.
  const splitOpening = (): void => {
    if (restNode === undefined) return;
    const [first, ...others] = openingNodes();
    const keep =
      first !== undefined &&
      isElement(first) &&
      first.hasAttribute("data-opening");
    for (const node of keep ? others : openingNodes()) restNode.append(node);
  };
  const stripIntact = (header: Element | null): boolean => {
    if (stripNode === undefined)
      return root.querySelector(RESULT_COUNT_MARKS) === null;
    return (
      regions.L0.parentNode === root &&
      regions.L0.previousSibling === header &&
      openingNodes().length <= 1 &&
      openingNodes().every(openingIntact) &&
      stripRegion !== undefined &&
      stripRegion.parentNode === root &&
      stripRegion.firstChild === stripNode &&
      stripNode.nextSibling === countsNode &&
      countsNode?.nextSibling === null &&
      !stripNode.hidden &&
      restNode !== undefined &&
      restNode.parentNode === root &&
      restNode.previousSibling === stripRegion &&
      restNode.firstChild === identityNode &&
      root.querySelectorAll(`[${CORE_STRIP_ATTRIBUTE}], .cv-strip`).length ===
        1 &&
      root.querySelectorAll(`[${CORE_COUNTS_ATTRIBUTE}], .cv-counts`).length ===
        1
    );
  };
  const assertFrameIntact = (): void => {
    const at = frame!;
    const [top, ...below] = at.parts as [HTMLElement, ...Element[]];
    const pill = top.querySelector("[data-verify]");
    const banners = root.querySelectorAll(
      "[data-verify], [data-banner-detail], [data-witness-notice], [data-banner-checked]",
    );
    const expected = [pill, ...below];
    if (
      pill === null ||
      banners.length !== expected.length ||
      expected.some((part, i) => banners[i] !== part) ||
      // Nodes, not elements: a bare text node before the banner is words
      // too. The core draws no text node at the root.
      root.firstChild !==
        (at.header ?? (stripNode === undefined ? top : regions.L0)) ||
      top.previousSibling !==
        (stripNode === undefined ? at.header : regions.L0) ||
      (at.header !== null && at.header.parentNode !== root) ||
      below.some((part, i) => part.previousElementSibling !== at.parts[i]) ||
      // Nodes, not elements: a bare text node between the banner and the
      // strip's region is words too.
      (stripRegion !== undefined &&
        stripRegion.previousSibling !== at.parts[at.parts.length - 1]) ||
      top.parentNode !== root ||
      top.hidden ||
      !stripIntact(at.header) ||
      snapshot(at.held) !== at.words ||
      !sameLook(
        looks(at.held, root.classList.contains("cv-shell-chrome")),
        root.classList.contains("cv-shell-chrome")
          ? at.looks.chrome
          : at.looks.plain,
      )
    )
      throw new Error("a module altered the verification banner");
  };
  if (refused.length > 0)
    root.dataset.presentationRefused = refused.map((r) => r.id).join(" ");
  else delete root.dataset.presentationRefused;
  let chrome: string | undefined;
  // Every stylesheet in the page before a module renders: what is new by the time the page settles is the module's.
  const stylesBefore = styleInventory(root);
  if (selected !== undefined && !refuseModule) {
    const host: WordedHost = {
      L0: regions.L0,
      L1: regions.L1,
      L2: regions.L2,
      depth,
      ...(options.wording === undefined ? {} : { wording: options.wording }),
      ...(plan === undefined ? {} : { plan }),
      ...(guestRun ? { guestRun } : {}),
      trust: {
        ...options.trust,
        copy: copyOf(options),
        ...(options.verifierHint === undefined
          ? {}
          : { verifierHint: options.verifierHint }),
      },
      ...(contract.checked === undefined ? {} : { contract: contract.checked }),
      ...(readCaseDays(options.caseDays) === undefined
        ? {}
        : { caseDays: readCaseDays(options.caseDays)! }),
      // Only a calendar the checker accepted counts: a refused one draws a
      // notice, not a calendar.
      ...(chartsNode?.querySelector('figure[data-view="calendar"]') == null
        ? {}
        : { coreCalendar: true }),
      // The calendar says each week's blind checks, or the Result states
      // re-grades awaiting their summary, with or without charts: either way
      // an empty calibration section would contradict it, so none is drawn
      // (#987, #1004).
      ...(chartsNode?.querySelector('figure[data-view="calendar"] th.cv-wk') ==
        null && !awaiting
        ? {}
        : { coreWeek: true }),
      ...(coreDatingOf(chartsNode) === undefined
        ? {}
        : { coreDating: coreDatingOf(chartsNode)! }),
      views: {
        noScript: options.noScript === true,
        ...(strip?.sealedNote === undefined ? {} : { coreSealedNote: true }),
        ...(coreTitle ? { coreTitle } : {}),
        // The copy as the caller stated it, not `copyOf`'s default: the
        // contact view groups a holder-only handle only on a page stated
        // to be the holder's own (docs/design/report-views.md, Contacts).
        ...(options.trust?.copy === undefined
          ? {}
          : { statedCopy: options.trust.copy }),
      },
      ...(options.receipts === undefined
        ? {}
        : {
            receipts: {
              texts: options.receipts,
              open: (text: string, panel: HTMLElement) =>
                openReceipt(text, panel, options, guestRun),
              ...(options.receiptDeals === undefined
                ? {}
                : { deals: options.receiptDeals }),
            },
          }),
      setChromeClass(name: string): void {
        if (name !== OUTCOME_CHROME && name !== COMPLIANCE_CHROME)
          throw new Error(`unknown chrome class ${JSON.stringify(name)}`);
        chrome = name;
        // The card keeps its own frame; the pill keeps its look.
        root.classList.add("cv-shell-chrome");
      },
    };
    try {
      await selected.module.render(
        selected.model,
        host,
        presentationServices(context),
      );
      placeChartsInSlot(host, chartsNode, context, options.charts);
      splitOpening();
      assertFrameIntact();
    } catch {
      // Everything the module wrote is discarded; no other module is tried.
      chrome = undefined;
      receiptQuiet = false;
      receiptCountFree = false;
      refusal = "presentation-failed";
      drawFrame();
      frame = frameOf();
    }
  }
  if (refusal === undefined && resolution.kind === "no-presentation") {
    const note = element(
      "p",
      "No presentation is available for this bundle, audience and format. The records and their verification are below.",
    );
    note.dataset.notice = "no-presentation";
    notice(note);
  }
  // The section renders after the page module, into the same regions. If it
  // throws, everything any module wrote is discarded for the refusal.
  if (section !== undefined && refusal === undefined) {
    try {
      await section.module.render(
        section.model,
        {
          L0: regions.L0,
          L1: regions.L1,
          L2: regions.L2,
          depth,
          setChromeClass(): void {
            throw new Error("a section has no chrome");
          },
        },
        presentationServices(context),
      );
      splitOpening();
      assertFrameIntact();
    } catch {
      chrome = undefined;
      receiptQuiet = false;
      receiptCountFree = false;
      refusal = "presentation-failed";
      drawFrame();
    }
  }
  // A module may still draw once its render has returned, from a timer or
  // the next frame: a toolbar or a modal it opens when its data is in. The
  // frame is checked again after the page settles, after the next frame and
  // then the timers already due. Anything a module draws later is out of
  // reach (#125). jsdom lays nothing out, so there the checks above are the
  // last.
  const view = root.ownerDocument.defaultView;
  const watchLate =
    refusal === undefined &&
    (selected !== undefined || section !== undefined) &&
    root.isConnected &&
    view !== null &&
    !view.navigator.userAgent.includes("jsdom");
  if (watchLate) {
    await settled(view);
    try {
      assertFrameIntact();
    } catch {
      chrome = undefined;
      receiptQuiet = false;
      receiptCountFree = false;
      refusal = "presentation-failed";
      drawFrame();
    }
  }
  // The stylesheets the module added by now, for the late guard (the core's own chart styles, cloned into the slots while
  // the module rendered, are the core's). Held as owners, so a sheet the browser makes anew when the core moves one is found.
  const stylesAfter = watchLate ? styleInventory(root) : undefined;
  const moduleOwners =
    stylesAfter === undefined
      ? []
      : [...stylesAfter.owners].filter(
          (el) => !stylesBefore.owners.has(el) && el.textContent !== CHART_CSS,
        );
  const moduleAdopted =
    stylesAfter === undefined
      ? []
      : [...stylesAfter.adopted].filter(
          (sheet) => !stylesBefore.adopted.has(sheet),
        );
  // Field and file names may take a second line after "_" or "." (#2802).
  for (const drawn of root.querySelectorAll<HTMLElement>(
    "[data-receipt-module]",
  ))
    allowBreaks(drawn);
  // The modules have drawn their cards (or none, on a refusal): a calendar
  // case link with no card points at its record, or is plain text (#942).
  settleCaseLinks(root);
  if (refusal !== undefined) {
    const note = element("p", PRESENTATION_REFUSALS[refusal]);
    note.dataset.refusal = refusal;
    notice(note);
  }
  // A deal receipt that did not verify (#557): the page is AAC's refusal and
  // its checks, so the buyer gets the plain statement first, above the banner.
  if (refusedDeal) {
    const checks = buildVerificationPageModel(
      bundle,
      context.verification,
      new Set(),
      {
        stamps,
        citedSigners: false,
        ...(context.strict === undefined ? {} : { strict: context.strict }),
      },
    ).checkLists;
    const alteredSteps = dealAlteredSteps(
      bundle,
      context.verification,
      context.strict?.records ?? [],
    );
    const causes = dealFailureCauses({
      failed: checks.failed,
      valueMismatch: valueMismatch(context.verification.disclosures),
      halfFailed:
        reading?.kind === "fail" &&
        reading.why === "report" &&
        reading.counterpartyHalf === "failed",
      reportFailedOther: reportFailed.some(
        (f) => f !== "unbound" && f !== "book",
      ),
      unbound: reportFailed.includes("unbound"),
      role: dealHolderRole(bundle),
      alteredSteps,
      alteredPayment: await dealAlteredPaymentStep(
        bundle,
        context.verification.disclosures,
        context.strict?.records ?? [],
        alteredSteps,
      ),
      words: (id) =>
        verificationCheckWords(
          id as VerificationCheckLists["page"][number],
          "failed",
          checks,
        ),
    });
    // The page's own finding on the deal book (#4117): something was changed, unless a check above already says so.
    if (
      reportFailed.includes("book") &&
      !checks.failed.some(
        (id) => id === "record-digests" || id === "producer-signatures",
      )
    )
      causes.unshift(DEAL_FAILURE_WORDS.changed);
    const box = element("section");
    box.dataset.dealFailure = "";
    const headline = element("h2", DEAL_FAILURE_WORDS.headline);
    headline.dataset.dealFailureHeadline = "";
    const about = dealFailureHeading(bundle, (written) => {
      const at = sealedInstant(written);
      return at === undefined || zoneStatement(written) !== "stated"
        ? undefined
        : copyTime(at, "shared");
    });
    const title = element("p", about.title);
    title.dataset.dealFailureTitle = "";
    box.append(title);
    if (about.asOf !== undefined) {
      const asOf = element("p", about.asOf);
      asOf.dataset.dealFailureAsOf = "";
      box.append(asOf);
    }
    box.append(headline);
    for (const cause of causes) {
      const line = element("p", cause);
      line.dataset.dealFailureCause = "";
      box.append(line);
    }
    const bought = element("p", DEAL_FAILURE_WORDS.bought);
    bought.dataset.dealFailureBought = "";
    box.append(bought);
    const next = element("p", DEAL_FAILURE_WORDS.next);
    next.dataset.dealFailureNext = "";
    box.append(next);
    root.insertBefore(box, root.firstChild);
    adoptDealFailureStyle(root);
  }
  // The interpreters this rendering actually ran (see extension-interpreters.ts):
  // the presentation header and the countersignature stamp always run; a
  // module's own interpreters only when that module rendered.
  const applied = new Set<ExtensionInterpreterId>([
    "presentation-header",
    "countersignature-stamp",
  ]);
  if (refusal === undefined)
    for (const ran of [selected, section])
      if (ran !== undefined)
        for (const id of moduleInterpreters(ran.module.manifest.id))
          applied.add(id);
  // A receipt module that leaves a slot in its Technical details (`data-core-slot`, after "For checkers") takes the
  // core's check card into it: the card is checker detail, so it sits under that disclosure and opens and closes with
  // it (#549, Sherlock2: Technical details is the last layer and the only outer disclosure). Its id stays; the banner's
  // link and the receipt's links open every disclosure around it before they scroll to it.
  const v0 =
    receipt === undefined || receipt.dealV1 === true
      ? null
      : v0TechnicalSlot(root, depth === "L2");
  drawYouChose(
    root,
    receipt,
    copyOf(options) === "shared" ? undefined : options.youChose,
    copyOf(options) === "shared" ? undefined : options.youSaidNo,
  );
  drawTermsPack(root, receipt, options.termsPack);
  drawApprovalNotes(root, receipt, options.approvalNotes);
  if (copyOf(options) !== "shared") drawJudged(root, receipt, options.judged);
  const coreSlot =
    receipt === undefined
      ? null
      : (v0?.slot ?? regions.L2.querySelector<HTMLElement>("[data-core-slot]"));
  // This view's own report pages explain their checks and identifiers
  // (#756-#762); a receipt, a contract report or a host's module is drawn
  // exactly as before.
  const explain =
    verified &&
    refusal === undefined &&
    receipt === undefined &&
    selected !== undefined &&
    REPORT_PAGE_MODULES.has(selected.module.manifest.id);
  const parts =
    coreSlot === null
      ? null
      : (v0?.parts ?? regions.L2.querySelector<HTMLElement>("[data-td-parts]"));
  // An x-deal-v1 copy given no verifier report draws no receipt (#405), so its module left no parts for the receipt's
  // section: the page ends on the one every other page has (#693).
  const dealWithNoReport =
    receipt?.dealV1 === true &&
    options.verifierReport === undefined &&
    // A receipt carried inside a report's panel is that report's, and keeps its card.
    root.closest(`[${RECEIPT_CARRIER_ATTRIBUTE}="report"]`) === null &&
    (selected?.model as { reason?: unknown } | undefined)?.reason ===
      "report_rule";
  const checked = await renderVerificationPage(
    regions.core,
    context,
    chrome === OUTCOME_CHROME,
    applied,
    refused,
    refusal === undefined && citesCheckedSigners(selected),
    // A contract report draws the hint once, as Technical details' "Re-check this file" line
    // (this page's own render, not another page's in the same document).
    options.verifierHint,
    depth,
    stamps,
    chartDigests,
    contract,
    verified
      ? {
          // A receipt page's record views take the receipt pack's record
          // words, laid over the generic pack's (#489).
          words:
            receipt === undefined
              ? await contractReportWords(
                  wordsOf(),
                  effectiveWording(),
                  { singleContract: false },
                  choice?.internal === true,
                )
              : receiptRecordWords(wordsOf(), root),
          voice: options.voice ?? "shared",
        }
      : undefined,
    CHECKED_SECTION_ID,
    reportFailed,
    verdictLine,
    receipt === undefined
      ? undefined
      : {
          ...receipt,
          ...(coreSlot !== null ? { inline: true } : {}),
          ...(parts !== null ? { parts } : {}),
          // A Mesh payment receipt's note carries the count, so its banner says none (actionstate#3829).
          countFreeBanner:
            receiptCountFree ||
            root.querySelector("[data-checked-count]") !== null,
          bannerDetail: bannerModel.detail,
          checksDrawn: root.querySelector('[data-surface="trust"]') !== null,
        },
    copyOf(options) === "shared",
    explain,
    options.trust?.checkedAt instanceof Date
      ? options.trust.checkedAt
      : undefined,
    // An Outcomes or EU report (the contract report template) sets its chrome class.
    chrome !== undefined
      ? "report"
      : // A page the banner calls failed keeps what failed in view, outside the folded ladder.
        (receipt === undefined || dealWithNoReport) &&
          bannerModel.state !== "failed"
        ? "page"
        : undefined,
    moduleRefused,
    options.noScript === true,
    plan?.frame ?? choice?.layout.frame ?? defaultLayout().frame,
    dealWithNoReport,
    plan,
    otherSideSigned === "failed" ? undefined : otherSideSigned,
    unreadableLines,
    refusedDeal,
    selected !== undefined &&
      REPORT_PAGE_MODULES.has(selected.module.manifest.id) &&
      selected.module.manifest.id !== BUILTIN_MANIFEST_NO_AGGREGATE.id,
  );
  // The finding codes go under this page's own checks section (#3923).
  if (failureCodes !== null) {
    const codes = element("p", failureCodes);
    codes.dataset.dealFailureCodes = "";
    (
      regions.core.querySelector(`#${CHECKED_SECTION_ID}`) ?? regions.core
    ).append(codes);
  }
  if (earlierFormDetail !== null) {
    const said = element("p", earlierFormDetail);
    said.dataset.earlierFormDetail = "";
    (
      regions.core.querySelector(`#${CHECKED_SECTION_ID}`) ?? regions.core
    ).append(said);
  }
  // The Result's id and judge pins, under Technical details (#1353).
  if (verified && identityNode !== undefined)
    (
      regions.core.querySelector("[data-technical-details]") ?? regions.core
    ).append(renderCoreResultIds(strip!));
  if (coreSlot !== null) {
    coreSlot.append(regions.core);
    linkTrustRows(root, coreSlot);
  }
  // A page that ends with Technical details has it last (#693): the module's own detail comes first.
  else if (
    verified &&
    (chrome !== undefined ||
      regions.core.querySelector("[data-technical-details]") !== null)
  ) {
    const L2 = regions.core.parentElement;
    L2?.append(regions.core);
  }
  // The History card module draws a Technical details panel of its own; the page has one (#693), so the card's own
  // checks and identifiers move into it, under the ladder, and the module's panel goes.
  const cardPanel = regions.L2.querySelector<HTMLElement>(
    'details[data-history="technical"]',
  );
  const recordsHeading = regions.core.querySelectorAll(
    "[data-technical-details] > .td-h",
  )[1];
  if (cardPanel !== null && recordsHeading !== undefined) {
    const kept = element("div");
    kept.className = "cv-history cvh-card cvh-module";
    kept.dataset.history = "technical";
    kept.append(
      ...[...cardPanel.childNodes].filter(
        (node) => (node as Element).tagName !== "SUMMARY",
      ),
    );
    recordsHeading.before(kept);
    cardPanel.closest('[data-depth="L2"]')?.remove();
  }
  keyVerifierHint(root, options.verifierHint);
  // Last, so everything that reads the section's parts has run (actionstate#3307).
  for (const drawn of root.querySelectorAll<HTMLElement>(
    "[data-technical-details]",
  ))
    layoutLadderOverview(drawn, checked.linesOf(drawn.parentElement ?? root));
  // The earlier-form finding code is long: a report table that names it takes smaller type, and the naming cell less side
  // padding, so two such columns still fit a wide page, in wider fonts too, without a word or the code being cut.
  for (const code of root.querySelectorAll<HTMLElement>(
    "[data-composition] td [data-derive]",
  ))
    if (code.textContent?.includes("checkpoint_earlier_form")) {
      const cell = code.closest("td")!;
      cell.style.paddingInline = "2px";
      cell.closest("table")!.style.fontSize = "0.92em";
    }
  // The top note already says a witness vouched and the verifier checked it: the receipt does not say whose check the stamp is again.
  const vouched =
    root.querySelector("[data-banner-witness-line]")?.textContent ?? "";
  const byVerifier = [
    VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
    receiptWord("rung.book_witness_banner_host"),
  ].map((line) => line.replace(/\.$/u, ""));
  if (byVerifier.some((line) => vouched.includes(line)))
    for (const again of root.querySelectorAll("[data-earlier-form-witness]"))
      again.remove();
  // A report page's scope note sits right under the banner, before the
  // module's content, beside the check result it qualifies (#757).
  if (checked.scope !== undefined) {
    // Where the missing witness is all that is open, say outright that nothing changed, and what that rests on (#4104).
    // A file that carries any witness receipt, verified here or not, never gets this sentence.
    if (
      checked.scope.dataset.witnessCarried === undefined &&
      // Any witness evidence counts, one the verifier sets aside (a stub), a witness chain and a composed member's
      // included: the same reading the seal takes (#3418).
      glyphWitness(bundle, "absent") === "absent" &&
      checked.counts.failed === 0 &&
      onlyWitnessMissing(bannerModel, coverage.uncheckpointed)
    ) {
      const unchanged = element(
        "p",
        REPORT_PAGE_WORDS.t("scope.unchanged-unwitnessed"),
      );
      unchanged.dataset.scope = "unchanged";
      checked.scope.prepend(unchanged);
    }
    root.insertBefore(checked.scope, regions.L0);
  }
  // Its styles go before the module's content too: the verification
  // section stays the page's last element.
  if (explain) {
    const style = element("style");
    style.dataset.reportPageCss = "";
    style.textContent = REPORT_PAGE_CSS;
    root.insertBefore(style, regions.L0);
    // A host that blocks the styles a script inserts (the Claude app's artifact page, #1066) and gives the page no shell
    // leaves the text the browser's default black on a host page that may be dark. A style property set through the
    // CSSOM is not a style the host's policy blocks, so the report's container names its scheme and text colour here as
    // well. Only where no shell defines --aac-fg: with the shell, the page's own tokens already do this.
    const view = root.ownerDocument.defaultView;
    if (
      view !== null &&
      view.getComputedStyle(root).getPropertyValue("--aac-fg").trim() === ""
    ) {
      root.style.setProperty("color-scheme", "light dark");
      root.style.setProperty("color", "CanvasText");
    }
  }
  // The page is assembled: the one place that decides how the witness is
  // named says it, first mention in full, later ones "the witness" (#607).
  RECEIPT_CORE.nameWitnesses(root);
  // The banner says the same counts as the section it links to.
  const summary = root.querySelector<HTMLElement>("[data-verify-summary]");
  // A page whose first screen draws the counts line under its strip says them there once; the banner's copy would be a second
  // statement of the same counts, beside the "Incomplete" it already says (hand run 0.36.0, F5).
  if (summary !== null) {
    if (countsNode !== undefined) {
      // The space the bar draws before each part goes with it, so the parts still read apart by one space (#1201).
      const gap = summary.previousSibling;
      summary.remove();
      if (gap?.nodeType === 3 && gap.textContent === " ") gap.remove();
    } else summary.textContent = checked.line;
  }
  let checkTotals:
    | { passed: number; failed: number; notChecked: number }
    | undefined;
  // The month layout names what was not checked as the lines do (actionstate#3612).
  const drawnLines = checked.linesOf(root);
  // A check that ran against an unauthenticated checkpoint, or in part, is not one that did not run.
  const monthNames = drawnLines && {
    notRun: [drawnLines.signatures, drawnLines.structure].flatMap((l) =>
      l.notChecked.filter((name) => !l.unanchored.includes(name)),
    ),
    unanchored: [
      ...drawnLines.signatures.unanchored,
      ...drawnLines.structure.unanchored,
    ],
    partial: [
      ...drawnLines.signatures.partial,
      ...drawnLines.structure.partial,
    ],
  };
  // The first screen's counts, and a link to every Not met row (#605).
  if (countsNode !== undefined) {
    const outcomePage =
      root.querySelector('[data-page="outcome-report"]') !== null;
    const notice =
      root.ownerDocument.querySelector<HTMLElement>(CASE_SET_NOTICE);
    const totals = withTrustRows(
      root,
      checked.counts,
      drawnLines === undefined ? checked.listed : undefined,
    );
    checkTotals = totals;
    fillCoreCounts(
      countsNode,
      totals,
      await notMetRowLinks(root, CHECKED_SECTION_ID, strip!.result),
      // The Outcomes report's exceptions read against the conversations its
      // headline counts (#2416 D, #3496). Other case-set pages (the EU report)
      // keep their own layout.
      outcomePage &&
        isCaseSetWith(strip!.result, readCaseDays(options.caseDays))
        ? shareTotalOf(strip!.result)
        : undefined,
      {
        // The Origin label reads the case-set notice's own fields, so the
        // label and the notice's sentence cannot disagree (#2416 B).
        imported: notice?.dataset.imported === "all",
        importedSome: notice?.dataset.imported === "source",
        sample: options.demo === true,
        judge: strip!.judge,
      },
    );
    if (drawnLines !== undefined)
      annotateTrustRows(root, drawnLines, strip!.words);
    const frame = plan?.drawn?.frame.words;
    if (
      frame !== undefined &&
      DEFAULT_PACKS[frame].entries[`${frame}.produced`] !== undefined
    )
      producedBy(
        root,
        bundle,
        strip!.result,
        resultDocument(context, strip!.result)?.["x-human-regrades"] !==
          undefined,
        strip!.words,
        frame,
      );
    // Each not-checked rung and row says why itself; say so only where every
    // one of them is a check that did not run (#2995 B).
    const countsLine = countsNode.querySelector(".counts-line");
    if (
      checked.onlyNotRun &&
      totals.notChecked > 0 &&
      countsLine !== null &&
      caseCount(strip!.result) > 0
    ) {
      countsLine.append(notRunWhy(root, strip!.words));
    }
    // The compact evidence-status line (#2434) was drawn with the bar; the
    // strip's own numbers fill the two items that need them.
    if (bar.classList.contains("cv-status-line"))
      fillStatusLine(bar, {
        failed: totals.failed,
        summary: `${totals.passed} passed · ${totals.failed} failed · ${totals.notChecked} not checked here`,
        evaluation: countsNode.dataset["evaluation"] ?? "",
        openEvidence: () =>
          openWithAncestors(
            root.ownerDocument.getElementById(CHECKED_SECTION_ID),
          ),
      });
    const days = readCaseDays(options.caseDays);
    const caseSetPage =
      isCaseSetWith(strip!.result, readCaseDays(options.caseDays)) &&
      caseCount(strip!.result) > 0;
    // One day's cases need no by-day view, on the Outcomes and the EU report
    // alike (#2416 F, #2421).
    // The EU report with no day calendar keeps its By day choice: it says the
    // days are not recorded (viewset.day.none).
    if (
      caseSetPage &&
      (outcomePage || days !== undefined) &&
      new Set(days?.values() ?? []).size <= 1
    )
      root.dataset.oneDay = "";
    if (outcomePage && caseSetPage) {
      countsNode.prepend(caseSetNav(root));
      // The records footnote belongs to Evidence, not to the results card (#2416).
      const note = root.querySelector("[data-footnote=records]");
      const trust = root.querySelector("section.trust");
      if (note !== null && trust !== null) trust.append(note);
      // On a phone the conversation list folds behind its own heading, so the
      // collapsed page stays short; elsewhere it is open (#2416 H).
      const list = root.querySelector<HTMLElement>(
        "[data-page=outcome-report] .vs-convs",
      );
      const head = list?.querySelector(":scope > h3");
      if (list !== null && head !== null && head !== undefined) {
        const fold = document.createElement("details");
        fold.className = "cv-convs-fold";
        fold.open = !(
          typeof matchMedia === "function" &&
          matchMedia("(max-width: 640px)").matches
        );
        const summary = document.createElement("summary");
        summary.append(...head.childNodes);
        head.remove();
        fold.append(summary, ...list.childNodes);
        list.append(fold);
      }
    }
  }
  // The receipt's links to the core's check list (#489) open it, as the
  // banner's own link does.
  if (receipt !== undefined) {
    const checkedId = CHECKED_SECTION_ID;
    for (const link of root.querySelectorAll<HTMLAnchorElement>(
      "a[data-cites-core]",
    ))
      if (link.getAttribute("href") === `#${checkedId}`)
        link.addEventListener("click", () => {
          // This render's own section: another render in the document may
          // carry an id drawn the same way.
          const id = link.getAttribute("href")!.slice(1);
          openWithAncestors(root.querySelector(`[id="${id}"]`));
          // The witness's line is in the ladder's rung 7 row (#693): the link opens that row too.
          if (link.dataset.citesCore === "witness")
            openWithAncestors(
              root.querySelector(
                `[id="${id}"] [data-witness-line], [id="${id}"] [data-rung="7"] > details`,
              ),
            );
        });
  }
  paintCaseGlyphs(root);
  linkCitedBy(root);
  pointDealPartialLine(root);
  // A page that runs no script is its own document (#1152).
  if (options.noScript !== true) {
    addRecordScope(root);
    keepIdsOwn(root);
  }
  // The visible depth control (capsule-viewer#1283): on a page that verified
  // and runs script, where levels 1 and 2 exist to close. A copy embedded in a
  // host page keeps its view to itself and leaves the host's address alone.
  // Nor on a refused page (a module this runtime refused, a receipt that
  // cannot check its file), nor on a receipt a report draws inside itself.
  if (
    verified &&
    refusal === undefined &&
    refused.length === 0 &&
    !moduleRefused &&
    root.closest(`[${RECEIPT_CARRIER_ATTRIBUTE}]`) === null &&
    options.noScript !== true &&
    // A receipt with nothing at level 1 draws Summary and Review alike, so it
    // gets no control (capsule-viewer#1346).
    !(receipt !== undefined && regions.L1.textContent?.trim() === "") &&
    // The Outcomes report's one navigation replaces the Summary / Review /
    // Audit toggle; its levels stay open (#2416 F).
    !(
      strip !== undefined &&
      root.querySelector('[data-page="outcome-report"]') !== null &&
      isCaseSetWith(strip.result, readCaseDays(options.caseDays))
    )
  ) {
    const view = root.ownerDocument.defaultView;
    const owns =
      view !== null &&
      options.format !== "embedded" &&
      claimDepthAddress(view, root);
    // A sealed page that leaves cases out of its copy opens on Summary: its
    // Audit view is mostly rows that say "not carried" (evidencebook#2524).
    // Every other page opens on Audit.
    const fallback: DepthView = resultHasNotCarried(strip?.result)
      ? "summary"
      : "audit";
    installDepthControl({
      L1: regions.L1,
      // Level 1 holds nothing but the list of records: there are no rules or conversations for Review to add.
      ...(receipt === undefined &&
      regions.L1.childElementCount === 1 &&
      regions.L1.firstElementChild!.matches('[data-records="listed"]')
        ? { plain: true }
        : {}),
      ...(receipt !== undefined ? { receipt: true } : {}),
      ...(receipt?.dealV1 === true ? { card: true } : {}),
      L2: l2Wrap,
      after: identityNode ?? null,
      ...(restNode !== undefined && identityNode !== undefined
        ? { body: restNode }
        : {}),
      into: regions.L0,
      report: root,
      initial:
        (owns ? readDepthView(view.location.search) : undefined) ?? fallback,
      fallback,
      ...(owns ? { address: view, page: root } : {}),
    });
  }
  // A file that failed draws no month page: its figures would read as checked.
  const month =
    strip !== undefined && reportFailed.length === 0
      ? monthLayoutOf(plan?.drawn?.frame.words, strip.result, options)
      : undefined;
  // A rule report opens on the first screen, the page behind a fold
  // (actionstate#3307). Every other page is as it was.
  if (
    verified &&
    refusal === undefined &&
    receipt === undefined &&
    (chrome === COMPLIANCE_CHROME || chrome === OUTCOME_CHROME) &&
    selected?.module.manifest.id === CONTRACT_REPORT_MANIFEST.id &&
    strip !== undefined &&
    checkTotals !== undefined &&
    // Outcomes has no first screen, so only its month report draws one.
    (chrome === COMPLIANCE_CHROME || month !== undefined)
  ) {
    const model = await ruleReportFirstScreen(root, {
      result: strip.result,
      bundle,
      context,
      totals: checkTotals,
      unreadable: strip.result.claims.some(isUnreadable),
      title: strip.words.section3("report.title"),
      failed: bannerModel.state === "failed",
      seal: trust,
      witnessOnly: onlyWitnessMissing(bannerModel, coverage.uncheckpointed),
      copy: copyOf(options),
      notice:
        strip.notice === undefined
          ? undefined
          : strip.words.t(`front.${strip.notice}`),
      qualifier:
        strip.judge === undefined
          ? undefined
          : strip.words.t(`front.headline.${strip.judge}`),
      imported: strip.imported
        ? strip.words.t("front.agg.imported")
        : undefined,
      notes: [
        // A pack's own words say what one check is; else this page does, where
        // the records show it (#3307).
        strip.unitsNote ??
          (oneRuleOneCase(strip.result)
            ? firstScreenWord("units.case")
            : undefined),
        strip.sealedNote,
        // A count in the line above the tiles that the claims give otherwise.
        root.querySelector(".cv-strip .agg-line [data-count-mismatch]") === null
          ? undefined
          : root.querySelector(".cv-strip .agg-line")!.textContent!,
      ].filter((note): note is string => note !== undefined),
      countersigned: stamps.some(
        (stamp) =>
          stamp.kind === "resolved" || stamp.kind === "unresolved_signer",
      ),
    });
    const own = bundleRecord(bundle, strip.result.capsuleId);
    const screen =
      month === undefined
        ? renderFirstScreen(root.ownerDocument, model)
        : await renderMonthPage(root.ownerDocument, {
            result: month.result,
            period: month.period,
            bundle,
            resultDocument: resultDocument(context, strip.result),
            ...(month.kind === "obligations" && plan?.drawn !== undefined
              ? {
                  presentation: bodyInput(
                    plan.drawn,
                    plan.dropHostPack ? undefined : choice,
                    month.result,
                    [],
                  ).presentation,
                }
              : {}),
            facts: {
              title:
                root.querySelector("h1")?.textContent ??
                firstScreenWord("units.case"),
              records: coverage.total,
              checks: {
                ...checkTotals,
                failedNames: [
                  ...checkNames(root, "failed"),
                  ...trustRowNames(root, "failed"),
                ],
                notRunNames: [
                  ...(monthNames?.notRun ?? checkNames(root, "not-checked")),
                  ...trustRowNames(root, "notChecked"),
                ],
                unanchoredNames: monthNames?.unanchored ?? [],
                partialNames: monthNames?.partial ?? [],
              },
              // As the seal reads it (`trustGlyphState`): records outside
              // the checkpoint, or anything else left open, is not passed.
              passed:
                checkTotals.failed === 0 &&
                coverage.uncheckpointed === 0 &&
                (bannerModel.state === "verified" ||
                  onlyWitnessMissing(bannerModel, coverage.uncheckpointed)),
              failed: bannerModel.state === "failed" || checkTotals.failed > 0,
              ...monthWitnessFacts(
                monthWitness(
                  bundle,
                  withStrict(context),
                  context.strict?.parentWitness ?? undefined,
                ),
                model.alone,
              ),
              ...(strip.judge === undefined
                ? {}
                : {
                    qualifier: strip.words.t(`front.headline.${strip.judge}`),
                  }),
            },
          });
    // A case-set page's header already holds the page's one h1, folded with the
    // rest (capsule-viewer#868): the month page's title is then an h2.
    const heading = coreTitle ? screen.querySelector("h1") : null;
    if (month !== undefined && heading !== null) {
      const title = element("h2", heading.textContent ?? "");
      title.className = "cv-month-title";
      heading.replaceWith(title);
    }
    foldBehind(root, screen, {
      result: strip.result.capsuleId,
      ...(typeof own?.["key_id"] === "string" ? { signer: own["key_id"] } : {}),
    });
    // An address that names a depth view asks for the report itself.
    const search = root.ownerDocument.defaultView?.location.search ?? "";
    if (options.format !== "embedded" && readDepthView(search) !== undefined)
      root.querySelector('[data-first-fold="full"]')!.setAttribute("open", "");
  }
  // A page opened at a record's address shows that record.
  revealRecordsByHash(root.ownerDocument);
  if (
    refusal !== undefined ||
    frame === undefined ||
    (moduleOwners.length === 0 && moduleAdopted.length === 0)
  )
    return undefined;
  const held = frame.held;
  // Each stylesheet attributed to the module, with the sheet that applies now (a link that loaded since the page settled,
  // or an element the core moved, has its own). Attribution is by what was new while the module ran, so a style another
  // script added in that window is on the list too: only the ones whose own removal changes the frame are dropped.
  type Candidate = {
    readonly owner?: Element;
    readonly adopted?: CSSStyleSheet;
    readonly sheet: () => CSSStyleSheet | null;
  };
  const candidates: Candidate[] = [
    ...moduleOwners.map((owner) => ({
      owner,
      sheet: () => (owner as HTMLStyleElement | HTMLLinkElement).sheet ?? null,
    })),
    ...moduleAdopted.map((adopted) => ({ adopted, sheet: () => adopted })),
  ];
  let culprits: Candidate[] = [];
  // The held parts' look with every sheet of `off` disabled, as it now is.
  const lookWithout = (off: readonly Candidate[]): FrameLook => {
    const sheets = off.flatMap((c) => c.sheet() ?? []);
    const was = sheets.map((sheet) => sheet.disabled);
    for (const sheet of sheets) sheet.disabled = true;
    try {
      return looks(held, root.classList.contains("cv-shell-chrome"));
    } finally {
      sheets.forEach((sheet, i) => {
        sheet.disabled = was[i]!;
      });
    }
  };
  return {
    violated(release: () => void): boolean {
      const chrome = root.classList.contains("cv-shell-chrome");
      // The page's width as laid out now: a scrollbar, reserved or shown, takes from it.
      const width = (): number =>
        root.ownerDocument.documentElement.clientWidth;
      let bare = lookWithout(candidates);
      if (sameLateLook(looks(held, chrome), bare)) {
        // Then as the reader sees it, nothing reserved: the two are compared again in full, unless the page is narrower
        // with the module's styles than without. Then the module's content makes the page scroll, and what the reader
        // sees is the layout compared above.
        release();
        const shown = width();
        const look = looks(held, chrome);
        const sheets = candidates.flatMap((c) => c.sheet() ?? []);
        const was = sheets.map((sheet) => sheet.disabled);
        for (const sheet of sheets) sheet.disabled = true;
        let widerBare: boolean;
        try {
          widerBare = width() > shown;
          bare = looks(held, chrome);
        } finally {
          sheets.forEach((sheet, i) => {
            sheet.disabled = was[i]!;
          });
        }
        if (widerBare || sameLateLook(look, bare)) return false;
      }
      // The smallest set whose removal gives the page its look without any of the module's sheets: from all of them, put
      // each back that the frame does not need removed. Two sheets that each hide the report stay, one that only recolours
      // the module's own content goes back, and a style another script added while the module ran goes back too.
      culprits = [...candidates];
      for (const c of candidates) {
        const rest = culprits.filter((other) => other !== c);
        if (sameLateLook(lookWithout(rest), bare)) culprits = rest;
      }
      return true;
    },
    drop(): void {
      const doc = root.ownerDocument;
      const tree = root.getRootNode() as Document | ShadowRoot;
      for (const c of candidates)
        if (
          c.owner !== undefined &&
          (culprits.includes(c) || root.contains(c.owner))
        )
          c.owner.remove();
      const gone = culprits.flatMap((c) => c.adopted ?? []);
      for (const at of tree === doc ? [doc] : [doc, tree])
        at.adoptedStyleSheets = at.adoptedStyleSheets.filter(
          (sheet) => !gone.includes(sheet),
        );
    },
  };
}

// "Cited by" (capsule-viewer#83): each record a number on the page counts
// links back to that number. The numbers say what they count themselves
// (report-levels.ts `evidenceAction`: `data-cites`, the digests their claims
// cite that this bundle carries, and `data-evidence-name`); this reads them
// back once the module and the records section are drawn, and infers no
// citation. The list sits in the record's entry beside its address, outside
// the entry's lazily built body, so a page that runs no script carries it.
function linkCitedBy(root: ParentNode): void {
  const anchors = new Map<string, HTMLElement>();
  for (const anchor of root.querySelectorAll<HTMLElement>(".cv-record-anchor"))
    anchors.set(addressOf(anchor), anchor);
  const citing = new Map<HTMLElement, HTMLElement[]>();
  for (const action of root.querySelectorAll<HTMLElement>(
    "details.cv-ev[data-cites]",
  ))
    for (const digest of (action.dataset.cites ?? "").split(" ")) {
      // One entry may hold two addresses (a book record and the capsule it
      // carries): its list is one, under the entry's last address.
      const entry = anchors
        .get(recordAddress(digest))
        ?.closest<HTMLElement>("details.cv-record");
      if (entry === undefined || entry === null) continue;
      const list = citing.get(entry) ?? [];
      if (!list.includes(action)) list.push(action);
      citing.set(entry, list);
    }
  for (const [entry, actions] of citing) {
    const own = entry.querySelectorAll(":scope > .cv-record-anchor");
    const anchor = own[own.length - 1]!;
    const line = element("p", "Cited by: ");
    line.className = "cv-cited-by";
    line.dataset.citedBy = actions.map((a) => a.id).join(" ");
    actions.forEach((action, i) => {
      if (i > 0) line.append(" · ");
      const link = element("a", action.dataset.evidenceName ?? action.id);
      link.setAttribute("href", `#${action.id}`);
      line.append(link);
    });
    anchor.after(line);
  }
}
