// SPDX-License-Identifier: BSD-3-Clause
import type {
  ViewClaim,
  ViewRegions,
  ViewRequirement,
  ViewSource,
} from "./report-view-panels.js";
import { idText, reasonAmbiguous, reportContradicts } from "./case-nested.js";
import {
  caseJudgmentLines,
  differingJudgmentCounts,
  differingJudgmentLines,
} from "./case-other-judgments.js";
import {
  caseNotCarriedNote,
  caseTextNote,
  caseTextWithheld,
} from "./case-text-withheld.js";
import {
  claimsDerived,
  claimText,
  expandMarksIn,
  modelDerived,
  modelRef,
  modelText,
  registerModel,
  sourcedDerived,
  sourcedList,
  recordSplitText,
} from "./report-marks.js";
import type { BundleVerificationResult } from "@action-state-group/agent-action-capsule";
import {
  buildComplianceModel,
  obligationSessionCounts,
  REGRADE_REASONS,
  type ComplianceComparison,
  type ComplianceGiven,
  type ComplianceModel,
  type ComplianceRegrades,
  type ComplianceFindingModel,
  type ObligationModel,
  type ObligationRowModel,
  type Session,
  type SessionTest,
  type TierReading,
  type TestVerdict,
} from "./compliance.js";
import type { CompliancePresentation } from "./compliance-presentation.js";
import { COMPLIANCE_CSS } from "./compliance-styles.js";
import {
  datedText,
  datingStatement,
  sealedDateOf,
  notesGap,
  pinAbsence,
  span,
  spanOf,
  transcriptRows,
  caseRecordText,
  wordingRow,
} from "./outcome-report-view.js";
import { NOT_STATED } from "@action-state-group/agent-action-capsule";
import {
  spotCheckEmpty,
  spotCheckToggle,
  type SpotCheck,
} from "./spot-check.js";
import {
  DEFAULT_PACKS,
  DEFAULT_WORDS,
  type Words,
} from "./contract-report-wording.js";
import { ROW_TIERS, type RowTier, type TierOf } from "./evidence-contract.js";
import {
  PLACEHOLDER_CLAIMS,
  ruleHelp,
  caseHref,
  byCaseNumber,
  ruleAddress,
  caseParts,
  judgedOf,
  judgeNote,
  caseCard,
  foldCase,
  levelToggle,
  listsCases,
  proofList,
  markRule,
  revealCase,
  conversationFold,
  evidenceAction,
  ruleWord,
  wordPill,
  assuranceRow,
  withheldMark,
  reportSummary,
} from "./report-levels.js";
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { renderLegend } from "./report-legend.js";
import { isCaseSet } from "./case-day.js";
import { stripMarks } from "./history-marks.js";
import {
  placeholderClaims,
  headlinePlaceholder,
  provenanceLines,
  registerStatedJudgePins,
  tallyJudges,
} from "./report-provenance.js";
import type { CheckedCalendar } from "./report-view.js";
import {
  calendarOf,
  CHARTS_PLACED_EVENT,
  type ChartsPlaced,
  installScrollCues,
} from "./report-view-render.js";
import { expandableRow } from "./report-front.js";
import { markNotMetRow } from "./core-strip.js";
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
 * The contract-report module's `groups` grouping (contract-report.ts): a
 * report read as requirement groups and the tests under each. The EU AI Act
 * Results are this grouping with the EU AI Act wording pack; every word on
 * it is the pack's (`w`). Drawn by the module in place of `renderResultPage`
 * when the bundle's `contract-report/v1` block opts in and the host's wording pack lays the EU AI Act grouping out, after the same verify-first
 * gate every other root family goes through -- nothing here ever runs on a
 * bundle that did not verify. See compliance.ts for where every value on the
 * page comes from: counts, verdicts, test wording, tiers and the pack from
 * the sealed records (or "not stated"); the regulatory mapping from the
 * producer's extension, labelled as such.
 *
 * Two levels and no more (report-levels.ts): the summary states what was
 * checked and the result per obligation and test; toggle 1 on a test opens
 * the sessions behind its exceptions, listed in place and each readable as
 * it stands (every test's result by name, the conversation and its tool
 * calls); toggle 2 in a session opens its proofs. The methodology, mapping and bundle checks sit
 * in one proofs toggle at the foot of the page.
 *
 * The whole card renders inside one `.cc`-classed wrapper with its own
 * `<style>` (`COMPLIANCE_CSS`) as its first child.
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

/**
 * Producer text: the host wording pack's mapping, carried beside the
 * signed records and signed by no one. Set in italics (`<i>`, the browser's
 * own style) and tagged `data-source="producer"`, so it never reads as a
 * sealed finding; the summary's basis line says what the italics mean.
 */
function producerText(w: Words, ...content: (string | Node)[]): HTMLElement {
  if (w.contractText === "pack") {
    // Only a text the pack supplied is marked as its; a ref or "not stated"
    // standing in for a missing one is the page's own.
    const own = element("span");
    own.append(...content);
    const text = content
      .map((c) => (typeof c === "string" ? c : c.textContent))
      .join("");
    if (w.packTexts?.has(stripMarks(text)) === true)
      own.dataset.wording = "pack";
    return own;
  }
  const value = element("i");
  value.append(...content);
  value.dataset.source = "producer";
  // The tooltip comes from the card's own pack, per render.
  value.title = w.t("groups.producer.title");
  return value;
}

/** `text` in an element of its own, as producer text when `producer` is true. */
function maybeProducer(
  w: Words,
  tag: string,
  className: string,
  text: string,
  producer: boolean,
): HTMLElement {
  if (!producer) return el(tag, className, text);
  const value = el(tag, className);
  value.append(producerText(w, text));
  return value;
}

const fmt = (n: number): string => n.toLocaleString();
/** `{n} <noun>` from the pack's `groups.count.<noun>.one|other`. */
const count = (
  w: Words,
  noun: string,
  n: number,
  /** The figure as drawn, with its source where the caller names one (#533). */
  shown: string = fmt(n),
): string => w.p(`groups.count.${noun}`, n, { n: shown });

const SEVERITY_CLASS: Record<string, string> = {
  High: "high",
  Medium: "medium",
  Low: "low",
};

/** The producer's severity, as the producer's: an unknown value gets no colour of its own, never "medium". */
function severityPill(
  severity: string,
  w: Words,
  shown: string = severity,
): HTMLElement {
  const cls = Object.hasOwn(SEVERITY_CLASS, severity)
    ? SEVERITY_CLASS[severity]
    : undefined;
  const pill = el("span", cls === undefined ? "sev" : `sev ${cls}`);
  pill.append(producerText(w, shown));
  return pill;
}

function tierBadge(tier: TierReading, w: Words): HTMLElement {
  const key =
    tier === "judged" || tier === "recomputed" || tier === "mixed"
      ? tier
      : "unstated";
  const badge = el(
    "span",
    `kind ${tier === "judged" || tier === "recomputed" ? tier : "unstated"}`,
    w.t(`groups.tier.${key}`),
  );
  badge.dataset.tier = tier;
  badge.title =
    tier === "judged" || tier === "recomputed"
      ? w.t(`groups.tier.${tier}.title`)
      : tier === "mixed"
        ? w.t("groups.tier.mixed.note")
        : "";
  return badge;
}

function statusPill(statusClass: string, text: string): HTMLElement {
  return el("span", `st ${statusClass}`, text);
}

/**
 * A word a host pack sets for this contract (contract-report/v1 section 3:
 * `group.<segment>.title`, `row.<requirement_ref>.label` and the rest),
 * drawn in the page's own voice and tagged `data-wording="pack"`: never
 * producer text, never a sealed record.
 */
function packWord(tag: string, className: string, text: string): HTMLElement {
  const value = el(tag, className, text);
  value.dataset.wording = "pack";
  return value;
}

/** A test's name: the pack's `row.<ref>.label` when it sets one, else the producer's label or the test id made readable. */
function rowName(
  w: Words,
  tag: string,
  className: string,
  row: Pick<ObligationRowModel, "criterionId" | "name" | "producerName">,
): HTMLElement {
  const label = w.row(row.criterionId, "label");
  return label !== undefined
    ? packWord(tag, className, label)
    : maybeProducer(
        w,
        tag,
        className,
        modelText(w, row, "name", row.name),
        row.producerName,
      );
}

/** An obligation's heading after its article: the pack's `group.<segment>.title` when it sets one, else the producer's title. */
function obligationName(
  w: Words,
  obligation: ObligationModel,
  article: HTMLElement,
): (string | Node)[] {
  const title = w.group(obligation.key);
  if (title !== undefined)
    return [article, packWord("span", "", ` · ${title}`)];
  return obligation.mapped
    ? [
        producerText(
          w,
          article,
          ` · ${modelText(w, obligation, "title", obligation.title)}`,
        ),
      ]
    : [
        article,
        element(
          "span",
          ` · ${modelText(w, obligation, "title", obligation.title)}`,
        ),
      ];
}

/**
 * True when the pack words every obligation title on the page. Only then do
 * the notes say the titles are the pack's; if even one falls back to the
 * producer's title, the base notes stand (they list titles as producer text).
 */
export function packTitlesOnPage(model: ComplianceModel, w: Words): boolean {
  return (
    model.obligations.length > 0 &&
    model.obligations.every((o) => w.group(o.key) !== undefined)
  );
}

/** The model session whose id this is, as a source reference to its id (#533). */
function sessionIdRef(model: ComplianceModel, id: string): string | undefined {
  const session = model.sessions.find((s) => s.conversationId === id);
  return session === undefined
    ? undefined
    : modelRef(session, "conversationId");
}

/**
 * A link to a session's card. The click reveals the card itself: a repeated
 * click on the same fragment changes no hash, so `hashchange` alone would
 * not reopen a requirement the reader closed.
 */
function sessionLink(
  id: string,
  text: string,
  rule?: string,
): HTMLAnchorElement {
  const link = document.createElement("a");
  link.setAttribute("href", caseHref(id, rule));
  link.textContent = text;
  link.addEventListener("click", () => {
    revealCase(link, id);
    if (rule !== undefined) markRule(link.ownerDocument, id, rule);
  });
  return link;
}

/** Each test's short name, by its criterion id, as producer text when it is the producer's label. */
function testNames(
  model: ComplianceModel,
  w: Words,
): (criterionId: string, tag: string, className: string) => HTMLElement {
  const rows = new Map(
    model.obligations.flatMap((o) =>
      o.rows.map((r) => [r.criterionId, r] as const),
    ),
  );
  return (criterionId, tag, className) => {
    const row = rows.get(criterionId);
    return rowName(
      w,
      tag,
      className,
      row ?? { criterionId, name: criterionId, producerName: false },
    );
  };
}

/**
 * The card's period: the case set's stated period when it states one, else
 * the first and last dated session (compliance.ts `complianceDating`, #943).
 */
function sessionSpan(model: ComplianceModel, w: Words): string | undefined {
  const { from, to } = model.dating;
  if (from === undefined || to === undefined) return undefined;
  const d = model.dating;
  return from === to
    ? modelText(w, d, "from", from)
    : w.t("card.span", {
        from: modelText(w, d, "from", from),
        to: modelText(w, d, "to", to),
      });
}

// ---------------------------------------------------------------------------
// Headline: how many sessions met every test that applied to them
// ---------------------------------------------------------------------------

/**
 * A session's result, by the rule the outcome card uses for a conversation
 * (`conversationStatus`): any not-met test makes it missed; failing that, a
 * test that could not be verified; failing that, one nobody could decide;
 * and a session with no test that applied is its own count, never "met".
 * Tests not yet in force are outside the session's population (Result v0
 * section 4.3).
 */
export type SessionStatus =
  | "met"
  | "missed"
  | "unverified"
  | "undecided"
  | "nothing-applied"
  | "none-counted";

export function sessionStatus(
  session: Session,
  tierOf?: TierOf,
): SessionStatus {
  // A test the contract marks informational is reported, never in the
  // session's answer (contract-report/v1 section 2). A test whose tier is
  // not stated stays in.
  const isInformational = (t: Session["tests"][number]): boolean =>
    tierOf !== undefined &&
    tierOf(t.claim?.contractRef, t.criterionId) === "informational";
  const applying = (t: Session["tests"][number]): boolean =>
    t.verdict !== "not_applicable" &&
    t.verdict !== "out_of_scope" &&
    t.verdict !== "not_yet_in_force";
  const applied = session.tests.filter(
    (t) => !isInformational(t) && applying(t),
  );
  if (applied.some((t) => t.verdict === "not_met")) return "missed";
  if (
    applied.some((t) => t.verdict === "failed" || t.verdict === "unsupported")
  )
    return "unverified";
  if (applied.some((t) => t.verdict === "not_evaluable")) return "undecided";
  if (applied.length > 0) return "met";
  // Nothing in the answer applied: an informational test with a result is
  // shown but decides nothing (`none-counted`); otherwise nothing applied.
  return session.tests.some((t) => isInformational(t) && applying(t))
    ? "none-counted"
    : "nothing-applied";
}

/** The page's one sentence of whole-number counts, as the canvas opens with them; empty when there is no session. */
export function headlineSentence(
  model: ComplianceModel,
  w: Words,
  tierOf?: TierOf,
): string {
  if (model.totalSessions === 0) return "";
  const by = (status: SessionStatus): number =>
    model.sessions.filter((s) => sessionStatus(s, tierOf) === status).length;
  // Each count names the sessions it counts, by their status (#533).
  const byText = (status: SessionStatus): string =>
    modelDerived(w, `status:${status}`, [[model.sessions]], fmt(by(status)));
  const parts = [
    w.p("groups.headline", model.totalSessions, {
      met: byText("met"),
      n: modelText(
        w,
        model,
        "totalSessions",
        fmt(model.totalSessions),
        "number",
      ),
    }),
    w.t("groups.headline.missed", { n: byText("missed") }),
  ];
  for (const [status, key] of [
    ["unverified", "groups.headline.unverified"],
    ["undecided", "groups.headline.undecided"],
    ["nothing-applied", "groups.headline.nothing-applied"],
    ["none-counted", "groups.headline.none-counted"],
  ] as const) {
    const count = by(status);
    if (count === 0) continue;
    const vars = { n: byText(status) };
    parts.push(
      key === "groups.headline.undecided"
        ? w.p(key, count, vars)
        : w.t(key, vars),
    );
  }
  return parts.join(" ");
}

/**
 * The line an obligation's heading carries: its worst test, derived from
 * the sealed counts and never stated by the producer. Not met comes first,
 * then could not be verified, then could not be decided; the count is of the
 * sessions the test applied to (`population`). Undefined when no test of the
 * obligation has a result to read.
 */
export function obligationWorst(
  obligation: ObligationModel,
  totalSessions: number,
  w: Words,
  /** The model the obligation is drawn from, so its counts name their sources (#533). */
  model?: ComplianceModel,
): { kind: string; text: string } | undefined {
  const inForce = obligation.rows.filter((r) => !nothingChecked(r));
  if (inForce.length === 0) return undefined;
  const most = (count: (r: ObligationRowModel) => number) =>
    inForce.reduce<ObligationRowModel | undefined>(
      (best, r) =>
        count(r) > (best === undefined ? 0 : count(best)) ? r : best,
      undefined,
    );
  const picks: [
    string,
    string,
    (r: ObligationRowModel) => number,
    keyof ObligationRowModel,
  ][] = [
    ["not_met", "groups.ob.worst.not_met", (r) => r.notMetCount, "notMetCount"],
    [
      "unverified",
      "groups.ob.worst.unverified",
      (r) => r.unverifiedCount,
      "unverifiedCount",
    ],
    [
      "undecided",
      "groups.ob.worst.undecided",
      (r) => r.notEvaluableCount,
      "notEvaluableCount",
    ],
  ];
  for (const [kind, picked, countOf, field] of picks) {
    const row = most(countOf);
    if (row === undefined) continue;
    const key =
      kind === "undecided" && row.tier === "recomputed"
        ? "groups.ob.worst.unchecked"
        : picked;
    const pop = population(row, totalSessions);
    return {
      kind,
      text: w.t(key, {
        n: modelText(w, row, field, fmt(countOf(row)), "number"),
        sessions: count(
          w,
          "session",
          pop,
          model === undefined
            ? fmt(pop)
            : modelDerived(
                w,
                "population",
                [
                  [model, "totalSessions"],
                  [row, "notApplicableCount"],
                  [row, "notYetInForceCount"],
                ],
                fmt(pop),
              ),
        ),
      }),
    };
  }
  // "Met" is said only when every test with a result was met by a session:
  // a test whose sessions were all judged out of scope was never met.
  if (inForce.some((r) => r.metCount === 0)) return undefined;
  return { kind: "clean", text: w.t("groups.ob.worst.clean") };
}

// ---------------------------------------------------------------------------
// Header
// ---------------------------------------------------------------------------

/** The header box the title and the pack line share (`eu.title`, `eu.meta.pack`). */
function headerBox(): HTMLElement {
  const hd = el("div", "hd");
  hd.dataset.section = "header";
  return hd;
}

function renderHeaderTitle(hd: HTMLElement, w: Words): void {
  // The report's name is the pack's (`groups.kicker`). The regulation is
  // the producer's mapping, so it opens L1 (renderSummary), never L0
  // (presentation contract section 6).
  hd.append(el("h1", "", w.t("groups.kicker")));
  const summary = reportSummary(w);
  if (summary !== undefined) hd.append(summary);
}

function renderHeaderSub(
  hd: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const pack =
    model.pack.id === NOT_STATED
      ? w.t("groups.pack.not-stated")
      : w.t("groups.pack", {
          id: modelText(w, model.pack, "id", model.pack.id),
          version: modelText(w, model.pack, "version", model.pack.version),
        });
  const period = sessionSpan(model, w);
  // Every requirement row sits under one obligation; the header names both
  // counts the way the lede does (capsule-viewer#888).
  const tests = model.obligations.reduce((n, o) => n + o.rows.length, 0);
  const vars = {
    pack,
    tests: count(
      w,
      "test",
      tests,
      modelDerived(w, "rowcount", [[model.obligations]], fmt(tests)),
    ),
    obligations: count(
      w,
      "obligation",
      model.obligations.length,
      modelText(w, model, "obligations", fmt(model.obligations.length), "len"),
    ),
    sessions: count(
      w,
      "session",
      model.totalSessions,
      modelText(w, model, "totalSessions", fmt(model.totalSessions), "number"),
    ),
  };
  hd.append(
    el(
      "div",
      "sub",
      period === undefined
        ? w.t("groups.sub", vars)
        : w.t(
            model.dating.basis === "judged"
              ? "groups.sub.judged"
              : "groups.sub.dated",
            { ...vars, period },
          ),
    ),
  );
}

