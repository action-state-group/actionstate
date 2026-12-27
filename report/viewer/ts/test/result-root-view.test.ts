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
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { expect, it } from "vitest";
import {
  readResultRoot,
  UNREADABLE_LINE,
  unreadableCountedLine,
  wordTier,
} from "../src/chart-dataset.js";
import { mustHaveTotals } from "../src/contract-report.js";
import { assuranceRow } from "../src/report-levels.js";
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

// A reconcile or close claim the page knows but whose body it cannot read is
// refused by the Go, Rust and schema checks; the page never draws or counts
// its stated "met".
const TALLIES = {
  matched: 4,
  a_only: 0,
  b_only: 0,
  conflicting: 0,
  insufficient: 0,
  unresolved: 0,
};

async function renderFirstClaimAs(
  type: string,
  body: Obj,
): Promise<HTMLElement> {
  const source = fixture();
  const claim = (doc(source).claims as Obj[])[0]!;
  claim.type = type;
  claim[type] = body;
  return render(source);
}

const reconcileWith = (tallies: Obj): Obj => ({
  join_key: "reservation_id",
  peer: "example-org-sor",
  period: { start: "2026-09-01T00:00:00Z", end: "2026-10-01T00:00:00Z" },
  state_of_record: "B",
  tallies,
});

function expectUnreadable(root: HTMLElement, reason: string): void {
  const buckets = root.querySelector('[data-buckets="verdict"]')!;
  expect(
    buckets.querySelector('[data-bucket="met"]')?.textContent ?? "",
  ).not.toContain("claim-1");
  expect(
    buckets
      .querySelector('[data-bucket-of="met"]')!
      .getAttribute("data-bucket-count"),
  ).toBe("0");
  expect(
    buckets.querySelector('[data-bucket="failed"] [data-claim-ref="claim-1"]'),
  ).not.toBeNull();
  const tile = root.querySelector<HTMLElement>(
    '[data-core-strip] [data-bucket="met"]',
  )!;
  expect(tile.dataset.count).toBe("0");
  for (const cell of root.querySelectorAll<HTMLElement>(
    '[data-claim-ref="claim-1"] [data-verdict]',
  ))
    expect(cell.dataset.verdict).toBe("failed");
  expectNote(root, "claim-1", reason);
}

