// SPDX-License-Identifier: Apache-2.0
// Two machines asked the same request, side by side with the referee
// (Mesh-LLM/capsules-plugin#733). Every verdict word is input: nothing is
// compared or judged here.

import {
  part,
  slot,
  tip,
  type PaneNode,
  type PaneText,
  type PaneTip,
} from "./pane-element.js";

export interface BracketPill {
  readonly text: string;
  readonly tone: "good" | "bad" | "muted";
  /** A dot before the words. */
  readonly dot?: boolean;
}

export interface BracketMachine {
  readonly label: string;
  readonly id: string;
  readonly fullId: string | null;
  readonly facts: string;
  readonly pill: BracketPill | null;
}

export interface BracketInput {
  readonly label: string;
  readonly testId: string;
  readonly swapCaught: boolean;
  readonly title: string;
  readonly pairId: string;
  readonly fullPairId: string;
  /** `machine` is null when the pair has no recorded time. */
  readonly time: { readonly machine: string | null; readonly text: string };
  /** With `explained`, the badge and the slot `badge-info` share a wrapper. */
  readonly badge: (BracketPill & { readonly explained?: boolean }) | null;
  readonly sentence: PaneText;
  readonly machines: readonly BracketMachine[];
  readonly referee:
    | {
        readonly label: string;
        readonly asked: true;
        readonly id: string;
        readonly fullId: string | null;
        readonly reran: string;
        /** The verdict's id after its label, or that none is recorded. */
        readonly verdict:
          | { readonly label: string; readonly id: PaneText }
          | { readonly missing: string };
        readonly hasRecord: boolean;
      }
    | { readonly label: string; readonly asked: false; readonly text: string };
  readonly compare: {
    readonly state: string;
    readonly text: string;
    readonly tip: PaneTip;
  };
  readonly parameters: string | null;
  readonly pairSentence: string;
  readonly footnote: string | null;
}

function headBadge(badge: BracketInput["badge"]): PaneNode | null {
  if (badge === null) return null;
  const drawn = pill(badge);
  return badge.explained
    ? part("span", "badge-group", {}, drawn, slot("badge-info"))
    : drawn;
}

const pill = (value: BracketPill): PaneNode =>
  part(
    "span",
    "badge",
    { "data-tone": value.tone, "data-dot": value.dot ? "true" : undefined },
    value.text,
  );

/**
 * Slots `header-info`, `badge-info`, `rows`, `signature`, `parameters-info`,
 * `actions` and `diff`.
 */
export function twinBracket(input: BracketInput): PaneNode {
  const { referee } = input;
  const column = (label: string, ...children: (PaneNode | false | null)[]) =>
    part(
      "div",
      "bracket-column",
      { "data-twin-column": label },
      part("p", "bracket-column-label", {}, label),
      ...children,
    );
  return part(
    "div",
    "bracket",
    {
      role: "group",
      "aria-label": input.label,
      "data-testid": input.testId,
      "data-swap-caught": input.swapCaught ? "true" : undefined,
    },
    part(
      "div",
      "bracket-head",
      {},
      part(
        "div",
        "bracket-title-row",
        {},
        part(
          "p",
          "bracket-title",
          {},
          part("span", "bracket-name", {}, input.title),
          part("span", "bracket-dot", {}, " · "),
          part("span", "bracket-id", { title: input.fullPairId }, input.pairId),
          part("span", "bracket-dot", {}, " · "),
          part(
            "time",
            "bracket-time",
            { datetime: input.time.machine ?? undefined },
            input.time.text,
          ),
          slot("header-info"),
        ),
        headBadge(input.badge),
      ),
      part(
        "p",
        "bracket-sentence",
        { "data-twin-sentence": "true" },
        input.sentence,
      ),
      part(
        "div",
        "bracket-columns",
        { "data-twin-columns": "true" },
        ...input.machines.map((machine) =>
          column(
            machine.label,
            part(
              "p",
              "bracket-machine-id",
              { title: machine.fullId ?? undefined },
              machine.id,
            ),
            part("p", "bracket-facts", {}, machine.facts),
            machine.pill && pill(machine.pill),
          ),
        ),
        referee.asked
          ? column(
              referee.label,
              part(
                "p",
                "bracket-machine-id",
                { title: referee.fullId ?? undefined },
                referee.id,
              ),
              part(
                "p",
                "bracket-facts",
                {},
                referee.reran,
                " ",
                "missing" in referee.verdict
                  ? referee.verdict.missing
                  : referee.verdict.label,
                "id" in referee.verdict &&
                  part("span", "bracket-verdict-id", {}, referee.verdict.id),
              ),
              referee.hasRecord && slot("signature"),
            )
          : column(referee.label, part("p", "bracket-facts", {}, referee.text)),
      ),
    ),
    part("div", "bracket-rows", {}, slot("rows")),
    part(
      "div",
      "bracket-foot",
      {},
      part(
        "p",
        "bracket-compare",
        { "data-twin-compare-line": "true" },
        part(
          "span",
          "bracket-compare-text",
          {
            tabindex: "0",
            "data-answer": input.compare.state,
            ...tip(input.compare.tip),
          },
          input.compare.text,
        ),
      ),
      input.parameters &&
        part(
          "p",
          "bracket-parameters",
          {},
          input.parameters,
          slot("parameters-info"),
        ),
      part("p", "bracket-faint", {}, input.pairSentence),
      input.footnote &&
        part(
          "p",
          "bracket-faint",
          { "data-twin-footnote": "true" },
          input.footnote,
        ),
      slot("actions"),
      slot("diff"),
    ),
  );
}
