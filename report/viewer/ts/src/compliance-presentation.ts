// SPDX-License-Identifier: BSD-3-Clause
/**
 * The EU AI Act obligations-report card's data: the producer's REGULATORY
 * MAPPING, built from the host's wording pack (contract-pack-text.ts). The
 * `eu-ai-act-obligations-report/v2` and `eu-ai-act-compliance/v1` blocks that
 * once carried it are no longer read (#97): per obligation its article, title, plain-language summary, applicability
 * and method; per test its short label, an optional not-evaluable note and
 * an optional finding template. A v1 template carries severity,
 * recommendation and owner; a v2 template carries what was observed and the
 * owner, never a grade or advice.
 *
 * Everything here is presentation, outside the signed records, and the
 * card labels it so. Which obligations and tests exist, every verdict and
 * count, each test's wording and tier, and the pack come from the sealed
 * claims and reports (compliance.ts), never from this block.
 */

/** The v1 finding template: the producer's grade and advice, and the owner. */
export interface ComplianceFindingV1 {
  readonly id: string;
  readonly severity: string;
  readonly recommendation: string;
  readonly ownerDue: string;
}

/** The v2 finding template: what was observed, and the owner. No grade, no advice. */
export interface ComplianceFindingV2 {
  readonly id: string;
  readonly observed: string;
  readonly ownerDue: string;
}

export type ComplianceFinding = ComplianceFindingV1 | ComplianceFindingV2;

export interface ComplianceRow {
  /** Where the bundle holds this row (a JSON pointer): what a value the page reads from it names (#533). */
  readonly at?: string;
  readonly criterionId: string;
  readonly name: string;
  /** The producer's one-line description of the test (v2 `desc`). */
  readonly desc?: string;
  /** The producer's own rule identifier for the test (v2 `rule_id`, evidencebook-skills#847 D). */
  readonly ruleId?: string;
  readonly notEvaluableNote?: string;
  readonly finding?: ComplianceFinding;
}

export interface ComplianceApplicability {
  readonly status: "in_force" | "future";
  readonly note: string;
}

export interface ComplianceObligation {
  /** Where the bundle holds this obligation (a JSON pointer). */
  readonly at?: string;
  /** Each judged term's pointer, in `judgedTerms` order. */
  readonly judgedTermsAt?: readonly string[];
  readonly key: string;
  readonly article: string;
  readonly title: string;
  readonly plain: string;
  readonly judgedTerms: readonly string[];
  readonly applicability: ComplianceApplicability;
  readonly method: string;
  readonly rows: readonly ComplianceRow[];
}

export interface ComplianceQualityProtocol {
  /** Where the bundle holds the protocol (a JSON pointer). */
  readonly at?: string;
  readonly protocol?: string;
  readonly cadence?: string;
  readonly note?: string;
}

export interface CompliancePresentation {
  /** Where the bundle holds the block (a JSON pointer). */
  readonly at?: string;
  readonly enabled: boolean;
  /** Built from the host's wording pack (contract-pack-text.ts), not read from a bundle block. */
  readonly fromPack?: true;
  /** Each text taken from the pack, only these are marked as the pack's. */
  readonly packTexts?: ReadonlySet<string>;
  /** Which finding template the pack's rows use: 1 carries severity, recommendation and owner; 2 what was observed and the owner. */
  readonly version: 1 | 2;
  readonly regulation: string;
  /** The pack's rubric version, one for the whole pack (v2 `rubric_version`, evidencebook-skills#847 D). */
  readonly rubricVersion?: string;
  readonly obligations: readonly ComplianceObligation[];
  readonly qualityProtocol?: ComplianceQualityProtocol;
}
