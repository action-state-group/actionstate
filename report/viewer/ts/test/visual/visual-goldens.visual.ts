// SPDX-License-Identifier: Apache-2.0
/**
 * The pixel goldens of the page kinds the viewer ships
 * (capsule-viewer#879, docs/visual-goldens.md): the five receipts, the owner
 * History page and a History card, the EU AI Act report, the Outcomes report,
 * a quickstart airline case-set week and the quickstart EU AI Act case-set
 * week (helpers/visual-pages.ts), each at
 * 393 and 1280 px and a report at 1440 px too (#942), dark where the page
 * really has a dark scheme. Each full-page screenshot is compared with
 * its golden in test/goldens/visual/ pixel by pixel; a size change or more
 * than MAX_DIFFERING pixels differing by more than CHANNEL_DELTA fails, and
 * the fresh image and a diff image are written to test/visual/out/ under
 * `<id>-<width>-<scheme>`, which the failure names and CI uploads.
 *
 * It runs only in the pinned render environment (ci/visual/env, through
 * ci/visual/run.sh): the same image, architecture, Chromium build and fonts
 * locally and in CI, the clock, zone, locale and Math.random fixed inside the
 * page. Outside it the suite fails rather than skip. `UPDATE_GOLDENS=1
 * ci/visual/run.sh` is the only way to rewrite a golden.
 */
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import {
  chromium,
  type Browser,
  type BrowserContext,
  type Page,
} from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { compareImages, decodePng } from "../../../js-tests/pngPixels.js";
import { launchChromium } from "../helpers/hang-ceiling.js";
import {
  gapMin,
  gapViolations,
  measureGaps,
  type GapPair,
} from "../helpers/layout-checks.js";
import { stallGuard } from "../helpers/stall-guard.js";
import {
  visualPages,
  type Scheme,
  type VisualPage,
  type Width,
} from "../helpers/visual-pages.js";

/**
 * The fonts a page may draw with in the pinned environment: the Liberation
 * faces fonts.conf sends every stack to, FreeSerif for the symbols they lack
 * (✓, ⚑) and Noto Color Emoji. Any other face means a glyph fell back
 * somewhere fonts.conf does not decide.
 */
const FONTS = new Set([
  "Liberation Sans",
  "Liberation Serif",
  "Liberation Mono",
  "FreeSerif",
  "Noto Color Emoji",
]);

/**
 * The Chromium build playwright-core pins, as its headless shell: Playwright
 * draws headless pages with that binary, which needs about half the memory of
 * the full browser (a 2 GB Docker VM ran out with the full one). It sits
 * beside the full build Playwright reports, under the same revision.
 */
function headlessShell(): string {
  const full = chromium.executablePath();
  const build = basename(dirname(dirname(full)));
  const revision = /^chromium-(\d+)$/u.exec(build)?.[1];
  if (revision === undefined)
    throw new Error(`unexpected Chromium path ${full}`);
  return join(
    dirname(dirname(dirname(full))),
    `chromium_headless_shell-${revision}`,
    "chrome-headless-shell-linux-arm64",
    "chrome-headless-shell",
  );
}

const ROOT = resolve(process.cwd(), "..");
const GOLDENS = join(process.cwd(), "test", "goldens", "visual");
const OUT = join(process.cwd(), "test", "visual", "out");
const UPDATE = process.env["UPDATE_GOLDENS"] === "1";

/**
 * The tolerance (docs/visual-goldens.md, Tolerance). Redrawn in the same
 * image, a few antialiased pixels at rounded card corners come out up to 2
 * levels apart between runs (measured: at most 40 pixels, largest channel
 * difference 2, over 5 local runs of all 32). A pixel counts as changed only
 * when a channel moves by more than twice that; no changed pixel may remain.
 * A 1 CSS px move changes edges by far more (the self-tests below).
 */
export const CHANNEL_DELTA = 4;
export const MAX_DIFFERING = 0;

