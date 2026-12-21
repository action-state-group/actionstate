// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view reads a standard_history/6 card (capsule-viewer#1561): the shaped-input page and the TS presentation
// module both show the card's four counts by kind (returns, condition claims, deliveries, rows with no kind), each beside
// its total, as whole sentences in the viewer's own words (the holder or you, as Sherlock2 ruled for #1561), and refuse a /6 card that fails the card's own check (SH 15.3), which `verify` does not read.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { checkCard } from "../src/standard-history-card.js";
import { readerCardRegistered } from "../src/card-registered.js";
import { readerCardSignature } from "../src/card-signature.js";
import {
  buildHistoryViewModel,
  renderHistoryViewModel,
} from "../src/history-view-module.js";
import {
  buildHistoryView,
  HISTORY_VIEW_WORDING,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";
import {
  readerAnchorWitness,
  readerWitnessPolicy,
  setReaderWitnessPolicy,
} from "../src/reader-witnesses.js";
// @ts-expect-error a plain JS stand-in shared with the root js-tests
import { standInContext } from "../../js-tests/aacContext.js";

/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const CASES = readJson(join(ROOT, "vectors", "history-view", "cases.json"))
  .cases as Record<string, Json>;
const VECTOR = readJson(
  join(ROOT, "vectors", "standard-history-v0", "vectors-6.json"),
).cases.find((c: Json) => c.id === "counts-by-kind").inputs as Json;
const CARD = VECTOR.card as Json;
const words = HISTORY_VIEW_WORDING.entries as Record<string, string>;
const squash = (s: string | null | undefined): string =>
  (s ?? "").replace(/\s+/gu, " ").trim();

const g = globalThis as Record<string, any>;
let saved: unknown;
beforeAll(() => {
  saved = g.EvidenceGraph;
  g.EvidenceGraph = {
    registerPresentation: () => {},
    readerAnchorWitness,
    readerWitnessPolicy,
    setReaderWitnessPolicy,
    readerCardSignature,
    readerCardRegistered,
  };
});
afterAll(() => {
  g.EvidenceGraph = saved;
});
beforeEach(() => setReaderWitnessPolicy(null));

const of = (n: number, total: number): string => `${n} of ${total}`;
const LINES: Record<string, string> = {
  returns: `Returns recorded on things the holder bought: ${CARD.returns.of}. By both sides: ${of(CARD.returns.both, CARD.returns.of)}. Only by the holder: ${of(CARD.returns.buyer_only, CARD.returns.of)}. Only by the seller: ${of(CARD.returns.seller_only, CARD.returns.of)}.`,
  "returns-used-both": `Both sides recorded the returned item as used: ${of(CARD.returns.used_both, CARD.returns.of)} returns.`,
  "returns-condition-differs": `The two sides recorded different conditions: ${of(CARD.returns.condition_differs, CARD.returns.of)} returns.`,
  "condition-claims": `Disputes the holder raised: ${CARD.disputes.raised.of}. About an item's condition: ${of(CARD.condition_claims.of, CARD.disputes.raised.of)}. Of those, ruled against the holder: ${of(CARD.condition_claims.lost, CARD.condition_claims.of)}.`,
  deliveries: `Deliveries the holder owed as a seller: ${CARD.deliveries.of}. Confirmed by the buyer: ${of(CARD.deliveries.confirmed_by_buyer, CARD.deliveries.of)}. Stated only by the holder: ${of(CARD.deliveries.seller_only, CARD.deliveries.of)}. All others: ${of(CARD.deliveries.other, CARD.deliveries.of)}, such as not due yet, not met or disputed.`,
  "kind-not-stated": `Deal terms that don't say what they cover: ${of(CARD.kind_not_stated.count, CARD.kind_not_stated.of)}. The delivery and condition counts leave these out.`,
};

// A case's page with its card edited and the bundle's digest recomputed, as a builder would write it.
function edited(name: string, edit: (card: Json) => void): Json {
  const input = structuredClone(CASES[name]!);
  const doc = JSON.parse(input.machine.text);
  edit(doc.disclosures[doc.root].agent_input);
  input.machine.text = new TextDecoder().decode(jcs(doc));
  input.machine.verify.bundle_digest = sha256Hex(input.machine.text);
  return input;
}

// The module reads a verified bundle context: the sealed /6 bundle a real capsulectl cut (cut_fixtures.sh, cut-v6.json) and its
// recorded verify answer, with the vector's card as the root's disclosed agent_input and its block as the extension. For the
// unedited vector that is the sealed card itself; an edit is in memory, so the record is not re-sealed (the page's own checks
// are what run).
const DATA = join(ROOT, "tests", "testdata", "standard-history");
function moduleContext(
  withDeals: boolean,
  edit: (card: Json) => void = () => {},
  deals: Json[] = VECTOR.deals,
): Json {
  const name = withDeals ? "v6-counts-by-kind-own" : "v6-counts-by-kind-shared";
  const bundle = readJson(join(DATA, `${name}.bundle.json`));
  const verify = readJson(join(DATA, "verify", `${name}.json`));
  const block: Json = {
    policy: structuredClone(VECTOR.policy),
    as_of: structuredClone(VECTOR.as_of),
  };
  if (withDeals) block.deals = structuredClone(deals);
  bundle.extensions["x-standard-history/v0"] = block;
  const ctx = standInContext(bundle, { verify });
  const card = structuredClone(CARD);
  edit(card);
  const r = ctx.resolvedDisclosures.get(ctx.root);
  const resolved = new Map(ctx.resolvedDisclosures).set(ctx.root, {
    ...r,
    agent_input: { state: "disclosed", payload: card },
  });
  return { ...ctx, resolvedDisclosures: resolved };
}

async function modulePage(ctx: Json): Promise<string> {
  const model = await buildHistoryViewModel(ctx);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  document.body.replaceChildren(host.L0, host.L1, host.L2);
  renderHistoryViewModel(model, host);
  return [host.L0, host.L1, host.L2].map((r) => r.textContent).join("\n");
}

describe("the /6 words are the viewer's own sentences, with an own-page variant", () => {
  it("name the holder on the shared copy and you on the owner's page", () => {
    for (const k of ["returns", "condition_claims", "deliveries"]) {
      expect(words[`card.kind.${k}.shared`], k).toContain("the holder");
      expect(words[`card.kind.${k}.own`], k).toContain("you");
      expect(words[`card.kind.${k}.own`], k).not.toContain("the holder");
    }
    expect(words["card.kind.count"]).toBeUndefined();
  });
});

describe("a /6 card on the shaped-input page", () => {
  for (const name of ["card-theirs-v6"]) {
    it(`${name}: shows each tally beside its total, never a share`, () => {
      const div = document.createElement("div");
      expect(renderHistoryView(CASES[name]!, div)).toBe(true);
      for (const [key, text] of Object.entries(LINES))
        expect(
          squash(
            div.querySelector(`[data-history="kind-${key}"]`)?.textContent,
          ),
          key,
        ).toBe(text);
      expect(div.textContent).not.toMatch(/%|percent/iu);
      // /6 is /5 for the rest of the page: every deal in the window counted, shop purchases tallied.
      expect(div.querySelector('[data-history="shop-preauth"]')).not.toBeNull();
    });
  }

  it("marks each count with the card member it is read from", () => {
    const div = document.createElement("div");
    expect(renderHistoryView(CASES["card-theirs-v6"]!, div)).toBe(true);
    const ptrs = (key: string): string[] =>
      [
        ...div.querySelectorAll(
          `[data-history="kind-${key}"] [data-src="field"]`,
        ),
      ].map((m) => m.getAttribute("data-ptr") ?? "");
    const tail = (key: string): string[] =>
      ptrs(key).map((p) => p.replace(/^.*\/agent_input\//u, ""));
    expect(tail("returns")).toEqual([
      "returns/of",
      "returns/both",
      "returns/of",
      "returns/buyer_only",
      "returns/of",
      "returns/seller_only",
      "returns/of",
    ]);
    expect(tail("condition-claims")).toEqual([
      "disputes/raised/of",
      "condition_claims/of",
      "disputes/raised/of",
      "condition_claims/lost",
      "condition_claims/of",
    ]);
    expect(tail("kind-not-stated")).toEqual([
      "kind_not_stated/count",
      "kind_not_stated/of",
    ]);
  });

  it("draws the figures at 0 too, and still shows returns when no deal is counted", () => {
    const zero = edited("card-theirs-v6", (card) => {
      for (const k of ["deliveries", "condition_claims", "kind_not_stated"])
        for (const m of Object.keys(card[k])) card[k][m] = 0;
    });
    const div = document.createElement("div");
    expect(renderHistoryView(zero, div)).toBe(true);
    expect(
      squash(
        div.querySelector('[data-history="kind-deliveries"]')?.textContent,
      ),
    ).toContain(
      "Confirmed by the buyer: 0 of 0. Stated only by the holder: 0 of 0. All others: 0 of 0,",
    );
    expect(
      squash(div.querySelector('[data-history="kind-returns"]')?.textContent),
    ).toBe(LINES["returns"]);
  });

  it("draws the by-kind lines beside sample deals: they are the file's figures and samples are only labelled (#2422 H4)", () => {
    const input = structuredClone(CASES["card-theirs-v6"]!);
    input.sample = 3;
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(div.querySelector('[data-history^="kind-"]')).not.toBeNull();
  });

  it("a /5 or earlier card draws no by-kind line", () => {
    const div = document.createElement("div");
    expect(renderHistoryView(CASES["card-theirs"]!, div)).toBe(true);
    expect(div.querySelector('[data-history^="kind-"]')).toBeNull();
  });

  it("refuses a /6 card whose returns do not partition, through the card's own check", () => {
    const bad = edited("card-theirs-v6", (card) => {
      card.returns.both += 1;
    });
    const built = buildHistoryView(bad);
    expect(built.ok).toBe(false);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.machine.text: its standard_history/6 card does not pass the card's own check",
    ]);
    const div = document.createElement("div");
    expect(renderHistoryView(bad, div)).toBe(false);
    expect(div.querySelector('[data-history^="kind-"]')).toBeNull();
  });

  it("the page's card is the sealed bundle's, with capsulectl's own digest, and an edited card under that digest is refused", () => {
    const input = structuredClone(CASES["card-theirs-v6"]!);
    const sealed = readJson(join(DATA, "v6-counts-by-kind-shared.bundle.json"));
    expect(JSON.parse(input.machine.text)).toEqual(sealed);
    expect(input.machine.verify.bundle_digest).toBe(
      readJson(join(DATA, "verify", "v6-counts-by-kind-shared.json"))
        .bundle_digest,
    );
    expect(sha256Hex(input.machine.text)).toBe(
      input.machine.verify.bundle_digest,
    );
    expect(buildHistoryView(input).ok).toBe(true);
    const doc = JSON.parse(input.machine.text);
    doc.disclosures[doc.root].agent_input.returns.both += 1;
    input.machine.text = new TextDecoder().decode(jcs(doc));
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
    // The digest is what refuses it: the same edit under a recomputed digest is refused for the card's own check instead.
    expect(built.ok ? [] : built.reasons).toContain(
      "input.machine.text: is not the bundle capsulectl verify answered for (its SHA-256 is not the bundle_digest)",
    );
  });

  it("refuses a card with a tally missing", () => {
    const bad = edited("card-theirs-v6", (card) => {
      delete card.kind_not_stated;
    });
    expect(buildHistoryView(bad).ok).toBe(false);
  });
});

describe("a /6 card on the TS presentation module", () => {
  it("the shared copy shows the same lines", async () => {
    const text = squash(await modulePage(moduleContext(false)));
    for (const line of Object.values(LINES)) expect(text).toContain(line);
  });

  it("the holder's own copy, with its deal entries, shows them too", async () => {
    const text = squash(await modulePage(moduleContext(true)));
    // The owner's page says "you" where the shared copy says "the holder".
    for (const line of Object.values(LINES))
      expect(text).toContain(line.replaceAll("the holder", "you"));
  });

  it("refuses the /6 card whose returns do not partition, drawing no counts", async () => {
    const ctx = moduleContext(false, (card) => {
      card.returns.both += 1;
    });
    const model = await buildHistoryViewModel(ctx);
    expect(model.state).toBe("refused");
    expect((model as Json).fails).toContain("denominator");
    expect(await modulePage(ctx)).not.toContain("Returns recorded on things");
  });
});

// A card whose every deal was agreed before the window, with returns recorded inside it (SH 15.3: a return counts by its
// own time): every tally is 0 but `returns`, which the vector's own deals give. Built here from the vector's deals.
function returnsOnlyInputs(): { card: Json; deals: Json[] } {
  const deals: Json[] = structuredClone(VECTOR.deals).filter(
    (d: Json) => d.role === "bought",
  );
  for (const d of deals) d.agreed_at = "2025-01-01T00:00:00Z";
  const start = "2026-07-28T12:00:00Z";
  const end = VECTOR.as_of.anchor_time as string;
  const card = structuredClone(CARD);
  const zero = (v: any): any =>
    typeof v === "number"
      ? 0
      : Array.isArray(v)
        ? v.map(zero)
        : v !== null && typeof v === "object"
          ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, zero(x)]))
          : v;
  for (const k of [
    "in_window",
    "class_missing",
    "outcomes",
    "roles",
    "happened",
    "remedied",
    "not_honoured",
    "local_times",
    "shop_preauth",
    "unpriced",
    "disputes",
    "condition_claims",
    "deliveries",
    "kind_not_stated",
  ])
    card[k] = zero(card[k]);
  card.bands = [];
  const t = {
    of: 0,
    both: 0,
    buyer_only: 0,
    seller_only: 0,
    used_both: 0,
    condition_differs: 0,
  } as Json;
  for (const d of deals)
    for (const x of d.returns) {
      if (x.at !== null && (x.at < start || x.at > end)) continue;
      t.of += 1;
      if (x.recorded_by === "both") {
        t.both += 1;
        if (x.condition === "used") t.used_both += 1;
        if (x.condition === "differs") t.condition_differs += 1;
      } else t[`${x.recorded_by}_only`] += 1;
    }
  card.returns = t;
  return { card, deals };
}

describe("the /6 card at the edges", () => {
  const check = (card: Json, deals: Json[] | null = VECTOR.deals) =>
    checkCard(card, VECTOR.policy, VECTOR.as_of, deals, "standard_history/6");

  it("a window of returns and no counted deal is a standard card, and the page shows the returns", async () => {
    const { card, deals } = returnsOnlyInputs();
    expect(card.returns.of).toBeGreaterThan(0);
    expect(card.in_window.counted).toBe(0);
    const p = check(card, deals);
    expect(Object.values(p)).toEqual(Array(6).fill("PASS"));
    const text = squash(
      await modulePage(
        moduleContext(true, (c) => Object.assign(c, card), deals),
      ),
    );
    expect(text).toContain(
      `Both sides recorded the returned item as used: ${card.returns.used_both} of ${card.returns.of} returns.`,
    );
  });

  it("a card without disputes.raised.of fails the denominator, and does not throw", () => {
    const card = structuredClone(CARD);
    delete card.disputes.raised.of;
    expect(check(card).denominator).toBe("FAIL");
  });
});
