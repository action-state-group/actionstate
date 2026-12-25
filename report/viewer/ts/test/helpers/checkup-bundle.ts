// SPDX-License-Identifier: Apache-2.0
/**
 * Sealed `actionstate.checkup/v0` bundles for the Checkup module's tests
 * (actionstate#3187): one signed record whose `agent_input` is the counts, the
 * way the plugin seals them. Synthetic logs.
 */
import { sealEvidenceBundle, TEST_KEYS } from "./sealed-bundle.js";

export type Obj = Record<string, unknown>;

export const KIND = "actionstate.checkup/v0";

// Both records are the producer's own: counted by dealListInRange
// (deal/go/internal/deal/deal_list_range.go) over built logs and shaped as the
// plugin seals them, not written by hand, so their counts hold the producer's
// identities. OTHER differs from RECORD in the values the page draws.
export const RECORD: Obj = {
  anomalies: {
    acted_against_answer: 0,
    differs_from_check: 0,
    skipped_check: 0,
    unapproved_disclosure: 0,
    unapproved_representation: 0,
    unsealed_approval: 1,
  },
  checks: {
    verdicts: {
      deny: 1,
      pass: 11,
      pause: 4,
    },
    rules: {
      evaluated: 13,
      not_applicable: 0,
      not_configured: 1,
      not_evaluated: 1,
      partly_unanswered: 1,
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
  deals: 3,
  kind: "actionstate.checkup/v0",
  money: [
    {
      currency: "USD",
      spent_out_minor: 125050,
      refunded_in_minor: 0,
      sold_for_minor: 0,
    },
  ],
  outcomes: {
    bought: 2,
    sold: 0,
    called_off: 0,
    not_chosen: 0,
    open: 1,
  },
  sales: 0,
  source: {
    capsulectl: "capsulectl v9.9.9",
    deal_plugin: "v9.9.9",
  },
  spec_version: "actionstate.checkup/v0",
  told: [
    {
      class: "address",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "credential",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "email",
      recipients: 2,
      to_sellers: 2,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "home_address",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "id_document",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "name",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "other_contact",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "payment_card",
      recipients: 0,
      to_sellers: 0,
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
    {
      class: "pickup_area",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "pickup_location",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "verification_code",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
  ],
  window: {
    since: "2026-10-15T05:00:00Z",
    until: "2026-10-22T05:00:00Z",
  },
};

export const OTHER: Obj = {
  anomalies: {
    acted_against_answer: 3,
    differs_from_check: 0,
    skipped_check: 2,
    unapproved_disclosure: 0,
    unapproved_representation: 0,
    unsealed_approval: 0,
  },
  checks: {
    verdicts: {
      deny: 21,
      pass: 31,
      pause: 22,
    },
    rules: {
      evaluated: 64,
      not_applicable: 0,
      not_configured: 2,
      not_evaluated: 3,
      partly_unanswered: 5,
      unrecorded: 0,
    },
    rulesets: [
      {
        ruleset_id: "shop/rules/2",
        definition_digest: "beef0000111122223333",
        checks: 69,
      },
    ],
  },
  deals: 7,
  kind: "actionstate.checkup/v0",
  money: [
    {
      currency: "EUR",
      spent_out_minor: 777,
      refunded_in_minor: 0,
      sold_for_minor: 0,
    },
  ],
  outcomes: {
    bought: 6,
    sold: 0,
    called_off: 0,
    not_chosen: 0,
    open: 1,
  },
  sales: 0,
  source: {
    capsulectl: "capsulectl v8.8.8",
    deal_plugin: "v8.8.8",
  },
  spec_version: "actionstate.checkup/v0",
  told: [
    {
      class: "address",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "credential",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "email",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "home_address",
      recipients: 7,
      to_sellers: 7,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "id_document",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "name",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "other_contact",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "payment_card",
      recipients: 0,
      to_sellers: 0,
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
    {
      class: "pickup_area",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "pickup_location",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
    {
      class: "verification_code",
      recipients: 0,
      to_sellers: 0,
      to_buyers: 0,
      to_others: 0,
    },
  ],
  window: {
    since: "2026-10-14T05:00:00Z",
    until: "2026-10-21T05:00:00Z",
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
