// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A received History card opened through the page host's registration and open path (the module page, #707) draws the
// same received-disputes line as the builder's card page (capsule-viewer#900), where it draws the card's counts, and none
// where the card is not drawn (a signature that fails, a card its own check refuses).
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { beforeAll, describe, expect, it } from "vitest";
import * as browser from "../src/browser.js";
import { KESTREL } from "./history-view-card-disputes-input.js";

const SEP =
  " These are separate tallies in the signed file: one deal can carry several disputes, and this page does not match disputes to deals.";

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const here = dirname(fileURLToPath(import.meta.url));
const DATA = resolve(here, "..", "..", "tests", "testdata", "standard-history");
const readJson = (path: string): Json =>
  JSON.parse(readFileSync(path, "utf8")) as Json;

/** Verify the bundle on this page (its signature check runs) and draw the module's regions. */
async function open(bundle: Json): Promise<HTMLElement> {
  const context = await buildVerifiedBundleContext(bundle);
  const resolution = await browser.resolvePresentation(context);
  expect(resolution.kind).toBe("module");
  const mod = (resolution as unknown as { module: any }).module; // eslint-disable-line @typescript-eslint/no-explicit-any
  const model = await mod.buildModel(context);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
  };
  mod.render(model, host);
  const root = document.createElement("div");
  root.append(host.L0, host.L1, host.L2);
  return root;
}
const line = (p: HTMLElement): string | undefined =>
  p
    .querySelector('[data-history="disputes-received"]')
    ?.textContent?.replace(/\s+/gu, " ")
    .trim();

beforeAll(() => {
  expect(browser.registerPresentation(browser.historyViewModule).status).toBe(
    "registered",
  );
});

describe("the module page draws the card's own tallies too (#2449 H9)", () => {
  it("Kestrel's card shows how its deals were recorded, from the card, beside the same totals", async () => {
    const card = readJson(KESTREL);
    const p = await open(card);
    const text = p.querySelector('[data-history="happened"]')?.textContent;
    expect(text).toMatch(
      /^How the counted deals were recorded in the signed file: stamped by both sides \d+ of \d+, receipt only \d+ of \d+, neither stamped nor receipted \d+ of \d+\.$/u,
    );
    expect(p.querySelector('[data-history="bands"]')).not.toBeNull();
  });
});

describe("the module page's received disputes (#900)", () => {
  it("Kestrel's card, verified here, says it was ruled against, naming no one (the sealed card names no holder)", async () => {
    const p = await open(readJson(KESTREL));
    expect(line(p)).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 ruled against them)." +
        SEP,
    );
    // the counts in Steven's words, as on the builder's card page (u704, #937); no sample split is said here
    expect(
      p
        .querySelector('[data-history="top-line"]')
        ?.textContent?.replace(/\s+/gu, " ")
        .trim(),
    ).toBe("10 of 11 counted deals met their terms, 1 didn't go as agreed.");
  });

  it("a card with one open received dispute says it is still open", async () => {
    const p = await open(readJson(join(DATA, "person-shared.bundle.json")));
    expect(line(p)).toBe(
      "Disputes received from other parties, across all counted deals: 1 (1 still open)." +
        SEP,
    );
  });

  it("a card whose signature fails draws no dispute words", async () => {
    const b = readJson(KESTREL);
    const sig: string = b.records[0].signature;
    b.records[0].signature = (sig[0] === "A" ? "B" : "A") + sig.slice(1);
    // A signature that does not verify makes the strict verdict INVALID: the
    // library refuses the page, so no module draws it at all (#1406).
    const context = await buildVerifiedBundleContext(b);
    expect((await browser.resolvePresentation(context)).kind).toBe("refusal");
  });

  it("a card that carries no signature draws no dispute words, though its counts are drawn", async () => {
    const b = readJson(join(DATA, "person-shared.bundle.json"));
    const root = b.records.find((r: Json) => r.capsule_id === b.root);
    delete root.signature;
    delete root.key_id;
    const p = await open(b);
    // the card's own counts are drawn (not the failed page, which also has a top line)
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toContain(
      "of 5 counted deals",
    );
    expect(line(p)).toBeUndefined();
    expect(p.textContent).not.toMatch(/disputes received/iu);
    // #2449: nor does it say its tallies are "in the signed file"
    expect(p.querySelector('[data-history="happened"]')).toBeNull();
    expect(p.querySelector('[data-history="bands"]')).toBeNull();
  });

  it("a card its own check refuses draws no dispute words", async () => {
    const p = await open(
      readJson(join(DATA, "neg-percentage-member.bundle.json")),
    );
    expect(line(p)).toBeUndefined();
    expect(p.textContent).not.toMatch(/disputes received/iu);
  });
});
