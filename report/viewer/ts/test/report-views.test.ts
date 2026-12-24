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
import { describe, expect, it, vi } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import { VIEWSET_CSS } from "../src/report-front.js";
import {
  ALL_ONLY,
  compactRows,
  conversationList,
  type ViewSource,
} from "../src/report-view-panels.js";
import {
  fillForNoScript,
  fillPanels,
  nestingProblems,
  openCasesIn,
  revealAround,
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

/** The views other than All that the page offers: the Outcomes report has no By rule view (#2421). */
const otherViews = (root: HTMLElement): string[] =>
  VIEWS.slice(1).filter(
    (view) => root.querySelector(`[data-view-panel="${view}"]`) !== null,
  );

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
  };
  if (root.querySelector('[data-view-panel="obligation"]') !== null)
    out.obligation = groupClaims(panel(root, "obligation"));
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
    const root = await pages[2]!.root();
    const pick = root.querySelector<HTMLElement>(
      "[data-viewset] [data-view-pick]",
    )!;
    const inputs = [...pick.querySelectorAll<HTMLInputElement>("input")];
    expect(inputs.map((i) => i.value)).toEqual([...VIEWS]);
    expect(
      [...pick.querySelectorAll("label")].map((l) => l.textContent),
    ).toEqual(["List", "By day / week", "By contact", "By requirement"]);
    expect(inputs.map((i) => i.checked)).toEqual([true, false, false, false]);
    for (const view of VIEWS.slice(1)) {
      expect(panel(root, view).hidden, view).toBe(true);
      expect(panel(root, view).dataset.panel, view).toBe("pending");
      expect(panel(root, view).querySelector(".vs-group"), view).toBeNull();
    }
    // The All pane is the page's own body and is never hidden (#2421).
    expect(panel(root, "all").hidden).toBe(false);
    expect(panel(root, "all").dataset.listHidden).toBeUndefined();
    // Showing a view builds it and hides the other views, and the list.
    inputs[3]!.checked = true;
    inputs[3]!.dispatchEvent(new Event("change"));
    expect(panel(root, "obligation").dataset.panel).toBe("built");
    expect(panel(root, "obligation").hidden).toBe(false);
    expect(panel(root, "all").hidden).toBe(false);
    expect(panel(root, "all").dataset.listHidden).toBe("");
    expect(panel(root, "day").dataset.panel).toBe("pending");
  }, 120_000);

  it("the EU page draws the same three views and no By obligation view; its obligation cards are a block in All (#2421)", async () => {
    const root = await pages[1]!.root();
    expect(
      [...root.querySelectorAll("[data-view-pick] label")].map(
        (l) => l.textContent,
      ),
    ).toEqual(["List", "By day / week", "By contact"]);
    expect(root.querySelector('[data-view-panel="obligation"]')).toBeNull();
    expect(
      root.querySelector(
        '[data-view-panel="all"] [data-section="obligation-cards"]',
      ),
    ).not.toBeNull();
    root.remove();
  }, 120_000);

  it("the Outcomes page draws Group and Status inside Conversations, and no By rule view (#2421)", async () => {
    const root = await pages[0]!.root();
    expect(
      [...root.querySelectorAll("[data-viewset] [data-view-pick] label")].map(
        (l) => l.textContent,
      ),
    ).toEqual(["List", "By day / week", "By contact"]);
    expect(
      [...root.querySelectorAll(".vs-status label")].map((l) => l.textContent),
    ).toEqual(["All", "Met", "Missed", "Could not decide"]);
    expect(root.querySelector('[data-view-panel="obligation"]')).toBeNull();
    // Both rows sit in the Conversations section, ahead of the list, and no
    // page-level View row is drawn above the rules.
    const controls = root.querySelector(".vs-controls")!;
    expect(
      controls.nextElementSibling?.matches(
        "[data-view-conversations],[data-spot-gaps]",
      ),
    ).toBe(true);
    expect(
      root.querySelector('[data-view-panel="all"]')!.contains(controls),
    ).toBe(true);
    expect(
      root.querySelector('[data-section="rules"]')?.closest(".vs-controls"),
    ).toBeNull();
    // The rules stay shown whatever is grouped.
    const day = root.querySelector<HTMLInputElement>(
      '[data-view-pick] input[value="day"]',
    )!;
    day.checked = true;
    day.dispatchEvent(new Event("change"));
    expect(panel(root, "all").hidden).toBe(false);
    root.remove();
  }, 120_000);

  it("Status marks every conversation and row with a filter, and a link into a filtered-out card keeps it shown", async () => {
    const root = await pages[0]!.root();
    fillPanels(root);
    const cards = [
      ...root.querySelectorAll<HTMLElement>(
        "[data-view-conversations] [data-case]",
      ),
    ];
    const seen = new Set(cards.map((c) => c.dataset.caseStatus));
    expect(seen.size).toBeGreaterThan(1);
    for (const value of seen)
      expect(["met", "missed", "undecided", "all-only"]).toContain(value);
    // A row carries its case's filter, so the grouped views filter the same way.
    for (const row of root.querySelectorAll<HTMLElement>(
      ".vs-row[data-row-case]",
    )) {
      const card = cards.find((c) => c.dataset.case === row.dataset.rowCase);
      expect(row.dataset.caseStatus, row.dataset.rowCase).toBe(
        card?.dataset.caseStatus,
      );
    }
    const missed = root.querySelector<HTMLInputElement>(
      '.vs-status input[value="missed"]',
    )!;
    missed.checked = true;
    missed.dispatchEvent(new Event("change"));
    expect(
      panel(root, "all")
        .closest("[data-viewset]")!
        .getAttribute("data-status-filter"),
    ).toBe("missed");
    const all = root.querySelector<HTMLInputElement>(
      '.vs-status input[value="all"]',
    )!;
    all.checked = true;
    all.dispatchEvent(new Event("change"));
    expect(
      panel(root, "all")
        .closest("[data-viewset]")!
        .hasAttribute("data-status-filter"),
    ).toBe(false);
    root.remove();
  }, 240_000);
});

