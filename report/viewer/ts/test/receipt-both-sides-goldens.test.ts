// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * capsule-viewer#701: Steven's v14 mock draws "Both sides signed" as the green
 * check (`stamp on`) beside Witnessed as the grey ring (`stamp rep`), because
 * the page checked the other side's signed agreement itself and only reports
 * the witness. The page is the ruled Kestrel deal of the ARD run
 * (tests/testdata/ard-run/), drawn by the real runtime and checked in as HTML
 * and as 393 and 1440 px screenshots under test/goldens/receipt/.
 *
 * The HTML is compared without a browser; the PNGs are drawn in Chrome or
 * Chromium and only their width is checked (fonts differ between machines).
 * Regenerate with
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
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

type Obj = Record<string, unknown>;
const ROOT = resolve(process.cwd(), "..");
const RUN = join(ROOT, "tests", "testdata", "ard-run");
const GOLDENS = join(process.cwd(), "test", "goldens", "receipt");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
const json = (path: string): Obj =>
  JSON.parse(readFileSync(path, "utf8")) as Obj;
const NAME = "kestrel-ruled";
// A tall phone screen: the stamp sits near the 900 px line on this machine's fonts and below it on CI's (919 px at 393 px).
const VIEW_HEIGHT = 1100;
const HTML = join(GOLDENS, "both-sides-checked.html");

// The page writes its times in the reader's zone, so the golden is drawn in a fixed one that holds on a UTC runner too
// (CI failed #703 at 1e2d3ab5 on exactly this).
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

