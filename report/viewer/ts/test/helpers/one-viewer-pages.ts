// SPDX-License-Identifier: Apache-2.0
/**
 * Every page-producing entry point of capsule-viewer with its fixtures, each
 * emitted as a host emits it, for the acceptance test of section 2.2 of
 * docs/design/one-viewer.md (row 2 of its section 3, capsule-viewer#524).
 *
 * Module pages (the receipts, provider, contract report, and a page with no
 * module) are emitted through `emitEvidenceGraphHtml` with the core runtime
 * built from `src/browser.ts` and the module script go/receipt ships, as
 * `capsulectl deal report --html` emits them. The History card and row view
 * come from `historyViewDocument`, and `historyViewHtml` inside a static
 * shell, as loop's copy embeds it.
 */
import { packifyEuPage } from "./eu-pack.js";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { build } from "esbuild";
import {
  emitEvidenceGraphHtml,
  escapeJsonForHtmlScript,
} from "../../src/emitter.js";
import {
  historyViewDocument,
  historyViewHtml,
  historyViewStyles,
} from "../../src/history-view.js";
import { jcs, jsonDigest } from "@action-state-group/agent-action-capsule";
import { readdirSync } from "node:fs";
import { TEST_KEYS, sealEvidenceBundle } from "./sealed-bundle.js";
import { CHECKUP_MANIFEST } from "../../src/checkup-module.js";
import { HISTORY_SELECTION_MANIFEST } from "../../src/history-selection-module.js";
import { checkupBundle, RECORD } from "./checkup-bundle.js";
import { scopeDisclosures } from "../../src/presentation-fragment.js";
import {
  DEAL_A,
  DEAL_B,
  dealCopy,
  pickBundle,
} from "./history-selection-bundle.js";

export type Obj = Record<string, unknown>;

const repo = (...parts: string[]): string =>
  readFileSync(resolve(process.cwd(), "..", ...parts), "utf8");
const json = (...parts: string[]): Obj => JSON.parse(repo(...parts)) as Obj;
export const hex = (value: string): string =>
  createHash("sha256").update(value, "utf8").digest("hex");

let runtime: Promise<string> | undefined;
/** The core runtime as a page carries it, built once per run. */
export function coreRuntime(): Promise<string> {
  runtime ??= build({
    entryPoints: [resolve(process.cwd(), "src", "browser.ts")],
    bundle: true,
    format: "iife",
    globalName: "EvidenceGraph",
    // As scripts/build-iife.mjs ships it (#1284), so these pages run the runtime a page carries.
    minify: true,
    footer: {
      js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
    },
    write: false,
  }).then((r) => r.outputFiles[0]!.text);
  return runtime;
}

/** A go/receipt module script and the styles its manifest pins. */
export function receiptModule(kind: string) {
  const code = repo("go", "receipt", `receipt_${kind}.js`);
  const manifest = json("go", "receipt", `manifest-${kind}.json`) as {
    executable: { style_sha256: string[] };
  };
  return {
    code,
    sha256: hex(code),
    styleSha256: manifest.executable.style_sha256,
  };
}

/** How the page carries what a reader re-checks. */
export type Shape =
  /** A bundle, drawn by the core runtime (and a module). */
  | "bundle"
  /** The History card: its own card bundle, as capsulectl verify answered it. */
  | "card"
  /** Rows with no bundle of their own (section 2.2 point 2's exception). */
  | "rows";

/** The core's one check list, as the page is expected to draw it. */
export interface CoreLists {
  readonly page: readonly string[];
  readonly failed: readonly string[];
  readonly notChecked: readonly string[];
  /** capsulectl's rows, `<name>:<status>`. */
  readonly capsulectl: readonly string[];
}

/** The states the negative fixtures target (each checked in `violations`). */
export type Target =
  | "no-report"
  | "report-refused"
  | "report-unbound"
  | "checkpoint-signature claimed by no one"
  | "checkpoint-signature failed"
  | "producer-signatures not run"
  | "unsigned: not verified"
  | "graph_closure not run"
  | "rows not run";

