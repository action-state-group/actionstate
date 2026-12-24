// standard_history/5 (agent-action-capsule spec/standard-history-v0.md section 14, go/v0.26.0) in the History card
// module, src/capsule_viewer/static/standard_history_card.js (capsule-viewer#372).
//
// (1) The check is AAC's: every vector of vectors-5.json (a byte copy of vectors/standard-history-v0/vectors-5.json at
//     agent-action-capsule go/v0.26.0) gives the six properties and the standard verdict it expects.
// (2) A /5 card in the page: a shop purchase paid up front is counted, the card says how many counted deals were one
//     (`shop_preauth`), and nothing says a deal was not counted; the words are the ruled ones (Sherlock2, #372).
// (3) A /5 card with `in_window.not_counted` missing or nonzero fails; a token the page does not know is not drawn.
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
const VECTORS_BYTES = readFileSync(join(DATA, "aac", "vectors-5.json"));
const VECTORS = JSON.parse(VECTORS_BYTES.toString("utf8"));
const EXT = "x-standard-history/v0";
const clone = (v) => JSON.parse(JSON.stringify(v));
const BASE = "person-own";

function load() {
  const dom = new JSDOM("<!DOCTYPE html><html><head></head><body></body></html>", { runScripts: "outside-only" });
  const registered = [];
  dom.window.EvidenceGraph = { registerPresentation: (m) => registered.push(m) };
  dom.window.eval(SCRIPT);
  return { window: dom.window, document: dom.window.document, registered, api: dom.window.CapsuleViewerStandardHistory };
}

