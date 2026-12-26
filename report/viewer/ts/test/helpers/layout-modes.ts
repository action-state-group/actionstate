// SPDX-License-Identifier: Apache-2.0
/**
 * The modes the layout checks run over (capsule-viewer#556 step 7): every mode
 * of every template that has a fixture, each drawn as a host draws it, with
 * the fields its first phone screen must hold (V1) and who the copy is for
 * (D1, which fixes the zone V8 expects).
 *
 * A template PR adds the modes it makes and removes the KNOWN entries
 * (layout-checks-browser.test.ts) its pages no longer need.
 *
 * Module pages are the complete pages of one-viewer-pages.ts (the core runtime
 * and the module script, depth L0: the page a reader first lands on); History
 * pages are `historyViewDocument` of the vectors' cases.
 */
import { packifyEuPage } from "./eu-pack.js";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { historyViewDocument } from "../../src/history-view.js";
import { dealV1, modulePage, type Obj } from "./one-viewer-pages.js";
import { sealEvidenceBundle } from "./sealed-bundle.js";
import type { Audience, MustSee } from "./layout-checks.js";

export type Template = "R1" | "R2" | "H" | "C";

export interface Mode {
  /** `<template> <mode> (<fixture>)`: the id a KNOWN entry names. */
  readonly name: string;
  readonly template: Template;
  readonly audience: Audience;
  readonly mustSee: Record<string, MustSee>;
  html(): Promise<string>;
}

const read = (...parts: string[]): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "..", ...parts), "utf8"),
  ) as Obj;
const receipt = (name: string): Obj =>
  read("tests", "testdata", "receipt", name);

/** The first-screen fields of a receipt (#556 V1): the item or other side, the amount, the outcome sentence. */
const OUTCOME =
  /\b(met|not met|ruled|not evaluable|incomplete|verified|declined|settled|paid|signed)\b/iu;
// US dollars read "$200.00" (#1783); other currencies follow the figure.
const AMOUNT = /(\$\d|\b\d[\d,.]*\s?(msat|sat|EUR|eur)\b)/u;

const R1_KEEP: Record<string, MustSee> = {
  "other-party": { selector: '[data-surface="party"]' },
  item: { selector: '[data-tile="item"]' },
  amount: { text: AMOUNT },
  outcome: { selector: "[data-top-line]" },
};
/** A keep copy whose fixture carries neither a sealed offer nor a payment record: a field a fixture lacks is not listed (#556 V1). */
const R1_KEEP_BARE: Record<string, MustSee> = {
  "other-party": R1_KEEP["other-party"]!,
  outcome: R1_KEEP["outcome"]!,
};
/** The ruled dispute's keep copy carries an amount but no sealed offer. */
const R1_KEEP_NO_ITEM: Record<string, MustSee> = {
  ...R1_KEEP_BARE,
  amount: R1_KEEP["amount"]!,
};
const R1_SENT: Record<string, MustSee> = {
  item: { selector: '[data-tile="item"]' },
  amount: { text: AMOUNT },
  outcome: { selector: "[data-top-line]" },
  "leaves-out": {
    text: /leaves? out|left out|not (?:shown|included)|withheld/iu,
  },
};
const R1_ADJUDICATOR: Record<string, MustSee> = {
  outcome: { selector: "[data-top-line]" },
  "leaves-out": {
    text: /leaves? out|left out|not (?:shown|included)|withheld|lists nothing/iu,
  },
};
const R2: Record<string, MustSee> = {
  amount: { text: AMOUNT },
  outcome: { text: OUTCOME },
};

const dealMode = (
  name: string,
  dir: string[],
  file: string,
  audience: Audience,
  mustSee: Record<string, MustSee>,
  options: Obj = {},
): Mode => ({
  name: `R1 ${name}`,
  template: "R1",
  audience,
  mustSee,
  html: () =>
    modulePage(
      "receipt deal/v1",
      name,
      dealV1(...dir, `${file}.bundle.json`),
      "deal",
      {
        depth: "L0",
        verifierReport: dealV1(...dir, `${file}.verify.json`),
        ...options,
      },
    ).html(),
});

const meshMode = (
  name: string,
  kind: "unilateral" | "provider",
  file: string,
): Mode => ({
  name: `R2 ${name}`,
  template: "R2",
  audience: "private",
  mustSee: R2,
  html: () =>
    modulePage(
      `receipt ${kind}/v0`,
      file,
      receipt(`${file}.bundle.json`),
      kind,
      {
        depth: "L0",
        audience: "keep",
        verifierReport: receipt(`${file}.verify.json`),
      },
    ).html(),
});

/** A node page that lists deals (#556 V1, #657): this run's count with its outcomes, and when its log was last sealed. */
const HISTORY_NODE_FIRST: Record<string, MustSee> = {
  count: { text: /\b\d+\s+deals?\b/iu },
  outcome: { text: OUTCOME },
  "last-sealed-time": { text: /\blast sealed\b[^\n]*\d{1,2}:\d{2}/iu },
};
const HISTORY_DEALS_FIRST: Record<string, MustSee> = {
  // The owner's page (#556 V1): this run's count with its outcome, and the sample tile.
  outcome: { text: OUTCOME },
  count: { text: /\b\d+\s+(?:deals?|agreements?|orders?|sales?)\b/iu },
};
const HISTORY_SHARED_FIRST: Record<string, MustSee> = {
  outcome: { text: OUTCOME },
};

/** History cases whose page is made to send, by the audience the case itself names. */
function historyAudience(name: string, input: Obj): Audience {
  const kind = (input["audience"] as Obj | undefined)?.["kind"];
  // The saved mesh Evidence page is made to send (#556 D1); a live node's
  // view of "anyone" is either, so only a zone is asked of it.
  if (name.startsWith("mesh-saved-evidence")) return "sent";
  if (kind === "private") return "private";
  if (kind === "shared") return "sent";
  return "either";
}

