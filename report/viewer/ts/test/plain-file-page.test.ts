// SPDX-License-Identifier: BSD-3-Clause
// Runs in node with its own JSDOM document: signed fixtures do not verify under vitest's jsdom environment.
// actionstate#4104 and #4106: the page of a signed file of plain records, as the receipt run sheet makes one.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { beforeAll, expect, it } from "vitest";
import { sealEvidenceBundle, TEST_KEYS } from "./helpers/sealed-bundle.js";

const dom = new JSDOM("<!doctype html><body></body>");
for (const name of [
  "window",
  "document",
  "Node",
  "HTMLElement",
  "Element",
  "Event",
  "location",
] as const)
  Object.defineProperty(globalThis, name, {
    value: name === "window" ? dom.window : dom.window[name],
    configurable: true,
  });
const { renderEvidenceGraph } = await import("../src/evidence-graph-view.js");
beforeAll(() => document.body.replaceChildren());

function tamperCheckpoint(
  value: Record<string, unknown>,
): Record<string, unknown> {
  const checkpoint = value.checkpoint as { mmr_size: number };
  return {
    ...value,
    checkpoint: { ...checkpoint, mmr_size: checkpoint.mmr_size + 1 },
  };
}

// A file of plain records, as the run sheet of the receipt page makes one (#4104, #4106).
const UNCHANGED =
  "The records have not changed since they were sealed, but this file carries no witness receipt, so whoever holds the key could have sealed them again later.";

async function plainFile(): Promise<Record<string, unknown>> {
  const { bundle } = await sealEvidenceBundle(
    {
      root: "note",
      records: [{ capsule_id: "note", key_id: TEST_KEYS.a }],
      disclosures: {},
    },
    { signCheckpoint: true },
  );
  return bundle as Record<string, unknown>;
}

it("#4104 a plain file with only the witness missing says nothing changed, and what that rests on", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await plainFile(), root);
  expect(root.querySelector('[data-scope="unchanged"]')?.textContent).toBe(
    UNCHANGED,
  );
});

it("#4104 a file that carries a witness receipt never says it, though nothing outside vouched", async () => {
  const vectors = JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "test/testdata/aac-vectors/bundle/strict/vectors.json",
      ),
      "utf8",
    ),
  ) as { cases: { id: string; bundle: unknown }[] };
  const root = document.createElement("main");
  await renderEvidenceGraph(
    vectors.cases.find((c) => c.id === "pos-witness-stub")!.bundle,
    root,
  );
  // The banner reads the same as with no receipt at all, so only the carried receipt keeps the sentence off.
  expect(root.textContent).toContain(
    "No outside witness has vouched for this log",
  );
  expect(root.querySelector("[data-report-scope]")).not.toBeNull();
  expect(root.querySelector('[data-scope="unchanged"]')).toBeNull();
});

it("#4104 witness evidence anywhere in the file keeps the sentence off", async () => {
  const plain = await plainFile();
  const carriers: Record<string, unknown>[] = [
    { ...plain, receipts: [{}] },
    {
      ...plain,
      extensions: {
        "composed/v1": {
          members: [{ bundle: { checkpoint: { witnesses: [{}] } } }],
        },
      },
    },
  ];
  for (const bundle of carriers) {
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root);
    expect(root.querySelector('[data-scope="unchanged"]')).toBeNull();
  }
});

it("#4104 a failed check anywhere keeps the sentence off", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    {
      ...(await plainFile()),
      extensions: {
        "composed/v1": {
          members: [{ bundle: { checkpoint: { witnesses: [] } } }],
        },
      },
    },
    root,
  );
  expect(root.textContent).toContain("1 failed");
  expect(root.querySelector('[data-scope="unchanged"]')).toBeNull();
});

it("#4104 a refused file never says it", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(tamperCheckpoint(await plainFile()), root);
  expect(
    root.querySelector('[data-refusal="unverified-bundle"]'),
  ).not.toBeNull();
  expect(root.textContent).not.toContain(UNCHANGED);
});

it("#4106 a file of plain records lists them without a missing-summary note, and offers no empty Review", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(await plainFile(), root);
  expect(root.querySelector('[data-records="listed"]')).not.toBeNull();
  expect(root.textContent).not.toContain("no aggregate view");
  const control = root.querySelector<HTMLElement>("[data-depth-control]")!;
  const buttons = [...control.querySelectorAll("button")];
  expect(buttons.map((b) => b.textContent)).toEqual(["Summary", "Audit"]);
  const hint = control.querySelector("[data-depth-hint]")!;
  expect(hint.textContent).toBe(
    "Everything in this file: the result of the checks, the records and their proofs.",
  );
  const level1 = root.querySelector<HTMLElement>('[data-region="L1"]')!;
  expect(level1.hidden).toBe(false);
  buttons[0]!.click();
  expect(level1.hidden).toBe(true);
  expect(hint.textContent).toBe(
    "The result of the checks. Audit adds the records and proofs.",
  );
});
