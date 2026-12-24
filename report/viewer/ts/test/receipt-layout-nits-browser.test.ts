// SPDX-License-Identifier: BSD-3-Clause
// The deal receipt on a phone: the three stamps' second lines stand level,
// though one stamp's name takes two lines (#2909).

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
import { visualPages } from "./helpers/visual-pages.js";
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
  "the deal receipt's stamps on a phone",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-2909-"));
      const page = (await visualPages()).find((p) => p.id === "receipt-deal")!;
      file = join(directory, "page.html");
      writeFileSync(file, await page.html("light"));
      browser = await launchChromium({ executablePath: executablePath! });
    }, 120_000);

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    it("ends each check line with a semicolon, not a comma", async () => {
      // A mesh payer's page with no outside verifier's report: the page's own
      // check, its lines said one by one.
      const viewer = (...parts: string[]): string =>
        readFileSync(resolve(process.cwd(), "..", ...parts), "utf8");
      const runtime = (
        await build({
          entryPoints: ["src/browser.ts"],
          bundle: true,
          format: "iife",
          globalName: "EvidenceGraph",
          footer: {
            js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
          },
          write: false,
        })
      ).outputFiles[0]!.text;
      const code = viewer("go", "receipt", "receipt_unilateral.js");
      const manifest = JSON.parse(
        viewer("go", "receipt", "manifest-unilateral.json"),
      ) as { executable: { style_sha256: string[] } };
      const hex = (value: string): string =>
        createHash("sha256").update(value, "utf8").digest("hex");
      const meshFile = join(directory, "mesh.html");
      writeFileSync(
        meshFile,
        emitEvidenceGraphHtml(
          JSON.parse(
            viewer(
              "tests",
              "testdata",
              "receipt",
              "mesh-payer-selected.bundle.json",
            ),
          ) as never,
          runtime,
          {
            coreRuntimeSha256: hex(runtime),
            modules: [
              {
                code,
                sha256: hex(code),
                styleSha256: manifest.executable.style_sha256,
              },
            ],
            bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, { depth: "L2", audience: "keep" });`,
          },
        ),
      );
      const page = await browser.newPage();
      try {
        await page.goto(pathToFileURL(meshFile).href);
        const line = page
          .locator(
            '[data-key="verify.tested_here"], [data-key="verify.tested"]',
          )
          .first();
        await line.waitFor({ state: "attached", timeout: 30_000 });
        const said = (await line.textContent()) ?? "";
        expect(said.split("; ").length).toBeGreaterThan(2);
      } finally {
        await page.close();
      }
    }, 120_000);

    it.each([320, 393])(
      "at %i px keeps the second lines level",
      async (width) => {
        const context = await browser.newContext({
          viewport: { width, height: 852 },
        });
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector(".cv-rcpt-circle__name");
          const tops = await page.$$eval(
            ".cv-rcpt-circle__name + .cv-rcpt-sr",
            (lines) =>
              lines.map((l) => Math.round(l.getBoundingClientRect().top)),
          );
          expect(tops).toHaveLength(3);
          expect(new Set(tops).size).toBe(1);
        } finally {
          await context.close();
        }
      },
      120_000,
    );
  },
);
