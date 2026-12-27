// SPDX-License-Identifier: Apache-2.0
// actionstate#3798: a Mesh receipt whose content records no producer says what its records name, and says of a witness
// only what this file carries.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const NAME = "deal-receipt-final-amount-msat";
const read = (file) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "mesh-billed", file), "utf8"));
const BUNDLE = read(`${NAME}.bundle.json`);

async function provenance(edit = () => {}, editContent = () => {}) {
  const content = structuredClone(BUNDLE);
  editContent(Object.values(content.disclosures));
  const checked = standInContext(content, { verify: read(`${NAME}.verify.json`) });
  const bundle = structuredClone(content);
  edit(bundle.records);
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  const context = { ...checked, bundle };
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, await module.buildModel(context), "L2");
  return host.L2.querySelector("[data-provenance]")?.textContent ?? host.L1.querySelector("[data-provenance]")?.textContent;
}

describe("who produced a Mesh payment's records", () => {
  it("names the software every record names", async () => {
    const name = BUNDLE.records[0].developer;
    expect(await provenance()).toBe(`Produced by ${name}, as these records say.`);
  });

  it("lists the producers where the records name more than one", async () => {
    const name = BUNDLE.records[1].developer;
    expect(await provenance((records) => (records[0].developer = "capsule-emit-mesh/0.0.1"))).toBe(
      `These records name more than one producer: capsule-emit-mesh/0.0.1, ${name}.`,
    );
  });

  it.each([
    ["leave one unnamed", (records) => delete records[0].developer],
    ["name no version", (records) => records.forEach((r) => (r.developer = "capsule-emit-mesh"))],
  ])("says the records do not say where they %s", async (_, edit) => {
    expect(await provenance(edit)).toBe("These records do not say which version produced them.");
  });

  it("says the producer the content records, whatever the records name", async () => {
    const said = await provenance(undefined, (disclosed) =>
      disclosed.forEach((d) => (d.agent_input["x-deal-v0"] ?? d.agent_input).producer = { name: "other-producer", version: "9.9.9" }),
    );
    expect(said).toMatch(/^Produced by other-producer 9\.9\.9 /);
  });
});
