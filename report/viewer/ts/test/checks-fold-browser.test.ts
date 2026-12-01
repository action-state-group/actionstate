// SPDX-License-Identifier: Apache-2.0
// The Checks fold (capsule-viewer#713 step 5), read in Chromium on every committed x-deal-v1 receipt page: the rows that did
// not pass are visible rows, outside the fold; the passed rows are inside one fold that is closed at first, hides them, and
// opens to each with its title and its limit at once (no second drawer); nothing runs past the screen at 320, 393 or 1280 px.
// A negative control moves a passed row out of the fold and must be rejected.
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
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = chromePath();

// In the page: the fold's rules, closed and then open.
const READ = `(() => {
  const problems = [];
  const trust = document.querySelector('[data-section="trust"]');
  if (trust === null) return { passed: 0, problems };
  const rows = [...trust.querySelectorAll("[data-trust-row]")];
  const passed = rows.filter((r) => r.getAttribute("data-check-state") === "passed");
  const folds = trust.querySelectorAll("[data-trust-fold]");
  if (trust.querySelector(".cv-rcpt-pill, [data-pill]:not([data-trust-fold] [data-pill])") !== null) problems.push("a tally pill is drawn");
  if (passed.length === 0) { if (folds.length !== 0) problems.push("a fold with nothing in it"); }
  else if (folds.length !== 1) problems.push(folds.length + " folds");
  // The legend says a ✓ is a test this page ran: a passed row is the page's own (by "page", or one it ran beside the verifier).
  for (const r of passed) if (r.getAttribute("data-by") !== "page" && !r.hasAttribute("data-page-ran")) problems.push(r.getAttribute("data-trust-row") + " is passed but this page did not run it");
  if (passed.length > 0 && trust.querySelector("[data-trust-legend]") === null) problems.push("no legend line");
  const fold = folds[0];
  for (const r of rows) {
    const inside = fold !== undefined && fold.contains(r);
    const isPassed = r.getAttribute("data-check-state") === "passed";
    if (inside !== isPassed) problems.push(r.getAttribute("data-trust-row") + ": " + (isPassed ? "passed row outside the fold" : "a row that did not pass is inside the fold"));
    if (!isPassed && !r.checkVisibility()) problems.push(r.getAttribute("data-trust-row") + " is hidden");
  }
  const over = () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1;
  if (fold !== undefined) {
    const details = fold.querySelector(":scope > details");
    // As drawn: closed, and the passed rows are not shown.
    if (details.open) problems.push("the fold starts open");
    for (const r of passed) if (r.checkVisibility()) problems.push(r.getAttribute("data-trust-row") + " shows as drawn");
    details.open = false;
    for (const r of passed) if (r.checkVisibility()) problems.push(r.getAttribute("data-trust-row") + " shows while the fold is closed");
    if (over()) problems.push("the closed page is wider than the screen");
    details.open = true;
    for (const r of passed) {
      if (!r.checkVisibility()) { problems.push(r.getAttribute("data-trust-row") + " is hidden in the open fold"); continue; }
      if (r.querySelector("details, summary") !== null) problems.push(r.getAttribute("data-trust-row") + " has a second drawer");
      const label = r.querySelector(".cv-rcpt-proof__label"), more = r.querySelector(".cv-rcpt-proof__more");
      if (!label.textContent.trim() || !label.checkVisibility() || label.getBoundingClientRect().height === 0) problems.push(r.getAttribute("data-trust-row") + " has no visible title");
      if (!more.textContent.trim() || !more.checkVisibility() || more.getBoundingClientRect().height === 0) problems.push(r.getAttribute("data-trust-row") + " has no visible limit");
      const b = r.getBoundingClientRect();
      if (b.right > document.documentElement.clientWidth + 1) problems.push(r.getAttribute("data-trust-row") + " runs past the screen");
    }
    if (over()) problems.push("the open page is wider than the screen");
    details.open = false;
  }
  return { passed: passed.length, problems };
})()`;

describe.skipIf(executablePath === undefined)(
  "checks fold (#713 step 5)",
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

    type Got = { passed: number; problems: string[] };

    it("the check rejects a passed row left outside the fold", async () => {
      const tab = await browser.newPage({
        viewport: { width: 393, height: 900 },
      });
      try {
        await tab.emulateMedia({ media: "screen" });
        await tab.goto(pathToFileURL(PAGES[0]!).href);
        await tab.evaluate(`(() => {
        const fold = document.querySelector("[data-trust-fold]");
        fold.parentElement.append(fold.querySelector("[data-trust-row]"));
      })()`);
        const got = (await tab.evaluate(READ)) as Got;
        expect(got.problems.join("|")).toMatch(/passed row outside the fold/u);
      } finally {
        await tab.close();
      }
    });

    it("the check rejects a fold drawn open and a limit hidden by CSS", async () => {
      const tab = await browser.newPage({
        viewport: { width: 393, height: 900 },
      });
      try {
        await tab.emulateMedia({ media: "screen" });
        await tab.goto(pathToFileURL(PAGES[0]!).href);
        await tab.evaluate(
          `document.querySelector("[data-trust-fold] > details").open = true`,
        );
        expect(((await tab.evaluate(READ)) as Got).problems.join("|")).toMatch(
          /the fold starts open/u,
        );
        await tab.goto(pathToFileURL(PAGES[0]!).href);
        await tab.addStyleTag({
          content: "[data-trust-fold] .cv-rcpt-proof__more { display: none }",
        });
        expect(((await tab.evaluate(READ)) as Got).problems.join("|")).toMatch(
          /no visible limit/u,
        );
      } finally {
        await tab.close();
      }
    });

    for (const width of [320, 393, 1280]) {
      it(`at ${width}px every receipt page: the rows that did not pass stay rows, the passed ones are one closed fold that opens to title and limit`, async () => {
        let passed = 0;
        for (const file of PAGES) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            const got = (await tab.evaluate(READ)) as Got;
            expect(got.problems, file).toEqual([]);
            passed += got.passed;
          } finally {
            await tab.close();
          }
        }
        expect(passed).toBeGreaterThan(0);
      }, 240000);
    }
  },
);
