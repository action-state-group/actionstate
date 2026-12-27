// SPDX-License-Identifier: BSD-3-Clause
import { openFirstFold } from "./helpers/open-first-fold.js";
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
import { JSDOM } from "jsdom";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { buildPresentation } from "../src/presentation-builder.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// Calendar and by-period views (capsule-viewer#120) in a real browser: the
// committed month bundle and view entries, drawn by the page runtime under the page's CSP, the same with
// scripts off (the static page), in print, and at a phone's width (390 CSS
// px), where every view fits the page: its table scrolls inside its own
// container, not the page.

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const TESTDATA = resolve(import.meta.dirname, "testdata", "views");
const bundle = JSON.parse(
  readFileSync(join(TESTDATA, "month.bundle.json"), "utf8"),
) as unknown;
const charts = JSON.parse(
  readFileSync(join(TESTDATA, "views.json"), "utf8"),
) as unknown[];

describe.skipIf(executablePath === undefined)(
  "views with scripts on and off, in print and at a phone's width",
  () => {
    let browser: Browser;
    let directory = "";
    let runtime: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-views-"));
      browser = await launchChromium({ executablePath: executablePath! });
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
      runtime = result.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    async function open(
      file: string,
      html: string,
      settings: { scripts: boolean; width: number; print: boolean },
    ) {
      const path = join(directory, file);
      writeFileSync(path, html);
      const context = await browser.newContext({
        javaScriptEnabled: settings.scripts,
        viewport: { width: settings.width, height: 844 },
      });
      const page = await context.newPage();
      await page.addInitScript(openFirstFold);
      const violations: string[] = [];
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text()))
          violations.push(m.text());
      });
      if (settings.print) await page.emulateMedia({ media: "print" });
      await page.goto(pathToFileURL(path).href);
      await page.waitForSelector("figure.cv-view", { state: "attached" });
      const seen = await page.evaluate(() => {
        const figures = [
          ...document.querySelectorAll<HTMLElement>("figure.cv-view"),
        ];
        return {
          figures: figures.length,
          values: figures.map((f) =>
            [...f.querySelectorAll("[data-chart-value], td[data-not-run]")].map(
              (v) => v.textContent,
            ),
          ),
          shown: figures.every((f) => {
            const table = f
              .querySelector("table, svg.cv-timeline")!
              .getBoundingClientRect();
            const style = getComputedStyle(f);
            return (
              style.display !== "none" && table.height > 0 && table.width > 0
            );
          }),
          // Every chart's styles applied: the CSP allowed its stylesheet.
          styled: figures.every(
            (f) => getComputedStyle(f).borderTopStyle === "solid",
          ),
          // A calendar shows all seven weekdays at a phone's width: its
          // table does not scroll inside its own box (capsule-viewer#819).
          // A Not run day says so on a phone too, as "No cases" does
          // (#969); only the count's unit words are left to a screen reader
          // there (#942).
          notRunShown: [
            ...document.querySelectorAll("td[data-not-run] > .cv-nr"),
          ].map((e) => e.getBoundingClientRect().width > 1),
          calendarsFit: [...document.querySelectorAll("table.cv-cal")].every(
            (t) => {
              const box = t.parentElement!;
              const sunday = t
                .querySelector("thead th:last-child")!
                .getBoundingClientRect();
              return (
                t.scrollWidth <= t.clientWidth &&
                box.scrollWidth <= box.clientWidth &&
                sunday.right <= box.getBoundingClientRect().right + 0.5
              );
            },
          ),
          fits:
            figures.every(
              (f) => f.getBoundingClientRect().right <= window.innerWidth + 0.5,
            ) && document.documentElement.scrollWidth <= window.innerWidth,
        };
      });
      await context.close();
      return { ...seen, violations };
    }

    it("the same views in every case, styled, with no CSP violation, fitting at 390 px", async () => {
      const settings = {
        presentation: "auto",
        audience: "*",
        runtime: { code: runtime },
        charts,
      };
      const offline = await buildPresentation(bundle, {
        ...settings,
        format: "html",
      });
      const statik = await buildPresentation(bundle, {
        ...settings,
        format: "static",
      });
      if (offline.format !== "html" || statik.format !== "static")
        throw new Error("unexpected format");
      const runs = [
        await open("offline.html", offline.html, {
          scripts: true,
          width: 1280,
          print: false,
        }),
        await open("static.html", statik.html, {
          scripts: false,
          width: 1280,
          print: false,
        }),
        await open("static-print.html", statik.html, {
          scripts: false,
          width: 1280,
          print: true,
        }),
        await open("phone.html", offline.html, {
          scripts: true,
          width: 390,
          print: false,
        }),
        await open("static-phone.html", statik.html, {
          scripts: false,
          width: 390,
          print: false,
        }),
      ];
      for (const run of runs) {
        expect(run.violations).toEqual([]);
        expect(run.figures).toBe(charts.length);
        expect(run.shown).toBe(true);
        expect(run.styled).toBe(true);
        expect(run.values).toEqual(runs[0]!.values);
      }
      for (const phone of runs.slice(3)) {
        expect(phone.fits).toBe(true);
        expect(phone.calendarsFit).toBe(true);
        expect(phone.notRunShown.length).toBeGreaterThan(0);
        expect(phone.notRunShown.every(Boolean)).toBe(true);
      }
    });
  },
);
