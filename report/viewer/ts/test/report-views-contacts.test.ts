// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#801 (docs/design/report-views.md section 6, By contact),
// from the PR's first review round: By contact groups by each contact's whole
// key (two whose short labels agree stay two contacts, the later labelled
// apart) and never prints the key; each contact lists its counts per
// requirement, "Not run" where none of its conversations reached one, each
// count linking to a row of the group that holds such a claim; each verdict
// count of a group links to a row with that verdict. Two verified roots of
// one case that disagree leave the case with no contact, whatever the order
// (report-views-shared-copy.test.ts reads committed contacts from sealed
// case bundles, in Node).

import { describe, expect, it } from "vitest";
import { committedContacts, noteContact } from "../src/case-nested.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import {
  buildContactView,
  type ViewClaim,
  type ViewSource,
} from "../src/report-view-panels.js";

// A and B share their short label (head 6, tail 4); C does not.
const A = `abcdef${"1".repeat(54)}0000`;
const B = `abcdef${"2".repeat(54)}0000`;
const C = `123456${"3".repeat(54)}9999`;
const short = (key: string): string => `${key.slice(0, 6)}…${key.slice(-4)}`;

const CONTACT: Record<string, string> = { c1: A, c2: A, c3: B, c4: C };
const claims: ViewClaim[] = [
  { id: "c1::r1", caseId: "c1", requirement: "r1", verdict: "met" },
  { id: "c1::r2", caseId: "c1", requirement: "r2", verdict: "not_met" },
  { id: "c2::r1", caseId: "c2", requirement: "r1", verdict: "not_met" },
  { id: "c3::r1", caseId: "c3", requirement: "r1", verdict: "met" },
  { id: "c4::r2", caseId: "c4", requirement: "r2", verdict: "met" },
  { id: "c5::r1", caseId: "c5", requirement: "r1", verdict: "met" },
];
const source: ViewSource = {
  requirements: [
    { key: "r1", label: "Rule one" },
    { key: "r2", label: "Rule two" },
  ],
  claims,
  cases: ["c1", "c2", "c3", "c4", "c5"].map((id) => ({
    id,
    name: `Case ${id}`,
    card: () => document.createElement("details"),
  })),
  contactOf: (caseId) => CONTACT[caseId],
  contactLabel: short,
};

const draw = (): HTMLElement =>
  document.body.appendChild(buildContactView(source, DEFAULT_WORDS.lines));

const contacts = (body: HTMLElement): HTMLElement[] => [
  ...body.querySelectorAll<HTMLElement>(
    '.vs-group:not([data-group="unknown"])',
  ),
];

/** The cases a group's rows name. */
const casesOf = (group: HTMLElement): string[] =>
  [...group.querySelectorAll<HTMLElement>(".vs-row")].map(
    (r) => r.dataset.rowCase!,
  );

/** The element a link's fragment names, which must lie in `scope`. */
function target(scope: HTMLElement, link: HTMLAnchorElement): HTMLElement {
  const id = link.getAttribute("href")!.slice(1);
  const at = scope.ownerDocument.getElementById(id);
  expect(at, id).not.toBeNull();
  expect(scope.contains(at), id).toBe(true);
  return at!;
}

