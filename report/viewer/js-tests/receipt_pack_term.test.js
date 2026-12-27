// A pack's own term has no words in the viewer and its row carries no name (#2822): it reads as its id with spaces,
// never the raw id. A copy without row outcomes that shows a ruling does not say outcomes are not shown.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const envOf = () => ({ audience: null, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ bundle_digest: "a".repeat(64), witnesses: "withheld", countersignatures: [], report_checked: "pass", counterparty_half: "verified", checks: [], verify_command: "capsulectl deal verify --bundle receipt.html" }) });
const adjudicator = () => JSON.parse(readFileSync(join(DATA, "view-model", "adjudicator-copy.bundle.json"), "utf8"));

describe("a pack's own term and a ruled copy without row outcomes", () => {
  async function build(bundle) {
    const module = loadScript("deal").api.createModule("deal", envOf());
    return module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
  }
  // No adjudicator fixture was cut after a ruling: the ruling step of a ruled dispute is added to one.
  const rulingStep = async () => (await build(JSON.parse(readFileSync(join(DATA, "ruled-dispute.bundle.json"), "utf8")))).sealed_steps.find((s) => s.ruling !== null);

  async function draw(edit = () => {}) {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf());
    const bundle = adjudicator();
    const model = await module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
    edit(model);
    const host = renderInto(lib, module, model, "L2");
    const page = [host.L0, host.L1, host.L2].map((r) => r?.textContent ?? "").join(" ");
    return { model, page, top: host.L0.querySelector("[data-top-line]")?.textContent };
  }

  it("says outcomes are not shown only where no ruling is", async () => {
    const { model, top } = await draw((m) => m.sealed_steps.forEach((s) => { s.ruling = null; }));
    expect(model.rows_state).toBe("withheld");
    expect(top).toBe("This copy does not work out where each term stands. The steps show what the buyer recorded.");
  });

  it("says the ruling is shown, and reads a term with no words with spaces", async () => {
    const ruled = structuredClone(await rulingStep());
    ruled.ruling.value.row = "warranty_battery";
    const { page, top } = await draw((m) => m.sealed_steps.push(ruled));
    expect(top).toBe("This copy shows the ruling. It does not work out where each term stands.");
    expect(page).toContain("warranty battery");
    expect(page).not.toContain("warranty_battery");
  });
});
