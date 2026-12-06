// SPDX-License-Identifier: Apache-2.0
/**
 * The page kinds the viewer ships, as the pixel goldens
 * (test/visual/visual-goldens.visual.ts) and the geometry rules
 * (layout-checks-browser.test.ts) draw them (capsule-viewer#879): the five
 * receipts, the owner History page and a History card, the EU AI Act report,
 * the Outcomes report, a quickstart airline case-set week with its
 * calendar (#942) and the quickstart EU AI Act case-set week (#956). Each names its fixture, the page that hosts it, the
 * element its module draws (the page fails before any screenshot without it),
 * the widths it is drawn at (a report at 1440 px too) and the colour schemes
 * it really has in a real host.
 *
 * Receipts are dark only inside a host that declares `color-scheme: light
 * dark`, as the Mesh saved page does (js-tests/receipt_module_slot.test.js,
 * the scheme cases): the receipt's kit-dark tokens are light-dark() values
 * that follow the host's declared scheme, so the dark page is the emitted page
 * under such a host's theme (LIGHT_DARK_HOST). History follows
 * prefers-color-scheme itself.
 * The reports declare no scheme and are drawn light only.
 */
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../../src/emitter.js";
import { historyViewDocument } from "../../src/history-view.js";
import { sealEvidenceBundle } from "./sealed-bundle.js";
import {
  coreRuntime,
  dealV1,
  hex,
  HOST_HINT,
  receipt,
  receiptModule,
  type Obj,
} from "./one-viewer-pages.js";

export type Scheme = "light" | "dark";
export const WIDTHS = [393, 1280] as const;
/** A report page is drawn at 1440 px too, the design target's wide screen (capsule-viewer#942). */
export const REPORT_WIDTHS = [393, 1280, 1440] as const;
export type Width = (typeof REPORT_WIDTHS)[number];

/** How a page's scheme is read back, so a dark golden of a page that did not switch cannot be written. */
export type SchemeProbe =
  /** The receipt root's computed text colour: kit-dark's in dark, kit's in light. */
  | "receipt"
  /** The History root's computed color-scheme and background. */
  | "history"
  /** No dark scheme: the page is drawn light only. */
  | "none";

export interface VisualPage {
  /** File-name id: `<id>-<width>-<scheme>.png`. */
  readonly id: string;
  /** Template family, for the geometry rules' per-template anchors. */
  readonly template: "receipt" | "history" | "report";
  /** The fixture, as the plan and the PR body list it. */
  readonly fixture: string;
  /** The page that hosts it. */
  readonly host: string;
  /** The element the page's module (or view) draws; it must be there before a screenshot. */
  readonly region: string;
  readonly schemes: readonly Scheme[];
  /** The widths it is drawn at, for its goldens and its geometry rules alike. */
  readonly widths: readonly Width[];
  /**
   * More elements that must be drawn and visible before a screenshot: a page
   * whose calendar was refused shows a notice in its place, and that page
   * must never become a golden.
   */
  readonly ready?: readonly string[];
  /**
   * The view shown before a screenshot, by the page's view switcher
   * (capsule-viewer#801): a calendar page's calendar is in By day / week.
   * Without it the page is taken as it opens, on All obligations.
   */
  readonly view?: "day" | "contact" | "obligation";
  /** It carries evidencebook's case-set notice, which scopes the case-set report look (#963). */
  readonly caseSet?: boolean;
  readonly probe: SchemeProbe;
  /**
   * The page for a scheme (the dark receipt adds the host's scheme
   * declaration). A receipt takes another host theme in `themeCss`, in place
   * of the one its scheme picks.
   */
  html(scheme: Scheme, themeCss?: string): Promise<string>;
}

/**
 * The host of a dark receipt: the emitted page with a host theme (the
 * emitter's `themeCss`, the hook a host styles its page with) that declares
 * `color-scheme: light dark` and paints the system canvas, as the Mesh saved
 * page does (it declares "light dark" and paints no page colour of its own).
 * The shell's own colours are host tokens, so the host sets them to the
 * system colours.
 */
export const LIGHT_DARK_HOST =
  ":root{color-scheme:light dark;--aac-bg:Canvas;--aac-fg:CanvasText;--aac-page-bg:Canvas}";

