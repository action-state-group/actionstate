// SPDX-License-Identifier: Apache-2.0
// The card page's "What this does not show" heading (capsule-viewer#1088), in a
// real browser: on every variant of the paragraph it is visible and sits above
// the first not-shown sentence, so that sentence cannot be read as a claim.
import { existsSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  buildHistoryViewModel,
  historyViewModelJson,
} from "../src/history-view-module.js";
import {
  HISTORY_VIEW_WORDING,
  historyViewDocument,
} from "../src/history-view.js";
import dealing from "../src/wording/dealing.en.json" with { type: "json" };
import { launchChromium } from "./helpers/hang-ceiling.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;

const ROOT = resolve(process.cwd(), "..");
const readJson = (path: string): Json => JSON.parse(readFileSync(path, "utf8"));
const cases = readJson(
  join(ROOT, "vectors", "history-view", "cases.json"),
).cases;
const words = HISTORY_VIEW_WORDING.entries as Record<string, string>;
const heading = (dealing.entries as Record<string, string>)["layer.caveats"]!;

/** card-theirs as a card whose holder this page has no name for. */
const unnamed = (): Json => {
  const input = structuredClone(cases["card-theirs"]);
  delete input.holder;
  return input;
};

/** The paragraph's variants: the key of its first sentence, and whether the page draws it inside the Checks card. */
const CALLER: [string, string, () => Json][] = [
  ["owner", "card.not_proven.true.owner", () => cases["card-yours"]],
  ["named", "card.not_proven.true", () => cases["card-theirs"]],
  ["unnamed", "card.not_proven.true.unnamed", unnamed],
  [
    "unsigned",
    "card.module.not_proven.true.unsigned",
    () => {
      const input = unnamed();
      delete input.machine.verify.checks.producer_signatures;
      return input;
    },
  ],
];

/** The module page's model for the shared card, with its root record's signature as it is or taken off. */
async function moduleModel(signed: boolean): Promise<string> {
  const bundle = readJson(
    join(
      ROOT,
      "tests",
      "testdata",
      "standard-history",
      "person-shared.bundle.json",
    ),
  );
  if (!signed) {
    const root = bundle.records.find((r: Json) => r.capsule_id === bundle.root);
    delete root.signature;
    delete root.key_id;
  }
  return historyViewModelJson(
    await buildHistoryViewModel(await buildVerifiedBundleContext(bundle)),
  );
}

describe.skipIf(executablePath === undefined)(
  "the card page's not-shown heading in a browser",
  () => {
    let browser: Browser;
    let iife = "";

    beforeAll(async () => {
      browser = await launchChromium({ executablePath: executablePath! });
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "history-view-module.ts")],
        bundle: true,
        format: "iife",
        globalName: "HistoryModule",
        write: false,
      });
      iife = result.outputFiles[0]!.text;
    });

    afterAll(async () => {
      await browser?.close();
    });

    /** Draw the page at a phone and a desktop width and hold the heading above the first sentence. */
    async function check(
      draw: (width: number) => Promise<import("playwright-core").Page>,
      key: string,
      inChecks: boolean,
    ): Promise<void> {
      for (const width of [393, 1280]) {
        const page = await draw(width);
        const got = await page.evaluate(() => {
          const box = document.querySelector('[data-history="does-not-show"]')!;
          const h2 = box.querySelector("h2")!;
          const li = box.querySelector("li")!;
          const h = h2.getBoundingClientRect();
          return {
            heading: h2.textContent,
            visible:
              h2.checkVisibility({
                visibilityProperty: true,
                opacityProperty: true,
              }) &&
              h.width > 0 &&
              h.height > 0,
            first: li.textContent,
            inChecks: box.closest(".cvh-checks") !== null,
            headingBottom: h.bottom,
            sentenceTop: li.getClientRects()[0]!.top,
          };
        });
        // The case reached the variant it names.
        expect(got.first, `${width}`).toBe(
          words[key]!.replaceAll("{name}", "Alder Print Co."),
        );
        expect(got.inChecks, `${width}`).toBe(inChecks);
        expect(got.heading, `${width}`).toBe(heading);
        expect(got.visible, `${width}`).toBe(true);
        expect(got.headingBottom, `${width}`).toBeLessThanOrEqual(
          got.sentenceTop + 0.5,
        );
        await page.close();
      }
    }

    it.each(CALLER)("%s", async (_name, key, input) => {
      await check(
        async (width) => {
          const page = await browser.newPage({
            viewport: { width, height: 800 },
          });
          await page.setContent(historyViewDocument(input()));
          return page;
        },
        key,
        true,
      );
    });

    it.each([
      ["unnamed, module page", "card.not_proven.true.unnamed", true],
      [
        "unsigned with nobody, module page",
        "card.module.not_proven.true.unsigned.none",
        false,
      ],
    ] as const)("%s", async (_name, key, signed) => {
      const model = await moduleModel(signed);
      await check(
        async (width) => {
          const page = await browser.newPage({
            viewport: { width, height: 800 },
          });
          await page.setContent(
            '<!doctype html><meta charset="utf-8"><div id="L0"></div><div id="L1"></div><div id="L2"></div>',
          );
          await page.addScriptTag({ content: iife });
          await page.evaluate((json) => {
            (window as any).HistoryModule.renderHistoryViewModel(
              JSON.parse(json),
              {
                L0: document.getElementById("L0"),
                L1: document.getElementById("L1"),
                L2: document.getElementById("L2"),
              },
            );
          }, model);
          return page;
        },
        key,
        false,
      );
    });
  },
);
