// SPDX-License-Identifier: BSD-3-Clause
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
import { JSDOM } from "jsdom";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { buildPresentation } from "./helpers/eu-build.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// capsule-viewer#245: on a page that runs no script, a case card is shown
// when the page is opened at its `#case-<case id>` address
// (docs/design/report-views.md "Case address"); since capsule-viewer#801 the
// card is in All obligations' list, and the address shows it from any view.

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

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
  "static page opened at a case address",
  () => {
    let browser: Browser;
    let directory = "";
    let runtime: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-case-target-"));
      browser = await launchChromium({ executablePath: executablePath! });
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
      runtime = result.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    for (const name of ["compliance-bundle.json"])
      it(`${name}: a card in All obligations is shown at its address, also from another view, and hidden at no address`, async () => {
        const { bundle } = await sealEvidenceBundle(
          JSON.parse(
            readFileSync(
              resolve(import.meta.dirname, "testdata", name),
              "utf8",
            ),
          ),
        );
        const built = await buildPresentation(bundle, {
          presentation: "auto",
          audience: "*",
          runtime: { code: runtime },
          format: "static",
        });
        if (built.format !== "static") throw new Error("static expected");
        // The address sits in the card's body slot (#963), the card in All
        // obligations' conversation list (capsule-viewer#801): a fragment
        // lands inside the closed card, inside the view's toggle, which the
        // browser opens to show it.
        const parsed = new JSDOM(built.html).window.document;
        const card = parsed.querySelector(
          '[data-view-panel="all"] [data-view-conversations] [data-case] > [data-case-slot][id]',
        );
        if (card === null) throw new Error("no card in All obligations");
        // A group's own address in another view (By contact's first).
        const group = parsed.querySelector(
          '[data-view-panel="contact"] .vs-group[id]',
        );
        if (group === null) throw new Error("no group in By contact");
        const path = join(directory, `${name}.html`);
        writeFileSync(path, built.html);

        const shown = async (
          hash: string,
          id: string,
          before?: string,
        ): Promise<boolean> => {
          const context = await browser.newContext({
            javaScriptEnabled: false,
          });
          try {
            const page = await context.newPage();
            await page.goto(pathToFileURL(path).href);
            await page.locator('[data-first-fold="full"] > summary').click();
            // A reader who opened another view first.
            if (before !== undefined)
              await page
                .locator(
                  `[data-viewset] > details[data-view-choice="${before}"] > summary`,
                )
                .click();
            if (hash !== "")
              await page.goto(`${pathToFileURL(path).href}${hash}`);
            return await page
              .locator(`[id="${id}"]`)
              // checkVisibility, not a box's height: a closed <details> hides
              // its content by content-visibility, where a forced layout
              // can still report a height.
              .evaluate((el) => el.checkVisibility());
          } finally {
            await context.close();
          }
        };
        expect(await shown("", card.id), "static, no address").toBe(false);
        expect(
          await shown(`#${card.id}`, card.id),
          "static, at the address",
        ).toBe(true);
        expect(
          await shown(`#${card.id}`, card.id, "contact"),
          "static, from By contact",
        ).toBe(true);
        expect(await shown(`#${group.id}`, group.id), "static, a group").toBe(
          true,
        );

        // Printing from another view still prints All obligations' cards,
        // the page's one copy of each (#1281).
        const printed = await browser.newContext({ javaScriptEnabled: false });
        try {
          const page = await printed.newPage();
          await page.goto(pathToFileURL(path).href);
          await page.locator('[data-first-fold="full"] > summary').click();
          await page
            .locator(
              '[data-viewset] > details[data-view-choice="contact"] > summary',
            )
            .click();
          await page.emulateMedia({ media: "print" });
          expect(
            await page
              .locator(`[id="${card.id}"]`)
              .evaluate((el) => el.checkVisibility()),
            "static, printed from By contact",
          ).toBe(true);
        } finally {
          await printed.close();
        }

        // The scripted page: the address shows All obligations again from
        // another view and opens the card.
        const scripted = await buildPresentation(bundle, {
          presentation: "auto",
          audience: "*",
          runtime: { code: runtime },
          format: "html",
        });
        if (scripted.format !== "html") throw new Error("html expected");
        const scriptedPath = join(directory, `scripted-${name}.html`);
        writeFileSync(scriptedPath, scripted.html);
        const context = await browser.newContext();
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(scriptedPath).href);
          await page.locator('[data-first-fold="full"] > summary').click();
          const target = page.locator(`[id="${card.id}"]`);
          await target.waitFor({ state: "attached" });
          const visible = (): Promise<boolean> =>
            target.evaluate((el) => el.checkVisibility());
          expect(await visible(), "scripted, on open").toBe(false);
          await page
            .locator('[data-viewset] [data-view-pick] input[value="contact"]')
            .check();
          expect(await visible(), "scripted, By contact").toBe(false);
          await page.evaluate(() =>
            window.dispatchEvent(new Event("beforeprint")),
          );
          await page.emulateMedia({ media: "print" });
          expect(await visible(), "scripted, printed from By contact").toBe(
            true,
          );
          await page.evaluate(() =>
            window.dispatchEvent(new Event("afterprint")),
          );
          await page.emulateMedia({ media: "screen" });
          expect(await visible(), "scripted, after printing").toBe(false);
          await page.evaluate((id) => {
            location.hash = id;
          }, card.id);
          await page.waitForFunction(
            (id) => document.getElementById(id)?.checkVisibility() === true,
            card.id,
          );
          expect(await visible()).toBe(true);
          expect(
            await page
              .locator('[data-viewset] [data-view-pick] input[value="all"]')
              .isChecked(),
          ).toBe(true);
        } finally {
          await context.close();
        }
      });
  },
);