function renderHeadline(
  opening: HTMLElement,
  model: ComplianceModel,
  w: Words,
  tierOf: TierOf | undefined,
  placeholder: Awaited<ReturnType<typeof headlinePlaceholder>>,
): void {
  const plain = headlineSentence(model, w, tierOf);
  // A mock or stand-in judge's counts say so in the sentence itself (evidencebook-skills#965).
  const sentence =
    plain !== "" && placeholder !== undefined
      ? `${w.t(`front.headline.${placeholder}`)} ${plain}`
      : plain;
  if (sentence !== "") {
    const headline = el("p", "sub headline", sentence);
    headline.dataset.headline = "groups";
    // The one line stating the Result comes before the banner (#769).
    opening.append(headline);
  }
}

// ---------------------------------------------------------------------------
// Summary: what was checked and what we found
// ---------------------------------------------------------------------------

/** A test no session has a met, not-met, undecided or unverified result for: nothing was checked. */
function nothingChecked(row: ObligationRowModel): boolean {
  return (
    row.metCount +
      row.notMetCount +
      row.notEvaluableCount +
      row.outOfScopeCount +
      row.unverifiedCount ===
    0
  );
}

/** No session with a result for this test met it, did not, or was judged out of scope: every one was undecided or could not be verified. */
function noneDecided(row: ObligationRowModel): boolean {
  return (
    row.metCount === 0 && row.notMetCount === 0 && row.outOfScopeCount === 0
  );
}

/** The sessions a test's population counts: not the ones it did not apply to, and not the ones whose claim is not yet in force (Result v0 section 4.3). */
function population(row: ObligationRowModel, totalSessions: number): number {
  return totalSessions - row.notApplicableCount - row.notYetInForceCount;
}

/**
 * Every session's claim for this test is an in-force `out_of_scope` one: the
 * requirement did not arise anywhere (capsule-viewer#892). A test with any
 * other result, a session it did not apply to, or a claim not yet in force
 * keeps its row.
 */
function outOfScopeEverywhere(
  row: ObligationRowModel,
  totalSessions: number,
): boolean {
  return totalSessions > 0 && row.outOfScopeCount === totalSessions;
}

/**
 * The one line naming the requirements out of scope in every session, each
 * name keeping its way to the claims behind it.
 */
function renderOutOfScopeFold(
  rows: readonly ObligationRowModel[],
  model: ComplianceModel,
  result: ResultRoot,
  w: Words,
): HTMLElement {
  const box = el("div", "oos-fold");
  box.dataset.folded = "out-of-scope";
  box.dataset.count = String(rows.length);
  box.append(
    el(
      "p",
      "",
      // One session: "in the only session", never "in all 1 session"
      // (Sherlock2's copy review of capsule-viewer#921); two: "in both
      // conversations", never "in all 2 conversations" (#1468).
      w.p(
        model.totalSessions === 1
          ? "groups.oos-fold.only"
          : model.totalSessions === 2
            ? "groups.oos-fold.both"
            : "groups.oos-fold",
        rows.length,
        {
          n: fmt(rows.length),
          sessions: count(
            w,
            "session",
            model.totalSessions,
            modelText(
              w,
              model,
              "totalSessions",
              fmt(model.totalSessions),
              "number",
            ),
          ),
        },
      ),
    ),
  );
  const list = document.createElement("ul");
  for (const row of rows) {
    const item = document.createElement("li");
    item.dataset.criterion = row.criterionId;
    item.append(rowName(w, "span", "", row));
    const action = evidenceAction(
      `test:${row.criterionId}:out-of-scope`,
      row.name,
      populationClaims(row, model),
      result,
      w,
      undefined,
      undefined,
      false,
      w.t("groups.verdict.out_of_scope"),
    );
    if (action !== undefined) item.append(" ", action);
    list.append(item);
  }
  box.append(list);
  return box;
}

/** Every claim for this test is not yet in force: readiness only, nothing in force to count (Result v0 section 4.3). */
/**
 * The words of a test no session decided, by why (#2995 B, #2910): the judge
 * could not decide, the results could not be verified, or a code check could
 * not check it. A mix names each with its count.
 */
function noneDecidedWords(
  row: ObligationRowModel,
  w: Words,
): { text: string; saidUnverified: boolean } {
  const tiers = row.byTier.filter((t) => t.notEvaluable > 0);
  const ofJudged = tiers.filter((t) => t.tier === "judged");
  const others = tiers.filter((t) => t.tier !== "judged");
  const judged = ofJudged.reduce((sum, t) => sum + t.notEvaluable, 0);
  // A claim that states no tier keeps the old words, as a code check's does.
  const unchecked = row.notEvaluableCount - judged;
  const unverified = row.unverifiedCount;
  // Each count of a mix names where it is read from (#533).
  const summed = (list: typeof tiers, n: number): string =>
    modelDerived(
      w,
      "sum",
      list.map((t) => [t, "notEvaluable"] as const),
      fmt(n),
    );
  const parts = [
    judged > 0
      ? w.t("groups.row.part.undecided", { n: summed(ofJudged, judged) })
      : undefined,
    unverified > 0
      ? w.t("groups.row.part.unverified", {
          n: modelText(w, row, "unverifiedCount", fmt(unverified), "number"),
        })
      : undefined,
    unchecked > 0
      ? w.t("groups.row.part.unchecked", { n: summed(others, unchecked) })
      : undefined,
  ].filter((p): p is string => p !== undefined);
  if (parts.length > 1)
    return { text: parts.join(" · "), saidUnverified: unverified > 0 };
  if (judged > 0)
    return {
      text: w.t("groups.row.none-decided.judged"),
      saidUnverified: false,
    };
  if (unverified > 0)
    return {
      text: w.t("groups.row.none-decided.unverified"),
      saidUnverified: true,
    };
  return { text: w.t("groups.row.none-decided"), saidUnverified: false };
}

function allLater(row: ObligationRowModel): boolean {
  return nothingChecked(row) && row.notYetInForceCount > 0;
}

/**
 * An obligation's status, from the sealed counts alone. Its applicability
 * (in force, or from a later date) is the producer's mapping: it is never
 * drawn in this pill, which speaks only for the records, and is shown
 * instead in the producer's own italic line beside the title.
 *
 * "No exceptions", in the ok tone, only when every one of its tests was met
 * by at least one session and no session's result for it was not met: an
 * obligation one of whose tests no session met (every result undecided,
 * unverified or absent) does not read clean. When none of its tests could
 * be checked it reads "Could not be checked"; when some could not, the pill
 * is neutral and says how many.
 */
export function obligationStatus(
  obligation: ObligationModel,
  w: Words = DEFAULT_WORDS.groups,
): {
  cls: string;
  text: string;
} {
  const exceptions = obligation.rows.reduce((sum, r) => sum + r.notMetCount, 0);
  // Result v0 section 4.3: only when every test is wholly later is there no
  // population to have no exceptions in. A test in force whose claims all
  // failed verification is still in force: its failure is never hidden
  // behind "Not yet in force".
  if (obligation.rows.length > 0 && obligation.rows.every(allLater))
    return { cls: "na", text: w.t("groups.ob.later") };
  // A wholly later test was not "could not be checked": it is not in force
  // yet, so it is left out of both counts.
  const inForce = obligation.rows.filter((r) => !allLater(r));
  const unchecked = inForce.filter((r) => noneDecided(r)).length;
  const unverified = obligation.rows.reduce(
    (sum, r) => sum + r.unverifiedCount,
    0,
  );
  const total = inForce.length;
  const uncheckedText =
    unchecked > 0
      ? w.t("groups.ob.unchecked-of", {
          unchecked: fmt(unchecked),
          total: count(w, "test", total),
        })
      : "";
  if (exceptions > 0)
    return {
      cls: "exc",
      text: `${count(w, "exception", exceptions)}${unchecked > 0 && unchecked < total ? uncheckedText : ""}`,
    };
  if (unchecked === total)
    return { cls: "ne", text: w.t("groups.ob.unchecked") };
  const { met, applied, none } = metConversations(obligation, w);
  // Its tests applied to no conversation: nothing was met (Result v0 section 4.2).
  if (none)
    return {
      cls: "na",
      text: `${w.t("groups.row.out-of-scope")}${uncheckedText}`,
    };
  if (unchecked > 0)
    return {
      cls: "ne",
      text: `${w.t("groups.ob.ok.found", { met, applied })}${uncheckedText}`,
    };
  if (unverified > 0)
    return {
      cls: "ne",
      text: w.t("groups.ob.ok.unverified", {
        met,
        applied,
        unverified: count(w, "result", unverified),
      }),
    };
  return { cls: "ok", text: w.t("groups.ob.ok", { met, applied }) };
}

/**
 * The conversations one of the obligation's tests applied to, and those where
 * every one that did was met (#3994). A test judged out of scope, not
 * applicable or not yet in force did not apply.
 */
function metConversations(
  obligation: ObligationModel,
  w: Words,
): { met: string; applied: string; none: boolean } {
  const of = (bucket: Bucket): string[] =>
    obligation.rows.flatMap((r) => [
      ...(r.sessionsByVerdict.get(bucket) ?? []),
    ]);
  const open = new Set([
    ...of("not_met"),
    ...of("not_evaluable"),
    ...of("unverified"),
  ]);
  const applied = new Set([...of("met"), ...open]);
  return {
    met: fmt(applied.size - open.size),
    applied: count(w, "session", applied.size),
    none: applied.size === 0,
  };
}

/** A test's result in the summary: a status, and an optional note under it. */
export function rowStatus(
  row: ObligationRowModel,
  w: Words = DEFAULT_WORDS.groups,
): { cls: string; text: string; note?: string; producerNote?: true } {
  if (allLater(row))
    return {
      cls: "na",
      text: w.t("groups.row.later"),
      note: w.t("groups.row.later-note", { n: fmt(row.notYetInForceCount) }),
    };
  if (nothingChecked(row))
    return { cls: "ne", text: w.t("groups.row.nothing") };
  if (noneDecided(row)) {
    const { text, saidUnverified } = noneDecidedWords(row, w);
    const packNotEvaluable =
      row.notEvaluableCount > 0
        ? w.row(row.criterionId, "not_evaluable")
        : undefined;
    // Module-only notes a producer or pack word never speaks for: unverified
    // and not-yet-in-force claims can coexist with an undecided row, and
    // both must still be said, whichever of the two branches below applies.
    const moduleNotes = [
      ...(row.unverifiedCount > 0 && !saidUnverified
        ? [w.t("groups.row.unverified-note", { n: fmt(row.unverifiedCount) })]
        : []),
      ...(row.notYetInForceCount > 0
        ? [w.t("groups.row.later-note", { n: fmt(row.notYetInForceCount) })]
        : []),
    ];
    if (packNotEvaluable !== undefined)
      return {
        cls: "ne",
        text,
        note: [packNotEvaluable, ...moduleNotes].join("; "),
      };
    if (row.notEvaluableNote !== undefined && row.notEvaluableCount > 0)
      return {
        cls: "ne",
        text,
        note: modelText(w, row, "notEvaluableNote", row.notEvaluableNote),
        producerNote: true,
      };
    return {
      cls: "ne",
      text,
      ...(moduleNotes.length > 0 ? { note: moduleNotes.join("; ") } : {}),
    };
  }
  const notes = [
    ...(row.notEvaluableCount > 0
      ? [w.t("groups.row.undecided-note", { n: fmt(row.notEvaluableCount) })]
      : []),
    ...(row.unverifiedCount > 0
      ? [w.t("groups.row.unverified-note", { n: fmt(row.unverifiedCount) })]
      : []),
    ...(row.outOfScopeCount > 0
      ? [w.t("groups.row.out-of-scope-note", { n: fmt(row.outOfScopeCount) })]
      : []),
    ...(row.notYetInForceCount > 0
      ? [w.t("groups.row.later-note", { n: fmt(row.notYetInForceCount) })]
      : []),
  ];
  const undecided = notes.length > 0 ? { note: notes.join("; ") } : {};
  if (row.notMetCount > 0)
    return {
      cls: "exc",
      text: w.p("groups.row.exceptions", row.notMetCount, {
        n: modelText(w, row, "notMetCount", fmt(row.notMetCount), "number"),
      }),
      ...undecided,
    };
  // Every decided result was judged out of scope: it did not arise, which
  // is never met (Result v0 section 4.2), so never "no exceptions" either.
  if (row.metCount === 0)
    return { cls: "na", text: w.t("groups.row.out-of-scope"), ...undecided };
  // Neither word set says more than "no exceptions": a session's result
  // that was met is all the records show, never "established in every
  // session".
  // Where the test applied: met, undecided or unverified; out of scope never applied (#3994).
  const applied = row.metCount + row.notEvaluableCount + row.unverifiedCount;
  return {
    cls: row.unverifiedCount > 0 ? "ne" : "ok",
    text: w.t(
      row.notEvaluableCount === 0
        ? "groups.row.ok.all-decided"
        : "groups.row.ok",
      {
        met: modelText(w, row, "metCount", fmt(row.metCount), "number"),
        applied: count(
          w,
          "session",
          applied,
          modelDerived(
            w,
            "sum",
            [
              [row, "metCount"],
              [row, "notEvaluableCount"],
              [row, "unverifiedCount"],
            ],
            fmt(applied),
          ),
        ),
      },
    ),
    ...undecided,
  };
}

function rowResult(
  row: ObligationRowModel,
  model: ComplianceModel,
  result: ResultRoot,
  w: Words,
): HTMLElement {
  const cell = document.createElement("td");
  const status = rowStatus(row, w);
  cell.append(statusPill(status.cls, status.text));
  if (status.note !== undefined)
    cell.append(
      maybeProducer(
        w,
        "div",
        "applic",
        status.note,
        status.producerNote === true,
      ),
    );
  // The pill and its note state a count per verdict: each count that is not
  // zero gets its own Show-evidence action, named by what it counts.
  const what: readonly [Bucket, string][] = [
    ["not_met", w.t("groups.verdict.not_met")],
    // A recomputed test has no judge: its undecided results "could not be checked" (#1353).
    [
      "not_evaluable",
      w.t(
        row.tier === "recomputed"
          ? "groups.verdict.not_evaluable.recomputed"
          : "groups.verdict.not_evaluable.judged",
      ),
    ],
    [
      "unverified",
      `${w.t("groups.verdict.failed")} / ${w.t("groups.verdict.unsupported")}`,
    ],
    ["out_of_scope", w.t("groups.verdict.out_of_scope")],
    ["not_yet_in_force", w.t("groups.verdict.not_yet_in_force")],
  ];
  for (const [bucket, word] of what) {
    const ids = row.sessionsByVerdict.get(bucket) ?? [];
    const action = evidenceAction(
      `test:${row.criterionId}:${bucket}`,
      `${row.name} · ${word}: ${fmt(ids.length)}`,
      ids.map((id) => claimOf(model, id, row.criterionId)),
      result,
      w,
      word,
    );
    if (action !== undefined) cell.append(action);
  }
  return cell;
}

type Bucket = Parameters<ObligationRowModel["sessionsByVerdict"]["get"]>[0];

/** The claim behind one session's result for one test, if it has one. */
function claimOf(
  model: ComplianceModel,
  conversationId: string,
  criterionId: string,
): ResultClaim | undefined {
  return model.sessions
    .find((s) => s.conversationId === conversationId)
    ?.tests.find((t) => t.criterionId === criterionId)?.claim;
}

/**
 * The sessions a test's population counts (`population`), as claims: every
 * session but the ones it did not apply to and the ones not yet in force.
 */
function populationClaims(
  row: ObligationRowModel,
  model: ComplianceModel,
): (ResultClaim | undefined)[] {
  const outside = new Set([
    ...(row.sessionsByVerdict.get("not_applicable") ?? []),
    ...(row.sessionsByVerdict.get("not_yet_in_force") ?? []),
  ]);
  return model.sessions
    .filter((s) => !outside.has(s.conversationId))
    .map((s) => s.tests.find((t) => t.criterionId === row.criterionId)?.claim);
}

/**
 * The summary table's rows cut the way both of its blocks read them
 * (`summary.tiers` draws the in-force sections, `eu.not-yet-in-force` the
 * section after them): one cut, so the two never disagree.
 */
interface SummaryRows {
  readonly allRows: readonly ObligationRowModel[];
  readonly laterRows: readonly ObligationRowModel[];
  readonly sections: readonly (RowTier | undefined)[];
  readonly folded: (row: ObligationRowModel) => boolean;
  readonly tiersOfRow: (row: ObligationRowModel) => ReadonlySet<RowTier>;
  readonly tierOfRow: (row: ObligationRowModel) => RowTier | undefined;
}

function summaryRowsOf(
  model: ComplianceModel,
  tierOf: TierOf | undefined,
  caseSet: boolean,
): SummaryRows {
  // With a contract, each test's requirement tier (contract-report/v1
  // section 2): tests are drawn in tier sections, must-have first, then
  // informational, then those whose tier is not stated, and an obligation
  // heads each section it has tests in. Its worst line reads only that
  // section's tests, so an informational test changes no must-have line.
  // Without a contract, one section, as before.
  // Read by the contract_ref of the claims behind the test, as the
  // headline reads each session's test (`sessionStatus`): the claims the row
  // counts, or all of them for a test not yet in force. Claims that read
  // different tiers leave the row's tier not stated (#1175).
  const tiersOfRow = (row: ObligationRowModel): ReadonlySet<RowTier> => {
    if (tierOf === undefined) return new Set();
    const claims = allLater(row)
      ? model.sessions.map(
          (s) => s.tests.find((t) => t.criterionId === row.criterionId)?.claim,
        )
      : populationClaims(row, model);
    const tiers = new Set(
      claims.flatMap((c) =>
        c === undefined ? [] : [tierOf(c.contractRef, row.criterionId)],
      ),
    );
    return tiers.size > 0
      ? tiers
      : new Set([tierOf(undefined, row.criterionId)]);
  };
  const tierOfRow = (row: ObligationRowModel): RowTier | undefined => {
    const [first, ...others] = tiersOfRow(row);
    return others.length > 0 ? "unstated" : first;
  };
  // Tests whose every claim is not yet in force are drawn in their own
  // section after the in-force tests, never merged with them (Result v0
  // section 4.3, contract-report module spec section 2).
  // On a case-set page a requirement out of scope in every session takes no
  // row: it is named once under the table (Sherlock2, capsule-viewer#892).
  const folded = (row: ObligationRowModel): boolean =>
    caseSet && outOfScopeEverywhere(row, model.totalSessions);
  const allRows = model.obligations.flatMap((o) =>
    o.rows.filter((r) => !allLater(r) && !folded(r)),
  );
  const laterRows = model.obligations.flatMap((o) => o.rows.filter(allLater));
  const sections: readonly (RowTier | undefined)[] =
    tierOf === undefined
      ? [undefined]
      : ROW_TIERS.filter((tier) => allRows.some((r) => tierOfRow(r) === tier));
  return { allRows, laterRows, sections, folded, tiersOfRow, tierOfRow };
}

