// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view reads a standard_history/7 and /8 card (actionstate#2689): the vectors' cards open as standard
// cards with their counts, a ruled outcome is the sum of its provisional and final parts, and a changed or
// incomplete card is still refused.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import {
  buildHistoryView,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";
import { deriveHistory } from "./helpers/history-adapter.js";

/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const CASES = readJson(join(ROOT, "vectors", "history-view", "cases.json"))
  .cases as Record<string, Json>;
const vectorCard = (n: number, id: string): Json =>
  readJson(
    join(ROOT, "vectors", "standard-history-v0", `vectors-${n}.json`),
  ).cases.find((c: Json) => c.id === id).inputs.card as Json;

// The shaped-input page of a sent card, its card replaced by the vector's and the bundle's digest recomputed.
function page(card: Json): { input: Json; doc: Json } {
  const input = structuredClone(CASES["card-theirs-v6"]!);
  const doc = JSON.parse(input.machine.text);
  doc.disclosures[doc.root].agent_input = card;
  input.machine.text = new TextDecoder().decode(jcs(doc));
  input.machine.verify.bundle_digest = sha256Hex(input.machine.text);
  return { input, doc };
}

/** Received disputes ruled for the holder, both finalities, so the page has a sum to draw. */
function withReceived(card: Json): Json {
  const c = structuredClone(card);
  const d = c.disputes.received;
  d.by_outcome.for_provisional += 1;
  d.by_outcome.for_final += 2;
  d.by_outcome.of += 3;
  d.by_forum.auto += 3;
  d.by_forum.of += 3;
  d.of += 3;
  return c;
}

describe.each([
  [7, "provisional-and-final-card-only"],
  [8, "seller-tallies"],
])("a standard_history/%i card", (version, id) => {
  const card = vectorCard(version, id);

  it("opens as a standard card with its kind tallies", () => {
    const div = document.createElement("div");
    expect(renderHistoryView(page(card).input, div)).toBe(true);
    expect(
      div.querySelector('[data-history="kind-condition-claims"]'),
    ).not.toBeNull();
  });

  it("says the finality and seller lines, each count from the card", () => {
    const { input, doc } = page(card);
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    const keys = ["rulings", "claim-final"].concat(
      version === 8 ? ["unanswered", "agreed-forums"] : [],
    );
    for (const key of keys) {
      const line = div.querySelector(`[data-history="kind-${key}"]`)!;
      expect(line, key).not.toBeNull();
      expect(line.textContent).not.toMatch(/[{}]/u);
      for (const m of line.querySelectorAll("data[data-ptr]")) {
        const values = m
          .getAttribute("data-ptr")!
          .split(" ")
          .map((p) =>
            p
              .slice("card:/".length)
              .split("/")
              .reduce<Json>((v, k) => v[k], doc),
          );
        expect(deriveHistory(m.getAttribute("data-derive")!, values)).toBe(
          m.textContent,
        );
      }
    }
    if (version === 7)
      expect(div.querySelector('[data-history="kind-unanswered"]')).toBeNull();
  });

  it("says each ruled outcome's final and not yet final, never a provisional one as decided", () => {
    const changed = withReceived(card);
    const div = document.createElement("div");
    expect(renderHistoryView(page(changed).input, div)).toBe(true);
    const d = changed.disputes.received.by_outcome;
    expect(
      div.querySelector('[data-history="disputes-received"]')!.textContent,
    ).toContain(`(${d.for_final} final, ${d.for_provisional} not final yet)`);
  });

  it("refuses a changed card and an incomplete one", () => {
    for (const edit of [
      (c: Json) => {
        c.disputes.received.of += 1;
      },
      (c: Json) => {
        delete c.returns;
      },
    ]) {
      const bad = structuredClone(card);
      edit(bad);
      const built = buildHistoryView(page(bad).input);
      expect(built.ok ? [] : built.reasons).toEqual([
        `input.machine.text: its standard_history/${version} card does not pass the card's own check`,
      ]);
    }
  });
});

describe("a History card's Technical details (#2685, #2688)", () => {
  const technical = (name: string, page?: string): string => {
    const div = document.createElement("div");
    const input = structuredClone(CASES[name]!);
    if (page !== undefined) input.page = page;
    expect(renderHistoryView(input, div)).toBe(true);
    return div.querySelector('[data-history="technical"]')!.textContent ?? "";
  };

  it("says steps and signature, and has no judgment step", () => {
    // The last is the holder's deals page drawn from the card, as a demo builds it.
    for (const [name, page] of [
      ["card-theirs-v6"],
      ["card-yours"],
      ["card-yours", "deals"],
    ] as const) {
      const text = technical(name, page);
      expect(text, name).toContain("Each step assumes the one below");
      expect(text, name).toContain("Producer's signature");
      expect(text, name).not.toMatch(
        /\brung\b|turns and tool bodies|vector corpus|Judgment|verdict on the card/u,
      );
    }
  });

  it("leaves a page that is not a card with the record pages' words", () => {
    expect(technical("mesh-peers")).toContain(
      "Each rung assumes the one below",
    );
  });
});

describe("a card of a version this page does not know", () => {
  it("is refused as unknown, not as a failed card", () => {
    const card = {
      ...vectorCard(8, "seller-tallies"),
      derivation: "standard_history/9",
    };
    const built = buildHistoryView(page(card).input);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.machine.text: This page can't read this card's version. This History card uses a version this page doesn't know, so its counts are not shown. No check has failed.",
    ]);
  });
});

describe("the page for an unknown version", () => {
  it("says only the two sentences, with no field name or lead-in", () => {
    const card = {
      ...vectorCard(8, "seller-tallies"),
      derivation: "standard_history/9",
    };
    const div = document.createElement("div");
    expect(renderHistoryView(page(card).input, div)).toBe(false);
    expect(div.textContent).toBe(
      "This page can't read this card's version. This History card uses a version this page doesn't know, so its counts are not shown. No check has failed.",
    );
  });
});

describe("an unknown version in a file that did not verify", () => {
  it("does not say that no check failed", () => {
    const card = {
      ...vectorCard(8, "seller-tallies"),
      derivation: "standard_history/9",
    };
    const { input } = page(card);
    input.machine.verify.verdict = "INVALID";
    const built = buildHistoryView(input);
    expect(built.ok ? "" : built.reasons.join(" ")).not.toContain(
      "No check has failed.",
    );
  });
});

describe("an unknown version with a failed producer signature", () => {
  it("does not say that no check failed", () => {
    const card = {
      ...vectorCard(8, "seller-tallies"),
      derivation: "standard_history/9",
    };
    const { input } = page(card);
    (input.machine.verify.checks as Record<string, string>)[
      "producer_signatures"
    ] = "fail";
    const built = buildHistoryView(input);
    expect(built.ok ? "" : built.reasons.join(" ")).not.toContain(
      "No check has failed.",
    );
  });
});

describe("the card page's plain words", () => {
  it("shows no badge key and keeps the caveats' sentences apart", () => {
    const div = document.createElement("div");
    const { input } = page(vectorCard(8, "seller-tallies"));
    expect(renderHistoryView(input, div)).toBe(true);
    expect(div.textContent).not.toMatch(
      /badge[ _](signed|witnessed|countersigned)/u,
    );
    expect(
      div.querySelector('[data-history="does-not-show"] ul')!.textContent,
    ).not.toMatch(/\.\S/u);
  });
});
