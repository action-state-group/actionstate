// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The judge-calibration section under every mode of the contract report
// (capsule-viewer#556, ruling D4): the same reader and the same policy under
// EU AI Act and generic as under Outcomes (outcome-report-view.test.ts holds
// the Outcomes cases, including the recount from ratings). A populated
// summary draws its k of n per clause; one that does not match its schema, or
// two cited by one claim, draw no counts and say why; no rate is drawn.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import type { CalibrationReading } from "@action-state-group/agent-action-capsule";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { renderHumanChecks } from "../src/report-calibration.js";

type Obj = Record<string, unknown>;

const SUMMARY = {
  record_version: "calibration-summary/v1",
  record_id: "cal-summary-1",
  epistemic_type: "derived_metric",
  computed_at: "2026-09-21T00:00:00Z",
  judge_pin: {
    type: "judge-pin",
    digest_alg: "SHA-256",
    digest: "a".repeat(64),
    citation_purpose: "calibrates",
  },
  clauses: [
    {
      clause_ref: "policy_compliance.refund",
      agreement: { k: 7, n: 9 },
      drift: { k: 1, n: 9 },
    },
    {
      clause_ref: "task_resolution.answered",
      agreement: { k: 0, n: 0 },
      drift: { k: 0, n: 0 },
    },
  ],
};

function rebuildBuckets(claims: Obj[]): Obj {
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
    ...(claims.some((c) => c.out_of_scope_allowed === true)
      ? { out_of_scope: [] }
      : {}),
  };
  for (const claim of claims)
    buckets[claim.verdict as string]!.push(claim.id as string);
  return buckets;
}

/** The fixture with one calibration claim citing each given disclosed summary. */
function withCalibration(
  file: string,
  summaries: Obj[],
  optIn = false,
  paired = false,
): Obj {
  const source = JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", file), "utf8"),
  ) as Obj;
  if (optIn)
    source.extensions = {
      ...((source.extensions as Obj | undefined) ?? {}),
      "contract-report/v1": {},
    };
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const aliases = summaries.map((_, i) => `cal-summary-${i + 1}`);
  for (const alias of aliases)
    (source.records as Obj[]).push({ capsule_id: alias });
  const digests = aliases.map((digest) => ({
    digest_alg: "SHA-256",
    digest,
  }));
  const calClaim = {
    id: "cal::summary",
    type: "calibration",
    // The EU page draws a calibration claim of its own contract's
    // `<stem>-calibration@1` (pairedCalibration), as a producer seals it.
    contract_ref: paired
      ? `${String((claims[0] as Obj).contract_ref).replace(/@.*$/u, "")}-calibration@1`
      : (claims[0] as Obj).contract_ref,
    requirement_ref: "human-spot-check",
    tier: "recomputed",
    grade: "self-attested",
    sufficiency: "SATISFIED",
    verdict: "not_met",
    evidence: digests,
    proofs: [],
    presentation: {
      kind: "disclosure",
      status: "SATISFIED",
      evidence: digests,
    },
  };
  const all = [...claims, calClaim];
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: all,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(all),
      },
    },
  };
  aliases.forEach((alias, i) => {
    (source.disclosures as Obj)[alias] = { agent_input: summaries[i] };
  });
  return source;
}

async function section(source: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root.querySelector<HTMLElement>('[data-section="human-checks"]')!;
}

describe.each([
  ["EU AI Act", "compliance-bundle.json", false, true],
  ["generic", "result-root-bundle.json", true, false],
])("the %s report", (_name, file, optIn, paired) => {
  it("draws one row per clause of a calibration summary: k of n as stated, no rate", async () => {
    const cal = await section(withCalibration(file, [SUMMARY], optIn, paired));
    const table = cal.querySelector<HTMLElement>(
      'table[data-calibration="read"]',
    )!;
    expect(table.dataset.clauses).toBe("2");
    const row = table.querySelector<HTMLElement>(
      '[data-clause="policy_compliance.refund"]',
    )!;
    expect(
      [...row.querySelectorAll("td")].map((td) => td.textContent).slice(0, 4),
    ).toEqual(["policy_compliance.refund", "\u2013", "7 of 9", "1 of 9"]);
    // No ratings are cited: nothing is recounted, and the page says so.
    expect(row.dataset.agreementCheck).toBe("not_recomputable");
    expect(table.textContent).not.toContain("%");
  });

  it("a summary that does not match its schema draws no counts and says so", async () => {
    const cal = await section(
      withCalibration(
        file,
        [{ ...SUMMARY, agreement: { k: 3, n: 4 } }],
        optIn,
        paired,
      ),
    );
    expect(cal.querySelector("table")).toBeNull();
    expect(
      cal.querySelector('[data-calibration="not_matching"]')!.textContent,
    ).toContain("does not match its schema");
  });

  it("a claim citing two summaries draws none of them and says so", async () => {
    const cal = await section(
      withCalibration(
        file,
        [SUMMARY, { ...SUMMARY, record_id: "cal-summary-2" }],
        optIn,
        paired,
      ),
    );
    expect(cal.querySelector("table")).toBeNull();
    expect(
      cal.querySelector('[data-calibration="ambiguous"]')!.textContent,
    ).toContain("more than one summary");
  });
});

// capsule-viewer#987: the calendar's Week column already says "Blind check ·
// none sealed" of every week, so a Result with no calibration claim draws no
// section beside it; a cited claim the reader gave no reading is not "none
// sealed", and readings keep their detail whatever the calendar draws.
describe("the section beside the calendar's Week column (#987)", () => {
  const draw = (
    readings: readonly CalibrationReading[],
    cited: number,
    weekColumn: boolean,
  ): HTMLElement | null => {
    const host = document.createElement("div");
    renderHumanChecks(host, readings, DEFAULT_WORDS.lines, cited, weekColumn);
    return host.querySelector<HTMLElement>('[data-section="human-checks"]');
  };
  const ambiguous = {
    state: "ambiguous",
    claim: { id: "cal::summary" },
  } as unknown as CalibrationReading;

  it("no calibration claim: no section beside the Week column, one plain line without it", () => {
    expect(draw([], 0, true)).toBeNull();
    const plain = draw([], 0, false)!;
    expect(plain.textContent).toContain(
      "No blind check sealed in this bundle.",
    );
    expect(plain.textContent).not.toMatch(/human|a person/iu);
  });

  it("a cited claim with no reading says this page cannot read its summary, Week column or not, never 'none sealed'", () => {
    for (const weekColumn of [true, false]) {
      const cal = draw([], 1, weekColumn)!;
      const line = cal.querySelector('[data-calibration="unread"]')!;
      expect(line.textContent).toBe(DEFAULT_WORDS.lines.t("front.cal.unread"));
      expect(line.textContent).toContain("cannot read its summary");
      expect(cal.textContent).not.toContain("No blind check sealed");
    }
  });

  it("a reading keeps its line beside the Week column", () => {
    const cal = draw([ambiguous], 1, true)!;
    expect(
      cal.querySelector('[data-calibration="ambiguous"]')!.textContent,
    ).toContain("more than one summary");
    expect(cal.textContent).not.toMatch(/human|a person/iu);
  });
});