/** The summary table, with its head. */
function summaryTable(w: Words): HTMLTableElement {
  const table = document.createElement("table");
  table.className = "grid sum";
  table.dataset.rows = "summary";
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  headRow.append(
    element("th", w.t("groups.summary.col.test")),
    el("th", "n", w.t("groups.summary.col.checked-in")),
    element("th", w.t("groups.summary.col.result")),
  );
  thead.append(headRow);
  table.append(thead);
  return table;
}

/** What drawing rows into the summary table reads besides its cut. */
interface SummaryPaint {
  readonly model: ComplianceModel;
  readonly presentation: CompliancePresentation;
  readonly result: ResultRoot;
  readonly w: Words;
  readonly tierOf: TierOf | undefined;
  readonly rows: SummaryRows;
  /** The obligations whose heading already holds their card's anchor: one heading each, across every table. */
  readonly anchored: Set<string>;
}

/** The readiness section (module spec section 2): titled and noted by the pack's applicability words, after every in-force test. */
function drawLaterRows(table: HTMLElement, c: SummaryPaint): void {
  const { w, rows } = c;
  const laterClaims = laterCalibrationClaims(c.result);
  const laterCalibration = laterClaims.length;
  if (rows.laterRows.length === 0 && laterCalibration === 0) return;
  const head = document.createElement("tbody");
  head.dataset.section = "not-yet-in-force";
  const tr = el("tr", "tier later");
  const cell = el("td", "");
  cell.setAttribute("colspan", "3");
  cell.append(
    el(
      "b",
      "",
      w.t("applicability.not_yet_in_force.title", {
        n: fmt(rows.laterRows.length),
      }),
    ),
    el("small", "", w.t("applicability.not_yet_in_force.note")),
  );
  tr.append(cell);
  head.append(tr);
  // A calibration claim is no rule row, so the summary cannot show it: the
  // section says it in one line, as the shared readiness trigger declares (#1605).
  if (laterCalibration > 0) {
    const earliest = earliestStart(laterClaims);
    const line = el("tr", "tier later");
    const text = el("td", "");
    text.setAttribute("colspan", "3");
    text.append(
      el(
        "small",
        "",
        w.p(laterCalibrationKey(laterClaims), laterCalibration, {
          n: claimsDerived(
            w,
            "later-calibration",
            laterClaims,
            fmt(laterCalibration),
          ),
          date:
            earliest === undefined
              ? ""
              : claimText(w, earliest, "applies_from", earliest.appliesFrom!),
        }),
      ),
    );
    line.dataset.laterCalibration = String(laterCalibration);
    line.append(text);
    head.append(line);
  }
  table.append(head);
  drawSummaryRows(table, undefined, true, c);
}

/** The claim whose start date comes first (an ISO date sorts as text), or undefined when none states one. */
function earliestStart(
  claims: readonly ResultClaim[],
): ResultClaim | undefined {
  return claims
    .filter((c) => c.appliesFrom !== undefined)
    .sort((a, b) => a.appliesFrom!.localeCompare(b.appliesFrom!))[0];
}

/** Which wording says the later calibration claims: with the one date they share, or with the earliest of several (Sherlock, #1605). A later claim always carries `applies_from` (Result v0 4.3). */
function laterCalibrationKey(claims: readonly ResultClaim[]): string {
  const dates = new Set(claims.flatMap((c) => c.appliesFrom ?? []));
  return dates.size <= 1
    ? "groups.later.calibration.on"
    : "groups.later.calibration.first";
}

/** The Result's calibration claims that apply from a later date: no summary row holds them. */
function laterCalibrationClaims(result: ResultRoot): ResultClaim[] {
  return result.claims.filter(
    (claim) => claim.later === true && claim.type === "calibration",
  );
}

function renderSummary(
  host: HTMLElement,
  paint: SummaryPaint,
): { readonly table: HTMLElement; readonly close: () => void } {
  const { model, result, w, rows } = paint;
  const section = el("section", "");
  section.dataset.section = "summary";
  const regulation = maybeProducer(
    w,
    "p",
    "kicker",
    modelText(w, model, "regulation", model.regulation),
    true,
  );
  regulation.dataset.regulation = "";
  if (model.regulation !== "") section.append(regulation);
  section.append(el("h2", "", w.t("groups.summary.h")));
  // With a requirement not yet in force, the lede names both figures, counted
  // the same way (#1315); a custom pack's own lede stays as it wrote it.
  const { total, inForce } = model.requirements;
  // The default lede counts requirements as the headline does (contract and
  // requirement); a custom pack's own lede keeps its row count.
  const ownLede =
    w.entries["groups.summary.lede"] !==
    DEFAULT_PACKS.groups.entries["groups.summary.lede"];
  const later = inForce < total && !ownLede;
  const tests = ownLede
    ? model.obligations.reduce((n, o) => n + o.rows.length, 0)
    : total;
  section.append(
    el(
      "p",
      "lede",
      w.t(later ? "groups.summary.lede.in-force" : "groups.summary.lede", {
        ...(later
          ? {
              inForce: modelText(
                w,
                model.requirements,
                "inForce",
                fmt(inForce),
                "number",
              ),
            }
          : {}),
        tests: count(
          w,
          "test",
          tests,
          ownLede
            ? modelDerived(w, "rowcount", [[model.obligations]], fmt(tests))
            : modelText(w, model.requirements, "total", fmt(tests), "number"),
        ),
        obligations: count(
          w,
          "obligation",
          model.obligations.length,
          modelText(
            w,
            model,
            "obligations",
            fmt(model.obligations.length),
            "len",
          ),
        ),
      }),
    ),
  );
  for (const key of ["groups.defs.rule", "groups.defs.met"] as const)
    section.append(el("p", "lede", w.t(key)));
  // The sessions each requirement failed in, found without opening a
  // requirement: each a link to its card in the conversation list
  // (capsule-viewer#801, one card per view; #541).
  const failing = model.obligations.flatMap((o) =>
    o.rows.filter((r) => (r.sessionsByVerdict.get("not_met") ?? []).length > 0),
  );
  if (failing.length > 0) {
    const names = testNames(model, w);
    const box = el("section", "exceptions");
    box.dataset.section = "exceptions";
    box.append(el("h3", "", w.t("groups.exceptions.h")));
    const list = document.createElement("ul");
    for (const row of failing) {
      const item = document.createElement("li");
      item.dataset.exceptionsFor = row.criterionId;
      item.append(
        names(row.criterionId, "span", ""),
        w.t("groups.exceptions.sep"),
      );
      [...(row.sessionsByVerdict.get("not_met") ?? [])]
        .sort(byCaseNumber)
        .forEach((id, i) => {
          if (i > 0) item.append(", ");
          item.append(
            sessionLink(
              id,
              caseParts(id, w, sessionIdRef(model, id)).label,
              row.criterionId,
            ),
          );
        });
      list.append(item);
    }
    box.append(list);
    section.append(box);
  }
  const table = summaryTable(w);
  for (const tier of rows.sections) drawSummaryRows(table, tier, false, paint);
  section.append(table);
  // The out-of-scope fold and the footnotes close the section, after whatever
  // draws into the table (the readiness section), so they are made last.
  const close = (): void => {
    const foldedRows = model.obligations.flatMap((o) =>
      o.rows.filter(rows.folded),
    );
    if (foldedRows.length > 0)
      section.append(renderOutOfScopeFold(foldedRows, model, result, w));
    const notes = el("aside", "footnotes");
    notes.dataset.section = "footnotes";
    // The EU model is always built from the host's pack (#97): the mapping
    // blocks that once carried it are no longer read.
    const basis = el("p", "", w.t("groups.summary.basis.pack"));
    basis.dataset.basis = "terms";
    notes.append(basis);
    section.append(notes);
  };
  host.append(section);
  return { table, close };
}

/**
 * One section of the summary table: the tests of one requirement tier (or,
 * with no contract, all of them), or the ones not yet in force, each obligation heading its own tests.
 */
function drawSummaryRows(
  table: HTMLElement,
  tier: RowTier | undefined,
  later: boolean,
  c: SummaryPaint,
): void {
  const { model, presentation, result, w, tierOf, rows, anchored } = c;
  const { allRows, folded, tiersOfRow, tierOfRow } = rows;
  if (tier !== undefined && !later) {
    const head = document.createElement("tbody");
    head.dataset.requirementTier = tier;
    const tr = el("tr", "tier");
    tr.dataset.requirementTier = tier;
    const cell = el("td", "");
    cell.setAttribute("colspan", "3");
    cell.append(
      el(
        "b",
        "",
        w.t(`groups.rtier.${tier}.title`, {
          n: fmt(allRows.filter((r) => tierOfRow(r) === tier).length),
        }),
      ),
      el(
        "small",
        "",
        w.t(
          tier === "unstated" && allRows.some((r) => tiersOfRow(r).size > 1)
            ? "groups.rtier.unstated.note.mixed"
            : `groups.rtier.${tier}.note`,
        ),
      ),
    );
    tr.append(cell);
    head.append(tr);
    table.append(head);
  }
  for (const given of model.obligations) {
    const obligation: ObligationModel = {
      ...given,
      rows: given.rows.filter(
        (r) =>
          !folded(r) &&
          allLater(r) === later &&
          (tier === undefined || tierOfRow(r) === tier),
      ),
    };
    if (obligation.rows.length === 0) continue;
    const tbody = document.createElement("tbody");
    tbody.dataset.obligationGroup = obligation.key;
    const row = el("tr", "ob");
    row.dataset.obligation = obligation.key;
    // The first heading of an obligation is where its card's drill lands (#943).
    if (!anchored.has(obligation.key)) {
      anchored.add(obligation.key);
      row.id = obligationAnchor(obligation.key);
    }
    // A group heading (contract-report/v1 section 2): its tests are the
    // rows. No tally sums the tests' sessions here. The heading opens to
    // the obligation's plain-language text and when it applies, kept
    // together (decision D3).
    const title = el("td", "");
    title.setAttribute("colspan", "3");
    const name = el("b", "obn");
    name.append(
      ...obligationName(
        w,
        // The model's own object: the copy above keeps its fields, not its place (#533).
        given,
        el("span", "art", modelText(w, given, "article", obligation.article)),
      ),
    );
    title.append(name);
    const worst = obligationWorst(obligation, model.totalSessions, w, model);
    if (worst !== undefined) {
      const line = el("div", "applic worst", worst.text);
      line.dataset.worst = worst.kind;
      title.append(line);
    }
    row.append(title);
    tbody.append(row);
    // An obligation drawn as a card above already says its plain text and
    // when it applies (#943): its heading here only names it.
    if (!isCardObligation(given)) {
      const about = el("tr", "drill-row ob-about");
      about.dataset.aboutFor = obligation.key;
      const aboutCell = el("td", "");
      aboutCell.setAttribute("colspan", "3");
      about.append(aboutCell);
      expandableRow(
        row,
        name,
        about,
        () => {
          const body = el("div", "ob-x");
          if (obligation.plain !== NOT_STATED)
            body.append(
              maybeProducer(
                w,
                "div",
                "plain",
                modelText(w, given, "plain", obligation.plain),
                true,
              ),
            );
          body.append(
            maybeProducer(
              w,
              "div",
              "applic",
              modelText(
                w,
                given.applicability,
                "note",
                obligation.applicability.note,
              ),
              obligation.mapped,
            ),
          );
          return body;
        },
        later
          ? `ob-${obligation.key}-later`
          : tier === undefined
            ? `ob-${obligation.key}`
            : `ob-${obligation.key}-${tier}`,
        true,
      );
      tbody.append(about);
    }
    for (const test of obligation.rows) {
      const tr = el("tr", "test");
      tr.dataset.criterion = test.criterionId;
      const counted = population(test, model.totalSessions);
      tr.dataset.population = String(counted);
      tr.dataset.outOfScope = String(test.outOfScopeCount);
      tr.dataset.notYetInForce = String(test.notYetInForceCount);
      tr.dataset.exceptions = String(test.notMetCount);
      tr.dataset.notEvaluable = String(test.notEvaluableCount);
      tr.dataset.unverified = String(test.unverifiedCount);
      const nameCell = el("td", "tn");
      const head = el("div", "tnh");
      const testName = rowName(w, "b", "", test);
      head.append(testName, tierBadge(test.tier, w));
      // A mixed label sends the reader to the rules, which each say (#2995 B).
      if (test.tier === "mixed")
        head.append(el("span", "small muted", w.t("groups.tier.mixed.note")));
      const rowTier = tier ?? (later ? tierOfRow(test) : undefined);
      if (test.notMetCount > 0) {
        const failed = (test.sessionsByVerdict.get("not_met") ?? []).flatMap(
          (id) => {
            const claim = claimOf(model, id, test.criterionId);
            return claim === undefined ? [] : [{ claim, caseId: id }];
          },
        );
        // The counts' link says an informational rule is one (#1163): when
        // each failure it counts is, by its own claim's contract, whatever
        // tier the row is drawn under.
        const informational =
          failed.length > 0 &&
          failed.every(
            ({ claim }) =>
              tierOf?.(claim.contractRef, test.criterionId) === "informational",
          );
        markNotMetRow(
          tr,
          [
            testName.textContent ?? test.criterionId,
            ...(informational
              ? [stripMarks(w.t("requirement_tier.informational"))]
              : []),
          ].join(" · "),
          // The claim is in its session's card, which has the one address.
          failed.map(({ claim, caseId }) => ({ id: claim.id, caseId })),
        );
      }
      if (rowTier !== undefined) {
        tr.dataset.requirementTier = rowTier;
        const chip = el("span", "rtier", w.t(`requirement_tier.${rowTier}`));
        chip.dataset.requirementTier = rowTier;
        head.append(chip);
      }
      nameCell.append(head);
      const detail = w.row(test.criterionId, "detail");
      if (detail !== undefined)
        nameCell.append(packWord("div", "plain", detail));
      const sessionIds = [
        ...(test.sessionsByVerdict.get("not_met") ?? []),
        ...(test.sessionsByVerdict.get("unverified") ?? []),
        ...(test.sessionsByVerdict.get("not_evaluable") ?? []),
      ].sort(byCaseNumber);
      const checkedIn = el("td", "n");
      checkedIn.dataset.column = "checked-in";
      checkedIn.append(
        el(
          "span",
          "nv",
          count(
            w,
            "session",
            counted,
            modelDerived(
              w,
              "population",
              [
                [model, "totalSessions"],
                [test, "notApplicableCount"],
                [test, "notYetInForceCount"],
              ],
              fmt(counted),
            ),
          ),
        ),
      );
      const action = evidenceAction(
        `test:${test.criterionId}:checked-in`,
        `${test.name} · ${w.t("groups.summary.col.checked-in")}: ${count(w, "session", counted)}`,
        populationClaims(test, model),
        result,
        w,
      );
      if (action !== undefined) checkedIn.append(action);
      const resultCell = rowResult(test, model, result, w);
      // Each count cell says its column's head where a phone draws the
      // row as a block without the table head (#956): the same words.
      checkedIn.dataset.head = w.t("groups.summary.col.checked-in");
      resultCell.dataset.head = w.t("groups.summary.col.result");
      tr.append(nameCell, checkedIn, resultCell);
      tbody.append(tr);
      // The row itself opens the sessions behind it, in a full-width row
      // below it, so each one reads at the table's width.
      if (sessionIds.length > 0) {
        const drillRow = el("tr", "drill-row");
        drillRow.dataset.drillFor = test.criterionId;
        const cell = document.createElement("td");
        cell.setAttribute("colspan", "3");
        drillRow.append(cell);
        const toggle = expandableRow(
          tr,
          testName,
          drillRow,
          () =>
            renderSessionList(
              sessionIds,
              model,
              presentation,
              w,
              test.criterionId,
            ),
          `test-${obligation.key}-${test.criterionId}${later ? "-later" : ""}`,
        );
        toggle.dataset.records = "sessions";
        toggle.dataset.drill = test.criterionId;
        listsCases(toggle, sessionIds);
        tbody.append(drillRow);
      }
    }
    table.append(tbody);
  }
}

/**
 * The readiness section on its own, where no summary table is open beside it
 * (the layout placed another block between it and `summary.tiers`, or no
 * `summary.tiers`): the same rows under the same head, in a section of their own.
 */
function renderNotYetInForceAlone(
  host: HTMLElement,
  paint: SummaryPaint,
): void {
  if (
    paint.rows.laterRows.length === 0 &&
    laterCalibrationClaims(paint.result).length === 0
  )
    return;
  const section = el("section", "");
  section.dataset.section = "summary-later";
  const table = summaryTable(paint.w);
  drawLaterRows(table, paint);
  section.append(table);
  host.append(section);
}

/**
 * The canvas's footnotes 1-3 on the groups pack (EU AI Act frames): what a
 * record and a session are, what met means, and that the page is read-only.
 * A bundle that carries no records list leaves the first out rather than
 * guessing a count.
 */
function renderCanvasNotes(
  host: HTMLElement,
  model: ComplianceModel,
  bundle: unknown,
  w: Words,
  tiered: boolean,
): void {
  const notes = el("aside", "footnotes");
  notes.dataset.section = "canvas-notes";
  const note = (key: string, text: string): void => {
    const p = el("p", "", text);
    p.dataset.footnote = key;
    notes.append(p);
  };
  const records = (bundle as { records?: unknown } | null)?.records;
  if (Array.isArray(records))
    note(
      "records",
      w.p("groups.fn.records", model.totalSessions, {
        n: modelText(
          w,
          model,
          "totalSessions",
          fmt(model.totalSessions),
          "number",
        ),
        records: sourcedDerived(
          w,
          "len",
          ["bundle:/records"],
          records.length.toLocaleString(),
        ),
      }) + recordSplitText(w, "groups.fn.records.split", bundle),
    );
  note(
    "resolved",
    w.t(tiered ? "groups.fn.resolved.tiered" : "groups.fn.resolved"),
  );
  note("readonly", w.t("groups.fn.readonly"));
  host.append(notes);
}

/**
 * The producer's findings (v2: what was observed and the owner; v1: severity,
 * recommendation), in one block under a
 * fixed label: presentation text, not evidence (presentation contract
 * section 6). Each finding's session count is the claims'; nothing here
 * tallies the findings themselves.
 */
