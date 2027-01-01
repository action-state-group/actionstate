// SPDX-License-Identifier: Apache-2.0
// The proof-ladder table's widths (capsule-viewer#713, step 8): at a desktop width a rung number never wraps and a proof
// title breaks only between words, in both ladder builders (one record's page and a receipt's whole-page ladder); under
// 40rem the table stays stacked. Also pins the deal receipt's face word count (393 px, every drawer closed) so a later
// step cannot grow it; the v3 targets' own counts are step 9's.
import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { RECORD_PAGE_CSS } from "../src/record-page.js";

const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const LADDERS = [
  join(here, "goldens", "record-page", "signed-whole-log.own.html"),
  join(here, "goldens", "receipt", "both-sides-checked.html"),
];
// The face counts at main 3b865ba3 (#713 step 7 fixes merged); the v3 targets are 287 and 342. ard-clean takes one
// word more for #744's window tile, which says who can act until when ("Either side can dispute until", against
// "Problems until" + "either side"), and ard-ruled to Steven's u679 "~420": Sherlock2, Buzz message e00f203ef9f3d451fb1032bfdce229f3dcedb00ef2aab723f04c7a1fab0ab6a7 (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 7d06f9ddb635dd828735107956bed41e170fd1fbc6fe01de1e687d481a8cabed)
// The trust legend takes six words more with Sherlock2's #790 wording ("✓ checked by this page or your verifier · ◐ reported by
// someone else · ○ not checked · ✗ failed", against "✓ this page ran it · ◐ your verifier's answer · ○ not checked here"): 352 and 426 for ard-ruled (420 before).
// The receipt look (actionstate#4599) adds sixteen words to each: the reader's first line ("Made by your agent's tool
// from your own records, for you.", eleven) and the fixed bar's jumps ("What happened", "Check it yourself", five);
// measured 346 to 362 and 418 to 434.
const FACE = {
  "receipt-deal-v1-ard-clean.html": 368,
  "receipt-deal-v1-ard-ruled.html": 442,
};

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = chromePath();

// Per rung: how many line boxes its number takes, and each title word split over more than one line box.
const READ = `(() => {
  document.querySelectorAll("details").forEach((d) => (d.open = true));
  const lines = (node) => { const r = document.createRange(); r.selectNodeContents(node); const ys = new Set([...r.getClientRects()].filter((x) => x.width > 0).map((x) => Math.round(x.top))); return ys.size; };
  const head = document.querySelector(".l3-table thead th");
  // The record page keeps its table; the receipt and report ladders are rows of details (#693) with no heading cell.
  const headLines = head ? lines(head) : 1;
  const rows = [...document.querySelectorAll(".l3-table tbody tr, [data-page-ladder] li[data-rung]")].map((tr) => {
    const n = tr.querySelector(".l3-n, .td-rn");
    const title = tr.querySelector(".l3-proof b, .td-t");
    const split = [];
    if (title) {
      const text = title.firstChild;
      const words = text.textContent.split(" ");
      let at = 0;
      for (const w of words) {
        const r = document.createRange(); r.setStart(text, at); r.setEnd(text, at + w.length);
        const ys = new Set([...r.getClientRects()].filter((x) => x.width > 0).map((x) => Math.round(x.top)));
        if (ys.size > 1) split.push(w);
        at += w.length + 1;
      }
    }
    return { rung: tr.dataset.rung, numberLines: n ? lines(n) : -1, split, title: title ? title.textContent.trim() : "", proofWidth: title ? getComputedStyle(title.classList.contains("td-t") ? title : title.parentElement).width : "", display: n ? getComputedStyle(n).display : "" };
  });
  return rows.map((r) => ({ ...r, headLines }));
})()`;

describe.skipIf(executablePath === undefined)(
  "the proof ladder's widths and the receipt's face (#713 step 8)",
  () => {
    let browser: Browser;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
    });

    const read = async (file: string, width: number) => {
      const tab = await browser.newPage({ viewport: { width, height: 900 } });
      try {
        await tab.emulateMedia({ media: "screen" });
        // One record's page is a fragment in its golden: draw it with the record page's own styles.
        if (file.includes("record-page"))
          await tab.setContent(
            `<!doctype html><meta name="viewport" content="width=device-width"><style>${RECORD_PAGE_CSS}</style>${readFileSync(file, "utf8")}`,
          );
        else await tab.goto(pathToFileURL(file).href);
        return (await tab.evaluate(READ)) as {
          rung: string;
          numberLines: number;
          split: string[];
          title: string;
          proofWidth: string;
          headLines: number;
          display: string;
        }[];
      } finally {
        await tab.close();
      }
    };

    for (const file of LADDERS)
      it(`at 1280px every rung number is one line and no proof title breaks inside a word: ${file.split("/").pop()}`, async () => {
        const rows = await read(file, 1280);
        expect(rows.map((r) => r.rung)).toEqual(
          expect.arrayContaining(["10", "11"]),
        );
        // The number column's heading is one line too.
        expect(rows[0]!.headLines).toBe(1);
        for (const r of rows) {
          // Every rung has its proof title in the l3-proof cell, so a builder that drops the class fails here.
          expect(r.title, `rung ${r.rung}`).not.toBe("");
          expect(
            parseFloat(r.proofWidth),
            `rung ${r.rung}`,
          ).toBeGreaterThanOrEqual(190);
          expect(r.numberLines, `rung ${r.rung}`).toBe(1);
          expect(r.split, `rung ${r.rung}`).toEqual([]);
        }
      });

    it("the check sees a split word and a wrapped number (negative control)", async () => {
      const tab = await browser.newPage({
        viewport: { width: 1280, height: 900 },
      });
      try {
        await tab.setContent(
          `<table class="l3-table"><tbody><tr data-rung="10"><td class="l3-n" style="width:2px;word-break:break-all">10</td><td class="l3-proof" style="width:30px"><b style="overflow-wrap:anywhere">Judgment adjudication</b></td></tr></tbody></table>`,
        );
        const rows = (await tab.evaluate(READ)) as {
          numberLines: number;
          split: string[];
        }[];
        expect(rows[0]!.numberLines).toBeGreaterThan(1);
        expect(rows[0]!.split.length).toBeGreaterThan(0);
      } finally {
        await tab.close();
      }
    });

    it("under 40rem the ladder stays stacked", async () => {
      for (const file of LADDERS) {
        const rows = await read(file, 393);
        expect(rows.length).toBeGreaterThan(0);
        for (const r of rows) expect(r.display, `rung ${r.rung}`).toBe("block");
      }
    });

    it("the deal receipt's face at 393px, every drawer closed, is no longer than at #713 step 7", async () => {
      for (const [name, most] of Object.entries(FACE)) {
        const tab = await browser.newPage({
          viewport: { width: 393, height: 900 },
        });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(
            pathToFileURL(join(ROOT, "tests", "goldens", name)).href,
          );
          const n = (await tab.evaluate(
            `(() => { document.querySelectorAll("details").forEach((d) => (d.open = false)); const t = document.body.innerText.replace(/\\s+/g, " ").trim(); return t === "" ? 0 : t.split(" ").length; })()`,
          )) as number;
          expect(n, name).toBeGreaterThan(100);
          expect(n, name).toBeLessThanOrEqual(most);
        } finally {
          await tab.close();
        }
      }
    });
  },
);
