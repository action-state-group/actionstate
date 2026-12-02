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
 *   UPDATE_GOLDENS=1 npx vitest run test/receipt-both-sides-goldens.test.ts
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
  return { root, html };
}

describe("Both sides signed drawn checked, as the v14 mock has it (#701)", () => {
  it("the first screen's stamps are: Both sides signed ✓, Witnessed ✓ (capsulectl checked it on your own book), Countersigned empty", async () => {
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
      ["Countersigned", "not_checked"],
    ]);
  });

  it("both-sides-checked.html is what the page draws now", async () => {
    const { html } = await draw();
    if (UPDATE) writeFileSync(HTML, html);
    expect(
      existsSync(HTML),
      `golden ${HTML} is not committed; run with UPDATE_GOLDENS=1`,
    ).toBe(true);
    expect(
      readFileSync(HTML, "utf8") === html,
      `golden ${HTML} differs from what the page draws now; run with UPDATE_GOLDENS=1`,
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

it.runIf(UPDATE)(
  "UPDATE_GOLDENS=1 has a Chromium to redraw the PNGs with",
  () => {
    expect(
      executablePath,
      "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs",
    ).toBeDefined();
  },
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
            `golden ${path} is not committed; run with UPDATE_GOLDENS=1`,
          ).toBe(true);
          expect(readFileSync(path).readUInt32BE(16)).toBe(width);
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
            `golden ${path} is not committed; run with UPDATE_GOLDENS=1`,
          ).toBe(true);
          expect(readFileSync(path).readUInt32BE(16)).toBe(width);
        } finally {
          await tab.close();
        }
      }, 60000);
    }
  },
);
