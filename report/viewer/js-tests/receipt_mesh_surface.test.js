// SPDX-License-Identifier: Apache-2.0
// The Mesh exchange receipt's two pages as the go/receipt scripts draw them today (capsule-viewer#556, the
// fixtures every later template step is checked against): the provider's own receipt (module provider, from
// tests/testdata/receipt/mesh-provider-selected) and the payer's own receipt of a paid exchange (module unilateral,
// from mesh-payer-selected). Each page is checked in as HTML in the shape of the x-deal-v1 pages
// (js-tests/receipt_deal_v1_surface.test.js): surface only (L0), styles inlined, no script, nothing loaded, so it
// opens from file://. Each PNG is a screenshot of that same page at 393 and 1440 px (the widths #556 checks).
// The pages record what the scripts draw now, not the redesign: R2 regenerates them.
//
//   UPDATE_GOLDENS=1 npx vitest run js-tests/receipt_mesh_surface.test.js
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { CLOSE_TIMEOUT_MS, findChrome, launch } from "./headlessChrome.js";
import { caseInputs, loadScript, readBundle, receiptGolden, renderInto, ROOT } from "./receiptScripts.js";

const GOLDENS = join(ROOT, "tests", "goldens");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
const chromePath = findChrome();
// An update without Chromium would rewrite the pages and leave the PNGs beside them stale, so it stops before any write.
if (UPDATE && !chromePath) throw new Error("UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs");
const WIDTHS = [393, 1440];

// AAC's strict result for mesh-provider-selected in the page's runtime (ts/test/receipt-provider-trust.test.ts holds it equal).
const PROVIDER_STRICT = {
  verdict: "VALID",
  kindOk: true,
  claims: [["records", "pass"], ["signatures", "pass"], ["graph_closure", "pass"], ["checkpoint", "pass"], ["interval_coverage", "withheld"], ["per_record_membership", "pass"]].map(([name, status]) => ({ name, status })),
  witnesses: { status: "withheld", findings: ["witness_receipt_absent"], receipts: [] },
};

const PAGES = [
  { name: "provider", kind: "provider", fixture: "mesh-provider-selected" },
  { name: "payer", kind: "unilateral", fixture: "mesh-payer-selected" },
];

async function draw(page) {
  const c = receiptGolden().cases.find((x) => x.name === page.fixture && x.audience === "keep");
  const lib = loadScript(page.kind);
  const inputs = caseInputs(c);
  // The provider page draws its trust section from the page's own strict check (#832), which the twin's inputs do not
  // carry: this is what the page's runtime returns for this fixture, pinned by ts/test/receipt-provider-trust.test.ts.
  // The twin's inputs are keyed by their context object, so the copy with the strict result reads them through it.
  const provider = page.kind === "provider";
  const context = { ...inputs.context, strict: PROVIDER_STRICT };
  const back = (ctx) => (ctx === context ? inputs.context : ctx);
  const env = provider
    ? { ...inputs.env, verification: (ctx) => inputs.env.verification(back(ctx)), assurance: (ctx) => inputs.env.assurance(back(ctx)) }
    // The payer's page takes the module's default verification, the page's own, as the saved page does at run time, not the
    // twin's frozen one: the closure check reads not checked at closure_depth 0 only there (evidencebook#2502).
    : { ...inputs.env, verification: undefined, assurance: (ctx) => inputs.env.assurance(back(ctx)) };
  const module = lib.api.createModule(page.kind, env);
  expect(await module.canRender(context)).toBe(true);
  const model = await module.buildModel(context);
  return { lib, model, host: renderInto(lib, module, model, "L0") };
}

