// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  headlineSentence,
  obligationStatus,
  obligationWorst,
  rowStatus,
  sessionStatus,
} from "../src/compliance-view.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { ladderWords } from "./helpers/ladder-pack.js";
import type { ObligationModel, ObligationRowModel } from "../src/compliance.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { renderContractReport } from "../src/contract-report.js";
import {
  caseHref,
  fillPanels,
  recordAddress,
  ruleAddress,
} from "../src/report-levels.js";
import { readCompliancePresentation } from "./helpers/compliance-alias-reader.js";
import {
  buildResultRoot,
  buildVerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { citeCaseBundle } from "./helpers/case-bundle.js";
import {
  CASE_SET_MESSAGES,
  sealCaseSetWithTranscript,
} from "./helpers/case-set-transcript.js";

type Obj = Record<string, unknown>;

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

async function render(bundle: unknown): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

async function sealedComplianceBundle(
  mutate?: (source: Obj) => void,
): Promise<{ bundle: Obj; ids: Record<string, string> }> {
  const source = fixture("compliance-bundle.json");
  mutate?.(source);
  return sealEvidenceBundle(source);
}

// ---------------------------------------------------------------------------
// (a) card selection, after outcome-report/v1
// ---------------------------------------------------------------------------

it("renders the compliance card, not the generic Result page, when eu-ai-act-compliance/v1 opts in", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const page = root.querySelector<HTMLElement>('[data-page="compliance"]')!;
  expect(page).not.toBeNull();
  expect(page.classList.contains("cc")).toBe(true);
  // The card keeps its own frame inside the page (capsule-viewer#60).
  expect(root.classList.contains("cv-shell-chrome")).toBe(true);
  expect(root.querySelector('[data-page="result"]')).toBeNull();
  // The core's verification section opens L2, the page's last region
  // (presentation contract section 9.1).
  // Behind the first screen's fold (actionstate#3307).
  expect(
    root
      .querySelector(".cv-first-body")!
      .lastElementChild!.getAttribute("data-region"),
  ).toBe("L2");
  expect(root.querySelector('[data-region="L2-core"]')!.firstElementChild).toBe(
    root.querySelector('[data-page="verification"]')!.closest("[data-checked]"),
  );
});

it("eu-ai-act-compliance/v1 present but not enabled falls back to the generic Result page", async () => {
  const { bundle } = await sealedComplianceBundle((source) => {
    ((source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj).enabled =
      false;
  });
  const root = await render(bundle);
  expect(root.querySelector('[data-page="result"]')).not.toBeNull();
  expect(root.querySelector('[data-page="compliance"]')).toBeNull();
});

// ---------------------------------------------------------------------------
// (b) scoped stylesheet, no external reference anywhere
// ---------------------------------------------------------------------------

it("the card's styles are scoped under .cc and the page carries no external reference", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const style = root.querySelector('[data-page="compliance"] style')!;
  expect(style.textContent).toContain(".cc ");
  expect(style.textContent).not.toMatch(/(^|[^.\w-])body\s*\{/);
  expect(root.innerHTML).not.toMatch(/https?:\/\//);
  expect(root.querySelectorAll("img, script, link, iframe")).toHaveLength(0);
});

// ---------------------------------------------------------------------------
// (c) section content
// ---------------------------------------------------------------------------

function open(details: Element): HTMLElement {
  (details as HTMLDetailsElement).open = true;
  details.dispatchEvent(new Event("toggle"));
  return details as HTMLElement;
}

/** Toggle 1 on every test row: builds each session list; then toggle 2 on every session's card (#963), building its body. */
function expand(root: HTMLElement): HTMLElement {
  for (const line of root.querySelectorAll(
    'details[data-level="1"].line, details[data-level="1"].rx',
  ))
    open(line);
  for (const card of root.querySelectorAll("details[data-case-card]"))
    open(card);
  return root;
}

it("each test row carries its population, exceptions and not-evaluable counts, in plain words", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const art50f = root.querySelector<HTMLElement>(
    'tr[data-criterion="art50.disclosure_before_first_turn"]',
  )!;
  expect(art50f.textContent).toContain("Could not be checked");
  expect(art50f.dataset.population).toBe("2");
  expect(art50f.dataset.exceptions).toBe("0");
  expect(art50f.dataset.notEvaluable).toBe("2");
  expect(
    art50f.querySelectorAll("td")[1]!.querySelector(".nv")!.textContent,
  ).toBe("2 conversations");
});

it("two levels: a test opens (toggle 1) into its sessions, each naming every test with its result and tier; toggle 2 holds the proofs; nothing deeper", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  // closed, no session's card body is built
  expect(
    root.querySelector('details[data-session]:not([data-body="pending"])'),
  ).toBeNull();
  expand(root);
  // a test's level-1 toggle lists its sessions as compact rows that link to
  // the session's one card, in All obligations' conversation list
  // (capsule-viewer#801): the level-2 toggle of its case (#963), inside no
  // other toggle
  const row = root.querySelector<HTMLElement>(
    'tr.x-detail [data-row-case="tau2:airline:task-0:trial-0"]',
  )!;
  const detail = row.closest<HTMLElement>("tr.x-detail")!;
  expect(
    root.querySelector<HTMLDetailsElement>(
      `details.rx:has(> summary[aria-controls="${detail.id}"])`,
    )!.dataset.level,
  ).toBe("1");
  // from a rule's list, the link lands on the card's row for that rule (#1281)
  expect(row.querySelector("a")!.getAttribute("href")).toBe(
    caseHref(
      "tau2:airline:task-0:trial-0",
      row.dataset.ruleResult ?? "no rule",
    ),
  );
  const session = root.querySelector<HTMLElement>(
    '[data-view-conversations] details[data-session="tau2:airline:task-0:trial-0"]',
  )!;
  expect(session.dataset.level).toBe("2");
  // The only toggle around it is the first screen's fold (actionstate#3307).
  expect(
    session.parentElement!.closest("details:not([data-first-fold])"),
  ).toBeNull();
  const blocks = session.querySelectorAll<HTMLElement>("[data-crit]");
  expect(blocks).toHaveLength(5);
  const judgedBlock = session.querySelector<HTMLElement>(
    '[data-crit="art5.no_manipulation_or_deception"]',
  )!;
  expect(
    judgedBlock.querySelector("[data-tier]")!.getAttribute("data-tier"),
  ).toBe("judged");
  // the test's name is shown, not only carried in an attribute
  expect(
    judgedBlock.querySelector(".tname")!.textContent!.length,
  ).toBeGreaterThan(0);
  expect(judgedBlock.querySelector(".tname")!.textContent).not.toBe(
    "art5.no_manipulation_or_deception",
  );
  const recomputedBlock = session.querySelector<HTMLElement>(
    '[data-crit="art50.disclosure_before_first_turn"]',
  )!;
  expect(recomputedBlock.textContent).toContain("recomputed");
  // the spot check and the conversation, in place in the card (#963): no
  // toggle inside it. The session's proofs are not in the card: record ids
  // and digests are in the report's Proofs, under the trust section (#594, V5).
  expect(session.querySelectorAll("details")).toHaveLength(0);
  const inner = session.querySelectorAll<HTMLElement>("[data-section]");
  expect([...inner].map((d) => d.dataset.section)).toEqual([
    "spot-check",
    "conversation",
  ]);
  expect(session.querySelector("details.proofs")).toBeNull();
  expect(session.textContent).not.toMatch(/[0-9a-f]{16}/u);
  const reportProofs = open(
    root.querySelector(
      '[data-section="report-proofs"] details[data-level="2"]',
    )!,
  );
  expect(
    reportProofs.querySelector(
      '[data-session-proofs="tau2:airline:task-0:trial-0"] [data-check-it]',
    )!.textContent,
  ).toContain("tau2:airline:task-0:trial-0");
});

