// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#906: the records footnote counts what the bundle carries, so
// a week built after its month from one shelf can carry more of the book's
// records, as headers only, than the month does. The footnote now says how
// many are shown and how many are headers only, and that the count follows
// the bundle, not the period.
//
// capsule-viewer#889, on the EU AI Act card: a --payloads none session names
// its case record as withheld and dates the sealing by the case record's own
// commit when no report does.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { recordSplit } from "../src/report-marks.js";
import { registerCaseDays } from "../src/case-day.js";
import {
  markCaseTextWithheld,
  withheldCaseOf,
  withheldSealedDay,
} from "../src/case-text-withheld.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
  nestCases,
  statePins,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/** One shelf's case-set bundle carrying `extra` more of the book's records as headers only (no disclosure). */
async function shelf(
  name: string,
  extra: number,
  committedAt?: (conversation: string) => string | undefined,
): Promise<{ bundle: Obj; caseDays: Record<string, string> }> {
  const source = fixture(name);
  const conversations = conversationsOf(source);
  makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" }, committedAt);
  for (let i = 0; i < extra; i++)
    (source.records as Obj[]).push({ capsule_id: `shelf-header-${i}` });
  const { bundle, ids } = await sealEvidenceBundle(source);
  const caseDays: Record<string, string> = {};
  for (const c of conversations) caseDays[ids[caseBundleId(c)]!] = "2025-06-03";
  return { bundle: bundle as Obj, caseDays };
}

async function render(bundle: Obj, options: Obj): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, options);
  return root;
}

/** Open every toggle, a few rounds, so lazily built parts are drawn. */
function openAll(root: HTMLElement): HTMLElement {
  for (let round = 0; round < 4; round++)
    for (const d of root.querySelectorAll("details")) {
      if ((d as HTMLDetailsElement).open) continue;
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
    }
  return root;
}

const SPLIT =
  /This copy shows ([\d,]+) of these records\. The other ([\d,]+) are included sealed, with nothing of them shown, so that the book's membership can be proved\. The count follows what the bundle carries, not the report's period, so a report of a shorter period can show more records\./u;

describe("the records footnote of a week and a month from one shelf (#906)", () => {
  for (const [page, file] of [
    ["the outcome page", "outcome-report-bundle.json"],
    ["the EU AI Act card", "compliance-bundle.json"],
  ] as const)
    it(`${page}: each bundle's footnote says how many records it shows and how many are headers only`, async () => {
      const month = await shelf(file, 3);
      const week = await shelf(file, 12);
      const counts: [number, number][] = [];
      for (const { bundle, caseDays } of [month, week]) {
        const split = recordSplit(bundle)!;
        const text = openAll(await render(bundle, { caseDays })).textContent!;
        const m = SPLIT.exec(text);
        expect(m).not.toBeNull();
        expect([m![1], m![2]]).toEqual([
          split.disclosed.toLocaleString(),
          split.headerOnly.toLocaleString(),
        ]);
        counts.push([split.disclosed, split.headerOnly]);
      }
      // One shelf: the same records shown, the week carrying more headers.
      expect(counts[0]![0]).toBe(counts[1]![0]);
      expect(counts[1]![1] - counts[0]![1]).toBe(9);
    });
});

describe("recordSplit", () => {
  it("counts a record shown only when its entry carries the record's input", () => {
    expect(
      recordSplit({
        records: [
          { capsule_id: "a" },
          { capsule_id: "b" },
          { capsule_id: "c" },
        ],
        disclosures: { a: { agent_input: {} }, b: {} },
      }),
    ).toEqual({ disclosed: 1, headerOnly: 2 });
  });

  it("counts a record whose entry discloses only its output as shown", () => {
    expect(
      recordSplit({
        records: [{ capsule_id: "a" }, { capsule_id: "b" }],
        disclosures: { a: { agent_output: {} } },
      }),
    ).toEqual({ disclosed: 1, headerOnly: 1 });
  });

  it("counts a record that carries its header inline as shown", () => {
    expect(
      recordSplit({
        records: [
          { capsule_id: "a", evidence_record_header: { record_type: "x" } },
          { capsule_id: "b" },
        ],
        disclosures: {},
      }),
    ).toEqual({ disclosed: 1, headerOnly: 1 });
  });

  it("says nothing when every record is disclosed, or the bundle has no records list", () => {
    expect(
      recordSplit({
        records: [{ capsule_id: "a" }],
        disclosures: { a: { agent_input: {} } },
      }),
    ).toBeUndefined();
    expect(recordSplit({ disclosures: {} })).toBeUndefined();
    expect(recordSplit(null)).toBeUndefined();
  });
});