async function goldenPage(page) {
  const { lib, host } = await draw(page);
  const styles = [...lib.document.head.querySelectorAll("style")].map((e) => e.outerHTML).join("");
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${host.L0.innerHTML}</main></body></html>\n`;
}

// The facts first, so a regenerated golden cannot bless a copy that is not the one the mode names.
describe("the fixtures are the copies the modes name (#556)", () => {
  it("provider: the node's own half, two payee_observed legs of 995 msat, a fee of 5 msat each", () => {
    const bundle = readBundle("mesh-provider-selected");
    const legs = bundle.records.filter((r) => r.settlement).map((r) => r.settlement);
    expect(legs).toHaveLength(2);
    for (const leg of legs) {
      expect(leg).toMatchObject({
        leg: "payee_observed",
        sealer_role: "payee",
        received: { value: "995", assetCode: "BTC", assetScale: 11 },
        receive_fee: { value: "5", assetCode: "BTC", assetScale: 11 },
      });
    }
    const verify = JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "receipt", "mesh-provider-selected.verify.json"), "utf8"));
    expect(JSON.stringify(verify)).toContain("selection_not_checkable");
  });

  it("payer: a keep copy cut from the node's own ledger, producer-selected, verified incomplete", async () => {
    const c = receiptGolden().cases.find((x) => x.name === "mesh-payer-selected" && x.audience === "keep");
    expect(c.env.verification.outcome).toBe("incomplete");
    const verify = readFileSync(join(ROOT, "tests", "testdata", "receipt", "mesh-payer-selected.verify.json"), "utf8");
    expect(verify).toContain("selection_not_checkable");
    const { model, host } = await draw(PAGES[1]);
    // Drawn by the page's own verification, as the saved page is at run time. This copy declares closure_depth 0, so no linked
    // record was followed: the page says so and counts the check as not checked, never "included (verified)" (evidencebook#2502).
    expect(host.L0.textContent).toContain("Linked records were not followed, so this page did not check whether every record another record links to is included");
    expect(host.L0.textContent).not.toContain("included (verified)");
    // Checks were not run, so the headline reads Incomplete, never Verified.
    expect(host.L0.textContent.startsWith("Payment receiptIncomplete")).toBe(true);
    expect(host.L0.textContent).not.toContain("graph closure (verified)");
    expect(host.L0.textContent).toContain("3 passed · 2 not checked here");
    expect(host.L0.textContent).toContain("No record is missing from the period shown: not checked here");
    expect(model.headline.amount).toBe("not_present");
    // actionstate#3829: the line under the title carries the count; the check sentences are in the details.
    const note = host.L0.querySelector('[data-checked="true"]');
    expect(note.textContent).toContain("✓ 3 passed · 2 not checked here.");
    expect(note.textContent).not.toContain("No record is missing");
    expect(host.L0.querySelector("[data-check-sentences]").textContent).toContain("No record is missing from the period shown");
    expect(host.L0.querySelector("[data-checked-strip]")).toBeNull();
    expect(host.L0.textContent).not.toContain("a book's log");
    // A mesh payment is no deal (#1372): the lines under "Why" say payment.
    const text = host.L0.textContent + host.L1.textContent + host.L2.textContent;
    expect(text).toContain("The payment's opening step is not in this receipt.");
    expect(text).toContain("Payment type");
    expect(text).toContain("Where this payment stands");
    expect(text).toContain("this payment's log");
    expect(text).toContain("The seal key is on the node that made them");
    expect(text).not.toContain("agent host's own store");
    expect(text).not.toMatch(/Deal type|this deal stands|this deal's log|The deal's opening step/u);
  });

  it("provider page: names the exchange and its legs, with no deal words", async () => {
    const { host } = await draw(PAGES[0]);
    expect(host.L0.textContent).toContain("995 msat");
    expect(host.L0.textContent).not.toMatch(/\bdeal\b/i);
  });
});

describe("the mesh golden pages are checked in as the scripts draw them now (#556)", () => {
  for (const page of PAGES) {
    it(`receipt-mesh-${page.name}.html`, async () => {
      const html = await goldenPage(page);
      const path = join(GOLDENS, `receipt-mesh-${page.name}.html`);
      if (UPDATE) writeFileSync(path, html);
      expect(existsSync(path), `golden ${path} is not committed; run with UPDATE_GOLDENS=1`).toBe(true);
      expect(readFileSync(path, "utf8") === html, `golden ${path} differs from what the receipt draws now; run with UPDATE_GOLDENS=1`).toBe(true);
      expect(html).not.toMatch(/<script|<link|<img|<iframe|\burl\(|@import/i);
    });
  }
});

describe.skipIf(!chromePath)("the mesh golden pages' screenshots (headless Chromium)", () => {
  let browser, tab, dir;
  beforeAll(async () => {
    dir = mkdtempSync(join(tmpdir(), "cv-mesh-556-"));
    browser = await launch(chromePath);
    tab = await browser.newPage();
  }, 150000);
  afterAll(async () => {
    if (browser) await browser.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }, CLOSE_TIMEOUT_MS);

  for (const width of WIDTHS) {
    for (const page of PAGES) {
      it(`the ${page.name} page at ${width}px`, async () => {
        const file = join(dir, `${page.name}-${width}.html`);
        writeFileSync(file, await goldenPage(page));
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        await tab.evaluate("document.fonts.ready.then(() => true)");
        const sideways = await tab.evaluate("document.documentElement.scrollWidth > window.innerWidth");
        expect(sideways).toBe(false);
        const shot = await tab.screenshot();
        const path = join(GOLDENS, `receipt-mesh-${page.name}-${width}.png`);
        if (UPDATE) writeFileSync(path, shot);
        expect(existsSync(path), `golden ${path} is not committed; run with UPDATE_GOLDENS=1`).toBe(true);
        expect(readFileSync(path).readUInt32BE(16)).toBe(width);
      }, 60000);
    }
  }
});

describe("a Mesh payer receipt whose line does not fold (actionstate#3829)", () => {
  const redraw = async (change) => {
    const { lib, model } = await draw(PAGES[1]);
    change(model.verification);
    return renderInto(lib, lib.api.createModule("unilateral", {}), model, "L0").L0;
  };

  it("keeps the check sentences in the open line of a failed receipt, whose signature reads only not checked", async () => {
    const L0 = await redraw((v) => {
      v.outcome = "failed";
    });
    expect(L0.querySelector('[data-checked="true"]').textContent).toContain("Linked records were not followed");
    expect(L0.querySelector("[data-check-sentences]")).toBeNull();
    expect(L0.querySelector("[data-checked-count]")).toBeNull();
  });

  it("says the count once where a signature was withheld with no record to count", async () => {
    const L0 = await redraw((v) => {
      v.unchecked = ["signatures"];
    });
    expect(L0.querySelectorAll("[data-checked-strip]")).toHaveLength(0);
    expect(L0.querySelector("[data-checked-count]")).not.toBeNull();
    expect(L0.querySelector("[data-check-sentences]")).not.toBeNull();
  });
});
