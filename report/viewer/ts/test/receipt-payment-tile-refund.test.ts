// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The line under a payment's amount when a refund of it is recorded: by which side's record the file holds, by whose
 * page it is, and by whether it is all of the payment.
 */
import { describe, expect, it } from "vitest";
import { editedDealPage, FIXTURES } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const fixture = FIXTURES.find((f) => f.name === "buyer-paid/keep-copy")!;

type Page = "buyer" | "seller" | "shared-buyer" | "shared-seller";

/** The page of a copy holding one settled payment of 4200 and the refund records given (their amounts, or null). */
async function draw(
  page: Page,
  sent: string | string[] | null,
  got: string | string[] | null,
  where = '[data-tile="amount"]',
  gotRef?: string,
  asShared = false,
  cash = false,
  rail?: string,
  second?: { ref: string; currency: string },
  elsewhere?: string,
): Promise<string> {
  const root = await editedDealPage(
    fixture,
    (model: Obj) => {
      const role = page.endsWith("seller") ? "seller" : "buyer";
      model["role"] = role;
      if (page.startsWith("shared")) model["report"].audience = "counterparty";
      model["rows"].forEach((r: Obj) => (r["legs"] = []));
      const base = (model["sealed_steps"] as Obj[]).find((s) => s["leg"])!;
      const src = base["leg"].src;
      const record = (
        id: string,
        by: string,
        leg: string,
        value: string,
        reverses: string | null,
      ): Obj => {
        const money = {
          value: { assetCode: "USD", assetScale: 2, value },
          src,
        };
        return {
          ...base,
          record: id,
          book: { value: by === role ? "holder" : "other", src },
          leg: {
            value: {
              leg,
              status: "settled",
              payment_ref: { type: "t", value: "r1", qualifiers: {} },
              src,
              money: leg === "payee" ? ["received"] : ["amount"],
            },
            src,
          },
          money: leg === "payee" ? { received: money } : { amount: money },
          refund: reverses !== null,
          reverses: reverses !== null,
          reversed: { record: reverses, digest: null },
        };
      };
      const paid = record(
        "paid",
        role,
        role === "buyer" ? "payer" : "payee",
        "4200",
        null,
      );
      const steps = [paid];
      [sent ?? []]
        .flat()
        .forEach((v, i) =>
          steps.push(record(`sent${i}`, "seller", "payer", v, "paid")),
        );
      [got ?? []]
        .flat()
        .forEach((v, i) =>
          steps.push(record(`got${i}`, "buyer", "payee", v, "paid")),
        );
      if (sent !== null && Array.isArray(sent))
        steps.slice(1).forEach((s, i) => {
          s["leg"].value.payment_ref.value = `s${i}`;
          if (i === 1 && second) {
            s["leg"].value.payment_ref.value =
              second.ref === "r1" ? "s0" : "s1";
            s["money"].amount.value.assetCode = second.currency;
          }
        });
      if (got !== null && Array.isArray(got))
        steps.slice(-got.length).forEach((s, i) => {
          s["leg"].value.payment_ref.value = `g${i}`;
        });
      if (gotRef !== undefined)
        steps.at(-1)!["leg"].value.payment_ref.value = gotRef;
      if (cash) {
        steps.forEach((s) => (s["leg"].value.cash = true));
        const row = (model["rows"] as Obj[]).find(
          (r) => r["owed_by"] === "buyer",
        )!;
        row["status"] = "not_due";
        row["owed"] = { ...row["owed"], amount_minor: 4200, currency: "USD" };
      }
      if (rail !== undefined) steps.forEach((s) => (s["rail"] = rail));
      // A refund of another payment, under its own transfer reference.
      if (elsewhere !== undefined) {
        const other = record("other0", "buyer", "payee", elsewhere, "gone");
        other["leg"].value.payment_ref.value = "o1";
        steps.push(other);
      }
      model["sealed_steps"] = steps;
    },
    asShared ? { copy: "shared" } : undefined,
  );
  return root.querySelector(where)?.textContent ?? "";
}

