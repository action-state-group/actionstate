// SPDX-License-Identifier: Apache-2.0
/**
 * Receipt page checks in PR CI (capsule-viewer#546): the four x-deal-v1
 * receipt kinds (keep copy, counterparty copy, ruled dispute, audit copy), and
 * a countersigned copy for the stamps, are opened in headless Chromium at 393
 * and 1440 px, every toggle is opened, and a layout regression fails here, on
 * the push, not in a person's manual run the next day:
 *
 * - the first-screen fields (title, outcome and each mode's must-see
 *   fields, #556 V1: the other party, amount, item, "leaves out" line) are
 *   present, have text and sit in the first viewport;
 * - toggles nest at most 2 deep;
 * - `scrollWidth == innerWidth`, with the toggles closed and open;
 * - the page is at most a stated number of screens long, per viewport;
 * - no tool name and no 16+ hex run above "For checkers";
 * - each stamp agrees with the ladder row it stands for.
 *
 * Missing selectors and a missing "For checkers" boundary are violations of
 * their own, so a check never passes because it matched nothing. A page that
 * fails today is listed in KNOWN with its issue; any other violation fails,
 * and so does a KNOWN entry the page no longer has, so a fix removes its
 * entry. Skipped where there is no Chromium (the CI `ts` job fails without one).
 */
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { dealV1, modulePage, type Obj } from "./helpers/one-viewer-pages.js";
import {
  measure,
  V1_FIELDS,
  VIEWPORTS,
  violations,
  type Limit,
  type Limits,
  type Measured,
  type Viewport,
} from "./helpers/receipt-page-checks.js";
import {
  markRuledSentence,
  RULED_BANNER,
} from "./helpers/ruled-partial-sentence.js";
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

interface Kind {
  readonly name: string;
  readonly dir: readonly string[];
  readonly file: string;
  readonly options?: () => Obj;
}

/** The fixed manifest: nothing is filtered, and a missing fixture throws. */
export const KINDS: readonly Kind[] = [
  { name: "keep copy", dir: [], file: "keep-copy" },
  { name: "counterparty copy", dir: [], file: "counterparty-copy" },
  { name: "ruled dispute", dir: [], file: "ruled-dispute" },
  { name: "audit copy", dir: ["audit"], file: "clean" },
  // The same checkpoint, with its countersigned copy given beside it (#545's stamp).
  {
    name: "countersigned copy",
    dir: ["countersigned"],
    file: "same-checkpoint",
    options: () => ({
      countersignedCopy: {
        bundle: dealV1("countersigned", "countersigned-copy.bundle.json"),
        countersigners: dealV1("countersigned", "countersigners.json"),
      },
    }),
  },
];

/**
 * The most screens (open page height / viewport height) a page may take. Each
 * is the height measured on the hosted runner's Chrome plus a margin, per
 * viewport; raising one needs the reason in the PR that raises it. #682 raised the closed limits (CI's Chrome drew the audit copy at 393 px
 * at more than the 2.5 screens the local run measured): the check list is one visible row per check with its counts and the timeline one list across both
 * books (the v14 and v11 mocks), so the first layer is taller; the open limits did not move. #691 raised the ruled dispute's closed limits (3.4 to 3.9 at 393 px, 2.4 to 2.6 at 1440 px) and the counterparty's and audit copy's at 393 px (2.9 to 3.3 and to 3.2):
 * the v14 and v11 layout puts more rows in the first layer, closed (the words sealed, History, who owns each key, Challenge or Raise a problem, the copy row, Every sealed record), a chevron and an
 * icon on each row and step, and a legend; the hosted runner's Chrome measured 3.6, 3.1 and 3.0 screens against the earlier limits.
 * #713 step 3 raised the audit copy's and the countersigned copy's closed limits at 393 px (3.2 to 3.4 and 2.9 to 3.1): the state word under each stamp
 * ("reported, not checked here", at most a few short lines in a third of the width) is now shown, so the stamp row is taller; the hosted runner's Chrome
 * measured both pages just over the old limits (3.2 and 2.9 screens, rounded) where the local run stayed under; the other kinds and the open limits did not move.
 * actionstate#4599 (the receipt look) raised every closed limit: no step and no stamp row that holds a signature starts
 * in a closed fold, so the page as first drawn shows each step's body. A Mac measured, closed, 2.67 and 2.07 (keep), 3.93
 * and 2.99 (counterparty), 5.15 and 3.79 (ruled), 3.76 and 2.92 (audit), 2.96 and 2.25 (countersigned) screens at 393
 * and 1440 px; each limit is that plus the hosted runner's 0.4, rounded up. The open limits did not move.
 */
