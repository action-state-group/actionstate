/** capsule-viewer#1346 on real pages in Chrome: the mock mark, and the pages' own words. */
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import type { Browser, Page } from "playwright-core";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { visualPages } from "./helpers/visual-pages.js";

let browser: Browser;
// No timeout of its own: launching starts the browser's first page, which takes minutes when the whole suite launches at
// once (capsule-viewer#1469); the suite's hang ceiling bounds it.
beforeAll(async () => {
  browser = await launchChromium({ channel: "chrome", headless: true });
});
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
    if ((await page.locator(".cv-counts[data-exceptions]").count()) > 0) {
      // The exceptions table names the judge once, under its Missed head (#2416 D).
      expect(
        await page.locator(".counts-failed .ex-head small").allTextContents(),
      ).toEqual([expect.stringMatching(/mock judge/iu)]);
    } else {
      for (const text of links) expect(text).toMatch(/mock judge/iu);
    }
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
    const counts = await page.locator(".counts-line").textContent();
    // The unchecked producer signature, checkpoint consistency, who controls the key, and the witness and judge rows (actionstate#3612).
    expect(counts).toContain("5 not checked");
    expect(
      await page
        .locator('[data-count-line="signatures"]')
        .first()
        .textContent(),
    ).toContain("producer signatures");
    // The banner draws no copy of the figures (hand run 0.36.0, F5), so never "10 of 10" beside them.
    expect(await page.locator("[data-verify-summary]").count()).toBe(0);
    expect(counts).toContain("10 passed");
    expect(counts).toContain("0 failed");
    // No pass mark beside a check that did not run, on either line.
    expect(counts).not.toContain("✓");
    await page.close();
  }, 120000);

  it("every tile of a mock-judged page says whose verdicts it counts", async () => {
    const page = await open("report-airline-week", 393);
    const tiles = await page
      .locator(".agg-bucket, .case-tile")
      .allTextContents();
    expect(tiles.length).toBeGreaterThan(4);
    for (const text of tiles) expect(text).toMatch(/Mock judge/u);
    await page.close();
  }, 120000);

  it("at 393px the tiles share one number column: the labels start at one x and sit beside a narrow number (hand run 0.36.0, F11)", async () => {
    const page = await open("report-airline-week", 393);
    const boxes = await page.locator(".agg-bucket").evaluateAll((tiles) =>
      tiles.map((t) => {
        const b = t.querySelector("b")!.getBoundingClientRect();
        const c = t.querySelector(".agg-cap")!.getBoundingClientRect();
        return { number: Math.round(b.width), label: Math.round(c.left) };
      }),
    );
    expect(boxes.length).toBeGreaterThan(2);
    expect(new Set(boxes.map((x) => x.label)).size).toBe(1);
    // A two-digit count leaves no wide gap before its label.
    expect(Math.max(...boxes.map((x) => x.number))).toBeLessThanOrEqual(64);
    // A third child (the count mismatch note) spans both columns and never widens the number column.
    const widened = await page.locator(".agg-bucket").evaluateAll((tiles) => {
      const note = document.createElement("span");
      note.className = "count mismatch";
      note.textContent =
        "The page recounted 1,234,567 here and the totals say another number entirely";
      tiles[0]!.append(note);
      return tiles.map((t) =>
        Math.round(t.querySelector(".agg-cap")!.getBoundingClientRect().left),
      );
    });
    expect(new Set(widened).size).toBe(1);
    expect(widened[0]).toBe(boxes[0]!.label);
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

  it("at a 24px root font on 480px the date tiles stack, so no date wraps to four lines (#1361)", async () => {
    const page = await open("receipt-deal", 480);
    await page.evaluate(
      () => (document.documentElement.style.fontSize = "24px"),
    );
    const tops = await page
      .locator(
        ".cv-rcpt-tiles[data-surface=tiles] > .cv-rcpt-card[data-tile=state], .cv-rcpt-tiles[data-surface=tiles] > .cv-rcpt-card[data-tile=challenge]",
      )
      .evaluateAll((cards) =>
        cards.map((c) => Math.round(c.getBoundingClientRect().left)),
      );
    // Both date tiles are there, one under the other.
    expect(tops.length).toBe(2);
    expect(new Set(tops).size).toBe(1);
    await page.close();
  }, 120000);

  it("at 393px the date tiles sit side by side with their values on one line (#1361)", async () => {
    const page = await open("receipt-deal", 393);
    const boxes = await page
      .locator(
        ".cv-rcpt-tiles[data-surface=tiles] > .cv-rcpt-card[data-tile=state] .cv-rcpt-card__value, .cv-rcpt-tiles[data-surface=tiles] > .cv-rcpt-card[data-tile=challenge] .cv-rcpt-card__value",
      )
      .evaluateAll((values) =>
        values.map((v) => {
          const r = v.getBoundingClientRect();
          return [Math.round(r.left), Math.round(r.top)];
        }),
      );
    expect(boxes.length).toBe(2);
    expect(boxes[0]![0]).not.toBe(boxes[1]![0]);
    expect(boxes[0]![1]).toBe(boxes[1]![1]);
    await page.close();
  }, 120000);
});