function renderFindings(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  if (model.findings.length === 0) return;
  const section = el("section", "findings");
  section.dataset.section = "findings";
  section.dataset.producer = "";
  section.append(
    el(
      "div",
      "plabel",
      // On the pack path the finding texts are the pack's, as the basis line says.
      w.t(
        w.contractText === "pack"
          ? "groups.pack.findings.label"
          : "front.findings.label",
      ),
    ),
    el("h2", "", w.t("front.findings.h")),
  );
  for (const finding of model.findings)
    section.append(renderFinding(finding, w));
  host.append(section);
}

function renderFinding(finding: ComplianceFindingModel, w: Words): HTMLElement {
  const box = el("div", "fnd");
  box.dataset.finding = finding.id;
  const fh = el("div", "fh");
  fh.append(
    maybeProducer(
      w,
      "b",
      "",
      w.t("groups.finding", { id: modelText(w, finding, "id", finding.id) }),
      true,
    ),
    ...(finding.severity === undefined
      ? []
      : [
          severityPill(
            finding.severity,
            w,
            modelText(w, finding, "severity", finding.severity),
          ),
        ]),
    element(
      "span",
      count(
        w,
        "session",
        finding.sessionIds.length,
        modelText(
          w,
          finding,
          "sessionIds",
          fmt(finding.sessionIds.length),
          "len",
        ),
      ),
    ),
  );
  box.append(fh);
  // v1 draws the producer's advice; v2 draws what was observed, in the same place.
  const statement =
    finding.observed !== undefined
      ? modelText(w, finding, "observed", finding.observed)
      : finding.recommendation !== undefined
        ? modelText(w, finding, "recommendation", finding.recommendation)
        : undefined;
  if (statement !== undefined)
    box.append(maybeProducer(w, "div", "rec", statement, true));
  const own = el("div", "own", w.t("groups.finding.owner"));
  own.append(
    producerText(w, modelText(w, finding, "ownerDue", finding.ownerDue)),
  );
  box.append(own);
  return box;
}

// ---------------------------------------------------------------------------
// Level 1: sessions, listed in place, each readable as it stands
// ---------------------------------------------------------------------------

function renderSessionList(
  conversationIds: readonly string[],
  model: ComplianceModel,
  presentation: CompliancePresentation,
  w: Words,
  /** The requirement whose list this is, if any. */
  criterionId?: string,
): HTMLElement {
  const byId = new Map(model.sessions.map((s) => [s.conversationId, s]));
  const list = el("div", "convs");
  list.dataset.sessionCount = String(conversationIds.length);
  // A compact row, never the card: each view draws a session's card once,
  // in its conversation list (capsule-viewer#801, One card home per view;
  // #541: two sessions made a page 12,600 px tall).
  for (const id of conversationIds) {
    const session = byId.get(id);
    if (session === undefined) continue;
    list.append(sessionRow(session, model, w, criterionId));
  }
  return list;
}

/**
 * A session named where a list or drawer names it (capsule-viewer#801): its
 * name as its card names it, its result for the row's requirement, and a
 * link to its card in All obligations' conversation list.
 */
function sessionRow(
  session: Session,
  model: ComplianceModel,
  w: Words,
  criterionId?: string,
): HTMLElement {
  const row = el("div", "conv-row vs-row");
  row.dataset.rowCase = session.conversationId;
  row.dataset.sessionRef = session.conversationId;
  const parts = caseParts(
    session.conversationId,
    w,
    sessionIdRef(model, session.conversationId),
  );
  const own =
    criterionId === undefined
      ? undefined
      : session.tests.find((t) => t.criterionId === criterionId);
  const link = sessionLink(
    session.conversationId,
    parts.label,
    own === undefined ? undefined : criterionId,
  );
  link.className = "cid";
  row.append(link);
  if (parts.model !== undefined) row.append(el("span", "cmodel", parts.model));
  if (own !== undefined) {
    row.dataset.ruleResult = own.criterionId;
    row.append(
      wordPill(
        ruleWord(
          own.verdict,
          judgedOf(own.reportState, own.judgePinDigest, own.tier),
          w,
        ),
        own.verdict,
      ),
    );
  }
  // A differing judgment is said beside the result wherever a row shows it (#3585).
  const beside = own === undefined ? (criterionId ? [] : session.tests) : [own];
  row.append(
    ...beside
      .filter((t) => t.verdict !== "not_yet_in_force")
      .flatMap((t) =>
        t.claim === undefined ? [] : differingJudgmentLines(t.claim),
      ),
  );
  return row;
}

/**
 * A claim not yet in force as Proofs lists it: the date and that it is not
 * counted, with the pack's conditions where it states them. Where it states
 * none, the session's caveat says so for every row (`noneStated`), else the
 * row does: the date is never drawn without one of them (decision D3).
 */
function laterRow(
  test: SessionTest,
  w: Words,
  noneStated: boolean,
): HTMLElement {
  const note = el(
    "span",
    "applic",
    w.t("groups.later.note.short", { date: test.claim?.appliesFrom ?? "" }),
  );
  const conditions = w.row(test.criterionId, "detail");
  if (conditions !== undefined)
    note.append(" ", packWord("span", "", conditions));
  else if (!noneStated)
    note.append(" ", w.t("groups.later.conditions-not-stated"));
  return note;
}

/**
 * A claim not yet in force, in words: its date as the producer copied it
 * from the contract, never checked here, and never counted; beside it, the
 * conditions that narrow when or to whom the obligation binds, in the
 * pack's words (`row.<ref>.detail`), never the presentation block's (a
 * hint with dates of its own). The date is never drawn alone (decision
 * D3): with no such words, the line says the conditions are not stated.
 */
function laterNote(test: SessionTest, w: Words, tag: string): HTMLElement {
  // A claim is later only when it carries applies_from (Result v0 4.3).
  const note = el(
    tag,
    "applic",
    w.t("groups.later.note", { date: test.claim?.appliesFrom ?? "" }),
  );
  const conditions = w.row(test.criterionId, "detail");
  note.append(
    " ",
    conditions === undefined
      ? w.t("groups.later.conditions-not-stated")
      : packWord("span", "", conditions),
  );
  return note;
}

function isException(test: SessionTest): boolean {
  return test.verdict === "not_met";
}

function isUnverified(test: SessionTest): boolean {
  return test.verdict === "failed" || test.verdict === "unsupported";
}

/** A clean conversation's pill: of the requirements that applied to it (informational ones decide nothing), how many it met (#3994). */
function sessionOk(
  session: Session,
  w: Words,
  tierOf: TierOf | undefined,
): string {
  const applied = session.tests.filter(
    (t) =>
      !(tierOf?.(t.claim?.contractRef, t.criterionId) === "informational") &&
      t.verdict !== "not_applicable" &&
      t.verdict !== "out_of_scope" &&
      t.verdict !== "not_yet_in_force",
  );
  const met = applied.filter((t) => t.verdict === "met").length;
  return w.t("groups.session.ok", {
    met: fmt(met),
    applied: count(w, "test", applied.length),
  });
}

/** One session, in place inside a level-1 toggle: a header line and its body right below it, never a toggle of its own; the body is built when it scrolls near the view. */
function renderSession(
  session: Session,
  model: ComplianceModel,
  presentation: CompliancePresentation,
  w: Words,
  tierOf: TierOf | undefined,
  caseSet: boolean,
): HTMLElement {
  const names = testNames(model, w);
  const exceptions = session.tests.filter(isException);
  const unverified = session.tests.filter(isUnverified);
  const undecided = session.tests.filter((t) => t.verdict === "not_evaluable");
  const parts = caseParts(
    session.conversationId,
    w,
    modelRef(session, "conversationId"),
  );
  const item = caseCard("conv session");
  item.dataset.session = session.conversationId;
  // The card a `#case-` address names (report-levels.ts caseAddress).
  item.dataset.case = session.conversationId;
  const head = el("div", "conv-h");
  head.append(el("span", "cid", parts.label));
  // The card reads the session as the headline does (`sessionStatus`): a
  // session whose only applicable tests are informational is neither an
  // exception nor ok, and names no test beside the pill (#1059).
  const informationalOnly = sessionStatus(session, tierOf) === "none-counted";
  head.append(
    informationalOnly
      ? wordPill(
          { word: w.t("groups.session.informational"), tone: "na" },
          "informational",
        )
      : exceptions.length > 0
        ? wordPill(
            {
              word: count(
                w,
                "exception",
                exceptions.length,
                modelDerived(
                  w,
                  "sessionexceptions",
                  [[session]],
                  fmt(exceptions.length),
                ),
              ),
              tone: "bad",
            },
            "exceptions",
          )
        : unverified.length > 0
          ? wordPill(
              { word: w.t("groups.session.unverified"), tone: "ne" },
              "unverified",
            )
          : undecided.length > 0
            ? wordPill(
                { word: w.t("groups.session.undecided"), tone: "ne" },
                "undecided",
              )
            : session.tests.some((t) => t.verdict === "met")
              ? wordPill(
                  { word: sessionOk(session, w, tierOf), tone: "ok" },
                  "ok",
                )
              : wordPill(
                  { word: w.t("groups.session.none"), tone: "na" },
                  "none",
                ),
  );
  const why = el("span", "cwhy");
  (informationalOnly
    ? []
    : exceptions.length > 0
      ? exceptions
      : unverified.length > 0
        ? unverified
        : undecided
  ).forEach((t, i) => {
    if (i > 0) why.append(", ");
    why.append(names(t.criterionId, "span", ""));
  });
  head.append(why);
  // A case left out of the copy says so on the row, in place of "not stated"
  // (evidencebook#2524); a note, not the `.cmodel` a narrow screen hides.
  const notCarried = caseNotCarriedNote(...session.tests.map((t) => t.claim));
  // The header grid has a fixed slot for `.cmodel`; the note goes after it, on a row of its own,
  // or its length squeezes the rule names beside it into a narrow column.
  head.append(
    el(
      "span",
      "cmodel",
      notCarried !== undefined
        ? ""
        : (parts.model ?? modelText(w, session, "day", session.day)),
    ),
  );
  if (notCarried !== undefined) head.append(notCarried);
  // One note for the session's judged tests, in the header: seen with the
  // block folded, and with the block however a test is reached.
  const withheldNote = caseTextNote(
    "conversation",
    ...session.tests.map((t) => t.claim),
  );
  // A case left out already says its text is not here: one sentence, not two.
  if (withheldNote !== undefined && notCarried === undefined)
    head.append(withheldNote);
  foldCase(item, head, () =>
    sessionBody(session, model, presentation, w, caseSet),
  );
  return item;
}

/**
 * A person's re-grade on the judged row it re-graded (actionstate#1551): the judge's grade, then the person's, both
 * labelled, one line per accepted pair of `x-human-regrades`. Only the two grades: the rating's body is not read here.
 * A row this page reads as recomputed has no judge, so draws none. A pair this page could not tie to the judged report
 * (a case set's) is said to be the producer's statement, as the judge section says it.
 */
function regradeRows(
  test: Session["tests"][number],
  model: ComplianceModel,
  w: Words,
): HTMLElement[] {
  if (test.tier === "recomputed") return [];
  const judged = judgedOf(test.reportState, test.judgePinDigest, test.tier);
  return (model.statements.regrades?.pairs ?? [])
    .filter((pair) => pair.claimId === test.claim?.id)
    .map((pair) => {
      const judge = ruleWord(pair.judge, judged, w).word;
      // A pair this page could not tie itself is the producer's statement, in its own sentence.
      const stated = pair.checked ? "" : ".stated";
      const said =
        pair.person === undefined
          ? w.t(
              pair.uncompared === "unreadable"
                ? `groups.eu.judge.row.unreadable${stated}`
                : `groups.eu.judge.row.withheld${stated}`,
              { judge },
            )
          : w.t(`groups.eu.judge.row${stated}`, {
              judge,
              // RATING_LABELS holds only these four.
              person: ruleWord(pair.person as TestVerdict, "yes", w).word,
            });
      const line = el("div", "regrade", said);
      line.dataset.regradeRow = "";
      return line;
    });
}

function sessionBody(
  session: Session,
  model: ComplianceModel,
  presentation: CompliancePresentation,
  w: Words,
  /** A case-set page draws the conversation once, in the spot check. */
  caseSet: boolean,
): HTMLElement {
  const names = testNames(model, w);
  const body = el("div", "conv-b");
  body.append(el("h4", "", w.t("groups.h.test-by-test")));
  for (const test of session.tests) {
    const box = el("div", "ck");
    box.dataset.crit = test.criterionId;
    box.id = ruleAddress(session.conversationId, test.criterionId);
    box.dataset.critVerdict = test.verdict;
    // Where the first screen's counts land on this claim (6.2, #769).
    if (test.claim !== undefined) box.dataset.claimRef = test.claim.id;
    const h = el("div", "h");
    h.append(
      wordPill(
        ruleWord(
          test.verdict,
          judgedOf(test.reportState, test.judgePinDigest, test.tier),
          w,
        ),
        test.verdict,
      ),
    );
    h.append(names(test.criterionId, "span", "tname"));
    if (
      test.verdict !== "not_applicable" &&
      test.verdict !== "not_yet_in_force"
    )
      h.append(tierBadge(test.tier, w));
    if (test.verdict === "failed" || test.verdict === "unsupported")
      h.append(el("span", "applic", w.t("groups.unverified-note")));
    if (test.verdict === "not_yet_in_force")
      h.append(laterNote(test, w, "span"));
    // A withheld claim is marked on its rule's row, as in its proof.
    const mark =
      test.claim === undefined ? undefined : withheldMark(test.claim, w);
    // Nothing opens from a row, so it has no opening triangle.
    if (mark !== undefined) mark.dataset.row = "";
    if (mark !== undefined) h.append(mark);
    const help = ruleHelp(
      test.verdict,
      {
        // The tier the badge beside the label shows.
        tier: test.tier,
        judged: judgedOf(test.reportState, test.judgePinDigest, test.tier),
        reportState: test.reportState,
        placeholder:
          PLACEHOLDER_CLAIMS.get(model)?.has(test.claim?.id ?? "") ?? false,
        beforeInForce:
          session.dated.basis !== "judged" &&
          test.claim?.appliesFrom !== undefined &&
          session.day < test.claim.appliesFrom.slice(0, 10),
      },
      w,
    );
    box.append(h);
    if (help !== undefined) {
      const line = el("p", "small muted", help);
      line.dataset.ruleHelp = "";
      box.append(line);
    }
    if (test.rationale !== undefined)
      box.append(
        el(
          "div",
          "why",
          judgeNote(
            test.rationale,
            test.claim?.verdict ?? test.verdict,
            w,
            test,
          ),
        ),
      );
    // Every other judgment of the rule sealed in its case (#3585).
    if (test.claim !== undefined) box.append(...caseJudgmentLines(test.claim));
    box.append(...regradeRows(test, model, w));
    body.append(box);
  }
  const wordings = new Map(
    model.obligations.flatMap((o) =>
      o.rows.map((r) => [r.criterionId, r.wording] as const),
    ),
  );
  const spotInput: SpotCheck = {
    transcript: session.transcript,
    caseRecord: session.sourceCapsuleId,
    withheldCaseRecord: session.withheldCaseId,
    recordLink: caseSet,
    rules: session.tests.flatMap((test) => {
      if (test.claim === undefined) return [];
      return [
        {
          name: names(test.criterionId, "span", "").textContent ?? "",
          ref: test.criterionId,
          worded: ruleWord(
            test.verdict,
            judgedOf(test.reportState, test.judgePinDigest, test.tier),
            w,
          ),
          verdict: test.verdict,
          drawnVerdict: test.claim.verdict,
          wording: wordings.get(test.criterionId) ?? {
            text: "",
            source: "unstated" as const,
          },
          rationale: test.rationale,
          rationaleFrom: test,
          // A rule not yet in force has no reason drawn, so none is missing.
          noNote:
            (test.tier === "recomputed" && !reportContradicts(test.claim)) ||
            test.verdict === "not_yet_in_force"
              ? ""
              : notesGap([test.reportState], w, [test.claim]),
          ...(test.tier === "recomputed" ? { recomputed: true } : {}),
          judgePinDigest: test.judgePinDigest,
          reportState: test.reportState,
          wordingWithheld: caseTextWithheld(test.claim),
        },
      ];
    }),
  };
  // A session with nothing to draw says so once (#1281).
  const empty =
    spotCheckEmpty(spotInput) &&
    !session.tests.some(
      (t) => reasonAmbiguous(t.claim) || reportContradicts(t.claim),
    );
  // Only a judged rule can be missing a judge's notes (#1353).
  const judged = session.tests.filter(
    (t) =>
      t.claim !== undefined &&
      t.tier !== "recomputed" &&
      t.verdict !== "not_yet_in_force",
  );
  if (judged.length > 0 && judged.every((t) => t.rationale === undefined)) {
    const gap = el(
      "p",
      "small",
      empty
        ? w.t("spot.empty")
        : notesGap(
            judged.flatMap((t) =>
              t.claim === undefined ? [] : [t.reportState],
            ),
            w,
            judged.map((t) => t.claim),
          ),
    );
    gap.dataset.gaps = "true";
    body.append(gap);
  }
  const spot = empty ? undefined : spotCheckToggle(spotInput, w);
  if (spot !== undefined) body.append(spot);
  // On a case-set page the spot check's first column is the conversation's
  // one copy (capsule-viewer#1079).
  if (!empty && !(caseSet && spot !== undefined))
    body.append(
      conversationFold(
        session.transcript,
        session.sourceCapsuleId,
        w,
        session.withheldCaseId,
      ),
    );
  // The session's record ids and digests are not in the card: they are in the
  // report's Proofs in L2, under the trust section (#594, V5).
  return body;
}

