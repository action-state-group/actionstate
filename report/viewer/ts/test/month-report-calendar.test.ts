// SPDX-License-Identifier: Apache-2.0
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  blindDaysOf,
  dotOf,
  renderMonthCalendar,
  type CalendarModel,
  type DayCheck,
  casesOfLines,
} from "../src/month-report-calendar.js";
import { monthWord } from "../src/month-report-wording.js";
import type { State } from "../src/month-report-rows.js";

const check = (group: string, state: State, tier = "judged"): DayCheck => ({
  group,
  rule: "r",
  tier,
  state,
});

const model = (over: Partial<CalendarModel> = {}): CalendarModel => ({
  period: { from: "2026-12-01", to: "2026-12-27" },
  groups: [
    { key: "a", name: "A" },
    { key: "b", name: "B" },
  ],
  weekTotals: false,
  cases: [
    {
      id: "c1",
      label: "c1",
      day: "2026-12-02",
      checks: [check("a", "not-met"), check("b", "unchecked")],
    },
    {
      id: "c2",
      label: "c2",
      day: "2026-12-02",
      checks: [check("a", "met", "recomputed")],
    },
  ],
  ...over,
});

const draw = (m: CalendarModel) =>
  renderMonthCalendar(new JSDOM("").window.document, m);
const day = (root: HTMLElement, d: string) =>
  root.querySelector<HTMLButtonElement>(`[data-day="2026-12-${d}"]`)!;
const dots = (root: HTMLElement, d: string, tier: string) =>
  [...day(root, d).querySelectorAll(`.${tier} .cv-month-dot`)].map(
    (e) => e.className.split(" ")[1],
  );
const pick = (root: HTMLElement, index: number) => {
  const select = root.querySelector("select")!;
  select.selectedIndex = index;
  select.dispatchEvent(new select.ownerDocument.defaultView!.Event("change"));
};

describe("a day's dot", () => {
  it("is a miss on one not met, a pass only when all met", () => {
    expect(dotOf([])).toBe("void");
    expect(dotOf([check("a", "met"), check("a", "not-met")])).toBe("miss");
    expect(dotOf([check("a", "met")])).toBe("pass");
    expect(dotOf([check("a", "met"), check("a", "out-of-scope")])).toBe(
      "limit",
    );
  });
});

describe("the blind-check days", () => {
  it("counts adjudication records by their own day", () => {
    const at = (record_type: string, event_time_claim?: string) => ({
      agent_input: { record_type, event_time_claim },
    });
    const days = blindDaysOf({
      disclosures: {
        a: at("adjudication", "2026-12-26T01:00:00Z"),
        b: at("adjudication", "2026-12-26T02:00:00Z"),
        c: at("case", "2026-12-26T02:00:00Z"),
        d: at("adjudication"),
        e: {},
      },
    });
    expect([...days]).toEqual([["2026-12-26", 2]]);
  });
});

