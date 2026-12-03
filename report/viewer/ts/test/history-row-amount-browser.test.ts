// SPDX-License-Identifier: Apache-2.0
// #841: a row's amount stays in its column at a phone width on both pages that draw it, whether it is a long raw amount
// (`amountText` of a 255-place scale or a long CAIP-19 code is one unbroken run) or the host's long `money` string.
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { historyViewDocument } from "../src/history-view.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { unmarkHtml } from "./helpers/unmark-html.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

const executablePath = [
  process.env.CHROME_PATH,
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const LONG_RAW = {
  value: "1",
  assetCode: "USD",
  assetScale: 255,
};
const LONG_CODE = {
  value: "1".repeat(300),
  assetCode: `eip155:1/erc20:0x${"a".repeat(126)}`,
  assetScale: 0,
};
const LONG_MONEY = "9".repeat(200);

/** The first row's amount set to `amount` (a raw amount) or `money` (the host's string), and nothing else. */
function withRowAmount(name: string, set: Json): Json {
  const input = clone(cases[name] as Json);
  const row = (input["rows"] as Json[])[0]!;
  delete row["amount"];
  delete row["amount_is_floor"];
  delete row["money"];
  Object.assign(row, set);
  return input;
}

const READ = `(() => ({
  overflow: document.documentElement.scrollWidth - innerWidth,
  rowOut: [...document.querySelectorAll(".cvh-row, .cvh-deal")].some(
    (e) => e.getBoundingClientRect().right > innerWidth + 0.5 || e.scrollWidth > e.clientWidth + 1),
}))()`;

describe.skipIf(executablePath === undefined)(
  "a row's amount stays in its column at 393 px (#841)",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-841-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      rmSync(dir, { recursive: true, force: true });
    });

    for (const page of ["mesh-witnessed", "owner-deals-counterparty"])
      for (const [label, set] of [
        ["a 255-place raw amount", { amount: LONG_RAW }],
        ["a long CAIP-19 amount", { amount: LONG_CODE }],
        [
          "a floor of a long raw amount",
          { amount: LONG_RAW, amount_is_floor: true },
        ],
        ["a 200-character money string", { money: LONG_MONEY }],
      ] as const)
        it(`${page}: ${label}`, async () => {
          const file = join(dir, `${page}-${label.replace(/\W+/gu, "-")}.html`);
          writeFileSync(
            file,
            unmarkHtml(
              historyViewDocument(withRowAmount(page, set), undefined, "t"),
            ),
          );
          const tab = await browser.newPage({
            viewport: { width: 393, height: 900 },
          });
          try {
            await tab.goto(pathToFileURL(file).href);
            const r = (await tab.evaluate(READ)) as {
              overflow: number;
              rowOut: boolean;
            };
            expect(r.overflow).toBeLessThanOrEqual(0);
            expect(r.rowOut).toBe(false);
          } finally {
            await tab.close();
          }
        });
  },
);
