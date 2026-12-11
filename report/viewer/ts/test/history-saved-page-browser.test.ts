// SPDX-License-Identifier: Apache-2.0
// A saved History page of a node (no rows shared, one chain entry): each check
// line reads as one line of text, and the ladder says why it ran nothing while
// the checks above passed (capsule-viewer#1381).

import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { JSDOM } from "jsdom";
import { historyViewStyles, renderHistoryView } from "../src/history-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import vectors from "../../vectors/history-view/cases.json" with { type: "json" };

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

type Json = Record<string, unknown>;

/** The page as the plugin draws it: through the DOM entry, which says "passed". */
const drawn = (input: Json): string => {
  const doc = new JSDOM("<body><div id=r></div></body>").window.document;
  const host = doc.getElementById("r")!;
  expect(renderHistoryView(input, host)).toBe(true);
  return `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><style>${historyViewStyles}</style><body>${host.innerHTML}</body>`;
};

/** The shape the Mesh plugin saves: the page ran the checkpoint checks. */
const saved = (): Json => {
  const input = structuredClone(
    (vectors.cases as unknown as Record<string, Json>)["mesh-witness-own"]!,
  );
  input["kind"] = "deal";
  input["checked"] = { where: "page", by: "this page" };
  input["rows"] = [];
  input["rows_shared"] = false;
  input["checks"] = [
    { id: "checkpoint_signatures", status: "pass" },
    { id: "checkpoint_chain", status: "pass" },
    { id: "consistency", status: "pass" },
  ];
  return input;
};

describe.skipIf(executablePath === undefined)(
  "a saved node History page in a browser (#1381)",
  () => {
    let browser: Browser;
    let dir: string;
    let url: string;
    beforeAll(async () => {
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
      dir = mkdtempSync(join(tmpdir(), "cv-1381-"));
      const file = join(dir, "saved.html");
      writeFileSync(file, drawn(saved()));
      url = pathToFileURL(file).href;
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    it.each([393, 1280])(
      "flows each check line as text at %d px",
      async (width) => {
        const context = await browser.newContext({
          viewport: { width, height: 900 },
        });
        const tab = await context.newPage();
        await tab.goto(url);
        // For each line: the top of the mark's row and of each text piece.
        const lines = await tab.locator(".cvh-check-text").evaluateAll((all) =>
          all.map((span) => {
            const tops: number[] = [];
            const walk = document.createTreeWalker(span, NodeFilter.SHOW_TEXT);
            for (let t = walk.nextNode(); t; t = walk.nextNode()) {
              const at = t.textContent!.search(/\S/u);
              if (at < 0) continue;
              const range = document.createRange();
              range.setStart(t, at);
              range.setEnd(t, at + 1);
              tops.push(Math.round(range.getClientRects()[0]!.top));
            }
            const li = span.parentElement!;
            return {
              text: span.textContent!,
              display: getComputedStyle(span).display,
              first: tops[0]!,
              second: tops[1] ?? tops[0]!,
              boxes: li.querySelectorAll(":scope > .cvh-check-text").length,
              overflow: li.scrollWidth > li.clientWidth,
            };
          }),
        );
        expect(lines.length).toBeGreaterThan(0);
        // The checks above read passed while the ladder below ran nothing.
        expect(lines.every((l) => l.text.startsWith("✓ passed: "))).toBe(true);
        for (const line of lines) {
          // "passed: " and what follows it start on one line: no ":" on its own row.
          expect(line.second, line.text).toBe(line.first);
          expect(line.boxes, line.text).toBe(1);
          expect(line.overflow, line.text).toBe(false);
        }
        await tab
          .locator('details[data-history="technical"] > summary')
          .click();
        expect(await tab.locator("[data-ladder-note]").textContent()).toContain(
          "ran none of these steps itself",
        );
        expect(
          await tab
            .locator('li[data-rung][data-rung-status="NOT_CHECKED"]')
            .count(),
        ).toBe(11);
        await context.close();
      },
    );
  },
);
