// SPDX-License-Identifier: Apache-2.0
// The payment lines of an exchange: the payer's, the provider's and the
// recorded steps (Mesh-LLM/capsules-plugin#733). Amounts arrive as the words to
// print; nothing is summed or converted here.

import {
  part,
  tip,
  type PaneNode,
  type PaneText,
  type PaneTip,
} from "./pane-element.js";

export interface PaymentBadge {
  readonly text: string;
  readonly tone: string;
  readonly tip: PaneTip;
}

export interface PaymentLineInput {
  readonly label: string;
  readonly stateKey: string;
  readonly chip: PaymentBadge;
  readonly state: PaymentBadge;
  /** What the other side's book is, as far as this one can say. */
  readonly providerBook: { readonly text: string; readonly tip: PaneTip };
  /** Amounts and notes, in the order they are read; absent ones left out. */
  readonly walletPaid: PaneText | null;
  readonly finalAmount: PaneText | null;
  readonly depositKept: string | null;
  readonly termsNote: string | null;
}

const badge = (value: PaymentBadge): PaneNode =>
  part(
    "span",
    "badge",
    { "data-tone": value.tone, ...tip(value.tip) },
    value.text,
  );

export function paymentLine(input: PaymentLineInput): PaneNode {
  return part(
    "div",
    "payment",
    {
      role: "group",
      "aria-label": input.label,
      "data-settlement-state": input.stateKey,
    },
    badge(input.chip),
    badge(input.state),
    part(
      "span",
      "payment-faint",
      tip(input.providerBook.tip),
      input.providerBook.text,
    ),
    input.walletPaid && part("span", "payment-amount", {}, input.walletPaid),
    input.finalAmount && part("span", "payment-amount", {}, input.finalAmount),
    input.depositKept && part("span", "payment-note", {}, input.depositKept),
    input.termsNote && part("span", "payment-faint", {}, input.termsNote),
  );
}

export interface ProviderPaymentLineInput {
  readonly label: string;
  readonly stateKey: string;
  readonly served: PaymentBadge;
  readonly state: PaymentBadge;
  readonly whoPaid: PaneText;
  readonly delivered: PaneText | null;
  readonly termsNote: string | null;
}

export function providerPaymentLine(input: ProviderPaymentLineInput): PaneNode {
  return part(
    "div",
    "payment",
    {
      role: "group",
      "aria-label": input.label,
      "data-provider-settlement-state": input.stateKey,
    },
    badge(input.served),
    badge(input.state),
    part("span", "payment-note", {}, input.whoPaid),
    input.delivered && part("span", "payment-amount", {}, input.delivered),
    input.termsNote && part("span", "payment-faint", {}, input.termsNote),
  );
}

export interface PaymentRecordLine {
  readonly phase: string;
  readonly source: { readonly text: string; readonly tip: PaneTip };
  readonly amount: PaneText | null;
  /** The short id to print and the whole payment hash. */
  readonly payment: { readonly text: PaneText; readonly hash: string } | null;
  readonly walletNote: PaneText | null;
  readonly referenceNote: string | null;
}

export interface PaymentRecordsInput {
  readonly label: string;
  readonly heading: string;
  readonly records: readonly PaymentRecordLine[];
}

/** `null` when there is no record. */
export function paymentRecords(input: PaymentRecordsInput): PaneNode | null {
  if (input.records.length === 0) return null;
  return part(
    "div",
    "payment-records",
    { role: "group", "aria-label": input.label },
    part("p", "payment-records-heading", {}, input.heading),
    part(
      "ul",
      "payment-records-list",
      {},
      ...input.records.map((record) =>
        part(
          "li",
          "payment-record",
          { "data-settlement-entry": record.phase },
          part("span", "payment-phase", {}, record.phase),
          part(
            "span",
            "payment-source",
            tip(record.source.tip),
            record.source.text,
          ),
          record.amount && part("span", "payment-amount", {}, record.amount),
          record.payment &&
            part(
              "span",
              "payment-hash",
              { title: record.payment.hash },
              record.payment.text,
            ),
          record.walletNote &&
            part("span", "payment-amount", {}, record.walletNote),
          record.referenceNote &&
            part("span", "payment-faint", {}, record.referenceNote),
        ),
      ),
    ),
  );
}
