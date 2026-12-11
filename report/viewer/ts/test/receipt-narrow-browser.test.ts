// SPDX-License-Identifier: Apache-2.0
/**
 * capsule-viewer#1361 and #1352: the deal receipt in narrow windows and under
 * a large root font, measured in Chrome or Chromium on the checked-in page
 * (test/goldens/receipt/both-sides-checked.html, which the real runtime drew).
 */
import { existsSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const PAGE = pathToFileURL(
  join(process.cwd(), "test", "goldens", "receipt", "both-sides-checked.html"),
).href;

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

let browser: Browser;
beforeAll(async () => {
  if (executablePath === undefined) return;
  browser = await launchChromium({
    executablePath,
    args: ["--use-mock-keychain", "--password-store=basic"],
  });
});
afterAll(async () => {
  await browser?.close();
});

async function measure(width: number, rootFont: number) {
  const page = await browser.newPage({ viewport: { width, height: 1000 } });
  await page.goto(PAGE);
  await page.addStyleTag({ content: `html{font-size:${rootFont}px}` });
  const found = await page.evaluate(() => {
    document.querySelectorAll("details").forEach((d) => (d.open = true));
    const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
    const badges = document.querySelector(".cv-rcpt-circles .cv-rcpt-badges")!;
    return {
      scrollWidth: document.documentElement.scrollWidth,
      columns: getComputedStyle(badges).gridTemplateColumns.split(" ").length,
      captions: [
        ...new Set(
          all(".cv-rcpt-circle__name + .cv-rcpt-sr").map((e) =>
            parseFloat(getComputedStyle(e).fontSize),
          ),
        ),
      ],
      squeezed: all(".cv-rcpt-sealed dd")
        .filter((e) => e.getClientRects().length > 0)
        .map((e) => e.getBoundingClientRect().width)
        .filter(
          (w) =>
            w <
            3 * parseFloat(getComputedStyle(document.documentElement).fontSize),
        ),
    };
  });
  await page.close();
  return found;
}

describe.skipIf(executablePath === undefined)(
  "the deal receipt at narrow widths",
  () => {
    it.each([
      [480, 24, 3],
      [393, 16, 3],
      [320, 16, 3],
      [320, 24, 1],
    ])(
      "%ipx at a %ipx root font: fits, one caption size, readable values",
      async (width, rootFont, columns) => {
        const found = await measure(width, rootFont);
        expect(found.scrollWidth).toBe(width);
        expect(found.columns).toBe(columns);
        expect(found.captions).toHaveLength(1);
        expect(found.squeezed).toEqual([]);
      },
    );
  },
);