/**
 * A host that declares `color-scheme: light dark` and sets none of the
 * shell's tokens, so the shell's own colours must follow the scheme
 * (capsule-viewer#899).
 */
export const SCHEME_ONLY_HOST = ":root{color-scheme:light dark}";

/**
 * A page as a host emits it: the core runtime, the module (if any), and the
 * options a host passes. Depth is left to the runtime's default (L0): capsulectl
 * names none, and L0 is the page a reader opens (go/emitter/presentation.go).
 */
async function emitted(
  bundle: Obj,
  kind: string | null,
  options: Obj,
  themeCss = "",
): Promise<string> {
  const core = await coreRuntime();
  return emitEvidenceGraphHtml(bundle, core, {
    coreRuntimeSha256: hex(core),
    modules: kind === null ? [] : [receiptModule(kind)],
    ...(themeCss === "" ? {} : { themeCss }),
    bootstrap: `const OPTIONS = ${escapeJsonForHtmlScript(JSON.stringify({ ...(kind === null ? { verifierHint: HOST_HINT } : {}), ...options }))}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);`,
  });
}

/** A bundle with no module, as a host emits it under a host theme (`themeCss`). */
export const hostPage = (bundle: Obj, themeCss: string): Promise<string> =>
  emitted(bundle, null, {}, themeCss);

const visibleReceipt = (kind: string, version: string): string =>
  `[data-receipt-module="capsuleviewer.receipt.${kind}/${version}"]`;

const RECEIPTS: readonly {
  id: string;
  kind: string;
  bundle: () => Obj;
  options: () => Obj;
  fixture: string;
}[] = [
  {
    id: "receipt-deal",
    kind: "deal",
    bundle: () => dealV1("keep-copy.bundle.json"),
    options: () => ({ verifierReport: dealV1("keep-copy.verify.json") }),
    fixture: "tests/testdata/deal-v1/keep-copy.{bundle,verify}.json",
  },
  {
    id: "receipt-seller",
    kind: "seller",
    bundle: () => receipt("seller-keep.bundle.json"),
    options: () => ({ verifierReport: receipt("seller-keep.verify.json") }),
    fixture: "tests/testdata/receipt/seller-keep.{bundle,verify}.json",
  },
  {
    id: "receipt-provider",
    kind: "provider",
    bundle: () => receipt("mesh-provider-selected.bundle.json"),
    options: () => ({
      audience: "keep",
      verifierReport: receipt("mesh-provider-selected.verify.json"),
    }),
    fixture:
      "tests/testdata/receipt/mesh-provider-selected.{bundle,verify}.json, audience keep",
  },
  {
    id: "receipt-bilateral",
    kind: "bilateral",
    bundle: () => receipt("bilateral-keep.bundle.json"),
    options: () => ({ verifierReport: receipt("bilateral-keep.verify.json") }),
    fixture: "tests/testdata/receipt/bilateral-keep.{bundle,verify}.json",
  },
  {
    id: "receipt-unilateral",
    kind: "unilateral",
    bundle: () => receipt("keep.bundle.json"),
    options: () => ({ verifierReport: receipt("keep.verify.json") }),
    fixture: "tests/testdata/receipt/keep.{bundle,verify}.json",
  },
];

const repoJson = (...parts: string[]): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "..", ...parts), "utf8"),
  ) as Obj;

const historyCase = (name: string): Obj => {
  const input = (
    repoJson("vectors", "history-view", "cases.json") as {
      cases: Record<string, Obj>;
    }
  ).cases[name];
  if (input === undefined) throw new Error(`no History case ${name}`);
  return input;
};

let pages: VisualPage[] | undefined;

