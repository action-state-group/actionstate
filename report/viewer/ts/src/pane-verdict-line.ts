// SPDX-License-Identifier: Apache-2.0
// One line about a referee's verdict on an exchange (Mesh-LLM/capsules-plugin#733).

import { part, slot, type PaneNode, type PaneText } from "./pane-element.js";

export interface VerdictLineInput {
  readonly direction: "delivered" | "issued";
  readonly text: PaneText;
  /** The verdict found the reader's own answer contradicted. */
  readonly againstReader: boolean;
  /** How many verdicts there are, when there is more than one. */
  readonly count?: PaneText | undefined;
}

/** Slot `open-verdict`: the host's control that opens the record. */
export function verdictLine(input: VerdictLineInput): PaneNode {
  return part(
    "p",
    "verdict-line",
    {
      "data-row-verdict": input.direction,
      "data-tone": input.againstReader ? "bad" : "muted",
    },
    part("span", "verdict-text", {}, input.text),
    input.count !== undefined &&
      part(
        "span",
        "verdict-count",
        { "data-row-verdict-count": "true" },
        input.count,
      ),
    slot("open-verdict"),
  );
}
