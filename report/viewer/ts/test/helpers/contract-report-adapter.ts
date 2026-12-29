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
import {
  tallyJudges,
  witnessEntries,
  type JudgeTally,
} from "../../src/report-provenance.js";
import { parseJudgeProbabilities } from "@action-state-group/agent-action-capsule";
import {
  NOT_STATED,
  utcDateOf,
} from "@action-state-group/agent-action-capsule";
import {
  obligationSessionCounts,
  type ObligationModel,
  type Session,
} from "../../src/compliance.js";
import { SHORT_LABEL_CUT, sessionStatus } from "../../src/compliance-view.js";
import { calendarOf } from "../../src/report-view-render.js";
import {
  conversationStatus,
  gating,
  groupMissedReasons,
  statusWord,
} from "../../src/outcome-report-view.js";
import type { Conversation } from "@action-state-group/agent-action-capsule";
import type { TierOf } from "../../src/evidence-contract.js";
import { VIEWER_BUILD } from "../../src/viewer-build.js";
import { mmrLeafCount } from "../../src/evidence-graph-view.js";
import { signedEvidence } from "../../src/case-nested.js";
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
  /**
   * The card's model, rebuilt here from the bundle by the model's own builder over the library's reading (the EU
   * page's buildComplianceModel): a `model:<pointer>` source reads the field there.
   */
  model?: unknown;
  /** The groups page's totals caveats (contract-report.ts totalsCaveats over the library's Result and presentation). */
  caveats?: unknown;
  /** The bundle's digest, recomputed by the library (bundleDigest). */
  digest?: string;
  /** The tier the page reads for a row (contract-report.ts tierReader over the contract it was given), if any. */
  tierOf?: TierOf;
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
  if (scheme === "model") return pointer(inputs.model, rest);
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

/** A conversation of the Outcomes model, as the provenance check reads it. */
type LaterCriteria = {
  criteria: { claim?: { id: string } }[];
  notYetInForce: { claim?: { id: string } }[];
};

