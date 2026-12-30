// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The buyer's copy for others without the seller's signed agreement (#4284), a real one from `capsulectl deal report
// --share counterparty` (tests/testdata/buyer-copy/): the whole page, as written and with one byte of the buyer's
// signature changed. tampered-signature.verify.json is capsulectl's report of the changed file.

import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { drawPage, read, type Obj } from "./helpers/receipt-deal-v1-pages.js";

/* eslint-disable @typescript-eslint/no-explicit-any */
const load = (name: string): any => read("..", "buyer-copy", name);
const copy = () => load("counterparty-copy.bundle.json");
const flip = (hex: string) =>
  hex.slice(0, -1) + (hex.endsWith("0") ? "1" : "0");
// The signature is carried twice: on the bundle's record and on the book's copy of it.
const inRecords = (b: any) => {
  b.records[0].signature = flip(b.records[0].signature);
};
const inBook = (b: any) => {
  const record = b.extensions["x-deal-v1"].book.agreement.record;
  record.signature = flip(record.signature);
};

const draw = (bundle: any, report: any) =>
  drawPage(
    { name: "buyer-copy", bundle: () => bundle, report: () => report as Obj },
    null,
    bundle as Obj,
  );
const row = (root: HTMLElement) =>
  root.querySelector('[data-trust-row="counterparty_half"]');

describe("the buyer's copy without the seller's agreement, the whole page", () => {
  it("says the buyer's agent signed the agreement, having checked it", async () => {
    const root = await draw(copy(), load("counterparty-copy.verify.json"));
    expect(row(root)?.textContent).toContain(
      "This copy does not carry the seller's signature on the agreement. The buyer's agent signed this agreement. Nothing here shows that a person approved it.",
    );
    expect(root.textContent).not.toContain("This record can't be trusted");
  });

  it("with one byte of the signature changed, is refused at the top, whatever report it carries", async () => {
    for (const edits of [[inRecords, inBook], [inRecords], [inBook]]) {
      const bundle = copy();
      edits.forEach((edit) => edit(bundle));
      // The genuine report rewritten to name the changed file, and capsulectl's own report of it where it is the same file.
      const rebound = load("counterparty-copy.verify.json");
      rebound.bundle_digest = (
        await buildVerifiedBundleContext(bundle)
      ).verification.bundleDigest;
      const reports = [rebound, load("counterparty-copy.verify.json")];
      if (edits.length === 2)
        reports.push(load("tampered-signature.verify.json"));
      for (const report of reports) {
        const root = await draw(structuredClone(bundle), report);
        expect(root.textContent).toContain("This record can't be trusted");
        expect(root.textContent).not.toContain("signed this agreement");
        expect(row(root)).toBeNull();
        document.body.textContent = "";
      }
    }
  });
});