describe("a --payloads none session on the EU AI Act card (#889)", () => {
  const FILE = "compliance-bundle.json";

  it("dates the sealing by its case record's commit and names that record as withheld", async () => {
    const { bundle, caseDays } = await shelf(
      FILE,
      0,
      () => "2025-07-01T10:18:07.23796Z",
    );
    const text = openAll(await render(bundle, { caseDays })).textContent!;
    expect(text).toContain(
      "2025-07-01: the day the case record was sealed. The judging itself is not dated here, because this copy withholds the judge's reports.",
    );
    expect(text).toContain("(its contents are withheld in this copy)");
    expect(text).not.toContain("not stated by the reports");
    // The requirement's wording is in the withheld reports, not missing.
    expect(text).toContain(
      "This copy withholds the judge's reports, so it cannot show the rule's wording the judge was given.",
    );
    expect(text).not.toContain("no cited report states it");
  });

  it("a case record with no commit time names the record and invents no day", async () => {
    const { bundle, caseDays } = await shelf(FILE, 0);
    const text = openAll(await render(bundle, { caseDays })).textContent!;
    expect(text).not.toContain("the day the case record was sealed");
    expect(text).toContain("(its contents are withheld in this copy)");
  });

  it("without caseDays the session's sealed day is not taken from the case record", async () => {
    const { bundle } = await shelf(FILE, 0, () => "2025-07-01T10:18:07Z");
    const text = openAll(await render(bundle, {})).textContent!;
    expect(text).not.toContain("the day the case record was sealed");
  });
});

describe("withheldSealedDay: a case record's day dates the sealing only when nothing else can (#889)", () => {
  const caseBundle = (payloads: string) => ({
    agentInput: {
      state: "disclosed",
      payload: {
        record_type: "case_bundle",
        committed_at: "2025-07-01T10:18:07Z",
        statement: { case: "conv", payloads },
      },
    },
  });
  const report = {
    agentInput: {
      state: "disclosed",
      payload: { record_type: "report", period: "day:2025-06-20" },
    },
  };
  const setup = (days: boolean) => {
    const a = { id: "conv::r1", evidence: [{ digest: "cb" }] };
    const b = {
      id: "conv::r2",
      evidence: [{ digest: "rep" }, { digest: "cb" }],
    };
    const result = {
      claims: [a, b],
      records: new Map<string, unknown>([
        ["cb", caseBundle("none")],
        ["rep", report],
      ]),
    } as unknown as ResultRoot;
    markCaseTextWithheld(result);
    registerCaseDays(
      result,
      days ? new Map([["cb", "2025-06-03"]]) : undefined,
    );
    const claims = result.claims as unknown as ResultClaim[];
    return { result, a: claims[0]!, b: claims[1]! };
  };

  it("the case record's commit day, when the case is dated by it and no report states a day", () => {
    const { result, a } = setup(true);
    const found = withheldCaseOf(result, [a], "conv")!;
    expect(found).toEqual({ recordId: "cb", sealedDay: "2025-07-01" });
    expect(withheldSealedDay(result, [a], found)).toBe("2025-07-01");
  });

  it("a later claim whose report states a day keeps the reports' day", () => {
    const { result, a, b } = setup(true);
    const found = withheldCaseOf(result, [a, b], "conv")!;
    expect(withheldSealedDay(result, [a, b], found)).toBeUndefined();
  });

  it("a case not dated by caseDays takes no day from its case record", () => {
    const { result, a } = setup(false);
    const found = withheldCaseOf(result, [a], "conv")!;
    expect(withheldSealedDay(result, [a], found)).toBeUndefined();
  });

  it("a case record that names another case, or was sealed selected, is no withheld case", () => {
    const { result, a } = setup(true);
    expect(withheldCaseOf(result, [a], "other")).toBeUndefined();
    (result.records as Map<string, unknown>).set("cb", caseBundle("selected"));
    expect(withheldCaseOf(result, [a], "conv")).toBeUndefined();
  });
});

