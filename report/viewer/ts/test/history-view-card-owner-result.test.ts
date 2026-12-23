// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The owner's deals page from a card (capsule-viewer#843): every combination the result classifier takes, with the expected
// result written out by hand, not computed. The rule is the demo page's `_result` (evidencebook-skills demo/ard/pages.py)
// over each term row the holder owes, SH 11.3's order for several rows, and Sherlock2's ruling on the other side's term:
// their term ruled not met went the holder's way; ruled met leaves the deal open only while the holder's own term is open,
// and once it is final the deal takes that result. A holder term that is itself ruled ignores a ruling on the other side's.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { JSDOM } from "jsdom";
import { jcs } from "@action-state-group/agent-action-capsule";
import { check } from "./helpers/receipt-anti-hardcode.js";
import { HISTORY_WORDS, historyAdapter } from "./helpers/history-adapter.js";
import {
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(
      join(here, "..", "..", "vectors/history-view/cases.json"),
      "utf8",
    ),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

function withRows(rows: Json[]): Json {
  const input = { ...clone(cases["card-yours"]!), page: "deals" } as Json;
  const m = input["machine"] as {
    text: string;
    verify: { bundle_digest: string };
  };
  const doc = JSON.parse(m.text) as {
    extensions: Record<string, { deals: { deal: string; rows: Json[] }[] }>;
  };
  doc.extensions["x-standard-history/v0"]!.deals.find(
    (x) => x.deal === "deal-302",
  )!.rows = rows;
  m.text = new TextDecoder().decode(jcs(doc));
  m.verify.bundle_digest = sha256Hex(m.text);
  return input;
}
const resultsOf = (input: Json): string[] => {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div)).toBe(true);
  return [...div.querySelectorAll('[data-history="row"]')]
    .map((r) => r.getAttribute("data-result") ?? "")
    .sort();
};
const base = resultsOf(
  withRows([{ owed_by: "holder", status: "agreed", value: "met" }]),
);
/** The result of deal-302: the one row result the page has beyond the base page's, else the base's own (met). */
function resultOf(rows: Json[]): string {
  const got = resultsOf(withRows(rows));
  const rest = [...base];
  const extra: string[] = [];
  for (const g of got) {
    const i = rest.indexOf(g);
    if (i >= 0) rest.splice(i, 1);
    else extra.push(g);
  }
  // The deal's row must still be there: the page has the same rows as the base page, one of them changed or none.
  expect(got.length).toBe(base.length);
  expect(extra.length).toBeLessThanOrEqual(1);
  return extra[0] ?? "met";
}
const marksResolve = (rows: Json[]): string[] => {
  const input = withRows(rows);
  const region = new JSDOM(historyViewHtml(input)).window.document.body;
  return check(region, { input }, HISTORY_WORDS, historyAdapter()).map(
    (p) => `${p.what} @ ${p.at}`,
  );
};

type Own = [status: string, value: string | undefined, remedy?: string];
// [the holder's own row, result alone, with their term ruled met, with their term ruled not met]
const OWN: [Own, string, string, string][] = [
  [["agreed", "met"], "met", "met", "ruled_for_holder"],
  [["agreed", "not_met"], "not_met", "not_met", "ruled_for_holder"],
  [["uncontested", "met"], "met", "met", "ruled_for_holder"],
  [["uncontested", "not_met"], "not_met", "not_met", "ruled_for_holder"],
  [["agreed_so_far", "met"], "open", "open", "ruled_for_holder"],
  [["agreed_so_far", "not_met"], "not_met", "not_met", "ruled_for_holder"],
  [["waiting", undefined], "open", "open", "ruled_for_holder"],
  [["waiting", "met"], "open", "open", "ruled_for_holder"],
  [["waiting", "not_met"], "open", "open", "ruled_for_holder"],
  [["in_dispute", undefined], "open", "open", "ruled_for_holder"],
  [["in_disagreement", undefined], "open", "open", "ruled_for_holder"],
  [["not_due", undefined], "open", "open", "ruled_for_holder"],
  [
    ["no_statement", undefined],
    "not_evaluable",
    "not_evaluable",
    "ruled_for_holder",
  ],
  [
    ["not_reached", undefined],
    "not_evaluable",
    "not_evaluable",
    "ruled_for_holder",
  ],
  // a holder term that is ruled keeps its own result whatever is ruled on the other side
  [["ruled", "met"], "met", "met", "met"],
  [["ruled", "not_met"], "ruled_not_met", "ruled_not_met", "ruled_not_met"],
  [
    ["ruled", "met", "not_honoured"],
    "ruled_not_met",
    "ruled_not_met",
    "ruled_not_met",
  ],
];
const row = (o: Own): Json => ({
  owed_by: "holder",
  status: o[0],
  ...(o[1] === undefined ? {} : { value: o[1] }),
  ...(o[2] === undefined ? {} : { remedy: o[2] }),
});
const theirs = (status: string, value?: string): Json => ({
  owed_by: "counterparty",
  status,
  ...(value === undefined ? {} : { value }),
});

