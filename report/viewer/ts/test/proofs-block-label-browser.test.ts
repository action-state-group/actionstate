// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#1092: the EU Proofs block says the assurance label once, so
// it must stay on screen with the rows it labels, at 393 px too.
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
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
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
  "the Proofs block's assurance label, in a browser (#1092)",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      dir = mkdtempSync(join(tmpdir(), "proofs-label-"));
    });
    afterAll(async () => {
      await browser?.close();
      rmSync(dir, { recursive: true, force: true });
    });

    it.each([393, 1280])(
      "is on screen with a late session's value at %i px",
      async (width) => {
        const file = join(dir, `${width}.html`);
        const core = readFileSync(
          resolve(process.cwd(), "dist", "evidence-graph.iife.js"),
          "utf8",
        );
        const options = JSON.stringify(
          testdata("eu-case-set-week.options.json"),
        ).replace(/</gu, "\\u003c");
        writeFileSync(
          file,
          emitEvidenceGraphHtml(
            testdata("eu-case-set-week.bundle.json"),
            core,
            {
              coreRuntimeSha256: createHash("sha256")
                .update(core)
                .digest("hex"),
              bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${options});`,
            },
          ),
        );
        const page = await browser.newPage({
          viewport: { width, height: 800 },
        });
        await page.goto(pathToFileURL(file).href);
        await page
          .locator('[data-section="report-proofs"] details > summary')
          .first()
          .click();
        const values = page.locator('[data-section="session-proofs"] .asv');
        await values
          .nth((await values.count()) - 5)
          .evaluate((e) => e.scrollIntoView({ block: "center" }));
        const shown = await page.evaluate(() => {
          const label = document.querySelector<HTMLElement>(
            '[data-section="session-proofs"] .asl',
          )!;
          const box = label.getBoundingClientRect();
          const hit = document.elementFromPoint(box.left + 2, box.top + 2);
          const value = document.querySelectorAll<HTMLElement>(
            '[data-section="session-proofs"] .asv',
          );
          const last = value[value.length - 5]!.getBoundingClientRect();
          return {
            valueBelow: last.top >= box.bottom,
            top: box.top,
            bottom: box.bottom,
            right: box.right,
            onTop: hit === label,
          };
        });
        if (process.env.PROOFS_SHOT !== undefined)
          await page.screenshot({
            path: `${process.env.PROOFS_SHOT}/proofs-${width}.png`,
          });
        expect(shown.top).toBeGreaterThanOrEqual(0);
        expect(shown.bottom).toBeLessThan(800);
        expect(shown.onTop).toBe(true);
        expect(shown.valueBelow).toBe(true);
        // #1262: the longer legend wraps at 393 px but stays inside the page
        // and leaves most of the screen to the rows it sits over.
        expect(shown.right).toBeLessThanOrEqual(width);
        expect(shown.bottom - shown.top).toBeLessThan(160);
        await page.close();
      },
    );
  },
);
