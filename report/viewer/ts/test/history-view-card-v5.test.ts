// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view reads a standard_history/5 card (capsule-viewer#1063): the shaped-input page and the TS presentation
// module both show the card's `shop_preauth` count of its counted deals beside the outcomes, in the words Sherlock2
// ruled for /5 (ops ed8b6bbf), and refuse a /5 card that fails the card's own check (SH 14: `in_window.not_counted` is
// 0), which `verify` does not read.
import { readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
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
import { standardPage } from "./history-view-card-disputes-input.js";
// @ts-expect-error a plain JS stand-in shared with the root js-tests
import { standInContext } from "../../js-tests/aacContext.js";

/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const DATA = join(ROOT, "tests", "testdata", "standard-history");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const words = HISTORY_VIEW_WORDING.entries as Record<string, string>;
const V5 = (n: number, of: number, own = false): string =>
  `${n} of ${of} counted ${of === 1 ? "deal was a shop purchase" : "deals were shop purchases"} paid up front. ${of === 1 ? "That count is from how" : "That is how"} ${own ? "your" : "the holder's"} records say ${of === 1 ? "the deal" : "each deal"} was paid; nobody else checked it.`;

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

const context = (name: string): Json =>
  standInContext(readJson(join(DATA, `${name}.bundle.json`)), {
    verify: readJson(join(DATA, "verify", `${name}.json`)),
  });

async function modulePage(name: string): Promise<string> {
  const model = await buildHistoryViewModel(context(name));
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  document.body.replaceChildren(host.L0, host.L1, host.L2);
  renderHistoryViewModel(model, host);
  return [host.L0, host.L1, host.L2].map((r) => r.textContent).join("\n");
}

// A holder's own card (`-own`) is drawn as the holder's: the vectors' own frame around the bundle's text and answer.
const ownFrame = (
  readJson(join(ROOT, "vectors", "history-view", "cases.json")) as Json
).cases["card-yours-empty"];
const pageInput = (name: string): Json => {
  const shared = standardPage(name);
  if (!name.endsWith("-own")) return shared;
  const { machine: _m, ...frame } = ownFrame;
  return { ...frame, machine: shared["machine"] };
};

function shapedPage(name: string): HTMLElement {
  const div = document.createElement("div");
  expect(renderHistoryView(pageInput(name), div)).toBe(true);
  return div;
}
const squash = (s: string | null | undefined): string =>
  (s ?? "").replace(/\s+/gu, " ").trim();

describe("the /5 words are the ruled ones", () => {
  it("say the module's shop sentence, the window headline and the row mark", () => {
    expect(words["card.shop_preauth.v5"]).toBe(
      "{n} of {of} counted deals were shop purchases paid up front. That is how the holder's records say each deal was paid; nobody else checked it.",
    );
    expect(words["card.counts.v5.one"]).toBe("1 deal in the window");
    expect(words["card.counts.v5.other"]).toBe("{n} deals in the window");
    expect(words["card.counts.none.v5"]).toBe("No deals in the window.");
    expect(words["card.shop_preauth.v5.own"]).toBe(
      "{n} of {of} counted deals were shop purchases paid up front. That is how your records say each deal was paid; nobody else checked it.",
    );
    expect(words["card.row.not_counted.v5"]).toBe(
      "Not counted: outside the window.",
    );
    expect(words["card.row.not_counted"]).toBe("Not counted.");
  });
});

describe("a /5 card on the shaped-input page", () => {
  for (const name of ["v5-shop-counted-shared", "deal-store-v5-own"]) {
    it(`${name}: shows shop_preauth count and of beside the outcomes`, () => {
      const bundle = readJson(join(DATA, `${name}.bundle.json`));
      const card = bundle.disclosures[bundle.root].agent_input;
      const p = shapedPage(name);
      const line = p.querySelector('[data-history="shop-preauth"]');
      expect(squash(line?.textContent)).toBe(
        V5(
          card.shop_preauth.count,
          card.shop_preauth.of,
          name.endsWith("-own"),
        ),
      );
      expect(
        squash(p.querySelector('[data-history="top-line"]')?.textContent),
      ).toContain(
        `${card.outcomes.of} ${card.outcomes.of === 1 ? "deal" : "deals"} in the window`,
      );
    });
  }

  it("shows the figure at 0 too", () => {
    const input: Json = standardPage("v5-shop-counted-shared");
    const doc = JSON.parse(input["machine"]["text"]);
    const card = doc.disclosures[doc.root].agent_input;
    // 0 of 16: nothing was a shop purchase (class_missing may still hold the deals it could not place).
    card.shop_preauth.count = 0;
    input["machine"]["text"] = new TextDecoder().decode(jcs(doc));
    input["machine"]["verify"]["bundle_digest"] = sha256Hex(
      input["machine"]["text"],
    );
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(
      squash(div.querySelector('[data-history="shop-preauth"]')?.textContent),
    ).toBe(V5(0, 16));
  });

  it("marks only the deal outside the window, in the /5 words", () => {
    // v5-shop-counted-own lists 17 deals, one agreed before its 3-month window opens; the shop purchases inside count.
    const p = shapedPage("v5-shop-counted-own");
    const marks = [...p.querySelectorAll('[data-history="not-counted"]')];
    expect(marks.map((m) => squash(m.textContent))).toEqual([
      "Not counted: outside the window.",
    ]);
    // It sits in the row of the deal agreed 2026-06-01, before the window opens, not in a shop purchase's row.
    const row = marks[0]!.closest('[data-history="row"]')!;
    expect(
      [...row.querySelectorAll("time")].map((t) => t.getAttribute("datetime")),
    ).toContain("2026-06-01T10:00:00.000Z");
    expect(p.querySelectorAll('[data-history="row"]')).toHaveLength(17);
  });

  it("hides the figure beside sample deals, split out or not", () => {
    const split: Json = standardPage("v5-shop-counted-shared");
    split["sample"] = 2;
    split["sample_outcomes"] = { held: 2, did_not_hold: 0, undecided: 0 };
    const d2 = document.createElement("div");
    expect(renderHistoryView(split, d2)).toBe(true);
    expect(d2.querySelector('[data-history="shop-preauth"]')).toBeNull();

    const input: Json = standardPage("v5-shop-counted-shared");
    input["sample"] = 3;
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(div.querySelector('[data-history="shop-preauth"]')).toBeNull();
    expect(
      squash(div.querySelector('[data-history="top-line"]')?.textContent),
    ).toContain("Outcome counts not shown");
  });

  it("an empty /5 window reads 'No deals in the window.', not 'No deals yet.', with the figure at 0", () => {
    const input: Json = standardPage("v5-shop-counted-shared");
    const doc = JSON.parse(input["machine"]["text"]);
    const card = doc.disclosures[doc.root].agent_input;
    const zero = (v: any): any =>
      typeof v === "number"
        ? 0
        : Array.isArray(v)
          ? v.map(zero)
          : v !== null && typeof v === "object"
            ? Object.fromEntries(
                Object.entries(v).map(([k, x]) => [k, zero(x)]),
              )
            : v;
    for (const k of [
      "outcomes",
      "in_window",
      "class_missing",
      "roles",
      "happened",
      "local_times",
      "not_honoured",
      "remedied",
      "shop_preauth",
      "unpriced",
      "disputes",
    ])
      card[k] = zero(card[k]);
    card.bands = [];
    input["machine"]["text"] = new TextDecoder().decode(jcs(doc));
    input["machine"]["verify"]["bundle_digest"] = sha256Hex(
      input["machine"]["text"],
    );
    const div = document.createElement("div");
    expect(renderHistoryView(input, div)).toBe(true);
    expect(
      squash(div.querySelector('[data-history="top-line"]')?.textContent),
    ).toBe("No deals in the window.");
    expect(
      squash(div.querySelector('[data-history="shop-preauth"]')?.textContent),
    ).toBe(V5(0, 0));
  });

  it("a /1 to /4 card draws no shop figure and keeps its words", () => {
    const p = shapedPage("person-shared");
    expect(p.querySelector('[data-history="shop-preauth"]')).toBeNull();
    expect(
      squash(p.querySelector('[data-history="top-line"]')?.textContent),
    ).not.toContain("in the window");
  });

  it("refuses a /5 card whose in_window.not_counted is not 0, through the card's own check", () => {
    const built = buildHistoryView(pageInput("neg-v5-shop-not-counted-own"));
    expect(built.ok).toBe(false);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.machine.text: its standard_history/5 card does not pass the card's own check",
    ]);
    const div = document.createElement("div");
    expect(
      renderHistoryView(pageInput("neg-v5-shop-not-counted-own"), div),
    ).toBe(false);
    expect(div.querySelector('[data-history="top-line"]')).toBeNull();
  });
});

