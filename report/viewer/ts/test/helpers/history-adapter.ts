import { jcs } from "@action-state-group/agent-action-capsule";
import { createHash } from "node:crypto";
// SPDX-License-Identifier: Apache-2.0
/**
 * What the History view brings to the anti-hardcode check (capsule-viewer#533,
 * receipt-view-model.md section 5): the pack's words (the view's pack and the
 * dealing pack it shares with the receipt), where a source resolves, and the
 * derivations its values name. The traversal is receipt-anti-hardcode.ts's
 * `check`, imported and not edited.
 *
 * A source is `input:/<pointer>`: the view's input as the case holds it.
 */
import { DEALING_WORDING } from "../../src/dealing-wording.js";
import { HISTORY_VIEW_WORDING } from "../../src/history-view.js";
import { pointer, type Adapter } from "./receipt-anti-hardcode.js";

export type HistoryInputs = { input: unknown };

/** The view's words and the dealing pack's, which share no key (asserted by the test). */
export const HISTORY_WORDS: Record<string, string> = {
  ...DEALING_WORDING.entries,
  ...HISTORY_VIEW_WORDING.entries,
};

export function resolveHistory(ref: string, inputs: HistoryInputs): unknown {
  const colon = ref.indexOf(":");
  const scheme = ref.slice(0, colon);
  const path = ref.slice(colon + 1);
  // The owner page's own-term line reads only the holder's rows of the deal's term results (#843).
  if (path.endsWith("/page_rows")) {
    const all = resolveHistory(
      `${scheme}:${path.slice(0, -"page_rows".length)}rows`,
      inputs,
    );
    return Array.isArray(all)
      ? all.filter(
          (r) =>
            isRecord(r) &&
            !(r["owed_by"] !== "holder" && r["status"] === "ruled"),
        )
      : all;
  }
  if (path.endsWith("/holder_rows")) {
    const all = resolveHistory(
      `${scheme}:${path.slice(0, -"holder_rows".length)}rows`,
      inputs,
    );
    return Array.isArray(all)
      ? all.filter((r) => isRecord(r) && r["owed_by"] === "holder")
      : all;
  }
  if (scheme === "input") {
    const at = pointer(inputs.input, path);
    if (at !== undefined) return at;
    // A card-driven owner page (#843) draws a row's amount, its floor flag and its record from the card's entry and the holder's
    // own record, so those three are worked out here, from the card's entry alone and the holder's amount if given.
    const row = /^\/deals\/([^/]+)\/(amount|amount_is_floor|record)$/u.exec(
      path,
    );
    if (
      row !== null &&
      isRecord(inputs.input) &&
      inputs.input["page"] === "deals"
    ) {
      const id = row[1]!.replace(/~1/gu, "/").replace(/~0/gu, "~");
      const list = resolveHistory(
        "card:/extensions/x-standard-history~1v0/deals",
        inputs,
      );
      const entry = Array.isArray(list)
        ? (list.find((d) => isRecord(d) && d["deal"] === id) as
            | Record<string, unknown>
            | undefined)
        : undefined;
      if (entry !== undefined) {
        if (row[2] === "record") return id.slice(0, 16);
        const mine = pointer(inputs.input, `/deals/${row[1]}/amount`);
        const own = mine !== undefined;
        const amount = own ? mine : entry["amount"];
        if (row[2] === "amount") return amount;
        // A band's floor, unless the holder's own record gives the exact amount or the card says no term rows.
        return (
          !own &&
          Array.isArray(entry["rows"]) &&
          isRecord(amount) &&
          amount["value"] !== "0"
        );
      }
    }
    // A stamp's slot the page was not given, for a deal the card holds: absent (null), not a bad pointer.
    const m = /^\/deals\/([^/]+)\/(recorded|time_stamped|countersigned)$/u.exec(
      path,
    );
    if (m !== null) {
      const id = m[1]!.replace(/~1/gu, "/").replace(/~0/gu, "~");
      const list = resolveHistory(
        "card:/extensions/x-standard-history~1v0/deals",
        inputs,
      );
      if (
        Array.isArray(list) &&
        list.some((d) => (d as { deal?: unknown } | null)?.deal === id)
      )
        return null;
    }
    return undefined;
  }
  if (scheme === "card") {
    // The card bundle the page was given, as capsulectl verify answered it.
    const text = pointer(inputs.input, "/machine/text");
    if (typeof text !== "string") return undefined;
    try {
      return pointer(JSON.parse(text), path);
    } catch {
      return undefined;
    }
  }
  return undefined;
}

