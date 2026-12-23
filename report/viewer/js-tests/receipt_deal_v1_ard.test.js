// The x-deal-v1 keep page as Steven's ARD hand run (2026-11-25) read it, on that run's own deal: the
// counterparty copy of deal-fe219bb1ab3d4dec (tests/testdata/deal-v1/counterparty-copy.bundle.json), a
// paid deal whose two terms both read met, with its real book. Five findings, one test or more each:
//   #429 the Side column and the term ids wrapped ("buye / r", "paid_as_agre / ed"): terms in words,
//        and a side or term name never breaks inside a word (headless Chromium, below);
//   #430 "Where it stands: Started" beside two terms met: the line also says where the terms stand;
//   #431 the records table showed raw UTC: it says each time as the header does;
//   #432 "No payment record is among the records" on a paid deal: one line says why;
//   #424 "Time from a named witness: yes" while the page checked no witness receipt: on the holder's
//        own page the yes says it is "your report"'s; any other copy shows no record time and no
//        named-witness column (Sherlock2, u239).
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { CLOSE_TIMEOUT_MS, findChrome, launch } from "./headlessChrome.js";
import { loadScript, manifestOf, renderInto, RECEIPT_DIR, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const SHARED = JSON.parse(readFileSync(join(DATA, "counterparty-copy.bundle.json"), "utf8"));
const REPORT = SHARED.extensions["x-deal-report/v0"].agent_input;

// The run's copy with its report edited by *edit* and its book by *editBook* (the page rechecks no
// digest: capsulectl's check is given).
function context(edit = (c) => c, editBook = () => {}) {
  const content = edit(structuredClone(REPORT));
  const ext = structuredClone(SHARED.extensions);
  ext["x-deal-report/v0"] = { record: ext["x-deal-report/v0"].record, agent_input: content };
  editBook(ext["x-deal-v1"].book);
  return { bundle: { records: [], extensions: ext }, records: [], resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
}
const env = (audience) => ({
  audience,
  verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
  assurance: () => ({ bundle_digest: "ab".repeat(32), witnesses: "withheld", countersignatures: [], report_checked: "pass" }),
});
async function page(edit, depth = "L2", editBook, carrier) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", env(null));
  const ctx = context(edit, editBook);
  expect(await module.canRender(ctx)).toBe(true);
  const model = await module.buildModel(ctx);
  if (!carrier) return { lib, model, host: renderInto(lib, module, model, depth) };
  // Drawn inside a page or report shown to others (data-receipt-carrier).
  const doc = lib.document;
  const outer = doc.createElement("div");
  outer.setAttribute("data-receipt-carrier", carrier);
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth };
  outer.append(host.L0, host.L2, host.L2);
  module.render(model, host, {});
  return { lib, model, host };
}
// The run's copy as its holder's own (keep) copy.
const asKeep = (c) => ({ ...c, audience: "keep" });
// The element itself or the one inside it.
const find = (el, sel) => (el.matches(sel) ? el : el.querySelector(sel));
// Technical details' term rows: each term's name, who owes it, its status and its fields (#693).
const terms = (root) => [...root.querySelectorAll("details[data-td-term]")].map((t) => [...t.querySelectorAll(":scope > summary > span")]);
// The records each term rests on: the term, the record, the side, and on the holder's own page the time and witness.
const basis = (root) => [...root.querySelectorAll("details[data-td-term]")].flatMap((t) => [...t.querySelectorAll("[data-basis]:not([data-basis-payment])")].map((li) => [t.querySelector(":scope > summary > span"), ...[...li.querySelectorAll(":scope > span > *")].filter((c) => !c.getAttribute("data-key")?.startsWith("deal.sep."))]));
// Steven's run, drawn while the contest window was still open: both terms met so far, not settled yet.
const openWindow = (c) => ({ ...c, settled: false, rows: c.rows.map((r) => ({ ...r, status: "agreed_so_far" })) });

