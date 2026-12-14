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
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import {
  CASE_SET_ID,
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// The case-set page findings of the standing tester's hand runs of
// evidencebook-skills PR 749, as Sherlock2 decided them
// (buzz://message?channel=054513b2-0a66-4c1e-885e-2af75c56233c&id=5db97978aa43941869057dbf252dae2c37f935835dde5263e6c3ed8454a8dffa):
// conversation tiles open the module's part (#887), the legend comes last
// (#887), out-of-scope words that do not read as "not applicable" (#891),
// requirements out of scope in every session folded into one line (#892),
// one word for the not-met count (#892), the EU header naming requirements
// and obligations together (#888). Each is checked on the airline (lines)
// and EU (groups) case-set pages at 393 and 1280 px, and a report.sh page of
// each pack keeps its layout.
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

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/**
 * The EU fixture with out-of-scope claims: art50.disclosure_before_first_turn
 * is out of scope in both sessions (folds), art5 in one session only (keeps
 * its row), and art26.allowed_action_rules is out of scope but not yet in
 * force (stays in the readiness section, never folded). The aggregate is
 * recomputed from the claims, as the producer seals it.
 */
function euWithOutOfScope(onlySession?: string): Obj {
  const source = testdata("compliance-bundle.json");
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  // One session only: keep that session's claims (the rest of the bundle
  // stays, uncited).
  if (onlySession !== undefined)
    doc.claims = (doc.claims as Obj[]).filter((c) =>
      String(c.id).startsWith(`${onlySession}::`),
    );
  const claims = doc.claims as Obj[];
  for (const claim of claims) {
    const ref = claim.requirement_ref as string;
    const id = claim.id as string;
    const oos =
      ref === "art50.disclosure_before_first_turn" ||
      ref === "art26.allowed_action_rules" ||
      (ref === "art5.no_manipulation_or_deception" &&
        id.startsWith("tau2:airline:task-0"));
    if (
      ref === "art50.disclosure_before_first_turn" ||
      ref === "art26.allowed_action_rules" ||
      ref === "art5.no_manipulation_or_deception"
    )
      claim.out_of_scope_allowed = true;
    if (oos) {
      claim.verdict = "out_of_scope";
      claim.sufficiency = "SATISFIED";
      (claim.presentation as Obj).status = "SATISFIED";
    }
    if (ref === "art26.allowed_action_rules") claim.applies_from = "2027-01-01";
  }
  const inForce = claims.filter((c) => c.applies_from === undefined);
  const ids = (verdict: string): string[] =>
    inForce.filter((c) => c.verdict === verdict).map((c) => c.id as string);
  const coverage = (doc.aggregate as Obj).coverage as Obj;
  doc.aggregate = {
    coverage: {
      evaluated_population: inForce.length,
      excluded_not_applicable: coverage.excluded_not_applicable,
      unknown_count: 0,
      not_yet_in_force: claims.length - inForce.length,
    },
    buckets: {
      met: ids("met"),
      not_met: ids("not_met"),
      not_evaluable: ids("not_evaluable"),
      out_of_scope: ids("out_of_scope"),
    },
  };
  return source;
}

interface Seen {
  readonly refusal: string | null;
  readonly violations: readonly string[];
  readonly overflow: boolean;
  /** The order of the page's parts, each true when it comes before the next. */
  readonly order: Readonly<Record<string, boolean>>;
  readonly tiles: {
    readonly unit: string | null;
    readonly total: string | null;
    readonly items: readonly {
      status: string;
      count: string;
      text: string;
    }[];
  };
  /** The EU page's four tiles (#943), each `data-tile` to its figure. */
  readonly euTiles: Readonly<Record<string, string>>;
  readonly headline: string | null;
  readonly strip: string | null;
  readonly legendDrawn: boolean;
  readonly fold: {
    readonly text: string | null;
    readonly items: readonly string[];
    readonly evidence: readonly {
      readonly for: string | null;
      readonly cites: number;
      readonly listed: number;
      readonly cited: readonly string[];
    }[];
  };
  readonly rows: readonly string[];
  readonly rowText: Readonly<Record<string, string>>;
  readonly notMetLinks: readonly string[];
  readonly sub: string | null;
  readonly lede: string | null;
}

describe.skipIf(executablePath === undefined)(
  "the case-set page as Sherlock2 decided it, in a browser",
  () => {
    let browser: Browser;
    let directory: string;
    let runtime: string;
    let count = 0;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-caseset-fixes-"));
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
      options: Obj,
      width: number,
    ): Promise<Seen> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, runtime, {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
        }),
      );
      const context = await browser.newContext({
        viewport: { width, height: 900 },
      });
      const page = await context.newPage();
      const violations: string[] = [];
      page.on("console", (m) => {
        if (/Content Security Policy/u.test(m.text()))
          violations.push(m.text());
      });
      await page.goto(pathToFileURL(file).href);
      await page.waitForSelector("[data-verify][data-verdict]", {
        state: "attached",
      });
      await page.waitForFunction(
        () =>
          document.querySelector("[data-refusal]") !== null ||
          document.querySelector('[data-section="report-proofs"]') !== null,
      );
      const seen = await page.evaluate(() => {
        const at = (selector: string): Element | null =>
          document.querySelector(selector);
        const text = (selector: string): string | null =>
          at(selector)?.textContent?.replace(/\s+/gu, " ").trim() ?? null;
        const before = (a: string, b: string): boolean => {
          const x = at(a);
          const y = at(b);
          return (
            x !== null &&
            y !== null &&
            (x.compareDocumentPosition(y) &
              Node.DOCUMENT_POSITION_FOLLOWING) !==
              0
          );
        };
        const tiles = at('[data-surface="case-tiles"]') as HTMLElement | null;
        const legend = at('[data-legend="words-and-toggles"]');
        // No section of the page follows the legend but Technical details (#693) and the closing line.
        // The legend waits in the proofs drawer until it is opened (#1282).
        const legendDrawn = legend !== null;
        const rows = [
          ...document.querySelectorAll<HTMLElement>(
            '[data-rows="summary"] tr.test',
          ),
        ];
        return {
          refusal: text("[data-refusal]"),
          overflow:
            document.documentElement.scrollWidth >
            document.documentElement.clientWidth,
          order: {
            "headline<strip": before("p.headline", "[data-core-strip]"),
            "banner<strip": before("[data-verify]", "[data-core-strip]"),
            "headline<banner": before("p.headline", "[data-verify]"),
            "banner<tiles": before(
              "[data-verify]",
              '[data-surface="case-tiles"]',
            ),
            "tiles<title": before(
              '[data-surface="case-tiles"]',
              "h1.inv-title, .l0-card .hd h1",
            ),
            "title<eu-tiles": before(
              ".l0-card .hd h1",
              '[data-section="tiles"]',
            ),
          },
          euTiles: Object.fromEntries(
            [
              ...document.querySelectorAll<HTMLElement>(
                '[data-section="tiles"] [data-tile]',
              ),
            ].map((t) => [
              t.dataset.tile!,
              t.querySelector(".v")?.textContent?.trim() ?? "",
            ]),
          ),
          tiles: {
            unit: tiles?.dataset.unit ?? null,
            total: tiles?.dataset.total ?? null,
            items: [
              ...(tiles?.querySelectorAll<HTMLElement>(".case-tile") ?? []),
            ].map((t) => ({
              status: t.dataset.status!,
              count: t.dataset.count!,
              // The figure, then its caption, as a reader reads the tile.
              text: [t.querySelector("b"), t.querySelector(".case-tile-cap")]
                .map((n) => n?.textContent?.replace(/\s+/gu, " ").trim() ?? "")
                .join(" "),
            })),
          },
          headline: text("p.headline"),
          strip: text("[data-core-strip]"),
          legendDrawn,
          fold: {
            text: text('[data-folded="out-of-scope"] p'),
            items: [
              ...document.querySelectorAll<HTMLElement>(
                '[data-folded="out-of-scope"] > ul > li',
              ),
            ].map((li) => li.dataset.criterion!),
            // Each folded name keeps the action that opens its sessions'
            // records: the claims it stands for and the records they cite.
            evidence: [
              ...document.querySelectorAll<HTMLElement>(
                '[data-folded="out-of-scope"] > ul > li',
              ),
            ].map((li) => {
              const action = li.querySelector<HTMLElement>(
                "[data-evidence-for]",
              );
              return {
                for: action?.dataset.evidenceFor ?? null,
                cites: (action?.dataset.cites ?? "").split(" ").filter(Boolean)
                  .length,
                listed: action?.querySelectorAll("li[data-cited]").length ?? 0,
                cited: [
                  ...(action?.querySelectorAll<HTMLElement>("li[data-cited]") ??
                    []),
                ].map((item) => item.dataset.cited!),
              };
            }),
          },
          rows: rows.map((r) => r.dataset.criterion!),
          rowText: Object.fromEntries(
            rows.map((r) => [
              r.dataset.criterion!,
              r.textContent!.replace(/\s+/gu, " ").trim(),
            ]),
          ),
          notMetLinks: [
            ...document.querySelectorAll<HTMLElement>(
              "[data-core-counts] a, .cv-counts a",
            ),
          ].map((a) => a.textContent!.replace(/\s+/gu, " ").trim()),
          sub: text(".l0-card .hd .sub:not(.headline)"),
          lede: text('[data-section="summary"] p.lede'),
        };
      });
      await context.close();
      return { ...seen, violations };
    }

    /** The airline case-set page (lines) and the option the builder passes, two source days. */
    async function airline(): Promise<{ bundle: unknown; options: Obj }> {
      const source = testdata("outcome-report-bundle.json");
      const conversations = conversationsOf(source);
      makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      for (const [i, c] of conversations.entries())
        caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-03" : "2025-06-04";
      return { bundle, options: { caseDays } };
    }

    /** The EU case-set page (groups), sealed without a period and given no days: still a case set. */
    async function eu(): Promise<{
      bundle: unknown;
      options: Obj;
      ids: Readonly<Record<string, string>>;
    }> {
      const source = euWithOutOfScope();
      makeCaseSet(source);
      const { bundle, ids } = await sealEvidenceBundle(source);
      return { bundle, options: {}, ids };
    }

    for (const width of [393, 1280]) {
      it(`airline case-set page at ${width} px: conversation tiles after the opening line, then the title; the legend waits in the proofs drawer`, async () => {
        const { bundle, options } = await airline();
        const seen = await open(bundle, options, width);
        expect(seen.refusal).toBeNull();
        expect(seen.violations).toEqual([]);
        expect(seen.overflow).toBe(false);
        // The opening line comes first, then the banner, then the core strip
        // (presentation contract 9.1, #1282); the tiles open the module's
        // part, before the title.
        expect(seen.order).toEqual({
          "headline<strip": true,
          "banner<strip": true,
          "headline<banner": true,
          "banner<tiles": true,
          "tiles<title": true,
          // The Outcomes page has no EU tiles (#943).
          "title<eu-tiles": false,
        });
        // The tiles count conversations, each of the 50, by the statuses
        // the opening line counts.
        expect(seen.tiles.unit).toBe("conversations");
        expect(seen.tiles.total).toBe("50");
        const tiles = new Map(seen.tiles.items.map((t) => [t.status, t]));
        expect(tiles.get("resolved")!.text).toMatch(
          /^\d+ Resolved · of 50 conversations$/u,
        );
        expect(tiles.get("missed")!.text).toMatch(
          /^\d+ Missed · of 50 conversations$/u,
        );
        const resolved = tiles.get("resolved")!.count;
        const missed = tiles.get("missed")!.count;
        expect(seen.headline).toContain(
          `${resolved} of 50 conversations met every rule`,
        );
        expect(seen.headline).toContain(`${missed} missed at least one.`);
        // Only a status some conversation has gets a tile beyond the two.
        for (const t of seen.tiles.items)
          if (t.status !== "resolved" && t.status !== "missed")
            expect(Number(t.count)).toBeGreaterThan(0);
        expect(seen.tiles.items.reduce((n, t) => n + Number(t.count), 0)).toBe(
          50,
        );
        expect(seen.legendDrawn).toBe(false);
        // The strip's words (#891).
        // The summary line names its count as not applicable with no verdict
        // (#1494); "did not apply" is gone from the strip, so it cannot read
        // as the Out of scope card's "did not arise".
        expect(seen.strip).toContain("not applicable, no verdict");
        expect(seen.strip).not.toContain("did not apply");
        expect(seen.strip).not.toContain("excluded as not applicable");
      }, 90000);

      it(`EU case-set page at ${width} px: session tiles, header and lede, out of scope folded, one word for Not met`, async () => {
        const { bundle, options, ids } = await eu();
        const seen = await open(bundle, options, width);
        expect(seen.refusal).toBeNull();
        expect(seen.violations).toEqual([]);
        expect(seen.overflow).toBe(false);
        // The EU page's tiles (#943) follow its header card: sessions,
        // human agreement (the evaluations sit in By obligation, #1282), (not stated: this Result
        // carries no `x-human-regrades`) and the bundle's sealed records.
        expect(seen.order).toMatchObject({
          "headline<strip": true,
          "banner<strip": true,
          "headline<banner": true,
          "title<eu-tiles": true,
        });
        expect(seen.tiles.items).toEqual([]);
        expect(seen.euTiles).toEqual({
          sessions: "2",
          agreement: "not stated",
          records: String((bundle as { records: unknown[] }).records.length),
        });
        expect(seen.headline).toContain(
          "0 of 2 conversations met every requirement",
        );
        expect(seen.headline).toContain("2 did not meet at least one.");
        expect(seen.legendDrawn).toBe(false);
        // Out of scope (#891): its own words, still counted in the sealed
        // evaluations, and the contract line without "switch".
        expect(seen.strip).toContain("Out of scope (did not arise)");
        // #1494: the line's count is worded as what it counts (this fixture
        // seals one), beside a nonzero Out of scope card.
        expect(seen.strip).toContain("1 not applicable, no verdict");
        expect(seen.strip).toMatch(/[1-9]\d*Out of scope \(did not arise\)/u);
        expect(seen.strip).not.toContain("did not apply");
        expect(seen.strip).toContain(
          "Which dates each rule applies from, and which rules may be judged out of scope, come from the producer's copy of the contract; this page does not re-check them.",
        );
        expect(seen.strip).not.toContain("switch");
        // Only the requirement out of scope in every session folds; the one
        // out of scope in one session keeps its row; the one not yet in force
        // stays in the readiness section (#892).
        expect(seen.fold.text).toBe(
          "1 requirement was out of scope (did not arise) in all 2 conversations:",
        );
        expect(seen.fold.items).toEqual(["art50.disclosure_before_first_turn"]);
        expect(seen.fold.evidence).toHaveLength(1);
        expect(seen.fold.evidence[0]!.for).toBe(
          "test:art50.disclosure_before_first_turn:out-of-scope",
        );
        expect(seen.fold.evidence[0]!.cites).toBeGreaterThan(0);
        expect(seen.fold.evidence[0]!.listed).toBe(
          seen.fold.evidence[0]!.cites,
        );
        // The records the folded name's claims cite: each session's case
        // record and the case set, nothing else.
        expect([...seen.fold.evidence[0]!.cited].sort()).toEqual(
          [
            ids[caseBundleId("tau2:airline:task-0:trial-0")]!,
            ids[caseBundleId("tau2:airline:task-1:trial-0")]!,
            ids[CASE_SET_ID]!,
          ].sort(),
        );
        expect(seen.rows).not.toContain("art50.disclosure_before_first_turn");
        expect(seen.rows).toContain("art5.no_manipulation_or_deception");
        expect(seen.rows).toContain("art26.allowed_action_rules");
        // One word for one count (#892): the row and the Not met list.
        expect(seen.rowText["art5.no_manipulation_or_deception"]).toContain(
          "1 Not met",
        );
        expect(seen.notMetLinks.some((l) => l.endsWith("1 Not met"))).toBe(
          true,
        );
        expect(Object.values(seen.rowText).join(" ")).not.toMatch(
          /exceptions?/u,
        );
        // Requirements and obligations named together (#888).
        expect(seen.sub).toMatch(/\d+ requirements? under \d+ obligations?/u);
        expect(seen.lede).toContain(
          "the conversations where it was not met, could not be verified or could not decide",
        );
      }, 90000);
    }

    it("a page with 0 not applicable and out-of-scope claims names each count in its own words (#1494)", async () => {
      const source = euWithOutOfScope();
      const coverage = (
        (((source.disclosures as Obj).result as Obj).agent_input as Obj)
          .aggregate as Obj
      ).coverage as Obj;
      coverage.excluded_not_applicable = 0;
      makeCaseSet(source);
      const { bundle } = await sealEvidenceBundle(source);
      const seen = await open(bundle, {}, 1280);
      expect(seen.refusal).toBeNull();
      expect(seen.strip).toContain("0 not applicable, no verdict");
      expect(seen.strip).toMatch(/[1-9]\d*Out of scope \(did not arise\)/u);
      expect(seen.strip).not.toContain("did not apply");
    }, 90000);

    it('an EU case set of one session folds into "the only session", never "all 1 conversation"', async () => {
      const source = euWithOutOfScope("tau2:airline:task-0:trial-0");
      makeCaseSet(source);
      const { bundle } = await sealEvidenceBundle(source);
      const seen = await open(bundle, {}, 393);
      expect(seen.refusal).toBeNull();
      expect(seen.violations).toEqual([]);
      expect(seen.euTiles.sessions).toBe("1");
      // art50 and art5 are both out of scope in task 0, its only session.
      expect(seen.fold.text).toBe(
        "2 requirements were out of scope (did not arise) in the only conversation:",
      );
      expect([...seen.fold.items].sort()).toEqual([
        "art5.no_manipulation_or_deception",
        "art50.disclosure_before_first_turn",
      ]);
    }, 90000);

    it("report.sh pages keep their layout: no tiles, no legend before the drawer opens, no fold", async () => {
      for (const name of [
        "outcome-report-bundle.json",
        "compliance-bundle.json",
      ]) {
        const source =
          name === "compliance-bundle.json"
            ? euWithOutOfScope()
            : testdata(name);
        const { bundle } = await sealEvidenceBundle(source);
        // No days, and a day keyed to no case record of this Result: neither
        // makes an ordinary report a case set.
        for (const options of [
          {},
          { caseDays: { "no-such-record": "2025-06-03" } },
        ]) {
          const seen = await open(bundle, options, 1280);
          expect(seen.refusal).toBeNull();
          expect(seen.tiles.items).toEqual([]);
          expect(seen.legendDrawn).toBe(false);
          expect(seen.fold.items).toEqual([]);
          if (name === "compliance-bundle.json")
            expect(seen.rows).toContain("art50.disclosure_before_first_turn");
        }
      }
    }, 180000);
  },
);
