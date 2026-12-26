// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A page over a copy read with capsulectl's report counts the other side's producer signatures, as every other page does
// (actionstate#3079, spec/verification-display-v0.md 6).
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  ARD_RUN,
  drawPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const HALF = "x-deal-v1-counterparty-half";

async function page(edit: (records: Obj[]) => void): Promise<HTMLElement> {
  const f = ARD_RUN.find((c) => c.name === "ard-run/kestrel-ruled")!;
  const bundle = f.bundle() as Obj;
  const half = (bundle["extensions"] as Obj)[HALF] as {
    bundle: { records: Obj[] };
  };
  edit(half.bundle.records);
  const digest = (await buildVerifiedBundleContext(bundle)).verification
    .bundleDigest;
  return drawPage(
    { ...f, report: () => ({ ...f.report(), bundle_digest: digest }) },
    null,
    bundle,
  );
}

const verdict = (root: HTMLElement) =>
  root.querySelector<HTMLElement>("[data-verify]")?.dataset.verdict;
const halfLink = (root: HTMLElement) => root.querySelector("a[data-half-link]");

describe("the other side's signatures on a report-read page", () => {
  it("leaves the banner as it was where the carried half is intact", async () => {
    const root = await page(() => {});
    expect(verdict(root)).toBe("valid");
    // The report was read: the receipt is drawn, with the half's own lines.
    expect(halfLink(root)).not.toBeNull();
  });

  it("refuses the page on a failed signature on the half", async () => {
    const root = await page((records) => {
      const s = records[0]!["signature"] as string;
      records[0]!["signature"] = (s[0] === "0" ? "1" : "0") + s.slice(1);
    });
    expect(verdict(root)).toBe("invalid");
    expect(halfLink(root)).toBeNull();
    expect(root.textContent).toContain("This bundle did not verify.");
    expect(
      root.querySelector(
        '[data-checks="failed"] [data-check="deal-report-other-side-signature"]',
      )?.textContent,
    ).toBe(
      "The other side's signed agreement in this file did not pass this page's check. If this is your own copy, your records are still in your book: make a new copy from there.",
    );
  });

  it("refuses the page on a record of the half that carries no signature", async () => {
    const root = await page((records) => {
      delete records[0]!["signature"];
    });
    expect(verdict(root)).toBe("invalid");
  });

  it("is never verified where the half holds no record to check", async () => {
    const root = await page((records) => {
      records.length = 0;
    });
    expect(verdict(root)).toBe("incomplete");
    // Not refused: the page draws.
    expect(root.textContent).not.toContain("This bundle did not verify.");
  });
});
