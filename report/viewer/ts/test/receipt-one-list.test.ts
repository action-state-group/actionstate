// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3401: the middle as one list. The place of the person's own words
// is shown when no file carries them, sealed steps and private notes are counted
// apart, a one-book file says so once, and every step time has its year and zone.

import { describe, expect, it } from "vitest";
import {
  drawPage,
  editedDealPage,
  read,
} from "./helpers/receipt-deal-v1-pages.js";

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

type Step = {
  record: string;
  book: { value: string; src: unknown } | null;
  kind: { value: string } | null;
  names: unknown;
  statements: { value: { row: string; value: string }[] } | null;
  dispute: { value: { row: string }; src: unknown } | null;
};
const fixture = (dir: string, name: string) => ({
  name: `${dir}/${name}`,
  bundle: () => read(dir, `${name}.bundle.json`),
  report: () => read(dir, `${name}.verify.json`),
});
const RULED = {
  name: "ruled-dispute",
  bundle: () => read("", "ruled-dispute.bundle.json"),
  report: () => read("", "ruled-dispute.verify.json"),
};

const TWO_BOOKS = {
  name: "counterparty-copy",
  bundle: () => read("", "counterparty-copy.bundle.json"),
  report: () => read("", "counterparty-copy.verify.json"),
};

describe("each line against the other side's book", () => {
  const edited = (theirs: "met" | "not_met") =>
    editedDealPage(TWO_BOOKS, (model) => {
      const steps = model.sealed_steps as Step[];
      const said = steps.find(
        (s) =>
          s.book?.value === "other" && (s.statements?.value.length ?? 0) > 0,
      )!;
      said.statements!.value[0]!.value = theirs;
    });
  const marks = (el: HTMLElement) =>
    [...el.querySelectorAll("[data-step-other]")].map((n) => [
      n.getAttribute("data-step-other"),
      n.textContent,
    ]);

  it("says agrees, differs or not in this file", async () => {
    const agreed = marks(await edited("met"));
    expect(agreed).toContainEqual(["agrees", "Other side's book: agrees"]);
    expect(agreed).toContainEqual([
      "absent",
      "Other side's book: not in this file",
    ]);
    expect(marks(await edited("not_met"))).toContainEqual([
      "differs",
      "Other side's book: differs",
    ]);
  });

  it("says nothing per line where the file holds one book", async () => {
    expect(marks(list(await page("cash", "cash-one")))).toEqual([]);
  });
});

describe("whose account a line is", () => {
  it("marks the offer of a shop that signed nothing as the holder's record", async () => {
    const el = await page("shop-unsigned", "shop");
    expect(el.querySelector("[data-as-recorded]")?.textContent).toBe(
      "As recorded by the holder",
    );
  });
});

describe("an answer to a claim", () => {
  it("names the claim's term", async () => {
    const el = await editedDealPage(RULED, (model) => {
      const steps = model.sealed_steps as Step[];
      const claim = steps.find((s) => s.dispute !== null)!;
      const answer = steps.find((s) => (s.statements?.value.length ?? 0) > 0)!;
      answer.names = {
        value: { kind: "dispute", digest: null, record: claim.record },
        src: answer.statements && (claim.dispute as { src: unknown }).src,
      };
    });
    expect(el.textContent).toMatch(/answered the claim on /u);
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
