// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The generic Result page (evidence-graph-view.ts renderResultPage), ported
// from agent-action-capsule's own #368 (out_of_scope, the fourth bucket) and
// its applicability split (ER v0 section 4.3): the page this viewer draws
// for a Result root that carries neither outcome-report/v1 nor
// eu-ai-act-compliance/v1 data -- the same page the contract-report module
// falls back to when a Result opts into contract-report/v1 with neither
// (capsule-viewer#56 tracks a wording-pack-driven view of its own for it;
// this page's own text is the core's fixed text, per presentation-contract
// section 6, not from a pack).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

function fixture(): Obj {
  return JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
      "utf8",
    ),
  ) as Obj;
}

function doc(source: Obj): Obj {
  return ((source.disclosures as Obj).result as Obj).agent_input as Obj;
}

async function render(source: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  return root;
}

it("the fourth bucket draws when the Result carries out_of_scope, counted on its own, never in met", async () => {
  const source = fixture();
  const d = doc(source);
  const claims = d.claims as Obj[];
  // claim-3 (previously not_evaluable) is judged out of scope.
  claims[2]!.verdict = "out_of_scope";
  claims[2]!.sufficiency = "SATISFIED";
  claims[2]!.out_of_scope_allowed = true;
  const aggregate = d.aggregate as Obj;
  (aggregate.buckets as Obj).not_evaluable = [];
  (aggregate.buckets as Obj).out_of_scope = ["claim-3"];
  const root = await render(source);
  // The core strip draws the fourth bucket's tile, counted beside the same
  // denominator as the others.
  const tile = root.querySelector<HTMLElement>(
    '[data-core-strip] [data-bucket="out_of_scope"]',
  )!;
  expect(tile.dataset.count).toBe("1");
  expect(tile.dataset.of).toBe("3");
  const buckets = root.querySelector<HTMLElement>('[data-buckets="verdict"]')!;
  const outOfScopeHeading = [...buckets.querySelectorAll("h3")].find(
    (h) => (h as HTMLElement).dataset.bucketOf === "outOfScope",
  ) as HTMLElement;
  expect(outOfScopeHeading).toBeDefined();
  expect(outOfScopeHeading.dataset.bucketCount).toBe("1");
  expect(
    buckets.querySelector(
      '[data-bucket="outOfScope"] [data-claim-ref="claim-3"]',
    ),
  ).not.toBeNull();
  // never counted as met
  const metList = buckets.querySelector('[data-bucket="met"]')!;
  expect(metList.textContent).not.toContain("claim-3");
  // the copied-fact note sits beside the out-of-scope count; with no dates on
  // this Result there is no as-of line, so it is not stated a second time
  const fact = root.querySelector<HTMLElement>("[data-contract-fact]")!;
  expect(fact.textContent).toBe(
    "Which dates each rule applies from, and which rules may be judged out of scope, come from the producer's copy of the contract; this page does not re-check them.",
  );
  expect(root.querySelector("[data-copied-facts]")).toBeNull();
});

it("a claim not yet in force is shown in its own section, after the in-force buckets, with the as-of date and the copied-facts note -- never merged with them", async () => {
  const source = fixture();
  const d = doc(source);
  const claims = d.claims as Obj[];
  // claim-3's requirement applies from after generated_at (2026-09-16): later.
  claims[2]!.applies_from = "2027-01-01";
  const aggregate = d.aggregate as Obj;
  (aggregate.coverage as Obj).not_yet_in_force = 1;
  (aggregate.buckets as Obj).not_evaluable = [];
  const root = await render(source);
  const coverage = root.querySelector<HTMLElement>(
    "[data-core-strip] .agg-line",
  )!;
  expect(coverage.dataset.notYetInForce).toBe("1");
  expect(coverage.textContent).toContain("1 rule check not yet in force");
  const copied = root.querySelector<HTMLElement>("[data-copied-facts]")!;
  expect(copied.dataset.asOf).toBe("2026-09-16");
  expect(copied.textContent).toBe(
    "In force as of Sep 16, 2026. Which dates each rule applies from, and which rules may be judged out of scope, come from the producer's copy of the contract; this page does not re-check them.",
  );
  // Dates alone, no out-of-scope count: the note labels only the date (#995).
  expect(
    root.querySelector('[data-core-strip] [data-bucket="out_of_scope"]'),
  ).toBeNull();
  expect(copied.dataset.contractFact).toBeUndefined();
  expect(root.querySelectorAll("[data-contract-fact]")).toHaveLength(0);
  const buckets = root.querySelector<HTMLElement>('[data-buckets="verdict"]')!;
  // never merged into not_evaluable: that bucket is empty
  const notEvaluableList = buckets.querySelector(
    '[data-bucket="notEvaluable"]',
  );
  expect(notEvaluableList).toBeNull();
  // its own section, after the verdict buckets
  const laterHeading = [...buckets.querySelectorAll("h3")].find(
    (h) => (h as HTMLElement).dataset.bucketOf === "notYetInForce",
  ) as HTMLElement;
  expect(laterHeading).toBeDefined();
  const laterItem = buckets.querySelector<HTMLElement>(
    '[data-bucket="notYetInForce"] [data-claim-ref="claim-3"]',
  )!;
  expect(laterItem).not.toBeNull();
  expect(laterItem.textContent).toBe(
    "claim-3 · applies from 2027-01-01 · readiness: not_evaluable",
  );
  const headingIndex = [...buckets.children].indexOf(laterHeading);
  const metHeadingIndex = [...buckets.children].findIndex(
    (c) => (c as HTMLElement).dataset.bucketOf === "met",
  );
  expect(headingIndex).toBeGreaterThan(metHeadingIndex);
});

