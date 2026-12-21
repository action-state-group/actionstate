// SPDX-License-Identifier: Apache-2.0
// The buyer's copy of a sent History card in a real browser (capsule-viewer#900): Kestrel Print's card from the hand
// run of evidencebook-skills PR 792, fed through the page entry the ARD demo uses (the IIFE inlined in a strict-CSP
// page, `machine.text` with the same bundle's verify answer), says it was ruled against at 393 and 1280 CSS px, beside
// the real deal's count, without sideways scrolling; a card that did not verify and a card with no received disputes
// show no dispute words. CV_SHOT_DIR, when set, keeps each width's screenshot there for a person to look at.
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import {
  kestrelPage,
  standardPage,
} from "./history-view-card-disputes-input.js";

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

const LINE =
  "Disputes received from other parties, across all counted deals: 1 (1 ruled against Kestrel Print). These are separate tallies in the signed file: one deal can carry several disputes, and this page does not match disputes to deals.";
const WIDTHS = [
  { width: 393, height: 852 },
  { width: 1280, height: 900 },
] as const;

describe.skipIf(executablePath === undefined)(
  "the buyer's copy of a card ruled against, in a browser (#900)",
  () => {
    let browser: Browser;
    let directory = "";
    let iife = "";

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-history-disputes-"));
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

    /** Open the input's page at one width; the page's errors are collected. */
    async function opened(
      name: string,
      input: unknown,
      viewport: { width: number; height: number },
    ) {
      const file = join(directory, `${name}-${viewport.width}.html`);
      writeFileSync(file, scriptedPage(iife, input));
      const context = await browser.newContext({ viewport });
      const page = await context.newPage();
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.goto(pathToFileURL(file).href);
      await page.waitForSelector('[data-history="footer"]');
      return { context, page, errors };
    }

    for (const viewport of WIDTHS)
      it(`at ${viewport.width} px the page says the card's dispute was ruled against, visibly, beside the real deal's count`, async () => {
        const { context, page, errors } = await opened(
          "kestrel",
          kestrelPage(),
          viewport,
        );
        const line = page.locator('[data-history="disputes-received"]');
        expect(
          ((await line.textContent()) ?? "").replace(/\s+/gu, " ").trim(),
        ).toBe(LINE);
        expect(await line.isVisible()).toBe(true);
        const box = (await line.boundingBox())!;
        expect(box.height).toBeGreaterThan(8);
        expect(box.x).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
        // #2422 H10: the disputes block overlaps no other block of the card, and sits beside the summary at 1280 px
        const block = (await page.locator(".cvh-disputes").boundingBox())!;
        for (const other of [".cvh-outcome", ".cvh-checks"]) {
          const o = (await page.locator(other).first().boundingBox())!;
          const apart =
            block.x + block.width <= o.x + 0.5 ||
            o.x + o.width <= block.x + 0.5 ||
            block.y + block.height <= o.y + 0.5 ||
            o.y + o.height <= block.y + 0.5;
          expect(apart, `${other} at ${viewport.width} px`).toBe(true);
        }
        if (viewport.width >= 960) {
          const outcome = (await page.locator(".cvh-outcome").boundingBox())!;
          expect(block.x).toBeGreaterThan(outcome.x + outcome.width - 1);
        }
        // #937 (u704): the count is in Steven's words, shown, and the whole line
        const top = page.locator('[data-history="top-line"]');
        expect(await top.isVisible()).toBe(true);
        expect(
          ((await top.textContent()) ?? "").replace(/\s+/gu, " ").trim(),
        ).toBe(
          "10 of 11 counted deals met their terms, 1 didn't go as agreed.",
        );
        // #910: the seal's words are shown, not only read to a screen reader
        const words = page.locator('[data-history="outcome-words"]');
        expect(await words.textContent()).toBe("Didn't go as agreed");
        expect(await words.isVisible()).toBe(true);
        expect((await words.boundingBox())!.height).toBeGreaterThan(8);
        // #911, #2422 H5: the tile reads the file's total, 11 deals, so the plural label
        expect(
          await page.textContent('[data-tile="counted"] .cvh-tile-label'),
        ).toBe("Deals counted");
        // #912: each check's name keeps to one line, never broken mid-word ("Witnesse / d" at 393)
        const lines = await page.evaluate(() =>
          [
            ...document.querySelectorAll("[data-check-row] .cvh-trust-title"),
          ].map((t) => {
            const r = document.createRange();
            r.selectNodeContents(t);
            const tops = new Set(
              [...r.getClientRects()].map((x) => Math.round(x.top)),
            );
            return [t.textContent, tops.size] as const;
          }),
        );
        // The deal-only rows are not drawn on a card with nothing of either (#872).
        expect(lines.length).toBe(2);
        for (const [name, n] of lines) expect(n, name ?? "").toBe(1);
        // no sideways scrolling
        expect(
          await page.evaluate(
            () =>
              document.documentElement.scrollWidth <=
              document.documentElement.clientWidth,
          ),
        ).toBe(true);
        expect(errors).toEqual([]);
        const shots = process.env.CV_SHOT_DIR;
        if (shots) {
          mkdirSync(shots, { recursive: true });
          await page.screenshot({
            path: join(shots, `kestrel-${viewport.width}.png`),
            fullPage: true,
          });
        }
        await context.close();
      });

    for (const viewport of WIDTHS)
      it(`at ${viewport.width} px a card that did not verify and a card with no received disputes show no dispute words`, async () => {
        for (const [name, input] of [
          ["invalid", kestrelPage({ verdict: "INVALID" })],
          ["zero", standardPage("small-and-zero-shared")],
        ] as const) {
          const { context, page, errors } = await opened(name, input, viewport);
          expect(
            await page.locator('[data-history="disputes-received"]').count(),
            name,
          ).toBe(0);
          expect((await page.textContent("#history")) ?? "", name).not.toMatch(
            /dispute/iu,
          );
          expect(errors, name).toEqual([]);
          await context.close();
        }
      });
  },
);
