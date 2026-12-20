// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#791: a fixture's every claim also cites one more record, a
// `case_bundle` whose header states `payloads`. The record id is fixed so a
// test can tell it from the fixture's own evidence.
type Obj = Record<string, unknown>;

export const CASE_BUNDLE_ID = "case-bundle-791";

export function citeCaseBundle(
  source: Obj,
  payloads: "none" | "selected",
): void {
  const disclosures = source.disclosures as Obj;
  (source.records as Obj[]).push({ capsule_id: CASE_BUNDLE_ID });
  disclosures[CASE_BUNDLE_ID] = {
    agent_input: {
      v: 1,
      record_type: "case_bundle",
      statement: { record_version: "case_bundle/v1", case: "c", payloads },
    },
  };
  const doc = (disclosures.result as Obj).agent_input as Obj;
  for (const claim of doc.claims as Obj[])
    (claim.evidence as Obj[]).push({
      digest_alg: "SHA-256",
      digest: CASE_BUNDLE_ID,
    });
}
