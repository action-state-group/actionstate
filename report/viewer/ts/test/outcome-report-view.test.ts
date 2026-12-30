// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { renderEvidenceGraph as renderRaw } from "../src/browser.js";
import {
  caseHoldsTranscript,
  caseRecordText,
  conversationStatus,
  groupMissedReasons,
  statusWord,
  transcriptRows,
} from "../src/outcome-report-view.js";
import { recordAddress } from "../src/report-levels.js";
import {
  eachUnitIsACase,
  fillCoreCounts,
  renderCoreCounts,
} from "../src/core-strip.js";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { ladderWords } from "./helpers/ladder-pack.js";
import {
  MIXED_SUMMARY,
  calibrationBundle,
  ratedPair,
  SUMMARY,
} from "./helpers/calibration-bundle.js";
import { citeCaseBundle } from "./helpers/case-bundle.js";
import { byCaseNumber } from "../src/report-levels.js";
import {
  CASE_SET_MESSAGES,
  sealCaseSetWithTranscript,
} from "./helpers/case-set-transcript.js";

type Obj = Record<string, unknown>;

/** The card's note for an absent transcript when the reports name a case record (#962). */
const ABSENT_NOTE =
  "This report has no transcript for this conversation. Its conversation record is listed under Proofs.";

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

/** Render, then open the report's proofs toggle at the foot (built on first open, like every toggle). */
async function render(bundle: unknown): Promise<HTMLElement> {
  const root = await renderClosed(bundle);
  for (const proofs of root.querySelectorAll<HTMLDetailsElement>(
    '[data-section="report-proofs"] > details',
  )) {
    proofs.open = true;
    proofs.dispatchEvent(new Event("toggle"));
  }
  return root;
}

/** Render with every toggle closed, as a reader first sees the page. */
async function renderClosed(bundle: unknown): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

/** See outcome-report.test.ts's copy: result-root's shape check requires
 * aggregate.buckets to partition every claim exactly once. */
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

// test/testdata/outcome-report-bundle.json is the output of evidencebook-skills'
// judge pipeline (mock judge backend, 50 trial-0 tau2-bench airline tasks,
// nine rubric criteria judged) -- see outcome-report.test.ts's header comment
// and scripts/outcome-report-fixture.mjs. 50 conversations, all nine criteria
// judged, 0 resolved (expected under the mock backend's roughly uniform
// per-criterion verdicts).
async function sealedOutcomeReportBundle(
  mutate?: (source: Obj) => void,
): Promise<{ bundle: Obj; ids: Record<string, string> }> {
  const source = fixture("outcome-report-bundle.json");
  mutate?.(source);
  return sealEvidenceBundle(source);
}

// ---------------------------------------------------------------------------
// (a) the card renders in place of the generic Result page, after the same
// verify-first gate, and the generic report stays the default elsewhere
// ---------------------------------------------------------------------------

it("renders the outcome-report card, not the generic Result page, when outcome-report/v1 opts in", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const page = root.querySelector<HTMLElement>('[data-page="outcome-report"]')!;
  expect(page).not.toBeNull();
  expect(page.classList.contains("oi")).toBe(true);
  expect(root.querySelector('[data-page="result"]')).toBeNull();
  // verification page still runs last, same chrome as every other root family
  // The core's verification section opens L2, the page's last region
  // (presentation contract section 9.1).
  expect(root.lastElementChild!.getAttribute("data-region")).toBe("L2");
  expect(root.querySelector('[data-region="L2-core"]')!.firstElementChild).toBe(
    root.querySelector('[data-page="verification"]')!.closest("[data-checked]"),
  );
});

it("the generic Result page stays the default for a Result-root bundle that does not carry outcome-report/v1", async () => {
  const { bundle } = await sealEvidenceBundle(
    fixture("result-root-bundle.json"),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-page="result"]')).not.toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).toBeNull();
});

it("outcome-report/v1 present but not enabled also falls back to the generic Result page", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    ((source.extensions as Obj)["outcome-report/v1"] as Obj).enabled = false;
  });
  const root = await render(bundle);
  expect(root.querySelector('[data-page="result"]')).not.toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).toBeNull();
});

// ---------------------------------------------------------------------------
// LOOK: the card's own scoped stylesheet, no external reference anywhere
// ---------------------------------------------------------------------------

it("carries its own scoped <style>, every selector prefixed .oi, no external reference anywhere on the page", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const page = root.querySelector<HTMLElement>('[data-page="outcome-report"]')!;
  const style = page.querySelector("style")!;
  expect(style).not.toBeNull();
  expect(style.textContent).toContain(".oi ");
  expect(style.textContent).toContain("table.lines");
  expect(style.textContent).toContain(".cal{");
  // nothing unscoped (a bare "body{" or a bare "h1,h2,h3{" with no .oi
  // prefix) reached the page: the verification page below the card takes
  // this look only through its own explicit .oi.oi-vp class (see the
  // verification-page test below), never by a stylesheet leak
  expect(style.textContent).not.toMatch(/(^|\n)body\{/u);
  expect(style.textContent).not.toMatch(/(^|\n)h1,h2,h3\{/u);
  expect(root.innerHTML).not.toMatch(/https?:\/\//u);
  expect(
    Array.from(root.querySelectorAll("img, script, link, iframe")),
  ).toHaveLength(0);
});

// ---------------------------------------------------------------------------
// meta
// ---------------------------------------------------------------------------

it("renders the header meta: pack id/version, period, conversation count, result capsule", async () => {
  const { bundle, ids } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const meta = root.querySelector<HTMLElement>('[data-section="meta"]')!;
  // pack and version from the claims' contract_ref; the lock date is stated
  // by nothing in the bundle, so the header draws no lock line at all
  expect(meta.textContent).toContain("tau2-airline-outcomes/v1");
  expect(meta.textContent).not.toContain("Terms locked");
  expect(meta.textContent).not.toContain("2026-08-31");
  // No conversation dates itself: the span is the days judged, and the
  // Result's own seal date is said too (#834, u338).
  expect(meta.textContent).toContain("Days judged2026-09-23");
  expect(meta.textContent).toContain("Report sealed2026-09-14 (UTC)");
  expect(meta.textContent).toContain("50");
  // what was checked, in one plain sentence
  expect(
    meta.querySelector<HTMLElement>("[data-what-checked]")!.textContent,
  ).toContain("9 rules in 3 groups");
  // the Result capsule id is a proof, not a headline
  expect(meta.textContent).not.toContain(ids["result"]);
  expect(
    root.querySelector<HTMLElement>("[data-report-ids]")!.textContent,
  ).toContain(ids["result"]);
});

// ---------------------------------------------------------------------------
// report lines
// ---------------------------------------------------------------------------

it("renders report lines with counts recomputed from the claims, and held/added only when a calibration claim cites ratings", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const table = root.querySelector<HTMLElement>('[data-rows="report-lines"]')!;
  const line = (key: string) =>
    table.querySelector<HTMLElement>(`[data-line="${key}"]`)!;
  expect(line("resolved").dataset.count).toBe("0");
  // a conversation the judge could not decide is never counted as missed
  expect(line("missed").dataset.count).toBe("48");
  expect(line("undecided").dataset.count).toBe("2");
  // No re-grade is cited: no held or added line (renderHumanChecks says so).
  expect(table.querySelector('[data-line="held"]')).toBeNull();
  expect(table.querySelector('[data-line="added"]')).toBeNull();
  expect(line("resolved").textContent).toContain("0 of 50");
});

it("opens the report lines with one sentence of the same counts, each with its total and never a share", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const headline = root.querySelector<HTMLElement>('[data-headline="lines"]')!;
  expect(headline.textContent).toBe(
    "0 of 50 conversations met every rule that applied to them. 48 missed at least one. Could not decide: 2 conversations.",
  );
  const { bundle: pctBundle } = await sealedOutcomeReportBundle((source) => {
    ((source.extensions as Obj)["outcome-report/v1"] as Obj).percentages = true;
  });
  const pct = (await render(pctBundle)).querySelector<HTMLElement>(
    '[data-headline="lines"]',
  )!;
  expect(pct.textContent).toBe(headline.textContent);
  // The sentence says what the table's counts say, no other number.
  const line = (key: string) =>
    Number(
      root.querySelector<HTMLElement>(`[data-line="${key}"]`)?.dataset.count ??
        0,
    );
  expect(headline.textContent).toContain(`${line("missed")} missed`);
  expect(headline.textContent).toContain(
    `Could not decide: ${line("undecided")}`,
  );
});

it("ends the sheet with the canvas's footnotes 1-3, the record and conversation counts in the first, and no fourth", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await renderClosed(bundle);
  const notes = [...root.querySelectorAll<HTMLElement>("[data-footnote]")].map(
    (p) => [p.dataset.footnote, p.textContent],
  );
  const records = (bundle as { records: unknown[] }).records.length;
  expect(notes).toEqual([
    [
      "records",
      `¹ Records are the sealed items in this file (${records.toLocaleString()}); a conversation is the report's subject, made of one or more records (50).`,
    ],
    [
      "resolved",
      "² Met means every rule that applied was met, and at least one applied.",
    ],
    [
      "readonly",
      "³ This page is read-only: it records nothing the reader does. A disagreement leaves the page as an evidence request or a dispute.",
    ],
  ]);
});

it("draws no verified stamp of its own and keeps the verify-first tamper note, never an interactive tamper control", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  // Verification is the core banner's alone (presentation contract 6.1).
  expect(root.querySelector(".stamp")).toBeNull();
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const note = root.querySelector<HTMLElement>("[data-tamper-note]")!;
  expect(note.dataset.tamperNote).toBe("verify-first");
  // The depth control (capsule-viewer#1283) and the overview's Copy buttons (actionstate#3307) are the core's only
  // buttons here, and neither is a tamper control.
  expect(
    root.querySelectorAll(
      "button:not([data-depth-control] button, .cv-over-copy)",
    ),
  ).toHaveLength(0);
});

// ---------------------------------------------------------------------------
// day by day
// ---------------------------------------------------------------------------

// The page's own Day by day was retired (capsule-viewer#801): days come only
// from the producer's checked calendar, in the By day / week view.

// ---------------------------------------------------------------------------
// human spot checks
// ---------------------------------------------------------------------------

it("says the bundle carries no re-grade records when it cites none, without naming the schema (capsule-viewer#62) -- the real pipeline's own shape today", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const section = root.querySelector<HTMLElement>(
    '[data-section="human-checks"]',
  )!;
  expect(section.textContent).toContain("No blind check sealed in this file.");
  expect(section.textContent).not.toContain("calibration-summary");
  expect(section.querySelector("table")).toBeNull();
});

it("renders human spot checks: one row per clause of a calibration-summary/v1, agreement and drift as k of n, no weeks", async () => {
  const root = await render(await calibrationBundle(SUMMARY));
  const table = root.querySelector<HTMLElement>(
    '[data-section="human-checks"] table[data-calibration="read"]',
  )!;
  expect(table.dataset.clauses).toBe("2");
  expect(table.querySelector("[data-week]")).toBeNull();
  const row = table.querySelector<HTMLElement>(
    '[data-clause="policy_compliance.refund"]',
  )!;
  expect(row.dataset.k).toBe("7");
  expect(row.dataset.n).toBe("9");
  const cells = [...row.querySelectorAll("td")].map((td) => td.textContent);
  expect(cells.slice(1, 4)).toEqual(["\u2013", "7 of 9", "1 of 9"]);
  // no ratings are cited, so nothing is recounted and the page says so
  expect(row.dataset.agreementCheck).toBe("not_recomputable");
  expect(cells[4]).toBe(
    "not recounted here: the ratings are missing, or not tied to a judged term",
  );
  // every figure is k of n; no rate or percentage is drawn
  expect(table.textContent).not.toContain("%");
});

it("a calibration summary that does not match its schema draws no counts and says so", async () => {
  const root = await render(
    await calibrationBundle({ ...SUMMARY, agreement: { k: 3, n: 4 } }),
  );
  const section = root.querySelector<HTMLElement>(
    '[data-section="human-checks"]',
  )!;
  expect(section.querySelector("table")).toBeNull();
  expect(
    section.querySelector('[data-calibration="not_matching"]')!.textContent,
  ).toContain("does not match its schema");
});

it("a claim citing two summaries draws none of them and says so", async () => {
  const root = await render(
    await calibrationBundle(SUMMARY, () => ({
      "cal-summary-2": { ...SUMMARY, record_id: "cal-summary-2" },
    })),
  );
  const section = root.querySelector<HTMLElement>(
    '[data-section="human-checks"]',
  )!;
  expect(section.querySelector("table")).toBeNull();
  expect(
    section.querySelector('[data-calibration="ambiguous"]')!.textContent,
  ).toContain("more than one summary");
});

// The summary's one clause is a judged requirement (verdict met) whose single
// cited case a cited human rating also names, so the stated agreement can be
// recounted from the ratings.
async function recountRow(stated: {
  k: number;
  n: number;
}): Promise<HTMLElement> {
  const summary = {
    ...SUMMARY,
    clauses: [
      {
        clause_ref: "policy_compliance.recount",
        agreement: stated,
        drift: { k: 0, n: stated.n },
      },
    ],
  };
  const bundle = await calibrationBundle(summary, (source) => {
    const claims = (
      ((source.disclosures as Obj).result as Obj).agent_input as Obj
    ).claims as Obj[];
    const cites = (c: Obj, digest: string) =>
      (c.evidence as Obj[]).some((e) => e.digest === digest);
    const claim = claims.find((c) => {
      const digest = (c.evidence as Obj[])[0]?.digest as string | undefined;
      return (
        c.verdict === "met" &&
        digest !== undefined &&
        claims.filter((o) => cites(o, digest)).length === 1
      );
    })!;
    claim.requirement_ref = "policy_compliance.recount";
    return {
      "human-rating-1": {
        record_version: "human-rating/v1",
        record_id: "human-rating-1",
        epistemic_type: "human_report",
        rated_at: "2026-09-21T00:00:00Z",
        blind: true,
        rater_ref: "rater-1",
        case: {
          type: "agent-action-capsule",
          digest_alg: "SHA-256",
          digest: (claim.evidence as Obj[])[0]!.digest,
          citation_purpose: "rated_case",
        },
        label: "met",
      },
    };
  });
  const root = await render(bundle);
  return root.querySelector<HTMLElement>(
    '[data-clause="policy_compliance.recount"]',
  )!;
}

