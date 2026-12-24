// SPDX-License-Identifier: Apache-2.0
// The ways another node could cheat, each with how it would show up and what
// the records show (Mesh-LLM/capsules-plugin#733).

import { part, slot, type PaneNode } from "./pane-element.js";

export type AttackTone = "good" | "warn" | "bad" | "muted";

export interface AttackFact {
  readonly label: string;
  readonly value: string;
  readonly tone?: AttackTone;
  readonly tip?: string | undefined;
  readonly note?: string | undefined;
  /** Records the value counts, each openable. */
  readonly records?: number;
}

export interface AttackCardInput {
  readonly id: string;
  readonly tone: AttackTone;
  readonly title: string;
  readonly badge: string;
  readonly badgeNote?: string | undefined;
  readonly summary: string;
  readonly factsHeading: string;
  readonly facts: readonly AttackFact[];
  readonly hasAction: boolean;
}

export interface AttackCardsInput {
  readonly label: string;
  readonly cards: readonly AttackCardInput[];
}

/**
 * Slots, per card `id`: `badge-info:<id>`, `fact-info:<id>:<n>`,
 * `records:<id>:<n>` and `action:<id>`.
 */
export function attackCards(input: AttackCardsInput): PaneNode {
  return part(
    "section",
    "attacks",
    { "aria-label": input.label },
    ...input.cards.map((card) =>
      part(
        "div",
        "attack",
        { "data-attack": card.id, "data-tone": card.tone },
        part(
          "div",
          "attack-head",
          {},
          part("h3", "attack-title", {}, card.title),
          part(
            "span",
            "attack-badge-group",
            {},
            part(
              "span",
              "attack-badge",
              { "data-tone": card.tone },
              card.badge,
            ),
            card.badgeNote !== undefined && slot(`badge-info:${card.id}`),
          ),
        ),
        part("p", "attack-summary", {}, card.summary),
        part("p", "attack-facts-heading", {}, card.factsHeading),
        part(
          "dl",
          "attack-facts",
          {},
          ...card.facts.map((fact, n) =>
            part(
              "div",
              "attack-fact",
              {},
              part(
                "dt",
                "attack-fact-label",
                {},
                fact.label,
                fact.tip !== undefined && slot(`fact-info:${card.id}:${n}`),
              ),
              part(
                "dd",
                "attack-fact-value",
                {
                  "data-tone": fact.tone ?? "muted",
                  "data-records": fact.records
                    ? String(fact.records)
                    : undefined,
                },
                fact.value,
                !!fact.records && slot(`records:${card.id}:${n}`),
              ),
              fact.note !== undefined &&
                part("p", "attack-fact-note", {}, fact.note),
            ),
          ),
        ),
        card.hasAction && slot(`action:${card.id}`),
      ),
    ),
  );
}
