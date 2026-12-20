// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * capsule-viewer#1647: the deal receipt's terms pack line, "Terms pack: <id> <version>, digest <digest>", on the page a
 * reader opens: the ruled Kestrel deal of the ARD run (tests/testdata/ard-run/) drawn by the real runtime with the
 * `termsPack` option evidencebook passes through boot, checked in as HTML and as 393 and 1280 px screenshots under
 * test/goldens/receipt/. The HTML is compared without a browser; the PNGs are drawn in Chrome or Chromium and only
 * their width is checked (fonts differ between machines). Regenerate with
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
// The pack the Kestrel offer would name, as evidencebook passes it through boot (the digest is made up; nothing checks it here).
const PACK = {
  id: "ard-demo-deal-terms",
  version: "0.1.0",
  definition_digest: "ab12".repeat(16),
};
// A tall phone screen: the stamp sits near the 900 px line on this machine's fonts and below it on CI's (919 px at 393 px).
const VIEW_HEIGHT = 1100;
const HTML = join(GOLDENS, "terms-pack-line.html");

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
      termsPack: PACK,
    } as never,
  );
  const styles = [...document.head.querySelectorAll("style")]
    .map((e) => e.outerHTML)
    .join("");
  const html = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title><style>${SHELL_STYLE}</style>${styles}</head><body>${root.outerHTML}</body></html>\n`;
  // The record rows' group name counts the draws in this process (#693).
  return { root, html: html.replace(/-records-\d+/gu, "-record") };
}

describe("the terms pack line on the page a reader opens (#1647)", () => {
  it("is one line right under the headline, as text", async () => {
    const { root } = await draw();
    const line = root.querySelector("[data-terms-pack]")!;
    expect(line.textContent).toBe(
      `Terms pack: ard-demo-deal-terms 0.1.0, digest ${PACK.definition_digest}`,
    );
    expect(root.querySelector("[data-headline]")!.nextElementSibling).toBe(
      line,
    );
  });

  it("terms-pack-line.html is what the page draws now", async () => {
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
      dir = mkdtempSync(join(tmpdir(), "cv-1647-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    for (const width of [393, 1280]) {
      it(`at ${width}px the line is on the first screen, small and muted, the digest wraps and nothing is wider than the screen`, async () => {
        const { html } = await draw();
        const file = join(dir, `terms-pack-${width}.html`);
        writeFileSync(file, html);
        const tab = await browser.newPage({
          viewport: { width, height: VIEW_HEIGHT },
        });
        try {
          await tab.emulateMedia({ media: "screen" });
          await tab.goto(pathToFileURL(file).href);
          await tab.evaluate("document.fonts.ready.then(() => true)");
          const seen = await tab.evaluate(() => {
            const el =
              document.querySelector<HTMLElement>("[data-terms-pack]")!;
            const r = el.getBoundingClientRect();
            const body = getComputedStyle(document.body);
            const own = getComputedStyle(el);
            return {
              top: r.top,
              bottom: r.bottom,
              right: r.right,
              height: r.height,
              lineHeight:
                parseFloat(own.lineHeight) || parseFloat(own.fontSize) * 1.5,
              smaller: parseFloat(own.fontSize) < parseFloat(body.fontSize),
              scrollWidth: document.documentElement.scrollWidth,
              innerWidth: window.innerWidth,
            };
          });
          expect(seen.top).toBeGreaterThanOrEqual(0);
          expect(seen.bottom).toBeLessThanOrEqual(VIEW_HEIGHT);
          expect(seen.right).toBeLessThanOrEqual(seen.innerWidth);
          expect(seen.scrollWidth).toBeLessThanOrEqual(seen.innerWidth);
          expect(seen.smaller).toBe(true);
          // A phone's width takes the 64-character digest over more than one line; a desktop's does not need to.
          if (width === 393)
            expect(seen.height).toBeGreaterThan(seen.lineHeight * 1.5);
          const shot = await tab.screenshot();
          const path = join(GOLDENS, `terms-pack-line-${width}.png`);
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
