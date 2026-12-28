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
  type Obj,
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

  // The buyer's record of receiving the money is shown as theirs: on their step and in their records.
  it("the seller's copy says money was received only of the other side's records", async () => {
    const el = await draw("owed-only-seller");
    el.querySelectorAll("style,script").forEach((x) => x.remove());
    expect(el.textContent).not.toMatch(
      /You recorded receiving|recorded as received/iu,
    );
    const steps = [...el.querySelectorAll("li[data-step-book]")].filter((li) =>
      /recorded receiving/iu.test(li.textContent ?? ""),
    );
    expect(steps.length).toBeGreaterThan(0);
    for (const li of steps) {
      expect(li.getAttribute("data-step-book")).toBe("other");
      expect(li.querySelector(".cv-rcpt-step__who")!.textContent).toBe(
        "The buyer",
      );
    }
  });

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
      expect(headline(el)).toBe(
        name === "failed-buyer"
          ? "The payment is recorded as failed. No completed payment for the purchase is recorded."
          : "The buyer's payment is recorded as failed. No completed payment for the sale is recorded.",
      );
      expect(note(el)).toBe(
        " The payment is recorded as failed; this page checks no payment proof.",
      );
    },
  );

  // Hand-edited page data: a copy with the agreement withheld says no side of the holder's.
  it.each([
    [
      "failed-buyer",
      " The payment is recorded as failed; this page checks no payment proof.",
    ],
    ["owed-unpaid-buyer", undefined],
    [
      "sale-buyer",
      " The payment is recorded as settled; this page checks no payment proof.",
    ],
  ])(
    "%s with no side said: the closing line counts only money the holder paid",
    async (name, closing) => {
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
      expect(note(el)).toBe(closing);
      if (name === "failed-buyer")
        expect(headline(el)).toMatch(/payment is recorded as failed/iu);
    },
  );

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

/**
 * A copy carries the refunds and remedy payments its payment check does not read (#3473): the page says "not checked"
 * beside each and counts none as money returned. The copies are the report and book of the shared vectors
 * (tests/testdata/deal-v1/refund-leg/README.md), drawn with the verifier answered as passing.
 */