/** The twelve, in a fixed order. */
export function visualPages(): VisualPage[] {
  pages ??= [
    ...RECEIPTS.map(
      (r): VisualPage => ({
        id: r.id,
        template: "receipt",
        fixture: r.fixture,
        host: "emitEvidenceGraphHtml page, depth left to the runtime (L0); dark: the same page under a host theme declaring color-scheme: light dark and painting the system canvas",
        region: visibleReceipt(r.kind, r.kind === "deal" ? "v1" : "v0"),
        schemes: ["light", "dark"],
        widths: WIDTHS,
        probe: "receipt",
        html: (scheme, themeCss) =>
          emitted(
            r.bundle(),
            r.kind,
            r.options(),
            themeCss ?? (scheme === "dark" ? LIGHT_DARK_HOST : ""),
          ),
      }),
    ),
    ...(
      [
        [
          "history-owner",
          "owner-deals-v5",
          '[data-history="view"][data-layout="deals"]',
        ],
        [
          "history-card",
          "card-yours",
          '[data-history="view"][data-layout="card"]',
        ],
      ] as const
    ).map(
      ([id, name, region]): VisualPage => ({
        id,
        template: "history",
        fixture: `vectors/history-view/cases.json ${name}`,
        host: "historyViewDocument (the History page as capsulectl writes it)",
        region,
        schemes: ["light", "dark"],
        widths: WIDTHS,
        probe: "history",
        html: async () => historyViewDocument(historyCase(name)),
      }),
    ),
    {
      id: "report-eu",
      template: "report",
      fixture: "vectors/contract-report-page/cases.json eu-groups",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0",
      region: REPORT_ROOT.eu,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      probe: "none",
      html: async () => {
        const c = (
          repoJson("vectors", "contract-report-page", "cases.json") as {
            cases: { name: string; bundle: Obj }[];
          }
        ).cases.find((x) => x.name === "eu-groups");
        if (c === undefined)
          throw new Error("no contract report case eu-groups");
        return emitted(c.bundle, null, {});
      },
    },
    {
      id: "report-outcomes",
      template: "report",
      fixture: "ts/test/testdata/outcome-report-bundle.json, sealed unsigned",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0",
      region: REPORT_ROOT.outcomes,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      probe: "none",
      html: async () => {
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
        return emitted(
          (await sealEvidenceBundle(source)).bundle as Obj,
          null,
          {},
        );
      },
    },
    {
      // A quickstart page as capsulectl writes it (capsule-viewer#942): the
      // airline pack over a week of 10 conversations, evidencebook's case
      // set with its case days and its calendar chart, mock judge. Taken
      // from evidencebook-skills' tests/quickstart_guide.sh run with the
      // book plugin built from evidencebook main (a5b21752): the bundle and
      // the page's caseDays and charts options, nothing else changed.
      id: "report-airline-week",
      template: "report",
      fixture:
        "ts/test/testdata/airline-case-set-week.{bundle,options}.json (quickstart airline-week page)",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint and the page's caseDays and charts, depth L0",
      region: REPORT_ROOT.outcomes,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: ['figure[data-view="calendar"] table.cv-cal'],
      probe: "none",
      html: () => airlineWeek(false),
    },
    {
      // The same quickstart week as a case-set page (capsule-viewer#963):
      // with evidencebook's case-set notice, which is what scopes the
      // report redesign (tokens, title band, cream summary, case cards),
      // placed after #app as markCaseSet writes it once the notice moves
      // (lane eb-963-notice). Words cut short; the look does not read them.
      id: "report-airline-week-case-set",
      template: "report",
      fixture:
        "ts/test/testdata/airline-case-set-week.{bundle,options}.json with evidencebook's case-set notice",
      host: "the report-airline-week page with <div class=aac-banner data-case-set> after #app",
      region: REPORT_ROOT.outcomes,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: ['figure[data-view="calendar"] table.cv-cal'],
      probe: "none",
      caseSet: true,
      html: () => airlineWeek(true),
    },
    {
      // The quickstart's EU AI Act week as a case-set page (capsule-viewer#956
      // item 1): the EU AI Act pack over the same 10 conversations, with the
      // page's caseDays and charts options and evidencebook's case-set
      // notice, so its calendar, the calendar's day-tile marks and legend and
      // the case-set look are drawn in pixels, not only checked in the DOM.
      id: "report-eu-week",
      template: "report",
      fixture:
        "ts/test/testdata/eu-case-set-week.{bundle,options}.json with evidencebook's case-set notice",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint and the page's caseDays and charts, <div class=aac-banner data-case-set> after #app, depth L0",
      region: REPORT_ROOT.eu,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: [
        'figure[data-view="calendar"] table.cv-cal',
        'figure[data-view="calendar"] .cv-legend',
      ],
      probe: "none",
      caseSet: true,
      html: () => caseSetWeek("eu-case-set-week", true),
    },
  ];
  return pages;
}