async function draw(): Promise<{ root: HTMLElement; html: string }> {
  document.head.innerHTML = "";
  document.body.innerHTML = "";
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("div");
  root.id = "app";
  document.body.append(root);
  await renderEvidenceGraph(
    json(join(RUN, `${NAME}.bundle.json`)),
    root,
    undefined,
    {
      depth: "L0",
      registry,
      verifierReport: json(join(RUN, `${NAME}.verify.json`)),
    },
  );
  const styles = [...document.head.querySelectorAll("style")]
    .map((e) => e.outerHTML)
    .join("");
  const html = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title><style>${SHELL_STYLE}</style>${styles}</head><body>${root.outerHTML}</body></html>\n`;
  // The record rows' group name counts the draws in this process (#693).
  return { root, html: html.replace(/-records-\d+/gu, "-record") };
}

describe("Both sides signed drawn checked, as the v14 mock has it (#701)", () => {
  it("the first screen's stamps are: Both sides signed ✓, Witnessed ✓ (capsulectl checked it on your own book), Countersigned stated as the fact No countersignature (#1034)", async () => {
    const { root } = await draw();
    const circles = [
      ...root
        .querySelector(".cv-rcpt-circles")!
        .querySelectorAll<HTMLElement>(".cv-rcpt-circle"),
    ].map((e) => [
      e.querySelector(".cv-rcpt-circle__name")?.firstChild?.textContent,
      /cv-rcpt-circle--(\w+)/u.exec(e.className)?.[1],
    ]);
    expect(circles).toEqual([
      ["Both sides signed", "passed"],
      ["Witnessed", "passed"],
      ["Countersigned", "fact"],
    ]);
    // The holder's own copy carries none: a fact, not a check (Steven's #790 ruling), in the Checks section's words.
    expect(
      root.querySelector('[data-badge="countersigned"] [data-fact-words]')
        ?.textContent,
    ).toBe("No countersignature");
    // One trust statement (AAC 0.18.0, #1320): the unwitnessed log is said once, never as "none failed, but some were not run" beside a full check count.
    const trust = root.querySelector("[data-banner-witness-line]")!.textContent;
    // The holder's verifier checked the witness's stamp, so the statement says so (#1299).
    expect(trust).toBe(
      "A witness vouched for this log; your verifier checked it, not this page",
    );
    expect(root.textContent).not.toContain(
      "None of the bundle's checks failed, but some were not run",
    );
  });

  it("both-sides-checked.html is what the page draws now", async () => {
    const { html } = await draw();
    if (UPDATE) writeFileSync(HTML, html);
    expect(
      existsSync(HTML),
      `golden ${HTML} is not committed; run 'npm run goldens:pages' in ts/`,
    ).toBe(true);
    expect(
      readFileSync(HTML, "utf8") === html,
      `golden ${HTML} differs from what the page draws now; run 'npm run goldens:pages' in ts/`,
    ).toBe(true);
    expect(html).not.toMatch(/<script|<link|<img|<iframe|\burl\(|@import/i);
  });
});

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

// An update without Chromium would leave the PNGs stale (and rewrite any HTML golden beside them), so it stops before any write.
if (UPDATE && executablePath === undefined)
  throw new Error(
    "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs",
  );

describe.skipIf(executablePath === undefined)(
  "the screenshots of the golden, in headless Chromium",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-701-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    for (const width of [393, 1440]) {
      it(`at ${width}px the checked stamp is on the first screen and nothing is wider than the screen`, async () => {
        // The page the HTML golden holds, so the PNG is a screenshot of the checked-in page.
        const { html } = await draw();
        const file = join(dir, `both-sides-${width}.html`);
        writeFileSync(file, html);
        const tab = await browser.newPage({
          viewport: { width, height: VIEW_HEIGHT },
        });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(pathToFileURL(file).href);
          await tab.evaluate("document.fonts.ready.then(() => true)");
          const first = await tab.evaluate(() => {
            const n = document.querySelector(
              ".cv-rcpt-circles .cv-rcpt-circle",
            );
            const r = n?.getBoundingClientRect();
            return {
              top: r?.top ?? -1,
              bottom: r?.bottom ?? -1,
              scrollWidth: document.documentElement.scrollWidth,
              innerWidth: window.innerWidth,
            };
          });
          expect(first.top).toBeGreaterThanOrEqual(0);
          expect(first.bottom).toBeLessThanOrEqual(VIEW_HEIGHT);
          expect(first.scrollWidth).toBeLessThanOrEqual(first.innerWidth);
          const shot = await tab.screenshot();
          const path = join(GOLDENS, `both-sides-checked-${width}.png`);
          if (UPDATE) writeFileSync(path, shot);
          expect(
            existsSync(path),
            `golden ${path} is not committed; run 'npm run goldens:pages' in ts/`,
          ).toBe(true);
          expect(readFileSync(path).readUInt32BE(16)).toBe(width);
        } finally {
          await tab.close();
        }
      }, 60000);
    }

    // An opened step's boxes and record line (#986): on the ruling step, whose tint is the step's own background, and on the
    // agreement step, an ordinary one, the Sealed words and Record boxes end 0.75rem (12 px) before the step's right edge, and so does the ruling step's
    // chevron (its tint reaches 12 px past where every other row ends); an ordinary step's chevron ends at its right edge (#1488 V5).
    // The record line is one line at a desktop width; at a phone's it wraps, and every "·" keeps words on both sides of it on
    // its own line, so none stands alone or starts or ends a line. Lines are read from the text's own fragments.
    for (const width of [393, 1440]) {
      it(`at ${width}px an opened step's boxes end 12 px before its right edge and the record line holds together`, async () => {
        const { html } = await draw();
        const file = join(dir, `steps-${width}.html`);
        writeFileSync(file, html);
        const tab = await browser.newPage({
          viewport: { width, height: VIEW_HEIGHT },
        });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(pathToFileURL(file).href);
          await tab.evaluate("document.fonts.ready.then(() => true)");
          const seen = await tab.evaluate(() => {
            type Rect = {
              top: number;
              bottom: number;
              left: number;
              right: number;
            };
            const rects = (node: Node, from?: number, to?: number): Rect[] => {
              const r = document.createRange();
              if (from === undefined) r.selectNodeContents(node);
              else {
                r.setStart(node, from);
                r.setEnd(node, to!);
              }
              return [...r.getClientRects()].filter((q) => q.width > 0);
            };
            const textNodes = (el: Element): Text[] => {
              const out: Text[] = [];
              const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
              for (let n = walk.nextNode(); n !== null; n = walk.nextNode())
                if ((n.textContent ?? "").trim() !== "") out.push(n as Text);
              return out;
            };
            // Fragments that overlap vertically by more than half the shorter one share a line.
            const sameLine = (a: Rect, b: Rect): boolean =>
              Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) >
              Math.min(a.bottom - a.top, b.bottom - b.top) / 2;
            const lines = (frags: Rect[]): Rect[][] => {
              const out: Rect[][] = [];
              for (const f of frags) {
                const line = out.find((l) => sameLine(l[0]!, f));
                if (line) line.push(f);
                else out.push([f]);
              }
              return out;
            };
            const step = (sel: string) => {
              const li = document.querySelector<HTMLElement>(sel)!;
              for (let e: Element | null = li; e !== null; e = e.parentElement)
                if (e instanceof HTMLDetailsElement) e.open = true;
              li.querySelector<HTMLDetailsElement>(":scope > details")!.open =
                true;
              const right = li.getBoundingClientRect().right;
              const drawer = li.querySelector(".cv-rcpt-step__drawer")!;
              const sealed = [...drawer.querySelectorAll(".cv-rcpt-sealed")];
              const records = [
                ...drawer.querySelectorAll<HTMLElement>(".cv-rcpt-record"),
              ];
              const record = records[0];
              const frags = record
                ? textNodes(record).flatMap((n) => rects(n))
                : [];
              const seps = record
                ? // The separator inside the "full words" pill is hidden: the pill is its own box (#826), so no "·" ever starts a line before it.
                  [...record.querySelectorAll('[data-key="deal.sep.dot"]')]
                    .filter((s) => s.getClientRects().length > 0)
                    .map((s) => {
                      const t = textNodes(s)[0]!;
                      const i = t.data.indexOf("\u00b7");
                      const dot = rects(t, i, i + 1)[0]!;
                      const others = textNodes(record)
                        .filter((n) => !s.contains(n))
                        .flatMap((n) => rects(n))
                        .filter((f) => sameLine(f, dot));
                      return {
                        left: others.some((f) => f.right <= dot.left + 0.5),
                        right: others.some((f) => f.left >= dot.right - 0.5),
                      };
                    })
                : [];
              // The summary row: its time's right edge, and its last grid track's, where the chevron sits (column 4 at a
              // desktop width, 3 at a phone's), from the resolved track sizes.
              const summary = li.querySelector<HTMLElement>(
                ":scope > details > summary",
              )!;
              const cs = getComputedStyle(summary);
              const tracks = cs.gridTemplateColumns
                .split(" ")
                .map((t) => parseFloat(t));
              const chevronRight =
                summary.getBoundingClientRect().left +
                parseFloat(cs.paddingLeft) +
                tracks.reduce((a, b) => a + b, 0) +
                parseFloat(cs.columnGap) * (tracks.length - 1);
              const time = summary.querySelector(".cv-rcpt-step__time");
              // #826: a sealed-words field is two columns (its name beside its value), and the "full words" label is its own pill.
              const field = drawer.querySelector(".cv-rcpt-field");
              const dt = field?.querySelector("dt")?.getBoundingClientRect();
              const dd = field?.querySelector("dd")?.getBoundingClientRect();
              const pill = record?.querySelector<HTMLElement>(
                ".cv-rcpt-record__pill",
              );
              return {
                fieldColumns:
                  dt === undefined || dd === undefined
                    ? null
                    : {
                        beside: dd.left >= dt.right - 0.5,
                        top: Math.abs(dd.top - dt.top) < 12,
                      },
                pill:
                  pill === null || pill === undefined
                    ? null
                    : {
                        display: getComputedStyle(pill).display,
                        words: pill.getAttribute("data-record-words"),
                        dotShown: [
                          ...pill.querySelectorAll('[data-key="deal.sep.dot"]'),
                        ].some((e) => e.getClientRects().length > 0),
                      },
                chevron: getComputedStyle(summary, "::after").content,
                summary: {
                  chevron: right - chevronRight,
                  time:
                    time === null
                      ? null
                      : right - time.getBoundingClientRect().right,
                },
                tint: getComputedStyle(li).backgroundColor,
                sealed: sealed.map(
                  (b) => right - b.getBoundingClientRect().right,
                ),
                records: records.map(
                  (b) => right - b.getBoundingClientRect().right,
                ),
                lines: lines(frags).length,
                overflow: record ? record.scrollWidth - record.clientWidth : 0,
                seps,
              };
            };
            return {
              ruling: step('.cv-rcpt-step[data-step-kind="ruling"]'),
              agree: step('.cv-rcpt-step[data-step-kind="agree"]'),
              // #1488 V5: where each kind of row's content, and so its chevron, ends.
              edges: Object.fromEntries(
                [
                  [
                    "step",
                    '.cv-rcpt-step[data-step-kind="agree"] > details > summary',
                  ],
                  [
                    "ruling",
                    '.cv-rcpt-step[data-step-kind="ruling"] > details > summary',
                  ],
                  ["check", ".cv-rcpt-proof__summary"],
                  ["next", ".cv-rcpt-more-row__summary"],
                ].map(([k, q]) => {
                  const e = document.querySelector<HTMLElement>(q!);
                  return [
                    k,
                    e === null
                      ? null
                      : e.getBoundingClientRect().right -
                        parseFloat(getComputedStyle(e).paddingRight),
                  ];
                }),
              ) as Record<string, number | null>,
              rem: parseFloat(
                getComputedStyle(document.documentElement).fontSize,
              ),
            };
          });
          // The steps sit in two lanes (actionstate#4599), so a step's edge is its lane's, not the page's: the rows outside
          // the lanes (the check and the next step) share one edge, and no step reaches past it.
          for (const [k, v] of Object.entries(seen.edges)) {
            expect(v, `a ${k} row is drawn`).not.toBeNull();
          }
          expect(
            Math.abs(seen.edges.check! - seen.edges.next!),
            "the check row's chevron edge vs the next row's",
          ).toBeLessThanOrEqual(1);
          for (const k of ["step", "ruling"]) {
            expect(
              seen.edges[k]!,
              `a ${k} row stays inside the rows' edge`,
            ).toBeLessThanOrEqual(seen.edges.check! + 1);
          }
          const inset = 0.75 * seen.rem;
          expect(inset).toBe(12);
          // The ruling step paints its own tint, so its right edge is the tint's.
          expect(seen.ruling.tint).not.toBe("rgba(0, 0, 0, 0)");
          for (const [name, got] of [
            ["ruling", seen.ruling],
            ["agree", seen.agree],
          ] as const) {
            expect(got.sealed.length, `${name}: one Sealed words box`).toBe(1);
            expect(got.records.length, `${name}: one Record box`).toBe(1);
            expect(
              got.chevron,
              `${name}: the summary draws its chevron`,
            ).not.toBe("none");
            expect(
              Math.abs(got.summary.chevron - (name === "ruling" ? inset : 0)),
              // #1488 V5: a step's chevron ends where the Checks and Next rows' do; only the ruling step's tint reaches 12 px past it.
              `${name}: the summary's chevron ends ${got.summary.chevron}px before the step's right edge`,
            ).toBeLessThanOrEqual(1);
            expect(
              got.summary.time,
              `${name}: the summary shows its time`,
            ).not.toBeNull();
            expect(
              got.summary.time!,
              `${name}: the summary's time ends ${got.summary.time}px before the step's right edge`,
            ).toBeGreaterThanOrEqual((name === "ruling" ? inset : 0) - 1);
            for (const gap of [...got.sealed, ...got.records])
              expect(
                Math.abs(gap - inset),
                `${name}: a box ends ${gap}px before the step's right edge`,
              ).toBeLessThanOrEqual(1);
            expect(
              got.fieldColumns,
              `${name}: a sealed-words field has its name beside its value`,
            ).toEqual({ beside: true, top: true });
            expect(
              got.pill,
              `${name}: the record line ends in its own pill`,
            ).toEqual({
              display: "inline-block",
              words: "here",
              dotShown: false,
            });
            expect(
              got.overflow,
              `${name}: the record line overflows its box`,
            ).toBeLessThanOrEqual(0);
            expect(
              got.seps.length,
              `${name}: the record line has its separators`,
            ).toBeGreaterThan(0);
            for (const s of got.seps)
              expect(
                s,
                `${name}: a "·" with no words beside it on its line`,
              ).toEqual({ left: true, right: true });
            // The deal receipt is one narrow card at every width (#814), so a record line wraps on a desktop too: it is one wrapping row
            // (#826): two lines of text in the card at a desktop width, three at a phone's.
            expect(
              got.lines,
              `${name}: the record line stays within its wrapped lines`,
            ).toBeLessThanOrEqual(width === 393 ? 3 : 2);
          }
          // The ruling's record line is too long for one line in the card, so the wrap above is really exercised.
          expect(seen.ruling.lines).toBeGreaterThan(1);
        } finally {
          await tab.close();
        }
      }, 60000);
    }

    // The other side's half as a page of its own (#708): the link's target fills the screen, holds the half's agreement and
    // its checks, and is nowhere wider than the screen, at a phone's and a desktop's width.
    for (const width of [393, 1280]) {
      it(`at ${width}px the other side's half opens as its own page`, async () => {
        const { html } = await draw();
        const id = /<section[^>]* id="(cv-half-[A-Za-z0-9_-]+)"/u.exec(
          html,
        )?.[1];
        expect(id, "the golden page carries the half's page").toBeDefined();
        const file = join(dir, `half-${width}.html`);
        writeFileSync(file, html);
        const tab = await browser.newPage({
          viewport: { width, height: VIEW_HEIGHT },
        });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(`${pathToFileURL(file).href}#${id}`);
          await tab.evaluate("document.fonts.ready.then(() => true)");
          const seen = await tab.evaluate((target) => {
            const page = document.getElementById(target)!;
            const r = page.getBoundingClientRect();
            return {
              display: getComputedStyle(page).display,
              width: r.width,
              checks: page.querySelectorAll(".cv-rcpt-halfcheck").length,
              scrollWidth: document.documentElement.scrollWidth,
              innerWidth: window.innerWidth,
            };
          }, id!);
          expect(seen.display).toBe("block");
          expect(seen.width).toBeGreaterThanOrEqual(width - 1);
          expect(seen.checks).toBe(3);
          expect(seen.scrollWidth).toBeLessThanOrEqual(seen.innerWidth);
          // Not the target: hidden, so the receipt reads as before.
          await tab.goto(pathToFileURL(file).href);
          expect(
            await tab.evaluate(
              (target) =>
                getComputedStyle(document.getElementById(target)!).display,
              id!,
            ),
          ).toBe("none");
          await tab.goto(`${pathToFileURL(file).href}#${id}`);
          const shot = await tab.screenshot();
          const path = join(GOLDENS, `both-sides-half-${width}.png`);
          if (UPDATE) writeFileSync(path, shot);
          expect(
            existsSync(path),
            `golden ${path} is not committed; run 'npm run goldens:pages' in ts/`,
          ).toBe(true);
          expect(readFileSync(path).readUInt32BE(16)).toBe(width);
        } finally {
          await tab.close();
        }
      }, 60000);
    }
  },
);