/** What a derivation names says about its sources' values (recomputed here, never read off the page). */
/** A toggle's cited records as report-levels.ts splits them: counted by the button's number, or named apart. */
function recordLists(
  claims: readonly ResultClaim[],
  inputs?: ReportInputs,
): {
  own: string[];
  withheld: string[];
  aside: string[];
  total: number;
  counted: number;
  apart: boolean;
} {
  const refs = claims.flatMap((c) => signedEvidence(c));
  const cited = [
    ...new Set(refs.filter((r) => r.resolved).map((r) => r.digest)),
  ];
  const missing = new Set(refs.filter((r) => !r.resolved).map((r) => r.digest));
  const header = (d: string): unknown =>
    pointer(inputs?.bundle, `/disclosures/${d}/agent_input`);
  const list = (d: string): boolean =>
    pointer(inputs?.bundle, `/disclosures/${d}/agent_input/record_type`) ===
    "case_set";
  const withheld = cited.filter((d) => header(d) === undefined);
  const aside = cited.filter((d) => list(d) || header(d) === undefined);
  const apart = aside.length < cited.length || missing.size > 0;
  const own = apart ? cited.filter((d) => !aside.includes(d)) : cited;
  return {
    own,
    withheld,
    // As the page lists them: the case list, then the other withheld records.
    aside: apart
      ? [...aside.filter(list), ...aside.filter((d) => !list(d))]
      : [],
    total: cited.length + missing.size,
    counted: own.length + missing.size,
    apart,
  };
}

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
    // The claims the line counts must be the population the card names: the generic page, every claim; the EU
    // page, every claim its model's sessions hold.
    const population =
      judgeAt![1] === "all"
        ? all.map((c) => c.id)
        : judgeAt![1] === "lines"
          ? // Every conversation's claims, those not yet in force too (outcome-report-view.ts everyClaim).
            (
              (
                inputs?.model as
                  | {
                      conversations?: LaterCriteria[];
                      notYetInForce?: LaterCriteria[];
                    }
                  | undefined
              )?.conversations ?? []
            )
              .concat(
                (
                  inputs?.model as
                    | { notYetInForce?: LaterCriteria[] }
                    | undefined
                )?.notYetInForce ?? [],
              )
              .flatMap((c) =>
                [...c.criteria, ...c.notYetInForce].flatMap((cr) =>
                  cr.claim === undefined ? [] : [cr.claim.id],
                ),
              )
          : judgeAt![1] === "groups"
            ? (
                (inputs?.model as { sessions?: Session[] } | undefined)
                  ?.sessions ?? []
              ).flatMap((s) =>
                s.tests.flatMap((t) =>
                  t.claim === undefined ? [] : [t.claim.id],
                ),
              )
            : undefined;
    if (population === undefined || !sameSet(population)) return null;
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
          : b === "producerStated"
            ? n(pin.producerStated ?? 0)
            : b === "fulldigest"
              ? pin.digest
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
  const held = /^withheld-(place|of|id|count|checks)(?::([0-9a-f]+))?$/u.exec(
    how,
  );
  if (held !== null) {
    const [, what, digest = ""] = held;
    // A list's item names no claims of its own: they are the ones its
    // summary's count names.
    const named =
      what === "count" || what === "checks"
        ? refs.join(" ")
        : el
            ?.closest("details.cv-ev")
            ?.querySelector('summary [data-derive="evidence-records"]')
            ?.getAttribute("data-ptr");
    const read = (named ?? "").split(" ").map((ref) => {
      const claim = resolveReport(ref, inputs!) as { id?: unknown } | undefined;
      return library(typeof claim?.id === "string" ? claim.id : undefined);
    });
    if (read.some((c) => c === undefined)) return null;
    const lists = recordLists(read as ResultClaim[], inputs);
    if (what === "count") return lists.withheld.length.toLocaleString();
    if (what === "checks")
      return read
        .filter((c) => signedEvidence(c!).length > 0)
        .length.toLocaleString();
    if (!lists.withheld.includes(digest)) return null;
    if (what === "id") return `${digest.slice(0, 4)}…${digest.slice(-4)}`;
    // Its place in the whole list: the counted records, then those named apart.
    const whole = lists.apart ? [...lists.own, ...lists.aside] : lists.own;
    if (what === "place") return (whole.indexOf(digest) + 1).toLocaleString();
    return lists.total.toLocaleString();
  }
  const sure = /^judgesure:(.+)$/u.exec(how)?.[1];
  if (sure !== undefined) {
    // report-levels.ts judgeNote: the judge backend's line, its probability of the verdict as a percentage.
    if (typeof v !== "string") return null;
    const p = parseJudgeProbabilities(v).probabilities?.[sure];
    return p === undefined ? null : String(Math.round(p * 100));
  }
  // case-nested.ts idText: a nested record's lookup key `nested:<bundle record>/<id>` says its inner id.
  if (how === "innerid")
    return typeof v === "string" && v.startsWith("nested:")
      ? v.slice(v.indexOf("/") + 1)
      : null;
  if (how === "bundledigest") return inputs?.digest ?? null;
  // report-provenance.ts logSizeFact: the records of a log whose tree has that many nodes.
  if (how === "mmrleaves")
    return typeof v === "number"
      ? (mmrLeafCount(v)?.toLocaleString() ?? null)
      : null;
  if (how === "witnessstubs" || how === "witnessmalformed") {
    // report-provenance.ts witnessEntries: a stub is a full receipt marked is_stub; malformed, not a receipt.
    const entries = witnessEntries({ witnesses: v });
    return entries
      .filter((e) => (how === "witnessstubs" ? e.stub : e.malformed))
      .length.toLocaleString();
  }
  const caveat = /^caveat:(.+)$/u.exec(how)?.[1];
  if (caveat !== undefined) {
    const n = pointer(inputs?.caveats, `/${caveat.split(".").join("/")}`);
    return typeof n === "number" ? n.toLocaleString("en-US") : null;
  }
  // A session's status counts, its first and last dated day, a session's exceptions (compliance-view.ts rules).
  const status = /^status:(.+)$/u.exec(how)?.[1];
  if (status !== undefined)
    return Array.isArray(v)
      ? v
          .filter((s) => sessionStatus(s as Session, inputs?.tierOf) === status)
          .length.toLocaleString()
      : null;
  if (how === "dayfirst" || how === "daylast") {
    if (!Array.isArray(v)) return null;
    const days = v
      .map((s) => (s as Session).day)
      .filter((d) => d !== NOT_STATED)
      .sort();
    return (how === "dayfirst" ? days[0] : days[days.length - 1]) ?? null;
  }
  if (how === "sessionexceptions")
    // The session the figure sits in: its card names its id.
    return isObj(v) &&
      Array.isArray(v["tests"]) &&
      v["conversationId"] ===
        el?.closest("[data-session]")?.getAttribute("data-session")
      ? (v["tests"] as { verdict?: unknown }[])
          .filter((t) => t.verdict === "not_met")
          .length.toLocaleString()
      : null;
  // compliance-view.ts short (#943): a long hex id's first eight characters and an ellipsis.
  if (how === "short")
    return typeof v === "string"
      ? /^[0-9a-f]{16,}$/u.test(v)
        ? `${v.slice(0, 8)}…`
        : v
      : null;
  // compliance-view.ts (#943): a tier row's sessions, the sum of its three counts.
  if (how === "sum")
    return values.every((x) => typeof x === "number")
      ? (values as number[]).reduce((a, b) => a + b, 0).toLocaleString()
      : null;
  // compliance-view.ts renderJudgeChecked and the card lines: re-grade pairs, read met or not met on both sides.
  const decided = (x: unknown): boolean => x === "met" || x === "not_met";
  type Pair = { judge?: unknown; person?: unknown; obligationKey?: unknown };
  const pairCell = /^pairs:([a-z_]+):([a-z_]+)$/u.exec(how);
  if (pairCell !== null)
    return Array.isArray(v)
      ? (v as Pair[])
          .filter((p) => p.judge === pairCell[1] && p.person === pairCell[2])
          .length.toLocaleString()
      : null;
  const ofCard = /^pairs(regraded|compared|agreed):(.+)$/u.exec(how);
  if (ofCard !== null) {
    if (!Array.isArray(v)) return null;
    // Every re-grade of the obligation's rows, comparable or not (#1020).
    const regraded = (v as Pair[]).filter((p) => p.obligationKey === ofCard[2]);
    if (ofCard[1] === "regraded") return regraded.length.toLocaleString();
    const compared = regraded.filter(
      (p) => decided(p.judge) && decided(p.person),
    );
    return (
      ofCard[1] === "agreed"
        ? compared.filter((p) => p.judge === p.person)
        : compared
    ).length.toLocaleString();
  }
  if (how === "pairsunread") {
    if (!isObj(v) || !Array.isArray(v["pairs"])) return null;
    const pairs = v["pairs"] as Pair[];
    const compared = pairs.filter(
      (p) => decided(p.judge) && decided(p.person),
    ).length;
    // Pairs read but not comparable; refused pairs are said apart.
    return (pairs.length - compared).toLocaleString();
  }
  // compliance-view.ts decorateCalendar (#943): a card obligation's sessions on the calendar day the figure
  // sits in, the day's sessions being the cases its activity count cites (each a disclosed `case` record).
  const notEvaluable = /^obne:(.+)$/u.exec(how);
  if (notEvaluable !== null) {
    const obligation = (
      (inputs?.model as { obligations?: ObligationModel[] } | undefined)
        ?.obligations ?? []
    ).find((o) => o.key === notEvaluable[1]);
    if (!Array.isArray(v) || obligation === undefined) return null;
    return obligationSessionCounts(
      v as Session[],
      obligation,
    ).notEvaluable.toLocaleString();
  }
  const dayMark =
    /^daymark:(.+):(met|not_met|unverified|not_evaluable|out_of_scope)$/u.exec(
      how,
    );
  if (dayMark !== null) {
    // The day's section in the mark's own calendar (a tile's mark), or the
    // section the day's list is in; the cases its activity lane cites.
    const section =
      el?.closest("section[data-day-section]") ??
      el
        ?.closest("figure.cv-view")
        ?.querySelector(
          `section[data-day-section="${el?.closest("td[data-day]")?.getAttribute("data-day") ?? ""}"]`,
        );
    // The activity lane by its checked role, as the calendar was drawn.
    const figure = section?.closest<HTMLElement>("figure.cv-view");
    const role =
      figure == null
        ? undefined
        : calendarOf(figure)?.lanes.find((l) => l.role === "activity")?.id;
    const activity = [...(section?.querySelectorAll("[data-lane]") ?? [])].find(
      (n) => n.getAttribute("data-lane") === role,
    );
    const cites = [
      ...(activity?.querySelectorAll("[data-cites]") ?? []),
    ].flatMap((n) => n.getAttribute("data-cites")?.split(" ") ?? []);
    const disclosures = (
      inputs?.bundle as { disclosures?: Record<string, unknown> } | undefined
    )?.disclosures;
    const cases = new Set(
      cites.flatMap((id) => {
        const header = pointer(disclosures, `/${id}/agent_input`);
        return isObj(header) &&
          header["record_type"] === "case" &&
          isObj(header["statement"]) &&
          typeof header["statement"]["case"] === "string"
          ? [header["statement"]["case"]]
          : [];
      }),
    );
    const obligation = (
      (inputs?.model as { obligations?: ObligationModel[] } | undefined)
        ?.obligations ?? []
    ).find((o) => o.key === dayMark[1]);
    if (!Array.isArray(v) || obligation === undefined) return null;
    const n = obligationSessionCounts(
      (v as Session[]).filter((s) => cases.has(s.conversationId)),
      obligation,
    );
    return (
      dayMark[2] === "met"
        ? n.met
        : dayMark[2] === "not_met"
          ? n.notMet
          : dayMark[2] === "unverified"
            ? n.unverified
            : dayMark[2] === "out_of_scope"
              ? n.outOfScope
              : n.notEvaluable
    ).toLocaleString();
  }
  if (how === "rowcount")
    return Array.isArray(v)
      ? v
          .reduce(
            (n: number, o) =>
              n + ((o as { rows?: unknown[] }).rows?.length ?? 0),
            0,
          )
          .toLocaleString()
      : null;
  if (how === "population") {
    // compliance-view.ts population: the sessions a test applied to, of the test the figure is drawn for (its
    // table row's criterion; an obligation's worst line, the test of its section with the most results of the
    // line's kind, the first of equals).
    const [total, notApplicable, notYet] = values;
    const rowAt = refs[1]?.replace(/^model:/u, "").replace(/\/[^/]*$/u, "");
    if (
      rowAt === undefined ||
      refs.length !== 3 ||
      refs[0] !== "model:/totalSessions" ||
      refs[1] !== `model:${rowAt}/notApplicableCount` ||
      refs[2] !== `model:${rowAt}/notYetInForceCount`
    )
      return null;
    const row = pointer(inputs?.model, rowAt);
    if (!isObj(row)) return null;
    const tr = el?.closest("tr[data-criterion]");
    const worst = el?.closest("[data-worst]");
    if (tr != null) {
      if (tr.getAttribute("data-criterion") !== row["criterionId"]) return null;
    } else if (worst != null) {
      const field = (
        {
          not_met: "notMetCount",
          unverified: "unverifiedCount",
          undecided: "notEvaluableCount",
        } as Record<string, string>
      )[worst.getAttribute("data-worst") ?? ""];
      // The section's tests: the rows drawn in the same table body, in the model's order.
      const drawnIds = new Set(
        [
          ...(el?.closest("tbody")?.querySelectorAll("tr[data-criterion]") ??
            []),
        ].map((t) => t.getAttribute("data-criterion")),
      );
      const key = el
        ?.closest("[data-obligation]")
        ?.getAttribute("data-obligation");
      const obligation = (
        (
          inputs?.model as
            | { obligations?: Record<string, unknown>[] }
            | undefined
        )?.obligations ?? []
      ).find((o) => o["key"] === key);
      const rows = (
        (obligation?.["rows"] ?? []) as Record<string, unknown>[]
      ).filter((r) => drawnIds.has(r["criterionId"] as string));
      let pick: Record<string, unknown> | undefined;
      for (const r of rows)
        if (Number(r[field ?? ""] ?? 0) > Number(pick?.[field ?? ""] ?? 0))
          pick = r;
      if (field === undefined || pick !== row) return null;
    } else return null;
    return typeof total === "number" &&
      typeof notApplicable === "number" &&
      typeof notYet === "number"
      ? (total - notApplicable - notYet).toLocaleString()
      : null;
  }
  // The Outcomes page: counts of a conversation's rules, and of the conversations a rule's row counts. The
  // pick of each is the page's (outcome-report-view.ts isMiss, notApplying, the rule row's column picks).
  const outcome = /^outcome:(.+)$/u.exec(how)?.[1];
  if (outcome !== undefined) {
    const conv = v as {
      conversationId?: string;
      criteria?: { verdict: string }[];
    };
    if (!isObj(v) || !Array.isArray(conv.criteria)) return null;
    if (
      conv.conversationId !==
      el?.closest("[data-conversation]")?.getAttribute("data-conversation")
    )
      return null;
    // The page counts the rules in the conversation's answer: with a contract, informational rules are left out (`gating`).
    const tierOf = inputs?.tierOf as TierOf | undefined;
    const whole = v as unknown as Conversation;
    const counted =
      gatingOf(whole, tierOf)?.counted.get(whole)?.criteria ?? conv.criteria;
    const verdicts = counted.map((c) => c.verdict);
    const notApplying = (x: string): boolean =>
      x === "not_applicable" || x === "out_of_scope";
    const n =
      outcome === "misses"
        ? verdicts.filter((x) => x === "not_met").length
        : outcome === "applied"
          ? verdicts.filter((x) => !notApplying(x)).length
          : outcome === "outofscope"
            ? verdicts.filter((x) => x === "out_of_scope").length
            : outcome === "na"
              ? verdicts.filter((x) => x === "not_applicable").length
              : undefined;
    return n === undefined ? null : n.toLocaleString();
  }
  // The conversations a count is over: the report's, or, inside a calendar day, that day's.
  const populationRef = (): string => {
    const day = el?.closest(".day[data-day]")?.getAttribute("data-day");
    if (day == null) return "model:/conversations";
    const days =
      (inputs?.model as { days?: { date: string }[] } | undefined)?.days ?? [];
    return `model:/days/${days.findIndex((d) => d.date === day)}/conversations`;
  };
  if (how === "heldconversations") {
    // The conversations marked held, counted on their cards.
    let top: Element | null | undefined = el;
    while (top?.parentElement != null) top = top.parentElement;
    return top === null || top === undefined
      ? null
      : top.querySelectorAll(".pill.held").length.toLocaleString();
  }
  const convStatus = /^convstatus:(.+)$/u.exec(how)?.[1];
  if (convStatus !== undefined) {
    // outcome-report-view.ts conversationStatus over the conversations (a page without a contract has no gating).
    if (!Array.isArray(v) || refs[0] !== populationRef()) return null;
    const kinds = convStatus.split("+");
    // A page with a contract reads each conversation with its rules' tiers (`gating`).
    const tiered =
      inputs?.tierOf === undefined
        ? undefined
        : gating(v as Conversation[], inputs.tierOf);
    return v
      .filter((c) =>
        kinds.includes(conversationStatus(c as Conversation, tiered)),
      )
      .length.toLocaleString();
  }
  const reason = /^missedreason(label)?:(.+)$/u.exec(how);
  if (reason !== null) {
    // outcome-report-view.ts groupMissedReasons over the missed conversations, with the page's own words; the
    // reason is the one of the row or heading the figure sits in.
    const own =
      el?.closest("[data-reason-key]")?.getAttribute("data-reason-key") ??
      el?.closest("[data-reason-for]")?.getAttribute("data-reason-for");
    if (
      !Array.isArray(v) ||
      refs[0] !== "model:/conversations" ||
      own !== reason[2]
    )
      return null;
    const model = inputs?.model as { terms: unknown } | undefined;
    const missed = (v as Conversation[]).filter(
      (c) => conversationStatus(c, undefined) === "missed",
    );
    const group = groupMissedReasons(
      missed,
      model?.terms as never,
      inputs?.words,
    ).find((g) => g.key === reason[2]);
    if (group === undefined) return null;
    return reason[1] === undefined
      ? group.conversations.length.toLocaleString()
      : group.label;
  }
  const criteriaCount = /^criteriacount:(met|missed|undecided|oos)$/u.exec(how);
  if (criteriaCount !== null) {
    // outcome-report-view.ts renderConversation (#2416 G): the conversation's own rule results of one kind.
    const kinds: Record<string, readonly string[]> = {
      met: ["met"],
      missed: ["not_met"],
      undecided: ["not_evaluable", "no_claim"],
      oos: ["out_of_scope"],
    };
    return Array.isArray(v) && refs[0]?.endsWith("/criteria") === true
      ? (v as { verdict?: string }[])
          .filter((c) => kinds[criteriaCount[1]!]!.includes(c.verdict ?? ""))
          .length.toLocaleString()
      : null;
  }
  if (how === "rulecount")
    return Array.isArray(v)
      ? v
          .reduce(
            (n: number, c) =>
              n + ((c as { criteria?: unknown[] }).criteria?.length ?? 0),
            0,
          )
          .toLocaleString()
      : null;
  if (how === "gapday") {
    // outcome-report-view.ts renderCalendar: the days strictly between two
    // of the report's consecutive days that no day, and no not-yet-in-force
    // conversation, holds, in order. Recomputed here as a list and compared
    // with the element's own place among the drawn empty days.
    const days = Array.isArray(v)
      ? v.map((d) => (d as { date?: string }).date ?? "")
      : [];
    const later = new Set(
      (Array.isArray(values[1]) ? values[1] : []).map(
        (c) => (c as { dated?: { date?: string } }).dated?.date,
      ),
    );
    const want: string[] = [];
    const isDate = (d: string): boolean =>
      /^\d{4}-\d{2}-\d{2}$/u.test(d) &&
      new Date(`${d}T00:00:00Z`).toISOString().slice(0, 10) === d;
    let previous: string | undefined;
    for (const d of days) {
      if (!isDate(d)) continue;
      if (previous !== undefined) {
        const at = new Date(`${previous}T00:00:00Z`);
        for (
          at.setUTCDate(at.getUTCDate() + 1);
          ;
          at.setUTCDate(at.getUTCDate() + 1)
        ) {
          const day = at.toISOString().slice(0, 10);
          if (day >= d) break;
          if (!later.has(day)) want.push(day);
        }
      }
      previous = d;
    }
    const list = el?.closest(".cal");
    const drawn = list
      ? [...list.querySelectorAll('[data-no-cases="true"] .dn')]
      : [];
    const index = drawn.findIndex((d) => el !== undefined && d.contains(el));
    return index < 0 ? null : (want[index] ?? null);
  }
  if (how === "sealedday")
    // outcome-report-view.ts sealedDateOf (#834): the UTC date of the Result's own seal time.
    return typeof v === "string" ? (utcDateOf(v) ?? null) : null;
  const pairReason = /^pairs:(.+)$/u.exec(how)?.[1];
  if (pairReason !== undefined)
    // compliance-view.ts renderJudgeChecked (#969 R3-3): the drawn pairs not compared for this one reason.
    return Array.isArray(v)
      ? (v as { uncompared?: string }[])
          .filter((p) => p.uncompared === pairReason)
          .length.toLocaleString()
      : null;
  if (how === "firstyear") {
    // The year of the first day of the report's days (outcome-report-view.ts reportTitle).
    const date = Array.isArray(v)
      ? (v[0] as { date?: string } | undefined)?.date
      : undefined;
    return date === undefined ? null : (/^(\d{4})-/u.exec(date)?.[1] ?? null);
  }
  if (how === "verdictprob") {
    // outcome-report-view.ts verdictProbability: the judge's probability of the verdict its claim drew.
    const cr = v as {
      probabilities?: Record<string, number>;
      claim?: { verdict?: string };
      verdict?: string;
    };
    if (!isObj(v)) return null;
    const p = cr.probabilities?.[cr.claim?.verdict ?? cr.verdict ?? ""];
    return p === undefined ? null : p.toFixed(2);
  }
  const ruleCount = /^rule(count|uncited):([^:]+):(.+)$/u.exec(how);
  if (ruleCount !== null) {
    const [, kind, column, ref] = ruleCount;
    // The rule of the row the figure sits in, over the report's conversations, in the column's own cell.
    const cell = el?.closest("td[data-column]")?.getAttribute("data-column");
    if (
      ref !== el?.closest("tr[data-rule]")?.getAttribute("data-rule") ||
      refs[0] !== "model:/conversations" ||
      (cell == null ? column !== "na" : cell !== column)
    )
      return null;
    const picks: Record<string, (x: string) => boolean> = {
      not_met: (x) => x === "not_met",
      met: (x) => x === "met",
      undecided: (x) => x === "not_evaluable" || x === "no_claim",
      unverified: (x) => x === "failed" || x === "unsupported",
      out_of_scope: (x) => x === "out_of_scope",
      na: (x) => x === "not_applicable",
    };
    const pick = picks[column ?? ""];
    if (pick === undefined || !Array.isArray(v)) return null;
    // `ruleuncited`: of those conversations, the ones whose criterion drew no claim (nothing to cite).
    return v
      .filter((c) =>
        (
          c as {
            criteria: {
              checkId: string;
              criterionId: string;
              verdict: string;
              claim?: unknown;
            }[];
          }
        ).criteria.some(
          (cr) =>
            `${cr.checkId}.${cr.criterionId}` === ref &&
            pick(cr.verdict) &&
            (kind === "count" || cr.claim === undefined),
        ),
      )
      .length.toLocaleString();
  }
  if (how === "casetask" || how === "casetrial") {
    // report-levels.ts caseParts: `…:task-<n>:trial-<m>` of the session part of an id (before "::").
    if (typeof v !== "string") return null;
    const sep = v.indexOf("::");
    const parts = (sep > 0 ? v.slice(0, sep) : v).split(":");
    const at = parts.findIndex((p) => /^task-[0-9]+$/u.test(p));
    if (at === -1) return null;
    return how === "casetask"
      ? parts[at]!.slice("task-".length)
      : (/^trial-([0-9]+)$/u.exec(parts[at + 1] ?? "")?.[1] ?? null);
  }
  if (how === "judgeconfidence") {
    if (typeof v !== "string") return null;
    const c = parseJudgeProbabilities(v).confidence;
    return c === undefined ? null : c.toFixed(2);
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
    case "shortlabel":
      // compliance-view.ts shortLabel.
      return typeof v === "string" ? v.split(SHORT_LABEL_CUT)[0]!.trim() : null;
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
    case "evidence-records": {
      // report-levels.ts evidenceAction: the records a Show-evidence toggle lists, each cited digest once.
      const read = ids.map(library);
      if (read.some((c) => c === undefined)) return null;
      return recordLists(
        read as ResultClaim[],
        inputs,
      ).counted.toLocaleString();
    }
    case "later-calibration": {
      // compliance-view.ts laterCalibrationClaims: the Result's calibration claims that apply from a later date.
      const want = all
        .filter((c) => c.later && c.type === "calibration")
        .map((c) => c.id);
      return sameSet(want) ? want.length.toLocaleString() : null;
    }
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
    case "casecards":
      return String(
        // A case-set page folds the list behind its own heading (#2416 H): the cards are the fold's children, its summary the heading.
        [...(el?.closest("[data-view-conversations]")?.children ?? [])]
          .flatMap((c) =>
            c.classList.contains("cv-convs-fold") ? [...c.children] : [c],
          )
          .filter((c) => c.tagName !== "H3" && c.tagName !== "SUMMARY").length,
      );
    case "len":
      return Array.isArray(v) ? v.length.toLocaleString() : null;
    case "disclosed":
    case "headeronly": {
      // report-marks.ts recordSplit: the bundle's records shown (a disclosed or inline header) and sealed (capsule-viewer#906).
      const disclosures = values[1];
      if (!Array.isArray(v) || !isObj(disclosures)) return null;
      const shown = v.filter(
        (r) =>
          isObj(r) &&
          (isObj(r["evidence_record_header"]) ||
            (typeof r["capsule_id"] === "string" &&
              isObj(disclosures[r["capsule_id"]]) &&
              (Object.hasOwn(
                disclosures[r["capsule_id"]] as object,
                "agent_input",
              ) ||
                Object.hasOwn(
                  disclosures[r["capsule_id"]] as object,
                  "agent_output",
                )))),
      ).length;
      return (how === "disclosed" ? shown : v.length - shown).toLocaleString();
    }
    default:
      return undefined;
  }
}

