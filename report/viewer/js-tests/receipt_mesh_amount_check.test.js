// SPDX-License-Identifier: Apache-2.0
// actionstate#3959: the payer's node's own check of a settled amount against its invoice. Only a failure is said, as
// the node's result; the member is unsigned, so the page never marks it checked.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const BUNDLE = JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "mesh-billed", "deal-receipt-final-amount.bundle.json"), "utf8"));
const FAILED = "✗ Amount check failed, reported by the payer's node: a settled amount differs from its invoice (payments failing: 1 of 2). This page did not check it.";
const UNREADABLE = "The payer's node's amount check in this receipt can't be read.";

async function lines(member) {
  const checked = standInContext(structuredClone(BUNDLE), {});
  const bundle = structuredClone(BUNDLE);
  if (member !== undefined) bundle.extensions["x-mesh-settlement-v1"].amount_check = member;
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  const context = { ...checked, bundle };
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, await module.buildModel(context), "L2");
  return [...host.L0.querySelectorAll("[data-amount-check]")].map((e) => e.textContent);
}

describe("a Mesh receipt's amount check", () => {
  it("says a failed one as the payer's node's result", async () => {
    expect(await lines({ status: "FAIL", settlements: 2, failed: 1 })).toEqual([FAILED]);
  });

  it.each([
    ["no member", undefined],
    ["a pass", { status: "PASS", settlements: 2, failed: 0 }],
    ["a check not run", { status: "NOT_PRESENT", settlements: 1, failed: 0 }],
  ])("says nothing for %s", async (_, member) => {
    expect(await lines(member)).toEqual([]);
  });

  it.each([
    ["not an object", "FAIL"],
    ["another status", { status: "OK", settlements: 1, failed: 0 }],
    ["a failure with none failed", { status: "FAIL", settlements: 1, failed: 0 }],
    ["a pass with one failed", { status: "PASS", settlements: 1, failed: 1 }],
    ["more failed than settled", { status: "FAIL", settlements: 1, failed: 2 }],
    ["a count that is no whole number", { status: "FAIL", settlements: 2, failed: 0.5 }],
    ["no count", { status: "FAIL" }],
  ])("says it cannot be read for %s", async (_, member) => {
    expect(await lines(member)).toEqual([UNREADABLE]);
  });
});
