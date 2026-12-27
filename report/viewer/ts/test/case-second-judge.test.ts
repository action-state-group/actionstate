// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3585: a second judge's verdict sealed in a case is read beside
// the result it does not change. The fixture is a case set built by
// test/testdata/second-judge/generate.py (mock judges).
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeAll, describe, expect, it } from "vitest";
import {
  buildResultRoot,
  buildVerifiedBundleContext,
  type ResultClaim,
} from "@action-state-group/agent-action-capsule";
import {
  otherJudgments,
  otherJudgmentsOf,
  reasonAmbiguous,
  withNestedCases,
} from "../src/case-nested.js";
import { resultDocument } from "../src/chart-dataset.js";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";
import {
  caseJudgmentLines,
  differingJudgmentCounts,
  differingJudgmentLines,
  onDay,
  otherJudgmentSentences,
} from "../src/case-other-judgments.js";

type Obj = Record<string, unknown>;
const read = (name: string): unknown =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), `test/testdata/second-judge/${name}`),
      "utf8",
    ),
  );
const sealed = read("judgments.json") as {
  rule: string;
  first: string;
  second: string;
}[];
const SECOND = "second-test-judge";

describe("a second judgment sealed in a case", () => {
  let claims: readonly ResultClaim[];
  beforeAll(async () => {
    const bundle = read("case-set.json") as Obj;
    const context = await buildVerifiedBundleContext(bundle);
    const root = await buildResultRoot(context);
    // As the page does: the Result document states each claim's judge pin.
    const out = await withNestedCases(
      root,
      bundle,
      undefined,
      resultDocument(context, root),
    );
    claims = out.claims;
  });
  const claimOf = (rule: string): ResultClaim => {
    const held = claims.filter(
      (c) => c.requirementRef === rule && otherJudgmentsOf(c) !== undefined,
    );
    expect(held).toHaveLength(1);
    return held[0]!;
  };
  const differing = sealed.filter((s) => s.first !== s.second);
  const agreeing = sealed.filter((s) => s.first === s.second);

  it("has both directions and an agreeing one to read", () => {
    expect(differing.map((s) => s.first).sort()).toEqual(["met", "not_met"]);
    expect(agreeing).toHaveLength(1);
  });

  it("says and counts nothing for a claim the page cannot check", () => {
    for (const s of sealed) {
      const claim = claimOf(s.rule);
      for (const unchecked of [
        { ...claim, failed: true },
        { ...claim, recognized: false },
      ]) {
        expect(caseJudgmentLines(unchecked)).toEqual([]);
        expect(differingJudgmentCounts([unchecked])).toEqual([]);
      }
    }
  });

  it("leaves the result by the judge the report names", () => {
    for (const s of sealed) expect(claimOf(s.rule).verdict).toBe(s.first);
  });

  it("says a differing judgment beside the result, naming both judges", () => {
    for (const s of differing) {
      const [line, ...more] = differingJudgmentLines(claimOf(s.rule));
      expect(more).toHaveLength(0);
      const first = s.first === "met" ? "Met" : "Not met";
      const second = s.second === "met" ? "met" : "not met";
      expect(line!.textContent).toMatch(
        new RegExp(
          `^${first}, by Mock judge .+\\. Another judgment in these records says ${second}: Mock judge ${SECOND}.+, Nov \\d, 2025\\. The count uses the first\\.$`,
        ),
      );
    }
  });

  it("shows an agreeing judgment on the case only, and never as a check", () => {
    const claim = claimOf(agreeing[0]!.rule);
    expect(differingJudgmentLines(claim)).toHaveLength(0);
    const [line] = caseJudgmentLines(claim);
    expect(line!.textContent).toMatch(
      /^Another judgment in these records gives the same result: Mock judge /,
    );
    expect(line!.textContent).not.toMatch(/confirmed|verified|independent/i);
  });

  it("counts only the results with a differing judgment", () => {
    const [found, ...more] = differingJudgmentCounts(claims);
    expect(more).toEqual([]);
    expect(found!.claims).toHaveLength(differing.length);
    expect(found!.line).toBe(
      "2 results have another judgment in these records that differs. Each is counted as the judge this report names decided.",
    );
    const [one] = differingJudgmentCounts([claimOf(differing[0]!.rule)]);
    expect(one!.line).toMatch(/^1 result has another judgment /);
  });

  it("says nothing where a case holds one judgment", () => {
    const lone = claims.filter((c) => otherJudgmentsOf(c) === undefined);
    expect(lone.length).toBeGreaterThan(0);
    for (const c of lone)
      expect(otherJudgmentSentences(c)).toEqual({
        differing: [],
        agreeing: [],
      });
    expect(differingJudgmentCounts(lone)).toEqual([]);
  });

  it("never reads a recomputed report as a second judge, pinned or not", () => {
    const own = [
      "a",
      { verdict: "met", judge_pin: { model_id: "one" } },
    ] as const;
    const code = [
      "b",
      {
        verdict: "not_met",
        judge_pin: { model_id: "two" },
        epistemic_type: "recomputed_determination",
      },
    ] as const;
    expect(otherJudgments([own, code], own, { tier: "judged" }).others).toEqual(
      [],
    );
  });

  it("picks none where the Result states no pin", async () => {
    const bundle = read("case-set.json") as Obj;
    const root = await buildResultRoot(
      await buildVerifiedBundleContext(bundle),
    );
    // No Result document, so no claim states the judge it rests on.
    const unsaid = (await withNestedCases(root, bundle)).claims.filter(
      (c) => otherJudgmentsOf(c) !== undefined,
    );
    const held = (rule: string) =>
      unsaid.find((c) => c.requirementRef === rule)!;
    const of = (rule: string) => otherJudgmentSentences(held(rule));
    // None is picked: no report's evidence is added to either result.
    for (const s of sealed) {
      const before = root.claims.find((c) => c.id === held(s.rule).id)!;
      expect(held(s.rule).evidence).toEqual(before.evidence);
      expect(reasonAmbiguous(held(s.rule))).toBe(true);
    }
    expect(of(agreeing[0]!.rule).agreeing).toEqual([
      expect.stringMatching(
        /^Two judgments in these records give this result: Mock judge .+ and Mock judge .+\. The report does not say which one it rests on\.$/,
      ),
    ]);
    const lines = of(differing[0]!.rule).differing;
    expect(lines).toHaveLength(3);
    expect(lines[2]).toBe("The report does not say which one it rests on.");
    expect(lines.slice(0, 2).join(" ")).not.toContain("The count uses");
    expect(differingJudgmentCounts(unsaid).map((c) => c.line)).toEqual([
      "2 results do not say which judgment they rest on, and the judgments differ.",
    ]);
  });

  it("names no judge for a computed result, and says what the count uses", async () => {
    const bundle = read("case-set.json") as Obj;
    const context = await buildVerifiedBundleContext(bundle);
    const root = await buildResultRoot(context);
    // The same results, stated as computed: the sealed judgments stay judgments.
    const stated = {
      ...root,
      claims: root.claims.map((c) => ({ ...c, tier: "recomputed" as const })),
    };
    const out = await withNestedCases(
      stated,
      bundle,
      undefined,
      resultDocument(context, root),
    );
    const found = out.claims.find(
      (c) =>
        c.requirementRef === differing[0]!.rule &&
        otherJudgmentsOf(c) !== undefined,
    )!;
    const { differing: beside, agreeing: onCase } =
      otherJudgmentSentences(found);
    // Stated as computed, the result still says what the first judge said: both judgments are others.
    expect([...beside, ...onCase]).toHaveLength(3);
    expect(beside.at(-1)).toBe(
      "This result was computed from the records, not judged. The count uses the computed result.",
    );
    for (const line of [...beside.slice(0, -1), ...onCase])
      expect(line).toMatch(/^A judgment in these records says /);
    expect(differingJudgmentCounts(out.claims).map((c) => c.line)).toEqual([
      "2 computed results have a judgment in these records that differs. Each is counted as computed.",
    ]);
  });

  it("says every judgment gives another result where they agree against it", async () => {
    const bundle = read("case-set.json") as Obj;
    const context = await buildVerifiedBundleContext(bundle);
    const root = await buildResultRoot(context);
    // The rule two judges met, its result stated as not met and naming no pin.
    const stated = {
      ...root,
      claims: root.claims.map((c) =>
        c.requirementRef === agreeing[0]!.rule
          ? { ...c, verdict: "not_met" as const }
          : c,
      ),
    };
    const out = await withNestedCases(stated, bundle);
    const found = out.claims.filter(
      (c) =>
        c.requirementRef === agreeing[0]!.rule &&
        otherJudgmentsOf(c) !== undefined,
    );
    expect(found).toHaveLength(1);
    expect(otherJudgmentSentences(found[0]!).differing).toHaveLength(3);
    expect(differingJudgmentCounts(found).map((c) => c.line)).toEqual([
      "1 result does not say which judgment it rests on, and every judgment in these records gives another result.",
    ]);
  });

  it("says no day a calendar does not have", () => {
    expect(onDay("day:2025-11-03")).toBe(", Nov 3, 2025");
    for (const period of ["day:2025-13-01", "day:2025-02-30", "week:45", ""])
      expect(onDay(period)).toBe("");
  });

  it("says nothing of a count for a result not yet in force", async () => {
    const bundle = read("case-set.json") as Obj;
    const context = await buildVerifiedBundleContext(bundle);
    const root = await buildResultRoot(context);
    const later = {
      ...root,
      claims: root.claims.map((c) => ({ ...c, later: true })),
    };
    const out = await withNestedCases(
      later,
      bundle,
      undefined,
      resultDocument(context, root),
    );
    const lines = out.claims.flatMap((c) => {
      const { differing: a, agreeing: b } = otherJudgmentSentences(c);
      return [...a, ...b];
    });
    expect(lines).toHaveLength(3);
    for (const line of lines) expect(line).not.toMatch(/count/i);
    // Not in the {n} of any line under the counts either.
    expect(differingJudgmentCounts(out.claims)).toEqual([]);
  });

  it("names each of more than two judgments", () => {
    const claim = {
      verdict: "met",
      tier: "judged",
      recognized: true,
    } as ResultClaim;
    const { differing: beside, agreeing: onCase } = otherJudgmentSentences(
      claim,
      {
        judge: "one",
        others: [
          { judge: "two", verdict: "not_met", period: "" },
          { judge: "three", verdict: "not_evaluable", period: "" },
          { judge: "four", verdict: "met", period: "" },
        ],
      },
    );
    expect(beside).toHaveLength(2);
    expect(beside[0]).toContain("says not met: two.");
    expect(beside[1]).toContain("says could not decide: three.");
    expect(onCase).toEqual([
      "Another judgment in these records gives the same result: four.",
    ]);
  });

  it("keeps a result with only an agreeing judgment off the line under the counts", () => {
    const claim = claimOf(agreeing[0]!.rule);
    expect(otherJudgmentSentences(claim).agreeing).toHaveLength(1);
    expect(differingJudgmentCounts([claim])).toEqual([]);
  });

  it("lists each of several other judgments", () => {
    const report = (verdict: string, model: string) => ({
      verdict,
      judge_pin: { model_id: model },
      period: "day:2025-11-03",
    });
    const own = ["a", report("met", "one")] as const;
    const found = otherJudgments(
      [
        ["c", report("not_evaluable", "three")],
        own,
        ["b", report("not_met", "two")],
      ],
      own,
      { tier: "judged" },
    );
    expect(found.judge).toBe("one");
    expect(found.others.map((o) => [o.judge, o.verdict])).toEqual([
      ["two", "not_met"],
      ["three", "not_evaluable"],
    ]);
  });
});