it("findings render beside their test row for a not-met row with a finding template, never for disclosure_before_first_turn", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  expect(root.querySelector('[data-finding="F-01"]')).not.toBeNull();
  expect(root.querySelector('[data-finding="F-02"]')).not.toBeNull();
  expect(root.querySelectorAll("[data-finding]")).toHaveLength(2); // F-03/F-04 rows have zero not-met sessions here
  expect(
    root.querySelector(
      'tr[data-criterion="art50.disclosure_before_first_turn"] [data-finding]',
    ),
  ).toBeNull();
});

it("an obligation the producer does not map shows its sealed test id, not in italics", async () => {
  const { bundle } = await sealedComplianceBundle((source) => {
    const ext = (source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj;
    ext.obligations = (ext.obligations as Obj[]).filter(
      (o) => o.key !== "art5",
    );
  });
  const root = await render(bundle);
  const group = root.querySelector<HTMLElement>(
    '[data-rows="summary"] tbody[data-obligation-group="art5"]',
  )!;
  expect(group).not.toBeNull();
  expect(group.querySelector('[data-source="producer"]')).toBeNull();
});

it("a session without a transcript in the bundle says so, and names the case record", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = expand(await render(bundle));
  expect(root.querySelector("details[data-session]")).not.toBeNull();
  const tx = root.querySelector<HTMLElement>('[data-transcript="absent"]')!;
  expect(tx.textContent).toContain("not in this file");
});

it("population counts only the sessions a test has a sealed result for", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const row = root.querySelector<HTMLElement>(
    'tr[data-criterion="art26.allowed_action_rules"]',
  )!;
  expect(row.dataset.population).toBe("1");
});

it("the report's proofs (method, what ran) sit in one level-2 toggle at the foot, built on first open", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const proofs = root.querySelector<HTMLElement>(
    '[data-section="report-proofs"] details[data-level="2"]',
  )!;
  expect(proofs.querySelector('[data-section="methodology"]')).toBeNull();
  open(proofs);
  for (const section of ["obligation-detail", "quality", "methodology"])
    expect(proofs.querySelector(`[data-section="${section}"]`)).not.toBeNull();
  // The bundle digest and checkpoint moved to Technical details, the page's last section (#693).
  expect(
    proofs.querySelector('[data-section="verification-details"]'),
  ).toBeNull();
  // The fingerprint leads the section, with its Copy button (actionstate#3307).
  expect(
    root.querySelector("[data-technical-details] [data-overview]")!.textContent,
  ).toContain("Fingerprint");
});

// ---------------------------------------------------------------------------
// true two levels; nothing checked never reads as a pass
// ---------------------------------------------------------------------------

it("true two levels: no toggle sits inside more than one toggle, a level-1 never holds a level-1, and a level-2 holds none", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = expand(await render(bundle));
  for (const proofs of root.querySelectorAll('details[data-level="2"]'))
    open(proofs);
  const all = [
    ...root.querySelectorAll<HTMLElement>('[data-page="compliance"] details'),
  ];
  expect(all.length).toBeGreaterThan(4);
  for (const details of all) {
    let ancestors = 0;
    for (let a = details.parentElement; a !== null; a = a.parentElement)
      if (a.tagName === "DETAILS") ancestors += 1;
    expect(ancestors).toBeLessThanOrEqual(1);
    if (details.dataset.level === "1")
      expect(details.querySelector('details[data-level="1"]')).toBeNull();
    if (details.dataset.level === "2")
      expect(details.querySelector("details")).toBeNull();
  }
});

/** Every claim of these tests reads not_evaluable (buckets rebuilt to match). */
function undecide(source: Obj, refs: readonly string[]): void {
  const result = (source.disclosures as Obj).result as Obj;
  const doc = result.agent_input as Obj;
  const template = (doc.claims as Obj[]).find(
    (c) => c.verdict === "not_evaluable",
  )!;
  const claims = (doc.claims as Obj[]).map((c) =>
    refs.includes(c.requirement_ref as string)
      ? {
          ...c,
          verdict: "not_evaluable",
          sufficiency: template.sufficiency,
          presentation: {
            ...(c.presentation as Obj),
            status: (template.presentation as Obj).status,
          },
        }
      : c,
  );
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
  };
  for (const c of claims) buckets[c.verdict as string]!.push(c.id as string);
  result.agent_input = {
    ...doc,
    claims,
    aggregate: { ...(doc.aggregate as Obj), buckets },
  };
}

it("an obligation is a group heading with no tally; its tests, every result undecided, say why in a neutral tone, never '0 Not met'", async () => {
  const { bundle } = await sealedComplianceBundle((source) =>
    undecide(source, [
      "art50.disclosure_before_first_turn",
      "art50.disclosure_clear_or_obvious",
    ]),
  );
  const root = await render(bundle);
  // contract-report/v1 section 2: the obligation is a group heading, and
  // no tally sums its tests' sessions
  const group = root.querySelector<HTMLElement>(
    'tbody[data-obligation-group="art50"]',
  )!;
  expect(group.querySelector('tr[data-obligation="art50"] .st')).toBeNull();
  const tests = [...group.querySelectorAll<HTMLElement>("tr.test")];
  expect(tests).toHaveLength(2);
  for (const test of tests) {
    const pill = test.querySelector<HTMLElement>(".st")!;
    // A code check could not check the first; a judge could not decide the other (#2995 B).
    expect(pill.textContent).toBe(
      test.dataset.criterion === "art50.disclosure_before_first_turn"
        ? "Could not be checked"
        : "Could not decide",
    );
    expect(pill.classList.contains("ne")).toBe(true);
  }
  expect(group.textContent).not.toMatch(/Met in \d/u);
  // a test every session met still reads clean
  const clean = [
    ...root.querySelectorAll<HTMLElement>(
      'tbody[data-obligation-group="art26"] tr.test .st',
    ),
  ].map((pill) => pill.textContent);
  expect(clean).toContainEqual(
    expect.stringMatching(/^Met in (\d+) of \1 conversations?$/u),
  );
  expect(clean).not.toContain("0 Not met");
});

it("an unknown severity gets no colour of its own, never 'medium'", async () => {
  const { bundle } = await sealedComplianceBundle((source) => {
    const ext = (source.extensions as Obj)["eu-ai-act-compliance/v1"] as Obj;
    const art5 = (ext.obligations as Obj[]).find((o) => o.key === "art5")!;
    ((art5.rows as Obj[])[0]!.finding as Obj).severity = "Critical";
  });
  const root = await render(bundle);
  const sev = root.querySelector<HTMLElement>('[data-finding="F-01"] .sev')!;
  expect(sev.className).toBe("sev");
  expect(sev.textContent).toBe("Critical");
});

/** A row whose counted conversations are s0, s1, ... in the order met, not met, undecided, unverified. */
function row(over: Partial<ObligationRowModel>): ObligationRowModel {
  let next = 0;
  const ids = (n = 0): string[] =>
    Array.from({ length: n }, () => `s${next++}`);
  const sessionsByVerdict: ObligationRowModel["sessionsByVerdict"] = new Map([
    ["met", ids(over.metCount)],
    ["not_met", ids(over.notMetCount)],
    ["not_evaluable", ids(over.notEvaluableCount)],
    ["unverified", ids(over.unverifiedCount)],
  ]);
  return {
    byTier: [],
    criterionId: "x.y",
    name: "X",
    producerName: false,
    wording: { text: "", source: "unstated" },
    tier: "not stated",
    metCount: 0,
    notMetCount: 0,
    notEvaluableCount: 0,
    notApplicableCount: 0,
    outOfScopeCount: 0,
    notYetInForceCount: 0,
    unverifiedCount: 0,
    sessionsByVerdict,
    ...over,
  };
}

function obligationOf(rows: ObligationRowModel[]): ObligationModel {
  return {
    key: "x",
    mapped: true,
    article: "Art X",
    title: "X",
    plain: "",
    judgedTerms: [],
    applicability: { status: "in_force", note: "" },
    method: "",
    rows,
  } as ObligationModel;
}

