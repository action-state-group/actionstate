// SPDX-License-Identifier: Apache-2.0
// The History view's card page (capsule-viewer#384) in a real browser, as the
// ARD demo draws it: the released IIFE inlined in a page with a strict CSP.
// The reader's own zone with the script, UTC without it, no sideways
// scrolling at 360, 390 and 1280 CSS px, and "Download card" saves the
// object's exact bytes.
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { historyViewDocument } from "../src/history-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

type Json = Record<string, unknown>;
const cases = (
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "vectors", "history-view", "cases.json"),
      "utf8",
    ),
  ) as {
    cases: Record<string, Json>;
  }
).cases;

/** A page as evidencebook-skills demo/ard/pages.py writes one: CSP default-src 'none', the IIFE and the input inline. */
function scriptedPage(iife: string, input: unknown): string {
  const json = JSON.stringify(input)
    .replace(/</gu, "\\u003c")
    .replace(/>/gu, "\\u003e")
    .replace(/&/gu, "\\u0026");
  return (
    '<!doctype html>\n<html lang="en"><head><meta charset="utf-8">' +
    "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'\">" +
    '<meta name="viewport" content="width=device-width,initial-scale=1"><title>History</title></head><body>' +
    '<div id="history"></div>' +
    `<script>${iife}</script>` +
    `<script type="application/json" id="history-input">${json}</script>` +
    "<script>(function(){var s=document.createElement('style');s.textContent=HistoryView.historyViewStyles;" +
    "document.head.appendChild(s);HistoryView.renderHistoryView(JSON.parse(" +
    "document.getElementById('history-input').textContent),document.getElementById('history'));})();</script>" +
    "</body></html>\n"
  );
}

