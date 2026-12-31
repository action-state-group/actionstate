import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto } from "./receiptScripts.js";

const PASS = { status: "pass", findings: [] };
const NAMES = ["producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"];
const checks = (of) => ({ ...Object.fromEntries(NAMES.map((n) => [n, of])), witnesses: { status: "withheld", findings: ["witness_receipt_absent"] } });

// A delivery row's sentence (actionstate#3808).
const DATA = join(dirname(fileURLToPath(import.meta.url)), "..", "tests", "testdata", "deal-v1");
const bundle = JSON.parse(readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8"));
const laptops = { quantity: 30, unit: "each", item: "Laptop 14 inch", line: "laptops", destination_class: "receiving_desk", destination_ref: "desk_a" };

const drawn = async (owed, change = () => {}) => {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", { audience: "keep", verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }) });
  const context = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  expect(await module.canRender(context)).toBe(true);
  const model = await module.buildModel(context);
  const read = lib.api.dealRow({ id: "delivered_friday", owed_by: "seller", owed, due: "2027-01-08T23:59:59Z", window_end: "2027-01-11T23:59:59Z", status: model.rows[0].status, check: "not_recomputed", relied_on: [], remedy_made: false, local: false });
  Object.assign(model.rows[0], { delivery: read.delivery, due: read.due });
  change(model);
  const host = renderInto(lib, module, model, "L2");
  return [host.L0, host.L1, host.L2].flatMap((r) => [...r.querySelectorAll("[data-delivery-line]")]).map((n) => n.textContent);
};

describe("a delivery row's sentence", () => {
  it("says how many of what, to where and by which day", async () => {
    expect(await drawn(laptops)).toContain("Agreed for delivery: 30 each of “Laptop 14 inch”, to a receiving desk the two sides call desk_a, due Friday, January 8, 2027.");
  });
  it("says offered where no agreement is in place", async () => {
    const said = await drawn(laptops, (model) => { model.agreement.value = { ...model.agreement.value, state: "awaiting_agreement" }; });
    expect(said[0]).toMatch(/^Offered for delivery: 30 each/);
  });
  it("ends after the item without a destination, and shows an unknown class as written", async () => {
    const { destination_class, destination_ref, ...bare } = laptops;
    expect(await drawn(bare)).toContain("Agreed for delivery: 30 each of “Laptop 14 inch”, due Friday, January 8, 2027.");
    expect(await drawn({ ...laptops, destination_class: "locker_bank" })).toContain("Agreed for delivery: 30 each of “Laptop 14 inch”, to a “locker_bank” the two sides call desk_a, due Friday, January 8, 2027.");
  });
  it("draws nothing for a row with no quantity and unit", async () => {
    expect(await drawn({ quantity: 30 })).toEqual([]);
  });
});
