// The commands a receipt prints are run by a reader as written: a command that needs a profile names
// it. The ML-DSA key lines are tested on a v1 copy in receipt_deal_v1_surface.test.js.
import { describe, expect, it } from "vitest";
import { readBundle, readVerify, loadScript } from "./receiptScripts.js";
import { standInContext } from "./aacContext.js";

const words = JSON.parse((await import("node:fs")).readFileSync(new URL("../go/receipt/wording-en.json", import.meta.url), "utf8"));
const flat = (o, out = {}) => {
  for (const [k, v] of Object.entries(o)) if (typeof v === "string") out[k] = v;
    else if (v && typeof v === "object") flat(v, out);
  return out;
};
const W = flat(words);

async function page(name) {
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  const context = standInContext(readBundle(name), { verify: readVerify(name) });
  const model = await module.buildModel({ ...context, strict: { verdict: "VALID" } });
  const root = lib.document.createElement("div");
  lib.document.body.appendChild(root);
  module.render(model, { L0: root, L1: root, L2: root, depth: "L2" });
  return root;
}
const commands = (root) => [...root.querySelectorAll("[data-verify-command]")].map((c) => c.textContent);

describe("printed commands", () => {
  it("add nothing to the check commands of a copy with no ML-DSA key", async () => {
    const drawn = commands(await page("main-standalone-keep"));
    expect(drawn.length).toBeGreaterThan(0);
    for (const c of drawn) expect(c).not.toMatch(/--profile|--trusted-cose-key/);
  });

  it("give the deal commands a profile and name no file no button saves", () => {
    for (const key of ["deal.share.cmd", "deal.problem.cmd", "deal.challenge.cmd"]) expect(W[key]).toContain(" --profile NAME ");
    expect(W["record.rung.10.check"]).toBe("capsulectl verify --bundle FILE");
    expect(W["record.rung.11.check"]).toMatch(/ FILE$/);
    expect(W["deal.row.countersigned.cmd"]).toMatch(/ \{file\}$/);
  });
});
