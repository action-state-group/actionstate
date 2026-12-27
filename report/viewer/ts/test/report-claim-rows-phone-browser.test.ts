// SPDX-License-Identifier: BSD-3-Clause
import { openFirstFold } from "./helpers/open-first-fold.js";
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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../src/emitter.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { visualPages } from "./helpers/visual-pages.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// A contract report on a phone, a deal's receipt open (#2802): each claim's
// assurance line breaks between words, and the receipt's composition tables
// are read without scrolling sideways. The harness is
// report-receipts-browser.test.ts's.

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
const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");
type Obj = Record<string, unknown>;
const data = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8");

// The deal view's stylesheet pin, from its manifest (style_sha256).
const DEAL_VIEW_STYLE_SHA256 = (
  JSON.parse(data("deal-receipt", "deal-view-composed.manifest.json")) as {
    executable: { style_sha256: string[] };
  }
).executable.style_sha256[0]!;

/** A Result whose claims are three deals' terms, `d1::req-1` .. `d3::req-3`, opted into contract-report/v1. */
function dealsResult(): Obj {
  const bundle = JSON.parse(data("result-root-bundle.json")) as Obj;
  bundle.extensions = {
    ...((bundle.extensions as Obj | undefined) ?? {}),
    "contract-report/v1": {},
  };
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  const rename = (id: string): string =>
    `d${id.slice("claim-".length)}::req-${id.slice("claim-".length)}`;
  for (const claim of doc.claims as Obj[]) {
    claim.id = rename(claim.id as string);
    // A requirement named by a sentence breaks between its words too.
    claim.requirement_ref = `Every booking was confirmed before the card was charged (${claim.requirement_ref as string})`;
  }
  const buckets = (doc.aggregate as Obj).buckets as Record<string, string[]>;
  for (const key of Object.keys(buckets))
    buckets[key] = buckets[key]!.map(rename);
  return bundle;
}

