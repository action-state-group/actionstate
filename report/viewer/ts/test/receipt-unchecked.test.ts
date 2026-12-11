// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1398 and #1390: a receipt whose checkpoint signature, or some
// record's producer signature, was not checked is shown, never as "Verified".
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";

type Bundle = {
  checkpoint: { cose?: string };
  records: { signature?: string; key_id?: string }[];
};

const fixture = (name: string): Bundle =>
  JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "receipt",
        `${name}.bundle.json`,
      ),
      "utf8",
    ),
  ) as Bundle;

const unsign = (bundle: Bundle, records: number): void => {
  for (const record of bundle.records.slice(0, records)) {
    delete record.signature;
    delete record.key_id;
  }
};

async function draw(bundle: Bundle) {
  const root = document.createElement("div");
  document.body.replaceChildren(root);
  const result = await renderReceipt(JSON.stringify(bundle), root);
  // Open every fold, so the record bodies built on demand are there too.
  for (const fold of root.querySelectorAll("details")) {
    fold.open = true;
    fold.dispatchEvent(new Event("toggle"));
  }
  await new Promise((done) => setTimeout(done, 0));
  const note = root.querySelector("[data-checked]");
  const rows = [
    ...root.querySelectorAll<HTMLElement>(
      "[data-record-status], dd[data-seal], span[data-seal]",
    ),
  ].map((row) => row.textContent);
  return {
    result,
    chip: note?.querySelector("[data-outcome]")?.textContent,
    line: note?.textContent,
    rows,
  };
}

const CHECKPOINT =
  "None of the bundle's checks failed, but one was not run: this page did not check the checkpoint signature.";

describe.each(["keep", "bilateral-keep", "seller-keep"])("%s", (name) => {
  it("is Verified, with checkpointed rows, when everything was checked", async () => {
    const page = await draw(fixture(name));
    expect(page.chip).toBe("Verified");
    expect(page.rows).toContain("checkpointed");
    expect(page.rows).not.toContain("checkpoint not checked here");
  });

  it("with an unsigned checkpoint: Incomplete, says why, shows the records", async () => {
    const bundle = fixture(name);
    delete bundle.checkpoint.cose;
    const page = await draw(bundle);
    expect(page.result.kind).toBe("checked");
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toBe(`Incomplete ${CHECKPOINT}`);
    expect(page.rows).toContain("checkpoint not checked here");
    expect(page.rows).not.toContain("checkpointed");
  });

  it("with an unsigned record under a signed checkpoint: not Verified (#1390)", async () => {
    const bundle = fixture(name);
    unsign(bundle, 1);
    const page = await draw(bundle);
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toBe(
      `Incomplete None of the receipt's checks failed, but one was not run: this page did not check the producer signature of 1 of ${bundle.records.length} records.`,
    );
  });
});

it("says both when neither the checkpoint nor every record was checked", async () => {
  const bundle = fixture("seller-keep");
  delete bundle.checkpoint.cose;
  unsign(bundle, 2);
  const page = await draw(bundle);
  expect(page.chip).toBe("Incomplete");
  expect(page.line).toBe(
    `Incomplete None of the receipt's checks failed, but two were not run: this page did not check the checkpoint signature, or the producer signature of 2 of ${bundle.records.length} records.`,
  );
  expect(page.rows).not.toContain("checkpointed");
});

it("still refuses a record signature that does not check", async () => {
  const bundle = fixture("keep");
  delete bundle.checkpoint.cose;
  bundle.records[0]!.signature = bundle.records[1]!.signature!;
  expect((await draw(bundle)).result.kind).toBe("did_not_verify");
});
