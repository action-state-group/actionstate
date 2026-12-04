// SPDX-License-Identifier: BSD-3-Clause
// The case-set report's look and its per-case fold (capsule-viewer#963,
// docs/design/report-visual-redesign.md sections 2, 4 and 6a), in a browser:
// the page that carries evidencebook's case-set notice draws the redesign's
// band, cream summary and seal bar from the --rpt-* tokens, the frame guard
// keeps the module (no "presentation failed"), the band names the page a
// case-set report, every case is a closed card two clicks deep, and a
// not-met link opens every card that holds one of its row's not-met claims
// and puts focus on the first. The same bundle without the notice keeps
// today's look and no band label.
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
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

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

/** The notice evidencebook's markCaseSet puts first in <body> of a case-set page; the scope the report stylesheets key on. */
const NOTICE =
  '<details class="aac-banner" data-case-set><summary><strong>A case set</strong></summary><p>Each case is sealed in this book.</p></details>';

describe.skipIf(executablePath === undefined)(
  "the case-set report's look and fold, in a browser (#963)",
  () => {
    let browser: Browser;
    let directory: string;
    let runtime: string;
    let bundle: unknown;
    let options: Obj;
    let euBundle: unknown;
    let euOptions: Obj;
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-963-look-"));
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
      // The quickstart's sealed airline week, with the options its page passes (the calendar, case days).
      const testdata = (name: string): unknown =>
        JSON.parse(
          readFileSync(
            resolve(process.cwd(), "test", "testdata", name),
            "utf8",
          ),
        ) as unknown;
      bundle = testdata("airline-case-set-week.bundle.json");
      options = testdata("airline-case-set-week.options.json") as Obj;
      euBundle = testdata("eu-case-set-week-days.bundle.json");
      euOptions = testdata("eu-case-set-week-days.options.json") as Obj;
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    async function open(
      notice: boolean,
      width: number,
      eu = false,
    ): Promise<{
      page: Page;
      violations: string[];
      close: () => Promise<void>;
    }> {
      let html = emitEvidenceGraphHtml(eu ? euBundle : bundle, runtime, {
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(eu ? euOptions : options)});`,
      });
      if (notice) {
        const at = html.indexOf("<body>") + "<body>".length;
        expect(at).toBeGreaterThan(5);
        html = html.slice(0, at) + NOTICE + html.slice(at);
      }
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width, height: 900 },
      });
      const page = await context.newPage();
      const violations: string[] = [];
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text()))
          violations.push(m.text());
      });
      await page.goto(pathToFileURL(file).href);
      await page.waitForFunction(
        () =>
          document.querySelector("[data-refusal]") !== null ||
          document.querySelector('[data-legend="words-and-toggles"]') !== null,
      );
      return { page, violations, close: () => context.close() };
    }

    for (const width of [393, 1280])
      it(`with the notice at ${width} px: the frame guard keeps the module, and the band, summary and seal bar read the --rpt-* tokens`, async () => {
        const { page, violations, close } = await open(true, width);
        try {
          const seen = await page.evaluate(() => {
            const style = (selector: string) => {
              const node = document.querySelector(selector);
              if (node === null) return null;
              const s = getComputedStyle(node);
              return {
                background: s.backgroundColor,
                color: s.color,
                border: s.borderTopColor,
                display: s.display,
              };
            };
            return {
              refusal:
                document.querySelector("[data-refusal]")?.textContent ?? null,
              verify:
                document.querySelector<HTMLElement>(".cv-pill[data-verify]")
                  ?.dataset.verify ?? null,
              label:
                document.querySelector(
                  "#app > header[data-presentation=header] .cv-band-label",
                )?.textContent ?? null,
              header: style("#app > header[data-presentation=header]"),
              producer: style(
                "#app > header[data-presentation=header] [data-presentation-field]:not(strong)",
              ),
              title: style("#app > header[data-presentation=header] strong"),
              bandLabel: style(
                "#app > header[data-presentation=header] .cv-band-label",
              ),
              l0: style("#app > [data-region=L0]"),
              notice: style("body > .aac-banner[data-case-set]"),
              bar: style(".cv-shell-bar"),
              body: style("body"),
              token: getComputedStyle(document.body)
                .getPropertyValue("--rpt-brand")
                .trim(),
              overflow:
                document.documentElement.scrollWidth >
                document.documentElement.clientWidth,
            };
          });
          expect(seen.refusal).toBeNull();
          expect(seen.verify).not.toBe("checking");
          expect(violations).toEqual([]);
          expect(seen.overflow).toBe(false);
          expect(seen.token).toBe("#232f42");
          expect(seen.label).toBe("Case-set report");
          // the band: brand navy, white title, band-ink label
          expect(seen.header!.background).toBe("rgb(35, 47, 66)");
          // any other words in the band (the producer's name) read band-ink
          expect(seen.header!.color).toBe("rgb(201, 206, 214)");
          if (seen.producer !== null)
            expect(seen.producer.color).toBe("rgb(201, 206, 214)");
          expect(seen.title!.color).toBe("rgb(255, 255, 255)");
          expect(seen.bandLabel!.color).toBe("rgb(201, 206, 214)");
          expect(seen.bandLabel!.display).toBe("block");
          // the summary on cream, the page white, the notice a white card
          expect(seen.l0!.background).toBe("rgb(246, 242, 234)");
          expect(seen.body!.background).toBe("rgb(255, 255, 255)");
          expect(seen.notice!.background).toBe("rgb(255, 255, 255)");
          expect(seen.notice!.border).toBe("rgb(227, 222, 211)");
          // the seal bar keeps the core's look and is drawn
          expect(seen.bar).not.toBeNull();
        } finally {
          await close();
        }
      }, 120_000);

    it("without the notice: no band label and none of the redesign's look", async () => {
      const { page, close } = await open(false, 1280);
      try {
        const seen = await page.evaluate(() => ({
          refusal:
            document.querySelector("[data-refusal]")?.textContent ?? null,
          label: document.querySelector(".cv-band-label"),
          token: getComputedStyle(document.body)
            .getPropertyValue("--rpt-brand")
            .trim(),
          header: getComputedStyle(
            document.querySelector("#app > header[data-presentation=header]")!,
          ).backgroundColor,
          weekCells: document.querySelectorAll(".cv-wk").length,
          rowCells: [...document.querySelectorAll("table.cv-cal tbody tr")].map(
            (r) => r.children.length,
          ),
        }));
        expect(seen.refusal).toBeNull();
        expect(seen.label).toBeNull();
        expect(seen.token).toBe("");
        expect(seen.header).not.toBe("rgb(35, 47, 66)");
        // the calendar keeps its seven days: the Week column is the notice's
        expect(seen.weekCells).toBe(0);
        expect(seen.rowCells.length).toBeGreaterThan(0);
        expect(new Set(seen.rowCells)).toEqual(new Set([7]));
      } finally {
        await close();
      }
    }, 120_000);

    it("every case is a closed card two clicks deep; opened everywhere, no toggle sits in two and a card holds none", async () => {
      const { page, close } = await open(true, 1280);
      try {
        const seen = await page.evaluate(() => {
          const cards = [
            ...document.querySelectorAll<HTMLDetailsElement>(
              "details[data-case-card]",
            ),
          ];
          const closedAtFirst = cards.every((c) => !c.open);
          // open every toggle, a few passes so built bodies open too
          for (let pass = 0; pass < 4; pass++)
            for (const d of document.querySelectorAll<HTMLDetailsElement>(
              "#app details",
            ))
              if (!d.open) {
                d.open = true;
                d.dispatchEvent(new Event("toggle"));
              }
          const problems: string[] = [];
          for (const d of document.querySelectorAll<HTMLElement>(
            "#app details.lv",
          )) {
            let around = 0;
            for (let a = d.parentElement; a !== null; a = a.parentElement)
              if (a.matches("details.lv")) around++;
            if (around > 1) problems.push(`three deep: ${d.className}`);
            if (d.dataset.level === "2" && d.querySelector("details.lv"))
              problems.push(`toggle in a level 2: ${d.className}`);
          }
          const all = [
            ...document.querySelectorAll<HTMLElement>(
              "details[data-case-card]",
            ),
          ];
          return {
            closedAtFirst,
            cards: all.length,
            levels: [...new Set(all.map((c) => c.dataset.level))],
            inPlace: all.every(
              (c) =>
                c.querySelector('[data-section="conversation"]') !== null ||
                c.querySelector("[data-transcript]") !== null,
            ),
            problems,
            // no disclosure of any kind (a Show evidence list included) in a card
            holding: all.filter((c) => c.querySelector("details") !== null)
              .length,
          };
        });
        expect(seen.closedAtFirst).toBe(true);
        expect(seen.cards).toBeGreaterThan(0);
        expect(seen.levels).toEqual(["2"]);
        expect(seen.inPlace).toBe(true);
        expect(seen.problems).toEqual([]);
        expect(seen.holding).toBe(0);
      } finally {
        await close();
      }
    }, 120_000);

    it("an EU AI Act calendar with the Week column draws no 'Weekly human check: not stated' note beside it; without the notice the note stays (Sherlock2 on #976)", async () => {
      const read = async (notice: boolean) => {
        const { page, close } = await open(notice, 1280, true);
        try {
          await page.waitForSelector("figure[data-view=calendar] table.cv-cal");
          return await page.evaluate(() => ({
            refusal:
              document.querySelector("[data-refusal]")?.textContent ?? null,
            week: document.querySelectorAll("th.cv-wk").length,
            note: document.querySelectorAll("[data-weekly-human-check]").length,
          }));
        } finally {
          await close();
        }
      };
      const marked = await read(true);
      expect(marked.refusal).toBeNull();
      expect(marked.week).toBe(1);
      expect(marked.note).toBe(0);
      const plain = await read(false);
      expect(plain.refusal).toBeNull();
      expect(plain.week).toBe(0);
      expect(plain.note).toBe(1);
    }, 120_000);

    it("in print, a closed card in an open list shows its body; a card in a closed list stays hidden", async () => {
      const { page, close } = await open(true, 1280);
      try {
        // build two lists' card bodies the way a no-script page has them
        // (built, cards closed), then leave the first list open, the second shut
        const ids = await page.evaluate(() => {
          const out: string[] = [];
          for (const d of document.querySelectorAll<HTMLDetailsElement>(
            "details.rx",
          )) {
            d.open = true;
            d.dispatchEvent(new Event("toggle"));
            const id = d
              .querySelector(":scope > summary")
              ?.getAttribute("aria-controls");
            const row = id ? document.getElementById(id) : null;
            const card = row?.querySelector<HTMLDetailsElement>(
              "details[data-case-card]",
            );
            if (card) {
              card.open = true;
              card.dispatchEvent(new Event("toggle"));
              card.open = false;
              out.push(id!);
            }
            if (out.length === 2) break;
          }
          const second = document
            .querySelector(`[aria-controls="${out[1]}"]`)!
            .closest("details")!;
          second.open = false;
          second.dispatchEvent(new Event("toggle"));
          return out;
        });
        expect(ids).toHaveLength(2);
        await page.emulateMedia({ media: "print" });
        const heights = await page.evaluate((ids) => {
          const bodyHeight = (id: string) => {
            const card = document
              .getElementById(id)!
              .querySelector<HTMLDetailsElement>("details[data-case-card]")!;
            const body = card.querySelector<HTMLElement>(
              ":scope > :not(summary)",
            )!;
            return {
              open: card.open,
              height: body.getBoundingClientRect().height,
            };
          };
          return ids.map(bodyHeight);
        }, ids);
        expect(heights[0]!.open).toBe(false);
        expect(heights[0]!.height).toBeGreaterThan(0);
        expect(heights[1]!.height).toBe(0);
      } finally {
        await close();
      }
    }, 120_000);

    for (const eu of [false, true])
      it(`a not-met link opens every card in its row that holds one of the row's not-met claims, and focus lands on the first claim with its card's header in view (${eu ? "EU AI Act" : "Outcomes"})`, async () => {
        const { page, close } = await open(true, 1280, eu);
        try {
          const link = page.locator(".counts-failed a").first();
          const href = await link.getAttribute("href");
          expect(href).toMatch(/^#/u);
          await link.click();
          await page.waitForFunction(
            () =>
              (document.activeElement as HTMLElement | null)?.dataset
                .claimRef !== undefined,
          );
          const seen = await page.evaluate((id) => {
            const row = document.getElementById(id)!;
            const claims = JSON.parse(row.dataset.notMetClaims ?? "[]") as {
              id: string;
              caseId?: string;
            }[];
            const own = row.matches("details")
              ? row
              : row.querySelector("details")!;
            const owner = own.querySelector(":scope > summary");
            const body =
              document.getElementById(
                owner?.getAttribute("aria-controls") ?? "",
              ) ?? own;
            const cards = [
              ...body.querySelectorAll<HTMLDetailsElement>(
                "details[data-case-card]",
              ),
            ];
            const wanted = new Set(
              claims.flatMap((c) => (c.caseId === undefined ? [] : [c.caseId])),
            );
            const focused = document.activeElement as HTMLElement;
            const inView = (e: Element | null | undefined): boolean => {
              if (e === null || e === undefined) return true;
              const r = e.getBoundingClientRect();
              // within a px: scrolling a box to the top lands on a subpixel
              return r.top >= -1 && r.bottom <= window.innerHeight + 1;
            };
            return {
              claimInView: inView(focused),
              headInView: inView(
                focused
                  .closest("details[data-case-card]")
                  ?.querySelector(":scope > summary"),
              ),
              ownOpen: (own as HTMLDetailsElement).open,
              wanted: wanted.size,
              openWanted: cards.filter(
                (c) => wanted.has(c.dataset.case!) && c.open,
              ).length,
              closedWanted: cards.filter(
                (c) => wanted.has(c.dataset.case!) && !c.open,
              ).length,
              focusedClaim: focused.dataset.claimRef,
              firstClaim: claims[0]?.id,
              focusedInOpenCard:
                focused.closest<HTMLDetailsElement>("details[data-case-card]")
                  ?.open ?? true,
            };
          }, href!.slice(1));
          expect(seen.ownOpen).toBe(true);
          expect(seen.wanted).toBeGreaterThan(0);
          expect(seen.openWanted).toBeGreaterThan(0);
          expect(seen.closedWanted).toBe(0);
          expect(seen.focusedClaim).toBe(seen.firstClaim);
          expect(seen.focusedInOpenCard).toBe(true);
          expect(seen.claimInView).toBe(true);
          expect(seen.headInView).toBe(true);
        } finally {
          await close();
        }
      }, 120_000);

    it("the calendar's Week column: one cell per week row after the padded days, 'none sealed' when no rating is sealed", async () => {
      const { page, close } = await open(true, 1280);
      try {
        const seen = await page.evaluate(() => {
          const table = document.querySelector("table.cv-cal")!;
          return {
            head: table.querySelector("thead th.cv-wk")?.textContent ?? null,
            rows: [...table.querySelectorAll("tbody tr")].map((tr) => ({
              cells: tr.children.length,
              last: tr.lastElementChild!.className,
              text: tr.lastElementChild!.textContent,
            })),
          };
        });
        expect(seen.head).toContain("Week");
        expect(seen.rows.length).toBeGreaterThan(0);
        for (const row of seen.rows) {
          expect(row.cells).toBe(8);
          expect(row.last).toBe("cv-wk");
          expect(row.text).toBe("Blind checknone sealed");
        }
      } finally {
        await close();
      }
    }, 120_000);
  },
);
