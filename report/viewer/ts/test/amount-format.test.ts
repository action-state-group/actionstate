// SPDX-License-Identifier: Apache-2.0
// The one amount formatter and the one value-band formatter (capsule-viewer#844, Sherlock2's ruling): the vectors every
// copy of them is held to. A band's floor is the power of ten the book's `value_band.decade` names in the asset's own unit.
import { describe, expect, it } from "vitest";
import { amountText, bandFloorText, grouped } from "../src/amount-format.js";

describe("amountText: one exact form", () => {
  const cases: [string, string, number, string][] = [
    ["1500000", "BTC", 11, "1,500 sat"],
    ["1500", "BTC", 11, "1,500 msat"],
    ["1000", "BTC", 11, "1 sat"],
    ["1", "BTC", 11, "1 msat"],
    ["0", "BTC", 11, "0 sat"],
    ["1", "BTC", 8, "1 sat"],
    ["150", "BTC", 8, "150 sat"],
    ["20000", "BTC", 12, "2 sat"],
    ["15000", "BTC", 12, "1,500 msat"],
    ["0", "BTC", 12, "0 sat"],
    ["20001", "BTC", 12, "0.000000020001 BTC"],
    ["1999", "USD", 2, "19.99 USD"],
    ["5", "JPY", 0, "5 JPY"],
    [
      "123456789012345678901234567890",
      "USD",
      2,
      "1,234,567,890,123,456,789,012,345,678.90 USD",
    ],
  ];
  it.each(cases)("%s %s at scale %i is %s", (value, code, scale, want) => {
    expect(amountText({ value, code, scale })).toBe(want);
  });
});

describe("bandFloorText: one floor form", () => {
  const cases: [string, number, string][] = [
    ["USD", 0, "$1"],
    ["USD", 1, "$10"],
    ["USD", 3, "$1,000"],
    ["USD", -1, "$0.1"],
    ["EUR", 2, "100 EUR"],
    ["BTC", -11, "1 msat"],
    ["BTC", -8, "1 sat"],
    ["BTC", -7, "10 sat"],
    ["BTC", -5, "1,000 sat"],
    ["BTC", -12, "0.000000000001 BTC"],
    ["BTC", -30, "0.000000000000000000000000000001 BTC"],
    ["USD", 30, "$1,000,000,000,000,000,000,000,000,000,000"],
    ["USD", 17, "$100,000,000,000,000,000"],
  ];
  it.each(cases)("%s decade %i is %s", (currency, decade, want) => {
    expect(bandFloorText(currency, decade)).toBe(want);
  });
  it("groups thousands by hand", () => {
    expect(grouped("1234567")).toBe("1,234,567");
  });
});