export interface PageCase {
  /** `<entry point> / <fixture>`. */
  readonly name: string;
  /** The entry point. */
  readonly entry: string;
  readonly shape: Shape;
  /** The bundle the page is drawn from (bundle pages). */
  readonly bundle?: Obj;
  /** capsulectl's report given beside the bundle, if any. */
  readonly report?: Obj;
  /** The shaped input (History pages). */
  readonly input?: Obj;
  /** The exact lists the page must draw, stated by hand (point 1). */
  readonly core?: CoreLists;
  /** For a negative fixture: the state it targets, which must hold first. */
  readonly target?: Target;
  /** The element the entry point's module (or view) draws; the page fails without it. */
  readonly region: string;
  /** Run the page with no SubtleCrypto (a browser-capability negative case). */
  readonly noWebCrypto?: boolean;
  html(): Promise<string>;
}

/**
 * The re-check command a host passes as `verifierHint` on the pages the neutral core draws with no receipt
 * module (the core's own pages, the contract report, the sent-History page). The core names no command itself
 * (Sherlock2 2026-11-28, #532); capsulectl, the host that draws these pages in production, passes this one,
 * so the acceptance test opens them as that host does. A receipt module names its own command.
 */
export const HOST_HINT = "capsulectl verify --bundle <file>";

export function modulePage(
  entry: string,
  name: string,
  bundle: Obj,
  kind: string | null,
  options: Obj,
  extra: Partial<PageCase> = {},
  bootstrapExtra = "",
): PageCase {
  const report = options["verifierReport"] as Obj | undefined;
  return {
    name: `${entry} / ${name}`,
    entry,
    shape: "bundle",
    bundle,
    region:
      kind === null
        ? '[data-page="verification"]'
        : `[data-receipt-module="capsuleviewer.receipt.${kind}/${kind === "deal" ? "v1" : "v0"}"]`,
    ...(report === undefined ? {} : { report }),
    ...extra,
    async html() {
      const core = await coreRuntime();
      return emitEvidenceGraphHtml(bundle, core, {
        coreRuntimeSha256: hex(core),
        modules: kind === null ? [] : [receiptModule(kind)],
        bootstrap: `const OPTIONS = ${escapeJsonForHtmlScript(JSON.stringify({ depth: "L2", ...(kind === null ? { verifierHint: HOST_HINT } : {}), ...options }))}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);${bootstrapExtra}`,
      });
    },
  };
}

export const receipt = (name: string): Obj =>
  json("tests", "testdata", "receipt", name);
export const dealV1 = (...p: string[]): Obj =>
  json("tests", "testdata", "deal-v1", ...p);

/** The checks AAC's strict verifier runs on a fully signed bundle in a browser. */
const ALL_PAGE = [
  "record-digests",
  "record-rules",
  "closure",
  "range",
  "membership",
  "checkpoint-signature",
  "disclosures",
  "producer-signatures",
];
const BILATERAL_PAGE = [...ALL_PAGE, "composed"];
const none = { failed: [], notChecked: [], capsulectl: [] };

function v0Pages(): PageCase[] {
  const pages: [string, string][] = [
    ["unilateral", "keep"],
    ["unilateral", "counterparty"],
    ["unilateral", "adjudicator"],
    // A standalone report the page checks itself (summary.standalone.here).
    ["unilateral", "main-standalone-keep"],
    ["seller", "seller-keep"],
    ["seller", "seller-counterparty"],
    ["bilateral", "bilateral-keep"],
    ["bilateral", "bilateral-counterparty"],
  ];
  return [
    ...pages.map(([kind, f]) =>
      modulePage(
        `receipt ${kind}/v0`,
        f,
        receipt(`${f}.bundle.json`),
        kind,
        { verifierReport: receipt(`${f}.verify.json`) },
        {
          core: {
            ...none,
            page: kind === "bilateral" ? BILATERAL_PAGE : ALL_PAGE,
          },
        },
      ),
    ),
    // Negative, per kind: capsulectl's report for another bundle, which the
    // page must refuse; the page's own checks still run.
    ...(
      [
        ["unilateral", "keep", "counterparty", ALL_PAGE],
        ["seller", "seller-keep", "seller-counterparty", ALL_PAGE],
        [
          "bilateral",
          "bilateral-keep",
          "bilateral-counterparty",
          BILATERAL_PAGE,
        ],
      ] as const
    ).map(([kind, f, other, page]) =>
      modulePage(
        `receipt ${kind}/v0`,
        `${f} + another bundle's report`,
        receipt(`${f}.bundle.json`),
        kind,
        { verifierReport: receipt(`${other}.verify.json`) },
        { core: { ...none, page }, target: "report-refused" },
      ),
    ),
  ];
}