describe("the calendar", () => {
  it("keeps each tier's row in place, and gives an untiered gap its own", () => {
    const cases = casesOfLines({
      terms: {
        checks: [
          {
            id: "a",
            criteria: [
              { id: "c", label: "R" },
              { id: "d", label: "S" },
            ],
          },
        ],
      },
      conversations: [
        {
          conversationId: "n",
          day: "2026-12-03",
          criteria: [
            {
              checkId: "a",
              criterionId: "c",
              verdict: "met",
              claim: { id: "k", tier: "judged" },
            },
            { checkId: "a", criterionId: "d", verdict: "no_claim" },
          ],
        },
      ],
    } as unknown as Parameters<typeof casesOfLines>[0]);
    const root = draw(model({ cases }));
    expect(dots(root, "03", "recomputed")).toEqual(["void"]);
    expect(dots(root, "03", "judged")).toEqual(["pass"]);
    expect(dots(root, "03", "untiered")).toEqual(["limit"]);
    // The legend says judged is the bottom row.
    expect(
      [...day(root, "03").querySelectorAll(".cv-month-band")].map(
        (b) => b.className.split(" ")[1],
      ),
    ).toEqual(["recomputed", "untiered", "judged"]);
  });

  it("counts the others beside the misses, and names the picked rule's empty day", () => {
    const root = draw(
      model({
        cases: [
          {
            id: "c",
            label: "c",
            day: "2026-12-03",
            checks: [check("a", "met"), check("a", "undecided")],
          },
        ],
      }),
    );
    day(root, "03").click();
    expect(root.querySelector(".cv-month-tray")!.textContent).toContain(
      "c · 0 not met · 1 other",
    );
    pick(root, 2);
    day(root, "03").click();
    expect(root.querySelector(".cv-month-tray")!.textContent).toContain(
      monthWord("month-calendar.no-check.rule"),
    );
  });

  it("says no claim only of the group with the gap, and only for a row drawn", () => {
    const gap = (id: string, day: string): CalendarModel["cases"][number] => ({
      id,
      label: id,
      day,
      checks: [check("a", "met"), check("a", "undecided", "")],
    });
    const two = draw(
      model({
        cases: [
          gap("c", "2026-12-03"),
          {
            id: "d",
            label: "d",
            day: "2026-12-03",
            checks: [check("b", "not-met")],
          },
        ],
      }),
    );
    expect(
      [...day(two, "03").querySelectorAll(".untiered [role=img]")].map((e) =>
        e.getAttribute("aria-label"),
      ),
    ).toEqual(["A · No claim · Undecided", "B · No check of this kind"]);
    const undated = draw(
      model({
        cases: [
          {
            id: "d",
            label: "d",
            day: "2026-12-03",
            checks: [check("a", "met")],
          },
          gap("c", "no day"),
        ],
      }),
    );
    expect(undated.textContent).toContain(
      monthWord("month-calendar.legend.rows"),
    );
    expect(undated.textContent).not.toContain(
      monthWord("month-calendar.legend.rows.no-claim"),
    );
  });

  it("counts out of scope and later as other, as the amber dot does", () => {
    const root = draw(
      model({
        cases: [
          {
            id: "c",
            label: "c",
            day: "2026-12-03",
            checks: [check("a", "out-of-scope"), check("a", "later")],
          },
        ],
      }),
    );
    day(root, "03").click();
    expect(root.querySelector(".cv-month-tray")!.textContent).toContain(
      "c · 0 not met · 2 other",
    );
  });

  it("names the no-claim row and the day not run only where drawn", () => {
    const plain = draw(model()).textContent!;
    expect(plain).toContain(monthWord("month-calendar.legend.rows"));
    expect(plain).not.toContain(monthWord("month-calendar.legend.off"));
    const marked = draw(
      model({
        cases: [
          {
            id: "c",
            label: "c",
            day: "2026-12-03",
            checks: [check("a", "met"), check("a", "undecided", "")],
          },
        ],
        notRun: new Set(["2026-12-04"]),
      }),
    );
    expect(marked.textContent).toContain(
      monthWord("month-calendar.legend.rows.no-claim"),
    );
    expect(marked.textContent).toContain(
      monthWord("month-calendar.legend.off"),
    );
    expect(
      day(marked, "03")
        .querySelector(".untiered [role=img]")!
        .getAttribute("aria-label"),
    ).toBe("A · No claim · Undecided");
  });

  it("reads rules not yet in force as later, and keeps their conversations", () => {
    const criterion = { checkId: "a", criterionId: "c", verdict: "not_met" };
    const [only] = casesOfLines({
      terms: { checks: [{ id: "a", criteria: [{ id: "c", label: "R" }] }] },
      conversations: [],
      notYetInForce: [
        {
          conversationId: "n",
          day: "2026-12-03",
          criteria: [],
          notYetInForce: [criterion],
        },
      ],
    } as unknown as Parameters<typeof casesOfLines>[0]);
    expect(only!.checks.map((c) => c.state)).toEqual(["later"]);
  });

  it("explains the blind mark only where a tile carries it", () => {
    const word = monthWord("month-calendar.legend.blind");
    expect(draw(model()).textContent).not.toContain(word);
    const marked = draw(model({ blind: new Map([["2026-12-03", 1]]) }));
    expect(marked.textContent).toContain(word);
  });

  it("counts the day's conversations and keeps the tiers apart", () => {
    const root = draw(model());
    expect(day(root, "02").querySelector("b")!.textContent).toBe("2");
    expect(day(root, "03").querySelector("b")!.textContent).toBe("—");
    expect(day(root, "28")).toBeNull();
    // b has no met or not met in the month, so it has no dot until picked.
    expect(dots(root, "02", "judged")).toEqual(["miss"]);
    expect(dots(root, "02", "recomputed")).toEqual(["pass"]);
    pick(root, 2);
    expect(dots(root, "02", "judged")).toEqual(["limit"]);
    expect(dots(root, "02", "recomputed")).toEqual(["void"]);
  });

  it("lists the day's conversations and returns to the month", () => {
    const root = draw(model());
    day(root, "02").click();
    expect(
      [...root.querySelectorAll(".cv-month-tray li")].map((e) => e.textContent),
    ).toEqual(["c1 · 1 not met · 1 other", `c2 · ${monthWord("state.met")}`]);
    root.querySelector<HTMLButtonElement>(".cv-month-tray li button")!.click();
    expect(root.querySelector(".cv-month-case")).not.toBeNull();
    root.querySelector<HTMLButtonElement>(".cv-month-case button")!.click();
    root.querySelector<HTMLButtonElement>(".cv-month-tray button")!.click();
    expect(root.querySelector(".cv-month-tray")!.childNodes.length).toBe(0);
    day(root, "03").click();
    expect(root.querySelector(".cv-month-tray p")!.textContent).toBe(
      monthWord("month-calendar.no-check"),
    );
  });

  it("totals the checks not met by week only where the rows are rules", () => {
    expect(draw(model()).querySelector(".cv-month-week")).toBeNull();
    const weeks = [
      ...draw(model({ weekTotals: true })).querySelectorAll(".cv-month-week"),
    ].map((e) => e.textContent);
    expect(weeks).toEqual(["1", "0", "0", "0", ""]);
  });

  it("places no undated conversation, and draws no grid when all are undated", () => {
    const entry = model().cases[0]!;
    const some = draw(model({ cases: [entry, { ...entry, day: "" }] }));
    expect(some.querySelector(".cv-month-undated")!.textContent).toBe(
      monthWord("month-calendar.undated", { n: "1" }),
    );
    const none = draw(model({ cases: [{ ...entry, day: "" }] }));
    expect(none.querySelector(".cv-month-grid")).toBeNull();
    expect(none.querySelector(".cv-month-undated")!.textContent).toBe(
      monthWord("month-calendar.undated.all"),
    );
  });

  it("draws each month the period touches, and marks days not run and blind checks", () => {
    const root = draw(
      model({
        period: { from: "2026-12-01", to: "2027-01-02" },
        notRun: new Set(["2026-12-03"]),
        blind: new Map([["2026-12-03", 2]]),
      }),
    );
    expect(day(root, "03").classList.contains("off")).toBe(true);
    expect(day(root, "03").querySelector(".cv-month-blind")).not.toBeNull();
    expect(root.querySelector('[data-day="2027-01-02"]')).not.toBeNull();
  });
});