const grouped = (digits: string): string =>
  digits.replace(/\B(?=(\d{3})+(?!\d))/gu, ",");

/** An amount object ({value, assetCode, assetScale}) in words, worked out here from the card's own rule. */
function amountWords(v: unknown): string | null {
  const a = v as { value?: unknown; assetCode?: unknown; assetScale?: unknown };
  if (
    typeof a?.value !== "string" ||
    typeof a.assetCode !== "string" ||
    typeof a.assetScale !== "number"
  )
    return null;
  const { value, assetCode: code, assetScale: scale } = a;
  if (code === "BTC") {
    // Bitcoin is counted in msat; worked out here with integers (not the formatter's string edits): the msat count is
    // value x 10^11 / 10^scale when that divides exactly, and a scale that loses a digit falls through to the decimal.
    const n = BigInt(value);
    const num = n * 10n ** 11n;
    const den = 10n ** BigInt(scale);
    if (num % den === 0n) {
      const msat = num / den;
      if (msat === 0n) return "0 sat";
      return msat >= 1000n && msat % 1000n === 0n
        ? `${grouped(String(msat / 1000n))} sat`
        : `${grouped(String(msat))} msat`;
    }
  }
  // US dollars are "$200.00": the sign in front, never fewer than two decimals, any higher precision kept (#1783).
  const places = code === "USD" ? Math.max(scale, 2) : scale;
  const padded = (value + "0".repeat(places - scale)).padStart(places + 1, "0");
  const figure =
    places === 0
      ? grouped(padded)
      : `${grouped(padded.slice(0, padded.length - places))}.${padded.slice(padded.length - places)}`;
  return code === "USD" ? `$${figure}` : `${figure} ${code}`;
}

const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

/**
 * A card-driven owner page (#843) marks its rows' counts with the card's deals and the holder's own record of them. Worked out
 * again here from the card's own term rows, apart from the view's code: each deal as the rows the page counts (`sample`,
 * `result`, the three slots). Every deal the card holds is counted but a sample one; the vectors this runs on hold no deal
 * the card leaves out.
 */
function refResult(rows: Record<string, unknown>[]): string {
  // The rule written out again from the table in docs/design/history-view.md, with no code shared with src/.
  const mine = rows.filter((r) => r["owed_by"] === "holder");
  const theirs = rows.filter((r) => r["owed_by"] !== "holder");
  const st = (r: Record<string, unknown>): string => String(r["status"]);
  const doubts = (r: Record<string, unknown>): boolean =>
    ["in_disagreement", "in_dispute", "no_statement"].includes(st(r)) ||
    (st(r) === "waiting" && r["value"] === "not_met");
  if (mine.length === 0) return "not_evaluable";
  const ownRuled = mine.some((r) => st(r) === "ruled");
  const theirMet = theirs.some(
    (r) => st(r) === "ruled" && r["value"] === "met",
  );
  if (
    mine.some(
      (r) =>
        st(r) === "ruled" &&
        (r["value"] === "not_met" || r["remedy"] === "not_honoured"),
    )
  )
    return "ruled_not_met";
  if (
    !ownRuled &&
    theirs.some((r) => st(r) === "ruled" && r["value"] === "not_met")
  )
    return "ruled_for_holder";
  if (
    mine.some(
      (r) =>
        ["agreed", "uncontested"].includes(st(r)) && r["value"] === "not_met",
    )
  )
    return "not_met";
  const doubt = mine.some(doubts) || (theirs.some(doubts) && !theirMet);
  if (
    mine.some((r) => st(r) === "agreed_so_far" && r["value"] === "not_met") &&
    !doubt
  )
    return "not_met";
  if (
    mine.some((r) =>
      [
        "agreed_so_far",
        "in_dispute",
        "in_disagreement",
        "waiting",
        "not_due",
      ].includes(st(r)),
    )
  )
    return "open";
  if (theirs.some(doubts) && !theirMet) return "open";
  if (mine.some((r) => ["no_statement", "not_reached"].includes(st(r))))
    return "not_evaluable";
  return "met";
}

