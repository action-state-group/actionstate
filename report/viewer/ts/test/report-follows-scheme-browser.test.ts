// SPDX-License-Identifier: Apache-2.0
/**
 * A standalone report page follows the reader's colour scheme (capsule-viewer#1275, the
 * second half of #1259), as the History pages and a receipt under a host that declares a
 * scheme do (#878). Nothing here sets `colorScheme` on a node: the page is opened under a
 * browser colour scheme, with and without a host that declares one, and the real colours
 * of its body, its text and its summary row's seal status are read.
 */
import { openFirstFold } from "./helpers/open-first-fold.js";
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { chromium, type Browser, type Page } from "playwright-core";
import { visualPages } from "./helpers/visual-pages.js";

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

/** Relative luminance of an `rgb(...)` / `rgba(...)` string. */
function luminance(rgb: string): number {
  const m = /rgba?\((\d+), (\d+), (\d+)/u.exec(rgb);
  if (m === null) throw new Error(`not a colour: ${rgb}`);
  const [r, g, b] = [m[1], m[2], m[3]].map((v) => {
    const c = Number(v) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

/** The kinds of report page: a case-set page, and the two without the notice. */
const IDS = [
  "report-airline-week-case-set",
  "report-eu",
  "report-outcomes",
  "report-generic",
  "report-rows",
  "report-evaluation-summary",
] as const;

describe.skipIf(executablePath === undefined)(
  "a report page follows the reader's colour scheme (#1275)",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-follow-"));
      browser = await chromium.launch({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** Opens a page under a browser scheme, with the host's own stylesheet after the shell's. */
    async function open(
      id: string,
      width: number,
      system: "light" | "dark",
      host = "",
    ): Promise<Page> {
      const page = visualPages().find((p) => p.id === id);
      if (page === undefined) throw new Error(`no page ${id}`);
      const html = (await page.html("light")).replace(
        "</head>",
        `<style>${host}</style></head>`,
      );
      const file = join(directory, `follow-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        // the host's stylesheet is not one the page's CSP hashes
        bypassCSP: host !== "",
        viewport: { width, height: 900 },
        colorScheme: system,
        locale: "en-US",
        timezoneId: "America/Chicago",
      });
      await context.setOffline(true);
      const tab = await context.newPage();
      await tab.addInitScript(openFirstFold);
      await tab.goto(`file://${file}`);
      await tab.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await tab
        .locator(page.region)
        .first()
        .waitFor({ state: "visible", timeout: 30000 });
      return tab;
    }

    /** The colours a reader sees: the body's background and text, and the first summary row's seal status. */
    const look = (tab: Page) =>
      tab.evaluate(() => {
        const body = getComputedStyle(document.body);
        const seal = document.querySelector("[data-record-status]");
        return {
          scheme: getComputedStyle(document.documentElement).colorScheme,
          background: body.backgroundColor,
          text: body.color,
          seal: seal === null ? null : getComputedStyle(seal).color,
        };
      });

    for (const id of IDS)
      for (const width of [393, 1280]) {
        it(`${id} at ${width} px: system dark paints a dark page with light text`, async () => {
          const tab = await open(id, width, "dark");
          try {
            const seen = await look(tab);
            expect(seen.scheme, "html follows the system scheme").toContain(
              "dark",
            );
            expect(luminance(seen.background)).toBeLessThan(0.05);
            expect(luminance(seen.text)).toBeGreaterThan(0.6);
            if (seen.seal !== null)
              expect(luminance(seen.seal), "the seal status").toBeGreaterThan(
                0.3,
              );
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: system light stays a light page`, async () => {
          const tab = await open(id, width, "light");
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: a host that declares light wins over a dark system`, async () => {
          const tab = await open(
            id,
            width,
            "dark",
            ":root{color-scheme:light}",
          );
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
          } finally {
            await tab.context().close();
          }
        });

        it(`${id} at ${width} px: a host that declares dark wins over a light system`, async () => {
          const tab = await open(
            id,
            width,
            "light",
            ":root{color-scheme:dark}",
          );
          try {
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeLessThan(0.05);
            expect(luminance(seen.text)).toBeGreaterThan(0.6);
          } finally {
            await tab.context().close();
          }
        });
      }

    // A host may declare its scheme on the root, on the body or on #app: print stays on white paper in each.
    for (const host of [
      "html:root{color-scheme:dark}",
      "body{color-scheme:dark}",
      "#app{color-scheme:dark}",
    ])
      for (const id of IDS)
        it(`${id}: print stays on white paper under a dark system and a host that declares dark (${host})`, async () => {
          const tab = await open(id, 1280, "dark", host);
          try {
            await tab.emulateMedia({ media: "print", colorScheme: "dark" });
            const seen = await look(tab);
            expect(luminance(seen.background)).toBeGreaterThan(0.8);
            expect(luminance(seen.text)).toBeLessThan(0.1);
            // the first block a reader sees, not only the body
            const block = await tab.evaluate(() => {
              const el = document.querySelector("#app section, #app div");
              return el === null ? "" : getComputedStyle(el).color;
            });
            expect(luminance(block)).toBeLessThan(0.3);
          } finally {
            await tab.context().close();
          }
        });

    it("a receipt keeps the Technical details section's light colours under a host that declares dark", async () => {
      const tab = await open(
        "receipt-deal",
        1280,
        "dark",
        "html{color-scheme:dark}",
      );
      try {
        const heading = await tab.evaluate(() => {
          const probe = document.createElement("div");
          probe.className = "td";
          probe.innerHTML = '<h3 class="td-h">x</h3>';
          document.body.append(probe);
          return getComputedStyle(probe.querySelector("h3")!).color;
        });
        expect(heading).toBe("rgb(142, 142, 147)");
      } finally {
        await tab.context().close();
      }
    });

    it("a receipt page declares no scheme, so a dark system leaves it light", async () => {
      const tab = await open("receipt-deal", 1280, "dark");
      try {
        const seen = await look(tab);
        expect(seen.scheme).not.toContain("dark");
        expect(luminance(seen.background)).toBeGreaterThan(0.8);
      } finally {
        await tab.context().close();
      }
    });
  },
);