describe("Status and by-day choices (#2421)", () => {
  const w = DEFAULT_WORDS.lines;
  const card = (id: string): HTMLElement => {
    const node = document.createElement("div");
    node.dataset.case = id;
    return node;
  };
  const source = (): ViewSource => ({
    requirements: [],
    claims: [
      { id: "c1", caseId: "a", requirement: "r", verdict: "met" },
      { id: "c2", caseId: "b", requirement: "r", verdict: "not_applicable" },
    ],
    cases: [
      { id: "a", name: "A", status: "resolved", card: () => card("a") },
      { id: "b", name: "B", status: "nothing-applied", card: () => card("b") },
    ],
  });

  it("a conversation no filter names is marked all-only on its card and its row, so every filter but All hides it", () => {
    const src = source();
    const cards = [
      ...conversationList(src, w)!.querySelectorAll<HTMLElement>("[data-case]"),
    ];
    expect(cards.map((c) => c.dataset.caseStatus)).toEqual(["met", ALL_ONLY]);
    const rows = [
      ...compactRows(
        "contact",
        src.claims,
        src,
        w,
      ).querySelectorAll<HTMLElement>(".vs-row[data-row-case]"),
    ];
    expect(rows.map((r) => r.dataset.caseStatus)).toEqual(["met", ALL_ONLY]);
    expect(VIEWSET_CSS).toContain(
      '[data-status-filter="missed"] [data-case-status]:not([data-case-status="missed"])',
    );
  });

  it("a link that reveals a card or a rule row the filter hides gives the filter back to All", async () => {
    const root = await pages[0]!.root();
    document.body.append(root);
    const scope = root.querySelector<HTMLElement>("[data-viewset]")!;
    const shown = [
      ...root.querySelectorAll<HTMLElement>(
        "[data-view-conversations] [data-case][data-case-status]",
      ),
    ].find((c) => c.dataset.caseStatus !== "all-only")!;
    const other = ["met", "missed", "undecided"].find(
      (v) => v !== shown.dataset.caseStatus,
    )!;
    const choose = (value: string): void =>
      root
        .querySelector<HTMLInputElement>(`.vs-status input[value="${value}"]`)!
        .click();
    // A card, as an address or a Not met link reaches it.
    choose(other);
    expect(scope.dataset.statusFilter).toBe(other);
    revealAround(shown);
    expect(scope.dataset.statusFilter).toBeUndefined();
    // A rule's row inside a card, by its address, which keeps its escapes.
    const row = [...root.querySelectorAll<HTMLElement>('[id^="rule-"]')].find(
      (r) => r.closest("[data-case-status]") !== null,
    );
    if (row !== undefined) {
      const held = row.closest<HTMLElement>("[data-case-status]")!;
      const wrong = ["met", "missed", "undecided"].find(
        (v) => v !== held.dataset.caseStatus,
      )!;
      choose(wrong);
      expect(scope.dataset.statusFilter).toBe(wrong);
      expect(revealTarget(document, row.id)).toBe(true);
      expect(scope.dataset.statusFilter).toBeUndefined();
    }
    // A Not met link's path: openCasesIn finds the card in its own toggle.
    const home = [...root.querySelectorAll<HTMLDetailsElement>("details")].find(
      (d) => d.querySelector("details[data-case-card]") !== null,
    );
    if (home !== undefined) {
      const card = home.querySelector<HTMLDetailsElement>(
        "details[data-case-card][data-case-status]",
      );
      if (card !== null) {
        const wrong = ["met", "missed", "undecided"].find(
          (v) => v !== card.dataset.caseStatus,
        )!;
        choose(wrong);
        expect(openCasesIn(home, [card.dataset.case!])).toContain(card);
        expect(scope.dataset.statusFilter).toBeUndefined();
      }
    }
    // A card the filter shows leaves the filter alone.
    choose(shown.dataset.caseStatus!);
    revealAround(shown);
    expect(scope.dataset.statusFilter).toBe(shown.dataset.caseStatus);
    root.remove();
  }, 120_000);

  it("the EU report hides By day when every case is from one day, and shows it for several (#2416 F)", async () => {
    const bundle = testdata("eu-case-set-week-days.bundle.json");
    const options = testdata("eu-case-set-week-days.options.json") as Obj;
    const several = await draw(bundle, options);
    expect(several.hasAttribute("data-one-day")).toBe(false);
    several.remove();
    const days = options.caseDays as Record<string, string>;
    const same: Record<string, string> = {};
    for (const record of Object.keys(days)) same[record] = "2025-11-03";
    const one = await draw(bundle, { ...options, caseDays: same });
    expect(one.hasAttribute("data-one-day")).toBe(true);
    one.remove();
  }, 240_000);
});

