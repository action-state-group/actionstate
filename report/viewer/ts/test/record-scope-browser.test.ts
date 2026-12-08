// SPDX-License-Identifier: Apache-2.0
// Two receipts of one bundle in one document (capsule-viewer#1152): each
// render's record links open that render's own record row. A real browser,
// since what is under test is where a fragment link lands.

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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const bundle = readFileSync(
  resolve(
    process.cwd(),
    "..",
    "tests",
    "testdata",
    "ard-run",
    "kestrel-ruled.bundle.json",
  ),
  "utf8",
);

// The ARD run's own verifier report on that bundle (the deal rules page).
const report = readFileSync(
  resolve(
    process.cwd(),
    "..",
    "tests",
    "testdata",
    "ard-run",
    "kestrel-ruled.verify.json",
  ),
  "utf8",
);

// A report whose records cite each other; no deal receipt's do.
const cited = readFileSync(
  resolve(process.cwd(), "test", "testdata", "result-root-bundle.sealed.json"),
  "utf8",
);

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "record addresses with two receipts in one document (#1152)",
  () => {
    let browser: Browser;
    let dir = "";
    let url = "";
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-1152-"));
      const runtime = await build({
        stdin: {
          contents:
            'export { renderReceipt } from "./src/receipt.ts";\nexport { renderEvidenceGraph } from "./src/evidence-graph-view.ts";',
          resolveDir: process.cwd(),
          loader: "ts",
        },
        bundle: true,
        format: "iife",
        globalName: "Receipt",
        write: false,
      });
      writeFileSync(join(dir, "receipt.js"), runtime.outputFiles[0]!.text);
      writeFileSync(
        join(dir, "page.html"),
        '<!doctype html><meta charset="utf-8"><body><script src="receipt.js"></script>',
      );
      url = pathToFileURL(join(dir, "page.html")).href;
    });
    afterAll(async () => {
      await browser?.close();
      if (dir !== "") rmSync(dir, { recursive: true, force: true });
    });

    /** `count` renders: receipts of the deal, or pages of the report whose records cite each other. */
    async function draw(
      count: number,
      how: "receipt" | "report" = "receipt",
      layout: "attached" | "later" | "nested" = "attached",
    ): Promise<Page> {
      const page = await browser.newPage();
      await page.goto(url);
      await page.evaluate(
        async ({ text, report, count, how, layout }) => {
          const w = globalThis as unknown as {
            Receipt: {
              renderReceipt(
                b: unknown,
                h: HTMLElement,
                o: object,
              ): Promise<{ kind: string }>;
              renderEvidenceGraph(b: unknown, h: HTMLElement): Promise<void>;
            };
          };
          const hosts: HTMLElement[] = [];
          for (let i = 0; i < count; i++) {
            const host = document.createElement("section");
            host.id = `host-${i}`;
            // Nested: a later render sits inside the first, above its records.
            if (layout === "nested" && i > 0) hosts[0]!.prepend(host);
            else if (layout !== "later") document.body.append(host);
            if (how === "report")
              await w.Receipt.renderEvidenceGraph(JSON.parse(text), host);
            else {
              const done = await w.Receipt.renderReceipt(text, host, {
                verifierReport: JSON.parse(report),
              });
              if (done.kind !== "checked")
                throw new Error(JSON.stringify(done));
            }
            hosts.push(host);
          }
          if (layout === "later") document.body.append(...hosts);
        },
        { text: how === "report" ? cited : bundle, report, count, how, layout },
      );
      return page;
    }

    /** What a record link or address opened, by render, and any record id used twice. */
    const landed = (page: Page) =>
      page.evaluate(async () => {
        await new Promise((r) => setTimeout(r, 50));
        const ids = [...document.querySelectorAll("[id^='record-']")].map(
          (e) => e.id,
        );
        return {
          opened: [...document.querySelectorAll("details.cv-record[open]")].map(
            (row) => row.closest("section[id^='host-']")!.id,
          ),
          duplicates: ids.length - new Set(ids).size,
        };
      });

    const closeRows = (page: Page) =>
      page.evaluate(() =>
        document
          .querySelectorAll<HTMLDetailsElement>("details.cv-record")
          .forEach((row) => (row.open = false)),
      );

    /** Clicks a Cites link of render `host`; gives its address. */
    async function follow(page: Page, host: number): Promise<string> {
      const href = await page.evaluate(async (n) => {
        const root = document.getElementById(`host-${n}`)!;
        for (const row of root.querySelectorAll<HTMLDetailsElement>(
          "details.cv-record",
        )) {
          if (row.closest("section[id^='host-']") !== root) continue;
          row.querySelector("summary")!.click();
          await new Promise((r) => setTimeout(r, 20));
          const link = row.querySelector<HTMLAnchorElement>(
            ".cv-record-body a[href^='#record-']",
          );
          if (link === null) continue;
          link.id = `follow-${n}`;
          return link.getAttribute("href")!;
        }
        throw new Error("no Cites link");
      }, host);
      await closeRows(page);
      await page.evaluate(
        (n) => document.getElementById(`follow-${n}`)!.click(),
        host,
      );
      return href;
    }

    const published = /^#record-[0-9a-f]{64}$/u;
    const copy = /^#record-[0-9a-f]{64}~2$/u;

    it.each(["attached", "later"] as const)(
      "opens each render's own row from its Cites link (%s)",
      async (layout) => {
        const page = await draw(2, "report", layout);
        expect(await follow(page, 1)).toMatch(copy);
        expect(await landed(page)).toEqual({
          opened: ["host-1"],
          duplicates: 0,
        });
        await closeRows(page);
        const first = await follow(page, 0);
        expect(first).toMatch(published);
        expect(await landed(page)).toMatchObject({ opened: ["host-0"] });
        // The first render gone, the one left takes the published address.
        await page.evaluate(() => document.getElementById("host-0")!.remove());
        expect(await follow(page, 1)).toBe(first);
        expect(await landed(page)).toMatchObject({ opened: ["host-1"] });
        await page.close();
      },
    );

    it("leaves the outer page the published address when a render is opened inside it", async () => {
      const page = await draw(2, "report", "nested");
      expect(await follow(page, 0)).toMatch(published);
      await closeRows(page);
      expect(await follow(page, 1)).toMatch(copy);
      await page.close();
    });

    it("gives a second receipt's records addresses of their own", async () => {
      const page = await draw(2);
      const address = await page.evaluate(
        () => document.querySelector("#host-1 .cv-record-anchor")!.id,
      );
      expect(`#${address}`).toMatch(copy);
      await closeRows(page);
      await page.evaluate((to) => (location.hash = to), address);
      expect(await landed(page)).toEqual({
        opened: ["host-1"],
        duplicates: 0,
      });
      await page.close();
    });

    it("keeps the published address for a receipt alone", async () => {
      const page = await draw(1);
      const address = await page.evaluate(
        () => document.querySelector("#host-0 .cv-record-anchor")!.id,
      );
      expect(`#${address}`).toMatch(published);
      await closeRows(page);
      await page.evaluate((to) => (location.hash = to), address);
      expect(await landed(page)).toEqual({
        opened: ["host-0"],
        duplicates: 0,
      });
      await page.close();
    });
  },
);