function rowsFrom(values: unknown[]): unknown[] | null {
  const entries = values.filter((x) => isRecord(x) && "deal" in x);
  if (entries.length === 0) {
    const first = values[0];
    return Array.isArray(first) ? first : null;
  }
  const isWitness = (v: unknown): boolean =>
    isRecord(v) && typeof v["by"] === "string" && typeof v["at"] === "string";
  const cardWitness = values.some(isWitness);
  const extras = ((): Record<string, unknown> => {
    const l = values[values.length - 1];
    return isRecord(l) && !("deal" in l) && !isWitness(l) ? l : {};
  })();
  return entries.map((d) => {
    const deal = d as Record<string, unknown>;
    const e = (
      isRecord(extras[String(deal["deal"])]) ? extras[String(deal["deal"])] : {}
    ) as Record<string, unknown>;
    const state = (k: string): { state: unknown } => ({
      state: isRecord(e[k])
        ? (e[k] as Record<string, unknown>)["state"]
        : "none",
    });
    const rows = Array.isArray(deal["rows"])
      ? (deal["rows"] as Record<string, unknown>[])
      : [];
    return {
      sample: e["sample"] === true,
      // A /1 or /2 card's entry has no term rows: its own outcome.
      result: Array.isArray(deal["rows"])
        ? refResult(rows)
        : deal["outcome"] === "held"
          ? "met"
          : deal["outcome"] === "did_not_hold"
            ? "not_met"
            : deal["outcome"] === "undecided"
              ? "open"
              : "not_evaluable",
      both_sides_signed: {
        state: deal["happened"] === "stamped_by_both" ? "passed" : "none",
      },
      // The holder's own time-stamp, else the card's witness for a deal the card counts.
      witness: isRecord(e["time_stamped"])
        ? state("time_stamped")
        : {
            state:
              cardWitness && deal["no_witness_time"] !== true
                ? "passed"
                : "none",
          },
      second_signature: state("countersigned"),
    };
  });
}

const CHECK_CODES: ReadonlySet<string> = new Set([
  "producer signatures",
  "interval coverage",
  "graph closure",
  "per record membership",
  "checkpoint",
  "witnesses",
  "badge signed",
  "badge witnessed",
  "badge countersigned",
]);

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
const two = (n: number): string => String(n).padStart(2, "0");

/** The instant a source holds: an RFC 3339 time or a YYYY-MM-DD date. */
const instant = (v: unknown): Date | undefined => {
  if (typeof v !== "string") return undefined;
  const d = new Date(/^\d{4}-\d{2}-\d{2}$/u.test(v) ? `${v}T00:00:00Z` : v);
  return Number.isNaN(d.getTime()) ? undefined : d;
};
const dayText = (d: Date): string =>
  `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`;
const clock = (d: Date): string =>
  `${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`;

