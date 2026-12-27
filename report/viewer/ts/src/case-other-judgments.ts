// SPDX-License-Identifier: BSD-3-Clause
// actionstate#3585: a judgment sealed in a case beside the one a result rests
// on is shown, never counted. A differing one is said beside the result and in
// one line under the counts; an agreeing one on the case only. The words are
// Sherlock's (issuecomment-8102853254): an agreeing judgment is never called
// confirmed, verified or independent.
import type { ResultClaim } from "@action-state-group/agent-action-capsule";
import { otherJudgmentsOf, type OtherJudgment } from "./case-nested.js";

const WORDS: Readonly<Record<string, string>> = {
  met: "Met",
  not_met: "Not met",
  not_evaluable: "Could not decide",
  out_of_scope: "Out of scope",
};

const word = (verdict: string): string => WORDS[verdict] ?? verdict;

/** A verdict inside a sentence. */
const said = (verdict: string): string => word(verdict).toLowerCase();

/** A mock judge keeps its label on every judgment it made. */
function judgeName(model: string): string {
  if (model === "") return "a judge it does not name";
  return /\bmock\b/i.test(model) ? `Mock judge ${model}` : model;
}

/** `, Nov 3, 2025` for a sealed `day:2025-11-03`; nothing where the report states no day. */
export function onDay(period: string): string {
  const day = /^day:(\d{4}-\d{2}-\d{2})$/.exec(period)?.[1];
  if (day === undefined) return "";
  // A day no calendar has (2025-02-30) is not said, rather than moved to another.
  const date = new Date(`${day}T00:00:00Z`);
  if (Number.isNaN(date.getTime()) || !date.toISOString().startsWith(day))
    return "";
  return `, ${new Intl.DateTimeFormat("en-US", {
    timeZone: "UTC",
    month: "short",
    day: "numeric",
    year: "numeric",
  }).format(date)}`;
}

/**
 * Whether another judgment differs from the claim's result. A difference is shown and never holds the case:
 * no count or status reads it (Steven, 2026-12-26, "no hold"; actionstate#3585).
 */
function differs(claim: ResultClaim, other: OtherJudgment): boolean {
  return other.verdict !== claim.verdict;
}

const NUMBERS = ["Two", "Three", "Four", "Five", "Six"];

