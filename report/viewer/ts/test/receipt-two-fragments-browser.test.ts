// SPDX-License-Identifier: Apache-2.0
// Two embedded deal receipts on one host page, each with its own copy of the
// runtime (capsule-viewer#1173): a record fold group never spans them.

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
import { emitEmbeddedHtml } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { coreRuntime, receiptModule } from "./helpers/one-viewer-pages.js";

// The ARD run's ruled deal: several records.
const run = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "ard-run", name),
      "utf8",
    ),
  ) as Record<string, unknown>;

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "two embedded deal receipts on one page (#1173)",
  () => {
    let browser: Browser;
    let dir: string;
    let url: string;
    let oneUrl: string;
    let barsUrl: string;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-1173-"));
      const { html } = emitEmbeddedHtml(
        run("kestrel-ruled.bundle.json"),
        await coreRuntime(),
        {
          modules: [receiptModule("deal")],
          renderOptions: JSON.stringify({
            verifierReport: run("kestrel-ruled.verify.json"),
          }),
        },
      );
      const file = join(dir, "two.html");
      writeFileSync(
        file,
        `<!doctype html><meta charset="utf-8"><body>${html}${html}</body>`,
      );
      url = pathToFileURL(file).href;
      // One receipt, so the one clicked took the document's first number.
      const one = join(dir, "one.html");
      writeFileSync(one, `<!doctype html><meta charset="utf-8"><body>${html}`);
      oneUrl = pathToFileURL(one).href;
      // A real copy the deal tool made for the seller: its bar has all three jumps, "Left out" among them.
      const seller = (ext: string): Record<string, unknown> =>
        JSON.parse(
          readFileSync(
            resolve(
              process.cwd(),
              "..",
              "tests",
              "testdata",
              "deal-v1",
              "reader-pages",
              `for-seller.${ext}.json`,
            ),
            "utf8",
          ),
        ) as Record<string, unknown>;
      const forSeller = emitEmbeddedHtml(
        seller("bundle"),
        await coreRuntime(),
        {
          modules: [receiptModule("deal")],
          renderOptions: JSON.stringify({ verifierReport: seller("verify") }),
        },
      ).html;
      const bars = join(dir, "bars.html");
      writeFileSync(
        bars,
        `<!doctype html><meta charset="utf-8"><body>${forSeller}${forSeller}</body>`,
      );
      barsUrl = pathToFileURL(bars).href;
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    // The numbered parts fold under the overview (actionstate#3307); these tests read inside them.
    const unfold = (tab: { evaluate: (fn: () => void) => Promise<unknown> }) =>
      tab.evaluate(() => {
        for (const d of document.querySelectorAll<HTMLDetailsElement>(
          "details.cv-over-group",
        ))
          d.open = true;
      });

    it("keeps one record open in each, independently", async () => {
      const tab = await browser.newPage();
      await tab.goto(url);
      const hosts = tab.locator("[data-aac-embedded]");
      const rows = [0, 1].map((h) =>
        hosts
          .nth(h)
          .locator(
            "[data-technical-details] .td-deal [data-records=coverage] > li > details",
          ),
      );
      for (const h of [0, 1]) {
        await hosts
          .nth(h)
          .locator("[data-technical-details]")
          .waitFor({ state: "attached" });
        await hosts
          .nth(h)
          .locator('[data-level="L2"] > details > summary')
          .click();
      }
      await unfold(tab);
      const open = (h: number, i: number) =>
        rows[h]!.nth(i).evaluate((d) => (d as HTMLDetailsElement).open);
      const click = (h: number, i: number) =>
        rows[h]!.nth(i).locator(":scope > summary").click();
      await click(0, 0);
      await click(1, 0);
      expect([await open(0, 0), await open(1, 0)]).toEqual([true, true]);
      await click(1, 1);
      expect([await open(0, 0), await open(1, 0), await open(1, 1)]).toEqual([
        true,
        false,
        true,
      ]);
      const names = await Promise.all(
        [0, 1].map((h) => rows[h]!.first().getAttribute("name")),
      );
      expect(names[0]).not.toBe(names[1]);
      await tab.close();
    });

    // PR #4633 review, finding 3: each receipt's fixed-bar jumps land inside that receipt, and no id is in the document
    // twice (keepIdsOwn, #1166).
    it("gives each receipt's bar its own targets", async () => {
      const tab = await browser.newPage();
      await tab.goto(barsUrl);
      const hosts = tab.locator("[data-aac-embedded]");
      for (const h of [0, 1])
        await hosts
          .nth(h)
          .locator("[data-receipt-bar] a")
          .first()
          .waitFor({ state: "attached" });
      const landings = await tab.evaluate(() =>
        [...document.querySelectorAll("[data-aac-embedded]")].map((host) =>
          [
            ...host.querySelectorAll<HTMLAnchorElement>("[data-receipt-bar] a"),
          ].map((a) => {
            const target = document.getElementById(
              a.getAttribute("href")!.slice(1),
            );
            return {
              jump: a.dataset.jump,
              inside: target !== null && host.contains(target),
            };
          }),
        ),
      );
      expect(landings).toHaveLength(2);
      for (const jumps of landings) {
        expect(jumps.map((j) => j.jump)).toEqual([
          "receipt-what-happened",
          "receipt-left-out",
          "receipt-check",
        ]);
        for (const j of jumps)
          expect(j, j.jump).toEqual({ ...j, inside: true });
      }
      const ids = await tab.evaluate(() =>
        [...document.querySelectorAll("[id]")].map((n) => n.id),
      );
      const twice = ids.filter((id, i) => ids.indexOf(id) !== i);
      expect(twice).toEqual([]);
      await tab.close();
    });

    it("leaves a record open in a receipt drawn by an earlier runtime", async () => {
      const tab = await browser.newPage();
      await tab.goto(oneUrl);
      const host = tab.locator("[data-aac-embedded]").first();
      await host
        .locator("[data-technical-details]")
        .waitFor({ state: "attached" });
      // What an earlier runtime's first receipt on a page drew.
      await tab.evaluate(() => {
        document.body.insertAdjacentHTML(
          "beforeend",
          '<details id="earlier" name="cv-checked-record-1" open><summary>r</summary></details>',
        );
      });
      await host.locator('[data-level="L2"] > details > summary').click();
      await unfold(tab);
      await host
        .locator(".td-deal [data-records=coverage] > li > details > summary")
        .first()
        .click();
      expect(
        await tab
          .locator("#earlier")
          .evaluate((d) => (d as HTMLDetailsElement).open),
      ).toBe(true);
      await tab.close();
    });
  },
);
