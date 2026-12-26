// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3401: the middle as one list. The place of the person's own words
// is shown when no file carries them, sealed steps and private notes are counted
// apart, a one-book file says so once, and every step time has its year and zone.

import { describe, expect, it } from "vitest";
import { drawPage, read } from "./helpers/receipt-deal-v1-pages.js";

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
      "The holder's own words are not in this file.",
    );
    const words = el.querySelector("[data-own-words]")!;
    expect(
      words.compareDocumentPosition(el.querySelector("ol")!) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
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
