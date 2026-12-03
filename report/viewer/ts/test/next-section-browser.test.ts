// SPDX-License-Identifier: Apache-2.0
// The "Next" section (capsule-viewer#713 step 6), read in Chromium on every committed x-deal-v1 receipt page: it comes after the
// Checks and before the closing lines, holds the Save proof action and the rows that start something (each visible and inside
// the screen), and the "Every sealed record" row is not on the face (it is in Technical details, which the js tests and the mocks
// tests read). Negative controls: the section moved above the Checks, and the sealed-records row put back on the face, are rejected.
import { existsSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const PAGES = readdirSync(join(ROOT, "tests", "goldens"))
  .filter((f) => /^receipt-deal-v1-.*\.html$/u.test(f))
  .map((f) => join(ROOT, "tests", "goldens", f));

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => existsSync(c ?? ""));
}
const executablePath = chromePath();

const READ = `(() => {
  const problems = [];
  const next = document.querySelector('[data-surface="next"]');
  const trust = document.querySelector('[data-section="trust"]');
  const closing = document.querySelector('[data-surface="closing"]');
  const action = document.querySelector('[data-surface="action"]');
  const after = (a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
  // a copy with no proof file and nothing to start has no Next section at all
  if (next === null) { if (action !== null) problems.push("Save proof drawn outside a Next section"); }
  else {
    if (!after(trust, next)) problems.push("Next is not after the Checks");
    if (closing !== null && !after(next, closing)) problems.push("Next is not before the closing line");
    if (next.querySelector("h3")?.textContent.trim() !== "Next") problems.push("Next has no heading");
    for (const el of next.querySelectorAll('[data-surface]')) {
      if (!el.checkVisibility()) problems.push(el.getAttribute("data-surface") + " is hidden");
      if (el.getBoundingClientRect().right > document.documentElement.clientWidth + 1) problems.push(el.getAttribute("data-surface") + " runs past the screen");
    }
    for (const bad of ["every-record"]) if (next.querySelector('[data-surface="' + bad + '"]') !== null) problems.push(bad + " is under Next");
  }
  // The committed pages are the L0 surface only: the sealed records are in Technical details, not on the page at all.
  if (document.querySelector('[data-surface="every-record"]') !== null) problems.push("the sealed records are on the L0 face");
  if (document.documentElement.scrollWidth > document.documentElement.clientWidth + 1) problems.push("the page is wider than the screen");
  return { hasNext: next !== null, problems };
})()`;

describe.skipIf(executablePath === undefined)(
  "Next section (#713 step 6)",
  () => {
    let browser: Browser;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
    });

    type Got = { hasNext: boolean; problems: string[] };

    it("the check rejects Next above the Checks and sealed records on the face", async () => {
      const tab = await browser.newPage({
        viewport: { width: 393, height: 900 },
      });
      try {
        await tab.emulateMedia({ media: "screen" });
        const withNext = PAGES.find((f) => /ard-clean/u.test(f))!;
        await tab.goto(pathToFileURL(withNext).href);
        await tab.evaluate(`(() => {
        const next = document.querySelector('[data-surface="next"]');
        const trust = document.querySelector('[data-section="trust"]');
        trust.before(next);
      })()`);
        expect(((await tab.evaluate(READ)) as Got).problems.join("|")).toMatch(
          /Next is not after the Checks/u,
        );
        await tab.goto(pathToFileURL(withNext).href);
        await tab.evaluate(`(() => {
        const every = document.createElement("details");
        every.setAttribute("data-surface", "every-record");
        document.querySelector('[data-surface="trust"]').append(every);
      })()`);
        expect(((await tab.evaluate(READ)) as Got).problems.join("|")).toMatch(
          /sealed records are on the L0 face/u,
        );
      } finally {
        await tab.close();
      }
    });

    it("the receipt root paints no paper (#873): the page's own background shows in light and in dark, and the cards follow the scheme", async () => {
      const file = PAGES.find((f) => /ard-clean/u.test(f))!;
      const read = `[getComputedStyle(document.querySelector('[data-receipt-module]')).backgroundColor, getComputedStyle(document.querySelector('[data-receipt-module] .cv-rcpt-panel')).backgroundColor].join('|')`;
      for (const [scheme, want] of [
        ["light", "rgba(0, 0, 0, 0)|rgb(255, 255, 255)"],
        ["dark", "rgba(0, 0, 0, 0)|rgb(32, 39, 46)"],
      ] as const) {
        const tab = await browser.newPage({
          viewport: { width: 393, height: 900 },
        });
        try {
          await tab.emulateMedia({ media: "screen", colorScheme: scheme });
          await tab.goto(pathToFileURL(file).href);
          await tab.addStyleTag({
            content: ":root { color-scheme: light dark }",
          });
          expect(await tab.evaluate(read), scheme).toBe(want);
        } finally {
          await tab.close();
        }
      }
    });

    for (const width of [320, 393, 1280]) {
      it(`at ${width}px every receipt page: Next after the Checks, its rows visible, the sealed records not on the face`, async () => {
        let nexts = 0;
        for (const file of PAGES) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            const got = (await tab.evaluate(READ)) as Got;
            expect(got.problems, file).toEqual([]);
            nexts += got.hasNext ? 1 : 0;
          } finally {
            await tab.close();
          }
        }
        expect(nexts).toBeGreaterThan(0);
      }, 240000);
    }
  },
);
