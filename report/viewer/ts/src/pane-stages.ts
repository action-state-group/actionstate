// SPDX-License-Identifier: Apache-2.0
// The stages of a request split across machines (Mesh-LLM/capsules-plugin#733).

import {
  part,
  slot,
  tip,
  type PaneNode,
  type PaneText,
  type PaneTip,
} from "./pane-element.js";

export interface StageCell {
  readonly state: string;
  /** The stage's node, layers and mark. */
  readonly text: PaneText;
  /** What the state means, when the stage is not fine. */
  readonly words: string | null;
  readonly tip: PaneTip;
}

export interface StageHandoff {
  readonly state: string;
  readonly text: PaneText;
  readonly tip: PaneTip;
}

export type StagesInput =
  | { readonly view: "stage"; readonly headline: PaneText }
  | {
      readonly view: "requester";
      readonly label: string;
      readonly headline: PaneText;
      /** Whose word each cell's node is. */
      readonly cellsSource: string;
      readonly cells: readonly StageCell[];
      readonly handoffsLabel: string;
      readonly handoffs: readonly StageHandoff[];
      readonly terminalState: string;
      readonly terminalText: PaneText;
    };

/** Slots `cells-info` and `handoffs-info`: the host's explanations. */
export function stageStrip(input: StagesInput): PaneNode {
  if (input.view === "stage")
    return part(
      "p",
      "stage-row",
      { "data-split-stage-row": "true" },
      input.headline,
    );
  return part(
    "div",
    "stages",
    { role: "group", "aria-label": input.label, "data-split-strip": "true" },
    part("p", "stages-headline", {}, input.headline),
    part(
      "p",
      "stage-cells",
      {},
      part(
        "span",
        "stages-faint",
        { "data-stage-cells-source": "coordinator" },
        input.cellsSource,
      ),
      ...input.cells.map((cell, i) =>
        part(
          "span",
          "stage-cell",
          { "data-stage-cell": cell.state, tabindex: "0", ...tip(cell.tip) },
          i > 0 && part("span", "stages-faint", {}, "· "),
          cell.text,
          cell.words && part("span", "stage-cell-words", {}, " ", cell.words),
        ),
      ),
      slot("cells-info"),
    ),
    part(
      "p",
      "stage-handoffs",
      {},
      part("span", "stages-faint", {}, input.handoffsLabel),
      ...input.handoffs.map((handoff) =>
        part(
          "span",
          "stage-handoff",
          {
            "data-handoff": handoff.state,
            "data-tone": handoff.state,
            tabindex: "0",
            ...tip(handoff.tip),
          },
          handoff.text,
        ),
      ),
      part("span", "stages-faint", {}, "·"),
      part(
        "span",
        "stage-terminal",
        { "data-split-terminal-state": input.terminalState },
        input.terminalText,
      ),
      slot("handoffs-info"),
    ),
  );
}
