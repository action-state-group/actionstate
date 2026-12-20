// SPDX-License-Identifier: Apache-2.0
// The owner page's per-deal result (capsule-viewer#843), every combination: each multiset of up to two rows of the holder's own
// and up to two of the other side's, in every order, against the rule written out here as decision classes (not the module's
// code). The rule: demo `_result` over the holder's own rows, SH 11.3's order, SH 11.3's reading of every row for a deal in
// doubt, and Sherlock2's rulings on their term (not met = for the holder; met lies over their other rows and leaves the deal
// open only while the holder's own term is open).
import { describe, expect, it } from "vitest";
import {
  dealResult,
  type DealRow,
  type DealRuling,
} from "../src/history-deal-result.js";

const STATES: [string, string | undefined, string | undefined][] = [
  ["agreed", "met", undefined],
  ["agreed", "not_met", undefined],
  ["uncontested", "met", undefined],
  ["uncontested", "not_met", undefined],
  ["agreed_so_far", "met", undefined],
  ["agreed_so_far", "not_met", undefined],
  ["waiting", "met", undefined],
  ["waiting", "not_met", undefined],
  ["in_dispute", undefined, undefined],
  ["in_disagreement", undefined, undefined],
  ["not_due", undefined, undefined],
  ["no_statement", undefined, undefined],
  ["not_reached", undefined, undefined],
  ["ruled", "met", undefined],
  ["ruled", "not_met", undefined],
  ["ruled", "met", "made"],
  ["ruled", "met", "due"],
  ["ruled", "met", "not_honoured"],
  ["ruled", "not_met", "made"],
  ["ruled", "not_met", "due"],
  ["ruled", "not_met", "not_honoured"],
];
const row = (holder: boolean, s: (typeof STATES)[number]): DealRow => ({
  holder,
  status: s[0],
  ...(s[1] === undefined ? {} : { value: s[1] }),
  ...(s[2] === undefined ? {} : { remedy: s[2] }),
});
// Every set of 0, 1 or 2 rows (a pair of the same state included), as lists of rows.
const sets = (holder: boolean): DealRow[][] => [
  [],
  ...STATES.map((s) => [row(holder, s)]),
  ...STATES.flatMap((a, i) =>
    STATES.slice(i).map((b) => [row(holder, a), row(holder, b)]),
  ),
];

/** The rule as decision classes. */
function expected(own: DealRow[], theirs: DealRow[]): DealRuling {
  if (own.length === 0) return "not_evaluable";
  const is = (r: DealRow, status: string, value?: string): boolean =>
    r.status === status && (value === undefined || r.value === value);
  const adverse = own.some(
    (r) =>
      is(r, "ruled") && (r.value === "not_met" || r.remedy === "not_honoured"),
  );
  const ownRuled = own.some((r) => is(r, "ruled"));
  const theirRuledNotMet = theirs.some((r) => is(r, "ruled", "not_met"));
  const theirRuledMet = theirs.some((r) => is(r, "ruled", "met"));
  const finalUnmet = own.some(
    (r) => (is(r, "agreed") || is(r, "uncontested")) && r.value === "not_met",
  );
  const softUnmet = own.some((r) => is(r, "agreed_so_far", "not_met"));
  const inDoubt = (r: DealRow): boolean =>
    is(r, "in_dispute") ||
    is(r, "in_disagreement") ||
    is(r, "no_statement") ||
    is(r, "waiting", "not_met");
  const ownDoubt = own.some(inDoubt);
  const theirDoubt = theirs.some(inDoubt) && !theirRuledMet;
  const ownMoving = own.some((r) =>
    [
      "agreed_so_far",
      "in_dispute",
      "in_disagreement",
      "waiting",
      "not_due",
    ].includes(r.status),
  );
  const unspoken = own.some(
    (r) => is(r, "no_statement") || is(r, "not_reached"),
  );
  if (adverse) return "ruled_not_met";
  if (!ownRuled && theirRuledNotMet) return "ruled_for_holder";
  if (finalUnmet) return "not_met";
  if (softUnmet && !(ownDoubt || theirDoubt)) return "not_met";
  if (ownMoving) return "open";
  if (theirDoubt) return "open";
  if (unspoken) return "not_evaluable";
  return "met";
}

