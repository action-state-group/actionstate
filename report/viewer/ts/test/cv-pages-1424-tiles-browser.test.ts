// SPDX-License-Identifier: Apache-2.0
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
import { launchChromium } from "./helpers/hang-ceiling.js";

// The seller's History page at 393 and 1280 CSS px (capsule-viewer#1424): the three stat cells lay out as 2 + 1, the
// lone "Disputes open" cell spans the row with no left rule, and the values of one row share a baseline whatever the
// notes under them take. Skipped where there is no Chromium.
const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));
const cases = (
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "vectors/history-view/cases.json"),
      "utf8",
    ),
  ) as { cases: Record<string, unknown> }
).cases;

describe.skipIf(executablePath === undefined)(
  "the owner page's stat cells in a browser (#1424)",
  () => {
    let browser: Browser;
    let directory = "";
    let iife = "";
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-tiles-"));
      browser = await launchChromium({ executablePath: executablePath! });
      const built = await build({
        entryPoints: [resolve(process.cwd(), "src", "history-view.ts")],
        bundle: true,
        format: "iife",
        globalName: "HistoryView",
        write: false,
      });
      iife = built.outputFiles[0]!.text;
    });
    afterAll(async () => {
      await browser?.close();
      if (directory) rmSync(directory, { recursive: true, force: true });
    });
    for (const width of [393, 1280])
      it(`at ${width} px: the lone cell has no left rule and the values of a row share a baseline`, async () => {
        const json = JSON.stringify(cases["owner-deals-v5"]).replace(
          /</gu,
          "\\u003c",
        );
        const file = join(directory, `tiles-${width}.html`);
        writeFileSync(
          file,
          `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head><body><div id="history"></div><script>${iife}</script><script>var s=document.createElement('style');s.textContent=HistoryView.historyViewStyles;document.head.appendChild(s);HistoryView.renderHistoryView(${json},document.getElementById('history'));</script></body></html>`,
        );
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        try {
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector(".cvh-tile", { timeout: 15000 });
          const tiles = await page.evaluate(() =>
            [...document.querySelectorAll(".cvh-outcome .cvh-tile")].map(
              (t) => ({
                tile: t.getAttribute("data-tile"),
                x: t.getBoundingClientRect().x,
                w: t.getBoundingClientRect().width,
                y: t.getBoundingClientRect().y,
                nTop:
                  t.querySelector(".cvh-tile-n")!.getBoundingClientRect().top -
                  t.getBoundingClientRect().top,
                left: getComputedStyle(t).borderLeftWidth,
              }),
            ),
          );
          expect(tiles.map((t) => t.tile)).toEqual([
            "deals",
            "ruled",
            "disputes",
          ]);
          const [deals, ruled, disputes] = tiles as [
            (typeof tiles)[0],
            (typeof tiles)[0],
            (typeof tiles)[0],
          ];
          expect(disputes!.left).toBe("0px");
          expect(disputes!.w).toBeGreaterThan(deals!.w * 1.5);
          expect(Math.abs(deals!.nTop - ruled!.nTop)).toBeLessThan(0.5);
        } finally {
          await context.close();
        }
      });
  },
);
