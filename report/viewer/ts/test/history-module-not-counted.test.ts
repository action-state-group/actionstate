// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The bundle module's History page marks each deal the card does not count, with the reason the shaped card page
// gives for the same bundle (capsule-viewer#1403).
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { readerCardRegistered } from "../src/card-registered.js";
import { readerCardSignature } from "../src/card-signature.js";
import {
  buildHistoryViewModel,
  type HistoryViewModel,
  renderHistoryViewModel,
} from "../src/history-view-module.js";
import { renderHistoryView, sha256Hex } from "../src/history-view.js";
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
const DATA = join(ROOT, "tests", "testdata", "standard-history");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const CASES = readJson(join(ROOT, "vectors", "history-view", "cases.json"))
  .cases as Record<string, Json>;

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

const WINDOW = "Not counted: outside the window.";
const SHOP = "Not counted: a shop purchase paid up front.";
const WAITING = "Not counted yet: waiting for a time-stamp.";

/** Each listed deal, by when it was agreed: why it is not counted, or "counted". */
const standings = (page: Element): string[] =>
  [...page.querySelectorAll('[data-history="row"]')]
    .map((r) => {
      const at = r.querySelector("time")?.getAttribute("datetime");
      const why = r.querySelector('[data-history="not-counted"]')?.textContent;
      return `${at} ${why ?? "counted"}`;
    })
    .sort();

/** The shaped card page of the holder's own card: the vectors' own frame around `bundle`'s canonical text. */
function shaped(bundle: Json): string[] {
  const text = new TextDecoder().decode(jcs(bundle));
  const frame = structuredClone(CASES["card-yours-empty"]);
  frame.machine = {
    file: "card.json",
    text,
    verify: {
      verdict: "VALID",
      bundle_digest: sha256Hex(text),
      checks: { producer_signatures: "pass", checkpoint: "pass" },
    },
  };
  const div = document.createElement("div");
  expect(renderHistoryView(frame, div)).toBe(true);
  return standings(div);
}

async function module_(model: HistoryViewModel): Promise<string[]> {
  expect(model.state).toBe("card");
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  document.body.replaceChildren(host.L0, host.L1, host.L2);
  renderHistoryViewModel(model, host);
  return standings(document.body);
}

const modelOf = (bundle: Json, verify: Json): Promise<HistoryViewModel> =>
  buildHistoryViewModel(standInContext(bundle, { verify }));

const testdata = (name: string): { bundle: Json; verify: Json } => ({
  bundle: readJson(join(DATA, `${name}.bundle.json`)),
  verify: readJson(join(DATA, "verify", `${name}.json`)),
});

async function both(bundle: Json, verify: Json): Promise<string[]> {
  const onShaped = shaped(bundle);
  expect(await module_(await modelOf(bundle, verify))).toEqual(onShaped);
  return onShaped;
}

describe("a deal the card does not count reads the same on both card pages (#1403)", () => {
  it("outside the window, a shop purchase before /5, and one waiting for a time-stamp", async () => {
    // The shaped vector's bundle is written by hand, so no verifier accepts its records: the module's model is a
    // real card's with this card, its entries and its snapshot put in.
    const bundle = JSON.parse(CASES["card-yours"].machine.text);
    const block = bundle.extensions["x-standard-history/v0"];
    const card = Object.values(bundle.disclosures as Record<string, Json>)[0]
      .agent_input as Record<string, unknown>;
    const { bundle: real, verify } = testdata("person-own");
    const base = await modelOf(real, verify);
    const src = { checked: "card_check" } as const;
    const model = {
      ...base,
      card: Object.fromEntries(
        Object.entries(card).map(([k, value]) => [k, { value, src }]),
      ),
      deals: block.deals.map((value: Json) => ({ value, src })),
      as_of: { value: block.as_of, src },
    } as HistoryViewModel;

    const rows = shaped(bundle);
    expect(await module_(model)).toEqual(rows);
    expect(rows.filter((r) => !r.endsWith(" counted"))).toEqual([
      `2026-06-01T10:00:00.000Z ${WINDOW}`,
      `2026-10-12T10:00:00.000Z ${WAITING}`,
      `2026-10-15T10:00:00.000Z ${SHOP}`,
    ]);
  });

  it("a /1 card's shop purchases", async () => {
    const { bundle, verify } = testdata("person-own");
    const rows = await both(bundle, verify);
    expect(rows.filter((r) => !r.endsWith(" counted"))).toEqual([
      `2026-07-28T11:59:59.000Z ${WINDOW}`,
      `2026-09-10T10:00:00.000Z ${SHOP}`,
      `2026-10-01T10:00:00.000Z ${SHOP}`,
    ]);
    // One second inside the window's edge is counted; one second before it is not.
    expect(rows).toContain("2026-07-28T12:00:00.000Z counted");
  });

  it("a shop purchase under /5 is counted", async () => {
    const { bundle, verify } = testdata("deal-store-v5-own");
    expect(await both(bundle, verify)).toEqual([
      "2026-09-27T18:00:00.000Z counted",
    ]);
  });

  it("a /1 card with no policy in the file marks its rows over the card's own window, as with one (SH 5.1)", async () => {
    const { bundle, verify } = testdata("person-own");
    const without = testdata("person-own");
    delete without.bundle.extensions["x-standard-history/v0"].policy;
    expect(await both(without.bundle, without.verify)).toEqual(
      await both(bundle, verify),
    );
  });
});
