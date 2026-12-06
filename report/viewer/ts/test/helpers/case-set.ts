// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#828: a fixture Result made case-set shaped. Each conversation
// cites its own `case_bundle` record (headers only) and the one `case_set`
// record, as evidencebook's `book result build` seals them; the clause
// reports are not cited, so none is in the page.
import { createHash } from "node:crypto";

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
  /** The time each case_bundle header says it was committed (evidencebook's header carries one); absent by default. */
  committedAt?: (conversation: string) => string | undefined,
): void {
  const disclosures = source.disclosures as Obj;
  const records = source.records as Obj[];
  const header = (
    record_type: string,
    statement: Obj,
    extra: Obj = {},
  ): Obj => ({
    agent_input: { v: 1, record_type, ...extra, statement },
  });
  for (const conversation of conversationsOf(source)) {
    records.push({ capsule_id: caseBundleId(conversation) });
    const at = committedAt?.(conversation);
    disclosures[caseBundleId(conversation)] = header(
      "case_bundle",
      {
        record_version: "case_bundle/v1",
        case: conversation,
        payloads: "none",
      },
      at === undefined ? {} : { committed_at: at },
    );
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

/**
 * capsule-viewer#862: what is wrong with one case's nested bundle, if anything.
 *
 * - `commitment`: the bytes held do not hash to the header's payload commitment;
 * - `digest`: the statement's `bundle_digest` is not the bundle's own;
 * - `checkpoint`: the statement lists another entry count than the checkpoint;
 * - `log` and `root`: the statement names another log id, or another root, than the checkpoint;
 * - `case`: the nested bundle is rooted at another case than the statement's;
 * - `verify`: a disclosed conversation was altered after sealing (the bundle
 *   no longer verifies);
 * - `other-case`: the case's reports name another case (`case_id`) and its
 *   conversation record is another case's;
 * - `wrong-conversation`: the reports name this case but the conversation
 *   record they point at is another case's;
 * - `duplicate`: a case has two reports for one criterion;
 * - `contract`: every report of the case states another contract than the claim.
 */
export type CaseFault =
  | "commitment"
  | "digest"
  | "checkpoint"
  | "log"
  | "root"
  | "case"
  | "verify"
  | "other-case"
  | "wrong-conversation"
  | "duplicate"
  | "contract";

export interface NestedOptions {
  /** How many cases (in `conversationsOf` order) get a nested bundle; the rest stay as `makeCaseSet` left them. */
  readonly cases: number;
  /** What the case bundles say they carry. Default "selected". */
  readonly payloads?: "selected" | "none";
  /** A case's fault, by its index. */
  readonly fault?: (index: number) => CaseFault | undefined;
  /** A case's committed contact (`field_commitments.counterparty_ref`, 64 hex) on its subject root, by its index. */
  readonly contact?: (index: number) => string | undefined;
}

/** The text a case's conversation says, distinct per case so a page cannot show one case's as another's. */
export const transcriptOf = (conversation: string): string[] => [
  "Hi! How can I help you today?",
  `I am the customer of ${conversation} and I want my refund`,
];

function caseObject(conversation: string): Obj {
  const m = /^([a-z0-9]+):([a-z0-9]+):task-(\d+):trial-(\d+)$/u.exec(
    conversation,
  )!;
  return {
    benchmark: m[1],
    domain: m[2],
    task_id: m[3],
    trial: Number(m[4]),
  };
}

const base64url = (bytes: Uint8Array): string =>
  Buffer.from(bytes).toString("base64url");

/**
 * Put each of the first `options.cases` cases' reports and conversation into a
 * nested evidence bundle held in the `case_bundle` record's payload, as
 * evidencebook's `book case set seal` does: the outer record's header commits
 * to the bytes; the bundle is signed at a checkpoint the statement lists.
 * Call after `makeCaseSet` and before sealing the outer bundle.
 */
export async function nestCases(
  source: Obj,
  options: NestedOptions,
): Promise<void> {
  const { sealEvidenceBundle } = await import("./sealed-bundle.js");
  const { buildVerifiedBundleContext } = await import(
    "@action-state-group/agent-action-capsule"
  );
  const disclosures = source.disclosures as Obj;
  const doc = (disclosures.result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  const conversations = conversationsOf(source);
  const payloads: Obj = {};
  const extensions = (source.extensions ??= {}) as Obj;
  extensions["evidencebook/payloads"] = payloads;
  for (const [index, conversation] of conversations
    .slice(0, options.cases)
    .entries()) {
    const fault = options.fault?.(index);
    const other = conversations[(index + 1) % conversations.length]!;
    const logId = `base/case/urn:${conversation}`;
    const records: Obj[] = [{ capsule_id: "root" }];
    const nested: Obj = {
      root: "root",
      records,
      disclosures: {
        root: {
          agent_input: {
            v: 1,
            record_type: "subject_root",
            seq: 1,
            statement: {
              membership: "log",
              subject_id: `urn:${fault === "case" ? other : conversation}`,
              subject_kind: "case",
            },
            ...(options.contact?.(index) === undefined
              ? {}
              : {
                  field_commitments: {
                    counterparty_ref: options.contact(index),
                  },
                }),
          },
        },
      } as Obj,
      completeness_certificate: { log_id: logId },
    };
    const held = nested.disclosures as Obj;
    // The conversation: its own capsule, which the reports name.
    records.push({ capsule_id: "conversation" });
    // The conversation record is another case's under these two faults: its
    // text and case fields.
    const said =
      fault === "other-case" || fault === "wrong-conversation"
        ? other
        : conversation;
    held.conversation = {
      agent_input: {
        agent_interaction: {
          messages: transcriptOf(said).map((content, i) => ({
            role: i % 2 === 0 ? "assistant" : "user",
            content,
          })),
        },
        case: caseObject(said),
      },
    };
    let n = 0;
    for (const claim of claims) {
      if (String(claim.id).split("::")[0] !== conversation) continue;
      const times = fault === "duplicate" && n === 0 ? 2 : 1;
      for (let k = 0; k < times; k++) {
        const alias = `report-${n}-${k}`;
        n += 1;
        records.push({ capsule_id: alias });
        held[alias] = {
          agent_input: {
            record_type: "clause-report/v1",
            case_id: fault === "other-case" ? other : conversation,
            clause_id: claim.requirement_ref,
            contract_ref:
              fault === "contract"
                ? "other-contract@9"
                : (claim.contract_ref as string),
            epistemic_type: "semantic_judgment",
            judge_pin_digest: "dd".repeat(32),
            rationale: `the reasons of ${conversation} for ${String(claim.requirement_ref)}${k === 1 ? " (second)" : ""}`,
            source_capsule_id: "conversation",
            verdict: claim.verdict,
          },
        };
      }
    }
    const sealed = await sealEvidenceBundle(nested, { signCheckpoint: true });
    if (fault === "verify") {
      const id = sealed.ids.conversation!;
      const entry = (sealed.bundle.disclosures as Obj)[id] as Obj;
      (entry.agent_input as Obj).case = {
        ...((entry.agent_input as Obj).case as Obj),
        trial: 99,
      };
    }
    const bytes = new TextEncoder().encode(JSON.stringify(sealed.bundle));
    const commitment = createHash("sha256").update(bytes).digest("hex");
    const verified = await buildVerifiedBundleContext(sealed.bundle);
    const checkpoint = sealed.bundle.checkpoint as Obj;
    const header = (disclosures[caseBundleId(conversation)] as Obj)
      .agent_input as Obj;
    header.payload_commitments = [commitment];
    header.statement = {
      record_version: "case_bundle/v1",
      case: `urn:${conversation}`,
      log_id: fault === "log" ? "base/case/other" : logId,
      // The case book's records, counted from the bundle, not the checkpoint.
      entries:
        fault === "checkpoint" ? 99 : (sealed.bundle.records as Obj[]).length,
      root: fault === "root" ? "ab".repeat(32) : checkpoint.root,
      payloads: options.payloads ?? "selected",
      bundle_digest:
        fault === "digest"
          ? "ee".repeat(32)
          : verified.verification.bundleDigest,
    };
    payloads[commitment] = base64url(
      fault === "commitment"
        ? new TextEncoder().encode(JSON.stringify({ ...sealed.bundle, x: 1 }))
        : bytes,
    );
  }
}
