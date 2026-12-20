// SPDX-License-Identifier: Apache-2.0
// The banner's details line on a page that draws a trust section carries no
// verifier token (#593, #556 V5): tokens stay in the checks the verification
// section lists.
import { expect, it } from "vitest";
import { plainBannerDetail } from "../src/evidence-graph-view.js";

it("drops a parenthesized finding token and reads a leaned-on token as words", () => {
  expect(
    plainBannerDetail(
      "This page did not check any record's producer signature, because no record is signed (producer_signature_unclaimed); the checkpoint signature, because the checkpoint is not signed (checkpoint_signature_absent).",
    ),
  ).toBe(
    "This page did not check any record's producer signature, because no record is signed; the checkpoint signature, because the checkpoint is not signed.",
  );
  expect(
    plainBannerDetail(
      "Interval coverage and per-record membership are checkpoint_unverified: relative to a producer-asserted checkpoint that is not signed.",
    ),
  ).toBe(
    "Interval coverage and per-record membership are checkpoint unverified: relative to a producer-asserted checkpoint that is not signed.",
  );
  expect(
    plainBannerDetail(
      "2 of 5 records' producer signatures do not verify (producer_signature_invalid:ab12).",
    ),
  ).toBe("2 of 5 records' producer signatures do not verify.");
});

it("leaves a sentence with no token as it is", () => {
  const plain =
    "3 of 10 records are uncheckpointed (bound to no log position).";
  expect(plainBannerDetail(plain)).toBe(plain);
});
