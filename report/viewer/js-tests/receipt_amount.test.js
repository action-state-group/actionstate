// formatAmount in each receipt script: fiat by its minor-unit exponent, BTC counted in msat and said by the one amount
// formatter ("1,500 sat" when a whole sat, else "1,990 msat"; capsule-viewer#844, Sherlock2's ruling). The Python twin
// (tests/test_receipt_amount.py, frozen at 0.25.0) says every BTC amount in msat: receipt_parity.test.js names that
// difference as its one exception for the BTC amount strings.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { KINDS, loadScript } from "./receiptScripts.js";

describe.each(KINDS)("formatAmount in the %s script", (kind) => {
  const { api } = loadScript(kind);
  it("says BTC as sat when a whole sat, else msat", () => {
    expect(api.formatAmount(500, "BTC")).toBe("500 msat");
    expect(api.formatAmount(0, "BTC")).toBe("0 sat");
    expect(api.formatAmount(1990, "BTC")).toBe("1,990 msat");
    expect(api.formatAmount(1234567, "BTC")).toBe("1,234,567 msat");
    expect(api.formatAmount(1500000, "BTC")).toBe("1,500 sat");
    expect(api.formatAmount(1000, "BTC")).toBe("1 sat");
    expect(api.formatAmount(-1990, "BTC")).toBe("-1,990 msat");
    expect(api.formatAmount(-2000, "BTC")).toBe("-2 sat");
    expect(api.formatAmount(200000, "USD")).toBe("2,000.00 USD");
    expect(api.formatAmount(100000000, "JPY")).toBe("100,000,000 JPY");
    expect(api.formatAmount(-5, "BTC")).toBe("-5 msat");
  });
  it("leaves fiat unchanged", () => {
    expect(api.formatAmount(627, "USD")).toBe("6.27 USD");
    expect(api.formatAmount(500, "JPY")).toBe("500 JPY");
    expect(api.formatAmount(1234, "KWD")).toBe("1.234 KWD");
  });
});

// The vectors every copy of the formatter is held to (go/receipt/amount-format-vectors.json; ts/test/amount-format.test.ts runs
// the TypeScript copy).
const vectors = JSON.parse(readFileSync(new URL("../go/receipt/amount-format-vectors.json", import.meta.url), "utf8"));
describe.each(KINDS)("the amount and band formatter in the %s script", (kind) => {
  const { api } = loadScript(kind);
  it.each(vectors.amount)("%s %s at scale %i is %s", (value, code, scale, want) => {
    expect(api.amountText(value, code, scale)).toBe(want);
  });
  it.each(vectors.band)("%s decade %i is %s", (currency, decade, want) => {
    expect(api.bandFloorText(currency, decade)).toBe(want);
  });
});
