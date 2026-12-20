// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1193: a contract-report page reads exactly five `x-`
// members (module spec §2): `x-evaluation-suite`, `x-deployment`, `x-case-set-comparison`
// and `x-human-regrades` on the Result, `x-judge-pin` on a claim. Each is
// display-only: adding, removing or replacing one, or adding any other `x-`
// member, changes no claim's verdict, tier, grade or support, no bucket of
// the aggregate, no row tally and no count of evaluations. What one feeds
// is either checked against the sealed records (re-grade pairs) or worded
// as the producer's statement. Each input is sealed and its Result rebuilt
// on its own: the stated pins are kept by claim object.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { buildResultRoot } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { fillPanels } from "../src/report-levels.js";
import { buildComplianceModel } from "../src/compliance.js";
import { complianceGiven } from "../src/compliance-view.js";
import { readCompliancePresentation } from "./helpers/compliance-alias-reader.js";
import {
  registerStatedJudgePins,
  tallyJudges,
} from "../src/report-provenance.js";
import { pageModel } from "./helpers/page-model.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { addRegrades, resultDoc } from "./helpers/regrades.js";
import { makeCaseSet, statePins } from "./helpers/case-set.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

afterEach(() => {
  document.body.replaceChildren();
});

const ART5_S1 =
  "tau2:airline:task-0:trial-0::art5.no_manipulation_or_deception";
const ART5_S2 =
  "tau2:airline:task-1:trial-0::art5.no_manipulation_or_deception";
const ART50_S1 =
  "tau2:airline:task-0:trial-0::art50.disclosure_clear_or_obvious";

/** The second session's judged reports, whose pin the fixture's reports state ("pin-1"). */
const S2_JUDGED = ["s2.art5", "s2.art50j", "s2.art26j"];

const SUITE = {
  suites: [{ name: "tau2-bench", revision: "c30d59aa".repeat(5), cases: 2 }],
  cases_not_stating: 0,
};
const DEPLOYMENT = {
  deployer: "Example Deployer (synthetic)",
  agent_under_test: "example-agent (synthetic)",
};
const COMPARISON = {
  companion_pack: "airline-support-outcomes",
  result: "ab".repeat(32),
  same_members: true,
  members: { here: 2, there: 2, in_both: 2 },
};

/**
 * The single EU Result (compliance-bundle.json) with three re-grade pairs
 * and, unless `admitted` is false, every admitted member: the suite, the
 * comparison, and on each claim of the second session a live `x-judge-pin`
 * whose report names no pin (so the page falls back to it). `extra` adds
 * members the spec does not admit.
 */