/** What a derivation names says about its sources' values (recomputed here, never read off the page). */
export function deriveHistory(
  how: string,
  values: unknown[],
  el?: Element,
  refs: readonly string[] = [],
): string | null | undefined {
  const v = values[0];
  switch (how) {
    case "date": {
      const d = instant(v);
      return d === undefined ? null : dayText(d);
    }
    case "minute": {
      const d = instant(v);
      if (d === undefined) return null;
      const utc = `${dayText(d)}, ${clock(d)}`;
      // A scripted page puts a time in the reader's zone (localTimes): the same instant, written there.
      if (el?.closest("time[data-time], data[data-time]")) {
        const local = new Intl.DateTimeFormat(undefined, {
          year: "numeric",
          month: "short",
          day: "numeric",
          hour: "numeric",
          minute: "2-digit",
          timeZoneName: "short",
        }).format(d);
        if (el.textContent === local) return local;
      }
      return utc;
    }
    case "shortminute": {
      const d = instant(v);
      return d === undefined
        ? null
        : `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${clock(d)}`;
    }
    case "text":
      return typeof v === "string" || typeof v === "number" ? String(v) : null;
    case "short12":
      return typeof v === "string" ? v.slice(0, 12) : null;
    case "len":
      // A card-driven page's rows are one card entry each (#843).
      if (isRecord(v) && "deal" in v)
        return String(values.filter((x) => isRecord(x) && "deal" in x).length);
      return Array.isArray(v) ? String(v.length) : null;
    case "fingerprint":
      return isRecord(v)
        ? createHash("sha256").update(jcs(v)).digest("hex")
        : null;
    case "outcomes": {
      // The rows' outcome words, counted in the order they first appear.
      if (!Array.isArray(v)) return null;
      const counts = new Map<string, number>();
      for (const row of v) {
        const w = (row as { outcome?: unknown } | null)?.outcome;
        if (typeof w !== "string") return null;
        counts.set(w, (counts.get(w) ?? 0) + 1);
      }
      return [...counts].map(([w, n]) => `${n} ${w}`).join(", ");
    }
    case "decade": {
      // A value band's range (SH 5.3), written from the band's decade alone: 10^d to below 10^(d+1) units.
      if (v === null) return "a zero amount";
      if (typeof v !== "number" || !Number.isInteger(v)) return null;
      const usd = values[1] === "USD";
      const edge = (e: number): string =>
        e >= 0 && e <= 15
          ? grouped(String(10 ** e))
          : e < 0 && e >= -15
            ? (10 ** e).toFixed(usd ? Math.max(2, -e) : -e)
            : `10^${e}`;
      return usd
        ? `$${edge(v)} to under $${edge(v + 1)}`
        : `${edge(v)} to under ${edge(v + 1)} units`;
    }
    case "sum":
      return values.every((x) => typeof x === "number")
        ? grouped(String((values as number[]).reduce((a, x) => a + x, 0)))
        : null;
    case "grouped":
      return typeof v === "number" ? grouped(String(v)) : null;
    case "grouped_minus":
      return typeof v === "number" && typeof values[1] === "number"
        ? grouped(String(v - values[1]))
        : null;
    case "short8_4":
      return typeof v === "string"
        ? v.length > 16
          ? `${v.slice(0, 8)}…${v.slice(-4)}`
          : v
        : null;
    case "amount":
      return amountWords(v);
    case "nth": {
      // The n-th numbered term label of its side within the deal's row, when the deal has that many terms on that side.
      const mark = el?.closest("[data-key]");
      const own = mark?.getAttribute("data-key");
      const row = el?.closest("li");
      const side = /^card\.term\.(yours|theirs)\.label\.n$/u.exec(
        own ?? "",
      )?.[1];
      if (
        mark === null ||
        mark === undefined ||
        row === null ||
        row === undefined ||
        side === undefined ||
        !Array.isArray(v) ||
        !/\/rows$/u.test(refs[0] ?? "")
      )
        return null;
      const owed = v.filter(
        (t) =>
          (t as { owed_by?: unknown } | null)?.owed_by ===
          (side === "yours" ? "holder" : "counterparty"),
      ).length;
      const same = Array.from(row.querySelectorAll(`[data-key="${own}"]`));
      const at = same.indexOf(mark);
      return at < 0 || same.length !== owed ? null : String(at + 1);
    }
    case "checkcode":
      // A verifier check's name, as the card lists it (the vocabulary of capsulectl verify's checks).
      return refs[0] === "input:/machine/verify/checks" &&
        isRecord(v) &&
        el !== undefined &&
        CHECK_CODES.has(el.textContent ?? "")
        ? (el.textContent ?? "")
        : null;
    case "verifycmd":
      return typeof v === "string" ? `capsulectl verify --bundle ${v}` : null;
    case "bothhalves_without":
      return Array.isArray(v)
        ? grouped(
            String(
              v.filter(
                (d) =>
                  (d as { happened?: unknown } | null)?.happened !==
                  "stamped_by_both",
              ).length,
            ),
          )
        : null;
    case "none":
      return "0";
    case "pillrows": {
      // The pill counts the trust rows drawn in its own state.
      // Its source is the page's input, whose trust rows these are.
      if (refs[0] !== "input:" || !isRecord(v) || !("view" in v)) return null;
      const state = el?.closest("li")?.getAttribute("data-state");
      const rows = el
        ?.closest("section")
        ?.querySelectorAll(".cvh-trust-rows > li");
      if (state === null || state === undefined || rows === undefined)
        return null;
      return String(
        Array.from(rows).filter((r) => r.getAttribute("data-state") === state)
          .length,
      );
    }
    default: {
      // The owner page's counts (#681), recomputed from `rows[].sample` and `rows[].result`.
      const c = /^count:(real|sample):(\w+)$/u.exec(how);
      if (c !== null) {
        const rows = rowsFrom(values);
        if (rows === null) return null;
        const group = rows.filter(
          (r) =>
            (((r as { sample?: unknown } | null)?.sample as unknown) ===
              true) ===
            (c[1] === "sample"),
        );
        return String(
          c[2] === "all"
            ? group.length
            : group.filter((r) => (r as { result?: unknown }).result === c[2])
                .length,
        );
      }
      // A row's tier (#692), worked out again here from the band's currency and decade alone, by string arithmetic
      // rather than the view's amount formatter.
      const tier = /^tier:(floor|ceiling)$/u.exec(how);
      if (tier !== null) {
        const band = values[0] as { currency?: string; decade?: number } | null;
        if (band === null || band === undefined) return null;
        const { currency, decade } = band;
        if (typeof currency !== "string" || typeof decade !== "number")
          return null;
        const d = tier[1] === "floor" ? decade : decade + 1;
        const comma = (digits: string): string => {
          let out = "";
          for (let i = 0; i < digits.length; i++) {
            if (i > 0 && (digits.length - i) % 3 === 0) out += ",";
            out += digits[i];
          }
          return out;
        };
        if (currency === "BTC") {
          // 10^d BTC in sat is 10^(d+8); a whole number of sat below 10^3 msat would be written in msat.
          const sat = d + 8;
          return sat >= 0
            ? `${comma("1" + "0".repeat(sat))} sat`
            : `${comma("1" + "0".repeat(d + 11))} msat`;
        }
        const num =
          d >= 0 ? comma("1" + "0".repeat(d)) : "0." + "0".repeat(-d - 1) + "1";
        return currency === "USD" ? `$${num}` : `${num} ${currency}`;
      }
      // The checklist tally counts the trust rows drawn in each group of states.
      const t = /^tally:(passed|unchecked|failed)$/u.exec(how);
      if (t !== null) {
        const states: Record<string, string[]> = {
          passed: ["passed"],
          unchecked: ["reported", "not-checked"],
          failed: ["failed"],
        };
        const rows = el
          ?.closest("section")
          ?.querySelectorAll(".cvh-trust-rows > li");
        if (rows === undefined) return null;
        return String(
          Array.from(rows).filter(
            (r) =>
              !r.hasAttribute("data-fact") &&
              states[t[1]!]!.includes(r.getAttribute("data-state") ?? ""),
          ).length,
        );
      }
      // The v3 Checks strip (#713 step 8b): the trust rows this page ran itself and passed ("ran", the received card's
      // strip), the rows drawn ("shown"; a "none" row is a fact, not a check, #790) and the rows that passed ("passed").
      const ck = /^(?:checks|tally):(ran|shown|passed|unchecked)$/u.exec(how);
      if (ck !== null) {
        const rows = el
          ?.closest("section")
          ?.querySelectorAll(".cvh-trust-rows > li");
        if (rows === undefined) return null;
        return String(
          Array.from(rows).filter((r) => {
            const state = r.getAttribute("data-state");
            if (ck[1] === "shown") return !r.hasAttribute("data-fact");
            if (ck[1] === "passed") return state === "passed";
            if (ck[1] === "unchecked")
              return state !== "passed" && !r.hasAttribute("data-fact");
            return r.getAttribute("data-by") === "page" && state === "passed";
          }).length,
        );
      }
      // How many rows say their slot passed, whatever any check found (#753).
      const carried = /^slotcarried:(real:)?(\w+)$/u.exec(how);
      if (carried !== null) {
        const rows = rowsFrom(values);
        if (rows === null) return null;
        return String(
          realOf(rows, carried[1] !== undefined).filter(
            (r) =>
              (r as Record<string, { state?: unknown } | undefined>)[
                carried[2]!
              ]?.state === "passed",
          ).length,
        );
      }
      // How many rows have a slot that passed; the signed slot counts only where the page's own check passed.
      // The rows whose countersignature slot says none: the deals "the other key did not sign".
      if (
        how === "slotpass:second_signature_other" ||
        how === "slotpass:real:second_signature_other"
      ) {
        const all = rowsFrom(values);
        if (all === null) return null;
        return String(
          realOf(all, how.includes(":real:")).filter(
            (r) =>
              (r as { second_signature?: { state?: unknown } }).second_signature
                ?.state === "none",
          ).length,
        );
      }
      const m = /^slotpass:(real:)?(\w+)$/u.exec(how);
      if (m === null) return undefined;
      const allRows = rowsFrom(values);
      if (allRows === null) return null;
      const rows = realOf(allRows, m[1] !== undefined);
      if (m[2] === "both_sides_signed") {
        // A card-driven page's check passes when every deal it counts was signed by both sides (the demo's rule).
        if (values.some((x) => isRecord(x) && "deal" in x)) {
          const real = realOf(allRows, true);
          return real.length > 0 &&
            real.every(
              (r) =>
                (r as { both_sides_signed?: { state?: unknown } })
                  .both_sides_signed?.state === "passed",
            )
            ? String(real.length)
            : "0";
        }
        const checks = values[values.length - 1];
        const pass =
          Array.isArray(checks) &&
          checks.some(
            (c) =>
              (c as { id?: unknown; status?: unknown }).id ===
                "both_sides_signed" &&
              (c as { status?: unknown }).status === "pass",
          );
        if (!pass) return "0";
      }
      return String(
        rows.filter(
          (r) =>
            (r as Record<string, { state?: unknown } | undefined>)[m[2]!]
              ?.state === "passed",
        ).length,
      );
    }
  }
}

