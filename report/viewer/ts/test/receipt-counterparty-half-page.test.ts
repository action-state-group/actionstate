// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The receipt's Both sides signed stamp and its check row (#701): drawn checked
// (✓) only where capsulectl reported the other side's half verified AND this
// page's own check of the half the copy carries passed; capsulectl's answer
// alone stays "reported"; a half the page finds wrong is "failed", never
// softened to reported. Steven's ARD run pages are the real cases.

import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  ARD_RUN,
  drawPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

const HALF = "x-deal-v1-counterparty-half";
const run = (name: string) =>
  ARD_RUN.find((f) => f.name === `ard-run/${name}`)!;
const rowState = (root: HTMLElement): string | null =>
  root
    .querySelector('[data-trust-row="counterparty_half"]')
    ?.getAttribute("data-check-state") ?? null;
const stampState = (root: HTMLElement): string | null =>
  root.querySelector('[data-stamp="both_sides"]')?.getAttribute("data-state") ??
  null;
const rung = (root: HTMLElement): string =>
  root.querySelector('[data-rung="counterparty-half"]')?.textContent ?? "";

// A copy edited after capsulectl wrote its report: the report is re-bound to the edited copy's digest, so the page reads it
// as capsulectl's answer for this very copy (capsulectl itself would have failed the half; the page does not rely on that).
async function edited(name: string, edit: (bundle: Obj) => void) {
  const f = run(name);
  const bundle = f.bundle() as Obj;
  edit(bundle);
  const digest = (await buildVerifiedBundleContext(bundle)).verification
    .bundleDigest;
  return {
    fixture: { ...f, report: () => ({ ...f.report(), bundle_digest: digest }) },
    bundle,
  };
}

describe("Both sides signed on the receipt page", () => {
  for (const name of ["kestrel-ruled", "alder-clean"]) {
    it(`${name}: checked ✓ where the copy carries the half and the page checked it`, async () => {
      const root = await drawPage(run(name), null);
      expect(rowState(root)).toBe("passed");
      expect(stampState(root)).toBe("passed");
      // The page ran it, so the row says the page did, not capsulectl (Sherlock2 on #703).
      expect(
        root
          .querySelector('[data-trust-row="counterparty_half"]')
          ?.getAttribute("data-by"),
      ).toBe("page");
      expect(rung(root)).toMatch(/This page checked it itself/u);
    });
  }

  it("a half the page cannot find in the copy stays reported, as capsulectl said", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      delete (b["extensions"] as Obj)[HALF];
    });
    const root = await drawPage(fixture, null, bundle);
    expect(rowState(root)).toBe("reported");
    expect(stampState(root)).toBe("reported");
    expect(rung(root)).toMatch(/this page did not check it itself/u);
  });

  it("a page finding written into capsulectl's report is ignored: only this page's own check counts", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      delete (b["extensions"] as Obj)[HALF];
    });
    const given = fixture.report() as Obj;
    for (const e of given["extensions"] as Obj[])
      if (e["kind"] === "x-deal-v1")
        e["counterparty_half"] = { status: "verified", page: "pass" };
    const root = await drawPage(
      { ...fixture, report: () => given },
      null,
      bundle,
    );
    expect(rowState(root)).toBe("reported");
    expect(stampState(root)).toBe("reported");
  });

  it("a half whose checkpoint nobody signed is not checked here, never failed and never capsulectl's pass (#1407)", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      delete ((b["extensions"] as Obj)[HALF] as { bundle: { checkpoint: Obj } })
        .bundle.checkpoint["cose"];
    });
    const root = await drawPage(fixture, null, bundle);
    expect(rowState(root)).toBe("not_checked");
    expect(stampState(root)).toBe("not-checked");
    // The row's face says why, and claims no match.
    const row = root.querySelector('[data-trust-row="counterparty_half"]')!;
    const face = row.querySelector("summary") ?? row;
    expect(face.textContent).toContain(
      "Not checked here: this page couldn't check the signature on the checkpoint in their half.",
    );
    expect(row.textContent).not.toContain("half matches");
    expect(row.textContent).not.toContain("Both sides signed the agreement");
    expect(root.textContent).not.toContain("did not check out on this page");
    expect(root.textContent).not.toContain("This page checked it itself");
    // The half's own page says why it shows no checks.
    expect(
      root.querySelector('[data-surface="half-page"]')?.textContent,
    ).toContain("Not checked here:");
  });

  it("a half whose signature was changed refuses the page, though capsulectl reported it verified", async () => {
    const { fixture, bundle } = await edited("kestrel-ruled", (b) => {
      const records = (
        (b["extensions"] as Obj)[HALF] as { bundle: { records: Obj[] } }
      ).bundle.records;
      const sig = records[0]!["signature"] as string;
      records[0]!["signature"] = (sig[0] === "0" ? "1" : "0") + sig.slice(1);
    });
    const root = await drawPage(fixture, null, bundle);
    expect(
      root.querySelector<HTMLElement>("[data-verify]")!.dataset.verdict,
    ).toBe("invalid");
    expect(root.querySelector('[data-stamp="both_sides"]')).toBeNull();
    expect(root.textContent).toContain("This bundle did not verify.");
  });
});
