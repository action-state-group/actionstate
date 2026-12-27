// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#1092: the EU Proofs block says the assurance label once, so
// it must stay on screen with the rows it labels, at 393 px too.
// capsule-viewer#1221: and its rows' words are not split across lines.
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
import { pathToFileURL } from "node:url";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

describe.skipIf(executablePath === undefined)(
  "the Proofs block's assurance label, in a browser (#1092)",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      dir = mkdtempSync(join(tmpdir(), "proofs-label-"));
    });
    afterAll(async () => {
      await browser?.close();
      rmSync(dir, { recursive: true, force: true });
    });

    const openProofs = async (width: number): Promise<Page> => {
      const file = join(dir, `${width}.html`);
      const core = readFileSync(
        resolve(process.cwd(), "dist", "evidence-graph.iife.js"),
        "utf8",
      );
      const options = JSON.stringify(
        testdata("eu-case-set-week.options.json"),
      ).replace(/</gu, "\\u003c");
      writeFileSync(
        file,
        emitEvidenceGraphHtml(testdata("eu-case-set-week.bundle.json"), core, {
          coreRuntimeSha256: createHash("sha256").update(core).digest("hex"),
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${options});`,
        }),
      );
      const page = await browser.newPage({ viewport: { width, height: 800 } });
      await page.goto(pathToFileURL(file).href);
      // The report is behind the first screen's fold (actionstate#3307).
      await page.locator('[data-first-fold="full"] > summary').click();
      await page
        .locator('[data-section="report-proofs"] details > summary')
        .first()
        .click();
      await page
        .locator('[data-section="session-proofs"] [data-proof-crit]')
        .first()
        .waitFor();
      return page;
    };

    it.each([393, 1280])(
      "is on screen with a late session's value at %i px",
      async (width) => {
        const page = await openProofs(width);
        // #1219: the Result capsule id is printed once, under What ran
        const id = testdata("eu-case-set-week.bundle.json").root as string;
        await page.locator("[data-ran]").waitFor();
        const printed = await page
          .locator('[data-section="report-proofs"]')
          .innerText();
        expect(printed.split(id).length - 1).toBe(1);
        expect(await page.locator("[data-ran]").innerText()).toContain(id);
        const values = page.locator('[data-section="session-proofs"] .asv');
        await values
          .nth((await values.count()) - 5)
          .evaluate((e) => e.scrollIntoView({ block: "center" }));
        const shown = await page.evaluate(() => {
          const label = document.querySelector<HTMLElement>(
            '[data-section="session-proofs"] .asl',
          )!;
          const box = label.getBoundingClientRect();
          const hit = document.elementFromPoint(box.left + 2, box.top + 2);
          const value = document.querySelectorAll<HTMLElement>(
            '[data-section="session-proofs"] .asv',
          );
          const last = value[value.length - 5]!.getBoundingClientRect();
          return {
            valueBelow: last.top >= box.bottom,
            top: box.top,
            bottom: box.bottom,
            right: box.right,
            onTop: hit === label,
          };
        });
        if (process.env.PROOFS_SHOT !== undefined)
          await page.screenshot({
            path: `${process.env.PROOFS_SHOT}/proofs-${width}.png`,
          });
        expect(shown.top).toBeGreaterThanOrEqual(0);
        expect(shown.bottom).toBeLessThan(800);
        expect(shown.onTop).toBe(true);
        expect(shown.valueBelow).toBe(true);
        // #1262: the longer legend wraps at 393 px but stays inside the page
        // and leaves most of the screen to the rows it sits over.
        expect(shown.right).toBeLessThanOrEqual(width);
        expect(shown.bottom - shown.top).toBeLessThan(160);
        // #1220: What ran states the claims' pin, and the withheld wording
        // is said once in Obligation details.
        const proofs = await page
          .locator('[data-section="report-proofs"]')
          .innerText();
        expect(proofs).not.toContain("no judged sessions cited");
        expect(proofs).toContain("stated by the producer on its claims");
        // The pin line's words are not cut mid-word.
        expect(
          await page
            .locator("dd[data-pin-stated]")
            .evaluate((e) => getComputedStyle(e).wordBreak),
        ).toBe("normal");
        const details = await page
          .locator('[data-section="obligation-detail"]')
          .textContent();
        expect(
          details!.split("cannot show the wording of any rule").length - 1,
        ).toBe(1);
        await page.close();
      },
    );
    // capsule-viewer#1221: a row's text breaks between words; an identifier
    // (`code`) splits only when it is longer than a line.
    const ROWS = '[data-section="session-proofs"] .ev[data-proof-crit]';
    const TITLES = `${ROWS} > b`;
    /** For each element, its words outside `code` with the line each starts on, and those split across lines. */
    const wordLines = (page: Page, selector: string) =>
      page.locator(selector).evaluateAll((titles) =>
        titles.map((title) => {
          const walker = document.createTreeWalker(title, NodeFilter.SHOW_TEXT);
          const words: [string, number][] = [];
          const split: string[] = [];
          const top = title.getClientRects()[0]!.top;
          for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
            if (n.parentElement!.closest("code") !== null) continue;
            for (const m of n.textContent!.matchAll(/[\p{L}\p{N}]+/gu)) {
              const range = document.createRange();
              range.setStart(n, m.index);
              range.setEnd(n, m.index + m[0].length);
              const tops = [...range.getClientRects()].map((r) =>
                Math.round(r.top - top),
              );
              if (new Set(tops).size > 1) split.push(m[0]);
              words.push([m[0], tops[0]!]);
            }
          }
          return { words, split };
        }),
      );
    const sideways = (page: Page) =>
      page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      );

    it("breaks row text only between words at 393 px", async () => {
      const page = await openProofs(393);
      if (process.env.PROOFS_SHOT !== undefined)
        await page
          .locator('[data-section="session-proofs"] .sp')
          .first()
          .screenshot({ path: `${process.env.PROOFS_SHOT}/title-393.png` });
      const titles = await wordLines(page, TITLES);
      expect(
        titles.some((t) => new Set(t.words.map(([, y]) => y)).size > 1),
      ).toBe(true);
      const rows = await wordLines(page, ROWS);
      expect(rows.flatMap((r) => r.split)).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await page.close();
    });

    it("still wraps an overlong word and identifier at 393 px", async () => {
      const page = await openProofs(393);
      const wrapped = await page.evaluate((selector) => {
        const title = document.querySelector(selector)!;
        const row = title.parentElement!;
        title.textContent = "w".repeat(200);
        const code = row.querySelector("code")!;
        code.textContent = "f".repeat(200);
        // A sealed rationale in the row, and an obligation's row note.
        const rationale = row.appendChild(document.createElement("div"));
        rationale.className = "sealed";
        rationale.textContent = "r".repeat(200);
        const note = document
          .querySelector('[data-section="obligation-detail"] .ck')!
          .appendChild(document.createElement("div"));
        note.className = "ev";
        note.textContent = "n".repeat(200);
        return [title, code, rationale, note].map((e) => {
          const range = document.createRange();
          range.selectNodeContents(e);
          const rects = [...range.getClientRects()];
          const right = e.parentElement!.getBoundingClientRect().right;
          return {
            wraps: new Set(rects.map((r) => Math.round(r.top))).size > 1,
            inside: rects.every((r) => r.right <= right + 0.5),
          };
        });
      }, TITLES);
      const held = { wraps: true, inside: true };
      expect(wrapped).toEqual([held, held, held, held]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await page.close();
    });

    it.each([393, 1280])(
      "keeps each contract chip whole at %i px",
      async (w) => {
        const page = await openProofs(w);
        const lines = await page
          .locator(`${ROWS} > code`)
          .evaluateAll((chips) =>
            chips
              .filter((c) => c.textContent!.includes("@"))
              .map((c) => {
                const range = document.createRange();
                range.selectNodeContents(c);
                const tops = [...range.getClientRects()].map((r) =>
                  Math.round(r.top),
                );
                return new Set(tops).size;
              }),
          );
        expect(lines.length).toBeGreaterThan(0);
        expect(new Set(lines)).toEqual(new Set([1]));
        await page.close();
      },
    );

    it("breaks no word at 1280 px", async () => {
      const page = await openProofs(1280);
      if (process.env.PROOFS_SHOT !== undefined)
        await page
          .locator('[data-section="session-proofs"] .sp')
          .first()
          .screenshot({ path: `${process.env.PROOFS_SHOT}/title-1280.png` });
      const rows = await wordLines(page, ROWS);
      expect(rows.length).toBeGreaterThan(0);
      expect(rows.flatMap((r) => r.split)).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await page.close();
    });
    // capsule-viewer#1237: the contract chip in a requirement row is not broken mid-token.
    it.each([393, 1280])(
      "keeps the contract chip whole on one line at %i px (#1237)",
      async (width) => {
        const page = await openProofs(width);
        const lines = await page.evaluate(() => {
          const out: number[] = [];
          for (const e of document.querySelectorAll(
            '[data-section="session-proofs"] *',
          )) {
            if (e.children.length > 0) continue;
            if (!/eu-ai-act-obligations@/u.test(e.textContent ?? "")) continue;
            const range = document.createRange();
            range.selectNodeContents(e);
            out.push(
              new Set([...range.getClientRects()].map((q) => Math.round(q.top)))
                .size,
            );
          }
          return out;
        });
        expect(lines.length).toBeGreaterThan(0);
        expect(lines.every((n) => n === 1)).toBe(true);
        await page.close();
      },
    );
  },
);