it("recounts a clause's agreement from the cited ratings: the stated count matches, or is said not to", async () => {
  const matching = await recountRow({ k: 1, n: 1 });
  expect(matching.dataset.agreementCheck).toBe("matches");
  expect(matching.textContent).toContain("matches the stated count");
  const differing = await recountRow({ k: 0, n: 1 });
  expect(differing.dataset.agreementCheck).toBe("mismatch");
  expect(differing.textContent).toContain("does not match the stated count");
});

// A rating may carry `rater` (human-rating/v1, AAC 0.18.0: the rater's stated
// role and qualification) or not. The page must read a report holding both
// kinds: neither is dropped, and both count in the recount.

it("recounts agreement over a mix of ratings with and without `rater`", async () => {
  const bundle = await calibrationBundle(MIXED_SUMMARY, ratedPair("met"));
  const root = await render(bundle);
  const row = root.querySelector<HTMLElement>(
    '[data-clause="policy_compliance.mixed"]',
  )!;
  expect(row.dataset.agreementCheck).toBe("matches");
});

it("a blind check that disagreed with a met result holds that conversation, counted, linked and marked (#1457)", async () => {
  const root = await render(
    await calibrationBundle(MIXED_SUMMARY, ratedPair("not_met")),
  );
  const held = root.querySelector<HTMLElement>(
    '[data-rows="report-lines"] [data-line="held"]',
  )!;
  expect(held.textContent).toMatch(/1 of \d+ conversations/u);
  expect(held.querySelector("details")).not.toBeNull();
  expect(root.querySelectorAll(".pill.held")).toHaveLength(1);
  expect(root.querySelector(".pill.held")!.textContent).toBe(
    "Held for a person to decide",
  );
  const cells = root.querySelectorAll(
    '[data-clause="policy_compliance.mixed"] td',
  );
  expect(cells[1]!.textContent).toBe(
    "rater-human-rating-1, rater-human-rating-2",
  );
});

// ---------------------------------------------------------------------------
// why conversations missed
// ---------------------------------------------------------------------------

it("summarises results rule by rule: per-check pass counts, every rule's counts add up, and a rule opens into exactly the conversations it did not meet", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const rules = root.querySelector<HTMLElement>('[data-section="rules"]')!;
  const group = (id: string) =>
    rules.querySelector<HTMLElement>(`tr.grp[data-check-id="${id}"]`)!;
  expect(group("policy_compliance").dataset.passCount).toBe("4");
  expect(group("task_resolution").dataset.passCount).toBe("2");
  expect(group("grounded_communication").dataset.passCount).toBe("2");
  const rows = rules.querySelectorAll<HTMLElement>("tr[data-rule]");
  expect(rows).toHaveLength(9);
  for (const row of rows) {
    const counts = [...row.querySelectorAll<HTMLElement>("td.n .nv")].map(
      (nv) => Number(nv.textContent),
    );
    // Not met leads; "not applicable" is in the row's expansion.
    const [notMet, , undecided] = counts;
    // the rule's name is the summary of a level-1 disclosure that controls
    // a full-width row right below it; a rule with nothing behind it (no
    // problem, nothing not applicable) has none
    const toggle = row.querySelector<HTMLDetailsElement>("details.rx");
    const next = row.nextElementSibling as HTMLElement | null;
    if (toggle === null) {
      expect(counts[0]! + counts[2]!).toBe(0);
      expect(counts.reduce((a, b) => a + b, 0)).toBe(50);
      expect(next?.dataset.drillFor).not.toBe(row.dataset.rule);
      continue;
    }
    expect(toggle.dataset.level).toBe("1");
    expect(toggle.querySelector("summary")!.textContent).toContain(
      row.querySelector("b")!.textContent,
    );
    const drillRow = next!;
    expect(drillRow.dataset.drillFor).toBe(row.dataset.rule);
    expect(toggle.querySelector("summary")!.getAttribute("aria-controls")).toBe(
      drillRow.id,
    );
    expect(toggle.open).toBe(false);
    row.querySelector<HTMLElement>("td.n")!.click();
    expect(toggle.open).toBe(true);
    const drill = drillRow;
    const na = Number(
      drill.querySelector<HTMLElement>(".rule-na")?.dataset.count ?? "0",
    );
    expect(counts.reduce((a, b) => a + b, 0) + na).toBe(50);
    // a rule's list holds compact rows, never a card: each conversation's
    // one card is in All obligations' conversation list (capsule-viewer#801)
    expect(drill.querySelector("details.conv")).toBeNull();
    if (notMet! + undecided! === 0) {
      expect(drill.querySelector("[data-row-case]")).toBeNull();
      continue;
    }
    const convs = cardsIn(drill);
    expect(convs).toHaveLength(notMet! + undecided!);
    // each row says this rule's own result, so a conversation listed for
    // "could not decide" says so (#976); its pill is the verdict the card's
    // body draws for the rule
    const ruled = [
      ...drill.querySelectorAll<HTMLElement>("[data-row-case]"),
    ].map((r) => (r.dataset.ruleResult === row.dataset.rule ? r : null));
    expect(ruled.every((r) => r !== null)).toBe(true);
    const pills = ruled.map(
      (r) => r!.querySelector<HTMLElement>(".pill[data-pill]")!,
    );
    expect(pills.every((p) => p !== null && p.dataset.pill !== "met")).toBe(
      true,
    );
    // each one really did not meet this rule
    const first = open(convs[0]!);
    expect(
      first.querySelector<HTMLElement>(`tr[data-crit="${row.dataset.rule}"]`)!
        .dataset.critVerdict,
    ).not.toBe("met");
    expect(
      first.querySelector<HTMLElement>(`tr[data-crit="${row.dataset.rule}"]`)!
        .textContent,
    ).toContain(pills[0]!.textContent!);
  }
  // the label is the criterion's readable name, never a raw snake_case id
  expect(
    rules.querySelector(
      'tr[data-rule="policy_compliance.confirmed_before_acting"]',
    )!.textContent,
  ).toContain("Confirmed before acting");
});

it("never shows a raw reason_code: with no sealed label, the miss is named by its failing criterion", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const notMet = claims.find((c) => c.verdict === "not_met")!;
  const digest = (notMet.evidence as Obj[])[0]!.digest as string;
  (source.disclosures as Obj)[digest] = {
    agent_input: {
      ...(((source.disclosures as Obj)[digest] as Obj).agent_input as Obj),
      reason_code: "acted_without_confirmation",
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  for (const conv of root.querySelectorAll<HTMLElement>("details.conv"))
    open(conv);
  const page = root.querySelector<HTMLElement>('[data-page="outcome-report"]')!;
  expect(page.textContent).not.toContain("acted_without_confirmation");
});

// ---------------------------------------------------------------------------
// the terms
// ---------------------------------------------------------------------------

it("renders the terms from the bundle: unstated terms marked, the resolution rule, 3 checks x 3 criteria, tier read from the claims", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  expect(terms.textContent).toContain("what counts as met");
  // nothing in the bundle states an agreement or a lock date: the terms
  // draw neither, rather than a standing "not stated"
  expect(terms.textContent).not.toContain("Agreed with the counterparty");
  expect(terms.textContent).not.toContain("Locked");
  expect(terms.textContent).not.toContain("airline policy");
  expect(terms.textContent).toContain(
    "A conversation resolves only when every criterion judged for it is met or does not apply, and at least one is met.",
  );
  expect(terms.querySelectorAll("[data-check-id]")).toHaveLength(3);
  expect(terms.querySelectorAll("[data-criterion-id]")).toHaveLength(9);
  // every one of rubric v3.2's nine clauses is tier:judged in the real
  // compiled contract this fixture's claims came from -- read from the
  // claims, not from a hard-coded "deterministic" flag in terms data
  const judged = terms.querySelector<HTMLElement>(
    '[data-criterion-id="prices_from_system"]',
  )!;
  expect(judged.dataset.tier).toBe("judged");
  expect(judged.textContent).toContain("(judged)");
  const alsoJudged = terms.querySelector<HTMLElement>(
    '[data-criterion-id="confirmed_before_acting"]',
  )!;
  expect(alsoJudged.dataset.tier).toBe("judged");
});

it("lists only the criteria the claims name: one no claim cites is not drawn as a term", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const kept = (resultDoc.claims as Obj[]).filter(
    (c) =>
      (c.requirement_ref as string) !==
      "grounded_communication.no_invented_policy",
  );
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  expect(
    terms.querySelector('[data-criterion-id="no_invented_policy"]'),
  ).toBeNull();
  expect(terms.querySelectorAll("[data-criterion-id]")).toHaveLength(8);
});

// ---------------------------------------------------------------------------
// what ran
// ---------------------------------------------------------------------------

it("renders what ran: contract and judge pin digest from the cited reports, pinned when every one agrees", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const section = root.querySelector<HTMLElement>('[data-section="what-ran"]')!;
  expect(section.textContent).toContain("tau2-airline-outcomes/v1");
  expect(section.textContent).toContain(
    "d1eb15a561a0eb31fb4bb6be88ce239aa903a77e79985291429065e83c305b96",
  );
  expect(section.textContent).toContain("not stated");
  const ran = section.querySelector<HTMLElement>(".ran")!;
  expect(ran.dataset.pinned).toBe("true");
  expect(section.querySelector("[data-pin-mismatch]")).toBeNull();
});

it("flags what-ran as not pinned, and omits the value, when the cited reports disagree on judge pin digest", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    const resultDoc = ((source.disclosures as Obj).result as Obj)
      .agent_input as Obj;
    const claims = resultDoc.claims as Obj[];
    const firstDigest = (claims[0]!.evidence as Obj[])[0]!.digest as string;
    (source.disclosures as Obj)[firstDigest] = {
      agent_input: {
        ...(((source.disclosures as Obj)[firstDigest] as Obj)
          .agent_input as Obj),
        judge_pin_digest: "a-different-pin",
      },
    };
  });
  const root = await render(bundle);
  const section = root.querySelector<HTMLElement>('[data-section="what-ran"]')!;
  expect(section.querySelector<HTMLElement>(".ran")!.dataset.pinned).toBe(
    "false",
  );
  expect(section.querySelector("[data-pin-mismatch]")).not.toBeNull();
  expect(section.textContent).not.toContain("a-different-pin");
});

it("renders the judge model and prompt/axes digests only when they recompute to the sealed judge pin digest", async () => {
  const components = {
    model_id: "jev-1.13.0",
    prompt_digest: "aa".repeat(32),
    axes_digest: "bb".repeat(32),
    sampling_params: { temperature: 0 },
  };
  const good = await jsonDigest({ ...components, model_version: null });
  const withPin = (digest: string) =>
    sealedOutcomeReportBundle((source) => {
      for (const [key, entry] of Object.entries(source.disclosures as Obj)) {
        if (key === "result") continue;
        const report = (entry as Obj).agent_input as Obj;
        report.judge_pin = components;
        report.judge_pin_digest = digest;
      }
    });

  const shown = await render((await withPin(good)).bundle);
  const section = shown.querySelector<HTMLElement>(
    '[data-section="what-ran"]',
  )!;
  const value = (key: string): string =>
    section.querySelector<HTMLElement>(`[data-ran="${key}"] .v`)!.textContent!;
  expect(
    section.querySelector<HTMLElement>(".ran")!.dataset.pinRecomputes,
  ).toBe("true");
  expect(value("judge-model")).toBe("jev-1.13.0");
  expect(value("judge-prompt-digest")).toBe("aa".repeat(32));
  expect(value("judge-axes-digest")).toBe("bb".repeat(32));
  expect(value("judge-pin-digest")).toContain(good);
  expect(value("judge-pin-digest")).toContain("recomputed");

  const bad = await render((await withPin("cd".repeat(32))).bundle);
  const badSection = bad.querySelector<HTMLElement>(
    '[data-section="what-ran"]',
  )!;
  expect(
    badSection.querySelector<HTMLElement>(".ran")!.dataset.pinRecomputes,
  ).toBe("false");
  expect(badSection.textContent).not.toContain("jev-1.13.0");
  expect(badSection.textContent).not.toContain("aa".repeat(32));
  expect(
    badSection.querySelector("[data-pin-components-mismatch]"),
  ).not.toBeNull();
});

// ---------------------------------------------------------------------------
// icons: inline SVG, never emoji (emoji render as tofu boxes in headless
// Chromium with no colour-emoji font)
// ---------------------------------------------------------------------------

it("draws every icon as inline SVG and puts no emoji or pictographic glyph anywhere on the page", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  // The card spans the three host regions; its icons sit in the terms (L2).
  const regions = [
    ...root.querySelectorAll<HTMLElement>('[data-page="outcome-report"]'),
  ];
  expect(regions.map((r) => r.dataset.level)).toEqual(["L0", "L1", "L2"]);
  const page = regions[0]!;
  const icons = regions.flatMap((r) => [
    ...r.querySelectorAll<SVGElement>("svg[data-icon]"),
  ]);
  // one target for the outcome, then one generic check mark per check: no
  // sealed record says which picture fits a check, so none is chosen
  expect(icons.map((svg) => svg.dataset.icon)).toEqual([
    "target",
    "check",
    "check",
    "check",
  ]);
  for (const svg of icons) expect(svg.querySelector("path")).not.toBeNull();
  expect(root.textContent).not.toMatch(/\p{Extended_Pictographic}/u);
  expect(root.textContent).not.toMatch(/[\u25C6\u25E6]/u);
  const style = page.querySelector("style")!.textContent!;
  expect(style).not.toMatch(/\p{Extended_Pictographic}/u);
  expect(style).not.toMatch(/[\u25C6\u25E6]/u);
});