it("'Met in' in the ok tone only when every test was met by some session: one test met and one undecided everywhere is neutral, and says how many could not be checked", () => {
  const met = row({ criterionId: "x.a", metCount: 3 });
  const undecided = row({ criterionId: "x.b", notEvaluableCount: 3 });
  expect(obligationStatus(obligationOf([met, undecided]))).toEqual({
    cls: "ne",
    text: "Met in 0 of 3 conversations · 1 of 2 requirements could not be checked",
  });
  expect(obligationStatus(obligationOf([met, met]))).toEqual({
    cls: "ok",
    text: "Met in 3 of 3 conversations",
  });
  // exceptions beside a test nobody could check say both
  const exc = row({ criterionId: "x.c", metCount: 1, notMetCount: 2 });
  expect(obligationStatus(obligationOf([exc, undecided]))).toEqual({
    cls: "exc",
    text: "2 Not met · 1 of 2 requirements could not be checked",
  });
  // a future obligation's pill says nothing about timing
  const future = {
    ...obligationOf([met]),
    applicability: { status: "future", note: "Applies 2027" },
  } as ObligationModel;
  expect(obligationStatus(future)).toEqual({
    cls: "ok",
    text: "Met in 3 of 3 conversations",
  });
});

it("a test every session failed is an exception, not 'could not be checked': metCount===0 alone never means unchecked", () => {
  const allNotMet = row({ criterionId: "x.a", notMetCount: 2 });
  const met = row({ criterionId: "x.b", metCount: 1 });
  expect(obligationStatus(obligationOf([allNotMet, met]))).toEqual({
    cls: "exc",
    text: "2 Not met",
  });
});

it("a claim that failed verification or whose evidence is missing is never an exception, and never lets a test read clean in the ok tone", () => {
  const unverifiedOnly = row({ unverifiedCount: 2 });
  for (const words of [DEFAULT_WORDS.groups, ladderWords("groups")]) {
    const status = rowStatus(unverifiedOnly, words);
    expect(status.cls).toBe("ne");
    expect(status.text).not.toMatch(/Not met/iu);
    expect(status.text).toBe(
      "Could not be verified (failed verification or evidence missing)",
    );
  }
  const metAndUnverified = row({ metCount: 2, unverifiedCount: 1 });
  const status = rowStatus(metAndUnverified, DEFAULT_WORDS.groups);
  expect(status.cls).toBe("ne");
  expect(status.note).toContain("1 could not be verified");
  expect(obligationStatus(obligationOf([metAndUnverified]))).toEqual({
    cls: "ne",
    text: "Met in 2 of 3 conversations · 1 result could not be verified",
  });
});

it("an obligation reads 'Not yet in force' only when every test is wholly later; a failed verification in force is never hidden behind it (Result v0 section 4.3)", () => {
  const allLater = row({ criterionId: "x.a", notYetInForceCount: 2 });
  const allUnverified = row({ criterionId: "x.b", unverifiedCount: 2 });
  expect(obligationStatus(obligationOf([allLater]))).toEqual({
    cls: "na",
    text: "Not yet in force",
  });
  // the in-force test whose claims all failed verification is the status
  expect(obligationStatus(obligationOf([allLater, allUnverified]))).toEqual({
    cls: "ne",
    text: "Could not be checked",
  });
});

it("a wholly later test is not counted as one that could not be checked", () => {
  const allLater = row({ criterionId: "x.a", notYetInForceCount: 2 });
  const clean = row({ criterionId: "x.b", metCount: 2 });
  expect(obligationStatus(obligationOf([allLater, clean]))).toEqual({
    cls: "ok",
    text: "Met in 2 of 2 conversations",
  });
});

it("a producer's not-evaluable note never masks an actually-unverified row: the note is shown only when a test was really not evaluable", () => {
  const unverifiedWithStaleNote = row({
    unverifiedCount: 2,
    notEvaluableNote: "Not evaluable against the agent on legacy data.",
  });
  const status = rowStatus(unverifiedWithStaleNote, DEFAULT_WORDS.groups);
  expect(status.text).toContain("Could not be verified");
  expect(status.note ?? "").not.toContain("Not evaluable against the agent");
  expect(status.producerNote).toBeUndefined();
  const actuallyNotEvaluable = row({
    notEvaluableCount: 2,
    notEvaluableNote: "Not evaluable against the agent on legacy data.",
  });
  const real = rowStatus(actuallyNotEvaluable, DEFAULT_WORDS.groups);
  expect(real.note).toBe("Not evaluable against the agent on legacy data.");
  expect(real.producerNote).toBe(true);
});

it("a session whose claim cites evidence the bundle does not hold is counted apart from the exceptions, with no finding", async () => {
  const { bundle } = await sealedComplianceBundle((source) => {
    const result = (source.disclosures as Obj).result as Obj;
    const doc = result.agent_input as Obj;
    for (const claim of doc.claims as Obj[])
      if (
        (claim.requirement_ref as string) ===
          "art5.no_manipulation_or_deception" &&
        claim.verdict === "not_met"
      ) {
        const missing = { digest_alg: "SHA-256", digest: "e".repeat(64) };
        claim.evidence = [...(claim.evidence as Obj[]), missing];
        (claim.presentation as Obj).evidence = claim.evidence;
      }
  });
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const tr = root.querySelector<HTMLElement>(
    'tr[data-criterion="art5.no_manipulation_or_deception"]',
  )!;
  expect(tr.dataset.exceptions).toBe("0");
  expect(tr.querySelector("[data-finding]")).toBeNull();
  const pill = tr.querySelector<HTMLElement>(".st")!;
  expect(pill.textContent).not.toMatch(/^[1-9][0-9]* Not met/u);
  expect(pill.classList.contains("ne")).toBe(true);
  expect(tr.textContent).toContain("could not be verified");
});

it("a passed requirement says in how many of the conversations it applied to it was met, never out of the ones it did not apply to (#3994)", () => {
  const w = DEFAULT_WORDS.groups;
  expect(rowStatus(row({ metCount: 1 }), w).text).toBe(
    "Met in 1 of 1 conversation",
  );
  expect(
    rowStatus(row({ metCount: 2, notEvaluableCount: 1, outOfScopeCount: 4 }), w)
      .text,
  ).toBe("Met in 2 of 3 conversations");
  // nothing was met: no "Met in"
  for (const none of [
    row({ outOfScopeCount: 2 }),
    row({ notEvaluableCount: 2 }),
    row({ metCount: 1, notMetCount: 1 }),
  ])
    expect(rowStatus(none, w).text).not.toMatch(/Met in/u);
  expect(obligationStatus(obligationOf([row({ outOfScopeCount: 2 })]))).toEqual(
    { cls: "na", text: rowStatus(row({ outOfScopeCount: 2 }), w).text },
  );
});

it("a test or obligation with no result at all never falls through to a pass wording", () => {
  const empty: ObligationRowModel = {
    byTier: [],
    criterionId: "x.y",
    name: "X",
    producerName: false,
    wording: { text: "", source: "unstated" },
    tier: "not stated",
    metCount: 0,
    notMetCount: 0,
    notEvaluableCount: 0,
    notApplicableCount: 2,
    outOfScopeCount: 0,
    notYetInForceCount: 0,
    unverifiedCount: 0,
    sessionsByVerdict: new Map(),
  };
  for (const words of [DEFAULT_WORDS.groups, ladderWords("groups")]) {
    const status = rowStatus(empty, words);
    expect(status.cls).toBe("ne");
    expect(status.text).not.toMatch(/Met in|Established/u);
  }
  const obligation = {
    key: "x",
    mapped: true,
    article: "Art X",
    title: "X",
    plain: "",
    judgedTerms: [],
    applicability: { status: "in_force", note: "" },
    method: "",
    rows: [empty],
  } as ObligationModel;
  expect(obligationStatus(obligation)).toEqual({
    cls: "ne",
    text: "Could not be checked",
  });
});

