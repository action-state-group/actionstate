// SPDX-License-Identifier: BSD-3-Clause
// The trust glyph on the report pages (capsule-viewer#1285): the ball beside the trust line and on each case card, its
// state computed from the same facts as the banner and the witness line, and the seal character's posture agreeing.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { renderUnableToVerify } from "../src/evidence-graph-view.js";
import { foldCase } from "../src/report-levels.js";
import { TRUST_GLYPH_MOOD, type TrustGlyphState } from "../src/trust-glyph.js";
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

const RECEIPT = {
  ts_url: "https://witness.example/log",
  entry_hash: "00",
  receipt_b64: "AAAA",
  leaf_index: 0,
  tree_size: 1234,
};

const FILES = [
  { page: "outcome report", file: "outcome-report-bundle.json" },
  { page: "EU report", file: "compliance-bundle.json" },
] as const;

async function render(file: string, witnesses: unknown[]) {
  const { bundle } = await sealEvidenceBundle(fixture(file), {
    signCheckpoint: true,
  });
  (bundle.checkpoint as Obj).witnesses = witnesses;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

const states = (root: HTMLElement, within: string): string[] =>
  [...root.querySelectorAll<HTMLElement>(`${within} [data-trust-glyph]`)].map(
    (n) => n.dataset.trustGlyph!,
  );

for (const { page, file } of FILES) {
  for (const [name, witnesses, want] of [
    ["no witness receipt", [], "incomplete"],
    ["a receipt this page could not check", [RECEIPT], "incomplete"],
  ] as const) {
    it(`${page}, ${name}: the trust line and every case card show ${want}, never a fixed mark`, async () => {
      const root = await render(file, [...witnesses]);
      const bar = root.querySelector<HTMLElement>(".cv-shell-bar")!;
      expect([...bar.querySelectorAll("[data-trust-glyph]")]).toHaveLength(1);
      expect(states(root, ".cv-shell-bar")).toEqual([want]);
      const cards = root.querySelectorAll("details[data-case-card]");
      expect(cards.length).toBeGreaterThan(0);
      for (const card of cards)
        expect(
          [...card.querySelectorAll(":scope > summary [data-trust-glyph]")].map(
            (n) => (n as HTMLElement).dataset.trustGlyph,
          ),
        ).toEqual([want]);
      // The seal character on the page agrees with the glyph.
      const seal = root.querySelector<HTMLElement>("[data-trust-seal]")!;
      expect(seal.dataset.trustSeal).toBe(want);
      expect(seal.dataset.seal).toBe(TRUST_GLYPH_MOOD[want as TrustGlyphState]);
    });
  }

  it(`${page}, a witness entry that fails: refused, shown conflicting, with no case card`, async () => {
    // The strict verdict is INVALID, so no report is drawn (#1406).
    const root = await render(file, [RECEIPT, "x"]);
    expect(root.querySelector("[data-refusal]")).not.toBeNull();
    expect(states(root, ".cv-shell-bar")).toEqual(["conflicting"]);
    expect(root.querySelector("details[data-case-card]")).toBeNull();
  });

  it(`${page}: no Agent Action Capsule mark and no secretary bird`, async () => {
    const root = await render(file, []);
    expect(root.innerHTML).not.toMatch(/secretary|capsule-mark|aac-mark/iu);
  });
}

it("a card built later takes the state of the report that holds it, not of another report on the document", async () => {
  const make = (state: string): HTMLElement => {
    const root = document.createElement("main");
    root.dataset.trustState = state;
    document.body.append(root);
    return root;
  };
  const sealed = make("sealed");
  const conflicting = make("conflicting");
  const card = (root: HTMLElement): HTMLElement => {
    const details = document.createElement("details");
    details.dataset.caseCard = "";
    const head = document.createElement("div");
    head.textContent = "Case";
    foldCase(details, head, () => document.createElement("div"));
    root.append(details);
    return details;
  };
  const a = card(conflicting);
  const b = card(sealed);
  await Promise.resolve();
  expect(
    a.querySelector<HTMLElement>("[data-trust-glyph]")?.dataset.trustGlyph,
  ).toBe("conflicting");
  expect(
    b.querySelector<HTMLElement>("[data-trust-glyph]")?.dataset.trustGlyph,
  ).toBe("sealed");
});

it("the page that could not check anything shows the incomplete ball", () => {
  const root = document.createElement("main");
  renderUnableToVerify(root);
  expect(
    root.querySelector<HTMLElement>("[data-trust-glyph]")?.dataset.trustGlyph,
  ).toBe("incomplete");
});
