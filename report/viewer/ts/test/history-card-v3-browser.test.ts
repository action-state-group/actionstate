// SPDX-License-Identifier: Apache-2.0
// The History card page in step 8a's look (capsule-viewer#713 step 8b), read in Chromium over every card-* golden at 393 and
// 1280: the paper background and one column of at most 480 px; the outcome as one card holding the count line, the tiles and
// the stamps; an owner's card wears a 96 px seal whose mood follows its counts (no seal without an outcome split or a deal),
// a card someone was sent wears none (Steven's Q3 ruling: counts only); the stamps are 56 px circles; the SHARED mark is a
// small chip, not the 104 px round stamp.
import { existsSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";

const here = dirname(fileURLToPath(import.meta.url));
const DIR = join(here, "goldens", "history-view");
const CARDS = readdirSync(DIR)
  .filter((f) => /^card-.*\.html$/u.test(f))
  .map((f) => join(DIR, f));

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

const READ = `(() => {
  const root = document.querySelector(".cv-history");
  const out = document.querySelector(".cvh-outcome");
  const seal = out && document.querySelector(".cvh-mascot > svg");
  const stamps = [...document.querySelectorAll(".cvh-badge-item")].map((li) => { const cs = getComputedStyle(li, "::before"); return { w: parseFloat(cs.width), state: li.getAttribute("data-state"), glyph: cs.content, joined: li.classList.contains("cvh-badge-joined"), line: (() => { const a = getComputedStyle(li, "::after"); return a.display === "none" ? "none" : a.borderTopStyle; })() }; });
  const statusLine = !!document.querySelector(".cvh-status-line.cv-status-line");
  const hs = getComputedStyle(document.querySelector(".cvh-header"));
  const chip = document.querySelector('[data-stamp="shared"]');
  const n = (k) => { const e = document.querySelector('[data-tile="' + k + '"] .cvh-tile-n'); return e ? Number(e.textContent.replace(/,/g, "")) : null; };
  return {
    layout: root.getAttribute("data-layout"), perspective: root.getAttribute("data-perspective"), verdict: root.getAttribute("data-verdict"),
    bg: getComputedStyle(root).backgroundColor, width: root.querySelector(".cvh-main").getBoundingClientRect().width,
    inCard: !!(out && out.querySelector('[data-history="top-line"]')), tilesInCard: !!(out && out.querySelector('[data-history="tiles"]')),
    seal: seal ? { mood: seal.getAttribute("data-seal"), w: seal.getBoundingClientRect().width } : null,
    statusLine, stamps, sameLine: hs.display === "flex" && hs.flexWrap === "wrap" && hs.justifyContent === "space-between", chip: chip ? chip.getBoundingClientRect().height : null,
    counts: { of: n("counted"), didNotHold: n("did_not_hold"), undecided: n("undecided"), sample: n("sample") },
  };
})()`;

type Read = {
  layout: string;
  perspective: string;
  verdict: string;
  bg: string;
  width: number;
  inCard: boolean;
  tilesInCard: boolean;
  seal: { mood: string; w: number } | null;
  statusLine: boolean;
  stamps: {
    w: number;
    state: string;
    glyph: string;
    joined: boolean;
    line: string;
  }[];
  sameLine: boolean;
  chip: number | null;
  counts: {
    of: number | null;
    didNotHold: number | null;
    undecided: number | null;
    sample: number | null;
  };
};

const GLYPH: Record<string, string> = {
  passed: '"\u2713"',
  reported: '"\u25D0"',
  failed: '"\u2717"',
};

/** The mood the card's own counts give, on the owner's card and on a card someone was sent alike (Ethan's order, 2026-12-01). */
function expectedMood(r: Read): string | null {
  if (r.verdict === "failed") return "not_as_agreed";
  const { of, didNotHold, undecided } = r.counts;
  if (of === null || of === 0) return null; // no outcome split shown (samples unsplit) or no deal
  if ((didNotHold ?? 0) > 0) return "not_as_agreed";
  if ((undecided ?? 0) > 0) return "waiting";
  return "done";
}

describe.skipIf(executablePath === undefined)(
  "the History card page in step 8a's look (#713 step 8b)",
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

    it("finds the card goldens, owner's and received", () => {
      expect(CARDS.some((f) => f.includes("card-yours"))).toBe(true);
      expect(CARDS.some((f) => f.includes("card-theirs"))).toBe(true);
    });

    for (const width of [393, 1280])
      it(`at ${width}px every card page: paper, one column, the outcome card, the seal by the counts, 56 px stamps, the chip`, async () => {
        let seals = 0;
        for (const file of CARDS) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            const r = (await tab.evaluate(READ)) as Read;
            const name = file.split("/").pop()!;
            expect(r.layout, name).toBe("card");
            expect(r.bg, name).toBe("rgb(250, 249, 246)");
            // H10 (#2422): one column up to 960 px; from there the outcome card and the checks sit side by side.
            expect(r.width, name).toBeLessThanOrEqual(
              width >= 960 ? 1080 : 600,
            );
            expect(r.inCard, name).toBe(true);
            const mood = expectedMood(r);
            if (mood === null) expect(r.seal, name).toBeNull();
            else {
              seals++;
              expect(r.seal?.mood, name).toBe(mood);
              // H8 (#2422): the mascot is small, below the figures.
              expect(r.seal?.w, name).toBe(44);
            }
            // At a desktop width the header is a wrapping row (title left, tags right, on one line whenever they fit: Sherlock2,
            // wrap by width, not by title length).
            if (width >= 560) expect(r.sameLine, name).toBe(true);
            if (r.verdict === "failed") expect(r.stamps.length, name).toBe(0);
            else {
              expect(r.tilesInCard, name).toBe(true);
              expect(r.stamps.length, name).toBe(3);
              let prefix = true;
              r.stamps.forEach((s, i) => {
                // #2449 H7: a card page's signature, witness and countersignature are the compact evidence-status line's
                // plain rows, with no ring, glyph or joining line.
                if (r.statusLine) {
                  expect(s.glyph, `${name} ${s.state}`).toBe("none");
                  expect(s.line, `${name} stamp ${i} line`).toBe("none");
                  return;
                }
                expect(s.w, name).toBe(56);
                // Each state draws its own glyph; the line joins a stamp only while every stamp so far is reached.
                expect(s.glyph, `${name} ${s.state}`).toBe(
                  GLYPH[s.state] ?? '""',
                );
                prefix =
                  prefix && (s.state === "passed" || s.state === "reported");
                expect(s.joined, `${name} stamp ${i}`).toBe(i > 0 && prefix);
                // What is drawn, not only the class: no line before the first stamp, solid while joined, dashed after a gap.
                expect(s.line, `${name} stamp ${i} line`).toBe(
                  i === 0 ? "none" : i > 0 && prefix ? "solid" : "dashed",
                );
              });
            }
            if (r.perspective === "theirs") {
              expect(r.chip, name).not.toBeNull();
              expect(r.chip!, name).toBeLessThan(30);
            } else expect(r.chip, name).toBeNull();
          } finally {
            await tab.close();
          }
        }
        expect(seals).toBeGreaterThan(0);
      });

    for (const width of [393, 1280])
      it(`at ${width}px a deal row's stamps are small marks with the name beside them, on one line or two, not 104 px discs`, async () => {
        const file = join(DIR, "card-yours.html");
        const tab = await browser.newPage({ viewport: { width, height: 900 } });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(pathToFileURL(file).href);
          const rows =
            (await tab.evaluate(`[...document.querySelectorAll(".cvh-row .cvh-stamps")].map((ul) => [...ul.querySelectorAll(".cvh-stamp")].map((li) => {
            const box = (sel) => { const e = li.querySelector(sel); return e ? e.getBoundingClientRect() : null; };
            const m = box(".cvh-stamp-mark"), n = box(".cvh-stamp-name"), l = box(".cvh-stamp-line");
            const r = m;
            return { w: m.width, h: m.height, nameRight: n.left >= m.right, lineBelow: l === null || l.height === 0 || l.top >= n.bottom, lineWide: l === null || l.height === 0 || l.width >= li.parentElement.getBoundingClientRect().width - 2, named: l === null || l.height === 0 || li.querySelector('.cvh-stamp-line').textContent.startsWith(li.querySelector('.cvh-stamp-name').textContent + ': '), rowH: li.parentElement.getBoundingClientRect().height, top: r.top, bottom: r.bottom,
              after: getComputedStyle(li.querySelector(".cvh-stamp-name"), "::after").content,
              sr: [...li.querySelectorAll(".cvh-sr")].every((e) => e.textContent.trim() !== "") };
          }))`)) as {
              w: number;
              h: number;
              nameRight: boolean;
              lineBelow: boolean;
              lineWide: boolean;
              named: boolean;
              rowH: number;
              top: number;
              bottom: number;
              after: string;
              sr: boolean;
            }[][];
          expect(rows.length).toBeGreaterThan(0);
          for (const stamps of rows) {
            expect(stamps.length).toBe(3);
            stamps.forEach((r, i) => {
              expect(r.w).toBe(18);
              expect(r.h).toBe(18);
              expect(r.nameRight).toBe(true);
              expect(r.lineBelow).toBe(true);
              // The found sentence is full width under the marks and names its mark; the stamps block, with the longest found sentences of the card goldens, stays under 160 px at 393 and 115 px at 1280.
              expect(r.lineWide).toBe(true);
              expect(r.named).toBe(true);
              expect(r.rowH).toBeLessThanOrEqual(width >= 1280 ? 115 : 160);
              expect(r.after).toBe("none");
              expect(r.sr).toBe(true);
              void i;
            });
            // The three marks share one line where they fit (1280) and wrap to at most two lines at 393.
            const lines = new Set(stamps.map((r) => Math.round(r.top / 4)));
            expect(lines.size).toBeLessThanOrEqual(width >= 1280 ? 1 : 2);
          }
          // Negative control: the deal-row stamps keep their 56 px circles, so the check can fail.
          const backed = (await tab.evaluate(
            `parseFloat(getComputedStyle(document.querySelector(".cvh-badge-item"), "::before").width)`,
          )) as number;
          expect(backed).toBe(56);
        } finally {
          await tab.close();
        }
      });

    it("the mood rule sees a card that did not hold and one still open (negative control on the rule)", () => {
      const base: Read = {
        layout: "card",
        statusLine: false,
        perspective: "yours",
        verdict: "pass",
        bg: "",
        width: 0,
        inCard: true,
        tilesInCard: true,
        seal: null,
        stamps: [],
        sameLine: false,
        chip: null,
        counts: { of: 2, didNotHold: 0, undecided: 0, sample: null },
      };
      expect(expectedMood(base)).toBe("done");
      expect(
        expectedMood({ ...base, counts: { ...base.counts, didNotHold: 1 } }),
      ).toBe("not_as_agreed");
      expect(
        expectedMood({ ...base, counts: { ...base.counts, undecided: 1 } }),
      ).toBe("waiting");
      expect(expectedMood({ ...base, perspective: "theirs" })).toBe("done");
      expect(
        expectedMood({ ...base, counts: { ...base.counts, of: null } }),
      ).toBeNull();
    });

    // #815 item 1: the stamp ring is drawn only inside the outcome card; on a node page (no outcome card) it escaped to the
    // title, and no row's stamp name may run past its row.
    for (const width of [393, 1280])
      it(`at ${width}px a node page draws no stamp ring over its title and no stamp name leaves its row`, async () => {
        for (const name of [
          "goose-advertised-policy.html",
          "mesh-service-history.html",
          "mesh-witnessed.html",
        ]) {
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.goto(pathToFileURL(join(DIR, name)).href);
            const r = await tab.evaluate(() => {
              const rings = [
                ...document.querySelectorAll(".cvh-badge-item .cvh-stamp-name"),
              ].filter((e) => {
                const c = getComputedStyle(e, "::before");
                return c.content !== "none" && c.position === "absolute";
              });
              const inOutcome = (e: Element): boolean =>
                e.closest(".cvh-outcome") !== null;
              const over = [
                ...document.querySelectorAll(".cvh-row .cvh-stamp-name"),
              ]
                .filter((e) => {
                  const row = e.closest(".cvh-row")!.getBoundingClientRect();
                  return e.getBoundingClientRect().right > row.right + 0.5;
                })
                .map((e) => e.textContent);
              return {
                stray: rings.filter((e) => !inOutcome(e)).length,
                over,
                scroll: document.documentElement.scrollWidth,
                inner: window.innerWidth,
              };
            });
            expect(r.stray, name).toBe(0);
            expect(r.over, name).toEqual([]);
            expect(r.scroll, name).toBeLessThanOrEqual(r.inner);
          } finally {
            await tab.close();
          }
        }
      });
  },
);