function sessionProofs(
  session: Session,
  model: ComplianceModel,
  w: Words,
): HTMLElement {
  const names = testNames(model, w);
  const box = el("div", "pf-b");
  box.dataset.proofsFor = session.conversationId;
  // Which date the session is counted under, verbatim, beside the sealed day:
  // the outcome card's rule, so a backfilled session never reads as if it
  // happened on the day it was sealed.
  const dated = session.dated;
  const dating: [string, string, Record<string, string>][] =
    dated.basis === "judged"
      ? []
      : [
          [w.t("groups.pf.dated"), datedText(dated, w), { dated: dated.basis }],
          ...(dated.importedAt === undefined
            ? []
            : [
                [
                  w.t("card.pf.imported"),
                  dated.importedAt,
                  { imported: "" },
                ] as [string, string, Record<string, string>],
              ]),
        ];
  const rows: ([string, string] | [string, string, Record<string, string>])[] =
    [
      [
        w.t("groups.pf.session"),
        modelText(w, session, "conversationId", session.conversationId),
      ],
      ...dating,
      [
        w.t("card.pf.judged-sealed"),
        session.sealedFrom === "case-record"
          ? w.t("card.pf.judged-sealed.case-record", {
              day: modelText(w, session, "judgedDay", session.judgedDay),
            })
          : modelText(w, session, "judgedDay", session.judgedDay),
        { sealed: "" },
      ],
      [
        w.t("card.pf.case-record"),
        session.sourceCapsuleId === undefined
          ? session.withheldCaseId === undefined
            ? w.t("card.pf.case-record.not-stated")
            : w.t("card.pf.case-record.withheld", {
                record: modelText(
                  w,
                  session,
                  "withheldCaseId",
                  session.withheldCaseId,
                ),
              })
          : caseRecordText(
              session.caseFrom === "claims"
                ? w.t("groups.pf.case-record.from-claims", {
                    record: session.sourceCapsuleId,
                  })
                : session.sourceCapsuleId,
              session.transcript,
              w,
            ),
      ],
    ];
  rows.push(...transcriptRows(session.transcript, w));
  const dl = proofList(rows);
  dl.dataset.checkIt = session.conversationId;
  box.append(dl);
  box.append(el("h5", "", w.t("groups.pf.h.each-report")));
  // Claims not yet in force are listed last, under the caveat on their
  // producer-copied dates, said once (#1092): it covers no row but theirs.
  // Each row keeps its own date.
  const later = session.tests.filter((t) => t.verdict === "not_yet_in_force");
  const current = session.tests.filter((t) => t.verdict !== "not_yet_in_force");
  const noneStated = later.every(
    (t) => w.row(t.criterionId, "detail") === undefined,
  );
  for (const test of [...current, ...later]) {
    if (test === later[0]) {
      const caveat = el(
        "p",
        "applic",
        w.t(
          noneStated
            ? "groups.later.dates-conditions-not-stated"
            : "groups.later.dates",
        ),
      );
      caveat.dataset.laterCaveat = "";
      box.append(caveat);
    }
    const ev = el("div", "ev");
    ev.dataset.proofCrit = test.criterionId;
    const label = names(test.criterionId, "b", "");
    label.append(": ");
    ev.append(label);
    if (test.verdict === "not_applicable") {
      ev.append(element("span", w.t("groups.pf.no-claim")));
    } else if (test.verdict === "not_yet_in_force") {
      ev.append(laterRow(test, w, noneStated));
    } else {
      if (test.reportDigest !== undefined)
        ev.append(
          element("code", idText(w, test, "reportDigest", test.reportDigest)),
        );
      if (test.contract !== undefined)
        ev.append(
          element("code", modelText(w, test, "contract", test.contract)),
        );
      if (test.judgePinDigest !== undefined)
        ev.append(
          element(
            "code",
            w.t("groups.pf.judge-pin", {
              digest: modelText(w, test, "judgePinDigest", test.judgePinDigest),
            }),
          ),
        );
      if (test.rationale !== undefined) {
        const text = modelText(w, test, "rationale", test.rationale);
        const note = judgeNote(
          test.rationale,
          test.claim?.verdict ?? test.verdict,
          w,
          test,
        );
        // A judge backend's synthesized line reads as words, as in the outcome
        // report's proofs (actionstate#4139).
        // `judgeNote` hands back a line it cannot read as it was sealed.
        const words = note !== text && note !== test.rationale;
        const shown = el(
          "div",
          words ? "" : "sealed",
          words ? note : w.t("groups.pf.rationale", { rationale: text }),
        );
        shown.dataset.rationale = words ? "words" : "sealed";
        // A note that says how sure the judge was; `renderSessionProofs` says
        // once how it was derived.
        if (
          words &&
          note !== w.t("judge.note.mock") &&
          note !== w.t("judge.note.untaken")
        )
          shown.dataset.sureness = "";
        ev.append(shown);
      }
      if (test.reportDigest === undefined)
        ev.append(element("span", w.t("groups.pf.absent")));
    }
    // contract-report/v1 section 2: assurance stays on the claim.
    if (test.claim !== undefined) {
      // The label is said once, above every session (`renderSessionProofs`).
      const [, value, data] = assuranceRow(test.claim, w);
      const assurance = el("div", "asv", value);
      Object.assign(assurance.dataset, data);
      ev.append(assurance);
      const mark = withheldMark(test.claim, w);
      if (mark !== undefined) ev.append(mark);
    }
    box.append(ev);
  }
  return box;
}

// ---------------------------------------------------------------------------
// Proofs for the whole report
// ---------------------------------------------------------------------------

function pinText(model: ComplianceModel, w: Words): string {
  if (model.runInfo.judgePinDigest !== undefined) {
    const digest = modelText(
      w,
      model.runInfo,
      "judgePinDigest",
      model.runInfo.judgePinDigest,
    );
    return model.runInfo.judgePinProducerStated
      ? w.t("groups.pin.producer-stated", { digest })
      : digest;
  }
  if (model.runInfo.pinDiffers) return w.t("groups.pin.differs");
  return (
    pinAbsence(model.runInfo, w) ??
    w.t(model.runInfo.judged ? "groups.pin.not-stated" : "groups.pin.none")
  );
}

/**
 * The proofs drawer's toggle: one `details` that the proof blocks fill, each
 * adding its section to the body, built on first open like every other toggle.
 */
interface ProofsDrawer {
  readonly parts: ((box: HTMLElement) => void)[];
}

function proofsDrawer(host: HTMLElement, w: Words): ProofsDrawer {
  const section = el("section", "rp");
  section.dataset.section = "report-proofs";
  const parts: ((box: HTMLElement) => void)[] = [];
  section.append(
    levelToggle(
      2,
      w.t("groups.rp.toggle"),
      () => {
        const box = el("div", "pf-b");
        for (const part of parts) part(box);
        return box;
      },
      { className: "proofs" },
    ),
  );
  host.append(section);
  return { parts };
}

/** The legends are machinery: they wait in the drawer (#1282). */
function renderProofsLegend(box: HTMLElement, w: Words): void {
  box.append(renderLegend(w));
  box.append(
    el("p", "na", w.t("proofs.terms.case_book")),
    el("p", "na", w.t("proofs.terms.not_applicable")),
  );
}

/** Each session's record ids and digests, named by the session, once, where hashes belong (#594). */
function renderSessionProofs(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const part = el("div", "rp-s");
  part.dataset.section = "session-proofs";
  part.append(el("h3", "", w.t("card.proofs.toggle")));
  // The assurance values' legend, once: it stays on screen with the rows.
  if (model.sessions.some((s) => s.tests.some((t) => t.claim !== undefined)))
    part.append(el("p", "asl", w.t("groups.pf.assurance-legend")));
  const cases = [...model.sessions].sort((a, b) =>
    byCaseNumber(a.conversationId, b.conversationId),
  );
  for (const session of cases) {
    const box = el("div", "sp");
    box.dataset.sessionProofs = session.conversationId;
    box.append(
      el(
        "h5",
        "",
        caseParts(
          session.conversationId,
          w,
          modelRef(session, "conversationId"),
        ).label,
      ),
      sessionProofs(session, model, w),
    );
    part.append(box);
  }
  if (part.querySelector("[data-sureness]") !== null) {
    const derived = el("p", "asl", w.t("groups.pf.sureness-derived"));
    derived.dataset.surenessDerived = "";
    part.append(derived);
  }
  host.append(part);
}

/** Whether every claim judged under `criterionId` was judged on text this copy withholds (case-text-withheld.ts). */
function wordingWithheld(model: ComplianceModel, criterionId: string): boolean {
  const claims = model.sessions.flatMap((s) =>
    s.tests.flatMap((t) =>
      t.criterionId === criterionId && t.claim !== undefined ? [t.claim] : [],
    ),
  );
  return claims.length > 0 && claims.every((c) => caseTextWithheld(c));
}

function renderObligationDetails(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const part = el("div", "rp-s");
  part.dataset.section = "obligation-detail";
  part.append(el("h3", "", w.t("groups.od.h")));
  // Said once, above the first of the producer's italics (#1092). The EU page
  // is always laid out by a pack (#97), so the line is always the pack's.
  part.append(el("p", "na", w.t("groups.od.mapped.pack")));
  // Where every rule's wording is withheld, that is said once here (#1220).
  const allWithheld = model.obligations.every((o) =>
    o.rows.every(
      (r) =>
        r.wording.source !== "sealed" &&
        r.wording.source !== "mixed" &&
        wordingWithheld(model, r.criterionId),
    ),
  );
  if (allWithheld && model.obligations.some((o) => o.rows.length > 0))
    part.append(el("p", "na", w.t("groups.od.wording.withheld-all")));
  for (const obligation of model.obligations) {
    const box = el("div", "obd");
    box.dataset.obligationDetail = obligation.key;
    box.dataset.mapped = String(obligation.mapped);
    const heading = element("h5");
    heading.append(
      ...obligationName(
        w,
        obligation,
        element(
          "span",
          modelText(w, obligation, "article", obligation.article),
        ),
      ),
    );
    box.append(heading);
    if (!obligation.mapped && w.contractText !== "pack")
      box.append(el("p", "na", w.t("groups.od.unmapped")));
    if (obligation.judgedTerms.length > 0) {
      const terms = el("p", "applic", w.t("groups.od.judged-terms"));
      terms.append(
        producerText(
          w,
          sourcedList(
            w,
            obligation.judgedTerms.map((t, i) =>
              modelText(w, obligation.judgedTerms, String(i), t),
            ),
            ", ",
          ),
        ),
      );
      box.append(terms);
    }
    box.append(
      maybeProducer(
        w,
        "p",
        "",
        modelText(w, obligation, "method", obligation.method),
        obligation.mapped,
      ),
    );
    for (const row of obligation.rows) {
      const rowBox = el("div", "ck");
      rowBox.dataset.criterionId = row.criterionId;
      rowBox.dataset.wording = row.wording.source;
      const h = el("div", "h");
      h.append(rowName(w, "span", "", row), tierBadge(row.tier, w));
      rowBox.append(h);
      if (!allWithheld)
        rowBox.append(
          el(
            "div",
            "why",
            row.wording.source === "sealed"
              ? w.t("groups.od.wording.sealed", {
                  text: modelText(w, row.wording, "text", row.wording.text),
                })
              : w.t(
                  row.wording.source === "mixed"
                    ? "groups.od.wording.mixed"
                    : // Every claim of the requirement was judged on text this
                      // copy withholds: its wording is in the withheld
                      // reports (#889).
                      wordingWithheld(model, row.criterionId)
                      ? "groups.od.wording.withheld"
                      : "groups.od.wording.unstated",
                ),
          ),
        );
      const packNote = w.row(row.criterionId, "not_evaluable");
      if (packNote !== undefined)
        rowBox.append(packWord("div", "ev", packNote));
      else if (row.notEvaluableNote !== undefined)
        rowBox.append(
          maybeProducer(
            w,
            "div",
            "ev",
            modelText(w, row, "notEvaluableNote", row.notEvaluableNote),
            true,
          ),
        );
      box.append(rowBox);
    }
    part.append(box);
  }
  host.append(part);
}

function renderQuality(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const part = el("div", "rp-s");
  part.dataset.section = "quality";
  part.append(el("h3", "", w.t("groups.q.h")));
  const protocol = model.qualityProtocol;
  if (protocol === undefined) {
    part.append(el("p", "", w.t("groups.q.none")));
    host.append(part);
    return;
  }
  const line = el("p", "", w.t("groups.q.protocol"));
  line.append(
    protocol.protocol === undefined
      ? w.t("groups.q.unspecified")
      : producerText(w, modelText(w, protocol, "protocol", protocol.protocol)),
  );
  if (protocol.cadence !== undefined)
    line.append(
      ", ",
      producerText(w, modelText(w, protocol, "cadence", protocol.cadence)),
    );
  line.append(w.t("groups.q.tail"));
  part.append(line);
  if (protocol.note !== undefined)
    part.append(
      maybeProducer(
        w,
        "p",
        "na",
        modelText(w, protocol, "note", protocol.note),
        true,
      ),
    );
  host.append(part);
}

function renderWhatRan(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
  datedByCore = false,
): void {
  const part = el("div", "rp-s");
  part.dataset.section = "methodology";
  part.append(el("h3", "", w.t("groups.ran.h")));
  const dl = proofList([
    [
      w.t("groups.ran.contract"),
      (model.runInfo.contract === undefined
        ? undefined
        : modelText(w, model.runInfo, "contract", model.runInfo.contract)) ??
        w.t(
          model.runInfo.contractDiffers
            ? "groups.ran.contract.differs"
            : "groups.ran.contract.none",
        ),
    ],
    [
      w.t("groups.ran.judge-pin"),
      pinText(model, w),
      // A digest with a sentence after it: break the words at spaces.
      model.runInfo.judgePinProducerStated ? { pinStated: "" } : {},
    ],
    [
      w.t("groups.ran.sessions"),
      modelText(w, model, "totalSessions", fmt(model.totalSessions), "number"),
    ],
    ...(model.dating.from === undefined || model.dating.to === undefined
      ? []
      : [
          [
            w.t(
              model.dating.stated === true
                ? "groups.ran.period.selection"
                : model.dating.basis === "judged"
                  ? "groups.ran.period.judged"
                  : "groups.ran.period.conversations",
            ),
            span([model.dating.from, model.dating.to], w, (end, day) =>
              modelText(w, model.dating, end === 0 ? "from" : "to", day),
            ),
            { period: "" },
          ] as [string, string, Record<string, string>],
        ]),
    // When the Result itself was sealed, on every page (#834, u338).
    [
      w.t("groups.ran.sealed"),
      sealedDateOf(model.dating, w) ?? w.t("card.sealed.none"),
      { sealed: "" },
    ] as [string, string, Record<string, string>],
    [
      w.t("card.pf.result-capsule"),
      modelText(w, model, "capsuleId", model.capsuleId),
    ],
    wordingRow(w),
  ]);
  dl.dataset.ran = "true";
  part.append(dl);
  const note = datedByCore
    ? undefined
    : datingStatement(model.dating, model.totalSessions, w);
  if (note !== undefined) {
    const p = el("p", "na", note);
    p.dataset.dateNote = model.dating.basis;
    part.append(p);
  }
  host.append(part);
}

// ---------------------------------------------------------------------------
// The design's blocks (#943): header pins, two reports, tiles, obligation
// cards, the judge blind-checked. Every value is the model's (compliance.ts
// `statements`, `days`, each row's `byTier`), marked with its source (#533);
// a value the Result does not state reads "not stated", never a sample.
// ---------------------------------------------------------------------------

/** A header pin: its label and its value, the value "not stated" when absent. */
function pin(
  w: Words,
  key: string,
  value: string | undefined,
  /** The entry the empty value reads from: the producer-worded one for a fact the producer is the only source of. */
  empty = "groups.eu.not-stated",
): HTMLElement {
  const chip = el("span", "pin");
  chip.dataset.pin = key;
  chip.append(el("span", "pk", w.t(`groups.eu.pin.${key}`)));
  const v = el("span", "pv", value ?? w.t(empty));
  if (value === undefined) v.dataset.notStated = "";
  chip.append(v);
  return chip;
}

/** The short form of a digest or revision a pin shows; the full one is its title. */
const short = (id: string): string =>
  /^[0-9a-f]{16,}$/u.test(id) ? `${id.slice(0, 8)}…` : id;

function renderPins(host: HTMLElement, model: ComplianceModel, w: Words): void {
  const st = model.statements;
  const meta = el("div", "hd-meta");
  const effect = el(
    "span",
    "in-effect",
    w.t("groups.eu.in-effect", {
      date: modelText(w, st, "inEffectOn", st.inEffectOn),
    }),
  );
  effect.dataset.inEffect = st.inEffectOn;
  const deployer = el("div", "deployer");
  // The producer's own `x-deployment` statement, which no sealed record
  // checks (module spec §2): it reads as the producer's, never from a file
  // name, host or signer key (a signer says who sealed, not who deployed).
  deployer.dataset.deployer =
    st.deployer === undefined ? "not-stated" : "producer-stated";
  deployer.append(
    el("span", "pk", w.t("groups.eu.deployer")),
    " ",
    el(
      "span",
      "pv",
      st.deployer === undefined
        ? w.t("groups.eu.not-stated-producer")
        : w.t("groups.eu.statement.stated", {
            value: modelText(w, st, "deployer", st.deployer),
          }),
    ),
  );
  meta.append(deployer, effect);
  host.append(meta);
  const pins = el("div", "pins");
  pins.dataset.section = "pins";
  const suite = st.suite;
  pins.append(
    pin(
      w,
      "evaluation",
      suite === undefined
        ? undefined
        : // The suite is the producer's `x-evaluation-suite` statement, which
          // no sealed record checks: it reads as the producer's, never as a
          // fact (module spec §2, capsule-viewer#1193).
          suite.revision === undefined
          ? w.t("groups.eu.pin.suite.name", {
              name: modelText(w, suite, "name", suite.name),
            })
          : w.t("groups.eu.pin.suite", {
              name: modelText(w, suite, "name", suite.name),
              revision: modelText(
                w,
                suite,
                "revision",
                short(suite.revision),
                "short",
              ),
            }),
    ),
    // The agent's name is the producer's `x-deployment` statement; it is
    // otherwise only inside each case's own bundle, which a page never opens
    // for a case sealed with its payloads withheld (case-nested.ts): not
    // stated here.
    pin(
      w,
      "agent",
      st.agentUnderTest === undefined
        ? undefined
        : w.t("groups.eu.statement.stated", {
            value: modelText(w, st, "agentUnderTest", st.agentUnderTest),
          }),
      "groups.eu.not-stated-producer",
    ),
    pin(
      w,
      "judge",
      st.judgeModel === undefined
        ? undefined
        : st.judgeModelStated === true
          ? w.t("groups.eu.pin.judge.stated", {
              model: modelText(w, st, "judgeModel", st.judgeModel),
            })
          : modelText(w, st, "judgeModel", st.judgeModel),
    ),
    pin(
      w,
      "rubric",
      st.rubricVersion === undefined
        ? undefined
        : w.t("groups.eu.pin.rubric.value", {
            version: modelText(w, st, "rubricVersion", st.rubricVersion),
          }),
    ),
    pin(
      w,
      "adjudication",
      model.qualityProtocol?.protocol === undefined
        ? undefined
        : model.qualityProtocol.cadence === undefined
          ? modelText(
              w,
              model.qualityProtocol,
              "protocol",
              model.qualityProtocol.protocol,
            )
          : w.t("groups.eu.judge.protocol", {
              protocol: modelText(
                w,
                model.qualityProtocol,
                "protocol",
                model.qualityProtocol.protocol,
              ),
              cadence: modelText(
                w,
                model.qualityProtocol,
                "cadence",
                model.qualityProtocol.cadence,
              ),
            }),
    ),
  );
  host.append(pins);
}

