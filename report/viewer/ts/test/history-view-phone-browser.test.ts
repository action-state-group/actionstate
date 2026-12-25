// SPDX-License-Identifier: Apache-2.0
// The History page at a phone's width (actionstate#3230): the "sample · not counted" pill stays on one line. Read in
// Chromium at 393 px over every committed History golden that draws the pill, so no layout there may break it.
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const DIR = join(
  dirname(fileURLToPath(import.meta.url)),
  "goldens",
  "history-view",
);
const PAGES = readdirSync(DIR).filter(
  (f) =>
    f.endsWith(".html") &&
    readFileSync(join(DIR, f), "utf8").includes('class="cvh-sample-tag"'),
);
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

describe.skipIf(executablePath === undefined)(
  "the sample pill at 393 px (#3230)",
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

    it("finds goldens that draw the pill", () => {
      expect(PAGES.length).toBeGreaterThan(0);
    });

    it("stays on one line on every one of them", async () => {
      const page = await browser.newPage({
        viewport: { width: 393, height: 800 },
      });
      const wrapped: string[] = [];
      for (const name of PAGES) {
        await page.goto(pathToFileURL(join(DIR, name)).href);
        // Folded rows hide their pill: open them all, so each pill is laid out and read.
        const lines: number[] = await page.evaluate(`(() => {
        document.querySelectorAll("details").forEach((d) => { d.open = true; });
        return [...document.querySelectorAll(".cvh-sample-tag")].map((e) => e.getClientRects().length);
      })()`);
        if (lines.some((n) => n > 1)) wrapped.push(name);
      }
      await page.close();
      expect(wrapped).toEqual([]);
    });
  },
);