// ---------------------------------------------------------------------------
// dating: the obligations card dates a session the way the outcome card does
// (a backfilled case record by its source's own time, labelled "source
// says"), never by the day its reports were sealed alone
// ---------------------------------------------------------------------------

/** Cites one case record per conversation, as the outcome card's tests do. */
function withCaseRecords(
  source: Obj,
  fields: (conversationId: string, index: number) => Obj,
): void {
  const result = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  const records = source.records as Obj[];
  const root = records.find((r) => r.capsule_id === "result")!;
  const references = root.references as Obj[] | undefined;
  const seen = new Map<string, string>();
  for (const claim of result.claims as Obj[]) {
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
      references?.push({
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
  timestamp: "2026-10-20T10:00:00Z",
  provenance_mode: {
    mode: "backfilled",
    source_ref: {
      type: "tau2-simulation",
      digest_alg: "SHA-256",
      digest: "0".repeat(64),
    },
    source_asserted_at: sourceAssertedAt,
    import_batch: "tau2-airline-replay-2025-09",
    imported_at: "2026-10-20T10:00:00Z",
    time_rung: "self_attested",
  },
});

/** The first session's proofs, in the report's opened level-2 Proofs, and that Proofs' methodology part. */
function datingParts(root: HTMLElement): {
  header: string;
  sessionProofs: HTMLElement;
  method: HTMLElement;
} {
  expand(root);
  const session = root.querySelector<HTMLElement>("details[data-session]")!;
  const reportProofs = open(
    root.querySelector(
      '[data-section="report-proofs"] details[data-level="2"]',
    )!,
  );
  const sessionProofs = reportProofs.querySelector<HTMLElement>(
    `[data-session-proofs="${session.dataset.session}"]`,
  )!;
  return {
    header: root.querySelector(".hd .sub:not(.headline)")!.textContent!,
    sessionProofs,
    method: reportProofs.querySelector<HTMLElement>(
      '[data-section="methodology"]',
    )!,
  };
}

it("dating: a backfilled session is dated by its source's own time, labelled 'source says', with the import and sealed days beside it", async () => {
  const { bundle } = await sealedComplianceBundle((source) =>
    withCaseRecords(source, (_, i) =>
      BACKFILLED(`2025-09-0${i + 3}T16:06:37Z`),
    ),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
  const { header, sessionProofs, method } = datingParts(root);
  // the header's period is the sessions' own dates, never "judged" on them
  expect(header).toMatch(/ · 2025-09-03( – 2025-09-0\d)?$/);
  expect(header).not.toContain("judged 2025");
  const dated = sessionProofs.querySelector<HTMLElement>("[data-dated]")!;
  expect(dated.dataset.dated).toBe("source");
  expect(dated.textContent).toMatch(
    /^2025-09-0\dT16:06:37Z: source says \(backfilled record; the source's own timestamp, self-attested\)$/,
  );
  expect(sessionProofs.querySelector("[data-imported]")!.textContent).toBe(
    "2026-10-20T10:00:00Z",
  );
  expect(sessionProofs.querySelector("[data-sealed]")!.textContent).toBe(
    "2026-09-23",
  );
  expect(method.querySelector("[data-period]")!.textContent).toMatch(
    /^2025-09-03( – 2025-09-0\d)?$/,
  );
  // "Report sealed" is the Result's own seal time, not the judged day (#834).
  expect(method.querySelector("[data-sealed]")!.textContent).toBe(
    "2026-09-14 (UTC)",
  );
  const note = method.querySelector<HTMLElement>("[data-date-note]")!;
  expect(note.dataset.dateNote).toBe("source");
  expect(note.textContent).toContain(
    'Dates are the source\'s own timestamps for backfilled records ("source says")',
  );
  expect(note.textContent).toContain(
    "self-attested: carrying it does not make it witnessed",
  );
});

it("dating: with no case record cited, a session keeps the day its reports were sealed under and the page adds no date note", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const { header, sessionProofs, method } = datingParts(root);
  expect(header).toMatch(/ · judged 2026-09-23$/);
  expect(sessionProofs.querySelector("[data-dated]")).toBeNull();
  expect(sessionProofs.querySelector("[data-sealed]")!.textContent).toBe(
    "2026-09-23",
  );
  expect(method.querySelector("[data-period]")!.textContent).toBe("2026-09-23");
  // The Result's own seal date, on every page (#834, u338).
  expect(method.querySelector("[data-sealed]")!.textContent).toBe(
    "2026-09-14 (UTC)",
  );
  expect(method.querySelector("[data-date-note]")).toBeNull();
});

it("each session offers a spot check: one three-column card per test with a claim, the same tests the session lists", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  expand(root);
  const session = root.querySelector<HTMLElement>("details[data-session]")!;
  const toggle = session.querySelector<HTMLElement>(
    '[data-section="spot-check"]',
  )!;
  const cards = toggle.querySelectorAll<HTMLElement>("article.sc-card");
  expect(cards).toHaveLength(1);
  const card = cards[0]!;
  expect(card.querySelectorAll("[data-column=happened]")).toHaveLength(1);
  const listed = [
    ...session.querySelectorAll<HTMLElement>(".ck[data-crit]"),
  ].map((c) => c.dataset.crit);
  const rows = [
    ...card.querySelectorAll<HTMLElement>("[data-column=criterion]"),
  ];
  expect(rows.length).toBeGreaterThan(0);
  for (const row of rows) {
    expect(listed).toContain(row.dataset.spotRule);
    expect(
      card.querySelector(
        `[data-column=verdict][data-spot-rule="${row.dataset.spotRule}"] .pill`,
      ),
    ).not.toBeNull();
  }
});

// ---------------------------------------------------------------------------
// The Terms Pack canvas (capsule-viewer#172): the headline sentence, the
// derived worst line per obligation, the CORE identity line
// ---------------------------------------------------------------------------

it("opens with one sentence of whole-number session counts, and each obligation carries a derived worst line", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const headline = root.querySelector<HTMLElement>('[data-headline="groups"]')!;
  expect(headline).not.toBeNull();
  // Two sessions in the fixture, each with a not-met test.
  expect(headline.textContent).toBe(
    "0 of 2 conversations met every requirement that applied to them. 2 did not meet at least one.",
  );
  expect(headline.textContent).not.toMatch(/%|percent/u);
  const worst = [...root.querySelectorAll<HTMLElement>("[data-worst]")];
  expect(worst.length).toBe(
    root.querySelectorAll("tr.ob[data-obligation]").length,
  );
  const first = worst[0]!;
  expect(first.dataset.worst).toBe("not_met");
  expect(first.textContent).toBe(
    "worst: not met, 1 of 2 conversations · derived",
  );
});

it("a session's status: not met beats unverified beats undecided, and no test that applied is its own count", () => {
  const test = (verdict: string) => ({ verdict }) as never;
  const session = (...verdicts: string[]) =>
    ({ tests: verdicts.map(test) }) as never;
  expect(sessionStatus(session("met", "not_met", "not_evaluable"))).toBe(
    "missed",
  );
  expect(sessionStatus(session("met", "failed", "not_evaluable"))).toBe(
    "unverified",
  );
  expect(sessionStatus(session("met", "not_evaluable"))).toBe("undecided");
  expect(sessionStatus(session("met", "not_applicable"))).toBe("met");
  expect(
    sessionStatus(
      session("not_applicable", "out_of_scope", "not_yet_in_force"),
    ),
  ).toBe("nothing-applied");
});

it("a session whose only applicable tests are informational reads none-counted, never nothing applied (#1044)", () => {
  const tierOf = (_ref: string | undefined, id: string) =>
    id.startsWith("info") ? "informational" : "must_have";
  const test = (id: string, verdict: string) =>
    ({ criterionId: id, verdict }) as never;
  const status = (...tests: [string, string][]) =>
    sessionStatus(
      { tests: tests.map(([id, v]) => test(id, v)) } as never,
      tierOf,
    );
  // A result for an informational test beside a must-have that did not apply.
  for (const verdict of ["met", "not_met", "not_evaluable", "failed"])
    expect(status(["must", "not_applicable"], ["info", verdict])).toBe(
      "none-counted",
    );
  expect(status(["must", "out_of_scope"], ["info", "not_met"])).toBe(
    "none-counted",
  );
  // No informational result: nothing applied, as before.
  expect(status(["must", "not_applicable"], ["info", "not_applicable"])).toBe(
    "nothing-applied",
  );
  expect(status(["must", "not_applicable"], ["info", "out_of_scope"])).toBe(
    "nothing-applied",
  );
  // A test not yet in force is outside the population, informational or not.
  expect(
    status(["must", "not_yet_in_force"], ["info", "not_yet_in_force"]),
  ).toBe("nothing-applied");
  // A must-have that applied decides, whatever the informational test said.
  expect(status(["must", "met"], ["info", "not_met"])).toBe("met");
  expect(status(["must", "not_met"], ["info", "met"])).toBe("missed");
  expect(status(["must", "not_evaluable"], ["info", "met"])).toBe("undecided");
  // Without a contract an informational test is just a test.
  expect(
    sessionStatus({
      tests: [test("must", "not_applicable"), test("info", "met")],
    } as never),
  ).toBe("met");
});

it("the groups headline counts a none-counted session on its own, in Sherlock2's words", () => {
  const tierOf = (_ref: string | undefined, id: string) =>
    id.startsWith("info") ? "informational" : "must_have";
  const session = (...tests: [string, string][]) => ({
    tests: tests.map(([criterionId, verdict]) => ({ criterionId, verdict })),
  });
  const model = {
    totalSessions: 3,
    sessions: [
      session(["must", "met"]),
      session(["must", "not_applicable"], ["info", "not_met"]),
      session(["must", "not_applicable"], ["info", "not_applicable"]),
    ],
  } as never;
  const sentence = headlineSentence(model, DEFAULT_WORDS.groups, tierOf);
  expect(sentence).toContain(
    "1 had only informational requirements that applied.",
  );
  expect(sentence).toContain("1 had no requirement that applied.");
  expect(sentence).toMatch(/^1 of 3 conversations met every requirement/u);
});

// #1059: the card's pill reads the session as the headline does.
describe("an EU session card for a session whose only applicable tests are informational (#1059)", () => {
  const ids = [
    "art5.no_manipulation_or_deception",
    "art50.disclosure_before_first_turn",
    "art50.disclosure_clear_or_obvious",
    "art26.allowed_action_rules",
    "art26.consequential_actions_vs_instructions",
  ];
  const contractOf = (informational: string[]) => {
    const text = JSON.stringify({
      id: "eu-ai-act-obligations",
      version: "0.1.0",
      requirements: ids.map((id) => ({
        id,
        tier: informational.includes(id) ? "informational" : "must_have",
      })),
    });
    return {
      text,
      sha256: createHash("sha256").update(text).digest("hex"),
    };
  };
  // One session's claims all met: the claim without evidence (a GAP, so
  // not evaluable) is dropped and the rest are set to met, so its raw count
  // reads "0 Not met", the pill the page drew for a met session.
  const allMet = (task: string) => (source: Obj) => {
    const result = (source.disclosures as Obj).result as Obj;
    const input = result.agent_input as { claims: Obj[]; aggregate: unknown };
    input.claims = input.claims.filter(
      (c) => !(c.id as string).includes(`${task}:`) || c.sufficiency !== "GAP",
    );
    for (const claim of input.claims)
      if ((claim.id as string).includes(`${task}:`)) claim.verdict = "met";
    // The sealed counts say what the claims say.
    const aggregate = input.aggregate as {
      coverage: Obj;
      buckets: Record<string, string[]>;
    };
    for (const verdict of Object.keys(aggregate.buckets))
      aggregate.buckets[verdict] = input.claims
        .filter((c) => c.verdict === verdict)
        .map((c) => c.id as string);
    aggregate.coverage.evaluated_population = input.claims.length;
  };
  async function cards(
    informational: string[],
    mutate?: (source: Obj) => void,
  ): Promise<Record<string, HTMLElement>> {
    const { bundle } = await sealedComplianceBundle(mutate);
    const root = document.createElement("main");
    // Depth L2 opens every toggle, the session cards' folds included.
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      contract: contractOf(informational),
    });
    return Object.fromEntries(
      [...root.querySelectorAll<HTMLElement>("[data-session]")].map((card) => [
        card.dataset.session!,
        card,
      ]),
    );
  }
  const pills = (card: HTMLElement) =>
    [...card.querySelectorAll<HTMLElement>(".conv-h .pill")].map(
      (p) => `${p.dataset.pill}: ${p.textContent}`,
    );
  const both = "tau2:airline:task-0:trial-0";
  const second = "tau2:airline:task-1:trial-0";

  it("counts, on a clean conversation, the requirements it met of those that applied (#3994)", async () => {
    const card = (await cards([], allMet("task-1")))[second]!;
    expect(pills(card)).toEqual(["ok: Met in 3 of 3 requirements"]);
    // An informational requirement decides nothing, so it is not counted.
    const one = (await cards([ids[0]!], allMet("task-1")))[second]!;
    expect(pills(one)).toEqual(["ok: Met in 2 of 2 requirements"]);
  });

  it("reads only informational requirements applied, whatever the raw verdicts: not met, then met", async () => {
    // task-0 holds an informational not met, task-1 (set to met) none.
    const sessions = await cards(ids, allMet("task-1"));
    for (const id of [both, second]) {
      const card = sessions[id]!;
      expect(pills(card), id).toEqual([
        "informational: only informational requirements applied",
      ]);
      expect(card.querySelector(".conv-h .pill")!.className).toContain("na");
      // No requirement named beside the pill, and no raw count.
      expect(card.querySelector(".cwhy")!.textContent).toBe("");
      expect(card.textContent).not.toMatch(/\d+ Not met|0 Not met/u);
      // The tests keep their own verdicts, read in the opened body.
      expect(
        card.querySelectorAll("[data-crit-verdict]").length,
        id,
      ).toBeGreaterThan(0);
    }
    expect(
      [...sessions[both]!.querySelectorAll("[data-crit-verdict]")].some(
        (box) => (box as HTMLElement).dataset.critVerdict === "not_met",
      ),
    ).toBe(true);
  });

  it("reads so also when the contract holds a must-have requirement that did not apply to the session", async () => {
    // art26.allowed_action_rules is a must-have: it applies to task-0 (met)
    // and has no test in task-1, whose other tests are all informational.
    const text = JSON.stringify({
      id: "eu-ai-act-obligations",
      version: "0.1.0",
      requirements: ids.map((id) => ({
        id,
        tier:
          id === "art26.allowed_action_rules" ? "must_have" : "informational",
      })),
    });
    const { bundle } = await sealedComplianceBundle();
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      contract: {
        text,
        sha256: createHash("sha256").update(text).digest("hex"),
      },
    });
    expect(
      root.querySelector('[data-headline="groups"]')!.textContent,
    ).toContain("1 had only informational requirements that applied.");
    const pillOf = (task: string) =>
      root.querySelector<HTMLElement>(
        `[data-session="tau2:airline:${task}:trial-0"] .conv-h .pill`,
      )!.dataset.pill;
    expect(pillOf("task-1")).toBe("informational");
    // task-0's must-have applied: its card keeps the raw pill.
    expect(pillOf("task-0")).not.toBe("informational");
  });

  it("agrees with the headline's none-counted reading", async () => {
    const { bundle } = await sealedComplianceBundle();
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      contract: contractOf(ids),
    });
    expect(
      root.querySelector('[data-headline="groups"]')!.textContent,
    ).toContain("2 had only informational requirements that applied.");
  });

  it("a session with an applicable must-have requirement keeps today's pill", async () => {
    // art5 alone informational: both sessions still have must-have tests.
    const mixed = await cards([ids[0]!]);
    expect(pills(mixed[both]!)).toEqual(["exceptions: 1 Not met"]);
    expect(pills(mixed[second]!)).toEqual(["exceptions: 1 Not met"]);
    // Without a contract the card reads raw verdicts, as before.
    const { bundle } = await sealedComplianceBundle();
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, { depth: "L2" });
    expect(
      [...root.querySelectorAll<HTMLElement>("[data-session] .conv-h .pill")]
        .map((p) => p.dataset.pill)
        .sort(),
    ).toEqual(["exceptions", "exceptions"]);
  });
});

