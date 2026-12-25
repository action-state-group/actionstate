// SPDX-License-Identifier: Apache-2.0
// The Checkup module's record rules and what it draws (actionstate#3187): a
// record with a value the page does not draw is not drawn, a part the record
// leaves out is said to be missing and never zero, a key without a word is
// summed as Other, and counts are drawn only from a bundle that checked. It
// runs in Node, which verifies the signatures; the page is drawn into a jsdom
// document.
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

  it.each([
    ["another kind", { kind: "actionstate.rules/v0" }],
    ["another spec_version", { spec_version: "actionstate.checkup/v1" }],
    ["no window", { window: undefined }],
    ["a time that is not one", { window: { since: "soon", until: "later" } }],
    ["no source", { source: undefined }],
    ["a count that is not a count", { deals: -1 }],
    ["an outcome left out", { outcomes: { bought: 1 } }],
    ["money that is not a list", { money: {} }],
    ["a told row without its counts", { told: [{ class: "email" }] }],
    ["checks without their rules", { checks: { verdicts: {} } }],
    ["anomalies left partly out", { anomalies: { skipped_check: 1 } }],
    [
      "a day the calendar has not",
      {
        window: {
          since: "2026-02-30T00:00:00Z",
          until: "2026-03-09T00:00:00Z",
        },
      },
    ],
    [
      "a currency that is not a code",
      {
        money: [
          {
            currency: "capsulectl",
            spent_out_minor: 1,
            refunded_in_minor: 0,
            sold_for_minor: 0,
          },
        ],
      },
    ],
    [
      "more sellers than recipients",
      {
        told: [
          {
            class: "email",
            recipients: 0,
            to_sellers: 2,
            to_buyers: 0,
            to_others: 0,
          },
        ],
      },
    ],
    [
      "a class that is not an identifier",
      {
        told: [
          {
            class: "see c1ce0123",
            recipients: 1,
            to_sellers: 1,
            to_buyers: 0,
            to_others: 0,
          },
        ],
      },
    ],
    [
      "verdicts that do not add up to the rules' answers",
      {
        checks: {
          ...(RECORD["checks"] as Obj),
          verdicts: { pass: 0, pause: 0, deny: 0 },
        },
      },
    ],
    [
      "more checks under a ruleset than there were",
      {
        checks: {
          ...(RECORD["checks"] as Obj),
          rulesets: [{ ruleset_id: "r", definition_digest: "d", checks: 17 }],
        },
      },
    ],
  ])("does not draw a record with %s", async (_, change) => {
    // A change to undefined removes the member: a sealed record holds none.
    const record = Object.fromEntries(
      Object.entries({ ...RECORD, ...change }).filter(
        ([, v]) => v !== undefined,
      ),
    );
    expect(readCheckupRecord(record)).toBeUndefined();
    expect(checkupModule.canRender(await context({ record }))).toBe(false);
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
    expect(text).toContain("$1,250.50 paid out in this period");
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
    expect(panel(L0, "rulesets")).toContain("c1ce01234567 · 14 checks");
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
    expect(L0.querySelector(".tiles, .findings, .money")).toBeNull();
    expect(text).toContain("No differences on record.");
    expect(text).toContain("Nothing shared on record in this period.");
  });

  it("sums a key it has no word for as Other", () => {
    const checks = RECORD["checks"] as Obj;
    const { L0 } = draw({
      ...RECORD,
      outcomes: { ...(RECORD["outcomes"] as Obj), later_outcome: 7 },
      anomalies: { ...(RECORD["anomalies"] as Obj), later_kind: 2 },
      checks: {
        ...checks,
        verdicts: { ...(checks["verdicts"] as Obj), later_verdict: 3 },
        rules: { ...(checks["rules"] as Obj), later_rule: 3 },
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
      "1,500 sat paid out in this period and 1 more currency",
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