/** The legend's visual classes (report-legend.ts WORD_SOURCES). */
const CLASSES = new Set(["core", "pack", "field", "payload", "producer"]);

/** The conversation a phrase sits in: its card (`data-conversation`) or its proofs (`data-proofs-for`). */
/** The conversation a phrase sits in: its card, its compact row in a list (capsule-viewer#801), or its proofs. */
const ownerConversation = (el: Element): string | null | undefined => {
  const card = el.closest("[data-conversation]");
  if (card !== null) return card.getAttribute("data-conversation");
  const row = el.closest("[data-row-case]");
  if (row !== null) return row.getAttribute("data-row-case");
  return el.closest("[data-proofs-for]")?.getAttribute("data-proofs-for");
};

/** The model's conversation a state is, when it is the conversation the phrase sits in. */
const ownConversation = (
  state: unknown,
  el: Element,
): Conversation | undefined =>
  isObj(state) &&
  Array.isArray(state["criteria"]) &&
  state["conversationId"] === ownerConversation(el)
    ? (state as unknown as Conversation)
    : undefined;

/**
 * The tiers the page under check was given (`reportWhen`): each conversation
 * is read with them, as the page reads it (outcome-report-view.ts `gating`).
 */
const gatingOf = (c: Conversation, tierOf: TierOf | undefined) =>
  tierOf === undefined ? undefined : gating([c], tierOf);

