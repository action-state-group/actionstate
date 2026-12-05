// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#828: a page built over a case set draws each conversation
// under the day of its case's first source row, which evidencebook's report
// build hands the page as the `caseDays` option (by the id of the case_bundle
// record a claim cites), and states the Result's period from its case_set
// record. The viewer invents no day: a Result with no `caseDays`, or whose
// claims cite none of those records, is dated as before.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";
import {
  buildVerifiedBundleContext,
  renderEvidenceGraph,
} from "../src/browser.js";
import {
  caseDayOf,
  caseSetDaysOf,
  isCaseSet,
  registerCaseDays,
} from "../src/case-day.js";
import {
  CASE_SET_ID,
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/** Seal the fixture as a case-set Result and render it with the case days given by conversation. */
async function renderCaseSet(
  name: string,
  days: (conversations: string[]) => Record<string, string>,
  period?: { from: string; to: string },
  withDays = true,
): Promise<HTMLElement> {
  const source = fixture(name);
  const conversations = conversationsOf(source);
  makeCaseSet(source, period);
  const { bundle, ids } = await sealEvidenceBundle(source);
  const byConversation = days(conversations);
  const caseDays: Record<string, string> = {};
  for (const [conversation, day] of Object.entries(byConversation))
    caseDays[ids[caseBundleId(conversation)]!] = day;
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    withDays ? { caseDays } : {},
  );
  return root;
}

/** Toggle 1 on every test row: builds each session list. */
function expand(root: HTMLElement): HTMLElement {
  for (const line of root.querySelectorAll(
    'details[data-level="1"].line, details[data-level="1"].rx',
  )) {
    (line as HTMLDetailsElement).open = true;
    line.dispatchEvent(new Event("toggle"));
  }
  return root;
}

/** The report proofs' methodology part, opened. */
function methodology(root: HTMLElement): HTMLElement {
  const proofs = root.querySelector<HTMLDetailsElement>(
    '[data-section="report-proofs"] details[data-level="2"]',
  )!;
  proofs.open = true;
  proofs.dispatchEvent(new Event("toggle"));
  return proofs.querySelector<HTMLElement>('[data-section="methodology"]')!;
}

const sessionDays = (root: HTMLElement): string[] =>
  [...expand(root).querySelectorAll<HTMLElement>("details[data-session]")].map(
    (a) => a.textContent!,
  );

describe("the compliance card over a case set", () => {
  const FILE = "compliance-bundle.json";
  it("two source days: each session is dated by its case's day, the period spans the stated period, and judged days stay the sealed day", async () => {
    const root = await renderCaseSet(
      FILE,
      ([a, b]) => ({ [a!]: "2025-06-03", [b!]: "2025-06-04" }),
      { from: "2025-06-01", to: "2025-06-30" },
    );
    const headers = sessionDays(root);
    expect(headers).toHaveLength(2);
    expect(headers.some((h) => h.includes("2025-06-03"))).toBe(true);
    expect(headers.some((h) => h.includes("2025-06-04"))).toBe(true);
    const period =
      methodology(root).querySelector<HTMLElement>("[data-period]");
    expect(period).not.toBeNull();
    expect(period!.textContent).toBe("2025-06-01 – 2025-06-30");
  });

  it("an offset crossing UTC midnight: the day is the builder's UTC day, drawn as given", async () => {
    // 2025-06-03T23:30:00-05:00 is 2025-06-04T04:30:00Z: the builder says 06-04.
    const root = await renderCaseSet(FILE, ([a, b]) => ({
      [a!]: "2025-06-04",
      [b!]: "2025-06-04",
    }));
    for (const header of sessionDays(root)) {
      expect(header).toContain("2025-06-04");
      expect(header).not.toContain("2025-06-03");
    }
  });

  it("a case with no entry keeps the day its reports state; an invalid day is ignored", async () => {
    const root = await renderCaseSet(FILE, ([a, b]) => ({
      [a!]: "2025-06-03",
      [b!]: "not-a-day",
    }));
    const headers = sessionDays(root);
    expect(headers.filter((h) => h.includes("2025-06-03"))).toHaveLength(1);
    expect(headers.every((h) => !h.includes("not-a-day"))).toBe(true);
  });

  it("without caseDays the page is dated as before (nothing invented)", async () => {
    const root = await renderCaseSet(FILE, () => ({}), undefined, false);
    expect(methodology(root).textContent).not.toContain("2025-06");
    for (const header of sessionDays(root))
      expect(header).not.toMatch(/2025-06/u);
  });
});

