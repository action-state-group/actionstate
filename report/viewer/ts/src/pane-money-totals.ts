// SPDX-License-Identifier: Apache-2.0
// What a node's wallet paid and received, as totals the host worked out from
// its own records (Mesh-LLM/capsules-plugin#733). Nothing is summed here.

import { part, type PaneNode, type PaneText } from "./pane-element.js";

export interface MoneyTotal {
  readonly label: string;
  /** The amount in the recorded unit. */
  readonly amount: string;
  /** The same amount in another unit, set beside it, with its separator. */
  readonly also: PaneText | null;
}

export interface MoneyTotalsInput {
  readonly totals: readonly MoneyTotal[];
  /** The part of the totals no listed request accounts for. */
  readonly unlisted: PaneText | null;
  /** Each agreement whose spend passed its own cap. */
  readonly notices: readonly string[];
}

/** `null` when there is no total and no notice. */
export function moneyTotals(input: MoneyTotalsInput): PaneNode | null {
  if (input.totals.length === 0 && input.notices.length === 0) return null;
  return part(
    "div",
    "money",
    { "data-testid": "money-summary" },
    input.totals.length > 0 &&
      part(
        "p",
        "money-totals",
        {},
        ...input.totals.map((total) =>
          part(
            "span",
            "money-total",
            { "data-money-total": total.label },
            part("span", "money-label", {}, total.label, ": "),
            part(
              "span",
              "money-amount",
              {},
              total.amount,
              total.also && part("span", "money-also", {}, total.also),
            ),
          ),
        ),
      ),
    input.unlisted &&
      part(
        "p",
        "money-unlisted",
        { "data-money-unlisted": "true" },
        input.unlisted,
      ),
    ...input.notices.map((notice) =>
      part(
        "p",
        "money-notice",
        { role: "alert", "data-over-cap-notice": "true" },
        notice,
      ),
    ),
  );
}
