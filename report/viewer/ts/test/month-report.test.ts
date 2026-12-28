// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import {
  monthHeadline,
  renderMonthReport,
  shortCite,
  type MonthReportModel,
} from "../src/month-report.js";
import {
  groupsOfLines,
  groupsOfObligations,
  isMonthSize,
  monthWitnessFacts,
  monthWitness,
  noCounts,
  periodDays,
  total,
  type Group,
  type State,
} from "../src/month-report-rows.js";
import { monthWord } from "../src/month-report-wording.js";
import type { ComplianceModel } from "../src/compliance.js";
import type { OutcomeReportModel } from "@action-state-group/agent-action-capsule";

const counts = (over: Partial<Record<State, number>>) => ({
  ...noCounts(),
  ...over,
});

const group = (
  key: string,
  over: Partial<Record<State, number>>,
  cite?: string,
  tier = "judged",
): Group => ({
  key,
  ...(cite === undefined ? {} : { cite }),
  title: `title ${key}`,
  rules: [
    { id: key, label: `rule ${key}`, tiers: [{ tier, counts: counts(over) }] },
  ],
});

const model = (over: Partial<MonthReportModel> = {}): MonthReportModel => ({
  title: "Report",
  period: { from: "2026-12-01", to: "2026-12-27" },
  kind: "rules",
  cases: 12,
  records: 40,
  witness: "absent",
  passed: true,
  groups: [group("a", { met: 9, "not-met": 3 })],
  ...over,
});

const draw = (m: MonthReportModel, full?: Node) =>
  renderMonthReport(document, m, full);

describe("which reports are month pages", () => {
  const to = (day: string) => ({ from: "2026-12-01", to: day });

  it("counts both ends of the period", () => {
    expect(periodDays(to("2026-12-01"))).toBe(1);
    expect(periodDays(to("2026-12-28"))).toBe(28);
  });

  it("needs 21 days and 10 cases", () => {
    expect(isMonthSize(to("2026-12-21"), 10)).toBe(true);
    expect(isMonthSize(to("2026-12-20"), 10)).toBe(false);
    expect(isMonthSize(to("2026-12-21"), 9)).toBe(false);
    expect(isMonthSize(to("2027-12-01"), 10)).toBe(true);
    expect(isMonthSize(to("9999-12-31"), 10)).toBe(false);
  });
});

describe("facts", () => {
  const row = {
    criterionId: "c",
    name: "n",
    byTier: [
      {
        tier: "judged",
        sessions: 4,
        met: 1,
        notMet: 1,
        notEvaluable: 2,
        outOfScope: 0,
        notYetInForce: 0,
        unverified: 0,
      },
      {
        tier: "recomputed",
        sessions: 3,
        met: 0,
        notMet: 0,
        notEvaluable: 3,
        outOfScope: 0,
        notYetInForce: 0,
        unverified: 0,
      },
    ],
  };

  it("reads an undecided judged check as undecided and another as unchecked", () => {
    const [g] = groupsOfObligations({
      obligations: [
        { key: "k", mapped: true, article: "Art 1", title: "T", rows: [row] },
      ],
    } as unknown as ComplianceModel);
    const sum = total(g!.rules);
    expect(g!.cite).toBe("Art 1");
    expect([sum.undecided, sum.unchecked, sum.met]).toEqual([2, 3, 1]);
  });

  it("counts a lines model per criterion and leaves not-applicable out", () => {
    const claim = { tier: "judged" };
    const conversation = (verdict: string) => ({
      criteria: [{ checkId: "p", criterionId: "c", verdict, claim }],
    });
    const [g] = groupsOfLines({
      terms: {
        checks: [
          {
            id: "p",
            question: "Policy",
            criteria: [{ id: "c", label: "Rule" }],
          },
        ],
      },
      conversations: [
        conversation("met"),
        conversation("not_met"),
        conversation("failed"),
        conversation("not_applicable"),
        conversation("no_claim"),
      ],
    } as unknown as OutcomeReportModel);
    const sum = total(g!.rules);
    expect([sum.met, sum["not-met"], sum.unverified]).toEqual([1, 1, 1]);
    // A gap is undecided, so nine met and one gap never read as all met.
    expect(sum.undecided).toBe(1);
    expect(Object.values(sum).reduce((a, b) => a + b, 0)).toBe(4);
  });
});

