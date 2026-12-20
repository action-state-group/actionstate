// SPDX-License-Identifier: Apache-2.0
// The owner's deals page in the v3 targets' header and type (capsule-viewer#713 step 8b): the header wraps by width, never by
// title length (the title and the tag line share one row wherever they fit, at 1280, and stack at 393), and the headings and
// the tile numbers are in the mono face while running text keeps the sans face.
import { existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const DIR = join(here, "goldens", "history-view");
const PAGES = [
  "owner-deals-buyer.html",
  "owner-deals-v5.html",
  "owner-deals-counterparty-long.html",
];

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const READ = `(() => {
  const t = document.querySelector(".cvh-header .cvh-title").getBoundingClientRect();
  const s = document.querySelector(".cvh-header .cvh-header-side").getBoundingClientRect();
  const face = (e) => e ? getComputedStyle(e).fontFamily : null;
  return {
    sameRow: s.top < t.bottom, stacked: s.top >= t.bottom, fits: s.right <= innerWidth && t.right <= innerWidth,
    h1: face(document.querySelector("h1")), h2: face(document.querySelector("h2")),
    tile: face(document.querySelector(".cvh-tile-n")), hero: face(document.querySelector(".cvh-hero-line")),
    overflow: document.documentElement.scrollWidth - innerWidth,
    shareAfterChecks: (() => { const sh = document.querySelector(".cvh-share"); const tr = document.querySelector(".cvh-trust-block"); return sh === null || (tr !== null && !!(tr.compareDocumentPosition(sh) & Node.DOCUMENT_POSITION_FOLLOWING)); })(),
    stripe: (() => { const d = document.querySelector(".cvh-deals .cvh-deal"); return d ? getComputedStyle(d).borderLeftColor === getComputedStyle(d).borderTopColor : true; })(),
    sideLines: document.querySelectorAll("p.cvh-deal-side").length, text: face(document.querySelector(".cvh-row-detail, .cvh-hero p")),
  };
})()`;
type Read = {
  sameRow: boolean;
  fits: boolean;
  stacked: boolean;
  h1: string;
  h2: string | null;
  tile: string | null;
  hero: string | null;
  overflow: number;
  shareAfterChecks: boolean;
  stripe: boolean;
  sideLines: number;
  text: string | null;
};
const MONO = /monospace|Menlo|SF Mono/iu;

describe.skipIf(executablePath === undefined)(
  "the owner deals page header and type (#713 step 8b)",
  () => {
    let browser: Browser;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
    });

    for (const width of [393, 1280])
      it(`at ${width}px the header wraps by width and the headings and numbers are mono`, async () => {
        for (const page of PAGES) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(join(DIR, page)).href);
            const r = (await tab.evaluate(READ)) as Read;
            // One row wherever the title and the tag line fit (Maya's); a longer pair wraps by width and never clips.
            if (width >= 1280 && page === "owner-deals-buyer.html")
              expect(r.sameRow, page).toBe(true);
            else if (width >= 1280) expect(r.fits, page).toBe(true);
            else expect(r.stacked, page).toBe(true);
            expect(r.h1, page).toMatch(MONO);
            if (r.h2 !== null) expect(r.h2, page).toMatch(MONO);
            if (r.tile !== null) expect(r.tile, page).toMatch(MONO);
            // The page never scrolls sideways, the share action sits after the Checks card, a ruled deal has no coloured left stripe, and the
            // other side's result rides on the status line instead of a line of its own.
            expect(r.overflow, page).toBeLessThanOrEqual(0);
            expect(r.shareAfterChecks, page).toBe(true);
            expect(r.stripe, page).toBe(true);
            expect(r.sideLines, page).toBe(0);
            if (r.hero !== null) expect(r.hero, page).toMatch(MONO);
            // Negative control: running text is not mono, so the check can fail.
            if (r.text !== null) expect(r.text, page).not.toMatch(MONO);
          } finally {
            await tab.close();
          }
        }
      });
  },
);
