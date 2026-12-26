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
import { editedDealPage, read } from "./helpers/receipt-deal-v1-pages.js";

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
      "Your agent recorded a deposit of $40.00 received. No record shows that the rest of the $240.00 price was paid.",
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
      "The seller's agent recorded a deposit of $40.00 received. No record shows that the rest of the $240.00 price was paid.",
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

// actionstate#3502: a payee leg settles `received` plus `receive_fee` (x-deal-v1
// PROFILE section 8). The model is edited: the buyer owes USD 40.00.
const usd = (value: string, assetScale = 2) => ({
  assetCode: "USD",
  assetScale,
  value,
});

async function statusOf(
  copy: "seller" | "seller-shared",
  received: ReturnType<typeof usd>,
  fee: ReturnType<typeof usd>,
): Promise<string> {
  const el = await editedDealPage(
    {
      name: `shop-unsigned/${copy}`,
      bundle: () => read("shop-unsigned", `${copy}.bundle.json`),
      report: () => read("shop-unsigned", `${copy}.verify.json`),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      const model = m as any;
      const row = model.rows.find((r: any) => r.id === "paid_as_agreed");
      row.owed = { amount_minor: 4000, currency: "USD" };
      let legs = 0;
      for (const s of model.sealed_steps) {
        if (!s.money.received) continue;
        legs++;
        s.money.received.value = received;
        s.money.receive_fee.value = fee;
      }
      expect(legs).toBe(1);
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  return el.querySelector('[data-td-term="paid_as_agreed"] summary')!
    .textContent!;
}

// The buyer's own deal, its one payment replaced by the seller's payee leg in
// the other side's book.
async function buyerStatusOf(
  received: ReturnType<typeof usd>,
  fee: ReturnType<typeof usd>,
): Promise<string> {
  const el = await editedDealPage(
    {
      name: "money-direction/sale-buyer",
      bundle: () => read("money-direction", "sale-buyer.bundle.json"),
      report: () => read("money-direction", "sale-buyer.verify.json"),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      const model = m as any;
      expect(model.role).toBe("buyer");
      const row = model.rows.find((r: any) => r.id === "paid_as_agreed");
      row.owed = { amount_minor: 4000, currency: "USD" };
      const [s, ...rest] = model.sealed_steps.filter(
        (s: any) => s.money.amount || s.money.received,
      );
      // No other record of money: only the seller's leg can answer the term.
      for (const other of rest) other.money = {};
      s.money = {
        received: { ...s.money.amount, value: received },
        receive_fee: { ...s.money.amount, value: fee },
      };
      s.leg = { ...s.leg, value: { ...s.leg.value, leg: "payee_observed" } };
      s.book = { ...s.book, value: "other" };
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  return el.querySelector('[data-td-term="paid_as_agreed"] summary')!
    .textContent!;
}

describe("a payee leg's receive fee", () => {
  const PAID = /payment recorded/iu;

  it.each([
    ["at the same scale", usd("3970"), usd("30")],
    ["at a finer scale", usd("3970"), usd("3000", 4)],
    ["with the amount at the finer scale", usd("397000", 4), usd("30")],
    ["with no fee taken", usd("4000"), usd("0")],
  ])("a fee %s pays the term", async (_, received, fee) => {
    for (const copy of ["seller", "seller-shared"] as const)
      expect(await statusOf(copy, received, fee)).toMatch(PAID);
  });

  it("on the buyer's page, from the seller's leg", async () => {
    expect(await buyerStatusOf(usd("3970"), usd("30"))).toMatch(PAID);
    expect(await buyerStatusOf(usd("3969"), usd("30"))).not.toMatch(PAID);
  });

  it.each([
    ["a short payment", usd("3969"), usd("30")],
    ["a short payment at a finer scale", usd("3970"), usd("2999", 4)],
    ["an over-payment", usd("4000"), usd("30")],
    ["a fee in another unit", usd("3970"), { ...usd("30"), assetCode: "EUR" }],
  ])("%s does not pay the term", async (_, received, fee) => {
    expect(await statusOf("seller", received, fee)).not.toMatch(PAID);
  });
});

it("two failed tries of one amount, written at two scales, are one payment that failed", async () => {
  const el = await editedDealPage(
    {
      name: "shop-unsigned/seller",
      bundle: () => read("shop-unsigned", "seller.bundle.json"),
      report: () => read("shop-unsigned", "seller.verify.json"),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      const model = m as any;
      const row = model.rows.find((r: any) => r.id === "paid_as_agreed");
      row.owed = { amount_minor: 4000, currency: "USD" };
      const first = model.sealed_steps.find((s: any) => s.money.received);
      const attempt = (s: any, fee: ReturnType<typeof usd>, ref: string) => ({
        ...s,
        leg: {
          ...s.leg,
          value: {
            ...s.leg.value,
            status: "failed",
            payment_ref: { type: "t", value: ref },
          },
        },
        money: {
          received: { ...s.money.received, value: usd("3970") },
          receive_fee: { ...s.money.receive_fee, value: fee },
        },
      });
      const second = attempt(first, usd("3000", 4), "two");
      model.sealed_steps.splice(
        model.sealed_steps.indexOf(first),
        1,
        attempt(first, usd("30"), "one"),
        second,
      );
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  expect(
    el.querySelector('[data-td-term="paid_as_agreed"] summary')!.textContent,
  ).toMatch(/failed/iu);
});

it("the amount still reads as the leg received it", async () => {
  const el = await editedDealPage(
    {
      name: "shop-unsigned/seller",
      bundle: () => read("shop-unsigned", "seller.bundle.json"),
      report: () => read("shop-unsigned", "seller.verify.json"),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      for (const s of (m as any).sealed_steps) {
        if (!s.money.received) continue;
        s.money.received.value = usd("3970");
        s.money.receive_fee.value = usd("30");
      }
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  expect(el.querySelector('[data-tile="amount"]')!.textContent).toContain(
    "Received$39.70",
  );
});
