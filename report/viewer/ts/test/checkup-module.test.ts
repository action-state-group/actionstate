// SPDX-License-Identifier: Apache-2.0
// The Checkup module's record rules and what it draws (actionstate#3187): a
// record with a value the page does not draw is not drawn, a part the record
// leaves out is said to be missing and never zero, a key without a word is
// summed as Other, and counts are drawn only from a bundle that checked. It
// runs in Node, which verifies the signatures; the page is drawn into a jsdom
// document.
import { wordingNotes } from "./helpers/wording-notes.js";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  buildCheckupModel,
  CHECKUP_MANIFEST,
  checkupModule,
  checkupStyles,
  readCheckupRecord,
  renderCheckupModel,
  type CheckupModel,
} from "../src/checkup-module.js";
import { historySelectionModule } from "../src/history-selection-module.js";
import { historyViewModule } from "../src/history-view-module.js";
import { PresentationRegistry } from "../src/presentation-registry.js";
import {
  checkupBundle,
  OTHER,
  RECORD,
  type CheckupOptions,
  type Obj,
} from "./helpers/checkup-bundle.js";

const { window: page } = new JSDOM();
Object.assign(globalThis, {
  document: page.document,
  Node: page.Node,
});

const context = async (o: CheckupOptions = {}) =>
  buildVerifiedBundleContext(await checkupBundle(o));

const draw = (record: Obj): { L0: HTMLElement; text: string } => {
  const read = readCheckupRecord(record);
  if (read === undefined) throw new Error("the record does not read");
  return drawModel({ state: "report", record: read });
};
const drawModel = (model: CheckupModel) => {
  document.head.innerHTML = "";
  const L0 = document.createElement("div");
  renderCheckupModel(model, { L0, L1: L0, L2: L0 });
  return { L0, text: L0.textContent ?? "" };
};
const rows = (page: HTMLElement) =>
  [...page.querySelectorAll<HTMLElement>("[data-checkup]")].map(
    (d) => d.dataset["checkup"],
  );
const panel = (page: HTMLElement, name: string) =>
  page.querySelector(`[data-checkup="${name}"]`)?.textContent ?? "";

