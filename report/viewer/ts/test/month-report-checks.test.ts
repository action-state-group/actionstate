// SPDX-License-Identifier: Apache-2.0
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  matrixOf,
  renderBlindChecks,
  renderCasePanel,
  type BlindPair,
  type PanelCase,
} from "../src/month-report-checks.js";
import { monthWord } from "../src/month-report-wording.js";

const doc = () => new JSDOM("").window.document;
const entry: PanelCase = {
  label: "c1",
  day: "2026-12-02",
  transcript: {
    state: "verified",
    turns: [
      {
        role: "user",
        content: "<b>hi</b>",
        toolCalls: [{ name: "look", arguments: "{}" }],
      },
    ],
  },
  checks: [
    { claimId: "k1", rule: "Met rule", tier: "judged", state: "met" },
    {
      claimId: "k2",
      rule: "Missed rule",
      tier: "judged",
      state: "not-met",
      rationale: "because",
    },
  ],
};
const pairs: readonly BlindPair[] = [
  { claimId: "k1", judge: "met", person: "met", rater: "r1" },
  { claimId: "k2", judge: "not_met", person: "met" },
  { claimId: "k3", judge: "not_evaluable", person: "met" },
  { claimId: "k4", judge: "met" },
];
const text = (root: Element, selector: string) =>
  [...root.querySelectorAll(selector)].map((e) => e.textContent);

describe("the blind checks", () => {
  it("compares only pairs both decided", () => {
    const matrix = matrixOf(pairs);
    expect(matrix.cells.map((c) => c.n)).toEqual([1, 1, 0, 0]);
    expect(matrix.agreed).toBe(1);
    expect(matrix.notCompared).toBe(2);
  });

  it("draws disagreements first and opens the pair's own rule", () => {
    const root = renderBlindChecks(doc(), pairs, [entry]);
    expect(text(root, "li")[0]).toContain("Missed rule");
    root.querySelectorAll<HTMLButtonElement>("li button")[1]!.click();
    expect(root.querySelector("h3")!.textContent).toBe("Met rule");
    expect(text(root, ".cv-month-opinion")).toEqual([
      "Judge: Met · Blind grader: Met · r1",
    ]);
  });

  it("counts a pair the records refuse, and never says there is none", () => {
    const root = renderBlindChecks(doc(), [], [entry], 2);
    expect(root.querySelector("p")!.textContent).toBe(
      monthWord("blind.not-compared", { n: "2" }),
    );
  });

  it("says there is none where the report seals none", () => {
    const root = renderBlindChecks(doc(), [], [entry]);
    expect(root.querySelector("p")!.textContent).toBe(monthWord("blind.none"));
    expect(root.querySelector(".cv-month-matrix")).toBeNull();
  });
});

describe("the case panel", () => {
  it("opens on the check not met, keeps text as text, and goes back", () => {
    let back = 0;
    const root = renderCasePanel(doc(), entry, pairs, () => (back += 1));
    expect(root.querySelector("h3")!.textContent).toBe("Missed rule");
    expect(root.textContent).toContain("because");
    expect(root.querySelector(".cv-month-turns p")!.textContent).toBe(
      "<b>hi</b>",
    );
    expect(root.querySelector(".cv-month-turns b")).toBeNull();
    root.querySelector("button")!.click();
    expect(back).toBe(1);
  });

  it.each([
    [undefined, "case.no-text"],
    [{ state: "absent" }, "case.no-text"],
    [{ state: "mismatch", turns: [] }, "case.mismatch"],
  ] as const)("says why no text is drawn: %o", (transcript, key) => {
    const root = renderCasePanel(
      doc(),
      {
        label: entry.label,
        day: entry.day,
        checks: entry.checks,
        ...(transcript === undefined ? {} : { transcript }),
      },
      [],
      () => {},
    );
    expect(root.querySelector(".cv-month-turns")!.textContent).toBe(
      monthWord(key),
    );
  });
});
