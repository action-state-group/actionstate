// SPDX-License-Identifier: Apache-2.0
// The v0 receipts (unilateral, seller, bilateral, provider) end on the same Technical details section as the deal
// receipt (capsule-viewer#693), in a real browser: headings, one record open at a time, bodies built on open, height.

import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { allPages, modulePage, receipt } from "./helpers/one-viewer-pages.js";

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const V0 = /^receipt (unilateral|seller|bilateral|provider)\/v0 /u;

describe.skipIf(executablePath === undefined)(
  "the v0 receipts' Technical details in a browser (#693)",
  () => {
    let browser: Browser;
    let dir: string;
    const urls: [string, string][] = [];
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-693-v0-"));
      for (const page of await allPages()) {
        if (!V0.test(page.name)) continue;
        const file = join(dir, `${urls.length}.html`);
        writeFileSync(file, await page.html());
        urls.push([page.name, pathToFileURL(file).href]);
      }
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    async function open(url: string, width: number): Promise<Page> {
      const tab = await browser.newPage({ viewport: { width, height: 900 } });
      await tab.goto(url);
      await tab
        .locator("[data-technical-details]")
        .waitFor({ state: "attached" });
      await tab
        .locator('[data-level="L2"] > details')
        .evaluate((d) => ((d as HTMLDetailsElement).open = true));
      // The numbered parts fold under the overview (actionstate#3307); the checks below read inside them.
      await tab.evaluate(() => {
        for (const d of document.querySelectorAll<HTMLDetailsElement>(
          "[data-technical-details] > details.cv-over-group",
        ))
          d.open = true;
      });
      return tab;
    }

    it("each page has one section: 1, 2 and 4, under 4,000 px at 1280, one record open at a time", async () => {
      expect(urls.length).toBe(13);
      for (const [name, url] of urls) {
        for (const width of [393, 1280]) {
          const tab = await open(url, width);
          const section = tab.locator("[data-technical-details]");
          expect(await section.count(), name).toBe(1);
          expect(
            await tab
              .locator('[data-level="L2"] > details > summary')
              .innerText(),
            name,
          ).toBe("Technical details");
          const text = await section.innerText();
          expect(text, name).toMatch(
            /HOW IT WAS CHECKED[\s\S]*EVERY SEALED RECORD[\s\S]*Checkpoint coverage[\s\S]*ABOUT THIS FILE/iu,
          );
          // No Terms section: these receipts carry no deal terms.
          expect(await section.locator(".td-term[data-td-term]").count()).toBe(
            0,
          );
          // The re-check block is said once, inside the section's disclosure.
          expect(
            await tab.locator('[data-surface="check"]').count(),
            name,
          ).toBe(1);
          expect(
            await tab
              .locator('[data-level="L2"] [data-surface="check"]')
              .count(),
            name,
          ).toBe(1);
          if (width === 1280)
            expect((await section.boundingBox())!.height, name).toBeLessThan(
              4000,
            );
          const rows = section.locator("details.td-rec");
          expect(await section.locator("[data-l3-record]").count()).toBe(0);
          const before = await rows.nth(0).evaluate((d) => d.childElementCount);
          await rows.nth(0).locator(":scope > summary").click();
          await expect
            .poll(() => rows.nth(0).evaluate((d) => d.childElementCount), {
              message: name,
            })
            .toBeGreaterThan(before);
          await rows.nth(1).locator(":scope > summary").click();
          expect(await section.locator("details.td-rec[open]").count()).toBe(1);
          await tab.close();
        }
      }
    });

    it("a copy for the other side shows no member record time in any opened row", async () => {
      const [, url] = urls.find(
        ([name]) => name === "receipt bilateral/v0 / bilateral-counterparty",
      )!;
      const tab = await open(url, 1280);
      const rows = tab.locator(
        "[data-technical-details] h4 ~ * details.td-rec",
      );
      const count = await rows.count();
      expect(count).toBeGreaterThan(1);
      for (let i = 0; i < count; i++) {
        const row = rows.nth(i);
        await row.locator(":scope > summary").click();
        await expect.poll(() => row.textContent()).toContain("capsule ID");
        expect(await row.textContent()).not.toMatch(
          /(seal time|action time|timestamp|committed_at"|observed_at")[:\s"]*\d{4}-/u,
        );
      }
      await tab.close();
    });

    it("a record name breaks only between the name and the short id (#1229)", async () => {
      const [, url] = urls.find(
        ([name]) => name === "receipt bilateral/v0 / bilateral-keep",
      )!;
      for (const width of [393, 1280]) {
        const tab = await open(url, width);
        const rows = await tab
          .locator("[data-technical-details] details.td-rec > summary")
          .evaluateAll((summaries) =>
            summaries
              .filter((s) => s.querySelector(":scope > :first-child > code"))
              .map((summary) => {
                const cell = summary.firstElementChild!;
                const code = cell.querySelector(":scope > code")!;
                // The distinct lines the glyphs of a range sit on.
                const lines = (range: Range) => [
                  ...new Set(
                    [...range.getClientRects()]
                      .filter((r) => r.width > 0)
                      .map((r) => Math.round((r.top + r.bottom) / 2)),
                  ),
                ];
                const name = document.createRange();
                name.setStart(cell, 0);
                name.setEndBefore(code);
                const id = document.createRange();
                id.selectNodeContents(code);
                return {
                  text: cell.textContent,
                  name: lines(name),
                  id: lines(id),
                  inside:
                    id.getBoundingClientRect().right <=
                    cell.getBoundingClientRect().right + 0.5,
                };
              }),
          );
        expect(rows.length).toBeGreaterThan(1);
        // The row #1229 reported: the longest name, which must still stand whole.
        const reported = rows.find((r) =>
          r.text!.startsWith("Proposed commit · "),
        )!;
        expect(reported.text).toMatch(/^Proposed commit · \w{4}…\w{4}$/u);
        expect(Math.abs(reported.id[0]! - reported.name[0]!) > 4).toBe(
          width === 393,
        );
        let wrapped = 0;
        for (const row of rows) {
          const said = `${width}: ${row.text} ${JSON.stringify(row)}`;
          // The name and its "·" share one line; the whole id sits on one line.
          expect(row.name.length, said).toBe(1);
          expect(row.id.length, said).toBe(1);
          expect(row.inside, said).toBe(true);
          if (Math.abs(row.id[0]! - row.name[0]!) > 4) wrapped++;
        }
        if (width === 1280) expect(wrapped).toBe(0);
        await tab.close();
      }
    });

    it("the provider's file name is not split, its coverage line is in section 1, nothing scrolls the page (#1170)", async () => {
      const [, url] = urls.find(
        ([name]) => name === "receipt provider/v0 / mesh-provider-selected",
      )!;
      for (const width of [393, 1280]) {
        const tab = await open(url, width);
        const command = tab.locator(
          '[data-technical-details] [data-verify-command="download"]',
        );
        // One line: the command is never wrapped, so the name is whole.
        expect(
          await command.evaluate(
            (c) => new Set([...c.getClientRects()].map((r) => r.y)).size,
          ),
        ).toBe(1);
        expect(await command.textContent()).toContain(
          (await tab
            .locator("[data-technical-details] a[data-proof-download]")
            .getAttribute("download"))!,
        );
        expect(
          await tab.evaluate(
            () => document.documentElement.scrollWidth <= window.innerWidth,
          ),
        ).toBe(true);
        const line = tab.locator("[data-checked-detail]");
        expect(
          await line.evaluate(
            (p) =>
              p.previousElementSibling?.matches(".td-h, :has(.td-h)") === true,
          ),
        ).toBe(true);
        expect(await line.getAttribute("data-checked-detail")).not.toBe("");
        await tab.close();
      }
    });

    it("the provider's check rows open their rungs; its reported facts link nowhere", async () => {
      const [, url] = urls.find(([name]) => name.includes("provider"))!;
      const tab = await open(url, 1280);
      const links = tab.locator("[data-trust-row] [data-opens-rung]");
      expect(await links.count()).toBeGreaterThan(0);
      for (const fact of ["exchange", "payments"])
        expect(
          await tab
            .locator(`[data-trust-row="${fact}"] [data-opens-rung]`)
            .count(),
        ).toBe(0);
      await tab.close();
    });
  },
);

describe("a damaged v0 receipt (#693)", () => {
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

  it("the full page refuses it: no section and no record body", async () => {
    const bundle = receipt("keep.bundle.json") as {
      records: { action_id: string }[];
    };
    bundle.records[0]!.action_id += "-changed";
    const html = await modulePage(
      "receipt unilateral/v0",
      "damaged",
      bundle,
      "unilateral",
      {
        verifierReport: receipt("keep.verify.json"),
      },
    ).html();
    const dir = mkdtempSync(join(tmpdir(), "cv-693-v0-bad-"));
    try {
      const file = join(dir, "bad.html");
      writeFileSync(file, html);
      const tab = await browser.newPage();
      await tab.goto(pathToFileURL(file).href);
      await tab
        .locator('[data-page="verification"]')
        .waitFor({ state: "attached" });
      expect(await tab.locator("[data-technical-details]").count()).toBe(0);
      expect(
        await tab.locator("details.td-rec, [data-l3-record]").count(),
      ).toBe(0);
      expect(await tab.locator("body").innerText()).toContain("capsule");
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, 120000);
});