describe("the record rules", () => {
  it("reads the sealed record", async () => {
    const c = await context();
    expect(checkupModule.canRender(c)).toBe(true);
    const m = await buildCheckupModel(c);
    expect(m.state).toBe("report");
  });

  const checks = RECORD["checks"] as Obj;
  const rules = checks["rules"] as Obj;
  const money = (currency: string) => ({
    currency,
    spent_out_minor: 1,
    refunded_in_minor: 0,
    sold_for_minor: 0,
  });
  const told = (row: Obj) => ({
    told: [
      {
        class: "email",
        recipients: 1,
        to_sellers: 1,
        to_buyers: 0,
        to_others: 0,
        ...row,
      },
    ],
  });
  const window = (since: string) => ({
    window: { since, until: "2026-10-22T05:00:00Z" },
  });
  const big = Number.MAX_SAFE_INTEGER;

  // Each breaks one thing the producer guarantees.
  it.each([
    ["another spec_version", { spec_version: "actionstate.checkup/v1" }],
    ["no window", { window: undefined }],
    ["a time that is not one", window("soon")],
    ["a day the calendar has not", window("2026-02-30T00:00:00Z")],
    ["hour 24", window("2026-02-28T24:00:00Z")],
    ["no source", { source: undefined }],
    ["a count that is not a count", { sales: -1 }],
    ["an outcome left out", { outcomes: { bought: 3 } }],
    ["outcomes that do not add up to the deals", { deals: 9 }],
    ["money that is not a list", { money: {} }],
    ["two rows of one currency", { money: [money("USD"), money("USD")] }],
    ["a told row without its counts", { told: [{ class: "email" }] }],
    ["more sellers than recipients", told({ to_sellers: 2 })],
    ["a recipient with no role", told({ to_sellers: 0 })],
    ["two rows of one class", { told: [told({}).told[0], told({}).told[0]] }],
    ["checks without their rules", { checks: { verdicts: {} } }],
    [
      "verdicts that do not add up to the rules' answers",
      { checks: { ...checks, verdicts: { pass: 0, pause: 0, deny: 0 } } },
    ],
    [
      "rulesets that do not add up to the evaluated checks",
      { checks: { ...checks, rulesets: [] } },
    ],
    [
      "a ruleset's checks where no rules were configured",
      {
        checks: {
          ...checks,
          rules: {
            ...rules,
            evaluated: 0,
            partly_unanswered: 0,
            not_configured: 15,
          },
        },
      },
    ],
    [
      "sums past what a number holds",
      {
        checks: {
          verdicts: { pass: big, pause: 2, deny: 0 },
          rules: { ...rules, evaluated: big, not_configured: 1 },
          rulesets: [],
        },
      },
    ],
    ["anomalies left partly out", { anomalies: { skipped_check: 1 } }],
  ])("says it cannot read a record with %s", async (_, change) => {
    // A change to undefined removes the member: a sealed record holds none.
    const record = Object.fromEntries(
      Object.entries({ ...RECORD, ...change }).filter(
        ([, v]) => v !== undefined,
      ),
    );
    expect(readCheckupRecord(record)).toBeUndefined();
    const c = await context({ record });
    expect(checkupModule.canRender(c)).toBe(true);
    const m = await buildCheckupModel(c);
    expect(m.state).toBe("unreadable");
    const { L0, text } = drawModel(m);
    expect(text).toContain("This page cannot read this summary");
    expect(L0.querySelector(".tiles, dl, details")).toBeNull();
  });

  it("does not take a record of another kind", async () => {
    const record = {
      ...RECORD,
      kind: "actionstate.rules/v0",
      spec_version: "actionstate.rules/v0",
    };
    expect(checkupModule.canRender(await context({ record }))).toBe(false);
  });

  it.each([
    ["RECORD", RECORD],
    ["OTHER", OTHER],
  ])("reads the producer's own %s", (_, record) => {
    expect(readCheckupRecord(record)).toBeDefined();
  });

  it("does not draw a withheld record", async () => {
    expect(checkupModule.canRender(await context({ withhold: true }))).toBe(
      false,
    );
  });
});

describe("what the page rests on", () => {
  it.each([
    ["a root signature that does not check", { badSignature: true }],
    ["a checkpoint nobody signed", { unsigned: true }],
  ])("draws no count over %s", async (_, o) => {
    const m = await buildCheckupModel(await context(o));
    expect(m.state).not.toBe("report");
    const { L0, text } = drawModel(m);
    expect(text).toContain("This Checkup is not shown");
    expect(L0.querySelector(".tiles, dl, details")).toBeNull();
    expect(text).not.toContain("$1,250.50");
  });
});

