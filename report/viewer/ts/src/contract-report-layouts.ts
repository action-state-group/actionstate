// SPDX-License-Identifier: BSD-3-Clause
/**
 * What the contract-report module knows about its layouts at run time
 * (docs/design/contract-report-custom-layouts.md sections 3, 4.4, 5.1 and
 * 6.1, capsule-viewer#1231): the fixed page frames, the traits of each body
 * block, the registry of documents, the pack-reading selector, the
 * disclosure obligations a Result triggers, and the once-per-page decision
 * of which layout draws it.
 *
 * The module draws from a resolved layout and never branches on a layout's
 * id, on the old grouping names or on where a document came from. The one
 * place a grouping name is read is `LEGACY_LAYOUT_OF_GROUPING`, which
 * migrates a pack's `layout.grouping` to a document: pack reading, not
 * drawing (section 5.1). Phase 1 is internal: no host pack may carry a
 * `layout.id` or `layout.sha256`, and only a test hands the module a
 * registry of its own.
 */

import {
  readOutcomeReportTerms,
  REQUIREMENT_CLAIM,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { GROUPS_FRAME } from "./compliance-view.js";
import {
  activeBlocks,
  checkLayout,
  checkLayoutForResult,
  INTERNAL_CATALOG,
  layoutSha256,
  type Layout,
  type LayoutBlock,
  type LayoutRefusal,
} from "./contract-report-layout.js";
import type { ContractReportGrouping } from "./contract-report-wording.js";
import { GENERIC_FRAME } from "./generic-report-view.js";
import { BUILTIN_LAYOUTS } from "./layouts/builtin.js";
import { LINES_FRAME } from "./outcome-report-view.js";

/**
 * A page frame (section 3): the wrapper and scoped stylesheet the module's
 * body is drawn in, the host chrome class that goes with it and the words
 * and wording that belong to the page as a whole rather than to a block.
 * A layout picks one by name. Phase 1 has three, one per body of today;
 * each is a style name, not a layout id.
 */
export interface FrameTraits {
  readonly id: string;
  readonly tag: string;
  readonly className: string;
  readonly page: string;
  readonly css: string;
  /** The host chrome class (evidence-graph-view.ts `setChromeClass`). */
  readonly chrome: "oi" | "cc";
  /** The key prefix of this frame's words in the default packs (section 5.3's block prefixes, until phase 2 moves them). */
  readonly words: ContractReportGrouping;
  /** The class of the core's chart slots under this frame. */
  readonly chartsClass: string;
  /** The word that names the report in the browser tab when the bundle names none. */
  readonly tabTitleKey: string | undefined;
  /** What the records list says of itself on the core's Technical details; none keeps the generic count. */
  readonly recordsSummaryKey: string | undefined;
  /** The closing note of Technical details; none draws none. */
  readonly closingNoteKey: string | undefined;
  /** The core's header holds the page's title, so the body draws none. */
  readonly coreTitle: boolean;
  /** The core's charts mark informational rules apart. */
  readonly chartsMarkInformational: boolean;
  /** A case-set page of this frame says what its copy carries of the conversation text, and that its time is the copy's own (#2416). */
  readonly statesCopyCarried: boolean;
  /**
   * The page offers a By obligation / By requirement view of its conversations.
   * The Outcomes report does not (#2421): its Rules section is already by rule.
   * The EU page does not either: its obligation cards are a permanent block at
   * the head of its Rules section (Sherlock's answer on #2421).
   */
  readonly obligationView: boolean;
}

const FRAMES: Readonly<Record<string, FrameTraits>> = Object.freeze({
  outcomes: {
    ...LINES_FRAME,
    id: "outcomes",
    chrome: "oi",
    words: "lines",
    chartsClass: "vs-charts",
    tabTitleKey: "lines.title",
    recordsSummaryKey: "lines.summary.records",
    closingNoteKey: "lines.vd.note",
    coreTitle: true,
    chartsMarkInformational: true,
    statesCopyCarried: true,
    obligationView: false,
  },
  "eu-ai-act": {
    ...GROUPS_FRAME,
    id: "eu-ai-act",
    chrome: "cc",
    words: "groups",
    chartsClass: "vs-charts eu-charts",
    tabTitleKey: "groups.kicker",
    recordsSummaryKey: undefined,
    closingNoteKey: "groups.vd.note",
    coreTitle: false,
    chartsMarkInformational: false,
    statesCopyCarried: false,
    obligationView: false,
  },
  generic: {
    ...GENERIC_FRAME,
    id: "generic",
    chrome: "cc",
    words: "generic",
    chartsClass: "vs-charts",
    tabTitleKey: undefined,
    recordsSummaryKey: undefined,
    closingNoteKey: undefined,
    coreTitle: false,
    chartsMarkInformational: false,
    statesCopyCarried: false,
    obligationView: true,
  },
});

/** The frame a layout names; the checker has already held its name to the closed list. */
export function frameOf(id: string): FrameTraits {
  const frame = FRAMES[id];
  if (frame === undefined) throw new Error(`no frame ${id}`);
  return frame;
}

/**
 * What a body block says of the claims it can draw, and how the module
 * reads its page. A body is the block that gives each claim a row of its own
 * (`summary.tiers` for EU AI Act, `rules` for Outcomes, `rows` for generic);
 * a rule keyed to a grouping is a property here, never a branch.
 */
export interface BodyTraits {
  /** The claims of a calibration paired with the contract are drawn in the human-check section, not as another contract. */
  readonly pairsCalibration: boolean;
  /** Each claim must name a requirement under a group (`<group>.<test>`). */
  readonly groupedRequirement: boolean;
  /** Only requirement claims the producer's terms name have a place (the Outcomes model leaves out any other). */
  readonly placedByTerms: boolean;
  /** The body says what was re-graded in its own line or tile. */
  readonly saysRegraded: boolean;
  /** The body can say the pack carries no obligation text for the cited contract. */
  readonly saysNoText: boolean;
  /** Tier sections and chips are drawn unless every rule is must-have (the Outcomes rule); otherwise always. */
  readonly tiers: "always" | "unless_all_must_have";
}

const BODIES: Readonly<Record<string, BodyTraits>> = Object.freeze({
  rules: {
    pairsCalibration: true,
    groupedRequirement: false,
    placedByTerms: true,
    saysRegraded: true,
    saysNoText: false,
    tiers: "unless_all_must_have",
  },
  "summary.tiers": {
    pairsCalibration: true,
    groupedRequirement: true,
    placedByTerms: false,
    saysRegraded: true,
    saysNoText: true,
    tiers: "always",
  },
  rows: {
    pairsCalibration: false,
    groupedRequirement: false,
    placedByTerms: false,
    saysRegraded: false,
    saysNoText: false,
    tiers: "always",
  },
});

/** The body traits of a placed block, or undefined for a block that is not a body. */
export function bodyTraitsOf(block: LayoutBlock): BodyTraits | undefined {
  return BODIES[block.name];
}

/**
 * The calibration claims a producer seals beside the requirement claims of
 * one contract (evidencebook-skills calibration_claims.py): `type:
 * "calibration"` under `<contract stem>-calibration@1`, the requirement
 * contract's own calibration, drawn in the human-check section (#943).
 */
export function pairedCalibration(
  result: ResultRoot,
): ReadonlySet<ResultRoot["claims"][number]> {
  const refs = new Set(
    result.claims
      .filter((c) => c.type !== "calibration")
      .map((c) => c.contractRef),
  );
  if (refs.size !== 1) return new Set();
  const ref = [...refs][0]!;
  const at = ref.lastIndexOf("@");
  if (at <= 0) return new Set();
  const calibration = `${ref.slice(0, at)}-calibration@1`;
  return new Set(
    result.claims.filter(
      (c) => c.type === "calibration" && c.contractRef === calibration,
    ),
  );
}

/**
 * Whether every claim has a place of its own on a body's page. The cards
 * lay a Result out one conversation by one requirement, so they can show a
 * claim only when it is a requirement claim whose id names its
 * conversation (`<conversation>::...`), no two claims share a conversation
 * and a requirement (a re-judged requirement), and all cite one contract. A
 * body that places claims by terms also needs one of the terms' check and
 * criterion pairs; one that groups needs a grouped requirement. A body that
 * draws a row for every claim (the generic one) has no such rule. A card
 * never merges a claim into another or leaves one out (contract-report/v1
 * section 2).
 */
export function bodyFits(body: BodyTraits, result: ResultRoot): boolean {
  if (!body.pairsCalibration && !body.placedByTerms && !body.groupedRequirement)
    return true;
  const beside: ReadonlySet<unknown> = body.pairsCalibration
    ? pairedCalibration(result)
    : new Set();
  const claims = result.claims.filter((c) => !beside.has(c));
  if (new Set(claims.map((c) => c.contractRef)).size > 1) return false;
  const placed = body.placedByTerms
    ? new Set(
        readOutcomeReportTerms(result).checks.flatMap((check) =>
          check.criteria.map((criterion) => `${check.id}.${criterion.id}`),
        ),
      )
    : undefined;
  const seen = new Set<string>();
  for (const claim of claims) {
    if (claim.type !== REQUIREMENT_CLAIM) return false;
    const sep = claim.id.indexOf("::");
    if (sep <= 0) return false;
    if (placed !== undefined && !placed.has(claim.requirementRef)) return false;
    if (body.groupedRequirement) {
      const dot = claim.requirementRef.indexOf(".");
      if (dot <= 0 || dot === claim.requirementRef.length - 1) return false;
    }
    const key = JSON.stringify([claim.id.slice(0, sep), claim.requirementRef]);
    if (seen.has(key)) return false;
    seen.add(key);
  }
  return true;
}

// ---------------------------------------------------------------------------
// The registry and the selector
// ---------------------------------------------------------------------------

/** A layout the module can draw: a checked document, its exact text and digest, and its frame. */
export interface ResolvedLayout {
  readonly layout: Layout;
  readonly text: string;
  readonly frame: FrameTraits;
}

function resolve(layout: Layout, text: string): ResolvedLayout {
  return { layout, text, frame: frameOf(layout.frame) };
}

/** The documents the viewer ships, checked and pinned when the module loads: a document that does not check, or whose bytes differ from its pin, is a build error. */
const SHIPPED: ReadonlyMap<string, ResolvedLayout> = new Map(
  BUILTIN_LAYOUTS.map((source) => {
    const checked = checkLayout(source.text, INTERNAL_CATALOG, {
      shipped: true,
    });
    if ("refusal" in checked)
      throw new Error(
        `a shipped layout does not check: ${checked.refusal.code} at ${checked.refusal.pointer}`,
      );
    if (checked.layout.sha256 !== source.sha256)
      throw new Error(
        `a shipped layout's bytes differ from its pin: ${checked.layout.id}`,
      );
    return [checked.layout.id, resolve(checked.layout, source.text)] as const;
  }),
);

/** The built-in a pack's `layout.grouping` names (migration only: this mapping lives in pack reading, never in drawing, section 5.1). */
const LEGACY_LAYOUT_OF_GROUPING: Readonly<
  Record<ContractReportGrouping, string>
> = Object.freeze({
  lines: "aac.contract-report.outcomes/v1",
  groups: "aac.contract-report.eu-ai-act/v1",
  generic: "aac.contract-report.generic/v1",
});

/** The layout a pack that names none, and a Result that opts in without one, draws (the default pack's own). */
export const DEFAULT_LAYOUT_ID = LEGACY_LAYOUT_OF_GROUPING.generic;

/** The shipped layout a grouping name migrates to. */
export function layoutOfGrouping(
  grouping: ContractReportGrouping,
): ResolvedLayout {
  return SHIPPED.get(LEGACY_LAYOUT_OF_GROUPING[grouping])!;
}

/** The layout a page draws when no pack names one. */
export function defaultLayout(): ResolvedLayout {
  return SHIPPED.get(DEFAULT_LAYOUT_ID)!;
}

export type LayoutSelectionCode =
  | "layout-bad-selector"
  | "layout-unknown"
  | "layout-digest-mismatch"
  | "layout-duplicate-id";

/** The documents a page's layouts resolve against: the shipped ones plus any the caller carries. Internal in phase 1. */
export interface LayoutRegistry {
  readonly byId: ReadonlyMap<string, ResolvedLayout>;
}

export const SHIPPED_REGISTRY: LayoutRegistry = { byId: SHIPPED };

let carriedRegistry: LayoutRegistry | undefined;

/**
 * The documents beyond the shipped ones a page may name. Phase 1 keeps the
 * catalog internal (capsule-viewer#1231): no render option reaches this, a
 * test installs a registry here and clears it, and nothing the package
 * exports for a host calls it.
 */
export function setCarriedLayoutRegistry(
  registry: LayoutRegistry | undefined,
): void {
  carriedRegistry = registry;
}

export function carriedLayoutRegistry(): LayoutRegistry | undefined {
  return carriedRegistry;
}

/**
 * The shipped documents plus carried ones. Two documents with one `id` refuse
 * the registry, naming both, never first-wins (design note 6.1 step 2); a
 * carried document whose digest differs from the one given for it, or that
 * does not check, refuses it too.
 */
export function layoutRegistry(
  carried: readonly { readonly document: string; readonly sha256: string }[],
):
  | { readonly registry: LayoutRegistry }
  | {
      readonly refusal:
        | LayoutRefusal
        | { code: LayoutSelectionCode; pointer: string };
    } {
  const byId = new Map(SHIPPED);
  for (const c of carried) {
    if (layoutSha256(c.document) !== c.sha256)
      return { refusal: { code: "layout-digest-mismatch", pointer: "" } };
    const checked = checkLayout(c.document, INTERNAL_CATALOG, {
      // Only a test carries documents in phase 1; the reserved prefix is
      // lifted so a shipped document renamed is not the test's concern.
      shipped: false,
    });
    if ("refusal" in checked) return { refusal: checked.refusal };
    if (byId.has(checked.layout.id))
      return { refusal: { code: "layout-duplicate-id", pointer: "/id" } };
    byId.set(checked.layout.id, resolve(checked.layout, c.document));
  }
  return { registry: { byId } };
}

/**
 * The layout a pack selects (section 5.1), read in exactly one of three ways:
 * `layout.id` with `layout.sha256` and no `layout.grouping` (the named
 * document, which must be registered and hash to the pin); only
 * `layout.grouping` (the built-in it migrates to); no `layout.*` entry (none:
 * the caller draws the default pack's). Any other mix refuses.
 */
export function selectLayout(
  entries: Readonly<Record<string, string>>,
  registry: LayoutRegistry,
):
  | { readonly layout: ResolvedLayout; readonly migrated: boolean }
  | { readonly none: true }
  | { readonly refusal: { code: LayoutSelectionCode } } {
  const has = (key: string): boolean => Object.hasOwn(entries, key);
  const id = has("layout.id");
  const sha = has("layout.sha256");
  const grouping = has("layout.grouping");
  if (!id && !sha && !grouping) return { none: true };
  if (id && sha && !grouping) {
    const found = registry.byId.get(entries["layout.id"]!);
    if (found === undefined) return { refusal: { code: "layout-unknown" } };
    if (found.layout.sha256 !== entries["layout.sha256"])
      return { refusal: { code: "layout-digest-mismatch" } };
    return { layout: found, migrated: false };
  }
  if (grouping && !id && !sha) {
    const name = entries["layout.grouping"]!;
    if (!Object.hasOwn(LEGACY_LAYOUT_OF_GROUPING, name))
      return { refusal: { code: "layout-bad-selector" } };
    return {
      layout: layoutOfGrouping(name as ContractReportGrouping),
      migrated: true,
    };
  }
  return { refusal: { code: "layout-bad-selector" } };
}

// ---------------------------------------------------------------------------
// Disclosures and fit: decided once per page
// ---------------------------------------------------------------------------

/**
 * The disclosure obligations this Result triggers (section 3), read from the
 * Result alone: who produced, judged and witnessed (always); who judged, and
 * who checked the judge, and what ran, when it has a judged claim (counted
 * or not yet in force); the readiness section when a claim is not yet in
 * force. The mock and stand-in judge mark is the core strip's on every
 * page, so no layout can omit it.
 */
export function triggeredObligations(result: ResultRoot): readonly string[] {
  const out = ["provenance"];
  if (result.claims.some((c) => c.tier === "judged"))
    out.push("judge.named", "checks.human", "run.what-ran");
  if (result.claims.some((c) => c.later === true)) out.push("readiness");
  return out;
}

export type LayoutOutcome =
  /** The layout draws the page. `refusedFrom` is the layout that was set aside for it, with why. */
  | {
      readonly kind: "layout";
      readonly layout: ResolvedLayout;
      readonly refusedFrom?: {
        readonly layout: ResolvedLayout;
        readonly refusal: LayoutRefusal;
      };
      /** A built-in that misses a disclosure still draws, and says so. */
      readonly missing?: LayoutRefusal;
    }
  /** No layout fits this Result: the core's generic Result page draws it, with the card-unfit notice. */
  | {
      readonly kind: "bare";
      readonly unfit: ResolvedLayout;
      readonly refusedFrom?: {
        readonly layout: ResolvedLayout;
        readonly refusal: LayoutRefusal;
      };
    };

const FIT_REFUSAL: LayoutRefusal = {
  code: "layout-no-home",
  pointer: "/levels/L1",
};

/** The body blocks (those that give each claim a row of its own) active for this Result, with their traits. */
function bodiesOf(
  resolved: ResolvedLayout,
  caseSet: boolean,
): readonly BodyTraits[] {
  return activeBlocks(resolved.layout, { caseSet }).flatMap((b) => {
    const traits = bodyTraitsOf(b);
    return traits === undefined ? [] : [traits];
  });
}

/** Every active body fits: the layout places every claim (a card never merges a claim into another or leaves one out). */
export function layoutFits(
  resolved: ResolvedLayout,
  result: ResultRoot,
  caseSet: boolean,
): boolean {
  return bodiesOf(resolved, caseSet).every((b) => bodyFits(b, result));
}

/**
 * Which layout draws this Result (section 6.1), decided once per page: the
 * layout named, its disclosures first (every obligation this Result
 * triggers must be satisfied by an active block), then its fit. A layout
 * that is not the default pack's own and fails either falls back to the
 * default pack's built-in layout, which then goes through the same checks;
 * the default's own failing a disclosure still draws, with that notice (a
 * gap a fixture test fixes, never silent), and failing to fit draws the
 * core's generic Result page.
 */
export function decideLayout(
  named: ResolvedLayout,
  /** The default pack's own selection (no `layout.*` entry, or its `layout.grouping`), not a pack's `layout.id`. */
  own: boolean,
  result: ResultRoot,
  caseSet: boolean,
): LayoutOutcome {
  const ctx = { caseSet };
  const triggered = triggeredObligations(result);
  const check = (
    resolved: ResolvedLayout,
  ): { refusal?: LayoutRefusal; missing?: LayoutRefusal } => {
    const disclosure = checkLayoutForResult(
      resolved.layout,
      INTERNAL_CATALOG,
      ctx,
      triggered,
    );
    if (disclosure !== undefined) return { missing: disclosure };
    return layoutFits(resolved, result, caseSet)
      ? {}
      : { refusal: FIT_REFUSAL };
  };
  const first = check(named);
  if (first.missing === undefined && first.refusal === undefined)
    return { kind: "layout", layout: named };
  const fallback = defaultLayout();
  if (!own) {
    const why = (first.missing ?? first.refusal)!;
    const second = check(fallback);
    const refusedFrom = { layout: named, refusal: why };
    if (second.refusal !== undefined)
      return { kind: "bare", unfit: fallback, refusedFrom };
    return {
      kind: "layout",
      layout: fallback,
      refusedFrom,
      ...(second.missing === undefined ? {} : { missing: second.missing }),
    };
  }
  if (first.refusal !== undefined) return { kind: "bare", unfit: named };
  return { kind: "layout", layout: named, missing: first.missing! };
}

/**
 * The once-per-page decision (section 6.1): which layout draws this page,
 * with the pack dropped as a whole when the layout it named was set aside
 * (so the page title, the core strip's words, the body and Technical
 * details all read the one effective pack and layout).
 */
export interface PagePlan {
  /** What the pack named, or the default pack's layout when it named none. */
  readonly named: ResolvedLayout;
  readonly outcome: LayoutOutcome;
  /** The layout that draws the page; undefined when the core's generic Result page does. */
  readonly drawn: ResolvedLayout | undefined;
  /** The layout whose frame the page's words and chrome follow: the drawn one, or the one that did not fit. */
  readonly shown: ResolvedLayout;
  readonly frame: FrameTraits;
  /** The host pack's words are not applied: the layout it named was set aside. */
  readonly dropHostPack: boolean;
}

export function planPage(
  named: ResolvedLayout | undefined,
  own: boolean,
  result: ResultRoot,
  caseSet: boolean,
): PagePlan {
  const chosen = named ?? defaultLayout();
  const outcome = decideLayout(
    chosen,
    named === undefined ? true : own,
    result,
    caseSet,
  );
  const drawn = outcome.kind === "layout" ? outcome.layout : undefined;
  const shown = outcome.kind === "layout" ? outcome.layout : outcome.unfit;
  return {
    named: chosen,
    outcome,
    drawn,
    shown,
    frame: shown.frame,
    dropHostPack: outcome.refusedFrom !== undefined,
  };
}

/** Whether a layout's body pairs a calibration claim with its contract (so that claim is not another contract). */
export function pairsCalibration(resolved: ResolvedLayout): boolean {
  return resolved.layout.blocks.some(
    (b) => bodyTraitsOf(b)?.pairsCalibration === true,
  );
}

/** A refusal as a reader is told it: the code, and the obligation a missing disclosure names. */
export function refusalText(refusal: LayoutRefusal): string {
  return refusal.obligation === undefined
    ? refusal.code
    : `${refusal.code} (${refusal.obligation})`;
}

/**
 * What the page must say about its layout: which one drew it, which one was
 * set aside for it and why, or that none fit (section 6.1). Nothing on the
 * page names a layout as having drawn it when it did not.
 */
export type LayoutStatement =
  | { readonly kind: "drew"; readonly layout: ResolvedLayout }
  | {
      readonly kind: "set-aside";
      readonly layout: ResolvedLayout;
      readonly named: ResolvedLayout;
      readonly reason: string;
    }
  | { readonly kind: "unfit"; readonly layout: ResolvedLayout };

/** The notices a page draws for its layout: the pack's layout set aside, and a disclosure the drawn layout misses. */
export function layoutNotesOf(
  plan: PagePlan,
): NonNullable<
  | { kind: "set-aside"; reason: string }
  | { kind: "missing"; obligation: string }
>[] {
  const { outcome } = plan;
  const notes: (
    | { kind: "set-aside"; reason: string }
    | { kind: "missing"; obligation: string }
  )[] = [];
  if (outcome.refusedFrom !== undefined)
    notes.push({
      kind: "set-aside",
      reason: refusalText(outcome.refusedFrom.refusal),
    });
  if (outcome.kind === "layout" && outcome.missing !== undefined)
    notes.push({
      kind: "missing",
      obligation: outcome.missing.obligation ?? outcome.missing.code,
    });
  return notes;
}

export function statementOf(plan: PagePlan): LayoutStatement {
  const { outcome } = plan;
  if (outcome.kind === "bare") return { kind: "unfit", layout: outcome.unfit };
  if (outcome.refusedFrom === undefined)
    return { kind: "drew", layout: outcome.layout };
  return {
    kind: "set-aside",
    layout: outcome.layout,
    named: outcome.refusedFrom.layout,
    reason: refusalText(outcome.refusedFrom.refusal),
  };
}
