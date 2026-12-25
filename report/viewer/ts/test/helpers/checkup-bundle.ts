// SPDX-License-Identifier: Apache-2.0
/**
 * Sealed `actionstate.checkup/v0` bundles for the Checkup module's tests
 * (actionstate#3187): one signed record whose `agent_input` is the counts, the
 * way the plugin seals them. Synthetic counts.
 */
import { sealEvidenceBundle, TEST_KEYS } from "./sealed-bundle.js";

export type Obj = Record<string, unknown>;

export const KIND = "actionstate.checkup/v0";

export const RECORD: Obj = {
  kind: KIND,
  spec_version: KIND,
  window: { since: "2026-10-15T05:00:00Z", until: "2026-10-22T05:00:00Z" },
  source: { capsulectl: "capsulectl v9.9.9", deal_plugin: "v9.9.9" },
  deals: 5,
  sales: 2,
  outcomes: { bought: 3, sold: 1, called_off: 1, not_chosen: 0, open: 1 },
  money: [
    {
      currency: "USD",
      spent_out_minor: 125050,
      refunded_in_minor: 0,
      sold_for_minor: 45000,
      sold_unpriced: 1,
    },
  ],
  told: [
    {
      class: "email",
      recipients: 2,
      to_sellers: 2,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "phone",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
  ],
  checks: {
    verdicts: { pass: 11, pause: 4, deny: 1 },
    rules: {
      evaluated: 13,
      partly_unanswered: 1,
      not_evaluated: 1,
      not_configured: 1,
      unrecorded: 0,
    },
    rulesets: [
      {
        ruleset_id: "asg/everyday/0.3.7",
        definition_digest: "c1ce0123456789abcdef",
        checks: 14,
      },
    ],
  },
  anomalies: {
    skipped_check: 0,
    acted_against_answer: 0,
    unsealed_approval: 1,
    differs_from_check: 0,
    unapproved_disclosure: 0,
    unapproved_representation: 0,
  },
};

export interface CheckupOptions {
  /** The root's agent_input (default RECORD). */
  readonly record?: unknown;
  /** Remove the root's agent_input (the record is withheld). */
  readonly withhold?: boolean;
  /** Do not sign the checkpoint. */
  readonly unsigned?: boolean;
  /** The root record's signature: made by another key than it names. */
  readonly badSignature?: boolean;
}

export async function checkupBundle(
  options: CheckupOptions = {},
): Promise<Obj> {
  const { bundle } = await sealEvidenceBundle(
    {
      root: "checkup",
      records: [{ capsule_id: "checkup", key_id: TEST_KEYS.a }],
      disclosures: {
        checkup: { agent_input: options.record ?? RECORD },
      },
    },
    {
      signCheckpoint: options.unsigned !== true,
      ...(options.badSignature === true
        ? { signWith: { checkup: "b" as const } }
        : {}),
    },
  );
  if (options.withhold === true) {
    const d = bundle["disclosures"] as Record<string, Obj>;
    for (const k of Object.keys(d)) delete d[k]!["agent_input"];
  }
  return bundle;
}
