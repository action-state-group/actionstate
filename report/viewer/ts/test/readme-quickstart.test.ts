// SPDX-License-Identifier: BSD-3-Clause
// The README's Quickstart says what the page it renders reports (#1268). Render
// that vector the way the Quickstart does (emitEvidenceGraphHtml, a built page
// runtime, a browser) and hold the two quoted lines in the README to the
// banner and the checks line the page shows.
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

function browserPath(): string | undefined {
  const candidates = [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ];
  return candidates.find(
    (candidate) =>
      candidate !== undefined && candidate !== "" && existsSync(candidate),
  );
}

const executablePath = browserPath();

/**
 * The code lines of the Quickstart's fenced block, comments left out: a
 * pinned command that sits in a comment is not what a reader runs.
 */
function readmeQuickstartCode(): string[] {
  const readme = readFileSync(
    resolve(process.cwd(), "..", "README.md"),
    "utf8",
  );
  const start = readme.indexOf("## Quickstart");
  const open = readme.indexOf("```bash\n", start);
  const close = readme.indexOf("\n```\n", open);
  expect(start).toBeGreaterThan(-1);
  expect(open).toBeGreaterThan(start);
  expect(close).toBeGreaterThan(open);
  return readme
    .slice(open + "```bash\n".length, close)
    .split("\n")
    .filter((line) => !/^\s*(#|\/\/)/.test(line));
}

/** The quoted lines of the README paragraph that describes the opened page. */
function readmeQuotes(): string[] {
  const readme = readFileSync(
    resolve(process.cwd(), "..", "README.md"),
    "utf8",
  );
  const start = readme.indexOf("Open `page.html` in a browser.");
  expect(start).toBeGreaterThan(-1);
  const end = readme.indexOf(
    "That is the vector, not a broken install.",
    start,
  );
  expect(end).toBeGreaterThan(start);
  return [...readme.slice(start, end).matchAll(/"([^"]+)"/g)].map((m) => m[1]!);
}

describe.skipIf(executablePath === undefined)(
  "the README Quickstart's account of the page",
  () => {
    let browser: Browser;
    let runtime = "";
    let directory = "";

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "aac-readme-quickstart-"));
      browser = await launchChromium({ executablePath: executablePath! });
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
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== "") {
        rmSync(directory, { recursive: true, force: true });
      }
    });

    it("quotes the banner and the checks line the Quickstart page shows", async () => {
      // The Quickstart downloads this vector's file and renders its first case.
      // The pin below was compared byte for byte with the copy's sha256.
      const code = readmeQuickstartCode();
      expect(code).toContain(
        "curl -fsSLo bundle.json https://raw.githubusercontent.com/action-state-group/agent-action-capsule/90e227c203ac9c930e090b05b663fb5248d3c69a/vectors/bundle/report-single-record.json",
      );
      expect(code).toContain(
        'const bundle = JSON.parse(readFileSync("bundle.json", "utf8")).cases[0].bundle;',
      );
      const fixture = readFileSync(
        resolve(
          process.cwd(),
          "test",
          "testdata",
          "aac-vectors",
          "bundle",
          "report-single-record.json",
        ),
        "utf8",
      );
      expect(createHash("sha256").update(fixture, "utf8").digest("hex")).toBe(
        "5d679543af4b8592f2949690abbb65320c96056faae381cdbb1dd142e05d7e55",
      );
      const vector = JSON.parse(fixture) as {
        cases: { bundle: Record<string, unknown> }[];
      };
      const html = emitEvidenceGraphHtml(vector.cases[0]!.bundle, runtime, {
        title: "Evidence",
        coreRuntimeSha256: createHash("sha256")
          .update(runtime, "utf8")
          .digest("hex"),
      });
      const file = join(directory, "page.html");
      writeFileSync(file, html);
      const page = await browser.newPage();
      await page.goto(pathToFileURL(file).href);
      await page.waitForSelector("[data-verify]:not([data-verify=checking])");
      await page.waitForFunction(
        () =>
          (document.querySelector("[data-verify-summary]")?.textContent ??
            "") !== "",
      );
      const shown = await page.evaluate(() => ({
        banner:
          document.querySelector(".cv-shell-bar .cv-pill")?.textContent ?? "",
        summary:
          document.querySelector("[data-verify-summary]")?.textContent ?? "",
      }));
      await page.close();
      expect(shown.banner).not.toBe("");
      expect(shown.summary).not.toBe("");
      expect(readmeQuotes()).toEqual([
        shown.banner,
        shown.summary.replace(/^✓ /, ""),
      ]);
    });
  },
);