describe("the page", () => {
  it("states the period, the tiles, the limits and an absent deployer", () => {
    const page = draw(model());
    expect(page.textContent).toContain("2026-12-01 – 2026-12-27 UTC");
    expect(page.textContent).toContain(monthWord("deployer.absent"));
    expect(page.querySelector(".cv-month-tiles")!.textContent).toBe(
      "12Conversations12Checks in force3Checks not met40Records",
    );
    expect(page.querySelector(".cv-month-limits")!.textContent).toBe(
      `${monthWord("limits.unchanged")} · ${monthWord("limits.not-confirmed")} · No outside witness.`,
    );
    expect(page.querySelector(".cv-month-meta")!.textContent).toBe("");
    expect(page.querySelector(".cv-month-check")).toBeNull();
    expect(page.querySelector("details")).toBeNull();
  });

  it("names the failed and unrun report checks beside the count", () => {
    const page = draw(
      model({
        checks: {
          passed: 8,
          failed: 1,
          // One not run, one unanchored, one passed in part.
          notChecked: 3,
          failedNames: ["Seal"],
          notRunNames: ["Witness"],
          unanchoredNames: ["interval coverage"],
          partialNames: ["references"],
        },
      }),
    );
    expect(page.querySelector(".cv-month-check")!.textContent).toBe(
      "8 of 12 report checks passedFailed: SealNot run: WitnessHolds only against a checkpoint this page could not authenticate: interval coveragePassed in part: references",
    );
  });

  it("says there is no outside witness only for a bundle without a receipt", () => {
    const receipt = {
      ts_url: "https://ts.example",
      entry_hash: "00",
      receipt_b64: "AAAA",
      leaf_index: 0,
      tree_size: 1,
    };
    const run = (witnesses: unknown) =>
      ({ strict: { witnesses } }) as unknown as Parameters<
        typeof monthWitness
      >[1];
    const limits = (bundle: unknown, witnesses: unknown) =>
      draw(
        model({ witness: monthWitness(bundle, run(witnesses)) }),
      ).querySelector(".cv-month-limits")!.textContent;
    const witnessed = { checkpoint: { cose: "00", witnesses: [receipt] } };
    const passed = {
      status: "pass",
      findings: [],
      receipts: [{ status: "pass", tsUrl: receipt.ts_url }],
    };
    expect(monthWitness(witnessed, run(passed))).toBe("verified");
    expect(limits(witnessed, passed)).toBe(
      `${monthWord("limits.unchanged")} · ${monthWord("limits.not-confirmed")}.`,
    );
    expect(limits({ checkpoint: { cose: "00" } }, null)).toContain(
      "No outside witness.",
    );
  });

  it("does not say it again where the file's alone sentence does", () => {
    const page = draw(model({ alone: "carries no outside witness receipt." }));
    expect(page.querySelector(".cv-month-limits")!.textContent).not.toContain(
      "No outside witness.",
    );
  });

  it("names every rule of a card with two, even one that repeats the title", () => {
    const two = group("a", { met: 1 });
    const base = two.rules[0]!;
    const page = draw(
      model({
        groups: [
          {
            ...two,
            title: base.label,
            rules: [base, { ...base, id: "b", label: "other" }],
          },
        ],
      }),
    );
    expect(
      [...page.querySelectorAll("[data-group] .cv-month-rule")].map((r) =>
        r.textContent!.startsWith(base.label),
      )[0],
    ).toBe(true);
  });

  it("counts a parent log's verified chain as the outside witness", () => {
    const none = {} as Parameters<typeof monthWitness>[1];
    const bare = { checkpoint: { cose: "00" } };
    const strict = { strict: { witnesses: null } } as unknown as typeof none;
    expect(monthWitness(bare, strict)).toBe("absent");
    expect(monthWitness(bare, strict, {})).toBe("verified");
  });

  it("does not say the records are unchanged when the page's check did not pass", () => {
    const limits = draw(model({ passed: false })).querySelector(
      ".cv-month-limits",
    )!.textContent;
    expect(limits).toBe("No outside witness.");
    expect(
      draw(model({ passed: false, witness: "verified" })).querySelector(
        ".cv-month-limits",
      ),
    ).toBeNull();
  });

  it("draws each rule once, and names a lone rule that differs from its title", () => {
    const mixed = group("a", { met: 1 });
    const base = mixed.rules[0]!;
    const page = draw(
      model({
        groups: [
          {
            ...mixed,
            rules: [
              base,
              {
                id: "u",
                label: "held rule",
                tiers: group("x", { unchecked: 4 }).rules[0]!.tiers,
              },
            ],
          },
        ],
      }),
    );
    expect(page.querySelectorAll(".cv-month-card .cv-month-rule").length).toBe(
      1,
    );
    expect(page.querySelector("[data-group]")!.textContent).not.toContain(
      "held rule",
    );
    expect(page.querySelector("[data-group]")!.textContent).toContain(
      base.label,
    );
    expect(page.querySelector("[data-held]")).not.toBeNull();
  });

  it("gives each short state its longer words once, only when present", () => {
    const page = draw(
      model({ groups: [group("a", { met: 1, undecided: 2, unchecked: 3 })] }),
    );
    expect(page.querySelector(".cv-month-legend")!.textContent).toBe(
      "Undecided: could not decide · Unchecked: could not be checked",
    );
    expect(draw(model()).querySelector(".cv-month-legend")).toBeNull();
  });

  it("says the short headline only with four or more states", () => {
    expect(
      monthHeadline(counts({ met: 1, "not-met": 1, undecided: 1 })),
    ).toBeUndefined();
    // Later is not a state of a check in force.
    expect(
      monthHeadline(counts({ met: 1, "not-met": 1, undecided: 1, later: 5 })),
    ).toBeUndefined();
    expect(
      monthHeadline(
        counts({ met: 26, "not-met": 24, undecided: 100, "out-of-scope": 40 }),
      ),
    ).toBe("Of 190 rule checks: 24 not met, 26 met, 140 neither.");
  });

  it("adds the count line up to the checks in force", () => {
    const page = draw(
      model({
        kind: "obligations",
        groups: [
          group("a", { met: 9, "not-met": 3 }, "Art 5"),
          group("b", { unchecked: 12 }, "Art 4", "recomputed"),
          group("c", { later: 12 }, "Art 26"),
        ],
      }),
    );
    expect(page.querySelector(".cv-month-counts")!.textContent).toBe(
      "24 checks, 2 requirements, in force:9 Met3 Not met12 Unchecked12 more, not yet in force",
    );
  });

  it("lists wholly unchecked and not-yet-in-force requirements by citation", () => {
    const page = draw(
      model({
        groups: [
          group("a", { met: 1 }, "Art 5"),
          group("b", { unchecked: 2 }, "Art 4", "recomputed"),
          group("c", { later: 2 }, "Art 26"),
        ],
      }),
    );
    const held = [...page.querySelectorAll("[data-held]")].map(
      (n) => n.textContent,
    );
    expect(held).toEqual([
      "Unchecked · 1 requirementsArt 4",
      "Not yet in force · 1 requirementsArt 26",
    ]);
    expect(page.querySelector('[data-group="b"]')).toBeNull();
  });

  it("keeps a rule whose checks are all undecided on the page", () => {
    const page = draw(model({ groups: [group("u", { undecided: 3 })] }));
    expect(page.querySelector('[data-rule="u"]')!.textContent).toContain(
      "3/3Undecided",
    );
  });

  it("says All n for a rule wholly unchecked in one tier", () => {
    const page = draw(
      model({
        groups: [
          {
            key: "g",
            title: "T",
            rules: [
              {
                id: "r",
                label: "R",
                tiers: [
                  { tier: "recomputed", counts: counts({ unchecked: 4 }) },
                  { tier: "judged", counts: counts({ met: 4 }) },
                ],
              },
            ],
          },
        ],
      }),
    );
    expect(page.querySelector('[data-rule="r"]')!.textContent).toContain(
      "All 4Unchecked",
    );
  });

  it("says 1/1, not All 1, for a lone unchecked check", () => {
    const page = draw(
      model({ groups: [group("g", { unchecked: 1 }), group("h", { met: 1 })] }),
    );
    expect(page.textContent).not.toContain("All 1");
    const mixed = draw(
      model({
        groups: [
          {
            key: "g",
            title: "T",
            rules: [
              {
                id: "r",
                label: "R",
                tiers: [
                  { tier: "recomputed", counts: counts({ unchecked: 1 }) },
                  { tier: "judged", counts: counts({ met: 4 }) },
                ],
              },
            ],
          },
        ],
      }),
    );
    expect(mixed.querySelector('[data-rule="r"]')!.textContent).toContain(
      "1/1Unchecked",
    );
  });

  it("cuts a long citation to its article and drops one that names none", () => {
    expect(
      shortCite(
        "Art 5(1)(ba), (bb), (1a), (1b) (inserted by Regulation (EU) 2026/1744)",
      ),
    ).toBe("Art 5(1)(ba)");
    expect(
      shortCite(
        "Customer-service practice, not an obligation of Regulation (EU) 2024/1689",
      ),
    ).toBeUndefined();
    expect(shortCite("Art 50(1), (5)")).toBe("Art 50(1), (5)");
  });

  it("keeps the page as it was in a closed Full record fold", () => {
    const old = document.createElement("p");
    old.textContent = "as it was";
    const fold = draw(model(), old).querySelector("details")!;
    expect(fold.open).toBe(false);
    expect(fold.querySelector("summary")!.textContent).toBe("Full record");
    expect(fold.textContent).toContain("as it was");
  });
});

