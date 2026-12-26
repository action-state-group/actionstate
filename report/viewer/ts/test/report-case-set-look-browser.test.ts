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
import { openFirstFold } from "./helpers/open-first-fold.js";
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
import { gunzipSync } from "node:zlib";
import { build } from "esbuild";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { packifyEuPage } from "./helpers/eu-pack.js";
import {
  launchChromium,
  RENDERED_MARKER,
  waitForDrawn,
  waitForRendered,
} from "./helpers/hang-ceiling.js";
import { calibrationBundle, SUMMARY } from "./helpers/calibration-bundle.js";
import { awaitingTwoWeeks } from "./helpers/awaiting-two-weeks.js";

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
    let monthBundle: unknown;
    let monthOptions: Obj;
    let euBundle: unknown;
    let euOptions: Obj;
    let euWeekBundle: unknown;
    let euWeekOptions: Obj;
    let euSingle: unknown;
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
      // The quickstart's airline month (RUNBOOK step 8, mock judge), gzipped for its size.
      monthBundle = JSON.parse(
        gunzipSync(
          readFileSync(
            resolve(
              process.cwd(),
              "test",
              "testdata",
              "airline-case-set-month.bundle.json.gz",
            ),
          ),
        ).toString("utf8"),
      ) as unknown;
      monthOptions = testdata("airline-case-set-month.options.json") as Obj;
      euBundle = testdata("eu-case-set-week-days.bundle.json");
      euOptions = testdata("eu-case-set-week-days.options.json") as Obj;
      euWeekBundle = testdata("eu-case-set-week.bundle.json");
      euWeekOptions = testdata("eu-case-set-week.options.json") as Obj;
      euSingle = (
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
        ) as { cases: { name: string; bundle: unknown }[] }
      ).cases.find((c) => c.name === "eu-groups")!.bundle;
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    /** Shows a view by its switcher, as a reader does (capsule-viewer#801). */
    const showView = (page: Page, view: string): Promise<void> =>
      page
        .locator(
          `[data-viewset] [data-view-pick] label:has(input[value="${view}"])`,
        )
        .click();

    async function open(
      notice: boolean,
      width: number,
      eu = false,
      /** Another bundle, with no options (#987's calibration pages). */
      other?: unknown,
      /** The options that other bundle's page passes, if any. */
      otherOptions: Obj = {},
    ): Promise<{
      page: Page;
      violations: string[];
      close: () => Promise<void>;
    }> {
      const opts =
        other !== undefined ? otherOptions : eu ? euOptions : options;
      const drawn = packifyEuPage(
        other ?? (eu ? euBundle : bundle),
        opts as Obj,
      );
      let html = emitEvidenceGraphHtml(drawn.bundle, runtime, {
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(drawn.options)})${RENDERED_MARKER};`,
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
      await page.addInitScript(openFirstFold);
      const violations: string[] = [];
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text()))
          violations.push(m.text());
      });
      await page.goto(pathToFileURL(file).href);
      // The render's own end, not the report module's first section: the
      // core's sections (Technical details) mount after it (#1456).
      await waitForRendered(page);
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
                "#app > header[data-presentation=header] [data-presentation-field]:not([data-presentation-field=title])",
              ),
              title: style(
                "#app > header[data-presentation=header] [data-presentation-field=title]",
              ),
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
          expect(seen.token).toBe("light-dark(#232f42, #dee3e7)");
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
          // the summary on cream, the page cream too (#1375), the notice a white card
          expect(seen.l0!.background).toBe("rgb(246, 242, 234)");
          expect(seen.body!.background).toBe("rgb(246, 242, 234)");
          expect(seen.notice!.background).toBe("rgb(255, 255, 255)");
          expect(seen.notice!.border).toBe("rgb(227, 222, 211)");
          // the seal bar keeps the core's look and is drawn
          expect(seen.bar).not.toBeNull();
        } finally {
          await close();
        }
      }, 120_000);

    // capsule-viewer#1102: the report's own list and heading styles reached
    // into the Technical details section; on the airline pages its hashes
    // widened a phone's page from 393 to 565 px.
    for (const report of ["airline week", "airline month", "EU week"])
      for (const width of [390, 393, 1280])
        it(`${report} at ${width} px: the open Technical details keeps its own headings and list, and every hash stays in its box (#1102)`, async () => {
          const { page, close } =
            report === "airline month"
              ? await open(true, width, false, monthBundle, monthOptions)
              : await open(true, width, report === "EU week");
          try {
            const seen = await page.evaluate(() => {
              const section = document.querySelector(
                "[data-technical-details]",
              )!;
              for (let a = section.parentElement; a; a = a.parentElement)
                if (a instanceof HTMLDetailsElement) a.open = true;
              const list = section.querySelector<HTMLElement>(".td-foot")!;
              const box = list.getBoundingClientRect();
              let hashes = 0;
              const outside: string[] = [];
              for (const cell of list.querySelectorAll<HTMLElement>("dd")) {
                const text = cell.textContent ?? "";
                if (!/[0-9a-f]{32}/u.test(text)) continue;
                hashes++;
                const range = document.createRange();
                range.selectNodeContents(cell);
                const right = Math.min(
                  box.right,
                  cell.getBoundingClientRect().right,
                );
                for (const line of range.getClientRects())
                  if (line.right > right + 0.5) outside.push(text);
              }
              const term = getComputedStyle(list.querySelector("dt")!);
              return {
                scrollWidth: document.documentElement.scrollWidth,
                headings: [...section.querySelectorAll("h3")].map((h) => {
                  const s = getComputedStyle(h);
                  return [
                    s.fontFamily.split(",")[0],
                    s.fontSize,
                    s.color,
                    s.letterSpacing,
                  ].join(" ");
                }),
                // the section's own two lists sit flush under their headings
                indents: [
                  ...section.querySelectorAll(
                    ".td-rungs, .td-recs [data-records=coverage]",
                  ),
                ].map((own) => getComputedStyle(own).paddingLeft),
                columns: getComputedStyle(list)
                  .gridTemplateColumns.split(" ")
                  .map(parseFloat),
                termColor: term.color,
                hashes,
                outside,
              };
            });
            expect(seen.scrollWidth).toBe(width);
            // an opened record: its field list is one column on a phone, so a
            // value is not squeezed to one character a line, and its headings
            // keep the section's sans font (#1106)
            await page
              .locator("[data-technical-details] .td-recs summary")
              .first()
              .click();
            const record = page
              .locator("[data-technical-details] .cv-record-body")
              .filter({ has: page.locator("[data-record-page]") })
              .first();
            const fields = await record
              .locator(".l3-fields")
              .evaluate((list) => ({
                columns: getComputedStyle(list)
                  .gridTemplateColumns.split(" ")
                  .map(parseFloat),
                width: list.getBoundingClientRect().width,
                spill: list.scrollWidth - list.clientWidth,
              }));
            expect(fields.columns).toHaveLength(width < 400 ? 1 : 2);
            // an unbroken member name, wider than its column, wraps inside the list
            expect(
              await record.locator(".l3-fields").evaluate((list) => {
                const term = list.querySelector("dt")!;
                const said = term.textContent;
                term.textContent = "x".repeat(200);
                const spill = list.scrollWidth - list.clientWidth;
                term.textContent = said;
                return spill;
              }),
            ).toBeLessThanOrEqual(0);
            if (width < 400) {
              // the whole width inside the block's 10 px padding (#1141)
              expect(fields.columns[0]).toBeGreaterThan(fields.width - 21);
              expect(fields.spill).toBeLessThanOrEqual(0);
            }
            const recordHeadings = await record
              .locator("h4")
              .evaluateAll((all) =>
                all.map((h) => [
                  h.textContent,
                  getComputedStyle(h).fontFamily.split(",")[0],
                ]),
              );
            for (const title of [
              "Provenance",
              "The producer envelope",
              "The capsule JSON",
            ]) {
              const found = recordHeadings.filter(([text]) =>
                text?.startsWith(title),
              );
              expect(found.length, title).toBeGreaterThan(0);
              for (const [, family] of found)
                expect(family, title).toBe("system-ui");
            }
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBe(width);
            expect(seen.hashes).toBeGreaterThan(0);
            expect(seen.outside).toEqual([]);
            expect(seen.headings.length).toBeGreaterThan(0);
            expect(new Set(seen.headings)).toEqual(
              new Set(["system-ui 12px rgb(142, 142, 147) 0.72px"]),
            );
            expect(seen.indents).toEqual(["0px", "0px"]);
            expect(seen.termColor).toBe("rgb(142, 142, 147)");
            // one column on a phone; wider, a first column sized to its labels
            expect(seen.columns).toHaveLength(width < 400 ? 1 : 2);
            if (width === 1280) expect(seen.columns[0]).not.toBe(150);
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
          await showView(page, "day");
          await waitForDrawn(page, "figure[data-view=calendar] table.cv-cal");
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

    // capsule-viewer#987 (Sherlock2 on #976): the airline page states the
    // blind check once. With the Week column, its "none sealed" is the
    // statement and the calibration section is not drawn; without it the
    // section says so once; where the section shows, no "human" or "a
    // person" (design note section 7).
    it("the airline page says the blind check once: no calibration section beside the Week column, one plain line without it (#987)", async () => {
      const read = async (notice: boolean) => {
        const { page, close } = await open(notice, 1280);
        try {
          await showView(page, "day");
          await waitForDrawn(page, "figure[data-view=calendar] table.cv-cal");
          return await page.evaluate(() => {
            const cal = document.querySelectorAll(
              '[data-section="human-checks"]',
            );
            return {
              refusal:
                document.querySelector("[data-refusal]")?.textContent ?? null,
              week: document.querySelectorAll("th.cv-wk").length,
              none: document.querySelectorAll(".cv-wk-none").length,
              sections: cal.length,
              text: cal[0]?.textContent ?? "",
              page: document.getElementById("app")?.textContent ?? "",
            };
          });
        } finally {
          await close();
        }
      };
      const marked = await read(true);
      expect(marked.refusal).toBeNull();
      expect(marked.week).toBe(1);
      expect(marked.none).toBeGreaterThan(0);
      expect(marked.sections).toBe(0);
      expect(marked.page).not.toContain("No blind check sealed");
      expect(marked.page).not.toContain("Human spot checks");
      const plain = await read(false);
      expect(plain.refusal).toBeNull();
      expect(plain.week).toBe(0);
      expect(plain.sections).toBe(1);
      expect(plain.text).toContain("Blind checks");
      expect(
        plain.text.split("No blind check sealed in this bundle."),
      ).toHaveLength(2);
      expect(plain.text).not.toMatch(/human|a person/iu);
    }, 120_000);

    // With the section gone, the Week cell is the only place the page says
    // what is not sealed, so its "Blind check" label shows at phone width too
    // (the UX tester's hand run of #992: at 393 px it read only "none
    // sealed" under "WK").
    for (const width of [393, 1280])
      it(`at ${width} px every Week cell shows "Blind check" above "none sealed" (#987)`, async () => {
        const { page, close } = await open(true, width);
        try {
          await showView(page, "day");
          await waitForDrawn(page, "table.cv-cal td.cv-wk");
          const cells = await page.evaluate(() =>
            [...document.querySelectorAll<HTMLElement>("td.cv-wk")].map(
              (cell) => cell.innerText.replace(/\s+/gu, " ").trim(),
            ),
          );
          expect(cells.length).toBeGreaterThan(0);
          for (const text of cells)
            expect(text).toBe("Blind check none sealed");
        } finally {
          await close();
        }
      }, 120_000);

    for (const width of [393, 1280])
      it(`at ${width} px a blank Week cell beside a named one says why once under the calendar (#1225)`, async () => {
        const { bundle: two, options: opts } = await awaitingTwoWeeks();
        const { page, violations, close } = await open(
          true,
          width,
          false,
          two,
          opts,
        );
        try {
          await showView(page, "day");
          await waitForDrawn(page, "[data-week-awaiting]");
          const seen = await page.evaluate(() => {
            const notes = [
              ...document.querySelectorAll<HTMLElement>("[data-week-awaiting]"),
            ];
            const note = notes[0]!.getBoundingClientRect();
            const grid = notes[0]!
              .closest("figure")!
              .querySelector("table.cv-cal")!
              .getBoundingClientRect();
            return {
              count: notes.length,
              text: notes[0]!.innerText,
              below: note.top >= grid.bottom,
              right: note.right,
              scrollWidth: document.documentElement.scrollWidth,
              cells: [...document.querySelectorAll("td.cv-wk")].map(
                (c) => c.querySelectorAll(".cv-wk-r").length,
              ),
            };
          });
          expect(violations).toEqual([]);
          expect(seen.cells).toEqual([1, 0]);
          expect(seen.count).toBe(1);
          expect(seen.text).toBe(
            "Calibration (judged rows): re-grades are in the window this Result searched, but no calibration summary carries them yet.",
          );
          expect(seen.below).toBe(true);
          expect(seen.right).toBeLessThanOrEqual(width);
          expect(seen.scrollWidth).toBe(width);
        } finally {
          await close();
        }
      }, 120_000);

    it("at 393 px a rater name in the Week cell wraps only after a hyphen (#1248)", async () => {
      const { bundle: two, options: opts } = await awaitingTwoWeeks();
      const { page, violations, close } = await open(
        true,
        393,
        false,
        two,
        opts,
      );
      try {
        await showView(page, "day");
        await waitForDrawn(page, "td.cv-wk .cv-wk-r");
        const seen = await page.evaluate(() =>
          [...document.querySelectorAll<HTMLElement>("td.cv-wk .cv-wk-r")].map(
            (name) => {
              const text = name.firstChild as Text;
              const lines: string[] = [];
              let top = Number.NaN;
              let right = 0;
              const range = document.createRange();
              for (let i = 0; i < text.length; i++) {
                range.setStart(text, i);
                range.setEnd(text, i + 1);
                const rect = range.getBoundingClientRect();
                right = Math.max(right, rect.right);
                const y = Math.round(rect.top);
                if (y !== top) {
                  lines.push("");
                  top = y;
                }
                lines[lines.length - 1] += text.data.charAt(i);
              }
              const cell = name.closest("td")!.getBoundingClientRect();
              const box = name.getBoundingClientRect();
              return {
                text: text.data,
                lines,
                inside: box.left >= cell.left && right <= cell.right,
              };
            },
          ),
        );
        expect(violations).toEqual([]);
        expect(seen.length).toBeGreaterThan(0);
        expect(seen.map((n) => n.text)).toContain("demo-model-session");
        for (const { text, lines, inside } of seen) {
          expect(inside).toBe(true);
          expect(lines.join("")).toBe(text);
          // Every line but the last ends at a hyphen, and none is a lone hyphen.
          for (const [i, line] of lines.entries()) {
            if (i < lines.length - 1) expect(line).toMatch(/-$/);
            expect(line).not.toBe("-");
          }
        }
      } finally {
        await close();
      }
    }, 120_000);

    it("with calibration records the section keeps its detail and read-error lines, in the blind-check words (#987)", async () => {
      const read = async (summary: Record<string, unknown> | undefined) => {
        const { page, close } = await open(
          true,
          1280,
          false,
          await calibrationBundle(summary),
        );
        try {
          await waitForDrawn(page, '[data-section="human-checks"]');
          return await page.evaluate(() => {
            const cal = document.querySelector(
              '[data-section="human-checks"]',
            )!;
            const row = cal.querySelector(
              '[data-clause="policy_compliance.refund"]',
            );
            return {
              text: cal.textContent ?? "",
              cells:
                row === null
                  ? []
                  : [...row.querySelectorAll("td")].map((td) => td.textContent),
              states: [
                ...cal.querySelectorAll<HTMLElement>("[data-calibration]"),
              ].map((n) => n.dataset.calibration),
            };
          });
        } finally {
          await close();
        }
      };
      const read1 = await read(SUMMARY);
      expect(read1.states).toEqual(["read"]);
      expect(read1.cells.slice(0, 4)).toEqual([
        "policy_compliance.refund",
        "\u2013",
        "7 of 9",
        "1 of 9",
      ]);
      const bad = await read({ ...SUMMARY, agreement: { k: 3, n: 4 } });
      expect(bad.states).toEqual(["not_matching"]);
      expect(bad.text).toContain("does not match its schema");
      // A summary the reader does not read (another or no record_version)
      // and one the bundle does not carry draw the same line: the reader
      // does not say which (#987).
      const other = await read({
        ...SUMMARY,
        record_version: "calibration-summary/v2",
      });
      expect(other.states).toEqual(["unread"]);
      const { record_version: _dropped, ...unversioned } = SUMMARY;
      const bare = await read(unversioned);
      expect(bare.states).toEqual(["unread"]);
      const missing = await read(undefined);
      expect(missing.states).toEqual(["unread"]);
      for (const unread of [other, bare, missing])
        expect(unread.text).toContain(
          "A blind check is cited, but this page cannot read its summary: it is withheld, missing from this bundle, or in a version this page does not read. Its counts are not shown.",
        );
      expect(missing.text).not.toContain("No blind check sealed");
      for (const seen of [read1, bad, other, bare, missing]) {
        expect(seen.text).toContain("Blind checks");
        expect(seen.text).not.toMatch(/human|a person/iu);
      }
    }, 120_000);

    // capsule-viewer#987 (Sherlock2 on #976): one word for could not decide,
    // in the day cells, the opened day's heading and the legend.
    for (const eu of [false, true])
      it(`the calendar says "could not decide", never "undecided": day cells, the opened day's heading and the legend (${eu ? "EU AI Act" : "Outcomes"}, #987)`, async () => {
        const { page, close } = await open(true, 1280, eu);
        try {
          await showView(page, "day");
          await waitForDrawn(page, "figure[data-view=calendar] table.cv-cal");
          const seen = await page.evaluate(() => {
            const figure = document.querySelector(
              "figure[data-view=calendar]",
            )!;
            const cell = [
              ...figure.querySelectorAll<HTMLElement>("td.cv-day"),
            ].find(
              (td) =>
                /could not decide/u.test(
                  td.querySelector(".cv-jdg")?.textContent ?? "",
                ) && td.querySelector("a.cv-day-link") !== null,
            );
            return {
              cells: [...figure.querySelectorAll(".cv-jdg")].map(
                (n) => n.textContent ?? "",
              ),
              legend: [...figure.querySelectorAll(".cv-legend li")].map((n) =>
                (n.textContent ?? "").trim(),
              ),
              day: cell?.dataset.day ?? null,
              text: figure.textContent ?? "",
            };
          });
          expect(seen.cells.some((t) => /\d+ could not decide/u.test(t))).toBe(
            true,
          );
          expect(seen.legend).toContain("some not met or could not decide");
          expect(seen.text).not.toMatch(/undecided/iu);
          expect(seen.day).not.toBeNull();
          await page.click(`td.cv-day[data-day="${seen.day!}"] a.cv-day-link`);
          const heading = page
            .locator(`[data-day-section="${seen.day!}"] h3`)
            .first();
          await heading.waitFor({ state: "visible" });
          expect(await heading.textContent()).toMatch(/\d+ could not decide/u);
        } finally {
          await close();
        }
      }, 120_000);

    it("in print, a closed card in All obligations' list shows its body; By day draws no card (#1281)", async () => {
      const { page, close } = await open(true, 1280);
      try {
        // Build By day / week, then show All obligations again: only All
        // holds cards (capsule-viewer#1281).
        await showView(page, "day");
        await showView(page, "all");
        expect(
          await page
            .locator('[data-view-panel="day"] [data-case-card]')
            .count(),
        ).toBe(0);
        const ids = await page.evaluate(() =>
          ["all"].map((view) => {
            const card = document.querySelector<HTMLDetailsElement>(
              `[data-view-panel="${view}"] [data-view-conversations] > details[data-case-card], [data-view-panel="${view}"] [data-view-conversations] > .cv-convs-fold > details[data-case-card]`,
            )!;
            card.open = true;
            card.dispatchEvent(new Event("toggle"));
            card.open = false;
            card.dataset.printProbe = view;
            return view;
          }),
        );
        expect(ids).toEqual(["all"]);
        await page.emulateMedia({ media: "print" });
        const heights = await page.evaluate(() =>
          ["all"].map((view) => {
            const card = document.querySelector<HTMLDetailsElement>(
              `[data-print-probe="${view}"]`,
            )!;
            const body = card.querySelector<HTMLElement>(
              ":scope > :not(summary)",
            )!;
            return {
              open: card.open,
              height: body.getBoundingClientRect().height,
            };
          }),
        );
        expect(heights[0]!.open).toBe(false);
        // The Outcomes report prints its outcome, exceptions and evidence on two
        // pages, not every conversation card (#2416 H, accepted by the PM): the
        // closed card's body is not printed.
        expect(heights[0]!.height).toBe(0);
      } finally {
        await close();
      }
    }, 120_000);

    for (const eu of [false, true])
      for (const width of [1280, 393])
        it(`a not-met link opens every card that holds one of the row's not-met claims, and focus lands on the first claim with its card's header in view (${eu ? "EU AI Act" : "Outcomes"}, ${width} px)`, async () => {
          const { page, close } = await open(true, width, eu);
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
              // The cards are the shown view's list of conversations
              // (capsule-viewer#801); the row lists compact rows.
              const cards = [
                ...document.querySelectorAll<HTMLDetailsElement>(
                  "[data-view-panel]:not([hidden]) [data-view-conversations] > details[data-case-card], [data-view-panel]:not([hidden]) [data-view-conversations] > .cv-convs-fold > details[data-case-card]",
                ),
              ];
              const wanted = new Set(
                claims.flatMap((c) =>
                  c.caseId === undefined ? [] : [c.caseId],
                ),
              );
              const focused = document.activeElement as HTMLElement;
              const inView = (
                e: Element | null | undefined,
                across = true,
              ): boolean => {
                if (e === null || e === undefined) return true;
                const r = e.getBoundingClientRect();
                // within a px: scrolling a box to the top lands on a subpixel;
                // and across, so a phone reads it without scrolling sideways (#977)
                return (
                  r.top >= -1 &&
                  r.bottom <= window.innerHeight + 1 &&
                  (!across ||
                    (r.left >= -1 && r.right <= window.innerWidth + 1))
                );
              };
              return {
                // a claim is a row of the card's own criteria table, which
                // may scroll sideways inside the card: its start is in view,
                // inside that table's scroller and the viewport
                claimInView: (() => {
                  if (!inView(focused, false)) return false;
                  const start = focused.getBoundingClientRect().left;
                  const box = focused
                    .closest(".tscroll")
                    ?.getBoundingClientRect() ?? {
                    left: 0,
                    right: window.innerWidth,
                  };
                  return (
                    start >= Math.max(-1, box.left - 1) &&
                    start < Math.min(window.innerWidth, box.right)
                  );
                })(),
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

    // capsule-viewer#1141: an opened record's labels and Provenance list took
    // each report's own styles; both take v15's .anat .k.
    for (const report of ["airline week", "EU week"])
      for (const width of [393, 1280])
        it(`${report} at ${width} px: an opened record's headings are v15's, and Provenance values are not indented (#1141)`, async () => {
          const { page, close } =
            report === "EU week"
              ? await open(true, width, false, euWeekBundle, euWeekOptions)
              : await open(true, width);
          try {
            await page.evaluate(() => {
              const section = document.querySelector(
                "[data-technical-details]",
              )!;
              for (let a = section.parentElement; a; a = a.parentElement)
                if (a instanceof HTMLDetailsElement) a.open = true;
            });
            await page
              .locator("[data-technical-details] .td-recs summary")
              .first()
              .click();
            const seen = await page
              .locator("[data-technical-details] .cv-record-body")
              .filter({ has: page.locator("[data-record-page]") })
              .first()
              .evaluate((record) => {
                const headings = [...record.querySelectorAll("h4, h5")];
                const provenance = headings.find(
                  (h) => h.textContent === "Provenance",
                );
                const list = provenance!.parentElement!.querySelector("dl")!;
                const box = getComputedStyle(list);
                return {
                  list: [box.display, box.backgroundColor].join(" "),
                  term: getComputedStyle(list.querySelector("dt")!).color,
                  // both states, in Provenance and the summary row; the
                  // week's records are all checkpointed, so the other is set
                  seals: [
                    list.querySelector("[data-seal]")!,
                    record.parentElement!.querySelector(
                      "[data-record-status]",
                    )!,
                  ].map((node) => {
                    const colour = () => getComputedStyle(node).color;
                    const was = node.className;
                    const shown = `${was} ${colour()}`;
                    node.className = "seal-uncheckpointed";
                    const other = colour();
                    // a host that declares a dark scheme
                    (node as HTMLElement).style.colorScheme = "dark";
                    const darkOther = colour();
                    node.className = was;
                    const darkShown = colour();
                    (node as HTMLElement).style.colorScheme = "";
                    return `${shown} ${other} dark ${darkShown} ${darkOther}`;
                  }),
                  actionTime: [...list.querySelectorAll("dt")]
                    .filter((dt) => dt.textContent === "action time")
                    .map((dt) => dt.nextElementSibling!.textContent),
                  blocks: [
                    record.querySelector(".l3-fields")!,
                    record.querySelector("pre:not([class])")!,
                  ].map((block) => {
                    const s = getComputedStyle(block);
                    return `${s.backgroundColor} ${s.fontSize} ${s.fontFamily.split(",")[0]}`;
                  }),
                  section: (() => {
                    const s = getComputedStyle(
                      record
                        .closest("[data-technical-details]")!
                        .querySelector("h3.td-h")!,
                    );
                    return `${s.fontWeight} ${s.color}`;
                  })(),
                  columns: box.gridTemplateColumns.split(" ").length,
                  text: [
                    ...new Set(
                      [...list.querySelectorAll("dt, dd")].map((cell) => {
                        const s = getComputedStyle(cell);
                        return `${s.fontSize} ${s.fontFamily.split(",")[0]}`;
                      }),
                    ),
                  ],
                  spill: list.scrollWidth - list.clientWidth,
                  headings: headings
                    .filter((h) =>
                      /^(Provenance|Disclosed body|The producer envelope|The capsule JSON)/u.test(
                        h.textContent ?? "",
                      ),
                    )
                    .map((h) => {
                      const s = getComputedStyle(h);
                      return [
                        s.fontSize,
                        s.fontWeight,
                        s.color,
                        s.textTransform,
                        s.letterSpacing,
                        s.marginTop,
                        s.marginBottom,
                        s.borderTopWidth,
                        s.paddingTop,
                      ].join(" ");
                    }),
                  indents: [
                    ...(provenance?.parentElement?.querySelectorAll("dd") ??
                      []),
                  ].map((dd) => getComputedStyle(dd).marginInlineStart),
                };
              });
            // a rung's pills sit beside its title at every width, as v15 has them
            const beside = await page
              .locator("[data-technical-details] .td-rung > summary")
              .evaluateAll((rows) =>
                rows.map((row) => {
                  const title = row.querySelector(".td-t")!;
                  const pills = row.querySelector(".td-pills")!;
                  const t = title.getBoundingClientRect();
                  const p = pills.getBoundingClientRect();
                  return p.left >= t.right && p.top < t.bottom;
                }),
              );
            expect(beside.length).toBeGreaterThan(0);
            expect(new Set(beside)).toEqual(new Set([true]));
            // a rung with two statuses stacks them on a phone, right edges level
            const second = await page
              .locator("[data-technical-details] .td-rung .td-pills")
              .first()
              .evaluate((pills) => {
                const added = pills.firstElementChild!.cloneNode(true);
                pills.append(added);
                const a = pills.firstElementChild!.getBoundingClientRect();
                const b = pills.lastElementChild!.getBoundingClientRect();
                pills.lastElementChild!.remove();
                return {
                  below: b.top >= a.bottom,
                  level: Math.abs(a.right - b.right) < 1,
                };
              });
            if (width <= 520)
              expect(second).toEqual({ below: true, level: true });
            else expect(second.below).toBe(false);
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBe(width);
            expect(seen.headings).toEqual(
              Array(4).fill(
                "11px 400 rgb(142, 142, 147) uppercase 0.55px 10px 2px 0px 0px",
              ),
            );
            // the list is v15's .mono block, the same on both reports
            expect(seen.list).toBe("grid rgb(245, 245, 247)");
            expect(seen.blocks).toEqual(
              Array(2).fill("rgb(245, 245, 247) 12px ui-monospace"),
            );
            expect(seen.section).toBe("700 rgb(142, 142, 147)");
            expect(seen.columns).toBe(width < 640 ? 1 : 2);
            expect(seen.text).toEqual(["12px ui-monospace"]);
            expect(seen.spill).toBe(0);
            // stacked on a phone, a label reads apart from its value
            expect(seen.term).toBe(
              width < 640 ? "rgb(142, 142, 147)" : "rgb(29, 29, 31)",
            );
            // one seal status colour rule on both reports (#1216)
            expect(seen.seals).toEqual(
              Array(2).fill(
                "seal-checkpointed rgb(46, 125, 91) rgb(181, 70, 47) dark rgb(127, 216, 162) rgb(255, 154, 146)",
              ),
            );
            expect(seen.actionTime).toEqual(["not stated"]);
            expect(seen.indents.length).toBeGreaterThan(0);
            expect(new Set(seen.indents)).toEqual(new Set(["0px"]));
          } finally {
            await close();
          }
        }, 120_000);

    // capsule-viewer#1259: at phone width a collapsed record's seal status
    // reads as a small second line under the title (Sherlock2's ruling: a
    // deliberate deviation from v15, which hides it); "Book · entry" stays
    // hidden. At 520 px the line is there, at 521 px it is the one-row v15.
    for (const report of ["airline week", "EU week"])
      for (const width of [393, 520, 521, 1280])
        it(`${report} at ${width} px: a collapsed record shows its seal status${width <= 520 ? " under the title" : " beside the title"} (#1259)`, async () => {
          const { page, close } =
            report === "EU week"
              ? await open(true, width, false, euWeekBundle, euWeekOptions)
              : await open(true, width);
          try {
            await page.evaluate(() => {
              const section = document.querySelector(
                "[data-technical-details]",
              )!;
              for (let a = section.parentElement; a; a = a.parentElement)
                if (a instanceof HTMLDetailsElement) a.open = true;
            });
            const rows = await page
              .locator("[data-technical-details] .td-recs details.td-rec")
              .evaluateAll((folds) =>
                folds.map((fold) => {
                  const summary = fold.querySelector("summary")!;
                  const [title, status] = [
                    summary.firstElementChild!,
                    summary.querySelector<HTMLElement>("[data-record-status]")!,
                  ];
                  const t = title.getBoundingClientRect();
                  const st = status.getBoundingClientRect();
                  const row = summary.getBoundingClientRect();
                  const chev = summary
                    .querySelector(".td-chev")!
                    .getBoundingClientRect();
                  return {
                    parts: summary.childElementCount,
                    open: (fold as HTMLDetailsElement).open,
                    shown: getComputedStyle(status).display !== "none",
                    text: status.textContent!.trim().length > 0,
                    below: st.top >= t.bottom - 1,
                    beside: st.left >= t.right - 1 && st.top < t.bottom,
                    inside:
                      st.left >= row.left - 1 && st.right <= row.right + 1,
                    clear:
                      st.right <= chev.left + 1 || st.bottom <= chev.top + 1,
                    size: getComputedStyle(status).fontSize,
                  };
                }),
              );
            expect(rows.length).toBeGreaterThan(0);
            for (const row of rows) {
              expect(row.open).toBe(false);
              // title, status and chevron: no further column (v15's Book and entry stay out)
              expect(row.parts).toBe(3);
              expect(row.shown).toBe(true);
              expect(row.text).toBe(true);
              expect(row.inside).toBe(true);
              expect(row.clear).toBe(true);
              expect(row.size).toBe("12px");
              if (width <= 520) expect(row.below).toBe(true);
              else expect(row.beside).toBe(true);
            }
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBe(width);
          } finally {
            await close();
          }
        }, 120_000);

    // capsule-viewer#1156 and #1157: the disclosed member is headed in words,
    // the envelope's header rows draw the same on both reports, and the JSON
    // block shades its bottom edge while there is more below, at every width
    // (#1215).
    for (const report of ["airline week", "EU week"])
      for (const width of [393, 1280])
        it(`${report} at ${width} px: "Disclosed body" over its key, one form of header rows, and a scroll cue while there is more below (#1156, #1157, #1215)`, async () => {
          const { page, close } =
            report === "EU week"
              ? await open(true, width, false, euWeekBundle, euWeekOptions)
              : await open(true, width);
          try {
            await page.evaluate(() => {
              const section = document.querySelector(
                "[data-technical-details]",
              )!;
              for (let a = section.parentElement; a; a = a.parentElement)
                if (a instanceof HTMLDetailsElement) a.open = true;
            });
            await page
              .locator("[data-technical-details] .td-recs summary")
              .first()
              .click();
            const record = page
              .locator("[data-technical-details] .cv-record-body")
              .filter({ has: page.locator(".l3-kv") })
              .first();
            const seen = await record.evaluate((body) => {
              const key = body.querySelector("h5 > .cv-member-key")!;
              const heading = key.parentElement!;
              const words = document.createRange();
              words.selectNodeContents(heading.firstChild!);
              const rows = body.querySelector(".l3-kv")!;
              const pre = body.querySelector<HTMLElement>(
                '[data-content-module="as-recorded"] > pre',
              )!;
              const style = getComputedStyle(pre);
              return {
                heading: [heading.firstChild!.textContent, key.textContent],
                secondLine:
                  key.getBoundingClientRect().top >=
                  words.getBoundingClientRect().bottom - 1,
                keyCase: getComputedStyle(key).textTransform,
                columns:
                  getComputedStyle(rows).gridTemplateColumns.split(" ").length,
                spill: rows.scrollWidth - rows.clientWidth,
                type: [
                  ...new Set(
                    [...rows.querySelectorAll("dt, dd")].map((cell) => {
                      const s = getComputedStyle(cell);
                      return `${s.fontSize} ${s.fontFamily.split(",")[0]}`;
                    }),
                  ),
                ],
                label: getComputedStyle(rows.querySelector("dt")!).color,
                overflows: pre.scrollHeight > pre.clientHeight,
                cue:
                  style.backgroundImage === "none"
                    ? "none"
                    : style.backgroundAttachment,
              };
            });
            expect(seen.heading).toEqual([
              "Disclosed body",
              expect.stringMatching(/^agent_(input|output)$/u),
            ]);
            expect(seen.secondLine).toBe(true);
            expect(seen.keyCase).toBe("none");
            expect(seen.columns).toBe(width < 640 ? 1 : 2);
            expect(seen.spill).toBe(0);
            expect(seen.type).toEqual(["12px ui-monospace"]);
            // stacked, a label takes the card's muted colour, readable on it
            if (width < 640) expect(seen.label).toBe("rgb(91, 85, 71)");
            if (width < 640) expect(seen.overflows).toBe(true);
            expect(seen.cue).toBe("local, scroll");
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBe(width);
            // the pixels of the block's bottom edge: shaded with more below,
            // the block's own colour at the end and on a short block
            const pre = record
              .locator('[data-content-module="as-recorded"] > pre')
              .first();
            const edge = async (): Promise<number> => {
              await pre.evaluate((node) =>
                node.scrollIntoView({ block: "center" }),
              );
              const box = (await pre.boundingBox())!;
              const png = await page.screenshot({
                clip: {
                  x: box.x + box.width - 5,
                  y: box.y + box.height - 11,
                  width: 1,
                  height: 1,
                },
              });
              return page.evaluate(async (data) => {
                const image = new Image();
                image.src = `data:image/png;base64,${data}`;
                await image.decode();
                const canvas = document.createElement("canvas");
                canvas.width = canvas.height = 1;
                const draw = canvas.getContext("2d")!;
                draw.drawImage(image, 0, 0);
                return draw.getImageData(0, 0, 1, 1).data[0]!;
              }, png.toString("base64"));
            };
            // a fixed JSON taller than the cap, so both widths overflow
            const tall = await pre.evaluate((node) => {
              node.textContent = JSON.stringify(
                { lines: Array.from({ length: 80 }, () => 0) },
                null,
                2,
              );
              node.scrollTop = 0;
              return node.scrollHeight > node.clientHeight;
            });
            expect(tall).toBe(true);
            // #f5f5f7 is 245 red
            expect(await edge()).toBeLessThan(225);
            await pre.evaluate((node) => {
              node.scrollTop = node.scrollHeight;
            });
            expect(await edge()).toBeGreaterThan(240);
            await pre.evaluate((node) => {
              node.textContent = "{}";
            });
            expect(await edge()).toBeGreaterThan(240);
            // one line past the block's height still shows the shade
            await pre.evaluate((node) => {
              node.textContent = "{}";
              while (node.scrollHeight <= node.clientHeight)
                node.textContent += "\n{}";
              node.scrollTop = 0;
            });
            expect(await edge()).toBeLessThan(225);
            // dark: still darker with more below than at the end
            await page.emulateMedia({ colorScheme: "dark" });
            const more = await edge();
            await pre.evaluate((node) => {
              node.scrollTop = node.scrollHeight;
            });
            expect(await edge()).toBeGreaterThan(more + 3);
            // paper cannot scroll: no shade in print
            await page.emulateMedia({ media: "print" });
            expect(
              await pre.evaluate(
                (node) => getComputedStyle(node).backgroundImage,
              ),
            ).toBe("none");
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

    /**
     * The pages capsule-viewer#994, #956 and #977 measured at 393 px: the
     * quickstart's airline and EU AI Act case-set weeks and the
     * single-Result EU AI Act page, each with the scrollers it must have.
     */
    const NARROW: {
      name: string;
      page: () => Parameters<typeof open>;
      scrollers: string[];
      sum: boolean;
    }[] = [
      {
        name: "the airline case-set week",
        page: () => [true, 393],
        // The rule-by-rule table stacks on a phone (#1457 F1), so nothing in this page scrolls sideways.
        scrollers: [],
        sum: false,
      },
      {
        name: "the EU AI Act case-set week",
        page: () => [true, 393, false, euWeekBundle, euWeekOptions],
        scrollers: [
          ".cv-charts figure.cv-view > .cv-view-table:not(:has(> table.cv-cal))",
        ],
        sum: true,
      },
      {
        name: "the single-Result EU AI Act page",
        page: () => [false, 393, false, euSingle],
        scrollers: [],
        sum: true,
      },
    ];

    /** Open every toggle on the page, a few passes so built bodies open too, then let the cues settle. */
    async function openAll(page: Page): Promise<void> {
      await page.evaluate(async () => {
        for (let pass = 0; pass < 4; pass++)
          for (const d of document.querySelectorAll<HTMLDetailsElement>(
            "#app details",
          ))
            if (!d.open) {
              d.open = true;
              d.dispatchEvent(new Event("toggle"));
            }
        // a calendar day's records are shown by its link (:target)
        // (only one in the view shown: a link in another view would show that view)
        [
          ...document.querySelectorAll<HTMLAnchorElement>(
            ".cv-cal a.cv-day-link",
          ),
        ]
          .find((a) => a.checkVisibility())
          ?.click();
        await new Promise((r) =>
          requestAnimationFrame(() => requestAnimationFrame(r)),
        );
      });
    }

    for (const narrow of NARROW)
      it(`at 393 px on ${narrow.name}, every table fits its panel or scrolls inside it with a cue on the side with more, and its last column can be reached (#994, #956)`, async () => {
        const { page, close } = await open(...narrow.page());
        try {
          const look = (named: string[]) =>
            page.evaluate(async (named) => {
              const frame = (): Promise<void> =>
                new Promise((r) =>
                  requestAnimationFrame(() => requestAnimationFrame(() => r())),
                );
              const visible = (e: Element) =>
                (e as HTMLElement).offsetParent !== null;
              const masked = (e: Element) => {
                const s = getComputedStyle(e);
                return (
                  (s.maskImage || "none") !== "none" ||
                  ((s as unknown as { webkitMaskImage?: string })
                    .webkitMaskImage ?? "none") !== "none"
                );
              };
              const scrollers = [
                ...document.querySelectorAll<HTMLElement>(
                  ":is(.oi, .cc, .cv-charts) :is(.tscroll, .cv-view-table, .cv-chart-table, table)",
                ),
              ].filter((e) => visible(e) && e.scrollWidth > e.clientWidth + 1);
              const problems: string[] = [];
              const name = (e: Element) =>
                `${e.tagName.toLowerCase()}.${(e as HTMLElement).className}`;
              // what of a box the reader can see: the viewport cut by every
              // ancestor that clips sideways (a panel, a card, a scroller)
              const shown = (e: Element): { left: number; right: number } => {
                let left = 0;
                let right = innerWidth;
                for (let a = e.parentElement; a !== null; a = a.parentElement) {
                  if (getComputedStyle(a).overflowX === "visible") continue;
                  const r = a.getBoundingClientRect();
                  left = Math.max(left, r.left);
                  right = Math.min(right, r.right);
                }
                return { left, right };
              };
              for (const e of scrollers) {
                const overflow = getComputedStyle(e).overflowX;
                if (overflow !== "auto" && overflow !== "scroll") {
                  problems.push(
                    `${name(e)} is cut, not scrolled (${overflow})`,
                  );
                  continue;
                }
                e.scrollLeft = 0;
                e.dispatchEvent(new Event("scroll"));
                await frame();
                if (e.dataset.scrollCue !== "right" || !masked(e))
                  problems.push(
                    `${name(e)} at its start: cue ${e.dataset.scrollCue ?? "none"}, mask ${masked(e)}`,
                  );
                e.scrollLeft = e.scrollWidth;
                e.dispatchEvent(new Event("scroll"));
                await frame();
                if (e.dataset.scrollCue !== "left" || !masked(e))
                  problems.push(
                    `${name(e)} at its end: cue ${e.dataset.scrollCue ?? "none"}`,
                  );
                // its last column (or a chart's right edge) is inside the
                // scroller's visible box now; a table nested in a card has
                // its own scroller and is checked on its own
                const box = e.getBoundingClientRect();
                const own =
                  e.tagName === "TABLE" ? e : e.querySelector(":scope > table");
                const right = Math.max(
                  ...(own === null
                    ? [...e.children]
                    : [...own.querySelectorAll(":is(td, th)")].filter(
                        (c) => c.closest("table") === own,
                      )
                  )
                    .filter((c) => c.getBoundingClientRect().width > 0)
                    .map((c) => c.getBoundingClientRect().right),
                );
                const seen = shown(e);
                if (right > Math.min(box.right, seen.right) + 1)
                  problems.push(
                    `${name(e)}: its last column ends at ${right}, past ${Math.min(box.right, seen.right)}`,
                  );
                if (box.right > seen.right + 1 || box.left < seen.left - 1)
                  problems.push(
                    `${name(e)} reaches ${Math.round(box.left)}..${Math.round(box.right)}, cut to ${Math.round(seen.left)}..${Math.round(seen.right)}`,
                  );
                e.scrollLeft = 0;
                e.dispatchEvent(new Event("scroll"));
              }
              // a box is not cut by the page or its panel: every one outside
              // another scroller lies inside what of it can be seen
              const all = [
                ...document.querySelectorAll<HTMLElement>(
                  ":is(.oi, .cc, .cv-charts) :is(.tscroll, .cv-view-table, .cv-chart-table, table)",
                ),
              ].filter(visible);
              for (const e of all) {
                const outer = e.parentElement?.closest(
                  ":is(.tscroll, .cv-view-table, .cv-chart-table, table)",
                );
                if (
                  outer !== null &&
                  outer !== undefined &&
                  getComputedStyle(outer).overflowX !== "visible"
                )
                  continue;
                const r = e.getBoundingClientRect();
                const seen = shown(e);
                if (r.left < seen.left - 1 || r.right > seen.right + 1)
                  problems.push(
                    `${name(e)} reaches ${Math.round(r.left)}..${Math.round(r.right)}, cut to ${Math.round(seen.left)}..${Math.round(seen.right)}`,
                  );
              }
              const days = [
                ...document.querySelectorAll(".cv-day-section .cv-view-table"),
              ].filter(visible).length;
              const sum = document.querySelector<HTMLElement>("table.grid.sum");
              const heads =
                sum === null
                  ? []
                  : [...sum.querySelectorAll("thead th")].map(
                      (t) => t.textContent,
                    );
              const cellHeads =
                sum === null
                  ? []
                  : [
                      ...new Set(
                        [
                          ...sum.querySelectorAll("tr.test > td[data-head]"),
                        ].map((c) =>
                          getComputedStyle(c, "::before").content.replace(
                            /^"|"$/gu,
                            "",
                          ),
                        ),
                      ),
                    ];
              return {
                problems,
                found: named.map((n) => scrollers.some((e) => e.matches(n))),
                days,
                page: document.documentElement.scrollWidth - innerWidth,
                sum:
                  sum === null
                    ? null
                    : {
                        hidden: sum.scrollWidth - sum.clientWidth,
                        right: Math.max(
                          ...[...sum.querySelectorAll("tr.test > td")].map(
                            (c) => c.getBoundingClientRect().right,
                          ),
                        ),
                        panel: sum.parentElement!.getBoundingClientRect().right,
                        heads,
                        cellHeads,
                      },
              };
            }, named);
          // Each view a table can sit in (capsule-viewer#801: the requirement
          // tables in All obligations, the charts in By day / week), shown
          // by its switcher; a page with no switcher has the one view.
          const views =
            (await page.locator("[data-viewset]").count()) > 0
              ? ["all", "day"]
              : [""];
          const looks: Awaited<ReturnType<typeof look>>[] = [];
          for (const view of views) {
            if (view !== "") await showView(page, view);
            // the cue is there before the reader does anything else
            await page.evaluate(
              () =>
                new Promise((r) =>
                  requestAnimationFrame(() => requestAnimationFrame(r)),
                ),
            );
            const atShow = await page.evaluate(
              (named) =>
                named.flatMap((n) => {
                  const e = document.querySelector<HTMLElement>(n);
                  return e !== null && e.checkVisibility()
                    ? [e.dataset.scrollCue ?? null]
                    : [];
                }),
              narrow.scrollers,
            );
            expect(atShow, view).toEqual(atShow.map(() => "right"));
            await openAll(page);
            looks.push(await look(narrow.scrollers));
          }
          const seen = {
            problems: looks.flatMap((l) => l.problems),
            found: narrow.scrollers.map((_, i) =>
              looks.some((l) => l.found[i]),
            ),
            days: Math.max(...looks.map((l) => l.days)),
            page: Math.max(...looks.map((l) => l.page)),
            sum: looks[0]!.sum,
          };

          expect(seen.problems).toEqual([]);
          expect(seen.found).toEqual(narrow.scrollers.map(() => true));
          // a calendar's opened day shows its records (checked above with the rest)
          if (narrow.scrollers.length > 0) expect(seen.days).toBeGreaterThan(0);
          // the page itself never scrolls sideways
          expect(seen.page).toBeLessThanOrEqual(0);
          if (narrow.sum) {
            // the core table fits: its RESULT column is never cut off (#956)
            expect(seen.sum).not.toBeNull();
            expect(seen.sum!.hidden).toBeLessThanOrEqual(1);
            expect(seen.sum!.right).toBeLessThanOrEqual(seen.sum!.panel + 1);
            // each reflowed cell says its column's head, the table head's own words
            expect(seen.sum!.cellHeads).toEqual(seen.sum!.heads.slice(1));
          }
        } finally {
          await close();
        }
      }, 120_000);

    for (const narrow of NARROW)
      it(`at 393 px on ${narrow.name}, every opened case card lies inside the viewport and holds its content, wherever its table is scrolled (#977)`, async () => {
        const { page, close } = await open(...narrow.page());
        try {
          await openAll(page);
          const seen = await page.evaluate(async () => {
            const frame = (): Promise<void> =>
              new Promise((r) =>
                requestAnimationFrame(() => requestAnimationFrame(() => r())),
              );
            const cards = [
              ...document.querySelectorAll<HTMLDetailsElement>(
                "details[data-case-card]",
              ),
            ].filter((c) => c.offsetParent !== null);
            // inside the viewport and inside the visible box of the table
            // that holds it, wherever that table is scrolled
            const outside = (): string[] =>
              cards.flatMap((c) => {
                const r = c.getBoundingClientRect();
                const box = c.parentElement
                  ?.closest(":is(.tscroll, table.grid.sum)")
                  ?.getBoundingClientRect() ?? { left: 0, right: innerWidth };
                return r.left < Math.max(0, box.left) - 1 ||
                  r.right > Math.min(innerWidth, box.right) + 1 ||
                  c.scrollWidth > c.clientWidth + 1
                  ? [
                      `${c.dataset.case}: ${Math.round(r.left)}..${Math.round(r.right)}, content ${c.scrollWidth}/${c.clientWidth}`,
                    ]
                  : [];
              });
            const at: Record<string, string[]> = { start: outside() };
            // the rules table scrolled to its middle and its end: the cards stay put
            const rules = document.querySelector<HTMLElement>(
              "div.tscroll:has(> table.rules)",
            );
            if (rules !== null) {
              rules.scrollLeft = (rules.scrollWidth - rules.clientWidth) / 2;
              await frame();
              at.middle = outside();
              rules.scrollLeft = rules.scrollWidth;
              await frame();
              at.end = outside();
            }
            return { cards: cards.length, at };
          });
          expect(seen.cards).toBeGreaterThan(0);
          for (const where of Object.values(seen.at)) expect(where).toEqual([]);
        } finally {
          await close();
        }
      }, 120_000);

    it("at 393 px an EU AI Act test's row opens and closes its sessions, and an obligation's heading its text (#956)", async () => {
      const { page, close } = await open(
        true,
        393,
        false,
        euWeekBundle,
        euWeekOptions,
      );
      try {
        const states = async (): Promise<{ test: string; about: string }> =>
          page.evaluate(() => {
            const shown = (sel: string) => {
              const row = document.querySelector<HTMLElement>(sel);
              return row === null ? "none" : getComputedStyle(row).display;
            };
            return {
              test: shown("table.grid.sum tr.x-detail[data-drill-for]"),
              about: shown("table.grid.sum tr.x-detail[data-about-for]"),
            };
          });
        const toggle = (sel: string) =>
          page
            .locator(sel)
            .first()
            .locator("details.rx > summary")
            .first()
            .click();
        expect(await states()).toEqual({ test: "none", about: "none" });
        await toggle("table.grid.sum tr.test.x");
        await toggle("table.grid.sum tr.ob.x");
        expect(await states()).toEqual({ test: "block", about: "block" });
        await toggle("table.grid.sum tr.test.x");
        await toggle("table.grid.sum tr.ob.x");
        expect(await states()).toEqual({ test: "none", about: "none" });
      } finally {
        await close();
      }
    }, 120_000);

    it("at 1280 px nothing scrolls sideways or fades, and the EU AI Act core table keeps its columns (#994, #956)", async () => {
      for (const args of [
        [true, 1280] as const,
        [true, 1280, false, euWeekBundle, euWeekOptions] as const,
      ]) {
        const { page, close } = await open(
          ...(args as unknown as Parameters<typeof open>),
        );
        try {
          const seen = await page.evaluate(() => ({
            masked: [...document.querySelectorAll("#app *")].filter((e) => {
              const s = getComputedStyle(e);
              return (s.maskImage || "none") !== "none";
            }).length,
            cues: document.querySelectorAll("[data-scroll-cue]").length,
            cueAt: [...document.querySelectorAll("[data-scroll-cue]")].map(
              (e) =>
                `${e.tagName.toLowerCase()}.${e.className} ${e.clientWidth}/${e.scrollWidth} past: ${[
                  ...e.querySelectorAll("*"),
                ]
                  .filter(
                    (c) =>
                      c.getBoundingClientRect().right >
                      e.getBoundingClientRect().right + 1,
                  )
                  .slice(0, 4)
                  .map(
                    (c) =>
                      `${c.tagName.toLowerCase()}.${c.className}@${Math.round(c.getBoundingClientRect().right)}`,
                  )
                  .join(",")}`,
            ),
            sum: (() => {
              const t = document.querySelector("table.grid.sum");
              return t === null
                ? null
                : {
                    display: getComputedStyle(t).display,
                    head: getComputedStyle(t.querySelector("thead")!).position,
                  };
            })(),
            sticky: [
              ...document.querySelectorAll(
                ".tscroll > table > tbody > tr > td > *",
              ),
            ].filter((e) => getComputedStyle(e).position === "sticky").length,
          }));
          expect(seen.masked).toBe(0);
          expect(seen.cues, seen.cueAt.join("; ")).toBe(0);
          expect(seen.sticky).toBe(0);
          if (seen.sum !== null)
            expect(seen.sum).toEqual({ display: "table", head: "static" });
        } finally {
          await close();
        }
      }
    }, 120_000);

    it("at 393 px a report drawn again into a page whose body keeps its size gets its cue before the reader does anything (#994)", async () => {
      const { page, close } = await open(
        true,
        393,
        false,
        euWeekBundle,
        euWeekOptions,
      );
      try {
        await page.evaluate(async (opts) => {
          const frames = (): Promise<void> =>
            new Promise((r) =>
              requestAnimationFrame(() => requestAnimationFrame(() => r())),
            );
          // a fixed-size host: the body's own box does not change
          document.body.style.height = "900px";
          document.body.style.overflow = "auto";
          await frames();
          const fresh = document.createElement("div");
          fresh.id = "app";
          document.getElementById("app")!.replaceWith(fresh);
          await frames();
          const host = window as unknown as {
            __BUNDLE__: unknown;
            renderEvidenceGraph: (
              b: unknown,
              e: Element,
              v: undefined,
              o: unknown,
            ) => Promise<unknown>;
          };
          await host.renderEvidenceGraph(
            host.__BUNDLE__,
            fresh,
            undefined,
            opts,
          );
          await frames();
        }, packifyEuPage(euWeekBundle, euWeekOptions).options);
        // The week's charts sit in the By day view: the cue is on its table once shown, with no scrolling by the reader.
        await showView(page, "day");
        const cue = await page.evaluate(async () => {
          await new Promise<void>((r) =>
            requestAnimationFrame(() => requestAnimationFrame(() => r())),
          );
          return (
            document.querySelector<HTMLElement>(
              ".cv-charts figure.cv-view > .cv-view-table:not(:has(> table.cv-cal))",
            )?.dataset.scrollCue ?? null
          );
        });
        expect(cue).toBe("right");
      } finally {
        await close();
      }
    }, 120_000);

    // actionstate-site#235: the frame guard compares computed styles, so a
    // length in viewport units in the report's own rules changed with the
    // window and refused the report when its height changed mid-render (a
    // wrapper page reflowing around the iframe).
    it("a portrait window whose height changes before the settled frame check keeps the report", async () => {
      const drawnEu = packifyEuPage(euBundle, euOptions);
      let html = emitEvidenceGraphHtml(drawnEu.bundle, runtime, {
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(drawnEu.options)}).then(() => { window.__RENDERED__ = true; });`,
      });
      const at = html.indexOf("<body>") + "<body>".length;
      html = html.slice(0, at) + NOTICE + html.slice(at);
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width: 390, height: 630 },
      });
      try {
        const page = await context.newPage();
        await page.addInitScript(openFirstFold);
        // Frames are held until released, so the check that follows the next
        // frame runs after the resize.
        await page.addInitScript(() => {
          const real = window.requestAnimationFrame.bind(window);
          const held: FrameRequestCallback[] = [];
          let holding = true;
          window.requestAnimationFrame = (callback) =>
            holding ? held.push(callback) : real(callback);
          Object.assign(window, {
            __HELD__: held,
            __RELEASE__: () => {
              holding = false;
              for (const callback of held.splice(0)) real(callback);
            },
          });
        });
        await page.goto(pathToFileURL(file).href);
        // The module has drawn and passed the first check; the render now
        // waits for a frame.
        // A refusal ends the wait too, so a first check that fails says so
        // at once.
        await page.waitForFunction(
          () =>
            document.querySelector("[data-refusal]") !== null ||
            (document.querySelector('[data-section="report-proofs"]') !==
              null &&
              (window as unknown as { __HELD__: unknown[] }).__HELD__.length >
                0),
          undefined,
          { polling: 50 },
        );
        expect(await page.$("[data-refusal]")).toBeNull();
        await page.setViewportSize({ width: 390, height: 700 });
        await page.waitForFunction(
          () => window.innerHeight === 700,
          undefined,
          {
            polling: 50,
          },
        );
        expect(await page.evaluate(() => "__RENDERED__" in window)).toBe(false);
        await page.evaluate(() =>
          (window as unknown as { __RELEASE__: () => void }).__RELEASE__(),
        );
        await page.waitForFunction(() => "__RENDERED__" in window);
        expect(
          await page.evaluate(() => ({
            refusal:
              document.querySelector<HTMLElement>("[data-refusal]")?.dataset
                .refusal ?? null,
            module:
              document.querySelector('[data-section="report-proofs"]') !== null,
          })),
        ).toEqual({ refusal: null, module: true });
      } finally {
        await context.close();
      }
    });

    // capsule-viewer#1457 F1: on a phone each rule of "Results rule by rule" stacks, its counts under their column's
    // name, so no count column is clipped off the screen and the rule's name keeps the page's width.
    it("at 393 px the rule-by-rule table stacks: every count is in the window, headed by its column", async () => {
      const { page, close } = await open(false, 393);
      try {
        const seen = await page.evaluate(() => {
          const rows = [
            ...document.querySelectorAll<HTMLElement>(
              '[data-section="rules"] table.rules tr.rule',
            ),
          ];
          return {
            rows: rows.length,
            outside: rows.flatMap((r) =>
              [...r.querySelectorAll<HTMLElement>("td")]
                .filter((td) => td.getBoundingClientRect().right > 394)
                .map((td) => td.dataset.column ?? "name"),
            ),
            unheaded: rows.flatMap((r) =>
              [...r.querySelectorAll<HTMLElement>("td.n")]
                .filter((td) => (td.dataset.head ?? "") === "")
                .map((td) => td.dataset.column ?? "?"),
            ),
            // A rule's closed detail row stays closed when the table stacks (the stacking rule once made it a block).
            shownClosed: [
              ...document.querySelectorAll<HTMLElement>(
                '[data-section="rules"] table.rules tr.x-detail',
              ),
            ].filter(
              (d) =>
                !(
                  d.previousElementSibling?.querySelector<HTMLDetailsElement>(
                    "details.rx",
                  )?.open ?? false
                ) && getComputedStyle(d).display !== "none",
            ).length,
          };
        });
        expect(seen.shownClosed).toBe(0);
        expect(seen.rows).toBeGreaterThan(0);
        expect(seen.outside).toEqual([]);
        expect(seen.unheaded).toEqual([]);
      } finally {
        await close();
      }
    }, 60_000);
  },
);
