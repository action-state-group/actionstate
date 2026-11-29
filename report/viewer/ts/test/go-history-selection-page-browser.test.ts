// SPDX-License-Identifier: Apache-2.0
/**
 * The sent-History page as a Go consumer carries it (capsule-viewer#576, row
 * 9b of docs/design/one-viewer.md): the files go/historyselection embeds (the
 * module-slot script, the manifest and the stylesheet) with the page runtime
 * go/pageruntime ships, not a runtime built from ts/src. Held here:
 *
 * - the Go copies agree with the TypeScript module: the stylesheet is a byte
 *   copy of `historySelectionStyles`, and the manifest is
 *   `HISTORY_SELECTION_MANIFEST` apart from `executable`, which names the
 *   script;
 * - a page built from those files and a real capsulectl History
 *   (tests/testdata/history) opens in headless Chromium and draws the module's
 *   page, or its refusal for a mutant, with the CSP enforced and nothing
 *   fetched.
 *
 * go/historyselection's own tests (Go) hold the pins and the offline builder;
 * this one is what runs the committed runtime and scripts. Skipped where there
 * is no Chromium.
 */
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
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import {
  HISTORY_SELECTION_MANIFEST,
  historySelectionStyles,
} from "../src/history-selection-module.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const repo = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "..", ...parts), "utf8");
const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");
type Obj = Record<string, unknown>;

const script = repo("go", "historyselection", "history_selection.js");
const styles = repo("go", "historyselection", "history-selection.css");
const manifest = JSON.parse(
  repo("go", "historyselection", "manifest.json"),
) as Obj & { executable: Obj };

describe("the Go copies of the module", () => {
  it("carry the stylesheet the module inserts, byte for byte", () => {
    expect(styles).toBe(historySelectionStyles);
    expect(manifest.executable["style_sha256"]).toEqual([hex(styles)]);
    expect(HISTORY_SELECTION_MANIFEST.executable?.style_sha256).toEqual([
      hex(styles),
    ]);
  });

  it("carry the module's manifest, apart from how the script is carried", () => {
    const { executable: goExec, ...goRest } = manifest;
    const { executable: tsExec, ...tsRest } =
      HISTORY_SELECTION_MANIFEST as unknown as Obj;
    expect(goRest).toEqual(tsRest);
    expect(goExec).toEqual({
      carrier: "module-slot",
      script_sha256: hex(script),
      style_sha256: (tsExec as Obj)["style_sha256"],
    });
  });

  it("register the runtime's module and nothing else", () => {
    expect(script).toBe(
      "EvidenceGraph.registerPresentation(EvidenceGraph.historySelectionModule);",
    );
  });
});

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

describe.skipIf(executablePath === undefined)(
  "a page built from go/historyselection and go/pageruntime",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    const runtime = repo("go", "pageruntime", "evidence-graph.iife.js");

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-go-hs-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    const bootstrap = `const OPTIONS = ${JSON.stringify({ depth: "L2" })}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);`;

    /** What the opened page drew, with the CSP enforced and the network blocked. */
    async function open(name: string) {
      const bundle = JSON.parse(
        repo("tests", "testdata", "history", `${name}.bundle.json`),
      ) as Obj;
      const html = emitEvidenceGraphHtml(bundle, runtime, {
        coreRuntimeSha256: hex(runtime),
        modules: [
          {
            code: script,
            sha256: hex(script),
            styleSha256: [hex(styles)],
          },
        ],
        bootstrap,
      });
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext();
      const page = await context.newPage();
      const violations: string[] = [];
      const requests: string[] = [];
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      page.on("request", (r) => {
        if (!r.url().startsWith("file:")) requests.push(r.url());
      });
      await page.addInitScript(() => {
        const seen: string[] = [];
        (globalThis as unknown as { __v: string[] }).__v = seen;
        document.addEventListener("securitypolicyviolation", (e) =>
          seen.push(e.effectiveDirective),
        );
      });
      await page.goto(`file://${file}`);
      await page.waitForFunction(() => document.readyState === "complete");
      // The draw verifies the bundle first: wait for it, not for a time.
      await page.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      violations.push(
        ...(await page.evaluate(
          () => (globalThis as unknown as { __v: string[] }).__v,
        )),
      );
      const shown = await page.evaluate(() => ({
        rows: document.querySelectorAll('[data-hs="row"]').length,
        page: document.querySelector('[data-hs="page"]') !== null,
        refused: document.querySelector('[data-hs="refused"]') !== null,
        text: document.body.textContent ?? "",
      }));
      await context.close();
      return { shown, violations, requests, errors };
    }

    it("draws the sent History's rows, with no CSP violation and no request", async () => {
      const { shown, violations, requests, errors } =
        await open("history-history");
      expect(errors).toEqual([]);
      expect(violations).toEqual([]);
      expect(requests).toEqual([]);
      expect(shown.page).toBe(true);
      expect(shown.refused).toBe(false);
      expect(shown.rows).toBe(3);
    });

    it("draws both buyers' History through the same files", async () => {
      const { shown, errors, violations } = await open("history-two-buyers");
      expect(errors).toEqual([]);
      expect(violations).toEqual([]);
      expect(shown.page).toBe(true);
      expect(shown.rows).toBeGreaterThan(0);
    });

    // The module's own reader rule refuses these: the bundle verifies, the
    // pick and the carried deals do not correspond.
    it.each(["mutant-counterparty-member", "mutant-payload-disclosed"])(
      "draws only the module's refusal for %s",
      async (name) => {
        const { shown, errors, violations } = await open(name);
        expect(errors).toEqual([]);
        expect(violations).toEqual([]);
        expect(shown.rows).toBe(0);
        expect(shown.refused).toBe(true);
      },
    );

    // Re-sealed without re-signing: the core's own gate stops the page before
    // the module, which draws no row.
    it.each(["mutant-audience-not-history", "mutant-recipient-missing"])(
      "draws no rows for %s, whose bundle did not verify",
      async (name) => {
        const { shown, errors, violations } = await open(name);
        expect(errors).toEqual([]);
        expect(violations).toEqual([]);
        expect(shown.rows).toBe(0);
        expect(shown.page).toBe(false);
        expect(shown.text).toContain("This bundle did not verify");
      },
    );
  },
);
