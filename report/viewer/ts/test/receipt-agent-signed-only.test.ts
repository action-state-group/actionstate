// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Sherlock's ruling (Buzz a6a31c3c): where the shop signed nothing the receipt's
// "Both sides signed" row reads "Signed by your agent only" with the note "The shop
// did not sign this record.", never counts as both sides signed, and no line of
// the page says the shop said, signed or keeps a copy. A settled test payment says
// "Payment recorded. Test payment. No real money moved." Fixtures: real capsulectl-deal
// output (tests/testdata/deal-v1/shop-unsigned, test keys) and a signed deal.

import { createHash } from "node:crypto";
import { jcs } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { FIXTURES, read, type Obj } from "./helpers/receipt-deal-v1-pages.js";

type Page = { bundle: Obj; report: Obj };
const unsigned = (name: "shop" | "agent" | "ucp"): Page => ({
  bundle: read("shop-unsigned", `${name}.bundle.json`),
  report: read("shop-unsigned", `${name}.verify.json`),
});

async function draw(p: Page, extra: object = {}): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  const el = document.createElement("main");
  document.body.append(el);
  await renderEvidenceGraph(p.bundle, el, undefined, {
    registry,
    verifierReport: p.report,
    depth: "L2",
    ...extra,
  });
  return el;
}

// Sentences that are false for a shop that signed nothing: none may appear on its page.
const MUST_NOT_APPEAR: readonly RegExp[] = [
  /Both sides signed/iu,
  /waiting for the seller to say/iu,
  /waiting for the buyer to say/iu,
  /half matches yours/iu,
  /Each half is checked against the other/iu,
  /keeps its own copy, signed by them/iu,
  /Waiting for the other side/iu,
  /Deal agreed/u,
  /Neither side has said yet/iu,
  /Waiting for the seller to say/iu,
  /signed its own copy/iu,
  /Either side can dispute/iu,
  /Dispute window ends/iu,
];

const rowOf = (el: HTMLElement): Element | null =>
  el.querySelector('[data-trust-row="counterparty_half"]');

/** The page's bundle with the report saying the other side signed. The same flag in the book is sealed: changing it there fails the page (#4117). */
function reportSaysSigned(bundle: unknown): Obj {
  const copy = structuredClone(bundle) as Obj;
  const extensions = copy["extensions"] as Record<string, Obj>;
  const input = extensions["x-deal-report/v0"]!["agent_input"] as Obj;
  (input["rests_on"] as Obj)["counterparty_layer"] = true;
  return copy;
}