describe("the page", () => {
  it("draws the header, tiles, one callout, money, rows and the trust section", () => {
    const { L0, text } = draw(RECORD);
    expect(L0.querySelector("h1")?.textContent).toBe(
      "What the checks answered (16 checks)",
    );
    expect(
      [...L0.querySelectorAll(".tiles li")].map((li) => li.textContent),
    ).toEqual(["11Go ahead", "4Ask you first", "1Don't go ahead"]);
    expect(L0.querySelectorAll(".findings")).toHaveLength(1);
    expect(text).toContain("$1,250.50 recorded as paid out in this period");
    expect(rows(L0)).toEqual([
      "checks",
      "deals",
      "money",
      "happened",
      "told",
      "source",
      "rulesets",
      "notAssessed",
    ]);
    // Rows open one level: no toggle inside a toggle.
    expect(L0.querySelector("details details")).toBeNull();
    expect(panel(L0, "told")).toContain("Your email: 2");
    expect(panel(L0, "told")).not.toContain("Your phone");
    expect(panel(L0, "rulesets")).toContain("c1ce01234567 · checks: 14");
  });

  it("names no tool and no digest above the trust section", () => {
    const { L0 } = draw(RECORD);
    const trust = L0.querySelector('[data-section="trust"]')!;
    let above = "";
    for (const node of L0.querySelectorAll(".ck p, .ck h1, .ck li, .ck dt"))
      if (
        trust.compareDocumentPosition(node) & Node.DOCUMENT_POSITION_PRECEDING
      )
        above += `${node.textContent}\n`;
    expect(above).toContain("Go ahead");
    expect(above).not.toMatch(/capsulectl|c1ce|v9\.9\.9/u);
  });

  it("names the zone of every time", () => {
    const zoned = /\d{1,2}:\d{2}\s?(?:[AP]M\s)?(?:UTC|GMT[+-]?\d*|[A-Z]{2,5})/u;
    const { L0 } = draw(RECORD);
    for (const p of [
      L0.querySelector(".asof")!.textContent!,
      panel(L0, "source"),
    ]) {
      const times = p.match(/\d{1,2}:\d{2}/gu) ?? [];
      expect(times, p).toHaveLength(2);
      for (const part of p.split(" to ")) expect(part, p).toMatch(zoned);
    }
  });

  it("says a part the record leaves out is missing, never zero", () => {
    const { L0, text } = draw({
      ...RECORD,
      checks: undefined,
      anomalies: undefined,
    });
    expect(L0.querySelector("h1")?.textContent).toBe(
      "The check counts aren't in this record.",
    );
    expect(L0.querySelector(".tiles, .findings")).toBeNull();
    expect(panel(L0, "happened")).toContain(
      "Differences aren't in this record.",
    );
    expect(rows(L0)).not.toContain("rulesets");
    expect(text).not.toContain("No differences on record.");
  });

  it("says there were none when the counts are zero", () => {
    const zero = (o: unknown) =>
      Object.fromEntries(Object.keys(o as Obj).map((k) => [k, 0]));
    const checks = RECORD["checks"] as Obj;
    const { L0, text } = draw({
      ...RECORD,
      deals: 0,
      outcomes: zero(RECORD["outcomes"]),
      money: [],
      told: [],
      anomalies: zero(RECORD["anomalies"]),
      checks: {
        verdicts: zero(checks["verdicts"]),
        rules: zero(checks["rules"]),
        rulesets: [],
      },
    });
    expect(L0.querySelector("h1")?.textContent).toBe(
      "No checks on record in this period.",
    );
    expect(L0.querySelector(".tiles, .findings")).toBeNull();
    expect(L0.querySelector(".money")?.textContent).toBe(
      "No money on record in this period.",
    );
    expect(text).toContain("No differences on record.");
    expect(text).toContain("Nothing shared on record in this period.");
  });

  it("sums a key it has no word for as Other, and never prints a class it has no word for", () => {
    const checks = RECORD["checks"] as Obj;
    const verdicts = checks["verdicts"] as Obj;
    const rules = checks["rules"] as Obj;
    const { L0, text } = draw({
      ...RECORD,
      deals: (RECORD["deals"] as number) + 7,
      outcomes: { ...(RECORD["outcomes"] as Obj), later_outcome: 7 },
      anomalies: { ...(RECORD["anomalies"] as Obj), later_kind: 2 },
      told: [
        {
          class: "capsulectl",
          recipients: 1,
          to_sellers: 1,
          to_buyers: 0,
          to_others: 0,
        },
      ],
      checks: {
        ...checks,
        verdicts: { ...verdicts, later_verdict: 3 },
        rules: { ...rules, later_rule: 3 },
      },
    });
    expect([...L0.querySelectorAll(".tiles li")].at(-1)?.textContent).toBe(
      "3Other",
    );
    expect(panel(L0, "checks")).toContain("Other3");
    expect(panel(L0, "deals")).toContain("Other7");
    expect(panel(L0, "happened")).toContain("Other differences on record2");
    expect(L0.querySelector(".findings")?.textContent).toContain(
      "3 differences",
    );
    expect(panel(L0, "told")).toContain("Another kind of detail: 1");
    expect(
      text.slice(0, text.indexOf("How you can trust this report")),
    ).not.toContain("capsulectl");
  });

  const amounts = (
    currency: string,
    spent: number,
    refunded: number,
    sold: number,
  ) => ({
    currency,
    spent_out_minor: spent,
    refunded_in_minor: refunded,
    sold_for_minor: sold,
  });
  const above = (text: string) =>
    text.slice(0, text.indexOf("How you can trust this report"));
  const SEE = "See Money in this period.";

  // A sale's price is not money received, and a refund alone gets no line.
  it.each([
    ["spent only", [500, 0, 0], "$5.00 recorded as paid out in this period"],
    ["refunded only", [0, 500, 0], undefined],
    ["sold only", [0, 0, 500], "$5.00 in sales closed in this period"],
  ] as const)(
    "says of %s only what the record says",
    (_, [spent, refunded, sold], usd) => {
      const line = (currency: string) =>
        draw({
          ...RECORD,
          money: [amounts(currency, spent, refunded, sold)],
        });
      expect(line("USD").L0.querySelector(".money")?.textContent).toBe(usd);
      // The producer checks no currency: a cancel's fee can be in "USDC".
      const other = line("USDC");
      expect(other.L0.querySelector(".money")?.textContent).toBe(SEE);
      expect(above(other.text)).not.toMatch(/moved|USDC/u);
      expect(panel(other.L0, "money")).toContain("Another currency");
      expect(panel(other.L0, "money")).toContain("5.00");
      expect(panel(other.L0, "source")).toContain(
        "The other currencies, as sealed: USDC.",
      );
    },
  );

  it("says where to look for money sealed with no currency", () => {
    const { L0 } = draw({ ...RECORD, money: [amounts("", 500, 0, 0)] });
    expect(L0.querySelector(".money")?.textContent).toBe(SEE);
    expect(panel(L0, "money")).toContain("5.00");
    expect(panel(L0, "money")).toContain("No currency recorded");
  });

  it("says there is no money, and no count of differences, on the first screen", () => {
    const record: Obj = { ...RECORD, money: [] };
    delete record["anomalies"];
    const { L0 } = draw(record);
    const front = L0.querySelector(".ck")!;
    expect(front.querySelector(".money")?.textContent).toBe(
      "No money on record in this period.",
    );
    expect(front.textContent).toContain("Differences aren't in this record.");
    expect(panel(L0, "money")).toContain("No money on record in this period.");
  });

  // Totals.Deals counts every listing but the sale itself, a sale's buyer threads among them
  // (deal_list_range.go), so the line must not call them all purchases.
  it("calls a sale's buyers deals, not purchases", () => {
    const { L0 } = draw({
      ...RECORD,
      sales: 1,
      deals: 3,
      outcomes: {
        bought: 0,
        sold: 1,
        called_off: 0,
        not_chosen: 2,
        open: 0,
      },
    });
    expect(panel(L0, "deals")).toContain(
      "3 deals active in this period: purchases and deals with buyers.",
    );
    expect(L0.textContent).not.toContain("purchases active");
  });

  it("counts only the codes on the money line, and names no other above the trust section", () => {
    const { L0, text } = draw({
      ...RECORD,
      money: [amounts("CAPSULECTL", 5, 0, 0), amounts("USD", 200, 0, 0)],
    });
    expect(L0.querySelector(".money")?.textContent).toBe(
      `$2.00 recorded as paid out in this period ${SEE}`,
    );
    expect(above(text)).not.toContain("CAPSULECTL");
  });

  it("states money per currency, with BTC by the viewer's amount rule", () => {
    const m = (currency: string, spent: number) => ({
      currency,
      spent_out_minor: spent,
      refunded_in_minor: 0,
      sold_for_minor: 0,
    });
    const { L0 } = draw({
      ...RECORD,
      money: [m("BTC", 1500000), m("JPY", 12000)],
    });
    expect(L0.querySelector(".money")?.textContent).toBe(
      "1,500 sat recorded as paid out in this period and 1 more currency",
    );
    expect(panel(L0, "money")).toContain("12,000 JPY");
  });
});