/** A comparison count the producer may leave out: its number, else "not stated". */
function countOrNot(
  w: Words,
  c: ComplianceComparison,
  key: "onlyHere" | "onlyThere" | "conversationDiffers",
): string {
  const v = c[key];
  return v === undefined
    ? w.t("groups.eu.not-stated")
    : modelText(w, c, key, fmt(v), "number");
}

/** Block 2: what this report is beside its companion, and the two tiers. */
function renderReports(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const section = el("section", "eu-reports");
  section.dataset.section = "reports";
  section.append(el("p", "kicker", w.t("groups.eu.reports.h")));
  section.append(el("p", "lede", w.t("groups.eu.reports.lede")));
  const c = model.statements.comparison;
  let line: string;
  if (c === undefined) line = w.t("groups.eu.reports.absent");
  else if (c.result === undefined)
    line = w.t("groups.eu.reports.uncompared", {
      pack: modelText(w, c, "companionPack", c.companionPack),
      note:
        c.note === undefined
          ? w.t("groups.eu.not-stated")
          : modelText(w, c, "note", c.note),
    });
  else if (c.sameMembers && c.here === c.inBoth && c.there === c.inBoth)
    line = w.p("groups.eu.reports.same", c.inBoth, {
      n: modelText(w, c, "inBoth", fmt(c.inBoth), "number"),
      pack: modelText(w, c, "companionPack", c.companionPack),
      result: modelText(w, c, "result", short(c.result), "short"),
    });
  else
    line = w.t("groups.eu.reports.differ", {
      pack: modelText(w, c, "companionPack", c.companionPack),
      result: modelText(w, c, "result", short(c.result), "short"),
      both: modelText(w, c, "inBoth", fmt(c.inBoth), "number"),
      here: modelText(w, c, "here", fmt(c.here), "number"),
      there: modelText(w, c, "there", fmt(c.there), "number"),
      only_here: countOrNot(w, c, "onlyHere"),
      only_there: countOrNot(w, c, "onlyThere"),
      differs: countOrNot(w, c, "conversationDiffers"),
    });
  const compared = el("p", "compared", line);
  compared.dataset.comparison =
    c === undefined
      ? "absent"
      : c.result === undefined
        ? "none"
        : c.sameMembers && c.here === c.inBoth && c.there === c.inBoth
          ? "same"
          : "differs";
  section.append(compared);
  const tiers = el("div", "eu-tiers");
  for (const tier of ["recomputed", "judged"] as const) {
    const box = el("div", `eu-tier ${tier}`);
    box.dataset.tierBox = tier;
    const head = el("div", "th");
    head.append(
      tierBadge(tier, w),
      " ",
      el("b", "", w.t(`groups.eu.${tier}.h`)),
    );
    box.append(head, el("p", "", w.t(`groups.eu.${tier}.body`)));
    tiers.append(box);
  }
  section.append(tiers);
  host.append(section);
}

/** Block 3: four tiles, each naming what it counts. */
/** Under the counts: the results with a judgment that differs, each line opening their sessions (#3585). */
function renderJudgmentCounts(
  host: HTMLElement,
  model: ComplianceModel,
  presentation: CompliancePresentation,
  w: Words,
): void {
  // A claim not yet in force is in no count, so in none of these either.
  const claims = model.sessions.flatMap((s) =>
    s.tests.flatMap((t) =>
      t.claim === undefined || t.verdict === "not_yet_in_force"
        ? []
        : [t.claim],
    ),
  );
  differingJudgmentCounts(claims).forEach((count, i) => {
    const held = new Set(count.claims);
    const ids = model.sessions
      .filter((s) =>
        s.tests.some((t) => t.claim !== undefined && held.has(t.claim)),
      )
      .map((s) => s.conversationId);
    const details = levelToggle(
      1,
      count.line,
      () => renderSessionList(ids, model, presentation, w),
      { className: "line" },
    );
    details.dataset.drill = `other-judgments-${i}`;
    listsCases(details, ids);
    host.append(details);
  });
}

function renderEuTiles(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
  hasCalibration = false,
): void {
  const tiles = el("div", "eu-tiles");
  tiles.dataset.section = "tiles";
  const tile = (key: string, value: string, label: string): void => {
    const t = el("div", "eu-tile");
    t.dataset.tile = key;
    t.append(el("div", "v", value), el("div", "k", label));
    tiles.append(t);
  };
  tile(
    "sessions",
    modelText(w, model, "totalSessions", fmt(model.totalSessions), "number"),
    w.t("groups.eu.tile.sessions"),
  );
  const r = model.statements.regrades;
  const agreement = agreementTile(r, w, hasCalibration);
  tile("agreement", agreement.value, agreement.label);
  const n = model.statements.bundleRecords;
  tile(
    "records",
    n === undefined
      ? w.t("groups.eu.not-stated")
      : modelText(w, model.statements, "bundleRecords", fmt(n), "number"),
    w.t("groups.eu.tile.records"),
  );
  host.append(tiles);
}

/**
 * The agreement tile's value and label: k of n only over pairs read met or not met on
 * both sides; otherwise the state in its own words. Re-grades awaiting their
 * summary are "not counted yet", never "none"; a rated week whose re-grades
 * were all read and none compares is final, "no comparable pair" (#1005);
 * one with a re-grade withheld or unreadable here, a stated pair refused, a
 * calibration claim whose re-grades the page cannot count, or a state this
 * page does not know, is "not stated", never a final zero.
 */
function agreementTile(
  r: ComplianceRegrades | undefined,
  w: Words,
  hasCalibration = false,
): { value: string; label: string } {
  const label = w.t("groups.eu.tile.agreement");
  // Who rated, and against what: a mock judge's verdicts are placeholders (#1353).
  const named = (text: string): string => {
    let out = text;
    // Only the pairs that make the figure name its rater and its judge; with
    // none compared, the page's own judge is what a later figure is against.
    const compared = (r?.pairs ?? []).filter((p) => p.uncompared === undefined);
    const raters = new Set(
      compared.flatMap((p) => (p.rater === undefined ? [] : [p.rater])),
    );
    for (const rater of compared.length === 0 ? (w.blindRaters ?? []) : raters)
      out = w.t("groups.eu.tile.agreement.rater", { label: out, rater });
    const placeholder = compared.filter(
      (p) => p.judgePin !== undefined && w.mockPins?.has(p.judgePin),
    ).length;
    if (compared.length === 0)
      return (w.mockPins?.size ?? 0) > 0
        ? w.t("groups.eu.tile.agreement.mock", { label: out })
        : out;
    if (placeholder === 0) return out;
    return w.t(
      placeholder === compared.length
        ? "groups.eu.tile.agreement.mock"
        : "groups.eu.tile.agreement.mock.some",
      { label: out },
    );
  };
  // The producer's own statement: the tile's label says so, so its value stays
  // short (#1267).
  const stated = (value: string): { value: string; label: string } => ({
    value,
    label: named(w.t("groups.eu.tile.agreement.stated", { label })),
  });
  const plain = (value: string): { value: string; label: string } => ({
    value,
    label: named(label),
  });
  // No re-grade statement, but the blind-check tables below carry per-clause counts: the page cannot add them into one
  // figure, which is not the same as the report saying nothing (review round 2).
  if (r === undefined)
    return plain(
      w.t(
        hasCalibration
          ? "groups.eu.tile.agreement.unread"
          : "groups.eu.not-stated",
      ),
    );
  if (r.compared > 0) {
    const vars = {
      k: modelText(w, r, "agreed", fmt(r.agreed), "number"),
      n: modelText(w, r, "compared", fmt(r.compared), "number"),
    };
    // A compared pair whose link to its report is the producer's (a case
    // set: `checked: false`) makes the count the producer's statement too
    // (module spec §2, capsule-viewer#1193).
    return r.pairs.some((p) => p.uncompared === undefined && !p.checked)
      ? stated(w.t("groups.eu.tile.agreement.value.stated", vars))
      : plain(w.t("groups.eu.tile.agreement.value", vars));
  }
  if (r.state === "none" || r.state === "sampled_none_rated")
    return stated(w.t("groups.eu.tile.agreement.none"));
  if (r.state === "rated_awaiting_summary")
    return stated(w.t("groups.eu.tile.agreement.uncounted"));
  if (
    r.state === "rated" &&
    r.refused === 0 &&
    r.sealedRatings !== undefined &&
    r.pairs.length > 0 &&
    r.pairs.every(
      (p) => p.uncompared !== "withheld" && p.uncompared !== "unreadable",
    )
  )
    return plain(w.t("groups.eu.tile.agreement.uncompared"));
  // Re-grades are present but this page cannot count them as one figure (one is withheld or unreadable here, a stated
  // pair is refused, or the state is unknown): the blind-check tables below still give each clause's own count, so the
  // tile says it is not counted here, never that the page states nothing (#1454 F2).
  return plain(w.t("groups.eu.tile.agreement.unread"));
}

/** The id of an obligation's first heading in the tests table, where its card's drill lands. */
const obligationAnchor = (key: string): string =>
  `eu-ob-${key.replace(/[^A-Za-z0-9_-]/gu, "_")}`;

/** An obligation drawn as a card: mapped, in force, and decided (met or not met) in at least one session. */
export function isCardObligation(o: ObligationModel): boolean {
  return (
    o.mapped &&
    o.applicability.status === "in_force" &&
    o.rows.some((r) => r.metCount + r.notMetCount > 0)
  );
}

/** An in-force obligation no session decided, though some have its tests: listed under the cards, never dropped. */
function isUndecidedInForce(o: ObligationModel): boolean {
  return (
    o.mapped &&
    o.applicability.status === "in_force" &&
    !isCardObligation(o) &&
    o.rows.some((r) => r.byTier.some((t) => t.notEvaluable > 0))
  );
}

function tierRow(
  host: HTMLElement,
  row: ObligationRowModel,
  t: ObligationRowModel["byTier"][number],
  w: Words,
): void {
  const box = el(
    "div",
    `eu-row ${t.tier === "judged" || t.tier === "recomputed" ? t.tier : "unstated"}`,
  );
  box.dataset.criterion = row.criterionId;
  box.dataset.tier = t.tier;
  const head = el("div", "rh");
  head.append(tierBadge(t.tier, w), " ", rowName(w, "b", "", row));
  const rule = el("span", "rule");
  rule.append(
    row.ruleId === undefined
      ? w.t("groups.eu.row.rule", { id: w.t("groups.eu.not-stated") })
      : producerText(
          w,
          w.t("groups.eu.row.rule", {
            id: modelText(w, row, "ruleId", row.ruleId),
          }),
        ),
  );
  head.append(" ", rule);
  box.append(head);
  if (row.desc !== undefined)
    box.append(
      maybeProducer(w, "p", "desc", modelText(w, row, "desc", row.desc), true),
    );
  const n = t.met + t.notMet + t.notEvaluable;
  let counts = w.t("groups.eu.row.counts", {
    met: modelText(w, t, "met", fmt(t.met), "number"),
    n: modelDerived(
      w,
      "sum",
      [
        [t, "met"],
        [t, "notMet"],
        [t, "notEvaluable"],
      ],
      fmt(n),
    ),
    not_met: modelText(w, t, "notMet", fmt(t.notMet), "number"),
    undecided: modelText(w, t, "notEvaluable", fmt(t.notEvaluable), "number"),
  });
  if (t.outOfScope > 0)
    counts += w.t("groups.eu.row.out-of-scope", {
      n: modelText(w, t, "outOfScope", fmt(t.outOfScope), "number"),
    });
  if (t.notYetInForce > 0)
    counts += w.t("groups.eu.row.later", {
      n: modelText(w, t, "notYetInForce", fmt(t.notYetInForce), "number"),
    });
  if (t.unverified > 0)
    counts += w.t("groups.eu.row.unverified", {
      n: modelText(w, t, "unverified", fmt(t.unverified), "number"),
    });
  const line = el("p", "counts", counts);
  line.dataset.met = String(t.met);
  line.dataset.notMet = String(t.notMet);
  line.dataset.notEvaluable = String(t.notEvaluable);
  box.append(line);
  if (
    t.tier === "recomputed" &&
    t.notEvaluable > 0 &&
    row.notEvaluableNote !== undefined
  )
    box.append(
      maybeProducer(
        w,
        "p",
        "na-note",
        modelText(w, row, "notEvaluableNote", row.notEvaluableNote),
        true,
      ),
    );
  host.append(box);
}

/**
 * Block 4's head, drawn at the top of By obligation (capsule-viewer#801): its
 * heading and lede, and the in-force obligations no session decided, so none
 * is dropped (#943). Undefined when there is no card and no such obligation.
 */
/** The sealed evaluations, in the By obligation view's head: "360 requirement evaluations sealed". */
function evaluationsLine(model: ComplianceModel, w: Words): HTMLElement {
  const line = el("p", "eu-evaluations");
  line.dataset.evaluations = "";
  line.append(
    modelText(w, model, "evaluations", fmt(model.evaluations), "number"),
    " ",
    w.t(
      model.laterEvaluations &&
        w.entries["groups.eu.tile.evaluations"] ===
          DEFAULT_PACKS.groups.entries["groups.eu.tile.evaluations"]
        ? "groups.eu.tile.evaluations.with-later"
        : "groups.eu.tile.evaluations",
    ),
  );
  return line;
}

function obligationCardsHead(
  model: ComplianceModel,
  w: Words,
): HTMLElement | undefined {
  const cards = model.obligations.filter(isCardObligation);
  const undecided = model.obligations.filter(isUndecidedInForce);
  const wrap = el("div", "eu-cards");
  wrap.dataset.section = "obligation-cards";
  // Every obligation still to come into force: no cards, but the sealed
  // evaluations are still a figure of the report, so the line stays.
  if (cards.length === 0 && undecided.length === 0) {
    wrap.append(evaluationsLine(model, w));
    return wrap;
  }
  wrap.append(
    el("h2", "", w.t("groups.eu.cards.h")),
    el(
      "p",
      "lede",
      w.t(
        model.statements.inEffectStated
          ? "groups.eu.cards.lede.stated"
          : "groups.eu.cards.lede",
        {
          date: modelText(
            w,
            model.statements,
            "inEffectOn",
            model.statements.inEffectOn,
          ),
        },
      ),
    ),
    // The tiles count sessions, like the headline sentence; the count of
    // evaluations is a figure of the requirements, so it sits here (#1282).
    evaluationsLine(model, w),
  );
  if (undecided.length > 0) {
    const box = el("div", "eu-undecided");
    box.dataset.undecidedObligations = String(undecided.length);
    box.append(el("p", "eu-k", w.t("groups.eu.undecided.h")));
    const list = el("ul", "");
    for (const o of undecided) {
      const li = el("li", "");
      li.dataset.obligation = o.key;
      const a = el("a", "");
      a.setAttribute("href", `#${obligationAnchor(o.key)}`);
      a.append(
        producerText(w, modelText(w, o, "article", o.article)),
        " ",
        maybeProducer(w, "span", "", modelText(w, o, "title", o.title), true),
      );
      li.append(
        a,
        w.t("groups.eu.undecided.count", {
          n: modelDerived(
            w,
            `obne:${o.key}`,
            [[model.sessions]],
            fmt(obligationSessionCounts(model.sessions, o).notEvaluable),
          ),
        }),
      );
      list.append(li);
    }
    box.append(list);
    wrap.append(box);
  }
  return wrap;
}

/**
 * The EU page's permanent obligation block (#2421), at the head of its Rules
 * section: the cards' heading, the obligations no session decided, and the
 * card of each decided, in-force obligation, once each, in the model's order.
 */
function obligationBlock(
  model: ComplianceModel,
  w: Words,
): HTMLElement | undefined {
  const head = obligationCardsHead(model, w);
  if (head === undefined) return undefined;
  for (const o of model.obligations)
    if (isCardObligation(o)) head.append(obligationCard(o, model, w));
  return head;
}

