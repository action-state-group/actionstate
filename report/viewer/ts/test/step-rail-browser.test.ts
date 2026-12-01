// SPDX-License-Identifier: Apache-2.0
// The timeline rail (capsule-viewer#713 step 4), read in Chromium: each step's mark is its icon (no step number), styled by who
// acted (filled for you, outlined for the other side, violet for the adjudicator, dashed where the copy cannot place the
// signer), and each rail segment runs from one mark's centre to the next one's, whatever the title wraps to and whichever
// drawers are open. Checked on every committed x-deal-v1 receipt page and on synthetic lists with the same classes (one step,
// a long title, twenty steps, an unplaceable signer and a withheld one), at 320, 393 and 1280 px.
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(here, "..", "..");
const PAGES = readdirSync(join(ROOT, "tests", "goldens"))
  .filter((f) => /^receipt-deal-v1-.*\.html$/u.test(f))
  .map((f) => join(ROOT, "tests", "goldens", f));
const KIT = readFileSync(join(ROOT, "go", "receipt", "kit.css"), "utf8");
const RECEIPT = readFileSync(
  join(ROOT, "go", "receipt", "receipt.css"),
  "utf8",
);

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

// In the page: for the steps list, open each of {none, first, middle, last} in turn and check every rail segment.
const READ = `(() => {
  const problems = [];
  const list = document.querySelector('[data-receipt-module] .cv-rcpt-steps');
  if (list === null) return { steps: 0, problems };
  document.head.append(Object.assign(document.createElement("style"), { textContent: "*, *::before, *::after { transition: none !important; }" }));
  const lis = [...list.querySelectorAll(":scope > .cv-rcpt-step")];
  if (list.querySelector(".cv-rcpt-step__n") !== null) problems.push("a step number is still drawn");
  const detailsOf = (li) => li.querySelector(":scope > details");
  const mark = (li) => li.querySelector(".cv-rcpt-step__icon");
  const check = (when) => {
    lis.forEach((li, i) => {
      const m = mark(li).getBoundingClientRect();
      const cy = m.top + m.height / 2, cx = m.left + m.width / 2;
      if (Math.abs(m.width - 32) > 1 || Math.abs(m.height - 32) > 1) problems.push(when + " step " + (i + 1) + ": mark is " + m.width + "x" + m.height);
      if (i === lis.length - 1) { if (getComputedStyle(li, "::before").content !== "none") problems.push(when + ": the last step draws a segment"); return; }
      const before = getComputedStyle(li, "::before");
      // the segment must really exist: a generated, absolutely placed, visible box with finite, positive numbers
      const nums = [parseFloat(before.top), parseFloat(before.height), parseFloat(before.left), parseFloat(before.width)];
      if (before.content === "none" || before.content === "normal" || before.position !== "absolute" || before.display === "none" || before.visibility === "hidden" || nums.some((n) => !Number.isFinite(n)) || nums[1] <= 0 || nums[3] <= 0) { problems.push(when + " step " + (i + 1) + ": no rail segment is drawn"); return; }
      const liTop = li.getBoundingClientRect().top;
      const top = liTop + parseFloat(before.top);
      const bottom = top + parseFloat(before.height);
      const next = mark(lis[i + 1]).getBoundingClientRect();
      const ncy = next.top + next.height / 2;
      if (Math.abs(top - cy) > 1.5) problems.push(when + " step " + (i + 1) + ": the segment starts " + (top - cy).toFixed(1) + "px off its mark's centre");
      if (Math.abs(bottom - ncy) > 1.5) problems.push(when + " step " + (i + 1) + ": the segment ends " + (bottom - ncy).toFixed(1) + "px off the next mark's centre");
      const lx = li.getBoundingClientRect().left + parseFloat(before.left) + parseFloat(before.marginLeft) + parseFloat(before.width) / 2;
      // an open step's text keeps clear of the rail
      if (detailsOf(li).open) for (const c of li.querySelectorAll(".cv-rcpt-step__drawer > *")) if (c.getBoundingClientRect().left < lx + 1) problems.push(when + " step " + (i + 1) + ": the open step's text runs under the rail");
      if (Math.abs(lx - cx) > 1.5) problems.push(when + " step " + (i + 1) + ": the rail is " + (lx - cx).toFixed(1) + "px off the marks' centre");
    });
  };
  lis.forEach((li) => { detailsOf(li).open = false; });
  check("closed");
  for (const [name, idx] of [["first", 0], ["middle", Math.floor(lis.length / 2)], ["last", lis.length - 1]]) {
    lis.forEach((li, i) => { detailsOf(li).open = i === idx; });
    check(name + " open");
  }
  lis.forEach((li) => { detailsOf(li).open = false; });
  // who the mark says
  const styleOf = (li) => { const cs = getComputedStyle(mark(li)); return { bg: cs.backgroundColor, border: cs.borderTopStyle + " " + cs.borderTopColor }; };
  const kinds = {};
  lis.forEach((li) => { kinds[li.getAttribute("data-step-book")] = styleOf(li); });
  return { steps: lis.length, problems, kinds };
})()`;

