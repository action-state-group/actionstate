// SPDX-License-Identifier: Apache-2.0
/**
 * A report page drawn in a host with no shell stylesheet (no --aac tokens, no declared colour scheme) stays readable
 * where the host paints a dark page of its own (capsule-viewer#1066: the iPhone test pages, opened in the Claude app, drew
 * black text on a dark grey page). The shell's base stylesheet is taken out of the emitted page and the host paints
 * its own background without declaring a scheme; the real colours of the text and of a link are read.
 */
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { createHash } from "node:crypto";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { chromium, type Browser } from "playwright-core";
import { visualPages } from "./helpers/visual-pages.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

function luminance(rgb: string): number {
  const m = /rgba?\((\d+), (\d+), (\d+)/u.exec(rgb);
  if (m === null) throw new Error(`not a colour: ${rgb}`);
  const [r, g, b] = [m[1], m[2], m[3]].map((v) => {
    const c = Number(v) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}
const contrast = (a: string, b: string): number => {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};

describe.skipIf(executablePath === undefined)(
  "a report page without the shell stylesheet reads on the host's own page (#1066)",
  () => {
    let browser: Browser;
    let directory = "";
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-noshell-"));
      browser = await chromium.launch({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    for (const blocked of [false, true])
      for (const [system, hostPage] of [
        ["dark", "rgb(28, 28, 30)"],
        ["light", "rgb(255, 255, 255)"],
      ] as const)
        it(`${blocked ? "styles a script inserts blocked" : "styles allowed"}, system ${system}, host page ${hostPage}: the text and a link read at 4.5:1 or better`, async () => {
          const page = visualPages().find((p) => p.id === "report-rows")!;
          let html = await page.html("light");
          // the shell's base stylesheet is the page's first style element
          html = html.replace(/<style>[\s\S]*?<\/style>/u, "");
          const hostStyle = `body{background:${hostPage}}`;
          html = html.replace("</head>", `<style>${hostStyle}</style></head>`);
          if (blocked) {
            // the Claude app's artifact page keeps the page's own static style but not a style a script inserts: a policy
            // whose style-src names only the host style's hash (the page's scripts keep their own hashes)
            const hash = createHash("sha256")
              .update(hostStyle)
              .digest("base64");
            html = html.replace(
              /style-src [^;"]*/u,
              `style-src 'sha256-${hash}'`,
            );
          }
          const file = join(directory, `noshell-${blocked}-${system}.html`);
          writeFileSync(file, html);
          const context = await browser.newContext({
            bypassCSP: !blocked,
            viewport: { width: 393, height: 900 },
            colorScheme: system,
          });
          await context.setOffline(true);
          const tab = await context.newPage();
          try {
            await tab.goto(`file://${file}`);
            await tab.evaluate(
              () =>
                (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
            );
            await tab
              .locator(page.region)
              .first()
              .waitFor({ state: "visible", timeout: 30000 });
            // an opened row's detail cell is inserted only on the click
            await tab.locator("table.cv-rows button").first().click();
            await tab
              .locator("table.cv-rows tr[data-row-detail] > td")
              .first()
              .waitFor({ state: "attached" });
            const seen = await tab.evaluate(() => {
              const scope = document.querySelector(
                "style[data-report-page-css]",
              )?.parentElement as HTMLElement | null | undefined;
              const link = document.querySelector(
                "#app a[href]",
              ) as HTMLElement | null;
              // Text on a box the report paints itself (its legend, an opened row's detail) and its muted hints.
              const boxes = [
                ".cv-legend",
                "tr[data-row-detail] > td",
                ".cv-hint",
                "[data-report-date] .cv-opens",
              ].flatMap((selector) =>
                [...document.querySelectorAll<HTMLElement>(selector)].map(
                  (el) => {
                    const own = getComputedStyle(el);
                    return {
                      selector,
                      color: own.color,
                      background: own.backgroundColor,
                    };
                  },
                ),
              );
              return {
                text: scope == null ? null : getComputedStyle(scope).color,
                link: link === null ? null : getComputedStyle(link).color,
                boxes,
              };
            });
            expect(
              seen.text,
              "the report's container is on the page",
            ).not.toBeNull();
            expect(contrast(seen.text!, hostPage)).toBeGreaterThanOrEqual(4.5);
            expect(
              seen.boxes.some((b) =>
                b.selector.startsWith("tr[data-row-detail]"),
              ),
              "the opened row's detail cell is on the page",
            ).toBe(true);
            expect(
              seen.boxes.length,
              "the page has a legend or hints",
            ).toBeGreaterThan(0);
            for (const box of seen.boxes)
              expect(
                contrast(
                  box.color,
                  // a box with no paint of its own shows the host page
                  box.background === "rgba(0, 0, 0, 0)"
                    ? hostPage
                    : box.background,
                ),
                `${box.selector}: ${box.color} on ${box.background}`,
              ).toBeGreaterThanOrEqual(4.5);
            if (seen.link !== null)
              expect(contrast(seen.link, hostPage)).toBeGreaterThanOrEqual(4.5);
          } finally {
            await context.close();
          }
        });
  },
);