/** The rows a total covers: a sample row is left out when the mark says "real:". */
const realOf = (rows: unknown[], real: boolean): unknown[] =>
  real ? rows.filter((r) => (r as { sample?: unknown }).sample !== true) : rows;

type Rows = { status?: unknown; value?: unknown }[];
const termRows = (v: unknown): Rows | undefined =>
  Array.isArray(v) ? (v as Rows) : undefined;
const some = (t: Rows, status: string): boolean =>
  t.some((x) => x.status === status);
/** A term ruled not met: the row line says so before any other. */
const ruledNotMet = (t: Rows): boolean =>
  t.some((x) => x.status === "ruled" && x.value === "not_met");
const slotIs =
  (want: "not_checked" | "partial" | "filled" | "failed" | "open") =>
  (v: unknown): boolean => {
    // The slot object a stamp line reads, or nothing where the page was given none.
    if (v === null) return want === "not_checked";
    if (v === undefined) return false;
    if (!isRecord(v)) return false;
    const through = v["through"] as { k?: number; n?: number } | undefined;
    const part = through !== undefined && (through.k ?? 0) < (through.n ?? 0);
    switch (v["state"]) {
      case "passed":
        return want === (part ? "partial" : "filled");
      case "failed":
        return want === "failed";
      case "not_checked":
        return want === "not_checked";
      default:
        return want === "open";
    }
  };

