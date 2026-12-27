// SPDX-License-Identifier: BSD-3-Clause
// The plain Evidence result page on a phone: its claims table is read without
// scrolling sideways, a long requirement and every cell included (#3104).

import { openFirstFold } from "./helpers/open-first-fold.js";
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
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const LONG = `req-${"unbroken".repeat(20)}`;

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
      // The fixture with a requirement no line can break.
      const source = JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
          "utf8",
        ).replaceAll('"req-1"', JSON.stringify(LONG)),
      ) as Record<string, unknown>;
      const { bundle } = await sealEvidenceBundle(source);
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

    it.each([
      [393, 852],
      [1280, 900],
    ])(
      "still fits %i px with any claim opened",
      async (width, height) => {
        const context = await browser.newContext({
          viewport: { width, height },
        });
        try {
          const page = await context.newPage();
          await page.addInitScript(openFirstFold);
          await page.goto(pathToFileURL(file).href);
          const buttons = page.locator(
            'table[data-claims="rows"] button[data-claim-id]',
          );
          await buttons.first().waitFor();
          const count = await buttons.count();
          expect(count).toBeGreaterThan(0);
          for (let i = 0; i < count; i++) {
            await buttons.nth(i).click();
            const wide = await page.evaluate(
              (limit) => ({
                page: document.documentElement.scrollWidth,
                outside: [...document.querySelectorAll("body *")]
                  .filter((e) => e.getBoundingClientRect().right > limit + 0.5)
                  .map(
                    (e) => `${e.tagName} ${(e.textContent ?? "").slice(0, 30)}`,
                  )
                  .slice(0, 6),
              }),
              width,
            );
            expect(wide.outside).toEqual([]);
            expect(wide.page).toBeLessThanOrEqual(width);
          }
        } finally {
          await context.close();
        }
      },
      120_000,
    );

    it.each([393, 768, 1280])(
      "breaks no ordinary word mid-word at %i px beside an unbroken id",
      async (width) => {
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        try {
          const page = await context.newPage();
          await page.addInitScript(openFirstFold);
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector('table[data-claims="rows"]');
          const measured = await page.evaluate(() => {
            const table = document.querySelector('table[data-claims="rows"]')!;
            const walker = document.createTreeWalker(
              table,
              NodeFilter.SHOW_TEXT,
            );
            const broken: string[] = [];
            let words = 0;
            for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
              for (const m of n.textContent!.matchAll(/[^\s-]+/g)) {
                if (m[0].includes("unbroken")) continue;
                const range = document.createRange();
                range.setStart(n, m.index);
                range.setEnd(n, m.index + m[0].length);
                words++;
                if (range.getClientRects().length > 1) broken.push(m[0]);
              }
            }
            return {
              words,
              broken,
              page: document.documentElement.scrollWidth,
              table: table.getBoundingClientRect().right,
            };
          });
          // A header row on a wide screen, none where the cells stack (#3657).
          const headers = await page
            .locator('table[data-claims="rows"] th:visible')
            .allTextContents();
          expect(headers).toEqual(
            width <= 600
              ? []
              : [
                  "claim",
                  "requirement",
                  "sufficiency",
                  "verdict",
                  "tier",
                  "grade",
                  "type",
                ],
          );
          expect(measured.words).toBeGreaterThan(10);
          expect(measured.broken).toEqual([]);
          expect(measured.page).toBeLessThanOrEqual(width);
          expect(measured.table).toBeLessThanOrEqual(width);
        } finally {
          await context.close();
        }
      },
      120_000,
    );

    it("fits 393 px, every cell inside the screen", async () => {
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      try {
        const page = await context.newPage();
        await page.addInitScript(openFirstFold);
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector('table[data-claims="rows"]');
        const measured = await page.evaluate(() => {
          const table = document.querySelector<HTMLElement>(
            'table[data-claims="rows"]',
          )!;
          const cells = [...table.querySelectorAll("td")];
          const row = table.querySelector("tr[data-claim-row]")!;
          return {
            roles: [table, row, row.firstElementChild!].map((e) =>
              e.getAttribute("role"),
            ),
            text: table.textContent,
            labels: [...row.querySelectorAll("td")].map(
              (td) => getComputedStyle(td, "::before").content,
            ),
            hidden: cells.filter((td) => td.getBoundingClientRect().width === 0)
              .length,
            page: document.documentElement.scrollWidth,
            cells: cells.length,
            outside: cells
              .filter((td) => {
                const r = td.getBoundingClientRect();
                return r.left < 0 || r.right > 393.5;
              })
              .map((td) => td.textContent),
            clipped: cells
              .filter((td) => td.scrollWidth > td.clientWidth + 1)
              .map((td) => td.textContent),
          };
        });
        expect(measured.cells).toBeGreaterThan(0);
        expect(measured.roles).toEqual(["table", "row", "cell"]);
        expect(measured.text).toContain(LONG);
        expect(measured.hidden).toBe(0);
        // Each value says which field it is (the id is its own button).
        expect(measured.labels.slice(1)).toEqual(
          [
            "requirement",
            "sufficiency",
            "verdict",
            "tier",
            "grade",
            "type",
          ].map((field) => `"${field}: "`),
        );
        expect(measured.outside).toEqual([]);
        expect(measured.clipped).toEqual([]);
        expect(measured.page).toBeLessThanOrEqual(393);
      } finally {
        await context.close();
      }
    }, 120_000);
  },
);
