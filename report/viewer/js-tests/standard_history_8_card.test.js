// SPDX-License-Identifier: Apache-2.0
// The shipped History card script reads standard_history/7 and /8 (actionstate#2689): every case of vectors-7.json and
// vectors-8.json gives the reference's properties, and the card is drawn with its finality and seller lines.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SCRIPT = readFileSync(join(ROOT, "src", "capsule_viewer", "static", "standard_history_card.js"), "utf8");
const DATA = join(ROOT, "tests", "testdata", "standard-history");
const EXT = "x-standard-history/v0";
const clone = (v) => JSON.parse(JSON.stringify(v));
// The sealed /6 bundles (examples/standard-history/cut_fixtures.sh, a real capsulectl, cut-v6.json): the holder's own copy and the shared card.
const SEALED = { own: "v6-counts-by-kind-own", shared: "v6-counts-by-kind-shared" };

function load() {
  const dom = new JSDOM("<!DOCTYPE html><html><head></head><body></body></html>", { runScripts: "outside-only" });
  const registered = [];
  dom.window.EvidenceGraph = { registerPresentation: (m) => registered.push(m) };
  dom.window.eval(SCRIPT);
  return { window: dom.window, document: dom.window.document, registered, api: dom.window.CapsuleViewerStandardHistory };
}

// The sealed /6 bundle's context with the input's card as the root's disclosed agent_input and the block the input gives. For
// the vector `counts-by-kind` that is the sealed card itself ("the sealed bundle is the vector", below); a test that edits
// the card, the block or the deals does it in memory, so the record is not re-sealed (the page's own checks are what run).
function contextOf(input, { withDeals = true, editBlock = () => {}, editCard = () => {} } = {}) {
  const name = withDeals ? SEALED.own : SEALED.shared;
  const bundle = JSON.parse(readFileSync(join(DATA, `${name}.bundle.json`), "utf8"));
  const verify = JSON.parse(readFileSync(join(DATA, "verify", `${name}.json`), "utf8"));
  const block = { policy: clone(input.policy), as_of: clone(input.as_of) };
  if (withDeals) block.deals = clone(input.deals);
  editBlock(block);
  bundle.extensions[EXT] = block;
  const ctx = standInContext(bundle, { verify });
  const card = clone(input.card);
  editCard(card);
  const r = ctx.resolvedDisclosures.get(ctx.root);
  const resolved = new Map(ctx.resolvedDisclosures).set(ctx.root, { ...r, agent_input: { state: "disclosed", payload: card } });
  return { ...ctx, resolvedDisclosures: resolved };
}

function renderAll(loaded, model) {
  const doc = loaded.document;
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L2" };
  doc.body.replaceChildren(host.L0, host.L1, host.L2);
  loaded.registered[0].render(model, host, {});
  return host;
}
const text = (host) => [host.L0, host.L1, host.L2].map((r) => r.textContent).join("\n");

const SHELL = JSON.parse(readFileSync(join(ROOT, "vectors", "standard-history-v0", "vectors-6.json"), "utf8")).cases.find((c) => c.id === "counts-by-kind").inputs;

const vectors = (n) => JSON.parse(readFileSync(join(ROOT, "vectors", "standard-history-v0", `vectors-${n}.json`), "utf8"));

describe.each([
  [7, "provisional-and-final-card-only"],
  [8, "seller-tallies"],
])("the shipped script reads standard_history/%i", (version, id) => {
  const set = vectors(version);
  const { api } = load();
  it("gives the reference's properties on every case", () => {
    for (const c of set.cases) {
      if (c.expected.error) continue;
      const i = c.inputs;
      const props = { ...api.checkCard(clone(i.card), i.policy ?? null, i.as_of ?? null, i.deals ?? null, i.derivation) };
      expect(props, c.id).toEqual(c.expected.properties);
    }
  });

  it("draws the card with its finality and seller lines", async () => {
    const vector = set.cases.find((c) => c.id === id).inputs;
    const input = { ...SHELL, card: vector.card };
    const loaded = load();
    const model = JSON.parse(JSON.stringify(loaded.api.buildModelSync(contextOf(input, { withDeals: false }))));
    const out = text(renderAll(loaded, model));
    expect(out).not.toContain("This is not a standard History card");
    expect(out).toContain("Ruled disputes: ");
    expect(out).toContain("Where they stand, of ");
    expect(out).not.toContain("How they ended");
    expect(out).toContain("counts as a lost claim only once it is final.");
    expect(out.includes("Where the holder's sales said disputes would go")).toBe(version === 8);
    expect(out).not.toMatch(/undefined|NaN|\{[a-z_]+\}/u);
  });
});

// SH §11.7: every entry is checked, one outside the card's window too.
describe("an entry outside the window", () => {
  const { api } = load();
  const c = vectors(8).cases.find((x) => x.id === "seller-tallies").inputs;
  it("is still checked", () => {
    const deals = clone(c.deals);
    const old = clone(deals[0]);
    old.deal = "deal-old";
    old.agreed_at = "2001-01-01T00:00:00Z";
    delete old.forums;
    expect(() => api.checkCard(clone(c.card), c.policy, c.as_of, [...deals, old], c.derivation)).toThrow(/forums/u);
  });
});

describe("a card of a version this page does not know", () => {
  it("says so, and that no check failed", () => {
    const loaded = load();
    const card = { ...clone(SHELL.card), derivation: "standard_history/10" };
    const model = loaded.api.buildModelSync(contextOf({ ...SHELL, card }, { withDeals: false }));
    expect(model.state).toBe("unknown_version");
    const out = text(renderAll(loaded, JSON.parse(JSON.stringify(model))));
    expect(out).toContain("This page can't read this card's version");
    expect(out).toContain("No check has failed.");
    expect(out).not.toContain("Failed:");
  });
});

describe("an unknown version with a signature that does not check", () => {
  it("is said as a signature failure, never as no check failing", async () => {
    const loaded = load();
    loaded.window.EvidenceGraph.readerCardSignature = () => Promise.resolve({ status: "FAIL", key_id: null });
    const card = { ...clone(SHELL.card), derivation: "standard_history/10" };
    const model = await loaded.registered[0].buildModel(contextOf({ ...SHELL, card }, { withDeals: false }));
    expect(model.state).toBe("signature_failed");
    expect(text(renderAll(loaded, JSON.parse(JSON.stringify(model))))).not.toContain("No check has failed.");
  });
});
