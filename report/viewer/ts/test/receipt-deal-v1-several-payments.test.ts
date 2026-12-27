// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3476: with two or more payment rows the payment check does not
// run, and each of those rows says why. One payment row reads as before.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";

type Obj = Record<string, unknown>;
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): unknown;
    render(model: unknown, host: object): void | Promise<void>;
  };
};
const WHY =
  "Payment check: not run. It does not yet handle a deal with more than one payment.";

async function draw(rows: number, extra: Obj[] = []): Promise<string> {
  const bundle = JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "deal-v1",
        "keep-copy.bundle.json",
      ),
      "utf8",
    ),
  ) as Obj;
  const input = ((bundle["extensions"] as Obj)["x-deal-report/v0"] as Obj)[
    "agent_input"
  ] as { rows: Obj[] };
  const first = { ...input.rows[0]!, check: "not_run" };
  input.rows = [
    first,
    ...(rows > 1 ? [{ ...first, id: "cashback", owed_by: "seller" }] : []),
    ...extra.map((e) => ({ ...first, ...e })),
  ];
  const module = core.createModule("deal", {
    localTime: true,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const model = await module.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  const regions = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  await module.render(model, {
    ...regions,
    depth: "L2",
    setChromeClass: () => undefined,
  });
  return Object.values(regions)
    .map((r) => r.textContent)
    .join(" ");
}

describe("the payment check over several payment rows (#3476)", () => {
  it("says why on each of two payment rows", async () => {
    const text = await draw(2);
    expect(text.split(WHY).length - 1).toBeGreaterThanOrEqual(2);
  });

  it("ignores a row that is not recomputed", async () => {
    const text = await draw(2, [{ id: "deposit", check: "not_recomputed" }]);
    expect(text.split(WHY).length - 1).toBeGreaterThanOrEqual(2);
  });

  it("does not count an owed with another member as a payment", async () => {
    const text = await draw(1, [
      { id: "other", owed: { amount_minor: 1, currency: "USD", note: "x" } },
    ]);
    expect(text).not.toContain(WHY);
  });

  it("leaves one payment row as it was", async () => {
    const text = await draw(1);
    expect(text).toContain("Payment check: not run");
    expect(text).not.toContain(WHY);
  });
});