// #693: every record row opened at once, at 1440 px, measures 8.71 screens (keep), 12.69 (ruled) and 9.39 (countersigned)
// on a Mac; the hosted Linux runner's fonts run about 0.4 screens taller (9.1 and 13.1 measured there).
export const LIMITS: Limits = {
  "keep copy|393": { closed: 3.1, open: 16 },
  "keep copy|1440": { closed: 2.5, open: 10 },
  "counterparty copy|393": { closed: 4.4, open: 24 },
  "counterparty copy|1440": { closed: 3.4, open: 12 },
  "ruled dispute|393": { closed: 5.6, open: 27 },
  "ruled dispute|1440": { closed: 4.2, open: 14 },
  "audit copy|393": { closed: 4.2, open: 21 },
  "audit copy|1440": { closed: 3.4, open: 11 },
  "countersigned copy|393": { closed: 3.4, open: 17 },
  "countersigned copy|1440": { closed: 2.7, open: 10 },
};

/**
 * Violations the current pages have, each with its issue. A violation is the
 * text `violations` prints before its parenthesis; an entry names the kinds
 * and widths that have it, and every one of them must still have it.
 */
const ALL_KINDS = KINDS.map((k) => k.name);
const BOTH = VIEWPORTS.map((v) => v.name);
const KNOWN_ENTRIES: readonly {
  readonly kinds: readonly string[];
  readonly widths: readonly string[];
  readonly violation: string;
  readonly issue: string;
}[] = [];
/** `<kind>|<width>|<violation>` to its issue. */
export const KNOWN: Record<string, string> = Object.fromEntries(
  KNOWN_ENTRIES.flatMap((e) =>
    e.kinds.flatMap((k) =>
      e.widths.map((w) => [`${k}|${w}|${e.violation}`, e.issue] as const),
    ),
  ),
);

