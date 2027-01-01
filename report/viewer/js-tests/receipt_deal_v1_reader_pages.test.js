// SPDX-License-Identifier: Apache-2.0
// The page of each reader, drawn from real copies the deal tool wrote (tests/testdata/deal-v1/reader-pages, README there):
// one deal both sides signed (50 laptops, $40,000.00), its buyer's own copy, the shop's own copy, the buyer's copies made
// for the seller, an adjudicator and an outside reader (audit), and a buyer's own copy of a deal at a web shop that signs
// nothing. Findings 1 to 5 of actionstate#4572 each have a test here on one of them (Ethan's side, actionstate#4599).
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1", "reader-pages");
const copy = (name) => JSON.parse(readFileSync(join(DATA, `${name}.bundle.json`), "utf8"));

// carrier: the holder's own copy carried for others, as the page's runtime marks its panel: "report" (in a report) or
// "page" (saved as a page for anyone to check, #395).
async function draw(name, carrier) {
  const bundle = copy(name);
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({ bundle_digest: "ab".repeat(32), witnesses: "withheld", countersignatures: [], report_checked: "pass" }),
  });
  const ctx = { bundle, records: bundle.records || [], resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  expect(await module.canRender(ctx)).toBe(true);
  const model = await module.buildModel(ctx);
  let host;
  if (carrier === undefined) host = renderInto(lib, module, model, "L2");
  else {
    const doc = lib.document;
    const panel = doc.createElement("section");
    panel.setAttribute("data-receipt-carrier", carrier);
    host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L2" };
    panel.append(host.L0, host.L1, host.L2);
    module.render(model, host, {});
  }
  const q = (sel) => host.L0.querySelector(sel);
  return { model, host, q, text: (sel) => q(sel)?.textContent ?? null };
}

describe("the copies are what the tool writes for each reader", () => {
  it.each([
    ["own-both-signed", "keep", "buyer"],
    ["shop-own", "keep", "seller"],
    ["own-one-signed", "keep", "buyer"],
    ["for-seller", "counterparty", "buyer"],
    ["for-adjudicator", "adjudicator", "buyer"],
    ["for-audit", "audit", "buyer"],
  ])("%s is cut for %s by the %s", async (name, audience, role) => {
    const { model } = await draw(name);
    expect(model.audience).toBe(audience);
    expect(model.role).toBe(role);
  });
});

describe("the first line says who made the copy and for whom (actionstate#4599)", () => {
  it.each([
    ["own-both-signed", "Made by your agent's tool from your own records, for you."],
    ["shop-own", "Made by your agent's tool from your own records, for you."],
    ["for-seller", "A copy of an order, made by the buyer for you, the seller. Some things were left out of it."],
    ["for-adjudicator", "A copy of an order, made by the buyer for you, the adjudicator. Some things were left out of it."],
    ["for-audit", "A copy of an order, made by the buyer for you, a reader outside the deal. Some things were left out of it."],
  ])("%s", async (name, line) => {
    const { host, text } = await draw(name);
    expect(text("[data-reader-line]")).toBe(line);
    // It is the first thing the module draws.
    expect(host.L0.textContent.trimStart().startsWith(line)).toBe(true);
  });
});

// PR #4633 review, finding 1: the holder's own copy carried in a report or saved as a page for anyone has no reader
// role, so it is never worded as a copy made "for you" (capsule-viewer#395).
describe("the holder's own copy, in a report or as a page for anyone, says whose record it is, with no \"you\"", () => {
  const LINES = {
    page: ["This node's own record of this exchange, saved as a page for anyone to check.", "This node's record of an order"],
    report: ["The report owner's own record of this deal, included in their report.", "The report owner's record of an order"],
  };
  // The lines with "you" main already drew on such a page, before this change: every other one is new and held to the rule.
  const BEFORE = [
    /^✓ checked by this page or your verifier · /,
    /^The words you see are the words sealed$/,
    /^For your records( or a challenge)?\.$/,
  ];
  const cases = ["own-both-signed", "shop-own", "own-one-signed"].flatMap((name) => ["page", "report"].map((c) => [name, c]));
  it.each(cases)("%s as a %s", async (name, carrier) => {
    const { host, text } = await draw(name, carrier);
    expect(text("[data-reader-line]")).toBe(LINES[carrier][0]);
    expect(text("[data-reader-headline]")).toBe(LINES[carrier][1]);
    for (const sel of ["[data-reader-line]", "[data-reader-headline]"]) expect(text(sel)).not.toMatch(/\byou(r)?\b/i);
    const offenders = [];
    for (const region of [host.L0, host.L1, host.L2])
      for (const el of region.querySelectorAll("*")) {
        const own = [...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.data).join("").trim();
        if (/\byou(r)?\b/i.test(own) && !BEFORE.some((re) => re.test(own))) offenders.push(own);
      }
    expect(offenders).toEqual([]);
  });
});

