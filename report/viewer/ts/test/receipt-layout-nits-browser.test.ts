// SPDX-License-Identifier: BSD-3-Clause
// The deal receipt on a phone: the three stamps' second lines stand level,
// though one stamp's name takes two lines (#2909).

import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { visualPages } from "./helpers/visual-pages.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "the deal receipt's stamps on a phone",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-2909-"));
      const page = (await visualPages()).find((p) => p.id === "receipt-deal")!;
      file = join(directory, "page.html");
      writeFileSync(file, await page.html("light"));
      browser = await launchChromium({ executablePath: executablePath! });
    }, 120_000);

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    it.each([320, 393])(
      "at %i px keeps the second lines level",
      async (width) => {
        const context = await browser.newContext({
          viewport: { width, height: 852 },
        });
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector(".cv-rcpt-circle__name");
          const tops = await page.$$eval(
            ".cv-rcpt-circle__name + .cv-rcpt-sr",
            (lines) =>
              lines.map((l) => Math.round(l.getBoundingClientRect().top)),
          );
          expect(tops).toHaveLength(3);
          expect(new Set(tops).size).toBe(1);
        } finally {
          await context.close();
        }
      },
      120_000,
    );
  },
);