/** A page that lists no deal says so in a sentence, which is its first-screen field. */
const HISTORY_STATE_SENTENCE: Record<string, RegExp> = {
  "mesh-no-checkpoints": /No deals yet/u,
  "goose-no-checkpoints": /No deals yet/u,
  "mesh-empty-sealed": /No deals yet · \d+ entries in this node's sealed log/u,
  "mesh-service-history":
    /No deals shown · \d+ entries in this node's sealed log/u,
  "mesh-refused": /declined to answer/u,
  "mesh-chain-fails": /didn't verify/u,
  "mesh-unreadable": /could not read the answer/u,
};

function historyModes(): Mode[] {
  const cases = (
    read("vectors", "history-view", "cases.json") as {
      cases: Record<string, Obj>;
    }
  ).cases;
  return Object.entries(cases).map(([name, input]) => {
    // One History template (#657): a node page and a person's own store differ in their first line, not their layout.
    const node = (input["holder"] as Obj | undefined)?.["node"] !== undefined;
    const audience = historyAudience(name, input);
    const listsDeals = Array.isArray(input["rows"]) && input["rows"].length > 0;
    return {
      name: `H ${name}`,
      template: "H",
      audience,
      mustSee: HISTORY_STATE_SENTENCE[name]
        ? { state: { text: HISTORY_STATE_SENTENCE[name]! } }
        : node
          ? listsDeals
            ? HISTORY_NODE_FIRST
            : { state: { text: /No deals (?:yet|shown)/u } }
          : audience === "private"
            ? (() => {
                const sample =
                  typeof input["sample"] === "number" && input["sample"] > 0;
                // (#2422 H5: the totals are the signed file's, so a count is always drawn; the sample count is one labelled line.)
                return {
                  ...HISTORY_DEALS_FIRST,
                  // The sample line is the page's own element, and only a
                  // case that carries sample deals has one.
                  ...(sample
                    ? { "sample-line": { selector: '[data-history="sample"]' } }
                    : {}),
                };
              })()
            : HISTORY_SHARED_FIRST,
      html: async () => historyViewDocument(input),
    } satisfies Mode;
  });
}

/**
 * V1 for a contract report (#1282, presentation contract 9.1; Steven's 8 Dec
 * readability review, ruled yes on #1298): the first phone screen holds the
 * module's one line (the answer) and the verification banner. The sealed
 * aggregate, the check counts and the link to the first requirement row with
 * Not met results follow the banner, and are checked to be on the page in
 * that order by the browser tests, not by the first screen. Before #1282 (#605,
 * Steven's ruling u1629) the first screen held the aggregate, the counts and
 * that link. Every report fixture has Not met rows; a fixture without any
 * would not list the link (#556 V1: a field a fixture lacks is not listed).
 *
 * A rule report opens on the first screen (actionstate#3307): its headline is
 * the answer and its check line the verification; an Outcomes report has no
 * first screen and keeps the module's line and the banner.
 */
const REPORT_FIRST_SCREEN: Record<string, MustSee> = {
  answer: { selector: ".cv-first-headline, [data-opening]" },
  banner: { selector: ".cv-first-line, .cv-shell-bar [data-verify]" },
};

function reportModes(): Mode[] {
  const cases = (
    read("vectors", "contract-report-page", "cases.json") as {
      cases: { name: string; bundle: Obj }[];
    }
  ).cases;
  return cases.map((c) => ({
    name: `C ${c.name}`,
    template: "C" as const,
    audience: "either" as const,
    mustSee: REPORT_FIRST_SCREEN,
    html: () =>
      modulePage("contract report", c.name, c.bundle, null, {
        depth: "L0",
      }).html(),
  }));
}

/** The outcome report (C Outcomes): the judge pipeline's 50-conversation fixture, sealed as the outcome-report view test seals it. */
function outcomeModes(): Mode[] {
  return [
    {
      name: "C outcome report (50 conversations)",
      template: "C",
      audience: "either",
      mustSee: REPORT_FIRST_SCREEN,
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
        const sealed = await sealEvidenceBundle(source);
        const { bundle, options } = packifyEuPage(sealed.bundle, {
          depth: "L0",
        });
        return modulePage(
          "contract report",
          "outcome",
          bundle,
          null,
          options,
        ).html();
      },
    },
  ];
}

export const MODES: readonly Mode[] = [
  // R1: keep (buyer's and seller's), counterparty, adjudicator.
  dealMode("keep copy", [], "keep-copy", "private", R1_KEEP_BARE),
  dealMode("ruled dispute", [], "ruled-dispute", "private", R1_KEEP_NO_ITEM),
  // The buyer's keep copy of a deal paid in full, given its offer: item, amount, outcome.
  dealMode(
    "buyer keep copy, paid, with its offer",
    ["buyer-paid"],
    "keep-copy",
    "private",
    R1_KEEP,
    { dealOffer: dealV1("buyer-paid", "keep-copy.offer.json") },
  ),
  dealMode("counterparty copy", [], "counterparty-copy", "sent", {
    amount: R1_SENT["amount"]!,
    outcome: R1_SENT["outcome"]!,
    "leaves-out": R1_SENT["leaves-out"]!,
  }),
  dealMode(
    "adjudicator copy",
    ["view-model"],
    "adjudicator-copy",
    "sent",
    R1_ADJUDICATOR,
  ),
  // R2: payer and provider (the mesh exchange).
  meshMode("payer", "unilateral", "mesh-payer-selected"),
  meshMode("provider", "provider", "mesh-provider-selected"),
  ...historyModes(),
  ...reportModes(),
  ...outcomeModes(),
];