/** The phrases the view picks by a state: the pack key's rule over what the state its `data-when` names holds. */
export const HISTORY_WHEN: Record<string, (state: unknown) => boolean> = {
  "card.row.bought": (v) => v === "bought",
  "card.row.sold": (v) => v === "provided",
  // #841: a row's "or more" is said only where the input says its amount is a band's floor.
  "row.amount.floor": (v) => v === true,
  "card.row.in_dispute": (v) => {
    const t = termRows(v);
    return !!t?.length && some(t, "in_dispute") && !ruledNotMet(t);
  },
  "card.row.in_disagreement": (v) => {
    const t = termRows(v);
    return (
      !!t?.length &&
      some(t, "in_disagreement") &&
      !some(t, "in_dispute") &&
      !ruledNotMet(t)
    );
  },
  "card.row.not_due": (v) => {
    const t = termRows(v);
    return !!t?.length && t.every((x) => x.status === "not_due");
  },
  "card.row.not_reached": (v) => {
    const t = termRows(v);
    return !!t?.length && t.every((x) => x.status === "not_reached");
  },
  "card.row.went": (v) => {
    const t = termRows(v);
    return (
      !!t?.length && t.every((x) => x.status === "agreed" && x.value === "met")
    );
  },
  "card.row.went.final": (v) => {
    const t = termRows(v);
    return (
      !!t?.length &&
      t.every(
        (x) =>
          (x.status === "agreed" ||
            x.status === "uncontested" ||
            x.status === "ruled") &&
          x.value === "met",
      ) &&
      !t.every((x) => x.status === "agreed" && x.value === "met")
    );
  },
  ...Object.fromEntries(
    (["not_checked", "failed", "open", "partial"] as const).flatMap((st) => [
      [`card.stamp.time_stamped.${st}`, slotIs(st)],
      [`card.stamp.countersigned.${st}`, slotIs(st)],
    ]),
  ),
};

