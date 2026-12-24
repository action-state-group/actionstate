// SPDX-License-Identifier: Apache-2.0
// The witnesses an operator named and what each holds (Mesh-LLM/capsules-plugin#733).

import { part, type PaneNode } from "./pane-element.js";

export interface WitnessLine {
  readonly name: string;
  readonly url: string;
  readonly status: string;
  readonly tone: "good" | "pending" | "bad" | "muted";
  readonly detail?: string | null;
  /** Where the key its receipts are checked under came from. */
  readonly key?: string | null;
}

export interface WitnessListInput {
  readonly heading: string;
  readonly rows: readonly WitnessLine[];
  readonly note?: string | null;
  readonly problems?: readonly string[];
}

/** `null` when there is no witness, note or problem. */
export function witnessList(input: WitnessListInput): PaneNode | null {
  const problems = input.problems ?? [];
  if (input.rows.length === 0 && !input.note && problems.length === 0)
    return null;
  return part(
    "div",
    "witness-list",
    { "data-testid": "witness-list" },
    part("span", "witness-heading", {}, input.heading),
    part(
      "ul",
      "witness-rows",
      {},
      ...input.rows.map((row) =>
        part(
          "li",
          "witness-row",
          {},
          part("span", "witness-name", { title: row.url }, row.name),
          part("span", "witness-status", { "data-tone": row.tone }, row.status),
          row.detail && part("span", "witness-detail", {}, row.detail),
          row.key && part("span", "witness-key", {}, "· ", row.key),
        ),
      ),
    ),
    input.note &&
      part(
        "p",
        "witness-note",
        { "data-testid": "witness-restart-note" },
        input.note,
      ),
    ...problems.map((problem) =>
      part(
        "p",
        "witness-problem",
        { "data-testid": "witness-key-problem", "data-tone": "bad" },
        problem,
      ),
    ),
  );
}
