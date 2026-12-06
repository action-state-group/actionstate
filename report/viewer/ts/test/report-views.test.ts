// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The four views of a report page (capsule-viewer#801,
// docs/design/report-views.md section 6): one switcher with All obligations
// open, only the shown view built, every view counting the same claims, each
// count linking to the claims it counts, each conversation's card once per
// view with the same detail, days with no run saying so, the page with no
// script drawing the views as one exclusive group of toggles
// (report-views-shared-copy.test.ts checks a shared copy's contacts).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  fillForNoScript,
  fillPanels,
  nestingProblems,
  revealTarget,
} from "../src/report-levels.js";
import {
  FIXED_TRUST,
  generatePageVectors,
} from "./helpers/contract-report-page-vectors.js";

type Obj = Record<string, unknown>;
const testdata = (...parts: string[]): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8"),
  ) as Obj;

const VIEWS = ["all", "day", "contact", "obligation"] as const;

async function draw(bundle: unknown, options: Obj = {}): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {
    trust: FIXED_TRUST,
    ...options,
  });
  return root;
}

const panel = (root: HTMLElement, view: string): HTMLElement =>
  root.querySelector<HTMLElement>(`[data-view-panel="${view}"]`)!;

/** The claims a group's rows name. */
const rowClaims = (scope: Element): string[] =>
  [...scope.querySelectorAll<HTMLElement>(".vs-row")].flatMap((row) =>
    row.dataset.rowClaims !== undefined
      ? row.dataset.rowClaims.split(" ")
      : [row.dataset.rowClaim!],
  );

/** The claims each group of `scope` lists, by group. */
const groupClaims = (scope: Element): string[] =>
  [...scope.querySelectorAll<HTMLElement>(".vs-group")].flatMap(rowClaims);

/** Every claim on the page, from the views that partition them. */
function partitions(root: HTMLElement): Record<string, string[]> {
  const day = panel(root, "day");
  const undated = [
    ...day.querySelectorAll<HTMLElement>('.vs-group[data-group="undated"]'),
  ].flatMap(rowClaims);
  const out: Record<string, string[]> = {
    contact: groupClaims(panel(root, "contact")),
    obligation: groupClaims(panel(root, "obligation")),
  };
  const panes = [
    ...day.querySelectorAll<HTMLElement>(
      '[data-choice-group="cv-day"] > .vs-pane',
    ),
  ];
  if (panes.length === 0) out.day = undated;
  for (const pane of panes)
    out[pane.dataset.choicePane!] = [...groupClaims(pane), ...undated];
  return out;
}

interface Page {
  readonly name: string;
  readonly root: () => Promise<HTMLElement>;
  /** The claims the module's requirement table counts. */
  readonly claims: number;
}

const pages: Page[] = [
  {
    name: "Outcomes week",
    root: () =>
      draw(
        testdata("airline-case-set-week.bundle.json"),
        testdata("airline-case-set-week.options.json"),
      ),
    claims: 90,
  },
  {
    name: "EU AI Act week",
    root: () =>
      draw(
        testdata("eu-case-set-week.bundle.json"),
        testdata("eu-case-set-week.options.json"),
      ),
    claims: 360,
  },
  {
    name: "generic",
    root: async () => {
      const generic = (await generatePageVectors()).find(
        (c) => c.grouping === "generic",
      )!;
      return draw(generic.bundle);
    },
    claims: -1,
  },
];

describe("the view switcher", () => {
  it("opens on All obligations, names the four views in order, and builds only the view shown", async () => {
    const root = await pages[1]!.root();
    const pick = root.querySelector<HTMLElement>("[data-viewset] > .vs-pick")!;
    const inputs = [...pick.querySelectorAll<HTMLInputElement>("input")];
    expect(inputs.map((i) => i.value)).toEqual([...VIEWS]);
    expect(
      [...pick.querySelectorAll("label")].map((l) => l.textContent),
    ).toEqual([
      "All obligations",
      "By day / week",
      "By contact",
      "By obligation",
    ]);
    expect(inputs.map((i) => i.checked)).toEqual([true, false, false, false]);
    for (const view of VIEWS.slice(1)) {
      expect(panel(root, view).hidden, view).toBe(true);
      expect(panel(root, view).dataset.panel, view).toBe("pending");
      expect(panel(root, view).querySelector(".vs-group"), view).toBeNull();
    }
    expect(panel(root, "all").hidden).toBe(false);
    // Showing a view builds it and hides the others.
    inputs[3]!.checked = true;
    inputs[3]!.dispatchEvent(new Event("change"));
    expect(panel(root, "obligation").dataset.panel).toBe("built");
    expect(panel(root, "obligation").hidden).toBe(false);
    expect(panel(root, "all").hidden).toBe(true);
    expect(panel(root, "day").dataset.panel).toBe("pending");
  }, 120_000);

  it("the Outcomes page names its unit: All rules, By rule", async () => {
    const root = await pages[0]!.root();
    expect(
      [...root.querySelectorAll("[data-viewset] > .vs-pick label")].map(
        (l) => l.textContent,
      ),
    ).toEqual(["All rules", "By day / week", "By contact", "By rule"]);
  }, 120_000);
});

