// SPDX-License-Identifier: BSD-3-Clause

// The trust section's records row over a signed checkpoint (#556, step C).
// A DOM built directly with jsdom rather than a whole-file environment
// override: under the jsdom environment the signed checkpoint's bytes come
// from another realm and the page cannot check them (as in
// report-witness-status.test.ts).

import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const { JSDOM } = createRequire(import.meta.url)("jsdom") as {
  JSDOM: new () => { window: Window & typeof globalThis };
};
const dom = new JSDOM();
globalThis.document = dom.window.document;
globalThis.HTMLElement = dom.window.HTMLElement;

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

for (const [card, file] of [
  ["outcome", "outcome-report-bundle.json"],
  ["EU", "compliance-bundle.json"],
] as const)
  it(`${card} card: a signed checkpoint over unsigned records is never shown as passed (the signatures claim is withheld)`, async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file), {
      signCheckpoint: true,
    });
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root);
    const records = root.querySelector(
      '[data-trust-row="producer-signatures"] .trust-state',
    )!;
    expect(records.getAttribute("data-state")).toBe("not-checked");
  });

it("a failed witness fails the witness row and leaves the records row to its own claims", async () => {
  const { bundle } = await sealEvidenceBundle(
    fixture("outcome-report-bundle.json"),
    { signCheckpoint: true },
  );
  // A well-formed receipt AAC reads, and an entry it cannot: the witness
  // check fails (INVALID overall) while the record claims are unchanged.
  (bundle.checkpoint as Obj).witnesses = [
    {
      ts_url: "https://witness.example/log",
      entry_hash: "00",
      receipt_b64: "AAAA",
      leaf_index: 0,
      tree_size: 1234,
    },
    "x",
  ];
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const state = (id: string): string | null =>
    root
      .querySelector(`[data-trust-row="${id}"] .trust-state`)!
      .getAttribute("data-state");
  expect(state("witness-receipts")).toBe("failed");
  // Unsigned records: withheld, not checked; the witness failure is not its.
  expect(state("producer-signatures")).toBe("not-checked");
});

for (const copy of [undefined, "shared"] as const)
  it(`a signed checkpoint over unsigned records ends on the partial closing line (${copy ?? "default copy"}): checks ran, one could not be completed, nothing promised`, async () => {
    const { bundle } = await sealEvidenceBundle(
      fixture("outcome-report-bundle.json"),
      { signCheckpoint: true },
    );
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      ...(copy === undefined
        ? {}
        : { trust: { checkedAt: new Date("2026-11-28T18:30:00Z"), copy } }),
    });
    const close = root.querySelector(".trust-close")!;
    expect(close.getAttribute("data-close")).toBe("partial");
    expect(close.textContent!.startsWith("This page could not finish")).toBe(
      true,
    );
    expect(close.textContent).not.toContain("did not check the records");
    if (copy === "shared")
      expect(close.textContent).toContain("leaves out names, payees");
  });