const S = "The seller recorded refunding";
const NOT = "not checked";
const CASES: [string, Page, string | null, string | null, string][] = [
  [
    "seller only, buyer's page, full",
    "buyer",
    "4200",
    null,
    `${S} it in full · you have not recorded receiving it`,
  ],
  [
    "seller only, buyer's page, part",
    "buyer",
    "1000",
    null,
    `${S} $10.00 · you have not recorded receiving it`,
  ],
  [
    "seller only, shared page, full",
    "shared-buyer",
    "4200",
    null,
    `${S} it in full · this copy holds no record of the buyer receiving it`,
  ],
  [
    "seller only, shared page, part",
    "shared-seller",
    "1000",
    null,
    `${S} $10.00 · this copy holds no record of the buyer receiving it`,
  ],
  [
    "seller only, seller's page, full",
    "seller",
    "4200",
    null,
    "You recorded refunding it in full · this copy holds no record of the buyer receiving it",
  ],
  [
    "seller only, seller's page, part",
    "seller",
    "1000",
    null,
    "You recorded refunding $10.00 · this copy holds no record of the buyer receiving it",
  ],
  [
    "buyer only, buyer's page, full",
    "buyer",
    null,
    "4200",
    `You recorded receiving it all back · ${NOT}`,
  ],
  [
    "buyer only, buyer's page, part",
    "buyer",
    null,
    "1000",
    `You recorded receiving $10.00 back · ${NOT}`,
  ],
  [
    "buyer only, seller's page, full",
    "seller",
    null,
    "4200",
    `The buyer recorded receiving it all back · ${NOT}`,
  ],
  [
    "buyer only, shared page, part",
    "shared-buyer",
    null,
    "1000",
    `The buyer recorded receiving $10.00 back · ${NOT}`,
  ],
  [
    "both, buyer's page, full",
    "buyer",
    "4200",
    "4200",
    `${S} it in full and you recorded receiving it · ${NOT}`,
  ],
  [
    "both, seller's page, part",
    "seller",
    "1000",
    "1000",
    `You recorded refunding $10.00 and the buyer recorded receiving it · ${NOT}`,
  ],
  [
    "both, shared page, full",
    "shared-buyer",
    "4200",
    "4200",
    `${S} it in full and the buyer recorded receiving it · ${NOT}`,
  ],
  [
    "both, amounts differ, buyer's page",
    "buyer",
    "4200",
    "1000",
    `${S} $42.00; you recorded receiving $10.00 · ${NOT}`,
  ],
  [
    "both, amounts differ, seller's page",
    "seller",
    "4200",
    "1000",
    `You recorded refunding $42.00; the buyer recorded receiving $10.00 · ${NOT}`,
  ],
  [
    "both, amounts differ, shared page",
    "shared-seller",
    "4200",
    "1000",
    `${S} $42.00; the buyer recorded receiving $10.00 · ${NOT}`,
  ],
];

describe("the line under a refunded payment's amount", () => {
  it.each(CASES)("%s", async (_name, page, sent, got, line) => {
    expect(await draw(page, sent, got)).toContain(line);
  });

  it("is absent with no refund record", async () => {
    expect(await draw("buyer", null, null)).not.toMatch(/refunding|receiving/);
  });

  it.each<[Page, string]>([
    ["buyer", "1000"],
    ["buyer", "4200"],
    ["seller", "1000"],
    ["seller", "4200"],
    ["shared-buyer", "1000"],
    ["shared-seller", "4200"],
  ])(
    "with only the seller's statement, the amount paid stays whole (%s page, %s refunded)",
    async (page, sent) => {
      const tile = await draw(page, sent, null);
      expect(tile).toMatch(/^[^$]*\$42\.00/);
      expect(tile).not.toMatch(/\$32\.00|\$0\.00/);
    },
  );
});

const HEADLINE = "[data-headline]";
const CLOSING = '[data-surface="payment-note"]';
const PAID = "The payment is recorded as settled.";
const HELD = "this copy holds no record of the buyer receiving it";
const PROOF = "this page checks no payment proof.";

describe("the headline where both sides recorded the refund", () => {
  it.each(CASES.filter(([, , sent, got]) => sent !== null && got !== null))(
    "%s",
    async (_name, page, sent, got, line) => {
      expect(await draw(page, sent, got, HEADLINE)).toBe(line);
    },
  );

  it.each(["buyer", "seller", "shared-buyer"] as const)(
    "is not that sentence with one side's record only (%s)",
    async (page) => {
      expect(await draw(page, "4200", null, HEADLINE)).not.toContain(NOT);
      expect(await draw(page, null, "4200", HEADLINE)).not.toContain(NOT);
    },
  );
});

