// SPDX-License-Identifier: Apache-2.0
/**
 * The core strip: the first thing in L0 on every page whose bundle carries
 * an Evidence Result (capsule-viewer#81; presentation contract section
 * 9.1). The core draws it, never a module: the mock-judge mark when a judge
 * was a mock (decision D5 (b)), the imported line when the Result rests on
 * backfill alone (capsule-viewer#303), then the CORE identity line, then the
 * Result's sealed aggregate,
 * coverage first and then the buckets, each count beside its denominator
 * (contract-report/v1 section 2, evidence-result-v0 section 3). It carries
 * no percentage and no single figure. A page whose bundle carries no
 * Result draws no strip (the 2026-10-25 ruling on #81).
 *
 * A module, a section or a composed layout writes into L0 after the strip;
 * one that puts anything before it, or changes it, is discarded for the
 * refusal like one that alters the banner (evidence-graph-view.ts).
 */
import { wordTier } from "./chart-dataset.js";
import { copyTime } from "./report-trust.js";
import {
  utcDateOf,
  type CountMismatch,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { DEFAULT_PACKS } from "./contract-report-wording.js";
import type { Words } from "./contract-report-wording.js";
import { tagSource } from "./report-legend.js";
import { OUTCOME_FRAME_VARS } from "./frame-tokens.generated.js";
import {
  countedClaims,
  placeholderNotice,
  headlinePlaceholder,
  registerStatedJudgePins,
  tallyJudges,
} from "./report-provenance.js";
import {
  REPORT_ROOT,
  REPORT_SCOPE,
  REPORT_TOKENS_CSS,
} from "./report-tokens.generated.js";

/** The strip's marker attribute: the core's alone, refused anywhere else on a page. */
export const CORE_STRIP_ATTRIBUTE = "data-core-strip";

/**
 * The strip's stylesheet, inserted with it. The core runtime inserts it at
 * render time, so it is one of CORE_RUNTIME_STYLES and the page's CSP lists
 * its hash.
 */
export const CORE_STRIP_CSS =
  `
.cv-strip{${OUTCOME_FRAME_VARS}position:relative;margin:0 0 16px;padding:14px 18px;border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-paper,#FAF8F4);color:var(--ink);font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
.cv-strip .agg-note[data-src="core"],.cv-strip [data-src="core"]{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--aac-lit-core,#1F5C99)}
.cv-strip .mockmark{display:inline-block;margin:0 0 10px;padding:3px 10px;border:1px solid var(--aac-lit-amber-line,#F0D7A8);background:var(--gold-l);color:var(--aac-lit-amber-ink,#8A5A0B);border-radius:8px;font-weight:600;font-size:13px;line-height:1.45}
.cv-strip .agg-line{font-size:14px;margin:0 0 12px}
.cv-strip .agg-buckets{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px;align-items:stretch}
.cv-strip .agg-bucket{display:flex;flex-direction:column;gap:4px;border:1px solid var(--line);border-radius:10px;padding:10px 14px;background:var(--aac-lit-surface,#fff)}
.cv-strip .agg-bucket b{font-family:Georgia,"Iowan Old Style",Cambria,serif;font-size:28px;line-height:1.1;font-variant-numeric:tabular-nums}
.cv-strip .agg-bucket span{font-size:12.5px;color:var(--slate);overflow-wrap:anywhere}
.cv-strip .count.mismatch{font-size:12px;font-weight:600;color:var(--bad)}
.cv-strip .agg-calibration{font-size:13px;color:var(--slate);margin:-6px 0 12px}
.cv-strip .agg-excluded{font-size:13px;margin:-6px 0 12px;overflow-wrap:anywhere}
.cv-strip .agg-excluded summary{cursor:pointer}
.cv-strip .agg-excluded ul{margin:6px 0 0;padding-left:18px}
.cv-strip .agg-excluded p{margin:6px 0 0}
.cv-strip .agg-note{font-size:12.5px;color:var(--slate);margin:6px 0 0}
/* Summary is one screen: the lines that explain the counts are one tap away, and print shows them. */
@media screen{[data-depth-shown="summary"] .cv-strip [data-count-note]{display:none}}
.cv-strip .agg-fact{font-size:12.5px;color:var(--slate);margin:6px 2px 0}
.cv-strip .agg-bucket.met b{color:var(--ok)}
.cv-strip .agg-bucket.not_met b{color:var(--bad)}
.cv-strip .agg-bucket.not_evaluable b{color:var(--aac-lit-slate-2,#5F6672)}
.cv-core-id{margin:0 0 16px;padding:0;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--aac-lit-core,#1F5C99);overflow-wrap:anywhere}
.cv-core-id .agg-note{font-size:12.5px;color:var(--aac-lit-core,#1F5C99);margin:0 0 4px}
.cv-counts{margin:-4px 0 16px;padding:0;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--ink,var(--aac-lit-ink-1b2430,#1B2430));font-size:14px}
.cv-counts p{margin:0 0 6px}
.cv-counts .counts-notmet{font-weight:600;margin:8px 0 4px;color:var(--bad,var(--aac-lit-bad-b3261e,#B3261E))}
.cv-counts .counts-line b{font-variant-numeric:tabular-nums}
.cv-counts .counts-why{color:var(--rpt-muted,#5f6b7a)}
.cv-counts .counts-why a{color:inherit;text-decoration:underline}
.produced-by{margin:6px 0 0;font-size:13px;color:var(--rpt-muted,#5f6b7a)}
.produced-by [data-ph="date"]{white-space:nowrap}
@supports (color:light-dark(#000,#fff)){.produced-by,.cv-counts .counts-why{color:var(--rpt-muted,light-dark(#5f6b7a,#aab4bf))}}
.cv-counts .counts-notmet:empty{margin:0}
.cv-counts .counts-failed{margin:0;padding:0 0 0 20px;font-size:13.5px}
.cv-counts .counts-failed:empty{padding:0}
.cv-counts .counts-failed li{margin:0 0 4px;overflow-wrap:anywhere}
.cv-counts[data-exceptions] .counts-failed{list-style:none;padding:0}
.cv-counts[data-exceptions] .counts-failed li{display:grid;grid-template-columns:minmax(0,1fr) 6.5em 10.5em;gap:0 14px;overflow-wrap:normal;padding:6px 0;border-bottom:1px solid #E3E5EA;align-items:baseline}
.cv-counts[data-exceptions][data-no-share] .counts-failed li{grid-template-columns:minmax(0,1fr) 6.5em}
.cv-counts[data-exceptions] .counts-failed li.ex-head{font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);border-bottom:2px solid currentColor}
.cv-counts[data-exceptions] .ex-n,.cv-counts[data-exceptions] .ex-share{text-align:right;font-variant-numeric:tabular-nums}
.cv-counts[data-exceptions] li.ex-head span:not(:first-child){text-align:right;line-height:1.2;min-width:0;overflow-wrap:anywhere}
.cv-counts[data-exceptions] li.ex-head small{display:block;text-transform:none;letter-spacing:0;font-size:11px;white-space:nowrap}
.cv-counts[data-exceptions] .ex-n small{display:block;font-size:11px;color:var(--slate);white-space:nowrap}
@media (max-width:640px){.cv-strip .agg-buckets{grid-template-columns:minmax(0,1fr)}.cv-strip .agg-bucket{flex-direction:row;flex-wrap:wrap;align-items:baseline;gap:4px 10px}.cv-strip .agg-bucket b{font-size:22px;min-width:2.5rem}.cv-strip .agg-cap{flex:1 1 0;min-width:0}@supports (grid-template-columns:subgrid){.cv-strip .agg-buckets{grid-template-columns:max-content minmax(0,1fr)}.cv-strip .agg-bucket{display:grid;grid-column:1 / -1;grid-template-columns:subgrid;align-items:center}.cv-strip .agg-bucket b{min-width:0}.cv-strip .agg-bucket>:not(b):not(.agg-cap){grid-column:1 / -1;contain:inline-size}}.cv-strip .agg-buckets:has([data-bucket=not_checked]){gap:6px}.cv-strip .agg-buckets:has([data-bucket=not_checked]) .agg-bucket{padding-block:6px}}
@media print{.cv-strip,.cv-counts,.cv-core-id{break-inside:avoid}}
header[data-presentation="header"] .cv-band-label{display:none}
header[data-presentation="header"] h1[data-presentation-field="title"]{display:inline;margin:0;font:inherit;font-weight:bold}
header[data-presentation="header"] .cv-title-date{white-space:nowrap}
` +
  REPORT_TOKENS_CSS +
  caseSetCoreCss();

/** The check counts' marker attribute: the core's alone, like the strip's. */
export const CORE_COUNTS_ATTRIBUTE = "data-core-counts";

/**
 * The first screen's check counts (#605), drawn by the core right under the
 * strip: how many of the page's checks passed, failed and were not checked,
 * and, when any failed, a link to each failed row. The line's elements and
 * words are drawn here, with empty numbers, so the frame guard measures the
 * line a reader will see; `fillCoreCounts` writes the numbers once the
 * verification section's rows exist, the way the banner's summary line is.
 */
export function renderCoreCounts(words: Words): HTMLElement {
  const node = el("section", "cv-counts");
  node.setAttribute(CORE_COUNTS_ATTRIBUTE, "");
  node.dataset.section = "check-counts";
  // The strip's own caption for the Not met bucket, which the links go to.
  node.dataset.notMetWord = words.t("front.agg.bucket.not_met");
  // A mock or stand-in judge's verdicts say so in each link's count (evidencebook-skills#965).
  // The exceptions table's column heads (#2416 D), read from the pack's own
  // words; a pack without them draws the plain links.
  try {
    node.dataset.ruleWord = words.t("lines.col.rule");
    node.dataset.missedWord = words.t("lines.line.missed");
    node.dataset.shareWord = words.t("lines.tile.of.other", { n: "{n}" });
  } catch {
    /* a pack that does not carry them */
  }
  node.dataset.mockWord = words.t("front.chip.mock");
  node.dataset.standinWord = words.t("front.chip.standin");
  node.dataset.mockPart = words.t("front.chip.mock.part", { n: "{n}" });
  node.dataset.standinPart = words.t("front.chip.standin.part", { n: "{n}" });
  const line = el("p", "counts-line");
  const part = (key: "passed" | "failed" | "notChecked"): HTMLElement => {
    const span = el("span", "");
    const figure = el("b", "");
    figure.dataset.count = key;
    const word = key === "notChecked" ? "not_checked" : key;
    span.append(
      figure,
      document.createTextNode(` ${words.t(`front.counts.${word}`)}`),
    );
    return span;
  };
  const sep = (): Text => document.createTextNode(words.t("front.counts.sep"));
  line.append(
    document.createTextNode(`${words.t("front.counts.label")} `),
    part("passed"),
    sep(),
    part("failed"),
    sep(),
    part("notChecked"),
  );
  node.append(line);
  // The Not met label and the links' list are drawn empty too, for the same
  // reason; `fillCoreCounts` fills them, or removes them when no row is marked.
  const label = el("p", "counts-notmet");
  const list = el("ul", "counts-failed");
  list.dataset.failedRows = "";
  // One item with its link, the first row's own, so a stylesheet aimed at the
  // list's items or links is measured too.
  const first = document.createElement("li");
  first.append(el("a", ""));
  list.append(first);
  node.append(label, list);
  return node;
}

/** A requirement row with Not met results: a module marks it, and the core's counts link to it (#605). */
export const NOT_MET_ROW_ATTRIBUTE = "data-not-met-row";

/**
 * Mark `row` as a requirement row with `count` Not met results, named `name`
 * (the row's own label). The first-screen counts link to every marked row;
 * a module marks a row only from the verdicts it drew, never from a guess.
 */
export function markNotMetRow(
  row: HTMLElement,
  name: string,
  claims: readonly NotMetClaimMark[],
): void {
  row.setAttribute(NOT_MET_ROW_ATTRIBUTE, String(claims.length));
  row.dataset.rowName = name;
  // The row's own claims whose verdict is not_met (verification-display 6.2,
  // #769): the row's link counts them and lands on the first.
  row.dataset.notMetClaims = JSON.stringify(claims);
}

/** A not_met claim a module draws in a row: its id, and the id of the case card it is drawn in, when it is drawn in one. */
export interface NotMetClaimMark {
  readonly id: string;
  readonly caseId?: string;
}

/** The ids of the Result's claims whose verdict is not_met, in force and not calibration checks: the claims the first screen's counts link to (6.2, #769). */
export function notMetClaimIds(result: ResultRoot): string[] {
  return result.claims
    .filter(
      (claim) =>
        claim.verdict === "not_met" && !claim.later && !isCalibration(claim),
    )
    .map((claim) => claim.id);
}

/**
 * Whether each unit the Result judged (the `<unit>` of its claim ids,
 * `<unit>::<rule>`) is one case, so that a share of the conversations may be
 * stated (#3496). Not so when a unit is the case set judged as a whole, its
 * claims cite more than one case record, or it shares one with another unit.
 */
export function eachUnitIsACase(
  result: ResultRoot,
  /** The conversations the headline counts; a unit outside them is not looked at. */
  judged: ReadonlySet<string>,
): boolean {
  const typeOf = (digest: string): unknown => {
    const input = result.records.get(digest)?.agentInput;
    return input?.state === "disclosed"
      ? (input.payload as { record_type?: unknown } | null)?.record_type
      : undefined;
  };
  const units = new Map<string, Set<string>>();
  for (const claim of result.claims) {
    const sep = claim.id.indexOf("::");
    if (sep === -1 || isCalibration(claim)) continue;
    const unit = claim.id.slice(0, sep);
    if (!judged.has(unit)) continue;
    if (typeOf(unit) === "case_set") return false;
    const cases = units.get(unit) ?? new Set<string>();
    for (const ref of claim.evidence)
      if (typeOf(ref.digest) === "case_bundle") cases.add(ref.digest);
    units.set(unit, cases);
  }
  const taken = new Set<string>();
  for (const cases of units.values()) {
    if (cases.size > 1) return false;
    for (const digest of cases) {
      if (taken.has(digest)) return false;
      taken.add(digest);
    }
  }
  return units.size > 0;
}

/** A failed row the counts link to: the row's words and its element's id, and how many not_met claims it holds (verification-display 6.2, #769). */
export interface FailedRowLink {
  readonly text: string;
  readonly id: string;
  readonly count: number;
  /** Of those claims, how many a mock judge and how many another stand-in judged. */
  readonly mock: number;
  readonly standIn: number;
  /** Opens the row with its not_met claims visible and puts focus on the first. */
  readonly open: () => void;
}

/** Fill `node` (from `renderCoreCounts`) with the counts and the failed rows' links. */
export function fillCoreCounts(
  node: HTMLElement,
  counts: {
    readonly passed: number;
    readonly failed: number;
    readonly notChecked: number;
  },
  failedRows: readonly FailedRowLink[],
  /**
   * A case-set page's conversation total: the Not met links then read as an
   * exceptions table (#2416 D). Null on such a page whose judged units are not
   * its cases (`eachUnitIsACase`): the table then states no share (#3496).
   */
  conversations?: number | null,
  /** What the page itself states about its evidence, said in the evidence status and the labels (#2416 B, C). */
  status: StatusFacts = {},
): void {
  node.dataset.passed = String(counts.passed);
  node.dataset.failed = String(counts.failed);
  node.dataset.notChecked = String(counts.notChecked);
  for (const key of ["passed", "failed", "notChecked"] as const)
    node.querySelector<HTMLElement>(`[data-count="${key}"]`)!.textContent = fmt(
      counts[key],
    );
  // The judge the page names, never a guess: a placeholder only where the
  // Result's own pins say every counted verdict is one (`headlinePlaceholder`).
  const mockWord = node.dataset.mockWord ?? "";
  const standinWord = node.dataset.standinWord ?? "";
  const judged =
    status.judge === "mock"
      ? mockWord
      : status.judge === "standin"
        ? standinWord
        : status.judge === "both"
          ? `${mockWord} · ${standinWord}`
          : "";
  node.dataset.evaluation = judged;
  if (conversations !== undefined) drawEvidenceStatus(node, status);
  const label = node.querySelector<HTMLElement>(".counts-notmet")!;
  const list = node.querySelector<HTMLElement>(".counts-failed")!;
  if (failedRows.length === 0) {
    label.remove();
    list.remove();
    // A conversation page with nothing missed keeps its layout and print (#2416).
    if (conversations !== undefined) node.dataset.exceptions = "";
    return;
  }
  label.textContent = node.dataset.notMetWord ?? "";
  if (conversations !== undefined) {
    fillExceptions(node, label, list, failedRows, conversations);
    return;
  }
  failedRows.forEach((row, at) => {
    const item =
      at === 0 ? list.firstElementChild! : document.createElement("li");
    const link =
      at === 0 ? item.querySelector("a")! : item.appendChild(el("a", ""));
    // The row's label and its own not_met count, never one verdict for the
    // row (evidence-result-v0 section 3).
    link.textContent = notMetText(node, row);
    link.setAttribute("href", `#${row.id}`);
    link.addEventListener("click", row.open);
    if (at > 0) list.append(item);
  });
}

/**
 * The Not met links as an exceptions table: rule, missed, share of the
 * conversations, most missed first (#2416 D). The list, its items and links
 * stay (a link still opens its row); each item adds the two figures, and a
 * header item names the columns. A count a placeholder judge made says so in
 * its own cell. Words come from the pack's own keys; a pack without them
 * keeps the plain links.
 */
function fillExceptions(
  node: HTMLElement,
  label: HTMLElement,
  list: HTMLElement,
  failedRows: readonly FailedRowLink[],
  conversations: number | null,
): void {
  let heads: string[];
  try {
    heads = [
      node.dataset.ruleWord!,
      node.dataset.missedWord!,
      ...(conversations === null
        ? []
        : [node.dataset.shareWord!.replace("{n}", fmt(conversations))]),
    ];
  } catch {
    heads = [""];
  }
  if (heads.some((h) => h === undefined || h === "")) {
    failedRows.forEach((row, at) => {
      const item =
        at === 0 ? list.firstElementChild! : document.createElement("li");
      const link =
        at === 0 ? item.querySelector("a")! : item.appendChild(el("a", ""));
      link.textContent = notMetText(node, row);
      link.setAttribute("href", `#${row.id}`);
      link.addEventListener("click", row.open);
      if (at > 0) list.append(item);
    });
    return;
  }
  node.dataset.exceptions = "";
  if (conversations === null) node.dataset.noShare = "";
  label.remove();
  const sorted = [...failedRows].sort((a, b) => b.count - a.count);
  const head = document.createElement("li");
  head.className = "ex-head";
  for (const h of heads) head.append(el("span", "", h));
  // The judge is named once, under the Missed head, when one judge made every count.
  const judgeOf = (row: FailedRowLink): string =>
    row.mock === row.count
      ? (node.dataset.mockWord ?? "")
      : row.standIn === row.count
        ? (node.dataset.standinWord ?? "")
        : "";
  const judges = new Set(sorted.map(judgeOf));
  const [only] = [...judges];
  const oneJudge = judges.size === 1 && only !== "" ? only : "";
  if (oneJudge !== "") head.children[1]!.append(el("small", "", oneJudge));
  list.firstElementChild!.replaceWith(head);
  sorted.forEach((row) => {
    const item = document.createElement("li");
    const link = item.appendChild(el("a", ""));
    link.textContent = row.text;
    link.setAttribute("href", `#${row.id}`);
    link.addEventListener("click", row.open);
    const n = el("span", "ex-n", fmt(row.count));
    // A row with its own judge, when the page has more than one, says so.
    if (oneJudge === "" && judgeOf(row) !== "")
      n.append(el("small", "", judgeOf(row)));
    item.append(n);
    if (conversations !== null) {
      const share = Math.min(
        100,
        Math.round((row.count / conversations) * 100),
      );
      item.append(el("span", "ex-share", `${share}%`));
    }
    list.append(item);
  });
}

/**
 * One link's words. Every verdict in the count a placeholder judge's: the
 * judge leads ("Mock judge · 22 Not met"). Some: the count says how many, so
 * a model's verdicts are never called the mock's.
 */
function notMetText(node: HTMLElement, row: FailedRowLink): string {
  // No-break spaces: a chip never wraps as "1 Not / met" on a phone (#1353).
  // Mid-phrase the bucket's word is lower case: "1 not met" (#1457).
  const count =
    `${fmt(row.count)} ${(node.dataset.notMetWord ?? "").toLowerCase()}`
      .trim()
      .replace(/ /gu, "\u00a0");
  const { mockWord = "", standinWord = "" } = node.dataset;
  const whole =
    row.mock === row.count
      ? mockWord
      : row.standIn === row.count
        ? standinWord
        : undefined;
  if (whole !== undefined) return `${row.text} · ${whole} · ${count}`;
  const parts = [
    [row.mock, node.dataset.mockPart],
    [row.standIn, node.dataset.standinPart],
  ].flatMap(([n, part]) =>
    (n as number) > 0 ? [String(part).replace("{n}", fmt(n as number))] : [],
  );
  return `${row.text} · ${count}${parts.length > 0 ? ` (${parts.join(", ")})` : ""}`;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export const fmt = (n: number): string => n.toLocaleString("en-US");

const MONTHS = "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec".split(" ");

// A calibration claim (`type: "calibration"`) is a weekly check of the judge,
// not an evaluation of a requirement. capsulectl and evidence-result-v0
// section 4.1 count it in the sealed aggregate like a requirement, so the
// strip draws the sealed figure minus the calibration claims and gives those
// their own line: strip count + calibration checks = the sealed figure.
const CALIBRATION_CLAIM = "calibration";

type Claim = ResultRoot["claims"][number];
const isCalibration = (claim: Claim): boolean =>
  claim.type === CALIBRATION_CLAIM;

/** Whether every counted claim of a bucket that this page did not recompute is a judge's. */
const onlyJudged = (result: ResultRoot, ids: readonly string[]): boolean =>
  countedClaims(result)(ids).every(
    (c) => c.tier === "judged" || c.tier === "recomputed",
  );

/** The tile of recomputed rows the page could not check: no judge label. */
function uncheckedTile(
  count: number,
  stated: { readonly evaluatedPopulation: number },
  w: Words,
  of: string,
): HTMLElement {
  const box = el("div", "agg-bucket not_evaluable");
  box.dataset.bucket = "not_checked";
  box.dataset.count = String(count);
  box.dataset.of = String(stated.evaluatedPopulation);
  box.append(el("b", "", fmt(count)));
  const caption = el("div", "agg-cap");
  caption.append(
    tagSource(el("span", "", w.t("front.agg.bucket.not_checked")), "pack"),
    document.createTextNode(" · "),
    el("span", "agg-of", of),
  );
  box.append(caption);
  return box;
}

/** One field of the aggregate: the figure drawn and what the claims give, both without calibration claims. */
interface FieldCount {
  readonly drawn: number;
  readonly recomputed: number;
  /** The sealed figure minus its calibration claims is not the claims' figure minus theirs. */
  readonly gap: boolean;
}

/**
 * The one place that takes calibration claims out of a field. The sealed
 * side loses every in-force calibration claim the sealed figure counts (for a
 * bucket, the ones its sealed list names); the claims' side loses the ones
 * `recomputeCounts` counted, which leaves a claim that failed verification
 * out of the unknown and verdict counts. `not_yet_in_force` is left as
 * sealed: a later calibration claim is readiness, not an evaluation, and
 * appears on no line. A sealed figure below the calibration claims it should
 * hold is malformed; it is drawn unchanged and the marker fires.
 */
function fieldCount(
  result: ResultRoot,
  field: CountMismatch["field"],
  sealed: number,
  bucketIds?: readonly string[],
): FieldCount {
  const mismatch = result.countMismatches.find((e) => e.field === field);
  const recomputed = mismatch === undefined ? sealed : mismatch.recomputed;
  const calibration = result.claims.filter((c) => isCalibration(c) && !c.later);
  const counted = (c: Claim): boolean =>
    field === "evaluated_population"
      ? true
      : field === "unknown_count"
        ? c.sufficiency === "UNKNOWN"
        : field !== "not_yet_in_force" &&
          c.verdict === field.slice("buckets.".length);
  const sealedSide = calibration.filter(
    (c) =>
      field === "evaluated_population" ||
      (bucketIds === undefined ? counted(c) : bucketIds.includes(c.id)),
  ).length;
  const claimsSide = calibration.filter(
    (c) => (field === "evaluated_population" || !c.failed) && counted(c),
  ).length;
  return {
    drawn: sealed >= sealedSide ? sealed - sealedSide : sealed,
    recomputed: recomputed >= claimsSide ? recomputed - claimsSide : recomputed,
    gap: sealed - sealedSide !== recomputed - claimsSide,
  };
}

// The aggregate is drawn as sealed less its calibration claims
// (contract-report/v1 section 2). Where the claims give another number
// (`countMismatches`), a marker beside the drawn one says what the claims
// give, so a disagreement reads as one and neither number is silently
// preferred (presentation contract section 3). The marker is suppressed only
// when the sealed figure minus its calibration claims equals the claims'
// figure minus theirs; any other gap still fires.
function mismatchMarker(
  count: FieldCount,
  field: CountMismatch["field"],
  w: Words,
): HTMLElement | undefined {
  if (!count.gap) return undefined;
  const marker = el(
    "span",
    "count mismatch",
    w.t("front.agg.mismatch", { recomputed: fmt(count.recomputed) }),
  );
  marker.dataset.countMismatch = field;
  marker.dataset.stated = String(count.drawn);
  marker.dataset.recomputed = String(count.recomputed);
  return marker;
}

/**
 * The Result's sealed aggregate, coverage first and then the buckets, each
 * count with its unit (evaluations) and beside its denominator, the
 * evaluated population every in-force claim's bucket is drawn from (ER
 * section 4.3); `unknown_count` is "evaluations with an unknown result",
 * never "unresolved". The numbers are the producer's (`statedCoverage`, the
 * `buckets` lists), with a marker wherever the claims give another. When a
 * claim is dated, or the out-of-scope switch is on, a line says the date
 * "in force" is relative to and that these are the producer's copy of the
 * contract (ER sections 4.2 and 4.3).
 */
function renderAggregate(
  result: ResultRoot,
  w: Words,
  judge?: string,
  unitsNote?: string,
): DocumentFragment {
  const out = document.createDocumentFragment();
  const sealed = result.statedCoverage;
  const calibrationInForce = result.claims.filter(
    (c) => isCalibration(c) && !c.later,
  );
  const population = fieldCount(
    result,
    "evaluated_population",
    sealed.evaluatedPopulation,
  );
  const unknown = fieldCount(result, "unknown_count", sealed.unknownCount);
  const laterCount = fieldCount(
    result,
    "not_yet_in_force",
    sealed.notYetInForce ?? 0,
  );
  const stated = {
    evaluatedPopulation: population.drawn,
    excludedNotApplicable: sealed.excludedNotApplicable,
  };
  const requirements = new Set(
    result.claims
      .filter((claim) => !claim.later && !isCalibration(claim))
      .map((claim) =>
        JSON.stringify([claim.contractRef, claim.requirementRef]),
      ),
  ).size;
  const line = el("p", "agg-line");
  const marked = (
    text: string,
    field: CountMismatch["field"],
    figure: FieldCount,
  ): void => {
    line.append(text);
    const marker = mismatchMarker(figure, field, w);
    if (marker !== undefined) line.append(" ", marker);
  };
  const checks = w.p("front.agg.evaluations", stated.evaluatedPopulation, {
    n: fmt(stated.evaluatedPopulation),
  });
  marked(
    w.t("front.agg.evaluated", {
      // What one rule check is, beside the headline's conversations (#2995 A).
      evaluations: unitsNote === undefined ? checks : `${checks} ${unitsNote}`,
      requirements: w.p("front.agg.requirements", requirements, {
        n: fmt(requirements),
      }),
    }),
    "evaluated_population",
    population,
  );
  line.append(
    " · ",
    w.t("front.agg.excluded", {
      excluded: fmt(stated.excludedNotApplicable),
    }),
    " · ",
  );
  marked(
    // With none, the line does not explain a zero (Sherlock2, #769).
    unknown.drawn === 0
      ? w.t("front.agg.unknown.none", { n: fmt(0) })
      : w.p("front.agg.unknown", unknown.drawn, {
          n: fmt(unknown.drawn),
        }),
    "unknown_count",
    unknown,
  );
  const later = sealed.notYetInForce;
  if (
    later !== undefined ||
    result.countMismatches.some((m) => m.field === "not_yet_in_force")
  ) {
    line.append(" · ");
    marked(
      w.p("front.agg.later", laterCount.drawn, { n: fmt(laterCount.drawn) }),
      "not_yet_in_force",
      laterCount,
    );
    line.dataset.notYetInForce = String(laterCount.drawn);
  }
  line.dataset.evaluated = String(stated.evaluatedPopulation);
  line.dataset.requirements = String(requirements);
  line.dataset.excluded = String(stated.excludedNotApplicable);
  line.dataset.unknown = String(unknown.drawn);
  out.append(line);
  const excluded = excludedRules(result, w);
  if (excluded !== undefined) out.append(excluded);
  if (calibrationInForce.length > 0) {
    const calibration = el(
      "p",
      "agg-calibration",
      w.p("front.agg.calibration", calibrationInForce.length, {
        n: fmt(calibrationInForce.length),
      }),
    );
    calibration.dataset.calibration = String(calibrationInForce.length);
    out.append(calibration);
  }

  const buckets = el("div", "agg-buckets");
  const of = w.p("front.agg.of", stated.evaluatedPopulation, {
    n: fmt(stated.evaluatedPopulation),
  });
  const entries: readonly [
    string,
    readonly string[] | undefined,
    CountMismatch["field"],
  ][] = [
    ["met", result.buckets.met, "buckets.met"],
    ["not_met", result.buckets.notMet, "buckets.not_met"],
    ["not_evaluable", result.buckets.notEvaluable, "buckets.not_evaluable"],
    ["out_of_scope", result.buckets.outOfScope, "buckets.out_of_scope"],
  ];
  // The as-of line is drawn for a dated claim or for a Result that states
  // `applicability_as_of` (ER 4.3, capsule-viewer#1022).
  const asOfShown =
    result.applicabilityAsOf !== undefined ||
    result.claims.some((claim) => claim.appliesFrom !== undefined);
  let fact: HTMLElement | undefined;
  for (const [verdict, ids, field] of entries) {
    if (ids === undefined) continue;
    let figure = fieldCount(result, field, ids.length, ids);
    // Undecided rows this page recomputed and could not check have no judge:
    // they get their own tile, so no judge label covers them (#1383). The two
    // tiles add up to the sealed figure.
    const rows =
      verdict === "not_evaluable"
        ? countedClaims(result)(ids).filter((c) => wordTier(c) === "recomputed")
        : [];
    const unchecked = rows.length;
    const split = unchecked > 0 && unchecked <= figure.drawn;
    const judgeHere = split && !onlyJudged(result, ids) ? undefined : judge;
    // Each tile is compared with what the claims give for its own rows: a
    // claim that failed verification is not in the claims' figure.
    let apart: FieldCount | undefined;
    if (split) {
      const kept = rows.filter((c) => !c.failed).length;
      const rest = {
        drawn: figure.drawn - unchecked,
        recomputed: figure.recomputed - kept,
      };
      apart = {
        drawn: unchecked,
        recomputed: kept,
        gap: figure.gap && unchecked !== kept,
      };
      figure = { ...rest, gap: figure.gap && rest.drawn !== rest.recomputed };
    }
    const box = el("div", `agg-bucket ${verdict}`);
    box.dataset.bucket = verdict;
    box.dataset.count = String(figure.drawn);
    box.dataset.of = String(stated.evaluatedPopulation);
    box.append(el("b", "", fmt(figure.drawn)));
    // The canvas draws the tile's caption on one line: "Met · of N ...".
    const caption = el("div", "agg-cap");
    caption.append(
      tagSource(el("span", "", w.t(`front.agg.bucket.${verdict}`)), "pack"),
      // Where every judged verdict is a placeholder judge's, each count says
      // so (evidencebook-skills#965).
      ...(judgeHere === undefined
        ? []
        : [document.createTextNode(" · "), el("span", "agg-judge", judgeHere)]),
      document.createTextNode(" · "),
      el("span", "agg-of", of),
    );
    box.append(caption);
    const marker = mismatchMarker(figure, field, w);
    if (marker !== undefined) box.append(marker);
    if (verdict === "out_of_scope" && !asOfShown) {
      // Beside its count (module spec section 2, "Copied facts"), right
      // under the tile row, never inside a tile: a note in the tile set the
      // whole row's height (capsule-viewer#942), and one under the last
      // tile only left the row uneven (capsule-viewer#1078). A dated
      // Result states it once, in the as-of line right after this last
      // tile, which labels both copied facts (capsule-viewer#995).
      fact = el("div", "agg-fact", contractFactNote(w));
      fact.dataset.contractFact = "out-of-scope";
    }
    buckets.append(box);
    if (apart !== undefined) {
      const tile = uncheckedTile(unchecked, stated, w, of);
      const differs = mismatchMarker(apart, field, w);
      if (differs !== undefined) tile.append(differs);
      buckets.append(tile);
    }
  }
  out.append(buckets);
  if (fact !== undefined) out.append(fact);
  if (asOfShown) {
    // Module spec section 2, "Copied facts": the as-of date and
    // `contract_fact.note`. A Result that states `applicability_as_of` shows
    // it labelled as the producer's, with the UTC date of `generated_at`
    // beside it, never one in place of the other; without the member the
    // as-of date is that UTC date, through `applicability.as_of`. Each word
    // is the bare date when it lacks exactly one {date}. This
    // line is drawn only with a date: a Result with the switch alone states
    // the note once, beside the count. One with both draws the out-of-scope
    // count as the buckets' last tile, right before this line, so the two
    // places are adjacent and the note is printed once, here, labelling both
    // (the spec's adjacent case; capsule-viewer#995).
    const copied = el("p", "agg-note");
    // A dated Result passed validation, so generated_at parses.
    const generated = utcDateOf(result.generatedAt) ?? result.generatedAt;
    const dated = (key: string, date: string): string => {
      const word = w.section3(key);
      // The product's date form (R6), month names fixed, never the reader's locale.
      const at = new Date(`${date}T00:00:00Z`);
      const shown = `${MONTHS[at.getUTCMonth()]!} ${at.getUTCDate()}, ${at.getUTCFullYear()}`;
      return word !== undefined && word.split("{date}").length === 2
        ? word.replace("{date}", shown)
        : shown;
    };
    const stated = result.applicabilityAsOf;
    if (stated === undefined)
      copied.append(dated("applicability.as_of", generated), " ");
    else
      copied.append(
        dated("applicability.as_of.stated", stated),
        " ",
        dated("applicability.generated_on", generated),
        " ",
      );
    copied.dataset.asOf = stated ?? generated;
    copied.append(contractFactNote(w));
    copied.dataset.copiedFacts = "contract";
    if (result.buckets.outOfScope !== undefined)
      copied.dataset.contractFact = "out-of-scope";
    out.append(copied);
  }
  appendCountNotes(out, buckets, stated.evaluatedPopulation, w);
  return out;
}

/**
 * The lines under the tiles and their as-of line (#2995 B): what "Could not be
 * checked" is, and how many rule checks have a result of Met or Not met. Both
 * are read off the drawn tiles.
 */
function appendCountNotes(
  out: DocumentFragment,
  buckets: HTMLElement,
  total: number,
  w: Words,
): void {
  const counts = new Map(
    [...buckets.children].map((b) => {
      const { bucket, count } = (b as HTMLElement).dataset;
      return [bucket!, Number(count)];
    }),
  );
  const unchecked = w.t("front.agg.unchecked.note");
  // A pack that renames the tile would leave the line naming nothing.
  if (
    counts.has("not_checked") &&
    unchecked.startsWith(`${w.t("front.agg.bucket.not_checked")}:`)
  ) {
    const line = el("p", "agg-note", unchecked);
    line.dataset.countNote = "";
    out.append(line);
  }
  const met = counts.get("met");
  const notMet = counts.get("not_met");
  const sum = [...counts.values()].reduce((a, b) => a + b, 0);
  // No sentence over figures the page marks as disagreeing with the claims,
  // or tiles that do not add up to the total.
  if (
    met === undefined ||
    notMet === undefined ||
    total === 0 ||
    sum !== total ||
    out.querySelector("[data-count-mismatch]") !== null
  )
    return;
  const n = met + notMet;
  const words = [w.t("front.agg.decided", { n: fmt(n), total: fmt(total) })];
  // Whatever has no result of Met or Not met, say where it is (Sherlock, #2995).
  if (total - n > 0)
    words.push(w.t("front.agg.decided.rest", { m: fmt(total - n) }));
  const note = el("p", "agg-note", words.join(" "));
  note.dataset.decided = String(n);
  note.dataset.countNote = "";
  out.append(note);
}

/** `contract_fact.note`: the pack's word, else the default pack's, never the raw key or nothing (module spec section 2). */
function contractFactNote(w: Words): string {
  return (
    w.section3("contract_fact.note") ??
    DEFAULT_PACKS.lines.entries["contract_fact.note"]!
  );
}

export const shortDigest = (digest: string): string =>
  digest.length > 12 ? `${digest.slice(0, 4)}…${digest.slice(-4)}` : digest;

/**
 * The packs a Result's claims cite, in order, without the calibration claims
 * a pack checks its own judge with: a calibration claim under
 * `<pack>-calibration@1` (evidencebook-skills calibration_claims.py), when a
 * non-calibration claim cites `<pack>@<version>`, is not another pack (#943).
 * A non-calibration claim always keeps its own ref.
 */
export function packRefs(claims: readonly Claim[]): string[] {
  const live = claims.filter((c) => !c.later);
  const stems = new Set(
    live
      .filter((c) => !isCalibration(c))
      .flatMap((c) => {
        const at = c.contractRef.lastIndexOf("@");
        return at > 0 ? [c.contractRef.slice(0, at)] : [];
      }),
  );
  const paired = (c: Claim): boolean =>
    isCalibration(c) &&
    c.contractRef.endsWith("-calibration@1") &&
    stems.has(c.contractRef.slice(0, -"-calibration@1".length));
  return [...new Set(live.filter((c) => !paired(c)).map((c) => c.contractRef))];
}

/**
 * The CORE identity line (Terms Pack canvas, "CORE · covers ... "): the
 * facts about this Result the core itself can read, each stated only when
 * the bundle states it. The pack and version are the claims' `contract_ref`;
 * the Result is dated by its generation time, never by a "closed" time the
 * Result does not carry (its capsule id and judge pins are in Technical
 * details, `renderCoreResultIds`, #1353). What the Result and the claims do not carry (coverage window,
 * pack digest, skills, book, agent key, controller, developer, epoch, model,
 * countersign state) is not drawn and not replaced with a placeholder.
 */
export function renderCoreIdentity(model: CoreStripModel): HTMLElement {
  const { result, words: w } = model;
  const refs = packRefs(result.claims);
  const kicker: string[] = [];
  if (refs.length === 1) {
    const at = refs[0]!.lastIndexOf("@");
    const id = refs[0]!.slice(0, at);
    kicker.push(
      // An id that ends in its version says it once (#1457 F6).
      at > 0 && !id.endsWith(`/v${refs[0]!.slice(at + 1)}`)
        ? w.t("front.core.pack", {
            id,
            version: refs[0]!.slice(at + 1),
          })
        : at > 0
          ? id
          : refs[0]!,
    );
  } else if (refs.length > 1)
    kicker.push(w.t("front.core.packs", { n: fmt(refs.length) }));
  // Never the bundle's bare ISO text (D1): a time prints in the copy's zone, named.
  const at = new Date(result.generatedAt);
  if (
    utcDateOf(result.generatedAt) !== undefined &&
    !Number.isNaN(at.getTime())
  )
    kicker.push(
      w.t("front.core.generated", { time: copyTime(at, model.copy) }),
    );
  const block = el("div", "core-id cv-core-id");
  block.dataset.section = "core-identity";
  const top = tagSource(
    el("p", "agg-note core-kicker", kicker.join(" · ")),
    "core",
  );
  top.dataset.coreKicker = "";
  block.append(top);
  return block;
}

/**
 * The Result's capsule id and the judge pins the cited reports state: what a
 * reader checks the page with, drawn in Technical details (#1353).
 */
export function renderCoreResultIds(model: CoreStripModel): HTMLElement {
  const { result, words: w } = model;
  const facts: string[] = [
    w.t("front.core.result", { digest: shortDigest(result.capsuleId) }),
  ];
  const stated = model.pinsStated === true ? ".stated" : "";
  if (model.pins.length === 1)
    facts.push(
      w.t(`front.core.pin${stated}`, { digest: shortDigest(model.pins[0]!) }),
    );
  else if (model.pins.length > 1)
    facts.push(w.t(`front.core.pins${stated}`, { n: fmt(model.pins.length) }));
  const rest = tagSource(
    el("p", "agg-note core-facts", facts.join(" · ")),
    "core",
  );
  rest.dataset.coreFacts = "";
  return rest;
}

/**
 * Whether the Result's own `coverage_report` says it rests on backfill alone
 * (capsule-viewer#303): at least one source, and every source in
 * `requirements[].sources[]` has `contemporaneous_count` 0 and
 * `backfilled_count` equal to its `record_count` (a declared source with no
 * records is 0 of 0 and does not count against it), and the sources hold at
 * least one record between them. Anything else, including a missing report
 * or a count that is not a whole number, is not "imported": the strip never
 * says it on a guess. AAC's `ResultRoot` does not
 * carry the member, so it is read from the Result document.
 */
export function backfillOnly(document: unknown): boolean {
  const isObj = (v: unknown): v is Record<string, unknown> =>
    typeof v === "object" && v !== null && !Array.isArray(v);
  if (!isObj(document) || !isObj(document["coverage_report"])) return false;
  const requirements = document["coverage_report"]["requirements"];
  if (!Array.isArray(requirements)) return false;
  let records = 0;
  for (const requirement of requirements) {
    if (!isObj(requirement)) return false;
    const list = requirement["sources"];
    if (list === undefined) continue;
    if (!Array.isArray(list)) return false;
    for (const source of list) {
      if (!isObj(source)) return false;
      const { contemporaneous_count: live, backfilled_count: back } = source;
      const total = source["record_count"];
      if (
        live !== 0 ||
        !Number.isSafeInteger(total) ||
        (total as number) < 0 ||
        back !== total
      )
        return false;
      records += total as number;
    }
  }
  return records > 0;
}

/** What the strip draws from, read once before the page is written. */
export interface CoreStripModel {
  readonly result: ResultRoot;
  /** Whether the Result rests on backfill alone (`backfillOnly`). */
  readonly imported: boolean;
  readonly words: Words;
  /** The placeholder judge every counted judged verdict is from, which each tile names; undefined where some or none are. */
  readonly judge: Awaited<ReturnType<typeof headlinePlaceholder>>;
  /** The placeholder-verdict notice, as the `front.*` key's tail (#1150). */
  readonly notice: Awaited<ReturnType<typeof placeholderNotice>>;
  /** The distinct judge pins the cited reports name, in `tallyJudges` order. */
  readonly pins: readonly string[];
  /**
   * Some of `pins` rest on the producer's own `x-judge-pin`, not a pin read
   * from a report (`JudgePinCount.producerStated`): the line then reads as
   * the producer's statement (module spec §2, capsule-viewer#1193).
   */
  readonly pinsStated?: true;
  /**
   * Whose copy this is, for the one time the strip prints (D1, #593): a
   * private copy prints the reader's zone, named; a shared one UTC. Default private.
   */
  readonly copy: "private" | "shared";
  /** What the headline and the tiles each count, on a case-set report. */
  readonly unitsNote?: string | undefined;
  /**
   * That the sealed figures count informational rules the report's derived
   * figures leave out (#1044, #1163): the pack's sentence for the grouping,
   * set by the host only when a report is the one it draws.
   */
  readonly sealedNote?: string | undefined;
}

export async function coreStripModel(
  result: ResultRoot,
  words: Words,
  document?: unknown,
  copy: "private" | "shared" = "private",
): Promise<CoreStripModel> {
  registerStatedJudgePins(result, document);
  const tally = await tallyJudges(result.records, result.claims);
  return {
    result,
    imported: backfillOnly(document),
    words,
    judge: await headlinePlaceholder(result),
    notice: await placeholderNotice(result, tally),
    pins: tally.pins.map((pin) => pin.digest),
    ...(tally.pins.some((pin) => (pin.producerStated ?? 0) > 0)
      ? { pinsStated: true as const }
      : {}),
    copy,
  };
}

/**
 * The rules the count above leaves out, by name, closed until asked for
 * (actionstate#3679): the pairs `requirements_covered` lists that no claim
 * cites. Drawn only when they are as many as the count, so the heading, the
 * list and the line above never disagree: a Result without that member names
 * none, and one whose count is of exclusions over several cases, more than the
 * rules no claim cites, gets no list (actionstate#3706 is the missing reason).
 */
function excludedRules(result: ResultRoot, w: Words): HTMLElement | undefined {
  const count = result.statedCoverage.excludedNotApplicable;
  const pair = (contract: string, requirement: string): string =>
    JSON.stringify([contract, requirement]);
  const claimed = new Set(
    result.claims.map((c) => pair(c.contractRef, c.requirementRef)),
  );
  const excluded = (result.requirementsCovered ?? []).filter(
    (r) => !claimed.has(pair(r.contractRef, r.requirementRef)),
  );
  if (excluded.length === 0 || excluded.length !== count) return undefined;
  const fold = el("details", "agg-excluded");
  fold.append(
    el("summary", "", w.t("front.agg.excluded.names", { n: fmt(count) })),
  );
  const list = el("ul", "");
  // Two contracts may use one requirement id: then each line names its own,
  // as the report's rows do.
  const contracts = new Set(
    (result.requirementsCovered ?? []).map((r) => r.contractRef),
  );
  for (const { contractRef, requirementRef } of excluded) {
    const name = w.row(requirementRef, "label") ?? requirementRef;
    list.append(
      el("li", "", contracts.size > 1 ? `${contractRef} · ${name}` : name),
    );
  }
  fold.append(list, el("p", "", w.t("front.agg.excluded.no_reason")));
  return fold;
}

/**
 * The strip, drawn afresh each time the page frame is: the mock-judge mark
 * first when a judge was a mock, so a reader meets it before any figure
 * (D5 (b)), then the imported line when the Result rests on backfill alone,
 * and the aggregate. The identity line is not the strip's: it comes after
 * the banner (`renderCoreIdentity`, verification-display 6.2, #769).
 */
export function renderCoreStrip(model: CoreStripModel): HTMLElement {
  const strip = el("section", "cv-strip");
  strip.setAttribute(CORE_STRIP_ATTRIBUTE, "");
  strip.dataset.section = "aggregate";
  const style = document.createElement("style");
  style.textContent = CORE_STRIP_CSS;
  strip.append(style);
  if (model.notice !== undefined) {
    const mark = el("p", "mockmark", model.words.t(`front.${model.notice}`));
    mark.dataset.section = "mock-judge";
    strip.append(mark);
  }
  if (model.imported) {
    const note = tagSource(
      el("p", "agg-note imported", model.words.t("front.agg.imported")),
      "core",
    );
    note.dataset.imported = "";
    strip.append(note);
  }
  const { judge } = model;
  strip.append(
    renderAggregate(
      model.result,
      model.words,
      judge === undefined ? undefined : model.words.t(`front.chip.${judge}`),
      model.unitsNote,
    ),
  );
  if (model.sealedNote !== undefined) {
    const note = el("p", "agg-note", model.sealedNote);
    note.dataset.sealedCounts = "informational";
    strip.append(note);
  }
  return strip;
}

/**
 * The case-set look of the page frame (capsule-viewer#963, docs/design/report-visual-redesign.md sections 2 and 4): the page,
 * the title band, the cream band behind L0, the case-set notice, the seal bar and its lines, the strip, the check
 * counts and the identity line, with the card every block shares. Part of CORE_STRIP_CSS, so it is in the page before
 * the frame check takes its first look: every rule that can touch what the check measures lives here, none in a
 * module stylesheet. Every colour is a --rpt-* token (REPORT_TOKENS_CSS), every rule is under the case-set scope.
 * No length the check measures is in viewport units: it compares computed values, so one would change when the
 * window's height does mid-render and refuse the report (actionstate-site#235). The bands bleed by a fixed 9999px.
 */
function caseSetCoreCss(): string {
  const B = REPORT_SCOPE;
  const S = REPORT_ROOT;
  return `
${B}{background: var(--rpt-cream); font-family: var(--rpt-font); color: var(--rpt-ink);}
${S}{font-family: var(--rpt-font); font-size: var(--rpt-fs-base); line-height: var(--rpt-lh); padding-bottom: 48px;}
${S}:has(~ .aac-banner[data-case-set]){padding-bottom: 0;}
${S} ~ .aac-banner[data-case-set]{margin-bottom: 48px;}
${S} :is(h1, h2, h3, h4):not(:where([data-technical-details] :is(.td-h, .cv-record-body h4))){font-family: var(--rpt-font-head); letter-spacing: -0.01em;}
${S} a{color: var(--rpt-link); text-decoration-color: var(--rpt-link-line); text-underline-offset: 2px;}
${S} a:hover{text-decoration-color: currentColor;}
${B} > .aac-banner[data-case-set]{box-sizing: border-box; max-width: calc(1080px - 56px); margin: var(--rpt-gap) auto var(--rpt-gap); padding: 16px 20px; border: 1px solid var(--rpt-line); border-left: 4px solid var(--rpt-ok); border-radius: var(--rpt-radius-card); background: var(--rpt-surface); box-shadow: var(--rpt-shadow); color: var(--rpt-ink-2); font: var(--rpt-fs-sm)/1.6 var(--rpt-font);}
${B} > .aac-banner[data-case-set] strong{display: block; margin-bottom: 4px; color: var(--rpt-ink); font-size: var(--rpt-fs-base);}
${B} > .aac-banner[data-case-set] summary{margin-top: 8px; color: var(--rpt-link); font-weight: 600; cursor: pointer;}
@media (max-width: 1100px){${B} > .aac-banner[data-case-set]{margin-inline: 28px;}}
@media (max-width: 640px){${B} > .aac-banner[data-case-set]{margin-inline: 12px; padding: 14px 16px;}${S}{padding: 0 12px 32px;}}
${S} > header[data-presentation="header"]{margin: 28px 0 14px;}
${S} > header[data-presentation="header"] [data-presentation-field="title"]{display: block; font-size: var(--rpt-fs-xl); line-height: 1.25; font-weight: 700; color: var(--rpt-brand); letter-spacing: -0.015em;}
${S} :is(.cv-strip, .oi .sheet, .oi .sec, .cc .l0-card, .cc > section, .cc :where([data-view-panel="all"] > div) > section, .cc > .eu-reports, .cc .front-card, .oi .front-card, .cv-view, .cv-chart, .cc .eu-tile, .cc .eu-card){background: var(--rpt-surface); border: 1px solid var(--rpt-line); border-radius: var(--rpt-radius-card); box-shadow: var(--rpt-shadow);}
${S} .cv-strip{padding: 20px var(--rpt-pad) 22px; margin: 0 0 var(--rpt-gap);}
${S} .cv-strip .mockmark{margin: 0 0 12px; padding: 3px 12px; border: 1px solid var(--rpt-accent-line); border-radius: var(--rpt-radius-chip); background: var(--rpt-accent-bg); color: var(--rpt-accent-ink); font-size: var(--rpt-fs-xs);}
${S} .cv-strip .agg-line{margin: 0 0 14px; font-size: var(--rpt-fs-sm); color: var(--rpt-ink-2);}
${S} .cv-strip .agg-buckets{gap: 12px;}
${S} .cv-strip .agg-fact{margin: var(--rpt-gap-sm) 0 0;}
${S} :is(.cv-strip .agg-bucket, .oi .case-tile){gap: 2px 12px; padding: 14px 16px; border: 1px solid var(--rpt-line); border-top-width: 3px; border-radius: var(--rpt-radius-tile); background: var(--rpt-surface); box-shadow: none;}
${S} .cv-strip .agg-bucket b{font-family: var(--rpt-font); font-size: var(--rpt-fs-num); font-weight: 700; line-height: 1.15; letter-spacing: -0.02em;}
${S} .cv-strip .agg-bucket span{font-size: var(--rpt-fs-xs); color: var(--rpt-muted);}
${S} :is(.cv-strip .agg-bucket.met, .oi .case-tile.resolved){border-top-color: var(--rpt-ok);}
${S} :is(.cv-strip .agg-bucket.not_met, .oi .case-tile.missed){border-top-color: var(--rpt-bad);}
${S} :is(.cv-strip .agg-bucket.not_evaluable, .oi .case-tile.undecided){border-top-color: var(--rpt-open-edge);}
${S} .cv-strip .agg-bucket.out_of_scope{border-top-color: var(--rpt-line-strong);}
${S} .cv-strip .agg-bucket.met b{color: var(--rpt-ok);}
${S} .cv-strip .agg-bucket.not_met b{color: var(--rpt-bad);}
${S} .cv-strip .agg-bucket.not_evaluable b{color: var(--rpt-open-num);}
${S} .cv-strip :is(.agg-fact, .agg-note){font-size: var(--rpt-fs-2xs); color: var(--rpt-muted); line-height: 1.5;}
${S} .cv-counts{margin: 0 0 var(--rpt-gap); font-size: var(--rpt-fs-sm); color: var(--rpt-ink-2);}
${S} .cv-counts p{margin: 0 0 var(--rpt-gap-sm);}
${S} .cv-counts .counts-notmet{margin: 0 0 var(--rpt-gap-sm); font-size: var(--rpt-fs-2xs); font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: var(--rpt-bad);}
${S} .cv-counts .counts-failed{display: flex; flex-wrap: wrap; gap: 8px; padding: 0; list-style: none;}
${S} .cv-counts .counts-failed li{margin: 0;}
${S} .cv-counts[data-exceptions] .counts-failed{display: block;}
${S} .cv-counts[data-exceptions] .counts-failed li{border-bottom: 1px solid var(--rpt-line);}
${S} .cv-counts[data-exceptions] .counts-failed li.ex-head{font-size: var(--rpt-fs-2xs); font-weight: 700; color: var(--rpt-muted); border-bottom: 2px solid var(--rpt-brand);}
${S} .cv-counts[data-exceptions] .counts-failed li:not(.ex-head) a{display: block; padding: 0; border: 0; border-radius: 0; background: none; color: var(--rpt-ink); font-size: var(--rpt-fs-sm); font-weight: 600; text-decoration: none;}
${S} .cv-counts[data-exceptions] .counts-failed li:not(.ex-head) a:hover{text-decoration: underline;}
${S} .cv-counts[data-exceptions] .ex-n{font-weight: 700; color: var(--rpt-bad);}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]){display: flex; flex-direction: column;}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]) .cv-counts{order: -1; margin-bottom: var(--rpt-gap);}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]) .cv-strip{padding: 12px 16px;}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]) .cv-strip .agg-bucket{padding: 8px 12px;}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]) .cv-strip .agg-bucket b{font-size: 20px;}
${S} [data-region="L0-strip"]:has(.cv-counts[data-exceptions]) .cv-strip .agg-bucket span{font-size: var(--rpt-fs-2xs);}
@media (max-width:640px){${S}:has(.cv-counts[data-exceptions]) .cv-banner-detail{font-size: 11.5px; line-height: 1.4; margin-bottom: 8px;}${S}:has(.cv-counts[data-exceptions]) [data-region="L0"]{padding-bottom: 4px;}}
${S} .cv-counts .counts-failed a{display: inline-block; padding: 4px 12px; border: 1px solid var(--rpt-bad-line); border-radius: var(--rpt-radius-chip); background: var(--rpt-bad-bg); color: var(--rpt-bad-ink); font-size: var(--rpt-fs-xs); font-weight: 600; text-decoration: none;}
${S} .cv-counts .counts-failed a:hover{border-color: var(--rpt-bad);}
${S} .cv-trust-glyph,${S} .cv-trust-seal{flex:none;vertical-align:middle}
${S} :is(.cv-shell-bar, .cv-banner-detail)::before{content: none !important; display: none !important;}
@media print{body:has(.cv-counts[data-exceptions]){zoom: 0.8;}${S}:has(.cv-counts[data-exceptions]) :is(.cv-nav, details.conv, [data-section="rules"], [data-section="lines"], [data-core-strip], .cv-charts, details[data-drill], [data-region="L2"], [data-region="L2-core"], .vs-pick, .vs-convs, .tier-note, .sc-gaps, .aac-banner[data-case-set]){display: none !important;}}
[data-one-day] .vs-pick label:has(input[value="day"]){display: none;}
${S} .cv-convs-fold > summary{cursor:pointer;font-weight:700;font-size:1.1em;margin:0 0 8px;}
.cv-nav{display:flex;gap:4px 16px;flex-wrap:wrap;margin:8px 0;}
${S} .cv-nav{margin:0 0 8px;font-size:var(--rpt-fs-sm);}
${S} .cv-nav a{font-weight:600;text-decoration:none;}
${S} .cv-labels{display:flex;flex-wrap:wrap;gap:4px 8px;margin:0 0 8px;}
${S} .cv-label{border:1px solid var(--rpt-line);border-radius:999px;padding:2px 10px;font-size:var(--rpt-fs-xs);}
${S} .cv-label small{margin-right:4px;color:var(--rpt-muted);text-transform:uppercase;letter-spacing:.04em;font-size:10.5px;}
${S} .cv-status-line{padding:6px 12px;gap:2px 10px;font-size:14px;line-height:1.3;}
${S} .cv-status-line :is(img,svg){max-height:22px;width:auto;}
.cv-status-items{display:inline-flex;flex-wrap:wrap;gap:2px 14px;}
.cv-status-item small{margin-right:4px;text-transform:uppercase;letter-spacing:.04em;font-size:10.5px;}
.cv-status-line .cv-status-toggle{font:inherit;font-size:.9em;color:inherit;background:none;border:0;padding:0;text-decoration:underline;cursor:pointer;}
${S} .cv-status-item[data-failed]{color:var(--rpt-bad);font-weight:600;}
${S} .cv-status-item small{color:var(--rpt-muted);}
${S} .cv-status-toggle{font:inherit;font-size:var(--rpt-fs-xs);color:inherit;background:none;border:0;padding:2px 4px;text-decoration:underline;cursor:pointer;margin-left:auto;}
@media print{${S} .cv-status-toggle{display:none;}${S} .cv-status-line ~ :is(.cv-banner-detail, .cv-witness-notice)[hidden]{display:block !important;}}
${S} .cv-shell-bar{margin: 0 0 var(--rpt-gap-sm); border-radius: var(--rpt-radius-card); box-shadow: var(--rpt-shadow);}
${S} .cv-banner-detail{margin: 0 0 var(--rpt-gap-sm); font-size: var(--rpt-fs-xs);}
${S} .cv-core-id{margin: 0 0 var(--rpt-gap);}
${S} .cv-core-id .agg-note{font-size: var(--rpt-fs-2xs); margin: 0 0 var(--rpt-gap-sm);}
${S} .cv-core-id .agg-note:last-child{margin-bottom: 0;}
${S} details.cv-checked{border-radius: var(--rpt-radius-card); box-shadow: var(--rpt-shadow); background: var(--rpt-surface);}
@media print{${B}{background: var(--rpt-page);}${S} :is(.cv-strip, .oi .sheet, .oi .sec, .cc .l0-card, .cc > section, .cc :where([data-view-panel="all"] > div) > section, .cv-view, .cc .eu-card, .cc .eu-tile){box-shadow: none;}}
${S} .cv-shell-bar .cv-pill[data-verify="verified"]{color: var(--rpt-ok);}
${S} :is(.oi, .cc, .cv-charts, .cv-strip){--slate: var(--rpt-muted); --ink: var(--rpt-ink);}
${S} > header[data-presentation="header"]{position: static; margin: 0 0 0; padding: var(--rpt-gap) 0; color: var(--rpt-band-ink); background: var(--rpt-band); box-shadow: 0 0 0 9999px var(--rpt-band); clip-path: inset(0 -9999px);}
${S} > header[data-presentation="header"] .cv-band-label{display: block; margin: 0 0 6px; font-family: var(--rpt-font); font-size: var(--rpt-fs-label); letter-spacing: 0.08em; text-transform: uppercase; color: var(--rpt-band-ink);}
${S} > header[data-presentation="header"] [data-presentation-field="title"]{font-family: var(--rpt-font-head); font-size: var(--rpt-fs-title); line-height: 1.2; font-weight: 700; color: var(--rpt-band-title);}
${S} > :is([data-region="L0"], [data-region="L0-strip"]){padding: var(--rpt-gap) 0 22px; background: var(--rpt-cream); box-shadow: 0 0 0 9999px var(--rpt-cream); clip-path: inset(0 -9999px); margin-bottom: var(--rpt-gap);}
${S} :is(h1, h2, h3):not(:where([data-technical-details] .td-h)){font-family: var(--rpt-font-head);}
${S} :is(.oi, .cc, .cv-view, .cv-strip, .cv-shell-bar){box-shadow: none;}
@media (max-width: 640px){${S} > header[data-presentation="header"]{padding: 26px 0 22px;}
${S} .cv-strip .agg-bucket{display: block;}
${S} .cv-strip .agg-bucket b{display: inline-block; min-width: 2.5rem; margin-right: 12px;}
${S} .cv-strip .agg-bucket .agg-cap{display: inline; min-width: 0;}
@supports (grid-template-columns: subgrid){${S} .cv-strip .agg-buckets{grid-template-columns: max-content minmax(0, 1fr);}
${S} .cv-strip .agg-bucket{display: grid; grid-column: 1 / -1; grid-template-columns: subgrid; align-items: center; column-gap: 12px;}
${S} .cv-strip .agg-bucket b{min-width: 0; margin-right: 0;}
${S} .cv-strip .agg-bucket > :not(b):not(.agg-cap){grid-column: 1 / -1; contain: inline-size;}}}
`;
}

/**
 * The evidence status of a case-set page (#2416 C): three named lines, record
 * integrity, outside witness and evaluation, folded behind one summary so the
 * outcome stays first. Core-held words, like the checked line: no pack or host
 * can change what this says about the page's own evidence.
 */
/** What the page itself states about its evidence, for the status and labels (#2416 B, C). */
export interface StatusFacts {
  imported?: boolean | undefined;
  importedSome?: boolean | undefined;
  /** The page builder's own statement that the data is a sample (`RenderEvidenceGraphOptions.demo`). */
  sample?: boolean | undefined;
  /** The placeholder judge every counted verdict is from (`CoreStripModel.judge`); undefined where a named model, some or none are. */
  judge?: "mock" | "standin" | "both" | undefined;
}

const EVIDENCE_STATUS_WORDS = Object.freeze({
  originLabel: "Origin",
  imported: "Imported records (holder's mark)",
  importedSome: "Includes imported records (holder's mark)",
  dataLabel: "Data",
  sample: "Sample data (marked by the publisher)",
});

function drawEvidenceStatus(node: HTMLElement, status: StatusFacts): void {
  const W = EVIDENCE_STATUS_WORDS;
  // The evidence status itself is the core's compact line in the verification
  // bar (`drawStatusLine`, #2434); this strip keeps the labels only.
  const line = node.querySelector(".counts-line")!;
  // Two labels, each its own (#2416 B): the data and the origin from the
  // holder's backfill mark; the evaluation is the status line's item (#2434). No label is
  // drawn for what the bundle does not say; "sample data" has no sealed
  // source, so none is drawn.
  const labels = el("p", "cv-labels");
  const chips: [string, string][] = [
    [W.dataLabel, status.sample === true ? W.sample : ""],
    [
      W.originLabel,
      status.imported === true
        ? W.imported
        : status.importedSome === true
          ? W.importedSome
          : "",
    ],
  ];
  for (const [name, said] of chips) {
    if (said === "") continue;
    const chip = el("span", "cv-label");
    chip.append(el("small", "", name), ` ${said}`);
    labels.append(chip);
  }
  if (labels.childElementCount > 0) line.before(labels);
  line.remove();
}

/** What the compact evidence-status line says, from facts the verification already settled (#2434). */
export interface StatusLineFacts {
  /** The record-integrity item: "Passed" only where the verification passed; otherwise a word for what it did say. */
  readonly integrity: string;
  /** The outside-witness item: "Not provided" when no witness vouched, else what the page checked. */
  readonly witness: string;
  /** The sentence the expanded detail carries first: the trust statement the old banner said, said once. */
  readonly sentence: string;
}

/** The compact evidence-status line's title and class names: the History card draws its signature, witness and countersignature rows under the same ones (#2449 H7), so there is one line, not two. */
export const STATUS_LINE_TITLE = "Evidence status";
export const STATUS_LINE_CLASSES = Object.freeze({
  line: "cv-status-line",
  items: "cv-status-items",
  item: "cv-status-item",
});

const STATUS_LINE_WORDS = Object.freeze({
  title: STATUS_LINE_TITLE,
  integrity: "Record integrity",
  witness: "Outside witness",
  evaluation: "Evaluation",
  evaluationElsewhere: "Named under Evidence",
  more: "Details",
  less: "Hide details",
});

/** The banner's detail paragraphs that follow the bar: the frame's own list. */
function detailsOf(bar: HTMLElement): HTMLElement[] {
  const found: HTMLElement[] = [];
  let next = bar.nextElementSibling;
  while (
    next instanceof HTMLElement &&
    (next.hasAttribute("data-banner-detail") ||
      next.hasAttribute("data-witness-notice") ||
      next.hasAttribute("data-banner-checked"))
  ) {
    // What the check of the seals shows and does not show stays in view beside
    // the line (#2434, contract-report-layout.md): it never folds.
    if (!next.hasAttribute("data-banner-checked")) found.push(next);
    next = next.nextElementSibling;
  }
  return found;
}

/**
 * Turn the verification bar into the compact evidence-status line (#2434): one
 * row of three named items, never folded, with the detail (the sentence naming
 * a missing witness, the details and the checked line) expanding under it. It
 * is drawn with the bar, before the frame is measured, so a module cannot hide,
 * move, rewrite or restyle any part of it; `fillStatusLine` writes the two
 * items that need the strip's counts, in place, once those are known.
 */
export function drawStatusLine(bar: HTMLElement, facts: StatusLineFacts): void {
  const pill = bar.querySelector<HTMLElement>(".cv-pill[data-verify]");
  if (pill === null || bar.classList.contains(STATUS_LINE_CLASSES.line)) return;
  const W = STATUS_LINE_WORDS;
  bar.classList.add(STATUS_LINE_CLASSES.line);
  pill.textContent = W.title;
  const items = el("span", STATUS_LINE_CLASSES.items);
  for (const [key, name, said] of [
    ["integrity", W.integrity, facts.integrity],
    ["witness", W.witness, facts.witness],
    ["evaluation", W.evaluation, W.evaluationElsewhere],
  ] as const) {
    const item = el("span", STATUS_LINE_CLASSES.item);
    item.dataset.item = key;
    item.append(el("small", "", name), " ", el("span", "", said));
    items.append(" ", item);
  }
  pill.after(" ", items);
  if (facts.sentence !== "") {
    // The frame holds one details paragraph (`data-banner-detail`) right after the bar: the sentence joins it, or is it.
    const existing = bar.nextElementSibling;
    if (existing?.hasAttribute("data-banner-detail") === true) {
      existing.textContent = `${facts.sentence} ${existing.textContent ?? ""}`;
    } else {
      const sentence = el("p", "cv-banner-detail");
      sentence.dataset.bannerDetail = "";
      sentence.textContent = facts.sentence;
      bar.after(sentence);
    }
  }
  const toggle = el("button", "cv-status-toggle", W.more);
  toggle.setAttribute("type", "button");
  toggle.setAttribute("aria-expanded", "false");
  toggle.addEventListener("click", () => {
    const open = toggle.getAttribute("aria-expanded") !== "true";
    for (const node of detailsOf(bar)) node.hidden = !open;
    toggle.setAttribute("aria-expanded", String(open));
    toggle.textContent = open ? W.less : W.more;
  });
  items.after(" ", toggle);
}

/**
 * The two items the strip's own numbers decide, written into the line
 * `drawStatusLine` drew: a failed check says so in the integrity item, and the
 * evaluation names the placeholder judge the verdicts are from, else points
 * to the Evidence section that names the judge.
 */
export function fillStatusLine(
  bar: HTMLElement,
  facts: {
    readonly failed: number;
    readonly summary: string;
    readonly evaluation: string;
    /** Opens the Evidence section, where the judge is named. */
    readonly openEvidence: () => void;
  },
): void {
  const word = (key: string): HTMLElement | null =>
    bar.querySelector<HTMLElement>(`[data-item="${key}"] span`);
  if (facts.failed > 0) {
    const integrity = word("integrity");
    if (integrity !== null) {
      integrity.textContent = facts.summary;
      integrity.parentElement!.dataset.failed = "";
    }
  }
  // Folding the detail must change nothing about the line itself: a module's stylesheet keyed to the folded state
  // (a sibling or :has() selector on [hidden]) would otherwise hide it after the frame checks. If the line's look
  // differs once folded, the detail stays open (#2434).
  const view = bar.ownerDocument.defaultView;
  const parts = (): Element[] => [bar, ...bar.querySelectorAll("*")];
  // Every computed property, not a list of them: the check holds for any property a stylesheet might set.
  const look = (): string =>
    parts()
      .map((node) => {
        const style = view!.getComputedStyle(node);
        return Array.from(
          style,
          (name) => `${name}:${style.getPropertyValue(name)}`,
        ).join(";");
      })
      .join("|");
  if (bar.querySelector(".cv-status-toggle") !== null && view !== null) {
    const details = detailsOf(bar);
    const before = look();
    for (const node of details) node.hidden = true;
    if (look() !== before) {
      for (const node of details) node.hidden = false;
      bar.querySelector<HTMLElement>(".cv-status-toggle")!.hidden = true;
    }
  }
  const evaluation = word("evaluation");
  if (evaluation !== null && facts.evaluation !== "")
    evaluation.textContent = facts.evaluation;
  else if (evaluation !== null) {
    // No placeholder judge to name: the item points to the Evidence section, which names the judge.
    const link = el("a", "", "Named under Evidence");
    link.setAttribute("href", "#cv-checked");
    link.addEventListener("click", () => facts.openEvidence());
    evaluation.replaceChildren(link);
  }
}
