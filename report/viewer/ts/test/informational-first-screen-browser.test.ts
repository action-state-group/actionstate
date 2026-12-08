// SPDX-License-Identifier: Apache-2.0
// The Outcomes report's first screen and its informational rules
// (capsule-viewer#1044), in a browser at phone and desktop width: the top
// card says its sealed figures count informational rules, an informational
// rule's Not met link says so, a must-have rule's does not, and each link
// still lands on its claim.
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
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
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

const testdata = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8");

describe.skipIf(executablePath === undefined)(
  "informational rules on the Outcomes first screen, in a browser (#1044)",
  () => {
    let browser: Browser;
    let directory: string;
    let page_: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1044-"));
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        write: false,
      });
      const text = testdata("contracts", "example-support-outcomes.json");
      const options = {
        contract: {
          text,
          sha256: createHash("sha256").update(text).digest("hex"),
        },
      };
      page_ = join(directory, "page.html");
      writeFileSync(
        page_,
        emitEvidenceGraphHtml(
          JSON.parse(
            testdata("show-evidence", "monthly-outcome.bundle.json"),
          ) as unknown,
          result.outputFiles[0]!.text,
          {
            bootstrap: `EvidenceGraph.renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
          },
        ),
      );
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    for (const width of [393, 1280])
      it(`at ${width} px: the card says it once, only the informational link is labelled, and each link lands on its claim`, async () => {
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const page = await context.newPage();
        try {
          await page.goto(pathToFileURL(page_).href);
          await page.waitForSelector(".counts-failed a[href]");
          await page.waitForSelector('[data-sealed-counts="informational"]');
          expect(await page.locator("[data-refusal]").count()).toBe(0);
          const note = page.locator('[data-sealed-counts="informational"]');
          expect(await note.count()).toBe(1);
          // On the first screen: the whole sentence, before any scroll.
          const box = (await page
            .locator('.cv-strip [data-sealed-counts="informational"]')
            .boundingBox())!;
          expect(box.y).toBeGreaterThanOrEqual(0);
          expect(box.y + box.height).toBeLessThanOrEqual(900);
          const links = page.locator(".counts-failed a");
          const texts = await links.allTextContents();
          expect(texts.filter((t) => t.includes("Informational"))).toHaveLength(
            1,
          );
          expect(texts.length).toBeGreaterThan(1);
          for (let at = 0; at < texts.length; at++) {
            await page.evaluate(() =>
              (document.activeElement as HTMLElement | null)?.blur(),
            );
            const link = links.nth(at);
            const id = (await link.getAttribute("href"))!.slice(1);
            await link.click();
            await page.waitForFunction((row) => {
              const claim = (document.activeElement as HTMLElement | null)
                ?.dataset.claimRef;
              const claims = JSON.parse(
                document.getElementById(row)!.dataset.notMetClaims!,
              ) as { id: string }[];
              return claims.some((c) => c.id === claim);
            }, id);
          }
          expect(
            await page.evaluate(() => document.documentElement.scrollWidth),
          ).toBe(width);
        } finally {
          await context.close();
        }
      }, 120_000);
  },
);
