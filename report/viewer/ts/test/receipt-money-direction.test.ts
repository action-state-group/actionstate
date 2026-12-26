// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * Money counts only for the side whose own records hold it, and pays a term only in that term's direction, on deals
 * sealed with capsulectl-deal (tests/testdata/deal-v1/money-direction). An ordinary sale's page is compared byte for
 * byte with the page drawn before this rule. Regenerate that golden with UPDATE_GOLDENS=1 only for an intended change.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  drawPage,
  editedDealPage,
  read,
} from "./helpers/receipt-deal-v1-pages.js";

const DIR = "money-direction";
const GOLDEN = resolve(
  process.cwd(),
  "test",
  "goldens",
  "receipt",
  "money-direction-sale.html",
);

async function draw(name: string): Promise<HTMLElement> {
  document.body.innerHTML = "";
  return drawPage(
    {
      name: `${DIR}/${name}`,
      bundle: () => read(DIR, `${name}.bundle.json`),
      report: () => read(DIR, `${name}.verify.json`),
    },
    null,
  );
}

// The page writes its times in the reader's zone.
const ZONE = process.env["TZ"];
beforeAll(() => {
  process.env["TZ"] = "America/Chicago";
});
afterAll(() => {
  if (ZONE === undefined) delete process.env["TZ"];
  else process.env["TZ"] = ZONE;
});

const headline = (el: HTMLElement) =>
  el.querySelector("[data-headline]")!.textContent;
const purchase = (el: HTMLElement) =>
  el.querySelector('[data-td-term="paid_as_agreed"] summary')?.textContent;

describe("the direction of money", () => {
  it.each(["owed-only-seller", "owed-only-buyer"])(
    "%s: the buyer's receipt is not money the seller received",
    async (name) => {
      const el = await draw(name);
      expect(headline(el)).not.toMatch(/payment recorded/iu);
      if (name === "owed-only-seller")
        expect(el.querySelector('[data-tile="amount"]')).toBeNull();
    },
  );

  it.each(["owed-unpaid-seller", "owed-unpaid-buyer"])(
    "%s: cashback equal to the price does not pay the purchase",
    async (name) => {
      const el = await draw(name);
      expect(purchase(el)).toBeDefined();
      expect(purchase(el)).not.toMatch(/payment recorded/iu);
      expect(headline(el)).not.toMatch(/payment recorded/iu);
    },
  );

  it.each(["owed-unpaid-seller", "owed-unpaid-buyer"])(
    "%s: where the copy does not say the holder's side, the direction is unknown and nothing is paid",
    async (name) => {
      const el = await editedDealPage(
        {
          name: `${DIR}/${name}`,
          bundle: () => read(DIR, `${name}.bundle.json`),
          report: () => read(DIR, `${name}.verify.json`),
        },
        (model) => {
          model.role = null;
        },
      );
      expect(purchase(el)).toBeDefined();
      expect(purchase(el)).not.toMatch(/payment recorded/iu);
    },
  );

  const note = (el: HTMLElement) =>
    el.querySelector('[data-surface="payment-note"]')?.textContent;

  it.each([
    "owed-only-seller",
    "owed-only-buyer",
    "owed-unpaid-seller",
    "owed-unpaid-buyer",
  ])(
    "%s: the closing paragraph does not call a payment settled from the seller's money",
    async (name) => {
      const el = await draw(name);
      expect(note(el) ?? "").not.toMatch(/settled/iu);
    },
  );

  it.each(["failed-buyer", "failed-seller"])(
    "%s: a settled cashback does not hide the purchase's failed payment",
    async (name) => {
      const el = await draw(name);
      expect(headline(el)).toMatch(/payment is recorded as failed/iu);
      expect(note(el)).toBe(
        " The payment is recorded as failed; this page checks no payment proof.",
      );
    },
  );

  it.each(["failed-buyer", "failed-seller"])(
    "%s: the tile of a failed payment says neither paid nor received",
    async (name) => {
      const el = await draw(name);
      const tile = el.querySelector('[data-tile="amount"]')!.textContent!;
      expect(tile).toContain("Amount$40.00");
      expect(tile).not.toMatch(/^(Paid|Received)/u);
    },
  );

  // Hand-edited page data: a copy that does not say the holder's side is not sealed here.
  it("where the copy does not say the holder's side, no leg is the holder's", async () => {
    const el = await editedDealPage(
      {
        name: `${DIR}/sale-buyer`,
        bundle: () => read(DIR, "sale-buyer.bundle.json"),
        report: () => read(DIR, "sale-buyer.verify.json"),
      },
      (model) => {
        model.role = null;
      },
    );
    expect(headline(el)).not.toMatch(/payment recorded/iu);
    expect(el.querySelector('[data-tile="amount"]')).toBeNull();
  });

  // Hand-edited page data: a refund the buyer pays needs a seller-paid row first, which is not sealed here.
  it("a refund never says how the payment went, even one the buyer paid", async () => {
    const el = await editedDealPage(
      {
        name: `${DIR}/sale-buyer`,
        bundle: () => read(DIR, "sale-buyer.bundle.json"),
        report: () => read(DIR, "sale-buyer.verify.json"),
      },
      (model) => {
        for (const step of model.sealed_steps as { refund: boolean }[])
          step.refund = true;
      },
    );
    expect(note(el)).toBeUndefined();
  });

  it("an ordinary sale's page is unchanged, on both copies", async () => {
    const pages = [
      (await draw("sale-buyer")).outerHTML,
      (await draw("sale-seller")).outerHTML,
    ].join("\n");
    if (process.env["UPDATE_GOLDENS"] === "1") writeFileSync(GOLDEN, pages);
    // Element ids carry a count of the pages this process drew before.
    const ids = (text: string) =>
      text.replace(/cv-checked-records-\d+/gu, "cv-checked-records-N");
    expect(ids(pages) === ids(readFileSync(GOLDEN, "utf8"))).toBe(true);
  });
});
