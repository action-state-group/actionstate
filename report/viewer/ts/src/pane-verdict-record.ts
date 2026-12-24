// SPDX-License-Identifier: Apache-2.0
// A referee's signed verdict record as sealed, with the host's check of its
// signature (Mesh-LLM/capsules-plugin#733). Nothing is judged here.

import { part, type PaneNode, type PaneText } from "./pane-element.js";

export type VerdictRecordInput =
  | { readonly state: "loading"; readonly text: PaneText }
  | { readonly state: "unavailable"; readonly text: PaneText }
  | {
      readonly state: "record";
      readonly verdict: PaneText;
      readonly margin: {
        readonly text: PaneText;
        readonly lowered: boolean;
      } | null;
      /** What the signature check found, in the checker's words. */
      readonly signature: PaneText;
      readonly signedBy: PaneText | null;
      readonly answers: PaneText | null;
      readonly refereeAnswer: PaneText | null;
    };

export function verdictRecord(input: VerdictRecordInput): readonly PaneNode[] {
  if (input.state === "loading")
    return [part("p", "record-note", {}, input.text)];
  if (input.state === "unavailable")
    return [part("p", "record-note", { role: "status" }, input.text)];
  const { margin } = input;
  const note = (text: PaneText | null): PaneNode | null =>
    text === null ? null : part("p", "record-note", {}, text);
  return [
    part(
      "p",
      "record-verdict",
      { "data-testid": "verdict-record-verdict" },
      input.verdict,
    ),
    margin &&
      part(
        "p",
        "record-margin",
        {
          "data-testid": margin.lowered
            ? "verdict-record-lowered-margin"
            : "verdict-record-margin",
          role: margin.lowered ? "note" : undefined,
        },
        margin.text,
      ),
    part(
      "p",
      "record-signature",
      { "data-testid": "verdict-record-signature" },
      input.signature,
    ),
    note(input.signedBy),
    note(input.answers),
    note(input.refereeAnswer),
  ].filter((node): node is PaneNode => node !== null);
}
