// SPDX-License-Identifier: Apache-2.0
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
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../src/emitter.js";
import { launchChromium, waitForRendered } from "./helpers/hang-ceiling.js";

// capsule-viewer#1466 point 3: a mesh payment's payer page and its provider
// page do not scroll sideways at 393 px, opened or closed. A command a
// provider's check shows scrolls inside its own box (#1170) and is not the
// page's width.

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();
const hex = (v: string): string =>
  createHash("sha256").update(v, "utf8").digest("hex");
const repo = (...p: string[]): string =>
  readFileSync(resolve(process.cwd(), "..", ...p), "utf8");

const PAGES = [
  [
    "payer",
    "mesh-payer-selected",
    "receipt_unilateral.js",
    "manifest-unilateral.json",
  ],
  [
    "provider",
    "mesh-provider-selected",
    "receipt_provider.js",
    "manifest-provider.json",
  ],
] as const;

describe.skipIf(executablePath === undefined)(
  "a mesh payment's payer and provider pages at 393 px (#1466)",
  () => {
    let browser: Browser;
    let runtime: string;
    let directory: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1466-"));
      const result = await build({
        entryPoints: ["src/browser.ts"],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        footer: {
          js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
        },
        write: false,
      });
      runtime = result.outputFiles[0]!.text;
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    const pageFile = (
      name: string,
      mod: string,
      man: string,
      label: string,
    ): string => {
      const code = repo("go", "receipt", mod);
      const manifest = JSON.parse(repo("go", "receipt", man)) as {
        executable: { style_sha256: string[] };
      };
      const bundle = JSON.parse(
        repo("tests", "testdata", "receipt", `${name}.bundle.json`),
      ) as unknown;
      const report = JSON.parse(
        repo("tests", "testdata", "receipt", `${name}.verify.json`),
      ) as unknown;
      const html = emitEvidenceGraphHtml(bundle as never, runtime, {
        coreRuntimeSha256: hex(runtime),
        modules: [
          {
            code,
            sha256: hex(code),
            styleSha256: manifest.executable.style_sha256,
          },
        ],
        bootstrap: `const REPORT = ${escapeJsonForHtmlScript(JSON.stringify(report))}; renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, { depth: "L2", verifierReport: REPORT, audience: "keep" }).then(() => { window.__RENDERED__ = true; });`,
      });
      const file = join(directory, `${name}-${label}.html`);
      writeFileSync(file, html);
      return file;
    };

    it("the provider page's tiles end where the boxes below end, on a laptop (actionstate#3001)", async () => {
      const [, name, mod, man] = PAGES[1];
      const page = await browser.newPage({
        viewport: { width: 1280, height: 900 },
      });
      try {
        await page.goto(`file://${pageFile(name, mod, man, "laptop")}`);
        await waitForRendered(page);
        const edges = await page.evaluate(() => {
          const tiles = [...document.querySelectorAll(".cv-metric")].map((n) =>
            n.getBoundingClientRect(),
          );
          const box = document
            .querySelector('[data-surface="trust"]')!
            .getBoundingClientRect();
          return {
            left: Math.min(...tiles.map((t) => t.left)) - box.left,
            right: Math.max(...tiles.map((t) => t.right)) - box.right,
          };
        });
        expect(Math.abs(edges.left)).toBeLessThanOrEqual(1);
        expect(Math.abs(edges.right)).toBeLessThanOrEqual(1);
      } finally {
        await page.close();
      }
    }, 60_000);

    for (const [who, name, mod, man] of PAGES)
      for (const opened of [false, true])
        it(`the ${who} page's width is the window's, ${opened ? "every section open" : "as it first draws"}`, async () => {
          const file = pageFile(name, mod, man, String(opened));
          const page = await browser.newPage({
            viewport: { width: 393, height: 900 },
          });
          try {
            await page.goto(`file://${file}`);
            await waitForRendered(page);
            expect(await page.$("[data-refusal]")).toBeNull();
            if (opened)
              await page.evaluate(() => {
                for (const d of document.querySelectorAll("details")) {
                  d.open = true;
                  d.dispatchEvent(new Event("toggle"));
                }
              });
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBeLessThanOrEqual(393);
            // actionstate#3829: the payer's page says its check count once, and its banner none.
            if (who === "payer" && !opened) {
              const text = await page.evaluate(() => document.body.innerText);
              // The fixture's checkpoint is the earlier draft's: its check is not counted as passed.
              expect(text.match(/\d+ passed ·/g)).toEqual(["2 passed ·"]);
              expect(text).not.toMatch(/\d+ of \d+ checks/);
            }
          } finally {
            await page.close();
          }
        }, 60_000);
  },
);