describe("the outcome page over a case set", () => {
  const FILE = "outcome-report-bundle.json";
  const calendar = (root: HTMLElement) =>
    [
      ...root.querySelectorAll<HTMLElement>('[data-section="calendar"] .day'),
    ].map((d) => ({
      day: d.dataset.day,
      total: d.dataset.total,
    }));
  const period = (root: HTMLElement): string | undefined =>
    root
      .querySelector<HTMLElement>('[data-section="meta"] [data-period]')
      ?.textContent?.replace(/^(Selection period|Conversation dates)/u, "");

  it("two source days: one 'Day by day' entry per day with its count, none `unknown`; the header shows the case set's period", async () => {
    const root = await renderCaseSet(
      FILE,
      (conversations) =>
        Object.fromEntries(
          conversations.map((c, i) => [
            c,
            i < 20 ? "2025-06-03" : "2025-06-04",
          ]),
        ),
      { from: "2025-06-01", to: "2025-06-30" },
    );
    expect(calendar(root)).toEqual([
      { day: "2025-06-03", total: "20" },
      { day: "2025-06-04", total: "30" },
    ]);
    expect(period(root)).toBe("2025-06-01 – 2025-06-30");
    // A stated period is the one the cases were selected from (#834).
    expect(
      root.querySelector('[data-section="meta"] [data-period]')!.textContent,
    ).toMatch(/^Selection period/u);
    // The sealed day stays what the reports say (here, none are in the page).
    // "Report sealed" is the Result's own seal, not the reports' days (#834).
    expect(
      root.querySelector('[data-section="meta"] [data-sealed]')!.textContent,
    ).toMatch(
      /^Report sealed(\d{4}-\d{2}-\d{2} \(UTC\)|not stated in this bundle)$/u,
    );
  });

  it("a case with no entry stays under the day its reports state; a day not given is not invented", async () => {
    const root = await renderCaseSet(FILE, (conversations) => ({
      [conversations[0]!]: "2025-06-03",
    }));
    const days = calendar(root);
    expect(days.find((d) => d.day === "2025-06-03")).toEqual({
      day: "2025-06-03",
      total: "1",
    });
    expect(days.reduce((n, d) => n + Number(d.total), 0)).toBe(50);
  });

  it("without caseDays the calendar is the one the reports give (a report.sh Result is unchanged)", async () => {
    const source = fixture(FILE);
    const { bundle } = await sealEvidenceBundle(source);
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root);
    expect(calendar(root)).toEqual([{ day: "2026-09-23", total: "50" }]);
    expect(period(root)).toBeUndefined();
  });
});

describe("a day keyed by a record that is not a case_bundle", () => {
  it("is ignored: the case_set record, or an ordinary report, never dates a session", async () => {
    const source = fixture("compliance-bundle.json");
    makeCaseSet(source);
    const { bundle, ids } = await sealEvidenceBundle(source);
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, {
      caseDays: { [ids[CASE_SET_ID]!]: "2025-06-03" },
    });
    for (const header of sessionDays(root))
      expect(header).not.toContain("2025-06-03");
  });
});

describe("renders never share a page's case days", () => {
  it("two renders of one verified context: one with caseDays, one without, in parallel", async () => {
    const source = fixture("compliance-bundle.json");
    const [a] = conversationsOf(source);
    makeCaseSet(source);
    const { bundle, ids } = await sealEvidenceBundle(source);
    const context = await buildVerifiedBundleContext(bundle);
    const dated = document.body.appendChild(document.createElement("main"));
    const plain = document.body.appendChild(document.createElement("main"));
    await Promise.all([
      renderEvidenceGraph(context, dated, undefined, {
        caseDays: { [ids[caseBundleId(a!)]!]: "2025-06-03" },
      }),
      renderEvidenceGraph(context, plain),
    ]);
    expect(sessionDays(dated).some((h) => h.includes("2025-06-03"))).toBe(true);
    for (const header of sessionDays(plain))
      expect(header).not.toContain("2025-06-03");
  });
});

describe("caseDayOf takes a day only from a disclosed case_bundle header", () => {
  const record = (state: string, payload: unknown): unknown => ({
    agentInput: { state, payload },
  });
  const result = (records: Record<string, unknown>) =>
    ({
      claims: [],
      records: new Map(Object.entries(records)),
    }) as unknown as ResultRoot;
  const claim = (digest: string) =>
    ({ evidence: [{ digest }] }) as unknown as ResultClaim;
  it.each([
    [
      "a disclosed case_bundle header",
      record("disclosed", { record_type: "case_bundle" }),
      "2025-06-03",
    ],
    ["a withheld record", record("withheld", undefined), undefined],
    ["a disclosed report", record("disclosed", { period: "x" }), undefined],
    ["a missing record", undefined, undefined],
  ])("%s", (_name, rec, want) => {
    const root = result(rec === undefined ? {} : { d: rec });
    registerCaseDays(root, new Map([["d", "2025-06-03"]]));
    expect(caseDayOf(root, [claim("d")])).toBe(want);
  });
});