describe("the closing line with only the seller's record of the refund", () => {
  it.each<[Page, string]>([
    [
      "buyer",
      `${PAID} The seller recorded a refund that you have not recorded receiving; ${PROOF}`,
    ],
    ["seller", `${PAID} You recorded a refund; ${HELD}; ${PROOF}`],
    ["shared-buyer", `${PAID} The seller recorded a refund; ${HELD}; ${PROOF}`],
    [
      "shared-seller",
      `${PAID} The seller recorded a refund; ${HELD}; ${PROOF}`,
    ],
  ])("on the %s page", async (page, line) => {
    for (const sent of ["4200", "1000"])
      expect((await draw(page, sent, null, CLOSING)).trim()).toBe(line);
  });
});

describe("one amount under two transfer references", () => {
  const UNDER = `under a different transfer reference · ${NOT}`;
  it.each<[Page, string]>([
    ["buyer", `${S} $42.00; you recorded receiving $42.00 ${UNDER}`],
    [
      "seller",
      `You recorded refunding $42.00; the buyer recorded receiving $42.00 ${UNDER}`,
    ],
    [
      "shared-buyer",
      `${S} $42.00; the buyer recorded receiving $42.00 ${UNDER}`,
    ],
  ])(
    "is said so under the amount and in the headline (%s)",
    async (page, line) => {
      expect(await draw(page, "4200", "4200", undefined, "t9")).toContain(line);
      expect(await draw(page, "4200", "4200", HEADLINE, "t9")).toBe(line);
    },
  );
});

describe("two amounts under two transfer references", () => {
  it("are the two-figure sentence", async () => {
    expect(await draw("buyer", "4200", "1000", undefined, "t9")).toContain(
      `${S} $42.00; you recorded receiving $10.00 · ${NOT}`,
    );
  });
});

describe("a private copy drawn as a shared one", () => {
  it.each([
    ["4200", null],
    [null, "4200"],
    ["4200", "4200"],
  ])("says no 'you' of a refund (%s, %s)", async (sent, got) => {
    for (const where of [HEADLINE, CLOSING, undefined])
      expect(
        await draw("buyer", sent, got, where, undefined, true),
      ).not.toMatch(/\b[Yy]ou (have not )?recorded/);
  });
});

describe("several refund records of one side", () => {
  const TWO = "$10.00 and $20.00";
  const NONE = "this copy holds no record of the buyer receiving them";
  it.each<[Page, string[] | null, string[] | null, string]>([
    [
      "buyer",
      ["1000", "2000"],
      null,
      `${S} ${TWO} · you have not recorded receiving them`,
    ],
    ["shared-buyer", ["1000", "2000"], null, `${S} ${TWO} · ${NONE}`],
    [
      "seller",
      ["1000", "2000"],
      null,
      `You recorded refunding ${TWO} · ${NONE}`,
    ],
    [
      "buyer",
      null,
      ["1000", "2000"],
      `You recorded receiving ${TWO} back · ${NOT}`,
    ],
    [
      "seller",
      null,
      ["1000", "2000"],
      `The buyer recorded receiving ${TWO} back · ${NOT}`,
    ],
  ])(
    "are each said, never added up (%s page)",
    async (page, sent, got, line) => {
      const tile = await draw(page, sent, got);
      expect(tile).toContain(line);
      expect(tile).toContain("$42.00");
      expect(tile).not.toMatch(/\$30\.00|\$12\.00/);
    },
  );

  it("are each said where both sides recorded, in the headline too", async () => {
    const line = `${S} ${TWO}; you recorded receiving $10.00 · ${NOT}`;
    expect(await draw("buyer", ["1000", "2000"], "1000")).toContain(line);
    expect(await draw("buyer", ["1000", "2000"], "1000", HEADLINE)).toBe(line);
  });

  it.each<[Page, string]>([
    [
      "buyer",
      `${PAID} The seller recorded refunds that you have not recorded receiving; ${PROOF}`,
    ],
    [
      "seller",
      `${PAID} You recorded refunds; this copy holds no record of the buyer receiving them; ${PROOF}`,
    ],
    [
      "shared-buyer",
      `${PAID} The seller recorded refunds; this copy holds no record of the buyer receiving them; ${PROOF}`,
    ],
  ])("close by saying refunds (%s page)", async (page, line) => {
    expect((await draw(page, ["1000", "2000"], null, CLOSING)).trim()).toBe(
      line,
    );
  });
});

