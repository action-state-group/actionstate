// A payment paused over the bank account says so in the headline of the holder's own page until an answer is recorded
// (actionstate#4300). The case and the last four digits are the holder's unsigned note, read from the held order.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const read = (name) => JSON.parse(readFileSync(join(DATA, `${name}.bundle.json`), "utf8"));
const envOf = (held) => ({ audience: null, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ held_orders: held, bundle_digest: "a".repeat(64), witnesses: "withheld", countersignatures: [], report_checked: "pass", counterparty_half: "verified", checks: [], verify_command: "capsulectl deal verify --bundle receipt.html" }) });
const order = (account, over = {}) => ({ check_id: "c1", at: "2026-11-30T02:00:00Z", action: "pay", result: "pause", reasons: ["Bank account changed since it was agreed"], answer: null, ...(account ? { account } : {}), ...over });

async function top(held, name = "keep-copy") {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", envOf(held));
  const bundle = read(name);
  const model = await module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
  const host = renderInto(lib, module, model, "L2");
  const all = [host.L0, host.L1, host.L2].filter(Boolean);
  const headline = all.map((r) => r.querySelector("[data-headline] h2, h2[data-headline]")).find(Boolean);
  return { headline: headline.textContent, paused: all.flatMap((r) => [...r.querySelectorAll("[data-paused-line]")].map((p) => p.textContent)), block: all.flatMap((r) => [...r.querySelectorAll("[data-headline][data-paused] > *")].map((n) => n.textContent)), moods: all.flatMap((r) => [...r.querySelectorAll(".cv-rcpt-top [data-mood]")]) };
}

const CALL = "Before you pay, call the seller on a number you already had. Do not use a number from this invoice or from the message it came with.";
const NOTE = "Your agent's own note, not signed or checked.";

describe("a payment paused over the bank account", () => {
  it.each([
    ["another ending", { change: "other", was: "6819", now: "3459" }, "Payment paused: the bank account changed", "Agreed: ending 6819. Now: ending 3459. No answer from you is recorded."],
    ["the same ending", { change: "same_ending", was: "6819", now: "6819" }, "Payment paused: the bank account changed", "Both end in 6819, but they are not the same account. No answer from you is recorded."],
    ["one the page cannot tell", { change: "unknown" }, "Payment paused: check the bank account", "No answer from you is recorded."],
  ])("says %s", async (_, account, headline, second) => {
    const got = await top([order(account)]);
    expect(got.headline).toBe(headline);
    expect(got.paused).toEqual([second, CALL, NOTE]);
    expect(got.moods).toEqual([]);
    // One block under data-headline: what the page adds after it goes under the last line.
    expect(got.block).toEqual([headline, second, CALL, NOTE]);
  });

  it.each([
    ["after an answer", [order({ change: "unknown" }, { answer: { choice: "hold" } })], "keep-copy"],
    ["on a copy made for someone else", [order({ change: "unknown" })], "counterparty-copy"],
    ["for an order with no account member", [order(null)], "keep-copy"],
    ["for a member of another shape", [order({ change: "other", was: "GB29NWBK60161331926819", now: "3459" })], "keep-copy"],
  ])("reads as today %s", async (_, held, name) => {
    const got = await top(held, name);
    expect(got.headline).toBe((await top([], name)).headline);
    expect(got.paused).toEqual([]);
  });
});
