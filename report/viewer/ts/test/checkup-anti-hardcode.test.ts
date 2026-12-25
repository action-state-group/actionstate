// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// Point 3 of docs/design/one-viewer.md section 2.2 for the Checkup
// (actionstate#3187): every text node the page draws is a word of its pack
// with the record's values in it, or a value the record holds. The page draws
// two records that differ in every value, so a number typed into the code
// shows as one neither record has.
import { describe, expect, it } from "vitest";
import {
  CHECKUP_WORDING,
  readCheckupRecord,
  renderCheckupModel,
  type CheckupModel,
} from "../src/checkup-module.js";
import { amountText } from "../src/amount-format.generated.js";
import { copyTime } from "../src/report-trust.js";
import { RECORD, type Obj } from "./helpers/checkup-bundle.js";

const WORDS = CHECKUP_WORDING.entries as Record<string, string>;

const OTHER: Obj = {
  ...RECORD,
  window: { since: "2027-01-03T12:30:00Z", until: "2027-01-10T12:30:00Z" },
  source: { capsulectl: "capsulectl v8.8.8", deal_plugin: "v8.8.8" },
  deals: 41,
  sales: 17,
  outcomes: {
    bought: 23,
    sold: 19,
    called_off: 13,
    not_chosen: 12,
    open: 14,
  },
  money: [
    {
      currency: "EUR",
      spent_out_minor: 777,
      refunded_in_minor: 888,
      sold_for_minor: 999,
      sold_unpriced: 6,
    },
  ],
  told: [
    {
      class: "home_address",
      recipients: 9,
      to_sellers: 8,
      to_buyers: 7,
      to_others: 6,
    },
  ],
  checks: {
    verdicts: { pass: 31, pause: 22, deny: 21 },
    rules: {
      evaluated: 60,
      partly_unanswered: 5,
      not_evaluated: 3,
      not_configured: 2,
      unrecorded: 4,
    },
    rulesets: [
      {
        ruleset_id: "shop/rules/2",
        definition_digest: "beef0000111122223333",
        checks: 74,
      },
    ],
  },
  anomalies: {
    skipped_check: 2,
    acted_against_answer: 3,
    unsealed_approval: 0,
    differs_from_check: 0,
    unapproved_disclosure: 0,
    unapproved_representation: 0,
  },
};

/** Every string the record gives the page: its values, formatted as the page's one formatter does. */
function values(record: Obj): Set<string> {
  const out = new Set<string>();
  const r = readCheckupRecord(record)!;
  const add = (v: unknown): void => {
    if (typeof v === "string") {
      out.add(v);
      out.add(v.slice(0, 12));
    } else if (typeof v === "number") out.add(String(v));
    else if (v !== null && typeof v === "object") Object.values(v).forEach(add);
  };
  add(r);
  for (const t of [r.window.since, r.window.until])
    out.add(copyTime(new Date(t), "private"));
  for (const m of r.money)
    for (const minor of [
      m.spent_out_minor,
      m.refunded_in_minor,
      m.sold_for_minor,
    ])
      out.add(amountText(String(minor), m.currency, 2));
  // The sums the page states: all checks, the unanswered ones, the differences, the other currencies.
  const sum = (t: Record<string, number>) =>
    Object.values(t).reduce((a, b) => a + b, 0);
  const c = r.checks!;
  out.add(String(sum(c.verdicts)));
  out.add(
    String(
      c.rules["not_evaluated"]! +
        c.rules["not_configured"]! +
        c.rules["unrecorded"]!,
    ),
  );
  out.add(String(sum(r.anomalies!)));
  return out;
}

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");

/** Every text node of the page that is neither a pack word filled from the record nor a value of it. */
function hardcoded(record: Obj, page: HTMLElement): string[] {
  const allowed = values(record);
  const words = Object.values(WORDS).map((w) => ({
    re: new RegExp(
      `^${w
        .split(/\{\w+\}/u)
        .map(escape)
        .join("(.+?)")}$`,
      "u",
    ),
  }));
  const fits = (text: string): boolean =>
    allowed.has(text) ||
    words.some((w) => {
      const m = w.re.exec(text);
      return (
        m !== null &&
        m.slice(1).every(
          (v) =>
            allowed.has(v!) ||
            // A word of the pack filled into another: a class's label.
            Object.values(WORDS).includes(v!),
        )
      );
    });
  const bad: string[] = [];
  const walker = page.ownerDocument.createTreeWalker(page, 4 /* SHOW_TEXT */);
  for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
    const text = (n.textContent ?? "").trim();
    if (text === "" || n.parentElement?.tagName === "STYLE") continue;
    // The money line may name the other currencies after its own sentence.
    const parts = fits(text) ? [] : text.split(/ (?=and \d)/u);
    if (parts.some((p) => !fits(p))) bad.push(text);
  }
  return bad;
}

function draw(model: CheckupModel): HTMLElement {
  document.head.innerHTML = "";
  const L0 = document.createElement("div");
  renderCheckupModel(model, { L0, L1: L0, L2: L0 });
  return L0;
}
const drawRecord = (record: Obj): HTMLElement =>
  draw({ state: "report", record: readCheckupRecord(record)! });

describe("point 3: the Checkup claims only what its pack and its record say", () => {
  it.each([
    ["one record", RECORD],
    ["a record that differs in every value", OTHER],
  ])("draws only the pack's words and the values of %s", (_, record) => {
    expect(hardcoded(record, drawRecord(record))).toEqual([]);
  });

  // The words one-viewer-acceptance-browser.test.ts looks for: the mutation test of this check.
  it("refuses text that is not the pack's or the copy's", () => {
    const page = drawRecord(RECORD);
    for (const lie of [
      "Checked by this page: everything verified",
      "What the checks answered (99 checks)",
      "$9.99 paid out in this period",
    ]) {
      const p = page.ownerDocument.createElement("p");
      p.textContent = lie;
      page.append(p);
    }
    expect(hardcoded(RECORD, page)).toHaveLength(3);
  });

  it("holds the pack to its own claims: it has no word that says a check of this file ran", () => {
    for (const [key, value] of Object.entries(WORDS))
      expect(value, key).not.toMatch(
        /\b(verified|passed|audited|validated)\b/iu,
      );
  });
});
