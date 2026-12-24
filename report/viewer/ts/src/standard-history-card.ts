// SPDX-License-Identifier: Apache-2.0
/**
 * The History card's reading rules (capsule-viewer#478; the receipt
 * view-model note, docs/design/receipt-view-model.md section 7 row 8): how a
 * verified `x-standard-history/v0` bundle becomes the card the History view
 * draws, and the card's own check (agent-action-capsule's
 * spec/standard-history-v0.md SH 4 to 6, 11 and 12, the twin of AAC's
 * reference `check_card`).
 *
 * Ported unchanged in behaviour from the Python package's module-slot script
 * `src/capsule_viewer/static/standard_history_card.js` (its check and its
 * `buildModelSync`), which stays until the u526 path retires it (note PR 12);
 * `test/history-view-module-parity.test.ts` holds the two to the same model on
 * every fixture. This file has no words and no DOM: the model carries raw
 * values, and the History view words them.
 */
import {
  JsonNumber,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";

// The card and its block are JSON read at run time; every member is checked
// before it is trusted, so `any` here stands for "unchecked JSON".
/* eslint-disable @typescript-eslint/no-explicit-any */
type Json = any;

export const STANDARD_HISTORY_EXTENSION = "x-standard-history/v0";
const BLOCK_MEMBERS = ["policy", "as_of", "deals", "card_statements"];
const AS_OF_WITNESS = ["checkpoint", "receipts"];

// ---- the check: SH 4 to 6, the twin of the reference check_card ----------

const DERIVATION = "standard_history/1";
// SH 4, 5.3: /2 also counts the counted deals with no recorded amount, in `unpriced`. SH 11: /3 counts each deal's
// outcome from its term rows. The check reads all of them; a /2 card is read under /1, so it is not a standard card.
const DERIVATION_2 = "standard_history/2";
const DERIVATION_3 = "standard_history/3";
// /4 is /3 but for a deal with no witnessed time: counted, never left out, its entry saying so in `no_witness_time` (SH 12).
const DERIVATION_4 = "standard_history/4";
// /5 is /4 but for a shop purchase paid up front: counted too, the card saying how many counted deals were one in the
// top-level `shop_preauth` tally; `in_window.not_counted` is 0 on every /5 card (SH 14).
const DERIVATION_5 = "standard_history/5";
// /6 is /5 with counts by kind added: returns by who recorded them, condition claims lost, deliveries by who confirmed
// them, and the rows whose kind the deal does not state (SH 15).
const DERIVATION_6 = "standard_history/6";
// /7 is /6 with each dispute's ruling counted as provisional or final, a loss counted only once final (SH 16).
const DERIVATION_7 = "standard_history/7";
// /8 is /7 with two seller tallies, `unanswered` and `agreed_forums`, over the deals the holder provided (SH 17).
const DERIVATION_8 = "standard_history/8";
// /9 is /8 with the counts labelled self reported, a business holder's declaration and, on such a card, its deals with
// a payment by whether a record neither party made shows each payment settled (SH 18).
const DERIVATION_9 = "standard_history/9";
const OUTSIDE_PAYMENT_PARTS = ["settled_outside", "no_outside_record"];
// Tokens with the seller tallies of /8 (SH 17, 18).
function sellerTallied(d: unknown): boolean {
  return d === DERIVATION_8 || d === DERIVATION_9;
}
// Tokens whose card carries the counts by kind (SH 15).
function kinded(d: unknown): boolean {
  return d === DERIVATION_6 || d === DERIVATION_7 || sellerTallied(d);
}
// Tokens that split a ruled dispute into provisional and final (SH 16).
function finalitied(d: unknown): boolean {
  return d === DERIVATION_7 || sellerTallied(d);
}
export function shelf(d: unknown): boolean {
  return (
    d === DERIVATION_3 || d === DERIVATION_4 || d === DERIVATION_5 || kinded(d)
  );
}
// Tokens whose card counts a shop purchase paid up front (SH 14, 15).
function countsAll(d: unknown): boolean {
  return d === DERIVATION_5 || kinded(d);
}

/** The six card properties of SH 6, in order. */
export const CARD_PROPERTIES = Object.freeze([
  "card_form",
  "counts_integral",
  "denominator",
  "window_from_policy",
  "as_of",
  "counts_recompute",
] as const);
export type CardProperty = (typeof CARD_PROPERTIES)[number];
export type PropertyStatus = "PASS" | "FAIL" | "NOT_CHECKED";
export type CardProperties = Record<CardProperty, PropertyStatus>;

const COUNTERPARTY_CLASSES = ["person_agent", "business_agent", "shop_preauth"];
const NOT_COUNTED = "shop_preauth";
const HOLDER_KINDS = ["person", "node"];
const CONTROLLER_CLASSES: Record<string, string> = {
  person: "person_declared",
  node: "node_declared",
};
const ROLES = ["provided", "bought"];
const OUTCOMES = ["held", "did_not_hold", "undecided"];
const HAPPENED = ["stamped_by_both", "receipt_only", "no_record"];
const SIDES = ["raised", "received"];
const DISPUTE_OUTCOMES = [
  "open",
  "for",
  "against",
  "split",
  "no_finding",
  "withdrawn",
];
// SH 16.2: a /7 or /8 card's by_outcome parts; open and withdrawn are not split.
const DISPUTE_OUTCOMES_7 = ["open", "withdrawn"].concat(
  ["for", "against", "split", "no_finding"].flatMap((o) => [
    `${o}_provisional`,
    `${o}_final`,
  ]),
);
function outcomesOf(derivation: unknown): string[] {
  return finalitied(derivation) ? DISPUTE_OUTCOMES_7 : DISPUTE_OUTCOMES;
}
const FINALITIES = ["provisional", "final", "none"];
const FORUMS = ["auto", "network", "rail", "external"];
// SH 17.1: a /8 dispute's answer as of the card's time.
const ANSWERS = ["answered", "waiting", "unanswered", "withdrawn"];
// SH 17.3: the deals naming no forum, then each forum class; a deal naming several is in each.
const AGREED_FORUM_PARTS = ["none"].concat(FORUMS);
const NOT_COUNTED_3 = ["shop_preauth", "no_witness_time"];
const ROW_STATUSES = [
  "not_reached",
  "not_due",
  "no_statement",
  "waiting",
  "uncontested",
  "agreed_so_far",
  "agreed",
  "in_disagreement",
  "in_dispute",
  "ruled",
];
const VALUED = ["waiting", "uncontested", "agreed_so_far", "agreed", "ruled"];
const ROW_VALUES = ["met", "not_met"];
const REMEDIES = ["none", "due", "made", "not_honoured"];
const UNRULED_REMEDIES = ["none", "made"];
const UNMET_STATUSES = ["agreed_so_far", "agreed", "uncontested"];
const OWED_BY = ["holder", "counterparty"];
const ENTRY_MEMBERS_3 = [
  "deal",
  "agreed_at",
  "counterparty_class",
  "left_out",
  "role",
  "amount",
  "rows",
  "happened",
  "disputes",
];
const ENTRY_MEMBERS_4 = [
  "deal",
  "agreed_at",
  "counterparty_class",
  "no_witness_time",
  "role",
  "amount",
  "rows",
  "happened",
  "disputes",
];
const ENTRY_MEMBERS_6 = ENTRY_MEMBERS_4.concat(["returns"]);
const ROW_MEMBERS = ["owed_by", "status", "value", "remedy", "local"];
// SH 15.1, 15.2: a /6 row result's kind (not_stated for a row agreed without one), whose statements its status rests
// on, and a return result's sides and conditions.
const ROW_KINDS = [
  "delivery",
  "condition",
  "warranty",
  "payment",
  "other",
  "not_stated",
];
const ROW_MEMBERS_6 = ROW_MEMBERS.concat(["kind", "stated_by"]);
const ROW_MEMBERS_9 = ROW_MEMBERS_6.concat(["settlement"]);
const STATED_BY = ["none", "holder", "counterparty", "both"];
const STATED_BY_STATUS: Record<string, string[]> = {
  not_due: ["none"],
  no_statement: ["none"],
  waiting: ["holder", "counterparty"],
  uncontested: ["holder", "counterparty"],
  agreed_so_far: ["both"],
  agreed: ["both"],
};
const RETURN_SIDES = ["both", "buyer", "seller"];
const RETURN_CONDITIONS = ["used", "unused", "differs"];
// SH 15.3: the /6 tallies' parts.
const RETURN_PARTS = [
  "both",
  "buyer_only",
  "seller_only",
  "used_both",
  "condition_differs",
];
const DELIVERY_PARTS = ["confirmed_by_buyer", "seller_only", "other"];
const BASE_TALLIES: [string, string[]][] = [
  ["in_window", ["counted", "not_counted"]],
  ["class_missing", ["count"]],
  ["outcomes", OUTCOMES],
  ["roles", ROLES],
  ["happened", HAPPENED],
];
// The tallies of the token's card, in the order its counts are drawn.
function talliesOf(derivation: string): [string, string[]][] {
  if (!shelf(derivation)) return BASE_TALLIES;
  const rest: [string, string[]][] = [
    ["remedied", ["count"]],
    ["not_honoured", ["count"]],
    ["local_times", ["count"]],
  ];
  // /4 has no not_counted tally: shop purchases are all it leaves out, and in_window.not_counted already says so (SH 12).
  return BASE_TALLIES.concat(
    derivation === DERIVATION_3 ? [["not_counted", NOT_COUNTED_3]] : [],
    rest,
    countsAll(derivation) ? [["shop_preauth", ["count"]]] : [],
    kinded(derivation)
      ? [
          ["returns", RETURN_PARTS],
          ["condition_claims", ["lost"]],
          ["deliveries", DELIVERY_PARTS],
          ["kind_not_stated", ["count"]],
        ]
      : [],
    sellerTallied(derivation)
      ? [
          ["unanswered", ["count", "waiting"]],
          ["agreed_forums", AGREED_FORUM_PARTS],
        ]
      : [],
  );
}
function membersOf(derivation: string): string[] {
  const base = [
    "derivation",
    "holder_kind",
    "controller_class",
    "anchor",
    "since",
    "window",
    "policy",
    "bands",
    "disputes",
  ].concat(BASE_TALLIES.map((t) => t[0]));
  if (derivation === DERIVATION) return base;
  if (derivation === DERIVATION_4)
    return base.concat([
      "unpriced",
      "coverage_start",
      "remedied",
      "not_honoured",
      "local_times",
    ]);
  if (kinded(derivation))
    return base.concat([
      "unpriced",
      "coverage_start",
      "remedied",
      "not_honoured",
      "local_times",
      "shop_preauth",
      "returns",
      "condition_claims",
      "deliveries",
      "kind_not_stated",
      ...(sellerTallied(derivation) ? ["unanswered", "agreed_forums"] : []),
      ...(derivation === DERIVATION_9 ? ["counts_label"] : []),
    ]);
  if (derivation === DERIVATION_5)
    return base.concat([
      "unpriced",
      "coverage_start",
      "remedied",
      "not_honoured",
      "local_times",
      "shop_preauth",
    ]);
  return derivation === DERIVATION_3
    ? base.concat([
        "unpriced",
        "coverage_start",
        "not_counted",
        "remedied",
        "not_honoured",
        "local_times",
      ])
    : base.concat(["unpriced"]);
}
const BAND_KEYS = ["currency", "decade"];
const MAX_COUNT = 9007199254740991; // 2^53 - 1
const INTEGER_SPELLING = /^-?(?:0|[1-9][0-9]*)$/u;
// The deepest nesting of arrays and objects a card is read at: the same 128 levels AAC's decoders refuse (vectors/json-nesting).
const MAX_NESTING_DEPTH = 128;

const HEX64 = /^[0-9a-f]{64}$/u;
const MONTH = /^[0-9]{4}-(?:0[1-9]|1[0-2])$/u;
const TIME =
  /^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z$/u;
const VALUE = /^(?:0|[1-9][0-9]*)$/u;
const CURRENCY =
  /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;

/** A malformed input (never a malformed card, which is a FAIL). Its text can quote a deal entry: it is never drawn. */
export class StandardHistoryInputError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "StandardHistoryInputError";
  }
}
const InputError = StandardHistoryInputError;

