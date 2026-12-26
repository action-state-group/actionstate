// SPDX-License-Identifier: Apache-2.0
// Two receipts of one bundle in one document (capsule-viewer#1152): each
// render's record links open that render's own record row. A real browser,
// since what is under test is where a fragment link lands.

import { openFirstFold } from "./helpers/open-first-fold.js";
import { packifyEu } from "./helpers/eu-pack.js";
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

// A report whose numbers cite its records ("Cited by").
const numbered = readFileSync(
  resolve(
    process.cwd(),
    "test",
    "testdata",
    "show-evidence",
    "monthly-outcome.bundle.json",
  ),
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
      layout: "attached" | "nested" = "attached",
      hash = "",
    ): Promise<Page> {
      const page = await browser.newPage();
      await page.addInitScript(openFirstFold);
      await page.goto(hash === "" ? url : `${url}#${hash}`);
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
            else document.body.append(host);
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
          records: [
            ...document.querySelectorAll<HTMLElement>(
              "details.cv-record[open]",
            ),
          ].map((row) => row.dataset.record),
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

    it("opens each render's own row from its Cites link", async () => {
      const page = await draw(2, "report");
      const href = await follow(page, 1);
      expect(href).toMatch(copy);
      expect(await landed(page)).toMatchObject({
        opened: ["host-1"],
        records: [href.slice("#record-".length, -2)],
        duplicates: 0,
      });
      await closeRows(page);
      expect(await follow(page, 0)).toMatch(published);
      expect(await landed(page)).toMatchObject({ opened: ["host-0"] });
      // A render's address never moves: the first gone, this one keeps its own.
      await page.evaluate(() => document.getElementById("host-0")!.remove());
      expect(await follow(page, 1)).toBe(href);
      expect(await landed(page)).toMatchObject({ opened: ["host-1"] });
      await page.close();
    });

    it("leaves the outer page the published address when a render is opened inside it", async () => {
      const page = await draw(2, "report", "nested");
      expect(await follow(page, 0)).toMatch(published);
      expect(await landed(page)).toMatchObject({ opened: ["host-0"] });
      await closeRows(page);
      const inner = await follow(page, 1);
      expect(inner).toMatch(copy);
      expect(await landed(page)).toMatchObject({
        records: [inner.slice("#record-".length, -2)],
        // The nested render's row, inside the outer host.
        opened: ["host-1"],
        duplicates: 0,
      });
      // A record the outer page no longer lists is not looked for inside.
      await closeRows(page);
      await page.evaluate(() => {
        const link = document.getElementById("follow-0")!;
        document
          .getElementById(link.getAttribute("href")!.slice(1))!
          .closest("details.cv-record")!
          .remove();
        link.click();
      });
      expect(await landed(page)).toMatchObject({ opened: [] });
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
      expect(await landed(page)).toMatchObject({
        opened: ["host-1"],
        duplicates: 0,
      });
      await page.close();
    });

    it("never moves a copied address to another receipt, and opens one set before drawing", async () => {
      const page = await draw(3);
      const second = await page.evaluate(
        () => document.querySelector("#host-1 .cv-record-anchor")!.id,
      );
      await page.evaluate(() => document.getElementById("host-0")!.remove());
      await closeRows(page);
      await page.evaluate((to) => (location.hash = to), second);
      expect(await landed(page)).toMatchObject({
        opened: ["host-1"],
        duplicates: 0,
      });
      await page.close();
      const early = await draw(2, "receipt", "attached", second);
      expect(await landed(early)).toMatchObject({ opened: ["host-1"] });
      await early.close();
    });

    it("gives the plain address to a receipt drawn after the only other one is gone", async () => {
      const page = await draw(1);
      await page.evaluate(
        async ({ text, report }) => {
          const w = globalThis as unknown as {
            Receipt: {
              renderReceipt(
                b: unknown,
                h: HTMLElement,
                o: object,
              ): Promise<unknown>;
            };
          };
          document.getElementById("host-0")!.remove();
          const host = document.createElement("section");
          host.id = "host-1";
          document.body.append(host);
          await w.Receipt.renderReceipt(text, host, {
            verifierReport: JSON.parse(report),
          });
        },
        { text: bundle, report },
      );
      const address = await page.evaluate(
        () => document.querySelector("#host-1 .cv-record-anchor")!.id,
      );
      expect(`#${address}`).toMatch(published);
      await page.close();
    });

    /** Draws a receipt of `text` into the host `id`, put first if new. */
    const redraw = (page: Page, id: string, text = bundle) =>
      page.evaluate(
        async ({ id, text, report }) => {
          const w = globalThis as unknown as {
            Receipt: {
              renderReceipt(
                b: unknown,
                h: HTMLElement,
                o: object,
              ): Promise<unknown>;
            };
          };
          let host = document.getElementById(id);
          if (host === null) {
            host = document.createElement("section");
            host.id = id;
            document.body.prepend(host);
          }
          await w.Receipt.renderReceipt(text, host, {
            verifierReport: JSON.parse(report),
          });
        },
        { id, text, report },
      );

    it("opens only the first receipt's row when another is put before it", async () => {
      const page = await draw(1);
      const first = await page.evaluate(
        () => document.querySelector("#host-0 .cv-record-anchor")!.id,
      );
      await page.evaluate((to) => (location.hash = to), first);
      await closeRows(page);
      await redraw(page, "host-1");
      expect(await landed(page)).toMatchObject({
        opened: ["host-0"],
        duplicates: 0,
      });
      await page.close();
    });

    it("holds a receipt's address while it redraws, and lets it go when it draws none", async () => {
      const page = await draw(1);
      // The moment inside a redraw: the host emptied, its records not yet back.
      await page.evaluate(() =>
        document.getElementById("host-0")!.replaceChildren(),
      );
      await redraw(page, "host-1");
      await redraw(page, "host-0");
      expect(await landed(page)).toMatchObject({ duplicates: 0 });
      await page.close();
      // It fails, another takes the plain address, it comes back.
      const failed = await draw(1);
      await redraw(failed, "host-0", "{}");
      await redraw(failed, "host-1");
      await redraw(failed, "host-0");
      expect(await landed(failed)).toMatchObject({ duplicates: 0 });
      const taken = await failed.evaluate(
        () => document.querySelector("#host-1 .cv-record-anchor")!.id,
      );
      expect(`#${taken}`).toMatch(published);
      await failed.close();
    });

    // Each embedded snippet inlines the runtime, so two on one page are two
    // copies of this code (emitter.ts `emitEmbeddedHtml`).
    it("keeps the addresses apart between two copies of the runtime", async () => {
      const page = await draw(0);
      await page.evaluate(async (text) => {
        type Runtime = {
          renderEvidenceGraph(b: unknown, h: HTMLElement): Promise<void>;
        };
        const w = globalThis as unknown as { Receipt: Runtime };
        const first = w.Receipt;
        await new Promise((done) => {
          const again = document.createElement("script");
          again.src = "receipt.js";
          again.onload = done;
          document.body.append(again);
        });
        if (w.Receipt === first) throw new Error("one copy");
        for (const [i, runtime] of [first, w.Receipt].entries()) {
          const host = document.createElement("section");
          host.id = `host-${i}`;
          document.body.append(host);
          await runtime.renderEvidenceGraph(JSON.parse(text), host);
        }
      }, cited);
      expect(await follow(page, 1)).toMatch(copy);
      expect(await landed(page)).toMatchObject({
        opened: ["host-1"],
        duplicates: 0,
      });
      await page.close();
    });

    it("keeps a render's address when it is moved to another document", async () => {
      const page = await draw(2, "report");
      const records = await page.evaluate(async () => {
        const frame = document.createElement("iframe");
        document.body.append(frame);
        const other = frame.contentDocument!;
        const [first, second] = [0, 1].map(
          (i) => document.getElementById(`host-${i}`)!,
        );
        other.body.append(first!, second!);
        for (const row of second!.querySelectorAll<HTMLDetailsElement>(
          "details.cv-record",
        )) {
          row.querySelector("summary")!.click();
          await new Promise((r) => setTimeout(r, 20));
          const link = row.querySelector<HTMLAnchorElement>(
            ".cv-record-body a[href^='#record-']",
          );
          if (link === null) continue;
          const href = link.getAttribute("href")!;
          other
            .querySelectorAll<HTMLDetailsElement>("details.cv-record")
            .forEach((r) => (r.open = false));
          link.click();
          await new Promise((r) => setTimeout(r, 50));
          return {
            href,
            opened: [...other.querySelectorAll("details.cv-record[open]")].map(
              (r) => r.closest("section[id^='host-']")!.id,
            ),
          };
        }
        throw new Error("no Cites link");
      });
      expect(records.href).toMatch(copy);
      expect(records.opened).toEqual(["host-1"]);
      await page.close();
    });

    it("keeps the addresses apart when the page and a frame in it both draw into the frame", async () => {
      const page = await draw(0);
      const addresses = await page.evaluate(async (text) => {
        type Runtime = {
          renderEvidenceGraph(b: unknown, h: HTMLElement): Promise<void>;
        };
        const frame = document.createElement("iframe");
        document.body.append(frame);
        const other = frame.contentDocument!;
        await new Promise((done) => {
          const script = other.createElement("script");
          script.src = new URL("receipt.js", location.href).href;
          script.onload = done;
          other.body.append(script);
        });
        const runtimes = [
          (globalThis as unknown as { Receipt: Runtime }).Receipt,
          (frame.contentWindow as unknown as { Receipt: Runtime }).Receipt,
        ];
        const found: string[] = [];
        // Each runtime is handed a bundle parsed in its own window.
        const parsers = [
          JSON,
          (frame.contentWindow as unknown as Window & typeof globalThis).JSON,
        ];
        for (const [i, runtime] of runtimes.entries()) {
          const host = other.createElement("section");
          other.body.append(host);
          await runtime.renderEvidenceGraph(parsers[i]!.parse(text), host);
          found.push(host.querySelector(".cv-record-anchor")!.id);
        }
        return found;
      }, cited);
      expect(`#${addresses[0]}`).toMatch(published);
      expect(`#${addresses[1]}`).toMatch(copy);
      await page.close();
    });

    it("keeps a redrawn second report's Cited by lines", async () => {
      const page = await draw(0);
      const packed = packifyEu(JSON.parse(numbered));
      const counts = await page.evaluate(
        async ({ text, wording }) => {
          const w = globalThis as unknown as {
            Receipt: {
              renderEvidenceGraph(
                b: unknown,
                h: HTMLElement,
                v: undefined,
                o: unknown,
              ): Promise<void>;
            };
          };
          const count = (id: string): number =>
            document.querySelectorAll(`#${id} .cv-cited-by`).length;
          // The first, the second, then the second again.
          for (const id of ["host-0", "host-1", "host-1"]) {
            let host = document.getElementById(id);
            if (host === null) {
              host = document.createElement("section");
              host.id = id;
              document.body.append(host);
            }
            await w.Receipt.renderEvidenceGraph(
              JSON.parse(text),
              host,
              undefined,
              { wording },
            );
          }
          return [count("host-0"), count("host-1")];
        },
        { text: JSON.stringify(packed.bundle), wording: packed.wording },
      );
      expect(counts[0]).toBeGreaterThan(0);
      expect(counts[1]).toBe(counts[0]);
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
      expect(await landed(page)).toMatchObject({
        opened: ["host-0"],
        duplicates: 0,
      });
      await page.close();
    });
  },
);
