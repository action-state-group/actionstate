// SPDX-License-Identifier: Apache-2.0
/**
 * actionstate#4187: at 390 px a claim id breaks only after a `.` or `_`, and
 * the Fingerprint label stands clear of its Copy button.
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

describe.skipIf(executablePath === undefined)("the report on a phone", () => {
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

  it("keeps a gap between the Fingerprint label and Copy where they share a narrow line", async () => {
    const page = await browser.newPage({
      viewport: { width: 390, height: 800 },
    });
    await page.setContent(
      `<style>body{margin:0;font:16px/1.5 system-ui}${CHECKED_OVERVIEW_CSS}</style><div style="width:230px"><div class="cv-over-bar"><b>Bundle digest · Fingerprint</b><button class="cv-over-copy">Copy</button></div></div>`,
    );
    const gap = await page.evaluate(() => {
      // As wide as the label and the button on one line, and no wider: the
      // width at which the two touched.
      const label = document.querySelector("b")!;
      const button = document.querySelector("button")!;
      const box = document.querySelector("body > div") as HTMLElement;
      box.style.width = "max-content";
      const width = label.getBoundingClientRect().width;
      box.style.width = `${Math.ceil(width + button.offsetWidth) + 2}px`;
      const range = document.createRange();
      range.selectNodeContents(label);
      const right = Math.max(
        ...[...range.getClientRects()].map((r) => r.right),
      );
      return button.getBoundingClientRect().left - right;
    });
    expect(gap).toBeGreaterThanOrEqual(8);
    await page.close();
  });
});
