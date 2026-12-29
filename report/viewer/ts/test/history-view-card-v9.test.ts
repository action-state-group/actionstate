// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view reads a standard_history/9 card (actionstate#3121): the counts are said to be self reported, a
// business holder to have declared itself one, and its deals with a payment are drawn beside their total; a card
// that is not a business holder's has neither line.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import { renderHistoryView, sha256Hex } from "../src/history-view.js";
import { checkCard } from "../src/standard-history-card.js";
import { deriveHistory } from "./helpers/history-adapter.js";

/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const CASES = readJson(join(ROOT, "vectors", "history-view", "cases.json"))
  .cases as Record<string, Json>;
const vectorCard = (id: string): Json =>
  readJson(
    join(ROOT, "vectors", "standard-history-v0", "vectors-9.json"),
  ).cases.find((c: Json) => c.id === id).inputs.card as Json;

function render(card: Json): { div: HTMLDivElement; doc: Json } {
  const input = structuredClone(CASES["card-theirs-v6"]!);
  const doc = JSON.parse(input.machine.text);
  doc.disclosures[doc.root].agent_input = card;
  input.machine.text = new TextDecoder().decode(jcs(doc));
  input.machine.verify.bundle_digest = sha256Hex(input.machine.text);
  const div = document.createElement("div");
  expect(renderHistoryView(input, div)).toBe(true);
  return { div, doc };
}

const line = (div: Element, key: string): Element | null =>
  div.querySelector(`[data-history="kind-${key}"]`);

describe("a standard_history/9 card", () => {
  it("says its counts are self reported, and keeps the /8 lines", () => {
    const { div } = render(vectorCard("label-only"));
    expect(line(div, "self-reported")!.textContent).toBe(
      "Every count on this card is self reported.",
    );
    expect(line(div, "unanswered")).not.toBeNull();
    expect(line(div, "agreed-forums")).not.toBeNull();
    expect(line(div, "holder-business")).toBeNull();
    expect(line(div, "outside-payment")).toBeNull();
  });

  it("draws a business holder's deals with a payment, each count from the card", () => {
    const card = vectorCard("business");
    const { div, doc } = render(card);
    expect(line(div, "holder-business")!.textContent).toContain(
      "declares itself a business",
    );
    const paid = line(div, "outside-payment")!;
    expect(paid.textContent).not.toMatch(/[{}]/u);
    // The only "fail" in the line is the sentence saying it is not one.
    expect(paid.textContent).toContain(
      "No outside record for at least one payment",
    );
    expect(paid.textContent).toContain("That does not mean a payment failed.");
    const marks = Array.from(paid.querySelectorAll("data[data-ptr]"));
    expect(marks.length).toBeGreaterThan(0);
    for (const m of marks) {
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
  });
});

describe("the check reports handed over as one string", () => {
  it("are an input error, not a match of every settlement in it", () => {
    const card = vectorCard("business");
    expect(() =>
      checkCard(
        card,
        null,
        null,
        null,
        "standard_history/9",
        "0".repeat(64) as unknown as string[],
      ),
    ).toThrow("settlement_reports");
  });
});

describe("the check reports handed over as null", () => {
  it("are an input error in this checker as in the shipped one", () => {
    expect(() =>
      checkCard(
        vectorCard("business"),
        null,
        null,
        null,
        "standard_history/9",
        null as unknown as string[],
      ),
    ).toThrow("settlement_reports");
  });
});

describe("the taken-in sentence on the counts by kind (actionstate#3792)", () => {
  const said = (card: Json) =>
    [
      ...render(card).div.querySelectorAll(
        '[data-history="disputes-taken-in-only"]',
      ),
    ].map((e) => [
      e.previousElementSibling?.getAttribute("data-history"),
      e.textContent,
    ]);

  it("stands once, under the line counting disputes raised against the holder", () => {
    expect(said(vectorCard("label-only"))).toEqual([
      [
        "disputes-received",
        "A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised.",
      ],
    ]);
  });
});
