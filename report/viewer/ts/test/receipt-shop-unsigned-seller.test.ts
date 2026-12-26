// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3411 (Sherlock's words): where the buyer signed nothing and the
// holder is the seller, the page speaks of a sale and of the buyer, never of a
// shop or a purchase. The fixtures are real capsulectl-deal output of a private
// sale with a deposit received: tests/testdata/deal-v1/shop-unsigned (test keys),
// the seller's own copy and the copy the seller made for the buyer.

import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { read } from "./helpers/receipt-deal-v1-pages.js";

async function draw(name: "seller" | "seller-shared"): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  const el = document.createElement("main");
  document.body.append(el);
  await renderEvidenceGraph(
    read("shop-unsigned", `${name}.bundle.json`),
    el,
    undefined,
    {
      registry,
      verifierReport: read("shop-unsigned", `${name}.verify.json`),
      depth: "L2",
    },
  );
  return el;
}

const BUYER_WORDS = /\bshop\b|\bpurchase\b|what you're buying/iu;
const NO_ANSWER =
  "No signed records from the buyer are part of this sale, so no answer from them will appear here.";

describe("a seller's page where the buyer signed nothing", () => {
  it("own copy: a sale, the buyer, and the seller's own date and policy", async () => {
    const el = await draw("seller");
    expect(el.querySelector("[data-shop-unsigned]")?.textContent).toBe(
      "This is your own record. The buyer did not sign it, so it does not show that they agreed to its terms. You can't raise a dispute on this sale from here yet. Contact the buyer directly.",
    );
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "Your agent recorded a deposit of $40.00 received. No record shows the rest of the $240.00 price paid.",
    );
    expect(
      el.querySelector('[data-shop-delivery="shop"]')?.textContent,
    ).toMatch(/^Your agent recorded that you said it would arrive by .+\.$/u);
    expect(el.textContent).toContain(
      "Your agent's own record of what you're selling, made before payment. The buyer did not sign it.",
    );
    expect(el.textContent).toContain("The buyer did not sign this record.");
    expect(el.textContent).not.toMatch(BUYER_WORDS);
  });

  it("the copy the seller made: speaks of the seller and the buyer", async () => {
    const el = await draw("seller-shared");
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "The seller's agent recorded a deposit of $40.00 received. No record shows the rest of the $240.00 price paid.",
    );
    expect(
      el.querySelector('[data-shop-delivery="shop"]')?.textContent,
    ).toMatch(
      /^The seller's agent recorded that the seller said it would arrive by .+\.$/u,
    );
    expect(el.textContent).toContain(
      "Refund policy link the seller's agent recorded:",
    );
    expect(el.textContent).toContain("Signed by the seller's agent only");
    expect(el.textContent).not.toMatch(BUYER_WORDS);
  });
});