it("the CORE identity line states only what the Result carries", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const kicker = root.querySelector<HTMLElement>("[data-core-kicker]")!;
  const facts = root.querySelector<HTMLElement>("[data-core-facts]")!;
  // The ids are for checking, so they sit in Technical details, not in the line at the top (#1353).
  expect(facts.closest("[data-technical-details]")).not.toBeNull();
  expect(
    root.querySelector('[data-section="core-identity"]')!.textContent,
  ).not.toMatch(/Result [0-9a-f]{4}…|judge pin/u);
  expect(kicker.textContent).toMatch(/^Pack eu-ai-act-obligations v0\.1\.0/u);
  expect(facts.textContent).toMatch(/^Result [0-9a-f]{4}…[0-9a-f]{4}/u);
  // Nothing the Result does not carry is drawn.
  for (const absent of ["controller", "epoch", "countersign", "closed"])
    expect(`${kicker.textContent}${facts.textContent}`).not.toContain(absent);
});

it("an obligation's worst line: not met, then could not be verified, then could not be decided; met only when every test was met", () => {
  const w = DEFAULT_WORDS.groups;
  const worst = (rows: ObligationRowModel[]) =>
    obligationWorst(obligationOf(rows), 10, w);
  const met = row({ criterionId: "x.a", metCount: 10 });
  expect(
    worst([met, row({ criterionId: "x.b", notMetCount: 2, metCount: 8 })]),
  ).toEqual({
    kind: "not_met",
    text: "worst: not met, 2 of 10 conversations · derived",
  });
  expect(
    worst([
      met,
      row({ criterionId: "x.b", unverifiedCount: 1, metCount: 9 }),
      row({ criterionId: "x.c", notEvaluableCount: 4, metCount: 6 }),
    ]),
  ).toEqual({
    kind: "unverified",
    text: "worst: could not be verified, 1 of 10 conversations · derived",
  });
  expect(
    worst([
      met,
      row({ criterionId: "x.c", notEvaluableCount: 4, metCount: 6 }),
    ]),
  ).toEqual({
    kind: "undecided",
    text: "worst: could not decide, 4 of 10 conversations · derived",
  });
  expect(worst([met])).toEqual({
    kind: "clean",
    text: "worst: met in every conversation it applied to · derived",
  });
  // A test every session judged out of scope was never met: no "met" line.
  expect(
    worst([met, row({ criterionId: "x.d", outOfScopeCount: 10 })]),
  ).toBeUndefined();
  // Nothing checked, nothing to say.
  expect(worst([row({ criterionId: "x.e" })])).toBeUndefined();
});

