// A held order's pause and answer on the holder's own receipt (#2395, #2385): what the page's maker passed as
// heldOrders, unsigned, never drawn as signed or checked, and on no other copy.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const read = (name) => JSON.parse(readFileSync(join(DATA, `${name}.bundle.json`), "utf8"));
const envOf = (held) => ({ audience: null, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ ...(held === null ? {} : { held_orders: held }), bundle_digest: "a".repeat(64), witnesses: "withheld", countersignatures: [], report_checked: "pass", counterparty_half: "verified", checks: [], verify_command: "capsulectl deal verify --bundle receipt.html" }) });

const limit = (kind, extra = {}) => ({ id: `caps#${kind}`, limit: 50000, value: 62000, ...extra });
const order = (over = {}) => ({ check_id: "c1", at: "2026-11-30T02:00:00Z", action: "pay", result: "pause", reasons: ["over your 7-day limit"], limits: [limit("7d")], amount_minor: 20000, currency: "USD", answer: { choice: "proceed", label: "Buy anyway" }, ...over });

async function draw(held, name = "keep-copy") {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", envOf(held));
  const bundle = read(name);
  const model = await module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
  const host = renderInto(lib, module, model, "L2");
  const entries = [host.L0, host.L1, host.L2].flatMap((r) => [...(r?.querySelectorAll("[data-held]") ?? [])]);
  return { model, entries, text: entries.map((e) => [...e.querySelectorAll("strong, p")].map((p) => p.textContent).join(" | ")) };
}

describe("a held order on the holder's own receipt", () => {
  it("says the pause, the 7-day figures and the answer", async () => {
    const { text, entries } = await draw([order()]);
    expect(text).toEqual([
      "Paused for your answer | over your 7-day limit | Spent in the last 7 days: $420.00 | With this order: $620.00 | Your 7-day limit: $500.00 | Your agent's own note of the pause, not signed or checked",
      "You chose Buy anyway",
    ]);
    expect(entries[0].closest("ol")).not.toBeNull();
  });

  it("says the window's own days", async () => {
    const { text } = await draw([order({ limits: [limit("30d")] })]);
    expect(text[0]).toContain("Spent in the last 30 days: $420.00 | With this order: $620.00 | Your 30-day limit: $500.00");
  });

  it("says the per-order figures for a per-order hold, and the choice id where no label was sent", async () => {
    const { text } = await draw([order({ reasons: ["over your per-order limit"], limits: [limit("per_purchase")], answer: { choice: "hold" } })]);
    expect(text[0]).toContain("This order: $620.00 | Your per-order limit: $500.00");
    expect(text[1]).toBe("You chose hold");
  });

  it.each([
    ["both limits", { reasons: ["a", "b"], limits: [limit("7d"), limit("per_purchase")] }],
    ["a limit and an unchecked rule", { reasons: ["over your limit", "battery (could not be checked)"] }],
    ["no limit", { reasons: ["a new shop"], limits: undefined }],
    ["a malformed figure", { limits: [limit("7d", { value: "620" })] }],
    ["an unknown limit", { limits: [limit("month")] }],
  ])("shows reasons and no figure for %s", async (_, over) => {
    const { text } = await draw([order(over)]);
    expect(text[0]).not.toContain("$");
    expect(text[0]).toContain((over.reasons ?? ["over your 7-day limit"])[0]);
  });

  it("says no answer was recorded, never a decline", async () => {
    const { text } = await draw([order({ answer: null })]);
    expect(text[1]).toBe("No answer recorded");
  });

  it("sets the host's button label as text", async () => {
    const { entries } = await draw([order({ answer: { choice: "proceed", label: "<img src=x onerror=1>" } })]);
    expect(entries[1].querySelector("img")).toBeNull();
    expect(entries[1].textContent).toBe("You chose <img src=x onerror=1>");
  });

  it("draws nothing for an order no check paused, and no figure for a total within its limit", async () => {
    expect((await draw([order({ result: "allow" })])).entries).toEqual([]);
    const within = await draw([order({ limits: [limit("7d", { value: 30000 })] })]);
    expect(within.text[0]).not.toContain("$");
  });

  it("says no window of more than four digits of days", async () => {
    const { text } = await draw([order({ limits: [limit(`${"9".repeat(400)}d`)] })]);
    expect(text[0]).not.toContain("days:");
    expect(text[0]).not.toContain("$");
  });

  it("takes every figure from the entry given", async () => {
    const { text } = await draw([order({ amount_minor: 1000, limits: [limit("14d", { limit: 1500, value: 2300 })] })]);
    expect(text[0]).toContain("Spent in the last 14 days: $13.00 | With this order: $23.00 | Your 14-day limit: $15.00");
  });

  it("names the entry each figure and label was read from", async () => {
    const list = [order(), order({ amount_minor: 3000, answer: { choice: "hold", label: "Wait" } })];
    const { entries } = await draw(list);
    const read = entries.flatMap((e) => [...e.querySelectorAll("[data-ptr]")]).flatMap((n) => n.getAttribute("data-ptr").split(" ")).filter((s) => s.startsWith("report:held_orders#")).map((s) => s.split("#")[1]);
    expect(read.length).toBeGreaterThan(6);
    for (const path of read) expect(path.split("/").slice(1).reduce((v, k) => v?.[k], list), path).toBeDefined();
    expect(read).toEqual(expect.arrayContaining(["/0/amount_minor", "/0/limits/0/limit", "/0/limits/0/value", "/1/amount_minor", "/1/answer/label"]));
  });

  it("marks only an answer with a shown label as one the headline need not repeat", async () => {
    const { entries } = await draw([order({ answer: { choice: "hold" } })]);
    expect(entries[1].querySelector("[data-held-answer]")).toBeNull();
    expect(entries[1].textContent).toBe("You chose hold");
  });

  it("draws nothing for an order never held, or on a copy that is not the holder's", async () => {
    expect((await draw(null)).entries).toEqual([]);
    const other = await draw([order()], "counterparty-copy");
    expect(other.entries).toEqual([]);
    expect(other.model.held).toBeUndefined();
  });
});
