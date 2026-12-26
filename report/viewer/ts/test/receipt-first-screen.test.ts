// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3307, Sherlock's first-screen defects (issuecomment-8085155908):
// a deposit is not headed as the whole price paid, and a recorded payment says
// whose record it is where the other side signed nothing.

import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { read } from "./helpers/receipt-deal-v1-pages.js";

async function draw(name: string): Promise<HTMLElement> {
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

const headline = (el: HTMLElement) =>
  el.querySelector("[data-headline]")?.textContent ?? "";
const closing = (el: HTMLElement) =>
  el.querySelector('[data-surface="payment-note"]')?.textContent?.trim() ?? "";

describe("a deposit", () => {
  it("is headed as a deposit, on the own copy and the copy made for the buyer", async () => {
    expect(headline(await draw("seller"))).toBe(
      "Your agent recorded a deposit of $40.00 received. No record shows the rest of the $240.00 price paid.",
    );
    expect(headline(await draw("seller-shared"))).toBe(
      "The seller's agent recorded a deposit of $40.00 received. No record shows the rest of the $240.00 price paid.",
    );
  });

  it("closes as a deposit, never as the price settled", async () => {
    expect(closing(await draw("seller"))).toBe(
      "A deposit is recorded as settled; this page checks no payment proof.",
    );
  });
});

describe("a payment the other side signed nothing about", () => {
  it.each(["shop", "agent", "ucp"])(
    "says whose record it is (%s)",
    async (name) => {
      const el = await draw(name);
      expect(headline(el)).not.toMatch(/^Payment recorded/u);
    },
  );
});