describe.skipIf(executablePath === undefined)(
  "a report with an opened receipt on a phone",
  () => {
    let browser: Browser;
    let runtime = "";
    let directory = "";
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "aac-receipts-"));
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
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** The offline page for the deals Result with `receipts` and the deal-view module. */
    async function open(
      receipts: Record<string, string | { state: string }> | undefined,
    ): Promise<{ page: Page; requests: string[]; violations: string[] }> {
      const { bundle } = await sealEvidenceBundle(dealsResult());
      const module = data("deal-receipt", "deal-view.js");
      const options =
        receipts === undefined
          ? "{ depth: 'L2' }"
          : "{ depth: 'L2', receipts: RECEIPTS }";
      const html = emitEvidenceGraphHtml(bundle, runtime, {
        coreRuntimeSha256: hex(runtime),
        modules: [
          {
            code: module,
            sha256: hex(module),
            styleSha256: [DEAL_VIEW_STYLE_SHA256],
          },
        ],
        bootstrap: `const RECEIPTS = ${escapeJsonForHtmlScript(JSON.stringify(receipts ?? {}))}; renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${options});`,
      });
      const page = await browser.newPage();
      await page.addInitScript(openFirstFold);
      const requests: string[] = [];
      page.on("request", (request) => {
        if (!request.url().startsWith("file:")) requests.push(request.url());
      });
      await page.addInitScript(() => {
        const seen: string[] = [];
        (globalThis as unknown as { __violations: string[] }).__violations =
          seen;
        document.addEventListener("securitypolicyviolation", (event) =>
          seen.push(
            `${event.effectiveDirective} ${event.blockedURI} ${event.sample}`,
          ),
        );
      });
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      await page.goto(`file://${file}`);
      await page.waitForSelector('[data-claim-ref="d1::req-1"]');
      // The page's own verification section is drawn last, after the module
      // that drew the claims has settled (#425): wait for it too.
      await page.waitForSelector("#cv-checked", { state: "attached" });
      const violations = await page.evaluate(
        () =>
          (globalThis as unknown as { __violations: string[] }).__violations,
      );
      return { page, requests, violations };
    }

    const violationsOf = (page: Page): Promise<string[]> =>
      page.evaluate(
        () =>
          (globalThis as unknown as { __violations: string[] }).__violations,
      );

    /**
     * Opens the receipt under `claim` and waits until the page has finished
     * opening it. The deal module draws its banner part way through the nested
     * render; the receipt's verification section, which its banner link points
     * at, is drawn after the module has settled, and the panel's
     * `data-receipt-state` is set only once all of it is done (or the receipt
     * was refused). Reading before that reads a half-drawn receipt (#425).
     */
    const openAt = async (
      page: Page,
      claim: string,
    ): Promise<string | null> => {
      await page.click(`${claim} button[data-receipt="open"]`);
      const panel = await page.waitForSelector(
        `${claim} .rcpt-panel[data-receipt-state]`,
      );
      return panel.getAttribute("data-receipt-state");
    };

    const receiptsOf = (): Record<string, string> => ({
      d1: data("deal-receipt", "composition-artifact.json"),
      d2: data("deal-receipt", "composition-absence.json"),
      // d3 is not carried
    });

    it.each([360, 393, 536, 1280])(
      "at %i px breaks words whole and cuts no composition table off",
      async (width) => {
        const { page } = await open(receiptsOf());
        try {
          await page.setViewportSize({ width, height: 900 });
          await openAt(page, '[data-claim-ref^="d1::"]');
          const measured = await page.evaluate(() => {
            const split: string[] = [];
            let words = 0;
            const walk = document.createTreeWalker(
              document.body,
              NodeFilter.SHOW_TEXT,
            );
            for (let n = walk.nextNode(); n; n = walk.nextNode()) {
              const parent = n.parentElement!;
              if (parent.closest("script, style") !== null) continue;
              // A closed fold-out is laid out in no width; only what shows counts.
              if (!parent.checkVisibility()) continue;
              // A run of twenty characters or more is an id or a hash, which
              // may break anywhere; every shorter word stays whole.
              for (const run of (n.textContent ?? "").matchAll(/\S+/g)) {
                if (run[0].length >= 20) continue;
                for (const m of run[0].matchAll(/[A-Za-z]+/g)) {
                  const range = document.createRange();
                  range.setStart(n, run.index + m.index);
                  range.setEnd(n, run.index + m.index + m[0].length);
                  const lines = [...range.getClientRects()].filter(
                    (r) => r.width > 0.5,
                  );
                  if (lines.length === 0) continue;
                  words++;
                  if (new Set(lines.map((r) => Math.round(r.top))).size > 1)
                    split.push(
                      `${parent.tagName}.${parent.className} ${run[0]}`,
                    );
                }
              }
            }
            const frames = [
              ...document.querySelectorAll<HTMLElement>(".cv-composed-table"),
            ];
            return {
              words,
              split: [...new Set(split)],
              tables: frames.length,
              scrolls: frames.filter((f) => f.scrollWidth > f.clientWidth + 1)
                .length,
              page: document.documentElement.scrollWidth,
              stacked:
                getComputedStyle(frames[0]!.querySelector("td")!).display ===
                "block",
              // Each stacked value says which column it is.
              unlabelled: frames.flatMap((f) =>
                [...f.querySelectorAll("tbody td")].filter(
                  (td) => getComputedStyle(td, "::before").content === "none",
                ),
              ).length,
            };
          });
          expect(measured.words).toBeGreaterThan(0);
          expect(measured.split).toEqual([]);
          expect(measured.tables).toBeGreaterThan(0);
          expect(measured.scrolls).toBe(0);
          expect(measured.stacked).toBe(width <= 600);
          if (measured.stacked) expect(measured.unlabelled).toBe(0);
          expect(measured.page).toBeLessThanOrEqual(width);
        } finally {
          await page.close();
        }
      },
      120_000,
    );

    /** The words of the page as it shows now that stand on two lines. */
    const splitWords = (page: Page): Promise<string[]> =>
      page.evaluate(() => {
        const split: string[] = [];
        const walk = document.createTreeWalker(
          document.body,
          NodeFilter.SHOW_TEXT,
        );
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          const parent = n.parentElement!;
          if (parent.closest("script, style") !== null) continue;
          if (!parent.checkVisibility()) continue;
          // A word inside a name, and a command's flag with its dashes, breaks
          // inside only when it alone is wider than its box.
          for (const m of (n.textContent ?? "").matchAll(
            /(?:--)?[A-Za-z0-9]+[_.\-/]?/g,
          )) {
            // A hash is an id: it may break anywhere.
            if (/^[0-9a-f]{16,}/.test(m[0])) continue;
            const range = document.createRange();
            range.setStart(n, m.index);
            range.setEnd(n, m.index + m[0].length);
            const rects = [...range.getClientRects()].filter(
              (r) => r.width > 0.5,
            );
            if (new Set(rects.map((r) => Math.round(r.top))).size < 2) continue;
            let box = parent;
            while (getComputedStyle(box).display.startsWith("inline"))
              box = box.parentElement!;
            const style = getComputedStyle(box);
            const room =
              box.clientWidth -
              parseFloat(style.paddingLeft) -
              parseFloat(style.paddingRight);
            if (rects.reduce((w, r) => w + r.width, 0) <= room)
              split.push(`${parent.tagName}.${parent.className} ${m[0]}`);
          }
        }
        return [...new Set(split)];
      });

    const openEverything = async (page: Page): Promise<void> => {
      // A fold-out opened draws its content afterwards, so open and wait again.
      for (let round = 0; round < 6; round++) {
        await page.evaluate(() => {
          for (const d of document.querySelectorAll("details")) d.open = true;
        });
        await page.waitForTimeout(200);
      }
    };

    it.each([320, 393, 536, 1280])(
      "at %i px keeps words whole with every fold-out open, a receipt included",
      async (width) => {
        const { page } = await open(receiptsOf());
        try {
          await page.setViewportSize({ width, height: 900 });
          await openAt(page, '[data-claim-ref^="d1::"]');
          await openEverything(page);
          expect(await page.locator(".td-t").first().isVisible()).toBe(true);
          expect(await splitWords(page)).toEqual([]);
          expect(
            await page.evaluate(() => document.documentElement.scrollWidth),
          ).toBeLessThanOrEqual(width);
        } finally {
          await page.close();
        }
      },
      120_000,
    );

    it.each([320, 393, 536, 1280])(
      "at %i px keeps words whole on the plain result and the receipt pages",
      async (width) => {
        const { bundle } = await sealEvidenceBundle(
          JSON.parse(data("result-root-bundle.json")) as Obj,
        );
        const shown = visualPages();
        const documents = [
          emitEvidenceGraphHtml(bundle, runtime),
          await shown.find((p) => p.id === "receipt-deal")!.html("light"),
          await shown.find((p) => p.id === "receipt-bilateral")!.html("light"),
        ];
        for (const [i, html] of documents.entries()) {
          const page = await browser.newPage();
          await page.addInitScript(openFirstFold);
          try {
            await page.setViewportSize({ width, height: 900 });
            const file = join(directory, `whole-${width}-${i}.html`);
            writeFileSync(file, html);
            await page.goto(`file://${file}`);
            await page.waitForSelector("details", { state: "attached" });
            if (i === 0) await page.click("button[data-claim-id]");
            await openEverything(page);
            expect(await splitWords(page)).toEqual([]);
            // The two-copy receipt (the last page): from 900 px its composition
            // tables take no line-break points, so the script's page lays them
            // out as the Python page does.
            if (i === 2) {
              const marks = await page.evaluate(() =>
                [...document.querySelectorAll("[data-composition] wbr")].map(
                  (w) => getComputedStyle(w).display !== "none",
                ),
              );
              expect(marks.length).toBeGreaterThan(0);
              expect(marks.some(Boolean)).toBe(width < 900);
              // From 900 px no table there is cut off at the right, and no short
              // heading or value takes a second line.
              if (width >= 900) {
                const cells = await page.evaluate(() => {
                  const cut = [
                    ...document.querySelectorAll(
                      "[data-composition] .cv-table-wrap",
                    ),
                  ].filter((w) => w.scrollWidth > w.clientWidth).length;
                  const split: string[] = [];
                  for (const cell of document.querySelectorAll(
                    "[data-composition] :is(th, td)",
                  )) {
                    const text = cell.textContent!.trim();
                    if (!/^[A-Za-z_-]{1,15}$/.test(text)) continue;
                    const range = document.createRange();
                    range.selectNodeContents(cell);
                    const tops = [...range.getClientRects()].map((r) =>
                      Math.round(r.top),
                    );
                    if (Math.max(...tops) - Math.min(...tops) > 8)
                      split.push(text);
                  }
                  return { cut, split };
                });
                expect(cells).toEqual({ cut: 0, split: [] });
              }
            }
          } finally {
            await page.close();
          }
        }
      },
      120_000,
    );

    it.each([320, 393])(
      "at %i px keeps the receipt's stamp labels in their columns",
      async (width) => {
        const page = await browser.newPage();
        await page.addInitScript(openFirstFold);
        try {
          await page.setViewportSize({ width: width - 15, height: 900 });
          const file = join(directory, `stamps-${width}.html`);
          const deal = visualPages().find((p) => p.id === "receipt-deal")!;
          writeFileSync(file, await deal.html("light"));
          await page.goto(`file://${file}`);
          await page.waitForSelector(".cv-rcpt-circle__name");
          // The words themselves, the fact caption's too: each line of text
          // stands between its circle's edges.
          const measured = await page.evaluate(() => {
            const outside: string[] = [];
            const circles = [...document.querySelectorAll(".cv-rcpt-circle")];
            for (const circle of circles) {
              const edge = circle.getBoundingClientRect();
              for (const said of circle.querySelectorAll(
                ".cv-rcpt-circle__label, [data-fact-words]",
              )) {
                const range = document.createRange();
                range.selectNodeContents(said);
                for (const r of range.getClientRects())
                  if (r.left < edge.left - 1 || r.right > edge.right + 1)
                    outside.push(said.textContent!);
              }
            }
            return {
              outside: [...new Set(outside)],
              facts: document.querySelectorAll("[data-fact-words]").length,
            };
          });
          expect(measured.facts).toBeGreaterThan(0);
          expect(measured.outside).toEqual([]);
        } finally {
          await page.close();
        }
      },
      120_000,
    );

    it("draws the line-break points over a very long record without failing", async () => {
      const page = await browser.newPage();
      await page.addInitScript(openFirstFold);
      try {
        const built = await build({
          entryPoints: ["src/technical-details-tree.ts"],
          bundle: true,
          format: "iife",
          globalName: "Tree",
          write: false,
        });
        await page.setContent("<!doctype html><body></body>");
        await page.addScriptTag({ content: built.outputFiles[0]!.text });
        expect(
          await page.evaluate(() => {
            const pre = document.createElement("pre");
            const text = "long_field_name " + "a ".repeat(70_000);
            pre.textContent = text;
            (
              window as unknown as {
                Tree: { allowBreaks: (el: HTMLElement) => void };
              }
            ).Tree.allowBreaks(pre);
            return {
              same: pre.textContent === text,
              breaks: pre.querySelectorAll("wbr").length,
            };
          }),
        ).toEqual({ same: true, breaks: 2 });
        // 12 UTF-16 units but 11 code points: still a long name.
        expect(
          await page.evaluate(() => {
            const span = document.createElement("span");
            span.textContent = "\u{1F600}abcd_efghi";
            (
              window as unknown as {
                Tree: { allowBreaks: (el: HTMLElement) => void };
              }
            ).Tree.allowBreaks(span);
            return span.querySelectorAll("wbr").length;
          }),
        ).toBe(1);
      } finally {
        await page.close();
      }
    }, 120_000);
  },
);
