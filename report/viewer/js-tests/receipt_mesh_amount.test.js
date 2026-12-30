// SPDX-License-Identifier: Apache-2.0
// actionstate#2378: a Mesh payer's receipt shows the amount its final accounting record states, said as the payer
// wallet's report. The fixtures are sealed by capsules-plugin's evidence plugin; tests/testdata/mesh-billed/README.md.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const read = (file) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "mesh-billed", file), "utf8"));
const BUNDLE = read("deal-receipt-final-amount.bundle.json");
const POINTERS = BUNDLE.extensions["x-mesh-settlement-v1"];
const blockOf = (bundle, id) =>
  bundle.records.find((r) => r.capsule_id === id).model_attestation.compute_attestation["x-mesh-settlement-v1"];
const SOURCE = "Your node's account of the charge, not checked here";

// The card from the fixture edited by *edit* after the stand-in verification: what the page does with a record it was
// told is verified.
const recordOf = (bundle, id) => bundle.records.find((r) => r.capsule_id === id);

async function card(edit = () => {}) {
  const checked = standInContext(structuredClone(BUNDLE), {});
  const bundle = structuredClone(BUNDLE);
  edit(bundle, blockOf(bundle, POINTERS.final_accounted), blockOf(bundle, POINTERS.billed_usage));
  return drawn({ ...checked, bundle });
}

const sealed = (name) => drawn(standInContext(read(`${name}.bundle.json`), { verify: read(`${name}.verify.json`) }));

async function drawn(context) {
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, await module.buildModel(context), "L2");
  const found = [...host.L0.querySelectorAll(".cv-metric")].find(
    (m) => m.querySelector(".cv-metric__label").textContent === "Amount charged",
  );
  return found === undefined ? null : [...found.querySelectorAll("dd")].map((d) => d.textContent);
}

