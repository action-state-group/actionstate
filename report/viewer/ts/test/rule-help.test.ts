import { expect, it } from "vitest";
import { ruleHelp } from "../src/report-levels.js";
import type { Words } from "../src/contract-report-wording.js";

const w = { grouping: "lines", t: (key: string) => key } as unknown as Words;
const claim = (over: object) => ({
  tier: "judged",
  judged: "yes" as const,
  reportState: "disclosed" as const,
  placeholder: false,
  ...over,
});

it("says what a result label means by the claim's own method (#2995 B)", () => {
  for (const v of ["met", "not_met", "not_evaluable"] as const) {
    expect(ruleHelp(v, claim({}), w)).toBe(`lines.help.judged.${v}`);
    expect(
      ruleHelp(v, claim({ tier: "recomputed", judged: "recomputed" }), w),
    ).toBe(`lines.help.code.${v}`);
    expect(ruleHelp(v, claim({ placeholder: true }), w)).toBe(
      "lines.help.placeholder",
    );
  }
  for (const v of ["out_of_scope", "no_claim"] as const)
    expect(ruleHelp(v, claim({ tier: undefined }), w)).toBe(`lines.help.${v}`);
});

it("says nothing where the page cannot say how the rule was decided", () => {
  // No report shows a judge ran, or that the code check did.
  expect(
    ruleHelp("not_evaluable", claim({ judged: "withheld" }), w),
  ).toBeUndefined();
  expect(
    ruleHelp(
      "not_evaluable",
      claim({ tier: "recomputed", reportState: "withheld" }),
      w,
    ),
  ).toBeUndefined();
  expect(ruleHelp("met", claim({ tier: undefined }), w)).toBeUndefined();
  // Not yet in force: said of the conversation only where its date shows it.
  expect(ruleHelp("not_yet_in_force", claim({}), w)).toBeUndefined();
  expect(ruleHelp("not_yet_in_force", claim({ beforeInForce: true }), w)).toBe(
    "lines.help.not_yet_in_force",
  );
  expect(ruleHelp("failed", claim({}), w)).toBeUndefined();
  expect(ruleHelp("unsupported", claim({}), w)).toBeUndefined();
});