describe("a refund or remedy payment the payment check does not read", () => {
  type Entry = { payload: { body?: Record<string, unknown> } };
  type Row = { relied_on: { record: string }[] };
  type Case = {
    name: string;
    report: { agent_input: { rows: Row[] } };
    extension: { book: { relied_on: Record<string, Entry> } };
  };
  const cases = (
    read("refund-leg", "vectors.json") as unknown as { cases: Case[] }
  ).cases;
  const vector = (name: string) =>
    structuredClone(cases.find((c) => c.name === name)!);
  const givesBack = (e: Entry) =>
    e.payload.body?.["reverses"] !== undefined ||
    e.payload.body?.["remedy_for"] !== undefined;
  const refunds = (c: Case) =>
    Object.entries(c.extension.book.relied_on)
      .filter(([, e]) => givesBack(e))
      .map(([id]) => id)
      .sort();
  const page = async (c: Case, edit: (model: Obj) => void = () => {}) => {
    document.body.innerHTML = "";
    return editedDealPage(
      {
        name: `refund-leg/${c.name}`,
        bundle: () => ({
          ...read("view-model", "settled.bundle.json"),
          records: [],
          disclosures: {},
          extensions: {
            "x-deal-report/v0": c.report,
            "x-deal-v1": c.extension,
          },
        }),
        report: () => ({}),
      },
      edit,
    );
  };
  const marked = (el: HTMLElement, attr: string) =>
    Array.from(el.querySelectorAll(`[${attr}]`))
      .filter((n) => n.querySelector("[data-not-checked]") !== null)
      .map((n) => n.getAttribute(attr)!)
      .sort();
  // What the page says of the money: its headline, its tiles and each term's status line.
  const money = (el: HTMLElement) =>
    Array.from(
      el.querySelectorAll(
        "[data-headline], [data-tile], [data-td-term] summary",
      ),
    ).map((n) => n.textContent);
  const BOTH = "refunds-and-remedies-of-both-sides";

  it("says not checked beside each refund and remedy payment, of both sides, and only there", async () => {
    const c = vector(BOTH);
    expect(refunds(c)).toHaveLength(4);
    const el = await page(c);
    expect(marked(el, "data-basis")).toEqual(refunds(c));
    expect(marked(el, "data-td-record")).toEqual(refunds(c));
    expect(marked(el, "data-step-record")).toEqual(refunds(c));
    for (const mark of el.querySelectorAll("[data-not-checked]"))
      expect(mark.textContent).toBe("not checked");
  });

  it("says under each marked step that the payment check does not read it, and under no other", async () => {
    const el = await page(vector(BOTH));
    const under = (sentence: string) =>
      Array.from(el.querySelectorAll("[data-step-record]"))
        .filter(
          (n) =>
            n.querySelector("[data-step-explain]")?.textContent === sentence,
        )
        .map((n) => n.getAttribute("data-step-record")!)
        .sort();
    expect(under("The payment check does not read this refund.")).toEqual(
      refunds(vector(BOTH)),
    );
    expect(
      under("A payment record, sealed in the book of the side that made it.")
        .length,
    ).toBeGreaterThan(0);
  });

  it("reads the money, the headline and the terms as a copy without them", async () => {
    const without = vector(BOTH);
    const out = new Set(refunds(without));
    for (const id of out) delete without.extension.book.relied_on[id];
    for (const row of without.report.agent_input.rows)
      row.relied_on = row.relied_on.filter((e) => !out.has(e.record));
    const before = await page(without);
    expect(before.querySelector("[data-not-checked]")).toBeNull();
    const read = money(before);
    expect(read.length).toBeGreaterThan(0);
    // Both sides recorded the refund: the headline and the amount's own line state it, each as a record and not
    // checked; every other reading is as without them.
    const stated =
      "The seller recorded refunding it in full and you recorded receiving it · not checked";
    const withThem = money(await page(vector(BOTH)));
    expect(withThem[0]).toBe(stated);
    expect(
      withThem.slice(1).map((t) => t?.replace(stated, "Recorded as settled")),
    ).toEqual(read.slice(1));
  });

  // A copy that withholds the rows ties no record to a term, and the payment check reads no refund.
  it("with the rows withheld, says not checked beside every one", async () => {
    const c = vector(BOTH);
    const el = await page(c, (model) => {
      model.rows_state = "withheld";
      model.rows = [];
    });
    expect(marked(el, "data-td-record")).toEqual(refunds(c));
    expect(marked(el, "data-step-record")).toEqual(refunds(c));
  });

  // A row whose payment was not worked out lists no legs: the holder's records still hold the refunds.
  it("says not checked beside a refund or remedy payment no row lists, and counts none", async () => {
    const c = vector(BOTH);
    const book = c.extension.book as typeof c.extension.book & {
      records?: Record<string, Entry>;
    };
    book.records = {};
    for (const id of refunds(c)) {
      book.records[id] = book.relied_on[id]!;
      delete book.relied_on[id];
    }
    const out = new Set(Object.keys(book.records));
    for (const row of c.report.agent_input.rows)
      row.relied_on = row.relied_on.filter((e) => !out.has(e.record));
    const listed = await page(vector(BOTH));
    const el = await page(c);
    expect(marked(el, "data-td-record")).toEqual([...out].sort());
    expect(marked(el, "data-step-record")).toEqual([...out].sort());
    expect(money(el)).toEqual(money(listed));
  });

  it("does not mark the step of a refund one row already relied on, where another row lists it too", async () => {
    const c = vector("a-first-remedy-refund-without-the-leg-it-reverses");
    const [id] = refunds(c) as [string];
    const rows = c.report.agent_input.rows;
    const entry = rows
      .flatMap((row) => row.relied_on)
      .find((e) => e.record === id)!;
    const other = rows.find((row) => !row.relied_on.includes(entry))!;
    other.relied_on.push(structuredClone(entry));
    const el = await page(c);
    expect(marked(el, "data-basis")).toEqual([id]);
    expect(marked(el, "data-td-record")).toEqual([]);
    expect(marked(el, "data-step-record")).toEqual([]);
  });

  it("separates the mark from the line it follows, and draws no line for a zero fee", async () => {
    const el = await page(vector(BOTH));
    const before = Array.from(
      el.querySelectorAll("[data-not-checked]"),
      (m) => m.previousSibling?.textContent,
    );
    expect(before.length).toBeGreaterThan(0);
    for (const sep of before) expect(sep).toBe(" · ");
    // This sample's fee is zero, so no fee line is drawn (#3457).
    expect(el.textContent).not.toContain("Fees reported as deducted");
    expect(el.textContent).not.toContain("Fees deducted");
    expect(el.textContent).not.toContain("receive_fee:");
  });

  it.each(cases.map((c) => c.name).filter((name) => name !== BOTH))(
    "%s: a refund a row already relied on is not marked",
    async (name) => {
      const c = vector(name);
      expect(refunds(c).length).toBeGreaterThan(0);
      const el = await page(c);
      expect(marked(el, "data-td-record")).toEqual([]);
      expect(marked(el, "data-step-record")).toEqual([]);
      expect(el.querySelector("[data-not-checked]")).toBeNull();
    },
  );
});