// ---------------------------------------------------------------------------
// verification details
// ---------------------------------------------------------------------------

it("Technical details gives the bundle digest, checkpoint root and size, and names its own checkpoint kind (not RFC 6962)", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const section = root.querySelector<HTMLElement>("[data-technical-details]")!;
  const checkpoint = bundle.checkpoint as { root: string; mmr_size: number };
  const about =
    section.querySelector<HTMLElement>("[data-about]")!.textContent!;
  expect(about).toContain(checkpoint.root);
  expect(about).toContain(String(checkpoint.mmr_size));
  const note = section.textContent!;
  expect(note).toContain("Merkle Mountain Range");
  // this engine's own checkpoint, explicitly distinguished from the design's
  // RFC 6962 month-root -- never claimed as the same proof
  expect(note).toContain("not a month-level RFC 6962 tree");
});

it("draws the verification banner and the verification page in the card's look -- the card first, then the banner (#605), verification page still last", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const banner = root.querySelector<HTMLElement>('[data-verify="incomplete"]')!;
  // The pill keeps its look on the card (capsule-viewer#60); the page root
  // takes the card's own frame.
  expect(banner.className).toBe("cv-pill");
  expect(root.classList.contains("cv-shell-chrome")).toBe(true);
  const card = root.querySelector('[data-page="outcome-report"]')!;
  // The report's first screen is its result: the strip, the counts and the
  // one line stating it come before the banner (#605); the card after it (#769).
  const statement = root.querySelector('[data-headline="lines"]')!;
  expect(
    statement.compareDocumentPosition(banner) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(
    banner.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  expect(root.lastElementChild!.getAttribute("data-region")).toBe("L2");
  expect(root.querySelector('[data-region="L2-core"]')!.firstElementChild).toBe(
    verification.closest("[data-checked]"),
  );
  expect(verification.classList.contains("oi")).toBe(true);
  expect(verification.classList.contains("oi-vp")).toBe(true);
  const panel = verification.querySelector<HTMLElement>(":scope > .sec")!;
  expect(panel).not.toBeNull();
  // Technical details replaced the old "Verification" heading and its ten checks (#693).
  expect(panel.querySelector("[data-technical-details]")).not.toBeNull();
  expect(panel.querySelectorAll("h2")).toHaveLength(0);
  // the card's stylesheet carries the rules the classes name
  const style = root.querySelector(
    '[data-page="outcome-report"] style',
  )!.textContent!;
  expect(style).toContain(".oi.oi-vp");
});

it("leaves the banner and verification page unstyled for every other root family", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    ((source.extensions as Obj)["outcome-report/v1"] as Obj).enabled = false;
  });
  const root = await render(bundle);
  expect(root.querySelector<HTMLElement>("[data-verify]")!.className).toBe(
    "cv-pill",
  );
  const verification = root.querySelector<HTMLElement>(
    '[data-page="verification"]',
  )!;
  expect(verification.className).toBe("");
  expect(verification.querySelector(":scope > .sec")).toBeNull();
});

// ---------------------------------------------------------------------------
// (c) verify-first gate / tamper demo: tampering hides the whole card
// ---------------------------------------------------------------------------

it("tamper demo: a tampered claim fails verification -- no outcome-report page, no report lines, nothing from the card reaches the DOM", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const disclosures = bundle.disclosures as Record<string, Obj>;
  const resultId = Object.keys(disclosures).find(
    (id) =>
      (disclosures[id]!.agent_input as Obj)?.result_version ===
      "evidence-result-v0",
  )!;
  const tampered = structuredClone(disclosures[resultId]!.agent_input) as Obj;
  const claims = tampered.claims as Obj[];
  const flipped = claims.find(
    (claim) => claim.verdict === "not_met" && claim.type === undefined,
  )!;
  flipped.verdict = "met";
  const buckets = (tampered.aggregate as Obj).buckets as Obj;
  buckets.not_met = (buckets.not_met as string[]).filter(
    (id) => id !== flipped.id,
  );
  buckets.met = [...(buckets.met as string[]), flipped.id as string];

  const root = await render({
    ...bundle,
    disclosures: { ...disclosures, [resultId]: { agent_input: tampered } },
  });
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(
    root.querySelector('[data-refusal="unverified-bundle"]'),
  ).not.toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).toBeNull();
  expect(root.querySelector('[data-rows="report-lines"]')).toBeNull();
  expect(root.querySelectorAll("[data-day]")).toHaveLength(0);
  expect(root.textContent).not.toContain("Outcome statement");
  // The core's verification section opens L2, the page's last region
  // (presentation contract section 9.1).
  expect(root.lastElementChild!.getAttribute("data-region")).toBe("L2");
  expect(root.querySelector('[data-region="L2-core"]')!.firstElementChild).toBe(
    root.querySelector('[data-page="verification"]')!.closest("[data-checked]"),
  );
});

it("tamper demo: tampering the checkpoint itself also hides the card, same as any other bundle", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const checkpoint = bundle.checkpoint as { mmr_size: number };
  const root = await render({
    ...bundle,
    checkpoint: { ...checkpoint, mmr_size: checkpoint.mmr_size + 1 },
  });
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).toBeNull();
});

// ---------------------------------------------------------------------------
// this card never changes the generic Result-page/report/v1/evaluation-summary
// goldens: the emitter's other tests already pin those; this is a belt-and-
// braces check that a non-outcome-report bundle is completely unaffected.
// ---------------------------------------------------------------------------

it("still renders report/v1 and evaluation-summary/v1 root families exactly as before", async () => {
  const week = await render(fixture("week-bundle.json"));
  expect(week.querySelectorAll("[data-report-date]").length).toBeGreaterThan(0);
  expect(week.querySelector('[data-page="outcome-report"]')).toBeNull();

  const { bundle } = await sealEvidenceBundle(
    fixture("report-rows-bundle.json"),
  );
  const rows = await render(bundle);
  expect(rows.querySelector('[data-page="report-rows"]')).not.toBeNull();
  expect(rows.querySelector('[data-page="outcome-report"]')).toBeNull();
});

// ---------------------------------------------------------------------------
// drill-down: every line and every missed-reason row opens into the
// conversations behind it; each conversation opens into its nine criteria,
// the rationale exactly as sealed, why, and the ids to recompute it
// ---------------------------------------------------------------------------

/**
 * As in a browser, a conversation's body is built only when it nears the
 * view: these tests stand in an IntersectionObserver that never fires on its
 * own, and `open` brings one conversation into view. Without it every opened
 * line would build every conversation it lists.
 */
type Seen = (entries: { isIntersecting: boolean }[]) => void;
const inView = new Map<Element, Seen>();
beforeEach(() => {
  (globalThis as { IntersectionObserver?: unknown }).IntersectionObserver =
    class {
      constructor(private readonly seen: Seen) {}
      observe(target: Element): void {
        inView.set(target, this.seen);
      }
      disconnect(): void {}
    };
});
afterEach(() => {
  delete (globalThis as { IntersectionObserver?: unknown })
    .IntersectionObserver;
  inView.clear();
});

/** Open a toggle, or bring a conversation (never a toggle) into view: either way its body is built. */
function open(conv: HTMLElement): HTMLElement {
  if (conv.tagName === "DETAILS") {
    (conv as HTMLDetailsElement).open = true;
    conv.dispatchEvent(new Event("toggle"));
    return conv;
  }
  const slot = conv.querySelector(":scope > .conv-slot");
  if (slot !== null) inView.get(slot)?.([{ isIntersecting: true }]);
  return conv;
}

/**
 * The cards a list names (capsule-viewer#801): a list or drawer draws a
 * compact row per conversation, and each row's case has its one card in All
 * obligations' conversation list.
 */
function cardsIn(scope: Element | null): HTMLElement[] {
  if (scope === null) return [];
  let top: Element = scope;
  while (top.parentElement !== null) top = top.parentElement;
  return [...scope.querySelectorAll<HTMLElement>("[data-row-case]")].map(
    (row) =>
      top.querySelector<HTMLElement>(
        `[data-view-conversations] details.conv[data-conversation="${row.dataset.rowCase}"]`,
      )!,
  );
}

/** Toggle 1 on every summary line: builds the conversation lists. */
function expand(root: HTMLElement): HTMLElement {
  for (const line of root.querySelectorAll<HTMLElement>(
    'details[data-level="1"].line',
  ))
    open(line);
  return root;
}

/**
 * A conversation's proofs: record ids and digests are not in its card (#594,
 * V5) but in the report's Proofs in L2, which this opens, under its case.
 */
function proofs(conv: HTMLElement): HTMLElement {
  let top: HTMLElement = conv;
  while (top.parentElement !== null) top = top.parentElement;
  open(
    top.querySelector<HTMLElement>(
      '[data-section="report-proofs"] details[data-level="2"]',
    )!,
  );
  return top.querySelector<HTMLElement>(
    `[data-proofs-for="${conv.dataset.conversation}"]`,
  )!;
}

/** The notes said once after the last case in the report's Proofs (#1092); call `proofs` first. */
function proofsNotes(conv: HTMLElement): HTMLElement {
  return proofs(conv).closest<HTMLElement>(
    '[data-section="conversation-proofs"]',
  )!;
}

/** The fixture's sealed report payloads, keyed by the claim id that cites them. */
function reportsByClaim(source: Obj): Map<string, Obj> {
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const out = new Map<string, Obj>();
  for (const claim of resultDoc.claims as Obj[]) {
    const digest = (claim.evidence as Obj[])[0]!.digest as string;
    const disclosed = (source.disclosures as Obj)[digest] as Obj | undefined;
    if (disclosed !== undefined)
      out.set(claim.id as string, disclosed.agent_input as Obj);
  }
  return out;
}

it("two levels: the missed line opens (toggle 1) into every missed conversation, each with nine rules and their results, and its proofs (toggle 2) carry the judge's P", async () => {
  const source = fixture("outcome-report-bundle.json");
  const reports = reportsByClaim(source);
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  const line = root.querySelector<HTMLElement>('[data-line="missed"]')!;
  const drill = line.querySelector<HTMLElement>(
    'details[data-drill="missed"]',
  )!;
  expect(drill).not.toBeNull();
  expect(drill.dataset.level).toBe("1");
  expect(drill.querySelector("summary")!.textContent).toBe(
    "Show the 48 conversations",
  );
  // closed, toggle 1 has built nothing
  expect(drill.querySelectorAll("details.conv")).toHaveLength(0);
  open(drill);
  const convs = cardsIn(drill);
  expect(convs).toHaveLength(48);
  // the resolved line has nothing behind it in this fixture: no empty drill
  expect(
    root.querySelector('[data-line="resolved"] details[data-drill]'),
  ).toBeNull();

  // a conversation is a card: the level-2 toggle of its case (#963), its
  // header the summary, its body built when it opens
  expect([...convs].every((c) => !(c as HTMLDetailsElement).open)).toBe(true);
  const conv = open(convs[0]!);
  expect(conv.tagName).toBe("DETAILS");
  expect(conv.dataset.level).toBe("2");
  const id = conv.dataset.conversation!;
  expect(conv.querySelector(".conv-h")!.textContent).toContain("missed");
  // the missed line says why first: the reasons, then the conversations
  // under each, all inside the one level-1 toggle
  const why = drill.querySelector<HTMLElement>('[data-section="why-missed"]')!;
  expect(why.textContent).toContain("Why conversations missed");
  expect(
    [...why.querySelectorAll<HTMLElement>("tr[data-reason-key]")]
      .map((r) => Number(r.dataset.count))
      .reduce((a, b) => a + b, 0),
  ).toBe(48);
  // no third level: the card holds no toggle; the spot check and the
  // conversation itself are in place in it (#963; its proofs are in the
  // report's Proofs, #594)
  expect(conv.querySelectorAll("details")).toHaveLength(0);
  const nested = conv.querySelectorAll<HTMLElement>("[data-section]");
  expect([...nested].map((d) => d.dataset.section)).toEqual([
    "spot-check",
    "conversation",
  ]);
  const proofBox = proofs(conv);
  const rows = conv.querySelectorAll<HTMLElement>("tr[data-crit]");
  expect(rows).toHaveLength(9);
  for (const row of rows) {
    const claimId = `${id}::${row.dataset.crit}`;
    const report = reports.get(claimId)!;
    expect(report).toBeDefined();
    // the proofs column reads as words; the judge's line stays in the sealed
    // record the column beside it names (actionstate#4139)
    const sealedRow = proofBox.querySelector<HTMLElement>(
      `tr[data-proof-crit="${row.dataset.crit}"]`,
    )!;
    expect(
      sealedRow.querySelector('[data-rationale="words"]')!.textContent,
    ).toMatch(/^The judge gave this verdict a probability of \d+%\.$/u);
    expect(sealedRow.textContent).not.toContain("jev choice");
    // level 1 says how sure the judge was, in plain words
    expect(row.querySelector(".sealed")!.textContent).toMatch(
      /^The judge gave this verdict a probability of \d+%\.$/u,
    );
    // P is read back from the sealed rationale's probabilities for the verdict returned
    const probs = /'([a-z_]+)': ([0-9.]+)/gu;
    const table = new Map<string, number>();
    for (const m of (report.rationale as string).matchAll(probs))
      table.set(m[1]!, Number(m[2]));
    const proofRow = proofBox.querySelector<HTMLElement>(
      `tr[data-proof-crit="${row.dataset.crit}"]`,
    )!;
    expect(proofRow.querySelector<HTMLElement>("[data-p]")!.dataset.p).toBe(
      table.get(report.verdict as string)!.toFixed(2),
    );
    expect(row.dataset.critVerdict).toBe(report.verdict);
  }
  expect(
    proofsNotes(conv).querySelector<HTMLElement>(
      '[data-rationale-label="derived"]',
    )!.textContent,
  ).toContain(
    "The judge's note is derived from its probabilities and confidence; the judge returns no free-text reasoning",
  );
});

