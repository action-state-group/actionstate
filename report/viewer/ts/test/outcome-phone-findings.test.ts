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

// actionstate#4151: on a phone the line under a conversation, which says which
// rules were not met, can be read whole.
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
  "the line under a conversation on a phone",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-phone-findings-"));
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
      const bundle = await sealed(CASES.find((c) => c.name === "outcome")!);
      file = join(directory, "page.html");
      // The report styles apply under the case-set notice, which report/go adds after #app, as on
      // the published report.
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

    it("is not cut to one line at 390 px", async () => {
      const context = await browser.newContext({
        viewport: { width: 390, height: 844 },
      });
      try {
        const page = await context.newPage();
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector(".conv-h .cwhy", { state: "attached" });
        const cut = await page.evaluate(() => {
          for (const d of document.querySelectorAll("details")) d.open = true;
          return [...document.querySelectorAll<HTMLElement>(".conv-h .cwhy")]
            .map((why) => {
              // As long as the published reports' lines, which name several rules.
              why.textContent =
                "not met: Can and cannot match the policy, ".repeat(6);
              return { shown: why.clientHeight, whole: why.scrollHeight };
            })
            .filter((h) => h.shown > 0);
        });
        expect(cut.length).toBeGreaterThan(0);
        expect(cut.filter((h) => h.whole > h.shown + 1)).toEqual([]);
      } finally {
        await context.close();
      }
    });
  },
);