describe("the x-deal-v1 page of the ARD run's deal", () => {
  it("#429: names each term in words, keeps its id on the element, and words each side", async () => {
    const { host } = await page(asKeep);
    const rows = terms(host.L2);
    expect(rows.map((r) => [r[0].textContent, r[1].textContent])).toEqual([["Payment as agreed", "buyer"], ["Delivery", "seller"]]);
    const term = rows[0][0].querySelector("[data-row-id]");
    expect([term.getAttribute("data-row-id"), term.getAttribute("title"), term.className]).toEqual(["paid_as_agreed", "paid_as_agreed", "cv-receipt-word"]);
    expect(rows[0][1].querySelector(".cv-receipt-word").getAttribute("data-side")).toBe("buyer");
    const rests = basis(host.L2);
    expect(rests.map((r) => [r[0].textContent, r[2].textContent])).toEqual([
      ["Payment as agreed", "buyer"], ["Payment as agreed", "seller"], ["Delivery", "buyer"], ["Delivery", "seller"],
    ]);
    for (const r of rests) for (const i of [0, 2]) expect(r[i].matches(".cv-receipt-word") || r[i].querySelector(".cv-receipt-word") !== null).toBe(true);
    expect(host.L2.textContent + host.L2.textContent).not.toContain("paid_as_agreed");
  });

  it("#429, #2822: a term id the pack does not word reads as words, its raw id on the element only", async () => {
    const { host } = await page((c) => ({ ...c, rows: [{ ...c.rows[0], id: "on_time" }] }));
    const cell = terms(host.L2)[0][0];
    expect(cell.textContent).toBe("on time (2 sat)");
    expect(cell.querySelector('[data-row-id="on_time"]').className).toBe("cv-receipt-word");
  });

  it("#2786: gives the dispute date once above the fold, in the line that says who can dispute", async () => {
    const { host } = await page(openWindow);
    expect(host.L0.querySelector("[data-going]").textContent).toContain("Either side can dispute a term until");
    expect(host.L0.querySelector('[data-tile="challenge"]')).toBeNull();
  });
  it("#2786: keeps the date's tile where the line above gives no date", async () => {
    const { host } = await page((c) => ({ ...c, settled: false, rows: c.rows.map((r) => ({ ...r, status: "in_disagreement" })) }));
    expect(host.L0.querySelector("[data-going]")).toBeNull();
    expect(host.L0.querySelector('[data-tile="challenge"]')).not.toBeNull();
  });

  // The top line names the latest of the terms it says were met; a later window on another term keeps its own tile.
  it("#2786: keeps the tile where the last window to close is not the date the line gives", async () => {
    const later = "2026-12-25T00:00:00Z";
    const { host } = await page((c) => ({
      ...openWindow(c),
      rows: [...openWindow(c).rows, { ...openWindow(c).rows[0], id: "paid_later", status: "not_reached", window_end: later }],
    }));
    expect(host.L0.querySelector('[data-tile="challenge"] time')?.getAttribute("datetime") ?? host.L0.querySelector('[data-tile="challenge"]')?.textContent).toContain("2026");
    expect(host.L0.querySelector('[data-tile="challenge"]')).not.toBeNull();
  });

  // #2850: a pack's own term shows what the signed row says it owes, beside its id; each limit below is Sherlock's.
  const owedCell = async (id, owed) => {
    const { host } = await page((c) => ({ ...c, rows: [{ ...c.rows[0], id, owed }] }));
    return terms(host.L2)[0][0].textContent;
  };
  const PACK = "warranty_battery";
  it("#2850: says the values the signed row holds, their keys spaced", async () => {
    expect(await owedCell(PACK, { battery_min_pct: 80, days: 365 })).toBe("warranty battery (battery min pct 80, days 365)");
  });
  it("#2850: adds nothing to a term the viewer has words for", async () => {
    expect(await owedCell("delivered", { battery_min_pct: 80 })).toBe("Delivery");
  });
  it("#2850: says an amount as money, never as amount_minor", async () => {
    expect(await owedCell(PACK, { amount_minor: 1200, currency: "USD" })).toBe("warranty battery ($12.00)");
  });
  it("#2850: uses the currency's own minor units", async () => {
    expect(await owedCell(PACK, { amount_minor: 1200, currency: "CLF" })).toBe("warranty battery (0.1200 CLF)");
    expect(await owedCell(PACK, { amount_minor: 1200, currency: "UYI" })).toBe("warranty battery (1,200 UYI)");
  });
  it("#2850: leaves out a key that is not a plain member name", async () => {
    expect(await owedCell(PACK, { days: 30, "days/year": 365, "min pct": 80 })).toBe("warranty battery (days 30)");
  });
  it("#2850: leaves out a digest", async () => {
    expect(await owedCell(PACK, { days: 30, rules_digest: "a".repeat(64) })).toBe("warranty battery (days 30)");
  });
  it("#2850: leaves out a nested object and a list", async () => {
    expect(await owedCell(PACK, { days: 30, terms: { a: 1 }, list: [1] })).toBe("warranty battery (days 30)");
  });

  it("#429: the receipt's own stylesheet goes in once, scoped to a receipt, as the manifest's third pin", async () => {
    const { lib } = await page();
    const styles = lib.document.querySelectorAll("#cv-receipt-css");
    expect(styles.length).toBe(1);
    const css = readFileSync(join(RECEIPT_DIR, "receipt.css"), "utf8");
    expect(styles[0].textContent).toBe(css);
    expect(css).toContain("[data-receipt-module] .cv-receipt-word { overflow-wrap: normal; }");
    const { createHash } = await import("node:crypto");
    expect(manifestOf("deal").executable.style_sha256[2]).toBe(createHash("sha256").update(css, "utf8").digest("hex"));
  });

  it("#693 step 5: Technical details carry no 'Where it stands' row beside the terms table, which keeps each term's status", async () => {
    const { host } = await page(openWindow, "L0");
    expect(host.L2.querySelector("[data-where-it-stands], [data-deal-state], [data-settled], [data-deal-terms]")).toBeNull();
    expect(host.L2.textContent).not.toMatch(/closed|close\b|done/i);
    expect(host.L2.querySelector("[data-row-status]")).not.toBeNull();
  });

  it("#431: the records table says each time as the header does, the data keeping UTC", async () => {
    const { host } = await page(asKeep);
    const times = basis(host.L2).map((r) => r[3]);
    for (const cell of times) {
      expect(find(cell, "[data-time]").getAttribute("data-time")).toBe("2026-11-25T14:31:31Z");
      expect(cell.textContent).toBe("Nov 25, 2026, 14:31 UTC");
    }
    expect(host.L2.textContent).not.toContain("2026-11-25T14:31:31Z");
  });

  it("#693 step 5: no section says 'No payment record' beside a settled payment; the payment stays in the records and the payment table", async () => {
    for (const [mutate, level, tweak] of [[undefined, undefined, undefined], [undefined, "L1", (book) => { Object.values(book.relied_on)[0].payload["x-deal-v1"].record_type = "settle"; }]]) {
      const { host } = await page(mutate, level, tweak);
      expect(host.L2.querySelector("[data-legs], [data-legs-why]")).toBeNull();
      expect(host.L2.textContent).not.toMatch(/No payment record is among|Payment records the terms/);
    }
  });

  it("#424: on the holder's own page the yes is said as the report's, never the page's own", async () => {
    const { host } = await page(asKeep);
    for (const r of basis(host.L2)) {
      expect(r[4].textContent).toBe("yes, as your report states it");
      expect(find(r[4], "[data-named-witness]").getAttribute("data-named-witness")).toBe("yes");
    }
    // A record with no named witness says no.
    const no = await page((c) => ({ ...asKeep(c), rows: c.rows.map((r) => ({ ...r, relied_on: r.relied_on.map((e) => ({ ...e, time: null, witnessed: false })) })) }));
    for (const r of basis(no.host.L2)) expect([r[3].textContent, r[4].textContent]).toEqual(["no time", "no"]);
    // The header still says the file carries no witness receipt the page checked.
    expect(host.L2.querySelector('[data-rung="witness"]').textContent).toBe("No witness time-stamp: this copy carries no witness receipt.");
  });

  // Sherlock2, u239: a copy that is not the holder's own page lists the records each term rests on,
  // with no record time and no named-witness column, anywhere in L0 to L2.
  const RECORD_TIME = "2026-11-25T14:31:31Z";
  const noRecordTime = (host) => {
    for (const region of [host.L0, host.L2, host.L2]) {
      expect(region.querySelector(`[data-time="${RECORD_TIME}"]`)).toBeNull();
      expect(region.textContent).not.toMatch(/14:31|Time from a named witness|states it/);
    }
  };
  it("u239: the counterparty's copy, and the holder's copy carried for others, list the records without time or witness", async () => {
    for (const p of [await page(), await page(asKeep, "L2", undefined, "page"), await page(asKeep, "L2", undefined, "report")]) {
      const rows = basis(p.host.L2);
      expect(rows.every((r) => r.length === 3)).toBe(true);
      expect(rows.map((r) => [r[0].textContent, r[2].textContent])).toEqual([
        ["Payment as agreed", "buyer"], ["Payment as agreed", "seller"], ["Delivery", "buyer"], ["Delivery", "seller"],
      ]);
      expect(p.host.L2.querySelector("[data-named-witness]")).toBeNull();
      noRecordTime(p.host);
    }
  });
  it("u239: the adjudicator's copy draws no record time and no named-witness column", async () => {
    const adj = (c) => ({ ...c, audience: "adjudicator", rows_state: "withheld", rows: [] });
    const p = await page(adj);
    expect(p.host.L2.querySelector('[data-rows-state="withheld"]')).not.toBeNull();
    expect(p.host.L2.querySelector("[data-named-witness]")).toBeNull();
    noRecordTime(p.host);
  });
});