// Hand run of capsule-viewer#931 (quickstart airline week): the week page was
// titled with its whole month, and its Day by day list skipped the day with
// no case that the calendar below it marks "No cases".
describe("a case-set page's title and Day by day follow its period", () => {
  async function page(period: {
    from: string;
    to: string;
  }): Promise<HTMLElement> {
    const source = fixture("outcome-report-bundle.json");
    const conversations = conversationsOf(source);
    makeCaseSet(source, period);
    const { bundle, ids } = await sealEvidenceBundle(source);
    const caseDays: Record<string, string> = {};
    for (const [i, c] of conversations.entries())
      caseDays[ids[caseBundleId(c)]!] = i < 20 ? "2025-06-02" : "2025-06-05";
    return render(bundle as Obj, { caseDays });
  }
  const days = (root: HTMLElement): string[] =>
    [
      ...root.querySelectorAll<HTMLElement>('[data-section="calendar"] .day'),
    ].map(
      (d) => `${d.dataset.day}${d.dataset.noCases === "true" ? " none" : ""}`,
    );

  it("a week keeps the plain title; the whole month is titled by its month", async () => {
    const week = await page({ from: "2025-06-01", to: "2025-06-07" });
    expect(week.querySelector("h1")?.textContent).toBe("Outcome report");
    week.remove();
    const month = await page({ from: "2025-06-01", to: "2025-06-30" });
    expect(month.querySelector("h1")?.textContent).toBe(
      "Outcome report: conversations of June 2025",
    );
    month.remove();
  });

  it("Day by day lists the days between its dated days that hold no case, as No cases", async () => {
    const root = await page({ from: "2025-06-01", to: "2025-06-07" });
    expect(days(root)).toEqual([
      "2025-06-02",
      "2025-06-03 none",
      "2025-06-04 none",
      "2025-06-05",
    ]);
    const empty = root.querySelector<HTMLElement>(
      '[data-section="calendar"] [data-no-cases="true"]',
    );
    expect(empty?.textContent).toBe("2025-06-03No cases");
    root.remove();
  });
});

// Review round 4 of #931: a case whose every claim is not yet in force is not
// among the report's days, but it is a case. A page that shows such a case's
// reports does not say the reports are withheld, and its day is not drawn as
// a day with no cases.
describe("a not-yet-in-force case on a case-set page (#931 round 4)", () => {
  it("keeps the page's wording lines and its day out of No cases", async () => {
    const source = fixture("outcome-report-bundle.json");
    const conversations = conversationsOf(source);
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    await statePins(source, () => "mock");
    // The first case is shown (a nested bundle); every other is withheld.
    await nestCases(source, { cases: 1 });
    // applies_from is one per requirement: one requirement is later for
    // every case, and the first case keeps only that requirement's claim, so
    // every claim it has is later.
    const first = conversations[0]!;
    const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
    const claims = doc.claims as Obj[];
    const later = String(claims[0]!.requirement_ref);
    const dropped = new Set<string>();
    const laterIds = new Set<string>();
    doc.claims = claims.filter((claim) => {
      const id = String(claim.id);
      if (claim.requirement_ref === later) {
        claim.applies_from = "2099-01-01";
        laterIds.add(id);
        return true;
      }
      if (id.startsWith(`${first}::`)) {
        dropped.add(id);
        return false;
      }
      return true;
    });
    const aggregate = doc.aggregate as Obj;
    const buckets = aggregate.buckets as Record<string, string[]>;
    let moved = 0;
    for (const key of Object.keys(buckets)) {
      const kept = buckets[key]!.filter(
        (id) => !laterIds.has(id) && !dropped.has(id),
      );
      moved += buckets[key]!.length - kept.length;
      buckets[key] = kept;
    }
    const coverage = aggregate.coverage as Obj;
    coverage.evaluated_population =
      (coverage.evaluated_population as number) - moved;
    coverage.not_yet_in_force = laterIds.size;
    const sealed = await sealEvidenceBundle(source);
    const caseDays: Record<string, string> = {};
    for (const [i, c] of conversations.entries())
      caseDays[sealed.ids[caseBundleId(c)]!] =
        i === 0 ? "2025-06-05" : i < 20 ? "2025-06-03" : "2025-06-07";
    const root = openAll(await render(sealed.bundle as Obj, { caseDays }));
    const drawn = [
      ...root.querySelectorAll<HTMLElement>('[data-section="calendar"] .day'),
    ].map(
      (d) => `${d.dataset.day}${d.dataset.noCases === "true" ? " none" : ""}`,
    );
    expect(drawn).toEqual([
      "2025-06-03",
      "2025-06-04 none",
      "2025-06-06 none",
      "2025-06-07",
    ]);
    // One shown case's reports: the rule list and the wording note do not
    // say the reports are withheld (each withheld case's own gap line still
    // does).
    const terms = root.querySelector<HTMLElement>('[data-section="terms"]')!;
    expect(terms).not.toBeNull();
    expect(terms.textContent).not.toContain(
      "This copy withholds the judge's reports",
    );
    root.remove();
  });
});
