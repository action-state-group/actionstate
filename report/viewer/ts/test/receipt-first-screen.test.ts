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
import {
  drawPage,
  editedDealPage,
  read,
} from "./helpers/receipt-deal-v1-pages.js";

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
      "Your agent recorded a deposit of $40.00 received. No record shows that the rest of the $240.00 price was paid.",
    );
    expect(headline(await draw("seller-shared"))).toBe(
      "The seller's agent recorded a deposit of $40.00 received. No record shows that the rest of the $240.00 price was paid.",
    );
  });

  it("closes as a deposit, never as the price settled", async () => {
    expect(closing(await draw("seller"))).toBe(
      "A deposit is recorded as paid; this page checks no proof of payment.",
    );
  });
});

const SELLER_DEPOSIT = {
  name: "shop-unsigned/seller",
  bundle: () => read("shop-unsigned", "seller.bundle.json"),
  report: () => read("shop-unsigned", "seller.verify.json"),
};
const CASH_ONE = {
  name: "cash/cash-one",
  bundle: () => read("cash", "cash-one.bundle.json"),
  report: () => read("cash", "cash-one.verify.json"),
};
type Price = { value: { minor: number; currency: string } };

describe("a deposit on a signed sale, or in cash", () => {
  it("is headed as a deposit where the buyer signed", async () => {
    const el = await editedDealPage(SELLER_DEPOSIT, (model) => {
      model.shop_unsigned = false;
    });
    expect(headline(el)).toBe(
      "Your agent recorded a deposit of $40.00 received. No record shows that the rest of the $240.00 price was paid.",
    );
  });

  it("still says cash", async () => {
    const el = await editedDealPage(CASH_ONE, (model) => {
      (model.price as Price).value.minor = 24000;
    });
    expect(headline(el)).toBe(
      "Your agent recorded a deposit of $40.00 received in cash. No record shows that the rest of the $240.00 price was paid.",
    );
    // Cash received keeps its own closing line (#3433), deposit or not.
    expect(closing(el)).toBe(
      "You recorded the payment as received in cash; no payment reference confirms it.",
    );
  });

  it("is not a deposit when the price is paid in full", async () => {
    const el = await drawPage(CASH_ONE, "page");
    expect(headline(el)).not.toMatch(/deposit/iu);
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

type Step = {
  record: string;
  leg: { value: { leg: string; payment_ref: unknown } };
  money: Record<string, { value: { value: string }; src: unknown }>;
};
const legStep = (model: unknown): Step =>
  (model as { sealed_steps: Step[] }).sealed_steps.find((s) => s.leg !== null)!;
const copy = <T>(x: T): T => JSON.parse(JSON.stringify(x)) as T;

describe("the deposit line says only what the records leave", () => {
  const SALE = {
    name: "money-direction/sale-seller",
    bundle: () => read("money-direction", "sale-seller.bundle.json"),
    report: () => read("money-direction", "sale-seller.verify.json"),
  };
  it.each([
    ["the same payment in both books", false],
    ["another payment in the buyer's book", true],
  ])("with %s", async (_, another) => {
    const el = await editedDealPage(SALE, (model) => {
      (model.price as Price).value.minor = 24000;
      const theirs = (
        model.sealed_steps as (Step & { book: { value: string } })[]
      ).find((s) => s.leg !== null && s.book.value === "other")!;
      if (another) theirs.leg.value.payment_ref = { type: "t", value: "rest" };
    });
    expect(headline(el).includes("No record shows that the rest")).toBe(
      !another,
    );
  });

  it("counts the receive fee as paid", async () => {
    const el = await editedDealPage(SELLER_DEPOSIT, (model) => {
      (model.price as Price).value.minor = 4000;
      const leg = legStep(model);
      leg.money["received"]!.value.value = "3970";
      leg.money["receive_fee"]!.value.value = "30";
    });
    expect(headline(el)).not.toContain("deposit");
    expect(closing(el)).not.toContain("deposit");
  });

  it("does not print a price the shared copy withholds", async () => {
    const el = await editedDealPage(
      {
        name: "shop-unsigned/seller-shared",
        bundle: () => read("shop-unsigned", "seller-shared.bundle.json"),
        report: () => read("shop-unsigned", "seller-shared.verify.json"),
      },
      (model) => {
        const price = model.price as { src: Record<string, unknown> };
        price.src = { ...price.src, report: "deal_offer" };
      },
    );
    expect(headline(el)).not.toContain("$240.00");
    expect(closing(el)).not.toContain("deposit");
  });
});

describe("a payment to a shop that signed nothing, once the buyer has said how it went (#3413)", () => {
  it.each([
    [false, "Your agent recorded the payment. You've said how it went."],
    [
      true,
      "The buyer's agent recorded the payment. The buyer has said how it went.",
    ],
  ])("shown to others: %s", async (others, lead) => {
    const el = await editedDealPage(
      {
        name: "shop-unsigned/ucp",
        bundle: () => read("shop-unsigned", "ucp.bundle.json"),
        report: () => read("shop-unsigned", "ucp.verify.json"),
      },
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      (model: any) => {
        const step = model.sealed_steps.find(
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          (s: any) => s.shown && s.book.value === "holder",
        );
        step.statements = {
          value: model.rows.map((r: { id: string }, i: number) => ({
            row: r.id,
            value: "met",
            i,
          })),
          src: { record: step.record, path: "/payload/body/statements" },
        };
        if (others) model.report.audience = "share";
      },
    );
    expect(el.textContent).toContain(
      lead +
        " No signed records from the shop are part of this purchase, so no answer from it will appear here.",
    );
  });
});