describe("a deal receipt whose shop signed nothing", () => {
  for (const name of ["shop", "agent"] as const) {
    it(`${name} fixture: the row, its note and none of the false sentences`, async () => {
      const el = await draw(unsigned(name));
      const row = rowOf(el)!;
      expect(row.textContent).toContain("Signed by your agent only");
      expect(row.textContent).toContain("The shop did not sign this record.");
      expect(row.getAttribute("data-stamp")).toBe("agent_only");
      for (const bad of MUST_NOT_APPEAR)
        expect(el.textContent, String(bad)).not.toMatch(bad);
      // Never counted: no "signed" circle in the strip, so no total can fill it.
      expect(el.querySelector('[data-badge-name="signed"]')).toBeNull();
    });
  }

  it("a settled test payment says it in one sentence; no 'Recorded as settled', no 'test money'", async () => {
    // The Muse rehearsal deal (UCP test shop): a simulated payment, the shop signed nothing.
    const el = await draw(unsigned("ucp"));
    expect(el.textContent).toContain(
      "Payment recorded. Test payment. No real money moved.",
    );
    expect(el.textContent).not.toMatch(/Recorded as settled|test money/u);
    for (const bad of MUST_NOT_APPEAR)
      expect(el.textContent, String(bad)).not.toMatch(bad);
    expect(rowOf(el)!.textContent).toContain("Signed by your agent only");
  });

  it("a real payment keeps today's line", async () => {
    const el = await draw(unsigned("shop"));
    expect(el.textContent).not.toContain("Test payment");
  });

  it("the check mark means the agent's signature was checked: not checked stays 'not checked here'", async () => {
    const p = unsigned("shop");
    const el = await draw(p);
    const state = rowOf(el)!.getAttribute("data-check-state");
    expect(["passed", "not_checked"]).toContain(state);
    // Without the page's strict result the signatures were not checked here.
    const bare = await draw(p, { strict: undefined, verifierReport: p.report });
    expect(bare.textContent).not.toMatch(/Both sides signed/iu);
  });

  it("a failed signature is a failed row, never the plain 'agent only' row", async () => {
    const p = unsigned("shop");
    const report = JSON.parse(JSON.stringify(p.report)) as Obj;
    (report.producer_signatures as { status: string }).status = "fail";
    const el = await draw({ bundle: p.bundle, report });
    const row = rowOf(el);
    if (row !== null)
      expect(row.getAttribute("data-check-state")).toBe("failed");
    expect(el.textContent).not.toContain("Signed by your agent only");
  });

  it("an open offer the other side then signed keeps 'Both sides signed' and shows none of these rows", async () => {
    const p = unsigned("shop");
    const signed = reportSaysSigned(p.bundle);
    const report = { ...p.report } as Obj;
    report.bundle_digest = createHash("sha256")
      .update(jcs(signed))
      .digest("hex");
    const el = await draw({ bundle: signed, report });
    expect(rowOf(el)!.textContent).not.toContain("agent only");
    expect(el.textContent).not.toContain("The shop did not sign this record.");
  });

  it("a deal the shop signed keeps its own row", async () => {
    const f = FIXTURES.find((x) => x.name === "keep-copy")!;
    const el = await draw({ bundle: f.bundle(), report: f.report() });
    expect(rowOf(el)!.getAttribute("data-stamp")).toBe("both_sides");
    expect(el.textContent).not.toContain("Signed by your agent only");
  });

  it("the first step is the agent's own record; the top says nothing is waited for", async () => {
    const el = await draw(unsigned("ucp"));
    const t = el.textContent ?? "";
    expect(t).toContain("Order terms recorded");
    expect(t).toContain(
      "Your agent's own record of what you're buying, made before you pay. The shop did not sign it.",
    );
    expect(t).toContain(
      "Your agent recorded the payment. The other terms are not due yet.",
    );
    const shop = (await draw(unsigned("shop"))).textContent ?? "";
    expect(shop).toContain(
      "You've said how it went. No signed records from the shop are part of this purchase, so no answer from it will appear here.",
    );
  });

  it("where the shop could still sign, the waiting lines stay but the first step is not 'Deal agreed'", async () => {
    const p = unsigned("shop");
    const open = reportSaysSigned(p.bundle);
    const report = { ...p.report } as Obj;
    report.bundle_digest = createHash("sha256").update(jcs(open)).digest("hex");
    const el = await draw({ bundle: open, report });
    expect(el.textContent).not.toContain("Deal agreed");
    expect(el.textContent).toContain("Order terms recorded");
    expect(el.textContent).not.toContain("keeps no signed records");
  });

  it("every fixture says 'Deal agreed' exactly when the other side's signed agreement is in the copy", async () => {
    let signed = 0;
    for (const f of FIXTURES) {
      const el = await draw({ bundle: f.bundle(), report: f.report() });
      const t = el.textContent ?? "";
      if (!/Deal agreed|Order terms recorded/u.test(t)) continue;
      const row = rowOf(el);
      const both =
        row !== null && row.getAttribute("data-stamp-state") === "filled";
      if (both) signed++;
      expect(t.includes("Deal agreed"), f.name).toBe(both);
    }
    expect(signed).toBeGreaterThan(0);
  });

  it("no 'Waiting' badge where the shop signed nothing", async () => {
    for (const name of ["shop", "agent", "ucp"] as const) {
      const el = await draw(unsigned(name));
      expect(el.querySelector('[data-mood="waiting"]'), name).toBeNull();
      expect(el.textContent, name).not.toMatch(/\bWaiting\b/u);
    }
  });
});
