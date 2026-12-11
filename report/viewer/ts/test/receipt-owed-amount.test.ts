// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1387: an unpaid deal whose price is only in its terms rows must print the owed figure in the term's
// own row (Sherlock2: an amount that appears nowhere on the page is a defect). No money tile is added.
import { describe, expect, it } from "vitest";
import {
  drawPage,
  editedDealPage,
  FIXTURES,
} from "./helpers/receipt-deal-v1-pages.js";

const unpaid = FIXTURES.find((f) => f.name === "offer/keep-copy")!;

describe("what a term owes", () => {
  it("is printed in the term's own row, labelled Owed, on a copy with no offer price and no payment", async () => {
    const root = await drawPage(unpaid, null);
    const row = root.querySelector('[data-td-term="paid_as_agreed"]')!;
    const owed = [...row.querySelectorAll(".cv-rcpt-field")].find(
      (field) => field.querySelector("dt")?.textContent === "Owed",
    );
    expect(owed?.querySelector("dd")?.textContent).toBe("60.00 USD");
    expect(root.querySelector('[data-tile="amount"]')).toBeNull();
  });

  it("adds no Owed line to a term that owes no money", async () => {
    const root = await editedDealPage(unpaid, (model) => {
      for (const row of model["rows"] as { owed: object }[])
        row.owed = { amount_minor: null, currency: null };
    });
    const names = [...root.querySelectorAll("[data-td-term] dt")].map(
      (dt) => dt.textContent,
    );
    expect(names).toContain("Due");
    expect(names).not.toContain("Owed");
  });
});