// capsule-viewer#791: Sherlock2's condition on the headers-only case-set
// default (rule R13, withheld is shown as withheld): the judged rows say the
// conversation text they were judged on is not in this copy.
const CASE_TEXT_NOTE =
  "The holder withheld the conversation text this claim was judged on, so it is not in this copy.";

async function renderCaseBundles(
  payloadsByEvidence: Record<string, string | undefined>,
  tier: "judged" | "recomputed" = "judged",
): Promise<HTMLElement> {
  const source = fixture();
  for (const claim of doc(source).claims as Obj[]) claim.tier = tier;
  const disclosures = source.disclosures as Obj;
  for (const [id, payloads] of Object.entries(payloadsByEvidence)) {
    if (payloads === undefined) continue;
    (disclosures[id] as Obj).agent_input = {
      v: 1,
      record_type: "case_bundle",
      statement: {
        record_version: "case_bundle/v1",
        case: id,
        payloads,
      },
    };
  }
  return render(source);
}

// capsule-viewer#1549: a claim a rule computed from the records had no judge, so its note speaks of the text in its records, not of text it was "judged on".
const RULE_CASE_TEXT_NOTE =
  "The holder withheld the conversation text in this claim's records, so it is not in this copy.";

function claimNote(root: HTMLElement, claimId: string): Element | null {
  return root.querySelector(
    `[data-claim-row="${claimId}"] [data-case-text-withheld]`,
  );
}

it("a claim citing a case_bundle with payloads none says the conversation text is not in this copy, on its row and in its detail", async () => {
  const root = await renderCaseBundles({ "day-1": "none", "day-2": "none" });
  const note = claimNote(root, "claim-1");
  expect(note).not.toBeNull();
  expect(note!.textContent).toContain(CASE_TEXT_NOTE);
  // claim-3 cites day-2, also withheld: it says so; claim-2 cites neither
  expect(claimNote(root, "claim-3")).not.toBeNull();
  expect(claimNote(root, "claim-2")).toBeNull();
  root
    .querySelector<HTMLButtonElement>('button[data-claim-id="claim-1"]')!
    .click();
  expect(
    root.querySelector("section > section [data-case-text-withheld]"),
  ).not.toBeNull();
});

it("a claim citing only case_bundle records with payloads selected shows no such note", async () => {
  const root = await renderCaseBundles({
    "day-1": "selected",
    "day-2": "selected",
  });
  expect(root.querySelector("[data-case-text-withheld]")).toBeNull();
  expect(root.textContent).not.toContain(CASE_TEXT_NOTE);
});

it("a report that cites no case_bundle shows no such note", async () => {
  const root = await render(fixture());
  expect(root.querySelector("[data-case-text-withheld]")).toBeNull();
  expect(root.textContent).not.toContain(CASE_TEXT_NOTE);
});

it("a claim citing one withheld and one carried case_bundle says the text is not in this copy", async () => {
  const root = await renderCaseBundles({
    "day-1": "none",
    "day-2": "selected",
  });
  expect(claimNote(root, "claim-1")).not.toBeNull();
  // claim-3 cites only the carried one: no note
  expect(claimNote(root, "claim-3")).toBeNull();
});

it("a rule-computed claim whose case text is withheld speaks of the text in its records, never of judging it (#1549)", async () => {
  const root = await renderCaseBundles(
    { "day-1": "none", "day-2": "none" },
    "recomputed",
  );
  const note = claimNote(root, "claim-1");
  expect(note).not.toBeNull();
  expect(note!.textContent).toContain(RULE_CASE_TEXT_NOTE);
  expect(note!.textContent).not.toContain("judged on");
});

// capsule-viewer#1549: the claims table shows each axis in words; the producer's code stays on the cell's data attribute.
it("the claims table says each axis in words, never a raw code, keeping the code on the cell (#1549)", async () => {
  const root = await render(fixture());
  const cells = [
    ...root.querySelectorAll<HTMLElement>(
      "[data-claim-row] td[data-sufficiency], [data-claim-row] td[data-verdict], [data-claim-row] td[data-tier], [data-claim-row] td[data-grade]",
    ),
  ];
  expect(cells.length).toBeGreaterThan(0);
  for (const cell of cells) {
    expect(cell.textContent).not.toMatch(
      /^(SATISFIED|GAP|INSUFFICIENT|UNKNOWN)$|not_evaluable|not_met|out_of_scope/u,
    );
  }
  const code = root.querySelector<HTMLElement>(
    "[data-claim-row] td[data-verdict='not_evaluable']",
  );
  if (code !== null)
    expect(code.textContent).toMatch(/could not be checked|not decided/u);
});
