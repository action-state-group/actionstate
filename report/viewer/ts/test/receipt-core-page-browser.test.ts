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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// The core on a receipt page (capsule-viewer#489) in a real browser: the
// holder's x-deal-v1 keep copy with capsulectl's report, drawn by the page
// runtime and the deal receipt module under the page's CSP. The page settles
// with the module kept (the frame checks a browser runs after render pass),
// nothing is blocked, and the receipt's links to the core's check list open
// it, at L0 where it starts closed and at L2. Skipped where there is no
// Chromium.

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
const repo = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "..", ...parts), "utf8");
const DEAL_MODULE = repo("go", "receipt", "receipt_deal.js");
const DEAL_MANIFEST = JSON.parse(
  repo("go", "receipt", "manifest-deal.json"),
) as {
  executable: { style_sha256: string[] };
};
const KEEP = JSON.parse(
  repo("tests", "testdata", "deal-v1", "keep-copy.bundle.json"),
) as Obj;
const report = (): Obj => {
  const r = JSON.parse(
    repo("tests", "testdata", "deal-v1", "keep-copy.verify.json"),
  ) as Obj;
  (r["extensions"] as Obj[]).find((e) => e["kind"] === "x-deal-v1")![
    "witnessed"
  ] = { status: "verified", witness: "W", at: "2026-11-25T14:41:19Z" };
  return r;
};