/** The page reads as failed, says so in plain words, and keeps the reason under Technical details. */
function expectNote(root: HTMLElement, id: string, reason: string): void {
  expect(root.dataset.trustState).toBe("conflicting");
  const banner = root.querySelector("[data-verify]")!;
  expect(banner.getAttribute("data-verify")).toBe("failed");
  // The failure comes before anything that passed.
  const strip = root.querySelector("[data-core-strip]")!;
  expect(
    banner.compareDocumentPosition(strip) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  // Where a module states an answer, the failure is said before it.
  const opening = root.querySelector("[data-opening]");
  if (opening !== null)
    expect(opening.firstElementChild!.textContent).toBe(UNREADABLE_LINE);
  root.querySelector<HTMLElement>(`[data-claim-id="${id}"]`)!.click();
  const note = root.querySelector("[data-claim-failed]")!;
  expect(note.textContent).toBe(UNREADABLE_LINE);
  const check = root.querySelector('[data-check="unreadable-claims"]')!;
  expect(check.firstChild!.textContent).toBe(UNREADABLE_LINE);
  expect(check.querySelector("details summary")!.textContent).toBe(
    "Technical details",
  );
  expect(check.querySelector("details")!.textContent).toContain(
    `${id}: ${reason}`,
  );
}

it.each(Object.keys(TALLIES))(
  "a reconcile claim without the %s tally is failed, never met",
  async (missing) => {
    const tallies: Obj = { ...TALLIES };
    delete tallies[missing];
    expectUnreadable(
      await renderFirstClaimAs("reconcile", reconcileWith(tallies)),
      "tallies cannot be read: the claim's reconcile body is absent or malformed",
    );
  },
);

it("a reconcile claim with a tally that is not a count is failed", async () => {
  expectUnreadable(
    await renderFirstClaimAs(
      "reconcile",
      reconcileWith({ ...TALLIES, unresolved: "0" }),
    ),
    "tallies cannot be read: the claim's reconcile body is absent or malformed",
  );
});

it("a close claim with no readable close state is failed", async () => {
  expectUnreadable(
    await renderFirstClaimAs("close", { close_state: "AGREED" }),
    "close_state cannot be read: the claim's close body is absent or malformed",
  );
});

it("a readable reconcile claim counts as before", async () => {
  const root = await renderFirstClaimAs("reconcile", reconcileWith(TALLIES));
  const buckets = root.querySelector('[data-buckets="verdict"]')!;
  expect(buckets.querySelector('[data-bucket="met"]')!.textContent).toContain(
    "claim-1",
  );
  expect(root.textContent).not.toContain("cannot be read");
});

it("a claim of a type the page does not know says so and is never met", async () => {
  const root = await renderFirstClaimAs("example-unknown", {});
  const buckets = root.querySelector('[data-buckets="verdict"]')!;
  expect(
    buckets.querySelector('[data-bucket="met"]')?.textContent ?? "",
  ).not.toContain("claim-1");
  expect(
    buckets.querySelector(
      '[data-bucket="notEvaluable"] [data-claim-ref="claim-1"]',
    ),
  ).not.toBeNull();
  expect(
    root.querySelector<HTMLElement>('[data-core-strip] [data-bucket="met"]')!
      .dataset.count,
  ).toBe("0");
  const row = root.querySelector('[data-claim-row="claim-1"]')!;
  expect(row.textContent).toContain("unrecognized (example-unknown)");
  expect(row.textContent).toContain("could not be checked");
  expect(row.textContent).toContain("evidence: unknown");
  expect(row.textContent).not.toContain("satisfied");
  expect(row.textContent).not.toContain("could not decide");
  expect(
    row.querySelector("[data-verdict]")!.getAttribute("data-verdict"),
  ).toBe("not_evaluable");
});

it("the bundle that drew an unreadable reconcile claim as met draws it failed", async () => {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "test",
          "testdata",
          "unreadable/reconcile-bundle.json",
        ),
        "utf8",
      ),
    ),
    root,
  );
  const row = root.querySelector('[data-claim-row="claim-3"]')!;
  expect(
    row.querySelector("[data-verdict]")!.getAttribute("data-verdict"),
  ).toBe("failed");
  expect(row.textContent).toContain("reconcile");
  expect(row.textContent).not.toContain("unrecognized");
  const headings = [...root.querySelectorAll("[data-bucket-of]")].map(
    (h) => h.textContent,
  );
  // The producer stated two; the claims give one, marked beside it.
  expect(headings).toContain("met: 1 count mismatch");
  expect(headings).toContain("failed: 1");
});

it.each([
  [
    "reconcile-tally-missing",
    "tallies cannot be read: the claim's reconcile body is absent or malformed",
  ],
  [
    "reconcile-type-removed",
    "a requirement claim carries a reconcile body, which only a reconcile claim has",
  ],
])("the shared case %s draws its claim failed", async (name, reason) => {
  const cases = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "unreadable/cases.json"),
      "utf8",
    ),
  ) as Obj;
  const bundle = cases[name] as Obj;
  const disclosed = (bundle.disclosures as Obj)[bundle.root as string] as Obj;
  const claims = (disclosed.agent_input as Obj).claims as Obj[];
  const id = claims.find((c) => c.reconcile !== undefined)!.id as string;
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  const buckets = root.querySelector('[data-buckets="verdict"]')!;
  expect(
    buckets.querySelector(`[data-bucket="failed"] [data-claim-ref="${id}"]`),
  ).not.toBeNull();
  expect(
    buckets.querySelector(`[data-bucket="met"] [data-claim-ref="${id}"]`),
  ).toBeNull();
  const row = root.querySelector(`[data-claim-row="${id}"]`)!;
  expect(
    row.querySelector("[data-verdict]")!.getAttribute("data-verdict"),
  ).toBe("failed");
  expectNote(root, id, reason);
});

