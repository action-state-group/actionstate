// SPDX-License-Identifier: Apache-2.0
// Where an exchange's receipt stands, in the line beside the check button
// (Mesh-LLM/capsules-plugin#733). The receipt itself is drawn by receipt.ts.

import { part, type PaneNode, type PaneText } from "./pane-element.js";

export interface ReceiptStateInput {
  /** The receipt's case, when it has one. */
  readonly label: { readonly case: string; readonly text: PaneText } | null;
  readonly lines: readonly {
    readonly case: string | null;
    readonly text: PaneText;
  }[];
}

export function receiptState(input: ReceiptStateInput): readonly PaneNode[] {
  return [
    ...(input.label
      ? [
          part(
            "span",
            "receipt-label",
            { "data-receipt-case": input.label.case },
            input.label.text,
          ),
        ]
      : []),
    ...input.lines.map((line) =>
      part(
        "span",
        "receipt-line",
        { "data-receipt-case": line.case ?? undefined },
        line.text,
      ),
    ),
  ];
}