// #429 in a real browser: kit.css lets a cell's text wrap anywhere, which squeezed "buyer" beside a
// 64-character record id. The page as drawn (its stylesheets, as the script inserts them) is opened at
// widths where the table is a table, and no word of a side or term cell may be split across lines.
const chromePath = findChrome();
if (!chromePath && process.env.CI) throw new Error("receipt_deal_v1_ard test: no Chromium found under CI; set CHROME_PATH");
if (!chromePath) console.warn("SKIPPED the Chromium part of receipt_deal_v1_ard.test.js: no Chromium found (set CHROME_PATH to run it)");

const SPLIT_WORDS = `(() => {
  const split = [];
  const words = document.querySelectorAll("[data-td-term] .cv-receipt-word");
  if (!words.length) split.push("no term or side word found");
  for (const el of words) {
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const re = /\\S+/g;
      for (let m = re.exec(n.data); m; m = re.exec(n.data)) {
        const r = document.createRange();
        r.setStart(n, m.index);
        r.setEnd(n, m.index + m[0].length);
        if (r.getClientRects().length > 1) split.push(m[0]);
      }
    }
  }
  return split;
})()`;

describe.skipIf(!chromePath)("#429 in headless Chromium: no side or term name breaks inside a word", () => {
  let browser, tab, dir;
  beforeAll(async () => {
    dir = mkdtempSync(join(tmpdir(), "cv-deal-ard-"));
    browser = await launch(chromePath);
    tab = await browser.newPage();
  }, 150000);
  afterAll(async () => {
    if (browser) await browser.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }, CLOSE_TIMEOUT_MS);

  for (const width of [720, 900, 1280]) {
    it(`at ${width}px`, async () => {
      const { lib, host } = await page(asKeep);
      const styles = [...lib.document.head.querySelectorAll("style")].map((s) => s.outerHTML).join("");
      const body = [host.L0, host.L1, host.L2].map((h) => h.innerHTML).join("").replace(/<details(?![^>]*\bopen\b)/g, "<details open");
      const file = join(dir, `ard-${width}.html`);
      writeFileSync(file, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${body}</main></body></html>`);
      await tab.open(pathToFileURL(file).href, { width, media: "screen" });
      await tab.evaluate("document.fonts.ready.then(() => true)");
      expect(await tab.evaluate(`document.querySelectorAll("[data-td-term] [data-basis]:not([data-basis-payment])").length`)).toBe(4);
      expect(await tab.evaluate(SPLIT_WORDS)).toEqual([]);
    });
  }
});
