// SPDX-License-Identifier: Apache-2.0
/**
 * The facts of a month report (actionstate#3655), read from the viewer's own
 * models: the groups model (compliance-view.ts) and the outcome model
 * (outcome-report-view.ts). No state is decided here that a model did not
 * already state.
 */

import type {
  BundleVerificationResult,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import type { OutcomeReportModel } from "@action-state-group/agent-action-capsule";

import { caseCount, casePeriodOf, isCaseSet } from "./case-day.js";
import type { ComplianceModel } from "./compliance.js";
import { witnessStatus, type WitnessStatus } from "./report-provenance.js";

/**
 * A month page is drawn at this many days of stated period and cases, or more.
 * 21 days, not 28: a report for the month so far states a period shorter than
 * the month (the accepted pages state 27 days), while a report of one or two
 * weeks keeps #3452's page.
 */
export const MONTH_DAYS = 21;
export const MONTH_MAX_DAYS = 366;
export const MONTH_CASES = 10;

export interface Period {
  readonly from: string;
  readonly to: string;
}

/** The days a stated period covers, both ends inclusive. */
export function periodDays(period: Period): number {
  const at = (day: string): number => Date.parse(`${day}T00:00:00Z`);
  return Math.round((at(period.to) - at(period.from)) / 86_400_000) + 1;
}

export function isMonthSize(period: Period, cases: number): boolean {
  const days = periodDays(period);
  // The calendar draws every day, so a longer period keeps the other page.
  return days >= MONTH_DAYS && days <= MONTH_MAX_DAYS && cases >= MONTH_CASES;
}

/** The period of a report drawn as a month page, or nothing: it keeps #3452's page. */
export function monthPeriodOf(result: ResultRoot): Period | undefined {
  if (!isCaseSet(result)) return undefined;
  const period = casePeriodOf(result);
  if (period === undefined) return undefined;
  return isMonthSize(period, caseCount(result)) ? period : undefined;
}

/**
 * The file's outside witness, from the same reading as the seal and the first
 * screen. A parent log's chain the page verified witnesses this log too, as
 * the witness row says (report-provenance.ts, #1471).
 */
export function monthWitness(
  bundle: unknown,
  verified: BundleVerificationResult,
  parentWitness?: object,
): WitnessStatus {
  const status = witnessStatus(bundle, verified);
  return status === "absent" && parentWitness !== undefined
    ? "verified"
    : status;
}

/** What the page says of the witness: "nobody else" only where none is in effect. */
export function monthWitnessFacts(
  witness: WitnessStatus,
  alone: string | undefined,
): { witness: WitnessStatus; alone?: string } {
  return witness === "absent" && alone !== undefined
    ? { witness, alone }
    : { witness };
}

export const STATES = [
  "not-met",
  "unchecked",
  "undecided",
  "unverified",
  "later",
  "met",
  "out-of-scope",
] as const;
export type State = (typeof STATES)[number];
export type Counts = Readonly<Record<State, number>>;

export function noCounts(): Record<State, number> {
  return Object.fromEntries(STATES.map((s) => [s, 0])) as Record<State, number>;
}

/** Checks in force: every one but those of a rule not yet in force. */
export function inForce(counts: Counts): number {
  return STATES.reduce((n, s) => (s === "later" ? n : n + counts[s]), 0);
}

export interface TierRow {
  readonly tier: string;
  readonly counts: Counts;
}

export interface Rule {
  readonly id: string;
  readonly label: string;
  readonly tiers: readonly TierRow[];
}

export interface Group {
  readonly key: string;
  /** The article the group cites, when its source states one. */
  readonly cite?: string;
  readonly title: string;
  readonly rules: readonly Rule[];
}

export function total(rules: readonly Rule[]): Counts {
  const sum = noCounts();
  for (const rule of rules)
    for (const tier of rule.tiers)
      for (const s of STATES) sum[s] += tier.counts[s];
  return sum;
}

export function ruleCounts(rule: Rule): Counts {
  return total([rule]);
}

/** A rule whose every check in force could not be checked. */
export function wholeUnchecked(rule: Rule): boolean {
  const c = ruleCounts(rule);
  return c.unchecked > 0 && c.unchecked === inForce(c) && c.later === 0;
}

/** A rule none of whose checks is in force yet. */
export function wholeLater(rule: Rule): boolean {
  const c = ruleCounts(rule);
  return c.later > 0 && inForce(c) === 0;
}

/**
 * Obligations, from the groups model. An undecided judged check is
 * "undecided"; any other undecided one is "unchecked", as the groups view
 * reads it (compliance-view.ts noneDecidedWords).
 */
export function groupsOfObligations(model: ComplianceModel): readonly Group[] {
  return model.obligations.map((obligation) => ({
    key: obligation.key,
    ...(obligation.mapped && obligation.article !== ""
      ? { cite: obligation.article }
      : {}),
    title: obligation.title,
    rules: obligation.rows.map((row) => ({
      id: row.criterionId,
      label: row.name,
      tiers: row.byTier.map((t) => {
        const counts = noCounts();
        counts.met = t.met;
        counts["not-met"] = t.notMet;
        counts[t.tier === "judged" ? "undecided" : "unchecked"] =
          t.notEvaluable;
        counts["out-of-scope"] = t.outOfScope;
        counts.later = t.notYetInForce;
        counts.unverified = t.unverified;
        return { tier: String(t.tier), counts };
      }),
    })),
  }));
}

/** The state of one conversation's criterion, or nothing when it did not apply. */
export function criterionState(
  verdict: string,
  tier: string,
): State | undefined {
  switch (verdict) {
    case "met":
      return "met";
    case "not_met":
      return "not-met";
    case "out_of_scope":
      return "out-of-scope";
    case "not_yet_in_force":
      return "later";
    case "failed":
    case "unsupported":
      return "unverified";
    case "not_evaluable":
      return tier === "judged" ? "undecided" : "unchecked";
    // A rule the Result holds no claim for: a gap, undecided as the lines view
    // counts it (outcome-report-view.ts). Never dropped, never "did not apply".
    case "no_claim":
      return "undecided";
    default:
      return undefined;
  }
}

/**
 * Every conversation of the lines model with all its criteria: those not yet in
 * force are kept apart there, and read as later whatever their verdict.
 */
export function conversationsOf(model: OutcomeReportModel) {
  return [...model.conversations, ...(model.notYetInForce ?? [])].map(
    (conversation) => ({
      ...conversation,
      criteria: [
        ...conversation.criteria,
        ...(conversation.notYetInForce ?? []).map((criterion) => ({
          ...criterion,
          verdict: "not_yet_in_force" as const,
        })),
      ],
    }),
  );
}

/** Rules, from the outcome model: one group per check, one rule per criterion. */
export function groupsOfLines(model: OutcomeReportModel): readonly Group[] {
  const seen = new Map<string, Map<string, Record<State, number>>>();
  for (const conversation of conversationsOf(model))
    for (const criterion of conversation.criteria) {
      const tier = criterion.claim?.tier ?? "";
      const state = criterionState(criterion.verdict, String(tier));
      if (state === undefined) continue;
      const id = `${criterion.checkId}.${criterion.criterionId}`;
      let tiers = seen.get(id);
      if (tiers === undefined) seen.set(id, (tiers = new Map()));
      let counts = tiers.get(String(tier));
      if (counts === undefined) tiers.set(String(tier), (counts = noCounts()));
      counts[state] += 1;
    }
  return model.terms.checks.map((check) => ({
    key: check.id,
    title: check.question,
    rules: check.criteria.flatMap((criterion) => {
      const id = `${check.id}.${criterion.id}`;
      const tiers = seen.get(id);
      return tiers === undefined
        ? []
        : [
            {
              id,
              label: criterion.label,
              tiers: [...tiers].map(([tier, counts]) => ({ tier, counts })),
            },
          ];
    }),
  }));
}
