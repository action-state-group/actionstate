// SPDX-License-Identifier: Apache-2.0
// Each report's first screen and its informational rules (capsule-viewer#1044,
// #1163), in a browser at phone and desktop width: the top
// card says its sealed figures count informational rules, an informational
// rule's Not met link says so, a must-have rule's does not, and each link
// still lands on its claim.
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
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { DEFAULT_PACKS } from "../src/contract-report-wording.js";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const testdata = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8");

type Source = {
  extensions: Record<string, unknown>;
  root: string;
  disclosures: Record<
    string,
    {
      agent_input: {
        claims: { id: string; verdict: string; requirement_ref: string }[];
        aggregate: { buckets: Record<string, string[]> };
      };
    }
  >;
};

const json = (...parts: string[]): Source =>
  JSON.parse(testdata(...parts)) as Source;

async function optedIn(source: Source): Promise<unknown> {
  source.extensions = {
    ...source.extensions,
    "contract-report/v1": {},
  };
  return (await sealEvidenceBundle(source)).bundle;
}

// The generic fixture's one Not met rule is the informational one. A
// must-have rule's claim is made Not met beside it (its sealed bucket moved
// with it), so a label on the wrong row shows. The fixture is unsigned.
function generic(): Source {
  const source = json("result-root-bundle.json");
  const { claims, aggregate } = source.disclosures[source.root]!.agent_input;
  const claim = claims.find((c) => c.requirement_ref === "req-1")!;
  claim.verdict = "not_met";
  aggregate.buckets.met = aggregate.buckets.met!.filter(
    (id) => id !== claim.id,
  );
  aggregate.buckets.not_met = [...(aggregate.buckets.not_met ?? []), claim.id];
  return source;
}

// Unsigned, with two Not met requirements: one made informational, one not.
const compliance = async (): Promise<unknown> =>
  (await sealEvidenceBundle(json("compliance-bundle.json"))).bundle;
const complianceContract = JSON.stringify({
  id: "eu-ai-act-obligations",
  version: "0.1.0",
  requirements: [
    { id: "art5.no_manipulation_or_deception", tier: "must_have" },
    { id: "art50.disclosure_clear_or_obvious", tier: "informational" },
  ],
});

const contractFile = (name: string): string => testdata("contracts", name);
const genericContract = JSON.stringify({
  id: "ec:airline-week:2026-09-14",
  version: "1",
  requirements: [
    { id: "req-1", tier: "must_have" },
    { id: "req-2", tier: "informational" },
  ],
});

/** Each report page: its bundle, its contract, its pack's sentence, and the rows whose link says Informational. */
const PAGES = [
  {
    name: "Outcomes",
    bundle: async () => json("show-evidence", "monthly-outcome.bundle.json"),
    contract: contractFile("example-support-outcomes.json"),
    note: DEFAULT_PACKS.lines.entries["lines.rtier.sealed-note"],
    informational: ["resolution.right_change"],
  },
  {
    name: "EU AI Act",
    bundle: compliance,
    contract: complianceContract,
    note: DEFAULT_PACKS.groups.entries["groups.rtier.sealed-note"],
    informational: ["art50.disclosure_clear_or_obvious"],
  },
  {
    name: "EU AI Act, contract-report/v1",
    bundle: async () => optedIn((await compliance()) as Source),
    contract: complianceContract,
    note: DEFAULT_PACKS.groups.entries["groups.rtier.sealed-note"],
    informational: ["art50.disclosure_clear_or_obvious"],
  },
  {
    name: "generic",
    bundle: () => optedIn(generic()),
    contract: genericContract,
    note: DEFAULT_PACKS.generic.entries["generic.rtier.sealed-note"],
    informational: ["req-2"],
  },
];

describe.skipIf(executablePath === undefined)(
  "informational rules on a report's first screen, in a browser (#1044, #1163)",
  () => {
    let browser: Browser;
    let directory: string;
    const pages = new Map<string, string>();

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1044-"));
      const result = await build({
        entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
        bundle: true,
        format: "iife",
        globalName: "EvidenceGraph",
        write: false,
      });
      for (const [at, report] of PAGES.entries()) {
        const options = {
          contract: {
            text: report.contract,
            sha256: createHash("sha256").update(report.contract).digest("hex"),
          },
        };
        const path = join(directory, `page-${at}.html`);
        writeFileSync(
          path,
          emitEvidenceGraphHtml(
            await report.bundle(),
            result.outputFiles[0]!.text,
            {
              bootstrap: `EvidenceGraph.renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
            },
          ),
        );
        pages.set(report.name, path);
      }
      browser = await launchChromium({ executablePath: executablePath! });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    for (const report of PAGES)
      for (const width of [393, 1280])
        it(`${report.name} at ${width} px: the card says it once, only the informational link is labelled, and each link lands on its claim`, async () => {
          const context = await browser.newContext({
            viewport: { width, height: 900 },
          });
          const page = await context.newPage();
          try {
            await page.goto(pathToFileURL(pages.get(report.name)!).href);
            await page.waitForSelector(".counts-failed a[href]");
            await page.waitForSelector('[data-sealed-counts="informational"]');
            expect(await page.locator("[data-refusal]").count()).toBe(0);
            const note = page.locator('[data-sealed-counts="informational"]');
            expect(await note.count()).toBe(1);
            expect(await note.textContent()).toBe(report.note);
            // On the first screen: the whole sentence, before any scroll.
            const box = (await page
              .locator('.cv-strip [data-sealed-counts="informational"]')
              .boundingBox())!;
            expect(box.y).toBeGreaterThanOrEqual(0);
            expect(box.y + box.height).toBeLessThanOrEqual(900);
            const links = page.locator(".counts-failed a");
            const texts = await links.allTextContents();
            expect(texts.length).toBeGreaterThan(1);
            const labelled = await links.evaluateAll((all) =>
              all
                .filter((a) => a.textContent!.includes("Informational"))
                .map((a) => {
                  const row = document.getElementById(
                    a.getAttribute("href")!.slice(1),
                  )!;
                  return (
                    row.dataset.rule ?? row.dataset.criterion ?? row.dataset.row
                  );
                }),
            );
            expect(labelled).toEqual(report.informational);
            for (let at = 0; at < texts.length; at++) {
              await page.evaluate(() =>
                (document.activeElement as HTMLElement | null)?.blur(),
              );
              const link = links.nth(at);
              const id = (await link.getAttribute("href"))!.slice(1);
              await link.click();
              await page.waitForFunction((row) => {
                const claim = (document.activeElement as HTMLElement | null)
                  ?.dataset.claimRef;
                const claims = JSON.parse(
                  document.getElementById(row)!.dataset.notMetClaims!,
                ) as { id: string }[];
                return claims.some((c) => c.id === claim);
              }, id);
            }
            expect(
              await page.evaluate(() => document.documentElement.scrollWidth),
            ).toBe(width);
          } finally {
            await context.close();
          }
        }, 120_000);
  },
);