/** The provider's copy: no range certificate and no disclosed payloads to check. */
// The fixture declares closure_depth 0: the closure walk follows no link, so the page lists it as not checked (#2502).
const PROVIDER: CoreLists = {
  ...none,
  page: [
    "record-digests",
    "record-rules",
    "membership",
    "checkpoint-signature",
    "producer-signatures",
  ],
  notChecked: ["closure"],
};

function providerPages(): PageCase[] {
  return [
    modulePage(
      "receipt provider/v0",
      "mesh-provider-selected",
      receipt("mesh-provider-selected.bundle.json"),
      "provider",
      // The provider receipt is drawn for its holder only.
      {
        audience: "keep",
        verifierReport: receipt("mesh-provider-selected.verify.json"),
      },
      { core: PROVIDER },
    ),
    // Negative: no report beside the bundle.
    modulePage(
      "receipt provider/v0",
      "mesh-provider-selected, no report",
      receipt("mesh-provider-selected.bundle.json"),
      "provider",
      { audience: "keep" },
      { core: PROVIDER, target: "no-report" },
    ),
  ];
}

const V1_REPORTED = [
  "producer_signatures:pass",
  "interval_coverage:pass",
  "graph_closure:pass",
  "per_record_membership:pass",
  "checkpoint:pass",
];

function dealV1Pages(): PageCase[] {
  const page = (
    path: string[],
    capsulectl: string[],
    options: Obj = {},
    extra: Partial<PageCase> = {},
  ): PageCase => {
    const name = path[path.length - 1]!;
    const dir = path.slice(0, -1);
    return modulePage(
      "receipt deal/v1",
      (extra.name as string | undefined) ?? path.join("/"),
      dealV1(...dir, `${name}.bundle.json`),
      "deal",
      { verifierReport: dealV1(...dir, `${name}.verify.json`), ...options },
      { core: { ...none, page: ALL_PAGE, capsulectl }, ...extra },
    );
  };
  return [
    page(["ruled-dispute"], [...V1_REPORTED, "counterparty_half:pass"]),
    // Case: a check only capsulectl reported (the witness), and a withheld input.
    page(["keep-copy"], [...V1_REPORTED, "witnesses:withheld"]),
    page(["counterparty-copy"], [...V1_REPORTED, "witnesses:withheld"]),
    page(
      ["view-model", "adjudicator-copy"],
      [...V1_REPORTED, "witnesses:withheld"],
    ),
    // Negative: no report beside the copy: capsulectl's rows are gone, the
    // page's own checks stay, and the receipt says it cannot check the report.
    modulePage(
      "receipt deal/v1",
      "keep-copy, no report",
      dealV1("keep-copy.bundle.json"),
      "deal",
      {},
      { core: { ...none, page: ALL_PAGE }, target: "no-report" },
    ),
    // Case: a verifier report for another bundle, which refuses the x-deal-v1
    // page (#1135).
    modulePage(
      "receipt deal/v1",
      "keep-copy + another bundle's report",
      dealV1("keep-copy.bundle.json"),
      "deal",
      { verifierReport: dealV1("ruled-dispute.verify.json") },
      { target: "report-unbound" },
    ),
  ];
}

/** A small signed bundle with no module: the core's own checks. */
const signedSource = (): Obj => ({
  root: "deal",
  records: [
    { capsule_id: "act", key_id: TEST_KEYS.a },
    {
      capsule_id: "deal",
      key_id: TEST_KEYS.a,
      chain: { parent_capsule_id: "act", relation: "derived_from" },
    },
  ],
  disclosures: {
    act: { agent_output: { step: "act", amount: 1 } },
    deal: { agent_input: { spec_version: "x-example-deal/v0", step: "open" } },
  },
});