describe.skipIf(executablePath === undefined)(
  "the card page in a browser",
  () => {
    let browser: Browser;
    let directory = "";
    let iife = "";

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-history-card-"));
      browser = await launchChromium({ executablePath: executablePath! });
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "history-view.ts")],
        bundle: true,
        format: "iife",
        globalName: "HistoryView",
        write: false,
      });
      iife = result.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
      if (directory) rmSync(directory, { recursive: true, force: true });
    });

    const write = (name: string, html: string): string => {
      const file = join(directory, name);
      writeFileSync(file, html);
      return pathToFileURL(file).href;
    };

    it("at a phone's width the status values start at one place (#3722)", async () => {
      const url = write("status.html", scriptedPage(iife, cases["card-yours"]));
      const context = await browser.newContext({
        viewport: { width: 390, height: 844 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      const starts = await page.$$eval(
        '[data-history="status-line"] .cvh-stamp-state',
        (nodes) => nodes.map((n) => Math.round(n.getBoundingClientRect().x)),
      );
      expect(starts.length).toBeGreaterThan(1);
      expect(new Set(starts).size).toBe(1);
      await context.close();
    });

    it("the script shows the reader's own zone and says so; with scripts off the page says UTC", async () => {
      const url = write("yours.html", scriptedPage(iife, cases["card-yours"]));
      const context = await browser.newContext({
        timezoneId: "America/Chicago",
        locale: "en-US",
      });
      const page = await context.newPage();
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      expect(await page.textContent('[data-history="times"]')).toBe(
        "Times are in your time zone.",
      );
      // 2026-11-27T03:12:00Z is Nov 26, 9:12 PM in Chicago (CST).
      const hero = (await page.textContent('[data-history="as-of"]')) ?? "";
      expect(hero).toContain("Nov 26, 2026");
      expect(hero).toContain("CST");
      expect(hero).not.toContain("UTC");
      expect(errors).toEqual([]);
      await context.close();

      const staticUrl = write(
        "static.html",
        historyViewDocument(cases["card-yours"], undefined, "History"),
      );
      const off = await browser.newContext({
        javaScriptEnabled: false,
        timezoneId: "America/Chicago",
      });
      const p2 = await off.newPage();
      await p2.goto(staticUrl);
      expect(await p2.textContent('[data-history="times"]')).toBe(
        "Times are in UTC.",
      );
      expect(await p2.textContent('[data-history="as-of"]')).toContain(
        "Nov 27, 2026, 03:12 UTC",
      );
      await off.close();
    });

    it("D1 (#556): the shareable card keeps UTC, named, in a browser in another zone, scripts on", async () => {
      const url = write(
        "theirs-zone.html",
        scriptedPage(iife, cases["card-theirs"]),
      );
      const context = await browser.newContext({
        timezoneId: "America/Chicago",
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      expect(await page.textContent('[data-history="times"]')).toBe(
        "Times are in UTC.",
      );
      expect(await page.textContent('[data-history="as-of"]')).toContain(
        "Nov 27, 2026, 03:12 UTC",
      );
      await context.close();
    });

    it("the as-of bar spans the one column above the content at 1440, in both modes (#713 step 8b)", async () => {
      for (const name of ["card-yours", "card-theirs"]) {
        const url = write(`asof-${name}.html`, scriptedPage(iife, cases[name]));
        const context = await browser.newContext({
          viewport: { width: 1440, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="footer"]');
        const bar = (await page
          .locator('[data-history="as-of"]')
          .boundingBox())!;
        const head = (await page
          .locator('[data-history="top-line"]')
          .boundingBox())!;
        expect(bar.y + bar.height, name).toBeLessThanOrEqual(head.y);
        // The card page is one centred 480 px column (8a's look, #713 step 8b); the bar spans it.
        expect(bar.width, name).toBeGreaterThan(400);
        expect(bar.width, name).toBeLessThanOrEqual(480);
        await context.close();
      }
    });

    // V1 (#556): the first phone screen (393 x 852) holds what the mode must show: the count and outcome headline
    // and, where the card has sample deals, the sample tile.
    for (const [name, must] of [
      ["card-yours", ['[data-history="top-line"]']],
      ["card-theirs", ['[data-history="top-line"]', '[data-history="sample"]']],
      // #597: the holder's own card with sample deals, with and without their outcome split.
      [
        "card-yours-sample",
        ['[data-history="top-line"]', '[data-history="sample"]'],
      ],
      [
        "card-yours-sample-unsplit",
        ['[data-history="top-line"]', '[data-history="sample"]'],
      ],
    ] as const)
      it(`V1: ${name} shows ${must.join(" and ")} on the first 393x852 screen`, async () => {
        const url = write(`v1-${name}.html`, scriptedPage(iife, cases[name]));
        const context = await browser.newContext({
          viewport: { width: 393, height: 852 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="footer"]');
        for (const sel of must) {
          const box = await page.locator(sel).boundingBox();
          expect(box, sel).not.toBeNull();
          expect(box!.y + box!.height, sel).toBeLessThanOrEqual(852);
        }
        await context.close();
      });

    // V1 and V9 in owner mode (#597), read from the page the reader sees at 393 px: the headline and the tiles use
    // the same outcome words and the same real-deal counts, and the sample deals are in the sample tile alone.
    it("H5 owner mode: with the sample split, the headline and tiles are the file's totals and one labelled line says how many are sample data", async () => {
      const url = write(
        "v9-owner.html",
        scriptedPage(iife, cases["card-yours-sample"]),
      );
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      expect(await page.textContent('[data-history="top-line"]')).toContain(
        "1 of 11 counted deals met their terms, 5 not met, 5 not final yet.",
      );
      const tile = async (k: string) =>
        (await page.textContent(`[data-tile="${k}"]`)) ?? "";
      expect(await tile("counted")).toBe("11Deals counted");
      expect(await tile("did_not_hold")).toBe("5Not met");
      expect(await tile("held")).toBe("1Met");
      expect(await tile("undecided")).toBe("5Not final yet");
      expect(await page.locator('[data-tile="sample"]').count()).toBe(0);
      expect(await page.textContent('[data-history="sample"]')).toBe(
        "3 of these 11 deals are sample data. The signed file does not mark which.",
      );
      await context.close();
    });

    it("H4 owner mode: with a bare sample count the totals are still the file's and the line draws no number", async () => {
      const url = write(
        "v9-owner-unsplit.html",
        scriptedPage(iife, cases["card-yours-sample-unsplit"]),
      );
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      expect(await page.textContent('[data-history="top-line"]')).toBe(
        "1 of 11 counted deals met their terms, 5 not met, 5 not final yet.",
      );
      expect(await page.locator('[data-tile="did_not_hold"]').count()).toBe(1);
      expect(await page.locator('[data-tile="sample"]').count()).toBe(0);
      expect(await page.textContent('[data-history="sample"]')).toBe(
        "This history may include sample data. The signed file does not mark which deals.",
      );
      await context.close();
    });

    for (const width of [360, 390, 393, 1280, 1440])
      for (const name of ["card-yours", "card-theirs"])
        it(`${name} fits ${width} CSS px with no sideways scrolling`, async () => {
          const url = write(
            `${name}-${width}.html`,
            scriptedPage(iife, cases[name]),
          );
          const context = await browser.newContext({
            viewport: { width, height: 900 },
          });
          const page = await context.newPage();
          await page.goto(url);
          await page.waitForSelector('[data-history="footer"]');
          const wide = await page.evaluate(
            () => document.documentElement.scrollWidth - window.innerWidth,
          );
          expect(wide).toBeLessThanOrEqual(0);
          await context.close();
        });

    // #923: a listing's name heads the card; the longest one the input holds (200 characters, no space) still fits.
    for (const width of [360, 393])
      it(`a listed name of 200 characters fits ${width} CSS px, heading whole and nothing sideways`, async () => {
        const input = {
          ...cases["card-theirs-listed"],
          holder: { listed_name: "K".repeat(200) },
        };
        const url = write(
          `listed-long-${width}.html`,
          scriptedPage(iife, input),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="footer"]');
        expect(await page.textContent("h1")).toBe(
          `History · ${"K".repeat(200)} (name from its listing, not checked)`,
        );
        const fit = await page.evaluate(() => {
          const h1 = document.querySelector("h1")!.getBoundingClientRect();
          return {
            wide: document.documentElement.scrollWidth - window.innerWidth,
            right: h1.right - window.innerWidth,
          };
        });
        expect(fit.wide).toBeLessThanOrEqual(0);
        expect(fit.right).toBeLessThanOrEqual(0);
        await context.close();
      });

    // #1235: the Witnessed row names the input's checker; the longest one the input holds wraps inside the row.
    for (const width of [360, 393, 1280])
      it(`a checker name of 200 characters fits ${width} CSS px, whole`, async () => {
        const input = {
          ...cases["card-theirs"],
          checked: { where: "builder", by: "K".repeat(200) },
        };
        const url = write(
          `checker-long-${width}.html`,
          scriptedPage(iife, input),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="footer"]');
        const sub = '[data-check-row="witnessed"] .cvh-trust-sub';
        expect(await page.textContent(sub)).toBe(
          `reported by ${"K".repeat(200)}, not checked here`,
        );
        const fit = await page.evaluate((selector) => {
          const el = document.querySelector(selector)!;
          const box = el.closest(".cvh-checks")!.getBoundingClientRect();
          const title = el
            .closest("li")!
            .querySelector(".cvh-trust-title")!
            .getBoundingClientRect();
          return {
            wide: document.documentElement.scrollWidth - window.innerWidth,
            // The Checks card clips what spills, so measure the text itself against the card.
            past: el.getBoundingClientRect().right - box.right,
            spill: el.scrollWidth - el.clientWidth,
            titleHeight: title.height,
          };
        }, sub);
        expect(fit.wide).toBeLessThanOrEqual(0);
        expect(fit.past).toBeLessThanOrEqual(0);
        expect(fit.spill).toBeLessThanOrEqual(0);
        expect(fit.titleHeight).toBeLessThan(30);
        await context.close();
      });

    // #1090: the key line carries the listing's name too, and the longest one still fits.
    for (const width of [360, 393])
      it(`a key line with a listed name of 200 characters fits ${width} CSS px`, async () => {
        const base = cases["card-theirs-listed"] as Json;
        const key = (
          JSON.parse((base["machine"] as Json)["text"] as string) as {
            records: { key_id: string }[];
          }
        ).records[0]!.key_id;
        const input = {
          ...base,
          holder: { listed_name: "K".repeat(200), listed_key: key },
        };
        const url = write(
          `listed-key-${width}.html`,
          scriptedPage(iife, input),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="footer"]');
        expect(await page.textContent('[data-history="signer"]')).toContain(
          `${"K".repeat(200)}'s listing named when this card was received`,
        );
        const fit = await page.evaluate(() => {
          const line = document
            .querySelector('[data-history="signer"]')!
            .getBoundingClientRect();
          return {
            wide: document.documentElement.scrollWidth - window.innerWidth,
            right: line.right - window.innerWidth,
          };
        });
        expect(fit.wide).toBeLessThanOrEqual(0);
        expect(fit.right).toBeLessThanOrEqual(0);
        await context.close();
      });

    // A listing's name is the seller's own text: a direction control in it must not reorder the page's own words
    // after it (the field is isolated, as a <bdi> would be).
    it("a listed name holding a right-to-left override leaves '(name from its listing, not checked)' in reading order", async () => {
      const input = {
        ...cases["card-theirs-listed"],
        holder: { listed_name: "\u202EKestrel Print" },
      };
      const url = write("listed-bidi.html", scriptedPage(iife, input));
      const context = await browser.newContext({
        viewport: { width: 1280, height: 900 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      const order = await page.evaluate(() => {
        const h1 = document.querySelector("h1")!;
        const walker = document.createTreeWalker(h1, NodeFilter.SHOW_TEXT);
        let node: Node | null;
        while ((node = walker.nextNode()))
          if ((node.textContent ?? "").includes("(name from its listing"))
            break;
        const text = node!.textContent!;
        const at = (i: number): number => {
          const r = document.createRange();
          r.setStart(node!, i);
          r.setEnd(node!, i + 1);
          return r.getBoundingClientRect().left;
        };
        // Within one word, so a wrapped heading cannot confuse the order: "listing" reads left to right.
        const word = text.indexOf("listing");
        return { first: at(word), last: at(word + "listing".length - 1) };
      });
      expect(order.first).toBeLessThan(order.last);
      await context.close();
    });

    // #681: the owner's v5 page, as the ARD demo sends Kestrel's rows.
    for (const width of [360, 393, 1280])
      it(`the owner's deals page fits ${width} CSS px, with no word broken in two`, async () => {
        const url = write(
          `owner-deals-${width}.html`,
          scriptedPage(iife, cases["owner-deals-run"]),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
          timezoneId: "America/Los_Angeles",
          locale: "en-US",
        });
        const page = await context.newPage();
        const errors: string[] = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.goto(url);
        await page.waitForSelector('[data-history="rows"]');
        const wide = await page.evaluate(
          () => document.documentElement.scrollWidth - window.innerWidth,
        );
        expect(wide).toBeLessThanOrEqual(0);
        // no element reaches past the right edge of the viewport
        const past = await page.evaluate(
          (w) =>
            [...document.querySelectorAll("#history *")]
              .filter((e) => e.getBoundingClientRect().right > w + 1)
              .map((e) => e.className || e.tagName),
          width,
        );
        expect(past).toEqual([]);
        // every time is the reader's own zone, named; none is bare or UTC
        const text = (await page.textContent("#history")) ?? "";
        expect(text).not.toContain("UTC");
        expect(text).toContain("PST");
        expect(errors).toEqual([]);
        await context.close();
      });

    // #1445 N3: the "No countersignature" fact has no chevron, and its value ends where the other rows' values do.
    it("the countersignature fact's value ends in line with the other check rows' values at 1280", async () => {
      const url = write(
        "owner-deals-facts.html",
        scriptedPage(iife, cases["owner-deals-run"]),
      );
      const context = await browser.newContext({
        viewport: { width: 1280, height: 900 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="rows"]');
      const rights = await page.evaluate(() => {
        const right = (sel: string): number | undefined =>
          document.querySelector(sel)?.getBoundingClientRect().right;
        return {
          fact: right('[data-fact="none"] .cvh-trust-sub'),
          row: right(
            '.cvh-check-row[data-trust-row="signed"] summary .cvh-trust-sub',
          ),
        };
      });
      expect(rights.fact).toBeDefined();
      expect(rights.fact).toBeCloseTo(rights.row as number, 0);
      await context.close();
    });

    it("the plain list's stamp names break only at spaces (no 'Countersign ed')", async () => {
      const url = write(
        "plain-stamps.html",
        scriptedPage(iife, cases["card-yours"]),
      );
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      const page = await context.newPage();
      await page.goto(url);
      await page.waitForSelector('[data-history="footer"]');
      const broken = await page.evaluate(() =>
        [...document.querySelectorAll(".cvh-stamp-name")]
          .filter((e) => {
            const r = document.createRange();
            r.selectNodeContents(e);
            // one line per word: a word split in two lines would add a rect for a single word
            const words = (e.textContent ?? "").trim().split(/\s+/u).length;
            const lines = new Set(
              [...r.getClientRects()].map((x) => Math.round(x.top)),
            ).size;
            return lines > words;
          })
          .map((e) => e.textContent),
      );
      expect(broken).toEqual([]);
      await context.close();
    });

    it("Download card saves the object's exact bytes under its file name", async () => {
      const input = cases["card-theirs"] as Json;
      const url = write("theirs.html", scriptedPage(iife, input));
      const context = await browser.newContext({ acceptDownloads: true });
      const page = await context.newPage();
      await page.goto(url);
      const [download] = await Promise.all([
        page.waitForEvent("download"),
        page.click('[data-history="download"]'),
      ]);
      expect(download.suggestedFilename()).toBe("alder-history-card.json");
      const saved = join(directory, "saved.json");
      await download.saveAs(saved);
      expect(readFileSync(saved, "utf8")).toBe(
        (input["machine"] as Json)["text"],
      );
      await context.close();
    });

    // #918: the Backed-by tiles are buttons that open their line in place; #825: each Checks row opens to its own line.
    describe("the owner page's Backed-by tiles and Checks rows (#918, #825)", () => {
      const ownerPage = async (name: string, width: number) => {
        const url = write(
          `${name}-${width}.html`,
          scriptedPage(iife, cases[name] as Json),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="tiles"]');
        return { page, context };
      };
      for (const width of [393, 1280]) {
        it(`each tile is a button that opens and closes its line, ${width} px`, async () => {
          const { page, context } = await ownerPage("owner-deals-v5", width);
          const keys = ["signed", "witnessed", "countersigned"];
          for (const k of keys) {
            const button = page.locator(`button[data-tile-button="${k}"]`);
            const line = page.locator(`[data-tile-line="${k}"]`);
            expect(await button.getAttribute("aria-expanded")).toBe("false");
            expect(await line.isVisible()).toBe(false);
            await button.click();
            expect(await button.getAttribute("aria-expanded")).toBe("true");
            expect(await line.isVisible()).toBe(true);
            const said = (await line.innerText()).trim();
            expect(said.length).toBeGreaterThan(0);
            // one line, said once: the row that holds the same check says the same words when it is a check
            const row = page.locator(`[data-trust-row="${k}"] .cvh-check-line`);
            if ((await row.count()) > 0)
              expect((await row.first().textContent())?.trim()).toBe(said);
            await button.click();
            expect(await button.getAttribute("aria-expanded")).toBe("false");
            expect(await line.isVisible()).toBe(false);
          }
          await context.close();
        });
      }
      it("the whole tile opens its line: the ring and the state word as well as the name (#918)", async () => {
        const { page, context } = await ownerPage("owner-deals-v5", 393);
        const button = page.locator('button[data-tile-button="witnessed"]');
        await page.locator('[data-badge="witnessed"] .cvh-stamp-state').click();
        expect(await button.getAttribute("aria-expanded")).toBe("true");
        await page.locator('[data-badge="witnessed"]').click({
          position: { x: 40, y: 20 },
        });
        expect(await button.getAttribute("aria-expanded")).toBe("false");
        await context.close();
      });
      for (const width of [320, 393]) {
        it(`a stamp's fraction stays on one line and the captions stay apart, ${width} px (#872 item 6)`, async () => {
          const input = structuredClone(cases["owner-deals-v5"]) as Json;
          const rows = input["rows"] as Json[];
          const first = rows.find((x) => x["sample"] !== true)!;
          // One of them countersigned, so the third stamp reads its partial count.
          first["second_signature"] = {
            state: "passed",
            by: "another key",
            at: "2026-11-30T02:30:00Z",
          };
          for (const c of input["checks"] as Json[])
            if (c["id"] === "second_signature")
              Object.assign(c, {
                status: "pass",
                by: "capsulectl",
                at: "2026-11-30T02:30:05Z",
              });
          // Twelve counted deals, so each fraction reads in two digits.
          for (let i = 0; i < 11; i++)
            rows.push({
              ...first,
              second_signature: { state: "none" },
              record: `${String(i).padStart(2, "0")}ab34cd56ef7890`,
            });
          const url = write(
            `fractions-${width}.html`,
            scriptedPage(iife, input),
          );
          const context = await browser.newContext({
            viewport: { width, height: 900 },
          });
          const page = await context.newPage();
          await page.goto(url);
          await page.waitForSelector('[data-history="badges"]');
          const seen = await page.evaluate(() => ({
            overflow: document.documentElement.scrollWidth - window.innerWidth,
            fractions: [...document.querySelectorAll(".cvh-frac")].map((f) => ({
              text: f.textContent,
              lines: new Set(
                [...f.getClientRects()].map((r) => Math.round(r.top)),
              ).size,
            })),
            // Each caption's own text, left and right.
            captions: [...document.querySelectorAll(".cvh-stamp-state")].map(
              (c) => {
                const range = document.createRange();
                range.selectNodeContents(c);
                const r = range.getBoundingClientRect();
                return [r.left, r.right] as const;
              },
            ),
          }));
          expect(seen.fractions.length).toBe(3);
          expect(seen.fractions[2]!.text).toBe("✓ 1 of 12");
          expect(seen.fractions[0]!.text).toMatch(/of 12$/u);
          for (const f of seen.fractions) expect(f.lines).toBe(1);
          for (let i = 1; i < seen.captions.length; i++)
            expect(seen.captions[i]![0]).toBeGreaterThan(
              seen.captions[i - 1]![1],
            );
          expect(seen.overflow).toBeLessThanOrEqual(0);
          await context.close();
        });
      }
      it("a ruled deal opens by keyboard to its receipt link, which takes focus (#685)", async () => {
        const input = structuredClone(cases["owner-deals-v5"]) as Json;
        (input["rows"] as Json[])[0]!["receipt"] = "receipt-1.html";
        const url = write("ruled-open.html", scriptedPage(iife, input));
        const context = await browser.newContext({
          viewport: { width: 393, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        const link = page.locator('.cvh-deal-open a[data-history="receipt"]');
        await page.waitForSelector(".cvh-deal-open");
        expect(await link.isVisible()).toBe(false);
        await page.locator(".cvh-deal-open>summary").press("Enter");
        expect(await link.isVisible()).toBe(true);
        await link.focus();
        expect(await link.evaluate((a) => a === document.activeElement)).toBe(
          true,
        );
        await context.close();
      });
      it("About this file's raw values open by keyboard (#1352 F10)", async () => {
        const url = write(
          "about.html",
          scriptedPage(iife, cases["card-yours"]),
        );
        const context = await browser.newContext({
          viewport: { width: 393, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector("details.cvh-raw", { state: "attached" });
        const raws = page.locator("details.cvh-raw");
        expect(await raws.count()).toBe(2);
        for (let i = 0; i < 2; i++) {
          const raw = raws.nth(i);
          const value = raw.locator("code");
          expect(await value.isVisible()).toBe(false);
          // Each closed section around it, outermost first, then its own toggle.
          const depth = await raw.evaluate((e) => {
            let n = 0;
            for (let d: Element | null = e; d; d = d.parentElement)
              if (d.tagName === "DETAILS")
                d.setAttribute("data-step", `${n++}`);
            return n;
          });
          for (let step = depth - 1; step >= 0; step--) {
            const d = page.locator(`details[data-step="${step}"]`);
            if ((await d.getAttribute("open")) === null)
              await d.locator(":scope>summary").press("Enter");
          }
          expect(await value.isVisible()).toBe(true);
          await page.evaluate(() =>
            document
              .querySelectorAll("[data-step]")
              .forEach((d) => d.removeAttribute("data-step")),
          );
        }
        await context.close();
      });
      const received = async (name: string, width: number) => {
        const input = structuredClone(cases[name]) as Json;
        // A short name: the tags would fit beside the title.
        (input["holder"] as Json)["name"] = "Al";
        const url = write(
          `${name}-${width}-recv.html`,
          scriptedPage(iife, input),
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        await page.goto(url);
        await page.waitForSelector('[data-history="header"]');
        return { page, context };
      };
      it("a received card's header lines and check statuses are left-aligned, 1280 px (#1393)", async () => {
        const { page, context } = await received("card-theirs", 1280);
        const seen = await page.evaluate(() => {
          const left = (e: Element) =>
            Math.round(e.getBoundingClientRect().left);
          const header = document.querySelector('[data-history="header"]')!;
          return {
            title: left(header.querySelector(".cvh-title")!),
            firstTag: left(header.querySelector("[data-audience=shared]")!),
            rows: [...document.querySelectorAll("[data-check-row]")].map(
              (li) => {
                const sub = li.querySelector(".cvh-trust-sub")!;
                return {
                  title: left(li.querySelector(".cvh-trust-title")!),
                  sub: left(sub),
                  align: getComputedStyle(sub).textAlign,
                };
              },
            ),
          };
        });
        expect(Math.abs(seen.firstTag - seen.title)).toBeLessThanOrEqual(12);
        expect(seen.rows.length).toBeGreaterThan(0);
        for (const row of seen.rows) {
          expect(row.sub).toBe(row.title);
          expect(row.align).toBe("left");
        }
        await context.close();
      });
      it("a received card draws the sample line and the persistent label, and no sample tile, 393 px (#2422 H4)", async () => {
        for (const name of ["card-theirs", "card-theirs-sample-unsplit"]) {
          const { page, context } = await received(name, 393);
          expect(await page.locator("[data-tile=sample]").count()).toBe(0);
          expect(await page.locator('[data-history="sample"]').count()).toBe(1);
          expect(await page.locator('[data-stamp="sample"]').count()).toBe(1);
          await context.close();
        }
      });
      it("the opened lines say the words the issue and the rulings give", async () => {
        const { page, context } = await ownerPage("owner-deals-v5", 393);
        const text = async (k: string): Promise<string> => {
          await page.locator(`button[data-tile-button="${k}"]`).click();
          return (
            await page.locator(`[data-tile-line="${k}"]`).innerText()
          ).trim();
        };
        expect(await text("signed")).toBe(
          "Both sides signed: this covers an agreement, not its outcome. 1 of 1 rows carry it.",
        );
        expect(await text("witnessed")).toBe(
          "Witnessed: 1 of 1 rows carry the witness's time-stamp.",
        );
        expect(await text("countersigned")).toBe("No countersignature");
        await context.close();
      });
      it("a Checks row is a disclosure that opens to one line about itself", async () => {
        const { page, context } = await ownerPage("owner-deals-v5", 393);
        const rows = page.locator(".cvh-check-row");
        expect(await rows.count()).toBeGreaterThanOrEqual(3);
        for (let i = 0; i < (await rows.count()); i++) {
          const row = rows.nth(i);
          const details = row.locator("details");
          expect(await details.getAttribute("open")).toBeNull();
          expect(await row.locator(".cvh-check-line").isVisible()).toBe(false);
          await row.locator("summary").click();
          expect(await details.getAttribute("open")).not.toBeNull();
          expect(
            (await row.locator(".cvh-check-line").innerText()).trim().length,
          ).toBeGreaterThan(0);
        }
        await context.close();
      });
    });
  },
);