const key = (v: string): string => v.replace(/ \(.*$/u, "");

function pageFor(kind: Kind) {
  const f = kind.file;
  return modulePage(
    "receipt deal/v1",
    kind.name,
    dealV1(...kind.dir, `${f}.bundle.json`),
    "deal",
    {
      // The page a reader first lands on: every drawer closed. The checks open them.
      depth: "L0",
      verifierReport: dealV1(...kind.dir, `${f}.verify.json`),
      ...(kind.options ? kind.options() : {}),
    },
  );
}

describe.skipIf(executablePath === undefined)(
  "receipt pages keep their layout at phone and desktop width (#546)",
  () => {
    let browser: Browser;
    let directory = "";
    let count = 0;
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-page-checks-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    /** Opens `html` as a file page at the viewport, offline, fonts and the draw settled. */
    async function open(html: string, v: Viewport): Promise<Page> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width: v.width, height: v.height },
        deviceScaleFactor: 1,
        locale: "en-US",
        timezoneId: "UTC",
      });
      await context.setOffline(true);
      const page = await context.newPage();
      await page.goto(`file://${file}`);
      await page.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      await page.evaluate(() => document.fonts.ready.then(() => undefined));
      return page;
    }

    const htmls = new Map<string, Promise<string>>();
    const htmlOf = (kind: Kind): Promise<string> => {
      let h = htmls.get(kind.name);
      if (h === undefined) {
        h = pageFor(kind).html();
        htmls.set(kind.name, h);
      }
      return h;
    };

    async function measureKind(
      kind: Kind,
      v: Viewport,
      mutate?: () => void,
    ): Promise<Measured> {
      const page = await open(await htmlOf(kind), v);
      try {
        if (mutate !== undefined) await page.evaluate(mutate);
        await page.evaluate(markRuledSentence, RULED_BANNER);
        return await page.evaluate(measure, V1_FIELDS[kind.name]!);
      } finally {
        await page.context().close();
      }
    }

    it("covers exactly the five fixtures at the two widths", () => {
      expect(KINDS.map((k) => k.name)).toEqual([
        "keep copy",
        "counterparty copy",
        "ruled dispute",
        "audit copy",
        "countersigned copy",
      ]);
      expect(VIEWPORTS.map((v) => v.width)).toEqual([393, 1440]);
    });

    // capsule-viewer#689: a circle's label wraps between words or at the pack's soft hyphen ("Counter-signed"), never inside a
    // word, at any window width a tiled window can have.
    for (const width of [320, 360, 393, 430, 1280]) {
      for (const kind of KINDS) {
        it(`${kind.name}: no circle label breaks inside a word at ${width} px`, async () => {
          const page = await open(await htmlOf(kind), {
            name: String(width),
            width,
            height: 800,
          } as unknown as Viewport);
          try {
            const broken = await page.evaluate(() => {
              const out: string[] = [];
              const labels = Array.from(
                document.querySelectorAll(".cv-rcpt-circle__label"),
              );
              for (const label of labels) {
                const walker = document.createTreeWalker(
                  label,
                  NodeFilter.SHOW_TEXT,
                );
                const chars: { c: string; top: number }[] = [];
                for (
                  let n = walker.nextNode() as Text | null;
                  n !== null;
                  n = walker.nextNode() as Text | null
                ) {
                  const text = n.textContent ?? "";
                  for (let i = 0; i < text.length; i++) {
                    const r = document.createRange();
                    r.setStart(n, i);
                    r.setEnd(n, i + 1);
                    const box = r.getClientRects()[0];
                    chars.push({
                      c: text[i]!,
                      top: box ? Math.round(box.top) : -1,
                    });
                  }
                }
                // A soft hyphen takes no box of its own: compare the letters either side of it too.
                const visible = chars.filter(
                  (x) => x.top >= 0 || !/\s|\u00ad/u.test(x.c),
                );
                for (let i = 1; i < visible.length; i++) {
                  const a = visible[i - 1]!,
                    b = visible[i]!;
                  if (
                    a.top !== b.top &&
                    /\p{L}/u.test(a.c) &&
                    /\p{L}/u.test(b.c)
                  ) {
                    // Chrome gives the letter after a soft hyphen the box of the line the hyphen ends, so a break
                    // beside a soft hyphen is the allowed one.
                    const at = chars.findIndex((x) => x === a);
                    const besideHyphen =
                      chars[at]?.c === "\u00ad" ||
                      chars[at - 1]?.c === "\u00ad";
                    if (!besideHyphen)
                      out.push(`${label.textContent}: ${a.c}|${b.c}`);
                  }
                }
                const box = label.getBoundingClientRect();
                if (box.right > innerWidth + 1)
                  out.push(`${label.textContent}: overflows`);
              }
              return out;
            });
            expect(broken).toEqual([]);
          } finally {
            await page.context().close();
          }
        });
      }
    }

    // capsule-viewer#1292: the fact line under the Countersigned circle ("No countersignature") keeps its longest word whole on one
    // line, inside its button, at the narrow widths a tiled window can have.
    // The last case is a reader's 24 px root font at the narrowest width (capsule-viewer#1314).
    const sizes: readonly (readonly [number, number?])[] = [
      [320],
      [360],
      [393],
      [430],
      [1280],
      [320, 24],
    ];
    for (const [width, root] of sizes) {
      for (const kindName of ["keep copy", "ruled dispute"]) {
        const at = `${width} px${root === undefined ? "" : ` with a ${root} px root font`}`;
        it(`${kindName}: the fact words keep every word whole inside the circle at ${at}`, async () => {
          const kind = KINDS.find((k) => k.name === kindName)!;
          const page = await open(await htmlOf(kind), {
            name: String(width),
            width,
            height: 800,
          } as unknown as Viewport);
          try {
            if (root !== undefined)
              await page.evaluate((px) => {
                document.documentElement.style.fontSize = `${px}px`;
              }, root);
            const result = await page.evaluate(() => {
              const nodes = Array.from(
                document.querySelectorAll("button [data-fact-words]"),
              );
              const problems: string[] = [];
              const words: string[] = [];
              for (const node of nodes) {
                const button = node.closest("button");
                const room = button?.getBoundingClientRect();
                const walker = document.createTreeWalker(
                  node,
                  NodeFilter.SHOW_TEXT,
                );
                for (
                  let n = walker.nextNode() as Text | null;
                  n !== null;
                  n = walker.nextNode() as Text | null
                ) {
                  const text = n.textContent ?? "";
                  for (const m of text.matchAll(/\p{L}+/gu)) {
                    const r = document.createRange();
                    r.setStart(n, m.index);
                    r.setEnd(n, m.index + m[0].length);
                    const rects = Array.from(r.getClientRects());
                    if (rects.length > 0) words.push(m[0]);
                    const tops = new Set(rects.map((x) => Math.round(x.top)));
                    if (tops.size > 1) problems.push(`${m[0]}: breaks`);
                    for (const x of rects) {
                      if (
                        room !== undefined &&
                        (x.left < room.left - 0.5 || x.right > room.right + 0.5)
                      )
                        problems.push(`${m[0]}: outside its button`);
                    }
                  }
                }
              }
              // Where the window is 380 px or wider the long word is on one line: its halves share a top.
              const split: string[] = [];
              for (const node of nodes) {
                const brk = node.querySelector("wbr");
                const a = brk?.previousSibling;
                const b = brk?.nextSibling;
                if (
                  a === null ||
                  a === undefined ||
                  b === null ||
                  b === undefined
                )
                  continue;
                const edge = (n: Node, last: boolean) => {
                  const r = document.createRange();
                  r.selectNodeContents(n);
                  const rects = Array.from(r.getClientRects());
                  return Math.round(
                    (last ? rects[rects.length - 1] : rects[0])?.top ?? -1,
                  );
                };
                if (edge(a, true) !== edge(b, false))
                  split.push(node.textContent ?? "");
              }
              // The three circles stay inside their row.
              const row = nodes[0]
                ?.closest(".cv-rcpt-badges")
                ?.getBoundingClientRect();
              for (const button of nodes[0]
                ?.closest(".cv-rcpt-badges")
                ?.querySelectorAll("button") ?? []) {
                const b = button.getBoundingClientRect();
                if (
                  row !== undefined &&
                  (b.left < row.left - 0.5 || b.right > row.right + 0.5)
                )
                  problems.push("a circle leaves its row");
              }
              // The discs never overlap one another.
              const discs = Array.from(
                document.querySelectorAll(".cv-rcpt-circle__disc"),
                (d) => d.getBoundingClientRect(),
              );
              for (let i = 1; i < discs.length; i++)
                if (
                  Math.abs(discs[i]!.top - discs[i - 1]!.top) < 2 &&
                  discs[i]!.left < discs[i - 1]!.right - 0.5
                )
                  problems.push("two discs overlap");
              // At the large root font (#1314, G1): circle words stay whole,
              // labels keep apart, and no date breaks onto a comma of its own.
              if (document.documentElement.style.fontSize !== "") {
                const labels = Array.from(
                  document.querySelectorAll(
                    ".cv-rcpt-circle__name, .cv-rcpt-circle__name + .cv-rcpt-sr",
                  ),
                );
                // Never shrunk to fit: each label and caption keeps a readable
                // size at the reader's font (15 px is 0.625rem of 24).
                for (const label of labels) {
                  const px = parseFloat(getComputedStyle(label).fontSize);
                  if (px < 15)
                    problems.push(`${label.textContent}: drawn at ${px} px`);
                }
                const boxes: { text: string; r: DOMRect }[] = [];
                const range = document.createRange();
                for (const label of [
                  ...labels,
                  ...document.querySelectorAll('[data-surface="tiles"]'),
                ]) {
                  const tile = label.matches('[data-surface="tiles"]');
                  const walker = document.createTreeWalker(
                    label,
                    NodeFilter.SHOW_TEXT,
                  );
                  for (
                    let n = walker.nextNode() as Text | null;
                    n !== null;
                    n = walker.nextNode() as Text | null
                  )
                    for (const m of (n.textContent ?? "").matchAll(/\S+/gu)) {
                      range.setStart(n, m.index);
                      range.setEnd(n, m.index + m[0].length);
                      const rects = Array.from(range.getClientRects());
                      if (
                        !tile &&
                        new Set(rects.map((r) => Math.round(r.top))).size > 1
                      )
                        problems.push(`${m[0]}: breaks inside the word`);
                    }
                  if (tile) {
                    const lines = new Map<number, string>();
                    const chars = document.createTreeWalker(
                      label,
                      NodeFilter.SHOW_TEXT,
                    );
                    for (
                      let n = chars.nextNode() as Text | null;
                      n !== null;
                      n = chars.nextNode() as Text | null
                    )
                      for (const m of (n.textContent ?? "").matchAll(/\S/gu)) {
                        range.setStart(n, m.index);
                        range.setEnd(n, m.index + 1);
                        const r = range.getBoundingClientRect();
                        const key =
                          Math.round(r.top) * 10000 +
                          Math.round(
                            n
                              .parentElement!.closest("[class*=card]")
                              ?.getBoundingClientRect().left ?? 0,
                          );
                        lines.set(key, (lines.get(key) ?? "") + m[0]);
                      }
                    for (const line of lines.values())
                      if (/^[,.;:]+$/u.test(line))
                        problems.push("a line holds only punctuation");
                  } else {
                    const r = document.createRange();
                    r.selectNodeContents(label);
                    boxes.push({
                      text: label.textContent ?? "",
                      r: r.getBoundingClientRect(),
                    });
                  }
                }
                for (let i = 0; i < boxes.length; i++)
                  for (let j = i + 1; j < boxes.length; j++) {
                    const a = boxes[i]!.r;
                    const b = boxes[j]!.r;
                    if (
                      a.left < b.right - 0.5 &&
                      b.left < a.right - 0.5 &&
                      a.top < b.bottom - 0.5 &&
                      b.top < a.bottom - 0.5
                    )
                      problems.push(
                        `${boxes[i]!.text} overlaps ${boxes[j]!.text}`,
                      );
                  }
              }
              // The row stays inside the window: it must never widen the card (#1314).
              if (row !== undefined && row.right > window.innerWidth + 0.5)
                problems.push("the circle row runs past the window");
              return {
                count: nodes.length,
                problems,
                split,
                words,
                rootPx: getComputedStyle(document.documentElement).fontSize,
              };
            });
            if (root !== undefined) expect(result.rootPx).toBe(`${root}px`);
            expect(result.count).toBeGreaterThan(0);
            // The long word may break between "counter" and "signature" only where the window is under 380 px wide (release
            // set 7 hand run: "No counter / signature" at 393 px): each half is whole and inside its button.
            expect(result.words.join(" ")).toContain("counter signature");
            if (width >= 380) expect(result.split).toEqual([]);
            expect(result.problems).toEqual([]);
          } finally {
            await page.context().close();
          }
        });
      }
    }

    const seen = new Set<string>();
    for (const kind of KINDS) {
      for (const v of VIEWPORTS) {
        it(`${kind.name} at ${v.name} px`, async () => {
          const measured = await measureKind(kind, v);
          // `PAGE_CHECKS_CALIBRATE=1` prints the screens to set LIMITS from.
          if (process.env.PAGE_CHECKS_CALIBRATE !== undefined)
            console.log(
              `LIMIT ${kind.name}|${v.name} closed ${(measured.height.closed / v.height).toFixed(2)} open ${(measured.height.open / v.height).toFixed(2)}`,
            );
          const found = violations(
            measured,
            v,
            LIMITS[`${kind.name}|${v.name}`],
          );
          if (process.env.PAGE_CHECKS_CALIBRATE !== undefined)
            console.log(
              `KEYS ${kind.name}|${v.name} ${found.map(key).join(" ; ")}`,
            );
          const unexpected: string[] = [];
          for (const violation of found) {
            const id = `${kind.name}|${v.name}|${key(violation)}`;
            if (KNOWN[id] !== undefined) seen.add(id);
            else unexpected.push(violation);
          }
          expect(unexpected, `${kind.name} at ${v.name} px`).toEqual([]);
        });
      }
    }

    it("lists no KNOWN violation a page no longer has", () => {
      const stale = Object.keys(KNOWN).filter((id) => !seen.has(id));
      expect(stale, "remove a fixed page's KNOWN entry").toEqual([]);
    });

    describe("each rule fails on a real page when one thing is broken", () => {
      const keep = KINDS[0]!;
      const phone = VIEWPORTS[0];
      const roomy = { closed: 1000, open: 1000 };
      // A rule's self-test proves the mutation did it: the unmutated page must
      // not already show the violation (`marker` names the one this mutation
      // adds when the page has a KNOWN violation of the same rule).
      const fails = async (
        mutate: () => void,
        expected: string,
        limit: Limit | undefined = { closed: 100, open: 200 },
        marker?: string,
      ) => {
        const hit = (all: string[]): boolean =>
          marker === undefined
            ? all.map(key).includes(expected)
            : all.some((x) => x.startsWith(expected) && x.includes(marker));
        const before = violations(await measureKind(keep, phone), phone, limit);
        expect(hit(before), `${expected} before the mutation`).toBe(false);
        const m = await measureKind(keep, phone, mutate);
        expect(hit(violations(m, phone, limit)), expected).toBe(true);
      };

      it("sideways scroll, in a closed drawer too", async () => {
        await fails(() => {
          const d = document.querySelector("details:not([open])");
          const wide = document.createElement("div");
          wide.style.cssText = "width:2000px;height:4px";
          (d ?? document.body).append(wide);
        }, "sideways-scroll:open");
        await fails(() => {
          const wide = document.createElement("div");
          wide.style.cssText = "width:2000px;height:4px";
          document.body.append(wide);
        }, "sideways-scroll:closed");
      });
      it("a third-level toggle", async () => {
        await fails(
          () => {
            const outer = document.querySelector("details");
            const a = document.createElement("details");
            const b = document.createElement("details");
            const c = document.createElement("details");
            for (const x of [a, b, c]) x.innerHTML = "<summary>x</summary>";
            a.append(b);
            b.append(c);
            outer!.append(a);
          },
          "toggle-depth",
          undefined,
          "(4:",
        );
      });
      it("too many screens", async () => {
        await fails(
          () => {
            const pad = document.createElement("div");
            pad.style.height = "40000px";
            document.body.append(pad);
          },
          "screen-count:open",
          { closed: 1000, open: 20 },
        );
      });
      it("a tool name and a hex run above For checkers", async () => {
        await fails(() => {
          const p = document.createElement("p");
          p.textContent = "run capsule-cli verify now";
          document.querySelector("[data-surface=top]")!.append(p);
        }, "tool-name-above-for-checkers:capsule-cli");
        await fails(
          () => {
            const p = document.createElement("p");
            p.textContent = "id 0123456789abcdef0123";
            document.querySelector("[data-surface=top]")!.append(p);
          },
          "long-hex-above-for-checkers",
          undefined,
          "0123456789abcdef0123",
        );
      });
      // actionstate#4117, #4572 finding 4: a command stands only in its own row ([data-command]); the banner's ruled
      // sentence points to the technical details and names no tool, so a command copied into the body or onto the
      // banner's sentence is a violation.
      it("the command from the technical details in the receipt body", async () => {
        await fails(() => {
          const p = document.createElement("p");
          p.textContent = Array.from(
            document.querySelectorAll("[data-command]"),
            (c) => c.textContent ?? "",
          ).find((t) => t.startsWith("capsulectl "))!;
          document.querySelector("[data-surface=top]")!.append(p);
        }, "tool-name-above-for-checkers:capsulectl");
      });
      it("the banner's sentence followed by the command", async () => {
        await fails(() => {
          document.querySelector("[data-verify]")!.append(" capsulectl verify");
        }, "tool-name-above-for-checkers:capsulectl");
      });
      it("a stamp that contradicts its row", async () => {
        // The keep copy carries no countersignature, so the strip's circle alone says it (hand run 0.36.0, F1): the
        // mutation draws the row-bearing stamp a countersigned copy has, saying "filled" against the ladder's rung.
        await fails(() => {
          const stamp = document.createElement("span");
          stamp.setAttribute("data-stamp", "countersigned");
          stamp.setAttribute("data-stamp-state", "filled");
          document.body.append(stamp);
        }, "stamp-row-mismatch:countersigned");
      });
      it("a circle-only stamp still disagrees with a ladder rung that says pass", async () => {
        const m = await measureKind(keep, phone);
        expect(m.circleOnly).toContain("countersigned");
        const bad = { ...m, rows: { ...m.rows, countersigned: "pass" } };
        expect(
          violations(bad, phone, { closed: 100, open: 200 }).map(key),
        ).toContain("stamp-row-mismatch:countersigned");
      });
      it("a first-screen field gone, empty or pushed below the fold", async () => {
        await fails(() => {
          document.querySelector("[data-receipt-title]")!.remove();
        }, "first-screen-missing:title");
        await fails(() => {
          (document.querySelector("[data-top-line]") as HTMLElement).innerHTML =
            "";
        }, "first-screen-empty:outcome");
        await fails(() => {
          const pad = document.createElement("div");
          pad.style.height = "3000px";
          document.querySelector("[data-surface=header]")!.after(pad);
        }, "first-screen-offscreen:other-party");
      });
      it("a missing boundary or stamp target is its own violation", async () => {
        await fails(
          () => {
            document
              .querySelector('[data-level="L2"] > details > summary')!
              .remove();
          },
          "for-checkers-boundary",
          roomy,
        );
        await fails(() => {
          document.querySelector('[data-stamp="both_sides"]')!.remove();
        }, "stamp-missing:both_sides");
        await fails(() => {
          const stamp = document.createElement("span");
          stamp.setAttribute("data-stamp", "countersigned");
          stamp.setAttribute("data-stamp-state", "filled");
          document.body.append(stamp);
          for (const r of Array.from(
            document.querySelectorAll(
              "[data-page-ladder] li[data-rung], tr[data-rung]",
            ),
          ))
            if (/Countersign/u.test(r.textContent ?? "")) r.remove();
        }, "stamp-row-missing:countersigned");
      });
      it("a KNOWN entry covers only its own violation", () => {
        const known = new Set(["keep copy|393|toggle-depth"]);
        const found = ["toggle-depth (3)", "sideways-scroll:open (x)"].map(
          (v) => `keep copy|393|${key(v)}`,
        );
        expect(found.filter((id) => !known.has(id))).toEqual([
          "keep copy|393|sideways-scroll:open",
        ]);
      });
    });
  },
);