describe("a period whose days all read the same (actionstate#2374)", () => {
  const period = { from: "2026-12-01", to: "2026-12-03" };
  const on = (d: string, state: "met" | "not-met" = "met") => ({
    id: `c${d}`,
    label: `c${d}`,
    day: `2026-12-${d}`,
    checks: [check("a", state)],
  });
  const same = [on("01"), on("02"), on("03")];

  it("draws no grid", () => {
    const root = draw(model({ period, cases: same }));
    expect(root.querySelector(".cv-month-grid")).toBeNull();
    expect(root.textContent).toBe("");
  });

  it("keeps the grid for a day that differs, did not run or holds a blind check", () => {
    for (const over of [
      { cases: [on("01"), on("02"), on("03", "not-met")] },
      {
        // Two rules of one group and tier swap their results.
        cases: ["01", "02", "03"].map((d) => ({
          ...on(d),
          checks: [
            { ...check("a", "met"), rule: d === "03" ? "S" : "R" },
            { ...check("a", "not-met"), rule: d === "03" ? "R" : "S" },
          ],
        })),
      },
      { cases: [on("01"), on("02")] },
      { cases: same, notRun: new Set(["2026-12-02"]) },
      { cases: same, blind: new Map([["2026-12-02", 1]]) },
      { cases: [...same, on("09")] },
    ])
      expect(
        draw(model({ period, ...over })).querySelector(".cv-month-grid"),
      ).not.toBeNull();
  });
});