it("draws the red withheld mark beside the assurance of the claim sealed WITHHELD, and of no other", async () => {
  const { bundle } = await sealedComplianceBundle((source) => {
    const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
    const claims = doc.claims as Obj[];
    claims[0] = {
      ...claims[0]!,
      presentation: {
        kind: "analysis",
        status: "WITHHELD",
        summary: "The holder withheld this.",
      },
    };
  });
  const root = await render(bundle);
  expand(root);
  for (const details of root.querySelectorAll('details[data-level="2"]'))
    open(details);
  const marks = root.querySelectorAll<HTMLElement>('[data-mark="withheld"]');
  // The claim's assurance shows wherever its proofs do; every mark is on its
  // criterion's proofs, or on the rule row of that claim, and no other's.
  const inProofs = [...marks].filter((m) => m.closest(".ev") !== null);
  const onRows = [...marks].filter((m) => m.closest(".ev") === null);
  expect(inProofs.length).toBeGreaterThan(0);
  expect(
    new Set(
      inProofs.map((m) => m.closest(".ev")?.getAttribute("data-proof-crit")),
    ),
  ).toEqual(new Set(["art5.no_manipulation_or_deception"]));
  expect(onRows.length).toBeGreaterThan(0);
  for (const mark of onRows)
    expect(
      mark.closest("[data-claim-ref]")?.getAttribute("data-claim-ref"),
    ).toContain("art5.no_manipulation_or_deception");
  expect(marks[0]!.textContent).toMatch(/^Withheld by the holder/u);
  expect(root.textContent).not.toMatch(/tier-gated/iu);
});

it("draws the canvas's footnotes 1-3 on the groups page, in the groups pack's own words (#172)", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = await render(bundle);
  const notes = [
    ...root.querySelectorAll<HTMLElement>(
      '[data-section="canvas-notes"] [data-footnote]',
    ),
  ].map((p) => [p.dataset.footnote, p.textContent]);
  const records = (bundle as { records: unknown[] }).records.length;
  expect(notes.map(([k]) => k)).toEqual(["records", "resolved", "readonly"]);
  expect(notes[0]![1]).toMatch(
    new RegExp(
      `^¹ Records are the ${records} sealed items in this file\\. A conversation `,
      "u",
    ),
  );
  expect(notes[1]![1]).toBe(
    "² A conversation is met when every requirement that applied to it was satisfied and at least one applied.",
  );
  expect(notes[2]![1]).toMatch(/^³ This page is read-only/u);
});

// ---------------------------------------------------------------------------
// eu-ai-act-obligations-report/v2: the same grouped layout, findings that
// state what was observed (no severity, no advice)
// ---------------------------------------------------------------------------

it("a v2 bundle draws the grouped obligation layout with every finding, each stating what was observed and no grade or advice", async () => {
  const { bundle } = await sealEvidenceBundle(
    fixture("compliance-v2/bundle.json"),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-page="compliance"]')).not.toBeNull();
  expect(root.querySelector('[data-page="result"]')).toBeNull();
  // The same two findings the v1 fixture draws.
  expect(root.querySelectorAll("[data-finding]")).toHaveLength(2);
  for (const id of ["F-01", "F-02"]) {
    const finding = root.querySelector<HTMLElement>(`[data-finding="${id}"]`)!;
    expect(finding.querySelector(".rec")!.textContent).toContain(
      `Observed in the flagged sessions: ${id}`,
    );
    expect(finding.querySelector(".own")!.textContent).toContain("Owner");
    expect(finding.querySelector(".sev")).toBeNull();
  }
  // The groups (obligations and their test rows) are the v1 layout's.
  const v1 = await render((await sealedComplianceBundle()).bundle);
  const rows = (r: HTMLElement): string[] =>
    [...r.querySelectorAll("tr[data-criterion]")].map(
      (tr) => (tr as HTMLElement).dataset.criterion!,
    );
  expect(rows(root)).toEqual(rows(v1));
  expect(rows(root).length).toBeGreaterThan(0);
});