/** Block 4: the card of one decided, in-force obligation (`isCardObligation`). */
function obligationCard(
  o: ObligationModel,
  model: ComplianceModel,
  w: Words,
): HTMLElement {
  const regrades = model.statements.regrades;
  const card = el("article", "eu-card");
  card.dataset.obligation = o.key;
  const top = el("div", "ct");
  const art = el("span", "art");
  // An article with a long aside ("..., not an obligation of ...") takes the
  // header's whole first row instead of wrapping in the narrow slot.
  if (shortLabel(o.article) !== o.article && o.article.length > 32) {
    art.classList.add("wide");
    top.classList.add("wa");
  }
  art.append(producerText(w, modelText(w, o, "article", o.article)));
  const title = el("div", "ctt");
  // The pack's own `group.<segment>.title` heads the card where it sets one,
  // as it heads the obligation everywhere else (`obligationName`).
  const packTitle = w.group(o.key);
  title.append(
    packTitle !== undefined
      ? packWord("h3", "", packTitle)
      : maybeProducer(w, "h3", "", modelText(w, o, "title", o.title), true),
    maybeProducer(w, "p", "plain", modelText(w, o, "plain", o.plain), true),
  );
  const badge = el("span", "applies");
  badge.dataset.applies = o.applicability.status;
  const note = producerText(
    w,
    modelText(w, o.applicability, "note", o.applicability.note),
  );
  if (w.contractText !== "pack") badge.append(note);
  else badge.textContent = w.t("groups.eu.applies.in-force");
  top.append(art, title, badge);
  card.append(top);
  if (
    w.contractText === "pack" &&
    w.packTexts?.has(o.applicability.note) === true
  ) {
    const conditions = el("p", "applic");
    conditions.append(note);
    title.append(conditions);
  }
  const body = el("div", "cb");
  if (o.judgedTerms.length > 0) {
    const terms = el("div", "terms");
    terms.append(el("span", "eu-k", w.t("groups.eu.terms")));
    o.judgedTerms.forEach((term, i) => {
      const chip = el("span", "term");
      chip.append(
        producerText(w, modelText(w, o.judgedTerms, String(i), term)),
      );
      terms.append(chip);
    });
    body.append(terms);
  }
  const method = el("div", "method");
  method.append(el("div", "eu-k", w.t("groups.eu.method")));
  method.append(
    maybeProducer(w, "p", "", modelText(w, o, "method", o.method), true),
  );
  body.append(method);
  const tiers = new Set<string>();
  for (const row of o.rows)
    for (const t of row.byTier) {
      tiers.add(t.tier);
      tierRow(body, row, t, w);
    }
  if (tiers.has("recomputed") && tiers.has("judged"))
    body.append(el("p", "blend", w.t("groups.eu.both-tiers")));
  if (tiers.has("judged")) {
    const pairs =
      regrades?.pairs.filter((p) => p.obligationKey === o.key) ?? [];
    const compared = pairs.filter(
      (p) =>
        (p.judge === "met" || p.judge === "not_met") &&
        (p.person === "met" || p.person === "not_met"),
    );
    // No number unless pairs compare: a stated pair that cannot be read
    // here, or re-grades awaiting their summary, are never "none".
    const calState =
      compared.length > 0
        ? "pairs"
        : regrades === undefined
          ? "unstated"
          : pairs.length > 0
            ? "uncompared"
            : regrades.refusedKeys.includes(o.key)
              ? "refused"
              : regrades.state === "rated_awaiting_summary"
                ? "awaiting"
                : regrades.state === "none" ||
                    regrades.state === "sampled_none_rated"
                  ? "none"
                  : // A rated week whose pairs name none of these rows: the
                    // producer says `rated` when any pair exists
                    // (evidencebook-skills run_case_set.py, human_regrades),
                    // so this says no pair, never that the sample drew none
                    // of them or that none is in the window (#1011).
                    regrades.state === "rated"
                    ? "unpaired"
                    : "unstated";
    const cal = el(
      "p",
      "cal",
      (calState !== "pairs"
        ? w.t(`groups.eu.cal.${calState}`)
        : // Three figures, each its own count and never one "N of M"
          // (Sherlock2, capsule-viewer#993 twin round, u672): every
          // re-grade of these rows (a row may carry more than one rating,
          // so never a count of rows), the comparable pairs, and those that
          // agree (#1020). Each count picks its own singular or plural.
          // A compared pair linked to its report only by the producer (a
          // case set) makes the agreement the producer's (#1193).
          w.p(
            compared.some((p) => !p.checked)
              ? "groups.eu.cal.pairs.stated"
              : "groups.eu.cal.pairs",
            pairs.length,
            {
              n: modelDerived(
                w,
                `pairsregraded:${o.key}`,
                [[regrades!, "pairs"]],
                fmt(pairs.length),
              ),
              comparable: w.p("groups.eu.cal.comparable", compared.length, {
                c: modelDerived(
                  w,
                  `pairscompared:${o.key}`,
                  [[regrades!, "pairs"]],
                  fmt(compared.length),
                ),
              }),
              k: modelDerived(
                w,
                `pairsagreed:${o.key}`,
                [[regrades!, "pairs"]],
                fmt(compared.filter((p) => p.judge === p.person).length),
              ),
            },
          )) + w.t("groups.eu.cal.tail"),
    );
    cal.dataset.calibration = calState;
    body.append(cal);
  }
  const drill = el("a", "drill", w.t("groups.eu.drill"));
  drill.dataset.drillObligation = o.key;
  drill.setAttribute("href", `#${obligationAnchor(o.key)}`);
  // The link lands on the obligation's heading in the tests below, each
  // test's sessions one click from there.
  body.append(drill);
  card.append(body);
  return card;
}

/** Block 5: the judge, blind-checked, from the Result's `x-human-regrades`. */
function renderJudgeChecked(
  host: HTMLElement,
  model: ComplianceModel,
  w: Words,
): void {
  const section = el("section", "eu-judge");
  section.dataset.section = "human-checks";
  section.append(el("h2", "", w.t("groups.eu.judge.h")));
  const q = model.qualityProtocol;
  section.append(
    el(
      "p",
      "lede",
      w.t("groups.eu.judge.lede", {
        protocol:
          q?.protocol === undefined
            ? w.t("groups.eu.not-stated")
            : q.cadence === undefined
              ? modelText(w, q, "protocol", q.protocol)
              : w.t("groups.eu.judge.protocol", {
                  protocol: modelText(w, q, "protocol", q.protocol),
                  cadence: modelText(w, q, "cadence", q.cadence),
                }),
      }),
    ),
  );
  const r = model.statements.regrades;
  if (r === undefined) {
    const p = el("p", "", w.t("groups.eu.judge.empty"));
    p.dataset.regrades = "absent";
    section.append(p);
    host.append(section);
    return;
  }
  // The counts kept apart, each with what it counts (#969 items 1-2): the
  // calendar's adjudication records, a fourth, are said under the calendar
  // (decorateCalendar), which is placed after this section is drawn.
  // A compared pair linked to its report only by the producer (a case set)
  // makes every count of compared pairs the producer's (#1193).
  const stated = r.pairs.some((p) => p.uncompared === undefined && !p.checked);
  const counts = el("dl", "eu-regrade-counts");
  counts.dataset.regradeCounts = "";
  for (const [key, field, n] of [
    ["claims", "calibrationClaims", r.calibrationClaims],
    ["ratings", "sealedRatings", r.sealedRatings],
    ["pairs", "compared", r.compared],
  ] as const) {
    const row = el("div", "");
    row.dataset.regradeCount = key;
    row.append(
      el(
        "dt",
        "",
        w.t(
          key === "pairs" && stated
            ? "groups.eu.judge.count.pairs.stated"
            : `groups.eu.judge.count.${key}`,
        ),
      ),
      el(
        "dd",
        "",
        n === undefined
          ? w.t("groups.eu.not-stated")
          : modelText(w, r, field, fmt(n), "number"),
      ),
    );
    counts.append(row);
  }
  section.append(counts);
  // A count the page cannot make says why on the same page, each cause in
  // its own words (R13, withheld shown as withheld; twin-4a and Sherlock2 on
  // #1010): a cited summary this page cannot read, or a claim citing more
  // than one. A refused pair has its own line below.
  if (r.sealedUnknown !== undefined) {
    const why = el(
      "p",
      "na",
      w.t(
        r.sealedUnknown === "ambiguous"
          ? "front.cal.ambiguous"
          : "front.cal.unread",
      ),
    );
    why.dataset.summaryUnknown = r.sealedUnknown;
    section.append(why);
  }
  if (r.compared > 0) {
    const cell = (judge: string, person: string): number =>
      r.pairs.filter((p) => p.judge === judge && p.person === person).length;
    // A table, so each count reads with its judge column and person row.
    const grid = el("table", "matrix");
    grid.dataset.matrix = "";
    if (stated)
      grid.append(el("caption", "na", w.t("groups.eu.judge.matrix.stated")));
    const head = el("tr", "");
    head.append(el("td", "mh"));
    for (const key of [
      "groups.eu.judge.judge-met",
      "groups.eu.judge.judge-not-met",
    ]) {
      const th = el("th", "mh", w.t(key));
      th.setAttribute("scope", "col");
      head.append(th);
    }
    const thead = el("thead", "");
    thead.append(head);
    const tbody = el("tbody", "");
    for (const person of ["met", "not_met"] as const) {
      const tr = el("tr", "");
      const th = el(
        "th",
        "mh row",
        w.t(
          person === "met"
            ? "groups.eu.judge.person-met"
            : "groups.eu.judge.person-not-met",
        ),
      );
      th.setAttribute("scope", "row");
      tr.append(th);
      for (const judge of ["met", "not_met"] as const) {
        const n = cell(judge, person);
        const box = el("td", `mc ${judge === person ? "agree" : "differ"}`);
        box.dataset.judge = judge;
        box.dataset.person = person;
        box.append(
          el(
            "b",
            "",
            modelDerived(w, `pairs:${judge}:${person}`, [[r, "pairs"]], fmt(n)),
          ),
          el(
            "span",
            "",
            w.t(
              judge === person
                ? "groups.eu.judge.agreed"
                : judge === "not_met"
                  ? "groups.eu.judge.stricter"
                  : "groups.eu.judge.lenient",
            ),
          ),
        );
        tr.append(box);
      }
      tbody.append(tr);
    }
    grid.append(thead, tbody);
    section.append(grid);
    const agreement = el(
      "p",
      "",
      w.t(
        stated ? "groups.eu.judge.summary.stated" : "groups.eu.judge.summary",
        {
          k: modelText(w, r, "agreed", fmt(r.agreed), "number"),
          n: modelText(w, r, "compared", fmt(r.compared), "number"),
        },
      ),
    );
    agreement.dataset.agreement = "";
    section.append(agreement);
  }
  if (r.pairs.some((p) => !p.checked)) {
    const stated = el("p", "na", w.t("groups.eu.judge.stated"));
    stated.dataset.pairsStated = "";
    section.append(stated);
  }
  // A pair drawn but not comparable is a blind check's re-grade, said by
  // the one reason it is not compared (compliance.ts `RegradePair`), so
  // each count says what it holds (#969 R3-3); a refused pair is a
  // statement that did not check, said apart.
  const unread = r.pairs.length - r.compared;
  if (unread > 0) {
    const why = el("div", "na");
    why.dataset.uncompared = String(unread);
    why.append(
      el(
        "p",
        "",
        w.p("groups.eu.judge.unread", unread, {
          n: modelDerived(w, "pairsunread", [[r]], fmt(unread)),
        }),
      ),
    );
    const list = el("ul", "");
    for (const reason of REGRADE_REASONS) {
      const n = r.pairs.filter((p) => p.uncompared === reason).length;
      if (n === 0) continue;
      const li = el(
        "li",
        "",
        w.t(`groups.eu.judge.reason.${reason}`, {
          n: modelDerived(w, `pairs:${reason}`, [[r, "pairs"]], fmt(n)),
        }),
      );
      li.dataset.reason = reason;
      li.dataset.count = String(n);
      list.append(li);
    }
    why.append(list);
    section.append(why);
  }
  if (r.refused > 0) {
    const refused = el(
      "p",
      "na",
      w.p("groups.eu.judge.refused", r.refused, {
        n: modelText(w, r, "refused", fmt(r.refused), "number"),
      }),
    );
    refused.dataset.pairsRefused = String(r.refused);
    section.append(refused);
  }
  // The producer's note for a rated statement ("Each pair is a judged claim
  // and a person's blind re-grade ...") is not printed: the counts above say
  // what a pair is, in the pack's words, and it would call the rater a person
  // (#993, #969 R3-3). Its notes for the other states still say the state.
  if (r.note !== undefined && r.state !== "rated") {
    // Quoted: the sealed record's own words, which the tile above summarises,
    // not a second line from the page (#1352).
    const note = el("p", "na");
    const quoted = element("q");
    quoted.append(producerText(w, modelText(w, r, "note", r.note)));
    note.append(quoted);
    note.dataset.regrades = r.state;
    section.append(note);
  } else if (r.pairs.length === 0 && r.refused === 0) {
    const p = el("p", "", w.t("groups.eu.judge.empty"));
    p.dataset.regrades = r.state;
    section.append(p);
  }
  host.append(section);
}

/** One obligation's counts on a day, in words, its zero counts left out: the day's list under the grid, and what the grid's short mark stands for. */
function daySentence(
  o: ObligationModel,
  n: ReturnType<typeof obligationSessionCounts>,
  model: ComplianceModel,
  w: Words,
): string {
  const counts = (
    [
      ["met", "met", n.met],
      ["not_met", "not_met", n.notMet],
      ["unverified", "unverified", n.unverified],
      ["not_evaluable", "not_evaluable", n.notEvaluable],
      ["out_of_scope", "out_of_scope", n.outOfScope],
    ] as const
  )
    .filter(([, , v]) => v > 0)
    .map(([key, verdict, v]) =>
      w.t(`groups.eu.day.${key}`, {
        n: modelDerived(
          w,
          `daymark:${o.key}:${verdict}`,
          [[model.sessions]],
          fmt(v),
        ),
      }),
    );
  return `${w.t("groups.eu.day.title", {
    article: modelText(w, o, "article", o.article),
  })} ${counts.join(" · ")}`;
}

/**
 * An obligation's article without its aside, for a tile: cut at the first
 * ", " that does not open another enumerated reference, or at a bracketed
 * word ("Airline rules (policy.md)", "... (inserted by ...)"). Enumerated
 * references stay: "Art 50(1), (5)", "Art 15(1), 15(4)",
 * "Art 5(1)(ba), (bb), (1a), (1b)".
 */
/** Whether an obligation is not evaluable in every one of a day's sessions (a session with no claim for it is not). */
export const undecidedAllDay = (
  n: ReturnType<typeof obligationSessionCounts>,
  sessions: number,
): boolean => sessions > 0 && n.notEvaluable === sessions;

