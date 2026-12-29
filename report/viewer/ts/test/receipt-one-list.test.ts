// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3401: the middle as one list. The place of the person's own words
// is shown when no file carries them, sealed steps and private notes are counted
// apart, a one-book file says so once, and every step time has its year and zone.

import { describe, expect, it } from "vitest";
import { drawPage, read } from "./helpers/receipt-deal-v1-pages.js";
import { OWN_COPY_NO_WITNESS_RECEIPT_LINE } from "../src/evidence-graph-view.js";

const page = (dir: string, name: string, carrier: null | "page" = "page") =>
  drawPage(
    {
      name: `${dir}/${name}`,
      bundle: () => read(dir, `${name}.bundle.json`),
      report: () => read(dir, `${name}.verify.json`),
    },
    carrier,
  );
const list = (el: HTMLElement) =>
  el.querySelector('[data-surface="steps"]') as HTMLElement;

describe("the middle as one list", () => {
  it("says the holder's own words are not in the file, above the list", async () => {
    const el = list(await page("cash", "cash-one"));
    expect(el.querySelector("[data-own-words]")?.textContent).toBe(
      "The seller's own words are not in this file.",
    );
    const words = el.querySelector("[data-own-words]")!;
    expect(
      words.compareDocumentPosition(el.querySelector("ol")!) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("says your own words are not in the file, on your own page", async () => {
    const el = list(await page("cash", "cash-one", null));
    expect(el.querySelector("[data-own-words]")?.textContent).toBe(
      "The words you asked in are not in this file.",
    );
  });

  it("counts sealed steps, and says once that it holds one side's records", async () => {
    const el = list(await page("cash", "cash-one"));
    const n = el.querySelectorAll("ol > li[data-step]").length;
    expect(el.querySelector("[data-step-count]")?.textContent).toBe(
      `${n} sealed steps`,
    );
    expect(el.querySelectorAll("[data-one-book]")).toHaveLength(1);
  });

  it("gives every step time its year and zone, on the holder's own page", async () => {
    const el = list(await page("cash", "cash-one", null));
    const times = [...el.querySelectorAll(".cv-rcpt-step__time")];
    expect(times.length).toBeGreaterThan(0);
    for (const t of times)
      expect(t.textContent).toMatch(/\b20\d\d\b.*(?:[A-Z]{2,4}|GMT[+-]\d+)$/u);
  });
});

describe("whose account a line is", () => {
  it("marks the offer of a shop that signed nothing as the holder's record", async () => {
    const el = await page("shop-unsigned", "shop");
    expect(el.querySelector("[data-as-recorded]")?.textContent).toBe(
      "As recorded by the buyer",
    );
  });
});

describe("the buyer's limit, which the file does not hold", () => {
  it("leaves no label or placeholder for it", async () => {
    for (const el of [
      await page("cash", "cash-one"),
      await page("shop-unsigned", "shop"),
    ]) {
      expect(el.textContent).not.toMatch(
        /limit \$|buyer['’]s limit|your limit/iu,
      );
      expect(
        [...el.querySelectorAll("dt, [data-part] > h3")].filter((n) =>
          /limit/iu.test(n.textContent ?? ""),
        ),
      ).toEqual([]);
    }
  });
});

describe("an adjudicator's copy", () => {
  it("says nothing about the holder's words or an other side", async () => {
    const el = await page("view-model", "full-adjudicator-copy");
    expect(
      el.querySelectorAll("[data-own-words], [data-step-other]"),
    ).toHaveLength(0);
  });
});

it("draws a tile's note in the same cell as its value, so a taller neighbour does not push it away", async () => {
  const el = await drawPage(
    {
      name: "shop-unsigned/seller",
      bundle: () => read("shop-unsigned", "seller.bundle.json"),
      report: () => read("shop-unsigned", "seller.verify.json"),
    },
    null,
  );
  const notes = el.querySelectorAll(
    '[data-surface="tiles"] .cv-rcpt-card__note',
  );
  expect(notes.length).toBeGreaterThan(0);
  for (const note of notes)
    expect(note.previousElementSibling?.className).toBe("cv-rcpt-card__value");
});

it("says on a seller's own copy that the file carries no witness receipt, and only there (#3457)", async () => {
  const own = await page("shop-unsigned", "seller", null);
  expect(own.querySelector("[data-banner-witness-line]")?.textContent).toBe(
    OWN_COPY_NO_WITNESS_RECEIPT_LINE,
  );
  const shared = await page("shop-unsigned", "seller-shared", null);
  expect(shared.textContent).not.toContain("Your own records may hold one");
});