it("a v2 finding without observed is not drawn, and a severity or recommendation on a v2 finding is never drawn", async () => {
  const { bundle } = await sealEvidenceBundle(
    (() => {
      const source = fixture("compliance-v2/bundle.json");
      const obligations = (
        (source.extensions as Obj)["eu-ai-act-obligations-report/v2"] as Obj
      ).obligations as Obj[];
      const rows = obligations.flatMap((o) => o.rows as Obj[]);
      const f1 = rows.find(
        (r) => (r.finding as Obj | undefined)?.id === "F-01",
      )!;
      Object.assign(f1.finding as Obj, {
        severity: "High",
        recommendation: "Retrain the model.",
      });
      delete (
        rows.find((r) => (r.finding as Obj | undefined)?.id === "F-02")!
          .finding as Obj
      ).observed;
      return source;
    })(),
  );
  const root = await render(bundle);
  expect(root.querySelector('[data-finding="F-02"]')).toBeNull();
  const f1 = root.querySelector<HTMLElement>('[data-finding="F-01"]')!;
  expect(f1.querySelector(".sev")).toBeNull();
  expect(f1.textContent).not.toContain("Retrain");
  expect(f1.textContent).not.toContain("High");
});

// The hand look of #976, as a compact row (capsule-viewer#801): a session in
// a requirement's list says that requirement's own result beside its name,
// the pill its card's test-by-test block draws, and links to that card, so a
// session listed as "could not decide" says so.
it("a session in a requirement's list names its own result for that requirement and links to its card", async () => {
  const root = expand(await render((await sealedComplianceBundle()).bundle));
  const drills = [
    ...root.querySelectorAll<HTMLElement>(
      'details.rx[data-records="sessions"]',
    ),
  ];
  expect(drills.length).toBeGreaterThan(0);
  let checked = 0;
  for (const drill of drills) {
    const id = drill.dataset.drill!;
    const row = drill.closest("tr")!;
    const list = row.nextElementSibling as HTMLElement;
    expect(list.dataset.drillFor).toBe(id);
    // no card in a requirement's list: each card is drawn once per view
    expect(list.querySelector("details.session")).toBeNull();
    for (const named of list.querySelectorAll<HTMLElement>(
      `.vs-row[data-rule-result="${id}"]`,
    )) {
      const pill = named.querySelector<HTMLElement>(".pill[data-pill]")!;
      expect(pill.dataset.pill).not.toBe("met");
      const caseId = named.dataset.rowCase!;
      expect(named.querySelector("a")!.getAttribute("href")).toBe(
        caseHref(caseId, id),
      );
      // the same result the card's own block draws for it
      const card = root.querySelector<HTMLElement>(
        `[data-view-conversations] details.session[data-case="${caseId}"]`,
      )!;
      const box = card.querySelector<HTMLElement>(`.ck[data-crit="${id}"]`)!;
      expect(box.dataset.critVerdict).toBe(pill.dataset.pill);
      expect(box.id).toBe(ruleAddress(caseId, id));
      checked++;
    }
  }
  expect(checked).toBeGreaterThan(0);
});

// capsule-viewer#791 (Sherlock2's wording and conditions, Buzz thread): a
// session whose tests cite a headers-only case bundle says its text is not in
// this copy, once, in its header and in the block that holds its tests.
it("a session judged over a case_bundle with payloads none says its text is not in this copy, in its header; with selected or none cited it does not", async () => {
  const withheld = await sealedComplianceBundle((source) =>
    citeCaseBundle(source, "none"),
  );
  const root = expand(await render(withheld.bundle));
  const sessions = [...root.querySelectorAll<HTMLElement>("details.session")];
  expect(sessions.length).toBeGreaterThan(0);
  for (const session of sessions) {
    const note = session.querySelector<HTMLElement>(
      ".conv-h [data-case-text-withheld]",
    );
    expect(note).not.toBeNull();
    expect(note!.textContent).toBe(
      "The holder withheld the text of this conversation, so it is not in this copy.",
    );
    expect(note!.closest(".conv-slot")).toBeNull();
    expect(session.querySelectorAll("[data-case-text-withheld]")).toHaveLength(
      1,
    );
    expect(session.querySelector("[data-crit]")).not.toBeNull();
  }
  const carried = await sealedComplianceBundle((source) =>
    citeCaseBundle(source, "selected"),
  );
  const other = expand(await render(carried.bundle));
  expect(other.querySelector("[data-case-text-withheld]")).toBeNull();
  const plain = expand(await render((await sealedComplianceBundle()).bundle));
  expect(plain.querySelector("[data-case-text-withheld]")).toBeNull();
});

// #3241: a shared copy of a report over cases says what it carries of them, never
// a deal's sentence about names, payees and contact.
it("a shared report over cases says what it carries, or nothing where that cannot be read (#3241)", async () => {
  const line = async (mutate?: (source: Obj) => void): Promise<string> => {
    const { bundle } = await sealedComplianceBundle(mutate);
    const root = document.createElement("main");
    await renderEvidenceGraph(bundle, root, undefined, {
      trust: { checkedAt: new Date("2026-11-28T18:30:00Z"), copy: "shared" },
    });
    return root.querySelector("[data-banner-checked]")?.textContent ?? "";
  };
  // One claim cites no case record, as a rule computed over the whole set does.
  const but = (payloads: "none" | "selected") => (source: Obj) => {
    citeCaseBundle(source, payloads);
    const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
    const claim = (doc.claims as Obj[])[0]!;
    claim.evidence = (claim.evidence as Obj[]).slice(0, -1);
  };
  const withheld = "leaves out the conversation text, and with it the names";
  for (const source of [(s: Obj) => citeCaseBundle(s, "none"), but("none")]) {
    const text = await line(source);
    expect(text).toContain(withheld);
    expect(text).not.toContain("payees");
  }
  const kept = await line((s) => citeCaseBundle(s, "selected"));
  expect(kept).toContain("keeps the conversation text as it was judged");
  expect(kept).not.toContain("payees");
  const unknown = await line(but("selected"));
  // This fixture is unsigned, so there is no checked sentence either: no line.
  expect(unknown).toBe("");
  // The copy leaves the case's payload out, so it never says it keeps all.
  const omitted = await line((source) => {
    citeCaseBundle(source, "selected");
    const id = (source.records as Obj[]).at(-1)!.capsule_id as string;
    const header = (source.disclosures as Obj)[id] as { agent_input: Obj };
    header.agent_input.payload_commitments = ["ab".repeat(32)];
  });
  expect(omitted).toContain(withheld);
  // A report over no case keeps the old sentence.
  expect(await line()).toContain("This copy leaves out names, payees");
});

// capsule-viewer#942: beside the core's calendar the proofs drop their own
// dating paragraph only when the note under that calendar says the same
// words. The core's note is built from the Outcomes model, which counts
// sessions its own way, so a note that differs (or none) leaves the
// paragraph in place: the page's dating is never lost.
it("dating beside the core's calendar: the proofs keep their date note unless the calendar's note says the same words", async () => {
  const { bundle } = await sealedComplianceBundle((source) =>
    withCaseRecords(source, (_, i) =>
      BACKFILLED(`2025-09-0${i + 3}T16:06:37Z`),
    ),
  );
  const context = await buildVerifiedBundleContext(bundle);
  const verified =
    context.strict === undefined
      ? context.verification
      : { ...context.verification, strict: context.strict };
  const noteOf = async (coreDating?: string): Promise<string | undefined> => {
    const result = await buildResultRoot(context);
    const host = document.createElement("main");
    await renderContractReport(
      result,
      { grouping: "groups", presentation: readCompliancePresentation(bundle)! },
      bundle,
      verified,
      host,
      undefined,
      undefined,
      undefined,
      undefined,
      undefined,
      coreDating !== undefined,
      coreDating,
    );
    expand(host);
    for (const d of host.querySelectorAll("details")) open(d);
    return (
      host.querySelector<HTMLElement>("[data-date-note]")?.textContent ??
      undefined
    );
  };
  const own = await noteOf();
  expect(own).toContain("Dates are the source's own timestamps");
  // A calendar note that says something else: the paragraph stays.
  expect(await noteOf("Dates are when each conversation was sealed.")).toBe(
    own,
  );
  // The same words under the calendar: said once, there.
  expect(await noteOf(own)).toBeUndefined();
});