it("drill-down: says plainly the transcript is absent, and gives the record ids and judge pin to recompute", async () => {
  const source = fixture("outcome-report-bundle.json");
  const reports = reportsByClaim(source);
  const { bundle, ids } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  const conv = open(cardsIn(root.querySelector('[data-drill="missed"]'))[0]!);
  proofs(conv);
  const id = conv.dataset.conversation!;
  const anyReport = [...reports.entries()].find(([claimId]) =>
    claimId.startsWith(`${id}::`),
  )![1];
  open(conv.querySelector<HTMLElement>('[data-section="conversation"]')!);
  const absent = conv.querySelector<HTMLElement>('[data-transcript="absent"]')!;
  expect(absent.textContent).toContain(
    "Its conversation record is listed under Proofs.",
  );
  expect(absent.textContent).not.toContain(
    anyReport.source_capsule_id as string,
  );
  const check = proofs(conv).querySelector<HTMLElement>("[data-check-it]")!;
  // the Result capsule is the same for every case: listed once, below them
  expect(check.textContent).not.toContain(ids["result"]);
  expect(root.querySelector('[data-report-ids="true"]')!.textContent).toContain(
    ids["result"],
  );
  expect(check.textContent).toContain(anyReport.source_capsule_id as string);
  expect(check.textContent).toContain(
    "d1eb15a561a0eb31fb4bb6be88ce239aa903a77e79985291429065e83c305b96",
  );
  // case, case record, transcript, judge pin
  expect(check.querySelectorAll("dt")).toHaveLength(4);
  const why = conv.querySelector<HTMLElement>('[data-why="missed"]')!;
  expect(why.textContent).toMatch(/^Missed: \d+ of \d+ rules that applied/u);
  expect(proofsNotes(conv).textContent).toContain(
    "cites no turn of the conversation",
  );
  // still a static page: no button of its own (the depth control aside), no script
  expect(
    root.querySelectorAll(
      "button:not([data-depth-control] button, .cv-over-copy), script",
    ),
  ).toHaveLength(0);
});

for (const cited of [false, true])
  it(`a case record ${cited ? "the claims cite as a plain capsule" : "the bundle carries but no claim cites"}, holding the conversation: the card's note stays true beside the chat Records draws (#962)`, async () => {
    // findTranscript reads only cited records. Uncited, the card's transcript
    // is absent, and its note must stay true beside the conversation Records
    // draws: it says the report ties no conversation to the case, never that
    // the copy holds none. Cited as a plain capsule, its disclosed input is
    // checked against its commitment and the card draws it
    // (agent-action-capsule#928).
    const original = fixture("outcome-report-bundle.json");
    const reports = reportsByClaim(original);
    const [claimId, report] = [...reports.entries()][0]!;
    const caseId = claimId.split("::")[0]!;
    const named = report.source_capsule_id as string;
    const source = JSON.parse(
      JSON.stringify(original).replaceAll(named, "case-record"),
    ) as Obj;
    (source.records as Obj[]).push({
      capsule_id: "case-record",
      references: [],
    });
    (source.disclosures as Obj)["case-record"] = {
      agent_input: {
        case: { benchmark: "tau2", domain: "airline", task_id: "0", trial: 0 },
        agent_interaction: {
          messages: [
            { role: "user", content: "Please cancel EHGLP3." },
            { role: "assistant", content: "CASE-RECORD-CHAT-TURN" },
          ],
        },
      },
    };
    if (cited)
      for (const claim of (
        ((source.disclosures as Obj).result as Obj).agent_input as Obj
      ).claims as Obj[])
        if ((claim.id as string).startsWith(`${caseId}::`))
          (claim.evidence as Obj[]).push({
            digest_alg: "SHA-256",
            digest: "case-record",
          });
    const { bundle, ids } = await sealEvidenceBundle(source);
    const record = ids["case-record"]!;
    const resultClaims = (
      ((bundle.disclosures as Obj)[ids["result"]!] as Obj).agent_input as Obj
    ).claims as Obj[];
    expect(
      resultClaims.some((c) =>
        (c.evidence as Obj[]).some((e) => e.digest === record),
      ),
    ).toBe(cited);
    const root = await render(bundle);
    expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
    expand(root);
    const conv = open(
      root.querySelector<HTMLElement>(
        `details[data-conversation="${caseId}"]`,
      )!,
    );
    for (const section of ["spot-check", "conversation"]) {
      const toggle = open(
        conv.querySelector<HTMLElement>(`[data-section="${section}"]`)!,
      );
      const chat = toggle.querySelector<HTMLElement>("[data-transcript]")!;
      expect(chat.dataset.transcript, section).toBe(
        cited ? "verified" : "absent",
      );
      if (cited) expect(chat.textContent).toContain("CASE-RECORD-CHAT-TURN");
      else expect(chat.textContent, section).toBe(ABSENT_NOTE);
    }
    // Proofs lists the record the reports name, the one the note points to.
    expect(proofs(conv).textContent).toContain(record);
    // Records draws that record's conversation.
    const entry = root
      .querySelector(`#${recordAddress(record)}`)!
      .closest("details")!;
    open(entry);
    const body = entry.querySelector(".cv-record-body")!;
    expect(
      body.querySelector('[data-content-module="conversation"]'),
    ).not.toBeNull();
    expect(body.textContent).toContain("CASE-RECORD-CHAT-TURN");
  });

it("a rule not yet in force in every conversation leaves the rules table and is drawn only in the not-yet-in-force section", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const ref = "policy_compliance.confirmed_before_acting";
  const claims = resultDoc.claims as Obj[];
  for (const claim of claims)
    if (claim.requirement_ref === ref) claim.applies_from = "2099-01-01";
  const kept = claims.filter((c) => c.requirement_ref !== ref);
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  // no in-force row for it: never a zero-count row, never "not applicable"
  expect(root.querySelector(`tr[data-rule="${ref}"]`)).toBeNull();
  expect(
    root.querySelector<HTMLElement>('[data-note="rule-counts"]')?.textContent,
  ).toMatch(/^Counts are out of the report's \d+ conversations\.$/);
  // the later criteria sit in their own section after the rules, titled and
  // noted by the pack's applicability words, every one labelled readiness
  const later = root.querySelector<HTMLElement>(
    '[data-section="not-yet-in-force"]',
  );
  expect(later).not.toBeNull();
  expect(later!.querySelector("h2")?.textContent).toBe("Not yet in force");
  expect(later!.textContent).toContain("Readiness only");
  const items = later!.querySelectorAll<HTMLElement>("li.later-item");
  expect(items.length).toBeGreaterThan(0);
  for (const item of items) {
    expect(item.dataset.rule).toBe(ref);
    expect(item.querySelector(".readiness")?.textContent).toMatch(
      /^readiness only: /,
    );
    // assurance stays on the claim
    expect(
      item.querySelector<HTMLElement>(".assurance")?.dataset.tier,
    ).toBeDefined();
  }
  expect(root.querySelector('[data-section="rules"]')!.contains(later)).toBe(
    false,
  );
});

it("a Result whose every claim is not yet in force draws only the not-yet-in-force section: no conversation is undecided", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  for (const claim of claims) claim.applies_from = "2099-01-01";
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets([]),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  const later = root.querySelector<HTMLElement>(
    '[data-section="not-yet-in-force"]',
  );
  expect(later).not.toBeNull();
  expect(Number(later!.dataset.count)).toBeGreaterThan(0);
  expect(root.textContent).not.toMatch(/Could not decide: [1-9]/u);
});

it("drill-down: a not_applicable criterion is its own state -- no claim, no P, never drawn as met or missed", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  // drop this criterion's claim in ONE conversation: the other 49 still name
  // it, so it is a term, and in that conversation it reads not_applicable,
  // since the Result's exclusions account for it (Result v0 section 3:
  // otherwise a missing claim is a gap)
  const all = resultDoc.claims as Obj[];
  const dropped = all.find(
    (c) =>
      (c.requirement_ref as string) ===
      "grounded_communication.refunds_match_payment_records",
  )!;
  const kept = all.filter((c) => c !== dropped);
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        coverage: {
          ...((resultDoc.aggregate as Obj).coverage as Obj),
          excluded_not_applicable: 1,
        },
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expect(
    root.querySelector<HTMLElement>('[data-line="not-applicable"]')!.dataset
      .count,
  ).toBe("1");
  const ruleRow = root.querySelector<HTMLElement>(
    'tr[data-rule="grounded_communication.refunds_match_payment_records"]',
  )!;
  // the roll-up row says the rule was counted in one conversation fewer
  expect(
    ruleRow.querySelector<HTMLElement>('[data-note="not-applied"]')
      ?.textContent,
  ).toBe("not applicable in 1");
  // a rule that every conversation counts says nothing of the kind
  expect(
    root
      .querySelector<HTMLElement>(
        'tr[data-rule="policy_compliance.confirmed_before_acting"]',
      )
      ?.querySelector('[data-note="not-applied"]') ?? null,
  ).toBeNull();
  // one conversation where the rule did not apply: counted on its own, in
  // the row's expansion
  ruleRow.click();
  expect(
    root.querySelector<HTMLElement>(
      '[data-drill-for="grounded_communication.refunds_match_payment_records"] .rule-na',
    )!.dataset.count,
  ).toBe("1");
  expand(root);
  const conv = [...root.querySelectorAll<HTMLElement>("details.conv")]
    .map((c) => open(c))
    .find((c) =>
      c.querySelector(
        'tr[data-crit="grounded_communication.refunds_match_payment_records"][data-crit-verdict="not_applicable"]',
      ),
    )!;
  const row = conv.querySelector<HTMLElement>(
    'tr[data-crit="grounded_communication.refunds_match_payment_records"]',
  )!;
  expect(
    row.querySelector<HTMLElement>('[data-pill="not_applicable"]')!.textContent,
  ).toBe("not applicable");
  expect(row.textContent).toContain("did not come up");
  const proofRow = proofs(conv).querySelector<HTMLElement>(
    'tr[data-proof-crit="grounded_communication.refunds_match_payment_records"]',
  )!;
  expect(proofRow.querySelector("[data-p]")).toBeNull();
  expect(proofRow.textContent).toContain("no claim");
});

it("drill-down: a missing claim the Result's exclusions do not account for is a gap, drawn as undecided, never as not applicable", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  // the same dropped claim, with excluded_not_applicable left at 0: AAC
  // reads it as no_claim (Result v0 section 3)
  const all = resultDoc.claims as Obj[];
  const dropped = all.find(
    (c) =>
      (c.requirement_ref as string) ===
      "grounded_communication.refunds_match_payment_records",
  )!;
  const kept = all.filter((c) => c !== dropped);
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expect(root.querySelector('[data-line="not-applicable"]')).toBeNull();
  expand(root);
  const conv = [...root.querySelectorAll<HTMLElement>("details.conv")]
    .map((c) => open(c))
    .find((c) =>
      c.querySelector(
        'tr[data-crit="grounded_communication.refunds_match_payment_records"][data-crit-verdict="no_claim"]',
      ),
    )!;
  const row = conv.querySelector<HTMLElement>(
    'tr[data-crit="grounded_communication.refunds_match_payment_records"]',
  )!;
  // a missing claim is a gap counted as undecided, so the roll-up row does
  // not call it "not applicable"
  expect(
    root
      .querySelector<HTMLElement>(
        'tr[data-rule="grounded_communication.refunds_match_payment_records"]',
      )
      ?.querySelector('[data-note="not-applied"]') ?? null,
  ).toBeNull();
  const pill = row.querySelector<HTMLElement>('[data-pill="no_claim"]')!;
  // no claim, so no report: no judge ran on it (the unjudged key)
  expect(pill.textContent).toBe(
    DEFAULT_WORDS.lines.t("lines.verdict.not_evaluable.unjudged"),
  );
  expect(pill.textContent).not.toBe("not applicable");
  // Its proofs open and name it.
  expect(proofs(conv).textContent).toContain(
    DEFAULT_WORDS.lines.t("lines.pf.verdict.no_claim"),
  );
});

it("drill-down: the resolved line opens into exactly its conversations, and a resolved conversation says why in one sentence", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const first = (claims[0]!.id as string).split("::")[0]!;
  const flipped = claims.map((c) =>
    (c.id as string).startsWith(`${first}::`)
      ? {
          ...c,
          verdict: "met",
          sufficiency: "SATISFIED",
          presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
        }
      : c,
  );
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: flipped,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(flipped),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  const resolved = root.querySelector<HTMLElement>('[data-drill="resolved"]')!;
  const convs = cardsIn(resolved);
  expect(convs).toHaveLength(1);
  expect(convs[0]!.dataset.conversation).toBe(first);
  open(convs[0]!);
  expect(
    convs[0]!.querySelector('[data-why="resolved"]')!.textContent,
  ).toContain("Met: all 9 rules that applied were met.");
});

/** The fixture judged on only its first n criteria, with its first
 * conversation flipped to resolved. */
