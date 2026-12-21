// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
//
// capsule-viewer#1281: a report page says each thing once. The proof
// explanation is printed once, at page level; a rule row's case link lands on
// the card with that rule marked; a case with nothing to draw says so in one
// line.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { VIEWSET_CSS } from "../src/report-front.js";
import {
  caseAddress,
  caseHref,
  fillForNoScript,
  markRule,
  ruleAddress,
} from "../src/report-levels.js";
import {
  spotCheckCard,
  spotCheckEmpty,
  type SpotCheck,
} from "../src/spot-check.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function renderAt(source: Obj, hash: string): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.createElement("main");
  document.body.append(root);
  window.location.hash = hash;
  await renderEvidenceGraph(bundle, root);
  return root;
}

afterEach(() => {
  window.location.hash = "";
  document.body.replaceChildren();
});

const W = DEFAULT_WORDS.lines;

const bare: SpotCheck = {
  transcript: { state: "absent" },
  rules: [
    {
      name: "r",
      ref: "a.b",
      worded: { text: "not met", tone: "bad" } as never,
      verdict: "not_met",
      drawnVerdict: "not_met",
      wording: { text: "", source: "unstated" },
      noNote: "The judge left no notes.",
    },
  ],
};

it("a case with no conversation, wording or notes is empty; any one of them, or a withheld or unread one, keeps its own lines", () => {
  expect(spotCheckEmpty(bare)).toBe(true);
  const rule = bare.rules[0]!;
  const not = (over: Partial<SpotCheck>): boolean =>
    spotCheckEmpty({ ...bare, ...over });
  expect(not({ caseRecord: "c" })).toBe(false);
  expect(not({ withheldCaseRecord: "c" })).toBe(false);
  expect(not({ transcript: { state: "verified" } as never })).toBe(false);
  for (const over of [
    { wording: { text: "t", source: "sealed" as const } },
    { wording: { text: "", source: "mixed" as const } },
    { wordingWithheld: true },
    { rationale: "jev choice: met" },
    { reportState: "withheld" as const },
    { reportState: "mismatch" as const },
  ])
    expect(not({ rules: [{ ...rule, ...over }] }), JSON.stringify(over)).toBe(
      false,
    );
});

it("a rule's row holds its address, and marking it marks the row and the spot check's columns for that rule, and no other", () => {
  const id = "task 1, trial 0";
  const card = document.createElement("details");
  card.dataset.case = id;
  for (const ref of ["a.b", "c.d"]) {
    const row = document.createElement("tr");
    row.id = ruleAddress(id, ref);
    const col = document.createElement("div");
    col.dataset.spotRule = ref;
    card.append(row, col);
  }
  document.body.append(card);
  markRule(document, id, "a.b");
  expect(
    [...card.querySelectorAll("[data-rule-marked]")].map(
      (m) => (m as HTMLElement).id || (m as HTMLElement).dataset.spotRule,
    ),
  ).toEqual([ruleAddress(id, "a.b"), "a.b"]);
  markRule(document, id, "c.d");
  expect(
    [...card.querySelectorAll("[data-rule-marked]")].map(
      (m) => (m as HTMLElement).id || (m as HTMLElement).dataset.spotRule,
    ),
  ).toEqual([ruleAddress(id, "c.d"), "c.d"]);
});

it("a case id that looks like a rule address still names its card: only a raw /rule- names a rule", () => {
  expect(caseHref("trial--rule-east")).toBe(
    `#${encodeURIComponent("case-trial--rule-east")}`,
  );
  // A rule's address never equals a case's, whatever the ids are.
  expect(ruleAddress("a", "b.c")).not.toBe(caseAddress("a/rule-b.c"));
  expect(ruleAddress("a/b", "c")).not.toBe(ruleAddress("a", "b/c"));
  // The link is the row's id as written, so a browser's raw match wins:
  // ids that differ only in escapes never meet (a/b and a%2Fb).
  expect(caseHref("a/b", "r.x")).toBe(`#${ruleAddress("a/b", "r.x")}`);
  expect(caseHref("a/b", "r.x").slice(1)).not.toBe(ruleAddress("a%2Fb", "r.x"));
});

