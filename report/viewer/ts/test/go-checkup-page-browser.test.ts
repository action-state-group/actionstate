// SPDX-License-Identifier: Apache-2.0
/**
 * The Checkup page as a Go consumer carries it (actionstate#3187): the files
 * go/checkup embeds with the page runtime go/pageruntime (CI stages one from
 * this checkout), opened in headless Chromium at a phone's and a desktop's
 * width. Held: what the issue asks of the mode (the first phone screen, rows
 * that open one level, no sideways scroll, no tool name or digest above the
 * trust section, every time with its zone), with the CSP enforced and nothing
 * fetched. Skipped where there is no Chromium.
 */
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import { checkupBundle } from "./helpers/checkup-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const repo = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "..", ...parts), "utf8");
const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");

const script = repo("go", "checkup", "checkup.js");
const styles = repo("go", "checkup", "checkup.css");

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

describe.skipIf(executablePath === undefined)(
  "a page built from go/checkup and go/pageruntime",
  () => {
    let browser: Browser;
    let directory = "";
    const runtime = repo("go", "pageruntime", "evidence-graph.iife.js");

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-go-ck-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    async function open(width: number, height: number) {
      const html = emitEvidenceGraphHtml(await checkupBundle(), runtime, {
        coreRuntimeSha256: hex(runtime),
        modules: [
          { code: script, sha256: hex(script), styleSha256: [hex(styles)] },
        ],
        bootstrap: `const OPTIONS = ${JSON.stringify({ audience: "keep" })}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);`,
      });
      const file = join(directory, `page-${width}.html`);
      writeFileSync(file, html);
      const context = await browser.newContext({
        viewport: { width, height },
        timezoneId: "America/Chicago",
        locale: "en-US",
      });
      const page = await context.newPage();
      const problems: string[] = [];
      page.on("pageerror", (e) => problems.push(e.message));
      page.on("request", (r) => {
        if (!r.url().startsWith("file:")) problems.push(r.url());
      });
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text())) problems.push(m.text());
      });
      await page.goto(`file://${file}`);
      await page.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
      return { context, page, problems };
    }

    it.each([
      [393, 852],
      [1440, 900],
    ])("meets the mode's checks at %i px", async (width, height) => {
      const { context, page, problems } = await open(width, height);
      await page.screenshot({
        path: join(
          process.env.CHECKUP_SHOTS ?? directory,
          `checkup-${width}.png`,
        ),
        fullPage: true,
      });
      const sideways = () =>
        page.evaluate(
          () =>
            document.documentElement.scrollWidth -
            document.documentElement.clientWidth,
        );
      // The first screen says what the checks answered.
      const tiles = await page.locator(".ck .tiles").boundingBox();
      expect(tiles!.y + tiles!.height).toBeLessThanOrEqual(height);
      expect(await sideways()).toBeLessThanOrEqual(0);
      // A section is ruled off above, never boxed: its text would sit on the box.
      expect(
        await page.evaluate(() =>
          [...document.querySelectorAll(".ck details.lv")].map(
            (d) => getComputedStyle(d).borderLeftWidth,
          ),
        ),
      ).toEqual(expect.not.arrayContaining(["1px"]));
      // Rows open one level.
      expect(await page.locator(".ck details details").count()).toBe(0);
      expect(await page.locator(".ck details[open]").count()).toBe(0);
      await page.evaluate(() => {
        for (const d of document.querySelectorAll("details"))
          (d as HTMLDetailsElement).open = true;
      });
      expect(await sideways()).toBeLessThanOrEqual(0);
      // Above the trust section: no tool name, no digest, and every time zoned.
      const text = await page.evaluate(() => document.body.innerText);
      const trust = text.indexOf("How you can trust this report");
      expect(trust).toBeGreaterThan(0);
      const start = text.indexOf("Private: for you only");
      const above = text.slice(start, trust);
      expect(above).not.toMatch(/capsulectl|[0-9a-f]{12}/iu);
      expect(text).toContain("Oct 15, 2026, 12:00 AM CDT");
      expect(text).toContain("Oct 22, 2026, 12:00 AM CDT");
      // The module's own text; the core's sections below it print the records as they are.
      const own = await page.evaluate(() =>
        [...document.querySelectorAll<HTMLElement>(".ck")]
          .map((e) => e.innerText)
          .join("\n"),
      );
      const times = [...own.matchAll(/\d{1,2}:\d{2}(?:\s?[AP]M)?(\s\S+)?/gu)];
      expect(times.length).toBeGreaterThanOrEqual(4);
      for (const time of times)
        expect(time[1] ?? "", time[0]).toMatch(/^\s(?:UTC|GMT|C[DS]T)/u);
      expect(problems).toEqual([]);
      await context.close();
    });
  },
);