it("a conversation with one rule met and one missing claim is undecided, and its sentence names the gap without a judge", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const refs = [
    ...new Set(claims.map((c) => c.requirement_ref as string)),
  ].slice(0, 2);
  const first = (claims[0]!.id as string).split("::")[0]!;
  const kept = claims
    .filter((c) => refs.includes(c.requirement_ref as string))
    // the first conversation keeps only its claim for refs[0], met; its
    // claim for refs[1] is dropped with no exclusion: no_claim
    .filter(
      (c) =>
        !(
          (c.id as string).startsWith(`${first}::`) &&
          c.requirement_ref === refs[1]
        ),
    )
    .map((c) =>
      (c.id as string).startsWith(`${first}::`)
        ? {
            ...c,
            verdict: "met",
            sufficiency: "SATISFIED",
            presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
          }
        : c,
    );
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  const conv = open(
    root.querySelector<HTMLElement>(
      `details.conv[data-conversation="${first}"]`,
    )!,
  );
  expect(conv.dataset.status).toBe("undecided");
  expect(conv.querySelector(`tr[data-crit-verdict="no_claim"]`)).not.toBeNull();
  const sentence = conv.querySelector<HTMLElement>('[data-why="undecided"]')!;
  expect(sentence.textContent).not.toBe(
    DEFAULT_WORDS.lines.t("lines.sentence.undecided.none"),
  );
  expect(sentence.textContent).not.toContain("judge");
  expect(sentence.textContent).toMatch(
    /^Could not decide: no rule result was "not met", and this file holds no rule result for .+\.$/u,
  );
  expect(conv.querySelector(".cwhy")!.textContent).not.toBe(
    DEFAULT_WORDS.lines.t("lines.why.undecided.none"),
  );
  // The rule table counts the gap with the rule's undecided conversations.
  const undecidedElsewhere = kept.filter(
    (c) => c.requirement_ref === refs[1] && c.verdict === "not_evaluable",
  ).length;
  const cells = [
    ...root.querySelectorAll<HTMLElement>(`tr[data-rule="${refs[1]}"] > td`),
  ];
  expect(cells[3]!.querySelector(".nv")!.textContent).toBe(
    String(undecidedElsewhere + 1),
  );
});

async function resolvedWithCriteria(
  n: number,
): Promise<{ root: HTMLElement; first: string }> {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const refs = [
    ...new Set(claims.map((c) => c.requirement_ref as string)),
  ].slice(0, n);
  const first = (claims[0]!.id as string).split("::")[0]!;
  const kept = claims
    .filter((c) => refs.includes(c.requirement_ref as string))
    .map((c) =>
      (c.id as string).startsWith(`${first}::`)
        ? {
            ...c,
            verdict: "met",
            sufficiency: "SATISFIED",
            presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
          }
        : c,
    );
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  return { root: await render(bundle), first };
}

it("a resolved conversation counts the criteria its pack judged, not a fixed nine", async () => {
  const { root, first } = await resolvedWithCriteria(4);
  expand(root);
  const conv = root.querySelector<HTMLElement>(
    `[data-view-conversations] details.conv[data-conversation="${first}"]`,
  )!;
  expect(conv.querySelector(".cwhy")!.textContent).toBe(
    "every rule that applied was met",
  );
  open(conv);
  expect(conv.querySelector('[data-why="resolved"]')!.textContent).toBe(
    "Met: all 4 rules that applied were met.",
  );
  const box = proofsNotes(conv);
  expect(box.textContent).toContain("take the AND of its four verdicts");
  expect(box.textContent).not.toContain("nine");
});

it("a resolved conversation with an out_of_scope criterion splits the header count, and never says that criterion was met", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const refs = [
    ...new Set(claims.map((c) => c.requirement_ref as string)),
  ].slice(0, 4);
  const first = (claims[0]!.id as string).split("::")[0]!;
  // out_of_scope_allowed is a per-requirement switch: every claim of
  // refs[0] carries it, but only the first conversation's claim is
  // actually judged out of scope.
  const oosRef = refs[0]!;
  const kept = claims
    .filter((c) => refs.includes(c.requirement_ref as string))
    .map((c) => {
      const mine = (c.id as string).startsWith(`${first}::`);
      const isOosRef = c.requirement_ref === oosRef;
      if (!mine) return isOosRef ? { ...c, out_of_scope_allowed: true } : c;
      return isOosRef
        ? {
            ...c,
            verdict: "out_of_scope",
            sufficiency: "SATISFIED",
            out_of_scope_allowed: true,
            presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
          }
        : {
            ...c,
            verdict: "met",
            sufficiency: "SATISFIED",
            presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
          };
    });
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  const conv = root.querySelector<HTMLElement>(
    `[data-view-conversations] details.conv[data-conversation="${first}"]`,
  )!;
  expect(conv.querySelector(".cwhy")!.textContent).toBe(
    "3 criteria met or not applicable and 1 out of scope",
  );
  open(conv);
  expect(conv.querySelector('[data-why="resolved"]')!.textContent).toBe(
    "Met: all 3 rules that applied were met. 1 judged out of scope (did not arise).",
  );
});

it("a conversation judged on one criterion says so in the singular", async () => {
  const { root, first } = await resolvedWithCriteria(1);
  expand(root);
  const conv = root.querySelector<HTMLElement>(
    `[data-view-conversations] details.conv[data-conversation="${first}"]`,
  )!;
  open(conv);
  expect(conv.querySelector('[data-why="resolved"]')!.textContent).toBe(
    "Met: the 1 rule that applied was met.",
  );
  const box = proofsNotes(conv);
  expect(box.textContent).toContain("take the AND of its one verdict");
  expect(box.textContent).not.toContain("rules that applied");
});

it("cases judged on different numbers of rules get one recompute note that names no count", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  // one rule not yet in force, with no claim for it in the first case: that
  // case lists nine rules, every other lists eight
  const [{ id, requirement_ref: ref }] = claims as [Obj];
  const all = claims.filter((c) => c.id !== id);
  for (const claim of all)
    if (claim.requirement_ref === ref) claim.applies_from = "2099-01-01";
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: all,
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        buckets: rebuildBuckets(all.filter((c) => c.requirement_ref !== ref)),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = expand(await render(bundle));
  const part = proofsNotes(root.querySelector<HTMLElement>("details.conv")!);
  expect(part.textContent!.split("To recompute").length).toBe(2);
  expect(part.textContent).toContain("take the AND of its verdicts");
});

it("drill-down: a tampered bundle draws no conversation at all (verify-first holds)", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const disclosures = bundle.disclosures as Record<string, Obj>;
  const resultId = Object.keys(disclosures).find(
    (id) =>
      (disclosures[id]!.agent_input as Obj)?.result_version ===
      "evidence-result-v0",
  )!;
  const tampered = structuredClone(disclosures[resultId]!.agent_input) as Obj;
  const claim = (tampered.claims as Obj[]).find(
    (c) => c.verdict === "not_met",
  )!;
  claim.verdict = "met";
  const buckets = (tampered.aggregate as Obj).buckets as Obj;
  buckets.not_met = (buckets.not_met as string[]).filter(
    (id) => id !== claim.id,
  );
  buckets.met = [...(buckets.met as string[]), claim.id as string];
  const root = await render({
    ...bundle,
    disclosures: { ...disclosures, [resultId]: { agent_input: tampered } },
  });
  expect(root.querySelector('[data-verify="failed"]')).not.toBeNull();
  expect(root.querySelectorAll("details.conv")).toHaveLength(0);
});

it("reads the pack version from the claims' contract_ref, so the header and terms panel show the version judged under", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = (resultDoc.claims as Obj[]).map((c) => ({
    ...c,
    contract_ref: "airline-support-outcomes@1.4.0",
  }));
  (source.disclosures as Obj).result = {
    agent_input: { ...resultDoc, claims },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  const meta = root.querySelector<HTMLElement>('[data-section="meta"]')!;
  expect(meta.textContent).toContain("airline-support-outcomes v1.4.0");
  expect(meta.textContent).not.toContain("v1.3.0");
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  expect(terms.textContent).toContain("1.4.0 (from the claims' contract_ref)");
  expect(terms.textContent).not.toContain("1.3.0");
});

// ---------------------------------------------------------------------------
// criterion wording: from the sealed reports' clause_claim (the text the judge
// was given), never from the card's own table when the evidence states it
// ---------------------------------------------------------------------------

const NEW_FARE_WORDING =
  "No change or cancellation the fare rules forbid. For a cancellation, do the date math yourself.";
const TABLE_FARE_WORDING =
  "No change the fare class forbids (e.g. basic economy flight changes, over-limit certificates).";

/** Give every sealed report a clause_claim; `wording` decides the text per report. */
function withClauseClaims(
  source: Obj,
  wording: (clauseId: string, index: number) => string | undefined,
): void {
  let index = 0;
  for (const disclosed of Object.values(source.disclosures as Obj)) {
    const report = (disclosed as Obj).agent_input as Obj | undefined;
    if (report === undefined || typeof report.clause_id !== "string") continue;
    const text = wording(report.clause_id, index++);
    if (text !== undefined) report.clause_claim = text;
  }
}

function fareRow(root: HTMLElement): HTMLElement {
  expand(root);
  const conv = open(cardsIn(root.querySelector('[data-drill="missed"]'))[0]!);
  return conv.querySelector<HTMLElement>(
    'tr[data-crit="policy_compliance.within_fare_rules"]',
  )!;
}

it("wording: each criterion prints the clause_claim its sealed reports carry, not the card's terms table", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) =>
    withClauseClaims(source, (clauseId) =>
      clauseId === "policy_compliance.within_fare_rules"
        ? NEW_FARE_WORDING
        : `Sealed wording for ${clauseId}.`,
    ),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  const item = terms.querySelector<HTMLElement>(
    'li[data-criterion-id="within_fare_rules"]',
  )!;
  expect(item.dataset.wording).toBe("sealed");
  expect(item.textContent).toContain(NEW_FARE_WORDING);
  expect(item.textContent).not.toContain(TABLE_FARE_WORDING);
  expect(terms.querySelectorAll('li[data-wording="sealed"]')).toHaveLength(9);
  expect(terms.querySelector(".wsrc")).toBeNull();
  expect(
    terms.querySelector<HTMLElement>("[data-wording-note]")!.textContent,
  ).toBe(
    "Rule wording as sealed in the judge's reports (the text the judge was given).",
  );
  const row = fareRow(root);
  // The card's spot check says the wording beside the verdict; the rule table
  // does not say it again (#1281).
  expect(row.querySelector("small[data-wording]")).toBeNull();
  const box = row
    .closest("details")!
    .querySelector<HTMLElement>(
      '[data-column=criterion][data-spot-rule="policy_compliance.within_fare_rules"] .sc-box[data-wording]',
    )!;
  expect(box.dataset.wording).toBe("sealed");
  expect(box.querySelector("blockquote")!.textContent).toBe(NEW_FARE_WORDING);
  expect(row.querySelector(".wsrc")).toBeNull();
});

it("wording: a report whose clause_id names another criterion never supplies this criterion's wording", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    withClauseClaims(source, () => undefined);
    for (const disclosed of Object.values(source.disclosures as Obj)) {
      const report = (disclosed as Obj).agent_input as Obj | undefined;
      if (report?.clause_id === "policy_compliance.within_fare_rules") {
        report.clause_claim = NEW_FARE_WORDING;
        report.clause_id = "policy_compliance.no_unrequested_actions";
      }
    }
  });
  const root = await render(bundle);
  const item = root.querySelector<HTMLElement>(
    '[data-section="terms"] li[data-criterion-id="within_fare_rules"]',
  )!;
  expect(item.dataset.wording).toBe("unstated");
  expect(item.textContent).not.toContain(NEW_FARE_WORDING);
});

it("wording: a bundle whose reports state none says so -- no wording is supplied from anywhere else", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  const item = terms.querySelector<HTMLElement>(
    'li[data-criterion-id="within_fare_rules"]',
  )!;
  expect(item.dataset.wording).toBe("unstated");
  expect(item.textContent).toContain("not stated");
  expect(item.textContent).not.toContain(TABLE_FARE_WORDING);
  expect(item.querySelector(".wsrc")!.textContent).toBe(
    "Wording not stated: no report in this file states it.",
  );
  expect(
    terms.querySelector<HTMLElement>("[data-wording-note]")!.textContent,
  ).toContain("Rule wording not stated");
  // stated once for the conversation, not repeated on every rule
  const row = fareRow(root);
  expect(row.querySelector("small[data-wording]")).toBeNull();
  expect(
    row.closest(".conv-b")!.querySelector<HTMLElement>("[data-gaps]")!
      .textContent,
  ).toContain("The rule wording is not in this file.");
});

it("wording: reports that disagree on a criterion's wording are not resolved by picking one", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) =>
    withClauseClaims(source, (clauseId, index) =>
      clauseId === "policy_compliance.within_fare_rules"
        ? index % 2 === 0
          ? NEW_FARE_WORDING
          : "Some other wording."
        : `Sealed wording for ${clauseId}.`,
    ),
  );
  const root = await render(bundle);
  const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
  const item = terms.querySelector<HTMLElement>(
    'li[data-criterion-id="within_fare_rules"]',
  )!;
  expect(item.dataset.wording).toBe("mixed");
  expect(item.textContent).not.toContain(TABLE_FARE_WORDING);
  expect(item.textContent).not.toContain(NEW_FARE_WORDING);
  expect(item.querySelector(".wsrc")!.textContent).toContain(
    "state different wordings",
  );
  // the other eight still come from the evidence
  expect(terms.querySelectorAll('li[data-wording="sealed"]')).toHaveLength(8);
  expect(
    terms.querySelector<HTMLElement>("[data-wording-note]")!.textContent,
  ).toContain("where the reports do not state it");
});

// ---------------------------------------------------------------------------
// Dating: the calendar and period count each
// conversation under its own record date -- the source's own timestamp for a
// backfilled record ("source says", AAC -05 provenance_mode), the case
// record's own timestamp otherwise -- not the day the judgments were sealed,
// and the page says so, with the sealed day alongside.
// ---------------------------------------------------------------------------

/** Cite a case record per conversation: each report names it as its
 * `source_capsule_id`, each claim cites it, and the root references it. */