const own = (o: Json, k: string): boolean =>
  Object.prototype.hasOwnProperty.call(o, k);
const isObj = (v: unknown): v is Record<string, Json> =>
  v !== null &&
  typeof v === "object" &&
  !Array.isArray(v) &&
  !(v instanceof JsonNumber);
// A JSON number (never a boolean), as Python's _is_number. A strict decode keeps a number's spelling as a JsonNumber.
const isNumber = (v: unknown): v is number | JsonNumber =>
  typeof v === "number" || v instanceof JsonNumber;
const numberOf = (v: number | JsonNumber): number =>
  typeof v === "number" ? v : Number(v.raw);
// Whether a number is a JSON integer, as Python's int: a JsonNumber by its spelling, so 2.0 is not one.
function isIntegerNumber(v: unknown): boolean {
  if (typeof v === "number") return Number.isInteger(v);
  return v instanceof JsonNumber && INTEGER_SPELLING.test(v.raw);
}
const show = (v: unknown): string => {
  try {
    return JSON.stringify(v instanceof JsonNumber ? v.raw : v) ?? String(v);
  } catch {
    return String(v);
  }
};
/** Whether `value` nests arrays and objects past MAX_NESTING_DEPTH. Iterative, so it never overflows the stack. */
function nestedTooDeep(value: unknown): boolean {
  const stack: [unknown, number][] = [[value, 0]];
  while (stack.length !== 0) {
    const [node, depth] = stack.pop()!;
    let children: readonly unknown[];
    if (Array.isArray(node)) children = node;
    else if (
      node !== null &&
      typeof node === "object" &&
      !(node instanceof JsonNumber)
    )
      children = Object.values(node as Record<string, unknown>);
    else continue;
    if (depth >= MAX_NESTING_DEPTH) return true;
    for (const child of children) stack.push([child, depth + 1]);
  }
  return false;
}
const has = (list: readonly unknown[], v: unknown): boolean =>
  list.indexOf(v) >= 0;
