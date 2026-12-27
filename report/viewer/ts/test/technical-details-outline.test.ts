// SPDX-License-Identifier: Apache-2.0
// The Technical details section reads as one component on the receipt, History
// and ad hoc pages (capsule-viewer#693): the same headings in order, the same
// ladder rungs and records rows, the same status words, at 393 and 1280 px.
// Terms is drawn only with a deal, statuses follow each page's own evidence and
// History adds a line saying why every rung reads NOT_CHECKED, and a page
// with no module names its own re-check commands.

import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { allPages } from "./helpers/one-viewer-pages.js";

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

interface Outline {
  readonly headings: readonly string[];
  readonly rungs: readonly string[];
  readonly records: readonly string[];
  readonly about: string;
  readonly statuses: readonly string[];
}

/** The section's shape with each page's own text left out. */
const READ = `(() => {
  const section = document.querySelector("[data-technical-details]");
  if (!section) return null;
  const shape = (el) => el.localName + (el.classList.length ? "." + [...el.classList].join(".") : "") +
    "(" + [...el.children].map((c) => c.localName + (c.classList.length ? "." + c.classList[0] : "")).join(",") + ")";
  const text = (el) => el.textContent.replace(/\\s+/g, " ").trim();
  const rungs = [...section.querySelectorAll("li[data-rung]")].map((li) => {
    const d = li.querySelector("details");
    return li.dataset.rung + " | " + li.querySelector(".td-t").firstChild.textContent.trim() + " | " +
      [d, d.querySelector("summary")].map(shape).join(" ") + " | proves:" + li.querySelectorAll(".td-proves").length +
      " | " + [...li.querySelectorAll("[data-rung-check]")].map(text).join(" ");
  });
  // A record row is a td-rec whose summary is its label, the coverage column and the chevron.
  const records = [...new Set([...section.querySelectorAll("[data-records] > li > details")].map((d) =>
    d.classList.contains("td-rec") + " " + [...d.querySelector("summary").children].map((c) => c.className || "label").slice(-2).join(",")))];
  return {
    headings: [...section.querySelectorAll(":scope > .td-h, :scope > .cv-over-group > summary > .td-h")].map((h) => text(h).replace(/^\\d+ ?/, "")),
    rungs,
    records,
    about: [...new Set([...section.querySelectorAll("dl.td-foot > *")].map((e) => e.localName))].join(","),
    // A pill may count its records ("NOT_PRESENT 2"); the word is what must match.
    statuses: [...new Set([...section.querySelectorAll(".td-pill")].map((e) => text(e).replace(/ \\d+$/, "")))],
  };
})()`;

/** Each kind's pages that draw the section, and how many of them list records. */
const KINDS: Readonly<Record<string, readonly [number, number]>> = {
  "History card": [19, 19],
  historyViewDocument: [30, 12],
  historyViewHtml: [30, 12],
  "history selection/v0": [5, 5],
  "receipt unilateral/v0": [5, 5],
  "receipt bilateral/v0": [3, 3],
  "receipt seller/v0": [3, 3],
  "receipt provider/v0": [2, 2],
  "receipt deal/v1": [5, 5],
  "contract report": [7, 7],
  "core (no module)": [3, 3],
};
const WORDS = ["PASS", "FAIL", "NOT_PRESENT", "NOT_CHECKED", "INCONCLUSIVE"];

describe.skipIf(executablePath === undefined)(
  "one Technical details outline across pages (#693)",
  () => {
    let browser: Browser;
    let dir: string;
    const urls: [string, string][] = [];
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-693-outline-"));
      for (const page of await allPages()) {
        const file = join(dir, `${urls.length}.html`);
        writeFileSync(file, await page.html());
        urls.push([page.name, pathToFileURL(file).href]);
      }
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    it.each([393, 1280])("reads the same at %d px", async (width) => {
      const found = new Map<string, Outline>();
      const context = await browser.newContext({
        viewport: { width, height: 900 },
      });
      const tab = await context.newPage();
      for (const [name, url] of urls) {
        await tab.goto(url);
        // A bundle page draws after it verifies.
        await tab.evaluate(
          () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
        );
        const outline = (await tab.evaluate(READ)) as Outline | null;
        if (outline !== null) found.set(name, outline);
      }
      await context.close();
      for (const [kind, [pages, listing]] of Object.entries(KINDS)) {
        const of = [...found].filter(([n]) => n.startsWith(`${kind} / `));
        expect(of.length, kind).toBe(pages);
        expect(of.filter(([, o]) => o.records.length > 0).length, kind).toBe(
          listing,
        );
      }
      // The ladder is one component everywhere. Its re-check commands are the
      // words of the page's pack, and the core names no host's command
      // (capsule-viewer#532): a page has either the dealing pack's commands or
      // the neutral ones, never a third set and never a mix.
      const shape = (row: string): string =>
        row.slice(0, row.lastIndexOf(" | "));
      const first = (prefix: string): Outline =>
        [...found.entries()].find(([n]) => n.startsWith(prefix))![1];
      const base = first("receipt deal/v1");
      // Rungs 10 and 11 name the file the page's own button saves, which
      // differs by deal: the command is the same with that name set aside.
      const anyFile = (rows: readonly string[]): string[] =>
        rows.map((r) => {
          const row = r.replace(/ [A-Za-z0-9_-]+\.bundle\.json$/, " FILE");
          // Rung 9 asks for a cited record only where one is missing (#3457).
          return row.startsWith("9 | ")
            ? row.slice(0, row.lastIndexOf(" | "))
            : row;
        });
      const commands = [base.rungs, first("core (no module)").rungs].map(
        anyFile,
      );
      // A History card page has no verdict and says "signature" for
      // "envelope" (#2685, #2688): the same ladder without the judgment rung.
      const cardRungs = (rows: readonly string[]): string[] =>
        rows
          .filter((r) => !r.startsWith("10 | "))
          .map((r) =>
            r.replace("3 | Producer envelope |", "3 | Producer's signature |"),
          );
      for (const [name, o] of found) {
        // Terms is drawn only with a deal, and a deal copy with a verifier
        // report has terms.
        const terms =
          name.startsWith("receipt deal/v1") && !name.endsWith("no report");
        expect(o.headings, name).toEqual([
          "How it was checked",
          "Every sealed record",
          ...(terms ? ["Terms"] : []),
          "About this file",
        ]);
        const card = name.startsWith("History card / ");
        const ladder = card ? cardRungs(base.rungs) : base.rungs;
        expect(o.rungs.map(shape), name).toEqual(ladder.map(shape));
        expect(card ? commands.map(cardRungs) : commands, name).toContainEqual(
          anyFile(o.rungs),
        );
        for (const row of o.records)
          expect(row, name).toBe("true td-cov,td-chev");
        expect(o.statuses.length, name).toBeGreaterThan(0);
        expect(o.about, name).toBe("dt,dd");
        for (const status of o.statuses) expect(WORDS, name).toContain(status);
      }
    });
  },
);