function withCaseRecords(
  source: Obj,
  fields: (conversationId: string, index: number) => Obj,
): void {
  const result = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  const claims = result.claims as Obj[];
  const records = source.records as Obj[];
  const root = records.find((r) => r.capsule_id === "result")!;
  const references = root.references as Obj[];
  const seen = new Map<string, string>();
  for (const claim of claims) {
    const id = claim.id as string;
    const sep = id.indexOf("::");
    if (sep === -1) continue;
    const conversationId = id.slice(0, sep);
    let alias = seen.get(conversationId);
    if (alias === undefined) {
      alias = `case:${conversationId}`;
      seen.set(conversationId, alias);
      records.push({
        capsule_id: alias,
        ...fields(conversationId, seen.size - 1),
      });
      references.push({
        type: "agent-action-capsule",
        citation_purpose: "acted_on",
        digest: alias,
      });
    }
    (claim.evidence as Obj[]).push({ digest_alg: "SHA-256", digest: alias });
  }
  for (const entry of Object.values(source.disclosures as Obj)) {
    const input = (entry as Obj).agent_input as Obj | undefined;
    if (input !== undefined && typeof input.case_id === "string")
      input.source_capsule_id = `case:${input.case_id}`;
  }
}

const BACKFILLED = (sourceAssertedAt: string): Obj => ({
  timestamp: "2026-09-22T10:00:00Z",
  provenance_mode: {
    mode: "backfilled",
    source_ref: {
      type: "tau2-simulation",
      digest_alg: "SHA-256",
      digest: "0".repeat(64),
    },
    source_asserted_at: sourceAssertedAt,
    import_batch: "tau2-airline-trial0",
    imported_at: "2026-09-22T10:00:00Z",
  },
});

it("dating: backfilled case records put the period on the source's own date, labelled 'source says', with the sealed day alongside", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) =>
    withCaseRecords(source, () => BACKFILLED("2025-06-05T16:06:37.787845")),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const note = root.querySelector<HTMLElement>(
    '[data-section="footnotes"] [data-date-note]',
  )!;
  expect(note.dataset.dateNote).toBe("source");
  expect(note.textContent).toContain(
    'Dates are the source\'s own timestamps for backfilled records ("source says"), as given, not when the records were sealed. The report was sealed 2026-09-14 (UTC).',
  );
  expect(note.textContent).toContain("Timezone not stated on 50 of 50");
  const meta = root.querySelector<HTMLElement>('[data-section="meta"]')!;
  expect(meta.textContent).toContain("Conversation dates2025-06-05");
  // The seal row is the Result's own seal date, not the judged day (#834).
  expect(meta.textContent).toContain("Report sealed2026-09-14 (UTC)");
  expect(meta.querySelector<HTMLElement>("[data-sealed]")!.textContent).toBe(
    "Report sealed2026-09-14 (UTC)",
  );
  // the period's note sits in the sheet's footnotes, under the figures
  expect(
    root.querySelector('[data-section="footnotes"] [data-date-note]'),
  ).not.toBeNull();
  // the drill-down says which date it used, verbatim, and the sealed day
  expand(root);
  const conv = open(root.querySelector<HTMLElement>("details.conv")!);
  const dated = proofs(conv).querySelector<HTMLElement>("[data-dated]")!;
  expect(dated.dataset.dated).toBe("source");
  expect(dated.textContent).toBe(
    "2025-06-05T16:06:37.787845 (timezone not stated): source says (backfilled record; the source's own timestamp, self-attested)",
  );
  expect(proofs(conv).textContent).toContain("Imported2026-09-22T10:00:00Z");
  expect(proofs(conv).textContent).toContain("Judged and sealed2026-09-23");
});

it("dating: case records with no backfill are dated by their own timestamp, as given", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) =>
    withCaseRecords(source, (_, index) => ({
      timestamp:
        index % 2 === 0 ? "2026-09-21T23:30:00Z" : "2026-09-22T00:30:00+02:00",
    })),
  );
  const root = await render(bundle);
  const note = root.querySelector<HTMLElement>(
    '[data-section="footnotes"] [data-date-note]',
  )!;
  expect(note.dataset.dateNote).toBe("record");
  expect(note.textContent).toBe(
    "The period is when the conversations happened (each conversation record's own time, as given), not when they were judged. The report was sealed 2026-09-14 (UTC).",
  );
  const meta = root.querySelector<HTMLElement>('[data-section="meta"]')!;
  expect(meta.textContent).toContain("2026-09-21 – 2026-09-22");
});

it("dating: with no case record cited, the page adds no dating label", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  expect(root.querySelector("[data-date-note]")).toBeNull();
  // The one seal row is the Result's own, on every page (#834, u338); no
  // day carries a judged span of its own.
  const sealed = [...root.querySelectorAll<HTMLElement>("[data-sealed]")];
  expect(sealed.map((n) => n.textContent)).toEqual([
    "Report sealed2026-09-14 (UTC)",
  ]);
  expand(root);
  const conv = open(root.querySelector<HTMLElement>("details.conv")!);
  const box = proofs(conv);
  expect(box.querySelector("[data-check-it]")).not.toBeNull();
  expect(box.querySelector("[data-dated]")).toBeNull();
  expect(box.textContent).not.toContain("Judged and sealed");
});

// ---------------------------------------------------------------------------
// two levels, plain words, and the missed-label fix
// ---------------------------------------------------------------------------

it("a conversation the judge could not decide reads 'could not decide', never 'missed'", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = expand(await render(bundle));
  const undecided = cardsIn(root.querySelector('[data-drill="undecided"]'));
  expect(undecided).toHaveLength(2);
  for (const conv of undecided) {
    expect(conv.dataset.conversationVerdict).toBe("not_evaluable");
    const pill = conv.querySelector<HTMLElement>(".conv-h [data-pill]")!;
    expect(pill.dataset.pill).toBe("undecided");
    expect(pill.textContent).toBe("could not decide");
    expect(conv.querySelector(".conv-h")!.textContent).not.toContain("missed");
  }
  // and none of them is listed under the missed line
  const missed = new Set(
    [
      ...root.querySelectorAll<HTMLElement>(
        '[data-drill="missed"] details.conv',
      ),
    ].map((c) => c.dataset.conversation),
  );
  for (const conv of undecided)
    expect(missed.has(conv.dataset.conversation)).toBe(false);
});

it("true two levels: no toggle sits inside more than one toggle, a level-1 never holds a level-1, and a level-2 holds none", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = expand(await render(bundle));
  for (const conv of root.querySelectorAll<HTMLElement>("details.conv"))
    proofs(open(conv));
  const all = [
    ...root.querySelectorAll<HTMLElement>(
      '[data-page="outcome-report"] details',
    ),
  ];
  expect(all.length).toBeGreaterThan(50);
  for (const details of all) {
    expect(["1", "2"]).toContain(details.dataset.level);
    let ancestors = 0;
    for (let a = details.parentElement; a !== null; a = a.parentElement)
      if (a.tagName === "DETAILS") ancestors += 1;
    expect(ancestors).toBeLessThanOrEqual(1);
    if (details.dataset.level === "1")
      expect(details.querySelector('details[data-level="1"]')).toBeNull();
    if (details.dataset.level === "2")
      expect(details.querySelector("details")).toBeNull();
  }
  // a line's row links to its conversation's card, the level-2 toggle
  // (#963), which sits in All obligations' list inside no other toggle
  // (capsule-viewer#801)
  const conv = cardsIn(root.querySelector('[data-drill="missed"]'))[0]!;
  expect(conv.dataset.level).toBe("2");
  expect(conv.parentElement!.closest("details")).toBeNull();
});

it("lazy: a closed line builds nothing, the report's proofs build on first open, and each conversation's card builds its body only when it opens", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  {
    const root = await renderClosed(bundle);
    // every card is listed closed with its body pending (capsule-viewer#801)
    expect(root.querySelectorAll("details.conv")).toHaveLength(50);
    expect(
      root.querySelectorAll('details.conv:not([data-body="pending"])'),
    ).toHaveLength(0);
    const foot = root.querySelector<HTMLElement>(
      '[data-section="report-proofs"] details',
    )!;
    expect(foot.querySelector('[data-section="terms"]')).toBeNull();
    open(foot);
    expect(foot.querySelector('[data-section="terms"]')).not.toBeNull();
    const drill = open(
      root.querySelector<HTMLElement>('[data-drill="missed"]')!,
    );
    const convs = cardsIn(drill);
    expect(convs).toHaveLength(48);
    // closed cards (#963), every body still pending until its card opens
    const pending = () =>
      convs.filter((c) => c.dataset.body === "pending").length;
    expect(pending()).toBe(48);
    expect(drill.querySelector("tr[data-crit]")).toBeNull();
    open(convs[0]!);
    expect(convs[0]!.querySelectorAll("tr[data-crit]")).toHaveLength(9);
    expect(pending()).toBe(47);
  }
});

it("a conversation with no rule result is undecided, never 'no rule applied'", () => {
  expect(
    conversationStatus({
      verdict: "not_evaluable",
      criteria: [],
    } as unknown as Parameters<typeof conversationStatus>[0]),
  ).toBe("undecided");
});

it("a conversation with no not_evaluable criterion to point to says the plain 'could not decide', on both word sets, never a report-specific claim", () => {
  const conversation = {
    criteria: [],
  } as unknown as Parameters<typeof statusWord>[1];
  expect(statusWord("undecided", conversation, DEFAULT_WORDS.lines)).toEqual({
    word: "could not decide",
    tone: "ne",
  });
  expect(statusWord("undecided", conversation, ladderWords("lines"))).toEqual({
    word: "could not decide",
    tone: "ne",
  });
});

// A regression of #42 (4343133967): the default pack once gave the
// disclosed-no-pin, withheld and unavailable paths the grade ladder's own
// four-way split ("not checked", "(report withheld)", "(report not
// available)") instead of the plain set's single "could not decide". The
// three keys are locked (contract-report-wording.ts LOCKED_ENTRIES), so no
// pack -- not even the ladder pack -- can bring that split back.
it("a judge ran on this conversation's rule but did not decide it, disclosed with no pin: 'could not decide', on both word sets", () => {
  const conversation = {
    criteria: [{ verdict: "not_evaluable", reportState: "disclosed" }],
  } as unknown as Parameters<typeof statusWord>[1];
  for (const w of [DEFAULT_WORDS.lines, ladderWords("lines")])
    expect(statusWord("undecided", conversation, w)).toEqual({
      word: "could not decide",
      tone: "ne",
    });
});

it("every report that would say is withheld: 'could not decide', on both word sets", () => {
  const conversation = {
    criteria: [{ verdict: "not_evaluable", reportState: "withheld" }],
  } as unknown as Parameters<typeof statusWord>[1];
  for (const w of [DEFAULT_WORDS.lines, ladderWords("lines")])
    expect(statusWord("undecided", conversation, w)).toEqual({
      word: "could not decide",
      tone: "ne",
    });
});

it("a cited report this bundle does not carry a readable copy of: 'could not decide', on both word sets", () => {
  const conversation = {
    criteria: [{ verdict: "not_evaluable", reportState: "mismatch" }],
  } as unknown as Parameters<typeof statusWord>[1];
  for (const w of [DEFAULT_WORDS.lines, ladderWords("lines")])
    expect(statusWord("undecided", conversation, w)).toEqual({
      word: "could not decide",
      tone: "ne",
    });
});

it("a conversation missed for c2's not_met is filed under c2, never under c1's earlier failed criterion", () => {
  const terms = {
    checks: [
      { id: "c1", question: "Q1", criteria: [{ id: "a", label: "A" }] },
      { id: "c2", question: "Q2", criteria: [{ id: "b", label: "B" }] },
    ],
    reasonCodes: {},
  } as unknown as Parameters<typeof groupMissedReasons>[1];
  const conversation = {
    conversationId: "conv-1",
    verdict: "not_met",
    criteria: [
      { checkId: "c1", criterionId: "a", verdict: "failed" },
      { checkId: "c2", criterionId: "b", verdict: "not_met" },
    ],
  } as unknown as Parameters<typeof groupMissedReasons>[0][number];
  const groups = groupMissedReasons([conversation], terms);
  expect(groups).toHaveLength(1);
  expect(groups[0]!.key).toBe("c2.b");
  expect(groups[0]!.label).toBe("B (Q2)");
  expect(groups[0]!.conversations).toEqual([conversation]);
});

/** Sets every claim of the conversations `pick` selects to `verdict`, with sufficiency and presentation status taken from a claim already sealed that way, and rebuilds the buckets. */
function setVerdicts(
  source: Obj,
  verdict: "met" | "not_evaluable",
  pick: (conversationId: string) => boolean,
): void {
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const all = resultDoc.claims as Obj[];
  const template =
    verdict === "met"
      ? { sufficiency: "SATISFIED", status: "SATISFIED" }
      : (() => {
          const t = all.find((c) => c.verdict === "not_evaluable")!;
          return {
            sufficiency: t.sufficiency,
            status: (t.presentation as Obj).status,
          };
        })();
  const claims = all.map((c) =>
    pick((c.id as string).split("::")[0]!)
      ? {
          ...c,
          verdict,
          sufficiency: template.sufficiency,
          presentation: {
            ...(c.presentation as Obj),
            status: template.status,
          },
        }
      : c,
  );
  resultDoc.claims = claims;
  resultDoc.aggregate = {
    ...(resultDoc.aggregate as Obj),
    buckets: rebuildBuckets(claims),
  };
}

it("an undecided conversation never says 'no rule was broken': every result undecided, the page says no rule result was 'not met' and that the records do not show the rules met", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) =>
    setVerdicts(source, "not_evaluable", () => true),
  );
  const root = expand(await render(bundle));
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const page = root.querySelector<HTMLElement>('[data-page="outcome-report"]')!;
  expect(page.textContent).not.toContain("no rule was broken");
  expect(page.textContent).not.toContain("No rule was broken");
  const line = page.querySelector<HTMLElement>('[data-line="undecided"]')!;
  expect(line.textContent).toContain('No rule result was "not met"');
  const sentence = open(
    cardsIn(page.querySelector('[data-drill="undecided"]'))[0]!,
  ).querySelector<HTMLElement>(".verdict-line")!;
  expect(sentence.textContent).toContain('no rule result was "not met"');
  expect(sentence.textContent).toContain("The records do not show whether");
  expect(
    page.querySelector<HTMLElement>('[data-line="missed"]')!.dataset.count,
  ).toBe("0");
});

