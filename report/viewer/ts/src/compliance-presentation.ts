// SPDX-License-Identifier: BSD-3-Clause
/**
 * `eu-ai-act-obligations-report/v2` (and its earlier name
 * `eu-ai-act-compliance/v1`, still read for reports already sealed) typed
 * extension: opts a verified Result v0
 * bundle into the EU AI Act obligations-report card, read only after the
 * bundle verified, and carries the producer's REGULATORY MAPPING for it:
 * per obligation its article, title, plain-language summary, applicability
 * and method; per test its short label, an optional not-evaluable note and
 * an optional finding template. A v1 template carries severity,
 * recommendation and owner; a v2 template carries what was observed and the
 * owner, never a grade or advice.
 *
 * Everything read here is presentation, outside the signed records, and the
 * card labels it so. Which obligations and tests exist, every verdict and
 * count, each test's wording and tier, and the pack come from the sealed
 * claims and reports (compliance.ts), never from this block.
 */

function object(value: unknown): Record<string, unknown> | undefined {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function str(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

function strArray(value: unknown): readonly string[] {
  return Array.isArray(value)
    ? value.filter((v): v is string => typeof v === "string")
    : [];
}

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

/** The extension key a block of this version sits under. */
export const COMPLIANCE_KEY_V1 = "eu-ai-act-compliance/v1";
export const COMPLIANCE_KEY_V2 = "eu-ai-act-obligations-report/v2";
type ComplianceKey = typeof COMPLIANCE_KEY_V1 | typeof COMPLIANCE_KEY_V2;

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
  /** Which template's block this was read from: 1 for `eu-ai-act-compliance/v1`, 2 for `eu-ai-act-obligations-report/v2`. */
  readonly version: 1 | 2;
  readonly regulation: string;
  /** The pack's rubric version, one for the whole pack (v2 `rubric_version`, evidencebook-skills#847 D). */
  readonly rubricVersion?: string;
  readonly obligations: readonly ComplianceObligation[];
  readonly qualityProtocol?: ComplianceQualityProtocol;
}

function readFinding(
  value: unknown,
  key: ComplianceKey,
): ComplianceFinding | undefined {
  const obj = object(value);
  const id = str(obj?.id);
  const ownerDue = str(obj?.owner_due);
  if (key === COMPLIANCE_KEY_V2) {
    // A v2 finding states what was observed. A severity or recommendation a
    // producer still writes there is not read: a v2 report draws no grade.
    const observed = str(obj?.observed);
    if (id === undefined || observed === undefined || ownerDue === undefined)
      return undefined;
    return { id, observed, ownerDue };
  }
  const severity = str(obj?.severity);
  const recommendation = str(obj?.recommendation);
  if (
    id === undefined ||
    severity === undefined ||
    recommendation === undefined ||
    ownerDue === undefined
  )
    return undefined;
  return { id, severity, recommendation, ownerDue };
}

function readRow(
  value: unknown,
  key: ComplianceKey,
  at?: string,
): ComplianceRow | undefined {
  const obj = object(value);
  const criterionId = str(obj?.criterion_id);
  const name = str(obj?.name);
  if (criterionId === undefined || name === undefined) return undefined;
  const notEvaluableNote = str(obj?.not_evaluable_note);
  const desc = str(obj?.desc);
  const ruleId = str(obj?.rule_id);
  const finding =
    obj?.finding === undefined ? undefined : readFinding(obj.finding, key);
  return {
    ...(at === undefined ? {} : { at }),
    criterionId,
    name,
    ...(desc === undefined ? {} : { desc }),
    ...(ruleId === undefined ? {} : { ruleId }),
    ...(notEvaluableNote === undefined ? {} : { notEvaluableNote }),
    ...(finding === undefined ? {} : { finding }),
  };
}

function readApplicability(
  value: unknown,
): ComplianceApplicability | undefined {
  const obj = object(value);
  const status =
    obj?.status === "in_force" || obj?.status === "future"
      ? obj.status
      : undefined;
  const note = str(obj?.note);
  if (status === undefined || note === undefined) return undefined;
  return { status, note };
}

function readObligation(
  value: unknown,
  extension: ComplianceKey,
  at?: string,
): ComplianceObligation | undefined {
  const obj = object(value);
  const key = str(obj?.key);
  const article = str(obj?.article);
  const title = str(obj?.title);
  const plain = str(obj?.plain);
  const method = str(obj?.method);
  const applicability = readApplicability(obj?.applicability);
  if (
    key === undefined ||
    article === undefined ||
    title === undefined ||
    plain === undefined ||
    method === undefined ||
    applicability === undefined
  )
    return undefined;
  const rows = Array.isArray(obj?.rows)
    ? obj.rows.flatMap((r, j): ComplianceRow[] => {
        const row = readRow(
          r,
          extension,
          at === undefined ? undefined : `${at}/rows/${j}`,
        );
        return row === undefined ? [] : [row];
      })
    : [];
  const terms = Array.isArray(obj?.judged_terms) ? obj.judged_terms : [];
  return {
    ...(at === undefined
      ? {}
      : {
          at,
          judgedTermsAt: terms.flatMap((t, j) =>
            typeof t === "string" ? [`${at}/judged_terms/${j}`] : [],
          ),
        }),
    key,
    article,
    title,
    plain,
    judgedTerms: strArray(obj?.judged_terms),
    applicability,
    method,
    rows,
  };
}

function readQualityProtocol(
  value: unknown,
): ComplianceQualityProtocol | undefined {
  const obj = object(value);
  if (obj === undefined) return undefined;
  const protocol = str(obj.protocol);
  const cadence = str(obj.cadence);
  const note = str(obj.note);
  if (protocol === undefined && cadence === undefined && note === undefined)
    return undefined;
  return {
    ...(protocol === undefined ? {} : { protocol }),
    ...(cadence === undefined ? {} : { cadence }),
    ...(note === undefined ? {} : { note }),
  };
}

/**
 * The block under one key, read as that key's version and no other: the
 * engaged test of each extension kind (a block its reader declines is absent).
 */
export function readComplianceBlock(
  bundle: unknown,
  key: ComplianceKey,
): CompliancePresentation | undefined {
  const top = object(bundle);
  const extensions = object(top?.extensions);
  const block = object(extensions?.[key]);
  if (block === undefined || block.enabled !== true) return undefined;
  const regulation = str(block.regulation) ?? "Regulation (EU) 2024/1689";
  const obligations = Array.isArray(block.obligations)
    ? block.obligations.flatMap((o, i): ComplianceObligation[] => {
        const obligation = readObligation(
          o,
          key,
          `/extensions/${key.replace(/~/gu, "~0").replace(/\//gu, "~1")}/obligations/${i}`,
        );
        return obligation === undefined ? [] : [obligation];
      })
    : [];
  // Absent is never pass: a block with `enabled: true` but zero recognizable
  // obligations is not a usable card -- treated the same as not enabled at
  // all, falling back to the generic Result page rather than rendering an
  // empty shell.
  if (obligations.length === 0) return undefined;
  const qualityProtocol = readQualityProtocol(block.quality_protocol);
  const rubricVersion = str(block.rubric_version);
  const blockAt = `/extensions/${key.replace(/~/gu, "~0").replace(/\//gu, "~1")}`;
  return {
    at: blockAt,
    enabled: true,
    version: key === COMPLIANCE_KEY_V2 ? 2 : 1,
    regulation,
    ...(rubricVersion === undefined ? {} : { rubricVersion }),
    obligations,
    ...(qualityProtocol === undefined
      ? {}
      : {
          qualityProtocol: {
            ...qualityProtocol,
            at: `${blockAt}/quality_protocol`,
          },
        }),
  };
}

/**
 * The block the card draws: the v2 block when its reader accepts it, else the
 * v1 block of a report sealed before the rename.
 */
export function readCompliancePresentation(
  bundle: unknown,
): CompliancePresentation | undefined {
  return (
    readComplianceBlock(bundle, COMPLIANCE_KEY_V2) ??
    readComplianceBlock(bundle, COMPLIANCE_KEY_V1)
  );
}
