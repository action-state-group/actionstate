// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#531: the x-deal-v0 receipts (unilateral, seller, bilateral) and the provider's receipt each
// draw one "Check it yourself" block, the file half of the x-deal-v1 receipt's (checkYourself): the
// capsulectl command that re-checks the receipt file, the file's name, and a download that is the copy as the
// page carries it. The frozen Python twin draws none, so the parity tests drop the block (RECHECK_LINE);
// this holds it.
// The command's own run is the acceptance test's (ts/test/one-viewer-acceptance-browser.test.ts: the closed
// set, the file named against the page's real download, AAC's verifier over that file); capsulectl is not in
// this repository's CI, and docs/design/one-viewer.md section 2.2 point 2 assigns its run to evidencebook.
import { describe, expect, it } from "vitest";
import { caseInputs, KINDS, loadScript, receiptGolden, renderInto } from "./receiptScripts.js";

const ALL = [...KINDS, "provider"];
// What each kind's block must say: the pack's command line, with the file as named.
const COMMAND = {
  unilateral: (file) => `capsulectl deal verify --bundle ${file}`,
  seller: (file) => `capsulectl deal verify --bundle ${file}`,
  bilateral: (file) => `capsulectl deal verify --bundle ${file}`,
  provider: (file) => `capsulectl verify --bundle ${file}`,
};

async function draw(name, kind, edit) {
  const c = receiptGolden().cases.find((x) => x.name === name && x.modules[kind]?.can_render === true);
  expect(c, `${name} ${kind}`).toBeDefined();
  const lib = loadScript(kind);
  const { context, env } = caseInputs(c);
  const module = lib.api.createModule(kind, env);
  expect(await module.canRender(context), `${name} ${kind}`).toBe(true);
  const model = await module.buildModel(context);
  if (edit) edit(model);
  const host = renderInto(lib, module, model, "L2");
  const blocks = [host.L0, host.L1, host.L2].flatMap((region) => [...region.querySelectorAll('[data-surface="check"]')]);
  return { blocks, context, model, lib };
}

const FIXTURE = { unilateral: "keep", seller: "seller-keep", bilateral: "bilateral-keep", provider: "mesh-provider-selected" };

describe("the re-check block on the x-deal-v0 and provider receipts (#531)", () => {
  for (const kind of ALL) {
    it(`${kind}: one block, the pack's command naming the file the page offers, and the download is the page's copy`, async () => {
      const { blocks, context, lib } = await draw(FIXTURE[kind], kind);
      expect(blocks).toHaveLength(1);
      const [block] = blocks;
      expect(block.querySelector(".cv-rcpt-h4").textContent).toBe("Check it yourself");
      const commands = [...block.querySelectorAll("[data-verify-command]")];
      expect(commands).toHaveLength(1);
      const link = block.querySelector("a[data-proof-download]");
      const file = link.getAttribute("download");
      expect(file).toMatch(/\.bundle\.json$/u);
      expect(link.getAttribute("data-proof-download")).toBe(file);
      expect(commands[0].textContent).toBe(COMMAND[kind](file));
      // The download is the copy as the page carries it, canonical, as capsulectl reads it.
      // The page's own click handler runs first and sets the href; this one only stops jsdom from navigating to it.
      link.addEventListener("click", (event) => event.preventDefault());
      link.dispatchEvent(new lib.window.MouseEvent("click", { bubbles: true, cancelable: true }));
      const href = link.getAttribute("href");
      expect(href).toMatch(/^(data:application\/json|blob:)/u);
      if (href.startsWith("data:")) {
        const text = decodeURIComponent(href.slice(href.indexOf(",") + 1));
        expect(JSON.parse(text)).toEqual(JSON.parse(JSON.stringify(context.bundle)));
        expect(text).toBe(lib.api.jcs(context.bundle));
      }
    });
  }

  it("a file name a shell would split is quoted in the command and left plain in the download", async () => {
    const id = "it's a deal";
    const { blocks } = await draw("keep", "unilateral", (m) => { m.deal_id = id; });
    const file = blocks[0].querySelector("a[data-proof-download]").getAttribute("download");
    expect(file).toBe(`${id}.bundle.json`);
    expect(blocks[0].querySelector("[data-verify-command]").textContent).toBe(`capsulectl deal verify --bundle 'it'\\''s a deal.bundle.json'`);
  });

  it("a copy that cannot be written back exactly draws the pack's no-file line, with no command and no download", async () => {
    for (const kind of ["unilateral", "provider"]) {
      const { blocks } = await draw(FIXTURE[kind], kind, (m) => { m.proof_file = null; });
      expect(blocks).toHaveLength(1);
      expect(blocks[0].querySelector("[data-verify-command]")).toBeNull();
      expect(blocks[0].querySelector("a[data-proof-download]")).toBeNull();
      expect(blocks[0].textContent).toContain(kind === "provider" ? "run capsulectl verify --bundle on it" : "run capsulectl deal verify --bundle on it");
    }
  });

  it("the block is not drawn where the page cannot check the receipt (no receipt, no command)", async () => {
    const lib = loadScript("unilateral");
    const doc = lib.document;
    const module = lib.api.createModule("unilateral", {});
    const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L2" };
    module.render({ cannot_check: true }, host, {});
    expect(host.L0.querySelector('[data-surface="check"]')).toBeNull();
    expect(host.L1.querySelector('[data-surface="check"]')).toBeNull();
  });
});