describe("the closing line beside the seller-only line", () => {
  it.each(["buyer", "seller", "shared-buyer", "shared-seller"] as const)(
    "says no payment proof is checked, a cash payment too (%s page)",
    async (page) => {
      for (const cash of [false, true]) {
        const closing = await draw(
          page,
          "1000",
          null,
          CLOSING,
          undefined,
          false,
          cash,
        );
        expect(closing).toContain(PROOF);
        expect(closing).not.toContain("in cash");
      }
    },
  );
});

describe("a refund of a test payment", () => {
  const TEST = "Payment recorded. Test payment. No real money moved.";
  const tile = (page: Page, sent: string | string[]) =>
    draw(page, sent, null, undefined, undefined, false, false, "simulated");

  it.each<[string, string | string[], string]>([
    ["one refund", "1000", `${S} $10.00`],
    ["two refunds", ["1000", "2000"], `${S} $10.00 and $20.00`],
  ])("keeps the test-payment words before %s", async (_, sent, line) => {
    const said = await tile("buyer", sent);
    expect(said).toContain(TEST);
    expect(said.indexOf(line)).toBeGreaterThan(said.indexOf(TEST));
  });

  it.each<[string, string | string[]]>([
    ["one refund", "1000"],
    ["two refunds", ["1000", "2000"]],
  ])("keeps the seller's test-money words before %s", async (_, sent) => {
    const said = await tile("seller", sent);
    expect(said).toContain("test money");
    expect(said.indexOf("You recorded refunding")).toBeGreaterThan(
      said.indexOf("test money"),
    );
  });
});

const twoOfOne = (page: Page, ref: string, currency: string) =>
  draw(
    page,
    ["1000", "2000"],
    null,
    HEADLINE,
    undefined,
    false,
    false,
    undefined,
    { ref, currency },
  );

const SENT = "This file holds no record of the buyer receiving the money.";
const SELLER = "The seller recorded refunds of $30.00 in total to the buyer.";

describe("the headline where one side recorded two refunds", () => {
  it.each<[Page, string]>([
    ["buyer", `${SELLER} ${SENT}`],
    ["shared-buyer", `${SELLER} ${SENT}`],
    ["shared-seller", `${SELLER} ${SENT}`],
    ["seller", `You recorded refunds of $30.00 in total to the buyer. ${SENT}`],
  ])("says the seller's total (%s page)", async (page, line) => {
    expect(await draw(page, ["1000", "2000"], null, HEADLINE)).toBe(line);
  });

  it.each<[Page, string, string]>([
    [
      "buyer",
      "1000",
      "Payment recorded; you recorded receiving $30.00 back in total.",
    ],
    [
      "shared-seller",
      "1000",
      "Payment recorded; the buyer recorded receiving $30.00 back in total.",
    ],
    [
      "shared-buyer",
      "2200",
      "Payment recorded and refunded: the buyer recorded receiving $42.00 back in total.",
    ],
  ])("says the buyer's total (%s page)", async (page, first, line) => {
    expect(await draw(page, null, [first, "2000"], HEADLINE)).toBe(line);
  });

  it.each<[Page, string]>([
    ["buyer", `The seller recorded 2 refunds to the buyer. ${SENT}`],
    ["seller", `You recorded 2 refunds to the buyer. ${SENT}`],
  ])(
    "says how many where two records share a transfer reference (%s page)",
    async (page, line) => {
      const root = await twoOfOne(page, "r1", "USD");
      expect(root).toBe(line);
    },
  );

  it("says how many where the two are in two currencies", async () => {
    expect(await twoOfOne("buyer", "r2", "EUR")).toBe(
      `The seller recorded 2 refunds to the buyer. ${SENT}`,
    );
  });
});

describe("the note under the amount after a whole sentence", () => {
  it.each<[string | null, string | null]>([
    ["4200", null],
    [null, "1000"],
    ["4200", "4200"],
  ])("has a space and no dot (%s, %s)", async (sent, got) => {
    const tile = await draw(
      "buyer",
      sent,
      got,
      undefined,
      undefined,
      false,
      false,
      "simulated",
    );
    expect(tile).toMatch(/No real money moved\. (The|You) /);
    expect(tile).not.toContain(". ·");
  });
});

describe("two refunds, one of another payment", () => {
  it("is never said as the payment refunded", async () => {
    const line = await draw(
      "shared-buyer",
      null,
      "4200",
      HEADLINE,
      undefined,
      false,
      false,
      undefined,
      undefined,
      "1000",
    );
    expect(line).toBe(
      "Payment recorded; the buyer recorded receiving $52.00 back in total.",
    );
  });
});