describe.skipIf(executablePath === undefined)(
  "a receipt page's core in a browser (#489)",
  () => {
    let browser: Browser;
    let runtime = "";
    let directory = "";

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "aac-viewer-receipt-core-"));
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

    async function open(depth: "L0" | "L2"): Promise<Page> {
      const html = emitEvidenceGraphHtml(KEEP, runtime, {
        coreRuntimeSha256: hex(runtime),
        modules: [
          {
            code: DEAL_MODULE,
            sha256: hex(DEAL_MODULE),
            styleSha256: DEAL_MANIFEST.executable.style_sha256,
          },
        ],
        bootstrap: `const REPORT = ${escapeJsonForHtmlScript(JSON.stringify(report()))}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, { depth: '${depth}', verifierReport: REPORT });`,
      });
      const page = await browser.newPage();
      await page.addInitScript(() => {
        const seen: string[] = [];
        (globalThis as unknown as { __violations: string[] }).__violations =
          seen;
        document.addEventListener("securitypolicyviolation", (event) =>
          seen.push(`${event.effectiveDirective} ${event.blockedURI}`),
        );
      });
      const file = join(directory, `page-${depth}.html`);
      writeFileSync(file, html);
      await page.goto(`file://${file}`);
      // The render, the settled frame checks included.
      await page.evaluate(
        () => (globalThis as unknown as { __drawn: Promise<void> }).__drawn,
      );
      return page;
    }

    for (const depth of ["L0", "L2"] as const)
      it(`keeps the module, blocks nothing, and its links open the core's list at ${depth}`, async () => {
        const page = await open(depth);
        try {
          expect(await page.$("[data-refusal]")).toBeNull();
          expect(
            await page.$(
              '[data-receipt-module="capsuleviewer.receipt.deal/v1"]',
            ),
          ).not.toBeNull();
          expect(
            await page.evaluate(
              () =>
                (globalThis as unknown as { __violations: string[] })
                  .__violations,
            ),
          ).toEqual([]);
          // The core's check card sits inside the module's one "Technical details" disclosure,
          // after "For checkers", as a section of its own (#549): it is open when that is.
          const isOpen = (): Promise<boolean> =>
            page.$eval("#cv-checked", (node) => {
              const outer = node.closest("details");
              return outer !== null && outer.open;
            });
          expect(
            await page.$eval(
              "#cv-checked",
              (node) =>
                node.tagName === "SECTION" &&
                node.closest("details") ===
                  document.querySelector('[data-level="L2"] > details'),
            ),
          ).toBe(true);
          expect(await isOpen()).toBe(depth === "L2");
          const closeTechnical = (): Promise<unknown> =>
            page.$$eval('[data-level="L2"] > details', (nodes) =>
              nodes.forEach((n) => ((n as HTMLDetailsElement).open = false)),
            );
          // The banner's link opens the disclosure around the card before it scrolls to it.
          await closeTechnical();
          expect(await isOpen()).toBe(false);
          await page.click("a.cv-shell-link");
          expect(await isOpen()).toBe(true);
          expect(await page.isVisible("#cv-checked")).toBe(true);
          // The witness row of the module's check list links to the core's line (#489); the check list's own "see the core"
          // link is gone with the second list (#682). The row is in the first layer; its grey line, which holds the link, is inside the row
          // since #713 step 6, so a reader opens the row first.
          await closeTechnical();
          // The passed witness row sits in the passed fold (#790 item 4): open the fold, whose row is flat.
          await page.click('[data-trust-fold="passed"] > details > summary');
          await page.click(
            '[data-trust-row="witnesses"] a[data-cites-core="witness"]',
          );
          expect(await isOpen()).toBe(true);
          // What the link lands on can be read: the core's list and line.
          expect(await page.isVisible("#cv-checked [data-witness-line]")).toBe(
            true,
          );
          // No witness notice stands above the headline (#682).
          expect(await page.$("[data-witness-notice]")).toBeNull();
        } finally {
          await page.close();
        }
      });

    type Box = { left: number; right: number };
    for (const scheme of ["light", "dark"] as const)
      for (const width of [1280, 390] as const)
        it(`draws the header block on the page's own background, inset like the card, in ${scheme} at ${width}px`, async () => {
          const page = await open("L0");
          try {
            await page.setViewportSize({ width, height: 900 });
            await page.emulateMedia({ colorScheme: scheme });
            // A dark host declares the dark scheme (which turns the receipt's light-dark() tokens) and paints its own dark page.
            await page.evaluate((s) => {
              document.documentElement.style.colorScheme = s;
              if (s === "dark") document.body.style.background = "#14181c";
            }, scheme);
            const got = await page.evaluate(() => {
              const effective = (node: Element): string => {
                for (
                  let at: Element | null = node;
                  at !== null;
                  at = at.parentElement
                ) {
                  const color = getComputedStyle(at).backgroundColor;
                  if (color !== "rgba(0, 0, 0, 0)" && color !== "transparent")
                    return color;
                }
                return "canvas";
              };
              const textLeft = (node: Element): number => {
                const range = document.createRange();
                range.selectNodeContents(node);
                return range.getBoundingClientRect().left;
              };
              const box = (node: Element): { left: number; right: number } => {
                const r = node.getBoundingClientRect();
                return { left: r.left, right: r.right };
              };
              const module = document.querySelector(
                '[data-receipt-module="capsuleviewer.receipt.deal/v1"]',
              )!;
              const header = module.querySelector('[data-surface="header"]')!;
              const asof = module.querySelector('[data-surface="asof"]')!;
              const closing = module.querySelector('[data-surface="closing"]')!;
              // The deal receipt is one card (#814 item 1): the header, the as-of line and the closing line are inside it, and its own text
              // (a section heading) starts where theirs does.
              const card = module.querySelector(".cv-rcpt")!;
              const cardHeading = module.querySelector(
                '[data-surface="trust"] .cv-rcpt-h',
              )!;
              const bars = [...document.querySelectorAll(".cv-shell-bar")];
              return {
                pageBackground: effective(document.body),
                moduleOwn: getComputedStyle(module).backgroundColor,
                header: effective(header),
                asof: effective(asof),
                bars: bars.map(effective),
                barCount: bars.length,
                barBoxes: bars.map(box),
                headerText: textLeft(header.querySelector(".cv-rcpt-title")!),
                asofText: textLeft(asof),
                closing: effective(closing),
                closingText: textLeft(closing),
                cardText: textLeft(cardHeading),
                cardSurface: effective(card),
                cardBox: box(card),
                headerInk: getComputedStyle(
                  header.querySelector(".cv-rcpt-title")!,
                ).color,
                asofInk: getComputedStyle(asof).color,
                pillInsideModule:
                  module.querySelector("[data-verify]") !== null,
              };
            });
            // The module itself paints nothing; the header block and the as-of line sit on the card's own surface.
            expect(got.moduleOwn).toBe("rgba(0, 0, 0, 0)");
            expect(got.header).toBe(got.cardSurface);
            expect(got.asof).toBe(got.cardSurface);
            // The "Unchanged since it was sealed" pill's bars, drawn by the outer page, sit on it too.
            expect(got.barCount).toBeGreaterThan(0);
            for (const bar of got.bars) expect(bar).toBe(got.pageBackground);
            expect(got.pillInsideModule).toBe(false);
            // The label and the line stay readable on that background.
            const lum = (css: string): number => {
              const c = (css.match(/[\d.]+/g) ?? []).slice(0, 3).map((v) => {
                const x = Number(v) / 255;
                return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
              });
              return 0.2126 * c[0]! + 0.7152 * c[1]! + 0.0722 * c[2]!;
            };
            const contrast = (a: string, b: string): number => {
              const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
              return (hi! + 0.05) / (lo! + 0.05);
            };
            expect(contrast(got.headerInk, got.cardSurface)).toBeGreaterThan(
              4.5,
            );
            expect(contrast(got.asofInk, got.cardSurface)).toBeGreaterThan(4.5);
            // The label and the as-of line start where the card's own text starts (its padding and border).
            expect(Math.abs(got.headerText - got.cardText)).toBeLessThan(0.5);
            expect(Math.abs(got.asofText - got.cardText)).toBeLessThan(0.5);
            // So does the closing line, the card's last block.
            expect(got.closing).toBe(got.cardSurface);
            expect(Math.abs(got.closingText - got.cardText)).toBeLessThan(0.5);
            expect(got.cardText - got.cardBox.left).toBeGreaterThan(16);
            // The bars span the card's width: the pill ends at the card's edge.
            for (const bar of got.barBoxes as Box[]) {
              expect(Math.abs(bar.left - got.cardBox.left)).toBeLessThan(0.5);
              expect(Math.abs(bar.right - got.cardBox.right)).toBeLessThan(0.5);
            }
          } finally {
            await page.close();
          }
        });

    it("keeps the paper off the module root in every receipt kind's script", () => {
      for (const kind of [
        "deal",
        "seller",
        "provider",
        "bilateral",
        "unilateral",
      ]) {
        const script = repo("go", "receipt", `receipt_${kind}.js`);
        // The stylesheet is embedded as a string literal, in either quote.
        const literal =
          /var RECEIPT_CSS=("(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*')[;,]/.exec(
            script,
          );
        expect(literal, kind).not.toBeNull();
        const css = new Function(`return ${literal![1]!};`)() as string;
        expect(css, kind).toContain(
          "[data-receipt-module]{background:transparent}",
        );
        expect(css, kind).not.toMatch(
          /\]\s*\{\s*background:\s*var\(--cv-color-paper\)/,
        );
      }
    });
  },
);
