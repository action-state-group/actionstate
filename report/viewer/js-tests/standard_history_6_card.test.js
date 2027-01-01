// standard_history/6 (evidencebook spec/standard-history-v0.md section 15, PR 1919) in the History card module,
// src/capsule_viewer/static/standard_history_card.js (capsule-viewer#1561).
//
// (1) The check is evidencebook's: every case of vectors-6.json (a byte copy at vectors/standard-history-v0/) gives the
//     six properties and the standard verdict it expects.
// (2) A /6 card in the page: the four tallies (returns, condition claims, deliveries, rows with no kind) are drawn each
//     beside its total, as whole sentences in the viewer's own words ("you" on the owner's copy), none as a share.
// (3) A /6 card with a tally missing or not partitioned fails; a /5 card is not read under /6.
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
const VECTORS_BYTES = readFileSync(join(ROOT, "vectors", "standard-history-v0", "vectors-6.json"));
const VECTORS = JSON.parse(VECTORS_BYTES.toString("utf8"));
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

describe("the check is evidencebook's reference check_card under standard_history/6", () => {
  it("is the byte copy of evidencebook's vectors-6.json", () => {
    expect(createHash("sha256").update(VECTORS_BYTES).digest("hex")).toBe("d7b92f13a60853f1dcd3b6cf3b3e8ebbe686c00fbf1023b0ac6a6a4e6831143d");
    expect(VECTORS.cases).toHaveLength(18);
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

describe("the /6 card form", () => {
  const { api } = load();
  const good = VECTORS.cases.find((c) => c.id === "counts-by-kind").inputs;
  const check = (card, deals = good.deals) => ({ ...api.checkCard(card, good.policy, good.as_of, deals, "standard_history/6") });

  it("is a standard card as the vector gives it", () => {
    expect(api.isStandard(check(clone(good.card)))).toBe(true);
  });
  it("needs each of the four tallies, and refuses a member /6 does not have", () => {
    for (const name of ["returns", "condition_claims", "deliveries", "kind_not_stated"]) {
      const without = clone(good.card);
      delete without[name];
      expect(check(without).card_form, name).toBe("FAIL");
    }
    const extra = clone(good.card);
    extra.refunds = { of: 0, count: 0 };
    expect(check(extra).card_form).toBe("FAIL");
  });
  it("fails denominator when the returns do not partition, or a lost claim is above the claims", () => {
    const parts = clone(good.card);
    parts.returns.both += 1;
    expect(check(parts).denominator).toBe("FAIL");
    const lost = clone(good.card);
    lost.condition_claims.lost = lost.condition_claims.of + 1;
    expect(check(lost).denominator).toBe("FAIL");
  });
  it("a /6 entry carries returns, and a row its kind and stated_by", () => {
    const noReturns = clone(good.deals);
    delete noReturns[0].returns;
    expect(() => check(clone(good.card), noReturns)).toThrow(/returns is not an array/);
    const noKind = clone(good.deals);
    delete noKind[0].rows[0].kind;
    expect(() => check(clone(good.card), noKind)).toThrow(/row kind or stated_by/);
  });
  it("is read under its own token only", () => {
    const asFive = { ...api.checkCard(clone(good.card), good.policy, good.as_of, good.deals.map((d) => { const e = clone(d); delete e.returns; e.rows.forEach((r) => { delete r.kind; delete r.stated_by; }); e.disputes.forEach((x) => { delete x.row_kind; }); return e; }), "standard_history/5") };
    expect(asFive.card_form).toBe("FAIL");
  });
});

describe("a /6 card in the page", () => {
  const l = load();
  const first = VECTORS.cases.find((c) => c.id === "counts-by-kind").inputs;
  it("the sealed bundle is the vector: a real capsulectl VALID bundle holding its card, and the block with or without its deals", () => {
    for (const [key, withDeals] of [["own", true], ["shared", false]]) {
      const name = SEALED[key];
      const bundle = JSON.parse(readFileSync(join(DATA, `${name}.bundle.json`), "utf8"));
      expect(JSON.parse(readFileSync(join(DATA, "verify", `${name}.json`), "utf8")).verdict).toBe("VALID");
      expect(bundle.disclosures[bundle.root].agent_input).toEqual(first.card);
      const block = { policy: first.policy, as_of: first.as_of, ...(withDeals ? { deals: first.deals } : {}) };
      expect(bundle.extensions[EXT]).toEqual(block);
    }
  });
  const modelOf = (ctx) => JSON.parse(JSON.stringify(l.api.buildModelSync(ctx)));
  const line = (host, name) => host.L0.querySelector(`[data-sh-kind-line="${name}"]`).textContent;

  it("draws each tally beside its total, in whole sentences, and no share", () => {
    const m = modelOf(contextOf(first));
    expect(m.state).toBe("card");
    expect(m.entriesMatch).toBe(true);
    const host = renderAll(l, m);
    const c = first.card;
    const of = (n, t) => `${n} of ${t}`;
    expect(line(host, "returns")).toBe(`Returns recorded on things you bought: ${c.returns.of}. By both sides: ${of(c.returns.both, c.returns.of)}. Only by you: ${of(c.returns.buyer_only, c.returns.of)}. Only by the seller: ${of(c.returns.seller_only, c.returns.of)}.`);
    expect(line(host, "returns-used-both")).toBe(`Both sides recorded the returned item as used: ${of(c.returns.used_both, c.returns.of)} returns.`);
    expect(line(host, "returns-condition-differs")).toBe(`The two sides recorded different conditions: ${of(c.returns.condition_differs, c.returns.of)} returns.`);
    expect(line(host, "condition-claims")).toBe(`Disputes you raised: ${c.disputes.raised.of}. About an item's condition: ${of(c.condition_claims.of, c.disputes.raised.of)}. Of those, ruled against you: ${of(c.condition_claims.lost, c.condition_claims.of)}.`);
    expect(line(host, "deliveries")).toBe(`Deliveries you owed as a seller: ${c.deliveries.of}. Confirmed by the buyer: ${of(c.deliveries.confirmed_by_buyer, c.deliveries.of)}. Stated only by you: ${of(c.deliveries.seller_only, c.deliveries.of)}. All others: ${of(c.deliveries.other, c.deliveries.of)}, such as not due yet, not met or disputed.`);
    expect(line(host, "kind-not-stated")).toBe(`Deal terms that don't say what they cover: ${of(c.kind_not_stated.count, c.kind_not_stated.of)}. The delivery and condition counts leave these out.`);
    expect(text(host)).not.toMatch(/%|percent/i);
    // /6 is /5 for the rest of the page: every deal counted, shop purchases tallied, nothing "not counted".
    expect(host.L0.querySelector("[data-sh-shop-preauth]")).not.toBeNull();
    expect(host.L1.querySelector("[data-sh-counted]")).not.toBeNull();
  });
  it("a /5 card draws none of the by-kind lines", () => {
    const five = JSON.parse(readFileSync(join(DATA, "aac", "vectors-5.json"), "utf8")).cases.find((c) => c.id === "shop-purchases-counted").inputs;
    const host = renderAll(l, modelOf(contextOf(five)));
    expect(host.L0.querySelector("[data-sh-kind-line]")).toBeNull();
  });
  it("a shared /6 card (no deal entries) draws the same lines", () => {
    const shared = modelOf(contextOf(first, { withDeals: false }));
    expect(shared.state).toBe("card");
    const host = renderAll(l, shared);
    expect(host.L0.querySelectorAll("[data-sh-kind-line]")).toHaveLength(6);
  });
  it("a window with returns and no counted deal still shows its returns", () => {
    // SH 15.3: a return counts by its own time, so a deal agreed before the window can leave the window with no counted deal.
    const m = modelOf(contextOf(first));
    m.card.in_window = { of: 0, counted: 0, not_counted: 0 };
    for (const tally of [m.card.deliveries, m.card.kind_not_stated, m.card.condition_claims]) tally.of = 0;
    m.card.disputes.raised.of = 0;
    const host = renderAll(l, m);
    expect(line(host, "returns")).toContain(`${first.card.returns.both} of ${first.card.returns.of}`);
    // Only the three lines about returns: no other line has anything to count (actionstate#4461).
    expect([...host.L0.querySelectorAll("[data-sh-kind-line]")].map((e) => e.getAttribute("data-sh-kind-line"))).toEqual(["returns", "returns-used-both", "returns-condition-differs"]);
  });
  it("a window with no deal says so once, with no line or section of 0 of 0", () => {
    // actionstate#4461
    const m = modelOf(contextOf(first));
    const c = m.card;
    c.in_window = { of: 0, counted: 0, not_counted: 0 };
    c.outcomes = { of: 0, held: 0, did_not_hold: 0, undecided: 0 };
    c.returns.of = 0;
    for (const tally of [c.deliveries, c.kind_not_stated, c.condition_claims]) tally.of = 0;
    for (const side of ["raised", "received"]) c.disputes[side].of = 0;
    const host = renderAll(l, m);
    expect(host.L0.querySelector('[data-sh-total="none"]').textContent).toBe("No deal in this window counts on the card.");
    for (const name of ["not-counted-line", "shop-preauth", "local-times", "kind-line", "counted", "not-counted"]) {
      expect(host.L0.querySelector(`[data-sh-${name}]`) ?? host.L1.querySelector(`[data-sh-${name}]`), name).toBeNull();
    }
    for (const name of ["roles", "happened"]) expect(host.L1.querySelector(`[data-sh-section="${name}"]`), name).toBeNull();
  });
  it("a window whose deals are all left out says so, with nothing counted over none", () => {
    // actionstate#4461
    const m = modelOf(contextOf(first));
    m.card.in_window = { of: 1, counted: 0, not_counted: 1 };
    const host = renderAll(l, m);
    expect(host.L0.querySelector("[data-sh-not-counted-line]")).not.toBeNull();
    for (const name of ["shop-preauth", "local-times"]) expect(host.L0.querySelector(`[data-sh-${name}]`), name).toBeNull();
    for (const name of ["roles", "happened"]) expect(host.L1.querySelector(`[data-sh-section="${name}"]`), name).toBeNull();
  });
  it("adds the two sides' open disputes exactly", () => {
    const m = modelOf(contextOf(first));
    m.card.disputes.raised.by_outcome.open = 9007199254740991;
    m.card.disputes.received.by_outcome.open = 2;
    m.card.disputes.raised.of = 1;
    const host = renderAll(l, m);
    expect(host.L0.querySelector("[data-sh-open-disputes]").textContent).toContain("9007199254740993");
  });
  it("where no dispute is recorded, no line counts disputes beside the section that says so", () => {
    const m = modelOf(contextOf(first));
    for (const side of ["raised", "received"]) m.card.disputes[side].of = 0;
    const host = renderAll(l, m);
    expect(text(host)).toContain("This card does not record disputes yet");
    for (const name of ["condition-claims", "rulings", "claim-final", "unanswered"]) expect(host.L0.querySelector(`[data-sh-kind-line="${name}"]`), name).toBeNull();
    expect(host.L0.querySelectorAll("[data-sh-kind-line]")).toHaveLength(5);
    expect(text(host)).not.toMatch(/Disputes you raised/);
  });
  it("says how many disputes are open only where the card records disputes, and explains an unsettled count", () => {
    const at = (raised, received, undecided = 1) => {
      const m = modelOf(contextOf(first));
      for (const [side, open] of [["raised", raised], ["received", received]]) {
        m.card.disputes[side].by_outcome.open = open ?? 0;
        if (open === null) m.card.disputes[side].of = 0;
      }
      m.card.outcomes.undecided = undecided;
      return renderAll(l, m).L0;
    };
    const open = (host) => host.querySelector("[data-sh-open-disputes]")?.textContent ?? null;
    expect(open(at(0, 0))).toBe("This card records no open dispute.");
    expect(open(at(1, 0))).toBe("This card records 1 open dispute.");
    expect(open(at(1, 1))).toBe("This card records 2 open disputes.");
    expect(open(at(null, null))).toBeNull();
    const legend = (host) => host.querySelector("[data-sh-undecided-legend]");
    expect(legend(at(0, 0, 1)).textContent).toMatch(/^Not settled yet means one of these: /);
    expect(legend(at(0, 0, 0))).toBeNull();
    expect(at(0, 0, 1).querySelector('strong[data-outcome="undecided"]').textContent).toBe("1 is not settled yet.");
  });
  it("names the level beside the heading only where no note below says it", () => {
    const meta = (withDeals) => renderAll(l, modelOf(contextOf(first, { withDeals }))).L0.querySelector("[data-sh-title] .cv-sh__meta");
    expect(meta(true)).toBeNull();
    expect(meta(false).textContent).toMatch(/^Standard · /);
  });
  it("a card without disputes.raised.of fails the denominator, and does not throw", () => {
    const card = clone(first.card);
    delete card.disputes.raised.of;
    expect(l.api.checkCard(card, first.policy, first.as_of, first.deals, "standard_history/6").denominator).toBe("FAIL");
  });
  it("a window of returns and no counted deal is a standard card, and shows its returns", () => {
    const deals = clone(first.deals).filter((d) => d.role === "bought");
    for (const d of deals) d.agreed_at = "2025-01-01T00:00:00Z";
    const start = "2026-07-28T12:00:00Z", end = first.as_of.anchor_time;
    const zero = (v) => (typeof v === "number" ? 0 : Array.isArray(v) ? v.map(zero) : v !== null && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, zero(x)])) : v);
    const card = clone(first.card);
    for (const k of ["in_window", "class_missing", "outcomes", "roles", "happened", "remedied", "not_honoured", "local_times", "shop_preauth", "unpriced", "disputes", "condition_claims", "deliveries", "kind_not_stated"]) card[k] = zero(card[k]);
    card.bands = [];
    const t = { of: 0, both: 0, buyer_only: 0, seller_only: 0, used_both: 0, condition_differs: 0 };
    for (const d of deals) for (const x of d.returns) {
      if (x.at !== null && (x.at < start || x.at > end)) continue;
      t.of += 1;
      if (x.recorded_by === "both") { t.both += 1; if (x.condition === "used") t.used_both += 1; if (x.condition === "differs") t.condition_differs += 1; } else t[x.recorded_by + "_only"] += 1;
    }
    card.returns = t;
    expect(t.of).toBeGreaterThan(0);
    const props = { ...l.api.checkCard(clone(card), first.policy, first.as_of, deals, "standard_history/6") };
    expect(Object.values(props)).toEqual(Array(6).fill("PASS"));
    const m = modelOf(contextOf({ ...first, deals }, { editCard: (c) => { Object.assign(c, card); } }));
    expect(m.state).toBe("card");
    expect(line(renderAll(l, m), "returns")).toContain(`${t.both} of ${t.of}`);
  });
  it("a card with returns that do not partition is refused: none of its counts is drawn", () => {
    const m = modelOf(contextOf(first, { editCard: (c) => { c.returns.both += 1; } }));
    expect(m.state).toBe("refused");
    expect(m.fails).toContain("denominator");
  });
  it("a /10 card is not drawn as a card", () => {
    const m = modelOf(contextOf(first, { editCard: (c) => { c.derivation = "standard_history/10"; } }));
    expect(m.state).toBe("unknown_version");
  });
});