const keys = (o: object): string[] => Object.keys(o);
function sameSet(a: readonly unknown[], b: readonly unknown[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((x) => has(b, x));
}
function subset(a: readonly unknown[], b: readonly unknown[]): boolean {
  return a.every((x) => has(b, x));
}

// Python's == on JSON values: numbers by value (a boolean is 0 or 1), objects by member set, arrays in order.
function equal(a: Json, b: Json): boolean {
  // An integer spelled past 2^53 is exact (Python's int), so it is compared as a bigint, which JavaScript orders
  // against a number by value.
  const scalar = (v: unknown): number | bigint | undefined =>
    typeof v === "boolean"
      ? Number(v)
      : v instanceof JsonNumber && INTEGER_SPELLING.test(v.raw)
        ? BigInt(v.raw)
        : isNumber(v)
          ? numberOf(v)
          : undefined;
  const x = scalar(a);
  const y = scalar(b);
  if (x !== undefined || y !== undefined)
    return x !== undefined && y !== undefined && !(x < y) && !(x > y);
  if (Array.isArray(a) || Array.isArray(b))
    return (
      Array.isArray(a) &&
      Array.isArray(b) &&
      a.length === b.length &&
      a.every((v, i) => equal(v, b[i]))
    );
  if (isObj(a) || isObj(b))
    return (
      isObj(a) &&
      isObj(b) &&
      sameSet(keys(a), keys(b)) &&
      keys(a).every((k) => equal(a[k], b[k]))
    );
  return a === b;
}

/** An IP 5.2 time, as the reference's datetime. */
export interface CardTime {
  readonly y: number;
  readonly mo: number;
  readonly d: number;
  readonly h: number;
  readonly mi: number;
  readonly s: number;
}

const DAYS = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
function daysIn(year: number, month: number): number {
  const leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
  return month === 2 && leap ? 29 : (DAYS[month - 1] ?? 31);
}

/** An IP 5.2 time. Throws on any other text. */
export function cardTime(text: unknown): CardTime {
  const m = typeof text === "string" ? TIME.exec(text) : null;
  if (!m) throw new InputError(`not an IP §5.2 time: ${JSON.stringify(text)}`);
  const t = {
    y: +m[1]!,
    mo: +m[2]!,
    d: +m[3]!,
    h: +m[4]!,
    mi: +m[5]!,
    s: +m[6]!,
  };
  if (
    t.y < 1 ||
    t.mo < 1 ||
    t.mo > 12 ||
    t.d < 1 ||
    t.d > daysIn(t.y, t.mo) ||
    t.h > 23 ||
    t.mi > 59 ||
    t.s > 59
  )
    throw new InputError(`not an IP §5.2 time: ${JSON.stringify(text)}`);
  return t;
}
const time = cardTime;
function timeKey(t: CardTime): number[] {
  return [t.y, t.mo, t.d, t.h, t.mi, t.s];
}
function compare(a: CardTime, b: CardTime): number {
  const x = timeKey(a);
  const y = timeKey(b);
  for (let i = 0; i < x.length; i += 1)
    if (x[i] !== y[i]) return x[i]! < y[i]! ? -1 : 1;
  return 0;
}

/**
 * SH 5.1: the same time of day and day of the month, `months` calendar months
 * earlier, on the last day of a shorter month; null before year 1.
 */
export function windowStart(anchor: CardTime, months: number): CardTime | null {
  const total = anchor.y * 12 + (anchor.mo - 1) - months;
  const year = Math.floor(total / 12);
  const month = total - year * 12 + 1;
  if (year < 1) return null;
  return {
    y: year,
    mo: month,
    d: Math.min(anchor.d, daysIn(year, month)),
    h: anchor.h,
    mi: anchor.mi,
    s: anchor.s,
  };
}

function inWindow(agreedAt: CardTime, window: Json, anchor: CardTime): boolean {
  if (compare(agreedAt, anchor) > 0) return false;
  if (window.all === true) return true;
  // A month count read with its spelling (a JsonNumber) is its value; anything else is left to windowStart as given.
  const months = isNumber(window.months)
    ? Math.trunc(numberOf(window.months))
    : window.months;
  const start = windowStart(anchor, months);
  return start === null || compare(agreedAt, start) >= 0;
}

/**
 * Whether the card counts a deal entry: the rule `counts` applies (SH 5.3, 11.2), for a page that marks each row of
 * the holder's own History as counted or not (capsule-viewer#556 V9). `window` is `{all: true}` or `{months}`.
 */
export function dealCounted(
  deal: Json,
  derivation: string,
  window: Json,
  anchorTime: string,
): boolean {
  // A window that is not a whole-month policy window is the caller's error, as a time that is not an IP 5.2 time is.
  if (!policyWindow(window))
    throw new InputError(`not a policy window: ${show(window)}`);
  if (dealLeftOutBy(deal, derivation, window, anchorTime) !== undefined)
    return false;
  return !(derivation === DERIVATION_3 && own(deal, "left_out"));
}

/** Which rule leaves a deal out whatever its time-stamp: its window, or (before /5) its being a shop purchase. */
export function dealLeftOutBy(
  deal: Json,
  derivation: string,
  window: Json,
  anchorTime: string,
): "window" | "shop" | undefined {
  if (!inWindow(time(deal.agreed_at), window, time(anchorTime)))
    return "window";
  // SH 14: under /5 a shop purchase is counted.
  if (deal.counterparty_class === NOT_COUNTED && !countsAll(derivation))
    return "shop";
  return undefined;
}

// SH 5.3: digits(value) - assetScale - 1; null for a zero amount.
function decade(amount: Json): number | null {
  const value = amount.value;
  const scale = amount.assetScale;
  if (typeof value !== "string" || !VALUE.test(value))
    throw new InputError(
      `amount value is not an exact integer string: ${JSON.stringify(value)}`,
    );
  if (!isIntegerNumber(scale) || numberOf(scale) < 0 || numberOf(scale) > 255)
    throw new InputError(`amount assetScale out of range: ${show(scale)}`);
  return value === "0" ? null : value.length - numberOf(scale) - 1;
}

// SH 11.2: a row result, with value and remedy exactly where the status carries them, and local only as true.
function checkRow(ref: string, row: Json, derivation: string): void {
  const bad = (what: string) =>
    new InputError(`deal ${ref}: ${what} ${JSON.stringify(row)}`);
  const six = kinded(derivation);
  const nine = derivation === DERIVATION_9;
  const members = nine ? ROW_MEMBERS_9 : six ? ROW_MEMBERS_6 : ROW_MEMBERS;
  if (!isObj(row) || !subset(keys(row), members))
    throw bad("malformed row result");
  if (!has(OWED_BY, row.owed_by) || !has(ROW_STATUSES, row.status))
    throw bad("malformed row result");
  // SH 15.2: under /6 a row result also carries its kind and whose statements its status rests on.
  if (
    six &&
    (!has(ROW_KINDS, row.kind) ||
      !has(STATED_BY, row.stated_by) ||
      !has(STATED_BY_STATUS[row.status] ?? STATED_BY, row.stated_by))
  )
    throw bad("row kind or stated_by");
  // SH 18.2: every /9 row result states its settlement, null for a row that is not a payment.
  if (
    nine &&
    row.settlement !== null &&
    !(
      row.kind === "payment" &&
      typeof row.settlement === "string" &&
      HEX64.test(row.settlement)
    )
  )
    throw bad("row settlement");
  if (
    own(row, "value") !== has(VALUED, row.status) ||
    (own(row, "value") && !has(ROW_VALUES, row.value))
  )
    throw bad("row value");
  const unmet = has(UNMET_STATUSES, row.status) && row.value === "not_met";
  const allowed =
    row.status === "ruled" ? REMEDIES : unmet ? UNRULED_REMEDIES : [];
  if (
    own(row, "remedy") !== allowed.length > 0 ||
    (own(row, "remedy") && !has(allowed, row.remedy))
  )
    throw bad("row remedy");
  if (own(row, "local") && row.local !== true) throw bad("row local");
}

// The deal entry's form (SH 5.2; under /3, 11.2). A malformed entry is an input error, never a count.
function checkEntry(deal: Json, derivation: string): void {
  if (!isObj(deal)) throw new InputError("a deal entry is not an object");
  if (typeof deal.deal !== "string" || !deal.deal)
    throw new InputError("deal entry without a deal reference");
  const v3 = shelf(derivation);
  if (
    v3 &&
    !subset(
      keys(deal),
      derivation === DERIVATION_3
        ? ENTRY_MEMBERS_3
        : sellerTallied(derivation)
          ? ENTRY_MEMBERS_6.concat(["forums"])
          : kinded(derivation)
            ? ENTRY_MEMBERS_6
            : ENTRY_MEMBERS_4,
    )
  )
    throw new InputError(
      derivation === DERIVATION_6
        ? `deal ${deal.deal}: a member a /6 entry does not have`
        : kinded(derivation)
          ? `deal ${deal.deal}: a member a ${derivation} entry does not have`
          : `deal ${deal.deal}: a member a /3 or /4 entry does not have`,
    );
  time(deal.agreed_at);
  if (
    own(deal, "counterparty_class") &&
    !has(COUNTERPARTY_CLASSES, deal.counterparty_class)
  )
    throw new InputError(
      `unknown counterparty_class: ${JSON.stringify(deal.counterparty_class)}`,
    );
  const enums: [string, string[]][] = [
    ["role", ROLES],
    ["happened", HAPPENED],
  ];
  if (!v3) enums.push(["outcome", OUTCOMES]);
  for (const [name, list] of enums)
    if (!has(list, deal[name]))
      throw new InputError(
        `deal ${deal.deal}: ${name} ${JSON.stringify(deal[name])}`,
      );
  if (v3) {
    if (
      derivation !== DERIVATION_3 &&
      own(deal, "no_witness_time") &&
      deal.no_witness_time !== true
    )
      throw new InputError(
        `deal ${deal.deal}: no_witness_time ${JSON.stringify(deal.no_witness_time)}`,
      );
    if (own(deal, "left_out") && deal.left_out !== "no_witness_time")
      throw new InputError(
        `deal ${deal.deal}: left_out ${JSON.stringify(deal.left_out)}`,
      );
    if (!Array.isArray(deal.rows) || deal.rows.length === 0)
      throw new InputError(`deal ${deal.deal}: rows is not a non-empty array`);
    for (const r of deal.rows) checkRow(deal.deal, r, derivation);
  }
  if (own(deal, "amount") || derivation === DERIVATION) {
    const amount = deal.amount;
    if (
      !isObj(amount) ||
      typeof amount.assetCode !== "string" ||
      !CURRENCY.test(amount.assetCode)
    )
      throw new InputError(`deal ${deal.deal}: amount without an SR assetCode`);
    decade(amount);
  }
  if (!Array.isArray(deal.disputes))
    throw new InputError(`deal ${deal.deal}: disputes is not an array`);
  for (const d of deal.disputes)
    if (
      !isObj(d) ||
      !has(SIDES, d.side) ||
      !has(DISPUTE_OUTCOMES, d.outcome) ||
      !has(FORUMS, d.forum)
    )
      throw new InputError(
        `deal ${deal.deal}: malformed dispute ${JSON.stringify(d)}`,
      );
  if (finalitied(derivation))
    // SH 16.2: finality is none exactly for an open or withdrawn dispute.
    for (const d of deal.disputes)
      if (
        !has(FINALITIES, d.finality) ||
        (d.finality === "none") !==
          (d.outcome === "open" || d.outcome === "withdrawn")
      )
        throw new InputError(
          `deal ${deal.deal}: dispute finality ${JSON.stringify(d)}`,
        );
  if (sellerTallied(derivation)) {
    // SH 17.1: every dispute states its answer; a withdrawn one never waits for one.
    for (const d of deal.disputes)
      if (
        !has(ANSWERS, d.answer) ||
        (d.answer === "withdrawn" && d.outcome !== "withdrawn") ||
        (d.answer === "waiting" && d.outcome === "withdrawn")
      )
        throw new InputError(
          `deal ${deal.deal}: dispute answer ${JSON.stringify(d)}`,
        );
    // SH 17.2: the forum classes the agreement names, sorted, each once.
    const forums = deal.forums;
    if (
      !Array.isArray(forums) ||
      !forums.every(
        (f: Json, i: number) =>
          has(FORUMS, f) && (i === 0 || forums[i - 1] < f),
      )
    )
      throw new InputError(
        `deal ${deal.deal}: forums ${JSON.stringify(forums)}`,
      );
  }
  if (kinded(derivation)) {
    for (const d of deal.disputes)
      if (!has(ROW_KINDS, d.row_kind))
        throw new InputError(
          `deal ${deal.deal}: dispute row_kind ${JSON.stringify(d)}`,
        );
    if (!Array.isArray(deal.returns))
      throw new InputError(`deal ${deal.deal}: returns is not an array`);
    for (const x of deal.returns) {
      if (
        !isObj(x) ||
        !sameSet(keys(x), ["at", "recorded_by", "condition"]) ||
        !has(RETURN_SIDES, x.recorded_by) ||
        !has(RETURN_CONDITIONS, x.condition)
      )
        throw new InputError(
          `deal ${deal.deal}: malformed return result ${JSON.stringify(x)}`,
        );
      // SH 15.2: a return one side recorded alone states one condition.
      if (x.condition === "differs" && x.recorded_by !== "both")
        throw new InputError(
          `deal ${deal.deal}: a return recorded by one side cannot differ`,
        );
      if (x.at !== null) time(x.at);
    }
  }
}

/**
 * Whether one deal entry has the form SH 5.2 (under /3 and /4, 11.2) gives it
 * under the card's token: the rule the recount applies to every entry. The
 * page applies it before it draws an entry, since the recount does not run
 * when the block carries no snapshot (or, under /1, no policy).
 */
export function dealEntryReadable(deal: unknown, derivation: unknown): boolean {
  try {
    checkEntry(deal, shelf(derivation) ? (derivation as string) : DERIVATION);
    return true;
  } catch (err) {
    if (err instanceof StandardHistoryInputError) return false;
    throw err;
  }
}

// SH 11.3 and 11.4: a counted /3 deal's outcome, the first rule that applies, and for a did_not_hold deal whether the
// holder did not honour a ruling or remedied its unmet rows. Only rows the holder owed can make a deal did_not_hold.
function outcomeOf(rows: Json[]): {
  outcome: string;
  detail: string | null;
} {
  const mine = rows.filter((r) => r.owed_by === "holder");
  if (mine.some((r) => r.status === "ruled" && r.remedy === "not_honoured"))
    return { outcome: "did_not_hold", detail: "not_honoured" };
  const unmet = mine.filter(
    (r) =>
      (has(UNMET_STATUSES, r.status) || r.status === "ruled") &&
      r.value === "not_met",
  );
  const failed = {
    outcome: "did_not_hold",
    detail: unmet.every((r) => r.remedy === "made") ? "remedied" : null,
  };
  // A final unmet row comes before the rows still open, so a dispute cannot hide it.
  if (unmet.some((r) => r.status !== "agreed_so_far")) return failed;
  if (
    rows.some(
      (r) =>
        r.status === "in_disagreement" ||
        r.status === "in_dispute" ||
        r.status === "no_statement" ||
        (r.status === "waiting" && r.value === "not_met"),
    )
  )
    return { outcome: "undecided", detail: null };
  if (unmet.length) return failed;
  // A row not reached comes after did_not_hold, so it cannot hide an unmet row.
  if (
    rows.some((r) =>
      has(["not_reached", "not_due", "waiting", "agreed_so_far"], r.status),
    )
  )
    return { outcome: "undecided", detail: null };
  return { outcome: "held", detail: null };
}

function zero(parts: string[]): Record<string, number> {
  const t: Record<string, number> = { of: 0 };
  for (const p of parts) t[p] = 0;
  return t;
}

// A band's decade: exact for an integer (a JsonNumber past 2^53 too), else its value. JavaScript compares a bigint and a
// number by their mathematical values, infinities included, as Python orders an int and a float.
function decadeKey(v: Json): number | bigint | null {
  if (v === null) return null;
  return v instanceof JsonNumber && INTEGER_SPELLING.test(v.raw)
    ? BigInt(v.raw)
    : numberOf(v);
}

// SH 4: by currency (code point order), then decade, the zero-amount band first.
function bandOrder(a: Json, b: Json): number {
  if (a.currency !== b.currency) return a.currency < b.currency ? -1 : 1;
  const x = decadeKey(a.decade);
  const y = decadeKey(b.decade);
  if (x === null || y === null) return x === y ? 0 : x === null ? -1 : 1;
  return x < y ? -1 : x > y ? 1 : 0;
}

// SH 15.3: the class of a delivery row the holder owed as a seller.
function deliveryClass(row: Json): string {
  if (
    row.value === "met" &&
    (row.status === "agreed" || row.status === "agreed_so_far")
  )
    return "confirmed_by_buyer";
  if (
    row.value === "met" &&
    (row.status === "waiting" || row.status === "uncontested") &&
    row.stated_by === "holder"
  )
    return "seller_only";
  return "other";
}

// The tallies SH 5 (under /3, 11) derives from the deal entries.
/**
 * SH 18.2 and 18.3: one settlement supports one payment row, that of the deal agreed earliest (then the lowest deal
 * reference, by code point), over every entry held; the tally is over the counted deals with a payment row. A row is
 * its entry's position and its own, so an entry given twice never holds a settlement twice. Run over entries already
 * checked.
 */
function outsidePayment(
  deals: Json[],
  window: Json,
  anchor: CardTime,
): Record<string, number> {
  const byCodePoint = (a: string, b: string): number => {
    const x = Array.from(a);
    const y = Array.from(b);
    for (let i = 0; i < Math.min(x.length, y.length); i += 1) {
      const d = x[i]!.codePointAt(0)! - y[i]!.codePointAt(0)!;
      if (d !== 0) return d;
    }
    return x.length - y.length;
  };
  const order = deals
    .map((_, n) => n)
    .sort(
      (a, b) =>
        byCodePoint(deals[a].agreed_at, deals[b].agreed_at) ||
        byCodePoint(deals[a].deal, deals[b].deal),
    );
  const holds = new Map<string, string>();
  for (const n of order)
    deals[n].rows.forEach((r: Json, i: number) => {
      if (
        r.kind === "payment" &&
        r.settlement !== null &&
        !holds.has(r.settlement)
      )
        holds.set(r.settlement, `${n}:${i}`);
    });
  const t = zero(OUTSIDE_PAYMENT_PARTS);
  deals.forEach((deal: Json, n: number) => {
    if (!inWindow(time(deal.agreed_at), window, anchor)) return;
    let paid = false;
    let settled = true;
    deal.rows.forEach((r: Json, i: number) => {
      if (r.kind !== "payment") return;
      paid = true;
      settled = settled && holds.get(r.settlement) === `${n}:${i}`;
    });
    if (!paid) return;
    t.of! += 1;
    t[settled ? "settled_outside" : "no_outside_record"]! += 1;
  });
  return t;
}

function counts(
  deals: Json[],
  window: Json,
  anchor: CardTime,
  derivation: string,
): Record<string, Json> {
  const v3 = shelf(derivation);
  const t: Record<string, Json> = {};
  for (const [name, parts] of talliesOf(derivation)) t[name] = zero(parts);
  if (derivation !== DERIVATION) t["unpriced"] = zero(OUTCOMES);
  const bands: Record<string, Json> = {};
  const order: Json[] = [];
  const disputes: Record<string, Json> = {};
  for (const side of SIDES)
    disputes[side] = {
      of: 0,
      by_outcome: zero(outcomesOf(derivation)),
      by_forum: zero(FORUMS),
    };
  for (const deal of deals) {
    checkEntry(deal, derivation);
    if (kinded(derivation) && deal.role === "bought") {
      // SH 15.3: a return counts by its own time, so a deal agreed before the window is read for its returns too; a
      // return with no time is in the window (SH 11.1).
      for (const x of deal.returns) {
        if (x.at !== null && !inWindow(time(x.at), window, anchor)) continue;
        t["returns"].of += 1;
        if (x.recorded_by === "both") {
          t["returns"].both += 1;
          if (x.condition === "used") t["returns"].used_both += 1;
          if (x.condition === "differs") t["returns"].condition_differs += 1;
        } else t["returns"][`${x.recorded_by}_only`] += 1;
      }
    }
    if (!inWindow(time(deal.agreed_at), window, anchor)) continue;
    t["in_window"].of += 1;
    // SH 11.2: under /3 a deal left out is not counted either.
    const shop = deal.counterparty_class === NOT_COUNTED;
    // SH 14: under /5 a shop purchase is counted, and tallied in `shop_preauth`.
    if (
      (shop && !countsAll(derivation)) ||
      (derivation === DERIVATION_3 && own(deal, "left_out"))
    ) {
      t["in_window"].not_counted += 1;
      if (derivation === DERIVATION_3) {
        t["not_counted"].of += 1;
        t["not_counted"][shop ? "shop_preauth" : "no_witness_time"] += 1;
      }
      continue;
    }
    t["in_window"].counted += 1;
    t["class_missing"].of += 1;
    if (!own(deal, "counterparty_class")) t["class_missing"].count += 1;
    if (countsAll(derivation)) {
      t["shop_preauth"].of += 1;
      if (shop) t["shop_preauth"].count += 1;
    }
    if (kinded(derivation)) {
      for (const row of deal.rows) {
        t["kind_not_stated"].of += 1;
        if (row.kind === "not_stated") t["kind_not_stated"].count += 1;
        if (
          deal.role === "provided" &&
          row.owed_by === "holder" &&
          row.kind === "delivery"
        ) {
          t["deliveries"].of += 1;
          t["deliveries"][deliveryClass(row)] += 1;
        }
      }
      for (const x of deal.disputes)
        if (x.side === "raised" && x.row_kind === "condition") {
          t["condition_claims"].of += 1;
          // SH 16.3: a loss still provisional is not yet a loss.
          if (
            x.outcome === "against" &&
            (!finalitied(derivation) || x.finality === "final")
          )
            t["condition_claims"].lost += 1;
        }
    }
    if (sellerTallied(derivation) && deal.role === "provided") {
      // SH 17.3: the seller tallies, over the deals the holder provided.
      t["agreed_forums"].of += 1;
      if (deal.forums.length === 0) t["agreed_forums"].none += 1;
      for (const f of deal.forums) t["agreed_forums"][f] += 1;
      for (const x of deal.disputes)
        if (x.side === "received") {
          t["unanswered"].of += 1;
          if (x.answer === "unanswered") t["unanswered"].count += 1;
          else if (x.answer === "waiting") t["unanswered"].waiting += 1;
        }
    }
    let result = deal.outcome;
    if (v3) {
      const r = outcomeOf(deal.rows);
      result = r.outcome;
      if (result === "did_not_hold")
        for (const name of ["remedied", "not_honoured"]) {
          t[name].of += 1;
          if (r.detail === name) t[name].count += 1;
        }
      t["local_times"].of += 1;
      if (
        deal.rows.some((x: Json) => x.local === true) ||
        deal.no_witness_time === true
      )
        t["local_times"].count += 1;
    }
    for (const [name, value] of [
      ["outcomes", result],
      ["roles", deal.role],
      ["happened", deal.happened],
    ] as const) {
      t[name].of += 1;
      t[name][value] += 1;
    }
    let band: Json;
    if (!own(deal, "amount")) {
      // SH 5.3: an unpriced deal (/2, /3) is in `unpriced` and in no band.
      band = t["unpriced"];
    } else {
      const d = decade(deal.amount);
      const key = JSON.stringify([deal.amount.assetCode, d]);
      if (!own(bands, key)) {
        bands[key] = {
          currency: deal.amount.assetCode,
          decade: d,
          of: 0,
          held: 0,
          did_not_hold: 0,
          undecided: 0,
        };
        order.push(bands[key]);
      }
      band = bands[key];
    }
    band.of += 1;
    band[result] += 1;
    for (const x of deal.disputes) {
      const tally = disputes[x.side];
      tally.of += 1;
      tally.by_outcome.of += 1;
      tally.by_outcome[
        finalitied(derivation) && x.finality !== "none"
          ? `${x.outcome}_${x.finality}`
          : x.outcome
      ] += 1;
      tally.by_forum.of += 1;
      tally.by_forum[x.forum] += 1;
    }
  }
  if (derivation === DERIVATION_9)
    t["outside_payment"] = outsidePayment(deals, window, anchor);
  t["bands"] = order.sort(bandOrder);
  t["disputes"] = disputes;
  return t;
}

function windowForm(w: Json): boolean {
  if (!isObj(w)) return false;
  if (sameSet(keys(w), ["all"])) return w.all === true;
  return (
    sameSet(keys(w), ["months"]) &&
    isNumber(w.months) &&
    numberOf(w.months) >= 1
  );
}

// A policy's window: a card's window form, with a whole number of months.
function policyWindow(w: Json): boolean {
  if (!windowForm(w)) return false;
  if (own(w, "all")) return true;
  const months = numberOf(w.months);
  return Number.isInteger(months) && months <= MAX_COUNT;
}

// A window with its month count as an integer (3.0 is 3, as JCS writes it).
function whole(w: Json): Json {
  return own(w, "all")
    ? { all: true }
    : { months: Math.trunc(numberOf(w.months)) };
}

// SH 6 card_form: exactly the tally's parts, each a number, and optionally `of`.
function tallyForm(t: Json, parts: string[]): boolean {
  if (!isObj(t)) return false;
  const k = keys(t);
  if (!subset(parts, k) || !subset(k, parts.concat(["of"]))) return false;
  return k.every((x) => isNumber(t[x]));
}

function cardForm(card: Json, derivation: string): boolean {
  if (!isObj(card)) return false;
  // SH 18.3: a business holder's /9 card adds both members or neither.
  const business =
    derivation === DERIVATION_9 &&
    (own(card, "holder_business") || own(card, "outside_payment"));
  const members = business
    ? membersOf(derivation).concat(["holder_business", "outside_payment"])
    : membersOf(derivation);
  if (!sameSet(keys(card), members)) return false;
  if (card.derivation !== derivation || !has(HOLDER_KINDS, card.holder_kind))
    return false;
  if (card.controller_class !== CONTROLLER_CLASSES[card.holder_kind])
    return false;
  if (
    !["anchor", "policy"].every(
      (m) => typeof card[m] === "string" && HEX64.test(card[m]),
    )
  )
    return false;
  if (derivation === DERIVATION_9 && card.counts_label !== "self_reported")
    return false;
  if (
    business &&
    (card.holder_business !== "declared" ||
      card.holder_kind !== "node" ||
      !tallyForm(card.outside_payment, OUTSIDE_PAYMENT_PARTS))
  )
    return false;
  if (typeof card.since !== "string" || !MONTH.test(card.since)) return false;
  if (!windowForm(card.window)) return false;
  if (
    !talliesOf(derivation).every(([name, parts]) =>
      tallyForm(card[name], parts),
    )
  )
    return false;
  if (derivation !== DERIVATION && !tallyForm(card.unpriced, OUTCOMES))
    return false;
  if (shelf(derivation)) {
    if (
      typeof card.coverage_start !== "string" ||
      !MONTH.test(card.coverage_start) ||
      card.coverage_start < card.since
    )
      return false;
  }
  const bands = card.bands;
  if (!Array.isArray(bands)) return false;
  for (let i = 0; i < bands.length; i += 1) {
    const band = bands[i];
    if (!isObj(band) || !subset(BAND_KEYS, keys(band))) return false;
    if (typeof band.currency !== "string" || !CURRENCY.test(band.currency))
      return false;
    if (band.decade !== null && !isNumber(band.decade)) return false;
    const rest: Record<string, Json> = Object.create(null);
    for (const k of keys(band)) if (!has(BAND_KEYS, k)) rest[k] = band[k];
    if (!tallyForm(rest, OUTCOMES)) return false;
    if (i > 0 && bandOrder(bands[i - 1], band) >= 0) return false;
  }
  const disputes = card.disputes;
  if (!isObj(disputes) || !sameSet(keys(disputes), SIDES)) return false;
  return SIDES.every((side) => {
    const d = disputes[side];
    if (
      !isObj(d) ||
      !subset(["by_outcome", "by_forum"], keys(d)) ||
      !subset(keys(d), ["of", "by_outcome", "by_forum"])
    )
      return false;
    if (own(d, "of") && !isNumber(d.of)) return false;
    return (
      tallyForm(d.by_outcome, outcomesOf(card.derivation)) &&
      tallyForm(d.by_forum, FORUMS)
    );
  });
}

function numbers(
  v: Json,
  out: (number | JsonNumber)[],
): (number | JsonNumber)[] {
  if (Array.isArray(v)) for (const x of v) numbers(x, out);
  else if (isObj(v)) for (const k of keys(v)) numbers(v[k], out);
  else if (isNumber(v)) out.push(v);
  return out;
}

function integral(n: number | JsonNumber, low: number): boolean {
  const v = numberOf(n);
  return Number.isInteger(v) && v >= low && v <= MAX_COUNT;
}

// SH 6: every number an integer of at most 2^53 - 1 in magnitude, and 0 or more except a band's decade.
function countsIntegral(card: Json): boolean {
  const decades: Json[] = [];
  let rest: Json = card;
  if (isObj(card) && Array.isArray(card.bands)) {
    rest = Object.create(null);
    for (const k of keys(card)) rest[k] = card[k];
    rest.bands = card.bands.map((band: Json) => {
      if (!isObj(band) || !own(band, "decade")) return band;
      decades.push(band.decade);
      const copy: Record<string, Json> = Object.create(null);
      for (const k of keys(band)) if (k !== "decade") copy[k] = band[k];
      return copy;
    });
  }
  return (
    numbers(rest, []).every((n) => integral(n, 0)) &&
    numbers(decades, []).every((n) => integral(n, -MAX_COUNT))
  );
}

// Exact sums over counts already checked integral (a sum may pass 2^53).
const big = (v: Json): bigint => BigInt(numberOf(v));
function sum(list: Json[], f: (x: Json) => Json): bigint {
  return list.reduce((s: bigint, x: Json) => s + big(f(x)), 0n);
}
function partitions(t: Json, parts: string[]): boolean {
  return own(t, "of") && sum(parts, (p) => t[p]) === big(t.of);
}

// SH 4 "Denominators" (under /3, 11.6). Run only on a card whose form and counts are PASS.
function denominator(card: Json, derivation: string): boolean {
  const v3 = shelf(derivation);
  for (const [name, parts] of talliesOf(derivation)) {
    const t = card[name];
    if (!own(t, "of")) return false;
    if (
      name === "class_missing" ||
      name === "remedied" ||
      name === "not_honoured" ||
      name === "local_times" ||
      name === "shop_preauth" ||
      name === "kind_not_stated"
    ) {
      if (big(t.count) > big(t.of)) return false;
    } else if (name === "returns") {
      // SH 15.3: three parts partition it; used_both and condition_differs are among both.
      if (
        !partitions(t, RETURN_PARTS.slice(0, 3)) ||
        big(t.used_both) + big(t.condition_differs) > big(t.both)
      )
        return false;
    } else if (name === "condition_claims") {
      if (big(t.lost) > big(t.of)) return false;
    } else if (name === "unanswered") {
      // SH 17.3: answered and withdrawn disputes are in neither part.
      if (big(t.count) + big(t.waiting) > big(t.of)) return false;
    } else if (name === "agreed_forums") {
      // SH 17.3: the classes do not partition `of`: a deal may name several.
      const named = big(t.of) - big(t.none);
      if (
        named < 0n ||
        FORUMS.some((f) => big(t[f]) > named) ||
        sum(FORUMS, (f) => t[f]) < named
      )
        return false;
    } else if (!partitions(t, parts)) return false;
  }
  const counted = big(card.in_window.counted);
  if (
    ["class_missing", "outcomes", "roles", "happened"].some(
      (n) => big(card[n].of) !== counted,
    )
  )
    return false;
  // SH 14: every deal in the window is counted, and a shop purchase carries a class, so it is not in class_missing.
  if (
    countsAll(derivation) &&
    (big(card.in_window.not_counted) !== 0n ||
      big(card.shop_preauth.of) !== counted ||
      big(card.shop_preauth.count) + big(card.class_missing.count) > counted)
  )
    return false;
  // SH 15.3: a condition claim the holder raised is one of its raised disputes.
  if (
    kinded(derivation) &&
    own(card.disputes.raised, "of") &&
    big(card.condition_claims.of) > big(card.disputes.raised.of)
  )
    return false;
  if (
    v3 &&
    (big(card.local_times.of) !== counted ||
      (derivation === DERIVATION_3 &&
        big(card.not_counted.of) !== big(card.in_window.not_counted)))
  )
    return false;
  if (
    card.bands.some(
      (band: Json) => !partitions(band, OUTCOMES) || big(band.of) < 1n,
    )
  )
    return false;
  // SH 4: on a /2 or /3 card the bands and `unpriced` together partition the outcomes.
  const priced: Json[] = card.bands.slice();
  if (derivation !== DERIVATION) {
    if (!partitions(card.unpriced, OUTCOMES)) return false;
    priced.push(card.unpriced);
  }
  if (
    ["of"]
      .concat(OUTCOMES)
      .some((o) => sum(priced, (b) => b[o]) !== big(card.outcomes[o]))
  )
    return false;
  if (v3) {
    // SH 11.4: a did_not_hold deal is in at most one of the two counts.
    const dnh = big(card.outcomes.did_not_hold);
    if (
      ["remedied", "not_honoured"].some((n) => big(card[n].of) !== dnh) ||
      big(card.remedied.count) + big(card.not_honoured.count) > dnh
    )
      return false;
  }
  // SH 16.3: a loss counted is a final one the raised disputes hold.
  if (
    finalitied(derivation) &&
    big(card.condition_claims.lost) >
      big(card.disputes.raised.by_outcome.against_final)
  )
    return false;
  // SH 17.3: agreed_forums counts the deals provided; unanswered, disputes received, none with no deal provided.
  // SH 18.3: outside_payment's two parts partition it, among the counted deals.
  if (
    own(card, "outside_payment") &&
    (!partitions(card.outside_payment, OUTSIDE_PAYMENT_PARTS) ||
      big(card.outside_payment.of) > big(card.outcomes.of))
  )
    return false;
  if (sellerTallied(derivation)) {
    const provided = big(card.roles.provided);
    const received = card.disputes.received;
    if (
      !own(received, "of") ||
      big(card.agreed_forums.of) !== provided ||
      big(card.unanswered.of) > big(received.of) ||
      (provided === 0n && big(card.unanswered.of) !== 0n)
    )
      return false;
  }
  return SIDES.every((side) => {
    const d = card.disputes[side];
    if (!own(d, "of")) return false;
    if (
      !partitions(d.by_outcome, outcomesOf(derivation)) ||
      !partitions(d.by_forum, FORUMS)
    )
      return false;
    return (
      big(d.by_outcome.of) === big(d.of) && big(d.by_forum.of) === big(d.of)
    );
  });
}

const status = (ok: boolean): PropertyStatus => (ok ? "PASS" : "FAIL");

/**
 * The six card properties of SH 6, in order, from what the caller holds:
 * `policy` {digest, window}, `asOf` {anchor, anchor_time,
 * first_checkpoint_time, and under /3 coverage_start_time}, `deals` (every
 * deal entry at the anchor), each optional (null or undefined); a property
 * that needs a missing one is NOT_CHECKED. Throws
 * {@link StandardHistoryInputError} on a malformed input, never on a malformed
 * card. `derivation` is the token the card is checked under. A card nested
 * deeper than the shared 128-level limit reads as no card. The counts are
 * recomputed over the card's own window, whatever the token; the policy's
 * window is only compared with it (`window_from_policy`). A number read
 * with its spelling (a strict JSON decode's JsonNumber) tells 2 from 2.0.
 * `settlementReports` names the settlements whose check reports were handed
 * over with the entries: without one an entry names, a business holder's /9
 * card is not recomputed (SH 18.3).
 */
export function checkCard(
  cardIn: Json,
  policy: Json,
  asOf: Json,
  deals: Json,
  derivation: string = DERIVATION,
  settlementReports: readonly string[] = [],
): CardProperties {
  // As the Python reference reads it: a list, never one string that would match a settlement as a substring.
  if (!Array.isArray(settlementReports))
    throw new StandardHistoryInputError(
      "settlement_reports is not a list of settlements",
    );
  if (
    !has(
      [
        DERIVATION,
        DERIVATION_2,
        DERIVATION_3,
        DERIVATION_4,
        DERIVATION_5,
        DERIVATION_6,
        DERIVATION_7,
        DERIVATION_8,
        DERIVATION_9,
      ],
      derivation,
    )
  )
    throw new InputError(
      `not a standard_history token: ${JSON.stringify(derivation)}`,
    );
  const parsed = !nestedTooDeep(cardIn);
  const card: Json = parsed ? cardIn : null;
  const p = {} as Record<CardProperty, PropertyStatus>;
  p.card_form = status(cardForm(card, derivation));
  p.counts_integral = status(parsed && countsIntegral(card));
  p.denominator =
    p.card_form === "PASS" && p.counts_integral === "PASS"
      ? status(denominator(card, derivation))
      : "NOT_CHECKED";
  if (policy === null || policy === undefined) {
    p.window_from_policy = "NOT_CHECKED";
  } else {
    if (!isObj(policy)) throw new InputError("the policy is not an object");
    if (!policyWindow(policy.window))
      throw new InputError(`not a policy window: ${show(policy.window)}`);
    p.window_from_policy = status(
      isObj(card) &&
        windowForm(card.window) &&
        equal(card.window, policy.window) &&
        equal(card.policy, policy.digest),
    );
  }
  if (asOf === null || asOf === undefined) {
    p.as_of = "NOT_CHECKED";
  } else {
    if (!isObj(asOf)) throw new InputError("as_of is not an object");
    time(asOf.first_checkpoint_time);
    let ok =
      isObj(card) &&
      equal(card.anchor, asOf.anchor) &&
      card.since === asOf.first_checkpoint_time.slice(0, 7);
    if (shelf(derivation)) {
      // SH 11.1, 11.7: the coverage start's month is the card's, and the anchor is at or after it.
      time(asOf.coverage_start_time);
      time(asOf.anchor_time);
      ok =
        ok &&
        equal(card.coverage_start, asOf.coverage_start_time.slice(0, 7)) &&
        asOf.coverage_start_time <= asOf.anchor_time;
    }
    p.as_of = status(ok);
  }
  const ready =
    deals !== null &&
    deals !== undefined &&
    asOf !== null &&
    asOf !== undefined &&
    (["card_form", "counts_integral", "denominator"] as const).every(
      (k) => p[k] === "PASS",
    );
  if (!ready) {
    p.counts_recompute = "NOT_CHECKED";
  } else {
    const derived = counts(
      deals,
      whole(card.window),
      time(asOf.anchor_time),
      derivation,
    );
    const business = own(card, "holder_business");
    if (!business) delete derived["outside_payment"];
    // SH 18.3: without a settlement's check report the card's outside_payment is not recomputed.
    const unreported =
      business &&
      deals.some((d: Json) =>
        d.rows.some(
          (r: Json) =>
            typeof r.settlement === "string" &&
            !settlementReports.includes(r.settlement),
        ),
      );
    p.counts_recompute = unreported
      ? "NOT_CHECKED"
      : status(keys(derived).every((k) => equal(card[k], derived[k])));
  }
  return p;
}

/** SH 6: a standard card has no FAIL, and its form, counts and denominators PASS. */
export function isStandard(p: CardProperties): boolean {
  return (
    CARD_PROPERTIES.every((k) => p[k] === "PASS" || p[k] === "NOT_CHECKED") &&
    (["card_form", "counts_integral", "denominator"] as const).every(
      (k) => p[k] === "PASS",
    )
  );
}

// ---- reading the bundle ----------------------------------------------------

/**
 * The runtime's verification gate (resolveModules, step 1), for a context the
 * runtime did not gate (a test, a host that calls the module directly).
 */
export function cardBundleVerified(v: unknown): boolean {
  const obj = (x: Json): Record<string, Json> => (isObj(x) ? x : {});
  const claim = (c: Json) => ({
    status: obj(c).status,
    findings: Array.isArray(obj(c).findings) ? (obj(c).findings as Json[]) : [],
  });
  if (!isObj(v)) return false;
  const m = claim(v.perRecordMembership);
  const results = obj(v.capsuleResults);
  const unbound = (f: Json) =>
    typeof f === "string" && f.indexOf("membership_record_unbound:") === 0;
  return (
    claim(v.graphClosure).status === "pass" &&
    claim(v.intervalCoverage).status === "pass" &&
    (m.status === "pass" ||
      (m.status === "fail" &&
        m.findings.length > 0 &&
        m.findings.every(unbound))) &&
    keys(results).every((k) => obj(results[k]).ok === true) &&
    Array.isArray(v.disclosures) &&
    v.disclosures.every(
      (d: Json) =>
        obj(d).status === "disclosure_match" || obj(d).status === "withheld",
    )
  );
}

// Whether the checkpoint covers the root record itself: the gate lets a
// record whose log position is unbound through (membership_record_unbound).
function rootCovered(context: Json): boolean {
  const m =
    isObj(context.verification) &&
    isObj(context.verification.perRecordMembership)
      ? context.verification.perRecordMembership
      : {};
  if (m.status === "pass") return true;
  return (
    (Array.isArray(m.findings) ? m.findings : []).indexOf(
      `membership_record_unbound:${context.root}`,
    ) < 0
  );
}

/** The bundle's `x-standard-history/v0` block, or undefined. */
export function standardHistoryBlock(bundle: unknown): Json {
  const ext =
    isObj(bundle) && isObj(bundle["extensions"]) ? bundle["extensions"] : {};
  return own(ext, STANDARD_HISTORY_EXTENSION)
    ? ext[STANDARD_HISTORY_EXTENSION]
    : undefined;
}

const HEX_OCTETS = /^(?:[0-9a-f]{2})+$/u;
function hexOctets(v: unknown): boolean {
  return typeof v === "string" && HEX_OCTETS.test(v);
}

interface Block {
  readonly policy: Json;
  readonly as_of: Json;
  readonly deals: Json;
  readonly card_statements: string[] | null;
}

// The block's shape: closed; each member's own form is checkCard's (and the
// anchor's time is read for the dates the page draws).
function readBlock(b: Json): Block {
  if (!isObj(b))
    throw new InputError(
      `the ${STANDARD_HISTORY_EXTENSION} block is not an object`,
    );
  for (const k of keys(b))
    if (!has(BLOCK_MEMBERS, k))
      throw new InputError(`the block carries an unknown member: ${k}`);
  if (
    own(b, "policy") &&
    (!isObj(b.policy) ||
      !sameSet(keys(b.policy), ["digest", "window"]) ||
      typeof b.policy.digest !== "string")
  )
    throw new InputError("the block's policy is not {digest, window}");
  if (own(b, "as_of")) {
    const a = b.as_of;
    const base = ["anchor", "anchor_time", "first_checkpoint_time"];
    if (
      !isObj(a) ||
      !base.every((k) => own(a, k)) ||
      keys(a).some(
        (k) => !has(base.concat(AS_OF_WITNESS, ["coverage_start_time"]), k),
      ) ||
      typeof a.anchor !== "string"
    )
      throw new InputError(
        "the block's as_of is not {anchor, anchor_time, first_checkpoint_time} with optional coverage_start_time, checkpoint and receipts",
      );
    time(a.anchor_time);
    if (own(a, "coverage_start_time")) time(a.coverage_start_time);
    if (own(a, "checkpoint") && !hexOctets(a.checkpoint))
      throw new InputError("the block's as_of.checkpoint is not lowercase hex");
    if (
      own(a, "receipts") &&
      !(
        Array.isArray(a.receipts) &&
        a.receipts.length >= 1 &&
        a.receipts.length <= 64 &&
        a.receipts.every(hexOctets)
      )
    )
      throw new InputError(
        "the block's as_of.receipts is not 1 to 64 lowercase hex strings",
      );
  }
  if (own(b, "deals") && !Array.isArray(b.deals))
    throw new InputError("the block's deals is not an array");
  // card_statements (capsule-viewer#342; SH 13.3) is never checked here and never makes the block unreadable: an entry
  // that is not a string, or a member that is not an array, stands for a card statement that fails SH 13.1.
  let statements: string[] | null = null;
  if (own(b, "card_statements"))
    statements = Array.isArray(b.card_statements)
      ? b.card_statements.map((x: Json) => (typeof x === "string" ? x : ""))
      : [""];
  return {
    policy: own(b, "policy") ? b.policy : null,
    as_of: own(b, "as_of") ? b.as_of : null,
    deals: own(b, "deals") ? b.deals : null,
    card_statements: statements,
  };
}

function rootCard(context: Json): Json {
  const r =
    context.resolvedDisclosures && context.root
      ? context.resolvedDisclosures.get(context.root)
      : undefined;
  const input = r && r.agent_input;
  if (!input || input.state !== "disclosed")
    throw new InputError(
      "the root record's agent_input, the card, is not disclosed",
    );
  return input.payload;
}

/** What the anchor-witness step needs from the block. */
export interface WitnessIn {
  readonly anchor: string;
  readonly checkpoint: string | null;
  readonly receipts: readonly string[] | null;
}

export interface Held {
  readonly policy: boolean;
  readonly as_of: boolean;
  readonly deals: boolean;
}

interface Base {
  /** The holder's own copy: the block carries the deal entries. */
  readonly own: boolean;
  readonly properties: CardProperties;
}

/** The model before the signature, witness and registration steps. */
export type CardReading =
  | (Base & { readonly state: "unverified" | "unreadable" | "unknown_version" })
  | (Base & {
      readonly state: "refused";
      readonly held: Held;
      readonly witnessIn: WitnessIn | null;
      readonly registerIn: readonly string[] | null;
      readonly skipped: readonly CardProperty[];
      readonly fails: readonly CardProperty[];
    })
  | (Base & {
      readonly state: "card";
      readonly held: Held;
      readonly witnessIn: WitnessIn | null;
      readonly registerIn: readonly string[] | null;
      readonly skipped: readonly CardProperty[];
      /** Whether the checkpoint covers the root record itself. */
      readonly covered: boolean;
      /** The card as its holder signed it (SH 4): every member checked by card_form. */
      readonly card: Json;
      /** Under /3 to /5: the entries add up to the card (SH 11.7); counts_recompute is then NOT_CHECKED. */
      readonly entriesMatch: boolean;
      /** The block's as_of, when held (the anchor's and coverage start's times). */
      readonly asOf: Json;
      /** The block's deal entries (the holder's own copy), checked by the card's check when it ran. */
      readonly deals: readonly Json[] | null;
    });

function noneChecked(): CardProperties {
  const none = {} as CardProperties;
  for (const p of CARD_PROPERTIES) none[p] = "NOT_CHECKED";
  return none;
}

/** Whether the root record discloses a standard_history card of a version this page does not know. */
function unknownVersion(ctx: Json): boolean {
  let card: Json;
  try {
    card = rootCard(ctx);
  } catch (err) {
    if (!(err instanceof StandardHistoryInputError)) throw err;
    return false;
  }
  const d = isObj(card) ? card["derivation"] : undefined;
  return (
    typeof d === "string" &&
    /^standard_history\/[1-9][0-9]*$/u.test(d) &&
    d !== DERIVATION &&
    !shelf(d) &&
    d !== DERIVATION_2
  );
}

/**
 * The card a verified context carries, read with the Python module's rules
 * (`buildModelSync`): `unverified` (the context fails the verification gate),
 * `unreadable` (a malformed block or an undisclosed card), `refused` (the
 * card's SH check fails) or `card`.
 */
export function readStandardHistory(
  context: VerifiedBundleContext | Json,
): CardReading {
  const ctx: Json = context;
  const bundle = isObj(ctx) ? ctx.bundle : undefined;
  const b = standardHistoryBlock(bundle);
  const ownCopy = isObj(b) && own(b, "deals");
  if (!cardBundleVerified(ctx && ctx.verification))
    return { state: "unverified", own: ownCopy, properties: noneChecked() };
  // A version this page does not know is not a failed card: it is not read at all (SH §16, §17).
  if (unknownVersion(ctx))
    return {
      state: "unknown_version",
      own: ownCopy,
      properties: noneChecked(),
    };
  let inputs: Block;
  let card: Json;
  let properties: CardProperties;
  let derivation: string;
  let entriesMatch = false;
  try {
    inputs = readBlock(b);
    card = rootCard(ctx);
    // The token is the card's own; any other reads under /1, where its form fails.
    derivation =
      isObj(card) && shelf(card["derivation"])
        ? card["derivation"]
        : DERIVATION;
    properties = checkCard(
      card,
      inputs.policy,
      inputs.as_of,
      inputs.deals,
      derivation,
    );
    // Under /3 the formal counts_recompute needs the whole-shelf handover (SH 11.7), which this page does not have:
    // the entries only add up to the card or not (entriesMatch), and a match leaves the property NOT_CHECKED. A
    // mismatch of the holder's own copy with its own card stays FAIL.
    if (shelf(derivation)) {
      entriesMatch = properties.counts_recompute === "PASS";
      if (entriesMatch) properties.counts_recompute = "NOT_CHECKED";
    }
  } catch (err) {
    if (!(err instanceof StandardHistoryInputError)) throw err;
    return { state: "unreadable", own: ownCopy, properties: noneChecked() };
  }
  const held: Held = {
    policy: inputs.policy !== null,
    as_of: inputs.as_of !== null,
    deals: inputs.deals !== null,
  };
  const asOf = inputs.as_of;
  const witnessIn: WitnessIn | null =
    asOf && (own(asOf, "receipts") || own(asOf, "checkpoint"))
      ? {
          anchor: asOf.anchor,
          checkpoint: own(asOf, "checkpoint") ? asOf.checkpoint : null,
          receipts: own(asOf, "receipts") ? asOf.receipts : null,
        }
      : null;
  const registerIn =
    inputs.card_statements && inputs.card_statements.length
      ? inputs.card_statements
      : null;
  // NOT_CHECKED because an earlier check failed, not because an input is missing.
  const first = (["card_form", "counts_integral"] as const).every(
    (k) => properties[k] === "PASS",
  );
  const skipped: CardProperty[] = [];
  if (!first) skipped.push("denominator");
  if (held.as_of && held.deals && !(first && properties.denominator === "PASS"))
    skipped.push("counts_recompute");
  if (!isStandard(properties))
    return {
      state: "refused",
      own: ownCopy,
      properties,
      held,
      witnessIn,
      registerIn,
      skipped,
      fails: CARD_PROPERTIES.filter((p) => properties[p] === "FAIL"),
    };
  return {
    state: "card",
    own: ownCopy,
    properties,
    held,
    skipped,
    witnessIn,
    registerIn,
    covered: rootCovered(ctx),
    card,
    entriesMatch,
    asOf,
    deals: inputs.deals,
  };
}
