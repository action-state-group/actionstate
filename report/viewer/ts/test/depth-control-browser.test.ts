// SPDX-License-Identifier: BSD-3-Clause
// The depth control in a browser (capsule-viewer#1283): Summary fits one
// screen at 1180 px on the airline and EU week pages, a not-met link on
// Summary opens the level that holds its target and focuses it, a shared
// ?depth= address opens at the same view, and the control comes before the
// content it governs in keyboard order.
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
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { FOLD_MARGIN } from "./helpers/layout-checks.js";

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

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

// The airline week is the Outcomes report: its one navigation replaced the depth
// control (#2416 F), so only the EU AI Act week still carries it.
const FIXTURES = ["eu-case-set-week"] as const;
// One screen at 1180 px: the 900 px height the repository's other browser tests use for these pages.
const VIEWPORT = { width: 1180, height: 900 };

describe.skipIf(executablePath === undefined)(
  "the depth control, in a browser (#1283)",
  () => {
    let browser: Browser;
    let directory: string;
    let runtime: string;
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1283-depth-"));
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
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    async function open(
      fixture: (typeof FIXTURES)[number] | "airline-case-set-week",
      search = "",
    ): Promise<{ page: Page; close: () => Promise<void> }> {
      const html = emitEvidenceGraphHtml(
        testdata(`${fixture}.bundle.json`),
        runtime,
        {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(testdata(`${fixture}.options.json`))});`,
        },
      );
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({ viewport: VIEWPORT });
      const page = await context.newPage();
      await page.goto(pathToFileURL(file).href + search);
      // The Outcomes report draws its navigation, not the control.
      await page.waitForSelector(
        fixture === "airline-case-set-week"
          ? '[data-page="outcome-report"]'
          : "[data-depth-control]",
        { state: "attached" },
      );
      // A rule report is behind the first screen's fold (actionstate#3307);
      // an address that names a view opens it by itself.
      if (search === "")
        for (const fold of await page
          .locator('[data-first-fold="full"] > summary')
          .all())
          await fold.click();
      return { page, close: () => context.close() };
    }

    it("on a phone the control's label and the level's hint are shown, and the findings line on Summary is shown (#1568)", async () => {
      const { page, close } = await open("eu-case-set-week");
      try {
        await page.setViewportSize({ width: 393, height: 852 });
        await page.getByRole("button", { name: "Summary" }).click();
        const hint = page.locator("[data-depth-hint]");
        expect(await hint.isVisible()).toBe(true);
        expect(((await hint.textContent()) ?? "").trim()).not.toBe("");
        expect(await page.locator(".cv-depth-label").isVisible()).toBe(true);
        expect(await page.locator("body").ariaSnapshot()).toContain(
          (await hint.textContent())!.trim().slice(0, 20),
        );
        expect(await page.locator("[data-findings-line]").isVisible()).toBe(
          true,
        );
      } finally {
        await close();
      }
    });

    it("on a phone in dark mode keeps the three views on one row, none white", async () => {
      const { page, close } = await open("eu-case-set-week");
      try {
        await page.setViewportSize({ width: 393, height: 852 });
        await page.emulateMedia({ colorScheme: "dark" });
        const buttons = await page.$$eval(".cv-depth button", (all) =>
          all.map((b) => ({
            top: Math.round(b.getBoundingClientRect().top),
            background: getComputedStyle(b).backgroundColor,
            pressed: b.getAttribute("aria-pressed"),
          })),
        );
        expect(buttons).toHaveLength(3);
        expect(new Set(buttons.map((b) => b.top)).size).toBe(1);
        expect(buttons.map((b) => b.background)).not.toContain(
          "rgb(255, 255, 255)",
        );
        // The chosen view is the light accent, so it stands out on the dark page.
        expect(buttons.find((b) => b.pressed === "true")?.background).toBe(
          "rgb(169, 196, 216)",
        );
      } finally {
        await close();
      }
    });

    it("the airline week, the Outcomes report, draws its navigation and no depth control (#2416 F)", async () => {
      const { page, close } = await open("airline-case-set-week");
      try {
        expect(await page.locator(".cv-nav").count()).toBe(1);
        expect(await page.locator("[data-depth-control]").count()).toBe(0);
        expect(
          await page.getByRole("button", { name: "Summary" }).count(),
        ).toBe(0);
      } finally {
        await close();
      }
    });

    for (const fixture of FIXTURES) {
      it(`${fixture}: Summary fits one screen at 1180 x 900 px, with the banner and the answer in it`, async () => {
        const { page, close } = await open(fixture);
        try {
          await page.getByRole("button", { name: "Summary" }).click();
          // Measured from the top of the report itself, below the first
          // screen and its folds.
          const seen = await page.evaluate(() => {
            const report = document.querySelector(".cv-first-body")!;
            const top = report.getBoundingClientRect().top;
            const below = (selector: string): number | undefined => {
              const node = document.querySelector(selector);
              return node === null
                ? undefined
                : node.getBoundingClientRect().bottom - top;
            };
            return {
              height: report.getBoundingClientRect().height,
              banner: below("[data-verify]")!,
              strip: below("[data-core-strip]"),
            };
          });
          // One screen: the page ends within the viewport, give or take the fonts. The hosted runner's
          // fonts wrap the EU page 64 px taller than a developer's (871 px here, 935 px there), the
          // spread FOLD_MARGIN (layout-checks) already allows for the first screen.
          expect(seen.height).toBeLessThanOrEqual(
            VIEWPORT.height + FOLD_MARGIN,
          );
          // And the banner and the strip, the answer itself, sit inside the viewport on any fonts.
          expect(seen.banner).toBeLessThanOrEqual(VIEWPORT.height);
          expect(seen.strip ?? 0).toBeLessThanOrEqual(VIEWPORT.height);
        } finally {
          await close();
        }
      });

      it(`${fixture}: a shared ?depth=summary opens at Summary and the control is first in keyboard order`, async () => {
        const { page, close } = await open(fixture, "?depth=summary");
        try {
          expect(
            await page
              .getByRole("button", { name: "Summary" })
              .getAttribute("aria-pressed"),
          ).toBe("true");
          expect(await page.locator("[data-region=L1]").isHidden()).toBe(true);
          // Tab from the top of the page: the first control a keyboard reaches that is a depth button
          // comes before any link or button in the levels it closes.
          const order = await page.evaluate(() => {
            const all = [
              ...document.querySelectorAll<HTMLElement>(
                "a[href], button, summary",
              ),
            ];
            const first = document.querySelector<HTMLElement>(
              "[data-depth-control] button",
            )!;
            const l1 = document.querySelector("[data-region=L1]")!;
            const inLevels = all.filter((n) => l1.contains(n));
            return inLevels.every(
              (n) =>
                first.compareDocumentPosition(n) &
                Node.DOCUMENT_POSITION_FOLLOWING,
            );
          });
          expect(order).toBe(true);
        } finally {
          await close();
        }
      });

      it(`${fixture}: a not-met link on Summary opens the level that holds its target and focuses it`, async () => {
        const { page, close } = await open(fixture, "?depth=summary");
        try {
          // The last failed row's link, as core-counts-browser does: its first claim is far from the viewport.
          const link = page
            .locator("[data-core-counts] [data-failed-rows] > li > a")
            .last();
          // The fixtures hold not-met claims, so the link must exist.
          expect(await link.count()).toBeGreaterThan(0);
          const first = await page.evaluate(() => {
            const links = [
              ...document.querySelectorAll<HTMLAnchorElement>(
                "[data-core-counts] [data-failed-rows] > li > a",
              ),
            ];
            const row = document.querySelector<HTMLElement>(
              links[links.length - 1]!.getAttribute("href")!,
            )!;
            return (
              JSON.parse(row.dataset.notMetClaims ?? "[]") as { id: string }[]
            )[0]!.id;
          });
          await link.focus();
          await page.keyboard.press("Enter");
          await page.waitForTimeout(300);
          // Focus lands on that claim, which Summary had closed.
          expect(
            await page.evaluate(
              (id) =>
                document.activeElement?.closest(`[data-claim-ref="${id}"]`) !==
                null,
              first,
            ),
          ).toBe(true);
        } finally {
          await close();
        }
      });
    }
  },
);
