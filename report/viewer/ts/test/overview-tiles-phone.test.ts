// SPDX-License-Identifier: Apache-2.0
/**
 * actionstate#3828: at 393 px the Technical details count tiles wrap between
 * tiles; no label breaks in the middle of a word.
 */
import { existsSync } from "node:fs";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { CHECKED_OVERVIEW_CSS } from "../src/technical-details-tree.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}

const executablePath = chromePath();
const LABELS = ["Checks run", "Passed", "Passed in part", "Failed"];
const tiles = LABELS.map(
  (label) => `<div><strong>11</strong><span>${label}</span></div>`,
).join("");

describe.skipIf(executablePath === undefined)("count tiles on a phone", () => {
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

  it("breaks no word of a label, in a card as narrow as the receipt's", async () => {
    const page = await browser.newPage({
      viewport: { width: 393, height: 800 },
    });
    // The card inside a receipt page's margins leaves less than the viewport.
    await page.setContent(
      `<style>body{margin:0;font:16px/1.5 system-ui;overflow-wrap:anywhere}${CHECKED_OVERVIEW_CSS}</style><div style="width:250px"><div class="cv-over-totals">${tiles}</div></div>`,
    );
    const broken = await page.evaluate(() =>
      [...document.querySelectorAll(".cv-over-totals span")].flatMap((span) => {
        const node = span.firstChild!;
        const words = [...node.textContent!.matchAll(/\S+/gu)];
        return words
          .filter((word) => {
            const range = document.createRange();
            range.setStart(node, word.index);
            range.setEnd(node, word.index + word[0].length);
            return range.getClientRects().length > 1;
          })
          .map((word) => word[0]);
      }),
    );
    expect(broken).toEqual([]);
    await page.close();
  });
});
