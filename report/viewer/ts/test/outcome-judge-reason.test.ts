// SPDX-License-Identifier: BSD-3-Clause
// actionstate#3220: a case judged twice holds two reports for one rule; the
// one the claim rests on is read, so its sealed reason is still shown.
import { expect, it } from "vitest";
import { claimsReport } from "../src/case-nested.js";

const report = (verdict: string, pin: string, rationale: string) => ({
  verdict,
  judge_pin_digest: pin,
  rationale,
});
const ids = (got: readonly (readonly [string, unknown])[]) =>
  got.map(([id]) => id);

it("reads the report under the claim's judge pin", () => {
  const matches = [
    ["a", report("not_met", "old", "first judge")],
    ["b", report("not_met", "new", "second judge")],
  ] as const;
  expect(ids(claimsReport(matches, "not_met", "new"))).toEqual(["b"]);
});

it("reads the report with the claim's verdict", () => {
  const matches = [
    ["a", report("met", "p", "kept")],
    ["b", report("not_met", "p", "broken")],
  ] as const;
  expect(ids(claimsReport(matches, "not_met", "p"))).toEqual(["b"]);
});

it("reads the first by capsule id, as the producer rolls up", () => {
  const matches = [
    ["b", report("not_met", "p", "another")],
    ["a", report("not_met", "p", "one")],
  ] as const;
  expect(ids(claimsReport(matches, "not_met", "p"))).toEqual(["a"]);
});

it("reads none when no pin says which judgment and the reasons differ", () => {
  const matches = [
    ["a", report("not_met", "p", "one")],
    ["b", report("not_met", "q", "another")],
  ] as const;
  expect(claimsReport(matches, "not_met", undefined)).toHaveLength(2);
});

it("reads none when no report is the claim's", () => {
  const matches = [
    ["a", report("met", "p", "one")],
    ["b", report("met", "p", "one")],
  ] as const;
  expect(claimsReport(matches, "not_met", "p")).toHaveLength(2);
});