describe("every view counts the same claims", () => {
  for (const page of pages)
    it(`${page.name}: each view lists every claim once, and each count links to the claims it counts`, async () => {
      const root = await page.root();
      fillPanels(root);
      const views = partitions(root);
      const reference = [...views.obligation!].sort();
      expect(reference.length).toBeGreaterThan(0);
      if (page.claims >= 0) expect(reference).toHaveLength(page.claims);
      expect(new Set(reference).size).toBe(reference.length);
      for (const [view, claims] of Object.entries(views))
        expect([...claims].sort(), view).toEqual(reference);
      // Each group's stated count is its rows' claims, and each verdict's
      // count links to its group's rows, on the page.
      for (const group of root.querySelectorAll<HTMLElement>(".vs-group")) {
        const claims = rowClaims(group);
        expect(claims.length, group.id).toBe(Number(group.dataset.groupClaims));
        const links = [
          ...group.querySelectorAll<HTMLAnchorElement>(":scope > .vs-counts a"),
        ];
        expect(links.length > 0, group.id).toBe(claims.length > 0);
        let counted = 0;
        for (const link of links) {
          const n = Number(/(\d+)$/u.exec(link.textContent!)![1]);
          expect(n, group.id).toBeGreaterThan(0);
          counted += n;
          const target = root.querySelector(
            `[id="${link.getAttribute("href")!.slice(1)}"]`,
          );
          expect(target, link.getAttribute("href")!).not.toBeNull();
          expect(group.contains(target)).toBe(true);
        }
        expect(counted, group.id).toBe(claims.length);
      }
      root.remove();
    }, 240_000);
});

describe("each conversation once per view", () => {
  for (const page of pages.slice(0, 2))
    it(`${page.name}: each view's list holds every case's card once, with the same detail`, async () => {
      const root = await page.root();
      fillPanels(root);
      const cardsOf = (view: string): Map<string, HTMLElement[]> => {
        const out = new Map<string, HTMLElement[]>();
        for (const card of panel(root, view).querySelectorAll<HTMLElement>(
          "[data-view-conversations] > [data-case]",
        ))
          out.set(card.dataset.case!, [
            ...(out.get(card.dataset.case!) ?? []),
            card,
          ]);
        return out;
      };
      const all = cardsOf("all");
      expect(all.size).toBeGreaterThan(0);
      for (const view of VIEWS) {
        const cards = cardsOf(view);
        expect([...cards.keys()].sort(), view).toEqual([...all.keys()].sort());
        for (const [id, list] of cards)
          expect(list, `${view} ${id}`).toHaveLength(1);
        // No card in a group: a group lists compact rows.
        expect(
          panel(root, view).querySelector(
            ".vs-group [data-case-card], .vs-group details[data-case]",
          ),
          view,
        ).toBeNull();
      }
      // The same detail: a card opened in each view says the same.
      const id = [...all.keys()][0]!;
      const opened = (view: string): string => {
        const card = cardsOf(view).get(id)![0] as HTMLDetailsElement;
        card.open = true;
        card.dispatchEvent(new Event("toggle"));
        return (card.textContent ?? "").replace(/\s+/gu, " ");
      };
      const text = opened("all");
      expect(text.length).toBeGreaterThan(0);
      for (const view of VIEWS.slice(1)) expect(opened(view), view).toBe(text);
      root.remove();
    }, 240_000);
});

describe("days", () => {
  it("a day or week with no run says Not run, never a count of 0", async () => {
    const root = await pages[1]!.root();
    fillPanels(root);
    const day = panel(root, "day");
    const empty = [
      ...day.querySelectorAll<HTMLElement>('.vs-group[data-group-claims="0"]'),
    ];
    expect(empty.length).toBeGreaterThan(0);
    for (const group of empty) {
      expect(group.querySelector(".vs-counts"), group.id).toBeNull();
      expect(
        group.querySelector(".vs-status")?.textContent ?? "",
        group.id,
      ).toMatch(/^(Not run|No cases)$/u);
    }
    root.remove();
  }, 120_000);
});