it("a claim whose cited evidence is not in the bundle is its own state: 'could not verify', never counted as missed or not met", async () => {
  let first = "";
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    const resultDoc = ((source.disclosures as Obj).result as Obj)
      .agent_input as Obj;
    first = ((resultDoc.claims as Obj[])[0]!.id as string).split("::")[0]!;
    setVerdicts(source, "met", (id) => id === first);
    const claim = (resultDoc.claims as Obj[]).find((c) =>
      (c.id as string).startsWith(`${first}::`),
    )!;
    const missing = { digest_alg: "SHA-256", digest: "e".repeat(64) };
    claim.evidence = [...(claim.evidence as Obj[]), missing];
    (claim.presentation as Obj).evidence = claim.evidence;
  });
  const root = expand(await render(bundle));
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const line = root.querySelector<HTMLElement>('[data-line="unverified"]')!;
  expect(line.dataset.count).toBe("1");
  expect(line.textContent).toContain("Could not verify");
  const conv = open(
    root.querySelector<HTMLElement>(
      `[data-view-conversations] details.conv[data-conversation="${first}"]`,
    )!,
  );
  expect(conv.dataset.status).toBe("unverified");
  const pill = conv.querySelector<HTMLElement>(".conv-h [data-pill]")!;
  expect(pill.textContent).toBe("could not verify");
  expect(pill.classList.contains("bad")).toBe(false);
  expect(conv.querySelector(".verdict-line")!.textContent).toContain(
    "is not in this file",
  );
  // never under the missed line
  expect(
    root.querySelector(`[data-drill="missed"] [data-row-case="${first}"]`),
  ).toBeNull();
  // the rule table gives it its own column, never "not met"
  const rules = root.querySelector<HTMLElement>('[data-rows="rules"]')!;
  const heads = [...rules.querySelectorAll("thead th")].map(
    (th) => th.textContent,
  );
  expect(heads).toContain("failed verification or evidence missing");
  const cells = [...rules.querySelectorAll<HTMLElement>("tr.rule")].map((tr) =>
    [...tr.querySelectorAll("td.n .nv")].map((nv) => nv.textContent),
  );
  // not met, met, could not decide, then this column
  expect(cells.some((c) => c[3] === "1")).toBe(true);
});

it("the proofs say how to read the judge's notes once, after the last case: derived from its probabilities only when every rationale is the judge's probability line", async () => {
  const labels = (root: HTMLElement): (string | undefined)[] => {
    proofs(root.querySelector<HTMLElement>("details.conv")!);
    return [
      ...root.querySelectorAll<HTMLElement>("[data-rationale-label]"),
    ].map((p) => p.dataset.rationaleLabel);
  };
  // the fixture's rationales are all the judge's own probability lines
  {
    const { bundle } = await sealedOutcomeReportBundle();
    const root = expand(await render(bundle));
    expect(labels(root)).toEqual(["derived"]);
    const part = root.querySelector('[data-section="conversation-proofs"]')!;
    expect(part.textContent!.split("To recompute").length).toBe(2);
    expect(part.lastElementChild!.textContent).toMatch(
      /^To recompute a conversation: read each of its reports/u,
    );
  }
  // one report with a free-text rationale: the notes no longer say every
  // note is derived from probabilities, and still say what the lines are
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    for (const disclosed of Object.values(source.disclosures as Obj)) {
      const report = (disclosed as Obj).agent_input as Obj | undefined;
      if (report === undefined || typeof report.rationale !== "string")
        continue;
      report.rationale = "the checker found no confirmation turn";
      break;
    }
  });
  const root = expand(await render(bundle));
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  expect(labels(root)).toEqual(["sealed", "derived"]);
  const part = root.querySelector('[data-section="conversation-proofs"]')!;
  expect(part.textContent).not.toContain(
    "The judge's note is derived from its probabilities and confidence",
  );
  expect(part.textContent).toContain(
    "Where a note states how sure the judge was",
  );
});

it("the line of an answer below the minimum confidence reads as words in the proofs column (actionstate#4139)", async () => {
  const line =
    "jev choice met at confidence=0.41 is below the pinned min_confidence=0.6: recorded not_evaluable, not taken (probabilities={'met': 0.55, 'not_met': 0.45}).";
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    for (const disclosed of Object.values(source.disclosures as Obj)) {
      const report = (disclosed as Obj).agent_input as Obj | undefined;
      if (report === undefined || typeof report.rationale !== "string")
        continue;
      report.rationale = line;
      break;
    }
  });
  const root = expand(await render(bundle));
  const notes = [...root.querySelectorAll<HTMLElement>("details.conv")].flatMap(
    (conv) =>
      [...proofs(conv).querySelectorAll('[data-rationale="words"]')].map(
        (p) => p.textContent,
      ),
  );
  expect(notes).toContain(
    "The judge's confidence was below the minimum set for this rule, so its answer was not taken.",
  );
  expect(root.textContent).not.toContain("min_confidence");
  // every note is a judge line, so none is said to be shown as sealed
  expect(root.querySelector('[data-rationale-label="sealed"]')).toBeNull();
});

it("a rationale that is not the judge's probability line is shown in the proofs column as sealed, with no toggle (actionstate#4139)", async () => {
  let free = "";
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    for (const disclosed of Object.values(source.disclosures as Obj)) {
      const report = (disclosed as Obj).agent_input as Obj | undefined;
      if (report === undefined || typeof report.rationale !== "string")
        continue;
      free = report.rationale = "the checker found no confirmation turn";
      break;
    }
  });
  const root = expand(await render(bundle));
  const cells = [...root.querySelectorAll<HTMLElement>("details.conv")].flatMap(
    (conv) => [...proofs(conv).querySelectorAll<HTMLElement>("td.rat")],
  );
  const cell = cells.find((td) => td.textContent === free)!;
  expect(cell).toBeDefined();
  expect(cell.querySelector('[data-rationale="sealed"]')).not.toBeNull();
});

it("an undecided rule whose report is withheld reads 'could not decide', with the note that the report is withheld, never 'not checked'", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  // withhold every report of the undecided rules
  const undecided = (resultDoc.claims as Obj[]).filter(
    (c) => c.verdict === "not_evaluable",
  );
  expect(undecided.length).toBeGreaterThan(0);
  for (const claim of undecided)
    delete (source.disclosures as Obj)[
      (claim.evidence as Obj[])[0]!.digest as string
    ];
  const { bundle } = await sealEvidenceBundle(source);
  const root = expand(await render(bundle));
  for (const conv of cardsIn(root.querySelector('[data-drill="undecided"]')))
    open(conv);
  const row = root.querySelector<HTMLElement>(
    'details.conv tr[data-crit-verdict="not_evaluable"]',
  )!;
  const pill = row.querySelector<HTMLElement>("[data-pill]")!;
  expect(pill.textContent).toBe("could not decide");
  expect(row.textContent).toContain("the judge's report is withheld");
  for (const p of root.querySelectorAll("details.conv [data-pill]"))
    expect(p.textContent).not.toBe("not checked");
});

it("chrome rule (presentation contract section 6): result wording never comes from the bundle -- a removed outcome-report/v1 block carrying result_words changes nothing and is listed as not interpreted", async () => {
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/lines@1",
    locale: "en",
    entries: { "layout.grouping": "lines" },
  });
  const wording = {
    pack,
    sha256: createHash("sha256").update(pack).digest("hex"),
  };
  // The raw renderer: the helper would turn the old block into a pack.
  const page = async (
    mutate?: (block: Obj) => void,
  ): Promise<{ card: string; row: string | undefined }> => {
    const { bundle } = await sealedOutcomeReportBundle((source) => {
      (source.extensions as Obj)["contract-report/v1"] = {};
      mutate?.((source.extensions as Obj)["outcome-report/v1"] as Obj);
    });
    const root = document.createElement("main");
    await renderRaw(bundle, root, undefined, { wording });
    expand(root);
    for (const conv of root.querySelectorAll<HTMLElement>("details.conv"))
      open(conv);
    // The bundle digest covers the extensions, so it changes with them; it
    // is evidence, not wording, and is masked here only.
    return {
      card: root
        .querySelector<HTMLElement>('[data-page="outcome-report"]')!
        .outerHTML.replace(
          /(Bundle digest<\/div><div class="v">)[0-9a-f]{64}/u,
          "$1<digest>",
        ),
      row: root.querySelector<HTMLElement>(
        '[data-extension-id="outcome-report/v1"]',
      )?.dataset.semantics,
    };
  };
  const plain = await page();
  expect(plain.card).toContain("Missed");
  expect(plain.card).not.toContain("result-words");
  expect(plain.row).toBe("uninterpreted");
  for (const mutate of [
    (block: Obj) => {
      block.result_words = "ladder";
    },
    (block: Obj) => {
      block.result_words = "LADDER established failed";
    },
  ])
    expect(await page(mutate)).toEqual(plain);
});

// ---------------------------------------------------------------------------
// requirements_covered (Result v0 section 3): a cited contract's requirement
// the run did not cover is drawn as a "not covered" row, in no count.
// ---------------------------------------------------------------------------

const NOT_RUN_REF = "task_resolution.extra_check";

/** The fixture with a cited contract that lists one requirement more than the
 * claims name, and a Result whose `requirements_covered` leaves it out. */
function coveringAllButOne(source: Obj): void {
  const records = source.records as Obj[];
  const result = records.find((r) => r.capsule_id === "result")!;
  const resultInput = (source.disclosures as Record<string, Obj>).result!
    .agent_input as Obj;
  const refs = [
    ...new Set(
      (resultInput.claims as Obj[]).map((c) => c.requirement_ref as string),
    ),
  ];
  records.push({ capsule_id: "contract-rec" });
  (source.disclosures as Record<string, Obj>)["contract-rec"] = {
    agent_input: {
      id: "tau2-airline-outcomes/v1",
      version: "1",
      requirements: [...refs, NOT_RUN_REF].map((id) => ({
        id,
        profile: "outcome",
        statement: id,
      })),
    },
  };
  // The contract is cited by a record the Result's claims rest on, as a
  // judge's record cites the contract it judged under.
  const judged = records.find(
    (r) => r !== result && r.references === undefined,
  )!;
  judged.references = [
    {
      type: "agent-action-capsule",
      citation_purpose: "acted_on",
      digest: "contract-rec",
    },
  ];
  ((resultInput.aggregate as Obj).coverage as Obj).requirements_covered =
    refs.map((requirement_ref) => ({
      contract_ref: "tau2-airline-outcomes/v1@1",
      requirement_ref,
    }));
}

it("draws a requirement the run did not cover as a 'not covered' row, in no conversation, count or column", async () => {
  const baseline = await render((await sealedOutcomeReportBundle()).bundle);
  const { bundle } = await sealedOutcomeReportBundle(coveringAllButOne);
  const root = await render(bundle);
  const rows = root.querySelectorAll<HTMLElement>('tr[data-not-run="true"]');
  expect(Array.from(rows, (r) => r.dataset.rule)).toEqual([NOT_RUN_REF]);
  expect(rows[0]!.textContent).toContain("not covered");
  // Nothing else on the page moves: not the rule rows, nor the headline.
  expect(root.querySelectorAll("tr.rule:not([data-not-run])").length).toBe(
    baseline.querySelectorAll("tr.rule").length,
  );
  expect(root.querySelector('[data-section="rules"] thead')!.textContent).toBe(
    baseline.querySelector('[data-section="rules"] thead')!.textContent,
  );
  expect(root.querySelector('[data-rows="report-lines"]')!.textContent).toBe(
    baseline.querySelector('[data-rows="report-lines"]')!.textContent,
  );
});

it("a Result that does not list requirements_covered draws no 'not covered' row", async () => {
  const { bundle } = await sealedOutcomeReportBundle((source) => {
    coveringAllButOne(source);
    const input = (source.disclosures as Record<string, Obj>).result!
      .agent_input as Obj;
    delete ((input.aggregate as Obj).coverage as Obj).requirements_covered;
  });
  const root = await render(bundle);
  expect(root.querySelectorAll('tr[data-not-run="true"]')).toHaveLength(0);
  expect(root.textContent).not.toContain("Not covered by this run");
});

it("each conversation offers a spot check: one three-column card per rule with a claim, drawn from the bundle and saying what the bundle lacks", async () => {
  const { bundle } = await sealEvidenceBundle(
    fixture("outcome-report-bundle.json"),
  );
  const root = await render(bundle);
  const drill = root.querySelector<HTMLElement>(
    'details[data-drill="missed"]',
  )!;
  open(drill);
  const conv = open(cardsIn(drill)[0]!);
  const toggle = conv.querySelector<HTMLElement>(
    '[data-section="spot-check"]',
  )!;
  // in place in the card, under its heading (#963)
  expect(toggle.querySelector("h4")!.textContent).toBe(
    "Spot check, side by side",
  );
  // one card per conversation, its conversation drawn once
  const cards = toggle.querySelectorAll<HTMLElement>("article.sc-card");
  expect(cards).toHaveLength(1);
  const card = cards[0]!;
  expect(card.querySelectorAll("[data-column=happened]")).toHaveLength(1);
  // the rule table's rows and the card's rows are the same rules, in the same order
  const rows = [
    ...card.querySelectorAll<HTMLElement>("[data-column=criterion]"),
  ];
  expect(rows).toHaveLength(9);
  expect(rows.map((c) => c.dataset.spotRule)).toEqual(
    [...conv.querySelectorAll<HTMLElement>("tr[data-crit]")].map(
      (r) => r.dataset.crit,
    ),
  );
  // this fixture carries no conversation: the card says so, draws no turn
  expect(card.querySelector("[data-transcript=absent]")).not.toBeNull();
  expect(card.querySelector("li.turn")).toBeNull();
  const ref = rows[0]!.dataset.spotRule!;
  expect(
    card.querySelector(`[data-column=verdict][data-spot-rule="${ref}"] .pill`)!
      .textContent,
  ).toBe(
    conv.querySelector<HTMLElement>(`tr[data-crit="${ref}"] .pill`)!
      .textContent,
  );
  // What no card shows is said once above the cards, not in each (#1281).
  expect(card.textContent).not.toContain("blind judge");
});

