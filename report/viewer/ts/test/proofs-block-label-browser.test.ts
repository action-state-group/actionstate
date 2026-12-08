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
          return { top: box.top, bottom: box.bottom, onTop: hit === label };
        });
        if (process.env.PROOFS_SHOT !== undefined)
          await page.screenshot({
            path: `${process.env.PROOFS_SHOT}/proofs-${width}.png`,
          });
        expect(shown.top).toBeGreaterThanOrEqual(0);
        expect(shown.bottom).toBeLessThan(800);
        expect(shown.onTop).toBe(true);
        // #1220: What ran states the claims' pin, and the withheld wording
        // is said once in Obligation details.
        const proofs = await page
          .locator('[data-section="report-proofs"]')
          .innerText();
        expect(proofs).not.toContain("no judged sessions cited");
        expect(proofs).toContain("stated by the producer on its claims");
        // The pin line's words are not cut mid-word.
        expect(
          await page
            .locator("dd[data-pin-stated]")
            .evaluate((e) => getComputedStyle(e).wordBreak),
        ).toBe("normal");
        const details = await page
          .locator('[data-section="obligation-detail"]')
          .textContent();
        expect(
          details!.split("cannot show the wording of any rule").length - 1,
        ).toBe(1);
        await page.close();
      },
    );
  },
);
