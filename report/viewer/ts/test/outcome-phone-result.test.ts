// SPDX-License-Identifier: BSD-3-Clause
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { CASES, sealed } from "./helpers/contract-report-cases.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// actionstate-site#482: a phone reader sees what Met, Missed and Could not
// decide mean for a conversation and opens the conversations behind each.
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
  "the Outcomes report's Result section on a phone",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-phone-result-"));
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        footer: {
          js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
        },
        write: false,
      });
      // The fixture holds one met, two missed and one undecided conversation.
      const bundle = await sealed(CASES.find((c) => c.name === "outcome")!);
      file = join(directory, "page.html");
      // The section was hidden only under the case-set notice, which report/go adds after #app
      // on a case-set page, as the published report is.
      const html = emitEvidenceGraphHtml(bundle, result.outputFiles[0]!.text, {
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, {});`,
      });
      const app = '<div id="app"></div>';
      expect(html).toContain(app);
      writeFileSync(
        file,
        html.replace(
          app,
          () =>
            `${app}<div class="aac-banner" data-case-set="4" role="status"><strong>Covers 4 cases</strong></div>`,
        ),
      );
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    it("shows each definition and opens its conversations at 393 px", async () => {
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      try {
        const page = await context.newPage();
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector('[data-section="lines"]', {
          state: "attached",
        });
        for (const [key, count] of [
          ["resolved", 1],
          ["missed", 2],
          ["undecided", 1],
        ] as const) {
          const row = page.locator(`table.lines tr[data-line="${key}"]`);
          expect(await row.locator(".desc > small").isVisible(), key).toBe(
            true,
          );
          await row.locator("details > summary").first().click();
          const conversations = row.locator("details[open] .conv-row");
          // The drill draws its rows when it opens.
          await expect
            .poll(() => conversations.count(), { message: key })
            .toBe(count);
          expect(await conversations.first().isVisible(), key).toBe(true);
          // The sheet hides what overflows it, so the page's width alone would not tell.
          const cut = await row.evaluate((tr) => {
            const sheet = tr.closest(".sheet")!.getBoundingClientRect();
            return [...tr.querySelectorAll("*")]
              .filter((el) => {
                const box = el.getBoundingClientRect();
                return (
                  box.width > 0 &&
                  (box.right > sheet.right + 0.5 || box.left < sheet.left - 0.5)
                );
              })
              .map((el) => `${el.tagName}.${el.className}`);
          });
          expect(cut, key).toEqual([]);
        }
        expect(
          await page.evaluate(() => document.documentElement.scrollWidth),
        ).toBeLessThanOrEqual(393);
      } finally {
        await context.close();
      }
    });
  },
);
