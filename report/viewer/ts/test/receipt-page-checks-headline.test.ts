// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The page check that fails a receipt whose headline contradicts a row (capsule-viewer#680, PAGE_VERIFICATION: no page
 * contradicts its own rows). Run on the run's three receipts as drawn, and on the same pages with the headline changed
 * to say what a stale page said.
 */
import { describe, expect, it } from "vitest";
import {
  headlineContradictions,
  measure,
  type HeadlineFacts,
} from "./helpers/receipt-page-checks.js";
import { ARD_RUN, drawPage } from "./helpers/receipt-deal-v1-pages.js";

async function facts(name: string): Promise<HeadlineFacts> {
  document.body.replaceChildren();
  const f = ARD_RUN.find((x) => x.name === `ard-run/${name}`)!;
  document.body.append(await drawPage(f, null));
  return measure({}).headline;
}

describe("the headline against the rows, on the run's receipts", () => {
  it("each page says one thing", async () => {
    for (const name of ["kestrel-paid-short", "kestrel-ruled", "alder-clean"]) {
      const h = await facts(name);
      expect(h.line, name).not.toBeNull();
      expect(headlineContradictions(h), name).toEqual([]);
    }
  });

  it("the stale headlines of the run are caught", async () => {
    const alder = await facts("alder-clean");
    // "Waiting for the seller to say it too" while the seller has said: the row waits for the holder.
    expect(
      headlineContradictions({
        ...alder,
        line: "paid_holder_said",
        text: "Payment recorded. You've said how it went; waiting for the seller to say.",
      }),
    ).toContain("waiting-for-the-other-side-but-a-term-waits-for-the-holder");
    // A tally for a headline.
    expect(
      headlineContradictions({
        ...alder,
        line: "terms",
        text: "Terms: Not due (1 of 2); Waiting for the other side (1 of 2)",
      }),
    ).toContain("tally-or-prefix");
    // The Due tile for the term recorded as settled is caught; the Due tile of another term is not.
    const due = {
      ...alder,
      terms: ["paid_as_agreed", "delivered"],
      shown: ["payment_recorded", "waiting"],
      tiles: [...alder.tiles, "DueNov 30, 2026, 8:08 PM CST"],
    };
    expect(
      headlineContradictions({ ...due, dueTerm: "paid_as_agreed" }),
    ).toContain("due-tile-beside-a-payment-recorded-as-settled");
    expect(
      headlineContradictions({ ...due, dueTerm: "delivered" }),
    ).not.toContain("due-tile-beside-a-payment-recorded-as-settled");
  });

  it("the other side has said, yet a term waits for the other side", async () => {
    const alder = await facts("alder-clean");
    expect(
      headlineContradictions({
        ...alder,
        shown: ["payment_recorded", "waiting"],
      }),
    ).toContain("the-other-side-has-said-but-a-term-waits-for-the-other-side");
  });
});
