// SPDX-License-Identifier: Apache-2.0
// The deal receipt's Technical details in a real browser (capsule-viewer#693): what jsdom cannot show of the v15
// section, which is layout and the native toggles: its height, one record open at a time, and the rows a reader sees
// at 393 and 1280 px.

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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { dealPage } from "./helpers/visual-pages.js";

// The ARD run's ruled deal: several records, books and terms.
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
  "the deal receipt's Technical details in a browser (#693)",
  () => {
    let browser: Browser;
    let dir: string;
    let url: string;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-693-"));
      const file = join(dir, "receipt-deal.html");
      writeFileSync(
        file,
        await dealPage(
          run("kestrel-ruled.bundle.json"),
          run("kestrel-ruled.verify.json"),
        ),
      );
      url = pathToFileURL(file).href;
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    async function open(width: number): Promise<Page> {
      const tab = await browser.newPage({ viewport: { width, height: 900 } });
      await tab.goto(url);
      await tab
        .locator("[data-technical-details]")
        .waitFor({ state: "attached" });
      await tab.locator('[data-level="L2"] > details > summary').click();
      // The numbered parts fold under the overview (actionstate#3307); the checks below read inside them.
      await tab.evaluate(() => {
        for (const d of document.querySelectorAll<HTMLDetailsElement>(
          "[data-technical-details] > details.cv-over-group",
        ))
          d.open = true;
      });
      return tab;
    }

    it("is under 4,000 px at 1280 px with every record row closed", async () => {
      const tab = await open(1280);
      const box = await tab.locator("[data-technical-details]").boundingBox();
      // The whole of Technical details, and the section inside it not a scroll box's window.
      const outer = await tab.locator('[data-level="L2"]').boundingBox();
      expect(outer!.height).toBeGreaterThan(box!.height);
      expect(outer!.height).toBeLessThan(4000);
      expect(await tab.locator("[data-record-page]").count()).toBe(0);
      await tab.close();
    });

    // capsule-viewer#1259: the phone-width second line is the reports' three-part row's; a deal row keeps its four columns on one line.
    it("keeps a deal record row's columns side by side at 393 px (#1259)", async () => {
      const tab = await open(393);
      const rows = await tab
        .locator("[data-technical-details] .td-deal .td-rec > summary")
        .evaluateAll((summaries) =>
          summaries.map((summary) =>
            [...summary.children].map((c) =>
              getComputedStyle(c).display === "none"
                ? -1
                : Math.round(c.getBoundingClientRect().left),
            ),
          ),
        );
      expect(rows.length).toBeGreaterThan(0);
      // all four columns drawn (none hidden), each starting right of the one before
      for (const lefts of rows) expect(lefts).toHaveLength(4);
      for (const lefts of rows) expect(lefts).not.toContain(-1);
      for (const lefts of rows)
        expect(lefts).toEqual([...lefts].sort((a, b) => a - b));
      for (const lefts of rows) expect(new Set(lefts).size).toBe(lefts.length);
      await tab.close();
    });

    it.each([393, 1280])(
      "shows each record row's coverage at %i px",
      async (width) => {
        const tab = await open(width);
        const covers = tab.locator("[data-technical-details] .td-rec .td-cov");
        expect(await covers.count()).toBeGreaterThan(0);
        for (const cover of await covers.all()) {
          expect(await cover.isVisible()).toBe(true);
          // A record held only in another book is under no checkpoint of this one.
          expect(["checkpointed", "-"]).toContain(await cover.innerText());
        }
        expect(await covers.allInnerTexts()).toContain("checkpointed");
        await tab.close();
      },
    );

    it.each([393, 1280])(
      "a copy with no report reads incomplete, not unable, at %i px (#1214)",
      async (width) => {
        const file = join(dir, `no-report-${width}.html`);
        writeFileSync(
          file,
          await dealPage(run("../deal-v1/keep-copy.bundle.json")),
        );
        const tab = await browser.newPage({
          viewport: { width, height: 900 },
        });
        await tab.goto(pathToFileURL(file).href);
        const chip = tab.locator('[data-verify]:not([data-verify="checking"])');
        await tab.evaluate(
          () => (window as unknown as { __drawn: Promise<unknown> }).__drawn,
        );
        expect(await chip.getAttribute("data-verify")).toBe("incomplete");
        // AAC 0.18.0 (#1320): the verdict is valid, and no witness covers the log.
        expect(await chip.getAttribute("data-verdict")).toBe("valid");
        expect(await chip.textContent()).toBe(
          "No outside witness has vouched for this log",
        );
        expect(await chip.isVisible()).toBe(true);
        expect(
          await tab.locator('[data-cannot-check-reason="report_rule"]').count(),
        ).toBe(1);
        const text = await tab.locator("body").innerText();
        expect(text).not.toContain("Unchanged since it was sealed");
        expect(text).not.toMatch(/\d+ of \d+ checks passed/);
        // The records are still there to open.
        await tab.locator("details[data-checked] > summary").click();
        await tab.evaluate(() => {
          for (const d of document.querySelectorAll<HTMLDetailsElement>(
            "[data-technical-details] > details.cv-over-group",
          ))
            d.open = true;
        });
        const record = tab.locator("details.cv-record").first();
        await record.locator(":scope > summary").click();
        expect(await record.getAttribute("open")).not.toBeNull();
        await tab.close();
      },
    );

    it("opens one record at a time", async () => {
      const tab = await open(1280);
      const rows = tab.locator(
        "[data-technical-details] .td-deal [data-records=coverage] > li > details",
      );
      const isOpen = (i: number) =>
        rows.nth(i).evaluate((d) => (d as HTMLDetailsElement).open);
      await rows.nth(0).locator(":scope > summary").click();
      expect(await isOpen(0)).toBe(true);
      await rows.nth(1).locator(":scope > summary").click();
      expect(await isOpen(1)).toBe(true);
      expect(await isOpen(0)).toBe(false);
      await tab.close();
    });

    it("opens a trust row's rung, and a term's records", async () => {
      const tab = await open(1280);
      const row = tab.locator("[data-trust-row=producer_signatures]");
      // The row sits in a fold and a drawer of its own.
      await tab.evaluate(() => {
        for (const d of document.querySelectorAll<HTMLDetailsElement>(
          '[data-level="L0"] details',
        ))
          d.open = true;
      });
      await row.locator("a[data-opens-rung]").click();
      expect(
        await tab
          .locator('li[data-rung="3"] > details')
          .evaluate((d) => (d as HTMLDetailsElement).open),
      ).toBe(true);
      const term = tab.locator("details[data-td-term]").first();
      await term.locator("summary").click();
      expect(await term.locator(".td-rb").isVisible()).toBe(true);
      await tab.close();
    });

    it.each([
      ["words_sealed", ["1", "2"]],
      ["graph_closure", ["4", "9"]],
    ])("links the %s row to its rungs (#1107)", async (key, rungs) => {
      const tab = await open(1280);
      const links = tab.locator(`[data-trust-row=${key}] a[data-opens-rung]`);
      expect(
        await links.evaluateAll((all) =>
          all.map((a) => (a as HTMLElement).dataset.opensRung),
        ),
      ).toEqual(rungs);
      await tab.close();
    });
  },
);