describe("the witness a month page states", () => {
  it("says the holder stands alone only where no witness is in effect", () => {
    expect(monthWitnessFacts("absent", "Only the holder.")).toEqual({
      witness: "absent",
      alone: "Only the holder.",
    });
    // A verified parent chain reads "verified" (monthWitness).
    expect(monthWitnessFacts("verified", "Only the holder.")).toEqual({
      witness: "verified",
    });
  });
});

describe("what a month page says the producer states", () => {
  it("names a stated deployer, in the producer's name", () => {
    expect(draw(model({ deployer: "Acme Air" })).textContent).toContain(
      "Deployer: Acme Air, as the producer states",
    );
  });

  it("says a deployer is not named when none is stated", () => {
    const text = draw(model()).textContent!;
    expect(text).toContain("Deployer: not named");
    expect(text).not.toContain("as the producer states");
  });

  it("attributes a judge model that rests on the producer's pin", () => {
    expect(
      draw(model({ judge: "m-1", judgeStated: true })).textContent,
    ).toContain("m-1, as the producer states");
    expect(draw(model({ judge: "m-1" })).textContent).not.toContain(
      "as the producer states",
    );
  });
});

it("says beside the judge what is short of a yes to its criteria (#3944)", () => {
  const read = (
    judgeApproval: NonNullable<MonthReportModel["judgeApproval"]>,
  ): string => draw(model({ judge: "m-1", judgeApproval })).textContent ?? "";
  expect(read("criteria_only")).toContain(
    "m-1. The approval covers the criteria only",
  );
  expect(read("not_approved")).toContain("m-1. Not approved");
  expect(read("skipped")).toContain("nobody was asked");
  expect(read("approved")).not.toContain("approv");
  expect(draw(model({ judgeApproval: "not_approved" })).textContent).toContain(
    "Not approved",
  );
});