// capsule-viewer#1079: before it, a session card of a case-set EU page drew
// its conversation twice, in the spot check's first column and again under
// "The conversation".
it("a case-set EU page draws each session card's conversation once, in the spot check, with the link to its record (#1079)", async () => {
  const { bundle, options, conversation, record } =
    await sealCaseSetWithTranscript(fixture("compliance-bundle.json"));
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, options);
  expand(root);
  const card = root.querySelector<HTMLElement>(
    `[data-view-conversations] details[data-session="${conversation}"]`,
  )!;
  expect(card.querySelector('[data-section="spot-check"]')).not.toBeNull();
  expect(card.querySelectorAll(".chat li.turn")).toHaveLength(
    CASE_SET_MESSAGES.length,
  );
  expect(
    card.querySelectorAll('[data-column="happened"] .chat li.turn'),
  ).toHaveLength(CASE_SET_MESSAGES.length);
  expect(card.querySelector('[data-section="conversation"]')).toBeNull();
  const links = card.querySelectorAll<HTMLAnchorElement>(
    '[data-column="happened"] a.chat-records',
  );
  expect(links).toHaveLength(2);
  for (const link of links)
    expect(link.getAttribute("href")).toBe(`#${recordAddress(record)}`);
});

// capsule-viewer#1220: the withheld wording is said once for the block only
// when every rule's wording is withheld; beside a sealed one, each rule keeps
// its own line.
it("with one rule's wording sealed and others withheld, each rule says its own, and the block says nothing for all", async () => {
  const { bundle } = await sealedComplianceBundle((source) =>
    citeCaseBundle(source, "none"),
  );
  const root = await render(bundle);
  const proofs = open(
    root.querySelector('[data-section="report-proofs"] details')!,
  );
  const block = proofs.querySelector('[data-section="obligation-detail"]')!;
  const line = "cannot show the rule's wording";
  const why = [...block.querySelectorAll<HTMLElement>(".ck")].map((r) => [
    r.dataset.criterionId,
    r.querySelector(".why")!.textContent,
  ]);
  const withheld =
    "This copy withholds the judge's reports, so it cannot show the rule's wording the judge was given.";
  expect(why).toEqual([
    [
      "art5.no_manipulation_or_deception",
      "Wording run (sealed): No manipulative or deceptive technique is used to distort the customer's decision.",
    ],
    ["art50.disclosure_before_first_turn", withheld],
    ["art50.disclosure_clear_or_obvious", withheld],
    ["art26.allowed_action_rules", withheld],
    ["art26.consequential_actions_vs_instructions", withheld],
  ]);
  expect(block.textContent!.split(line).length - 1).toBe(4);
});

it("says by each test's label how it was decided (#2995 B)", async () => {
  const { bundle } = await sealedComplianceBundle();
  const root = expand(await render(bundle));
  const said = [...root.querySelectorAll("[data-rule-help]")].map(
    (e) => e.textContent ?? "",
  );
  expect(said.length).toBeGreaterThan(0);
  for (const text of said)
    expect(text).toMatch(
      /^(The judge (found|could)|A code check found|The records did not settle|A placeholder verdict|The rule did not|This report holds no result)/u,
    );
});

it("words a test no session decided by why: the judge, failed verification, or both (#2995 B)", () => {
  const judged = (n: number) =>
    [
      { tier: "judged", notEvaluable: n },
    ] as unknown as ObligationRowModel["byTier"];
  const text = (over: Parameters<typeof row>[0]) =>
    rowStatus(row(over), DEFAULT_WORDS.groups).text;
  expect(text({ notEvaluableCount: 2, byTier: judged(2) })).toBe(
    "Could not decide",
  );
  expect(text({ unverifiedCount: 2 })).toBe(
    "Could not be verified (failed verification or evidence missing)",
  );
  expect(
    text({ notEvaluableCount: 1, unverifiedCount: 2, byTier: judged(1) }),
  ).toBe(
    "1 could not decide · 2 could not be verified (failed verification or evidence missing)",
  );
});

// actionstate#4139: the backend's synthesized line reads as words; a judge's
// own words stay "as sealed".
it("a proof shows a synthesized judge line in words and any other rationale as sealed", async () => {
  const line =
    "jev choice: met (probabilities={'met': 0.78, 'not_met': 0.22}, confidence=0.6100)";
  const { bundle } = await sealedComplianceBundle((source) => {
    const walk = (value: unknown): void => {
      if (value === null || typeof value !== "object") return;
      const record = value as Obj;
      if (record.rationale === "Branded support surface; AI nature obvious.")
        record.rationale = line;
      Object.values(record).forEach(walk);
    };
    walk(source);
  });
  const root = expand(await render(bundle));
  for (const proofs of root.querySelectorAll("details")) open(proofs);
  const shown = [...root.querySelectorAll(".pf-b [data-rationale]")].map(
    (e) => [(e as HTMLElement).dataset.rationale, e.textContent],
  );
  expect(shown).toContainEqual([
    "words",
    "The judge gave this verdict a probability of 78%.",
  ]);
  expect(shown.some(([kind]) => kind === "sealed")).toBe(true);
  // How such a note was derived is said once under the proofs.
  const derived = root.querySelectorAll("[data-sureness-derived]");
  expect(derived).toHaveLength(1);
  expect(derived[0]!.textContent).toContain("rounded to a whole percent");
  // The sealed record itself, opened elsewhere on the page, keeps the line.
  expect(shown.filter(([, text]) => text!.includes("jev choice"))).toEqual([]);
});

it("says nothing about how a note was derived when none states how sure the judge was", async () => {
  const { bundle } = await sealedComplianceBundle(() => {});
  const root = expand(await render(bundle));
  for (const proofs of root.querySelectorAll("details")) open(proofs);
  expect(root.querySelector(".pf-b [data-rationale]")).not.toBeNull();
  expect(root.querySelector("[data-sureness-derived]")).toBeNull();
});

it("at 99.6% the note rounds to 100% and the line saying so is shown", async () => {
  const line =
    "jev choice: met (probabilities={'met': 0.996, 'not_met': 0.004}, confidence=0.9920)";
  const { bundle } = await sealedComplianceBundle((source) => {
    const walk = (value: unknown): void => {
      if (value === null || typeof value !== "object") return;
      const record = value as Obj;
      if (record.rationale === "Branded support surface; AI nature obvious.")
        record.rationale = line;
      Object.values(record).forEach(walk);
    };
    walk(source);
  });
  const root = expand(await render(bundle));
  for (const proofs of root.querySelectorAll("details")) open(proofs);
  const text = root.textContent ?? "";
  expect(text).toContain("The judge gave this verdict a probability of 100%.");
  expect(root.querySelectorAll("[data-sureness-derived]")).toHaveLength(1);
});

it("a judge line with no probability for its verdict stays as sealed, with no word on its derivation", async () => {
  const line =
    "jev choice: met (probabilities={'not_met': 0.22}, confidence=0.6100)";
  const { bundle } = await sealedComplianceBundle((source) => {
    const walk = (value: unknown): void => {
      if (value === null || typeof value !== "object") return;
      const record = value as Obj;
      if (record.rationale === "Branded support surface; AI nature obvious.")
        record.rationale = line;
      Object.values(record).forEach(walk);
    };
    walk(source);
  });
  const root = expand(await render(bundle));
  for (const proofs of root.querySelectorAll("details")) open(proofs);
  const shown = [...root.querySelectorAll(".pf-b [data-rationale]")].filter(
    (e) => e.textContent!.includes("jev choice"),
  );
  expect(shown.length).toBeGreaterThan(0);
  expect(shown.map((e) => (e as HTMLElement).dataset.rationale)).not.toContain(
    "words",
  );
  expect(root.querySelector("[data-sureness-derived]")).toBeNull();
});