/** The page's words with `layout.grouping` naming the Outcomes (`lines`) or EU (`groups`) layout. */
function laidOut(grouping: string) {
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/words@1",
    locale: "en",
    entries: { "layout.grouping": grouping },
  });
  return {
    wording: { pack, sha256: createHash("sha256").update(pack).digest("hex") },
  };
}

/** The drawn page with every toggle opened. */
async function drawn(options = {}): Promise<HTMLElement> {
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(
    read("case-set.json") as Obj,
    root,
    undefined,
    options,
  );
  return root;
}

function openAll(root: HTMLElement): void {
  // Each toggle builds its body when first opened, so open until none is new.
  for (let i = 0; i < 5; i++)
    for (const details of root.querySelectorAll("details")) {
      details.open = true;
      details.dispatchEvent(new Event("toggle"));
    }
}

/** Each layout, its options, and the element only it draws a claim's line in. */
const LAYOUTS = [
  ["generic", {}, "li[data-claim-ref]"],
  ["Outcomes", laidOut("lines"), "table.crit td"],
  ["EU", laidOut("groups"), ".session"],
] as const;

describe.each(LAYOUTS)("the drawn %s page", (_name, options, place) => {
  it("says it under the counts and on the case's claim", async () => {
    const root = await drawn(options);
    // The line under the counts is there with every toggle closed.
    const drill = root.querySelector<HTMLDetailsElement>(
      '[data-drill="other-judgments-0"]',
    )!;
    expect(drill.querySelector("summary")!.textContent).toBe(
      "2 results have another judgment in these records that differs. Each is counted as the judge this report names decided.",
    );
    // A page folded behind a first screen says it under that screen's counts,
    // and the line opens the list; a page with no first screen shows the line.
    const first = root.querySelector<HTMLElement>("[data-first-screen]");
    const closed: string[] = [];
    for (let n = drill.parentElement; n; n = n.parentElement)
      if (n.tagName === "DETAILS" && !(n as HTMLDetailsElement).open)
        closed.push(n.outerHTML.slice(0, 60));
    if (first === null) expect(closed).toEqual([]);
    else {
      const links = first.querySelectorAll<HTMLAnchorElement>(
        "[data-other-judgments] a",
      );
      expect([...links].map((a) => a.textContent)).toEqual([
        drill.querySelector("summary")!.textContent,
      ]);
      const full = root.querySelector<HTMLDetailsElement>(
        '[data-first-fold="full"]',
      )!;
      expect([full.open, drill.open]).toEqual([false, false]);
      // Without script the fragment names the list itself.
      const target = root.querySelector(links[0]!.getAttribute("href")!)!;
      expect(target.parentElement).toBe(drill);
      links[0]!.click();
      expect([full.open, drill.open]).toEqual([true, true]);
    }
    openAll(root);
    // It lists what differs: the one case of this fixture, or its two claims.
    expect(
      drill.querySelectorAll("li, [data-row-case]").length,
    ).toBeGreaterThan(0);
    const shown = (kind: string) =>
      new Set(
        [...root.querySelectorAll(`[data-other-judgment="${kind}"]`)].map(
          (line) => line.textContent,
        ),
      ).size;
    expect([shown("differs"), shown("agrees")]).toEqual([2, 1]);
    const inPlace = [...root.querySelectorAll("[data-other-judgment]")].filter(
      (line) => line.closest(place) !== null,
    );
    expect(inPlace.length).toBeGreaterThanOrEqual(3);
    // Every row that shows a rule's result for a case with a differing judgment says it too.
    const differs = new Set(
      sealed.filter((s) => s.first !== s.second).map((s) => s.rule),
    );
    const rows = [
      ...root.querySelectorAll<HTMLElement>(
        ".vs-row[data-row-case], .vs-row[data-row-claim]",
      ),
    ].filter((row) => {
      const claims = `${row.dataset.rowClaims ?? ""} ${row.dataset.rowClaim ?? ""} ${row.dataset.ruleResult ?? ""}`;
      const rowCase = row.dataset.rowCase ?? row.dataset.rowClaim ?? "";
      return (
        rowCase.includes("task-0") &&
        [...differs].some((r) => claims.includes(r))
      );
    });
    for (const row of rows)
      expect(
        row.querySelector('[data-other-judgment="differs"]'),
        row.outerHTML.slice(0, 400),
      ).not.toBeNull();
    // The generic page's list links each result to its own row.
    if (_name === "generic")
      for (const link of drill.querySelectorAll<HTMLAnchorElement>("li > a")) {
        link.click();
        const id = link.getAttribute("href")!.slice(1);
        expect(root.querySelector(`li[id="${id}"]`)).not.toBeNull();
      }
    // An agreeing judgment is on the case only: never in a row or a count's list.
    for (const line of root.querySelectorAll('[data-other-judgment="agrees"]'))
      expect(
        line.closest(".vs-row, [data-drill^='other-judgments']"),
      ).toBeNull();
    root.remove();
  });
});
