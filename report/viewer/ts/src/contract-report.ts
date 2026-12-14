// SPDX-License-Identifier: BSD-3-Clause
import { readPresentationBlock } from "@action-state-group/agent-action-capsule";
import { stripMarks } from "./history-marks.js";
import { spotCheckGaps } from "./spot-check.js";
import { registerCaseDays, type CaseDays } from "./case-day.js";
import { markCaseTextWithheld } from "./case-text-withheld.js";
import {
  expandMarksIn,
  registerClaims,
  sourced,
  sourcedDerived,
} from "./report-marks.js";
import type {
  BundleVerificationResult,
  OutcomeReportOptions,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import type { WordingPackInput } from "./presentation-fragment.js";
import type { CompliancePresentation } from "./compliance-presentation.js";
import { contractRefs, otherContract } from "./contract-pack-text.js";
import { drawGroups, GROUPS_FRAME } from "./compliance-view.js";
import {
  contractReportWords,
  markWords,
  type Words,
  type ContractReportGrouping,
} from "./contract-report-wording.js";
import type { ClaimReason } from "./claim-reasons.js";
import {
  drawGeneric,
  GENERIC_FRAME,
  type ReceiptsInput,
} from "./generic-report-view.js";
import {
  drawLines,
  everyRuleMustHave,
  LINES_FRAME,
  outcomeModelOf,
} from "./outcome-report-view.js";
import { anchorCases, refusedWordingNotice } from "./report-levels.js";
import { caseContactsOf } from "./case-nested.js";
import { shortHandle } from "./subject-history.js";
import {
  blindChecksOf,
  CHARTS_PLACED_EVENT,
  type ChartsPlaced,
} from "./report-view-render.js";
import {
  buildContactView,
  buildDayView,
  buildObligationView,
  conversationList,
  type ViewRegions,
  type ViewSource,
} from "./report-view-panels.js";
import {
  rowTier,
  type CheckedContract,
  type TierOf,
} from "./evidence-contract.js";
import {
  applyDepth,
  applyPaneDepth,
  VIEWSET_CSS,
  viewSwitcher,
  type ReportLevels,
  type ViewName,
} from "./report-front.js";
import type { TrustOptions } from "./report-trust.js";
import {
  countedClaims,
  judgedCounted,
  registerStatedJudgePins,
  splitJudgePins,
  tallyJudges,
} from "./report-provenance.js";

/**
 * The contract-report module: one view for every report that is an Evidence
 * Result over a contract, with its words from a wording pack.
 *
 * It resolves on `contract-report/v1` (agent-action-capsule
 * spec/contract-report-v1.md, registered in agent-action-capsule#352): its
 * manifest (CONTRACT_REPORT_MANIFEST, evidence-graph-view.ts) has section
 * 4's match and is registered in place of
 * `aac.builtin.result-contract-report/v0`, never beside it. The two earlier
 * display kinds keep their own built-in manifests until their removal
 * (section 5); a Result root that opts into `contract-report/v1` reaches
 * this module whether or not it also carries one of them.
 *
 * The module has one page frame (a wrapper with its own scoped stylesheet,
 * `data-levels="2"`), the front block (who judged, who witnessed, what
 * verified; report-provenance.ts), the two levels of toggles and nothing
 * deeper (report-levels.ts), and two groupings of a Result's rows:
 *
 *   lines   result lines, results rule by rule, day by day, human spot
 *           checks (outcome-report-view.ts); the Outcomes report
 *   groups  requirement groups and the tests under each
 *           (compliance-view.ts); the EU AI Act Results
 *
 * A report is a grouping plus a wording pack. The pack names its grouping
 * (`layout.grouping`) and holds the module's own words; the module holds no
 * pack's words of its own. Not every word on the page is the pack's: the
 * bundle's own producer-supplied text (obligation titles, test names,
 * sealed rule wording) and two lines agent-action-capsule's outcome model
 * writes (the outcome statement, the resolution rule) are not pack entries.
 * A new report over the same Result shape is a new pack, never a new
 * module.
 *
 * The block itself is empty (section 1): the data a grouping reads still
 * comes from the sealed records the bundle carries beside it and from the
 * producer's wording pack. The `outcome-report/v1`,
 * `eu-ai-act-compliance/v1` and `eu-ai-act-obligations-report/v2` blocks
 * that once carried a layout are no longer read (#97, #55). A Result that
 * opts in without a pack that names a layout draws the `generic` grouping
 * (generic-report-view.ts): rows from its claims.
 *
 * Words (section 3). The module reads the keys `contract-report/v1`
 * defines, layered over its default pack entry by entry, each layer bound
 * by its own `wording_sha256` and named in the proofs:
 *
 *   report.title, report.summary      the card's title, its one-line summary
 *   group.<segment>.title             a group's heading
 *   row.<requirement_ref>.label, .detail, .not_evaluable
 *   verdict.<value>, tier.<value>     the verdict and tier words
 *   grade.<value>, sufficiency.<value>, status.<value>
 *                                     each claim's assurance, in its proofs
 *   requirement_tier.<value>          a row's tier from the page's
 *                                     contract (evidence-contract.ts); its
 *                                     section's heading and note, and the
 *                                     line that the sealed aggregate counts
 *                                     informational rows, are the
 *                                     grouping's own (`<grouping>.rtier.*`)
 *
 * `row.*` and `group.*` apply only when every claim cites one
 * `contract_ref`; otherwise rows and groups keep what they show without a
 * pack. A word no layer has, or whose assembled key is not a valid
 * WordingKey, shows its raw token; a missing `report.summary` shows none.
 * A host layer that does not check is refused and contributes no words: the
 * card is drawn with the default layer and says so. The module's own keys
 * stay off section 3's prefixes (`card.`, `lines.`, `groups.` and the
 * shared `prov.`, `chat.`, `case.`, `judge.`), and its own verdict words
 * stay under its grouping prefix (`lines.verdict.*`, `groups.verdict.*`):
 * its rows also draw `failed`, `unsupported`, `not_applicable` and
 * `not_yet_in_force`, which section 3's verdict enum does not define. A
 * section 3 `verdict.*` or `tier.*` word sets the grouping's word for the
 * same value, and is checked exactly as that word would be.
 */

/** What a grouping draws from: the verified Result and the extension that opted it in. */
export type ContractReportInput =
  | {
      readonly grouping: "lines";
      readonly options: OutcomeReportOptions;
      readonly fromPack?: true;
    }
  | {
      readonly grouping: "groups";
      readonly presentation: CompliancePresentation;
      readonly fromPack?: true;
      /** The pack carries no obligation text for the cited contract. */
      readonly noText?: true;
    }
  | {
      readonly grouping: "generic";
      readonly fromPack?: true;
      /** The producer's reasons by claim id, from `claim.reason` (claim-reasons.ts); omitted when none was read. */
      readonly reasons?: ReadonlyMap<string, ClaimReason>;
    };

const FRAMES: Readonly<
  Record<
    ContractReportGrouping,
    typeof LINES_FRAME | typeof GROUPS_FRAME | typeof GENERIC_FRAME
  >
> = { lines: LINES_FRAME, groups: GROUPS_FRAME, generic: GENERIC_FRAME };

/**
 * How the module reads tiers for one Result: undefined with no contract,
 * which draws no tier (the page says its totals count every requirement); otherwise the contract's tier
 * for each row, `unstated` wherever the contract does not say. A row with
 * no claim to read its `contract_ref` from takes the given contract's ref,
 * when every claim of the Result but the calibration claims cites it.
 */
export function tierReader(
  result: ResultRoot,
  contract: CheckedContract | undefined,
): TierOf | undefined {
  if (contract === undefined) return undefined;
  // Calibration claims cite a contract of their own, beside the one the
  // rules are judged under: they are left out of "cites one contract", so a
  // rule with no claim still reads the given contract's tier (#1044). Only
  // when every other claim already cites that contract: with two business
  // contracts sharing a requirement id, a claimless row stays not stated.
  const business = result.claims.filter((c) => c.type !== "calibration");
  const single =
    business.length > 0 && business.every((c) => c.contractRef === contract.ref)
      ? contract.ref
      : undefined;
  return (contractRef, requirementRef) =>
    rowTier(contract, contractRef ?? single ?? "", requirementRef);
}

const fmtCount = (n: number): string => n.toLocaleString("en-US");

/** What `mustHaveTotals` counts; `outOfScope` is undefined when the Result has no out-of-scope bucket. */
export interface MustHaveTotals {
  readonly met: number;
  readonly notMet: number;
  readonly notEvaluable: number;
  readonly outOfScope: number | undefined;
  readonly evaluations: number;
  readonly informational: number;
  /** Claims the contract states no tier for: in neither count, never guessed. */
  readonly unstated: number;
  /** Must-have claims that failed verification: still counted under the verdict the Result seals for them. */
  readonly failed: number;
}

/**
 * The sealed bucket lists read by the contract's tier (Sherlock2, #172): the
 * Result's evaluations (its `buckets` claim ids, calibration checks left
 * out) split into must-have, and the informational ones counted apart. A
 * claim the contract states no tier for is in neither: it is never guessed
 * to be must-have. Undefined with no contract. The
 * Result's "tier" (judged / recomputed) is a different field and is not read.
 */
export function mustHaveTotals(
  result: ResultRoot,
  tierOf: TierOf | undefined,
): MustHaveTotals | undefined {
  if (tierOf === undefined) return undefined;
  const { met, notMet, notEvaluable, outOfScope } = result.buckets;
  const byId = new Map(result.claims.map((claim) => [claim.id, claim]));
  const listed = [met, notMet, notEvaluable, outOfScope ?? []].flatMap((ids) =>
    ids.flatMap((id) => {
      const claim = byId.get(id);
      return claim === undefined || claim.type === "calibration"
        ? []
        : [{ claim, tier: tierOf(claim.contractRef, claim.requirementRef) }];
    }),
  );
  const inList = (ids: readonly string[], tier: string): number =>
    ids.filter((id) => {
      const claim = byId.get(id);
      return (
        claim !== undefined &&
        claim.type !== "calibration" &&
        tierOf(claim.contractRef, claim.requirementRef) === tier
      );
    }).length;
  const ofTier = (tier: string) => listed.filter((e) => e.tier === tier);
  return {
    met: inList(met, "must_have"),
    notMet: inList(notMet, "must_have"),
    notEvaluable: inList(notEvaluable, "must_have"),
    outOfScope:
      outOfScope === undefined ? undefined : inList(outOfScope, "must_have"),
    evaluations: ofTier("must_have").length,
    informational: ofTier("informational").length,
    unstated: ofTier("unstated").length,
    failed: ofTier("must_have").filter((e) => e.claim.failed).length,
  };
}

/**
 * What the sealed totals count that a reader may not expect (#541), read
 * from the sealed buckets and the claims' own `tier`, never recomputed:
 *
 *   later      evaluations of obligations the producer's applicability
 *              note marks "future" while their claims carry no
 *              `applies_from`, so the Result counts them as in force
 *   recomputed Met results of a compiled rule, apart from judged ones
 *   judged     evaluations a model judged
 *
 * The page only says these things; it changes no number.
 */
export interface TotalsCaveats {
  readonly evaluations: number;
  readonly later: {
    readonly n: number;
    readonly met: number;
    readonly notMet: number;
    readonly notEvaluable: number;
  };
  readonly met: number;
  readonly recomputedMet: number;
  readonly judged: number;
}

/**
 * Of the counted judged evaluations, how many name a mock judge, how many
 * another stand-in (#1150) and how many a model, by their own judge pins
 * (#1143). One whose pin names no model is in none.
 */
export async function judgedSplit(
  result: ResultRoot,
  resultDoc: unknown,
): Promise<{
  readonly mock: number;
  readonly standIn: number;
  readonly model: number;
}> {
  registerStatedJudgePins(result, resultDoc);
  const { pins } = await tallyJudges(result.records, judgedCounted(result));
  return splitJudgePins(pins);
}

export function totalsCaveats(
  result: ResultRoot,
  presentation: CompliancePresentation,
): TotalsCaveats {
  const { met, notMet, notEvaluable, outOfScope } = result.buckets;
  const counted = countedClaims(result);
  const future = new Set(
    presentation.obligations
      .filter((o) => o.applicability.status === "future")
      .flatMap((o) => o.rows.map((r) => r.criterionId)),
  );
  const inFuture = (ids: readonly string[] | undefined) =>
    counted(ids).filter(
      (c) => future.has(c.requirementRef) && c.appliesFrom === undefined,
    ).length;
  const metClaims = counted(met);
  const all = [met, notMet, notEvaluable, outOfScope].flatMap(counted);
  return {
    evaluations: all.length,
    later: {
      n: inFuture(met) + inFuture(notMet) + inFuture(notEvaluable),
      met: inFuture(met),
      notMet: inFuture(notMet),
      notEvaluable: inFuture(notEvaluable),
    },
    met: metClaims.length,
    recomputedMet: metClaims.filter((c) => c.tier === "recomputed").length,
    judged: judgedCounted(result).length,
  };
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
 * Every claim cites the same `contract_ref` (contract-report/v1 section 3:
 * only then do `row.*` and `group.*` apply). On the outcome and EU cards a
 * calibration claim of that contract (`pairedCalibration`) is not another
 * contract.
 */
export function citesOneContract(
  result: ResultRoot,
  grouping?: ContractReportInput["grouping"],
): boolean {
  const beside =
    grouping === "lines" || grouping === "groups"
      ? pairedCalibration(result)
      : new Set();
  return (
    new Set(
      result.claims.filter((c) => !beside.has(c)).map((c) => c.contractRef),
    ).size <= 1
  );
}

/**
 * Render a contract report into `root`. `wording` is the host's pack (the
 * page's `wording`, bound by `wording_sha256`), layered over the grouping's
 * default pack; omitted, the default pack alone. A pack that does not check,
 * or does not fit this module, is refused: it contributes no words, and the
 * card is drawn with the default pack and says so (contract-report/v1
 * section 3). The presentation builder refuses to write such a page.
 */
/**
 * How a report page draws its views (capsule-viewer#801,
 * docs/design/report-views.md section 6): as native toggles on a page that
 * runs no script, and the copy as the caller stated it (none: unstated).
 */
export interface PageViews {
  readonly noScript: boolean;
  readonly statedCopy?: "private" | "shared";
  /** The core's strip already says the sealed totals count informational rules (#1044). */
  readonly coreSealedNote?: boolean;
  /** The core's header title is the page's heading: the lines report draws no title of its own (#868). */
  readonly coreTitle?: boolean;
}

/**
 * The browser tab is named for the report, not "Evidence Graph": the emitter's default title is replaced only when
 * the report has a name of its own, and a title a producer chose is never replaced (capsule-viewer#1454 F6, #1457
 * F11). It is the pack's own report name, known before any section is drawn.
 */
function nameTheTab(doc: Document, name: string | undefined): void {
  if (doc.title !== DEFAULT_TAB_TITLE) return;
  // Marked text carries the check's marks; a tab title is the words alone.
  const text =
    name === undefined
      ? undefined
      : stripMarks(name).replace(/\s+/gu, " ").trim();
  if (text !== undefined && text !== "") doc.title = text;
}
const DEFAULT_TAB_TITLE = "Evidence Graph";

export async function renderContractReport(
  sealed: ResultRoot,
  input: ContractReportInput,
  bundle: unknown,
  verified: BundleVerificationResult,
  host: ReportLevels | HTMLElement,
  wording?: WordingPackInput,
  contract?: CheckedContract,
  receipts?: ReceiptsInput,
  trust?: TrustOptions,
  caseDays?: CaseDays,
  /** The core drew a checked calendar on this page; the module draws none beside it (#942). */
  coreCalendar = false,
  /** The dating note the core drew under that calendar (#942). */
  coreDating?: string,
  /** The verified Result document, for its own `x-` statements (#943). */
  resultDoc?: unknown,
  /** That calendar drew its Week column (#963); an empty calibration section is not drawn beside it (#987). */
  coreWeek = false,
  /** How the page's views are drawn (capsule-viewer#801). */
  views: PageViews = { noScript: false },
): Promise<void> {
  // This render's own Result root: the page's case days belong to this
  // render, never to the root a context caches for every render of it.
  const result: ResultRoot = { ...sealed };
  registerCaseDays(result, caseDays);
  markCaseTextWithheld(result);
  const tierOf = tierReader(result, contract);
  // The card's own words carry their keys (#533); the core strip is handed plain ones.
  const declaredOther = await otherContract(wording, result);
  const w: Words = {
    ...markWords(
      await contractReportWords(input.grouping, wording, {
        singleContract:
          declaredOther === undefined &&
          citesOneContract(result, input.grouping),
      }),
    ),
    ...(input.fromPack === true ? { contractText: "pack" as const } : {}),
    ...(input.grouping === "groups" &&
    input.presentation.packTexts !== undefined
      ? { packTexts: input.presentation.packTexts }
      : {}),
  };
  // Which judge pins are mocks, and who rated blind: the cards say both (#1353).
  registerStatedJudgePins(result, resultDoc);
  const mockPins = new Set(
    (await tallyJudges(result.records, judgedCounted(result))).pins
      .filter((pin) => pin.mock === true)
      .map((pin) => pin.digest),
  );
  const blindRaters = [
    ...new Set([...(blindChecksOf(result)?.values() ?? [])].flat()),
  ];
  Object.assign(w, { mockPins, blindRaters });
  // Each claim's place in the bundle, so a value the card reads from one names its source (#533).
  registerClaims(result.claims, bundle, result);
  const frame = FRAMES[input.grouping];
  // One frame per host region, so the frame's scoped stylesheet applies in
  // each; the stylesheet itself is written once, in L0. A bare element (an
  // old caller) stands for all three regions at depth L0.
  const regions: ReportLevels =
    // By shape, not instanceof: a host element may come from another
    // window (a static page drawn into its own document).
    "L0" in host ? host : { L0: host, L1: host, L2: host, depth: "L0" };
  const wrap = (level: "L0" | "L1" | "L2"): HTMLElement => {
    const wrapper = document.createElement(frame.tag);
    wrapper.className = frame.className;
    wrapper.dataset.page = frame.page;
    wrapper.dataset.level = level;
    wrapper.dataset.levels = "2";
    return wrapper;
  };
  // The module's one line stating the Result is drawn into `L0open`, which
  // comes before the banner (verification-display 6.2); the rest of L0 is
  // `L0` and comes after it (#769).
  const opening = document.createElement(frame.tag);
  opening.className = frame.className;
  opening.dataset.opening = "";
  const levels = {
    L0: wrap("L0"),
    L0open: opening,
    L1: wrap("L1"),
    L2: wrap("L2"),
  };
  const style = document.createElement("style");
  style.textContent = frame.css;
  levels.L0.append(style);
  const refused = refusedWordingNotice(w);
  if (refused !== undefined) levels.L0.append(refused);
  // Never blank silently, and never another contract's words (#97).
  const missing =
    declaredOther !== undefined
      ? "other-contract"
      : input.grouping === "groups" && input.noText === true
        ? "no-text"
        : undefined;
  if (missing !== undefined) {
    const note = document.createElement("p");
    note.className = "tier-note";
    note.dataset.contractText = missing;
    note.textContent = w.t(`${input.grouping}.pack.${missing}`, {
      contract: contractRefs(result).join(", "),
      ...(declaredOther === undefined ? {} : { declared: declaredOther }),
    });
    note.style.overflowWrap = "anywhere";
    levels.L0.append(note);
  }
  // The sealed aggregate the core strip shows counts every claim; the
  // module's derived lines leave out informational rows. The page says so,
  // and draws the must-have figures from the sealed bucket lists by the
  // contract's tier, so the two never disagree unexplained (#172). With no
  // contract it says the totals count every requirement.
  const totals = mustHaveTotals(result, tierOf);
  if (contract !== undefined && totals !== undefined) {
    const note = document.createElement("p");
    note.className = "tier-note";
    note.dataset.mustHaveTotals = String(totals.evaluations);
    // Every rule drawn is must-have: there is nothing to split the totals
    // by, and the page says so instead (module spec section 2).
    const single =
      input.grouping === "lines" &&
      everyRuleMustHave(outcomeModelOf(result, input.options), tierOf!);
    note.textContent = single
      ? w.t("lines.rtier.every-must-have")
      : w.t(`${input.grouping}.rtier.totals.line`, {
          contract: contract.ref,
          digest: contract.sha256,
          met: fmtCount(totals.met),
          not_met: fmtCount(totals.notMet),
          undecided: fmtCount(totals.notEvaluable),
          out_of_scope:
            totals.outOfScope === undefined
              ? ""
              : w.t(`${input.grouping}.rtier.totals.out-of-scope`, {
                  n: fmtCount(totals.outOfScope),
                }),
          must_have: w.p(
            `${input.grouping}.rtier.totals.must-have`,
            totals.evaluations,
            { n: fmtCount(totals.evaluations) },
          ),
          informational: w.p(
            `${input.grouping}.rtier.totals.informational`,
            totals.informational,
            { n: fmtCount(totals.informational) },
          ),
          unstated:
            totals.unstated === 0
              ? ""
              : w.t(`${input.grouping}.rtier.totals.unstated`, {
                  n: fmtCount(totals.unstated),
                }),
          failed:
            totals.failed === 0
              ? ""
              : w.t(`${input.grouping}.rtier.totals.failed`, {
                  n: fmtCount(totals.failed),
                }),
        });
    // A 64-character digest has no break point; let it wrap on a phone.
    note.style.overflowWrap = "anywhere";
    levels.L0.append(note);
  } else if (tierOf === undefined && result.claims.length > 0) {
    const note = document.createElement("p");
    note.className = "tier-note";
    note.dataset.sealedCounts = "all-terms";
    note.textContent = w.t(`${input.grouping}.rtier.all-terms`);
    levels.L0.append(note);
  }
  if (input.grouping === "groups") {
    const caveats = totalsCaveats(result, input.presentation);
    const protocol = input.presentation.qualityProtocol;
    const say = (note: string, text: string): void => {
      const p = document.createElement("p");
      p.className = "tier-note";
      p.dataset.totalsCaveat = note;
      p.textContent = text;
      levels.L0.append(p);
    };
    // Each figure is the caveats' own (totalsCaveats over the bundle's Result), recomputed by the check (#533).
    const c = (field: string, n: number): string =>
      sourcedDerived(w, `caveat:${field}`, ["bundle:"], fmtCount(n));
    if (caveats.later.n > 0)
      say(
        "later",
        w.p("groups.rtier.later", caveats.later.n, {
          n: c("later.n", caveats.later.n),
          total: c("evaluations", caveats.evaluations),
          met: c("later.met", caveats.later.met),
          not_met: c("later.notMet", caveats.later.notMet),
          undecided: c("later.notEvaluable", caveats.later.notEvaluable),
        }),
      );
    if (caveats.recomputedMet > 0)
      say(
        "recomputed",
        w.p("groups.rtier.recomputed", caveats.recomputedMet, {
          n: c("recomputedMet", caveats.recomputedMet),
          met: c("met", caveats.met),
        }),
      );
    if (caveats.judged > 0) {
      // "Judged by a model" is not said of a mock's (#1143) or another stand-in's (#1150) verdicts:
      // read from the pins of the evaluations this line counts, and no others.
      const split = await judgedSplit(result, resultDoc);
      const flagged = split.mock + split.standIn;
      const every = flagged === caveats.judged;
      const key =
        flagged === 0
          ? "groups.rtier.quality"
          : split.standIn === 0
            ? every
              ? "groups.rtier.quality.mock"
              : split.mock + split.model === caveats.judged
                ? "groups.rtier.quality.split"
                : "groups.rtier.quality.mixed"
            : split.mock === 0
              ? every
                ? "groups.rtier.quality.standin"
                : "groups.rtier.quality.standin-mixed"
              : every
                ? "groups.rtier.quality.both"
                : "groups.rtier.quality.both-mixed";
      const sentence =
        protocol === undefined
          ? `${key}.none`
          : protocol.note === undefined
            ? `${key}.nonote`
            : key;
      const vars = {
        judged: c("judged", caveats.judged),
        ...(key === "groups.rtier.quality.split"
          ? {
              model: c("judgedBy.model", split.model),
              mock: c("judgedBy.mock", split.mock),
            }
          : {}),
        note:
          protocol?.note === undefined
            ? ""
            : // The pack's own text carries no bundle pointer (#1442): it is marked as the pack's entry, and where the pack
              // gives none the note is the presentation model's value.
              protocol.at !== undefined
              ? sourced(w, `bundle:${protocol.at}/note`, protocol.note)
              : (w.section3("report.quality_note") ??
                sourced(w, "model:/qualityProtocol/note", protocol.note)),
      };
      say(
        "quality",
        key === "groups.rtier.quality.mock" ||
          key === "groups.rtier.quality.standin"
          ? w.p(sentence, caveats.judged, vars)
          : w.t(sentence, vars),
      );
    }
  }
  if (
    views.coreSealedNote !== true &&
    tierOf !== undefined &&
    result.claims.some(
      (claim) =>
        tierOf(claim.contractRef, claim.requirementRef) === "informational",
    )
  ) {
    const note = document.createElement("p");
    note.className = "tier-note";
    note.dataset.sealedCounts = "informational";
    note.textContent = w.t(`${input.grouping}.rtier.sealed-note`);
    levels.L0.append(note);
  }
  // One page, four views (capsule-viewer#801, docs/design/report-views.md
  // section 6): the switcher at the head of L1, after the module's header
  // and counts in L0, All
  // obligations drawn now into its panel, each other view built the first
  // time it is shown, from what the grouping hands it.
  let source: ViewSource | undefined;
  // What the core read when it placed the charts: each `case` record's case.
  let caseOfRecord: ReadonlyMap<string, string> = new Map();
  const after = (pane: HTMLElement): void =>
    applyPaneDepth(pane, regions.depth);
  const switcher = viewSwitcher(
    w,
    {
      day: () =>
        buildDayView(
          switcher.panels.day,
          source!,
          w,
          views.noScript,
          after,
          caseOfRecord,
        ),
      contact: () => buildContactView(source!, w),
      obligation: () => buildObligationView(source!, w, views.noScript, after),
    },
    views.noScript,
    after,
  );
  // The core's charts go to the view of their kind (evidence-graph-view.ts
  // placeChartsInSlot), each slot at the head of its panel.
  const slot = (view: ViewName): HTMLElement => {
    const node = document.createElement("div");
    // The EU page's stylesheet leaves a chart slot's contents to the
    // core's own chart styles (compliance-styles.ts, `.eu-charts`).
    node.className =
      input.grouping === "groups" ? "vs-charts eu-charts" : "vs-charts";
    node.dataset.chartsSlot = view;
    switcher.panels[view].append(node);
    return node;
  };
  slot("all");
  const daySlot = slot("day");
  daySlot.addEventListener(CHARTS_PLACED_EVENT, (event) => {
    caseOfRecord = (event as CustomEvent<ChartsPlaced>).detail.caseOf;
  });
  slot("obligation");
  const allL1 = document.createElement("div");
  switcher.panels.all.append(allL1);
  const viewRegions: ViewRegions = {
    L1: allL1,
    daySlot,
    ...(views.statedCopy === undefined ? {} : { statedCopy: views.statedCopy }),
  };
  const viewStyle = document.createElement("style");
  viewStyle.textContent = VIEWSET_CSS;
  levels.L0.append(viewStyle);
  if (input.grouping === "lines")
    source = await drawLines(
      levels,
      result,
      input.options,
      bundle,
      verified,
      w,
      tierOf,
      trust,
      coreCalendar,
      coreDating,
      coreWeek,
      viewRegions,
      views.coreTitle === true,
    );
  else if (input.grouping === "groups")
    source = await drawGroups(
      levels,
      result,
      input.presentation,
      bundle,
      verified,
      w,
      tierOf,
      trust,
      coreCalendar,
      coreDating,
      resultDoc,
      viewRegions,
    );
  else
    source = await drawGeneric(
      levels,
      result,
      bundle,
      verified,
      w,
      tierOf,
      // The pack's `row.<ref>.reason.<code>` words apply only to a Result
      // citing one contract (the Words gate); the reason itself shows always.
      input.reasons,
      receipts,
      trust,
      viewRegions,
    );
  // The contact of each case (docs/design/report-views.md, Contacts): the
  // committed `counterparty_ref` of each case's verified subject root when
  // the Result carries one for any case; else the grouping's (the producer's
  // subject history, gated by the stated copy). One view never mixes two.
  const committed = caseContactsOf(sealed);
  if (committed !== undefined) {
    // The roots are the only source then: neither the history's grouping
    // nor its "withheld in this copy" applies to any case.
    const {
      contactExtra: _extra,
      contactWithheld: _withheld,
      ...rest
    } = source;
    source = {
      ...rest,
      contactOf: (caseId) => committed.get(caseId),
      contactLabel: shortHandle,
    };
  }
  const list = conversationList(source, w);
  if (list !== undefined)
    switcher.panels.all.append(
      // The Outcomes and EU pages say what was re-graded in their own
      // line or tile, so the card does not say it again (#1352).
      spotCheckGaps(
        w,
        source.regraded === true || input.grouping !== "generic",
      ),
      list,
    );
  // At the head of L1, before the trust section: the views are the
  // module's why, and producer text never opens in L0 (presentation
  // contract section 6).
  levels.L1.prepend(switcher.node);
  anchorCases(switcher.panels.all);
  // The opening is always first, so the host keeps it before the banner and
  // moves the rest after it; with no Result line it is empty and hidden.
  levels.L0open.hidden = levels.L0open.childElementCount === 0;
  regions.L0.append(expandMarksIn(levels.L0open));
  regions.L0.append(expandMarksIn(levels.L0));
  regions.L1.append(expandMarksIn(levels.L1));
  regions.L2.append(expandMarksIn(levels.L2));
  applyDepth({ ...levels, depth: regions.depth });
  nameTheTab(
    document,
    // The heading the page draws (a producer's own title, a month title), else the pack's name for the report.
    (readPresentationBlock(bundle)?.title?.trim() ||
      levels.L0.querySelector("h1.inv-title")?.textContent) ??
      levels.L1.querySelector("h1.inv-title")?.textContent ??
      w.section3("report.title") ??
      (input.grouping === "groups"
        ? w.t("groups.kicker")
        : input.grouping === "lines"
          ? w.t("lines.title")
          : undefined),
  );
}

/** The Outcomes report: the contract-report module, `lines`, default pack. Kept for callers of the card's old entry point. */
export function renderOutcomeReportPage(
  result: ResultRoot,
  options: OutcomeReportOptions,
  bundle: unknown,
  verified: BundleVerificationResult,
  root: HTMLElement,
): Promise<void> {
  return renderContractReport(
    result,
    { grouping: "lines", options },
    bundle,
    verified,
    root,
  );
}

/** The EU AI Act Results: the contract-report module, `groups`, default pack. Kept for callers of the card's old entry point. */
export function renderCompliancePage(
  result: ResultRoot,
  presentation: CompliancePresentation,
  bundle: unknown,
  verified: BundleVerificationResult,
  root: HTMLElement,
): Promise<void> {
  return renderContractReport(
    result,
    { grouping: "groups", presentation },
    bundle,
    verified,
    root,
  );
}
