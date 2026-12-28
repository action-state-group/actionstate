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
/** Each seller record's transfer reference and currency. */
type Edit = { refs?: string[]; currencies?: string[]; type?: string };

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
  edit?: Edit,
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
          s["leg"].value.payment_ref.value = edit?.refs?.[i] ?? `s${i}`;
          if (edit?.type !== undefined)
            s["leg"].value.payment_ref.type = edit.type;
          if (edit?.currencies)
            s["money"].amount.value.assetCode = edit.currencies[i];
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
  it.each(CASES.filter(([, , sent, got]) => sent !== null && sent === got))(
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

  it("are each said under the amount where both sides recorded", async () => {
    const line = `${S} ${TWO}; you recorded receiving $10.00 · ${NOT}`;
    expect(await draw("buyer", ["1000", "2000"], "1000")).toContain(line);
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

const headlineOfSent = (page: Page, sent: string[], edit: Edit) =>
  draw(page, sent, null, HEADLINE, undefined, false, false, undefined, edit);

const SENT = "This file holds no record of the buyer receiving the money.";
const YOU = "This file holds no record of you receiving the money.";
const PAGES: [Page, string, string, string][] = [
  ["buyer", "The seller", "to you", YOU],
  ["seller", "You", "to the buyer", SENT],
  ["shared-buyer", "The seller", "to the buyer", SENT],
  ["shared-seller", "The seller", "to the buyer", SENT],
];

describe.each(PAGES)(
  "the headline with the seller's refund records alone (%s page)",
  (page, who, to, tail) => {
    it("says one refund", async () => {
      const line =
        page === "buyer"
          ? "The seller recorded refunding you $10.00."
          : `${who} recorded refunding the buyer $10.00.`;
      expect(await draw(page, "1000", null, HEADLINE)).toBe(`${line} ${tail}`);
    });
    it("gives the total of two", async () => {
      expect(await draw(page, ["1000", "2000"], null, HEADLINE)).toBe(
        `${who} recorded refunds of $30.00 in total ${to}. ${tail}`,
      );
    });
    it("counts records under one reference, with no total", async () => {
      expect(
        await headlineOfSent(page, ["1000", "2000"], { refs: ["a", "a"] }),
      ).toBe(
        `${who} made 2 refund records with the same transfer reference. ${tail}`,
      );
    });
    it("counts them where only some share a reference", async () => {
      expect(
        await headlineOfSent(page, ["1000", "2000", "500"], {
          refs: ["a", "a", "b"],
        }),
      ).toBe(
        `${who} recorded 3 refunds, some under the same transfer reference, so they may be one transfer recorded more than once. ${tail.replace("This file", "This copy")}`,
      );
    });
    it("names the amounts of two currencies", async () => {
      expect(
        await headlineOfSent(page, ["1000", "2000"], {
          currencies: ["USD", "EUR"],
        }),
      ).toBe(`${who} recorded refunds of $10.00 and 20.00 EUR ${to}. ${tail}`);
    });
  },
);

describe("the headline where the buyer recorded less than the seller", () => {
  const PEOPLE: [Page, string, string][] = [
    ["buyer", "The seller", "you"],
    ["seller", "You", "the buyer"],
    ["shared-buyer", "The seller", "the buyer"],
  ];
  it.each(PEOPLE)(
    "gives both figures of one transfer (%s page)",
    async (page, who, receiver) => {
      expect(await draw(page, "4200", "1000", HEADLINE)).toBe(
        `${who} recorded refunding $42.00; ${receiver} recorded receiving $10.00 of it.`,
      );
    },
  );
  it.each(PEOPLE)(
    "gives the seller's total of two (%s page)",
    async (page, who, receiver) => {
      expect(await draw(page, ["1000", "2000"], "1000", HEADLINE, "s0")).toBe(
        `${who} recorded refunds of $30.00 in total; ${receiver} recorded receiving $10.00 of it.`,
      );
    },
  );
  it("does not say 'of it' of a transfer the seller did not record", async () => {
    expect(
      await draw("buyer", ["1000", "2000"], "1000", HEADLINE, "t9"),
    ).not.toContain("of it");
  });
  it("is not said where the buyer recorded as much or more", async () => {
    for (const got of ["3000", "4000"])
      expect(
        await draw("buyer", ["1000", "2000"], got, HEADLINE, "s0"),
      ).not.toContain("of it");
  });
  it("takes no reference of an empty kind for the same one", async () => {
    expect(
      await headlineOfSent("seller", ["1000", "2000"], {
        refs: ["a", "b"],
        type: "",
      }),
    ).toContain("$30.00 in total");
  });
  it("takes no empty reference for the same one", async () => {
    for (const refs of [
      ["a", ""],
      ["", "a"],
    ])
      expect(
        await headlineOfSent("seller", ["1000", "2000"], { refs }),
      ).toContain("$30.00 in total");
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

describe("'of it' only of the same transfer reference", () => {
  it("is said where both records carry it", async () => {
    expect(await draw("buyer", "2000", "1000", HEADLINE)).toBe(
      "The seller recorded refunding $20.00; you recorded receiving $10.00 of it.",
    );
  });
  it.each(["", "t9"])(
    "is not said where the buyer's reference is %j",
    async (ref) => {
      expect(await draw("buyer", "2000", "1000", HEADLINE, ref)).toBe(
        `The seller recorded refunding $20.00; you recorded receiving $10.00 · ${NOT}`,
      );
    },
  );
});

describe("three amounts", () => {
  const THREE = ["1000", "2000", "500"];
  it("are listed with commas and one 'and' under the amount", async () => {
    expect(await draw("buyer", THREE, null)).toContain(
      `${S} $10.00, $20.00 and $5.00 · you have not recorded receiving them`,
    );
  });
  it("are listed the same way in the headline of two currencies", async () => {
    expect(
      await headlineOfSent("buyer", THREE, {
        currencies: ["USD", "EUR", "USD"],
      }),
    ).toBe(
      `The seller recorded refunds of $10.00, 20.00 EUR and $5.00 to you. ${YOU}`,
    );
  });
});

describe("records under one reference are added nowhere on the page", () => {
  it.each<[string | null]>([[null], ["1000"]])(
    "with the buyer's record %s",
    async (got) => {
      for (const page of ["buyer", "seller", "shared-buyer"] as const) {
        const whole = await draw(
          page,
          ["1000", "2000"],
          got,
          "[data-surface]",
          undefined,
          false,
          false,
          undefined,
          { refs: ["a", "a"] },
        );
        expect(whole).not.toContain("$30.00");
        const all = document.body.textContent ?? "";
        expect(all).not.toContain("$30.00");
      }
    },
  );
});
