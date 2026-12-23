// SPDX-License-Identifier: Apache-2.0
// A History drawn from a shaped input ends on the same Technical details section (capsule-viewer#693), with scripts
// off: one section, 1, 2 and 3, every rung NOT_CHECKED, check rows that open their rungs, one record open at a time.

import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { allPages } from "./helpers/one-viewer-pages.js";

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const SHAPED = /^(historyViewDocument|historyViewHtml|History card) \/ /u;

describe.skipIf(executablePath === undefined)(
  "a shaped History's Technical details in a browser, scripts off (#693)",
  () => {
    let browser: Browser;
    let dir: string;
    const urls: [string, string][] = [];
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-693-history-"));
      for (const page of await allPages()) {
        if (!SHAPED.test(page.name)) continue;
        const file = join(dir, `${urls.length}.html`);
        writeFileSync(file, await page.html());
        urls.push([page.name, pathToFileURL(file).href]);
      }
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    async function open(url: string, width: number): Promise<Page> {
      const context = await browser.newContext({
        viewport: { width, height: 900 },
        javaScriptEnabled: false,
      });
      const tab = await context.newPage();
      await tab.goto(url);
      return tab;
    }

    it("every page has one closed section: 1, 2 and 3, no Terms, every rung NOT_CHECKED, no sideways scroll", async () => {
      expect(urls.length).toBe(77);
      for (const [name, url] of urls) {
        const tab = await open(url, 393);
        const section = tab.locator("[data-technical-details]");
        expect(await section.count(), name).toBe(1);
        const fold = tab.locator('details[data-history="technical"]');
        expect(await fold.getAttribute("open"), name).toBeNull();
        await fold.locator(":scope > summary").click();
        expect(
          await section.locator("h3.td-h .td-n").allTextContents(),
          name,
        ).toEqual(["1", "2", "3"]);
        // A History card page has no verdict, so no judgment rung (#2685).
        const rungs = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11]
          .filter((n) => n !== 10 || !name.startsWith("History card / "))
          .map(String);
        const drawn = (selector: string): Promise<(string | null)[]> =>
          section
            .locator(selector)
            .evaluateAll((els) => els.map((e) => e.getAttribute("data-rung")));
        expect(await drawn("li[data-rung]"), name).toEqual(rungs);
        expect(
          await drawn('li[data-rung][data-rung-status="NOT_CHECKED"]'),
          name,
        ).toEqual(rungs);
        expect(
          await tab.evaluate(
            () => document.documentElement.scrollWidth <= window.innerWidth,
          ),
          name,
        ).toBe(true);
        await tab.context().close();
      }
    });

    it("a check row's link opens the fold and its rung", async () => {
      let followed = 0;
      for (const [name, url] of urls) {
        const tab = await open(url, 1280);
        // A check row that is itself a disclosure is opened first, as a reader does.
        const row = tab
          .locator('[data-section="trust"] li')
          .filter({ has: tab.locator("a[data-opens-rung]") })
          .first();
        if ((await row.count()) === 0) {
          await tab.context().close();
          continue;
        }
        const link = row.locator("a[data-opens-rung]");
        if (!(await link.isVisible()))
          await row.locator("summary").first().click();
        const n = await link.getAttribute("data-opens-rung");
        await link.click();
        const rung = tab.locator(
          `[data-technical-details] li[data-rung="${n}"] > details`,
        );
        await expect
          .poll(() => rung.getAttribute("open"), { message: name })
          .not.toBeNull();
        followed++;
        await tab.context().close();
      }
      expect(followed).toBeGreaterThan(20);
    });

    it("one record open at a time", async () => {
      let tried = 0;
      for (const [name, url] of urls) {
        const tab = await open(url, 1280);
        const rows = tab.locator("[data-technical-details] details.td-rec");
        if ((await rows.count()) > 1) {
          await tab
            .locator('details[data-history="technical"] > summary')
            .click();
          await rows.nth(0).locator("summary").click();
          await rows.nth(1).locator("summary").click();
          expect(await rows.nth(0).getAttribute("open"), name).toBeNull();
          expect(await rows.nth(1).getAttribute("open"), name).not.toBeNull();
          tried++;
        }
        await tab.context().close();
      }
      expect(tried).toBeGreaterThan(10);
    });
  },
);