const convStatusIs =
  (...want: string[]) =>
  (tierOf?: TierOf) =>
  (state: unknown, el: Element): boolean => {
    const c = ownConversation(state, el);
    return (
      c !== undefined &&
      want.includes(conversationStatus(c, gatingOf(c, tierOf)))
    );
  };

/** The word key outcome-report-view.ts statusWord picks for a conversation (its words replaced by their keys). */
const statusKey = (c: Conversation, tierOf: TierOf | undefined): string => {
  const g = gatingOf(c, tierOf);
  return statusWord(
    conversationStatus(c, g),
    c,
    { t: (key: string) => key } as unknown as Words,
    g,
  ).word;
};
const statusIsKey =
  (key: string) =>
  (tierOf?: TierOf) =>
  (state: unknown, el: Element): boolean => {
    const c = ownConversation(state, el);
    return c !== undefined && statusKey(c, tierOf) === key;
  };
/** A conversation's rules by the page's own selection: undecided results, gaps and out-of-scope ones. */
const counts = (c: Conversation) => ({
  all: c.criteria.length,
  undecided: c.criteria.filter((x) => x.verdict === "not_evaluable").length,
  gaps: c.criteria.filter((x) => x.verdict === "no_claim").length,
  outOfScope: c.criteria.filter((x) => x.verdict === "out_of_scope").length,
  applied: c.criteria.filter(
    (x) => x.verdict !== "not_applicable" && x.verdict !== "out_of_scope",
  ).length,
});
const convWith =
  (status: string, extra: (n: ReturnType<typeof counts>) => boolean) =>
  (tierOf?: TierOf) =>
  (state: unknown, el: Element): boolean => {
    const c = ownConversation(state, el);
    return (
      c !== undefined &&
      conversationStatus(c, gatingOf(c, tierOf)) === status &&
      // The page counts the rules in the conversation's answer (`gating`), not every rule it holds.
      extra(counts(gatingOf(c, tierOf)?.counted.get(c) ?? c))
    );
  };

