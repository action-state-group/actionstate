// SPDX-License-Identifier: Apache-2.0
// Embedded core pages on one host page, each with its own copy of the runtime
// (capsule-viewer#1187): a record fold group never spans two of them, nor a
// core page and a receipt.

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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEmbeddedHtml } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { coreRuntime, receiptModule } from "./helpers/one-viewer-pages.js";

const run = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "ard-run", name),
      "utf8",
    ),
  ) as Record<string, unknown>;

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "embedded core pages on one host page (#1187)",
  () => {
    let browser: Browser;
    let dir: string;
    let core: string;
    let receipt: string;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-1187-"));
      const bundle = run("kestrel-ruled.bundle.json");
      core = emitEmbeddedHtml(bundle, await coreRuntime(), {
        renderOptions: "{}",
      }).html;
      receipt = emitEmbeddedHtml(bundle, await coreRuntime(), {
        modules: [receiptModule("deal")],
        renderOptions: JSON.stringify({
          verifierReport: run("kestrel-ruled.verify.json"),
        }),
      }).html;
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    /** The snippets on one page, with every fold around their records open. */
    async function draw(name: string, snippets: string[]): Promise<Page> {
      const file = join(dir, name);
      writeFileSync(
        file,
        `<!doctype html><meta charset="utf-8"><body>${snippets.join("")}</body>`,
      );
      const tab = await browser.newPage();
      await tab.goto(pathToFileURL(file).href);
      for (let h = 0; h < snippets.length; h++) {
        const records = tab
          .locator("[data-aac-embedded]")
          .nth(h)
          .locator("details.td-rec");
        await records.nth(1).waitFor({ state: "attached" });
        await records.first().evaluate((d) => {
          for (
            let up = d.parentElement?.closest("details");
            up;
            up = up.parentElement?.closest("details")
          )
            up.open = true;
        });
      }
      return tab;
    }
    const record = (tab: Page, h: number, i: number) =>
      tab
        .locator("[data-aac-embedded]")
        .nth(h)
        .locator("details.td-rec")
        .nth(i);
    const open = (tab: Page, h: number, i: number) =>
      record(tab, h, i).evaluate((d) => (d as HTMLDetailsElement).open);
    const click = (tab: Page, h: number, i: number) =>
      record(tab, h, i).locator(":scope > summary").click();

    it("keeps one record open in each, independently", async () => {
      const tab = await draw("two.html", [core, core]);
      await click(tab, 0, 0);
      await click(tab, 1, 0);
      expect([await open(tab, 0, 0), await open(tab, 1, 0)]).toEqual([
        true,
        true,
      ]);
      await click(tab, 1, 1);
      expect([
        await open(tab, 0, 0),
        await open(tab, 1, 0),
        await open(tab, 1, 1),
      ]).toEqual([true, false, true]);
      const names = await Promise.all(
        [0, 1].map((h) => record(tab, h, 0).getAttribute("name")),
      );
      for (const name of names)
        expect(name).toMatch(/^cv-checked-records-\d+$/u);
      expect(names[0]).not.toBe(names[1]);
      await tab.close();
    });

    it("never shares a group with a receipt", async () => {
      const tab = await draw("mixed.html", [core, receipt]);
      await click(tab, 0, 0);
      await click(tab, 1, 0);
      expect([await open(tab, 0, 0), await open(tab, 1, 0)]).toEqual([
        true,
        true,
      ]);
      await tab.close();
    });
  },
);