// The same markup the receipt draws, with titles that wrap, many steps and signers the copy cannot place.
const RAIL_MARK = "/* A timeline rail through the who-marks";
const WITHOUT_RAIL = RECEIPT.slice(0, RECEIPT.indexOf(RAIL_MARK));
const SYNTHETIC = (
  n: number,
  long: boolean,
  books: string[],
  rail = true,
): string => {
  const li = (i: number): string => {
    const book = books[i % books.length]!;
    return `<li class="cv-rcpt-step cv-rcpt-step--${book}" data-step-book="${book}"><details><summary><span class="cv-rcpt-step__icon" aria-hidden="true">✋</span><span class="cv-rcpt-step__text"><span class="cv-rcpt-step__who">Someone</span><span class="cv-rcpt-step__title">${long && i % 2 === 0 ? "A very long step title that wraps onto several lines at a phone's width because it keeps going " + "and going ".repeat(6) : "Short title"}</span></span><span class="cv-rcpt-step__time">Nov 30, 2026, 02:09 UTC</span></summary><div class="cv-rcpt-step__drawer"><p>The sealed words of this step, which take a few lines when the drawer is open.</p><p>Another line.</p></div></details></li>`;
  };
  return `<!doctype html><html><head><meta charset="utf-8"><style>${KIT}\n${rail ? RECEIPT : WITHOUT_RAIL}</style></head><body><div data-receipt-module="capsuleviewer.receipt.deal/v1"><ol class="cv-rcpt-steps">${Array.from({ length: n }, (_, i) => li(i)).join("")}</ol></div></body></html>`;
};

describe.skipIf(executablePath === undefined)(
  "timeline rail (#713 step 4)",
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

    it("the geometry check rejects a list with no rail rules at all", async () => {
      const tab = await browser.newPage({
        viewport: { width: 393, height: 900 },
      });
      try {
        await tab.emulateMedia({ media: "screen" });
        await tab.setContent(
          SYNTHETIC(3, false, ["holder", "other", "holder"], false),
        );
        const got = (await tab.evaluate(READ)) as { problems: string[] };
        expect(got.problems.join("|")).toMatch(/no rail segment is drawn/u);
      } finally {
        await tab.close();
      }
    });

    type Got = {
      steps: number;
      problems: string[];
      kinds?: Record<string, { bg: string; border: string }>;
    };
    for (const width of [320, 393, 1280]) {
      it(`at ${width}px every receipt page: no step number, marks of the right size, each segment from one mark's centre to the next one's with any step open`, async () => {
        let steps = 0;
        for (const file of PAGES) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            const got = (await tab.evaluate(READ)) as Got;
            expect(got.problems, file).toEqual([]);
            steps += got.steps;
          } finally {
            await tab.close();
          }
        }
        expect(steps).toBeGreaterThan(0);
      }, 240000);

      it(`at ${width}px synthetic lists: one step, a long title, twenty steps, a signer the copy cannot place and a withheld one`, async () => {
        for (const [n, long, books] of [
          [1, false, ["holder"]],
          [3, true, ["holder", "other", "adjudicator"]],
          [20, true, ["holder", "other", "adjudicator", "unknown", "withheld"]],
        ] as const) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.setContent(SYNTHETIC(n, long, [...books]));
            const got = (await tab.evaluate(READ)) as Got;
            expect(got.problems, `${n} steps`).toEqual([]);
            expect(got.steps).toBe(n);
            if (n === 20) {
              const k = got.kinds!;
              // who the mark says: you, the other side, the adjudicator and a signer the copy cannot place (unknown and
              // withheld look the same) are four different looks
              const looks = Object.values(k).map((v) => `${v.bg}|${v.border}`);
              expect(new Set(looks).size).toBe(4);
              expect(`${k["unknown"]!.bg}|${k["unknown"]!.border}`).toBe(
                `${k["withheld"]!.bg}|${k["withheld"]!.border}`,
              );
              expect(k["unknown"]!.border).toMatch(/^dashed /u);
              expect(k["withheld"]!.border).toMatch(/^dashed /u);
              expect(k["other"]!.border).toMatch(/^solid /u);
            }
          } finally {
            await tab.close();
          }
        }
      }, 120000);
    }
  },
);