async function corePages(): Promise<PageCase[]> {
  const signed = (
    await sealEvidenceBundle(signedSource(), { signCheckpoint: true })
  ).bundle as Obj;
  const unsigned = (await sealEvidenceBundle(signedSource())).bundle as Obj;
  const forged = structuredClone(signed);
  (forged["checkpoint"] as Obj)["timestamp"] = "2026-09-15T00:00:00Z";
  const all = [
    "record-digests",
    "record-rules",
    "closure",
    "range",
    "membership",
    "checkpoint-signature",
    "disclosures",
    "producer-signatures",
  ];
  return [
    // Case: checks the page ran.
    modulePage(
      "core (no module)",
      "signed",
      signed,
      null,
      {},
      {
        core: { ...none, page: all },
      },
    ),
    // Case: a check absent from both (no checkpoint signature, no report).
    modulePage(
      "core (no module)",
      "unsigned checkpoint",
      unsigned,
      null,
      {},
      {
        target: "checkpoint-signature claimed by no one",
      },
    ),
    // Case: a failed check.
    modulePage(
      "core (no module)",
      "forged checkpoint",
      forged,
      null,
      {},
      {
        target: "checkpoint-signature failed",
      },
    ),
    // A browser with no SubtleCrypto cannot check producer signatures.
    modulePage(
      "core (no module)",
      "signed, no SubtleCrypto",
      signed,
      null,
      {},
      {
        noWebCrypto: true,
        target: "producer-signatures not run",
      },
    ),
  ];
}

const historyCases = (): Record<string, Obj> =>
  (
    json("vectors", "history-view", "cases.json") as {
      cases: Record<string, Obj>;
    }
  ).cases;

const historyDocument = (
  entry: string,
  name: string,
  input: Obj,
  extra: Partial<PageCase> = {},
): PageCase => ({
  name: `${entry} / ${name}`,
  entry,
  shape: "machine" in input ? "card" : "rows",
  region:
    "machine" in input ? '[data-history="proof"]' : '[data-history="view"]',
  input,
  ...extra,
  async html() {
    return historyViewDocument(input);
  },
});

/**
 * A real capsulectl History card with capsulectl verify's real answer for it
 * (tests/testdata/standard-history), as history-view-card.test.ts builds one.
 * The vectors' card cases carry made-up card text that no verifier passes, so
 * they are shapes, not pages a reader re-checks, and are left out here.
 */
function realCard(name: string): Obj {
  // A holder's own card is drawn as the holder's (the vectors' card-yours-empty frame).
  const own = name.endsWith("-own")
    ? (({ machine: _m, ...frame }) => frame)(
        historyCases()["card-yours-empty"]!,
      )
    : undefined;
  const dir = ["tests", "testdata", "standard-history"];
  const text = new TextDecoder().decode(
    jcs(json(...dir, `${name}.bundle.json`)),
  );
  const out = json(...dir, "verify", `${name}.json`) as Record<string, Obj>;
  return {
    ...(own ?? {}),
    ...(own !== undefined
      ? {}
      : {
          view: "history-view/v0",
          kind: "deal",
          surface: "neutral",
          reader: "recipient",
          holder: { name: "Rowan" },
          audience: { kind: "shared" },
          built_at: "2026-11-27T03:15:00Z",
          checked: { where: "builder", by: "capsulectl verify" },
          rows: [],
          checks: [],
        }),
    machine: {
      file: `${name}.json`,
      text,
      verify: {
        verdict: out["verdict"],
        bundle_digest: out["bundle_digest"],
        checks: Object.fromEntries(
          [
            "producer_signatures",
            "interval_coverage",
            "graph_closure",
            "per_record_membership",
            "checkpoint",
            "witnesses",
          ].map((k) => [k, out[k]!["status"]]),
        ),
      },
    },
  };
}

function historyPages(): PageCase[] {
  const cases = historyCases();
  const out: PageCase[] = [];
  for (const [name, input] of Object.entries(cases)) {
    if (name.startsWith("card-")) continue;
    // Negative: a case whose checks did not run reads not run, with no "ran" line.
    const target: { target?: Target } =
      name === "goose-no-checkpoints" ? { target: "rows not run" } : {};
    out.push(historyDocument("historyViewDocument", name, input, target));
    out.push({
      name: `historyViewHtml / ${name}`,
      entry: "historyViewHtml",
      shape: "rows",
      region: '[data-history="view"]',
      input,
      ...target,
      async html() {
        return `<!doctype html>\n<html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>History</title><style>${historyViewStyles}</style></head><body>${historyViewHtml(input)}</body></html>\n`;
      },
    });
  }
  const cards = readdirSync(
    resolve(
      process.cwd(),
      "..",
      "tests",
      "testdata",
      "standard-history",
      "verify",
    ),
  ).map((f) => f.replace(/\.json$/u, ""));
  // neg-percentage-member's root card carries an outcomes member SH §4 does not have, and neg-v5-shop-not-counted-own's
  // /5 card says `in_window.not_counted: 2` (SH 14: 0), so their pages are refused, not drawn
  // (history-view-card-disputes.test.ts and history-view-card-v5.test.ts hold those refusals).
  for (const name of cards.filter(
    (n) => n !== "neg-percentage-member" && n !== "neg-v5-shop-not-counted-own",
  ))
    out.push(historyDocument("History card", name, realCard(name)));
  // Negative: capsulectl's answer leaves one check out: that row reads not run.
  const card = realCard("person-shared");
  delete (((card["machine"] as Obj)["verify"] as Obj)["checks"] as Obj)[
    "graph_closure"
  ];
  out.push(
    historyDocument(
      "History card",
      "person-shared, graph_closure not answered",
      card,
      {
        target: "graph_closure not run",
      },
    ),
  );
  return out;
}

