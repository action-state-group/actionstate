// SPDX-License-Identifier: Apache-2.0
/**
 * Sealed `x-history-selection/v0` bundles for the History selection module's
 * tests (capsule-viewer#524 row 8): a signed outer bundle whose root record
 * discloses the holder's pick as its `agent_input`, with the picked deals
 * carried as payload-free `evidence-bundle/v2` copies in the extension block,
 * the way `capsulectl deal history` writes it. The outer bundle verifies in
 * every variant that breaks only the pick-to-deals correspondence.
 */
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { sealEvidenceBundle, TEST_KEYS } from "./sealed-bundle.js";

export type Obj = Record<string, unknown>;

export const EXTENSION = "x-history-selection/v0";

/** A payload-free deal copy: its records' times and effect statuses only. */
export const dealCopy = (
  records: readonly [string, string][],
  extra: Obj = {},
): Obj => ({
  bundle_kind: "evidence-bundle/v2",
  bundle_version: "2",
  disclosures: {},
  records: records.map(([time, status], i) => ({
    capsule_id: `r${i}`,
    timestamp: time,
    effect: { status },
  })),
  ...extra,
});

export const DEAL_A = "deal-00000000000000a1";
export const DEAL_B = "deal-00000000000000b2";
const COPIES: Record<string, Obj> = {
  [DEAL_A]: dealCopy([
    ["2026-08-30T10:00:00Z", "dispatched"],
    ["2026-08-30T10:05:00Z", "confirmed"],
  ]),
  [DEAL_B]: dealCopy([
    ["2026-09-02T09:00:00Z", "dispatched"],
    ["2026-09-02T09:30:00Z", "failed"],
  ]),
};

export interface PickOptions {
  /** The deals the pick names, in order (default both). */
  readonly deals?: readonly string[];
  /** Copies carried, by deal id (default the named deals' copies). */
  readonly carried?: Readonly<Record<string, Obj>>;
  /** Digest to seal for a deal instead of its copy's. */
  readonly digestOf?: Readonly<Record<string, string>>;
  readonly steps?: Readonly<Record<string, number>>;
  readonly audience?: string;
  readonly recipient?: string;
  /** Leave the sealed pick's selection out of sync with the block's. */
  readonly blockSelection?: unknown;
  /** Remove the root's agent_input from the bundle (the pick is withheld). */
  readonly withhold?: boolean;
  /** Do not sign the checkpoint. */
  readonly unsigned?: boolean;
  /** Members merged over the sealed pick (type, profile, ...). */
  readonly pick?: Obj;
  /** Members merged over the first selection entry (and the block's copy of it). */
  readonly entry?: Obj;
  /** Members merged over the extension block (selection_record, ...). */
  readonly block?: Obj;
  /** The root record's signature: made by another key than it names, or none. */
  readonly rootSignature?: "bad" | "none";
}

/** A bundle with the pick sealed, and the pick for the test to read. */
export async function pickBundle(
  options: PickOptions = {},
): Promise<{ bundle: Obj; selection: Obj[] }> {
  const deals = options.deals ?? [DEAL_A, DEAL_B];
  const carried =
    options.carried ?? Object.fromEntries(deals.map((d) => [d, COPIES[d]!]));
  const selection: Obj[] = [];
  for (const id of deals)
    selection.push({
      deal_id: id,
      bundle_digest:
        options.digestOf?.[id] ??
        (await jsonDigest(COPIES[id] ?? carried[id]!)),
      steps_after_checkpoint: options.steps?.[id] ?? 0,
    });
  if (options.entry !== undefined) Object.assign(selection[0]!, options.entry);
  const sealed = await sealEvidenceBundle(
    {
      root: "pick",
      records: [{ capsule_id: "pick", key_id: TEST_KEYS.a }],
      disclosures: {
        pick: {
          agent_input: {
            type: "history_selection",
            profile: EXTENSION,
            audience: options.audience ?? "history",
            recipient: options.recipient ?? "Sam, who is buying my bike",
            nonce: "0".repeat(64),
            selection,
            ...options.pick,
          },
        },
      },
      extensions: {
        [EXTENSION]: {
          selection_record: "pick",
          selection: options.blockSelection ?? selection,
          deals: carried,
          ...options.block,
        },
      },
    },
    {
      signCheckpoint: options.unsigned !== true,
      ...(options.rootSignature === "bad"
        ? { signWith: { pick: "b" as const } }
        : {}),
      ...(options.rootSignature === "none" ? { unsigned: ["pick"] } : {}),
    },
  );
  const bundle = sealed.bundle;
  if (options.withhold === true) {
    const d = bundle["disclosures"] as Record<string, Obj>;
    for (const k of Object.keys(d)) delete d[k]!["agent_input"];
  }
  return { bundle, selection };
}
