// SPDX-License-Identifier: BSD-3-Clause
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { chromium, type Browser } from "playwright-core";
import {
  launchChromium,
  waitForDrawn,
  waitForRendered,
} from "./helpers/hang-ceiling.js";

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

// The browser tests' selector wait (capsule-viewer#1450) and the render-done
// wait of report-case-set-look-browser's open() (capsule-viewer#1456), on
// small pages that draw the way the report page does: the report module's
// section first, the core's section later, the render-done marker last.
describe.skipIf(executablePath === undefined)(
  "browser test waits fail fast on a selector never drawn and wait for the whole render (#1450, #1456)",
  () => {
    let browser: Browser;
    let directory: string;
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1450-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      rmSync(directory, { recursive: true, force: true });
    });

    async function open(script: string) {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        `<!doctype html><body><div id="app"></div><script>${script}</script></body>`,
      );
      const context = await browser.newContext();
      const page = await context.newPage();
      await page.goto(pathToFileURL(file).href);
      return { page, close: () => context.close() };
    }

    it("a selector missing from a page that finished rendering fails with the default 20 s wait, never the old 180 s", async () => {
      const { page, close } = await open(
        `document.getElementById("app").innerHTML = '<section data-section="report-proofs">proofs</section>'; window.__RENDERED__ = true;`,
      );
      try {
        const started = Date.now();
        await expect(
          waitForDrawn(page, "[data-technical-details]"),
        ).rejects.toThrow(
          /finished rendering without drawing \[data-technical-details\]/u,
        );
        expect(Date.now() - started).toBeLessThan(60_000);
      } finally {
        await close();
      }
    }, 150_000);

    it("a page that refused ends the wait at once and the failure names the refusal", async () => {
      const { page, close } = await open(
        `document.getElementById("app").innerHTML = '<div data-refusal="frame-guard"></div>';`,
      );
      try {
        const started = Date.now();
        await expect(waitForDrawn(page, "[data-x]", 500)).rejects.toThrow(
          /it refused: frame-guard/u,
        );
        expect(Date.now() - started).toBeLessThan(30_000);
      } finally {
        await close();
      }
    }, 150_000);

    it("a core section mounted after the module's first one is there when the wait returns (the old wait read between the two)", async () => {
      const { page, close } = await open(
        `const app = document.getElementById("app");
         app.innerHTML = '<section data-section="report-proofs">proofs</section>';
         window.__finish = () => setTimeout(() => {
           app.insertAdjacentHTML("beforeend", '<section data-technical-details>details</section>');
           window.__RENDERED__ = true;
         }, 200);`,
      );
      try {
        // What the old wait returned on: the module's section, drawn first.
        await page.waitForSelector('[data-section="report-proofs"]');
        expect(await page.$("[data-technical-details]")).toBeNull();
        // The rest of the render lands after the test has looked, however slow the machine is.
        await page.evaluate(() =>
          (window as unknown as { __finish: () => void }).__finish(),
        );
        await waitForRendered(page);
        expect(await page.$("[data-technical-details]")).not.toBeNull();
      } finally {
        await close();
      }
    }, 150_000);

    it("a selector drawn late, before the render ends, is waited for", async () => {
      const { page, close } = await open(
        `setTimeout(() => { document.getElementById("app").innerHTML = '<p data-late>late</p>'; window.__RENDERED__ = true; }, 800);`,
      );
      try {
        await waitForDrawn(page, "[data-late]");
        expect(await page.$("[data-late]")).not.toBeNull();
      } finally {
        await close();
      }
    }, 150_000);
  },
);