// The same copy given no verifier report: no receipt is drawn (#405), and the page still ends on the section (#693).
describe.skipIf(executablePath === undefined)(
  "a deal copy with no verifier report ends on Technical details (#693)",
  () => {
    let browser: Browser;
    let dir: string;
    let none: string;
    let matching: string;
    const copy = (name: string): Record<string, unknown> =>
      JSON.parse(
        readFileSync(
          resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
          "utf8",
        ),
      ) as Record<string, unknown>;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-693-none-"));
      const write = async (name: string, report?: Record<string, unknown>) => {
        const file = join(dir, name);
        writeFileSync(
          file,
          await dealPage(copy("keep-copy.bundle.json"), report),
        );
        return pathToFileURL(file).href;
      };
      none = await write("none.html");
      matching = await write("matching.html", copy("keep-copy.verify.json"));
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    const headings = (tab: Page) =>
      tab
        .locator(
          "[data-technical-details] > .td-h, [data-technical-details] > details.cv-over-group > summary > .td-h",
        )
        .evaluateAll((all) => all.map((h) => h.textContent));

    // Each About row's label and the top of its first line of text, and of its value's.
    const aboutLines = (tab: Page) =>
      tab
        .locator("[data-technical-details] dl.td-foot > dt")
        .evaluateAll((terms) =>
          terms.map((dt) => {
            const top = (node: Node): number => {
              const walk = document.createTreeWalker(
                node,
                NodeFilter.SHOW_TEXT,
              );
              for (let t = walk.nextNode(); t; t = walk.nextNode()) {
                if (t.textContent!.trim() === "") continue;
                const range = document.createRange();
                range.selectNodeContents(t);
                return range.getClientRects()[0]!.top;
              }
              return NaN;
            };
            return [
              dt.textContent!,
              top(dt),
              top(dt.nextElementSibling!),
            ] as const;
          }),
        );

    it.each([393, 1280])(
      "at %i px: one closed section, the receipt's headings, and nothing lost",
      async (width) => {
        const tab = await browser.newPage({
          viewport: { width, height: 900 },
        });
        await tab.goto(matching);
        await tab
          .locator("[data-technical-details]")
          .waitFor({ state: "attached" });
        const receipts = await headings(tab);
        // v15 ends on no verify-independently line (#1210); the receipt keeps its own re-check command.
        const section = tab.locator("[data-technical-details]");
        expect(await section.textContent()).not.toMatch(
          /verify independently/iu,
        );
        expect(await section.textContent()).toContain(
          "capsulectl deal verify --bundle",
        );
        expect(await section.textContent()).not.toContain(
          "open the checks above",
        );
        await tab.goto(none);
        await tab
          .locator("[data-technical-details]")
          .waitFor({ state: "attached" });
        expect(await tab.locator("[data-technical-details]").count()).toBe(1);
        // No Terms: nothing is read from a copy the module refused.
        const own = await headings(tab);
        expect(receipts).toHaveLength(4);
        // The sections number as they are drawn, so none is skipped (#1454 D3).
        expect(own).toEqual(
          receipts
            .filter((_, i) => i !== 2)
            .map((h, i) => h.replace(/^\d+/u, String(i + 1))),
        );
        expect(
          await tab.locator("[data-verify]").getAttribute("data-verify"),
        ).toBe("incomplete");
        const notice = tab.locator('[data-cannot-check-reason="report_rule"]');
        expect(await notice.isVisible()).toBe(true);
        expect(await notice.innerText()).toContain(
          "capsulectl deal verify --bundle <file>",
        );
        // The plugin name never breaks at its hyphen (#1227).
        const name = notice.locator(".cv-rcpt-nowrap");
        expect(await name.textContent()).toBe("capsulectl-deal");
        expect(
          await name.evaluate((el) => {
            const range = document.createRange();
            range.selectNodeContents(el);
            return [
              getComputedStyle(el).whiteSpace,
              range.getClientRects().length,
            ];
          }),
        ).toEqual(["nowrap", 1]);
        const checked = tab.locator("[data-checked]");
        expect(
          await checked.evaluate((d) => (d as HTMLDetailsElement).open),
        ).toBe(false);
        // The banner's link does not sit above a same-titled disclosure
        // (#1227), and still opens it.
        const link = tab.getByRole("link", {
          name: "How this page was checked",
        });
        expect(
          await checked.locator(":scope > summary > strong").innerText(),
        ).not.toBe(await link.innerText());
        await link.click();
        expect(
          await checked.evaluate((d) => (d as HTMLDetailsElement).open),
        ).toBe(true);
        await checked.locator(":scope > summary").click();
        const title = await checked.locator(":scope > summary").innerText();
        expect(title).toContain("Technical details");
        expect(title).not.toMatch(/passed/);
        await checked.locator(":scope > summary").click();
        // The page's own results, rung by rung.
        for (const rung of [1, 3, 5])
          expect(
            await tab
              .locator(`li[data-rung="${rung}"]`)
              .getAttribute("data-rung-status"),
          ).toBe("PASS");
        expect(await tab.locator('[data-checks="capsulectl"]').count()).toBe(0);
        expect(
          await tab.locator("[data-technical-details]").textContent(),
        ).not.toMatch(/verify independently/iu);
        // Its notice names the command, so the section needs no line pointing into the checks.
        expect(
          await tab.locator("[data-technical-details]").textContent(),
        ).not.toContain("open the checks above");
        // Beside its label, a value's first line starts level with it (#1210).
        if (width === 1280) {
          const lines = await aboutLines(tab);
          expect(lines.map(([label]) => label)).toContain("Witness");
          for (const [label, dt, dd] of lines)
            expect(Math.abs(dt - dd), label).toBeLessThanOrEqual(2);
        }
        const rows = tab.locator("[data-technical-details] details.td-rec");
        expect(await rows.count()).toBe(1);
        expect(
          await tab.locator("[data-technical-details] details[open]").count(),
        ).toBe(0);
        expect(await tab.locator("[data-record-page]").count()).toBe(0);
        // The records are folded under their numbered heading (actionstate#3307).
        await tab
          .locator("[data-technical-details] > details.cv-over-group")
          .filter({ has: tab.locator("details.td-rec") })
          .locator(":scope > summary")
          .click();
        await rows.locator(":scope > summary").click();
        await tab.locator("[data-record-page]").waitFor();
        expect(await tab.locator("[data-record-page]").count()).toBe(1);
        expect(
          await tab.evaluate(
            () =>
              document.documentElement.scrollWidth <=
              document.documentElement.clientWidth,
          ),
        ).toBe(true);
        await tab.close();
      },
    );
  },
);