describe("the amount a Mesh payer's final accounting states", () => {
  it.each([
    ["deal-receipt-final-amount", ["1,500 sat", SOURCE]],
    ["deal-receipt-final-amount-msat", ["17 msat", SOURCE]],
    ["deal-receipt-final-amount-zero", ["0 sat", SOURCE]],
    ["deal-receipt-final-other-terms", ["not checked here"]],
  ])("says %s's amount as its sealed records state it", async (name, said) => {
    expect(await sealed(name)).toEqual(said);
  });

  // The 17 msat bill beside the deal's signed 1,000 msat: one unit, each with its own label, never added up.
  it.each([
    ["deal-receipt-final-amount-msat", "1,000 msat", "17 msat"],
    ["deal-receipt-final-amount", "1 sat", "1,500 sat"],
  ])("says %s's signed price and bill in one unit", async (name, price, bill) => {
    const lib = loadScript("unilateral");
    const module = lib.registered[0];
    const context = standInContext(read(`${name}.bundle.json`), { verify: read(`${name}.verify.json`) });
    const model = await module.buildModel(context);
    const figures = model.steps.flatMap((s) => s.facts ?? []).filter((f) => f.name === "price");
    expect(figures.map((f) => f.value)).toEqual([price]);
    expect(model.accounted.text).toBe(bill);
  });

  // One page, both figures, each with its own label (Sherlock's acceptance on #2378).
  it("draws the signed price and the bill on one page", async () => {
    const name = "deal-receipt-final-amount-msat";
    const context = standInContext(read(`${name}.bundle.json`), { verify: read(`${name}.verify.json`) });
    const lib = loadScript("unilateral");
    const module = lib.registered[0];
    const host = renderInto(lib, module, await module.buildModel(context), "L2");
    const page = [host.L0, host.L1, host.L2].map((r) => r?.textContent ?? "").join(" ");
    expect(page).toMatch(/Amount invoiced when the deal was agreed\s*1,000 msat/u);
    expect(page).toMatch(/Amount charged\s*17 msat/u);
  });

  it("takes no figure on a page where a record's signature failed", async () => {
    const lib = loadScript("unilateral");
    const module = lib.registered[0];
    const context = { ...standInContext(structuredClone(BUNDLE), {}), strict: { verdict: "INVALID", kindOk: true, claims: [{ name: "signatures", status: "fail", findings: [] }], refusals: [] } };
    if (!(await module.canRender(context))) return;
    const model = await module.buildModel(context);
    expect(model.accounted?.state).toBe("unreadable");
  });

  it("counts a peer id of 128 bytes", async () => {
    expect(await card((b, f) => { f.target_peer_id = "a".repeat(128); })).toContain("1,500 sat");
  });

  it("says the bill is not in this receipt where the bundle points to no final accounting", async () => {
    expect(await sealed("deal-receipt-billed-usage")).toEqual(["Not in this receipt"]);
    expect(await card((b) => { delete b.extensions["x-mesh-settlement-v1"].final_accounted; })).toEqual(["Not in this receipt"]);
  });

  it.each([
    ["another version", (b, f) => { f.v = 2; }],
    ["not the payer's observation", (b, f) => { f.observed_by = "provider"; }],
    ["another channel", (b, f) => { f.channel = "other.v1"; }],
    ["another phase", (b, f) => { f.phase = "billed_usage"; }],
    ["not payer asserted", (b, f) => { f.source = "provider_asserted"; }],
    ["a negative amount", (b, f) => { f.amount_msat = -1; }],
    ["an inexact amount", (b, f) => { f.amount_msat = 2 ** 53; }],
    ["no amount", (b, f) => { delete f.amount_msat; }],
    ["another exchange than the billed usage", (b, f, u) => { u.exchange_id = "e-2"; }],
    ["a billed usage pointer at the final record itself", (b) => { b.extensions["x-mesh-settlement-v1"].billed_usage = b.extensions["x-mesh-settlement-v1"].final_accounted; }],
    ["no event reference", (b, f) => { delete f.event_ref; }],
    ["a terms digest that is no digest", (b, f, u) => { f.terms_digest = "x"; u.terms_digest = "x"; }],
    ["a member the plugin never carries", (b, f) => { f.fee_msat = 1; }],
    ["no exchange id on either record", (b, f, u) => { delete f.exchange_id; delete u.exchange_id; }],
    ["a negative attempt", (b, f) => { f.attempt = -1; }],
    ["an empty peer id", (b, f) => { f.target_peer_id = ""; }],
    ["a billed usage with no event reference", (b, f, u) => { delete u.event_ref; }],
    ["a billed usage with no token count", (b, f, u) => { delete u.prompt_tokens; }],
    ["a peer id over 128 bytes", (b, f) => { f.target_peer_id = "界".repeat(43); }],
    ["a reference on the record", (b) => { recordOf(b, POINTERS.final_accounted).references = [{}]; }],
    ["a member the sealed record never has", (b) => { recordOf(b, POINTERS.final_accounted).note = "x"; }],
    ["another attestation block", (b) => { recordOf(b, POINTERS.final_accounted).model_attestation.compute_attestation.other = {}; }],
    ["another model id", (b) => { recordOf(b, POINTERS.final_accounted).model_attestation.model_id = "m"; }],
    ["a disposition a person made", (b) => { recordOf(b, POINTERS.final_accounted).disposition.human_disposed = true; }],
    ["a pointer to no record", (b) => { b.extensions["x-mesh-settlement-v1"].final_accounted = "00".repeat(32); }],
  ])("takes no figure from %s", async (_, edit) => {
    expect(await card(edit)).toEqual(["not checked here"]);
  });

  it("takes no figure from a record altered before it was verified", async () => {
    const bundle = structuredClone(BUNDLE);
    blockOf(bundle, POINTERS.final_accounted).amount_msat = 1;
    const lib = loadScript("unilateral");
    const module = lib.registered[0];
    const context = standInContext(bundle, {});
    if (!(await module.canRender(context))) return; // the receipt is not drawn at all
    expect(await drawn(context)).toEqual(["not checked here"]);
  });
});
