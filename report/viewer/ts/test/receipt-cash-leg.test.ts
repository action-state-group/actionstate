// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3433 (Sherlock's words): a cash leg carries no reference, so each
// cash record is its own payment, the page says who recorded the cash, and a
// term two equal receipts fit reads "Cannot tell". The fixtures are described in
// tests/testdata/deal-v1/cash/README.md.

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

async function draw(dir: string, name: string): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  const el = document.createElement("main");
  document.body.append(el);
  await renderEvidenceGraph(read(dir, `${name}.bundle.json`), el, undefined, {
    registry,
    verifierReport: read(dir, `${name}.verify.json`),
    depth: "L2",
  });
  return el;
}

const OWN =
  "You recorded $40.00 received in cash. This is your own statement: no payment reference confirms it.";
const OTHERS =
  "The seller recorded $40.00 received in cash. This is their own statement: no payment reference confirms it.";
const TWICE =
  "Two cash payments of $40.00 are recorded against this term, which asks for one. This page cannot tell a second payment from one payment recorded twice.";
const HEADLINE =
  "Two cash payments of $40.00 are recorded for one term, so this page cannot tell what was paid.";
const NO_REF = "None: cash has no reference.";

const steps = (el: HTMLElement, text: string) =>
  [...el.querySelectorAll(".cv-rcpt-step__title")].filter(
    (n) => n.textContent === text,
  ).length;
const term = (el: HTMLElement) =>
  el.querySelector('[data-td-term="paid_as_agreed"]') as HTMLElement;
/** The record ids of the cash lines listed under the term. */
const cashLines = (el: HTMLElement) =>
  [...term(el).querySelectorAll("[data-term-payment]")]
    .filter((n) => n.textContent?.includes(OWN))
    .map((n) => n.getAttribute("data-term-payment"));
const shown = (el: HTMLElement) =>
  term(el).querySelector("[data-row-shown]")?.getAttribute("data-row-shown");