it("an unreadable must-have claim is still an evaluation, and a failed one", async () => {
  const source = fixture();
  const claim = (doc(source).claims as Obj[])[0]!;
  claim.type = "reconcile";
  const { bundle } = await sealEvidenceBundle(source);
  const result = await readResultRoot(await buildVerifiedBundleContext(bundle));
  expect(result.buckets.met).not.toContain("claim-1");
  const totals = mustHaveTotals(result, () => "must_have")!;
  expect(totals.met).toBe(0);
  expect(totals.failed).toBe(1);
  expect(totals.failedUnlisted).toBe(1);
  expect(totals.evaluations).toBe(3);
  const row = assuranceRow(result.claims[0]!, {
    t: (k: string) => k,
    enumWord: (_: string, v: string) => v,
  } as never);
  expect(row[2].sufficiency).toBe("failed");
  expect(row[2].status).toBe("UNKNOWN");
});

it("a claim that also fails a close rule reports the body rule first", async () => {
  const source = fixture();
  const claim = (doc(source).claims as Obj[])[0]!;
  claim.type = "close";
  claim.close = {
    close_state: "AGREED",
    close_ref: { digest_alg: "SHA-256", digest: "a".repeat(64) },
  };
  claim.reconcile = reconcileWith(TALLIES);
  const { bundle } = await sealEvidenceBundle(source);
  const result = await readResultRoot(await buildVerifiedBundleContext(bundle));
  expect(result.claims[0]!.failedOn).toBe("sufficiency");
  expect(result.claims[0]!.failure).toBe(
    "a close claim carries a reconcile body, which only a reconcile claim has",
  );
});

it("a judged claim of an unknown type is not checked", async () => {
  const source = fixture();
  const claims = doc(source).claims as Obj[];
  claims[0]!.type = "example-unknown";
  claims[0]!.tier = "judged";
  const { bundle } = await sealEvidenceBundle(source);
  const context = await buildVerifiedBundleContext(bundle);
  const claim = (await readResultRoot(context)).claims[0]!;
  expect(claim.tier).toBe("judged");
  expect(wordTier(claim)).toBe("recomputed");
  expect(claim.verdict).toBe("not_evaluable");
  expect(claim.presentation.status).toBe("UNKNOWN");
});

it.each([
  ["generic", "result-root-bundle.json"],
  ["outcome", "outcome-report-bundle.json"],
  ["EU", "compliance-bundle.json"],
])(
  "the %s report draws with a requirement claim carrying a body",
  async (_, name) => {
    const source = JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
    ) as Obj;
    if (name === "result-root-bundle.json")
      source.extensions = {
        ...(source.extensions as Obj | undefined),
        "contract-report/v1": {},
      };
    const claim = (doc(source).claims as Obj[])[0]!;
    claim.reconcile = {};
    const { bundle } = await sealEvidenceBundle(source);
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root);
    expect(root.dataset.presentationRefused).toBeUndefined();
    expect(
      root.querySelector('[data-notice="presentation-failed"]'),
    ).toBeNull();
    expect(root.textContent).not.toContain("could not be drawn");
    expect(root.dataset.trustState).toBe("conflicting");
    const opening = root.querySelector("[data-opening]")!;
    expect(opening.textContent).toBe(UNREADABLE_LINE);
    const check = root.querySelector('[data-check="unreadable-claims"]')!;
    expect(check).not.toBeNull();
    expect(check.querySelector("details")!.textContent).toContain(
      "a requirement claim carries a reconcile body",
    );
    // The first screen leads with the failure and shows no tally (#3541). The
    // outcome report has no first screen.
    if (name !== "outcome-report-bundle.json") {
      const screen = root.querySelector("[data-first-screen]")!;
      expect(screen.querySelector(".cv-first-headline")).toBeNull();
      expect(screen.querySelector(".cv-first-counts")).toBeNull();
      expect(screen.querySelector("[data-limit]")!.textContent).toBe(
        `Failed · ${UNREADABLE_LINE}`,
      );
      expect(
        screen.querySelector<HTMLElement>(".cv-first-check")!.dataset["failed"],
      ).toBe("true");
    }
    // Listing the reasons adds no re-check box, and says no command twice.
    expect(root.querySelectorAll("[data-recheck]")).toHaveLength(0);
    const hinted = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, hinted, undefined, {
      verifierHint: "check-this-file",
    });
    expect(hinted.querySelectorAll("[data-recheck]")).toHaveLength(1);
    expect(hinted.querySelectorAll("[data-verifier-hint]")).toHaveLength(1);
    hinted.remove();
    const failed = root.querySelector('[data-total="failed"] strong');
    if (failed !== null) expect(Number(failed.textContent)).toBeGreaterThan(0);
    root.remove();
  },
);

