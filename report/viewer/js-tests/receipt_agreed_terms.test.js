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

// The rows are read from the sealed offer by the script's model, then drawn on the holder's own page only.
describe("the agreement's box lists what the offer agreed", () => {
  const DATA = join(dirname(fileURLToPath(import.meta.url)), "..", "tests", "testdata", "deal-v1");
  const bundle = JSON.parse(readFileSync(join(DATA, "keep-copy.bundle.json"), "utf8"));
  const terms = [
    { key: "delivery_by", value: "2027-01-05T00:00:00Z", fmt: "time" },
    { key: "place", value: "Unit 4, Dock Road", fmt: "trim" },
    { key: "bank_account", value: "ending 5432 sha256-" + "a".repeat(64), fmt: "account_ending" },
    { key: "condition", name: "delivery_schedule", value: "40 on Jan 5, 60 on Jan 12", fmt: "trim" },
    { key: "condition", name: "supplier_iban", value: "DE89 3700 0400 4400 5432 19", fmt: "account_ending" },
  ].map((t) => ({ ...t, src: { record: "a".repeat(64), path: "/agent_input/body/terms/x" } }));
  const drawn = async (audience) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { audience, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }) });
    const context = { bundle: structuredClone(bundle), records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    await module.canRender(context);
    const model = await module.buildModel(context);
    model.offer_terms = terms;
    const host = renderInto(lib, module, model, "L2");
    return [host.L0, host.L1, host.L2].map((region) => region.textContent).join(" ");
  };

  it("on the holder's own page, the account numbers by their last four only", async () => {
    const text = await drawn("keep");
    for (const said of ["Delivery date", "Unit 4, Dock Road", "Bank account", "ending 5432", "Delivery schedule", "40 on Jan 5, 60 on Jan 12", "Supplier iban", "ending 3219"]) expect(text).toContain(said);
    for (const whole of ["sha256-" + "a".repeat(64), "3700 0400", "delivery_schedule"]) expect(text).not.toContain(whole);
  });
});