describe("every view counts the same claims", () => {
  for (const page of pages)
    it(`${page.name}: each view lists every claim once, and each count links to the claims it counts`, async () => {
      const root = await page.root();
      fillPanels(root);
      const views = partitions(root);
      const reference = [...(views.obligation ?? views.contact!)].sort();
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
        // A day with one case says its counts once, on that case's row.
        const oneCaseDay =
          group.id.startsWith("cv-day-") &&
          group.querySelectorAll(".vs-row").length === 1 &&
          group.querySelector(".vs-row[data-row-case]") !== null;
        expect(links.length > 0, group.id).toBe(
          claims.length > 0 && !oneCaseDay,
        );
        let counted = 0;
        for (const link of links) {
          const n = Number(
            // "Could not decide" names its unit (#2995 A).
            /(\d+)(?: rule checks?)?$/u.exec(link.textContent!)![1],
          );
          expect(n, group.id).toBeGreaterThan(0);
          counted += n;
          const target = root.querySelector(
            `[id="${link.getAttribute("href")!.slice(1)}"]`,
          );
          expect(target, link.getAttribute("href")!).not.toBeNull();
          expect(group.contains(target)).toBe(true);
        }
        if (!oneCaseDay) expect(counted, group.id).toBe(claims.length);
      }
      root.remove();
    }, 240_000);
});

