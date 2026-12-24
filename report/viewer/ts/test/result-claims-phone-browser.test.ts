// SPDX-License-Identifier: BSD-3-Clause
// The plain Evidence result page on a phone: its claims table is read without
// scrolling sideways, a long requirement and every cell included (#3104).

import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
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
  "the Evidence result's claims table on a phone",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-3104-"));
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
      const bundle = JSON.parse(
        readFileSync(
          resolve(
            process.cwd(),
            "test",
            "testdata",
            "result-root-bundle.sealed.json",
          ),
          "utf8",
        ),
      ) as unknown;
      file = join(directory, "page.html");
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, result.outputFiles[0]!.text),
      );
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    it("fits 393 px, every cell inside the screen", async () => {
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      try {
        const page = await context.newPage();
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector('table[data-claims="rows"]');
        const measured = await page.evaluate(() => {
          const table = document.querySelector<HTMLElement>(
            'table[data-claims="rows"]',
          )!;
          const cells = [...table.querySelectorAll("td")];
          return {
            page: document.documentElement.scrollWidth,
            cells: cells.length,
            outside: cells
              .filter((td) => {
                const r = td.getBoundingClientRect();
                return r.width > 0 && (r.left < 0 || r.right > 393.5);
              })
              .map((td) => td.textContent),
            clipped: cells
              .filter((td) => td.scrollWidth > td.clientWidth + 1)
              .map((td) => td.textContent),
          };
        });
        expect(measured.cells).toBeGreaterThan(0);
        expect(measured.outside).toEqual([]);
        expect(measured.clipped).toEqual([]);
        expect(measured.page).toBeLessThanOrEqual(393);
      } finally {
        await context.close();
      }
    }, 120_000);
  },
);
