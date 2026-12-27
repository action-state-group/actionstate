// SPDX-License-Identifier: Apache-2.0
/** The month page's shell in a real browser: phone and desk widths, light and dark (actionstate#3655). */
import { existsSync } from "node:fs";
import { JSDOM } from "jsdom";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { chromium, type Browser } from "playwright-core";
import { MONTH_REPORT_CSS, renderMonthReport } from "../src/month-report.js";
import { noCounts, type State } from "../src/month-report-rows.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const counts = (over: Partial<Record<State, number>>) => ({
  ...noCounts(),
  ...over,
});

function html(): string {
  const doc = new JSDOM("").window.document;
  const old = doc.createElement("p");
  old.textContent = "as it was";
  const long = "a long requirement name ".repeat(8);
  const page = renderMonthReport(
    doc,
    {
      title: "Report",
      period: { from: "2026-12-01", to: "2026-12-27" },
      kind: "obligations",
      cases: 26,
      records: 270,
      witness: "absent",
      passed: true,
      groups: [
        {
          key: "a",
          cite: "Art 50(1), (5)",
          title: long,
          rules: ["x", "y"].map((id) => ({
            id,
            label: long,
            tiers: [
              { tier: "judged", counts: counts({ met: 20, "not-met": 6 }) },
            ],
          })),
        },
      ],
    },
    old,
  );
  return `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><style>:root{color-scheme:light dark}body{margin:0}${MONTH_REPORT_CSS}</style>${page.outerHTML}`;
}

describe.skipIf(executablePath === undefined)(
  "the month page in a browser",
  () => {
    let browser: Browser;
    beforeAll(async () => {
      browser = await chromium.launch({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
    });

    for (const width of [393, 1280])
      for (const colorScheme of ["light", "dark"] as const)
        it(`fits ${width}px in ${colorScheme}, with Full record closed`, async () => {
          const context = await browser.newContext({
            viewport: { width, height: 900 },
            colorScheme,
            offline: true,
          });
          const page = await context.newPage();
          await page.setContent(html());
          const read = await page.evaluate(() => {
            const h = document.querySelector("h1")!;
            return {
              wide: document.documentElement.scrollWidth,
              text: getComputedStyle(h).color,
              old: document
                .querySelector(".cv-month-full p")!
                .checkVisibility(),
            };
          });
          await context.close();
          expect(read.wide).toBe(width);
          expect(read.old).toBe(false);
          const [r] = /\d+/u.exec(read.text)!;
          if (colorScheme === "dark") expect(Number(r)).toBeGreaterThan(160);
          else expect(Number(r)).toBeLessThan(96);
        });
  },
);
