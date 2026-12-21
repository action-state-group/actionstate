// SPDX-License-Identifier: Apache-2.0
// The owner's deals page from a signed card (capsule-viewer#843): what one deal's term rows say, as ONE rule over every row of
// both sides. Every test below is a set test over the rows and every line is picked by a fixed ranking, so the answer cannot
// depend on the order the rows come in. The rule is the demo page's `_result` (evidencebook-skills demo/ard/pages.py) read over
// each row the holder owes, SH 11.3's order for several rows and its reading of every row of the deal for a deal in doubt, and
// Sherlock2's rulings on #843: a ruling on their term not met went the holder's way; a ruling on their term met leaves the
// deal open only while the holder's own term is open, and a deal in doubt through their other rows takes the holder's own
// result once their term is ruled met. The table test (test/history-deal-result.test.ts) writes every combination out by hand.

export interface DealRow {
  /** Owed by the holder (the card's `owed_by: "holder"`). */
  readonly holder: boolean;
  readonly status: string;
  readonly value?: string | undefined;
  readonly remedy?: string | undefined;
}

export type DealRuling =
  | "met"
  | "not_met"
  | "ruled_not_met"
  | "ruled_for_holder"
  | "open"
  | "not_evaluable";

export interface DealResultOf {
  readonly result: DealRuling;
  /** A row of theirs is ruled met: the page says so beside whatever else it says (the deal ruled for the holder included). */
  readonly theirRuledMet: boolean;
  /** The result is open because a term of the holder's own is: the page then says that term beneath their ruling. */
  readonly ownOpen: boolean;
  /** A ruling of theirs not met that is not the main line (the holder's own term is ruled too): the page says it beside. */
  readonly theirNotMet: { readonly remedy: string | undefined } | undefined;
  /** The ruling that names the main line of a deal ruled against or for the holder, chosen by rank, not by row order. */
  readonly main:
    | {
        readonly holder: boolean;
        readonly value: "met" | "not_met";
        readonly remedy: string | undefined;
      }
    | undefined;
}

/** A holder row still open to dispute: the deal reads open while one stands (the demo's `_OPEN`). */
export const OPEN_STATUSES: readonly string[] = [
  "agreed_so_far",
  "in_dispute",
  "in_disagreement",
  "waiting",
  "not_due",
];

/** A row that says the deal is undecided (SH 11.3's first undecided test): in dispute, in disagreement, no statement, or
 * waiting and not met. */
const doubts = (r: DealRow): boolean =>
  r.status === "in_disagreement" ||
  r.status === "in_dispute" ||
  r.status === "no_statement" ||
  (r.status === "waiting" && r.value === "not_met");

const REMEDY_RANK = ["not_honoured", "due", "made"];

/** Rank of a ruling row for the main line: a remedy not honoured first, then due, then made, then none; not met before met. */
function rank(r: DealRow): number {
  const m = REMEDY_RANK.indexOf(r.remedy ?? "");
  return (m < 0 ? REMEDY_RANK.length : m) * 2 + (r.value === "not_met" ? 0 : 1);
}

const best = (rows: readonly DealRow[]): DealRow | undefined =>
  [...rows].sort((a, b) => rank(a) - rank(b))[0];

const asMain = (r: DealRow | undefined): DealResultOf["main"] =>
  r === undefined
    ? undefined
    : {
        holder: r.holder,
        value: r.value === "not_met" ? "not_met" : "met",
        remedy: r.remedy,
      };

/** One deal's result from every row of both sides; the rows are the card's term results for the deal. */
export function dealResult(rows: readonly DealRow[]): DealResultOf {
  const own = rows.filter((r) => r.holder);
  const theirs = rows.filter((r) => !r.holder);
  const theirRuled = theirs.filter((r) => r.status === "ruled");
  const theirRuledMet = theirRuled.some((r) => r.value === "met");
  // 1. Nothing of the holder's own to judge; their ruling met is still said.
  if (own.length === 0)
    return {
      result: "not_evaluable",
      theirRuledMet,
      ownOpen: false,
      theirNotMet: (() => {
        const r = best(theirRuled.filter((x) => x.value === "not_met"));
        return r === undefined ? undefined : { remedy: r.remedy };
      })(),
      main: undefined,
    };
  const ownRuled = own.filter((r) => r.status === "ruled");
  const ownOpen = own.some((r) => OPEN_STATUSES.includes(r.status));
  const theirNotMetRow = best(theirRuled.filter((r) => r.value === "not_met"));
  const base = {
    theirRuledMet,
    ownOpen: false,
    // Their ruling not met is said beside the result unless it is the main line (the deal ruled for the holder).
    theirNotMet:
      theirNotMetRow === undefined
        ? undefined
        : { remedy: theirNotMetRow.remedy },
    main: undefined,
  };
  // 2. A ruling on the holder's own term against it (not met, or a remedy not honoured).
  const adverse = ownRuled.filter(
    (r) => r.value === "not_met" || r.remedy === "not_honoured",
  );
  if (adverse.length > 0)
    return {
      ...base,
      result: "ruled_not_met",
      main: asMain(best(adverse)),
    };
  // 3. A ruling on their term not met, the holder's own term not ruled: it went the holder's way.
  const forHolder = theirRuled.filter((r) => r.value === "not_met");
  if (ownRuled.length === 0 && forHolder.length > 0)
    return {
      ...base,
      theirNotMet: undefined,
      result: "ruled_for_holder",
      main: asMain(best(forHolder)),
    };
  // 4. A final unmet row of the holder's own.
  if (
    own.some(
      (r) =>
        (r.status === "agreed" || r.status === "uncontested") &&
        r.value === "not_met",
    )
  )
    return { ...base, result: "not_met" };
  // The deal is in doubt through the holder's own rows, or through theirs unless their term is ruled met (that ruling lies
  // over their other rows: the holder's own result stands).
  const doubt = own.some(doubts) || (theirs.some(doubts) && !theirRuledMet);
  // 5. An unmet row still `agreed_so_far` counts as unmet while nothing puts the deal in doubt.
  if (
    own.some((r) => r.status === "agreed_so_far" && r.value === "not_met") &&
    !doubt
  )
    return { ...base, result: "not_met" };
  // 6. A row of the holder's own still open.
  if (ownOpen) return { ...base, ownOpen: true, result: "open" };
  // 7. In doubt through their rows.
  if (theirs.some(doubts) && !theirRuledMet) return { ...base, result: "open" };
  // 8. A term nobody has spoken to, or that is not reached.
  if (
    own.some((r) => r.status === "no_statement" || r.status === "not_reached")
  )
    return { ...base, result: "not_evaluable" };
  // 9. Every term held. With a ruling of theirs not met beside it, the line is the holder's own ruling (the card's "every term
  // ended as met" would say more than the deal does).
  return {
    ...base,
    result: "met",
    main:
      theirNotMetRow !== undefined && ownRuled.length > 0
        ? asMain(best(ownRuled))
        : undefined,
  };
}

// eb-2505 measurement, not for merge.
