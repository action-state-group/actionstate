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

/** The period the header says, worked out here from the model's dates, not by the module. */
function period(m: HistorySelectionModel): string {
  const t = (m.rows ?? [])
    .flatMap((r) => (r.at === undefined ? [] : [r.at.value]))
    .sort();
  if (t.length === 0) return "";
  const a = new Date(t[0]!);
  const b = new Date(t[t.length - 1]!);
  const [am, bm] = [MONTHS[a.getUTCMonth()]!, MONTHS[b.getUTCMonth()]!];
  if (a.getUTCFullYear() !== b.getUTCFullYear())
    return `${am} ${a.getUTCFullYear()}–${bm} ${b.getUTCFullYear()}`;
  return `${am === bm ? "" : `${am}–`}${bm} ${b.getUTCFullYear()}`;
}

/** Every text node of the page that is neither a pack word nor a model value. */
function hardcoded(m: HistorySelectionModel, page: HTMLElement): string[] {
  const rows = m.rows ?? [];
  const counts = new Set([
    String(rows.length),
    String(rows.filter((r) => r.recorded).length),
    String(rows.filter((r) => r.failed).length),
  ]);
  const days = new Set(
    rows.flatMap((r) =>
      r.at === undefined
        ? []
        : [
            `${MONTHS[new Date(r.at.value).getUTCMonth()]} ${new Date(r.at.value).getUTCDate()}`,
          ],
    ),
  );
  const values: Record<string, Set<string>> = {
    n: counts,
    period: new Set([period(m)]),
    recipient: new Set(m.recipient === undefined ? [] : [m.recipient.value]),
    id: new Set(rows.map((r) => r.deal_digest.value.slice(0, 12))),
  };
  const templates = Object.entries(WORDS).map(([key, t]) => {
    const names: string[] = [];
    const source = t
      .split(/(\{\w+\})/u)
      .map((piece) => {
        const ph = /^\{(\w+)\}$/u.exec(piece);
        if (ph === null) return piece.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
        names.push(ph[1]!);
        return "(.+?)";
      })
      .join("");
    return { key, names, re: new RegExp(`^${source}$`, "u") };
  });
  const bad: string[] = [];
  const walker = page.ownerDocument.createTreeWalker(page, 4 /* SHOW_TEXT */);
  for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
    // The separator between a row's date and its steps is layout, not a word.
    const text = (n.textContent ?? "").replace(/^\s*·\s*/u, "").trim();
    if (text === "" || text === "·") continue;
    if (days.has(text) || counts.has(text)) continue;
    const ok = templates.some((t) => {
      const match = t.re.exec(text);
      return (
        match !== null &&
        t.names.every((name, i) => values[name]?.has(match[i + 1]!) === true)
      );
    });
    if (!ok) bad.push(text);
  }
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

  it("holds the pack to its own claims: it has no word that says a check ran", () => {
    for (const [key, value] of Object.entries(WORDS))
      expect(value, key).not.toMatch(
        /\b(checked|verified|passed|audited|validated)\b(?! by)/iu,
      );
  });
});