// The base bundle's context with the vector's card as the root's disclosed agent_input and the block the vector gives:
// an in-memory edit of the committed bundle's card, so the record is not re-sealed (the page's own checks are what run).
function contextOf(input, { withDeals = true, editBlock = () => {}, editCard = () => {} } = {}) {
  const bundle = JSON.parse(readFileSync(join(DATA, `${BASE}.bundle.json`), "utf8"));
  const verify = JSON.parse(readFileSync(join(DATA, "verify", `${BASE}.json`), "utf8"));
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

describe("the check is AAC's reference check_card under standard_history/5", () => {
  it("is the byte copy of AAC go/v0.26.0 vectors", () => {
    expect(createHash("sha256").update(VECTORS_BYTES).digest("hex")).toBe("1046f4b2deb3a91baa0f76bf378b537e5b2e56aeece66c0843bf669c5db60e79");
    expect(VECTORS.cases).toHaveLength(11);
  });
  const { api } = load();
  for (const c of VECTORS.cases) {
    it(`${c.id}: ${c.expected.fails.length ? "fails " + c.expected.fails.join(", ") : "a standard card"}`, () => {
      const i = c.inputs;
      const props = { ...api.checkCard(clone(i.card), i.policy, i.as_of, i.deals, i.derivation) };
      expect(props).toEqual(c.expected.properties);
      expect(Object.keys(props)).toEqual(VECTORS.properties);
      expect(api.isStandard(props)).toBe(c.expected.standard);
    });
  }
});

describe("the /5 card form", () => {
  const { api } = load();
  const good = VECTORS.cases.find((c) => c.id === "shop-purchases-counted").inputs;
  const check = (card, deals = good.deals) => ({ ...api.checkCard(card, good.policy, good.as_of, deals, "standard_history/5") });

  it("fails card_form when in_window.not_counted is missing, and denominator when it is above 0", () => {
    const missing = clone(good.card);
    delete missing.in_window.not_counted;
    expect(check(missing).card_form).toBe("FAIL");
    const nonzero = clone(good.card);
    nonzero.in_window.not_counted = 1;
    nonzero.in_window.counted = 15;
    const p = check(nonzero);
    expect(p.card_form).toBe("PASS");
    expect(p.denominator).toBe("FAIL");
  });
  it("needs the top-level shop_preauth member, and refuses a not_counted tally", () => {
    const without = clone(good.card);
    delete without.shop_preauth;
    expect(check(without).card_form).toBe("FAIL");
    const extra = clone(good.card);
    extra.not_counted = { of: 0, shop_preauth: 0, no_witness_time: 0 };
    expect(check(extra).card_form).toBe("FAIL");
  });
  it("a /5 entry has the members of a /4 entry, no left_out", () => {
    const deals = clone(good.deals);
    deals[0].left_out = "no_witness_time";
    expect(() => check(clone(good.card), deals)).toThrow(/entry does not have/);
  });
  it("a token the page does not know is not a standard card, and /5 is read under its own token only", () => {
    expect(() => api.checkCard(clone(good.card), good.policy, good.as_of, good.deals, "standard_history/10")).toThrow(/not a standard_history token/);
    const asFour = { ...api.checkCard(clone(good.card), good.policy, good.as_of, good.deals, "standard_history/4") };
    expect(asFour.card_form).toBe("FAIL");
  });
});

describe("a /5 card in the page", () => {
  const l = load();
  const first = VECTORS.cases.find((c) => c.id === "shop-purchases-counted").inputs;
  const modelOf = (ctx) => JSON.parse(JSON.stringify(l.api.buildModelSync(ctx)));

  // A total of one deal reads as one deal, each line by its own denominator (#1380).
  it("says every line of a one-deal card in the singular, at zero and at one", () => {
    for (const n of [0, 1]) {
      const m = modelOf(contextOf(first));
      const one = (extra) => ({ ...extra, of: 1 });
      m.card.in_window.of = 1;
      m.card.outcomes = one({ held: 1 - n, did_not_hold: n, undecided: 0 });
      m.card.shop_preauth = one({ count: n });
      m.card.local_times = one({ count: n });
      m.card.remedied = one({ count: n });
      m.card.not_honoured = one({ count: n });
      m.card.class_missing = one({ count: 1 });
      m.card.happened = one({ stamped_by_both: 1, receipt_only: 0, no_record: 0 });
      const host = renderAll(l, m);
      const all = text(host);
      expect(host.L0.querySelector("[data-sh-not-counted-line]").textContent).toBe("The one deal in the window is counted.");
      expect(host.L0.textContent).toContain(`${1 - n} of 1 deal in the window went as agreed.`);
      expect(host.L0.querySelector("[data-sh-shop-preauth]").textContent).toBe(`Shop purchases paid up front: ${n} of 1 counted deal. That is how the holder's records say the deal was paid; nobody else checked it.`);
      expect(all).toContain(`or with no time from a witness at all: ${n} of 1 counted deal. A deal like that`);
      expect(all).toContain("Kind of other party not stated: 1 of 1 counted deal. A deal that doesn't say is still counted.");
      expect(all).toContain("stamped: 1 of 1 deal · your agent’s receipt checks whether the other side’s record points at yours");
      if (n === 1) {
        expect(all).toContain("Put right: 1 of 1 deal that didn't go as agreed.");
        expect(all).toContain("Ruling not honoured: 1 of 1 deal that didn't go as agreed.");
      }
      expect(all).not.toMatch(/\b1 (counted )?deals\b/);
    }
  });

  it("counts every deal, says how many were shop purchases paid up front, and says nothing was not counted", () => {
    const m = modelOf(contextOf(first));
    expect(m.state).toBe("card");
    expect(m.entriesMatch).toBe(true);
    const host = renderAll(l, m);
    const c = first.card;
    expect(host.L0.textContent).toContain("deals in the window went as agreed.");
    expect(host.L0.textContent).not.toContain("had to come through");
    expect(host.L1.textContent).toContain("What counts: every deal in the window, shop purchases paid up front included.");
    expect(host.L1.textContent).not.toContain("pay afterwards");
    expect(host.L0.querySelector("[data-sh-not-counted-line]").textContent).toBe(`All ${c.in_window.of} deals in the window are counted.`);
    expect(host.L1.querySelector("[data-sh-counted]").textContent).toBe(`Every deal in the window is counted: ${c.in_window.of} of ${c.in_window.of}.`);
    expect(host.L0.querySelector("[data-sh-shop-preauth]").textContent).toBe(
      `Shop purchases paid up front: ${c.shop_preauth.count} of ${c.shop_preauth.of} counted deals. That is how the holder's records say each deal was paid; nobody else checked it.`,
    );
    expect(c.shop_preauth.count).toBeGreaterThan(0);
    expect(host.L1.querySelector("[data-sh-not-counted]")).toBeNull();
    expect(host.L1.querySelector("[data-sh-not-counted-reasons]")).toBeNull();
    expect(text(host)).not.toMatch(/not counted|are not counted|left out|takes no doing/);
    expect(host.L0.querySelector("[data-sh-local-times]").textContent).toContain("no time from a witness at all");
  });
  it("the not-prove line drops the shop clause, with the month variant when the block has no as_of", () => {
    const host = renderAll(l, modelOf(contextOf(first)));
    expect(host.L1.textContent).toContain("It is the window the holder's policy sets, and before ");
    expect(host.L1.textContent).not.toContain("shop purchases are not counted");
    const noAsOf = renderAll(l, modelOf(contextOf(first, { editBlock: (b) => { delete b.as_of; } })));
    expect(noAsOf.L1.textContent).toContain("and before some day in");
    expect(noAsOf.L1.textContent).not.toContain("shop purchases are not counted");
  });
  it("a shared /5 card (no deal entries) draws the same words", () => {
    const shared = modelOf(contextOf(first, { withDeals: false }));
    expect(shared.state).toBe("card");
    const host = renderAll(l, shared);
    expect(host.L0.querySelector("[data-sh-shop-preauth]").textContent).toContain("Shop purchases paid up front: ");
    expect(host.L1.querySelector("[data-sh-counted]")).not.toBeNull();
  });
  it("a card whose in_window.not_counted is above 0 is refused: none of its counts is drawn", () => {
    const m = modelOf(contextOf(first, { editCard: (c) => { c.in_window.not_counted = 2; c.in_window.counted = 14; } }));
    expect(m.state).toBe("refused");
    expect(m.fails).toContain("denominator");
  });
  it("a /10 card is not drawn as a card", () => {
    const m = modelOf(contextOf(first, { editCard: (c) => { c.derivation = "standard_history/10"; } }));
    expect(m.state).toBe("unknown_version");
  });
});
