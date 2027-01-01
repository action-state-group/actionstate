// SPDX-License-Identifier: Apache-2.0
// The shipped History card script reads standard_history/9 (actionstate#3121): every case of vectors-9.json gives the
// reference's properties, and the card is drawn saying its counts are self reported and, for a business holder, its
// deals with a payment.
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

const set = vectors(9);
const draw = (id) => {
  const vector = set.cases.find((c) => c.id === id).inputs;
  const loaded = load();
  const model = JSON.parse(JSON.stringify(loaded.api.buildModelSync(contextOf({ ...SHELL, card: vector.card }, { withDeals: false }))));
  return text(renderAll(loaded, model));
};

describe("the shipped script reads standard_history/9", () => {
  it("gives the reference's properties on every case", () => {
    const { api } = load();
    for (const c of set.cases) {
      if (c.expected.error) continue;
      const i = c.inputs;
      const props = { ...api.checkCard(clone(i.card), i.policy ?? null, i.as_of ?? null, i.deals ?? null, i.derivation, i.settlement_reports) };
      expect(props, c.id).toEqual(c.expected.properties);
    }
  });

  it("says the counts are self reported, and nothing about a business on a card without one", () => {
    const out = draw("label-only");
    expect(out).toContain("Every count on this card is self reported.");
    expect(out).not.toContain("declares itself a business");
    expect(out).not.toContain("deals with a payment");
    expect(out).not.toMatch(/undefined|NaN|\{[a-z_]+\}/u);
  });

  it("draws a business holder's deals with a payment beside their total", () => {
    const out = draw("business");
    const paid = set.cases.find((c) => c.id === "business").inputs.card.outside_payment;
    expect(out).toContain("The holder declares itself a business.");
    expect(out).toContain(`The holder's deals with a payment: ${paid.of}. An outside record shows every payment settled: ${paid.settled_outside} of ${paid.of}. No outside record for at least one payment: ${paid.no_outside_record} of ${paid.of}. That does not mean a payment failed.`);
    expect(out).not.toMatch(/undefined|NaN|\{[a-z_]+\}/u);
  });
});

describe("an empty window on a business holder's card (actionstate#4461)", () => {
  const zero = (v) => (typeof v === "number" ? 0 : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, zero(x)])) : v);
  // The drawn model is edited, as the /6 card's tests do: the reader's checks are not what is under test.
  const loaded = load();
  const empty = () => {
    const card = set.cases.find((c) => c.id === "business").inputs.card;
    const model = JSON.parse(JSON.stringify(loaded.api.buildModelSync(contextOf({ ...SHELL, card }, { withDeals: false }))));
    expect(model.state).toBe("card");
    for (const [name, value] of Object.entries(model.card)) if (value && typeof value === "object" && !Array.isArray(value) && name !== "window") model.card[name] = zero(value);
    return model;
  };
  const page = (model) => renderAll(loaded, model);

  it("draws no line or row of 0 of 0", () => {
    const host = page(empty());
    expect(text(host)).toContain("No deal in this window counts on the card.");
    expect(text(host)).not.toMatch(/(^|[^0-9])0 of 0([^0-9]|$)/u);
    expect(host.L0.querySelectorAll("[data-sh-kind-line]")).toHaveLength(0);
  });

  it("with only returns, draws only the lines about returns", () => {
    const model = empty();
    model.card.returns = { ...model.card.returns, of: 1, buyer_only: 1 };
    const host = page(model);
    expect([...host.L0.querySelectorAll("[data-sh-kind-line]")].map((e) => e.getAttribute("data-sh-kind-line"))).toEqual(["returns", "returns-used-both", "returns-condition-differs"]);
    expect(text(host)).not.toMatch(/(^|[^0-9])0 of 0([^0-9]|$)/u);
  });
});

// The page holds no settlement check reports, so a business card whose entries name a settlement is not recounted.
describe("a business holder's card with its entries and no check reports", () => {
  const c = set.cases.find((x) => x.id === "business").inputs;

  it("says which thing is missing, and draws the seller lines", () => {
    const loaded = load();
    const input = { ...SHELL, card: c.card, deals: c.deals, as_of: c.as_of, policy: c.policy };
    const model = JSON.parse(JSON.stringify(loaded.api.buildModelSync(contextOf(input))));
    const out = text(renderAll(loaded, model));
    expect(out).toContain("but not the check results for the outside payment records, so the counts were not recounted: they are the holder's own statement.");
    expect(out).toContain("Disputes buyers raised on your sales and not answered: ");
    expect(out).toContain("Where your sales said disputes would go");
  });

  it("refuses the check reports as one string", () => {
    const { api } = load();
    expect(() => api.checkCard(clone(c.card), c.policy, c.as_of, c.deals, c.derivation, c.settlement_reports.join(""))).toThrow(/settlement_reports/u);
    expect(() => api.checkCard(clone(c.card), c.policy, c.as_of, c.deals, c.derivation, null)).toThrow(/settlement_reports/u);
  });
});

describe("the taken-in sentence on a card that counts by kind (actionstate#3792)", () => {
  const zero = (v) => (typeof v === "number" ? 0 : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, zero(x)])) : v);
  const marks = (names) => {
    const card = clone(set.cases.find((c) => c.id === "label-only").inputs.card);
    for (const side of names) card.disputes[side] = zero(card.disputes[side]);
    if (names.includes("received")) card.unanswered = zero(card.unanswered);
    if (names.includes("raised")) card.condition_claims = zero(card.condition_claims);
    const loaded = load();
    const model = JSON.parse(JSON.stringify(loaded.api.buildModelSync(contextOf({ ...SHELL, card }, { withDeals: false }))));
    const host = renderAll(loaded, model);
    return [host.L0, host.L1].flatMap((r) => [...r.querySelectorAll('[data-sh-kind-line="condition-claims"], [data-sh-kind-line="rulings"], [data-sh-kind-line="unanswered"], [data-dispute-side], [data-sh-disputes-taken-in-only]')]);
  };

  for (const [name, zeroed] of [["both sides", []], ["no received dispute", ["received"]], ["no dispute at all", ["raised", "received"]]]) {
    it(`stands once, after the last count: ${name}`, () => {
      const found = marks(zeroed);
      // With no dispute recorded the card draws no dispute count and nothing about counting them (actionstate#4184).
      if (zeroed.length === 2) return expect(found.length).toBe(0);
      expect(found.length).toBeGreaterThan(1);
      expect(found.filter((e) => e.hasAttribute("data-sh-disputes-taken-in-only")).length).toBe(1);
      expect(found.at(-1).hasAttribute("data-sh-disputes-taken-in-only")).toBe(true);
    });
  }
});
