// SPDX-License-Identifier: BSD-3-Clause
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { build } from "esbuild";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// A not_met row's link on the first screen, in a real browser (#769): the
// bodies of the cards are built lazily (an observer or a toggle), so the click
// has to build and open the card the claim is in and land on the claim.

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "the first screen's claim links",
  () => {
    let browser: Browser;
    let page: Page;
    let runtime: string;

    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      page = await browser.newPage({ viewport: { width: 393, height: 852 } });
      runtime = (
        await build({
          entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
          bundle: true,
          format: "iife",
          globalName: "EvidenceGraph",
          footer: {
            js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
          },
          write: false,
        })
      ).outputFiles[0]!.text;
    });
    afterAll(async () => {
      await browser?.close();
    });

    for (const file of ["outcome-report-bundle.json", "compliance-bundle.json"])
      it(`${file}: a click builds and opens the row's first claim's card and focuses the claim`, async () => {
        const { bundle } = await sealEvidenceBundle(
          JSON.parse(
            readFileSync(
              resolve(process.cwd(), "test", "testdata", file),
              "utf8",
            ),
          ),
        );
        await page.setContent(
          '<!doctype html><html><body style="margin:0"><main id="app"></main></body></html>',
        );
        await page.addScriptTag({ content: runtime });
        await page.evaluate(async (b) => {
          await (
            globalThis as unknown as {
              renderEvidenceGraph: (
                bundle: unknown,
                root: HTMLElement,
              ) => Promise<void>;
            }
          ).renderEvidenceGraph(b, document.getElementById("app")!);
        }, bundle);
        // The last row's link: the card its first claim is in is far from
        // the viewport.
        const result = await page.evaluate(async () => {
          const links = [
            ...document.querySelectorAll<HTMLAnchorElement>(
              "[data-core-counts] [data-failed-rows] > li > a",
            ),
          ];
          const link = links[links.length - 1]!;
          const row = document.querySelector<HTMLElement>(
            link.getAttribute("href")!,
          )!;
          const first = (
            JSON.parse(row.dataset.notMetClaims ?? "[]") as { id: string }[]
          )[0]!.id;
          const before = document.querySelector(`[data-claim-ref="${first}"]`);
          link.click();
          await new Promise((done) => setTimeout(done, 300));
          const drawn = document.querySelector<HTMLElement>(
            `[data-claim-ref="${first}"]`,
          );
          const closed: string[] = [];
          for (
            let at = drawn?.parentElement ?? null;
            at !== null;
            at = at.parentElement
          )
            if (at.localName === "details" && !(at as HTMLDetailsElement).open)
              closed.push(at.className);
          const box = drawn?.getBoundingClientRect();
          return {
            links: links.length,
            builtBefore: before !== null,
            drawn: drawn !== null,
            focused: drawn !== null && document.activeElement === drawn,
            closed,
            visible: box !== undefined && box.height > 0,
          };
        });
        expect(result.links).toBeGreaterThan(0);
        expect(result.drawn).toBe(true);
        expect(result.focused).toBe(true);
        expect(result.closed).toEqual([]);
        expect(result.visible).toBe(true);
      });
  },
);
