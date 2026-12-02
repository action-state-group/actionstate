// SPDX-License-Identifier: BSD-3-Clause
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
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
  statePins,
  type StatedPin,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// capsule-viewer#828 in a real browser: a page built over a case set (one
// Result over many case books) draws one "Day by day" entry per UTC day on
// which a case's first source row falls, shows the case set's period in its
// header and the mock-judge section when the claims' x-judge-pin name a mock
// model, and says none of that for a report.sh Result (claims citing
// disclosed reports), which is drawn as before.
function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

type Obj = Record<string, unknown>;

interface Seen {
  readonly days: readonly { day: string; resolved: string; total: string }[];
  readonly period: string | null;
  readonly mock: string | null;
  readonly headline: string | null;
  readonly title: string | null;
  /** The headline sentence comes first, then the title, then the coverage paragraph. */
  readonly order: boolean;
  readonly covers: string | null;
  readonly violations: readonly string[];
}

describe.skipIf(executablePath === undefined)(
  "a page built over a case set, in a browser",
  () => {
    let browser: Browser;
    let directory: string;
    let runtime: string;
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-caseset-"));
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        footer: {
          js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
        },
        write: false,
      });
      runtime = result.outputFiles[0]!.text;
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    async function open(
      bundle: unknown,
      options: Obj | undefined,
    ): Promise<Seen> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, runtime, {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options ?? {})});`,
        }),
      );
      const context = await browser.newContext();
      const page = await context.newPage();
      const violations: string[] = [];
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text()))
          violations.push(m.text());
      });
      await page.goto(pathToFileURL(file).href);
      await page.waitForSelector('[data-section="calendar"]', {
        state: "attached",
      });
      const seen = await page.evaluate(() => {
        const text = (selector: string): string | null =>
          document.querySelector(selector)?.textContent ?? null;
        return {
          days: Array.from(
            document.querySelectorAll<HTMLElement>(
              '[data-section="calendar"] .day',
            ),
            (d) => ({
              day: d.dataset.day!,
              resolved: d.dataset.resolved!,
              total: d.dataset.total!,
            }),
          ),
          period: text('[data-section="meta"] [data-period]'),
          mock: text('[data-section="mock-judge"]'),
          headline: text("p.headline"),
          title: text("h1.inv-title"),
          covers: text("[data-covers]"),
          order: (() => {
            const at = (selector: string): Element | null =>
              document.querySelector(selector);
            const before = (a: Element | null, b: Element | null): boolean =>
              a !== null &&
              b !== null &&
              (a.compareDocumentPosition(b) &
                Node.DOCUMENT_POSITION_FOLLOWING) !==
                0;
            return (
              before(at("p.headline"), at("h1.inv-title")) &&
              before(at("h1.inv-title"), at("[data-covers]"))
            );
          })(),
        };
      });
      await context.close();
      return { ...seen, violations };
    }

    /** A case-set page's bundle and the option the builder passes, two source days. */
    async function caseSet(
      kind: (i: number) => StatedPin,
    ): Promise<{ bundle: unknown; options: Obj }> {
      const source = JSON.parse(
        readFileSync(
          resolve(
            process.cwd(),
            "test",
            "testdata",
            "outcome-report-bundle.json",
          ),
          "utf8",
        ),
      ) as Obj;
      const conversations = conversationsOf(source);
      makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
      await statePins(source, kind);
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      // 2025-06-03 23:30 at UTC-5 is 2025-06-04 04:30Z: the builder's UTC day.
      for (const [i, c] of conversations.entries())
        caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-03" : "2025-06-04";
      return { bundle, options: { caseDays } };
    }

    it("draws one 'Day by day' entry per source day with its count, the period of the case set, and the mock-judge section for mock pins", async () => {
      const { bundle, options } = await caseSet(() => "mock");
      const seen = await open(bundle, options);
      expect(seen.violations).toEqual([]);
      expect(seen.days.map((d) => [d.day, d.total])).toEqual([
        ["2025-06-03", "20"],
        ["2025-06-04", "30"],
      ]);
      expect(seen.days.some((d) => d.day === "unknown")).toBe(false);
      expect(seen.period).toContain("2025-06-01 – 2025-06-30");
      expect(seen.mock).toBe(
        "Verdicts are from a mock judge and are placeholders.",
      );
      // The page opens with its plain headline sentence.
      expect(seen.headline).toMatch(/^\d+ of 50 conversations met every rule/u);
      expect(seen.title).toBe("Outcome report, June 2025");
      expect(seen.covers).toContain("This report covers the 50 conversations");
      expect(seen.order).toBe(true);
    });

    it("live pins draw the same days and no mock-judge section; the mark is absent without a pin too", async () => {
      for (const kind of ["live", "none"] as const) {
        const { bundle, options } = await caseSet(() => kind);
        const seen = await open(bundle, options);
        expect(seen.days.map((d) => d.day)).toEqual([
          "2025-06-03",
          "2025-06-04",
        ]);
        expect(seen.mock).toBeNull();
      }
    });

    it("mixed mock, live and recomputed pins still show the mark; a pin whose digest does not match its body does not", async () => {
      const kinds: StatedPin[] = ["mock", "live", "none"];
      const mixed = await caseSet((i) => kinds[i % 3]!);
      expect((await open(mixed.bundle, mixed.options)).mock).not.toBeNull();
      const mismatch = await caseSet(() => "mismatch");
      expect((await open(mismatch.bundle, mismatch.options)).mock).toBeNull();
    });

    it("a report.sh Result (claims citing disclosed reports) is drawn as before: its reports' day, no case-set period", async () => {
      const source = JSON.parse(
        readFileSync(
          resolve(
            process.cwd(),
            "test",
            "testdata",
            "outcome-report-bundle.json",
          ),
          "utf8",
        ),
      ) as Obj;
      const { bundle } = await sealEvidenceBundle(source);
      const seen = await open(bundle, undefined);
      expect(seen.days.map((d) => [d.day, d.total])).toEqual([
        ["2026-09-23", "50"],
      ]);
      expect(seen.period).toBeNull();
      expect(seen.mock).toBeNull();
    });
  },
);