describe("cash legs", () => {
  it("two equal receipts: two payments, the term cannot tell, and why", async () => {
    const el = await draw("cash", "cash-two");
    expect(steps(el, OWN)).toBe(2);
    expect(el.textContent?.split(NO_REF)).toHaveLength(3);
    expect(shown(el)).toBe("cannot_tell");
    expect(term(el).querySelector("summary")?.textContent).toContain(
      "Cannot tell",
    );
    expect(term(el).querySelector("summary")?.textContent).not.toMatch(
      /paid|payment recorded/iu,
    );
    expect(term(el).querySelector("[data-term-cash-twice]")?.textContent).toBe(
      TWICE,
    );
    const headline = el.querySelector("[data-headline]")!;
    expect(headline.getAttribute("data-top-line")).toBe("cannot_tell");
    expect(headline.textContent).toBe(HEADLINE);
    const note = el.querySelector('[data-surface="payment-note"]');
    expect(note?.textContent).toBe(" This page checks no payment proof.");
    expect(
      el.querySelector('[data-surface="closing"]')?.textContent,
    ).not.toMatch(/recorded as settled/u);
    // Both receipts are listed under the term, each with its own record.
    expect(cashLines(el)).toHaveLength(2);
    expect(new Set(cashLines(el)).size).toBe(2);
    // The reason comes first in the opened term.
    expect(term(el).querySelector(".td-rb")?.firstElementChild).toBe(
      term(el).querySelector("[data-term-cash-twice]"),
    );
    expect(term(el).querySelectorAll("li[data-basis]")).toHaveLength(1);
  });

  it("one receipt: the term's payment is recorded, in the recorder's words", async () => {
    const el = await draw("cash", "cash-one");
    expect(steps(el, OWN)).toBe(1);
    expect(shown(el)).toBe("payment_recorded");
    expect(el.querySelector("[data-term-cash-twice]")).toBeNull();
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "Your agent recorded $40.00 received in cash. The other terms are not due yet.",
    );
    expect(el.textContent).toContain("Recorded as received in cash");
    expect(el.querySelector('[data-surface="payment-note"]')?.textContent).toBe(
      " You recorded the payment as received in cash; no payment reference confirms it.",
    );
  });

  it.each([
    [3, "Three"],
    [10, "Ten"],
    [11, "11"],
  ])("says the count of %i receipts as %s", async (n, said) => {
    const el = await editedDealPage(
      {
        name: "cash/cash-two",
        bundle: () => read("cash", "cash-two.bundle.json"),
        report: () => read("cash", "cash-two.verify.json"),
      },
      (model) => {
        const all = model.sealed_steps as { record: string; leg: unknown }[];
        const cash = all.filter((s) => s.leg !== null);
        for (let i = cash.length; i < n; i++)
          all.push({ ...cash[0]!, record: String(i).repeat(64).slice(0, 64) });
      },
    );
    expect(el.querySelector("[data-term-cash-twice]")?.textContent).toMatch(
      new RegExp(
        `^${said} cash payments of \\$40\\.00 are recorded against`,
        "u",
      ),
    );
    expect(el.querySelector("[data-headline]")?.textContent).toMatch(
      new RegExp(`^${said} cash payments of`, "u"),
    );
    const lines = [...term(el).querySelectorAll("[data-term-payment]")].map(
      (node) => node.getAttribute("data-term-payment"),
    );
    expect(lines).toHaveLength(n);
    expect(new Set(lines).size).toBe(n);
  });

  it("a cash reference with a value is shared as any reference is", async () => {
    const el = await editedDealPage(
      {
        name: "cash/cash-two",
        bundle: () => read("cash", "cash-two.bundle.json"),
        report: () => read("cash", "cash-two.verify.json"),
      },
      (model) => {
        type Leg = { cash?: boolean; payment_ref: { value: string } };
        for (const s of model.sealed_steps as { leg: { value: Leg } | null }[])
          if (s.leg !== null) {
            s.leg.value.payment_ref.value = "ref-1";
            delete s.leg.value.cash;
          }
      },
    );
    expect(shown(el)).toBe("payment_recorded");
    expect(el.querySelector("[data-term-cash-twice]")).toBeNull();
  });

  it.each([
    [
      "the signed sale, the seller's own copy",
      "cash-signed-seller",
      "You recorded cash received",
      "You recorded the payment as received in cash; no payment reference confirms it.",
    ],
    [
      "the signed sale, the buyer's copy",
      "cash-buyer",
      "Seller recorded cash received",
      "The seller recorded the payment as received in cash; no payment reference confirms it.",
    ],
    [
      "the unsigned sale, the seller's own copy",
      "cash-one",
      "You recorded cash received",
      "You recorded the payment as received in cash; no payment reference confirms it.",
    ],
    [
      "the unsigned sale, the copy for the buyer",
      "cash-one-shared",
      "Seller recorded cash received",
      "The seller recorded the payment as received in cash; no payment reference confirms it.",
    ],
  ])(
    "%s: the paid term and the closing line name cash",
    async (_, name, state, closing) => {
      const el = await draw("cash", name);
      expect(shown(el)).toBe("payment_recorded");
      const label = term(el).querySelector("[data-row-shown]")!.textContent;
      expect(label).toBe(state);
      expect(
        el.querySelector('[data-surface="payment-note"]')?.textContent,
      ).toBe(` ${closing}`);
      expect(
        el.querySelector('[data-surface="closing"]')?.textContent,
      ).not.toMatch(/recorded as settled/u);
    },
  );

  it.each(["pending", "failed"])(
    "a signed sale with a %s cash leg beside the settled one keeps both statuses",
    async (status) => {
      const el = await editedDealPage(
        {
          name: "cash/cash-signed-seller",
          bundle: () => read("cash", "cash-signed-seller.bundle.json"),
          report: () => read("cash", "cash-signed-seller.verify.json"),
        },
        (model) => {
          type Step = {
            record: string;
            leg: { value: Record<string, unknown> } | null;
          };
          const all = model.sealed_steps as Step[];
          const cash = all.find((s) => s.leg !== null)!;
          all.push({
            ...cash,
            record: "f".repeat(64),
            leg: { ...cash.leg!, value: { ...cash.leg!.value, status } },
          });
        },
      );
      expect(
        el.querySelector('[data-surface="payment-note"]')?.textContent,
      ).toBe(
        ` The payment is recorded as settled and ${status}; this page checks no payment proof.`,
      );
    },
  );

  const HOLDER_SELLER = "This copy was made from the seller's records.";

  it("the unsigned copy for the buyer says once that the holder is the seller", async () => {
    const el = await draw("cash", "cash-one-shared");
    expect(el.querySelector('[data-surface="party"]')?.textContent).toBe(
      // The reader's side of the names line (actionstate#4572 finding 3): the buyer reads that it is named by its role too.
      `This copy names no one, you included: each side is named by its role, the seller and you, the buyer. ${HOLDER_SELLER}`,
    );
    expect(el.textContent?.split(HOLDER_SELLER)).toHaveLength(2);
  });

  it("says nothing of the holder's side where the copy does not show it", async () => {
    const registry = createPresentationRegistry();
    for (const m of receiptModules())
      registry.register({
        ...m,
        buildModel: (context: unknown) => {
          const model = m.buildModel(context as never) as { role: unknown };
          model.role = null;
          return model as never;
        },
      } as typeof m);
    const el = document.createElement("main");
    document.body.append(el);
    await renderEvidenceGraph(
      read("cash", "cash-one-shared.bundle.json"),
      el,
      undefined,
      {
        registry,
        verifierReport: read("cash", "cash-one-shared.verify.json"),
        depth: "L2",
      },
    );
    expect(el.querySelector('[data-surface="party"]')?.textContent).toBe(
      "Names are left out of this copy.",
    );
    expect(el.textContent).not.toContain(HOLDER_SELLER);
  });

  it.each([
    ["refund-buyer", "You recorded", "your", "payment and its refund are"],
    ["refund-seller", "The buyer recorded", "their", "payment is"],
  ])(
    "a cash refund, %s: the buyer's own statement, never cash the seller received",
    async (name, who, whose, recorded) => {
      const el = await draw("cash", name);
      expect(el.textContent).toContain(
        `${who} a refund of $40.00 received in cash. This is ${whose} own statement: no payment reference confirms it.`,
      );
      expect(el.textContent).toContain("None: cash has no reference.");
      expect(el.textContent).not.toMatch(
        /seller('s agent)? (recorded|received)[^.]*cash|Recorded as received in cash/iu,
      );
      expect(
        el.querySelector('[data-surface="payment-note"]')?.textContent,
      ).toBe(
        ` The ${recorded} recorded as settled; this page checks no payment proof.`,
      );
    },
  );

  it.each([
    ["cash-owed-seller", "The buyer recorded"],
    ["cash-owed-buyer", "You recorded"],
  ])(
    "a row the seller owes, paid back in cash, %s: the seller's copy does not count it as received",
    async (name, who) => {
      const el = await draw("cash", name);
      expect(el.querySelector("[data-headline]")!.textContent).not.toMatch(
        /payment recorded/iu,
      );
      expect(el.querySelector('[data-tile="amount"]')).toBeNull();
      expect(el.textContent).not.toMatch(/seller('s agent)? recorded/iu);
      expect(el.textContent).toContain(
        `${who} receiving $5.00 in cash (cashback)`,
      );
    },
  );

  it.each(["cash-owed-equal-buyer", "cash-owed-equal-seller"])(
    "cash the seller paid back, equal to the price, %s: never read as the buyer's payment",
    async (name) => {
      const el = await draw("cash", name);
      expect(el.querySelector("[data-headline]")!.textContent).not.toMatch(
        /payment recorded/iu,
      );
      expect(term(el).textContent).not.toMatch(
        /Payment recorded|recorded cash received/iu,
      );
    },
  );

  it("the seller's own receipt stays theirs beside the buyer's cashback receipt", async () => {
    const el = await draw("cash", "cash-owed-both-seller");
    const tile = el.querySelector('[data-tile="amount"]')!.textContent;
    expect(tile).toContain("Received");
    expect(tile).toContain("$40.00");
    expect(tile).not.toContain("$5.00");
  });

  it.each(["cash-owed-both-buyer", "cash-owed-both-seller"])(
    "%s: a cashback the seller paid does not change the cash closing line",
    async (name) => {
      const el = await draw("cash", name);
      const said = el.querySelector(
        '[data-surface="payment-note"]',
      )!.textContent;
      expect(said).toContain("cash");
      expect(said).not.toContain("recorded as settled");
    },
  );

  it("a sale the buyer signed: the headline names cash", async () => {
    const el = await editedDealPage(
      {
        name: "cash/cash-one",
        bundle: () => read("cash", "cash-one.bundle.json"),
        report: () => read("cash", "cash-one.verify.json"),
      },
      (model) => {
        model.shop_unsigned = false;
      },
    );
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "Payment recorded as received in cash. Neither side has said yet whether the other terms were met.",
    );
  });

  it("an unsigned sale the seller has spoken on: the headline names cash", async () => {
    const el = await editedDealPage(
      {
        name: "cash/cash-one",
        bundle: () => read("cash", "cash-one.bundle.json"),
        report: () => read("cash", "cash-one.verify.json"),
      },
      (model) => {
        type Step = { statements: { value: { row: string }[] } | null };
        const step = (model.sealed_steps as Step[]).find(
          (s) => (s.statements?.value.length ?? 0) > 0,
        )!;
        const said = step.statements!.value;
        said.push({ ...said[0]!, row: "delivered" });
      },
    );
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "Your agent recorded $40.00 received in cash. You've said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.",
    );
  });

  it("a page shown to others names the seller, not you", async () => {
    const el = await drawPage(
      {
        name: "cash/cash-one",
        bundle: () => read("cash", "cash-one.bundle.json"),
        report: () => read("cash", "cash-one.verify.json"),
      },
      "page",
    );
    expect(steps(el, OTHERS)).toBe(1);
    expect(el.textContent).not.toContain("You recorded");
    expect(el.querySelector("[data-headline]")?.textContent).toBe(
      "The seller's agent recorded $40.00 received in cash. The seller hasn't said yet whether the other terms were met.",
    );
    expect(el.textContent).toContain("Recorded as received in cash");
  });

  it("a payer leg gets no cash words", async () => {
    const el = await draw("cash", "cash-payer");
    expect(el.textContent).toContain("Payment recorded as settled: $40.00");
    expect(el.textContent).not.toContain("received in cash");
    expect(el.textContent).not.toContain(NO_REF);
  });

  it("says nothing of cash on a leg with a reference", async () => {
    const el = await draw("shop-unsigned", "seller");
    expect(el.textContent).not.toMatch(/\bcash\b/iu);
  });
});