describe("dealResult: every combination of up to two rows per side", () => {
  const ownSets = sets(true);
  const theirSets = sets(false);

  it("the result is the rule's, whatever the order of the rows", () => {
    const wrong: string[] = [];
    let n = 0;
    for (const o of ownSets)
      for (const t of theirSets) {
        const want = expected(o, t);
        for (const rows of [
          [...o, ...t],
          [...t, ...o],
          [...[...o].reverse(), ...t],
          [...t, ...[...o].reverse()],
          [...o, ...[...t].reverse()],
        ]) {
          n++;
          const got = dealResult(rows).result;
          if (got !== want)
            wrong.push(`${JSON.stringify(rows)}: ${got}, expected ${want}`);
        }
      }
    expect(n).toBeGreaterThan(100000);
    expect(wrong.slice(0, 10)).toEqual([]);
  });

  it("their ruling and the own-term line flags follow the rule, whatever the order", () => {
    const wrong: string[] = [];
    for (const o of ownSets)
      for (const t of theirSets) {
        const theirMet = t.some(
          (r) => r.status === "ruled" && r.value === "met",
        );
        const result = expected(o, t);
        const forHolder = result === "ruled_for_holder";
        const wantMet = theirMet;
        const ownMoving =
          result === "open" &&
          o.some((r) =>
            [
              "agreed_so_far",
              "in_dispute",
              "in_disagreement",
              "waiting",
              "not_due",
            ].includes(r.status),
          );
        for (const rows of [
          [...o, ...t],
          [...t, ...o],
        ]) {
          const g = dealResult(rows);
          if (g.theirRuledMet !== wantMet)
            wrong.push(
              `${JSON.stringify(rows)}: theirRuledMet ${g.theirRuledMet}, expected ${wantMet}`,
            );
          const wantNotMet =
            !forHolder &&
            t.some((r) => r.status === "ruled" && r.value === "not_met");
          if ((g.theirNotMet !== undefined) !== wantNotMet)
            wrong.push(
              `${JSON.stringify(rows)}: theirNotMet ${JSON.stringify(g.theirNotMet)}, expected ${wantNotMet}`,
            );
          if (g.ownOpen !== ownMoving && o.length > 0)
            wrong.push(
              `${JSON.stringify(rows)}: ownOpen ${g.ownOpen}, expected ${ownMoving}`,
            );
        }
      }
    expect(wrong.slice(0, 10)).toEqual([]);
  });

  it("the main line names the ranked ruling: remedy not honoured, then due, then made, then none; not met before met", () => {
    const rank = (r: DealRow): number =>
      ["not_honoured", "due", "made", ""].indexOf(r.remedy ?? "") * 2 +
      (r.value === "not_met" ? 0 : 1);
    const wrong: string[] = [];
    for (const o of ownSets)
      for (const t of theirSets) {
        const result = expected(o, t);
        // A deal that is met with a ruling of theirs not met beside it says the holder's own ruling as its line.
        const ownRulingLine =
          result === "met" &&
          o.some((r) => r.status === "ruled") &&
          t.some((r) => r.status === "ruled" && r.value === "not_met");
        if (ownRulingLine) {
          const top = Math.min(
            ...o.filter((r) => r.status === "ruled").map(rank),
          );
          for (const rows of [
            [...o, ...t],
            [...t, ...o],
          ]) {
            const m = dealResult(rows).main;
            if (
              m === undefined ||
              !m.holder ||
              !o.some(
                (r) =>
                  r.status === "ruled" &&
                  rank(r) === top &&
                  (r.value === "not_met" ? "not_met" : "met") === m.value &&
                  r.remedy === m.remedy,
              )
            )
              wrong.push(
                `${JSON.stringify(rows)}: main ${JSON.stringify(m)} for a met deal with their ruling not met`,
              );
          }
          continue;
        }
        if (result !== "ruled_not_met" && result !== "ruled_for_holder") {
          for (const rows of [
            [...o, ...t],
            [...t, ...o],
          ])
            if (dealResult(rows).main !== undefined)
              wrong.push(`${JSON.stringify(rows)}: a main line for ${result}`);
          continue;
        }
        const pool =
          result === "ruled_not_met"
            ? o.filter(
                (r) =>
                  r.status === "ruled" &&
                  (r.value === "not_met" || r.remedy === "not_honoured"),
              )
            : t.filter((r) => r.status === "ruled" && r.value === "not_met");
        const top = Math.min(...pool.map(rank));
        for (const rows of [
          [...o, ...t],
          [...t, ...o],
          [...[...o].reverse(), ...t],
        ]) {
          const m = dealResult(rows).main;
          const fits = pool.some(
            (r) =>
              rank(r) === top &&
              m?.holder === r.holder &&
              m.value === (r.value === "not_met" ? "not_met" : "met") &&
              m.remedy === r.remedy,
          );
          if (!fits)
            wrong.push(`${JSON.stringify(rows)}: main ${JSON.stringify(m)}`);
        }
      }
    expect(wrong.slice(0, 10)).toEqual([]);
  });

  it("the cases Codex found are the rule's", () => {
    const r = (rows: DealRow[]): DealRuling => dealResult(rows).result;
    const own = (...s: (typeof STATES)[number][]): DealRow[] =>
      s.map((x) => row(true, x));
    const their = (...s: (typeof STATES)[number][]): DealRow[] =>
      s.map((x) => row(false, x));
    // own ruled met, their term ruled met and another of theirs in dispute: the holder's own result stands
    expect(
      r([
        ...own(["ruled", "met", undefined]),
        ...their(
          ["ruled", "met", undefined],
          ["in_dispute", undefined, undefined],
        ),
      ]),
    ).toBe("met");
    // an adverse ruling with a remedy not honoured on a ruled-met term plus a ruled-not-met with its remedy made
    const m = dealResult([
      ...own(["ruled", "not_met", "made"], ["ruled", "met", "not_honoured"]),
    ]).main;
    expect(m).toEqual({ holder: true, value: "met", remedy: "not_honoured" });
  });
});