it("Outcomes: a rule row's link for a case opens that case's card and marks that rule", async () => {
  const first = await renderAt(fixture("outcome-report-bundle.json"), "");
  fillForNoScript(first);
  const rows = [
    ...first.querySelectorAll<HTMLElement>(".conv-row[data-rule-result]"),
  ];
  expect(rows.length).toBeGreaterThan(0);
  const link = rows[0]!.querySelector<HTMLAnchorElement>("a.cid")!;
  const href = link.getAttribute("href")!;
  expect(href.startsWith("#rule-")).toBe(true);
  const target = href.slice(1);
  expect(first.ownerDocument.getElementById(target)).not.toBeNull();
  document.body.replaceChildren();

  const root = await renderAt(fixture("outcome-report-bundle.json"), href);
  const row = root.ownerDocument.getElementById(target)!;
  expect(row.hasAttribute("data-rule-marked")).toBe(true);
  expect(row.closest<HTMLDetailsElement>("details[data-case-card]")!.open).toBe(
    true,
  );
  // Only that rule is marked.
  expect(
    new Set(
      [...root.querySelectorAll<HTMLElement>("[data-rule-marked]")].map(
        (m) => m.dataset.crit ?? m.dataset.spotRule,
      ),
    ).size,
  ).toBe(1);
  // Going to the plain card address clears the mark.
  window.location.hash = caseHref("anything");
  window.dispatchEvent(new HashChangeEvent("hashchange"));
  expect(root.querySelector("[data-rule-marked]")).toBeNull();
  // Back to the page with no address clears a mark too.
  window.location.hash = href;
  window.dispatchEvent(new HashChangeEvent("hashchange"));
  expect(root.querySelector("[data-rule-marked]")).not.toBeNull();
  window.location.hash = "";
  window.dispatchEvent(new HashChangeEvent("hashchange"));
  expect(root.querySelector("[data-rule-marked]")).toBeNull();
  // A link with no rule still names the card alone.
  expect(caseHref("x")).toBe(`#${encodeURIComponent("case-x")}`);
});

for (const [name, file] of [
  ["Outcomes", "outcome-report-bundle.json"],
  ["EU AI Act", "compliance-bundle.json"],
] as const)
  it(`${name}: what an envelope and a capsule are is said once on the page, not once per record`, async () => {
    const root = await renderAt(fixture(file), "");
    fillForNoScript(root);
    const text = root.textContent ?? "";
    const said = (needle: string): number => text.split(needle).length - 1;
    const records = root.querySelectorAll("[data-record-page]").length;
    expect(records).toBeGreaterThan(1);
    expect(said("A capsule may carry zero, one or several envelopes")).toBe(1);
    expect(said("This is the digest. Change one byte of the capsule")).toBe(1);
    expect(root.querySelectorAll('[data-l3="anatomy"]')).toHaveLength(1);
    // Each record keeps its own values.
    expect(root.querySelectorAll('[data-l3="capsule"]').length).toBe(records);
    expect(root.querySelector('[data-l3="capsule"] h4')!.textContent).toBe(
      "The capsule JSON",
    );
  });

it("Outcomes: what no card shows is said once above the cards, and a rule's wording is not printed again in the rule table", async () => {
  const root = await renderAt(fixture("outcome-report-bundle.json"), "");
  fillForNoScript(root);
  expect(root.querySelectorAll("[data-spot-gaps]")).toHaveLength(1);
  expect(root.querySelectorAll(".sc-card .sc-gaps")).toHaveLength(0);
  const cards = root.querySelectorAll(".sc-card").length;
  expect(cards).toBeGreaterThan(1);
  // "The rule, as the judge was given it" labels a card once, not each rule.
  expect(
    root.querySelectorAll(".sc-card .sc-criterion .sc-box .sc-k").length,
  ).toBeLessThanOrEqual(cards);
  expect(
    root.querySelector("table.crit small[data-wording=sealed]"),
  ).toBeNull();
});

it("another view keeps All's pane shown with its list marked hidden, and the print rule shows the list whatever is chosen (#1281, #2421)", async () => {
  const root = await renderAt(fixture("outcome-report-bundle.json"), "");
  const day = root.querySelector<HTMLInputElement>(
    '[data-viewset] [data-view-pick] input[value="contact"]',
  )!;
  day.checked = true;
  day.dispatchEvent(new Event("change"));
  const all = root.querySelector<HTMLElement>('[data-view-panel="all"]')!;
  // The rules are in this pane, so it is never hidden; the list is.
  expect(all.hidden).toBe(false);
  expect(all.dataset.listHidden).toBe("");
  expect(all.querySelector("[data-view-conversations]")).not.toBeNull();
  // Printing needs no listener: the stylesheet hides the other views and
  // shows the list again, so a printed page holds each card once from All.
  const print = /@media print\{[^@]*\}\}/u.exec(VIEWSET_CSS)![0];
  expect(print).toContain(
    "[data-list-hidden] [data-view-conversations],[data-list-hidden] [data-spot-gaps]{display:block}",
  );
  expect(print).toContain(
    '.vs-pane[data-view-panel]:not([data-view-panel="all"])',
  );
});
