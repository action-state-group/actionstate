// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#828: a fixture Result made case-set shaped. Each conversation
// cites its own `case_bundle` record (headers only) and the one `case_set`
// record, as evidencebook's `book result build` seals them; the clause
// reports are not cited, so none is in the page.
type Obj = Record<string, unknown>;

export const CASE_SET_ID = "case-set-828";
export const caseBundleId = (conversation: string): string =>
  `case-bundle-828:${conversation}`;

export function conversationsOf(source: Obj): string[] {
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  return [
    ...new Set((doc.claims as Obj[]).map((c) => String(c.id).split("::")[0]!)),
  ];
}

export function makeCaseSet(
  source: Obj,
  period?: { from: string; to: string },
): void {
  const disclosures = source.disclosures as Obj;
  const records = source.records as Obj[];
  const header = (record_type: string, statement: Obj): Obj => ({
    agent_input: { v: 1, record_type, statement },
  });
  for (const conversation of conversationsOf(source)) {
    records.push({ capsule_id: caseBundleId(conversation) });
    disclosures[caseBundleId(conversation)] = header("case_bundle", {
      record_version: "case_bundle/v1",
      case: conversation,
      payloads: "none",
    });
  }
  records.push({ capsule_id: CASE_SET_ID });
  disclosures[CASE_SET_ID] = header("case_set", {
    record_version: "case_set/v1",
    selection: { kind: "all", ...(period === undefined ? {} : { period }) },
  });
  const doc = (disclosures.result as Obj).agent_input as Obj;
  for (const claim of doc.claims as Obj[]) {
    const evidence = [
      {
        digest_alg: "SHA-256",
        digest: caseBundleId(String(claim.id).split("::")[0]!),
      },
      { digest_alg: "SHA-256", digest: CASE_SET_ID },
    ];
    claim.evidence = evidence;
    (claim.presentation as Obj).evidence = evidence;
  }
}

export const MOCK_MODEL =
  "jev-1.13.0 (mock backend, no model read the conversation)";

/** What a claim of the case set states as its judge pin: a mock or a live model, a pin whose digest is not its body's, or none. */
export type StatedPin = "mock" | "live" | "mismatch" | "none";

/** Put each claim's `x-judge-pin` as `kind(i)` says (evidencebook-skills' run_case_set.py states it on a judged claim). */
export async function statePins(
  source: Obj,
  kind: (i: number) => StatedPin,
): Promise<void> {
  const { jsonDigest } = await import(
    "@action-state-group/agent-action-capsule"
  );
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  for (const [i, claim] of (doc.claims as Obj[]).entries()) {
    const which = kind(i);
    if (which === "none") continue;
    const pin = {
      model_id: which === "mock" ? MOCK_MODEL : "judge-model-1.2.3",
      prompt_digest: "aa".repeat(32),
      axes_digest: "bb".repeat(32),
    };
    claim["x-judge-pin"] = {
      pin_digest:
        which === "mismatch"
          ? "cc".repeat(32)
          : await jsonDigest({
              model_id: pin.model_id,
              model_version: null,
              sampling_params: null,
              prompt_digest: pin.prompt_digest,
              axes_digest: pin.axes_digest,
            }),
      pin,
    };
  }
}