const listed = (names: readonly string[]): string =>
  `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;

const UNSAID = "The report does not say which one it rests on.";

const COMPUTED =
  "This result was computed from the records, not judged. The count uses the computed result.";

/** The sentences of one claim: those shown beside its result, and those on the opened case only. */
export function otherJudgmentSentences(
  claim: ResultClaim,
  found = otherJudgmentsOf(claim),
): {
  readonly differing: readonly string[];
  readonly agreeing: readonly string[];
} {
  // A claim the page cannot check has no result for a judgment to agree or
  // differ with, and is in no count (#3541).
  if (found === undefined || claim.failed || !claim.recognized)
    return { differing: [], agreeing: [] };
  const { judge, others } = found;
  const each = (o: OtherJudgment): string =>
    `A judgment in these records says ${said(o.verdict)}: ${judgeName(o.judge)}${onDay(o.period)}.`;
  // A result not yet in force is in no count, so no sentence says what a count uses.
  if (claim.later)
    return {
      differing: others.filter((o) => differs(claim, o)).map(each),
      agreeing: others.filter((o) => !differs(claim, o)).map(each),
    };
  // A computed result was decided by no judge, so no sentence names one for it.
  if (claim.tier === "recomputed") {
    const against = others.filter((o) => differs(claim, o)).map(each);
    return {
      differing: against.length === 0 ? [] : [...against, COMPUTED],
      agreeing: others.filter((o) => !differs(claim, o)).map(each),
    };
  }
  if (judge === null) {
    // Judgments are counted, not judges: one judge may have made two.
    if (others.every((o) => !differs(claim, o)))
      return {
        differing: [],
        agreeing: [
          `${NUMBERS[others.length - 2] ?? others.length} judgments in these records give this result: ${listed(others.map((o) => judgeName(o.judge)))}. ${UNSAID}`,
        ],
      };
    return {
      differing: [...others.map(each), UNSAID],
      agreeing: [],
    };
  }
  const differing: string[] = [];
  const agreeing: string[] = [];
  for (const other of others) {
    const by = `${judgeName(other.judge)}${onDay(other.period)}`;
    if (differs(claim, other))
      differing.push(
        `${word(claim.verdict)}, by ${judgeName(judge)}. Another judgment in these records says ${said(other.verdict)}: ${by}. The count uses the first.`,
      );
    else
      agreeing.push(
        `Another judgment in these records gives the same result: ${by}.`,
      );
  }
  return { differing, agreeing };
}

function lines(kind: string, sentences: readonly string[]): HTMLElement[] {
  return sentences.map((sentence) => {
    const line = document.createElement("p");
    line.className = "small";
    line.dataset.otherJudgment = kind;
    line.textContent = sentence;
    return line;
  });
}

/** The lines beside a result: the differing judgments only. */
export function differingJudgmentLines(claim: ResultClaim): HTMLElement[] {
  return lines("differs", otherJudgmentSentences(claim).differing);
}

/** The lines on an opened case: every other judgment of the claim's rule. */
export function caseJudgmentLines(claim: ResultClaim): HTMLElement[] {
  const { differing, agreeing } = otherJudgmentSentences(claim);
  return [...lines("differs", differing), ...lines("agrees", agreeing)];
}

/** A line under the counts, and the results it opens the list of. */
export interface JudgmentCount {
  readonly claims: readonly ResultClaim[];
  readonly line: string;
}

/**
 * The lines under the counts, each only where it has a result: a differing judgment beside a judged result,
 * results that do not say which judgment they rest on, and computed results. The first names the judge a result
 * was counted by, so it holds neither of the other two.
 */
export function differingJudgmentCounts(
  claims: readonly ResultClaim[],
): readonly JudgmentCount[] {
  const held = claims.filter(
    // A result not yet in force is in no count, so in no line under them.
    (claim) =>
      !claim.later && otherJudgmentSentences(claim).differing.length > 0,
  );
  const computed = held.filter((claim) => claim.tier === "recomputed");
  const judged = held.filter((claim) => claim.tier !== "recomputed");
  const said = judged.filter(
    (claim) => otherJudgmentsOf(claim)?.judge !== null,
  );
  const unnamed = judged.filter(
    (claim) => otherJudgmentsOf(claim)?.judge === null,
  );
  // "the judgments differ" is said of judgments that differ from each other; where they all give one other
  // result, the line says that instead.
  const verdicts = (claim: ResultClaim): number =>
    new Set(otherJudgmentsOf(claim)!.others.map((o) => o.verdict)).size;
  const unsaid = unnamed.filter((claim) => verdicts(claim) > 1);
  const against = unnamed.filter((claim) => verdicts(claim) === 1);
  const counted = (
    of: readonly ResultClaim[],
    one: string,
    several: string,
  ): JudgmentCount[] =>
    of.length === 0
      ? []
      : [
          {
            claims: of,
            line: of.length === 1 ? one : `${of.length} ${several}`,
          },
        ];
  return [
    ...counted(
      said,
      "1 result has another judgment in these records that differs. It is counted as the judge this report names decided.",
      "results have another judgment in these records that differs. Each is counted as the judge this report names decided.",
    ),
    ...counted(
      unsaid,
      "1 result does not say which judgment it rests on, and the judgments differ.",
      "results do not say which judgment they rest on, and the judgments differ.",
    ),
    ...counted(
      against,
      "1 result does not say which judgment it rests on, and every judgment in these records gives another result.",
      "results do not say which judgment they rest on, and every judgment in these records gives another result.",
    ),
    ...counted(
      computed,
      "1 computed result has a judgment in these records that differs. It is counted as computed.",
      "computed results have a judgment in these records that differs. Each is counted as computed.",
    ),
  ];
}