describe("isCaseSet reads the page's days as caseDayOf does (capsule-viewer#887)", () => {
  const bundleRecord = {
    agentInput: { state: "disclosed", payload: { record_type: "case_bundle" } },
  };
  const report = {
    agentInput: { state: "disclosed", payload: { record_type: "report" } },
  };
  const root = (cited: string, records: Record<string, unknown>) =>
    ({
      claims: [{ evidence: [{ digest: cited }] }],
      records: new Map(Object.entries(records)),
    }) as unknown as ResultRoot;
  it("a day for a case_bundle record a claim cites directly makes a case set", () => {
    const r = root("case", { case: bundleRecord });
    registerCaseDays(r, new Map([["case", "2025-06-03"]]));
    expect(isCaseSet(r)).toBe(true);
  });
  it("a day for a case_bundle reached only through a cited report does not", () => {
    // AAC puts a report's own evidence into result.records too; the claim
    // cites only the report.
    const r = root("report", { report, case: bundleRecord });
    registerCaseDays(r, new Map([["case", "2025-06-03"]]));
    expect(isCaseSet(r)).toBe(false);
  });
  it("a day keyed to no record does not, and no days at all does not", () => {
    const r = root("report", { report });
    registerCaseDays(r, new Map([["nothing", "2025-06-03"]]));
    expect(isCaseSet(r)).toBe(false);
    registerCaseDays(r, undefined);
    expect(isCaseSet(r)).toBe(false);
  });
});

describe("caseSetDaysOf gives a calendar the days of the Result's cases (#905, #909)", () => {
  const bundleRecord = {
    agentInput: { state: "disclosed", payload: { record_type: "case_bundle" } },
  };
  const report = {
    agentInput: { state: "disclosed", payload: { record_type: "report" } },
  };
  const root = (cited: string[], records: Record<string, unknown>) =>
    ({
      claims: cited.map((digest) => ({ evidence: [{ digest }] })),
      records: new Map(Object.entries(records)),
    }) as unknown as ResultRoot;
  it("the days given for the case_bundle records the claims cite", () => {
    const r = root(["a", "b"], { a: bundleRecord, b: bundleRecord });
    const days = new Map([
      ["a", "2025-06-03"],
      ["b", "2025-06-05"],
      ["c", "2025-06-09"],
    ]);
    expect([...caseSetDaysOf(r, days)!.days].sort()).toEqual([
      "2025-06-03",
      "2025-06-05",
    ]);
  });
  // #942: each case once, on the day the card gives it, with the record that
  // names it as its link's fallback.
  const named = (c: string) => ({
    agentInput: {
      state: "disclosed",
      payload: { record_type: "case_bundle", statement: { case: c } },
    },
  });
  const claims = (
    pairs: [string, string][],
    records: Record<string, unknown>,
  ) =>
    ({
      claims: pairs.map(([id, digest]) => ({ id, evidence: [{ digest }] })),
      records: new Map(Object.entries(records)),
    }) as unknown as ResultRoot;
  it("lists each case on its day, once, with the record that names it", () => {
    const r = claims(
      [
        ["t1::rule-a", "a"],
        ["t1::rule-b", "a"],
        ["t2::rule-a", "b"],
      ],
      { a: named("urn:t1"), b: named("t2") },
    );
    const days = new Map([
      ["a", "2025-06-03"],
      ["b", "2025-06-03"],
    ]);
    expect(caseSetDaysOf(r, days)!.cases.get("2025-06-03")).toEqual([
      { id: "t1", record: "a" },
      { id: "t2", record: "b" },
    ]);
  });
  it("a case its records date on two days is listed on neither, as its card dates it on none; whatever the claim order", () => {
    const pairs: [string, string][] = [
      ["t1::rule-a", "a"],
      ["t1::rule-b", "b"],
    ];
    const records = { a: named("t1"), b: named("t1") };
    const days = new Map([
      ["a", "2025-06-03"],
      ["b", "2025-06-05"],
    ]);
    for (const order of [pairs, [...pairs].reverse()]) {
      const got = caseSetDaysOf(claims(order, records), days)!;
      expect([...got.cases.values()].flat()).toEqual([]);
      // The days still count as case days.
      expect([...got.days].sort()).toEqual(["2025-06-03", "2025-06-05"]);
    }
  });
  it("a case whose dating record names another case is listed with no record to fall back on", () => {
    const r = claims([["t1::rule-a", "a"]], { a: named("t9") });
    expect(
      caseSetDaysOf(r, new Map([["a", "2025-06-03"]]))!.cases.get("2025-06-03"),
    ).toEqual([{ id: "t1" }]);
  });
  it("no days, or days for no cited case_bundle: not a case set's calendar", () => {
    expect(caseSetDaysOf(root(["a"], { a: bundleRecord }), undefined)).toBe(
      undefined,
    );
    expect(
      caseSetDaysOf(root(["r"], { r: report }), new Map([["r", "2025-06-03"]])),
    ).toBeUndefined();
  });
});