function contractReportPages(): PageCase[] {
  const cases = (
    json("vectors", "contract-report-page", "cases.json") as {
      cases: { name: string; bundle: Obj }[];
    }
  ).cases;
  // The vectors' reports carry no signatures and no signed checkpoint, so the
  // page runs the rest and claims neither signature check.
  const core: CoreLists = {
    ...none,
    page: [
      "record-digests",
      "record-rules",
      "closure",
      "range",
      "membership",
      "disclosures",
    ],
  };
  const region = "[data-core-strip] [data-bucket]";
  return [
    ...cases.map((c) =>
      modulePage(
        "contract report",
        c.name,
        c.bundle,
        null,
        {},
        { core, region },
      ),
    ),
    // Shared copies (D1, #595): the bundle scoped for its audience to the
    // root's disclosures, as a builder's `disclose` does, and the page told it
    // is a shared copy, as the builder tells it (`trust.copy`). The sealed
    // reports' own words are left out of these copies.
    ...cases
      .filter((c) => c.name === "eu-groups" || c.name === "result-generic")
      .map((c) =>
        modulePage(
          "contract report",
          `${c.name}, shared copy`,
          scopeDisclosures(c.bundle, {
            [c.bundle["root"] as string]: ["agent_input", "agent_output"],
          }) as Obj,
          null,
          { trust: { copy: "shared" } },
          { core, region },
        ),
      ),
    // Negative: no signature check ran, so the page may not read verified.
    modulePage(
      "contract report",
      "result-generic, unsigned",
      cases[0]!.bundle,
      null,
      {},
      { core, region, target: "unsigned: not verified" },
    ),
  ];
}

/**
 * The Outcomes report (#633): the outcome fixture sealed unsigned, as the
 * contract-report goldens seal it, in the buyer's and the operator's wording
 * packs. Drawn from the bundle's own Result, so the cards' markup is what a
 * reader opens, not a vector's.
 */
async function outcomePages(): Promise<PageCase[]> {
  const core: CoreLists = {
    ...none,
    page: [
      "record-digests",
      "record-rules",
      "closure",
      "range",
      "membership",
      "disclosures",
    ],
  };
  const region = "[data-core-strip] [data-bucket]";
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const sealed = await sealEvidenceBundle(source);
  // The old block's words go in as the host's pack (see packifyEuPage).
  const { bundle, options } = packifyEuPage(sealed.bundle, {});
  return [
    modulePage("contract report", "outcome", bundle as Obj, null, options, {
      core,
      region,
    }),
  ];
}

/**
 * A plain bundle page whose bootstrap also tries the network: the offline
 * check must report it (a self-test of point 3).
 */
export async function fetchingPage(): Promise<PageCase> {
  const page = (await corePages())[0]!;
  return modulePage(
    "core (no module)",
    "signed, fetching",
    page.bundle!,
    null,
    {},
    { core: page.core! },
    ' fetch("https://example.invalid/").catch(() => {});',
  );
}

/**
 * The sent-History module (x-history-selection/v0, capsule-viewer#524 row 8):
 * a TypeScript module of the core runtime, registered by the page's script
 * as a host registers it, with the stylesheet pin its manifest carries. Each
 * bundle is a sealed one whose outer checks pass; the negative cases break
 * only the pick-to-deals correspondence, so it is the module that refuses.
 * The re-check command is the host's (HOST_HINT): the neutral core names none
 * (capsule-viewer#532).
 */