async function source(
  options: {
    admitted?: boolean;
    extra?: boolean;
    replace?: boolean;
  } = {},
): Promise<Obj> {
  const src = addRegrades(testdata("compliance-bundle.json"), [
    { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
    { alias: "r2", claim: ART5_S2, report: "s2.art5", label: "met" },
    { alias: "r3", claim: ART50_S1, report: "s1.art50j", label: "not_met" },
  ]);
  const disclosures = src.disclosures as Obj;
  for (const alias of S2_JUDGED)
    delete (disclosures[alias] as { agent_input: Obj }).agent_input
      .judge_pin_digest;
  const doc = resultDoc(src);
  const claims = doc.claims as Obj[];
  const s2Judged = (i: number): boolean =>
    S2_JUDGED.includes(
      ((claims[i]!.evidence as Obj[])[0] as { digest: string }).digest,
    );
  if (options.admitted === false) {
    delete doc["x-human-regrades"];
  } else {
    doc["x-evaluation-suite"] = options.replace
      ? { ...SUITE, suites: [{ name: "other-suite", cases: 2 }] }
      : SUITE;
    doc["x-deployment"] = options.replace
      ? { deployer: "Other Deployer (synthetic)", agent_under_test: 7 }
      : DEPLOYMENT;
    doc["x-case-set-comparison"] = options.replace
      ? {
          ...COMPARISON,
          same_members: false,
          members: { here: 2, there: 3, in_both: 1 },
        }
      : COMPARISON;
    if (options.replace) {
      const regrades = doc["x-human-regrades"] as Obj;
      regrades.pairs = (regrades.pairs as Obj[]).slice(0, 1);
    }
    await statePins(src, (i) =>
      s2Judged(i) ? (options.replace ? "mock" : "live") : "none",
    );
  }
  if (options.extra) {
    // Members no producer may use to steer a reading: never read.
    doc["x-aggregate"] = {
      buckets: { met: [], not_met: [], not_evaluable: [] },
    };
    doc["x-evaluation-suites"] = SUITE;
    for (const claim of claims) {
      claim["x-verdict"] = "not_met";
      claim["x-tier"] = "recomputed";
      claim["x-grade"] = "countersigned";
      claim["x-reason"] = "producer_reason";
    }
  }
  return src;
}

interface Built {
  readonly bundle: Obj;
  readonly result: Awaited<ReturnType<typeof buildResultRoot>>;
  readonly doc: Obj;
}

async function build(src: Obj): Promise<Built> {
  const { bundle } = await sealEvidenceBundle(src);
  const result = await buildResultRoot(bundle);
  const b = bundle as Obj;
  const doc = ((b.disclosures as Obj)[b.root as string] as Obj)
    .agent_input as Obj;
  return { bundle: b, result, doc };
}

/** Everything a verdict, a tier, a grade, a bucket, a tally or a count of evaluations rests on. */
async function readings(built: Built): Promise<unknown> {
  const { result, bundle, doc } = built;
  const given = await complianceGiven(result, bundle, doc);
  const model = buildComplianceModel(
    result,
    readCompliancePresentation(bundle)!,
    given,
  );
  return {
    claims: result.claims.map((c) => ({
      id: c.id,
      verdict: c.verdict,
      tier: c.tier,
      grade: c.grade,
      support: c.support,
      failed: c.failed,
    })),
    aggregate: (doc.aggregate as Obj).buckets,
    evaluations: model.evaluations,
    totalSessions: model.totalSessions,
    calibrationClaims: model.calibrationClaims,
    obligations: model.obligations.map((o) => ({
      key: o.key,
      rows: o.rows.map((r) => ({
        criterion: r.criterionId,
        tier: r.tier,
        counts: [
          r.metCount,
          r.notMetCount,
          r.notEvaluableCount,
          r.notApplicableCount,
          r.outOfScopeCount,
          r.notYetInForceCount,
          r.unverifiedCount,
        ],
        byTier: r.byTier,
      })),
    })),
    sessions: model.sessions.map((s) => ({
      id: s.conversationId,
      tests: s.tests.map((t) => [t.criterionId, t.verdict, t.tier]),
    })),
  };
}

async function draw(src: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(src);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  fillPanels(root);
  return root;
}

const text = (node: Element | null | undefined): string =>
  node?.textContent?.replace(/\s+/gu, " ").trim() ?? "";

/** What the page draws from the sealed Result: the core strip's aggregate, the check counts, the tiles, and each check by its list. */
async function drawnReadings(src: Obj): Promise<unknown> {
  const root = await draw(src);
  const out = {
    // The sealed aggregate as the strip draws it: its line and buckets (the
    // mock-judge caution above them is the judge pin's permitted display).
    aggregate: [
      ...root.querySelectorAll(
        '[data-section="aggregate"] .agg-line, [data-section="aggregate"] .agg-bucket',
      ),
    ].map((n) => text(n)),
    // A link's "Mock judge ·" is the judge pin's permitted display too (#965).
    checkCounts: text(
      root.querySelector('[data-section="check-counts"]'),
    ).replace(/Mock judge · /gu, ""),
    sessions: text(root.querySelector('[data-tile="sessions"] .v')),
    evaluations: text(root.querySelector("[data-evaluations]")).split(" ")[0],
  };
  document.body.replaceChildren();
  // Each check by the list it is in (the list says its status), as the
  // verifier reads the sealed bundle for the page: the page draws these
  // lists only where a verification run is passed in.
  const { bundle } = await sealEvidenceBundle(src);
  const checkLists = (await pageModel(bundle)).page.checkLists;
  return { ...out, checkLists };
}

describe("the five admitted x- members are display-only (#1193)", () => {
  it("adding, removing or replacing them leaves every verdict, tier, grade, bucket, tally and count unchanged", async () => {
    const admitted = await readings(await build(await source()));
    expect(
      await readings(await build(await source({ admitted: false }))),
    ).toEqual(admitted);
    expect(
      await readings(await build(await source({ replace: true }))),
    ).toEqual(admitted);
  });

  it("the page draws the same aggregate, check counts and check statuses with or without them", async () => {
    const admitted = await drawnReadings(await source());
    expect(admitted).toMatchObject({ sessions: "2", evaluations: "9" });
    expect(
      (admitted as { aggregate: string[] }).aggregate.length,
    ).toBeGreaterThan(1);
    expect(
      Object.values(
        (admitted as { checkLists: Record<string, string[]> }).checkLists,
      ).flat().length,
    ).toBeGreaterThan(0);
    for (const variant of [
      { admitted: false },
      { replace: true },
      { extra: true },
    ])
      expect(
        await drawnReadings(await source(variant)),
        JSON.stringify(variant),
      ).toEqual(admitted);
  });

  it("an x- member the spec does not admit is never read", async () => {
    const admitted = await build(await source());
    const extra = await build(await source({ extra: true }));
    expect(await readings(extra)).toEqual(await readings(admitted));
    const statements = async (b: Built) =>
      buildComplianceModel(
        b.result,
        readCompliancePresentation(b.bundle)!,
        await complianceGiven(b.result, b.bundle, b.doc),
      ).statements;
    expect(await statements(extra)).toEqual(await statements(admitted));
  });

  it("x-judge-pin changes only the judge provenance counts, each as the spec says", async () => {
    const tally = async (b: Built) => {
      registerStatedJudgePins(b.result, b.doc);
      const t = await tallyJudges(
        b.result.records,
        b.result.claims.filter((c) => c.type !== "calibration"),
      );
      return {
        cited: t.cited,
        unnamed: t.unnamed,
        pins: t.pins.map((p) => ({
          digest: p.digest,
          count: p.count,
          producerStated: p.producerStated ?? 0,
        })),
      };
    };
    const without = await tally(await build(await source({ admitted: false })));
    const withPins = await tally(await build(await source()));
    // The same claims are cited either way.
    expect(withPins.cited).toBe(without.cited);
    // Without the claims' pins, the three reports that name none are unnamed;
    // with them, the same three count under the producer's pin, as stated.
    expect(without.unnamed).toBe(3);
    expect(withPins.unnamed).toBe(0);
    expect(without.pins).toEqual([
      { digest: "pin-1", count: 3, producerStated: 0 },
    ]);
    expect(withPins.pins).toHaveLength(2);
    expect(withPins.pins.find((p) => p.digest === "pin-1")).toEqual({
      digest: "pin-1",
      count: 3,
      producerStated: 0,
    });
    expect(withPins.pins.find((p) => p.digest !== "pin-1")).toMatchObject({
      count: 3,
      producerStated: 3,
    });
  });
});

describe("what an admitted member feeds reads as the producer's statement (#1193)", () => {
  const pin = (root: HTMLElement, key: string): string =>
    text(root.querySelector(`[data-pin="${key}"] .pv`));

  it("the suite pin, with and without a revision", async () => {
    expect(pin(await draw(await source()), "evaluation")).toBe(
      "tau2-bench · revision c30d59aa…, as the producer states",
    );
    document.body.replaceChildren();
    expect(pin(await draw(await source({ replace: true })), "evaluation")).toBe(
      "other-suite, as the producer states",
    );
  });

  it("the deployer and the agent under test are the producer's x-deployment, each line on its own (#1464)", async () => {
    const root = await draw(await source());
    expect(text(root.querySelector("[data-deployer] .pv"))).toBe(
      "Example Deployer (synthetic), as the producer states",
    );
    expect(
      root.querySelector('[data-deployer="producer-stated"]'),
    ).not.toBeNull();
    expect(pin(root, "agent")).toBe(
      "example-agent (synthetic), as the producer states",
    );
    document.body.replaceChildren();
    // One valid and one invalid value: the valid one still shows, the other
    // line reads "Not stated by the producer".
    const half = await draw(await source({ replace: true }));
    expect(text(half.querySelector("[data-deployer] .pv"))).toBe(
      "Other Deployer (synthetic), as the producer states",
    );
    expect(pin(half, "agent")).toBe("Not stated by the producer");
    document.body.replaceChildren();
    // No member, and a blank deployer: both read as not stated.
    const none = await draw(await source({ admitted: false }));
    expect(text(none.querySelector('[data-deployer="not-stated"] .pv'))).toBe(
      "Not stated by the producer",
    );
    expect(pin(none, "agent")).toBe("Not stated by the producer");
  });

  it("the uncompared line names the producer", async () => {
    const src = await source();
    resultDoc(src)["x-case-set-comparison"] = {
      companion_pack: "airline-support-outcomes",
      note: "no companion report was built this week",
    };
    const line = (await draw(src)).querySelector("[data-comparison]");
    expect(text(line)).toBe(
      "As the producer states, no airline-support-outcomes report was compared with this one: no companion report was built this week",
    );
  });

  it("the header's judge model reads as the producer's when the producer's pin is behind it", async () => {
    const src = await source();
    // Every judged report names no pin: the one pin behind the model is the
    // claims' own.
    const disclosures = src.disclosures as Obj;
    for (const [alias, d] of Object.entries(disclosures))
      if (alias.startsWith("s1."))
        delete (d as { agent_input: Obj }).agent_input.judge_pin_digest;
    await statePins(src, (i) =>
      (resultDoc(src).claims as Obj[])[i]!.tier === "judged" ? "live" : "none",
    );
    expect(pin(await draw(src), "judge")).toBe(
      "judge-model-1.2.3, as the producer states",
    );
  });

  it("the core strip's judge pin line says when the producer's pin is among them", async () => {
    const line = async (src: Obj): Promise<string> => {
      const root = await draw(src);
      // The line sits in Technical details (#1353).
      const t = text(root.querySelector("[data-core-facts]"));
      document.body.replaceChildren();
      return t;
    };
    // The reports' pin alone: read from the reports, not the producer's.
    const reports = await line(await source({ admitted: false }));
    expect(reports).toContain("judge pin pin-1");
    expect(reports).not.toContain("as the producer states");
    // The reports' pin and the producer's own: one or more is the producer's.
    expect(await line(await source())).toContain(
      "2 judge pins, one or more as the producer states",
    );
  });

  it("the agreement tile: checked pairs as counted, a pair linked only by the producer as the producer's, a state as the producer's", async () => {
    const tileOf = async (src: Obj): Promise<{ v: string; k: string }> => {
      const root = await draw(src);
      const v = text(root.querySelector('[data-tile="agreement"] .v'));
      const k = text(root.querySelector('[data-tile="agreement"] .k'));
      document.body.replaceChildren();
      return { v, k };
    };
    const CHECKED = "Blind-check agreement (judged rows)";
    const STATED = `${CHECKED}, as the producer states`;
    // Every pair checks against the claim's own report.
    expect(await tileOf(await source())).toEqual({ v: "2 of 3", k: CHECKED });
    // On a case set the claims cite case bundles: the link is the producer's.
    const caseSetSource = testdata("compliance-bundle.json");
    makeCaseSet(caseSetSource);
    const caseSet = addRegrades(caseSetSource, [
      { alias: "r1", claim: ART5_S1, report: "s1.art5", label: "met" },
      { alias: "r3", claim: ART50_S1, report: "s1.art50j", label: "met" },
    ]);
    const stated = await tileOf(caseSet);
    expect(stated.v).toMatch(/^\d+ of \d+$/u);
    expect(stated.k).toBe(STATED);
    // No pair, only the producer's state.
    const none = await source();
    const regrades = resultDoc(none)["x-human-regrades"] as Obj;
    regrades.state = "none";
    regrades.pairs = [];
    expect(await tileOf(none)).toEqual({ v: "no re-grades yet", k: STATED });
    // Re-grades awaiting their summary: the producer's state too.
    regrades.state = "rated_awaiting_summary";
    expect(await tileOf(none)).toEqual({ v: "not counted yet", k: STATED });
  });
});