describe("By contact", () => {
  it("groups by the whole key, labels two that look alike apart, and never prints a key", () => {
    const body = draw();
    const groups = contacts(body);
    expect(groups.map(casesOf)).toEqual([["c1", "c2"], ["c3"], ["c4"]]);
    expect(
      groups.map((g) => g.querySelector(":scope > h3")!.textContent),
    ).toEqual([
      `Contact ${short(A)}`,
      `Contact ${short(B)} (2)`,
      `Contact ${short(C)}`,
    ]);
    expect(
      casesOf(body.querySelector<HTMLElement>('[data-group="unknown"]')!),
    ).toEqual(["c5"]);
    for (const key of [A, B, C])
      expect(body.outerHTML.includes(key), key).toBe(false);
    body.remove();
  });

  it("counts each contact's claims per requirement, Not run where it reached none, each count linking to a row holding such a claim", () => {
    const body = draw();
    const [first, second] = contacts(body);
    const lines = (group: HTMLElement): string[] =>
      [...group.querySelectorAll<HTMLElement>(".vs-reqs > li")].map((li) =>
        (li.textContent ?? "").replace(/\s+/gu, " ").trim(),
      );
    expect(lines(first!)).toEqual([
      "Rule one Met 1 · Not met 1",
      "Rule two Not met 1",
    ]);
    expect(lines(second!)).toEqual(["Rule one Met 1", "Rule two Not run"]);
    for (const group of contacts(body))
      for (const li of group.querySelectorAll<HTMLElement>(".vs-reqs > li"))
        for (const link of li.querySelectorAll<HTMLAnchorElement>("a")) {
          const row = target(group, link).closest<HTMLElement>(".vs-row")!;
          const held = row.dataset.rowClaims!.split(" ");
          expect(
            claims.some(
              (c) =>
                held.includes(c.id) &&
                c.requirement === li.dataset.requirement &&
                c.verdict === link.dataset.verdict,
            ),
            link.getAttribute("href")!,
          ).toBe(true);
        }
    body.remove();
  });

  it("each verdict count of a group links to a row with that verdict", () => {
    const body = draw();
    const group = contacts(body)[0]!;
    const links = [
      ...group.querySelectorAll<HTMLAnchorElement>(":scope > .vs-counts a"),
    ];
    expect(links.map((l) => l.dataset.verdict)).toEqual(["met", "not_met"]);
    const rows = links.map(
      (l) => target(group, l).closest<HTMLElement>(".vs-row")!,
    );
    for (const [i, row] of rows.entries())
      expect(row.dataset.rowVerdicts!.split(" ")).toContain(
        links[i]!.dataset.verdict,
      );
    body.remove();
  });
});

describe("a copy that does not group its contacts (Sherlock2, PR review)", () => {
  it("puts a case with a recorded contact under Contact withheld in this copy, one with none under No contact recorded, and says so", () => {
    const body = document.body.appendChild(
      buildContactView(
        {
          ...source,
          contactOf: () => undefined,
          contactWithheld: (caseId) => caseId !== "c5",
        },
        DEFAULT_WORDS.lines,
      ),
    );
    expect(body.querySelector('[data-view-none="contact"]')?.textContent).toBe(
      "This copy withholds contacts, so its conversations are not grouped by contact.",
    );
    expect(body.textContent).not.toContain("No contact is recorded");
    const groups = [...body.querySelectorAll<HTMLElement>(".vs-group")];
    expect(
      groups.map((g) => [
        g.querySelector(":scope > h3")!.textContent,
        casesOf(g),
      ]),
    ).toEqual([
      ["Contact withheld in this copy", ["c1", "c2", "c3", "c4"]],
      ["No contact recorded", ["c5"]],
    ]);
    // One partition: the two catch-alls hold every claim once.
    expect(groups.reduce((n, g) => n + Number(g.dataset.groupClaims), 0)).toBe(
      claims.length,
    );
    body.remove();
  });
});

describe("noteContact: two roots of one case that disagree", () => {
  for (const order of [
    [A, B],
    [B, A],
    [A, B, A],
  ])
    it(`leave the case with no contact (${order.map(short).join(", ")})`, () => {
      const found = new Map<string, string>();
      const conflicted = new Set<string>();
      for (const c of order) noteContact(found, conflicted, "case-1", c);
      expect(found.has("case-1")).toBe(false);
    });

  it("a Result whose only committed contact conflicted still takes its contacts from the roots, none for that case", () => {
    const found = new Map<string, string>();
    const conflicted = new Set<string>();
    noteContact(found, conflicted, "case-1", A);
    noteContact(found, conflicted, "case-1", B);
    const committed = committedContacts(found, conflicted);
    expect(committed).toBeDefined();
    expect(committed!.size).toBe(0);
    expect(committedContacts(new Map(), new Set())).toBeUndefined();
  });

  it("two roots that agree keep the contact", () => {
    const found = new Map<string, string>();
    const conflicted = new Set<string>();
    noteContact(found, conflicted, "case-1", A);
    noteContact(found, conflicted, "case-1", A);
    expect(found.get("case-1")).toBe(A);
  });
});