describe("the owner page's result, every combination (#843)", () => {
  it.each(OWN)("the holder's own row %j alone says %s", (o, alone) => {
    expect(resultOf([row(o)])).toBe(alone);
  });

  it.each(OWN)(
    "the holder's own row %j beside their term ruled met: %#",
    (o, _a, met) => {
      expect(resultOf([row(o), theirs("ruled", "met")])).toBe(met);
      expect(resultOf([theirs("ruled", "met"), row(o)])).toBe(met);
    },
  );

  it.each(OWN)(
    "the holder's own row %j beside their term ruled not met: %#",
    (o, _a, _m, notMet) => {
      expect(resultOf([row(o), theirs("ruled", "not_met")])).toBe(notMet);
    },
  );

  it.each(OWN)(
    "their term not ruled and not in doubt changes nothing (%j): %#",
    (o, alone) => {
      for (const t of [
        theirs("agreed", "met"),
        theirs("agreed", "not_met"),
        theirs("not_due"),
        theirs("not_reached"),
        theirs("uncontested", "met"),
      ])
        expect(resultOf([row(o), t])).toBe(alone);
    },
  );

  // SH 11.3 reads every row of the deal: a row of theirs in dispute, in disagreement, with no statement or waiting and not met
  // makes the deal undecided, unless a final unmet row of the holder's own comes first (an adverse ruling on it included).
  it.each(OWN)(
    "their term in doubt (%j): the deal is open unless the holder's own row is final unmet: %#",
    (o, alone) => {
      const final = ["not_met", "ruled_not_met"].includes(alone);
      // an unmet agreed_so_far row counts only while nothing else says the deal is undecided
      const want = final && o[0] !== "agreed_so_far" ? alone : "open";
      for (const t of [
        theirs("in_dispute"),
        theirs("in_disagreement"),
        theirs("no_statement"),
        theirs("waiting", "not_met"),
      ])
        expect(resultOf([row(o), t])).toBe(want);
    },
  );

  it("several rows of the holder's own go in SH 11.3's order: a final unmet row first, then a row still open, then one not judged, else met", () => {
    const r = (...o: Own[]) => resultOf(o.map(row));
    // a final unmet row beats an open one and a met one, whatever the order
    expect(r(["agreed", "met"], ["agreed", "not_met"])).toBe("not_met");
    expect(r(["agreed", "not_met"], ["in_dispute", undefined])).toBe("not_met");
    expect(r(["in_dispute", undefined], ["agreed", "not_met"])).toBe("not_met");
    expect(r(["ruled", "met"], ["agreed", "not_met"])).toBe("not_met");
    expect(r(["ruled", "not_met"], ["agreed", "met"])).toBe("ruled_not_met");
    // an open row beats a met one and one not judged
    expect(r(["agreed", "met"], ["not_due", undefined])).toBe("open");
    expect(r(["no_statement", undefined], ["in_dispute", undefined])).toBe(
      "open",
    );
    expect(r(["agreed_so_far", "not_met"], ["agreed", "met"])).toBe("not_met");
    // SH 11.3: an unmet agreed_so_far row counts only when no row says the deal is undecided
    expect(r(["agreed_so_far", "not_met"], ["in_dispute", undefined])).toBe(
      "open",
    );
    expect(r(["agreed_so_far", "not_met"], ["no_statement", undefined])).toBe(
      "open",
    );
    expect(r(["agreed_so_far", "not_met"], ["waiting", "not_met"])).toBe(
      "open",
    );
    expect(r(["agreed_so_far", "not_met"], ["not_due", undefined])).toBe(
      "not_met",
    );
    // one not judged beats a met one
    expect(r(["agreed", "met"], ["no_statement", undefined])).toBe(
      "not_evaluable",
    );
    expect(r(["not_reached", undefined], ["agreed", "met"])).toBe(
      "not_evaluable",
    );
    expect(r(["agreed", "met"], ["uncontested", "met"])).toBe("met");
    // both of the holder's rows ruled: the other side's ruling is ignored
    expect(
      resultOf([
        row(["ruled", "met"]),
        row(["ruled", "met"]),
        theirs("ruled", "not_met"),
      ]),
    ).toBe("met");
    // two rulings on the other side, in either order, give the same result
    expect(
      resultOf([
        row(["not_due", undefined]),
        theirs("ruled", "met"),
        theirs("ruled", "not_met"),
      ]),
    ).toBe("ruled_for_holder");
    expect(
      resultOf([
        theirs("ruled", "not_met"),
        theirs("ruled", "met"),
        row(["not_due", undefined]),
      ]),
    ).toBe("ruled_for_holder");
  });

  it("a deal whose outcome word is its result's word says it once, not on two lines (#877)", () => {
    const input = { ...clone(cases["card-yours"]!), page: "deals" } as Json;
    const m = input["machine"] as {
      text: string;
      verify: { bundle_digest: string };
    };
    const doc = JSON.parse(m.text) as {
      extensions: Record<string, { deals: Json[] }>;
    };
    for (const d of doc.extensions["x-standard-history/v0"]!.deals) {
      delete d["rows"];
      d["outcome"] = "held";
    }
    m.text = new TextDecoder().decode(jcs(doc));
    m.verify.bundle_digest = sha256Hex(m.text);
    // The card-derived outcome word carries provenance marks, so the page must compare it unmarked.
    const page = new JSDOM(historyViewHtml(input)).window.document;
    const rows = [...page.querySelectorAll('[data-history="row"]')];
    expect(rows.length).toBeGreaterThan(0);
    for (const row of rows) {
      const said = [
        ...row.querySelectorAll(".cvh-deal-what, .cvh-deal-detail"),
      ].map((e) => e.textContent);
      expect(said.length).toBeGreaterThan(0);
      expect(said.length).toBe(new Set(said).size);
    }
  });

  it("a deal with no row of the holder's own cannot be judged", () => {
    expect(resultOf([theirs("agreed", "met")])).toBe("not_evaluable");
    expect(resultOf([theirs("ruled", "met")])).toBe("not_evaluable");
  });

  it("the ruled-met line and the holder's own line are said as the ruling says", () => {
    // The text and own-term line of deal-302's row alone: the row the page has beyond the base page's.
    const rowTexts = (
      input: Json,
    ): { text: string; term?: string; their: string[] }[] => {
      const div = document.createElement("div");
      renderHistoryView(input, div);
      return [...div.querySelectorAll('[data-history="row"]')].map((r) => ({
        text: r.textContent ?? "",
        their: [...r.querySelectorAll("[data-their]")].map(
          (e) => e.textContent ?? "",
        ),
        ...(r.querySelector("[data-term]") === null
          ? {}
          : { term: r.querySelector("[data-term]")!.textContent ?? "" }),
      }));
    };
    const baseRows = rowTexts(
      withRows([{ owed_by: "holder", status: "agreed", value: "met" }]),
    ).map((r) => r.text);
    const text = (
      rows: Json[],
    ): { all: string; term: string | undefined; their: string[] } => {
      const rest = [...baseRows];
      const extra = rowTexts(withRows(rows)).filter((r) => {
        const i = rest.indexOf(r.text);
        if (i >= 0) {
          rest.splice(i, 1);
          return false;
        }
        return true;
      });
      expect(extra).toHaveLength(1);
      return {
        all: extra[0]!.text,
        term: extra[0]!.term,
        their: extra[0]!.their,
      };
    };
    // the holder's own term open: their ruling and, beneath it, the holder's own line
    const open = text([row(["not_due", undefined]), theirs("ruled", "met")]);
    expect(open.all).toContain("Ruled: their side's term met");
    expect(open.term).toBe("Nothing is due yet");
    // the holder's own term final: their ruling, no line beneath
    for (const o of [
      ["agreed", "met"],
      ["agreed", "not_met"],
    ] as Own[]) {
      const f = text([row(o), theirs("ruled", "met")]);
      expect(f.all).toContain("Ruled: their side's term met");
      expect(f.term).toBeUndefined();
    }
    // an adverse ruling on the holder's own term keeps their ruling beside it, and no line of the holder's own beneath
    const adverse = text([row(["ruled", "not_met"]), theirs("ruled", "met")]);
    expect(adverse.all).toContain("Ruled: your side's term not met");
    expect(adverse.all).toContain("Ruled: their side's term met");
    // the same with another term of the holder's still open, in either order
    for (const rows of [
      [
        row(["ruled", "not_met"]),
        row(["not_due", undefined]),
        theirs("ruled", "met"),
      ],
      [
        theirs("ruled", "met"),
        row(["not_due", undefined]),
        row(["ruled", "not_met"]),
      ],
    ]) {
      const t = text(rows);
      expect(t.all).toContain("Ruled: your side's term not met");
      expect(t.all).toContain("Ruled: their side's term met");
      // beside the adverse line, their ruling; not the holder's own open term
      expect(t.their).toEqual(["Ruled: their side's term met"]);
      expect(t.term).toBeUndefined();
      expect(t.all).not.toContain("not due yet");
    }
    // the main line is the holder's own adverse ruling whatever the order of the rows
    for (const rows of [
      [row(["ruled", "not_met"]), theirs("ruled", "not_met")],
      [theirs("ruled", "not_met"), row(["ruled", "not_met"])],
    ]) {
      const t = text(rows);
      // the main line is the holder's own; their ruling not met is said beside it, in either order
      expect(t.all).toContain("Ruled: your side's term not met");
      expect(t.their).toEqual(["Ruled: their side's term not met"]);
    }
    // a ruling that held the term met with a remedy not honoured says both, and counts against the holder
    const notHonoured = text([row(["ruled", "met", "not_honoured"])]);
    expect(notHonoured.all).toContain("Ruled: your side's term met");
    expect(notHonoured.all).toContain("remedy not made in time");
    expect(notHonoured.all).not.toContain("Met: every term ended as met");
    expect(
      text([
        row(["ruled", "met", "not_honoured"]),
        row(["not_due", undefined]),
        theirs("ruled", "met"),
      ]).all,
    ).toContain("Ruled: their side's term met");
    // a holder term that cannot be judged keeps their ruling too
    expect(
      text([row(["no_statement", undefined]), theirs("ruled", "met")]).all,
    ).toContain("Ruled: their side's term met");
  });

  it("every page of these combinations has marks that resolve against the input", () => {
    for (const [o] of OWN)
      for (const t of [
        [],
        [theirs("ruled", "met")],
        [theirs("ruled", "not_met")],
        [theirs("agreed", "met")],
      ])
        expect(marksResolve([row(o), ...t])).toEqual([]);
  });

  // The rendered page for a sample of the combinations the module test (history-deal-result.test.ts) enumerates in full: every
  // set of up to two rows of the holder's own over the key states, with the other side's rows in eight shapes, each in two
  // positions; the deal's own row is found by its record (`data-deal`), not by its text.
  it("every combination of up to two own rows and the other side's rows: data-result, counts and the lines of the row", () => {
    const KEY: Own[] = [
      ["agreed", "met"],
      ["agreed", "not_met"],
      ["uncontested", "met"],
      ["agreed_so_far", "met"],
      ["agreed_so_far", "not_met"],
      ["waiting", "not_met"],
      ["in_dispute", undefined],
      ["not_due", undefined],
      ["no_statement", undefined],
      ["not_reached", undefined],
      ["ruled", "met"],
      ["ruled", "not_met"],
      ["ruled", "not_met", "made"],
      ["ruled", "not_met", "due"],
      ["ruled", "met", "not_honoured"],
      ["ruled", "not_met", "not_honoured"],
    ];
    const PAIRS: Own[][] = [
      ...KEY.map((o) => [o]),
      ...KEY.flatMap((a, i) => KEY.slice(i + 1).map((b) => [a, b])),
    ];
    const THEIRS: Json[][] = [
      [],
      [theirs("ruled", "met")],
      [theirs("ruled", "not_met")],
      [theirs("in_dispute")],
      [theirs("no_statement")],
      [theirs("ruled", "met"), theirs("in_dispute")],
      [theirs("ruled", "not_met"), theirs("ruled", "met")],
      [theirs("waiting", "not_met")],
    ];
    const WORD: Record<string, string> = {
      met: "met",
      not_met: "not met",
      ruled_not_met: "ruled against you",
      ruled_for_holder: "ruled for you",
      open: "still open",
      not_evaluable: "can't be judged",
    };
    const problems: string[] = [];
    // The rule, as decision classes (history-deal-result.test.ts holds the full table; this is the same rule again).
    const ruling = (own: Own[], ov: Json[]): string => {
      const isR = (o: Own) => o[0] === "ruled";
      const adverse = own.some(
        (o) => isR(o) && (o[1] === "not_met" || o[2] === "not_honoured"),
      );
      const tNotMet = ov.some(
        (r) => r["status"] === "ruled" && r["value"] === "not_met",
      );
      const tMet = ov.some(
        (r) => r["status"] === "ruled" && r["value"] === "met",
      );
      const final = own.some(
        (o) => ["agreed", "uncontested"].includes(o[0]) && o[1] === "not_met",
      );
      const soft = own.some(
        (o) => o[0] === "agreed_so_far" && o[1] === "not_met",
      );
      const dbt = (st: string, v?: unknown) =>
        ["in_dispute", "in_disagreement", "no_statement"].includes(st) ||
        (st === "waiting" && v === "not_met");
      const ownDoubt = own.some((o) => dbt(o[0], o[1]));
      const theirDoubt =
        ov.some((r) => dbt(String(r["status"]), r["value"])) && !tMet;
      const moving = own.some((o) =>
        [
          "agreed_so_far",
          "in_dispute",
          "in_disagreement",
          "waiting",
          "not_due",
        ].includes(o[0]),
      );
      if (adverse) return "ruled_not_met";
      if (!own.some(isR) && tNotMet) return "ruled_for_holder";
      if (final) return "not_met";
      if (soft && !(ownDoubt || theirDoubt)) return "not_met";
      if (moving || theirDoubt) return "open";
      if (own.some((o) => o[0] === "no_statement" || o[0] === "not_reached"))
        return "not_evaluable";
      return "met";
    };
    const render = (input: Json) => {
      const div = document.createElement("div");
      renderHistoryView(input, div);
      return div;
    };
    let n = 0;
    for (const own of PAIRS)
      for (const ov of THEIRS)
        for (const after of [true, false]) {
          const mine = own.map(row);
          const rows = after ? [...mine, ...ov] : [...ov, ...mine];
          const label = `${JSON.stringify(own)} + ${JSON.stringify(ov.map((r) => `${String(r["status"])}/${String(r["value"])}`))}${after ? " after" : " before"}`;
          n++;
          const div = render(withRows(rows));
          const target = div.querySelector('[data-deal="deal-302"]');
          if (target === null) {
            problems.push(`${label}: deal-302 has no row`);
            continue;
          }
          const want = ruling(own, ov);
          const got = target.getAttribute("data-result");
          if (got !== want)
            problems.push(`${label}: data-result ${got}, expected ${want}`);
          // The headline counts each result as the rows say it.
          const headline =
            div.querySelector("[data-headline]")?.textContent ?? "";
          const counts: Record<string, number> = {};
          for (const r of div.querySelectorAll(
            '[data-history="row"][data-result]',
          ))
            counts[r.getAttribute("data-result")!] =
              (counts[r.getAttribute("data-result")!] ?? 0) + 1;
          for (const [k, w] of Object.entries(WORD)) {
            const has = headline.match(
              new RegExp(`(\\d+) ${w.replace("'", "'")}`),
            );
            const c = counts[k] ?? 0;
            if ((has === null ? 0 : Number(has[1])) !== c)
              problems.push(
                `${label}: headline says ${has?.[1] ?? 0} ${w}, rows say ${c}`,
              );
          }
          // The lines of the row.
          const text = target.textContent ?? "";
          const tMet = ov.some(
            (r) => r["status"] === "ruled" && r["value"] === "met",
          );
          const theirLine = "Ruled: their side's term met";
          if (tMet && !text.includes(theirLine))
            problems.push(`${label}: lost ${theirLine}`);
          if (!tMet && text.includes(theirLine))
            problems.push(`${label}: says ${theirLine} with no such ruling`);
          if (
            want === "ruled_for_holder" &&
            !text.includes("Ruled: their side's term not met")
          )
            problems.push(`${label}: no ruled-for-holder line`);
          if (want === "ruled_not_met") {
            const ranked = own
              .filter(
                (o) =>
                  o[0] === "ruled" &&
                  (o[1] === "not_met" || o[2] === "not_honoured"),
              )
              .sort(
                (a, b) =>
                  ["not_honoured", "due", "made", ""].indexOf(a[2] ?? "") * 2 +
                  (a[1] === "not_met" ? 0 : 1) -
                  (["not_honoured", "due", "made", ""].indexOf(b[2] ?? "") * 2 +
                    (b[1] === "not_met" ? 0 : 1)),
              )[0]!;
            const remedy = {
              made: ", remedy made",
              due: ", remedy due",
              not_honoured: ", remedy not made in time",
            }[ranked[2] ?? ""];
            const line = `Ruled: your side's term ${ranked[1] === "not_met" ? "not met" : "met"}${remedy ?? ""}`;
            if (!text.includes(line))
              problems.push(`${label}: main line is not ${line}`);
          }
          // The row's line gives the reason for the result, never a final word the result does not carry (Sherlock2).
          if (want === "open" && text.includes("Not met: your side's term"))
            problems.push(
              `${label}: still open, yet says "Not met: your side's term"`,
            );
          if (
            want === "not_met" &&
            (!text.includes("Not met: your side's term") ||
              text.includes("In dispute before the adjudicator") ||
              text.includes("Still open"))
          )
            problems.push(
              `${label}: not met, but the line is not the deciding term's alone`,
            );
          // A met deal beside their ruling not met says the holder's own ruling, never "every term ended as met".
          if (
            want === "met" &&
            own.some((o) => o[0] === "ruled") &&
            ov.some((r) => r["status"] === "ruled" && r["value"] === "not_met")
          ) {
            if (text.includes("every term ended as met"))
              problems.push(
                `${label}: says every term ended as met beside their ruling not met`,
              );
            if (!text.includes("Ruled: your side's term met"))
              problems.push(
                `${label}: no ruling of the holder's own as the line`,
              );
          }
          const term = target.querySelector("[data-term]")?.textContent;
          const theirs2 = [...target.querySelectorAll("[data-their]")].map(
            (e) => e.textContent ?? "",
          );
          const tNotMetRuled = ov.some(
            (r) => r["status"] === "ruled" && r["value"] === "not_met",
          );
          const ownMoving = own.some((o) =>
            [
              "agreed_so_far",
              "in_dispute",
              "in_disagreement",
              "waiting",
              "not_due",
            ].includes(o[0]),
          );
          // their rulings beside the line: met (when the line is not their ruling itself), then not met (not the main line)
          const wantTheirs = [
            ...(tMet &&
            (want === "ruled_not_met" ||
              want === "ruled_for_holder" ||
              want === "not_met" ||
              (want === "met" &&
                own.some((o) => o[0] === "ruled") &&
                tNotMetRuled))
              ? [theirLine]
              : []),
            ...(tNotMetRuled && want !== "ruled_for_holder"
              ? [
                  "Ruled: their side's term not met" +
                    ({
                      made: ", remedy made",
                      due: ", remedy due",
                      not_honoured: ", remedy not made in time",
                    }[
                      ov
                        .filter(
                          (r) =>
                            r["status"] === "ruled" && r["value"] === "not_met",
                        )
                        .map((r) => r["remedy"] as string | undefined)[0] ?? ""
                    ] ?? ""),
                ]
              : []),
          ];
          if (JSON.stringify(theirs2) !== JSON.stringify(wantTheirs))
            problems.push(
              `${label}: their lines ${JSON.stringify(theirs2)}, expected ${JSON.stringify(wantTheirs)}`,
            );
          const wantOwnTerm = tMet && want === "open" && ownMoving;
          if (wantOwnTerm !== (term !== undefined))
            problems.push(
              `${label}: own-term line ${String(term)}, expected ${wantOwnTerm}`,
            );
          // No order of the rows changes the row: the same card with every row listed in the reverse order reads the same.
          const rev = render(withRows([...rows].reverse())).querySelector(
            '[data-deal="deal-302"]',
          );
          if (
            rev?.textContent !== text ||
            rev?.getAttribute("data-result") !== got
          )
            problems.push(
              `${label}: the row changes with the order of the rows`,
            );
        }
    expect(n).toBeGreaterThan(2000);
    expect(problems.slice(0, 12)).toEqual([]);
  });
});

