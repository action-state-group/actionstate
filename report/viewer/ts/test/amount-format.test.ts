// SPDX-License-Identifier: Apache-2.0
// The one amount formatter and the one value-band formatter (capsule-viewer#844, Sherlock2's ruling): the vectors in
// go/receipt/amount-format-vectors.json hold every copy of them to the same answers. This runs the TypeScript copy
// (generated from go/receipt/amount-format.js); js-tests/receipt_amount.test.js runs the receipt scripts' copy.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  amountText,
  bandFloorText,
  grouped,
} from "../src/amount-format.generated.js";

const vectors = JSON.parse(
  readFileSync(
    new URL("../../go/receipt/amount-format-vectors.json", import.meta.url),
    "utf8",
  ),
) as {
  amount: [string, string, number, string][];
  band: [string, number, string][];
};

describe("amountText: one exact form", () => {
  it.each(vectors.amount)(
    "%s %s at scale %i is %s",
    (value, code, scale, want) => {
      expect(amountText(value, code, scale)).toBe(want);
    },
  );
});

describe("bandFloorText: one floor form", () => {
  it.each(vectors.band)("%s decade %i is %s", (currency, decade, want) => {
    expect(bandFloorText(currency, decade)).toBe(want);
  });
  it("groups thousands by hand", () => {
    expect(grouped("1234567")).toBe("1,234,567");
  });
});
