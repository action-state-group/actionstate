// SPDX-License-Identifier: BSD-3-Clause
// The Withheld mark is red where it is drawn, light and dark: the colour the
// page gives its own words (data-src="core") does not take it over.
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

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

type Obj = Record<string, unknown>;

/** The Outcomes fixture with three claims withheld, sealed again. */
async function withheldBundle(): Promise<unknown> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  for (const claim of (doc.claims as Obj[]).slice(0, 3))
    claim.presentation = {
      ...(claim.presentation as Obj),
      kind: "analysis",
      status: "WITHHELD",
      summary: "withheld",
    };
  return (await sealEvidenceBundle(source)).bundle;
}

describe.skipIf(executablePath === undefined)(
  "the Withheld mark's colour, in a browser",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-withheld-"));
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
      file = join(directory, "page.html");
      writeFileSync(
        file,
        emitEvidenceGraphHtml(
          await withheldBundle(),
          result.outputFiles[0]!.text,
        ),
      );
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    for (const scheme of ["light", "dark"] as const)
      it(`is red on a rule's row and in its proof, ${scheme}`, async () => {
        const context = await browser.newContext({ colorScheme: scheme });
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(file).href);
          await page.waitForSelector('[data-page="outcome-report"]');
          await page.evaluate(async () => {
            for (let pass = 0; pass < 3; pass++) {
              for (const d of document.querySelectorAll("details"))
                d.open = true;
              await new Promise((r) => setTimeout(r, 50));
            }
          });
          const colours = await page.$$eval('[data-mark="withheld"]', (marks) =>
            marks.map((m) => getComputedStyle(m).color),
          );
          expect(colours.length).toBeGreaterThanOrEqual(6);
          // The triangle that opens things is on the proof's mark, not on a row's.
          const triangles = await page.$$eval(
            '[data-mark="withheld"]',
            (marks) =>
              marks.map((m) => [
                m.closest('[data-section="conversation-proofs"]') !== null,
                getComputedStyle(m, "::before").content !== "none",
              ]),
          );
          expect(triangles.filter(([proof]) => !proof).length).toBeGreaterThan(
            0,
          );
          for (const [proof, triangle] of triangles)
            expect(triangle).toBe(proof);
          for (const colour of colours) {
            const [r, g, b] = colour.match(/\d+/gu)!.map(Number);
            expect(r! - Math.max(g!, b!), colour).toBeGreaterThan(60);
          }
        } finally {
          await context.close();
        }
      }, 120_000);
  },
);
