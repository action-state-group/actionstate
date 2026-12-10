/** capsule-viewer#1346 on real pages in Chrome: the mock mark, and the pages' own words. */
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import type { Browser, Page } from "playwright-core";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { visualPages } from "./helpers/visual-pages.js";

let browser: Browser;
beforeAll(async () => {
  browser = await launchChromium({ channel: "chrome", headless: true });
}, 120000);
afterAll(async () => {
  await browser?.close();
});

async function open(id: string, width: number): Promise<Page> {
  const html = await visualPages()
    .find((p) => p.id === id)!
    .html("light");
  const page = await browser.newPage({ viewport: { width, height: 900 } });
  // A secure origin, so the page runs the strict checks as a reader's does.
  await page.route("http://localhost/p", (r) =>
    r.fulfill({ contentType: "text/html; charset=utf-8", body: html }),
  );
  await page.goto("http://localhost/p");
  await page.waitForFunction("window.__drawn !== undefined");
  await page.evaluate("window.__drawn");
  return page;
}

describe("capsule-viewer#1346", () => {
  it("every Not met link of a mock-judged page names the mock judge", async () => {
    const page = await open("report-airline-week", 393);
    const links = await page.locator(".counts-failed a").allTextContents();
    expect(links.length).toBeGreaterThan(0);
    for (const text of links) expect(text).toMatch(/mock judge/iu);
    await page.close();
  }, 120000);

  it("the By day counts read in words, never raw ids", async () => {
    const page = await open("report-airline-week", 393);
    const counts = await page.locator(".cv-day-counts").allTextContents();
    expect(counts.join(" ")).toContain("not met ×");
    expect(counts.join(" ")).not.toMatch(/not_met|adjudications \d/u);
    await page.close();
  }, 120000);

  it("the checks line counts the unchecked producer signature the banner names", async () => {
    const page = await open("report-outcomes-witnessed", 1280);
    expect(await page.locator(".counts-line").textContent()).toContain(
      "1 not checked",
    );
    await page.close();
  }, 120000);

  it("the deal receipt names Technical details, never For checkers", async () => {
    const page = await open("receipt-deal", 393);
    // Every row opened: one of the old pointers sat in an expanded row.
    await page.evaluate(() => {
      for (const d of document.querySelectorAll("details")) d.open = true;
    });
    const seen = await page.evaluate(() => document.body.innerText);
    expect(seen).toContain("Technical details");
    expect(seen).not.toContain("For checkers");
    await page.close();
  }, 120000);
});
