// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// contract-report/v1 section 4: resolution on real bundles. The module
// registers in place of aac.builtin.result-contract-report/v0 (verified in
// presentation-registry.test.ts and presentation-resolution-aac-vectors.test.ts);
// this file checks what it does to the two real cards' bundles once that
// block is added to them.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

/** A host pack that names the Outcomes layout, as a producer's does. */
const LINES_PACK = JSON.stringify({
  wording_pack_version: "aac.wording-pack/v0",
  id: "test/lines@1",
  locale: "en",
  entries: { "layout.grouping": "lines" },
});
const LINES = {
  pack: LINES_PACK,
  sha256: createHash("sha256").update(LINES_PACK).digest("hex"),
};

async function render(
  bundle: unknown,
  wording?: typeof LINES,
): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    wording === undefined ? {} : { wording },
  );
  return root;
}

// capsule-viewer#97, #55: the outcome-report/v1 alias is gone. A fixture that
// still carries its block draws the generic Result page; the Outcomes page
// needs an empty contract-report/v1 block and a pack that names `lines`.
const CARDS = [
  { file: "outcome-report-bundle.json", page: "outcome-report" },
] as const;

for (const { file, page } of CARDS) {
  it(`${page}: the old block alone draws the generic Result page; "contract-report/v1": {} with a lines pack draws the card`, async () => {
    const before = await render(
      (await sealEvidenceBundle(fixture(file))).bundle,
      LINES,
    );
    expect(before.querySelector(`[data-page="${page}"]`)).toBeNull();
    expect(before.querySelector('[data-page="result"]')).not.toBeNull();

    const source = fixture(file);
    (source.extensions as Obj)["contract-report/v1"] = {};
    const after = await render(
      (await sealEvidenceBundle(source)).bundle,
      LINES,
    );
    expect(after.querySelector(`[data-page="${page}"]`)).not.toBeNull();
  });

  it(`${page}: a malformed contract-report/v1 block ({"x":1}) is declined, and the generic Result page draws`, async () => {
    const source = fixture(file);
    (source.extensions as Obj)["contract-report/v1"] = { x: 1 };
    const after = await render(
      (await sealEvidenceBundle(source)).bundle,
      LINES,
    );
    expect(after.querySelector(`[data-page="${page}"]`)).toBeNull();
    expect(after.querySelector('[data-page="result"]')).not.toBeNull();
    // present and malformed still means engaged for the verification page:
    // the block is listed, not silently dropped.
    const row = after.querySelector<HTMLElement>(
      '[data-extensions] [data-extension-id="contract-report/v1"]',
    );
    expect(row).not.toBeNull();
  });
}

it("a Result carrying only the contract-report/v1 block (neither outcome-report/v1 nor eu-ai-act-compliance/v1) draws the generic contract-report view", async () => {
  const source = fixture("result-root-bundle.json");
  source.extensions = { "contract-report/v1": {} };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expect(root.querySelector('[data-page="contract-report"]')).not.toBeNull();
  expect(root.querySelector('[data-page="result"]')).toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).toBeNull();
  expect(root.querySelector('[data-page="compliance"]')).toBeNull();
});

for (const { file, kind } of [
  { file: "outcome-report-bundle.json", kind: "outcome-report/v1" },
] as const)
  it(`the verification page lists contract-report/v1 as interpreted by the contract-report module, and the removed ${kind} block beside it as not interpreted`, async () => {
    const source = fixture(file);
    (source.extensions as Obj)["contract-report/v1"] = {};
    const { bundle } = await sealEvidenceBundle(source);
    const root = await render(bundle, LINES);
    const table = root.querySelector<HTMLElement>("[data-extensions]")!;
    expect(table).not.toBeNull();
    const contractReportRow = table.querySelector<HTMLElement>(
      '[data-extension-id="contract-report/v1"]',
    )!;
    expect(contractReportRow.dataset.integrity).toBe("covered");
    expect(contractReportRow.dataset.semantics).toBe("interpreted");
    expect(contractReportRow.textContent).toContain(
      "Shown by the page's module",
    );
    // The removed block is still sealed and listed, and no card reads it.
    const earlierRow = table.querySelector<HTMLElement>(
      `[data-extension-id="${kind}"]`,
    )!;
    expect(earlierRow.dataset.semantics).toBe("uninterpreted");
  });

it("a Result carrying only contract-report/v1 lists it as interpreted: the contract-report module drew the generic view", async () => {
  const source = fixture("result-root-bundle.json");
  source.extensions = { "contract-report/v1": {} };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expect(root.querySelector('[data-page="contract-report"]')).not.toBeNull();
  const row = root.querySelector<HTMLElement>(
    '[data-extensions] [data-extension-id="contract-report/v1"]',
  )!;
  expect(row.dataset.semantics).toBe("interpreted");
});

// capsule-viewer#97: the EU alias blocks are no longer read. Their words come
// from the host's wording pack (contract-pack-text.test.ts).
for (const key of [
  "eu-ai-act-compliance/v1",
  "eu-ai-act-obligations-report/v2",
])
  it(`a ${key} block is not read: beside contract-report/v1 the generic report draws and the block is listed as not interpreted; alone, the generic Result page`, async () => {
    const block = (fixture("compliance-bundle.json").extensions as Obj)[
      "eu-ai-act-compliance/v1"
    ] as Obj;
    const both = fixture("compliance-bundle.json");
    both.extensions = { "contract-report/v1": {}, [key]: block };
    const withReport = await render((await sealEvidenceBundle(both)).bundle);
    expect(
      withReport.querySelector('[data-page="contract-report"]'),
    ).not.toBeNull();
    expect(withReport.querySelector('[data-page="compliance"]')).toBeNull();
    const semantics = (root: HTMLElement) =>
      root.querySelector<HTMLElement>(
        `[data-extensions] [data-extension-id="${key}"]`,
      )?.dataset.semantics;
    expect(semantics(withReport)).toBe("uninterpreted");

    const alone = fixture("compliance-bundle.json");
    alone.extensions = { [key]: block };
    const bare = await render((await sealEvidenceBundle(alone)).bundle);
    expect(bare.querySelector('[data-page="result"]')).not.toBeNull();
    expect(bare.querySelector('[data-page="compliance"]')).toBeNull();
    expect(semantics(bare)).toBe("uninterpreted");
  });

it("a declined contract-report/v1 block is listed as not interpreted", async () => {
  const source = fixture("outcome-report-bundle.json");
  (source.extensions as Obj)["contract-report/v1"] = { x: 1 };
  const { bundle } = await sealEvidenceBundle(source);
  const row = (await render(bundle)).querySelector<HTMLElement>(
    '[data-extensions] [data-extension-id="contract-report/v1"]',
  )!;
  expect(row.dataset.semantics).toBe("uninterpreted");
});
