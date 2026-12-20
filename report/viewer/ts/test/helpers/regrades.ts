// SPDX-License-Identifier: BSD-3-Clause
// The producer's re-grade shape on the single EU Result
// (compliance-bundle.json), shared by the EU page's tests and the contract
// report's anti-hardcode case (capsule-viewer#943, #1020).

type Obj = Record<string, unknown>;

/** One blind re-grade: the judged claim, the report it rests on, and the rating record. */
export interface Regrade {
  readonly alias: string;
  readonly claim: string;
  readonly report: string;
  /** The rated report the record says, when it differs from the pair's. */
  readonly rated?: string;
  readonly label: string;
  /** Withheld: the record is cited but not disclosed. */
  readonly withheld?: boolean;
}

export const resultDoc = (source: Obj): Obj =>
  ((source.disclosures as Obj).result as Obj).agent_input as Obj;

/** result-root's shape check requires aggregate.buckets to partition every claim exactly once. */
export function rebuildBuckets(claims: Obj[]): Obj {
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
  };
  for (const claim of claims)
    buckets[claim.verdict as string]!.push(claim.id as string);
  return buckets;
}

/**
 * Gives `source` (the single-Result fixture) the producer's re-grade shape
 * (evidencebook-skills run_case_set.py, calibration_claims.py): one
 * calibration claim under the requirement contract's `-calibration@1`,
 * citing a calibration summary and each rating, a human-rating/v1 record per
 * rating, and the Result's `x-human-regrades` naming each pair.
 */
export function addRegrades(
  source: Obj,
  ratings: readonly Regrade[],
  state = "rated",
): Obj {
  const doc = resultDoc(source);
  const claims = doc.claims as Obj[];
  const records = source.records as Obj[];
  const disclosures = source.disclosures as Obj;
  records.push({ capsule_id: "cal-summary" });
  disclosures["cal-summary"] = {
    agent_input: {
      record_version: "calibration-summary/v1",
      record_id: "cal-summary",
      epistemic_type: "derived_metric",
      computed_at: "2026-09-21T00:00:00Z",
      clauses: [],
    },
  };
  for (const r of ratings) {
    records.push({ capsule_id: r.alias });
    if (r.withheld !== true)
      disclosures[r.alias] = {
        agent_input: {
          record_version: "human-rating/v1",
          label: r.label,
          case: { digest_alg: "SHA-256", digest: r.rated ?? r.report },
        },
      };
  }
  const evidence = ["cal-summary", ...ratings.map((r) => r.alias)].map(
    (digest) => ({ digest_alg: "SHA-256", digest }),
  );
  const calibration = {
    id: "calibration-2026-W38-cal",
    type: "calibration",
    contract_ref: "eu-ai-act-obligations-calibration@1",
    requirement_ref: "human-spot-check",
    tier: "recomputed",
    grade: "self-attested",
    sufficiency: "GAP",
    verdict: "not_evaluable",
    evidence,
    proofs: [],
    presentation: { kind: "disclosure", status: "INSUFFICIENT", evidence },
  };
  const all = [...claims, calibration];
  disclosures.result = {
    agent_input: {
      ...doc,
      claims: all,
      aggregate: {
        ...(doc.aggregate as Obj),
        buckets: rebuildBuckets(all),
      },
      "x-human-regrades": {
        state,
        pairs: ratings.map((r) => ({
          claim: r.claim,
          report: r.report,
          rating: r.alias,
          week: "week:2026-W38",
          calibration_claim: calibration.id,
        })),
        summaries: ["cal-summary"],
        unpaired_ratings: 0,
        note: "Each pair is a judged claim and a person's blind re-grade of the report it rests on.",
      },
    },
  };
  return source;
}