describe("each conversation once per page (#1281)", () => {
  for (const page of pages.slice(0, 2))
    it(`${page.name}: All obligations holds every case's card once; no other view draws one, and their rows link to it`, async () => {
      const root = await page.root();
      fillPanels(root);
      const cardsOf = (view: string): HTMLElement[] => [
        ...panel(root, view).querySelectorAll<HTMLElement>(
          "[data-view-conversations] > [data-case], [data-view-conversations] > .cv-convs-fold > [data-case]",
        ),
      ];
      const all = cardsOf("all");
      expect(all.length).toBeGreaterThan(0);
      const ids = all.map((card) => card.dataset.case!);
      expect(new Set(ids).size, "one card per case in All").toBe(ids.length);
      for (const view of otherViews(root)) {
        expect(cardsOf(view), view).toHaveLength(0);
        expect(
          panel(root, view).querySelector("[data-case-card]"),
          view,
        ).toBeNull();
      }
      // The whole page, every view built: a case has one card.
      const onPage = new Map<string, number>();
      for (const card of root.querySelectorAll<HTMLElement>("[data-case-card]"))
        onPage.set(
          card.dataset.case!,
          (onPage.get(card.dataset.case!) ?? 0) + 1,
        );
      expect(Math.max(...onPage.values())).toBe(1);
      // A row in another view links to All's card.
      for (const view of otherViews(root)) {
        const links = [
          ...panel(root, view).querySelectorAll<HTMLAnchorElement>(
            ".vs-row[data-row-case] > a",
          ),
        ];
        for (const link of links) {
          // By rule on a page whose cards draw rule rows lands on that rule.
          const href = link.getAttribute("href")!;
          if (view === "obligation" && href.startsWith("#rule-"))
            expect(
              ids.some((id) =>
                href.startsWith(`#rule-${encodeURIComponent(id)}/`),
              ),
              href,
            ).toBe(true);
          else
            expect(
              ids.map((id) => `#${encodeURIComponent(`case-${id}`)}`),
              `${view} ${link.textContent}`,
            ).toContain(href);
        }
      }
      root.remove();
    }, 240_000);
});

describe("a grouped row lands on the card (#1281, #2421)", () => {
  it("Outcomes week: a By contact row's case link shows the list again and opens the card", async () => {
    const root = await pages[0]!.root();
    const contact = root.querySelector<HTMLInputElement>(
      '[data-view-pick] input[value="contact"]',
    )!;
    contact.checked = true;
    contact.dispatchEvent(new Event("change"));
    expect(panel(root, "all").dataset.listHidden).toBe("");
    const links = [
      ...panel(root, "contact").querySelectorAll<HTMLAnchorElement>(
        ".vs-row[data-row-case] > a",
      ),
    ];
    expect(links.length).toBeGreaterThan(0);
    const href = links[0]!.getAttribute("href")!;
    expect(href).toMatch(/^#case-/u);
    window.location.hash = href;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
    await vi.waitFor(() => {
      expect(panel(root, "all").dataset.listHidden).toBeUndefined();
      expect(contact.checked).toBe(false);
      expect(
        document.getElementById(decodeURIComponent(href.slice(1))),
      ).not.toBeNull();
    });
    window.location.hash = "";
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
      ).toMatch(/^(Not run|None)$/u);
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
            expect(cell.textContent).toMatch(/^(Not run|None)$/u);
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

  it("another view holds no card address, and a verdict reads in the page's words", async () => {
    const root = await pages[1]!.root();
    fillPanels(root);
    for (const view of otherViews(root)) {
      expect(
        panel(root, view).querySelectorAll(`[id^="cv-${view}-case-"]`),
        view,
      ).toHaveLength(0);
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
            "[data-viewset] [data-view-pick] input",
          ),
        ].map((i) => i.name),
      ),
    ];
    expect(names(one)).toEqual(["cv-views"]);
    expect(names(two)).toEqual(["cv-views-2"]);
    const pick = two.querySelector<HTMLInputElement>(
      '[data-viewset] [data-view-pick] input[value="day"]',
    )!;
    pick.click();
    expect(
      one.querySelector<HTMLInputElement>(
        '[data-viewset] [data-view-pick] input[value="all"]',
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
    // The list is the page's own body, drawn plain; the other views are toggles.
    expect(toggles.map((t) => t.getAttribute("name"))).toEqual([
      "cv-views",
      "cv-views",
    ]);
    expect(toggles.map((t) => t.open)).toEqual([false, false]);
    expect(root.querySelector("[data-viewset] input")).toBeNull();
    expect(root.querySelector('[data-panel="pending"]')).toBeNull();
    expect(nestingProblems(root)).toEqual([]);
    root.remove();
  }, 240_000);
});