describe("the module's pins and words", () => {
  it("registers beside every other module the runtime carries", () => {
    const registry = new PresentationRegistry();
    const all = [historySelectionModule, historyViewModule, checkupModule];
    expect(() => {
      for (const module of all) registry.register(module);
    }).not.toThrow();
  });

  it("pins its stylesheet", () => {
    expect(CHECKUP_MANIFEST.executable?.style_sha256).toEqual([
      createHash("sha256").update(checkupStyles).digest("hex"),
    ]);
    // The Go package's copy (vitest runs in ts/).
    expect(readFileSync("../go/checkup/checkup.css", "utf8")).toBe(
      checkupStyles,
    );
  });

  it("is the Go package's manifest, apart from how the code is carried", () => {
    const go = JSON.parse(
      readFileSync("../go/checkup/manifest.json", "utf8"),
    ) as Obj;
    const { executable: ts, ...rest } = CHECKUP_MANIFEST;
    const { executable, ...goRest } = go;
    expect(goRest).toEqual(rest);
    expect((executable as Obj)["style_sha256"]).toEqual(ts?.style_sha256);
    expect((executable as Obj)["carrier"]).toBe("module-slot");
  });
});

describe("what the period could not count (actionstate#732)", () => {
  const counts = (o: Obj = {}) => ({
    seller_amounts: 0,
    not_checkpointed: 0,
    unreadable_steps: 0,
    ...o,
  });
  const drawn = (uncounted?: Obj) =>
    draw({ ...RECORD, ...(uncounted && { uncounted }) });
  const reasons = (uncounted?: Obj) =>
    [...drawn(uncounted).L0.querySelectorAll("ul.note li")].map(
      (li) => li.textContent,
    );
  const START = "Some deals aren't fully counted here:";

  it.each([
    [
      "seller_amounts",
      "Deals in the newer format where you're the seller: no amounts are counted, so a refund or fee you paid is missing.",
    ],
    [
      "not_checkpointed",
      "Deals with records not yet in a checkpoint: counted as open, but may already be finished.",
    ],
    [
      "unreadable_steps",
      "Deals with steps this computer can't read: any number here may be wrong.",
    ],
  ])("says %s alone", (member, reason) => {
    expect(reasons(counts({ [member]: 1 }))).toEqual([reason]);
  });

  it("says only the reasons that apply", () => {
    expect(drawn(counts({ not_checkpointed: 2 })).text).toContain(START);
    expect(reasons(counts({ not_checkpointed: 2 }))).toEqual([
      "Deals with records not yet in a checkpoint: counted as open, but may already be finished.",
    ]);
    expect(
      reasons(
        counts({
          seller_amounts: 1,
          not_checkpointed: 1,
          unreadable_steps: 1,
        }),
      ),
    ).toEqual([
      "Deals in the newer format where you're the seller: no amounts are counted, so a refund or fee you paid is missing.",
      "Deals with records not yet in a checkpoint: counted as open, but may already be finished.",
      "Deals with steps this computer can't read: any number here may be wrong.",
    ]);
  });

  it("says nothing when nothing is uncounted or the record names none", () => {
    for (const uncounted of [counts(), undefined]) {
      expect(drawn(uncounted).text).not.toContain(START);
      expect(reasons(uncounted)).toEqual([]);
    }
  });

  it("does not read a record with a count missing", () => {
    expect(
      readCheckupRecord({ ...RECORD, uncounted: { seller_amounts: 1 } }),
    ).toBeUndefined();
  });
});

describe("the pack's notes", () => {
  it("are nowhere on the page", () => {
    const notes = wordingNotes("checkup");
    expect(notes.length).toBeGreaterThan(0);
    const page = draw(RECORD).L0.outerHTML;
    for (const note of notes) expect(page).not.toContain(note);
  });
});
