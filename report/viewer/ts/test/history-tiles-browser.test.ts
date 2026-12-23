// #2786: an odd last stat tile takes the whole row, never a row half empty.
import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { historyViewDocument } from "../src/history-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const { cases } = JSON.parse(
  readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
) as { cases: Record<string, unknown> };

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
  "the History stat tiles (#2786)",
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
      it(`the third tile spans the row at ${width} px`, async () => {
        const page = await browser.newPage({
          viewport: { width, height: 900 },
        });
        await page.setContent(historyViewDocument(cases["owner-deals-v5"]));
        const [first, second, third] = await page.$$eval(
          ".cvh-tiles > .cvh-tile",
          (tiles) => tiles.map((t) => t.getBoundingClientRect().width),
        );
        expect(third).toBeGreaterThan(first! + second! - 1);
        await page.close();
      });
  },
);
