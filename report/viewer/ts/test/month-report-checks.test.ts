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
      monthWord("blind.refused", { n: "2" }),
    );
  });

  it("names the blind grader and says what was not compared", () => {
    const root = renderBlindChecks(doc(), pairs, [entry]);
    expect(text(root, "p")).toContain("Blind grader: r1");
    expect(text(root, "p")).toContain(
      "In 1 blind check the judge gave no met or not-met result to compare.",
    );
    expect(text(root, "p")).toContain(
      "1 blind check has no rating this copy can read, so it is not compared.",
    );
  });

  it("splits the not-compared by the judge's two answers, and never denies an answer it gave", () => {
    const pair = (judge: string, person?: string): BlindPair => ({
      claimId: "k",
      judge,
      ...(person === undefined ? {} : { person }),
    });
    const said = (list: BlindPair[]) =>
      text(renderBlindChecks(doc(), list, [entry]), "p");
    expect(
      said([
        pair("not_evaluable", "not_evaluable"),
        pair("out_of_scope", "out_of_scope"),
      ]),
    ).toContain(
      "2 blind checks are not compared: the judge said 'could not decide' in 1 and 'out of scope' in 1.",
    );
    expect(
      said([pair("not_evaluable", "met"), pair("not_evaluable", "met")]),
    ).toContain(
      "In 2 blind checks the judge gave no met or not-met result to compare.",
    );
    const mixed = said([
      pair("out_of_scope"),
      pair("met", "not_evaluable"),
      pair("met"),
    ]);
    expect(mixed).toContain(
      "In 1 blind check the judge gave no met or not-met result to compare.",
    );
    expect(mixed).toContain(
      "In 1 more the judge gave a met or not-met result and the blind grader did not.",
    );
    expect(mixed).toContain(
      "1 blind check has no rating this copy can read, so it is not compared.",
    );
    expect(said([pair("met", "not_evaluable")])).toContain(
      "In 1 blind check the blind grader gave no met or not-met result to compare.",
    );
  });

  it("says none only where the report establishes it", () => {
    const said = (state?: string) =>
      renderBlindChecks(doc(), [], [entry], 0, state).querySelector("p")!
        .textContent;
    expect(said()).toBe(monthWord("blind.not-stated"));
    expect(said("none")).toBe(monthWord("blind.none"));
    expect(said("rated_awaiting_summary")).toBe(monthWord("blind.not-counted"));
  });

  it("says producer-stated links and unverified results for what they are", () => {
    const list: BlindPair[] = [
      { claimId: "a", judge: "met", person: "met", checked: false },
      {
        claimId: "b",
        judge: "failed",
        person: "met",
        uncompared: "unverified",
      },
      { claimId: "c", judge: "unsupported", uncompared: "withheld" },
      { claimId: "d", judge: "failed", uncompared: "unreadable" },
    ];
    const said = text(renderBlindChecks(doc(), list, [entry]), "p");
    expect(said).toContain(monthWord("blind.stated"));
    expect(said).toContain(
      "3 blind checks are not compared: this page did not verify the judge's result (marked 'unverified').",
    );
    expect(said.join(" ")).not.toContain("gave no met or not-met");
  });

  it("opens a check with no tier, and lists the reader's group first", () => {
    const panel = renderCasePanel(
      doc(),
      {
        label: "c",
        day: "2026-12-03",
        checks: [
          { rule: "missed", tier: "judged", state: "not-met" },
          { rule: "gap", tier: "", state: "undecided" },
        ],
      },
      [],
      () => {},
      undefined,
      (check) => check.rule === "gap",
    );
    expect(panel.querySelector("h3")!.textContent).toBe("gap");
    expect(panel.querySelector(".cv-month-decision small")).toBeNull();
  });

  it("says there is none where the report seals none", () => {
    const root = renderBlindChecks(doc(), [], [entry], 0, "none");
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
