// SPDX-License-Identifier: BSD-3-Clause
/**
 * What the contract report brings to the anti-hardcode check (capsule-viewer#533, family 3;
 * receipt-view-model.md section 5): where its sources resolve and the derivations its values name. The
 * traversal is receipt-anti-hardcode.ts's `check`, imported and not edited here.
 *
 * Sources: `bundle:/<pointer>` into the sealed bundle the page was drawn from; `words:<id|sha256|base.id|
 * base.sha256>` the wording layers the page was given (the same `Words` the card drew with, recomputed here).
 */
import type { ResultClaim } from "@action-state-group/agent-action-capsule";
import type { Words } from "../../src/contract-report-wording.js";
import { tallyJudges, type JudgeTally } from "../../src/report-provenance.js";
import { VIEWER_BUILD } from "../../src/viewer-build.js";
import { pointer, type Adapter } from "./receipt-anti-hardcode.js";

/**
 * `claims`: the Result's claims as the AAC library reads them from the bundle (buildResultRoot), by id, for the
 * states a claim's raw fields do not hold (whether its proofs verified, whether its evidence is there).
 */
export type ReportInputs = {
  bundle: unknown;
  words: Words;
  claims?: ReadonlyMap<string, ResultClaim>;
  /**
   * The judge tally of each list of claims a judge figure names (`data-ptr`), worked out before the check runs
   * (`tallyFor`), as report-provenance.ts tallyJudges counts the library's records and claims.
   */
  tallies?: ReadonlyMap<string, JudgeTally>;
  /** The tier the page reads for a row (contract-report.ts tierReader over the contract it was given), if any. */
  tierOf?: (contractRef: string, requirementRef: string) => string;
};

/** Every judge tally the page's figures name, by their source list. */
export async function tallyFor(
  root: ParentNode,
  inputs: ReportInputs,
  records: Parameters<typeof tallyJudges>[0],
): Promise<Map<string, JudgeTally>> {
  const out = new Map<string, JudgeTally>();
  for (const node of root.querySelectorAll('[data-derive^="judge@"]')) {
    const refs = node.getAttribute("data-ptr") ?? "";
    if (out.has(refs)) continue;
    const ids = refs
      .split(" ")
      .map((r) => pointer(inputs.bundle, r.slice("bundle:".length)))
      .map((c) => (isObj(c) ? c["id"] : undefined));
    const claims = ids.map((id) =>
      typeof id === "string" ? inputs.claims?.get(id) : undefined,
    );
    if (claims.some((c) => c === undefined)) continue;
    out.set(refs, await tallyJudges(records, claims as ResultClaim[]));
  }
  return out;
}

/** The verdict a claim is shown with (generic-report-view.ts shownVerdict), from the library's reading. */
const shownVerdict = (c: ResultClaim): string =>
  c.failed ? "failed" : c.support === "supported" ? c.verdict : "unsupported";

const isObj = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

export function resolveReport(ref: string, inputs: ReportInputs): unknown {
  const colon = ref.indexOf(":");
  const scheme = ref.slice(0, colon);
  const rest = ref.slice(colon + 1);
  if (scheme === "bundle") return pointer(inputs.bundle, rest);
  // The build of the code that drew the page (viewer-build.ts).
  if (scheme === "build")
    return (VIEWER_BUILD as unknown as Record<string, unknown>)[rest];
  // A word of the pack the page drew with, read as text (a part of it the page shows on its own).
  if (scheme === "entry")
    return Object.hasOwn(inputs.words.entries, rest)
      ? inputs.words.entries[rest]
      : undefined;
  if (scheme === "words") {
    const s = inputs.words.source as unknown as Record<string, unknown>;
    const [a, b] = rest.split(".");
    const at = a === undefined ? undefined : s[a];
    return b === undefined ? at : isObj(at) ? at[b] : undefined;
  }
  return undefined;
}

