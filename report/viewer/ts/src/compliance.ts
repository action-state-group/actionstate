import type { SpecApproval } from "./report-provenance.js";
// SPDX-License-Identifier: BSD-3-Clause
import { wordTier } from "./chart-dataset.js";
import {
  asString,
  isObject,
  type ObjectValue,
} from "@action-state-group/agent-action-capsule";
import type {
  ComplianceApplicability,
  ComplianceFinding,
  ComplianceObligation,
  CompliancePresentation,
  ComplianceRow,
} from "./compliance-presentation.js";
import {
  buildDating,
  caseRecord,
  claimsCitedCase,
  conversationDate,
  findTranscript,
  NOT_STATED,
  readableId,
  reportSealedDay,
  reportState,
  withheldReports,
  type ConversationDate,
  type ConversationTranscript,
  type OutcomeReportDating,
  type ReportState,
} from "@action-state-group/agent-action-capsule";
import { caseDayOf, casePeriodOf, isDay } from "./case-day.js";
import { withheldCaseOf, withheldSealedDay } from "./case-text-withheld.js";
import { isNestedRecord, shownRecordId } from "./case-nested.js";
import { calibrationOf } from "./report-calibration.js";
import { claimJudgePin } from "./report-provenance.js";
import { utcDateOf } from "@action-state-group/agent-action-capsule";
import {
  REQUIREMENT_CLAIM,
  type CitedRecord,
  type ResultClaim,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";

/**
 * The EU AI Act obligations-report card, rendered from a verified Result v0
 * root. Results are stated as counts of sessions per TEST; there is no
 * per-conversation roll-up and no overall compliance percentage anywhere in
 * this model.
 *
 * Where each thing on the page comes from:
 *
 * - From the sealed records (or "not stated"): which obligations and tests
 *   exist (the requirement claims' `requirement_ref`s, `<obligation>.<test>`,
 *   in the order the claims first name them), every verdict and count, the
 *   pack id and version (the claims' one `contract_ref`), each test's wording
 *   (the cited reports' `clause_claim`, when they all agree), each test's
 *   tier (the cited reports' `epistemic_type`, when they all agree), the
 *   contract and judge pin, the rationale, and the transcript (only when the
 *   bundle carries it verifiably; see `findTranscript`).
 * - From the producer's wording pack (contract-pack-text.ts), outside the
 *   signed records: the regulatory mapping -- article, obligation title,
 *   plain-language summary, applicability, method, the not-evaluable note and
 *   the finding templates (v2: what was observed and the owner; v1: severity,
 *   recommendation, owner). The page labels
 *   it as the producer's mapping. An obligation the claims name but the
 *   extension does not map reads "not stated"; a test the extension names but
 *   no claim does is not drawn.
 *
 * A finding is drawn only for a test whose finding template exists AND whose
 * sealed not-met count is above zero.
 */

const CLAIM_ID_SEPARATOR = "::";

export type TestVerdict =
  | "met"
  | "not_met"
  | "not_evaluable"
  | "not_applicable"
  | "out_of_scope"
  | "not_yet_in_force"
  | "failed"
  | "unsupported";

/** A test's tier as the sealed reports state it. */
export type TierReading = "judged" | "recomputed" | "not stated" | "mixed";

export interface SealedText {
  readonly text: string;
  readonly source: "sealed" | "unstated" | "mixed";
}

export interface SessionTest {
  readonly criterionId: string;
  readonly verdict: TestVerdict;
  readonly tier: TierReading;
  readonly rationale?: string;
  readonly claim?: ResultClaim;
  readonly reportDigest?: string;
  readonly judgePinDigest?: string;
  readonly contract?: string;
  /** What the bundle shows of the cited report (outcome-report.ts `reportState`); present whenever `claim` is. */
  readonly reportState?: ReportState;
}

export interface Session {
  readonly conversationId: string;
  /** The date this session is counted under (`dated.date`): the case record's own date when the bundle carries it verifiably, as on the outcome card (see `ConversationDate`). */
  readonly day: string;
  readonly dated: ConversationDate;
  /** The day its reports were sealed under (`period`), whatever `dated` says. */
  readonly judgedDay: string;
  readonly tests: readonly SessionTest[];
  readonly sourceCapsuleId?: string;
  /** Where `sourceCapsuleId` was read: the disclosed reports, or the claims' own citations when the reports are withheld. */
  readonly caseFrom?: "reports" | "claims";
  /** A `--payloads none` session no report names a case record for: its one cited case_bundle record (case-text-withheld.ts, #889). */
  readonly withheldCaseId?: string;
  /** "case-record" when `judgedDay` is the day that record was sealed, the reports that would date the judging being withheld (#889). */
  readonly sealedFrom?: "case-record";
  readonly transcript: ConversationTranscript;
}

export interface ObligationRowModel {
  readonly criterionId: string;
  /** The producer's short label when it maps this test, else the test id made readable. */
  readonly name: string;
  /** True when `name` is the producer's label (unsigned), false when it is the sealed test id made readable. */
  readonly producerName: boolean;
  /** The wording the test was run against: the sealed `clause_claim`, or not stated. */
  readonly wording: SealedText;
  readonly tier: TierReading;
  readonly notEvaluableNote?: string;
  readonly finding?: ComplianceFinding;
  readonly metCount: number;
  readonly notMetCount: number;
  readonly notEvaluableCount: number;
  readonly notApplicableCount: number;
  /** Judged out_of_scope (Result v0 section 4.2): its own count, in the population, never an exception and never met. */
  readonly outOfScopeCount: number;
  /** Sessions whose claim is not yet in force (Result v0 section 4.3): readiness only, outside the population. */
  readonly notYetInForceCount: number;
  /** Sessions whose claim for this test failed verification or cites evidence this bundle does not resolve: no verdict is drawn for them, so they are neither met nor not met. */
  readonly unverifiedCount: number;
  /** The counts split by each claim's own tier, recomputed first (#943); one entry when the test holds one tier. */
  readonly byTier: readonly TierCounts[];
  /** The producer's description of the test (v2 `desc`), when it maps it. */
  readonly desc?: string;
  /** The producer's rule identifier for the test (v2 `rule_id`). */
  readonly ruleId?: string;
  /** verdict bucket -> conversation ids, for the row's own drill-down. failed/unsupported are their own `unverified` bucket, never folded into not_met. */
  readonly sessionsByVerdict: ReadonlyMap<
    | "met"
    | "not_met"
    | "not_evaluable"
    | "not_applicable"
    | "out_of_scope"
    | "not_yet_in_force"
    | "unverified",
    readonly string[]
  >;
}

export interface ObligationModel {
  readonly key: string;
  /** True when the producer's extension maps this obligation; otherwise every mapping field reads not stated. */
  readonly mapped: boolean;
  readonly article: string;
  readonly title: string;
  readonly plain: string;
  readonly judgedTerms: readonly string[];
  readonly applicability: {
    readonly status: ComplianceApplicability["status"] | "not stated";
    readonly note: string;
  };
  readonly method: string;
  readonly rows: readonly ObligationRowModel[];
}

export interface ComplianceFindingModel {
  readonly id: string;
  readonly criterionId: string;
  readonly obligationKey: string;
  readonly article: string;
  readonly testName: string;
  /** The v1 grade and advice; absent on a v2 finding, which carries `observed` instead. */
  readonly severity?: string;
  readonly recommendation?: string;
  /** The v2 statement of what was observed; absent on a v1 finding. */
  readonly observed?: string;
  readonly ownerDue: string;
  readonly sessionIds: readonly string[];
}

export interface ComplianceRunInfo {
  readonly contract?: string;
  readonly judgePinDigest?: string;
  /** `judgePinDigest` is only what claims state themselves (`x-judge-pin`), read from no report. */
  readonly judgePinProducerStated?: boolean;
  /** Some session test reads tier judged. */
  readonly judged?: boolean;
  readonly pinned: boolean;
  /** The two ways `pinned` fails, said apart: each line names only its own difference (#1238). */
  readonly contractDiffers: boolean;
  readonly pinDiffers: boolean;
  /** Claims whose cited report the bundle carries but does not disclose, of `reportsCited` (see outcome-report.ts `withheldReports`). Mismatched or unreadable reports are counted apart, never as withheld. */
  readonly reportsWithheld?: number;
  readonly reportsMismatched?: number;
  readonly reportsUnreadable?: number;
  readonly reportsInvalid?: number;
  readonly reportsCited?: number;
}

export interface CompliancePack {
  /** `<contract_id>` of the one `contract_ref` the counted claims name, else not stated. */
  readonly id: string;
  /** `<version>` of that `contract_ref`, else not stated. */
  readonly version: string;
}

export interface ComplianceDating extends OutcomeReportDating {
  /** The first and last session date (`Session.day`), when any session is dated, or the case set's stated period. */
  readonly from?: string;
  readonly to?: string;
  /** `from` and `to` are the period the case set states, the one its sessions were selected from (#834). */
  readonly stated?: boolean;
  /** The Result's own seal time (`RecordTimes.sealTime`), as written. */
  readonly sealTime?: string;
}

/** One tier's counts within a test (#943): a test can hold claims of both tiers, each drawn on its own row. */
export interface TierCounts {
  readonly tier: TierReading;
  readonly sessions: number;
  readonly met: number;
  readonly notMet: number;
  readonly notEvaluable: number;
  readonly outOfScope: number;
  readonly notYetInForce: number;
  readonly unverified: number;
}

/**
 * What the Result document states about itself beside its claims (#943), each read from the verified Result
 * document's own members, never from a sample: `x-evaluation-suite`, `x-deployment`, the judged claims' `x-judge-pin`,
 * `x-case-set-comparison` and `x-human-regrades` (evidencebook-skills#854's run_case_set.py). A member the
 * document does not carry, or carries in a shape not read here, is absent and the page says "not stated".
 */
export interface ComplianceStatements {
  /** The UTC date of the Result's `generated_at`: the date obligations are stated as in effect on. */
  readonly inEffectOn: string;
  /** `inEffectOn` is the producer's stated `applicability_as_of`, not the generation date (#1022). */
  readonly inEffectStated: boolean;
  /** The one evaluation suite every cited case names, else absent. */
  readonly suite?: {
    readonly name: string;
    readonly revision?: string;
    readonly cases: number;
  };
  /**
   * `x-deployment`'s `deployer`: who deployed the agent, the producer's own statement (no sealed record
   * checks it, and a signer says who sealed, not who deployed), else absent. Read apart from `agentUnderTest`.
   */
  readonly deployer?: string;
  /** `x-deployment`'s `agent_under_test`, the producer's own statement, else absent. */
  readonly agentUnderTest?: string;
  /** The one judge model the cited reports name and recompute (`tallyJudges`), else absent. */
  readonly judgeModel?: string;
  /**
   * Some claims behind `judgeModel` give the producer's own `x-judge-pin`, not a pin read from a report
   * (`JudgePinCount.producerStated`): the model then reads as the producer's statement (module spec §2, #1193).
   */
  readonly judgeModelStated?: true;
  /** The bundle's `records` count. */
  readonly bundleRecords?: number;
  /** The pack's rubric version (presentation block). */
  readonly rubricVersion?: string;
  readonly comparison?: ComplianceComparison;
  readonly regrades?: ComplianceRegrades;
}

export interface ComplianceComparison {
  readonly companionPack: string;
  /** The companion Result's record id, when one was found. */
  readonly result?: string;
  readonly sameMembers: boolean;
  readonly here: number;
  readonly there: number;
  readonly inBoth: number;
  /** The books on one side only and the conversations that differ, when the producer lists them. */
  readonly onlyHere?: number;
  readonly onlyThere?: number;
  readonly conversationDiffers?: number;
  /** The producer's own note, when no Result was compared. */
  readonly note?: string;
}

export interface RegradePair {
  readonly claimId: string;
  readonly obligationKey: string;
  /** The judged claim's own verdict. */
  readonly judge: TestVerdict;
  /**
   * The blind check's label from the cited human-rating/v1 record, when the
   * bundle discloses one this page knows (`RATING_LABELS`).
   */
  readonly person?: string;
  /**
   * Why a pair is not compared, when it is not (capsule-viewer#969 R3-3):
   * each uncompared pair is in exactly one class, tried in this order. The
   * rating is cited but not disclosed here (`withheld`); disclosed but not a
   * `human-rating/v1` with a label this page knows (`unreadable`); the
   * judged claim failed verification or is unsupported (`unverified`);
   * either side said `out_of_scope`; otherwise one side could not decide
   * (`undecided`: `not_evaluable`, which also covers unjudged and withheld
   * judgments, #996).
   */
  readonly uncompared?: RegradeReason;
  /** The rater's sealed role, and the judge pin of the claim: the tile names who rated what (#1353). */
  readonly rater?: string;
  readonly judgePin?: string;
  /**
   * True when the claim cites the rated report itself; false when it cites a
   * case bundle (a case set), so the claim-to-report link is the producer's
   * statement, which a page that does not open the case cannot check.
   */
  readonly checked: boolean;
}

export type RegradeReason =
  | "withheld"
  | "unreadable"
  | "unverified"
  | "out_of_scope"
  | "undecided";

/** The order the reasons are tried in and said in. */
export const REGRADE_REASONS: readonly RegradeReason[] = [
  "withheld",
  "unreadable",
  "unverified",
  "out_of_scope",
  "undecided",
];

export interface ComplianceRegrades {
  readonly state: string;
  readonly note?: string;
  readonly pairs: readonly RegradePair[];
  /** Pairs stated that do not check against the sealed records: never drawn. */
  readonly refused: number;
  /** The obligations whose claims a refused pair names, when the claim is one this card counts. */
  readonly refusedKeys: readonly string[];
  /** Pairs whose blind-check label and judge's verdict are both met or not met and agree. */
  readonly agreed: number;
  /** Pairs with both sides read as met or not met. */
  readonly compared: number;
  /**
   * The Result's calibration claims in force (not later), the same count
   * the core strip's "calibration check of the judge" line gives.
   */
  readonly calibrationClaims: number;
  /**
   * The re-grades those claims cite: each distinct cited record other than
   * the claim's calibration summary (`sealedRatings`), read or not, so a
   * rating whose pair statement is refused still counts here. Undefined
   * when a claim's summary could not be told from its ratings.
   */
  readonly sealedRatings: number | undefined;
  /**
   * Why `sealedRatings` is undefined, each with its own line on the page
   * (Sherlock2 on #1010): a summary this page cannot read ("unread"), or a
   * claim citing more than one ("ambiguous").
   */
  readonly sealedUnknown?: "unread" | "ambiguous";
}

export interface ComplianceModel {
  readonly regulation: string;
  readonly pack: CompliancePack;
  readonly obligations: readonly ObligationModel[];
  readonly sessions: readonly Session[];
  readonly findings: readonly ComplianceFindingModel[];
  readonly totalSessions: number;
  /** How the sessions are dated, the same reading the outcome card uses. */
  readonly dating: ComplianceDating;
  readonly runInfo: ComplianceRunInfo;
  readonly qualityProtocol: CompliancePresentation["qualityProtocol"];
  readonly capsuleId: string;
  /** Every calibration claim the Result makes, in force or later, read or not. */
  readonly calibrationClaims: number;
  /** The Result's requirement claims this card counts (the tile "requirement evaluations sealed"). */
  readonly evaluations: number;
  /**
   * The requirements the rows are drawn from, counted as the headline counts
   * them (contract and requirement): all of them, and those with a claim in
   * force. The lede names both when they differ (#1315).
   */
  readonly requirements: { readonly total: number; readonly inForce: number };
  /** Some evaluation counted here is of a requirement not yet in force (#1315). */
  readonly laterEvaluations: boolean;
  readonly statements: ComplianceStatements;
}

function drawnVerdict(claim: ResultClaim): TestVerdict {
  if (claim.failed) return "failed";
  if (claim.support === "unsupported") return "unsupported";
  return claim.verdict;
}

/**
 * The claim's cited `evaluation-report/v1`, resolved against this bundle.
 * A book record's own agent_input is the book's header, not the report: the
 * report is the agent_input of the capsule the record carries
 * (`carriedInput`, digest-checked by result-root.ts).
 */
function reportPayload(
  records: ReadonlyMap<string, CitedRecord>,
  claim: ResultClaim,
): ObjectValue | undefined {
  const digest = claim.evidence[0]?.digest;
  if (digest === undefined) return undefined;
  const record = records.get(digest);
  if (record === undefined) return undefined;
  const input = record.carriedInput ?? record.agentInput;
  if (input.state !== "disclosed") return undefined;
  return isObject(input.payload) ? input.payload : undefined;
}

function dayOf(payload: ObjectValue | undefined): string {
  const period = asString(payload?.period);
  if (period === undefined) return NOT_STATED;
  const colon = period.indexOf(":");
  return colon === -1 ? period : period.slice(colon + 1);
}

function sealedTier(payload: ObjectValue | undefined): TierReading {
  const type = asString(payload?.epistemic_type);
  if (type === "semantic_judgment") return "judged";
  if (type === "recomputed_determination") return "recomputed";
  return "not stated";
}

function agree<T extends string>(values: readonly T[], none: T, mixed: T): T {
  const distinct = new Set(values.filter((v) => v !== none));
  if (distinct.size === 0) return none;
  return distinct.size === 1 ? [...distinct][0]! : mixed;
}

interface ParsedClaim {
  readonly claim: ResultClaim;
  readonly conversationId: string;
  readonly obligationKey: string;
}

function parseClaim(claim: ResultClaim): ParsedClaim | undefined {
  if (claim.type !== REQUIREMENT_CLAIM) return undefined;
  const sep = claim.id.indexOf(CLAIM_ID_SEPARATOR);
  if (sep <= 0) return undefined;
  const dot = claim.requirementRef.indexOf(".");
  if (dot <= 0 || dot === claim.requirementRef.length - 1) return undefined;
  return {
    claim,
    conversationId: claim.id.slice(0, sep),
    obligationKey: claim.requirementRef.slice(0, dot),
  };
}

/**
 * The claims this card counts, and the pack they belong to. When the claims
 * name one `contract_ref`, all of them. When they name more than one (a
 * bundle carrying a different pack's claims too), only the claims whose test
 * the producer's extension maps, and the pack reads not stated: a different
 * pack's claim is never grouped into this card's sessions.
 */
function countedClaims(
  result: ResultRoot,
  presentation: CompliancePresentation,
): { claims: ParsedClaim[]; pack: CompliancePack } {
  const parsed = result.claims.flatMap((c): ParsedClaim[] => {
    const p = parseClaim(c);
    return p === undefined ? [] : [p];
  });
  const refs = new Set(parsed.map((p) => p.claim.contractRef));
  if (refs.size === 1) {
    const ref = [...refs][0]!;
    const at = ref.lastIndexOf("@");
    return {
      claims: parsed,
      pack: {
        id: at <= 0 ? NOT_STATED : ref.slice(0, at),
        version:
          at <= 0 || at === ref.length - 1 ? NOT_STATED : ref.slice(at + 1),
      },
    };
  }
  const mapped = new Set(
    presentation.obligations.flatMap((o) => o.rows.map((r) => r.criterionId)),
  );
  return {
    claims: parsed.filter((p) => mapped.has(p.claim.requirementRef)),
    pack: { id: NOT_STATED, version: NOT_STATED },
  };
}

function buildSessions(
  result: ResultRoot,
  claims: readonly ParsedClaim[],
  testIds: readonly string[],
): Session[] {
  const byConversation = new Map<string, ResultClaim[]>();
  for (const p of claims) {
    const list = byConversation.get(p.conversationId) ?? [];
    list.push(p.claim);
    byConversation.set(p.conversationId, list);
  }
  const sessions: Session[] = [];
  for (const [conversationId, conversationClaims] of byConversation) {
    const tests: SessionTest[] = [];
    const sources = new Set<string>();
    let judgedDay: string = NOT_STATED;
    for (const criterionId of testIds) {
      const claim = conversationClaims.find(
        (c) => c.requirementRef === criterionId,
      );
      if (claim === undefined) {
        // The Result v0 schema has no not_applicable verdict: a test the
        // roll-up left out for this conversation reads not_applicable,
        // never a silent gap.
        tests.push({
          criterionId,
          verdict: "not_applicable",
          tier: "not stated",
        });
        continue;
      }
      // Result v0 section 4.3: a claim not yet in force is readiness only,
      // outside the population, unless it failed verification: a failure is
      // still an exception.
      if (claim.later && !claim.failed) {
        tests.push({
          criterionId,
          verdict: "not_yet_in_force",
          // Readiness only, but the claim still signs its tier (#943).
          tier: claim.tier,
          claim,
          reportState: reportState(result.records, claim),
        });
        continue;
      }
      const payload = reportPayload(result.records, claim);
      const rationale = asString(payload?.rationale);
      // The Result's own schema-checked contract_ref first, then what the
      // report states.
      const contract =
        claim.contractRef ||
        asString(payload?.contract_ref) ||
        asString(payload?.contract);
      const judgePinDigest = asString(payload?.judge_pin_digest);
      const source = asString(payload?.source_capsule_id);
      if (source !== undefined) sources.add(source);
      if (judgedDay === NOT_STATED)
        judgedDay = reportSealedDay(result.records, claim) ?? dayOf(payload);
      const reportDigest = claim.evidence[0]?.digest;
      tests.push({
        criterionId,
        verdict: drawnVerdict(claim),
        // The report's own epistemic_type when it states one; otherwise
        // (the report withheld, or the cited payload not a clause report,
        // as a case-set claim's case_bundle is, #943) the tier the
        // Result's signed claim states.
        tier:
          claim.recognized === false || sealedTier(payload) === "not stated"
            ? wordTier(claim)
            : sealedTier(payload),
        claim,
        ...(reportDigest === undefined ? {} : { reportDigest }),
        ...(rationale === undefined ? {} : { rationale }),
        ...(contract === undefined ? {} : { contract }),
        ...(judgePinDigest === undefined ? {} : { judgePinDigest }),
        reportState: reportState(result.records, claim),
      });
    }
    // Only when every report of the session is withheld, and the one case
    // record every claim cites declares itself this session's case
    // (claimsCitedCase refuses otherwise): disclosed reports that name no
    // case, or mismatched, unreadable or invalid ones, leave it unresolved.
    let caseFrom: Session["caseFrom"] = "reports";
    if (sources.size === 0) {
      const cited = claimsCitedCase(
        result.records,
        conversationId,
        conversationClaims,
        result.claims,
      );
      if (cited !== undefined) {
        sources.add(cited);
        caseFrom = "claims";
      }
    }
    const sourceCapsuleId = sources.size === 1 ? [...sources][0]! : undefined;
    // A backfilled case record is dated by its source's own time, a plain
    // one by its own timestamp, else by the sealed day: the outcome card's
    // rule (conversationDate), so the two cards never date a session apart.
    //
    // A case-set Result is dated by the day of its case's first source row,
    // which the page was given (case-day.ts); judgedDay stays what the
    // reports say, since it is drawn as the day sealed.
    const caseDay = caseDayOf(result, conversationClaims);
    const dated: ConversationDate =
      caseDay === undefined
        ? conversationDate(
            caseRecord(result, conversationClaims, sourceCapsuleId),
            judgedDay,
          )
        : { basis: "source", date: caseDay };
    // #889: what a --payloads none case's record says when no report does,
    // read after every test so a report's day always wins, and only on a
    // session dated by its case, so its grouping never moves.
    const withheld =
      sourceCapsuleId === undefined || !isDay(judgedDay)
        ? withheldCaseOf(result, conversationClaims, conversationId)
        : undefined;
    const sealedDay =
      withheld === undefined || caseDay === undefined || isDay(judgedDay)
        ? undefined
        : withheldSealedDay(result, conversationClaims, withheld);
    const sealedFromCase = sealedDay !== undefined;
    if (sealedDay !== undefined) judgedDay = sealedDay;
    sessions.push({
      conversationId,
      day: dated.date,
      dated,
      judgedDay,
      tests,
      ...(sourceCapsuleId === undefined ? {} : { sourceCapsuleId, caseFrom }),
      ...(sourceCapsuleId === undefined && withheld !== undefined
        ? { withheldCaseId: withheld.recordId }
        : {}),
      ...(sealedFromCase ? { sealedFrom: "case-record" as const } : {}),
      transcript: findTranscript(
        result,
        conversationId,
        conversationClaims,
        sourceCapsuleId,
        caseFrom,
      ),
    });
  }
  sessions.sort((a, b) =>
    a.day === b.day
      ? a.conversationId.localeCompare(b.conversationId)
      : a.day.localeCompare(b.day),
  );
  return sessions;
}

function sealedWording(
  result: ResultRoot,
  claims: readonly ParsedClaim[],
  criterionId: string,
): SealedText {
  const texts = new Set<string>();
  for (const p of claims) {
    if (p.claim.requirementRef !== criterionId) continue;
    const text = asString(reportPayload(result.records, p.claim)?.clause_claim);
    if (text !== undefined) texts.add(text);
  }
  if (texts.size === 1) return { text: [...texts][0]!, source: "sealed" };
  return { text: NOT_STATED, source: texts.size === 0 ? "unstated" : "mixed" };
}

/** The order a test's tiers are drawn in: what recomputes first, then what is judged (#943). */
const TIER_ORDER: readonly TierReading[] = [
  "recomputed",
  "judged",
  "not stated",
  "mixed",
];

function buildRow(
  criterionId: string,
  mapping: ComplianceRow | undefined,
  wording: SealedText,
  sessions: readonly Session[],
): ObligationRowModel {
  const byVerdict = new Map<
    | "met"
    | "not_met"
    | "not_evaluable"
    | "not_applicable"
    | "out_of_scope"
    | "not_yet_in_force"
    | "unverified",
    string[]
  >([
    ["met", []],
    ["not_met", []],
    ["not_evaluable", []],
    ["not_applicable", []],
    ["out_of_scope", []],
    ["not_yet_in_force", []],
    ["unverified", []],
  ]);
  const tiers: TierReading[] = [];
  const split = new Map<
    TierReading,
    Record<keyof Omit<TierCounts, "tier">, number>
  >();
  for (const session of sessions) {
    const test = session.tests.find((t) => t.criterionId === criterionId);
    if (test === undefined) continue;
    tiers.push(test.tier);
    // A session with no claim for the test (not_applicable) holds no tier.
    if (test.claim !== undefined) {
      const c = split.get(test.tier) ?? {
        sessions: 0,
        met: 0,
        notMet: 0,
        notEvaluable: 0,
        outOfScope: 0,
        notYetInForce: 0,
        unverified: 0,
      };
      c.sessions += 1;
      if (test.verdict === "met") c.met += 1;
      else if (test.verdict === "not_met") c.notMet += 1;
      else if (test.verdict === "not_evaluable") c.notEvaluable += 1;
      else if (test.verdict === "out_of_scope") c.outOfScope += 1;
      else if (test.verdict === "not_yet_in_force") c.notYetInForce += 1;
      else if (test.verdict === "failed" || test.verdict === "unsupported")
        c.unverified += 1;
      split.set(test.tier, c);
    }
    // failed/unsupported (a claim that failed verification, or cites
    // evidence this bundle can't resolve) is never read as met, and never
    // as not met either: its verdict was never drawn, so it is its own
    // bucket.
    const bucket =
      test.verdict === "failed" || test.verdict === "unsupported"
        ? "unverified"
        : test.verdict;
    byVerdict.get(bucket)!.push(session.conversationId);
  }
  return {
    criterionId,
    name:
      mapping?.name ??
      readableId(criterionId.slice(criterionId.indexOf(".") + 1)),
    producerName: mapping !== undefined,
    wording,
    tier: agree<TierReading>(tiers, "not stated", "mixed"),
    byTier: TIER_ORDER.flatMap((tier) => {
      const c = split.get(tier);
      return c === undefined ? [] : [{ tier, ...c }];
    }),
    ...(mapping?.desc === undefined ? {} : { desc: mapping.desc }),
    ...(mapping?.ruleId === undefined ? {} : { ruleId: mapping.ruleId }),
    ...(mapping?.notEvaluableNote === undefined
      ? {}
      : { notEvaluableNote: mapping.notEvaluableNote }),
    ...(mapping?.finding === undefined
      ? {}
      : { finding: { ...mapping.finding } }),
    metCount: byVerdict.get("met")!.length,
    notMetCount: byVerdict.get("not_met")!.length,
    notEvaluableCount: byVerdict.get("not_evaluable")!.length,
    notApplicableCount: byVerdict.get("not_applicable")!.length,
    // Result v0 section 4.2: judged, in the population, counted on its own,
    // never as not applicable and never as met.
    outOfScopeCount: byVerdict.get("out_of_scope")!.length,
    notYetInForceCount: byVerdict.get("not_yet_in_force")!.length,
    unverifiedCount: byVerdict.get("unverified")!.length,
    sessionsByVerdict: byVerdict,
  };
}

function buildObligation(
  key: string,
  mapping: ComplianceObligation | undefined,
  rows: readonly ObligationRowModel[],
): ObligationModel {
  if (mapping === undefined)
    return {
      key,
      mapped: false,
      article: NOT_STATED,
      title: readableId(key),
      plain: NOT_STATED,
      judgedTerms: [],
      applicability: { status: "not stated", note: NOT_STATED },
      method: NOT_STATED,
      rows,
    };
  return {
    key,
    mapped: true,
    article: mapping.article,
    title: mapping.title,
    plain: mapping.plain,
    // The model's own copies: an object the model holds is its own, so its place in this model is its only one
    // (report-marks.ts registerModel, #533).
    judgedTerms: [...mapping.judgedTerms],
    applicability: { ...mapping.applicability },
    method: mapping.method,
    rows,
  };
}

function requirementCounts(
  claims: readonly ResultClaim[],
): ComplianceModel["requirements"] {
  const key = (c: ResultClaim) =>
    JSON.stringify([c.contractRef, c.requirementRef]);
  const counted = claims.filter((c) => c.type !== CALIBRATION_CLAIM);
  return {
    total: new Set(counted.map(key)).size,
    inForce: new Set(counted.filter((c) => !c.later).map(key)).size,
  };
}

function buildRunInfo(
  result: ResultRoot,
  sessions: readonly Session[],
): ComplianceRunInfo {
  const contracts = new Set<string>();
  const pins = new Set<string>();
  let fromReport = false;
  let judged = false;
  for (const session of sessions)
    for (const test of session.tests) {
      if (test.contract !== undefined) contracts.add(test.contract);
      if (test.tier === "judged") judged = true;
      // The same pin the provenance tally counts, so the two agree (#1220).
      if (test.claim === undefined) continue;
      const pin = claimJudgePin(result.records, test.claim);
      if (pin === undefined) continue;
      pins.add(pin.digest);
      fromReport ||= !pin.producerStated;
    }
  return {
    ...(contracts.size === 1 ? { contract: [...contracts][0]! } : {}),
    ...(pins.size === 1 ? { judgePinDigest: [...pins][0]! } : {}),
    ...(pins.size === 1 && !fromReport ? { judgePinProducerStated: true } : {}),
    ...(judged ? { judged: true } : {}),
    pinned: contracts.size <= 1 && pins.size <= 1,
    contractDiffers: contracts.size > 1,
    pinDiffers: pins.size > 1,
    ...withheldOf(result, sessions),
  };
}

function withheldOf(
  result: ResultRoot,
  sessions: readonly Session[],
): {
  reportsWithheld?: number;
  reportsMismatched?: number;
  reportsUnreadable?: number;
  reportsInvalid?: number;
  reportsCited?: number;
} {
  const counted = withheldReports(
    result.records,
    sessions.flatMap((s) =>
      s.tests.flatMap((t) => (t.claim === undefined ? [] : [t.claim])),
    ),
  );
  return {
    ...(counted.withheld > 0 ? { reportsWithheld: counted.withheld } : {}),
    ...(counted.mismatched > 0
      ? { reportsMismatched: counted.mismatched }
      : {}),
    ...(counted.unreadable > 0
      ? { reportsUnreadable: counted.unreadable }
      : {}),
    ...(counted.invalid > 0 ? { reportsInvalid: counted.invalid } : {}),
    ...(counted.withheld +
      counted.mismatched +
      counted.unreadable +
      counted.invalid >
    0
      ? { reportsCited: counted.total }
      : {}),
  };
}

function buildFindings(
  obligations: readonly ObligationModel[],
): ComplianceFindingModel[] {
  const findings: ComplianceFindingModel[] = [];
  for (const obligation of obligations)
    for (const row of obligation.rows) {
      // Derived from the sealed verdicts: a test with no finding template
      // can never produce one, and a test WITH one produces nothing when
      // its not-met count is zero.
      if (row.finding === undefined || row.notMetCount === 0) continue;
      findings.push({
        id: row.finding.id,
        criterionId: row.criterionId,
        obligationKey: obligation.key,
        article: obligation.article,
        testName: row.name,
        ...("observed" in row.finding
          ? { observed: row.finding.observed }
          : {
              severity: row.finding.severity,
              recommendation: row.finding.recommendation,
            }),
        ownerDue: row.finding.ownerDue,
        sessionIds: row.sessionsByVerdict.get("not_met") ?? [],
      });
    }
  return findings;
}

function complianceDating(
  sessions: readonly Session[],
  /** The period the Result's case set states, when it does (case-day.ts): the card's period, not the span of the days that hold a session. */
  stated: { readonly from: string; readonly to: string } | undefined,
  sealTime: string | undefined,
): ComplianceDating {
  const seal = sealTime === undefined ? {} : { sealTime };
  if (stated !== undefined)
    return { ...buildDating(sessions), ...stated, stated: true, ...seal };
  const days = sessions
    .map((s) => s.day)
    .filter((d) => d !== NOT_STATED)
    .sort();
  return {
    ...buildDating(sessions),
    ...seal,
    ...(days.length === 0
      ? {}
      : { from: days[0]!, to: days[days.length - 1]! }),
  };
}

const num = (v: unknown): number | undefined =>
  typeof v === "number" && Number.isInteger(v) && v >= 0 ? v : undefined;
const len = (v: unknown): number | undefined =>
  Array.isArray(v) ? v.length : undefined;

/** `x-evaluation-suite`: one suite named by every cited case, else none (a mixed or partly unstated set names none). */
function readSuite(
  doc: ObjectValue | undefined,
): ComplianceStatements["suite"] {
  const x = doc?.["x-evaluation-suite"];
  if (!isObject(x) || !Array.isArray(x.suites) || x.suites.length !== 1)
    return undefined;
  if (num(x.cases_not_stating) !== 0) return undefined;
  const one = x.suites[0];
  if (!isObject(one)) return undefined;
  const name = asString(one.name);
  const cases = num(one.cases);
  if (name === undefined || cases === undefined) return undefined;
  const revision = asString(one.revision);
  return { name, cases, ...(revision === undefined ? {} : { revision }) };
}

/**
 * `x-deployment`: the producer's statement of the deployer and the agent under test. Each string is read on
 * its own, so one missing or not-a-string value leaves only its own line "not stated by the producer".
 */
function readDeployment(
  doc: ObjectValue | undefined,
): Pick<ComplianceStatements, "deployer" | "agentUnderTest"> {
  const x = doc?.["x-deployment"];
  if (!isObject(x)) return {};
  const deployer = nonEmpty(asString(x.deployer));
  const agentUnderTest = nonEmpty(asString(x.agent_under_test));
  return {
    ...(deployer === undefined ? {} : { deployer }),
    ...(agentUnderTest === undefined ? {} : { agentUnderTest }),
  };
}

const nonEmpty = (v: string | undefined): string | undefined =>
  v === undefined || v.trim() === "" ? undefined : v;

function readComparison(
  doc: ObjectValue | undefined,
): ComplianceComparison | undefined {
  const x = doc?.["x-case-set-comparison"];
  if (!isObject(x)) return undefined;
  const companionPack = asString(x.companion_pack);
  if (companionPack === undefined) return undefined;
  const result = asString(x.result);
  const note = asString(x.note);
  const members = isObject(x.members) ? x.members : undefined;
  const here = num(members?.here);
  const there = num(members?.there);
  const inBoth = num(members?.in_both);
  if (
    result === undefined ||
    typeof x.same_members !== "boolean" ||
    here === undefined ||
    there === undefined ||
    inBoth === undefined
  )
    // No Result was compared: only the producer's note is said.
    return {
      companionPack,
      sameMembers: false,
      here: 0,
      there: 0,
      inBoth: 0,
      ...(note === undefined ? {} : { note }),
    };
  return {
    companionPack,
    result,
    sameMembers: x.same_members,
    here,
    there,
    inBoth,
    ...optional("onlyHere", len(x.only_here)),
    ...optional("onlyThere", len(x.only_there)),
    ...optional("conversationDiffers", len(x.conversation_differs)),
  };
}

const optional = <K extends string>(
  key: K,
  v: number | undefined,
): Partial<Record<K, number>> =>
  v === undefined ? {} : ({ [key]: v } as Record<K, number>);

/** A disclosed case_bundle record (a case set's case), whose nested reports this card does not open. */
function isCaseBundle(
  records: ReadonlyMap<string, CitedRecord>,
  digest: string,
): boolean {
  const input = records.get(digest)?.agentInput;
  return (
    input?.state === "disclosed" &&
    isObject(input.payload) &&
    input.payload.record_type === "case_bundle"
  );
}

/** The labels a blind check's rating can carry that this page reads: the verdicts ER defines. */
const RATING_LABELS = new Set([
  "met",
  "not_met",
  "not_evaluable",
  "out_of_scope",
]);

/**
 * A cited rating as this page reads it: its human-rating/v1 body when
 * disclosed, `withheld` when the bundle does not disclose it, `unreadable`
 * when it is disclosed but is not a human-rating/v1 record or its label is
 * not one `RATING_LABELS` holds.
 */
type RatingRead =
  | {
      readonly state: "read";
      readonly body: ObjectValue;
      readonly label: string;
    }
  /** A human-rating/v1 record whose label this page does not read keeps its body, so the report it rated is still checked. */
  | { readonly state: "unreadable"; readonly body?: ObjectValue }
  | { readonly state: "withheld"; readonly body?: undefined };

function ratingOf(
  records: ReadonlyMap<string, CitedRecord>,
  digest: string,
): RatingRead {
  const record = records.get(digest);
  if (record === undefined) return { state: "withheld" };
  const input = record.carriedInput ?? record.agentInput;
  if (input.state !== "disclosed") return { state: "withheld" };
  if (
    !isObject(input.payload) ||
    input.payload.record_version !== "human-rating/v1"
  )
    return { state: "unreadable" };
  const label = asString(input.payload.label);
  return label !== undefined && RATING_LABELS.has(label)
    ? { state: "read", body: input.payload, label }
    : { state: "unreadable", body: input.payload };
}

/** Why a pair is not compared, or undefined when it is (`RegradePair.uncompared`). */
function reasonOf(
  judge: TestVerdict,
  rating: RatingRead,
): RegradeReason | undefined {
  if (rating.state !== "read") return rating.state;
  if (decided(judge) && decided(rating.label)) return undefined;
  if (judge === "failed" || judge === "unsupported") return "unverified";
  if (judge === "out_of_scope" || rating.label === "out_of_scope")
    return "out_of_scope";
  return "undecided";
}

/** A weekly check of the judge (core-strip.ts), not a requirement's evaluation. */
const CALIBRATION_CLAIM = "calibration";

const decided = (v: string | undefined): boolean =>
  v === "met" || v === "not_met";

/**
 * `x-human-regrades` (evidencebook-skills run_case_set.py): each pair is drawn
 * only when it checks against the sealed records: its judged claim is one this
 * card counts and cites the pair's `report` (or, on a case set, a case bundle:
 * then the link is the producer's statement, `checked: false`), its
 * `calibration_claim` is a calibration claim of this Result citing the
 * `rating`, the rating is not already in another pair, and, when the rating is
 * disclosed, the report it rated (`case.digest`) is the pair's `report`. A
 * pair that fails is `refused`, never drawn; a withheld rating is drawn with no
 * person's verdict.
 */
export function readRegrades(
  doc: ObjectValue | undefined,
  result: ResultRoot,
  claims: readonly ParsedClaim[],
): ComplianceRegrades | undefined {
  const x = doc?.["x-human-regrades"];
  if (!isObject(x)) return undefined;
  const state = asString(x.state);
  if (state === undefined) return undefined;
  const note = asString(x.note);
  const byId = new Map(claims.map((p) => [p.claim.id, p]));
  const pairs: RegradePair[] = [];
  let refused = 0;
  const refusedKeys = new Set<string>();
  const seen = new Set<string>();
  for (const pair of Array.isArray(x.pairs) ? x.pairs : []) {
    const claimId = isObject(pair) ? asString(pair.claim) : undefined;
    const rating = isObject(pair) ? asString(pair.rating) : undefined;
    const report = isObject(pair) ? asString(pair.report) : undefined;
    const calId = isObject(pair) ? asString(pair.calibration_claim) : undefined;
    const parsed = claimId === undefined ? undefined : byId.get(claimId);
    const cal = result.claims.find((c) => c.id === calId);
    const read: RatingRead =
      rating === undefined
        ? { state: "withheld" }
        : ratingOf(result.records, rating);
    const body = read.body;
    const rated = isObject(body?.case) ? asString(body.case.digest) : undefined;
    const cites = parsed?.claim.evidence ?? [];
    // The clause report the viewer opened from the case (payloads selected)
    // is the claim's first citation, under its nested id (case-nested.ts;
    // the conversation, when bound, follows it): compared by its inner id,
    // and any other record refuses the pair. Only a claim citing no opened
    // report falls back to its case bundle, where the link is the
    // producer's statement.
    const first = cites[0]?.digest;
    const opened =
      first !== undefined && isNestedRecord(first)
        ? shownRecordId(first)
        : undefined;
    const checked =
      report !== undefined &&
      (opened === undefined
        ? cites.some((e) => e.digest === report)
        : opened === report);
    const linked =
      checked ||
      (opened === undefined &&
        cites.some((e) => isCaseBundle(result.records, e.digest)));
    if (
      parsed === undefined ||
      parsed.claim.tier !== "judged" ||
      rating === undefined ||
      report === undefined ||
      seen.has(rating) ||
      !linked ||
      cal === undefined ||
      cal.type !== CALIBRATION_CLAIM ||
      !cal.evidence.some((e) => e.digest === rating) ||
      (body !== undefined && rated !== report)
    ) {
      refused += 1;
      if (parsed !== undefined) refusedKeys.add(parsed.obligationKey);
      continue;
    }
    seen.add(rating);
    const judge = drawnVerdict(parsed.claim);
    const uncompared = reasonOf(judge, read);
    pairs.push({
      claimId: parsed.claim.id,
      obligationKey: parsed.obligationKey,
      judge,
      ...(read.state === "read" ? { person: read.label } : {}),
      ...(typeof body?.rater_ref === "string" ? { rater: body.rater_ref } : {}),
      ...(() => {
        const pin = claimJudgePin(result.records, parsed.claim)?.digest;
        return pin === undefined ? {} : { judgePin: pin };
      })(),
      ...(uncompared === undefined ? {} : { uncompared }),
      checked,
    });
  }
  const compared = pairs.filter((p) => decided(p.judge) && decided(p.person));
  return {
    state,
    ...(note === undefined ? {} : { note }),
    pairs,
    refused,
    refusedKeys: [...refusedKeys],
    agreed: compared.filter((p) => p.judge === p.person).length,
    compared: compared.length,
    calibrationClaims: result.claims.filter(
      (c) => c.type === CALIBRATION_CLAIM && !c.later,
    ).length,
    ...sealedRatings(result),
  };
}

/** `readRegrades` over every requirement claim of a Result, for a page that builds no obligations model. */
export function regradesOfResult(
  doc: unknown,
  result: ResultRoot,
): ComplianceRegrades | undefined {
  return readRegrades(
    isObject(doc) ? doc : undefined,
    result,
    result.claims.flatMap((claim) => parseClaim(claim) ?? []),
  );
}

/**
 * The distinct records the Result's in-force calibration claims cite, less
 * each claim's calibration summary, as the calibration reader took it. A
 * claim the reader gave no reading (its summary withheld, absent or not
 * read) leaves its citations unsorted: which of them is the summary is not
 * known here, so the count is undefined (drawn "not stated"), never one too
 * many.
 */
function sealedRatings(
  result: ResultRoot,
): Pick<ComplianceRegrades, "sealedRatings" | "sealedUnknown"> {
  const readingOf = new Map(calibrationOf(result).map((r) => [r.claim, r]));
  const ratings = new Set<string>();
  for (const claim of result.claims) {
    if (claim.type !== CALIBRATION_CLAIM || claim.later) continue;
    const reading = readingOf.get(claim);
    if (reading === undefined)
      return { sealedRatings: undefined, sealedUnknown: "unread" };
    // A claim citing more than one summary reads "ambiguous" and names only
    // the first: which of its records are re-grades is then not known.
    if (reading.state === "ambiguous")
      return { sealedRatings: undefined, sealedUnknown: "ambiguous" };
    const summary = reading.summaryDigest;
    for (const { digest } of claim.evidence)
      if (digest !== summary) ratings.add(digest);
  }
  return { sealedRatings: ratings.size };
}

function buildStatements(
  result: ResultRoot,
  presentation: CompliancePresentation,
  claims: readonly ParsedClaim[],
  given: ComplianceGiven,
): ComplianceStatements {
  const doc = isObject(given.document) ? given.document : undefined;
  const suite = readSuite(doc);
  const deployment = readDeployment(doc);
  const comparison = readComparison(doc);
  const regrades = readRegrades(doc, result, claims);
  return {
    // The producer's stated as-of date when the Result carries one (ER 4.3, #1022).
    inEffectOn:
      result.applicabilityAsOf ?? utcDateOf(result.generatedAt) ?? NOT_STATED,
    inEffectStated: result.applicabilityAsOf !== undefined,
    ...(suite === undefined ? {} : { suite }),
    ...deployment,
    ...(given.judgeModel === undefined ? {} : { judgeModel: given.judgeModel }),
    ...(given.judgeModel !== undefined && given.judgeModelStated === true
      ? { judgeModelStated: true as const }
      : {}),
    ...(given.bundleRecords === undefined
      ? {}
      : { bundleRecords: given.bundleRecords }),
    ...(presentation.rubricVersion === undefined
      ? {}
      : { rubricVersion: presentation.rubricVersion }),
    ...(comparison === undefined ? {} : { comparison }),
    ...(regrades === undefined ? {} : { regrades }),
  };
}

/**
 * One obligation's sessions among `sessions`, by verdict (#943 block 6): each
 * session counts once, by sessionStatus's order: not met when any of its tests
 * under the obligation is, else could not be verified when any failed or is
 * unsupported, else not evaluable when any is, else met when any is.
 */
export function obligationSessionCounts(
  sessions: readonly Session[],
  obligation: ObligationModel,
): {
  met: number;
  notMet: number;
  unverified: number;
  notEvaluable: number;
  outOfScope: number;
} {
  const ids = new Set(obligation.rows.map((r) => r.criterionId));
  let met = 0;
  let notMet = 0;
  let notEvaluable = 0;
  let unverified = 0;
  let outOfScope = 0;
  for (const s of sessions) {
    const verdicts = s.tests
      .filter((t) => ids.has(t.criterionId))
      .map((t) => t.verdict);
    if (verdicts.includes("not_met")) notMet += 1;
    else if (verdicts.includes("failed") || verdicts.includes("unsupported"))
      unverified += 1;
    else if (verdicts.includes("not_evaluable")) notEvaluable += 1;
    else if (verdicts.includes("met")) met += 1;
    else if (verdicts.includes("out_of_scope")) outOfScope += 1;
  }
  return { met, notMet, unverified, notEvaluable, outOfScope };
}

/** What the card reads beside the Result root and its presentation block (#943). */
export interface ComplianceGiven {
  /** The verified Result document (chart-dataset.ts `resultDocument`), for its own `x-` statements. */
  readonly document?: unknown;
  /** The bundle's `records` count, when it carries a list. */
  readonly bundleRecords?: number;
  /** The one judge model the cited reports name and recompute (report-provenance.ts `tallyJudges`), else absent. */
  readonly judgeModel?: string;
  /** `judgeModel` rests in part on the producer's own `x-judge-pin` (`ComplianceStatements.judgeModelStated`). */
  readonly judgeModelStated?: true;
  /** What the judged claims' `x-spec-approval` says, where any states it. */
  readonly judgeApproval?: SpecApproval;
}

export function buildComplianceModel(
  result: ResultRoot,
  presentation: CompliancePresentation,
  given: ComplianceGiven = {},
): ComplianceModel {
  const { claims, pack } = countedClaims(result, presentation);
  // Obligations and tests in the order the claims first name them.
  const tests = new Map<string, string[]>();
  for (const p of claims) {
    const list = tests.get(p.obligationKey) ?? [];
    if (!list.includes(p.claim.requirementRef))
      list.push(p.claim.requirementRef);
    tests.set(p.obligationKey, list);
  }
  const testIds = [...tests.values()].flat();
  const sessions = buildSessions(result, claims, testIds);
  const mappings = new Map(presentation.obligations.map((o) => [o.key, o]));
  const obligations = [...tests.entries()].map(([key, ids]) => {
    const mapping = mappings.get(key);
    const rowMappings = new Map(
      (mapping?.rows ?? []).map((r) => [r.criterionId, r]),
    );
    return buildObligation(
      key,
      mapping,
      ids.map((id) =>
        buildRow(
          id,
          rowMappings.get(id),
          sealedWording(result, claims, id),
          sessions,
        ),
      ),
    );
  });
  return {
    regulation: presentation.regulation,
    pack,
    obligations,
    sessions,
    findings: buildFindings(obligations),
    totalSessions: sessions.length,
    dating: complianceDating(sessions, casePeriodOf(result), result.sealTime),
    runInfo: buildRunInfo(result, sessions),
    qualityProtocol:
      presentation.qualityProtocol === undefined
        ? undefined
        : { ...presentation.qualityProtocol },
    capsuleId: result.capsuleId,
    calibrationClaims: result.claims.filter((c) => c.type === CALIBRATION_CLAIM)
      .length,
    evaluations: claims.length,
    // The whole Result's, as the headline counts them (#1315).
    requirements: requirementCounts(result.claims),
    laterEvaluations: claims.some((p) => p.claim.later),
    statements: buildStatements(result, presentation, claims, given),
  };
}
