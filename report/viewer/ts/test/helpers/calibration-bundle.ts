// SPDX-License-Identifier: BSD-3-Clause
// The outcome report fixture with a calibration claim, for the calibration
// section's tests (capsule-viewer#556, #987).
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { sealEvidenceBundle } from "./sealed-bundle.js";

type Obj = Record<string, unknown>;

/** result-root's shape check requires aggregate.buckets to partition every claim exactly once. */
function rebuildBuckets(claims: Obj[]): Obj {
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
    ...(claims.some((c) => c.out_of_scope_allowed === true)
      ? { out_of_scope: [] }
      : {}),
  };
  for (const claim of claims)
    buckets[claim.verdict as string]!.push(claim.id as string);
  return buckets;
}

/**
 * test/testdata/outcome-report-bundle.json sealed with a calibration claim
 * citing one `summary` record (a payload that is or is not a valid
 * calibration-summary/v1), disclosed unless `summary` is undefined (the
 * claim then cites a summary the bundle does not carry, capsule-viewer#987).
 * `citedFor` gives further disclosed records (alias -> payload) the same
 * claim cites, from the source bundle (so a rating can name one of its cases).
 */
export async function calibrationBundle(
  summary: Obj | undefined,
  citedFor: (source: Obj) => Record<string, Obj> = () => ({}),
  /** The calibration claim's contract, from the requirement claims'. */
  calibrationRef: (contractRef: string) => string = (ref) =>
    `${ref.slice(0, ref.lastIndexOf("@"))}-calibration@1`,
  /** Change the unsealed source before it is sealed. */
  edit: (source: Obj) => void = () => {},
): Promise<Obj> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const cited = citedFor(source);
  for (const alias of ["cal-summary", ...Object.keys(cited)])
    (source.records as Obj[]).push({ capsule_id: alias });
  const digests = ["cal-summary", ...Object.keys(cited)].map((digest) => ({
    digest_alg: "SHA-256",
    digest,
  }));
  const calClaim = {
    id: "cal::summary",
    type: "calibration",
    contract_ref: calibrationRef((claims[0] as Obj).contract_ref as string),
    requirement_ref: "human-spot-check",
    tier: "recomputed",
    grade: "self-attested",
    sufficiency: "SATISFIED",
    verdict: "not_met",
    evidence: digests,
    proofs: [],
    presentation: {
      kind: "disclosure",
      status: "SATISFIED",
      evidence: digests,
    },
  };
  const allClaims = [...claims, calClaim];
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: allClaims,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(allClaims),
      },
    },
  };
  if (summary !== undefined)
    (source.disclosures as Obj)["cal-summary"] = { agent_input: summary };
  for (const [alias, payload] of Object.entries(cited))
    (source.disclosures as Obj)[alias] = { agent_input: payload };
  edit(source);
  return (await sealEvidenceBundle(source)).bundle;
}

export const SUMMARY = {
  record_version: "calibration-summary/v1",
  record_id: "cal-summary-1",
  epistemic_type: "derived_metric",
  computed_at: "2026-09-21T00:00:00Z",
  judge_pin: {
    type: "judge-pin",
    digest_alg: "SHA-256",
    digest: "a".repeat(64),
    citation_purpose: "calibrates",
  },
  clauses: [
    {
      clause_ref: "policy_compliance.refund",
      agreement: { k: 7, n: 9 },
      drift: { k: 1, n: 9 },
    },
    {
      clause_ref: "task_resolution.answered",
      agreement: { k: 0, n: 0 },
      drift: { k: 0, n: 0 },
    },
  ],
};
