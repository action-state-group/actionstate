// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The "Done" line claims only what the page checked (capsule-viewer#742): it says "Done: recorded as settled" and never
 * "both sides say the same", a comparison of the two sides' statements this page never makes (its check of the other
 * side's half covers their agreement only, ts/src/counterparty-half.ts). Sherlock2's wording, 2026-12-01.
 */
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { FIXTURES, drawPage } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): void;
  };
};
const OLD = "both sides say the same";
const DONE = "Done: recorded as settled";

async function moodWith(bundle: Obj, edit: (m: Obj) => void): Promise<string> {
  const mod = core.createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const m = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  edit(m);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  return host.L0.querySelector("[data-mood]")?.textContent ?? "";
}

describe("the Done line claims only what the page checked (#742)", () => {
  it("every fixture page that draws Done says only 'recorded as settled'", async () => {
    let seen = 0;
    for (const f of FIXTURES) {
      const root = await drawPage(f, null);
      const mood = root.querySelector('[data-mood="done"]');
      if (mood === null) continue;
      seen++;
      expect(mood.textContent, f.name).toBe(DONE);
      expect(root.textContent, f.name).not.toContain(OLD);
    }
    expect(seen).toBeGreaterThan(0);
  });

  it("even where this page checked the other side's half, the line makes no both-sides claim (the half covers the agreement only)", async () => {
    const done = [];
    for (const x of FIXTURES)
      if ((await drawPage(x, null)).querySelector('[data-mood="done"]'))
        done.push(x);
    expect(done.length).toBeGreaterThan(0);
    const bundle = done[0]!.bundle() as Obj;
    for (const [half, page] of [
      ["verified", "pass"],
      ["verified", null],
      [null, null],
    ] as const)
      expect(
        await moodWith(bundle, (m) => {
          m["counterparty_half"] = half;
          m["counterparty_half_page"] = page;
        }),
      ).toBe(DONE);
  });
});