describe("a /5 card on the TS presentation module", () => {
  it("v5-shop-counted-shared: shows shop_preauth count and of beside the outcomes", async () => {
    const text = await modulePage("v5-shop-counted-shared");
    expect(squash(text)).toContain(V5(2, 16));
    expect(squash(text)).toContain("16 deals in the window");
  });

  it("deal-store-v5-own: shows its 1 of 1", async () => {
    const text = await modulePage("deal-store-v5-own");
    expect(squash(text)).toContain(V5(1, 1, true));
  });

  it("refuses the /5 card whose in_window.not_counted is not 0, drawing no outcomes", async () => {
    const model = await buildHistoryViewModel(
      context("neg-v5-shop-not-counted-own"),
    );
    expect(model.state).toBe("refused");
    expect((model as Json).fails).toContain("denominator");
    const text = await modulePage("neg-v5-shop-not-counted-own");
    expect(text).not.toContain("counted deals were shop purchases");
    expect(squash(text)).not.toContain("deals in the window");
  });
});

describe("every /5 bundle", () => {
  it("is drawn on the shaped-input page except the refused negative", () => {
    const names = readdirSync(DATA)
      .filter((f) => f.endsWith(".bundle.json"))
      .map((f) => f.slice(0, -".bundle.json".length))
      .filter(
        (n) => n.includes("-v5-") || n.startsWith("v5-") || n.endsWith("-v5"),
      );
    expect(names.length).toBeGreaterThan(0);
    for (const n of names) {
      const ok = n !== "neg-v5-shop-not-counted-own";
      const div = document.createElement("div");
      expect([n, renderHistoryView(pageInput(n), div)]).toEqual([n, ok]);
    }
  });
});
