// SPDX-License-Identifier: Apache-2.0
// actionstate#3783: the two signed figures where less was billed than agreed. The fixtures carry a term that reads "not
// refundable" and a bill under the price, so the other cases are made by editing what the stand-in verification handed over.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const NAME = "deal-receipt-final-amount-msat";
const read = (file) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "mesh-billed", file), "utf8"));
const BUNDLE = read(`${NAME}.bundle.json`);
const BILLED = "[data-rest]";
const REFUND = "[data-not-refundable]";

let said;

async function lines(editTerms = () => {}, editRecords = () => {}) {
  // Edited before the stand-in, which reads the disclosures from this copy; the report given says they match.
  const bundle = structuredClone(BUNDLE);
  editTerms(bundle);
  const checked = standInContext(bundle, { verify: read(`${NAME}.verify.json`) });
  // A record is edited after it: an edit before would break its id.
  const records = structuredClone(bundle);
  editRecords(records);
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  const context = { ...checked, bundle: records };
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, await module.buildModel(context), "L2");
  said = host.L0.querySelector(BILLED)?.textContent;
  return [BILLED, REFUND].map((s) => host.L0.querySelector(s) !== null);
}

const terms = (bundle) =>
  Object.values(bundle.disclosures)
    .map((d) => d.agent_input?.body?.recourse)
    .find((r) => r !== undefined);
const finalBlock = (bundle) =>
  bundle.records.find((r) => r.capsule_id === bundle.extensions["x-mesh-settlement-v1"].final_accounted).model_attestation
    .compute_attestation["x-mesh-settlement-v1"];

describe("what a Mesh payer's receipt says of the rest", () => {
  it("says both lines for a smaller bill under a term that is not refundable", async () => {
    expect(await lines()).toEqual([true, true]);
    expect(said).toMatch(/^Charged .+; the first invoice was .+\. This receipt does not say what happens to any amount not billed\.$/u);
  });

  it("leaves the refundability line out where the term says refundable", async () => {
    expect(await lines((b) => (terms(b).refundable = true))).toEqual([true, false]);
  });

  it("says neither where the whole price was billed", async () => {
    expect(await lines(undefined, (b) => (finalBlock(b).amount_msat = 1000))).toEqual([false, false]);
  });
});
