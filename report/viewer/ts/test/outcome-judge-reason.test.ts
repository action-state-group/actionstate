// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3220: a case judged twice holds two reports for one rule; the
// one the claim rests on is read, so its sealed reason is still shown.
import { expect, it } from "vitest";
import { claimsReport, contradicts } from "../src/case-nested.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { notesGap } from "../src/outcome-report-view.js";
import { ruleWord } from "../src/report-levels.js";
import { spotCheckCard } from "../src/spot-check.js";

const report = (verdict: string, pin: string, rationale: string) => ({
  verdict,
  judge_pin_digest: pin,
  rationale,
});
const judged = { verdict: "not_met", tier: "judged" };
const ids = (got: readonly (readonly [string, unknown])[]) =>
  got.map(([id]) => id);

it("reads the report under the claim's judge pin", () => {
  const matches = [
    ["a", report("not_met", "old", "first judge")],
    ["b", report("not_met", "new", "second judge")],
  ] as const;
  expect(ids(claimsReport(matches, judged, "new"))).toEqual(["b"]);
});

it("reads the report with the claim's verdict", () => {
  const matches = [
    ["a", report("met", "p", "kept")],
    ["b", report("not_met", "p", "broken")],
  ] as const;
  expect(ids(claimsReport(matches, judged, "p"))).toEqual(["b"]);
});

it("reads the first by capsule id, as the producer rolls up", () => {
  const matches = [
    ["b", report("not_met", "p", "another")],
    ["a", report("not_met", "p", "one")],
  ] as const;
  expect(ids(claimsReport(matches, judged, "p"))).toEqual(["a"]);
});

it("reads none when no pin says which judgment and the reasons differ", () => {
  const matches = [
    ["a", report("not_met", "p", "one")],
    ["b", report("not_met", "q", "another")],
  ] as const;
  expect(claimsReport(matches, judged, undefined)).toHaveLength(2);
});

it("reads none when no report is the claim's verdict", () => {
  const matches = [
    ["a", report("met", "p", "one")],
    ["b", report("met", "p", "one")],
  ] as const;
  expect(claimsReport(matches, judged, "p")).toHaveLength(2);
});

it("never reads a lone report of another judge and another verdict", () => {
  const matches = [["a", report("met", "old", "one")]] as const;
  expect(claimsReport(matches, judged, "new")).toHaveLength(0);
});

it("gives a recomputed result the recomputed report, pinned or not", () => {
  const matches = [
    [
      "a",
      {
        ...report("not_met", "p", "a person said"),
        epistemic_type: "judgment",
      },
    ],
    [
      "b",
      {
        ...report("not_met", "p", "the code check"),
        epistemic_type: "recomputed_determination",
      },
    ],
  ] as const;
  expect(
    ids(
      claimsReport(
        matches,
        { verdict: "not_met", tier: "recomputed" },
        undefined,
      ),
    ),
  ).toEqual(["b"]);
});

it("of several reports, picks only one with the claim's verdict and, where stated, its pin", () => {
  const all = ["met", "not_met"].flatMap((verdict) =>
    ["p", "q", undefined].flatMap((pin) =>
      ["semantic_judgment", "recomputed_determination", undefined].map(
        (type) => ({
          verdict,
          judge_pin_digest: pin,
          epistemic_type: type,
          rationale: `${verdict} ${pin} ${type}`,
        }),
      ),
    ),
  );
  for (const first of all)
    for (const second of all)
      for (const tier of ["judged", "recomputed"])
        for (const pin of ["p", undefined]) {
          const got = claimsReport(
            [
              ["a", first],
              ["b", second],
            ],
            { verdict: "not_met", tier },
            pin,
          );
          if (got.length !== 1) continue;
          const picked = got[0]![1] as (typeof all)[number];
          expect(picked.verdict).toBe("not_met");
          if (pin !== undefined) expect(picked.judge_pin_digest).toBe(pin);
          if (tier === "recomputed")
            expect(picked.epistemic_type).not.toBe("semantic_judgment");
          else
            expect(picked.epistemic_type).not.toBe("recomputed_determination");
        }
});

it("reads nothing from a lone report that contradicts the claim", () => {
  const claim = { verdict: "not_met", tier: "judged" } as const;
  const says = (verdict: string, type: string) => ({
    verdict,
    epistemic_type: type,
  });
  expect(contradicts(says("not_met", "semantic_judgment"), claim)).toBe(false);
  expect(contradicts(says("met", "semantic_judgment"), claim)).toBe(true);
  expect(contradicts(says("not_met", "recomputed_determination"), claim)).toBe(
    true,
  );
  expect(
    contradicts(says("not_met", "semantic_judgment"), {
      verdict: "not_met" as const,
      tier: "recomputed" as const,
    }),
  ).toBe(true);
  expect(contradicts({}, claim)).toBe(false);
});

it("says the reason is withheld with the conversation, not that the judge left none", () => {
  expect(DEFAULT_WORDS.lines.t("card.gap.notes.case-withheld")).toBe(
    "The judge's reason is withheld with the conversation text.",
  );
  expect(notesGap(["disclosed"], DEFAULT_WORDS.lines)).toBe(
    "This report does not carry the judge's reason.",
  );
});

for (const grouping of ["lines", "groups"] as const)
  it(`${grouping}: a Jev summary is labelled the judge's confidence, a written reason the judge's words`, () => {
    const W = DEFAULT_WORDS[grouping];
    const label = (rationale: string) =>
      spotCheckCard(
        {
          transcript: { state: "absent" },
          caseRecord: "case1",
          rules: [
            {
              name: "r",
              ref: "r",
              worded: ruleWord("not_met", "yes", W),
              verdict: "not_met",
              drawnVerdict: "not_met",
              wording: { text: "t", source: "sealed" },
              rationale,
              noNote: "",
              reportState: "disclosed",
            },
          ],
        },
        W,
      ).querySelector('[data-column="verdict"] .sc-k')!.textContent;
    expect(label("jev choice: not_met (probabilities={'not_met': 0.9})")).toBe(
      "The judge's confidence",
    );
    expect(label("The agent charged a fee the fare forbids.")).toBe(
      "The judge's words",
    );
  });