describe("the copy for the seller, read by the seller (actionstate#4572)", () => {
  it("PR #4633 review, finding 2: the missing half is worded as Ethan's side words it, never \"you hold it\"", async () => {
    const { host } = await draw("for-seller");
    const all = [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n");
    expect(all).toContain("Your own signed half is not in this copy. Compare this copy with your own records.");
    expect(all).not.toContain("you hold it");
    // Nor does any line say the reader has a copy of their own: the page cannot know it.
    expect(all).not.toContain("Your own are in your copy.");
    expect(all).toContain("Only the buyer's records are here. Your own are not in this copy.");
  });

  it("finding 1: the headline is the reader's, not the buyer's status", async () => {
    const { text } = await draw("for-seller");
    expect(text("[data-reader-headline]")).toBe("The buyer's order with you");
    expect(text("[data-top-line]")).toBe("Nothing in this order is due yet, from the buyer or from you.");
    const own = await draw("own-both-signed");
    // The buyer's own page keeps the buyer's line.
    expect(own.text("[data-top-line]")).toBe("Nothing is due yet");
    expect(own.q("[data-reader-headline]")).toBeNull();
  });

  it("finding 2: the half it leaves out is the reader's own, never 'no signed agreement from the other side'", async () => {
    const { host } = await draw("for-seller");
    const all = [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n");
    expect(all).not.toContain("No signed agreement from the other side in this copy");
    expect(all).not.toContain("Other side: not in this copy");
    expect([...host.L0.querySelectorAll('[data-badge="counterparty_half"] .cv-rcpt-circle__label')].map((n) => n.textContent)).toEqual([
      "Your signed half: not in this copy",
    ]);
    expect(all).toContain("Your own signed half is not in this copy. Compare this copy with your own records.");
    // It carries one half, so it never says both signed (#4394).
    expect(all).not.toMatch(/both sides signed/i);
  });

  it("finding 3: the names line says the reader is left out by name too", async () => {
    const { text } = await draw("for-seller");
    expect(text('[data-surface="party"]')).toBe(
      "This copy names no one, you included: each side is named by its role, the buyer and you, the seller.",
    );
  });

  it("finding 4: nothing on the module's first screen is a command", async () => {
    const { host } = await draw("for-seller");
    // The header and the answer card are the first screen; the trust line above them is the core's (ts/test/deal-book-check).
    const first = [...host.L0.querySelectorAll('[data-block="header"], [data-block="answer"]')];
    expect(first.length).toBe(2);
    first.forEach((b) => expect(b.textContent).not.toMatch(/capsulectl|--bundle/));
    // The command is in the technical details.
    expect(host.L2.textContent).toContain("capsulectl");
  });

  it("finding 5: What happened names the buyer, never 'the holder', and the agreement as signed order terms", async () => {
    const { host } = await draw("for-seller");
    expect(host.L0.textContent).not.toMatch(/\bthe holder\b/i);
    expect(host.L0.textContent).not.toContain("Order terms recorded");
    const titles = [...host.L0.querySelectorAll(".cv-rcpt-step__title")].map((n) => n.textContent);
    expect(titles).toContain("Signed the order terms");
    const who = [...host.L0.querySelectorAll(".cv-rcpt-step__who")].map((n) => n.textContent);
    expect(who.some((t) => t.startsWith("The buyer"))).toBe(true);
    expect(host.L0.textContent).toContain("The buyer's own words are not in this copy.");
  });
});

describe("the fixed bar: at most three jumps, each to a part of this page (actionstate#4599)", () => {
  const ALL = ["own-both-signed", "shop-own", "own-one-signed", "for-seller", "for-adjudicator", "for-audit"];
  it.each(ALL)("%s", async (name) => {
    const { host, model } = await draw(name);
    const bar = host.L0.querySelector("[data-receipt-bar]");
    expect(bar).not.toBeNull();
    expect(bar.tagName).toBe("NAV");
    const jumps = [...bar.querySelectorAll("a")];
    expect(jumps.length).toBeGreaterThan(0);
    expect(jumps.length).toBeLessThanOrEqual(3);
    const words = jumps.map((a) => a.textContent);
    // An own page leaves nothing out, so it has no "Left out" jump; every copy for someone else has one.
    expect(words.includes("Left out")).toBe(model.audience !== "keep");
    for (const a of jumps) {
      // A plain link to an id on the page: it works with scripts off and under the page lock, and acts on nothing.
      const id = a.getAttribute("href").replace(/^#/, "");
      expect(a.getAttribute("href")).toBe("#" + id);
      const target = host.L0.querySelector(`[id="${id}"]`) || host.L2.querySelector(`[id="${id}"]`);
      expect(target, `${a.textContent} lands on the page`).not.toBeNull();
      // It never lands inside a closed fold: it lands on the fold itself or outside any.
      const fold = target.parentElement && target.parentElement.closest("details:not([open])");
      expect(fold, `${a.textContent} is not inside a closed fold`).toBeNull();
    }
  });
});

describe("nothing that holds a signature starts in a closed fold (actionstate#4599)", () => {
  const ALL = ["own-both-signed", "shop-own", "own-one-signed", "for-seller", "for-adjudicator", "for-audit"];
  it.each(ALL)("%s", async (name) => {
    const { host } = await draw(name);
    // Each step holds its signature, and each stamp row (a signed half, a countersignature, a witness receipt) one.
    const steps = [...host.L0.querySelectorAll(".cv-rcpt-step > details")];
    expect(steps.length).toBeGreaterThan(0);
    for (const d of steps) expect(d.hasAttribute("open"), d.querySelector("summary").textContent).toBe(true);
    const stamps = [...host.L0.querySelectorAll("li[data-stamp]")];
    expect(stamps.length).toBeGreaterThan(0);
    for (const li of stamps) {
      expect(li.closest("details:not([open])"), li.getAttribute("data-stamp")).toBeNull();
      const own = li.querySelector(":scope > details");
      if (own) expect(own.hasAttribute("open"), li.getAttribute("data-stamp")).toBe(true);
    }
  });
});
