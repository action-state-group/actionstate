// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The receipt page states of the ASG UX tester's Goose Desktop hand run of evidencebook-skills#695 (capsule-viewer#764
 * and #765): the ARD demo's Run 13 receipt.
 *
 * #764: the payment says "test money" from the rail its signed settle record names, and from nothing else (#691). A
 * receipt whose settle record names no rail says nothing, as Run 13 did (its capsulectl release had no `deal settle
 * --rail` yet, evidencebook#1185); the marker sits on the payment tile itself, never in a banner.
 *
 * #765: the header, the row status and the rest of the page say one thing about who has still to speak. The "Confirmed
 * by them" footer that sat beside "Waiting for the seller" in the hand run no longer exists on the receipt page (#796):
 * "Both sides signed" says the agreement was signed, "not its outcome", and the headline and row say who has spoken
 * about the terms. The headline wording per state is receipt-deal-v1-headline.test.ts's; the marker's rail and
 * adjudicator rules are receipt-deal-v1-mocks.test.ts's. This file holds what the hand run found and neither covers.
 */
import { describe, expect, it } from "vitest";
import {
  ARD_RUN,
  drawPage,
  editedDealPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const run = (name: string) => {
  const f = ARD_RUN.find((x) => x.name === `ard-run/${name}`);
  if (f === undefined) throw new Error(`no fixture ${name}`);
  return f;
};
const text = (e: Element | null): string =>
  (e?.textContent ?? "").replace(/\s+/gu, " ").trim();
const headline = (root: ParentNode): string =>
  text(root.querySelector("h2[data-headline]"));
const rowWords = (root: ParentNode): string[] =>
  [...root.querySelectorAll("[data-row-status]")].map((e) => text(e));

const setRail = (rail: string | null) => (m: Obj) => {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  for (const s of m["sealed_steps"] as any[]) if (s.leg !== null) s.rail = rail;
};

describe("#764: the payment says test money from the rail its settle record names", () => {
  it("a settle record that names no rail says nothing, and no banner stands in (Run 13 as the hand run saw it)", async () => {
    const root = await editedDealPage(run("alder-clean"), setRail(null));
    expect(text(root)).not.toMatch(/test money|Test payment|simulated/iu);
  });

  it("the simulated rail marks the payment tile itself, once, and draws no banner", async () => {
    const root = await editedDealPage(run("alder-clean"), setRail("simulated"));
    const tile = text(root.querySelector('[data-tile="amount"]'));
    expect(tile).toContain("2 sat");
    expect(tile).toContain(
      "Payment recorded. Test payment. No real money moved.",
    );
    expect(text(root).match(/Test payment\./gu)).toHaveLength(1);
    expect(
      root.querySelector(
        '[data-banner="demo"], [data-banner="test"], [data-badge="demo"]',
      ),
    ).toBeNull();
    expect(text(root)).not.toMatch(/\bdemo\b/iu);
  });
});

describe("#765: the header, the row and the page agree on who has still to speak", () => {
  for (const name of ["alder-clean", "kestrel-paid-short", "kestrel-ruled"])
    it(`${name}: no line says the seller confirmed while another says it is still to speak`, async () => {
      const root = await drawPage(run(name), null);
      // The hand run's contradiction: a "waiting for the seller" header beside a "Confirmed by them" footer.
      expect(text(root)).not.toMatch(/confirmed by them/iu);
      if (/waiting for the seller/iu.test(headline(root)))
        expect(rowWords(root)).toContain("Waiting for the other side");
      if (/waiting for you/iu.test(headline(root)))
        expect(rowWords(root)).toContain("Waiting for you");
      // The signed agreement is said as the agreement, never as the outcome.
      expect(text(root)).toContain(
        "Both sides signed the agreement, not its outcome",
      );
    });
});
