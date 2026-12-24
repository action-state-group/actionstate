// SPDX-License-Identifier: Apache-2.0
// What the records show about one peer (Mesh-LLM/capsules-plugin#733): the
// counts and verdicts given for it, and no score, rank or overall rating.

import { part, slot, type PaneNode, type PaneText } from "./pane-element.js";

export interface PeerFact {
  readonly title: string;
  readonly badge: { readonly text: string; readonly tone: string };
  readonly detail: PaneText;
}

export interface PeerFactsInput {
  readonly facts: readonly PeerFact[];
  /** The ids the peer uses, or that they were not checked. */
  readonly ids: PaneText;
  /** A line of the host's own about the peer. */
  readonly footnote: string;
}

/** Slot `action:<n>`: the host's control for the nth fact. */
export function peerFactRows(input: PeerFactsInput): readonly PaneNode[] {
  return [
    ...input.facts.map((fact, n) =>
      part(
        "section",
        "peer-fact",
        { "aria-label": fact.title },
        part(
          "div",
          "peer-fact-head",
          {},
          part("h3", "peer-fact-title", {}, fact.title),
          part(
            "span",
            "badge",
            { "data-tone": fact.badge.tone },
            fact.badge.text,
          ),
        ),
        part("p", "peer-fact-detail", {}, fact.detail),
        slot(`action:${n}`),
      ),
    ),
    part(
      "div",
      "peer-footer",
      {},
      part("p", "peer-ids", {}, input.ids),
      part("p", "peer-footnote", {}, input.footnote),
    ),
  ];
}
