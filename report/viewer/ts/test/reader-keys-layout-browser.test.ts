// SPDX-License-Identifier: BSD-3-Clause
// A receipt signed with ML-DSA: the note about the public key and its button keep the receipt card's
// column, and a date in an approval line stays on one line.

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
import { escapeJsonForHtmlScript } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { coreRuntime, hex, receiptModule } from "./helpers/one-viewer-pages.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const read = (name: string): unknown =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  );

describe.skipIf(executablePath === undefined)(
  "an ML-DSA receipt's layout",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-mldsa-layout-"));
      const core = await coreRuntime();
      const options = {
        depth: "L2",
        verifierReport: read("mldsa-keep-copy.verify.json"),
        approvalNotes: [
          "You approved these rules in chat on 2026-12-25 CST, and your agent recorded it.",
        ],
        candidateKeys: read("mldsa-keep-copy.keys.json"),
        candidateKeysSource: "page",
      };
      const html = await emitEvidenceGraphHtml(
        read("mldsa-keep-copy.bundle.json") as never,
        core,
        {
          coreRuntimeSha256: hex(core),
          modules: [receiptModule("deal")],
          bootstrap: `const o = ${escapeJsonForHtmlScript(JSON.stringify(options))}; o.candidateKeys = o.candidateKeys.map((k) => ({ ...k, pub: new Uint8Array(k.pub) })); renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, o);`,
        },
      );
      file = join(directory, "page.html");
      writeFileSync(file, html);
      browser = await launchChromium({ executablePath: executablePath! });
    }, 120_000);

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    it.each([393, 1280])(
      "at %i px keeps the note in the card's column and the date whole",
      async (width) => {
        const context = await browser.newContext({
          viewport: { width, height: 852 },
        });
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector("[data-reader-key] p");
          await page.waitForSelector("[data-approval-note]");
          const edges = await page.evaluate(() => {
            const box = (s: string) =>
              document.querySelector(s)!.getBoundingClientRect();
            const note = box("[data-reader-key]");
            const card = box("[data-receipt-module]");
            const button = box("[data-reader-key] button");
            const date = document.querySelector("[data-approval-note] span")!;
            return {
              left: Math.round(note.left - card.left),
              right: Math.round(card.right - note.right),
              buttonLeft: Math.round(button.left - card.left),
              buttonRight: Math.round(card.right - button.right),
              dateLines: date.getClientRects().length,
              sideways:
                document.documentElement.scrollWidth - window.innerWidth,
            };
          });
          expect(edges.left).toBeGreaterThanOrEqual(-1);
          expect(edges.right).toBeGreaterThanOrEqual(-1);
          expect(edges.buttonLeft).toBeGreaterThanOrEqual(-1);
          expect(edges.buttonRight).toBeGreaterThanOrEqual(-1);
          expect(edges.dateLines).toBe(1);
          expect(edges.sideways).toBeLessThanOrEqual(0);
        } finally {
          await context.close();
        }
      },
      120_000,
    );
  },
);