export const SHORT_LABEL_CUT = /, (?![(\d])| \((?=[A-Za-z]{3})/u;
export const shortLabel = (article: string): string =>
  article.split(SHORT_LABEL_CUT)[0]!.trim();

/** One card obligation's short mark in a calendar day tile: its key, then its non-zero counts by colour. The day's list says the same in words, so the mark is hidden from a screen reader. */
function dayMark(
  o: ObligationModel,
  n: ReturnType<typeof obligationSessionCounts>,
  model: ComplianceModel,
  w: Words,
): HTMLElement {
  const mark = el("span", "dm");
  mark.setAttribute("aria-hidden", "true");
  mark.dataset.obligation = o.key;
  mark.dataset.met = String(n.met);
  mark.dataset.notMet = String(n.notMet);
  mark.dataset.unverified = String(n.unverified);
  mark.dataset.notEvaluable = String(n.notEvaluable);
  // A short readable name (Sherlock2, #953): the article up to its first
  // comma or bracketed aside, never the pack's key; the day's list and the
  // tooltip say it whole.
  const label = el(
    "b",
    "",
    modelText(w, o, "article", shortLabel(o.article), "shortlabel"),
  );
  label.title = o.article;
  mark.append(label);
  // Each count carries its own symbol (✓ ✗ ? – ○), so the verdicts are told
  // apart without colour (asg-tester, #953); the legend explains them.
  for (const [cls, verdict, v] of [
    ["m", "met", n.met],
    ["x", "not_met", n.notMet],
    ["v", "unverified", n.unverified],
    ["u", "not_evaluable", n.notEvaluable],
    ["o", "out_of_scope", n.outOfScope],
  ] as const)
    if (v > 0)
      mark.append(
        " ",
        el(
          "i",
          cls,
          w.t(`groups.eu.dm.${verdict}`, {
            n: modelDerived(
              w,
              `daymark:${o.key}:${verdict}`,
              [[model.sessions]],
              fmt(v),
            ),
          }),
        ),
      );
  return mark;
}

/** Whether the Result states any re-grade pair, drawn or refused (x-human-regrades). */
export const statesRegrades = (r: ComplianceRegrades | undefined): boolean =>
  r !== undefined && (r.pairs.length > 0 || r.refused > 0);

/** A calendar lane's id by its checked role, else undefined. */
const laneId = (
  view: CheckedCalendar | undefined,
  role: "activity" | "adjudication",
): string | undefined => view?.lanes.find((l) => l.role === role)?.id;

/**
 * Block 6 (#943): on each calendar day, each in-force obligation's sessions
 * that day, by verdict: a short mark per card obligation in the day's tile,
 * and the day's list in words under its section heading, the obligations no
 * session decided included. The day's sessions are the cases the calendar's
 * activity lane (by its checked role, `calendarOf`) cites: each a sealed
 * `case` record, which `caseOf` (the core's verified read) maps to the case
 * id the Result's claims carry before `::`. Each calendar is decorated on
 * its own.
 */
function decorateCalendar(
  slot: HTMLElement,
  model: ComplianceModel,
  w: Words,
  caseOf: ReadonlyMap<string, string>,
): void {
  const cards = model.obligations.filter(isCardObligation);
  const calibrationClaims = model.calibrationClaims;
  // Every in-force obligation, card or not: a day lists each one that has
  // a session that day, whatever its verdicts.
  const listed = model.obligations.filter(
    (o) => o.mapped && o.applicability.status === "in_force",
  );
  for (const figure of slot.querySelectorAll<HTMLElement>("figure.cv-view")) {
    const view = calendarOf(figure);
    if (view === undefined) continue;
    const activity = laneId(view, "activity");
    for (const section of figure.querySelectorAll<HTMLElement>(
      "section[data-day-section]",
    )) {
      const day = section.dataset.daySection!;
      const cell =
        [...figure.querySelectorAll<HTMLElement>("td.cv-day")].find(
          (td) => td.dataset.day === day,
        ) ?? null;
      const lane = [
        ...section.querySelectorAll<HTMLElement>("[data-lane]"),
      ].find((n) => n.dataset.lane === activity);
      const cites = [
        ...(lane?.querySelectorAll<HTMLElement>("[data-cites]") ?? []),
      ].flatMap((n) => n.dataset.cites?.split(" ") ?? []);
      const cases = new Set(cites.flatMap((id) => caseOf.get(id) ?? []));
      const sessions = model.sessions.filter((s) =>
        cases.has(s.conversationId),
      );
      if (sessions.length === 0) continue;
      const marks = el("div", "eu-dm");
      marks.dataset.euDay = day;
      const list = el("ul", "");
      // Obligations not evaluable in every session that day share one line
      // (Sherlock2, #953), as the cards block lists them under "Also in force".
      const folded: ObligationModel[] = [];
      for (const o of listed) {
        const n = obligationSessionCounts(sessions, o);
        const total =
          n.met + n.notMet + n.unverified + n.notEvaluable + n.outOfScope;
        if (total === 0) continue;
        if (cards.includes(o)) marks.append(dayMark(o, n, model, w));
        if (undecidedAllDay(n, sessions.length)) {
          folded.push(o);
          continue;
        }
        const li = el("li", "", daySentence(o, n, model, w));
        li.dataset.obligation = o.key;
        list.append(li);
      }
      if (folded.length > 0) {
        const li = el(
          "li",
          "",
          `${w.t("groups.eu.day.undecided")} ${folded.map((o) => modelText(w, o, "article", o.article)).join("; ")}`,
        );
        li.dataset.undecidedObligations = folded.map((o) => o.key).join(" ");
        list.append(li);
      }
      // Drawn after the card's own marks were expanded (contract-report.ts).
      if (cell !== null && marks.childElementCount > 0)
        cell.append(expandMarksIn(marks));
      if (list.childElementCount > 0) {
        const box = el("div", "eu-day-obs");
        box.dataset.euDayObligations = day;
        box.append(el("p", "cv-k", w.t("groups.eu.day.h")), list);
        section.querySelector("h3")?.after(expandMarksIn(box));
      }
    }
    if (cards.length > 0) {
      const legend = el("p", "cv-k eu-legend", w.t("groups.eu.day.legend"));
      figure.append(expandMarksIn(legend));
    }
    const adjudication = view.lanes.find((l) => l.role === "adjudication");
    const counted =
      adjudication?.chart.groups.some((g) => (g.value ?? 0) > 0) ?? false;
    const r = model.statements.regrades;
    // The calendar's adjudication records are a third count beside the
    // sealed re-grades and the comparable pairs (#969 item 1, #1004): the
    // producer records only a comparable pair rated inside the calendar's
    // dates (evidencebook-skills run_case_set.py adjudication_rows), so this
    // calendar's own count, as its header prints it, is said with the two
    // others. No adjudication lane, no line: never a zero it did not count.
    if (
      adjudication !== undefined &&
      r !== undefined &&
      r.sealedRatings !== undefined &&
      r.sealedRatings > 0
    ) {
      const note = el(
        "p",
        "cv-k eu-adj-note",
        w.t("groups.eu.cal.adj-note", {
          records: fmt(adjudication.chart.population),
        }),
      );
      note.dataset.adjudicationRecords = String(adjudication.chart.population);
      figure.append(expandMarksIn(note));
    }
    // "Blind check: none sealed" (#993): only for a Result with no blind
    // check at all, no calibration claim, no stated re-grade and no counted
    // adjudication. One whose check the page cannot place (a summary it
    // cannot read, re-grades awaiting their summary) is not said to have
    // none. A case-set calendar's Week column already says each week's
    // sealed blind checks (#963, Sherlock2's section 7 rulings), so the line
    // is not drawn beside it.
    if (
      !counted &&
      !statesRegrades(r) &&
      (r === undefined ||
        r.state === "none" ||
        r.state === "sampled_none_rated") &&
      calibrationClaims === 0 &&
      figure.querySelector("th.cv-wk") === null
    ) {
      const week = el("p", "cv-k eu-week", w.t("groups.eu.week"));
      week.dataset.weeklyHumanCheck = "not-stated";
      figure.append(expandMarksIn(week));
    }
  }
}

// ---------------------------------------------------------------------------
// Assembly
// ---------------------------------------------------------------------------

/**
 * What the card reads beside the Result root (compliance.ts `ComplianceGiven`,
 * #943): the Result document, the bundle's records count, and the judge pin,
 * one only when the cited reports (or, where withheld, the Result's own
 * `x-judge-pin`) name exactly one, its model recomputed (`tallyJudges`).
 */
export async function complianceGiven(
  result: ResultRoot,
  bundle: unknown,
  resultDoc: unknown,
): Promise<ComplianceGiven> {
  registerStatedJudgePins(result, resultDoc);
  const tally = await tallyJudges(
    result.records,
    result.claims.filter((c) => c.type !== "calibration"),
  );
  const one = tally.pins.length === 1 ? tally.pins[0]! : undefined;
  // The header sets the name as a plain value, without the quote marks the provenance lines put round it (#1454).
  const judgeModel = one?.modelName;
  // A model that rests, even in part, on the producer's own `x-judge-pin`
  // reads as the producer's statement (module spec §2, #1193).
  const judgeModelStated =
    judgeModel !== undefined && (one?.producerStated ?? 0) > 0;
  const records = (bundle as { records?: unknown } | null)?.records;
  return {
    document: resultDoc,
    ...(Array.isArray(records) ? { bundleRecords: records.length } : {}),
    ...(judgeModel === undefined ? {} : { judgeModel }),
    ...(judgeModelStated ? { judgeModelStated: true as const } : {}),
    ...(tally.approval === undefined ? {} : { judgeApproval: tally.approval }),
  };
}

/** The `groups` grouping's page wrapper: its element, class, page name and stylesheet. */
export const GROUPS_FRAME = {
  tag: "div",
  className: "cc",
  page: "compliance",
  css: COMPLIANCE_CSS,
} as const;

/** The region wrappers contract-report.ts made and put the stylesheet in. */
type GroupsLevels = {
  readonly L0: HTMLElement;
  /** Before the banner: the one line stating the Result (#769). */
  readonly L0open: HTMLElement;
  readonly L1: HTMLElement;
  readonly L2: HTMLElement;
};

/**
 * What one EU block reads and shares: the page's inputs, the model, and the
 * containers that neighbouring blocks draw into. The sheet, the header box
 * and the open summary table are shared only by blocks drawn one after
 * another: a block between two of them keeps its own place.
 */
interface GroupsDraw {
  readonly levels: GroupsLevels;
  readonly result: ResultRoot;
  readonly presentation: CompliancePresentation;
  readonly bundle: unknown;
  readonly verified: BundleVerificationResult;
  readonly w: Words;
  readonly tierOf: TierOf | undefined;
  readonly trust: TrustOptions | undefined;
  /** The views' region (All obligations' L1 and the calendar slot). */
  readonly views: ViewRegions;
  readonly model: ComplianceModel;
  /** The claims of the model's sessions, as the trust section reads them. */
  readonly claims: readonly ResultClaim[];
  readonly caseSet: boolean;
  readonly placeholder: Awaited<ReturnType<typeof headlinePlaceholder>>;
  /** The core said this same dating statement under its calendar, so it is not said again here (#942). */
  readonly datedElsewhere: boolean;
  /** The names the layout places for this Result: a block reads whether a neighbour it leans on is there. */
  readonly names: ReadonlySet<string>;
  /** The check on the judge has been drawn (by `judge-checked` or `eu.human-checks`). */
  checksDrawn: boolean;
  readonly anchored: Set<string>;
  readonly summaryRows: SummaryRows;
  /** The L0 card the title, the pack line and the pins share. */
  sheet: HTMLElement | undefined;
  /** The header box the title and the pack line share. */
  header: HTMLElement | undefined;
  /** The summary section `summary.tiers` made, until the next block that is not the readiness section. */
  summary:
    | { readonly table: HTMLElement; readonly close: () => void }
    | undefined;
  /** The proofs drawer, made by the first proofs block placed. */
  proofs: ProofsDrawer | undefined;
}

const sheetOf = (d: GroupsDraw): HTMLElement => {
  if (d.sheet === undefined) {
    d.sheet = el("div", "l0-card");
    d.levels.L0.append(d.sheet);
  }
  return d.sheet;
};

const headerOf = (d: GroupsDraw): HTMLElement => {
  if (d.header === undefined) {
    d.header = headerBox();
    sheetOf(d).append(d.header);
  }
  return d.header;
};

const proofsOf = (d: GroupsDraw): ProofsDrawer => {
  d.proofs ??= proofsDrawer(d.levels.L2, d.w);
  return d.proofs;
};

const summaryPaint = (d: GroupsDraw): SummaryPaint => ({
  model: d.model,
  presentation: d.presentation,
  result: d.result,
  w: d.w,
  tierOf: d.tierOf,
  rows: d.summaryRows,
  anchored: d.anchored,
});

/** The calibration summaries section, as the EU page words each rule. */
/** The check on the judge, drawn once whichever of the two blocks that say it comes first. */
function drawChecksOnce(d: GroupsDraw): void {
  if (d.checksDrawn) return;
  d.checksDrawn = true;
  if (d.model.statements.regrades !== undefined)
    renderJudgeChecked(d.views.L1, d.model, d.w);
  else humanChecksOf(d);
}

function humanChecksOf(d: GroupsDraw): void {
  const { model, w, result } = d;
  renderHumanChecks(
    d.views.L1,
    calibrationOf(result),
    w,
    calibrationClaimsOf(result),
    false,
    // The rule's name as the requirements table says it, never its key (#1457 F2).
    (clauseRef) => {
      const row = model.obligations
        .flatMap((o) => o.rows)
        .find((r) => r.criterionId === clauseRef);
      return (
        w.row(clauseRef, "label") ??
        (row === undefined ? undefined : modelText(w, row, "name", row.name))
      );
    },
    result.records,
  );
}

/**
 * The EU body's parts (catalog v1, capsule-viewer#1232), each keyed by its
 * block name. The module places them in the layout's order, level by level;
 * nothing here reads which layout placed them.
 */
const GROUPS_DRAW: Readonly<
  Record<string, (d: GroupsDraw) => void | Promise<void>>
> = {
  "eu.headline.counts": (d) => {
    renderHeadline(d.levels.L0open, d.model, d.w, d.tierOf, d.placeholder);
  },
  "eu.title": (d) => {
    renderHeaderTitle(headerOf(d), d.w);
  },
  "eu.meta.pack": (d) => {
    renderHeaderSub(headerOf(d), d.model, d.w);
  },
  pins: (d) => {
    renderPins(sheetOf(d), d.model, d.w);
  },
  "reports-compared": (d) => {
    renderReports(d.levels.L0, d.model, d.w);
  },
  "eu.tiles": (d) => {
    renderEuTiles(d.levels.L0, d.model, d.w, calibrationClaimsOf(d.result) > 0);
    renderJudgmentCounts(d.levels.L0, d.model, d.presentation, d.w);
  },
  "summary.tiers": (d) => {
    d.summary = renderSummary(d.views.L1, summaryPaint(d));
  },
  // The readiness section is the rows of the summary table that are not yet
  // in force: drawn into the table `summary.tiers` made just before it, else
  // in a section of its own.
  "eu.not-yet-in-force": (d) => {
    if (d.summary !== undefined)
      drawLaterRows(d.summary.table, summaryPaint(d));
    else renderNotYetInForceAlone(d.views.L1, summaryPaint(d));
  },
  findings: (d) => {
    renderFindings(d.views.L1, d.model, d.w);
  },
  "eu.canvas-notes": (d) => {
    renderCanvasNotes(
      d.views.L1,
      d.model,
      d.bundle,
      d.w,
      d.tierOf !== undefined,
    );
  },
  // Who checked the judge: the Result's own re-grade statement when it
  // carries one, else the calibration summaries it cites. Whichever of the
  // two blocks is placed first draws it, by what the Result has, and a
  // layout that places both says it once.
  "judge-checked": (d) => {
    drawChecksOnce(d);
  },
  "eu.human-checks": (d) => {
    drawChecksOnce(d);
  },
  "eu.trust": async (d) => {
    const checks = trustChecks(
      await provenanceLines(
        d.result.records,
        d.claims,
        d.bundle,
        d.verified,
        d.w,
        "groups",
      ),
      d.verified,
      d.w,
    );
    d.levels.L1.append(
      renderTrustSection(checks, d.bundle, d.w, d.trust, d.claims),
    );
  },
  // The card home of the All view and the obligation view's source are the
  // module's (contract-report.ts and groupsViewSource), which read these
  // blocks' places.
  "eu.conversation-list": () => undefined,
  "obligation.cards": () => undefined,
  // The core places the charts into the day slot; the calendar's decoration
  // follows on the slot interface the core gives every grouping.
  "day.calendar-decorated": (d) => {
    const { model, w } = d;
    const slot = d.views.daySlot;
    slot.addEventListener(CHARTS_PLACED_EVENT, (event) =>
      decorateCalendar(
        slot,
        model,
        w,
        (event as CustomEvent<ChartsPlaced>).detail.caseOf,
      ),
    );
  },
  // The proofs drawer's sections, in the drawer's order.
  legend: (d) => {
    proofsOf(d).parts.push((box) => renderProofsLegend(box, d.w));
  },
  "eu.proofs.cases": (d) => {
    proofsOf(d).parts.push((box) => renderSessionProofs(box, d.model, d.w));
  },
  "proofs.obligations": (d) => {
    proofsOf(d).parts.push((box) => renderObligationDetails(box, d.model, d.w));
  },
  "proofs.quality": (d) => {
    proofsOf(d).parts.push((box) => renderQuality(box, d.model, d.w));
  },
  "eu.proofs.what-ran": (d) => {
    proofsOf(d).parts.push((box) =>
      renderWhatRan(box, d.model, d.w, d.datedElsewhere),
    );
  },
};

/** The names this body draws a step for: the catalog's EU blocks, no more and no fewer (contract-report-layout-blocks.test.ts). */
export const GROUPS_DRAWN: readonly string[] = Object.keys(GROUPS_DRAW);

/** The blocks that draw into the L0 card, and into its header box. */
const SHEET_BLOCKS: ReadonlySet<string> = new Set([
  "eu.title",
  "eu.meta.pack",
  "pins",
]);
const HEADER_BLOCKS: ReadonlySet<string> = new Set([
  "eu.title",
  "eu.meta.pack",
]);

const GROUPS_LEVEL_ORDER = ["L0open", "L0", "L1", "L2"] as const;

/**
 * Draw the `groups` grouping into the region wrappers (contract-report.ts
 * made them and put its stylesheet in them): each placed block of the
 * layout, level by level and in the layout's order within a level. A view
 * block supplies that view's part of the source; a view with no block placed
 * supplies none and draws its empty-state words. Every word is `w`'s.
 */
export async function drawGroups(
  levels: GroupsLevels,
  result: ResultRoot,
  presentation: CompliancePresentation,
  bundle: unknown,
  verified: BundleVerificationResult,
  w: Words,
  tierOf: TierOf | undefined,
  trust: TrustOptions | undefined,
  /** The core drew a checked calendar on this page (#942). */
  coreCalendar = false,
  /** The dating note the core drew under its calendar (#942). */
  coreDating: string | undefined,
  /** The verified Result document, for its own `x-` statements (#943). */
  resultDoc: unknown | undefined,
  /** All obligations' own regions (capsule-viewer#801): what the view holds goes there. */
  views: ViewRegions,
  /** The layout's active blocks of this body, in its order, each with the level it is placed at ("" for a view). */
  placed: readonly { readonly name: string; readonly level: string }[],
): Promise<ViewSource> {
  installScrollCues(levels.L0.ownerDocument);
  const model = buildComplianceModel(
    result,
    presentation,
    await complianceGiven(result, bundle, resultDoc),
  );
  // Each model object's place, so a value the card reads from one names its source (#533).
  registerModel(model);
  PLACEHOLDER_CLAIMS.set(model, await placeholderClaims(result));
  const caseSet = isCaseSet(result);
  const draw: GroupsDraw = {
    levels,
    result,
    presentation,
    bundle,
    verified,
    w,
    tierOf,
    trust,
    views,
    model,
    claims: model.sessions.flatMap((s) =>
      s.tests.flatMap((t) => (t.claim === undefined ? [] : [t.claim])),
    ),
    caseSet,
    placeholder: await headlinePlaceholder(result),
    // Dropped only when the core said this same statement under its
    // calendar (evidence-graph-view.ts caseDatingNote, built from the Outcomes
    // model, which can differ from this one): said once, never lost (#942).
    datedElsewhere:
      coreDating !== undefined &&
      coreDating ===
        stripMarks(datingStatement(model.dating, model.totalSessions, w) ?? ""),
    names: new Set(placed.map((b) => b.name)),
    anchored: new Set(),
    summaryRows: summaryRowsOf(model, tierOf, caseSet),
    sheet: undefined,
    header: undefined,
    summary: undefined,
    checksDrawn: false,
    proofs: undefined,
  };
  // L0, what matters, after the core's strip (the mock-judge mark and the
  // sealed aggregate, core-strip.ts): the header card, then the reports and
  // tiles; a case-set page opens with its session tiles. L1, why: the
  // summary and the tests behind it, the judge blind-checked, then the month
  // day by day (#943). With views (capsule-viewer#801) the obligation cards
  // are By obligation's and the calendar By day / week's; the rest is All
  // obligations'. L2, module detail after the core's verification section.
  // The legend is in the proofs drawer (#1282).
  for (const level of GROUPS_LEVEL_ORDER)
    for (const block of placed) {
      if (block.level !== level) continue;
      if (!SHEET_BLOCKS.has(block.name)) draw.sheet = undefined;
      if (!HEADER_BLOCKS.has(block.name)) draw.header = undefined;
      // The summary section closes (the fold and the footnotes) once no
      // readiness section follows it directly.
      if (block.name !== "eu.not-yet-in-force") {
        draw.summary?.close();
        draw.summary = undefined;
      }
      await GROUPS_DRAW[block.name]!(draw);
    }
  draw.summary?.close();
  // A view block (level "") draws into its view's region.
  for (const block of placed)
    if (block.level === "") await GROUPS_DRAW[block.name]!(draw);
  // The page's last text (#593): after the core's section and the detail.
  return groupsViewSource(
    model,
    presentation,
    w,
    tierOf,
    caseSet,
    draw.names.has("obligation.cards"),
  );
}

/**
 * What the EU AI Act page hands its views (capsule-viewer#801): each test's
 * claims, the tests in the order "What was checked" lists them, each with
 * the decided obligation card that holds it, and each session with its card.
 */
function groupsViewSource(
  model: ComplianceModel,
  presentation: CompliancePresentation,
  w: Words,
  tierOf: TierOf | undefined,
  caseSet: boolean,
  /** The block that supplies the By obligation view's source is placed (`obligation.cards`). */
  suppliesObligation: boolean,
): ViewSource {
  const names = testNames(model, w);
  const requirements = new Map<string, ViewRequirement>();
  for (const o of suppliesObligation ? model.obligations : [])
    for (const r of o.rows)
      if (!requirements.has(r.criterionId))
        requirements.set(r.criterionId, {
          key: r.criterionId,
          label: stripMarks(names(r.criterionId, "span", "").textContent ?? ""),
          card: () =>
            isCardObligation(o) ? obligationCard(o, model, w) : undefined,
        });
  const claims: ViewClaim[] = [];
  for (const session of suppliesObligation ? model.sessions : [])
    for (const test of session.tests) {
      if (test.claim === undefined) continue;
      if (!requirements.has(test.criterionId))
        requirements.set(test.criterionId, {
          key: test.criterionId,
          label: stripMarks(
            names(test.criterionId, "span", "").textContent ?? "",
          ),
        });
      claims.push({
        id: test.claim.id,
        caseId: session.conversationId,
        requirement: test.criterionId,
        // The verdict the table draws: failed verification, missing
        // evidence and not yet in force are not the stated verdict.
        verdict: test.verdict,
      });
    }
  return {
    requirements: [...requirements.values()],
    ...(suppliesObligation
      ? { obligationHead: () => obligationBlock(model, w) }
      : {}),
    verdictWord: (verdict) => w.t(`groups.verdict.${verdict}`),
    claims,
    caseNotes: (id) => {
      const test = model.sessions
        .flatMap((s) => s.tests)
        .find((t) => t.claim?.id === id && t.verdict !== "not_yet_in_force");
      return test?.claim === undefined
        ? []
        : differingJudgmentLines(test.claim);
    },
    regraded:
      (model.statements.regrades?.pairs.length ?? 0) > 0 ||
      (model.statements.regrades?.sealedRatings ?? 0) > 0,
    cases: model.sessions.map((session) => ({
      id: session.conversationId,
      name: stripMarks(caseParts(session.conversationId, w).label),
      status: sessionStatus(session, tierOf),
      card: () =>
        renderSession(session, model, presentation, w, tierOf, caseSet),
    })),
  };
}

export type {
  ComplianceModel,
  ComplianceFindingModel,
  ObligationModel,
  ObligationRowModel,
  Session,
  SessionTest,
};