// #2838: the open row's own line. "waiting" is a term one side has stated; the line does not say which side, so it must
// read true on either side's page (the term the page's holder owes, and the one the other side owes).
describe("the open row's line says how many sides have stated (#2838)", () => {
  const ONE = "One side has made a statement. The other hasn't yet.";
  const NONE = "Waiting for a statement";
  const MANY = "On at least one term, only one side has made a statement.";
  // Other deals of the page have their own lines, so each case counts the lines deal-302 adds over a settled deal-302.
  const count = (rows: Json[], line: string): number => {
    const div = document.createElement("div");
    expect(renderHistoryView(withRows(rows), div)).toBe(true);
    return (div.textContent ?? "").split(line).length - 1;
  };
  const settled = [row(["agreed", "met"])];
  it.each([
    ["the holder owes", (status: string) => row([status, undefined])],
    ["the other side owes", (status: string) => theirs(status)],
  ])("for a term %s", (_, term) => {
    const added = (status: string, line: string): number =>
      count([term(status)], line) - count(settled, line);
    expect(added("waiting", ONE)).toBeGreaterThan(0);
    expect(added("waiting", "Waiting for the other side")).toBe(0);
    expect(added("no_statement", NONE)).toBeGreaterThan(0);
    expect(added("no_statement", ONE)).toBe(0);
  });
  // With more than one term, another may already have both sides' statements (Sherlock).
  it("says at least one term where the deal has more than one", () => {
    const two = [row(["agreed", "met"]), theirs("waiting")];
    expect(count(two, MANY) - count(settled, MANY)).toBeGreaterThan(0);
    expect(count(two, ONE) - count(settled, ONE)).toBe(0);
  });
  // The line is worded from the deal's terms, not from the subset the row's line reads.
  it("counts every term of the deal, a term ruled on the other side included", () => {
    const rows = [row(["waiting", "met"]), theirs("ruled", "met")];
    expect(count(rows, ONE) - count(settled, ONE)).toBe(0);
    expect(count(rows, MANY) - count(settled, MANY)).toBeGreaterThan(0);
  });
});

describe("the deal row's date (#2838)", () => {
  it("says Opened for the card's own opening time, and nothing where the card gives none", () => {
    const meta = (input: Json): string[] => {
      const div = document.createElement("div");
      expect(renderHistoryView(input, div)).toBe(true);
      return [...div.querySelectorAll(".cvh-deal-when")].map(
        (e) => e.textContent ?? "",
      );
    };
    // owner-deals-run gives each row's opening time; card-yours gives none, so its rows show the agreement's time bare.
    const own = meta(clone(cases["owner-deals-run"]!));
    expect(own.some((t) => t.includes("Opened "))).toBe(true);
    const card = meta({ ...clone(cases["card-yours"]!), page: "deals" });
    expect(card.length).toBeGreaterThan(0);
    expect(card.some((t) => t.includes("Opened "))).toBe(false);
  });
});
