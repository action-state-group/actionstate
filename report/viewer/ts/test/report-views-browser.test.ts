// SPDX-License-Identifier: BSD-3-Clause
// The four views in a browser (capsule-viewer#801, docs/design/report-views.md
// section 6, Tests "Browser"): each page opened from file:// with the network
// off, every view shown by a click, Day / Week and the requirement pick
// operated; at 1280 px the first screen holds the module's line (the answer)
// and the verification banner, and the aggregate and the check counts follow
// the banner (#1282, presentation contract 9.1); at 393 px no view scrolls sideways; a printed
// page shows the view on screen and no switcher.

import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { DRAWN_SELECTOR_MS, launchChromium } from "./helpers/hang-ceiling.js";
import { hostPage, visualPages } from "./helpers/visual-pages.js";
import { openFirstFold } from "./helpers/open-first-fold.js";

type Obj = Record<string, unknown>;

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const VIEWS = ["all", "day", "contact", "obligation"] as const;

interface ViewPage {
  readonly id: string;
  readonly html: () => Promise<string>;
}

const PAGES: readonly ViewPage[] = [
  ...[
    "report-outcomes",
    "report-eu",
    "report-airline-week",
    "report-eu-week",
  ].map((id): ViewPage => {
    const page = visualPages().find((p) => p.id === id)!;
    return { id, html: () => page.html("light") };
  }),
  {
    id: "report-generic",
    html: () => {
      const c = (
        JSON.parse(
          readFileSync(
            resolve(
              process.cwd(),
              "..",
              "vectors",
              "contract-report-page",
              "cases.json",
            ),
            "utf8",
          ),
        ) as { cases: { name: string; bundle: Obj }[] }
      ).cases.find((x) => x.name === "result-generic")!;
      return hostPage(c.bundle, "");
    },
  },
];

