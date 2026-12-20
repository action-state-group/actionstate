// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#1079: a fixture made case-set shaped whose first case also
// carries its conversation, so a case card has a transcript to draw.
import { caseBundleId, conversationsOf, makeCaseSet } from "./case-set.js";
import { withCarriedCapsule } from "./carried-capsule.js";
import { sealEvidenceBundle } from "./sealed-bundle.js";

type Obj = Record<string, unknown>;

export const CASE_SET_MESSAGES = [
  { role: "user", content: "CASE-SET-USER-TURN" },
  { role: "assistant", content: "CASE-SET-ASSISTANT-TURN" },
];

/**
 * Seal `source` as a case-set Result (every conversation dated, as the
 * `caseDays` render option does) whose first conversation's claim also
 * cites a carried capsule holding `CASE_SET_MESSAGES`. Returns the bundle,
 * the render options and that first conversation's id.
 */
export async function sealCaseSetWithTranscript(source: Obj): Promise<{
  bundle: Obj;
  options: Obj;
  conversation: string;
  /** The id of the record holding the conversation, as the card links it. */
  record: string;
}> {
  const conversations = conversationsOf(source);
  const conversation = conversations[0]!;
  const [benchmark, domain, task, trial] = conversation.split(":") as [
    string,
    string,
    string,
    string,
  ];
  makeCaseSet(source);
  const { carriedId } = await withCarriedCapsule(source, {
    case: {
      benchmark,
      domain,
      task_id: task.replace("task-", ""),
      trial: Number(trial.replace("trial-", "")),
    },
    agent_interaction: { messages: CASE_SET_MESSAGES },
  });
  // As the producer's case-set Results state them: a judged claim cites its
  // report first, here a record whose contents the copy withholds, and the
  // claims of the conversation cite its case record after it
  // (`claimsCitedCase`, which draws the transcript as "cited").
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  for (const claim of doc.claims as Obj[]) {
    const own = String(claim.id).split("::")[0]!;
    const report = `report-1079:${claim.id}`;
    (source.records as Obj[]).push({ capsule_id: report });
    const evidence = [
      { digest_alg: "SHA-256", digest: report },
      ...(claim.evidence as Obj[]),
    ];
    if (own === conversation && !evidence.some((e) => e.digest === carriedId))
      evidence.push({ digest_alg: "SHA-256", digest: carriedId });
    claim.evidence = evidence;
    (claim.presentation as Obj).evidence = evidence;
  }
  const { bundle, ids } = await sealEvidenceBundle(source);
  const caseDays: Record<string, string> = {};
  for (const c of conversations) caseDays[ids[caseBundleId(c)]!] = "2025-06-03";
  return { bundle, options: { caseDays }, conversation, record: carriedId };
}