/** What a derivation names says about its sources' values (recomputed here, never read off the page). */
export function deriveReport(
  how: string,
  values: unknown[],
  refs: readonly string[] = [],
  inputs?: ReportInputs,
  el?: Element,
): string | null | undefined {
  const v = values[0];
  // A list of no claims names the bundle itself.
  const listed = refs.length === 1 && refs[0] === "bundle:" ? [] : values;
  const ids = listed.map((c) =>
    isObj(c) && typeof c["id"] === "string" ? c["id"] : undefined,
  );
  const library = (id: string | undefined): ResultClaim | undefined =>
    id === undefined ? undefined : inputs?.claims?.get(id);
  const all = [...(inputs?.claims?.values() ?? [])];
  const sameSet = (want: readonly string[]): boolean => {
    const got = new Set(ids);
    return (
      !ids.some((id) => id === undefined) &&
      got.size === ids.length &&
      got.size === want.length &&
      want.every((id) => got.has(id))
    );
  };
  // The claims a page counts: those in force (not later), less the informational rows where it was given tiers.
  const counted = (): string[] =>
    all
      .filter(
        (c) =>
          !c.later &&
          inputs?.tierOf?.(c.contractRef, c.requirementRef) !== "informational",
      )
      .map((c) => c.id);
  // A row: every claim of the Result with the contract and requirement of the row the figure sits in (its
  // toggle's data-contract and data-row), in force or later as the section it sits in.
  const wholeRow = (): boolean => {
    const row = el?.closest("[data-row][data-contract]");
    if (row === null || row === undefined) return false;
    const contract = row.getAttribute("data-contract");
    const requirement = row.getAttribute("data-row");
    const later = el?.closest(".later-section") != null;
    return sameSet(
      all
        .filter(
          (c) =>
            c.contractRef === contract &&
            c.requirementRef === requirement &&
            c.later === later,
        )
        .map((c) => c.id),
    );
  };
  const judgeAt = /^judge@([^:]+):(.+)$/u.exec(how);
  const judge = judgeAt?.[2];
  if (judge !== undefined) {
    // The claims the line counts must be the population the card names (the generic page: every claim).
    if (judgeAt![1] !== "all" || !sameSet(all.map((c) => c.id))) return null;
    const tally = inputs?.tallies?.get(refs.join(" "));
    if (tally === undefined) return null;
    const [a, i, b] = judge.split(".");
    const n = (x: number): string => x.toLocaleString();
    if (a === "pin") {
      const pin = tally.pins[Number(i)];
      if (pin === undefined) return null;
      return b === "count"
        ? n(pin.count)
        : b === "model"
          ? (pin.model ?? null)
          : deriveReport("shortdigest", [pin.digest]);
    }
    if (a === "checker") {
      const c = tally.checkers[Number(i)];
      if (c === undefined) return null;
      return b === "count" ? n(c.count) : deriveReport("quoted", [c.ref]);
    }
    if (a === "recomputed")
      return n(
        tally.checkers.reduce((x, c) => x + c.count, 0) +
          tally.recomputedUnnamed,
      );
    const v = (tally as unknown as Record<string, unknown>)[a ?? ""];
    return typeof v === "number" ? n(v) : null;
  }
  const rowsIn = /^trustrows:(.+)$/u.exec(how)?.[1];
  if (rowsIn !== undefined) {
    // A trust pill counts the trust rows drawn in its state, in its own section.
    const section = el?.closest('[data-section="trust"]');
    if (section === null || section === undefined) return null;
    return String(
      section.querySelectorAll(`.trust-row[data-state="${rowsIn}"]`).length,
    );
  }
  const verdictOf = /^verdict:(.+)$/u.exec(how)?.[1];
  if (verdictOf !== undefined) {
    const read = ids.map(library);
    if (read.some((c) => c === undefined) || !wholeRow()) return null;
    return read
      .filter((c) => shownVerdict(c!) === verdictOf)
      .length.toLocaleString();
  }
  switch (how) {
    case "text":
      return typeof v === "string" || typeof v === "number" ? String(v) : null;
    case "firstword":
      return typeof v === "string" ? (v.split(" ")[0] ?? "") : null;
    case "restwords":
      return typeof v === "string" ? v.split(" ").slice(1).join(" ") : null;
    case "quoted":
      // report-provenance.ts quoted: a sealed string, as JSON, cut at 120 characters.
      return typeof v === "string"
        ? JSON.stringify(v.length > 120 ? `${v.slice(0, 120)}…` : v)
        : null;
    case "number-en":
      return typeof v === "number" ? v.toLocaleString("en-US") : null;
    case "len-en":
      return Array.isArray(v) ? v.length.toLocaleString("en-US") : null;
    case "number":
      return typeof v === "number" ? v.toLocaleString() : null;
    case "shortdigest":
      return typeof v === "string"
        ? /^[0-9a-f]+$/iu.test(v)
          ? v.length > 12
            ? `${v.slice(0, 12)}…`
            : v
          : JSON.stringify(v.length > 120 ? `${v.slice(0, 120)}…` : v)
        : null;
    case "count":
      // A row's claims, all of them.
      return wholeRow() ? listed.length.toLocaleString() : null;
    case "counted":
      return sameSet(counted()) ? counted().length.toLocaleString() : null;
    case "rows": {
      if (!sameSet(counted())) return null;
      const keys = new Set(
        listed.map((c) =>
          isObj(c)
            ? JSON.stringify([c["contract_ref"], c["requirement_ref"]])
            : "",
        ),
      );
      return keys.size.toLocaleString();
    }
    case "len":
      return Array.isArray(v) ? v.length.toLocaleString() : null;
    default:
      return undefined;
  }
}

/** The legend's visual classes (report-legend.ts WORD_SOURCES). */
const CLASSES = new Set(["core", "pack", "field", "payload", "producer"]);

export const reportAdapter = (
  inputs?: ReportInputs,
): Adapter<ReportInputs> => ({
  resolve: resolveReport,
  derive: (how, refs, values, el) =>
    deriveReport(how, values, refs, inputs, el),
  // "For checkers": the core's own block (for-checkers.ts), the one the core draws on every other page, checked
  // with the core's words by the one-viewer acceptance test.
  exclude: ['[data-section="for-checkers"]'],
  punctuation: true,
  wrapPh: true,
  valueSrc: "value",
  // The report packs' placeholders (contract-report-wording.ts PLACEHOLDER).
  placeholder: /\{([a-zA-Z][a-zA-Z0-9_]*)\}/u,
  // A section 3 word (row, group, report, lane) is shown as its layer wrote it: no default fills its braces.
  literal: (key) => /^(row|group|report|lane)\./u.test(key),
  // A classified node that carries no key and no pointer is the legend's class on a container, not a source.
  container: (el) =>
    CLASSES.has(el.getAttribute("data-src") ?? "") &&
    !el.hasAttribute("data-key") &&
    !el.hasAttribute("data-ptr"),
});