/** The phrases the Outcomes page picks by a state: the pack key's rule over what the state its `data-when` names holds, for the element that holds it. */
type BoundRule = (state: unknown, el: Element, ref: string) => boolean;
const bind = (
  rules: Record<string, BoundRule>,
): Record<string, (state: unknown, el?: Element, ref?: string) => boolean> =>
  Object.fromEntries(
    Object.entries(rules).map(([k, f]) => [
      k,
      (state: unknown, el?: Element, ref?: string): boolean =>
        el !== undefined && ref !== undefined && f(state, el, ref),
    ]),
  );
export const reportWhen = (model: unknown, tierOf?: TierOf) => {
  const convStatusIsT = (...w: string[]) => convStatusIs(...w)(tierOf);
  const convWithT = (
    status: string,
    extra: (n: ReturnType<typeof counts>) => boolean,
  ) => convWith(status, extra)(tierOf);
  return bind({
    // A conversation's status word, its "why" and its result sentence follow its own status (and the variant its own
    // rules pick).
    ...Object.fromEntries(
      [
        "lines.status.resolved",
        "lines.status.missed",
        "lines.status.unverified",
        "lines.status.nothing-applied",
        "lines.status.none-counted",
        "lines.status.undecided.judged",
        "lines.status.undecided.unjudged",
        "lines.status.undecided.none",
        "lines.status.undecided.withheld",
        "lines.status.undecided.unavailable",
      ].map((k) => [k, statusIsKey(k)(tierOf)]),
    ),
    "lines.why.missed": convStatusIsT("missed"),
    "lines.why.unverified": convStatusIsT("unverified"),
    "lines.why.undecided": convWithT(
      "undecided",
      (n) => n.undecided + n.gaps > 0,
    ),
    "lines.why.undecided.none": convWithT(
      "undecided",
      (n) => n.undecided + n.gaps === 0,
    ),
    "lines.why.nothing-applied": convStatusIsT("nothing-applied"),
    "lines.why.none-counted": convStatusIsT("none-counted"),
    "lines.why.resolved": convWithT("resolved", (n) => n.outOfScope === 0),
    // The page's plural: the criteria less the out-of-scope ones (not-applicable ones count, as it counts them).
    "lines.why.resolved-out-of-scope.one": convWithT(
      "resolved",
      (n) => n.outOfScope > 0 && n.all - n.outOfScope === 1,
    ),
    "lines.why.resolved-out-of-scope.other": convWithT(
      "resolved",
      (n) => n.outOfScope > 0 && n.all - n.outOfScope !== 1,
    ),
    "lines.sentence.resolved.one": convWithT(
      "resolved",
      (n) => n.applied === 1,
    ),
    "lines.sentence.resolved.other": convWithT(
      "resolved",
      (n) => n.applied !== 1,
    ),
    "lines.sentence.missed": convStatusIsT("missed"),
    "lines.sentence.unverified": convStatusIsT("unverified"),
    "lines.sentence.undecided": convWithT("undecided", (n) => n.undecided > 0),
    "lines.sentence.undecided.gaps": convWithT(
      "undecided",
      (n) => n.undecided === 0 && n.gaps > 0,
    ),
    "lines.sentence.undecided.none": convWithT(
      "undecided",
      (n) => n.undecided === 0 && n.gaps === 0,
    ),
    "lines.sentence.nothing-applied": convStatusIsT("nothing-applied"),
    "lines.sentence.none-counted": convStatusIsT("none-counted"),
    // A criterion's raw verdict word follows that criterion's verdict, in the proofs of its own conversation.
    ...Object.fromEntries(
      [
        "met",
        "not_met",
        "not_evaluable",
        "not_applicable",
        "out_of_scope",
        "failed",
        "unsupported",
        "no_claim",
      ].map((v) => [
        `lines.pf.verdict.${v}`,
        (state: unknown, el: Element, ref: string): boolean => {
          if (!isObj(state) || state["verdict"] !== v) return false;
          // The criterion is the row's own: its rule (data-proof-crit) and the conversation of its proofs.
          const row = el.closest("tr[data-proof-crit]");
          return (
            row !== null &&
            row.getAttribute("data-proof-crit") ===
              `${state["checkId"]}.${state["criterionId"]}` &&
            conversationAtRef(ref, model) === ownerConversation(el)
          );
        },
      ]),
    ),
    // The wording note follows where the model's criterion wording comes from.
    "lines.wording-note.sealed": (state) => {
      const x = wordingSources(state);
      return x !== undefined && x.length > 0 && x.every((s) => s === "sealed");
    },
    "lines.wording-note.unstated": (state) => {
      const x = wordingSources(state);
      return x !== undefined && !x.includes("sealed");
    },
    "lines.wording-note.partly": (state) => {
      const x = wordingSources(state);
      return (
        x !== undefined && x.includes("sealed") && x.some((s) => s !== "sealed")
      );
    },
    // A rule's kind chip follows the tier its claims state, for the rule the chip sits in.
    ...Object.fromEntries(
      ["judged", "recomputed"].map((k) => [
        `lines.rules.kind.${k}`,
        (state: unknown, el: Element, ref: string): boolean =>
          state === k &&
          ref ===
            `model:/criterionTiers/${el.closest("tr[data-rule]")?.getAttribute("data-rule")}`,
      ]),
    ),
  });
};
/** The conversation of the criterion a reference names, in the model of the adapter that holds the rule. */
const conversationAtRef = (ref: string, model: unknown): string | undefined => {
  // The criterion's own conversation: the object two steps up (`…/<conversation>/criteria/<n>`), wherever the
  // model first names it (a day's conversations come before the report's).
  const path = /^model:(.*)\/criteria\/\d+$/u.exec(ref)?.[1];
  const c = path === undefined ? undefined : pointer(model, path);
  return isObj(c) && typeof c["conversationId"] === "string"
    ? c["conversationId"]
    : undefined;
};
const wordingSources = (state: unknown): string[] | undefined =>
  isObj(state)
    ? Object.values(state).map((c) => (isObj(c) ? String(c["source"]) : ""))
    : undefined;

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
  when: reportWhen(inputs?.model, inputs?.tierOf),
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