async function historySelectionPages(): Promise<PageCase[]> {
  const ENTRY = "history selection/v0";
  const code =
    "EvidenceGraph.registerPresentation(EvidenceGraph.historySelectionModule);";
  const module = {
    code,
    sha256: hex(code),
    styleSha256: HISTORY_SELECTION_MANIFEST.executable?.style_sha256 ?? [],
  };
  const page = (
    name: string,
    bundle: Obj,
    region: string,
    lists: CoreLists | null = { ...none, page: ALL_PAGE },
  ): PageCase => ({
    name: `${ENTRY} / ${name}`,
    entry: ENTRY,
    shape: "bundle",
    bundle,
    region,
    ...(lists === null ? {} : { core: lists }),
    async html() {
      const core = await coreRuntime();
      return emitEvidenceGraphHtml(bundle, core, {
        coreRuntimeSha256: hex(core),
        modules: [module],
        bootstrap: `const OPTIONS = ${escapeJsonForHtmlScript(JSON.stringify({ depth: "L2", verifierHint: HOST_HINT }))}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);`,
      });
    },
  });
  const drawn = '[data-hs="page"]';
  const refused = '[data-hs="refused"]';
  const one = dealCopy([["2026-08-30T10:00:00Z", "dispatched"]]);
  return [
    page("two picked deals", (await pickBundle()).bundle, drawn),
    page(
      "one picked deal",
      (await pickBundle({ deals: [DEAL_A] })).bundle,
      drawn,
    ),
    // Negative: the carried copy is not the one the pick sealed.
    page(
      "a copy that is not the one sealed",
      (
        await pickBundle({
          deals: [DEAL_A],
          carried: { [DEAL_A]: one },
          digestOf: { [DEAL_A]: "0".repeat(64) },
        })
      ).bundle,
      refused,
    ),
    // Negative: the pick itself is withheld (not disclosed), so nothing can be read from it.
    page(
      "the pick withheld",
      (await pickBundle({ withhold: true })).bundle,
      refused,
      null,
    ),
    // Negative: a deal carried that the pick does not name.
    page(
      "a deal the pick does not name",
      (
        await pickBundle({
          deals: [DEAL_A],
          carried: { [DEAL_A]: one, [DEAL_B]: one },
          digestOf: { [DEAL_A]: await jsonDigest(one) },
        })
      ).bundle,
      refused,
    ),
  ];
}

/**
 * The Checkup module (actionstate.checkup/v0, actionstate#3187), registered by
 * the page's script as the other opt-in module is. A signature that does not
 * check is refused by the core before the module draws (checkup-module.test.ts).
 */
async function checkupPages(): Promise<PageCase[]> {
  const ENTRY = "checkup/v0";
  const code =
    "EvidenceGraph.registerPresentation(EvidenceGraph.checkupModule);";
  const module = {
    code,
    sha256: hex(code),
    styleSha256: CHECKUP_MANIFEST.executable?.style_sha256 ?? [],
  };
  const page = (
    name: string,
    bundle: Obj,
    region: string,
    lists: CoreLists | null = { ...none, page: ALL_PAGE },
  ): PageCase => ({
    name: `${ENTRY} / ${name}`,
    entry: ENTRY,
    shape: "bundle",
    bundle,
    region,
    ...(lists === null ? {} : { core: lists }),
    async html() {
      const core = await coreRuntime();
      return emitEvidenceGraphHtml(bundle, core, {
        coreRuntimeSha256: hex(core),
        modules: [module],
        bootstrap: `const OPTIONS = ${escapeJsonForHtmlScript(JSON.stringify({ depth: "L2", audience: "keep", verifierHint: HOST_HINT }))}; window.__drawn = renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, OPTIONS);`,
      });
    },
  });
  return [
    page(
      "a week's counts",
      await checkupBundle(),
      '[data-page="checkup"] .tiles',
    ),
    page(
      "no check counts in the record",
      await checkupBundle({
        record: Object.fromEntries(
          Object.entries(RECORD).filter(([k]) => k !== "checks"),
        ),
      }),
      '[data-page="checkup"]',
    ),
    // Negative: a check that did not run. The module draws no count over a
    // checkpoint nobody signed.
    {
      ...page(
        "a checkpoint nobody signed",
        await checkupBundle({ unsigned: true }),
        "[data-checkup-state]",
        null,
      ),
      target: "checkpoint-signature claimed by no one",
    },
  ];
}

export async function allPages(): Promise<PageCase[]> {
  return [
    ...v0Pages(),
    ...providerPages(),
    ...dealV1Pages(),
    ...(await corePages()),
    ...historyPages(),
    ...contractReportPages(),
    ...(await outcomePages()),
    ...(await historySelectionPages()),
    ...(await checkupPages()),
  ];
}