describe("By day / week, Week", () => {
  it("draws each calendar's lanes by week: a sum with its evidence, or Not run / No cases, never a bare 0 for a week that did not run", async () => {
    const root = await pages[1]!.root();
    fillPanels(root);
    const day = panel(root, "day");
    const tables = [
      ...day.querySelectorAll<HTMLElement>("table[data-calendar-weeks]"),
    ];
    expect(tables.length).toBeGreaterThan(0);
    for (const table of tables) {
      const weeks = table.querySelectorAll("thead th[data-week]").length;
      expect(weeks).toBeGreaterThan(0);
      const lanes = [...table.querySelectorAll<HTMLElement>("tbody tr")];
      expect(lanes.length).toBeGreaterThan(0);
      for (const lane of lanes) {
        const cells = [...lane.querySelectorAll<HTMLElement>("td")];
        expect(cells).toHaveLength(weeks);
        for (const cell of cells)
          if (
            cell.dataset.notRun !== undefined ||
            cell.dataset.noCases !== undefined
          )
            expect(cell.textContent).toMatch(/^(Not run|No cases)$/u);
          else {
            expect(cell.querySelector("[data-chart-value]")).not.toBeNull();
            expect(
              cell.querySelector("[data-evidence-for]"),
              cell.dataset.week,
            ).not.toBeNull();
          }
      }
    }
    root.remove();
  }, 120_000);
});

describe("addresses and words in the views", () => {
  it("a Week cell's evidence address, opened fresh, builds By day / week and reaches it", async () => {
    const built = await pages[1]!.root();
    fillPanels(built);
    const id = built.querySelector<HTMLElement>(
      '[data-view-panel="day"] [id^="n-week-"]',
    )?.id;
    built.remove();
    expect(id).toBeDefined();
    const root = await pages[1]!.root();
    expect(panel(root, "day").dataset.panel).toBe("pending");
    expect(revealTarget(document, id!)).toBe(true);
    expect(panel(root, "day").contains(document.getElementById(id!))).toBe(
      true,
    );
    expect(panel(root, "day").hidden).toBe(false);
    root.remove();
  }, 240_000);

  it("a view's case address is on the card, never on a calendar link; a verdict reads in the page's words", async () => {
    const root = await pages[1]!.root();
    fillPanels(root);
    for (const view of VIEWS.slice(1)) {
      const held = [
        ...panel(root, view).querySelectorAll<HTMLElement>(
          `[id^="cv-${view}-case-"]`,
        ),
      ];
      expect(held.length, view).toBeGreaterThan(0);
      for (const at of held) expect(at.localName, at.id).not.toBe("a");
      const words = [
        ...panel(root, view).querySelectorAll(".vs-counts, .vs-verdicts"),
      ].map((e) => e.textContent ?? "");
      for (const text of words)
        expect(text, view).not.toMatch(
          /not_met|not_evaluable|\bfailed\b|\bunsupported\b|(^|· )met\b/u,
        );
    }
    root.remove();
  }, 120_000);

  it("two reports on one page keep their switchers apart", async () => {
    const one = await pages[1]!.root();
    const two = await pages[1]!.root();
    const names = (root: HTMLElement): string[] => [
      ...new Set(
        [
          ...root.querySelectorAll<HTMLInputElement>(
            "[data-viewset] > .vs-pick input",
          ),
        ].map((i) => i.name),
      ),
    ];
    expect(names(one)).toEqual(["cv-views"]);
    expect(names(two)).toEqual(["cv-views-2"]);
    const pick = two.querySelector<HTMLInputElement>(
      '[data-viewset] > .vs-pick input[value="day"]',
    )!;
    pick.click();
    expect(
      one.querySelector<HTMLInputElement>(
        '[data-viewset] > .vs-pick input[value="all"]',
      )!.checked,
    ).toBe(true);
    one.remove();
    two.remove();
  }, 240_000);
});

describe("a page that runs no script", () => {
  it("draws the views as one exclusive group of toggles, All open, every view built, and no toggle nests too deep", async () => {
    const root = await draw(testdata("eu-case-set-week.bundle.json"), {
      ...testdata("eu-case-set-week.options.json"),
      noScript: true,
    });
    fillForNoScript(root);
    const toggles = [
      ...root.querySelectorAll<HTMLDetailsElement>(
        "[data-viewset] > details[data-view-choice]",
      ),
    ];
    expect(toggles.map((t) => t.getAttribute("name"))).toEqual(
      VIEWS.map(() => "cv-views"),
    );
    expect(toggles.map((t) => t.open)).toEqual([true, false, false, false]);
    expect(root.querySelector("[data-viewset] input")).toBeNull();
    expect(root.querySelector('[data-panel="pending"]')).toBeNull();
    expect(nestingProblems(root)).toEqual([]);
    root.remove();
  }, 240_000);
});