// actionstate#3502: a cash leg's received and receive_fee are summed like any
// payee leg's, so a receipt net of a fee still counts as one of the two.
it("a cash receipt net of a fee still fits the term it was paid for", async () => {
  const el = await editedDealPage(
    {
      name: "cash/cash-two",
      bundle: () => read("cash", "cash-two.bundle.json"),
      report: () => read("cash", "cash-two.verify.json"),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      const [first] = (m as any).sealed_steps.filter(
        (s: any) => s.money.received,
      );
      const usd = (value: string) => ({
        assetCode: "USD",
        assetScale: 2,
        value,
      });
      first.money.received = { ...first.money.received, value: usd("3970") };
      first.money.receive_fee = { ...first.money.received, value: usd("30") };
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  expect(term(el).querySelector("summary")?.textContent).toContain(
    "Cannot tell",
  );
});

// Whose payment system reported a fee is said only where the page knows it (#3457).
it.each([
  [
    "holder",
    "Fees deducted from the amount sent, as the seller's payment system reported: $0.30",
  ],
  ["unnamed", "Fees reported as deducted from the amount sent: $0.30"],
])("a receive fee on a %s leg says what the page knows", async (book, said) => {
  const el = await editedDealPage(
    {
      name: "cash/cash-two",
      bundle: () => read("cash", "cash-two.bundle.json"),
      report: () => read("cash", "cash-two.verify.json"),
    },
    (m) => {
      /* eslint-disable @typescript-eslint/no-explicit-any */
      (m as any).role = "seller";
      const [first] = (m as any).sealed_steps.filter(
        (s: any) => s.money.received,
      );
      first.book = { value: book, src: first.book.src };
      first.money.receive_fee = {
        ...first.money.received,
        value: { assetCode: "USD", assetScale: 2, value: "30" },
      };
      /* eslint-enable @typescript-eslint/no-explicit-any */
    },
  );
  expect(el.textContent).toContain(said);
  expect(el.textContent).not.toContain("Fee taken on receipt");
});