// The generic Result page draws its tiles under the banner's line (#3665).
it("on the generic Result page the unreadable line names the part the counts below leave out", async () => {
  const root = await renderFirstClaimAs("reconcile", {});
  expect(root.querySelector("[data-banner-detail]")!.textContent).toBe(
    'The part of this report for "claim-1" cannot be read. The result tiles below leave it out.',
  );
  // The tiles stay.
  expect(
    root.querySelector<HTMLElement>('[data-core-strip] [data-bucket="met"]')!
      .dataset.count,
  ).toBe("0");
  // The check list and the claim's own note keep the ruled sentence.
  expect(
    root.querySelector('[data-check="unreadable-claims"]')!.firstChild!
      .textContent,
  ).toBe(UNREADABLE_LINE);
});

it("the generic Result page names each part it cannot read", async () => {
  const source = fixture();
  for (const claim of (doc(source).claims as Obj[]).slice(0, 2)) {
    claim.type = "reconcile";
    claim.reconcile = {};
  }
  const root = await render(source);
  expect(root.querySelector("[data-banner-detail]")!.textContent).toBe(
    'The parts of this report for "claim-1", "claim-2" cannot be read. The result tiles below leave them out.',
  );
});

it("a report whose claims do not fit its layout names the part the counts leave out", async () => {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "compliance-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const claim = (doc(source).claims as Obj[])[0]!;
  claim.type = "reconcile";
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  expect(root.querySelector('[data-notice="card-unfit"]')).not.toBeNull();
  expect(root.querySelector("[data-banner-detail]")!.textContent).toBe(
    `The part of this report for "${claim.id as string}" cannot be read. The result tiles below leave it out.`,
  );
});

it("an id holding a comma or a quote still reads as one part", () => {
  expect(unreadableCountedLine(["A, B", 'C"D'])).toBe(
    'The parts of this report for "A, B", "C\\"D" cannot be read. The result tiles below leave them out.',
  );
});

// The producer's figure above the tiles can still count the claim, so the line
// speaks only of the tiles (#3665).
it("the line stays true beside a producer's unknown-result figure", async () => {
  const source = fixture();
  const claim = (doc(source).claims as Obj[])[0]!;
  claim.type = "reconcile";
  claim.reconcile = {};
  (
    (source.disclosures as Obj).result as {
      agent_input: { aggregate: { coverage: Obj } };
    }
  ).agent_input.aggregate.coverage.unknown_count = 1;
  const root = await render(source);
  expect(root.querySelector("[data-banner-detail]")!.textContent).toBe(
    'The part of this report for "claim-1" cannot be read. The result tiles below leave it out.',
  );
  // The producer's figure stands above the tiles, marked as not borne out.
  expect(root.querySelector("[data-core-strip]")!.textContent).toContain(
    "1 rule check with an unknown result",
  );
  // The met tile counts nothing: the claim is listed as failed, not met.
  expect(
    root.querySelector<HTMLElement>('[data-core-strip] [data-bucket="met"]')!
      .dataset.count,
  ).toBe("0");
  const lists = root.querySelector('[data-buckets="verdict"]')!;
  expect(
    lists.querySelector('[data-bucket="failed"] [data-claim-ref="claim-1"]'),
  ).not.toBeNull();
  expect(
    lists.querySelector('[data-bucket="met"] [data-claim-ref="claim-1"]'),
  ).toBeNull();
});