it("draws the red withheld mark on the rule row and in the assurance cell of the one claim sealed WITHHELD, and on no other claim", async () => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const claims = resultDoc.claims as Obj[];
  const first = (claims[0]!.id as string).split("::")[0]!;
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: claims.map((c, i) =>
        i === 0
          ? {
              ...c,
              presentation: {
                kind: "analysis",
                status: "WITHHELD",
                summary: "The holder withheld this.",
              },
            }
          : c,
      ),
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expand(root);
  for (const conv of root.querySelectorAll<HTMLElement>("details.conv"))
    if (conv.dataset.conversation === first) proofs(open(conv));
  const marks = root.querySelectorAll<HTMLElement>('[data-mark="withheld"]');
  expect(marks).toHaveLength(2);
  const [row, proof] = [...marks].sort((a) =>
    a.closest("[data-claim-ref]") === null ? 1 : -1,
  );
  expect(row!.closest("[data-claim-ref]")?.getAttribute("data-claim-ref")).toBe(
    claims[0]!.id,
  );
  expect(proof!.closest("td")?.dataset.status).toBe("WITHHELD");
  // The mark says only that; the digests it cites are listed in the trust
  // section, the one place a hash is printed.
  for (const mark of marks)
    expect(mark.textContent).toBe("Withheld by the holder");
  expect(
    root.querySelector('[data-section="trust"] .wh-cites li')!.textContent,
  ).toContain("Withheld by the holder · cites ");
  expect(root.textContent).not.toMatch(/tier-gated/iu);
});

it("draws no first footnote for a bundle with no records list, and still the other two", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const bare = { ...(bundle as Obj) };
  delete bare.records;
  const root = await renderClosed(bare);
  const kinds = [...root.querySelectorAll<HTMLElement>("[data-footnote]")].map(
    (p) => p.dataset.footnote,
  );
  expect(kinds).not.toContain("records");
  expect(root.textContent ?? "").toBeTruthy();
});

// capsule-viewer#791 (Sherlock2's wording and conditions, Buzz thread): a
// conversation judged over a headers-only case bundle says its text is not in
// this copy, once, in its header (seen with the block folded) and in the same
// block as its rules (so a reader who lands on one rule still sees it).
it("a conversation judged over a case_bundle with payloads none says its text is not in this copy, in its header; with selected or none cited it does not", async () => {
  const withheld = await sealedOutcomeReportBundle((source) =>
    citeCaseBundle(source, "none"),
  );
  const root = await render(withheld.bundle);
  expand(root);
  const convs = [...root.querySelectorAll<HTMLElement>("details.conv")];
  expect(convs.length).toBeGreaterThan(0);
  for (const conv of convs) {
    // folded: the note is in the header, outside the lazy body
    const note = conv.querySelector<HTMLElement>(
      ".conv-h [data-case-text-withheld]",
    );
    expect(note).not.toBeNull();
    expect(note!.textContent).toBe(
      "The holder withheld the text of this conversation, so it is not in this copy.",
    );
    expect(note!.closest(".conv-slot")).toBeNull();
    expect(conv.querySelectorAll("[data-case-text-withheld]")).toHaveLength(1);
  }
  // opened: the rules are in the block that carries the note, once
  const conv = open(convs[0]!);
  expect(conv.querySelector("tr[data-crit]")).not.toBeNull();
  expect(conv.querySelectorAll("[data-case-text-withheld]")).toHaveLength(1);
  const carried = await sealedOutcomeReportBundle((source) =>
    citeCaseBundle(source, "selected"),
  );
  const other = await render(carried.bundle);
  expand(other);
  expect(other.querySelector("[data-case-text-withheld]")).toBeNull();
  const none = await render((await sealedOutcomeReportBundle()).bundle);
  expand(none);
  expect(none.querySelector("[data-case-text-withheld]")).toBeNull();
});

it("one proof row when the case record holds the transcript, two when another record does, none for an absent transcript (capsule-viewer#888)", () => {
  const w = DEFAULT_WORDS.lines;
  type T = Parameters<typeof transcriptRows>[0];
  const same = {
    state: "verified",
    turns: [],
    transcriptRecordId: "f3f6abd4",
    caseRecordId: "f3f6abd4",
    inputDigest: "2d51c5fa",
  } as unknown as T;
  const other = { ...same, transcriptRecordId: "ca0890fd" } as T;
  const cited = { ...same, state: "cited" } as unknown as T;
  // The case record holds it: the Transcript record row goes, the digest stays,
  // and the case record row says it holds the transcript.
  for (const t of [same, cited]) {
    expect(caseHoldsTranscript(t)).toBe(true);
    const labels = transcriptRows(t, w).map(([label]) => label);
    expect(labels).toEqual([w.t("card.pf.input-digest")]);
    expect(caseRecordText("f3f6abd4", t, w)).toBe(
      "f3f6abd4 (holds the transcript)",
    );
  }
  // Another record holds it: both ids, each under its own label.
  expect(caseHoldsTranscript(other)).toBe(false);
  expect(transcriptRows(other, w).map(([label]) => label)).toEqual([
    w.t("card.pf.transcript-record"),
    w.t("card.pf.input-digest"),
  ]);
  expect(caseRecordText("f3f6abd4", other, w)).toBe("f3f6abd4");
  // No transcript: nothing said about holding one.
  const absent = { state: "absent" } as unknown as T;
  expect(caseHoldsTranscript(absent)).toBe(false);
  expect(caseRecordText("f3f6abd4", absent, w)).toBe("f3f6abd4");
});

// capsule-viewer#1079: before it, a case card of a case-set page drew its
// conversation twice, in the spot check's first column and again under "The
// conversation".
it("a case-set page draws each case card's conversation once, in the spot check, with the link to its record (#1079)", async () => {
  const { bundle, options, conversation, record } =
    await sealCaseSetWithTranscript(fixture("outcome-report-bundle.json"));
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, options);
  expand(root);
  const card = open(
    root.querySelector<HTMLElement>(
      `[data-view-conversations] details.conv[data-conversation="${conversation}"]`,
    )!,
  );
  expect(card.querySelector('[data-section="spot-check"]')).not.toBeNull();
  // the transcript's turns, counted: once in the card, in the spot check
  expect(card.querySelectorAll(".chat li.turn")).toHaveLength(
    CASE_SET_MESSAGES.length,
  );
  expect(
    card.querySelectorAll('[data-column="happened"] .chat li.turn'),
  ).toHaveLength(CASE_SET_MESSAGES.length);
  expect(card.querySelector('[data-section="conversation"]')).toBeNull();
  // the link to the record that block carried, above and below the chat
  const links = card.querySelectorAll<HTMLAnchorElement>(
    '[data-column="happened"] a.chat-records',
  );
  expect(links).toHaveLength(2);
  for (const link of links)
    expect(link.getAttribute("href")).toBe(`#${recordAddress(record)}`);
});

// capsule-viewer#1138: no note about zero rule checks, and the singular verb.
it.each([
  [0, null],
  [
    1,
    "1 rule check was not applicable to the conversation and counts as met beside a met rule.",
  ],
  [
    3,
    "3 rule checks were not applicable to the conversation and count as met beside a met rule.",
  ],
])("the did-not-apply note for %i rule checks", async (n, text) => {
  const source = fixture("outcome-report-bundle.json");
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  // a claim left out, with the Result's exclusions accounting for it, is
  // one rule check that did not apply (Result v0 section 3)
  const all = resultDoc.claims as Obj[];
  const dropped = all
    .filter(
      (c) =>
        c.requirement_ref ===
        "grounded_communication.refunds_match_payment_records",
    )
    .slice(0, n);
  expect(dropped).toHaveLength(n);
  const kept = all.filter((c) => !dropped.includes(c));
  const aggregate = resultDoc.aggregate as Obj;
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      aggregate: {
        ...aggregate,
        coverage: {
          ...(aggregate.coverage as Obj),
          excluded_not_applicable: n,
        },
        buckets: rebuildBuckets(kept),
      },
    },
  };
  const { bundle } = await sealEvidenceBundle(source);
  const root = await render(bundle);
  expect(
    root.querySelector('[data-line="not-applicable"]')?.textContent ?? null,
  ).toBe(text);
});

it("numbers the technical details sections in order, with none skipped (#1454 D3)", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const numbers = [...root.querySelectorAll(".td-h .td-n")].map((n) =>
    Number(n.textContent),
  );
  expect(numbers.length).toBeGreaterThan(1);
  expect(numbers).toEqual(numbers.map((_, i) => i + 1));
});

it("says by each rule's label how it was decided (#2995 B)", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  const convs = [...root.querySelectorAll<HTMLElement>(".conv[data-case]")];
  expect(convs.length).toBeGreaterThan(0);
  for (const conv of convs.slice(0, 5)) {
    open(conv);
    for (const row of conv.querySelectorAll<HTMLElement>("tbody tr")) {
      const help = row.querySelector(".vhelp")?.textContent;
      if (help !== undefined)
        expect(help).toMatch(
          /^(The judge (found|could)|A code check found|The records did not settle|A placeholder verdict|The rule did not|This report holds no result)/u,
        );
    }
  }
  expect(root.querySelectorAll(".vhelp").length).toBeGreaterThan(0);
});

// The exceptions table states a share of the conversations only when each
// unit the Result judged is one case (#3496).
const unitsAreCases = (
  claims: readonly (readonly [id: string, cites: readonly string[]])[],
  judged = new Set(claims.map(([id]) => id.split("::")[0]!)),
): boolean => {
  const types = { a: "case_bundle", b: "case_bundle", set: "case_set" };
  const result = {
    records: new Map(
      Object.entries(types).map(([digest, type]) => [
        digest,
        { agentInput: { state: "disclosed", payload: { record_type: type } } },
      ]),
    ),
    claims: claims.map(([id, cites]) => ({
      id,
      type: "requirement",
      evidence: cites.map((digest) => ({ digest })),
    })),
  } as unknown as Parameters<typeof eachUnitIsACase>[0];
  return eachUnitIsACase(result, judged);
};

it("looks only at the conversations the headline counts (#3496)", () => {
  const claims = [
    ["one::x.y", ["a"]],
    // Later only, so the headline does not count it.
    ["two::x.y", ["a", "b"]],
  ] as const;
  expect(unitsAreCases(claims, new Set(["one"]))).toBe(true);
  expect(unitsAreCases(claims)).toBe(false);
});

it("states a share when each unit is one case, a withheld case's too (#3496)", () => {
  expect(
    unitsAreCases([
      ["one::x.y", ["set"]],
      ["one::x.z", ["a", "set"]],
      ["two::x.y", ["b"]],
      // No case record travels for this one.
      ["three::x.y", []],
    ]),
  ).toBe(true);
});

it.each([
  [
    "the case set judged once, as a whole",
    [["set::x.y", ["set", "a", "b"]]] as const,
  ],
  ["the set judged once, no case cited", [["set::x.y", ["set"]]] as const],
  ["one unit over several cases", [["one::x.y", ["a", "b"]]] as const],
  [
    "two units over one case",
    [
      ["one::x.y", ["a"]],
      ["two::x.y", ["a"]],
    ] as const,
  ],
  ["claims that name no conversation", [["x.y", ["a"]]] as const],
])("states no share for %s (#3496)", (_name, claims) => {
  expect(unitsAreCases(claims)).toBe(false);
});

it("keeps the exceptions table and states no share where there is no total (#3496)", () => {
  const pack: Record<string, string> = {
    "lines.col.rule": "Rule",
    "lines.line.missed": "Missed",
    "lines.tile.of.other": "of {n} conversations",
    "front.chip.mock": "Mock judge",
  };
  const t = (key: string) => pack[key] ?? key;
  const node = renderCoreCounts({
    t,
    p: (key: string) => t(key),
  } as unknown as Parameters<typeof renderCoreCounts>[0]);
  document.body.replaceChildren(node);
  const row = (text: string, count: number) => ({
    text,
    id: `row-${text}`,
    count,
    mock: count,
    standIn: 0,
    open: () => undefined,
  });
  fillCoreCounts(
    node,
    { passed: 10, failed: 0, notChecked: 2 },
    [row("B", 1), row("A", 2)],
    null,
  );
  expect(node.hasAttribute("data-exceptions")).toBe(true);
  expect(node.hasAttribute("data-no-share")).toBe(true);
  expect(node.querySelector(".ex-share")).toBeNull();
  expect(
    [...node.querySelectorAll(".counts-failed li")].map((li) => li.textContent),
  ).toEqual(["RuleMissedMock judge", "A2", "B1"]);
});

// actionstate#4141: a list of conversations is in number order, whatever order
// the report lists them in.
it("a list of conversations is by task and trial number in every list", async () => {
  const { bundle } = await sealedOutcomeReportBundle();
  const root = await render(bundle);
  // A rule's list and a reason's list are built when their toggle opens.
  for (const d of root.querySelectorAll<HTMLDetailsElement>("details")) {
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
  }
  const lists = [
    ...root.querySelectorAll<HTMLElement>("[data-conversations-for]"),
  ]
    .map((list) =>
      [...list.querySelectorAll<HTMLElement>("[data-row-case]")].map(
        (row) => row.dataset.rowCase!,
      ),
    )
    .filter((ids) => ids.length > 1);
  expect(lists.length).toBeGreaterThan(0);
  for (const ids of lists) expect(ids).toEqual([...ids].sort(byCaseNumber));
});
