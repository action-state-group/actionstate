// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// Point 3 of docs/design/one-viewer.md section 2.2 for the sent-History module
// (the anti-hardcode test of receipt-view-model.md section 5, capsule-viewer#495,
// extended to this module, capsule-viewer#524 row 8): every text node the page
// draws is a word of its wording pack, with each value in it the one the view
// model holds, or a value the view model holds. The module draws no check, so
// there is no status to hardcode; what it could hardcode is a claim, so a line
// that is in neither the pack nor the model fails.
import { describe, expect, it } from "vitest";
import {
  HISTORY_SELECTION_WORDING,
  renderHistorySelectionModel,
  type HistorySelectionModel,
} from "../src/history-selection-module.js";

const WORDS = HISTORY_SELECTION_WORDING.entries as Record<string, string>;
const MONTHS = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "May",
  "Jun",
  "Jul",
  "Aug",
  "Sep",
  "Oct",
  "Nov",
  "Dec",
];

const ROW = (
  at: string | undefined,
  failed: boolean,
  later: boolean,
  n: number,
) => ({
  deal_digest: {
    value: `${n}`.repeat(64),
    src: { record: "r", path: `/agent_input/selection/${n}/bundle_digest` },
  },
  ...(at === undefined
    ? {}
    : {
        at: { value: at, src: { bundle: `/extensions/x/deals/d${n}/records` } },
      }),
  recorded: at !== undefined,
  failed,
  later,
});
const MODEL: HistorySelectionModel = {
  state: "pick",
  recipient: {
    value: "Sam, who is buying my bike",
    src: { record: "r", path: "/agent_input/recipient" },
  },
  rows: [
    ROW("2026-08-30T10:00:00Z", false, false, 1),
    ROW("2026-09-02T09:00:00Z", true, true, 2),
    ROW(undefined, false, false, 3),
  ],
};
const REFUSED: HistorySelectionModel = { state: "refused" };
const UNVERIFIED: HistorySelectionModel = { state: "unverified" };

/** The period the header says, worked out here from the model's dates, not by the module. */
function period(m: HistorySelectionModel): string {
  const t = (m.rows ?? [])
    .flatMap((r) => (r.at === undefined ? [] : [r.at.value]))
    .sort((a, b) => Date.parse(a) - Date.parse(b));
  if (t.length === 0) return "";
  const a = new Date(t[0]!);
  const b = new Date(t[t.length - 1]!);
  const [am, bm] = [MONTHS[a.getUTCMonth()]!, MONTHS[b.getUTCMonth()]!];
  if (a.getUTCFullYear() !== b.getUTCFullYear())
    return `${am} ${a.getUTCFullYear()}–${bm} ${b.getUTCFullYear()}`;
  return `${am === bm ? "" : `${am}–`}${bm} ${b.getUTCFullYear()}`;
}

/**
 * What each pack key may say on a page of this model: the state's keys only,
 * and each `{n}` the count that key is about (the rows, the rows with steps
 * recorded, the rows with a failed step). A pack word on a page that has no
 * business saying it, or a count taken from the wrong field, is hardcoding too.
 */
function allowed(
  m: HistorySelectionModel,
): Record<string, Record<string, Set<string>>> {
  const rows = m.rows ?? [];
  const all = new Set([String(rows.length)]);
  const recorded = new Set([String(rows.filter((r) => r.recorded).length)]);
  const failed = new Set([String(rows.filter((r) => r.failed).length)]);
  const none = new Set<string>();
  if (m.state === "refused")
    return { "refused.heading": {}, "refused.text": {} };
  if (m.state === "unverified")
    return { "unverified.heading": {}, "unverified.text": {} };
  const days = new Set(
    rows.flatMap((r) =>
      r.at === undefined
        ? []
        : [
            `${MONTHS[new Date(r.at.value).getUTCMonth()]} ${new Date(r.at.value).getUTCDate()}`,
          ],
    ),
  );
  const period1 = new Set([period(m)]);
  const recipient = new Set(
    m.recipient === undefined ? [] : [m.recipient.value],
  );
  const out: Record<string, Record<string, Set<string>>> = {};
  for (const key of Object.keys(WORDS)) {
    const base = key.replace(/\.(one|other)$/u, "");
    if (/^(refused|unverified)\./u.test(key)) continue;
    const n =
      base === "chip.steps" ? recorded : base === "chip.failed" ? failed : all;
    // The plural form is the one the count asks for.
    const form = key.endsWith(".one")
      ? "1"
      : key.endsWith(".other")
        ? "other"
        : "";
    if (form === "1" && !n.has("1")) continue;
    if (form === "other" && n.has("1")) continue;
    // A word with no plural form, whatever its placeholders.
    if (key === "header.for" && recipient.size === 0) continue;
    if (key === "chip.failed.one" || key === "chip.failed.other")
      if (failed.has("0")) continue;
    out[key] = {
      date: days,
      n,
      period: period1,
      recipient,
      id: new Set(rows.map((r) => r.deal_digest.value.slice(0, 12))),
      none,
    };
  }
  return out;
}

