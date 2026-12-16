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
 * A report page follows prefers-color-scheme itself (capsule-viewer#1275), so it is drawn light and dark
 * with nothing declared by a host.
 */
import { packifyEuPage } from "./eu-pack.js";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../../src/emitter.js";
import { historyViewDocument } from "../../src/history-view.js";
import { sealEvidenceBundle } from "./sealed-bundle.js";
import { PAGE_END, type GapPair } from "./layout-checks.js";
// @ts-expect-error the viewer's own JS test helper, untyped
import { standInContext } from "../../../js-tests/aacContext.js";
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
  readonly view?: "day" | "contact" | "obligation" | "all";
  /** It carries evidencebook's case-set notice, which scopes the case-set report look (#963). */
  readonly caseSet?: boolean;
  /**
   * The adjacent top-level blocks of the page, in the page's own order (the
   * block-gap guard, capsule-viewer#1078, layout-checks.ts): each pair is
   * the last visible match of `above` and the first of `below`, and a
   * selector with no visible match fails. Rows of one list, tiles of one
   * grid and the inside of a card are not top-level blocks and are not listed.
   */
  readonly gaps: readonly GapPair[];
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
  ({ bundle, options } = packifyEuPage(bundle, options));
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

/** A deal receipt page as a host emits it, for a bundle and the verifier's report on it. */
export const dealPage = (bundle: Obj, verifierReport?: Obj): Promise<string> =>
  emitted(bundle, "deal", { verifierReport });

const visibleReceipt = (kind: string, version: string): string =>
  `[data-receipt-module="capsuleviewer.receipt.${kind}/${version}"]`;

const pair = (above: string, below: string, scale?: "group"): GapPair =>
  scale === undefined ? { above, below } : { above, below, scale };
const L0 = '[data-region="L0"]';

/** The stacked blocks of each receipt (receipt.css; the kit's block step is --cv-space-3, 12px). */
const RECEIPT_GAPS: Record<string, readonly GapPair[]> = {
  "receipt-deal": [
    // The L2 fold-out is part of the deal card on purpose (receipt.css: margin -1px, square top
    // corners, one outline), so it is not a block of its own and is not listed.
    pair(".cv-shell-bar", L0),
  ],
  "receipt-seller": [
    // The banner's line names the missing witness; no second notice (#1298).
    pair(".cv-shell-bar", L0),
    pair(L0, '[data-region="L1"]'),
    pair(".cv-half--missing", "details.cv-drilldown"),
  ],
  "receipt-provider": [
    pair(".cv-shell-bar", ".cv-banner-detail:not(.cv-witness-notice)"),
    pair(".cv-banner-detail:not(.cv-witness-notice)", ".cv-witness-notice"),
    pair(".cv-witness-notice", L0),
    pair("details.cv-drilldown", ".cv-rcpt-check"),
  ],
  "receipt-bilateral": [
    // The banner's line names the missing witness; no second notice (#1298).
    pair(".cv-shell-bar", L0),
    pair(".cv-half--ours", ".cv-half--theirs"),
  ],
  "receipt-unilateral": [
    // The banner's line names the missing witness; no second notice (#1298).
    pair(".cv-shell-bar", L0),
    pair(".cv-half--missing", "details.cv-drilldown"),
  ],
};

/** The stacked blocks of the History pages (history-view.ts's CSS). */
const HISTORY_GAPS: Record<string, readonly GapPair[]> = {
  "history-owner": [
    pair(".cvh-seller", ".cvh-outcome"),
    pair(".cvh-rows-block > ol.cvh-rows", "details.cvh-samples"),
    // The shared skeleton (#1282) draws the trust block before the body: the rows, samples and shares.
    pair(".cvh-trust-block", ".cvh-rows-block"),
    pair("details.cvh-samples", ".cvh-share"),
  ],
  // A card someone was sent has no rows block: the outcome section, then the checks card, then the footer.
  "history-card-v6": [
    pair(".cvh-outcome", ".cvh-trust-block"),
    pair(".cvh-main", ".cvh-wide"),
  ],
  "history-card": [
    pair(".cvh-rows-block", ".cvh-trust-block"),
    // The checks card's callout and technical details are sections of one card (a divider each),
    // not blocks of the page, and are not listed.
    pair(".cvh-main", ".cvh-wide"),
  ],
};

/**
 * The stacked blocks every report draws, in page order (report-front-styles.ts, core-strip.ts): the
 * summary card and the check counts under it, the trust card under the case list. These meet the
 * kit's block step on every report; the case-set look raises them to --rpt-gap (gapMin).
 */
const REPORT_GAPS: readonly GapPair[] = [
  pair(".cv-strip", ".cv-counts"),
  // The view switcher holds the case list (the cards are in All obligations'
  // panel, capsule-viewer#1281); the trust card sits one step under it.
  pair("[data-viewset]", 'section.trust.front-card[data-section="trust"]'),
];
/** The case cards of the day view are a stack of blocks, one group step apart in the case-set look. */
const CASE_CARD_STACK: GapPair = {
  above: "details.lv2.conv[data-case-card]",
  below: "details.lv2.conv[data-case-card]",
  scale: "group",
  each: true,
};
/** The case-set look's blocks and the lines of its groups (docs/design/report-visual-redesign.md section 4). */
const CASE_SET_GAPS: readonly GapPair[] = [
  pair('header[data-presentation="header"]', ".cv-strip"),
  // The answer comes first, then the banner, then the strip (#1282): the banner's own line names the missing witness (#1298).
  pair(".cv-shell-bar", ".cv-strip"),
  pair(".cv-counts .counts-line", ".cv-counts .counts-notmet", "group"),
  pair(".cv-counts .counts-notmet", ".cv-counts .counts-failed", "group"),
  pair(L0, ".cv-shell-bar"),
  pair(".cv-shell-bar", ".cv-core-id", "group"),
  // The legend waits in the proofs drawer (#1282), closed on first view, so it is not measured here.
  // Each summary tile's number and caption never touch: side by side on a phone.
  ...(["met", "not_met", "not_evaluable", "out_of_scope"] as const).map(
    (verdict): GapPair => ({
      above: `.cv-strip .agg-bucket.${verdict} b`,
      below: `.cv-strip .agg-bucket.${verdict} .agg-cap`,
      scale: "group",
      axis: "x",
      maxWidth: 640,
    }),
  ),
];
/** What only the airline week page draws: the contract note under the tiles. */
const AIRLINE_CASE_SET_GAPS: readonly GapPair[] = [
  pair(".cv-strip .agg-buckets", ".cv-strip .agg-fact", "group"),
  pair('section.trust.front-card[data-section="trust"]', "section.sec.rp"),
];
/** A page with evidencebook's case-set notice after #app: the report, then the notice. */
const NOTICE_AFTER: readonly GapPair[] = [
  pair("#app", ".aac-banner[data-case-set]"),
  // The report's last block and the notice under it sit one block step apart, not a page's bottom padding more (#1078).
  {
    ...pair('[data-region="L2"]', ".aac-banner[data-case-set]"),
    max: 32,
  },
];
/** The last block on a case-set page stands clear of the page's end, and not by a whole screen. */
const PAGE_END_GAP: GapPair = {
  above: '[data-region="L2"], .aac-banner[data-case-set]',
  below: PAGE_END,
  max: 64,
};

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
        gaps: RECEIPT_GAPS[r.id] ?? [],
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
        // A standard_history/6 card someone was sent: the by-kind lines under the outcomes (capsule-viewer#1561).
        [
          "history-card-v6",
          "card-theirs-v6",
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
        gaps: HISTORY_GAPS[id] ?? [],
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
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [...REPORT_GAPS],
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
      id: "report-generic",
      template: "report",
      fixture: "vectors/contract-report-page/cases.json result-generic",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0",
      region: '[data-page="contract-report"][data-level="L0"]',
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [],
      probe: "none",
      html: async () => {
        const c = (
          repoJson("vectors", "contract-report-page", "cases.json") as {
            cases: { name: string; bundle: Obj }[];
          }
        ).cases.find((x) => x.name === "result-generic");
        if (c === undefined)
          throw new Error("no contract report case result-generic");
        return emitted(c.bundle, null, {});
      },
    },
    {
      id: "report-rows",
      template: "report",
      fixture: "ts/test/testdata/report-rows-bundle.json, sealed unsigned",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0 (the report/v1 rules page)",
      region: '[data-page="report-rows"]',
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [],
      probe: "none",
      html: async () => {
        const source = JSON.parse(
          readFileSync(
            resolve(
              process.cwd(),
              "test",
              "testdata",
              "report-rows-bundle.json",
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
      id: "report-evaluation-summary",
      template: "report",
      fixture: "ts/test/testdata/week-bundle.json, sealed unsigned",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0 (the evaluation-summary/v1 graph page)",
      region: "[data-report-date]",
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [],
      probe: "none",
      html: async () => {
        const source = JSON.parse(
          readFileSync(
            resolve(process.cwd(), "test", "testdata", "week-bundle.json"),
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
      id: "report-outcomes",
      template: "report",
      fixture: "ts/test/testdata/outcome-report-bundle.json, sealed unsigned",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0",
      region: REPORT_ROOT.outcomes,
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [...REPORT_GAPS],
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
      // The Outcomes report with a signed checkpoint and no witness receipt,
      // under the case-set notice: the seal bar draws its detail line AND the
      // not-witnessed notice, the one case where those two stack (#1078).
      id: "report-outcomes-witnessed",
      template: "report",
      fixture:
        "ts/test/testdata/outcome-report-bundle.json, sealed with a signed checkpoint (no witness receipt), with evidencebook's case-set notice after #app",
      host: "emitEvidenceGraphHtml page, no module, capsulectl's verifier hint, depth L0, <div class=aac-banner data-case-set> after #app",
      region: REPORT_ROOT.outcomes,
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      gaps: [
        pair(".cv-shell-bar", ".cv-banner-detail", "group"),
        pair(
          ".cv-banner-detail:not(.cv-witness-notice)",
          ".cv-witness-notice",
          "group",
        ),
        ...NOTICE_AFTER,
        PAGE_END_GAP,
      ],
      probe: "none",
      caseSet: true,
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
        const html = await emitted(
          (await sealEvidenceBundle(source, { signCheckpoint: true }))
            .bundle as Obj,
          null,
          {},
        );
        const app = '<div id="app"></div>';
        if (html.split(app).length !== 2) throw new Error("no single #app");
        return html.replace(app, app + CASE_SET_NOTICE);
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
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: ['figure[data-view="calendar"] table.cv-cal'],
      gaps: [...REPORT_GAPS],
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
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: ['figure[data-view="calendar"] table.cv-cal'],
      gaps: [
        ...REPORT_GAPS,
        ...CASE_SET_GAPS,
        ...AIRLINE_CASE_SET_GAPS,
        ...NOTICE_AFTER,
        PAGE_END_GAP,
      ],
      probe: "none",
      caseSet: true,
      html: () => airlineWeek(true),
    },
    {
      // The case cards live once, in All obligations (capsule-viewer#1281):
      // the same case-set page with that view picked, so the stack of cards
      // is drawn in pixels and its steps guarded.
      id: "report-airline-week-all",
      template: "report",
      fixture:
        "ts/test/testdata/airline-case-set-week.{bundle,options}.json with evidencebook's case-set notice",
      host: "the report-airline-week-case-set page with All obligations picked",
      region: REPORT_ROOT.outcomes,
      schemes: ["light"],
      widths: REPORT_WIDTHS,
      view: "all",
      gaps: [CASE_CARD_STACK],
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
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: [
        'figure[data-view="calendar"] table.cv-cal',
        'figure[data-view="calendar"] .cv-legend',
      ],
      gaps: [...REPORT_GAPS, ...CASE_SET_GAPS, ...NOTICE_AFTER, PAGE_END_GAP],
      probe: "none",
      caseSet: true,
      html: () => caseSetWeek("eu-case-set-week", true),
    },
    {
      // The airline week with evidencebook's case-set notice BEFORE #app,
      // where the #963 mockup and the first look PR put it: the notice then
      // sits directly above the title band, and a gap under it is what keeps
      // it off the band (capsule-viewer#1078).
      id: "report-airline-week-notice-first",
      template: "report",
      fixture:
        "ts/test/testdata/airline-case-set-week.{bundle,options}.json with evidencebook's case-set notice before #app",
      host: "the report-airline-week page with <div class=aac-banner data-case-set> before #app",
      region: REPORT_ROOT.outcomes,
      schemes: ["light", "dark"],
      widths: REPORT_WIDTHS,
      view: "day",
      ready: ['figure[data-view="calendar"] table.cv-cal'],
      probe: "none",
      caseSet: true,
      gaps: [
        pair(
          ".aac-banner[data-case-set]",
          'header[data-presentation="header"]',
        ),
        ...CASE_SET_GAPS,
        PAGE_END_GAP,
      ],
      html: () => caseSetWeek("airline-case-set-week", "before"),
    },
    {
      // The standalone History card module (src/capsule_viewer/static/
      // standard_history_card.js and standard_history.css), which no other
      // page here draws: the card of tests/testdata/standard-history
      // person-shared on the module's own host page, with the fold-out the
      // card carries under it (capsule-viewer#283, #1078).
      id: "history-card-standalone",
      template: "history",
      fixture:
        "tests/testdata/standard-history/person-shared.{bundle,verify}.json",
      host: "the standard_history_card.js module on a bare kit page (js-tests/standard_history_card.test.js's host)",
      region: '[data-level="L0"] .cv-sh',
      schemes: ["light"],
      widths: WIDTHS,
      probe: "none",
      gaps: [
        pair('[data-level="L0"] .cv-sh', '[data-sh-level="L1"]'),
        pair('[data-sh-level="L1"]', '[data-sh-level="L2"]'),
      ],
      html: async () => standardHistoryPage("person-shared"),
    },
    {
      // The same module drawing a standard_history/6 card (capsule-viewer#1561): the counts by kind under the outcomes.
      id: "history-card-standalone-v6",
      template: "history",
      fixture:
        "vectors/standard-history-v0/vectors-6.json counts-by-kind, in tests/testdata/standard-history/person-shared.{bundle,verify}.json",
      host: "the standard_history_card.js module on a bare kit page (js-tests/standard_history_6_card.test.js's host)",
      region: '[data-level="L0"] .cv-sh',
      schemes: ["light"],
      widths: WIDTHS,
      probe: "none",
      gaps: [
        pair('[data-level="L0"] .cv-sh', '[data-sh-level="L1"]'),
        pair('[data-sh-level="L1"]', '[data-sh-level="L2"]'),
      ],
      html: async () => standardHistoryPage("person-shared", true),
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
async function caseSetWeek(
  fixture: string,
  notice: boolean | "before",
): Promise<string> {
  const testdata = (name: string): Obj =>
    JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
    ) as Obj;
  const html = await emitted(
    testdata(`${fixture}.bundle.json`),
    null,
    testdata(`${fixture}.options.json`),
  );
  if (notice === false) return html;
  const app = '<div id="app"></div>';
  if (html.split(app).length !== 2) throw new Error("no single #app");
  return html.replace(
    app,
    notice === "before" ? CASE_SET_NOTICE + app : app + CASE_SET_NOTICE,
  );
}

/**
 * The report pages that keep the shell's own column (1rem gutter, 60rem), not the one the redesigned reports draw
 * (#942): the report/v1 rules page and the evaluation summary. The one-column rule does not apply to them.
 */
export const SHELL_COLUMN_REPORTS: readonly string[] = [
  "report-rows",
  "report-evaluation-summary",
];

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
    schemes: ["light", "dark"],
    widths: REPORT_WIDTHS,
    gaps: [],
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

/**
 * The standalone History card module on the page js-tests/standard_history_card.test.js
 * draws it on: a bare kit page with three level hosts, the module's script
 * inlined, and the model built from a stand-in verified context.
 */
function standardHistoryPage(name: string, as6?: boolean): string {
  const dir = resolve(
    process.cwd(),
    "..",
    "tests",
    "testdata",
    "standard-history",
  );
  const read = (...parts: string[]): string =>
    readFileSync(resolve(dir, ...parts), "utf8");
  const script = readFileSync(
    resolve(
      process.cwd(),
      "..",
      "src",
      "capsule_viewer",
      "static",
      "standard_history_card.js",
    ),
    "utf8",
  );
  const bundle = JSON.parse(read(`${name}.bundle.json`)) as Obj;
  // A /6 page: evidencebook's vector `counts-by-kind` card and its block (vectors/standard-history-v0/vectors-6.json) in the
  // committed bundle, in memory and not re-sealed, as the root js-tests make (js-tests/standard_history_6_card.test.js).
  const six = as6
    ? (
        repoJson("vectors", "standard-history-v0", "vectors-6.json") as {
          cases: { id: string; inputs: Obj }[];
        }
      ).cases.find((c) => c.id === "counts-by-kind")?.inputs
    : undefined;
  if (as6 && six === undefined) throw new Error("no vector counts-by-kind");
  if (six !== undefined)
    (bundle["extensions"] as Obj)["x-standard-history/v0"] = {
      policy: six["policy"],
      as_of: six["as_of"],
    };
  const ctx = standInContext(bundle, {
    verify: JSON.parse(read("verify", `${name}.json`)) as Obj,
  }) as {
    bundle: Obj;
    root: unknown;
    verification: unknown;
    resolvedDisclosures: Map<unknown, unknown>;
  };
  if (six !== undefined) {
    const r = ctx.resolvedDisclosures.get(ctx.root) as Obj;
    ctx.resolvedDisclosures.set(ctx.root, {
      ...r,
      agent_input: { state: "disclosed", payload: six["card"] },
    });
  }
  const data = JSON.stringify({
    bundle: ctx.bundle,
    root: ctx.root,
    verification: ctx.verification,
    disclosures: [...ctx.resolvedDisclosures],
  }).replace(/</gu, "\\u003c");
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>History card</title></head>
<body class="cv-kit"><main class="cv-page"><div data-level="L0"></div><div data-level="L1"></div><div data-level="L2"></div></main>
<script>var EvidenceGraph = { registerPresentation: function (m) { window.__sh = m; } };</script>
<script>${script}</script>
<script>(function () { var d = ${data}, m = window.__sh, q = function (l) { return document.querySelector('[data-level="' + l + '"]'); };
var ctx = { bundle: d.bundle, root: d.root, verification: d.verification, resolvedDisclosures: new Map(d.disclosures) };
if (m.canRender(ctx)) window.__drawn = m.buildModel(ctx).then(function (model) { m.render(model, { L0: q("L0"), L1: q("L1"), L2: q("L2"), depth: "L0" }, {}); }); })();</script></body></html>`;
}
