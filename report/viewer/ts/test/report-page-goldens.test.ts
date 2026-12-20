// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * capsule-viewer #756-#762: the Evidence Bundle report page in its three
 * states, drawn by the real runtime and checked in as 393 and 1280 px
 * screenshots under test/goldens/evidence-graph/, so a reviewer sees what a
 * reader sees:
 *
 * - rule: a report/v1 rule bundle (the sealed report-rows fixture) with its
 *   first row opened under it;
 * - evaluation: an evaluation-summary/v1 week with its second day opened
 *   (a case opening under its button is evidence-graph-view.test.ts's);
 * - one-record: a one-record bundle with no aggregate, as
 *   `capsulectl bundle --html` writes for a first receipt.
 *
 * The PNGs are drawn in Chrome or Chromium and only their width is checked
 * (fonts differ between machines); each page is also held to no horizontal
 * scroll. Regenerate with
 *   npm run goldens:pages    (in ts/)
 */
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
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { calibrationBundle, SUMMARY } from "./helpers/calibration-bundle.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;
const GOLDENS = join(process.cwd(), "test", "goldens", "evidence-graph");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
const paired = (ref: string): string =>
  `${ref.slice(0, ref.lastIndexOf("@"))}-calibration@1`;
const json = (name: string): Obj =>
  JSON.parse(
    readFileSync(join(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
// The time the checks ran, fixed so every redraw says the same.
const CHECKED_AT = new Date("2026-12-01T12:00:00Z");

const ZONE = process.env["TZ"];
beforeAll(() => {
  process.env["TZ"] = "America/Chicago";
});
afterAll(() => {
  if (ZONE === undefined) delete process.env["TZ"];
  else process.env["TZ"] = ZONE;
});

const SHELL_STYLE = /<style>([\s\S]*?)<\/style>/.exec(
  readFileSync(resolve(process.cwd(), "src", "emitter-shell.html"), "utf8"),
)![1]!;

const PAGES: Record<string, () => Promise<Obj>> = {
  rule: async () =>
    (await sealEvidenceBundle(json("report-rows-bundle.json"))).bundle,
  evaluation: async () => json("week-bundle.json"),
  // A monthly outcome report with a calibration claim of its own contract
  // (#1417): its human-checks table is read whole at 393 px.
  "human-checks": async () =>
    calibrationBundle(SUMMARY, undefined, paired, (source) => {
      (source.extensions as Obj)["contract-report/v1"] = {};
    }),
  "one-record": async () =>
    (
      await sealEvidenceBundle({
        root: "receipt",
        records: [
          {
            capsule_id: "receipt",
            action_type: "fyi",
            action_id: "order-1",
            timestamp: "2026-11-29T12:00:00Z",
          },
        ],
      })
    ).bundle,
};

async function draw(name: string): Promise<string> {
  document.head.innerHTML = "";
  document.body.innerHTML = "";
  const root = document.createElement("div");
  root.id = "app";
  document.body.append(root);
  await renderEvidenceGraph(await PAGES[name]!(), root, undefined, {
    trust: { checkedAt: CHECKED_AT },
  });
  // What a reader opens first on each page.
  root.querySelector<HTMLElement>("[data-row-id]")?.click();
  root.querySelectorAll<HTMLElement>("[data-report-date]")[1]?.click();
  const styles = [...document.querySelectorAll("style")]
    .map((e) => e.outerHTML)
    .join("");
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${name}</title><style>${SHELL_STYLE}</style>${styles}</head><body>${root.outerHTML}</body></html>\n`;
}

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = chromePath();

// An update without Chromium would leave the PNGs stale (and rewrite any HTML golden beside them), so it stops before any write.
if (UPDATE && executablePath === undefined)
  throw new Error(
    "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs",
  );

describe.skipIf(executablePath === undefined)(
  "the report page's three states, in headless Chromium",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-report-page-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    for (const name of Object.keys(PAGES))
      for (const width of [393, 1280])
        it(`${name} at ${width}px: drawn, and nothing is wider than the screen`, async () => {
          const file = join(dir, `${name}-${width}.html`);
          writeFileSync(file, await draw(name));
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            await tab.evaluate("document.fonts.ready.then(() => true)");
            const fit = await tab.evaluate(() => ({
              scrollWidth: document.documentElement.scrollWidth,
              innerWidth: window.innerWidth,
              // The report page's own blocks end inside the screen: an opened
              // row's long IDs wrap rather than widen the table (the axis
              // table scrolls in its own box, so its cells are not held).
              wide: [
                ...document.querySelectorAll(
                  "table.cv-rows, table.cv-rows *, [data-report-scope], [data-legend], [data-records='listed'] *",
                ),
              ]
                .filter(
                  (e) =>
                    e.getBoundingClientRect().right > window.innerWidth + 1,
                )
                .map((e) => e.tagName),
            }));
            expect(fit.scrollWidth).toBeLessThanOrEqual(fit.innerWidth);
            expect(fit.wide).toEqual([]);
            // capsule-viewer#603: every rule in a rows table is one box width,
            // and its status sits beside it on one line.
            const rows = await tab.evaluate(() => ({
              widths: [
                ...document.querySelectorAll<HTMLElement>(
                  "table.cv-rows button[data-row-id]",
                ),
              ].map((b) => Math.round(b.getBoundingClientRect().width)),
              statusLines: [
                ...document.querySelectorAll<HTMLElement>(
                  "table.cv-rows td[data-row-status]",
                ),
              ].map((td) => {
                const range = document.createRange();
                range.selectNodeContents(td);
                return new Set(
                  [...range.getClientRects()].map((r) => Math.round(r.top)),
                ).size;
              }),
            }));
            if (name === "rule") {
              expect(rows.widths.length).toBeGreaterThan(1);
              expect(new Set(rows.widths).size).toBe(1);
              expect(rows.statusLines.every((n) => n === 1)).toBe(true);
            }
            const shot = await tab.screenshot({ fullPage: true });
            const path = join(GOLDENS, `${name}-${width}.png`);
            // These PNGs are for review: the test checks only their width, and a local Chrome redraws a few pixels
            // with no source change (#1445 N6). An existing one is redrawn only when asked for (UPDATE_REVIEW_PNGS=1).
            if (
              UPDATE &&
              (!existsSync(path) || process.env["UPDATE_REVIEW_PNGS"] === "1")
            )
              writeFileSync(path, shot);
            expect(
              existsSync(path),
              `golden ${path} is not committed; run 'npm run goldens:pages' in ts/`,
            ).toBe(true);
            expect(readFileSync(path).readUInt32BE(16)).toBe(width);
          } finally {
            await tab.close();
          }
        }, 60000);
  },
);
