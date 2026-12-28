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
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { emitEvidenceGraphHtml } from "./helpers/eu-build.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
  nestCases,
  statePins,
  transcriptOf,
  type CaseFault,
  type NestedOptions,
  type StatedPin,
} from "./helpers/case-set.js";
import {
  buildResultRoot,
  buildVerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { reportContradicts, withNestedCases } from "../src/case-nested.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { openAll } from "./helpers/layout-checks.js";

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
  /** What By day / week says with no producer calendar (capsule-viewer#801): never a day inferred. */
  readonly dayNone: string | null;
  /** Claims By day / week lists under "Not dated". */
  readonly undated: string | null;
  readonly period: string | null;
  readonly mock: string | null;
  readonly headline: string | null;
  readonly title: string | null;
  /** The headline sentence comes first (section 6.2), then the title, the calendar, the pack card, then the coverage paragraph. */
  readonly order: boolean;
  readonly covers: string | null;
  /** Every h1 on the page, in order. */
  readonly h1s: readonly (string | null)[];
  /** The header's h1 stands before the headline sentence. */
  readonly headingFirst: boolean;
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
      try {
        const page = await context.newPage();
        const violations: string[] = [];
        page.on("console", (m) => {
          if (/Content Security Policy/u.test(m.text()))
            violations.push(m.text());
        });
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector("[data-viewset]", { state: "attached" });
        const seen = await page.evaluate(() => {
          const text = (selector: string): string | null =>
            document.querySelector(selector)?.textContent ?? null;
          // By day / week, as a reader opens it.
          document
            .querySelector<HTMLInputElement>(
              '[data-viewset] [data-view-pick] input[value="day"]',
            )!
            .click();
          return {
            dayNone: text('[data-view-panel="day"] [data-view-none="day"]'),
            undated:
              document.querySelector<HTMLElement>(
                '[data-view-panel="day"] [data-group="undated"]',
              )?.dataset.groupClaims ?? null,
            period: text('[data-section="meta"] [data-period]'),
            mock: text('[data-section="mock-judge"]'),
            headline: text("p.headline"),
            title: text("h1.inv-title"),
            covers: text("[data-covers]"),
            h1s: [...document.querySelectorAll("h1")].map((h) => h.textContent),
            headingFirst: (() => {
              const h1 = document.querySelector(
                "header[data-presentation=header] h1",
              );
              const headline = document.querySelector("p.headline");
              return (
                h1 !== null &&
                headline !== null &&
                (h1.compareDocumentPosition(headline) &
                  Node.DOCUMENT_POSITION_FOLLOWING) !==
                  0
              );
            })(),
            order: (() => {
              const at = (selector: string): Element | null =>
                document.querySelector(selector);
              const before = (a: Element | null, b: Element | null): boolean =>
                a !== null &&
                b !== null &&
                (a.compareDocumentPosition(b) &
                  Node.DOCUMENT_POSITION_FOLLOWING) !==
                  0;
              // The sample's order (capsule-viewer#887): the conversation
              // tiles, the title, the pack card, what happened, then Day by day
              // (its step 4); the legend waits in the proofs drawer.
              return (
                before(at('[data-surface="case-tiles"]'), at("h1.inv-title")) &&
                before(
                  at("h1.inv-title"),
                  at('[data-section="meta"] .party'),
                ) &&
                before(
                  at('[data-section="meta"] .party'),
                  at("[data-covers]"),
                ) &&
                before(at("[data-covers]"), at('[data-section="lines"]')) &&
                before(
                  at('[data-section="lines"]'),
                  at('[data-section="footnotes"]'),
                ) &&
                // The legend waits in the proofs drawer (#1282).
                at('[data-legend="words-and-toggles"]') === null
              );
            })(),
          };
        });
        return { ...seen, violations };
      } finally {
        await context.close();
      }
    }

    /** A case-set page's bundle and the option the builder passes, two source days. */
    async function caseSet(
      kind: (i: number) => StatedPin,
      change: (source: Obj) => void = () => {},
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
      change(source);
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      // 2025-06-03 23:30 at UTC-5 is 2025-06-04 04:30Z: the builder's UTC day.
      for (const [i, c] of conversations.entries())
        caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-03" : "2025-06-04";
      return { bundle, options: { caseDays } };
    }

    // The page's own Day by day was retired (capsule-viewer#801): with no
    // checked day calendar passed, By day / week dates no conversation, and
    // lists every claim under "Not dated".
    it("dates no conversation without a day calendar, and draws the period of the case set and the mock-judge section for mock pins", async () => {
      const { bundle, options } = await caseSet(() => "mock");
      const seen = await open(bundle, options);
      expect(seen.violations).toEqual([]);
      expect(seen.dayNone).toBe(
        "Days not recorded: this report came with no day calendar, so its conversations are not dated.",
      );
      expect(Number(seen.undated)).toBeGreaterThan(0);
      expect(seen.period).toContain("2025-06-01 – 2025-06-30");
      expect(seen.mock).toBe(
        "Verdicts are from a mock judge and are placeholders.",
      );
      // The mock judge's counts say so in the headline itself
      // (evidencebook-skills#965): they never read as findings.
      expect(seen.headline).toMatch(
        /^Mock judge: \d+ of 50 conversations met every rule/u,
      );
      expect(seen.title).toBe("Outcome report: conversations of June 2025");
      expect(seen.covers).toContain("This report covers the 50 conversations");
      expect(seen.order).toBe(true);
    });

    // capsule-viewer#868: the header title is the page's one title, through
    // either module that draws the lines report.
    for (const [entry, card] of [
      ["the card's module", true],
      ["the contract report module", false],
    ] as const)
      it(`takes the header title as the page's one heading, before the headline, through ${entry}; a blank one leaves the report's own`, async () => {
        for (const title of ["Airline support outcomes", "  "]) {
          const { bundle, options } = await caseSet(
            () => "live",
            (source) => {
              const extensions = source.extensions as Obj;
              extensions["presentation/v1"] = { title };
              if (!card) extensions["contract-report/v1"] = {};
            },
          );
          const seen = await open(bundle, options);
          expect(seen.violations).toEqual([]);
          if (title.trim() === "") {
            expect(seen.title).toBe(
              "Outcome report: conversations of June 2025",
            );
            expect(seen.headingFirst).toBe(false);
          } else {
            expect(seen.title).toBeNull();
            expect(seen.h1s).toEqual([title]);
            expect(seen.headingFirst).toBe(true);
          }
        }
      });

    it("live pins draw no mock-judge section; the mark is absent without a pin too", async () => {
      for (const kind of ["live", "none"] as const) {
        const { bundle, options } = await caseSet(() => kind);
        const seen = await open(bundle, options);
        expect(seen.mock).toBeNull();
        // A non-mock headline is the plain sentence (evidencebook-skills#965).
        expect(seen.headline).toMatch(
          /^\d+ of 50 conversations met every rule/u,
        );
      }
    });

    it("mixed mock, live and recomputed pins still show the mark; a pin whose digest does not match its body does not", async () => {
      const kinds: StatedPin[] = ["mock", "live", "none"];
      const mixed = await caseSet((i) => kinds[i % 3]!);
      expect((await open(mixed.bundle, mixed.options)).mock).not.toBeNull();
      // Only some verdicts are a mock's: the core strip says "some"; the
      // headline is not prefixed.
      expect((await open(mixed.bundle, mixed.options)).headline).toMatch(
        /^\d+ of 50 conversations/u,
      );
      const mismatch = await caseSet(() => "mismatch");
      expect((await open(mismatch.bundle, mismatch.options)).mock).toBeNull();
    });

    interface Deep {
      readonly text: string;
      /** Each conversation's own text, after every toggle is open. */
      readonly conversation: Readonly<Record<string, string>>;
      readonly proofs: Readonly<Record<string, string>>;
      readonly violations: readonly string[];
      /** Whether a month page was drawn in front of the record. */
      readonly month: boolean;
      /** Whether the ordinary first screen was drawn. */
      readonly firstScreen: boolean;
      /** In-page links whose target is not on the page. */
      readonly deadLinks: readonly string[];
    }

    /**
     * Opens everything a reader can open on `page`: each conversation list
     * (a button, or a rule row that opens its sessions), every toggle, and
     * every body still pending (`openAll`), until a round finds nothing left
     * to open or build. It waits on the page's own
     * state, never on a fixed time, so a case that withholds its content (it
     * still builds a body that says so) ends the rounds like any other.
     * Returns the cases whose body a round found still pending.
     */
    async function openEverything(page: Page): Promise<string[]> {
      const lazyPending = new Set<string>();
      // A spot check's toggle is drawn inside its case's body, which the
      // page builds only when the case's toggle opens (deferBody in
      // report-levels.ts) or the page prints, so a pending body hides its
      // spot check: scrolling past a case on a busy runner left one card
      // short (#968).
      // Each round opens the conversation lists, then every toggle and every
      // pending body (openAll), and the page is done once a round finds
      // nothing to open and nothing pending.
      const openRound = async (): Promise<{
        clicked: number;
        closed: number;
        pending: number;
      }> => {
        const { clicked, lazy } = await page.evaluate(() => {
          let n = 0;
          for (const b of Array.from(
            document.querySelectorAll<HTMLElement>(
              'button, summary, [aria-expanded="false"]',
            ),
          ))
            if (
              b.dataset.opened === undefined &&
              (/^Show the \d+ conversations/u.test(b.textContent ?? "") ||
                b.getAttribute("aria-expanded") === "false")
            ) {
              // Once each: a second click would close it again.
              b.dataset.opened = "";
              b.click();
              n++;
            }
          return {
            clicked: n,
            // A case body: since the fold (#963 section 6a) a case's card is
            // itself the <details> whose body is pending; another toggle's
            // own pending body is not a case's.
            lazy: Array.from(
              document.querySelectorAll(
                '[data-body="pending"]:not(details), details[data-case-card][data-body="pending"]',
              ),
              (body) => {
                const host = body.closest<HTMLElement>(
                  "[data-conversation], [data-session]",
                );
                return (
                  host?.dataset.conversation ?? host?.dataset.session ?? ""
                );
              },
            ),
          };
        });
        for (const id of lazy) lazyPending.add(id);
        return { clicked, ...(await page.evaluate(openAll)) };
      };
      for (let round = 0; round < 30; round++) {
        const left = await openRound();
        if (left.clicked === 0 && left.closed === 0 && left.pending === 0)
          break;
        // A body is built by its toggle's toggle event, which the round only
        // queued, so wait a frame for the page to run those events before the
        // next round reads the state. A page that draws no frame, such as a
        // hidden tab, would never call back, so the wait also ends after 1 s.
        await page.evaluate(
          () =>
            new Promise((r) => {
              const done = (): void => r(undefined);
              requestAnimationFrame(done);
              setTimeout(done, 1000);
            }),
        );
      }
      expect(
        await openRound(),
        "every conversation list and toggle open, every body built",
      ).toEqual({ clicked: 0, closed: 0, pending: 0 });
      return [...lazyPending].sort();
    }

    /** Open every toggle of the page and read what it then says, per conversation. */
    async function openDeep(bundle: unknown, options: Obj): Promise<Deep> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, runtime, {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
        }),
      );
      const context = await browser.newContext();
      try {
        const page = await context.newPage();
        const violations: string[] = [];
        page.on("console", (m) => {
          if (/Content Security Policy/u.test(m.text()))
            violations.push(m.text());
        });
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector("[data-viewset]", { state: "attached" });
        // Every case's body is built, the cases a test looks at among them.
        await openEverything(page);
        const seen = await page.evaluate(() => {
          const by = (selector: string, key: string): Record<string, string> =>
            Object.fromEntries(
              Array.from(
                document.querySelectorAll<HTMLElement>(selector),
                (e) => [e.dataset[key]!, (e.textContent ?? "") as string],
              ),
            );
          const dead = Array.from(
            document.querySelectorAll<HTMLAnchorElement>(
              'a[href^="#"]:not([hidden])',
            ),
            (a) => a.getAttribute("href")!,
          ).filter(
            (href) =>
              href.length > 1 &&
              document.getElementById(decodeURIComponent(href.slice(1))) ===
                null,
          );
          return {
            deadLinks: [...new Set(dead)],
            text: document.getElementById("app")!.textContent ?? "",
            conversation: by("[data-conversation]", "conversation"),
            proofs: by("[data-proofs-for]", "proofsFor"),
            firstScreen:
              document.querySelector("#app [data-first-screen]") !== null,
            month: document.querySelector("#app [class^='cv-month']") !== null,
          };
        });
        return { ...seen, violations };
      } finally {
        await context.close();
      }
    }

    /** A case-set page whose first cases carry nested case bundles. */
    async function nested(
      nest: NestedOptions,
      committedAt?: (conversation: string) => string | undefined,
      tweak?: (source: Obj) => void,
      fixture = "outcome-report-bundle.json",
    ): Promise<{
      bundle: unknown;
      options: Obj;
      cases: string[];
      ids: Readonly<Record<string, string>>;
    }> {
      const source = JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", fixture),
          "utf8",
        ),
      ) as Obj;
      const conversations = conversationsOf(source);
      makeCaseSet(
        source,
        { from: "2025-06-01", to: "2025-06-30" },
        committedAt,
      );
      await statePins(source, () => "mock");
      await nestCases(source, nest);
      tweak?.(source);
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      for (const [i, c] of conversations.entries())
        caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-03" : "2025-06-04";
      return { bundle, options: { caseDays }, cases: conversations, ids };
    }

    /** Not `toContain`: a failure must not print a whole page. */
    const has = (text: string | undefined, part: string): boolean =>
      text !== undefined && text.includes(part);
    const said = (c: string): string => transcriptOf(c)[1]!;

    /** What a page's spot checks and rule lists say, once every one is built (#940). */
    interface Spots {
      /** Each spot check: its case, and the text of its "What happened" column and of the whole card. */
      readonly spots: readonly {
        id: string;
        happened: string;
        card: string;
        /** The whole case card the spot check is in. */
        whole: string;
      }[];
      /** Each spot-check toggle, and whether its card was built. */
      readonly toggles: number;
      /** Each conversation fold: its case and its text. */
      readonly folds: readonly { id: string; text: string }[];
      /** Each rule of the Outcomes "What was checked" block: its `<check>.<criterion>` id, its tier line and its text. */
      readonly terms: readonly { id: string; tier: string; text: string }[];
      /** Each rule of the EU AI Act obligation detail: its criterion id and text. */
      readonly obligations: readonly { id: string; text: string }[];
      readonly obligationSection: string;
      /** The cases whose body a round found still pending, before it built them. */
      readonly lazyPending: readonly string[];
      readonly violations: readonly string[];
    }

    /**
     * Open every spot check of a page, the Outcomes or the EU AI Act one:
     * open each conversation list (a button, or a rule row that opens its
     * sessions), every toggle, and build every body the page builds only
     * near the view (`openAll`), until nothing is left to open or build.
     * With `unseen`, the page's IntersectionObserver never reports a case
     * near the view, as on a runner that draws no frame while it scrolls.
     */
    async function openSpotChecks(
      bundle: unknown,
      options: Obj,
      unseen = false,
    ): Promise<Spots> {
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, runtime, {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
        }),
      );
      const context = await browser.newContext();
      try {
        const page = await context.newPage();
        if (unseen)
          await page.addInitScript(() => {
            // Observes, never calls back: no case ever comes near the view.
            window.IntersectionObserver = class {
              observe(): void {}
              unobserve(): void {}
              disconnect(): void {}
              takeRecords(): IntersectionObserverEntry[] {
                return [];
              }
            } as unknown as typeof IntersectionObserver;
          });
        const violations: string[] = [];
        page.on("console", (m) => {
          if (/Content Security Policy/u.test(m.text()))
            violations.push(m.text());
        });
        await page.goto(pathToFileURL(file).href);
        // The blocks below the header are built when their toggles open, so
        // the page is ready once it has drawn any section.
        await page.waitForSelector("#app [data-section]", {
          state: "attached",
        });
        const lazyPending = await openEverything(page);
        const seen = await page.evaluate(() => {
          const text = (e: Element | null): string => e?.textContent ?? "";
          const hostOf = (e: Element): string => {
            const host = e.closest<HTMLElement>(
              "[data-conversation], [data-session]",
            );
            return host?.dataset.conversation ?? host?.dataset.session ?? "";
          };
          return {
            toggles: document.querySelectorAll('[data-section="spot-check"]')
              .length,
            folds: Array.from(
              document.querySelectorAll('[data-section="conversation"]'),
              (f) => ({ id: hostOf(f), text: text(f) }),
            ),
            spots: Array.from(
              document.querySelectorAll("[data-spot-check]"),
              (card) => {
                const host = card.closest<HTMLElement>(
                  "[data-conversation], [data-session]",
                );
                return {
                  id: host?.dataset.conversation ?? host?.dataset.session ?? "",
                  happened: text(
                    card.querySelector('[data-column="happened"]'),
                  ),
                  card: text(card),
                  whole: text(host),
                };
              },
            ),
            terms: Array.from(
              document.querySelectorAll<HTMLElement>(
                '[data-section="terms"] li[data-criterion-id]',
              ),
              (li) => ({
                id: `${li.closest<HTMLElement>("[data-check-id]")?.dataset.checkId}.${li.dataset.criterionId}`,
                tier: text(li.querySelector(":scope > span")),
                text: text(li),
              }),
            ),
            obligationSection:
              document.querySelector('[data-section="obligation-detail"]')
                ?.textContent ?? "",
            obligations: Array.from(
              document.querySelectorAll<HTMLElement>(
                '[data-section="obligation-detail"] .ck',
              ),
              (row) => ({ id: row.dataset.criterionId ?? "", text: text(row) }),
            ),
          };
        });
        return { ...seen, lazyPending, violations };
      } finally {
        await context.close();
      }
    }

    /** How often `part` occurs in `text`. */
    const times = (text: string, part: string): number =>
      text.split(part).length - 1;
    const WITHHELD_CHAT =
      "The conversation is not in this copy: this copy withholds the contents of its conversation record, listed under Proofs.";
    const UNSTATED_CHAT =
      "The conversation is not in this bundle, and the reports do not say which record holds it.";
    const WITHHELD_WORDING =
      "This copy withholds the judge's reports, so it cannot show the rule's wording the judge was given.";

    /** Each spot check gives the withheld reason once and never the unstated one, and every expected case has one (#940). */
    function expectWithheldSpots(
      seen: Spots,
      expected: readonly string[],
    ): void {
      expect(seen.violations).toEqual([]);
      const strip = (id: string): string => id.replace(/^urn:/u, "");
      expect([...new Set(seen.spots.map((s) => strip(s.id)))].sort()).toEqual(
        [...new Set(expected.map(strip))].sort(),
      );
      // Every spot-check toggle on the page was opened and built, not only
      // one per case.
      expect(seen.spots.length).toBe(seen.toggles);
      for (const spot of seen.spots) {
        expect(times(spot.happened, WITHHELD_CHAT), spot.id).toBe(1);
        expect(times(spot.card, WITHHELD_CHAT), spot.id).toBe(1);
        expect(times(spot.card, UNSTATED_CHAT), spot.id).toBe(0);
      }
      // The case card draws its conversation once, in the spot check: no
      // separate conversation block beside it (#1079), and the whole card
      // says the withheld reason once.
      expect(seen.folds).toEqual([]);
      for (const spot of seen.spots) {
        expect(times(spot.whole, WITHHELD_CHAT), spot.id).toBe(1);
        expect(times(spot.whole, UNSTATED_CHAT), spot.id).toBe(0);
      }
    }

    /** The `<check>.<criterion>` ids the claims of a Result document judge. */
    const ruleIds = (claims: readonly Obj[]): string[] =>
      [...new Set(claims.map((c) => String(c.id).split("::")[1]!))].sort();

    /** Each EU AI Act obligation rule is drawn, and the block says once for all of them that the wording is withheld (#1220). */
    function expectWithheldObligations(
      seen: Spots,
      expected: readonly string[],
    ): void {
      expect([...new Set(seen.obligations.map((r) => r.id))].sort()).toEqual(
        expected,
      );
      for (const rule of seen.obligations) {
        expect(times(rule.text, WITHHELD_WORDING), rule.id).toBe(0);
        expect(has(rule.text, "not stated"), rule.id).toBe(false);
      }
      expect(
        times(
          seen.obligationSection,
          "This copy withholds the judge's reports, so it cannot show the wording of any rule the judge was given.",
        ),
      ).toBe(1);
    }

    /** An Outcomes case set whose every case is sealed `--payloads none`, over `period`. */
    async function noneOutcomes(period: { from: string; to: string }): Promise<{
      bundle: unknown;
      options: Obj;
      cases: string[];
      rules: string[];
    }> {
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
      const cases = conversationsOf(source);
      const rules = ruleIds(
        (((source.disclosures as Obj).result as Obj).agent_input as Obj)
          .claims as Obj[],
      );
      makeCaseSet(source, period, () => `${period.from}T10:00:00Z`);
      await statePins(source, () => "mock");
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      for (const c of cases) caseDays[ids[caseBundleId(c)]!] = period.from;
      return { bundle, options: { caseDays }, cases, rules };
    }

    // capsule-viewer#940: the airline and EU AI Act week and month pages
    // sealed --payloads none give one withheld reason per spot check and per
    // rule, never "not stated".
    it.each([
      ["week", { from: "2025-06-02", to: "2025-06-08" }],
      ["month", { from: "2025-06-01", to: "2025-06-30" }],
    ])(
      "an airline %s page sealed --payloads none says once, in each spot check and rule, that the reports are withheld",
      async (_kind, period) => {
        const { bundle, options, cases, rules } = await noneOutcomes(period);
        const seen = await openSpotChecks(bundle, options);
        expectWithheldSpots(seen, cases);
        // What was checked: every rule is drawn, its line is its tier alone
        // (never "not stated (judged)"), and the withheld reason follows once.
        expect(seen.terms.map((r) => r.id).sort()).toEqual(rules);
        for (const rule of seen.terms) {
          expect(rule.tier, rule.id).toBe("judged");
          expect(times(rule.text, WITHHELD_WORDING), rule.id).toBe(1);
          expect(has(rule.text, "not stated"), rule.id).toBe(false);
        }
      },
    );

    // capsule-viewer#968: a case body is built only when the case comes near
    // the view, and the spot check is drawn inside it, so the second run
    // reports no case near the view (a runner that draws no frame while it
    // scrolls) and openSpotChecks must still find all ten spot checks.
    it.each([
      ["", false],
      [", even when no case body was built by coming near the view", true],
    ])(
      "the EU AI Act week page sealed --payloads none (the quickstart's) says once, in each spot check and in the obligations block, that the reports are withheld%s",
      async (_when, unseen) => {
        const read = (name: string): Obj =>
          JSON.parse(
            readFileSync(
              resolve(process.cwd(), "test", "testdata", name),
              "utf8",
            ),
          ) as Obj;
        const bundle = read("eu-case-set-week.bundle.json");
        const expected = Object.values(bundle.disclosures as Obj).flatMap(
          (d) => {
            const input = (d as Obj).agent_input as Obj;
            return input.record_type === "case_bundle"
              ? [String((input.statement as Obj).case)]
              : [];
          },
        );
        expect(expected.length).toBe(10);
        const result = Object.values(bundle.disclosures as Obj)
          .map((d) => (d as Obj).agent_input as Obj)
          .find((input) => input.record_type === "evidence_result")!;
        const rules = ruleIds((result.statement as Obj).claims as Obj[]);
        const seen = await openSpotChecks(
          bundle,
          read("eu-case-set-week.options.json"),
          unseen,
        );
        // Every case's body was still pending when a round reached it.
        if (unseen)
          expect(
            seen.lazyPending.map((id) => id.replace(/^urn:/u, "")).sort(),
          ).toEqual(
            [...new Set(expected.map((id) => id.replace(/^urn:/u, "")))].sort(),
          );
        expectWithheldSpots(seen, expected);
        // The obligations block keeps its own withheld sentence, once.
        expectWithheldObligations(seen, rules);
      },
    );

    it("an EU AI Act month page sealed --payloads none says once, in each spot check and in the obligations block, that the reports are withheld", async () => {
      const source = JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
          "utf8",
        ),
      ) as Obj;
      const cases = conversationsOf(source);
      const rules = ruleIds(
        (((source.disclosures as Obj).result as Obj).agent_input as Obj)
          .claims as Obj[],
      );
      makeCaseSet(
        source,
        { from: "2025-06-01", to: "2025-06-30" },
        () => "2025-06-01T10:00:00Z",
      );
      const { bundle, ids } = await sealEvidenceBundle(source);
      const caseDays: Record<string, string> = {};
      for (const c of cases) caseDays[ids[caseBundleId(c)]!] = "2025-06-01";
      const seen = await openSpotChecks(bundle, { caseDays });
      expectWithheldSpots(seen, cases);
      expectWithheldObligations(seen, rules);
    });

    it("a --payloads selected page keeps each nested case's conversation in its spot check; its header-only case says the contents are withheld (#940)", async () => {
      const { bundle, options, cases } = await nested({ cases: 2 });
      const seen = await openSpotChecks(bundle, options);
      expect(seen.violations).toEqual([]);
      const of = (c: string) => seen.spots.filter((s) => s.id === c);
      for (const c of cases.slice(0, 2)) {
        expect(of(c).length).toBeGreaterThan(0);
        for (const spot of of(c)) {
          expect(has(spot.happened, said(c))).toBe(true);
          expect(times(spot.card, WITHHELD_CHAT)).toBe(0);
          expect(times(spot.card, UNSTATED_CHAT)).toBe(0);
        }
      }
      expect(of(cases[2]!).length).toBeGreaterThan(0);
      for (const spot of of(cases[2]!)) {
        expect(times(spot.happened, WITHHELD_CHAT)).toBe(1);
        expect(times(spot.card, UNSTATED_CHAT)).toBe(0);
      }
    });

    it("a case whose case record cannot be confirmed as its own keeps the unstated note in its spot check (#940)", async () => {
      const { bundle, options, cases } = await nested(
        { cases: 0, payloads: "none" },
        () => "2025-07-01T08:00:00Z",
        (source) => {
          const [first, second] = conversationsOf(source);
          const header = (
            (source.disclosures as Obj)[caseBundleId(first!)] as Obj
          ).agent_input as Obj;
          (header.statement as Obj).case = second;
        },
      );
      const seen = await openSpotChecks(bundle, options);
      const of = (c: string) => seen.spots.filter((s) => s.id === c);
      expect(of(cases[0]!).length).toBeGreaterThan(0);
      for (const spot of of(cases[0]!)) {
        expect(times(spot.happened, UNSTATED_CHAT)).toBe(1);
        expect(times(spot.card, WITHHELD_CHAT)).toBe(0);
      }
      for (const spot of of(cases[1]!))
        expect(times(spot.happened, WITHHELD_CHAT)).toBe(1);
    });

    it("a --payloads selected page draws each cited case's own transcript from its nested bundle, tied to that case", async () => {
      const { bundle, options, cases } = await nested({ cases: 2 });
      const seen = await openDeep(bundle, options);
      expect(seen.violations).toEqual([]);
      // Citing the nested reports and conversations leaves no link without a target.
      const plain = await nested({ cases: 0 });
      const before = await openDeep(plain.bundle, plain.options);
      expect(seen.deadLinks).toEqual(before.deadLinks);
      // The page names a nested record by its own id, never by its lookup key.
      console.log(
        "NEST",
        seen.text.slice(
          Math.max(0, seen.text.indexOf("nested:") - 80),
          seen.text.indexOf("nested:") + 120,
        ),
      );
      expect(has(seen.text, "nested:")).toBe(false);
      for (const c of cases.slice(0, 2)) {
        expect(has(seen.conversation[c], said(c))).toBe(true);
        for (const other of cases.filter((o) => o !== c))
          expect(has(seen.conversation[c], said(other))).toBe(false);
        // The case record holds the transcript: one row says so, with no
        // second label for the same record (capsule-viewer#888).
        expect(has(seen.proofs[c], "(holds the transcript)")).toBe(true);
        expect(has(seen.proofs[c], "Transcript record")).toBe(false);
        expect(has(seen.proofs[c], "Conversation input digest")).toBe(true);
        expect(has(seen.proofs[c], "not stated by the reports")).toBe(false);
      }
      // A case with no nested bundle (its header sealed --payloads none)
      // shows no text and names its case record as withheld (#889).
      expect(has(seen.conversation[cases[2]!], said(cases[2]!))).toBe(false);
      expect(has(seen.proofs[cases[2]!], "not stated by the reports")).toBe(
        false,
      );
      expect(
        has(seen.proofs[cases[2]!], "(its contents are withheld in this copy)"),
      ).toBe(true);
    });

    it("marks the claim whose case's one report says another verdict (actionstate#3264)", async () => {
      const { bundle } = await nested({ cases: 1 });
      const root = await buildResultRoot(
        await buildVerifiedBundleContext(bundle),
      );
      const flipped = root!.claims.find((c) => c.verdict === "met")!;
      const out = await withNestedCases(
        {
          ...root!,
          claims: root!.claims.map((c) =>
            c === flipped ? { ...c, verdict: "not_met" } : c,
          ),
        },
        bundle,
      );
      const marked = out!.claims.filter(reportContradicts);
      expect(marked.map((c) => c.id)).toEqual([flipped.id]);
      // No reader of the page finds the reason in the record the claim cites.
      const cited = out!.records.get(marked[0]!.evidence[0]!.digest)!;
      const input = JSON.stringify(cited.carriedInput ?? cited.agentInput);
      expect(input).toContain('"verdict"');
      expect(input).not.toContain("the reasons of");
    });

    // A page that cuts its numbers on a phone does not ship: at 393 px every
    // table of the report, an opened conversation's rules with the judge's
    // notes among them, is read without scrolling sideways.
    it("fits 393 px with every conversation opened", async () => {
      const { bundle, options } = await nested({ cases: 2 });
      const file = join(directory, `page-${count++}.html`);
      writeFileSync(
        file,
        emitEvidenceGraphHtml(bundle, runtime, {
          bootstrap: `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${JSON.stringify(options)});`,
        }),
      );
      const context = await browser.newContext({
        viewport: { width: 393, height: 852 },
      });
      try {
        const page = await context.newPage();
        await page.goto(pathToFileURL(file).href);
        await page.waitForSelector("[data-viewset]", { state: "attached" });
        await openEverything(page);
        const wide = await page.evaluate(() => ({
          page: document.documentElement.scrollWidth,
          // The space between the page's navigation links.
          navGap: (() => {
            const [a, b] = [...document.querySelectorAll(".cv-nav a")].map(
              (e) => e.getBoundingClientRect(),
            );
            return b!.left - a!.right;
          })(),
          // Neighbouring labelled values are on lines of their own or well
          // apart: the pairs that are neither.
          joined: [".cv-status-items", ".ccounts"].flatMap((selector) =>
            [...document.querySelectorAll(selector)].flatMap((box) => {
              const at = [...box.children].map((e) =>
                e.getBoundingClientRect(),
              );
              return at.slice(1).flatMap((next, i) => {
                const prev = at[i]!;
                const own = next.top >= prev.bottom - 1;
                return next.width === 0 || own || next.left - prev.right >= 8
                  ? []
                  : [box.textContent];
              });
            }),
          ),
          counted: document.querySelectorAll(".cv-status-item, .ccounts > *")
            .length,
          notes: document.querySelectorAll("[data-criteria-table] td.rat")
            .length,
          tables: [
            ...document.querySelectorAll<HTMLElement>(
              "table.lines, .tscroll, table.crit",
            ),
          ]
            .filter((e) => e.clientWidth > 0)
            .map((e) => [e.className, e.scrollWidth - e.clientWidth])
            .filter(([, over]) => (over as number) > 1),
        }));
        expect(wide.navGap).toBeGreaterThanOrEqual(8);
        expect(wide.counted).toBeGreaterThan(6);
        expect(wide.joined).toEqual([]);
        expect(wide.notes).toBeGreaterThan(0);
        expect(wide.tables).toEqual([]);
        expect(wide.page).toBeLessThanOrEqual(393);
      } finally {
        await context.close();
      }
    });

    // The notice a settlement report puts first in its body
    // (report/go/settlement_page.go) sits in the report's own column.
    it.each([
      [393, 28, 365],
      [1280, 128, 1152],
    ])(
      "keeps a settlement report's notice in the column at %i px",
      async (width, left, right) => {
        const { bundle } = await nested({ cases: 1 });
        const file = join(directory, `page-${count++}.html`);
        writeFileSync(
          file,
          emitEvidenceGraphHtml(bundle, runtime).replace(
            /<body[^>]*>/u,
            '$&<div class="aac-banner" data-settlement-shared role="status"><strong>Notice</strong></div>',
          ),
        );
        const context = await browser.newContext({
          viewport: { width, height: 852 },
        });
        try {
          const page = await context.newPage();
          await page.goto(pathToFileURL(file).href);
          const box = await page
            .locator("[data-settlement-shared]")
            .boundingBox();
          expect(Math.round(box!.x)).toBe(left);
          expect(Math.round(box!.x + box!.width)).toBe(right);
        } finally {
          await context.close();
        }
      },
    );

    it("tells a pin read from a report apart from the one the producer states on the claim", async () => {
      const { bundle, options } = await nested({ cases: 2 });
      const seen = await openDeep(bundle, options);
      // 2 cases x 9 claims read their pin from a nested report; the other 432 claims carry only the producer's.
      expect(seen.text).toMatch(
        /432 of these are the pin the Result's producer states on its claim/u,
      );
      const plain = await nested({ cases: 0 });
      const before = await openDeep(plain.bundle, plain.options);
      expect(before.text).toMatch(
        /450 of these are the pin the Result's producer states on its claim/u,
      );
    });

    it("a --payloads none page says the text is withheld, even when the bundle carries it", async () => {
      const { bundle, options, cases } = await nested({
        cases: 2,
        payloads: "none",
      });
      const seen = await openDeep(bundle, options);
      expect(has(seen.text, said(cases[0]!))).toBe(false);
      expect(
        has(
          seen.text,
          "The holder withheld the text of this conversation, so it is not in this copy.",
        ),
      ).toBe(true);
      // #889: the case record is the cited none case_bundle, named as withheld.
      expect(has(seen.proofs[cases[0]!], "not stated by the reports")).toBe(
        false,
      );
      expect(
        has(seen.proofs[cases[0]!], "(its contents are withheld in this copy)"),
      ).toBe(true);
    });

    // capsule-viewer#889: what a --payloads none page can say from what travels.
    it("a --payloads none page dates the sealing by the case record's own commit, says so, and says why the rule's wording is not shown", async () => {
      const { bundle, options, cases } = await nested(
        { cases: 2, payloads: "none" },
        () => "2025-07-01T10:18:07.23796Z",
      );
      const seen = await openDeep(bundle, options);
      // Each case's proofs say the day, never "unknown"; the Day by day
      // tiles that said it per day were retired (capsule-viewer#801).
      expect(has(seen.text, "judged unknown")).toBe(false);
      for (const c of cases.slice(0, 3)) {
        expect(
          has(
            seen.proofs[c],
            "2025-07-01: the day the conversation record was sealed. The judging itself is not dated here, because this copy withholds the judge's reports.",
          ),
        ).toBe(true);
        expect(
          has(seen.proofs[c], "(its contents are withheld in this copy)"),
        ).toBe(true);
        expect(has(seen.proofs[c], "not stated by the reports")).toBe(false);
      }
      expect(
        has(
          seen.text,
          "This copy withholds the judge's reports, so it cannot show the rule's wording the judge was given.",
        ),
      ).toBe(true);
      expect(has(seen.text, "no report in it states the wording")).toBe(false);
      // The rule list and the wording note too, not only the gap line (hand
      // run of #931, airline week --payloads none).
      expect(has(seen.text, "no report in this bundle states it")).toBe(false);
      expect(has(seen.text, "the reports in this bundle do not state it")).toBe(
        false,
      );
      // The text stays withheld: the guard of #791 holds.
      expect(has(seen.text, said(cases[0]!))).toBe(false);
    });

    it("each --payloads none case names its own case record and its own day, never another case's", async () => {
      const days = ["2025-07-01", "2025-07-02", "2025-07-03"];
      const order: string[] = [];
      const { bundle, options, cases, ids } = await nested(
        { cases: 0, payloads: "none" },
        (c) => {
          order.push(c);
          const i = order.indexOf(c);
          return i < 3 ? `${days[i]!}T08:00:00Z` : undefined;
        },
      );
      const seen = await openDeep(bundle, options);
      for (const [i, c] of cases.slice(0, 3).entries()) {
        const own = ids[caseBundleId(c)]!;
        expect(has(seen.proofs[c], own)).toBe(true);
        expect(
          has(
            seen.proofs[c],
            `${days[i]!}: the day the conversation record was sealed`,
          ),
        ).toBe(true);
        for (const [j, other] of cases.slice(0, 3).entries()) {
          if (j === i) continue;
          expect(has(seen.proofs[c], ids[caseBundleId(other)]!)).toBe(false);
          expect(has(seen.proofs[c], days[j]!)).toBe(false);
        }
      }
    });

    it("a case record whose header names another case is not this case's: the row stays not stated", async () => {
      const { bundle, options, cases } = await nested(
        { cases: 0, payloads: "none" },
        () => "2025-07-01T08:00:00Z",
        (source) => {
          const [first, second] = conversationsOf(source);
          const header = (
            (source.disclosures as Obj)[caseBundleId(first!)] as Obj
          ).agent_input as Obj;
          (header.statement as Obj).case = second;
        },
      );
      const seen = await openDeep(bundle, options);
      expect(has(seen.proofs[cases[0]!], "not stated by the reports")).toBe(
        true,
      );
      expect(
        has(
          seen.proofs[cases[0]!],
          "the day the conversation record was sealed",
        ),
      ).toBe(false);
      expect(
        has(seen.proofs[cases[1]!], "(its contents are withheld in this copy)"),
      ).toBe(true);
    });

    it("a --payloads none case record with no commit time keeps the sealed day unknown, never a day invented", async () => {
      const { bundle, options, cases } = await nested({
        cases: 0,
        payloads: "none",
      });
      const seen = await openDeep(bundle, options);
      expect(has(seen.text, "the day the conversation record was sealed")).toBe(
        false,
      );
      expect(
        has(seen.proofs[cases[0]!], "(its contents are withheld in this copy)"),
      ).toBe(true);
    });

    it("a --payloads selected case keeps the day its own reports state, whatever its case record's commit time", async () => {
      const { bundle, options, cases } = await nested(
        { cases: 2 },
        () => "2025-07-01T10:18:07Z",
      );
      const seen = await openDeep(bundle, options);
      for (const c of cases.slice(0, 2)) {
        expect(
          has(seen.proofs[c], "the day the conversation record was sealed"),
        ).toBe(false);
        expect(has(seen.proofs[c], "(holds the transcript)")).toBe(true);
      }
    });

    it("an obligations case set that failed draws the ordinary first screen, not the month page", async () => {
      const { bundle, options, cases } = await nested(
        { cases: 2, fault: (i) => (i === 0 ? "commitment" : undefined) },
        undefined,
        undefined,
        "compliance-bundle.json",
      );
      const seen = await openDeep(bundle, options);
      expect(has(seen.text, `so it is not shown: urn:${cases[0]!}.`)).toBe(
        true,
      );
      expect(seen.month).toBe(false);
      expect(seen.firstScreen).toBe(true);
      expect(seen.text).not.toMatch(/checks passed/u);
    });

    it.each<[CaseFault]>([
      ["commitment"],
      ["digest"],
      ["checkpoint"],
      ["log"],
      ["root"],
      ["case"],
      ["verify"],
      ["other-case"],
      ["contract"],
    ])(
      "a case whose nested bundle is faulted (%s) shows none of it, and never another case's text",
      async (fault) => {
        const { bundle, options, cases } = await nested({
          cases: 2,
          fault: (i) => (i === 0 ? fault : undefined),
        });
        const seen = await openDeep(bundle, options);
        const [bad, good] = [cases[0]!, cases[1]!];
        expect(has(seen.text, said(bad))).toBe(false);
        expect(has(seen.conversation[bad], said(good))).toBe(false);
        expect(has(seen.text, `the reasons of ${bad}`)).toBe(false);
        expect(has(seen.proofs[bad], "not stated by the reports")).toBe(true);
        // The honest neighbour is unaffected.
        expect(has(seen.conversation[good], said(good))).toBe(true);
        // A file that failed draws no month page (#3655); a sound one does.
        expect(seen.month).toBe(fault !== "commitment");
        // The Outcomes report has no first screen of its own, failed or not.
        expect(seen.firstScreen).toBe(false);
        // Contents that are not the ones sealed fail the page, which names the case (#3799).
        if (fault === "commitment")
          expect(
            has(
              seen.text,
              `1 of 2 carried conversations does not match what its record sealed, so it is not shown: urn:${bad}.`,
            ),
          ).toBe(true);
        if (fault === "commitment") {
          expect(seen.text).not.toMatch(/checks passed/u);
          // The failed report keeps its details: the Extensions row says which contents do not match.
          expect(seen.text).toMatch(
            /contents here does not match what its step sealed/u,
          );
          expect(seen.text).toMatch(/\b1 (check on this page )?failed/u);
        }
      },
    );

    it("a criterion with two matching reports is left as it was, never one of them picked", async () => {
      const { bundle, options, cases } = await nested({
        cases: 1,
        fault: () => "duplicate",
      });
      const seen = await openDeep(bundle, options);
      const reasons = (req: string): string =>
        `the reasons of ${cases[0]!} for ${req}`;
      expect(
        has(seen.text, reasons("policy_compliance.confirmed_before_acting")),
      ).toBe(false);
      expect(has(seen.text, "(second)")).toBe(false);
      // The case's other criteria, each with one report, are read.
      expect(
        has(seen.text, reasons("policy_compliance.within_fare_rules")),
      ).toBe(true);
    });

    it("a conversation record that is another case's is refused: its reports are read, its text is not shown", async () => {
      const { bundle, options, cases } = await nested({
        cases: 2,
        fault: (i) => (i === 0 ? "wrong-conversation" : undefined),
      });
      const seen = await openDeep(bundle, options);
      const [bad, other] = [cases[0]!, cases[1]!];
      expect(has(seen.conversation[bad], said(other))).toBe(false);
      expect(has(seen.conversation[bad], said(bad))).toBe(false);
      expect(
        has(
          seen.text,
          `the reasons of ${bad} for policy_compliance.confirmed_before_acting`,
        ),
      ).toBe(true);
      expect(has(seen.proofs[bad], "Transcript record")).toBe(false);
      expect(has(seen.proofs[bad], "(holds the transcript)")).toBe(false);
    });

    it("says a case's pin is the producer's when no report of that case states it, and reads it from the report when one does", async () => {
      const { bundle, options, cases } = await nested({ cases: 2 });
      const seen = await openDeep(bundle, options);
      const producer =
        "stated by the Result's producer on this conversation's claims";
      // Case 3 has no nested bundle: its claims carry only the producer's pin.
      expect(has(seen.proofs[cases[2]!], producer)).toBe(true);
      // Cases 1 and 2 read their pin from their reports.
      for (const c of cases.slice(0, 2))
        expect(has(seen.proofs[c], producer)).toBe(false);
    });

    it("a report.sh Result (claims citing disclosed reports) dates no conversation without a day calendar and states no case-set period", async () => {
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
      expect(seen.dayNone).not.toBeNull();
      expect(seen.period).toBeNull();
      expect(seen.mock).toBeNull();
    });
  },
);