/** evidencebook's case-set notice, as markCaseSet writes it (shortened). */
const CASE_SET_NOTICE =
  '<div class="aac-banner" data-state="verified" data-case-set="10" role="status"><strong>Covers the 10 case books whose first source row is on 2025-11-03 to 2025-11-09 (UTC, both days included).</strong> Each case carries every record of its own book. <details><summary>The 10 cases and what each carries</summary><ul><li>case urn:tau2:airline:task-10:trial-0: 18 records at its signed checkpoint</li></ul></details></div>';

/** The quickstart airline week page, with evidencebook's case-set notice after #app or without it. */
const airlineWeek = (notice: boolean): Promise<string> =>
  caseSetWeek("airline-case-set-week", notice);

/**
 * A quickstart week page from its `<fixture>.{bundle,options}.json`, with
 * evidencebook's case-set notice after #app or without it. Both packs judge
 * the same 10 conversations, so one notice serves both.
 */
async function caseSetWeek(fixture: string, notice: boolean): Promise<string> {
  const testdata = (name: string): Obj =>
    JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
    ) as Obj;
  const html = await emitted(
    testdata(`${fixture}.bundle.json`),
    null,
    testdata(`${fixture}.options.json`),
  );
  if (!notice) return html;
  const app = '<div id="app"></div>';
  if (html.split(app).length !== 2) throw new Error("no single #app");
  return html.replace(app, app + CASE_SET_NOTICE);
}

/** The visible root each report draws. */
const REPORT_ROOT = {
  eu: '[data-page="compliance"][data-level="L0"]',
  outcomes: '[data-page="outcome-report"][data-level="L0"]',
} as const;

/**
 * The EU AI Act page with every session informational-only (capsule-viewer#1059),
 * opened at depth L2 so the session cards' pills are on the page. Not one of
 * the twelve: it has no golden, only geometry checks.
 */
export function euInformationalOnlyPage(): VisualPage {
  return {
    id: "report-eu-informational-only",
    template: "report",
    fixture:
      "ts/test/testdata/compliance-bundle.json, every requirement informational",
    host: "emitEvidenceGraphHtml page, no module, depth L2",
    region: '[data-page="compliance"]',
    schemes: ["light"],
    widths: REPORT_WIDTHS,
    probe: "none",
    html: async () => {
      const source = JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
          "utf8",
        ),
      ) as Obj;
      const text = JSON.stringify({
        id: "eu-ai-act-obligations",
        version: "0.1.0",
        requirements: [
          "art5.no_manipulation_or_deception",
          "art50.disclosure_before_first_turn",
          "art50.disclosure_clear_or_obvious",
          "art26.allowed_action_rules",
          "art26.consequential_actions_vs_instructions",
        ].map((id) => ({ id, tier: "informational" })),
      });
      return emitted((await sealEvidenceBundle(source)).bundle as Obj, null, {
        depth: "L2",
        contract: {
          text,
          sha256: createHash("sha256").update(text).digest("hex"),
        },
      });
    },
  };
}

/**
 * V9's named text anchors per receipt template (capsule-viewer#879): the
 * header block's text and the main-column card's text, which must start at one
 * left edge. The deal receipt (R1) names its blocks with data-surface; the v0
 * receipts draw an h2 header and their first card in the L0 level.
 */
export const RECEIPT_ANCHORS: Record<string, { header: string; card: string }> =
  {
    "receipt-deal": {
      header: '[data-level="L0"] [data-surface="header"]',
      card: '[data-level="L0"] .cv-rcpt-card-top > [data-surface="party"]',
    },
    "receipt-seller": {
      header: '[data-level="L0"] > h2',
      card: '[data-level="L0"] .cv-metrics',
    },
    "receipt-provider": {
      header: '[data-level="L0"] > h2',
      card: '[data-level="L0"] .cv-metrics',
    },
    "receipt-bilateral": {
      header: '[data-level="L0"] > h2',
      card: '[data-level="L0"] > .cv-section',
    },
    "receipt-unilateral": {
      header: '[data-level="L0"] > h2',
      card: '[data-level="L0"] .cv-metrics',
    },
  };