/** #1090: the listing phrase only where the signature passed and the listed key is the root record's full key. */
function isCardSigner(listed: unknown, inputs: HistoryInputs): boolean {
  const passed = resolveHistory(
    "input:/machine/verify/checks/producer_signatures",
    inputs,
  );
  const root = resolveHistory("card:/root", inputs);
  const records = resolveHistory("card:/records", inputs);
  const list = (Array.isArray(records) ? records : []) as {
    capsule_id?: unknown;
    key_id?: unknown;
  }[];
  // A bundle without `root` keeps its card first, as the view reads it.
  const record =
    root === undefined ? list[0] : list.find((r) => r.capsule_id === root);
  return (
    passed === "pass" &&
    typeof record?.key_id === "string" &&
    record.key_id.toLowerCase() === listed
  );
}

export const historyAdapter = (): Adapter<HistoryInputs> => {
  // A `when` rule gets the state alone; the checker resolves it first, so the inputs of that call are kept here.
  let seen: HistoryInputs;
  return {
    resolve: (ref, inputs) => resolveHistory(ref, (seen = inputs)),
    derive: (how, refs, values, el) => deriveHistory(how, values, el, refs),
    punctuation: true,
    // The shared Technical details section's own words (#693) are the record pages' pack, the same on every page and
    // held by technical-details.test.ts; what this view puts in the section (reported lines, records, About) is checked.
    exclude: [
      ".td-h",
      ".l3-note",
      "li[data-rung] > details > summary",
      ".td-proves",
      ".td-mono",
      "[data-rung-check-note]",
      ".l3-foot",
      ".td-cov",
      ".cvh-rung-link",
    ],
    wrapPh: true,
    when: {
      ...HISTORY_WHEN,
      // The state is the caller's key and nothing else: the card's own key must not stand in for the listing's.
      "card.module.signer.listed": (v, _el, ref) =>
        ref === "input:/holder/listed_key" && isCardSigner(v, seen),
    },
    // A witness mention is its pack words or the name the input gives (the receipt's key rule does not fit this view).
    mention: (el, tools) => el.childNodes.forEach((c) => tools.visit(c)),
  };
};
