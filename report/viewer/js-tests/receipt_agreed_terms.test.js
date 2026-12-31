// actionstate#4506: the agreement's box on the holder's own page lists every term the sealed offer agreed, the account
// by its last four only; a shared copy shows what it showed before.
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { loadScript, renderInto } from "./receiptScripts.js";

const api = loadScript("deal").api;

const PASS = { status: "pass", findings: [] };
const NAMES = ["producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"];
const checks = (of) => ({ ...Object.fromEntries(NAMES.map((n) => [n, of])), witnesses: { status: "withheld", findings: ["witness_receipt_absent"] } });

describe("a bank account on the page", () => {
  const format = api.FORMATS.account_ending;
  it.each([
    ["ending 5432 sha256-" + "a".repeat(64), "ending 5432"],
    ["ending 4471", "ending 4471"],
    ["DE89 3700 0400 4400 5432 19", "ending 3219"],
    ["12-34-56 1234 5678", "ending 5678"],
  ])("is said by its end only: %s", (recorded, said) => {
    expect(format(recorded)).toBe(said);
  });
});

// The terms are read from a sealed offer by the script's own reader, then drawn by its module on the holder's own page
// only. An offer's words cannot be changed under the agreement that cites it, so the reader is called directly.
describe("the agreement's box lists what the offer agreed", () => {
  const DATA = join(dirname(fileURLToPath(import.meta.url)), "..", "tests", "testdata", "deal-v1");
  const read = (f) => JSON.parse(readFileSync(join(DATA, f), "utf8"));
  const offered = {
    when: "January 5",
    place: "Unit 4, Dock Road",
    conditions: {
      delivery_by: "2027-01-07T00:00:00Z",
      bank_account: "ending 5432 sha256-" + "a".repeat(64),
      delivery_schedule: "40 on 2027-01-05, 60 on 2027-01-12",
      supplier_iban: "DE89 3700 0400 4400 5432 19",
      payment_destination: "123456789012",
      note: "send it to 9876 5432 1098",
      invoice_notes: "Pay to 555566667777",
      payment_terms: "Net 30 days",
      order_number: "100234567",
      refund_policy_url: "https://shop.example/returns",
      delivery_date_from: "shop",
    },
  };
  const drawn = async (audience, bundle) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { audience, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS), deal_offer: read("buyer-paid/keep-copy.offer.json") }) });
    const context = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    expect(await module.canRender(context)).toBe(true);
    const model = await module.buildModel(context);
    const read_from_offer = lib.api.offerTerms(offered, "USD", () => ({ report: "deal_offer", path: "/body/terms" }), false);
    model.offer_terms = read_from_offer;
    const host = renderInto(lib, module, model, "L2");
    return [host.L0, host.L1, host.L2].flatMap((r) => [...r.querySelectorAll("[data-sealed-words]")]).map((n) => n.textContent).join(" ");
  };

  it("on the holder's own page, every term, an account number by its last four only", async () => {
    const text = await drawn("keep", read("buyer-paid/keep-copy.bundle.json"));
    for (const said of ["Quantity", "Delivery date", "January 5", "Deliver by", "Unit 4, Dock Road", "Bank account", "ending 5432", "Delivery schedule", "40 on 2027-01-05, 60 on 2027-01-12", "Supplier iban", "ending 3219", "ending 9012", "send it to ending 1098", "Pay to ending 7777", "Net 30 days", "100234567", "https://shop.example/returns"]) expect(text).toContain(said);
    for (const whole of ["sha256-" + "a".repeat(64), "3700 0400", "123456789012", "9876 5432", "555566667777", "delivery_schedule", "Delivery date from"]) expect(text).not.toContain(whole);
  });
  it("on a shared copy, none of them", async () => {
    const text = await drawn(null, read("counterparty-copy.bundle.json"));
    for (const term of ["Bank account", "Dock Road", "Supplier iban", "100234567"]) expect(text).not.toContain(term);
  });
});

// "Asked to buy" (actionstate#4506) tops "What happened": the buyer's own words that open to the intent the sealed
// agreement cites, and the limit that intent notes. Words that do not open are not said.
describe("asked to buy", () => {
  const copy = JSON.parse(readFileSync(join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..", "testdata", "deal-v1", "own-words", "copy.json"), "utf8"));
  const line = () => copy.extensions["x-deal-v1"].book.words.lines.find((l) => l.openings[0].member === "verbatim_commitment");
  const block = async (change, redraw = () => {}, pick = "[data-asked]") => {
    const bundle = structuredClone(copy);
    change(bundle.extensions["x-deal-v1"].book.words.lines);
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { audience: "keep", verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }) });
    const context = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    expect(await module.canRender(context)).toBe(true);
    const model = await module.buildModel(context);
    redraw(model);
    const host = renderInto(lib, module, model, "L2");
    return [host.L0, host.L1, host.L2].map((r) => r.querySelector(pick)).find((n) => n !== null) ?? null;
  };

  it("says the person's words and their limit", async () => {
    const said = await block(() => {});
    expect(said.textContent).toContain("Asked to buy");
    expect(said.querySelector("[data-asked-words]").textContent).toBe(`“${line().openings[0].text}”`);
    // This vector's intent notes no currency beside its amount, so no limit is said.
    expect(said.querySelector("[data-asked-limit]")).toBeNull();
  });
  it("reads a limit only from the cited intent, with its currency", () => {
    const api = loadScript("deal").api;
    const limitOf = (body) => {
      const record = structuredClone(line().record);
      Object.assign(record.body, body);
      const steps = [{ record: "a", kind: { value: "agree" }, role: { value: "buyer" }, intent_ref: api.recordDigest(record) }];
      return api.requestOf(steps, { said: { lines: [{ record, openings: line().openings }] } }, "a").limit;
    };
    expect([limitOf({ max_total_minor: 4500, asked: { currency: "USD" } }).minor.value, limitOf({ max_total_minor: 4500, asked: { currency: "USD" } }).currency.value]).toEqual([4500, "USD"]);
    expect(limitOf({ max_total_minor: 4500, asked: { currency: "" } })).toBeNull();
    expect(limitOf({ max_total_minor: 4500 })).toBeNull();
  });
  it("draws a limit as money", async () => {
    const at = { bundle: "/records" };
    const said = await block(() => {}, (model) => { model.request.limit = { minor: { value: 4500, src: at }, currency: { value: "USD", src: at } }; });
    expect(said.querySelector("[data-asked-limit]").textContent).toBe("Limit: $45.00");
  });
  it("says nothing where the words do not open to what was sealed", async () => {
    expect(await block((lines) => { lines.find((l) => l.openings[0].member === "verbatim_commitment").openings[0].text += " and more"; })).toBeNull();
  });
  it("jumps from Check again to the commands, opening Technical details", async () => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { audience: "keep", verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }) });
    const bundle = structuredClone(copy);
    const context = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    await module.canRender(context);
    const host = renderInto(lib, module, await module.buildModel(context), "L0");
    lib.document.body.append(host.L0, host.L1, host.L2);
    const target = lib.document.querySelector('[data-surface="check"]');
    let scrolled = 0;
    target.scrollIntoView = () => { scrolled += 1; };
    const fold = target.closest("details");
    expect(fold.open).toBe(false);
    const button = lib.document.querySelector("button[data-check-again]");
    expect(button.textContent).toBe("Check again ↗");
    button.click();
    expect([fold.open, scrolled]).toEqual([true, 1]);
  });
});
