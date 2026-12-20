// SPDX-License-Identifier: Apache-2.0
// The ruling step on the ARD ruled receipt (capsule-viewer#989), read in Chromium at 393 and 1440 px: its tint starts clear of the
// round step icon, so the icon never straddles or touches the tint's left edge, and its summary's chevron sits in the title's row,
// above the time and not below its baseline.
import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const PAGE = join(ROOT, "tests", "goldens", "receipt-deal-v1-ard-ruled.html");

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

// In the page: the ruling step's tint edge (its own box, or a shadow that extends it left) against its icon, and where the chevron sits.
const READ = `(() => {
  const li = document.querySelector('[data-receipt-module] .cv-rcpt-step--ruling');
  if (li === null) return null;
  const box = li.getBoundingClientRect();
  const icon = li.querySelector('.cv-rcpt-step__icon').getBoundingClientRect();
  const time = li.querySelector('.cv-rcpt-step__time').getBoundingClientRect();
  const title = li.querySelector('.cv-rcpt-step__title').getBoundingClientRect();
  const cs = getComputedStyle(li);
  // A solid shadow of the tint's own colour, offset left and with no blur, extends the tint that far.
  let reach = 0;
  for (const m of cs.boxShadow.matchAll(/(rgba?\\([^)]*\\))\\s+(-?\\d+(?:\\.\\d+)?)px\\s+(-?\\d+(?:\\.\\d+)?)px\\s+(\\d+(?:\\.\\d+)?)px\\s+(\\d+(?:\\.\\d+)?)px/gu)) {
    // m[1] is the colour: only a shadow of the tint's own colour extends the tint.
    if (m[1] === cs.backgroundColor && parseFloat(m[2]) < 0 && parseFloat(m[4]) === 0 && parseFloat(m[5]) === 0) reach = Math.max(reach, -parseFloat(m[2]));
  }
  const chevron = getComputedStyle(li.querySelector('summary'), '::after');
  const panel = li.closest('.cv-rcpt-panel').getBoundingClientRect();
  return {
    panelLeft: panel.left,
    panelRight: panel.right,
    tintLeft: box.left - reach,
    tintRight: box.right,
    iconLeft: icon.left,
    iconRight: icon.right,
    timeTop: time.top,
    titleBottom: title.bottom,
    chevronRow: chevron.gridRowStart,
    background: cs.backgroundColor,
  };
})()`;

describe.skipIf(executablePath === undefined)(
  "the ruling step's tint and chevron (#989)",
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

    for (const width of [393, 1440]) {
      it(`at ${width} px the tint starts clear of the icon and the chevron is in the title's row`, async () => {
        expect(readFileSync(PAGE, "utf8")).toContain("cv-rcpt-step--ruling");
        const tab = await browser.newPage({
          viewport: { width, height: 900 },
        });
        try {
          await tab.goto(pathToFileURL(PAGE).href);
          const got = (await tab.evaluate(READ)) as {
            panelLeft: number;
            panelRight: number;
            tintLeft: number;
            tintRight: number;
            iconLeft: number;
            iconRight: number;
            timeTop: number;
            titleBottom: number;
            chevronRow: string;
            background: string;
          } | null;
          expect(got, "the ruled page draws a ruling step").not.toBeNull();
          // The tint is a real colour, not transparent.
          expect(got!.background).not.toBe("rgba(0, 0, 0, 0)");
          // The icon is wholly inside the tint, with room to spare at its left (the finding: the tint began at the icon's centre).
          expect(got!.iconLeft - got!.tintLeft).toBeGreaterThanOrEqual(4);
          expect(got!.iconRight).toBeLessThanOrEqual(got!.tintRight);
          // The tint sits evenly in its card: the same gap to the card's edge on the left and the right (#829 hand run F1).
          expect(
            Math.abs(
              got!.tintLeft -
                got!.panelLeft -
                (got!.panelRight - got!.tintRight),
            ),
          ).toBeLessThanOrEqual(1);
          // The chevron is in the summary's first row, the title's, while the time is on the row beneath.
          expect(got!.chevronRow).toBe("1");
          expect(got!.timeTop).toBeGreaterThanOrEqual(got!.titleBottom);
        } finally {
          await tab.close();
        }
      });
    }
  },
);
