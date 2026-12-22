// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Sherlock's ruling (Buzz 4009dd0a): on a deal receipt page where the shop signed
// nothing (the offer is to no key and the report finds no counterparty layer), the
// page names no dispute window, says the record is the holder's own, and says where
// the delivery date came from. The fixtures are real capsulectl-deal output of a
// retail purchase paid and then recorded "not delivered": tests/testdata/deal-v1/
// shop-unsigned (test keys). A deal the shop did sign keeps its window.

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
const unsigned = (name: "shop" | "agent"): Page => ({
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

const SAYS =
  "This is your own record. The shop did not sign it or agree to its dates. Muse can't raise a dispute on this purchase yet. Contact the shop directly.";
const WINDOW = /can dispute|can challenge|Dispute window ends|Dispute a term/iu;

describe("a deal receipt whose shop signed nothing", () => {
  it("shop's date and policy: says so, names no dispute window, offers no dispute", async () => {
    const el = await draw(unsigned("shop"));
    expect(el.querySelector("[data-shop-unsigned]")?.textContent).toBe(SAYS);
    expect(
      el.querySelector('[data-shop-delivery="shop"]')?.textContent,
    ).toMatch(/^The shop said it would arrive by .*2026.*\.$/u);
    expect(el.querySelector('[data-shop-delivery="agent"]')).toBeNull();
    const a = el.querySelector("a[data-shop-refund]");
    expect(a?.textContent).toBe("The shop's refund policy");
    expect(a?.getAttribute("href")).toBe("https://kettle.example/refunds");
    expect(el.textContent).not.toMatch(WINDOW);
    expect(el.querySelector('[data-tile="challenge"]')).toBeNull();
    // The buyer's own statement stays beside it.
    expect(el.textContent).toMatch(/not met/iu);
  });

  it("the agent's date: says the shop gave none, no policy link", async () => {
    const el = await draw(unsigned("agent"));
    expect(el.querySelector("[data-shop-unsigned]")?.textContent).toBe(SAYS);
    expect(
      el.querySelector('[data-shop-delivery="agent"]')?.textContent,
    ).toMatch(
      /^The shop gave no delivery date\. Your agent set .*2026.* as the date to check by\.$/u,
    );
    expect(el.querySelector("a[data-shop-refund]")).toBeNull();
    expect(el.textContent).not.toMatch(WINDOW);
  });

  it("an open offer the other side then signed keeps its dispute line and gets none of these lines", async () => {
    const p = unsigned("shop");
    const text = JSON.stringify(p.bundle);
    expect(text).toContain('"counterparty_layer":false');
    const signed = JSON.parse(
      text
        .split('"counterparty_layer":false')
        .join('"counterparty_layer":true'),
    ) as Obj;
    const report = { ...p.report } as Obj;
    report.bundle_digest = createHash("sha256")
      .update(jcs(signed))
      .digest("hex");
    const el = await draw({ bundle: signed, report });
    expect(el.querySelector("[data-shop-unsigned]")).toBeNull();
    expect(el.querySelector("[data-shop-delivery]")).toBeNull();
    expect(el.querySelector("a[data-shop-refund]")).toBeNull();
  });

  it("a deal the shop signed (the offer is to a key) is unchanged", async () => {
    const f = FIXTURES.find((x) => x.name === "keep-copy")!;
    const el = await draw({ bundle: f.bundle(), report: f.report() });
    expect(el.querySelector("[data-shop-unsigned]")).toBeNull();
    expect(el.textContent).toMatch(/can dispute/iu);
  });
});