/** The page's clock: the runtime stamps "checked at" with `new Date()` (evidence-graph-view.ts). */
const NOW = new Date("2026-11-27T12:00:00Z");
const ZONE = "America/Chicago";
const VIEW_HEIGHT = 900;
/** The pages whose first screen is a golden, and its widths and schemes (#2434). */
const FIRST_SCREEN = [
  "report-airline-week-case-set",
  "report-eu-week",
] as const;
const FIRST_SCREEN_WIDTHS = [393, 1280] as const;
const FIRST_SCREEN_SCHEMES = ["light", "dark"] as const;

/**
 * One case's ceiling (helpers/stall-guard.ts, capsule-viewer#1118). A case
 * takes seconds; this is far past what a loaded machine needs.
 */
const CASE_CEILING_MS = 2 * 60_000;

const IMAGE = /^VISUAL_IMAGE=(\S+)$/mu.exec(
  readFileSync(join(ROOT, "ci", "visual", "env"), "utf8"),
)?.[1];

const name = (id: string, width: number, scheme: Scheme): string =>
  `${id}-${width}-${scheme}`;

/** The verdict on one screenshot against its golden. */
export function judge(
  key: string,
  golden: Buffer,
  actual: Buffer,
): { ok: boolean; sameSize: boolean; message: string; diff: () => Buffer } {
  const c = compareImages(golden, actual, { channelDelta: CHANNEL_DELTA });
  // The measurement the tolerance rests on (docs/visual-goldens.md,
  // Tolerance): every comparison prints how far the image is from its golden
  // with no tolerance at all, so a CI log shows the two ends' real distance.
  console.log(
    `visual-measure ${key}: ${c.sameSize ? "same size" : "size differs"}, ${c.differingAtAll} pixels differ at all, largest channel difference ${c.maxDelta}`,
  );
  const pixels = `${c.differing} of the ${c.total} pixels they share differ by more than ${CHANNEL_DELTA} (largest channel difference ${c.maxDelta}; at most ${MAX_DIFFERING} may)`;
  if (!c.sameSize)
    return {
      ok: false,
      sameSize: false,
      diff: () => c.diff,
      message: `${key}: the page is ${c.actual.width}x${c.actual.height} px, its golden ${c.expected.width}x${c.expected.height} px; ${pixels}`,
    };
  return {
    ok: c.differing <= MAX_DIFFERING,
    sameSize: true,
    diff: () => c.diff,
    message: `${key}: ${pixels}`,
  };
}

/** Compare, and on a failure write the fresh and diff images and name them. */
function check(key: string, actual: Buffer): void {
  const golden = join(GOLDENS, `${key}.png`);
  if (UPDATE) writeFileSync(golden, actual);
  expect(
    existsSync(golden),
    `golden ${golden} is not committed; run UPDATE_GOLDENS=1 ci/visual/run.sh`,
  ).toBe(true);
  const verdict = judge(key, readFileSync(golden), actual);
  if (!verdict.ok) {
    mkdirSync(OUT, { recursive: true });
    const fresh = join(OUT, `${key}.actual.png`);
    const diff = join(OUT, `${key}.diff.png`);
    writeFileSync(fresh, actual);
    writeFileSync(diff, verdict.diff());
    expect.fail(
      `${verdict.message}; fresh image ${fresh}, diff image ${diff} (differing pixels red, area only one image covers magenta). If the change is meant, redraw with UPDATE_GOLDENS=1 ci/visual/run.sh and name the golden in the PR body for design review.`,
    );
  }
}

/** Runs in the page: a seeded Math.random, so nothing a page draws can vary by chance. */
function seedRandom(): void {
  let s = 0x2545f491;
  Math.random = () => {
    s ^= s << 13;
    s ^= s >>> 17;
    s ^= s << 5;
    return (s >>> 0) / 4294967296;
  };
}

/** Runs in the page: how the page's scheme reads back. */
function schemeOf(probe: "receipt" | "history"): string {
  if (probe === "receipt") {
    const root = document.querySelector("[data-receipt-module]");
    return root === null ? "no receipt" : getComputedStyle(root).color;
  }
  const root = document.querySelector(".cv-history");
  return root === null
    ? "no History root"
    : `${getComputedStyle(root).colorScheme} ${getComputedStyle(root).backgroundColor}`;
}

