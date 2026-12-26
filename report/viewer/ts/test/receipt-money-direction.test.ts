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

  it("an ordinary sale's page is unchanged, on both copies", async () => {
    const pages = [
      (await draw("sale-buyer")).outerHTML,
      (await draw("sale-seller")).outerHTML,
    ].join("\n");
    if (process.env["UPDATE_GOLDENS"] === "1") writeFileSync(GOLDEN, pages);
    expect(pages === readFileSync(GOLDEN, "utf8")).toBe(true);
  });
});
