// SPDX-License-Identifier: BSD-3-Clause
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
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// actionstate#4141 items 1, 3 and 6, on a case set of 50 conversations: one
// rule's lists open together stay inside the card, a status no conversation
// has says so, and a wide window breaks neither the toggles nor the names.
const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

type Obj = Record<string, unknown>;

/** The outcome fixture's 50 conversations, none resolved, one rule judged out of scope in some. */
async function caseSet(): Promise<{ bundle: unknown; options: Obj }> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const disclosures = source.disclosures as Obj;
  const doc = (disclosures.result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  const rule = claims[0]!.requirement_ref;
  const verdict = (claim: Obj, to: string, sufficiency: string): void => {
    claim.verdict = to;
    claim.sufficiency = sufficiency;
    (claim.presentation as Obj).status = sufficiency;
  };
  let outOfScope = 0;
  for (const claim of claims) {
    if (claim.requirement_ref !== rule) continue;
    claim.out_of_scope_allowed = true;
    if (outOfScope++ < 12) verdict(claim, "out_of_scope", "SATISFIED");
  }
  // Every conversation misses the second rule, so no conversation is "Met".
  for (const claim of claims)
    if (claim.requirement_ref === claims[1]!.requirement_ref)
      verdict(claim, "not_met", "SATISFIED");
  const buckets: Record<string, unknown[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
    out_of_scope: [],
  };
  for (const claim of claims) buckets[claim.verdict as string]!.push(claim.id);
  (doc.aggregate as Obj).buckets = buckets;
  makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
  const { bundle, ids } = await sealEvidenceBundle(source);
  const caseDays: Record<string, string> = {};
  for (const [i, c] of conversationsOf(source).entries())
    caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-03" : "2025-06-04";
  return { bundle, options: { caseDays } };
}

/** How many lines each shown element's text takes. */
const lines = (page: Page, selector: string): Promise<number[]> =>
  page.evaluate((s) => {
    return [...document.querySelectorAll(s)].flatMap((e) => {
      const range = document.createRange();
      range.selectNodeContents(e);
      const tops = [...range.getClientRects()]
        .filter((r) => r.width > 0 && r.height > 10)
        .map((r) => r.top + r.height / 2)
        .sort((a, b) => a - b);
      // Rects within a few pixels of each other are one line.
      const n = tops.filter((t, i) => i === 0 || t - tops[i - 1]! > 8).length;
      return n === 0 ? [] : [n];
    });
  }, selector);

describe.skipIf(executablePath === undefined)(
  "one rule's lists on a wide window",
  () => {
    let browser: Browser;
    let directory: string;
    let file: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-rule-lists-"));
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
      const { bundle, options } = await caseSet();
      file = join(directory, "page.html");
      // The case-set notice report/go adds after #app, as on the published report.
      const html = emitEvidenceGraphHtml(bundle, result.outputFiles[0]!.text, {
        bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
      });
      const app = '<div id="app"></div>';
      expect(html).toContain(app);
      writeFileSync(
        file,
        html.replace(
          app,
          () =>
            `${app}<div class="aac-banner" data-case-set="50" role="status"><strong>Covers 50 cases</strong></div>`,
        ),
      );
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    /** The page with the fold the rules table is in opened. */
    async function open(width: number): Promise<Page> {
      const page = await browser.newPage({
        viewport: { width, height: 900 },
      });
      await page.goto(pathToFileURL(file).href);
      await page.waitForSelector("table.rules tr.rule", { state: "attached" });
      await page.evaluate(() => {
        for (
          let e: Element | null = document.querySelector("table.rules");
          e !== null;
          e = e.parentElement
        )
          if (e instanceof HTMLDetailsElement) e.open = true;
      });
      return page;
    }

    for (const width of [1280, 1600]) {
      it(`at ${width} px the toggles take two lines at most and the open lists stay inside the card`, async () => {
        const page = await open(width);
        try {
          const toggles = await lines(
            page,
            "table.rules td.n details[data-drill] > summary",
          );
          expect(toggles.length).toBeGreaterThan(9);
          expect(toggles.filter((n) => n > 2)).toEqual([]);
          // All of the first rule's lists, and the records under each.
          const opened = await page.evaluate(() => {
            const row = document.querySelector("table.rules tr.rule")!;
            const drills = row.querySelectorAll<HTMLDetailsElement>(
              "td.n details[data-drill]",
            );
            for (const d of drills) d.open = true;
            return drills.length;
          });
          expect(opened).toBe(4);
          await page.waitForSelector("table.rules td.n .conv-row");
          const width_ = () =>
            page.evaluate(() => {
              const box = document.querySelector("table.rules")!.parentElement!;
              return { content: box.scrollWidth, box: box.clientWidth };
            });
          const lists = await width_();
          expect(lists.content).toBeLessThanOrEqual(lists.box);
          const names = await lines(page, "table.rules td.n .conv-row a.cid");
          expect(names.length).toBeGreaterThan(40);
          expect(names.filter((n) => n > 1)).toEqual([]);
          await page.evaluate(() => {
            for (const d of document.querySelectorAll<HTMLDetailsElement>(
              "table.rules td.n details[data-drill] details.cv-ev",
            ))
              d.open = true;
          });
          const cited = await lines(page, "table.rules td.n .cv-ev-list a");
          expect(cited.length).toBeGreaterThan(40);
          expect(cited.filter((n) => n > 1)).toEqual([]);
          const records = await width_();
          expect(records.content).toBeLessThanOrEqual(records.box);
        } finally {
          await page.close();
        }
      });
    }

    for (const width of [900, 1280, 1600]) {
      it(`at ${width} px no conversation card breaks its name`, async () => {
        const page = await open(width);
        try {
          await page.evaluate(() => {
            for (const d of document.querySelectorAll<HTMLDetailsElement>(
              "details.cv-convs-fold",
            ))
              d.open = true;
          });
          const names = await lines(page, ".conv-h > .cid");
          expect(names.length).toBeGreaterThanOrEqual(50);
          expect(names.filter((n) => n > 1)).toEqual([]);
        } finally {
          await page.close();
        }
      });
    }

    it("says a status no conversation has is empty, and only while it is chosen", async () => {
      const page = await open(1280);
      try {
        const none = page.locator('p[data-filter-none="met"]');
        expect(await none.count()).toBe(1);
        // "Could not decide" is empty too; "Missed" holds all 50.
        expect(await page.locator("p[data-filter-none]").count()).toBe(2);
        expect(await none.isVisible()).toBe(false);
        const radio = page.locator('.vs-status input[value="met"]');
        await radio.check();
        expect(
          await page
            .locator("[data-view-conversations] [data-case-status]:visible")
            .count(),
        ).toBe(0);
        expect(await none.isVisible()).toBe(true);
        expect(await none.textContent()).toBe("no conversations");
        const [line, list] = await Promise.all([
          none.boundingBox(),
          page.locator("[data-view-conversations]").boundingBox(),
        ]);
        expect(line!.y).toBeGreaterThanOrEqual(list!.y + list!.height);
        await page.locator('.vs-status input[value="missed"]').check();
        expect(await none.isVisible()).toBe(false);
      } finally {
        await page.close();
      }
    });
  },
);
