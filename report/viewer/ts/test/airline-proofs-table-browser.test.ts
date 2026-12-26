// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#1222: on a phone the airline week's per-case Proofs table
// stacks each row under its column heads, so no column hides sideways and no
// row grows tall behind a hidden one; a desktop keeps the table.
import { createHash } from "node:crypto";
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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

describe.skipIf(executablePath === undefined)(
  "the Proofs block's per-case table, in a browser (#1222)",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      dir = mkdtempSync(join(tmpdir(), "proofs-table-"));
    });
    afterAll(async () => {
      await browser?.close();
      rmSync(dir, { recursive: true, force: true });
    });

    const open = async (week: string, width: number): Promise<Page> => {
      const file = join(dir, `${week}-${width}.html`);
      const core = readFileSync(
        resolve(process.cwd(), "dist", "evidence-graph.iife.js"),
        "utf8",
      );
      const options = JSON.stringify(testdata(`${week}.options.json`)).replace(
        /</gu,
        "\\u003c",
      );
      writeFileSync(
        file,
        emitEvidenceGraphHtml(testdata(`${week}.bundle.json`), core, {
          coreRuntimeSha256: createHash("sha256").update(core).digest("hex"),
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${options});`,
        }),
      );
      const page = await browser.newPage({ viewport: { width, height: 800 } });
      await page.goto(pathToFileURL(file).href);
      // A rule report is behind the first screen's fold (actionstate#3307).
      await page.waitForSelector('[data-section="report-proofs"]', {
        state: "attached",
      });
      for (const fold of await page
        .locator('[data-first-fold="full"] > summary')
        .all())
        await fold.click();
      await page
        .locator('[data-section="report-proofs"] details > summary')
        .first()
        .click();
      await page.evaluate(() => {
        for (const d of document.querySelectorAll<HTMLDetailsElement>(
          '[data-section="report-proofs"] details',
        ))
          d.open = true;
      });
      // Each body is built after its toggle, so wait for what is measured.
      await page
        .locator(
          'table.crit.pft tbody td, [data-section="session-proofs"] .asv',
        )
        .first()
        .waitFor();
      if (process.env.PROOFS_SHOT !== undefined) {
        const table = page.locator(
          "table.crit.pft, [data-section=session-proofs]",
        );
        await table.first().evaluate((e) => e.scrollIntoView());
        await page.screenshot({
          path: `${process.env.PROOFS_SHOT}/${week}-${width}.png`,
        });
      }
      return page;
    };

    const measure = (page: Page) =>
      page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>("table.crit.pft")].map(
          (t) => {
            const box = t.parentElement!;
            const heads = [...t.querySelectorAll("th")].map(
              (h) => h.textContent,
            );
            return {
              display: getComputedStyle(t).display,
              headWidth: t.querySelector("thead")!.getBoundingClientRect()
                .width,
              hidden: box.scrollWidth - box.clientWidth,
              shown: t.checkVisibility(),
              rows: [...t.querySelectorAll("tbody tr")].map((tr) => ({
                height: tr.getBoundingClientRect().height,
                cells: [...tr.querySelectorAll<HTMLElement>("td")].map(
                  (td, i) => ({
                    label: getComputedStyle(td, "::before").content,
                    head: heads[i],
                    clipped:
                      td.scrollWidth > td.clientWidth + 1 ||
                      td.getBoundingClientRect().right >
                        box.getBoundingClientRect().right + 1,
                  }),
                ),
              })),
            };
          },
        ),
      );

    it("stacks each row under its column heads at 393 px", async () => {
      const page = await open("airline-case-set-week", 393);
      const tables = await measure(page);
      expect(tables.length).toBeGreaterThan(0);
      for (const table of tables) {
        expect(table.display).toBe("block");
        expect(table.shown).toBe(true);
        expect(table.headWidth).toBeLessThanOrEqual(1);
        expect(table.hidden).toBeLessThanOrEqual(1);
        expect(table.rows.length).toBeGreaterThan(0);
        for (const row of table.rows) {
          // The hidden-column layout drew 840 to 990 px rows.
          expect(row.height).toBeGreaterThan(100);
          expect(row.height).toBeLessThan(600);
          expect(row.cells).toHaveLength(6);
          for (const cell of row.cells) {
            expect(cell.label).toBe(JSON.stringify(cell.head));
            expect(cell.clipped).toBe(false);
          }
        }
      }
      await page.close();
    });

    // A host's pack may give a column a longer head than "P".
    it("wraps a long column head at 393 px", async () => {
      const page = await open("airline-case-set-week", 393);
      const hidden = await page.evaluate(() => {
        const cell = document.querySelector<HTMLElement>(
          "table.crit.pft td.n",
        )!;
        cell.dataset.head = "probability of the sealed verdict ".repeat(4);
        const box = cell.closest("table")!.parentElement!;
        return box.scrollWidth - box.clientWidth;
      });
      expect(hidden).toBeLessThanOrEqual(1);
      await page.close();
    });

    it("keeps the table at 1280 px", async () => {
      const page = await open("airline-case-set-week", 1280);
      const tables = await measure(page);
      expect(tables.length).toBeGreaterThan(0);
      for (const table of tables) {
        expect(table.display).toBe("table");
        expect(table.headWidth).toBeGreaterThan(500);
        expect(table.hidden).toBeLessThanOrEqual(1);
        for (const row of table.rows) {
          expect(row.height).toBeLessThan(200);
          for (const cell of row.cells) expect(cell.label).toBe("none");
        }
      }
      await page.close();
    });

    it.each([393, 1280])(
      "leaves the EU week's session Proofs unchanged at %i px",
      async (width) => {
        const page = await open("eu-case-set-week", width);
        expect(await page.locator("table.crit.pft").count()).toBe(0);
        expect(
          await page.evaluate(() => {
            const proofs = document.querySelector<HTMLElement>(
              '[data-section="session-proofs"]',
            )!;
            return proofs.scrollWidth - proofs.clientWidth;
          }),
        ).toBeLessThanOrEqual(1);
        // This week seals no free-text rationale, so only Assurance is read.
        expect(
          await page
            .locator('[data-section="session-proofs"] .asv')
            .first()
            .isVisible(),
        ).toBe(true);
        await page.close();
      },
    );
  },
);