describe.skipIf(executablePath === undefined)(
  "the four views in a browser",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-views-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** The page from file://, the network off, drawn. */
    async function open(page: ViewPage, width: number): Promise<Page> {
      const file = join(directory, `views-${count++}.html`);
      writeFileSync(file, await page.html());
      const context = await browser.newContext({
        viewport: { width, height: 800 },
        deviceScaleFactor: 1,
        locale: "en-US",
      });
      await context.setOffline(true);
      const tab = await context.newPage();
      await tab.addInitScript(openFirstFold);
      await tab.goto(`file://${file}`);
      await tab.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await tab
        .locator("[data-viewset]")
        .first()
        // Drawn by now (`__drawn` resolved): a view switcher never drawn
        // fails in seconds, not at the hang ceiling (#1450).
        .waitFor({ state: "attached", timeout: DRAWN_SELECTOR_MS });
      return tab;
    }

    const pick = (tab: Page, view: string): Promise<void> =>
      tab
        .locator(
          `[data-viewset] [data-view-pick] label:has(input[value="${view}"])`,
        )
        .click();

    for (const page of PAGES)
      it(`${page.id}: each view shown by a click, its choices operated, and no view scrolls sideways at 393 px`, async () => {
        const tab = await open(page, 393);
        try {
          for (const view of VIEWS) {
            // The Outcomes report offers no By rule view (#2421).
            if (
              (await tab
                .locator(`[data-view-pick] input[value="${view}"]`)
                .count()) === 0
            )
              continue;
            await pick(tab, view);
            const shown = await tab.evaluate(() =>
              [...document.querySelectorAll<HTMLElement>("[data-view-panel]")]
                .filter((p) => p.checkVisibility())
                .map((p) => p.dataset.viewPanel),
            );
            // The All pane holds the rules, so it stays shown; only its list
            // gives way to the grouped view chosen.
            expect(shown, view).toEqual(
              view === "all" ? ["all"] : ["all", view],
            );
            // A page with a conversation list shows it only for List.
            if ((await tab.locator("[data-view-conversations]").count()) > 0)
              expect(
                await tab
                  .locator("[data-view-conversations]")
                  .first()
                  .isVisible(),
                `${view}: the list shows only for List`,
              ).toBe(view === "all" ? true : false);
            // Each choice inside the view (Day / Week, the requirement pick).
            const choices = tab.locator(
              `[data-view-panel="${view}"] [data-choice-group] > .vs-pick label`,
            );
            const n = Math.min(await choices.count(), 3);
            for (let i = n - 1; i >= 0; i--) await choices.nth(i).click();
            // A real report's ids are long and hold no space (0.47.0 hand
            // run): the groups and the pick wrap them.
            await tab.evaluate(() =>
              document
                .querySelectorAll(".vs-claim code, .vs-pick label span")
                .forEach((e) => {
                  e.textContent =
                    "tau2:airline:task-10:trial-0::art5b.no_exploiting_vulnerabilities_of_a_natural_person";
                }),
            );
            const wide = await tab.evaluate(() => ({
              sw: document.documentElement.scrollWidth,
              iw: window.innerWidth,
            }));
            expect(wide.sw, `${page.id} ${view}: no sideways scroll`).toBe(
              wide.iw,
            );
          }
        } finally {
          await tab.context().close();
        }
      }, 180_000);

    // #1282: machinery lives in the proofs drawer. As a reader first sees the
    // page (every drawer closed) there is no toggle-glyph legend, no source
    // chips, no record hash and no "adjudications 0" line; after the proofs
    // drawer opens the legend and the source chips are there.
    for (const id of ["report-airline-week", "report-eu-week", "report-eu"])
      for (const width of [1180, 393])
        it(`${id} at ${width} px: the legend, source chips, hashes and empty adjudication lines wait in the proofs drawer`, async () => {
          const tab = await open(PAGES.find((p) => p.id === id)!, width);
          try {
            const seen = (): Promise<{
              legend: number;
              chips: number;
              hashes: string[];
              empty: boolean;
              text: string;
            }> =>
              tab.evaluate(() => {
                const shown = (el: Element): boolean =>
                  (el as HTMLElement).checkVisibility();
                const text = document.body.innerText;
                return {
                  legend: [
                    ...document.querySelectorAll(
                      '[data-legend="words-and-toggles"]',
                    ),
                  ].filter(shown).length,
                  chips: [...document.querySelectorAll(".cv-src")].filter(shown)
                    .length,
                  hashes: text.match(/\b[0-9a-f]{16,}\b/gu) ?? [],
                  empty:
                    /\b0 adjudications?\b/u.test(text) ||
                    [
                      ...document.querySelectorAll('[data-adjudications="0"]'),
                    ].some(shown),
                  text,
                };
              });
            const first = await seen();
            expect(first.legend, "toggle legend").toBe(0);
            expect(first.chips, "source chips").toBe(0);
            expect(first.hashes, "record hashes").toEqual([]);
            expect(first.empty, "adjudications 0").toBe(false);
            const proofs = tab
              .locator('[data-section="report-proofs"] > details > summary')
              .first();
            await proofs.click();
            await tab.waitForFunction(
              () =>
                document.querySelector('[data-legend="words-and-toggles"]') !==
                null,
            );
            const opened = await seen();
            expect(opened.legend, "legend in the drawer").toBe(1);
            expect(opened.chips, "chips in the drawer").toBeGreaterThan(0);
            // Where they sit: the legend is the drawer's first block, and every visible chip is inside the drawer.
            const placed = await tab.evaluate(() => {
              const drawer = document.querySelector(
                '[data-section="report-proofs"]',
              )!;
              const legend = drawer.querySelector(
                '[data-legend="words-and-toggles"]',
              );
              const details = drawer.querySelector("details")!;
              const box = [...details.children].find(
                (c) => c.tagName !== "SUMMARY",
              )!;
              return {
                legendInDrawer: legend !== null,
                legendFirst:
                  legend !== null &&
                  (box.firstElementChild === legend ||
                    box.firstElementChild?.contains(legend) === true),
                chipsOutside: [...document.querySelectorAll(".cv-src")].filter(
                  (e) => !drawer.contains(e),
                ).length,
              };
            });
            expect(placed.legendInDrawer, "legend inside the drawer").toBe(
              true,
            );
            expect(placed.legendFirst, "legend first in the drawer").toBe(true);
            expect(placed.chipsOutside, "chips outside the drawer").toBe(0);
          } finally {
            await tab.context().close();
          }
        }, 180_000);

    for (const page of PAGES)
      it(`${page.id} at 1280 px: the first screen holds the module's line and the banner; the aggregate and the check counts follow the banner`, async () => {
        const tab = await open(page, 1280);
        try {
          const seen = await tab.evaluate(() => {
            const box = (selector: string) => {
              const el = document.querySelector<HTMLElement>(selector);
              if (el === null || !el.checkVisibility()) return null;
              const r = el.getBoundingClientRect();
              return {
                top: r.top + window.scrollY,
                bottom: r.bottom + window.scrollY,
              };
            };
            return {
              aggregate: box('[data-section="aggregate"]'),
              line: box("[data-opening]"),
              counts: box('[data-section="check-counts"]'),
              banner: box(".cv-shell-bar"),
              height: window.innerHeight,
              // A rule report's page starts below the first screen, in its
              // open fold (#3307).
              start:
                (document
                  .querySelector(
                    'details[data-first-fold="full"] > .cv-first-body',
                  )
                  ?.getBoundingClientRect().top ?? -window.scrollY) +
                window.scrollY,
            };
          });
          expect(seen.aggregate, "aggregate").not.toBeNull();
          expect(seen.counts, "check counts").not.toBeNull();
          expect(seen.line, "line").not.toBeNull();
          expect(seen.banner, "banner").not.toBeNull();
          expect(
            seen.line!.bottom - seen.start,
            `${page.id}: line`,
          ).toBeLessThanOrEqual(seen.height);
          expect(
            seen.banner!.bottom - seen.start,
            `${page.id}: banner`,
          ).toBeLessThanOrEqual(seen.height);
          // The answer, then the banner, then the sealed aggregate and counts.
          expect(seen.line!.bottom).toBeLessThanOrEqual(seen.banner!.top);
          expect(seen.banner!.bottom).toBeLessThanOrEqual(seen.aggregate!.top);
          expect(seen.aggregate!.bottom).toBeLessThanOrEqual(seen.counts!.top);
        } finally {
          await tab.context().close();
        }
      }, 120_000);

    // capsule-viewer#1223: the case Proofs list cases by case number.
    for (const [id, section] of [
      ["report-airline-week", "conversation-proofs"],
      ["report-eu-week", "session-proofs"],
    ] as const)
      for (const width of [393, 1280])
        it(`${id} at ${width} px: the Proofs block lists its cases by case number`, async () => {
          const tab = await open(PAGES.find((p) => p.id === id)!, width);
          try {
            await tab
              .locator(
                '[data-section="report-proofs"] details[data-level="2"] > summary',
              )
              .first()
              .click();
            const titles = tab.locator(
              `[data-section="${section}"] > div > h5`,
            );
            await titles.first().waitFor({ timeout: DRAWN_SELECTOR_MS });
            expect(await titles.allTextContents()).toEqual(
              [6, 7, 8, 9, 10, 11, 13, 14, 15, 16].map(
                (task) => `Conversation ${task}`,
              ),
            );
          } finally {
            await tab.context().close();
          }
        }, 180_000);

    it("print shows the page with the list from the All pane, whichever view is chosen, and no switcher", async () => {
      const tab = await open(PAGES[3]!, 1280);
      try {
        await pick(tab, "contact");
        await tab.emulateMedia({ media: "print" });
        const seen = await tab.evaluate(() => ({
          pick: document
            .querySelector<HTMLElement>("[data-viewset] [data-view-pick]")!
            .checkVisibility(),
          shown: [
            ...document.querySelectorAll<HTMLElement>("[data-view-panel]"),
          ]
            .filter((p) => p.checkVisibility())
            .map((p) => p.dataset.viewPanel),
          // Each case card once, from the All pane, whatever is chosen (#1281).
          list: document
            .querySelector<HTMLElement>("[data-view-conversations]")!
            .checkVisibility(),
        }));
        expect(seen).toEqual({ pick: false, shown: ["all"], list: true });
      } finally {
        await tab.context().close();
      }
    }, 120_000);

    for (const width of [393, 1280])
      it(`the Status filter at ${width} px hides the other conversations in the list and in By contact, and a case link keeps its card (#2421)`, async () => {
        const tab = await open(PAGES[2]!, width);
        try {
          const count = (selector: string): Promise<number> =>
            tab
              .locator(selector)
              .evaluateAll(
                (nodes) =>
                  nodes.filter((n) => (n as HTMLElement).checkVisibility())
                    .length,
              );
          // The Status row is in Conversations and reachable at this width.
          // On a phone the list folds behind its heading; open it.
          await tab.evaluate(() => {
            for (const f of document.querySelectorAll<HTMLDetailsElement>(
              ".cv-convs-fold",
            ))
              f.open = true;
          });
          const status = tab.locator(
            '.vs-status label:has(input[value="missed"])',
          );
          await status.scrollIntoViewIfNeeded();
          const all = await count(
            "[data-view-conversations] [data-case-status]",
          );
          await status.click();
          const missed = await count(
            "[data-view-conversations] [data-case-status]",
          );
          const hiddenOnes = await tab
            .locator(
              '[data-view-conversations] [data-case-status]:not([data-case-status="missed"])',
            )
            .evaluateAll((n) =>
              n.every((e) => !(e as HTMLElement).checkVisibility()),
            );
          expect(hiddenOnes).toBe(true);
          expect(missed).toBeLessThan(all);
          expect(missed).toBeGreaterThan(0);
          // The same filter applies in the grouped view.
          await pick(tab, "contact");
          expect(
            await tab
              .locator(
                '[data-view-panel="contact"] .vs-row[data-case-status]:not([data-case-status="missed"])',
              )
              .evaluateAll((n) =>
                n.every((e) => !(e as HTMLElement).checkVisibility()),
              ),
          ).toBe(true);
        } finally {
          await tab.context().close();
        }
      }, 180_000);
  },
);