/** What each probe reads in each scheme (kit-dark.css and history-view-tokens' values). */
const SCHEME_READS: Record<"receipt" | "history", Record<Scheme, string>> = {
  receipt: { light: "rgb(32, 39, 46)", dark: "rgb(238, 241, 243)" },
  history: {
    light: "normal rgb(250, 249, 246)",
    dark: "dark rgb(32, 39, 46)",
  },
};

/** A change made to a drawn page through the CSSOM (the page's CSP refuses a new <style>), then read back. */
export interface Mutation {
  readonly selector: string;
  readonly property: string;
  readonly value: string;
}

describe("the pixel goldens of the page kinds, and the block-gap guard (#879, #1078)", () => {
  let browser: Browser;
  let dir: string;
  const pages = visualPages();
  const guard = stallGuard(CASE_CEILING_MS);

  /** A case that drives the browser: bounded, and a stall names it and its step. */
  const drive = (title: string, body: () => Promise<void>): void => {
    it(title, async ({ task }) => guard.run(task.name, body));
  };
  /** A case's cleanup is its last step; after a stall `at` throws and nothing is closed. */
  const closeContext = async (context: BrowserContext): Promise<void> => {
    guard.at("context close");
    await context.close();
  };

  beforeAll(async () => {
    // Never a skip: outside the pinned environment this is a failure that says how to run it.
    expect(
      process.env["CV_VISUAL_ENV"],
      "the pixel goldens run only in the pinned render environment: ci/visual/run.sh (docs/visual-goldens.md)",
    ).toBe(IMAGE);
    const executablePath = headlessShell();
    expect(
      existsSync(executablePath),
      `the Chromium build playwright-core pins is not at ${executablePath}; ci/visual/run.sh installs it`,
    ).toBe(true);
    browser = await launchChromium({
      executablePath,
      args: [
        "--use-mock-keychain",
        "--password-store=basic",
        "--force-color-profile=srgb",
        "--font-render-hinting=none",
        "--disable-gpu",
        "--disable-lcd-text",
        "--hide-scrollbars",
        // One raster thread: with several, the antialiased edge of a rounded
        // card corner came out 1 to 2 levels apart between runs.
        "--num-raster-threads=1",
      ],
    });
    dir = mkdtempSync(join(tmpdir(), "cv-879-"));
    rmSync(OUT, { recursive: true, force: true });
  });
  afterAll(async () => {
    if (browser) await guard.close("browser teardown", () => browser.close());
    if (dir) rmSync(dir, { recursive: true, force: true });
  });

  /** One page, drawn and settled: its module there, its scheme read back, only the pinned fonts used. */
  async function open(
    page: VisualPage,
    width: Width,
    scheme: Scheme,
    mutation?: Mutation,
  ): Promise<Page> {
    const file = join(dir, `${name(page.id, width, scheme)}.html`);
    writeFileSync(file, await page.html(scheme));
    guard.at("new context");
    const context = await browser.newContext({
      viewport: { width, height: VIEW_HEIGHT },
      deviceScaleFactor: 1,
      colorScheme: scheme,
      reducedMotion: "reduce",
      timezoneId: ZONE,
      locale: "en-US",
      offline: true,
    });
    try {
      guard.at("new page");
      const tab = await context.newPage();
      const said: string[] = [];
      tab.on("pageerror", (e) => said.push(`page error: ${e.message}`));
      tab.on("console", (m) => said.push(`console ${m.type()}: ${m.text()}`));
      guard.at("load");
      await tab.clock.setFixedTime(NOW);
      await tab.addInitScript(seedRandom);
      await tab.goto(pathToFileURL(file).href);
      await tab.evaluate(
        "Promise.resolve(window.__drawn).then(() => document.fonts.ready).then(() => true)",
      );
      guard.at("wait for drawing");
      // The module draws after the page's checks; its element must be on the page and visible.
      const seen = await tab
        .locator(page.region)
        .filter({ visible: true })
        .first()
        .waitFor({ state: "visible", timeout: 60_000 })
        .then(
          () => "",
          async () =>
            `${await tab.evaluate(
              (r) =>
                [...document.querySelectorAll(r)]
                  .map(
                    (e) =>
                      `${e.tagName} ${JSON.stringify(e.getBoundingClientRect())}`,
                  )
                  .join("; ") ||
                `no element; regions: ${[...document.querySelectorAll("[data-region]")].map((e) => `${e.getAttribute("data-region")}:${e.children.length}:${e.textContent?.slice(0, 60)}`).join(" | ")}; visibility ${document.visibilityState}; app ${document.getElementById("app")?.innerHTML.length}`,
              page.region,
            )}; ${said.join("; ")}`,
        );
      expect(seen, `${page.id}: ${page.region} drew, visible`).toBe("");
      if (page.view !== undefined) {
        // The view the golden shows, picked as a reader does (capsule-viewer#801).
        await tab
          .locator(
            `[data-viewset] [data-view-pick] label:has(input[value="${page.view}"])`,
          )
          .click();
        await tab.evaluate(() => document.fonts.ready.then(() => true));
      }
      for (const ready of page.ready ?? [])
        expect(
          await tab
            .locator(ready)
            .filter({ visible: true })
            .first()
            .waitFor({ state: "visible", timeout: 60_000 })
            .then(
              () => "",
              () => `${ready} is not drawn`,
            ),
          `${page.id}: ${ready} drew, visible`,
        ).toBe("");
      guard.at("scheme and mutation");
      if (page.probe !== "none")
        expect(
          await tab.evaluate(schemeOf, page.probe),
          `${page.id} in ${scheme}: the page's scheme switched`,
        ).toBe(SCHEME_READS[page.probe][scheme]);
      if (mutation !== undefined) {
        const read = await tab.evaluate((m) => {
          const e = document.querySelector<HTMLElement>(m.selector);
          if (e === null) return null;
          e.style.setProperty(m.property, m.value);
          return getComputedStyle(e).getPropertyValue(m.property);
        }, mutation);
        expect(
          read,
          `the mutation ${JSON.stringify(mutation)} applied`,
        ).not.toBeNull();
      }
      guard.at("fonts (CDP)");
      const unpinned = await fontsUsed(tab);
      expect(
        unpinned,
        `${page.id}: every glyph is drawn with a font fonts.conf pins`,
      ).toEqual([]);
      guard.at("two animation frames");
      await tab.evaluate(
        "new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))",
      );
      return tab;
    } catch (err) {
      await closeContext(context);
      throw err;
    }
  }

  /** The faces Chromium really drew each text element with, outside the pinned set. */
  async function fontsUsed(tab: Page): Promise<string[]> {
    const cdp = await tab.context().newCDPSession(tab);
    try {
      await cdp.send("DOM.enable");
      await cdp.send("CSS.enable");
      const { root } = await cdp.send("DOM.getDocument", { depth: -1 });
      const { nodeIds } = await cdp.send("DOM.querySelectorAll", {
        nodeId: root.nodeId,
        selector: "body *",
      });
      const found = new Set<string>();
      for (const nodeId of nodeIds) {
        const { fonts } = await cdp.send("CSS.getPlatformFontsForNode", {
          nodeId,
        });
        for (const f of fonts)
          if (!FONTS.has(f.familyName)) {
            const { node } = await cdp.send("DOM.describeNode", { nodeId });
            const text = await tab.evaluate(
              (i) =>
                document
                  .querySelectorAll("body *")
                  [i]?.textContent?.trim()
                  .slice(0, 40),
              nodeIds.indexOf(nodeId),
            );
            found.add(`${f.familyName} <${node.localName}> "${text}"`);
          }
      }
      return [...found].sort();
    } finally {
      guard.at("CDP detach");
      await cdp.detach();
    }
  }

  /** The block-gap guard's violations for the page as drawn (capsule-viewer#1078). */
  async function gaps(
    tab: Page,
    page: VisualPage,
    width: number,
    scheme: Scheme,
    pairs: readonly GapPair[] = page.gaps,
  ): Promise<string[]> {
    guard.at("measure gaps");
    return gapViolations(
      page.id,
      width,
      scheme,
      gapMin(page),
      await tab.evaluate(measureGaps, pairs),
    );
  }

  async function shot(tab: Page): Promise<Buffer> {
    guard.at("screenshot");
    const image = await tab.screenshot({
      fullPage: true,
      animations: "disabled",
      caret: "hide",
    });
    // A screenshot that returns after its case was given up is not compared.
    guard.at("compare");
    return image;
  }

  it("lists the twenty-one page kinds, each with its fixture, host, module, widths and schemes", () => {
    expect(
      pages.map((p) => [p.id, p.widths.join("+"), p.schemes.join("+")]),
    ).toEqual([
      ["receipt-deal", "393+1280", "light+dark"],
      ["receipt-seller", "393+1280", "light+dark"],
      ["receipt-provider", "393+1280", "light+dark"],
      ["receipt-bilateral", "393+1280", "light+dark"],
      ["receipt-unilateral", "393+1280", "light+dark"],
      ["history-owner", "393+1280", "light+dark"],
      ["history-card", "393+1280", "light+dark"],
      ["history-card-v6", "393+1280", "light+dark"],
      ["report-eu", "393+1280+1440", "light+dark"],
      ["report-generic", "393+1280+1440", "light+dark"],
      ["report-rows", "393+1280+1440", "light+dark"],
      ["report-evaluation-summary", "393+1280+1440", "light+dark"],
      ["report-outcomes", "393+1280+1440", "light+dark"],
      ["report-outcomes-witnessed", "393+1280+1440", "light+dark"],
      ["report-airline-week", "393+1280+1440", "light+dark"],
      ["report-airline-week-case-set", "393+1280+1440", "light+dark"],
      ["report-airline-week-all", "393+1280+1440", "light"],
      ["report-eu-week", "393+1280+1440", "light+dark"],
      ["report-airline-week-notice-first", "393+1280+1440", "light+dark"],
      ["history-card-standalone", "393+1280", "light"],
      ["history-card-standalone-v6", "393+1280", "light"],
    ]);
  });

  it("commits a golden for each page, width and scheme the page has, and no other", () => {
    const want = pages
      .flatMap((p) =>
        p.widths.flatMap((w) =>
          p.schemes.map((s) => `${name(p.id, w, s)}.png`),
        ),
      )
      .concat(
        FIRST_SCREEN.flatMap((id) =>
          FIRST_SCREEN_WIDTHS.flatMap((w) =>
            FIRST_SCREEN_SCHEMES.map(
              (s) => `${name(`first-screen-${id}`, w, s)}.png`,
            ),
          ),
        ),
      )
      .sort();
    if (UPDATE) return;
    expect(readdirSync(GOLDENS).sort()).toEqual(want);
  });

  for (const page of pages)
    for (const width of page.widths)
      for (const scheme of page.schemes)
        drive(
          `${page.id} at ${width} px, ${scheme}, has no touching blocks and matches its golden`,
          async () => {
            const tab = await open(page, width, scheme);
            try {
              // The guard first, so a page with touching blocks says which two before its pixels differ.
              expect(
                await gaps(tab, page, width, scheme),
                `${page.id}: adjacent top-level blocks closer than their scale's minimum (layout-checks.ts, GAP_MIN)`,
              ).toEqual([]);
              check(name(page.id, width, scheme), await shot(tab));
            } finally {
              await closeContext(tab.context());
            }
          },
        );

  // The Outcomes report's first screen (#2434): the evidence-status line is on it at 393 and 1280 px,
  // and the viewport (not the full page) is the golden, so the bar is a real check, not the top of a tall image.
  for (const id of FIRST_SCREEN) {
    const page = pages.find((p) => p.id === id)!;
    for (const width of FIRST_SCREEN_WIDTHS)
      for (const scheme of FIRST_SCREEN_SCHEMES)
        drive(
          `${id} at ${width} px, ${scheme}, shows the evidence-status line on its first screen`,
          async () => {
            const tab = await open(page, width, scheme);
            try {
              await tab.evaluate(() => window.scrollTo(0, 0));
              const bar = await tab.evaluate(() => {
                const el =
                  document.querySelector<HTMLElement>(".cv-status-line");
                if (el === null) return null;
                const r = el.getBoundingClientRect();
                return {
                  top: r.top,
                  bottom: r.bottom,
                  height: window.innerHeight,
                  text: el.textContent ?? "",
                };
              });
              expect(
                bar,
                "the compact evidence-status line is drawn",
              ).not.toBeNull();
              expect(bar!.top).toBeGreaterThanOrEqual(0);
              expect(
                bar!.bottom,
                "the line ends inside the first screen",
              ).toBeLessThanOrEqual(bar!.height);
              expect(bar!.text).toContain("Outside witness");
              guard.at("screenshot");
              const image = await tab.screenshot({
                animations: "disabled",
                caret: "hide",
              });
              guard.at("compare");
              check(name(`first-screen-${id}`, width, scheme), image);
            } finally {
              await closeContext(tab.context());
            }
          },
        );
  }

  describe("the comparison fails on a real change", () => {
    const KEY = name("receipt-deal", 393, "light");
    const deal = (): VisualPage => pages.find((p) => p.id === "receipt-deal")!;
    const golden = (): Buffer => readFileSync(join(GOLDENS, `${KEY}.png`));

    drive("the page drawn again passes", async () => {
      const tab = await open(deal(), 393, "light");
      try {
        const verdict = judge(KEY, golden(), await shot(tab));
        expect(verdict.ok, verdict.message).toBe(true);
      } finally {
        await closeContext(tab.context());
      }
    });

    /** The fresh page, unchanged, with one computed value of an element and its left edge: what a mutation is measured against. */
    const control = async (
      selector: string,
      property: string,
    ): Promise<{ image: Buffer; value: string; left: number }> => {
      const tab = await open(deal(), 393, "light");
      try {
        guard.at("read back");
        const [value, left] = await tab.evaluate(
          ([s, p]) => {
            const e = document.querySelector(s)!;
            return [
              getComputedStyle(e).getPropertyValue(p),
              e.getBoundingClientRect().left,
            ] as const;
          },
          [selector, property] as const,
        );
        return { image: await shot(tab), value, left };
      } finally {
        await closeContext(tab.context());
      }
    };

    // Each mutation is measured against a fresh control drawn in the same
    // run, so a stale golden can neither make it pass nor fail; the control
    // itself matches the golden (the test above).
    drive(
      "the receipt moved right by 1 CSS px fails on its pixels, at the same size",
      async () => {
        const region = '[data-region="L0"]';
        // The region has no transform of its own, so translateX(1px) moves it
        // by exactly 1 px; its left edge is read back to show it moved.
        const before = await control(region, "transform");
        expect(before.value).toBe("none");
        const tab = await open(deal(), 393, "light", {
          selector: region,
          property: "transform",
          value: "translateX(1px)",
        });
        try {
          guard.at("read back");
          const left = await tab.evaluate(
            (s) => document.querySelector(s)!.getBoundingClientRect().left,
            region,
          );
          expect(left - before.left).toBe(1);
          const verdict = judge(KEY, before.image, await shot(tab));
          expect(verdict.sameSize, verdict.message).toBe(true);
          expect(verdict.ok, verdict.message).toBe(false);
        } finally {
          await closeContext(tab.context());
        }
      },
    );

    drive("a page 1 px taller fails as a size change", async () => {
      const closing = '[data-surface="closing"]';
      // 1 px more than the margin the page has now, whatever it is.
      const before = await control(closing, "margin-bottom");
      const now = Number.parseFloat(before.value);
      expect(Number.isFinite(now), before.value).toBe(true);
      const tab = await open(deal(), 393, "light", {
        selector: closing,
        property: "margin-bottom",
        value: `${now + 1}px`,
      });
      try {
        const taller = await shot(tab);
        const height = decodePng(before.image).height;
        expect(decodePng(taller).height).toBe(height + 1);
        const verdict = judge(KEY, before.image, taller);
        expect(verdict.sameSize).toBe(false);
        expect(verdict.ok).toBe(false);
        expect(verdict.message).toContain(`its golden 393x${height} px`);
      } finally {
        await closeContext(tab.context());
      }
    });
  });
  describe("the block-gap guard fails on touching blocks (#1078)", () => {
    const report = (): VisualPage =>
      pages.find((p) => p.id === "report-airline-week-case-set")!;
    const PAIR = { above: ".cv-counts", below: ".cv-strip" } as const;

    drive(
      "the case-set report passes, and with the counts' bottom margin removed fails on exactly that pair",
      async () => {
        const control = await open(report(), 1280, "light");
        try {
          expect(await gaps(control, report(), 1280, "light")).toEqual([]);
        } finally {
          await closeContext(control.context());
        }
        const tab = await open(report(), 1280, "light", {
          selector: ".cv-counts",
          property: "margin-bottom",
          value: "0px",
        });
        try {
          guard.at("read back");
          const [measured] = await tab.evaluate(measureGaps, [PAIR]);
          expect(Math.abs(measured!.gap ?? NaN)).toBeLessThanOrEqual(0.5);
          const violations = await gaps(tab, report(), 1280, "light");
          expect(violations).toHaveLength(1);
          const [one] = violations;
          expect(one).toContain(
            "report-airline-week-case-set at 1280 px, light",
          );
          expect(one).toContain("section.cv-strip");
          expect(one).toContain("section.cv-counts");
          expect(one).toContain("under the 24 px minimum");
        } finally {
          await closeContext(tab.context());
        }
      },
    );

    drive(
      "on a phone a tile's number touching its caption fails, read back as zero side by side",
      async () => {
        const tab = await open(report(), 393, "light", {
          selector: ".cv-strip .agg-bucket.met",
          property: "column-gap",
          value: "0px",
        });
        try {
          const xPair: GapPair = {
            above: ".cv-strip .agg-bucket.met b",
            below: ".cv-strip .agg-bucket.met .agg-cap",
            scale: "group",
            axis: "x",
          };
          guard.at("read back");
          const measures = await tab.evaluate(measureGaps, [xPair]);
          expect(Math.abs(measures[0]!.gap ?? NaN)).toBeLessThanOrEqual(0.5);
          const violations = await gaps(tab, report(), 393, "light");
          expect(violations).toHaveLength(1);
          expect(violations[0]).toContain("side by side");
          expect(violations[0]).toContain("under the 12 px minimum");
        } finally {
          await closeContext(tab.context());
        }
      },
    );

    drive(
      "an oversized gap fails too: 130 px of padding under the report's last line is read back and rejected",
      async () => {
        const tab = await open(report(), 1280, "light", {
          selector: "#app",
          property: "padding-bottom",
          value: "130px",
        });
        try {
          const violations = await gaps(tab, report(), 1280, "light");
          expect(violations.length).toBeGreaterThanOrEqual(1);
          expect(violations.join("\n")).toContain("px maximum");
          expect(violations.join("\n")).toContain("div[data-region=L2]");
          expect(violations.join("\n")).toContain("aac-banner");
        } finally {
          await closeContext(tab.context());
        }
      },
    );

    drive(
      "too much space under the notice at the page's end fails: 400 px of bottom margin is read back and rejected",
      async () => {
        const tab = await open(report(), 1280, "light", {
          selector: ".aac-banner[data-case-set]",
          property: "margin-bottom",
          value: "400px",
        });
        try {
          const violations = await gaps(tab, report(), 1280, "light");
          expect(violations.join("\n")).toContain("px maximum");
          expect(violations.join("\n")).toContain("aac-banner");
        } finally {
          await closeContext(tab.context());
        }
      },
    );

    drive(
      "a listed block that is not on the page fails, so a renamed block cannot slip past",
      async () => {
        const tab = await open(report(), 1280, "light");
        try {
          const violations = await gaps(tab, report(), 1280, "light", [
            { above: ".cv-strip", below: ".cv-counts-renamed" },
          ]);
          expect(violations).toHaveLength(1);
          expect(violations[0]).toContain(
            "the listed block .cv-counts-renamed is not on the page or not visible",
          );
        } finally {
          await closeContext(tab.context());
        }
      },
    );
  });
});
