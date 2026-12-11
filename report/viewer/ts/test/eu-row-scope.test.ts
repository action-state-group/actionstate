// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import pack from "../src/wording/contract-report-eu-ai-act.en.json" with { type: "json" };

/**
 * capsule-viewer#1410: a row's condition states its article's own scope, in
 * the words of the EU pack's applicability notes (evidencebook-skills#1179).
 */
describe("EU row conditions state each article's own scope", () => {
  const entries = pack.entries as Record<string, string>;
  const decisions =
    "Annex III high-risk systems that make or help make decisions about people.";
  it.each([
    [
      "row.art12_3.eu_12_3.detail",
      "Remote biometric identification systems only (Annex III, point 1(a)).",
    ],
    ["row.art26_11.ai_decision_notice.detail", decisions],
    ["row.art26_11.eu_26_11.detail", decisions],
    [
      "row.art27.eu_27.detail",
      "Annex III high-risk systems except critical infrastructure, when used by public bodies or private providers of public services, or by anyone to assess creditworthiness or credit scores, or to assess risk and set prices in life and health insurance.",
    ],
  ])("%s", (key, text) => {
    expect(entries[key]).toBe(text);
  });
});