/** Every text node of the page that is neither an allowed pack word nor a model value. */
function hardcoded(m: HistorySelectionModel, page: HTMLElement): string[] {
  const rows = m.rows ?? [];
  const count = new Set([String(rows.length)]);
  const allow = allowed(m);
  const templates = Object.entries(allow).map(([key, values]) => {
    const names: string[] = [];
    const source = WORDS[key]!.split(/(\{\w+\})/u)
      .map((piece) => {
        const ph = /^\{(\w+)\}$/u.exec(piece);
        if (ph === null) return piece.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
        names.push(ph[1]!);
        return "(.+?)";
      })
      .join("");
    return { values, names, re: new RegExp(`^${source}$`, "u") };
  });
  const bad: string[] = [];
  const walker = page.ownerDocument.createTreeWalker(page, 4 /* SHOW_TEXT */);
  for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
    // The separator between a row's date and its steps is layout, not a word.
    const text = (n.textContent ?? "").replace(/^\s*\u00b7\s*/u, "").trim();
    if (text === "" || text === "\u00b7") continue;
    // A row's date, and the hero's big number (the rows' count): the model's values.
    const hero = page.querySelector('[data-hs="count"]');
    if (hero !== null && n.parentElement === hero && count.has(text)) continue;
    const ok = templates.some((t) => {
      const match = t.re.exec(text);
      return (
        match !== null &&
        t.names.every((name, i) => t.values[name]?.has(match[i + 1]!) === true)
      );
    });
    if (!ok) bad.push(text);
  }
  // A row's steps line is the row's own (recorded, failed), not just any pack word.
  const steps = [...page.querySelectorAll('[data-hs="steps"]')];
  rows.forEach((r, i) => {
    const want = r.recorded
      ? WORDS[r.failed ? "row.failed" : "row.steps"]!
      : "";
    const got = steps[i]?.textContent ?? "";
    if (got !== want)
      bad.push(`row ${i + 1} says "${got}", its model says "${want}"`);
  });
  return bad;
}

function draw(m: HistorySelectionModel): HTMLElement {
  document.head.innerHTML = "";
  const L0 = document.createElement("div");
  renderHistorySelectionModel(m, { L0 });
  return L0;
}

describe("point 3: the sent-History page claims only what its pack and its model say", () => {
  it("draws only the pack's words and the model's values, for a pick and a refusal", () => {
    expect(hardcoded(MODEL, draw(MODEL))).toEqual([]);
    expect(hardcoded(REFUSED, draw(REFUSED))).toEqual([]);
    expect(hardcoded(UNVERIFIED, draw(UNVERIFIED))).toEqual([]);
  });

  it("refuses text that is not the pack's or the copy's", () => {
    const page = draw(MODEL);
    const claim = page.ownerDocument.createElement("p");
    claim.textContent = "Checked by this page: all receipts verified";
    page.append(claim);
    expect(hardcoded(MODEL, page)).toEqual([
      "Checked by this page: all receipts verified",
    ]);
  });

  it("refuses a value that is not the model's", () => {
    const page = draw(MODEL);
    const lie = {
      ...MODEL,
      recipient: { ...MODEL.recipient!, value: "someone else" },
    };
    expect(hardcoded(lie, page)).toEqual([
      "For Sam, who is buying my bike, as the holder stated it",
    ]);
    const more = draw(MODEL);
    more.querySelector('[data-hs="count"]')!.textContent = "30";
    expect(hardcoded(MODEL, more)).toEqual(["30"]);
  });

  it("refuses a pack word on a page that must not say it", () => {
    const refusal = draw(REFUSED);
    const seal = refusal.ownerDocument.createElement("p");
    seal.textContent = WORDS["seal.text.other"]!.replace("{n}", "3");
    refusal.append(seal);
    expect(hardcoded(REFUSED, refusal)).toHaveLength(1);
    const pick = draw(MODEL);
    const heading = pick.ownerDocument.createElement("h2");
    heading.textContent = WORDS["refused.heading"]!;
    pick.append(heading);
    expect(hardcoded(MODEL, pick)).toEqual([WORDS["refused.heading"]]);
  });

  it("refuses a count taken from the wrong field", () => {
    // One row failed: "1 with a failed step recorded" is right, "3 with ..." is not.
    const page = draw(MODEL);
    const chip = [...page.querySelectorAll('[data-hs="chips"] span')].find(
      (s) => /failed/u.test(s.textContent ?? ""),
    )!;
    chip.textContent = "3 with a failed step recorded";
    expect(hardcoded(MODEL, page)).toEqual(["3 with a failed step recorded"]);
    // A row's steps line is bound to its own row: the model's failed flag, not any pack word.
    const lie = draw(MODEL);
    [...lie.querySelectorAll('[data-hs="steps"]')][0]!.textContent =
      WORDS["row.failed"]!;
    expect(hardcoded(MODEL, lie)).toEqual([
      `row 1 says "${WORDS["row.failed"]}", its model says "${WORDS["row.steps"]}"`,
    ]);
  });
  it("holds the pack to its own claims: it has no word that says a check ran", () => {
    for (const [key, value] of Object.entries(WORDS))
      expect(value, key).not.toMatch(
        /\b(checked|verified|passed|audited|validated)\b(?! by)/iu,
      );
  });
});
