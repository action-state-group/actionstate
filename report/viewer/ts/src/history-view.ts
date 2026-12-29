// SPDX-License-Identifier: Apache-2.0
/**
 * The History view (docs/design/history-view.md, capsule-viewer#247): one
 * History page for Muse's private History, the mesh-llm console's saved
 * History page and the Goose History card, on the actionstate-muse#203
 * anatomy.
 *
 * The view draws; it never fetches and never verifies. Its caller passes a
 * `history-view/v0` object built from what the caller itself checked, and
 * the view decides the layout, the words and which slots may fill. Unknown
 * members are refused, so a caller cannot pass words or a "filled" flag.
 *
 * The page is built once as an element tree and written two ways: as HTML
 * text (`historyViewHtml`, for static pages) and as DOM (`renderHistoryView`,
 * for scripted pages), so both are the same page. Caller text is only ever
 * text: it never goes in an attribute and is never parsed as HTML.
 */
import PACK from "./wording/history-view.en.json" with { type: "json" };
// The blocks every page draws, in order (capsule-viewer#1282): the deal receipt reads the same file.
import SKELETON from "./page-skeleton.json" with { type: "json" };
// The rung and section words are the record pages' own, so History says them as every page does (#693).
import RECORD_PACK from "./wording/contract-report-generic.en.json" with { type: "json" };
import {
  reportedTechnicalDetails,
  TECHNICAL_DETAILS_CSS,
} from "./technical-details-tree.js";
import {
  expandMarked,
  hasMarks,
  markedDerived,
  markedList,
  markedWord,
  stripMarks,
} from "./history-marks.js";
import { DEALING_WORDING } from "./dealing-wording.js";
import { STATUS_LINE_CLASSES } from "./core-strip.js";
import {
  amountText as amountTextOf,
  bandFloorText,
  grouped,
} from "./amount-format.generated.js";

/**
 * An amount in words (#844): the one exact form, "1,500 sat" (a whole sat in sat, else msat; any other asset as its
 * decimal and code). The formatter itself is generated from go/receipt/amount-format.js, one source with the receipt's; this
 * entry keeps the object signature the package has always exported (`@action-state-group/capsule-viewer/history-view`).
 */
export function amountText(a: {
  readonly value: string;
  readonly code: string;
  readonly scale: number;
}): string {
  return amountTextOf(a.value, a.code, a.scale);
}
import { dealResult, type DealResultOf } from "./history-deal-result.js";
import { HISTORY_TOKENS_CSS } from "./history-view-tokens.generated.js";
import { ballShapes, sealShapes } from "./seal-shapes.js";
import type { TrustGlyphState } from "./trust-glyph.js";
import {
  checkCard,
  dealCounted,
  dealLeftOutBy,
  StandardHistoryInputError,
} from "./standard-history-card.js";

export const HISTORY_VIEW = "history-view/v0";

export type CheckStatus = "pass" | "fail" | "not_run";
export type SlotState = "passed" | "failed" | "none" | "not_checked";

export interface HistorySlot {
  readonly state: SlotState;
  readonly by?: string;
  readonly at?: string;
  readonly through?: { readonly k: number; readonly n: number };
  /**
   * Only a row's `witness` slot, and only a `passed` one that names its `by`:
   * `true` when the reader's directory marks that witness's key as the
   * directory's own (#638). The page never decides "ours" from the name; absent
   * means no mark, and the page says the witness as the node named it.
   */
  readonly own?: true;
  /**
   * Only with `own`: the domain the host's directory gives that witness (the host of its entry's endpoint). The page
   * says it beside "a witness your directory lists as its own" as plain text; absent, it says none (#782).
   */
  readonly own_witness_domain?: string;
  /**
   * Only with `own`: the name the reader's own directory gives that witness, never one the node gave (#2555). Said
   * beside the own phrase when there is no domain; absent, the phrase stands alone.
   */
  readonly own_witness_name?: string;
}

export interface DealRow {
  /** A plain `.html` file name: the deal's receipt page beside this one; drawn on the owner's page only (#685). */
  readonly receipt?: string;
  readonly kind: "deal";
  readonly asked: string;
  readonly outcome: string;
  /**
   * What the deal moved, as the raw amount the card path's `deals[].amount` carries (#841). The view says it with
   * `amountText`; a host never formats it: a row's `money` string is refused (#925).
   */
  readonly amount?: {
    readonly value: string;
    readonly assetCode: string;
    readonly assetScale: number;
  };
  /**
   * Only beside `amount`: the amount is a value band's floor, drawn "{amount} or more". Absent means the amount is
   * exact. Never `false`.
   */
  readonly amount_is_floor?: true;
  readonly opened_at: string;
  readonly last_at: string;
  readonly record: string;
  /** "Both sides signed" (#657): absent means the page did not check it. */
  readonly both_sides_signed?: HistorySlot;
  readonly witness: HistorySlot;
  readonly second_signature: HistorySlot;
  /** The operator made this deal before this run (#681); the owner's own page only. */
  readonly sample?: boolean;
  /** The deal's state from this holder's side only (#681); the owner's own page only. */
  readonly result?: DealResult;
}

export interface HistorySharing {
  /** Each of the first five is absent when the node does not state it (a Goose
   * node's advertised policy carries none of them). */
  readonly standard_history?: boolean | "signed_requesters";
  readonly history_segments?: "off" | "counterparties" | "peers";
  readonly record_at_completion?: "counterparty" | "off";
  /** `when_asked`: the node answers the node it judged when asked; it does not send the verdict (#1391). */
  readonly adjudications?: "deliver_to_subjects" | "when_asked" | "off";
  readonly exchange_corroboration?: boolean | "signed_requesters";
  /** What a Goose node's advertised policy states: its half of an exchange goes
   * to that exchange's counterparty only. Absent when not stated; no line then. */
  readonly share_deal_half?: "counterparty";
  /** What the policy says it gives any stranger (short tokens such as
   * `history_card/1`). Absent when not stated; no line then. */
  readonly stranger_safe?: readonly string[];
  /** A rule of the node may refuse what `stranger_safe` lists (#1391). Only beside a non-empty list; never `false`. */
  readonly stranger_may_be_refused?: true;
  /** Absent when the node does not state it (an advertised policy lacks it). */
  readonly adjudicate_differing_twins?: boolean;
  /** Absent when the node does not state it (an advertised policy lacks it). */
  readonly witnesses?: readonly string[];
  /**
   * Places (0-based) in `witnesses` whose key the reader's directory marks as
   * the directory's own (#638). Only with `witnesses`; each place once, within
   * the list. Absent means no mark.
   */
  readonly own_witnesses?: readonly number[];
  /** What the reader's directory says of each own witness (#2555): one entry per place in `own_witnesses` at most. */
  readonly own_witness_details?: readonly HistoryOwnWitness[];
  /** Only with `own_witnesses`: one domain for all of them (#782). A witness's own entry wins over it. */
  readonly own_witness_domain?: string;
}

/** One own witness of the settings list (its place is also in `own_witnesses`), with what the reader's own directory says of it (#2555). */
export interface HistoryOwnWitness {
  /** Its place (0-based) in `witnesses`. */
  readonly place: number;
  readonly own_witness_domain?: string;
  /** The reader's directory's name for it, never the node's. */
  readonly own_witness_name?: string;
}

/**
 * A node's checkpoint chain (#657): the log the node's own signatures and the
 * witness's time stamps seal. It is one row in "How you can trust this
 * history", never a list of rows. What its signatures, links and growth
 * prove is the page's `checks`; this is only what the node reports about it.
 */
export interface HistoryChain {
  /** Entries the log held at the last checkpoint. */
  readonly entries: number;
  /** When the last checkpoint was cut. */
  readonly last_sealed_at: string;
  /** The last checkpoint's id, shown in the page's records. */
  readonly anchor: string;
  /** The witness that time-stamped the last checkpoint, and the directory's key mark (#638). */
  readonly witness: HistorySlot;
}

export interface HistoryViewInput {
  readonly view: typeof HISTORY_VIEW;
  /** Every History page holds deals; a mesh exchange is a deal (#657). */
  readonly kind: "deal";
  readonly surface: "neutral" | "product";
  readonly reader: "owner" | "recipient";
  readonly holder: {
    readonly node?: string;
    readonly name?: string;
  };
  readonly audience:
    | { readonly kind: "private" }
    | { readonly kind: "shared"; readonly for: string }
    | { readonly kind: "anyone" };
  readonly built_at: string;
  readonly checked: { readonly where: "page" | "builder"; readonly by: string };
  readonly outcome?:
    | { readonly kind: "answered" }
    | { readonly kind: "refused"; readonly reason: string }
    | { readonly kind: "unreadable" };
  readonly picked?: boolean;
  /** What the file covers, as its producer states it; `holder_selected` is the one value (#1350). */
  readonly coverage?: "holder_selected";
  /** The tool that made the file, as it states it (#1350). */
  readonly producer?: string;
  readonly rows: readonly DealRow[];
  /** A node page names its checkpoint chain here; a person's own store has none. */
  readonly chain?: HistoryChain;
  /**
   * Node pages: `false` says the node did not show this reader its exchanges (a public summary), so the page says
   * "No deals shown", not "No deals yet". Default `true`; `false` beside rows is refused.
   */
  readonly rows_shared?: boolean;
  readonly checks: readonly {
    readonly id: string;
    readonly status: CheckStatus;
  }[];
  readonly periods?: readonly {
    readonly from: string;
    readonly to: string;
    /** A count, or `withheld: true` where the node withholds a small count. */
    readonly cells: readonly {
      readonly what: string;
      readonly value?: string;
      readonly withheld?: true;
    }[];
  }[];
  readonly sharing?: HistorySharing;
  readonly signer_directory?: string;
  readonly period?: { readonly from: string; readonly to: string };
}

/** The card page's input (#384, design note section 11): a deal page drawn from its signed card bundle. */
export type HistoryCardInput = HistoryCardInputBase &
  (
    | {
        /** `owner` draws Your History from the holder's own copy, always named. */
        readonly reader: "owner";
        readonly holder: { readonly name: string };
      }
    | {
        /**
         * `recipient` draws a card someone was sent. The sealed card names no one: a name is the reader's own record's
         * (`holder.name`); without one the page says "History card" and the key that signed it (#707).
         * `holder.listed_name` is the name the holder's own listing gives (#923): it heads the card, said to be the
         * listing's and not checked, only where `holder.name` is absent and the card's signature check did not fail. The
         * caller passes it only when the card's signer is the key the listing names.
         * `holder.listed_key` is that key in full (64 lowercase hex), as the caller read it from the listing when it
         * received the card, never from the card; the viewer fetches and verifies no listing (#1090). Given both, where
         * the signature check passed and the key equals the card's signing key, the key line also names the listing;
         * otherwise (`listed_name` alone included) the key line is the unnamed card's.
         */
        readonly reader: "recipient";
        readonly holder?: {
          readonly name?: string;
          readonly listed_name?: string;
          readonly listed_key?: string;
        };
      }
  );

interface HistoryCardInputBase {
  readonly view: typeof HISTORY_VIEW;
  readonly kind: "deal";
  readonly surface: "neutral" | "product";
  /** `private` with `owner`, `shared` with `recipient`. */
  readonly audience: { readonly kind: "private" | "shared" };
  readonly built_at: string;
  readonly checked: { readonly where: "builder"; readonly by: string };
  readonly rows: readonly [];
  readonly checks: readonly [];
  readonly machine: {
    /** A plain `.json` file name: the download's name and the verify line's argument. */
    readonly file: string;
    /** The card bundle's canonical JSON (RFC 8785); its SHA-256 must be `verify.bundle_digest`. */
    readonly text: string;
    readonly verify: {
      readonly verdict: "VALID" | "INVALID";
      readonly bundle_digest: string;
      readonly checks: Readonly<
        Partial<
          Record<
            | "producer_signatures"
            | "interval_coverage"
            | "graph_closure"
            | "per_record_membership"
            | "checkpoint"
            | "witnesses",
            "pass" | "fail" | "withheld"
          >
        >
      >;
      /** Required exactly when `checks.witnesses` is `pass`. */
      readonly witness?: { readonly by: string; readonly at: string };
    };
  };
  /** Owner only: per deal entry id, what the holder's own book adds. */
  readonly deals?: Readonly<
    Record<
      string,
      {
        readonly item?: string;
        readonly amount?: {
          readonly value: string;
          readonly assetCode: string;
          readonly assetScale: number;
        };
        readonly recorded?: HistorySlot;
        readonly time_stamped?: HistorySlot;
        readonly countersigned?: HistorySlot;
        /** A plain `.html` file name: that deal's receipt page beside this one. */
        readonly receipt?: string;
        /**
         * The holder's settle record for this deal, by its capsule id and the SHA-256 of that record (lower-case
         * hex): with every term agreed and met, the Done seal rests on it (#677).
         */
        readonly settle?: { readonly record: string; readonly digest: string };
      }
    >
  >;
  /** How many of the card's deals are sample history. */
  readonly sample?: number;
  /**
   * How the sample deals split by outcome (`held`, `did_not_hold`, `undecided`; they add up to `sample`). With it the
   * page counts the real deals alone (#556 V9); without it a card that holds sample deals shows no outcome split.
   */
  readonly sample_outcomes?: {
    readonly held: number;
    readonly did_not_hold: number;
    readonly undecided: number;
  };
}

/** An overlay pack: a product caller's words for keys of the view's own pack. */
export interface HistoryViewOverlay {
  readonly id: string;
  readonly entries: Readonly<Record<string, string>>;
}

/** The view's check ids (design note §3). Words for each are `check.<id>`. */
export const HISTORY_CHECK_IDS = [
  "readable",
  "refusal",
  "artifact_digest",
  "card_digest",
  "checkpoint_signatures",
  "checkpoint_chain",
  "consistency",
  "anchor",
  "period_counts",
  "envelope_signature",
  "key_is_node",
  "reply_bound",
  "both_sides_signed",
  "witness",
  "second_signature",
  "deal_report",
] as const;

/** Checks whose failure is drawn in its chip or row slot, never as the page's verdict. */
const SLOT_CHECKS: ReadonlySet<string> = new Set([
  "both_sides_signed",
  "witness",
  "second_signature",
]);

const BASE: Readonly<Record<string, string>> = PACK.entries;

/**
 * A word of the record pages' pack: a rung's name, what it proves, its command, a section heading.
 * History's own pack wins where it has the key: a History page holds no record bytes, so its rung 3
 * names no algorithm (actionstate#3029).
 */
const recordWord = (key: string): string => {
  const text =
    BASE[key] ?? (RECORD_PACK.entries as Readonly<Record<string, string>>)[key];
  if (text === undefined) throw new Error(`history-view: no words for ${key}`);
  return text;
};

/** A rung's command and note from the core's own pack: it has one only for row 3 (#532, #1218). */
const recordCheck = (n: number): { command?: string; note?: string } => {
  const entries = RECORD_PACK.entries as Readonly<Record<string, string>>;
  const command = entries[`record.rung.${n}.check`];
  if (command === undefined) return {};
  const note =
    BASE[`record.rung.${n}.check.note`] ??
    entries[`record.rung.${n}.check.note`];
  return { command, ...(note === undefined ? {} : { note }) };
};

/**
 * The rung a History check is about (#693): the records' own signature, both sides' signatures (the other side's rung,
 * never the producer envelope, which is one side's, #1421), the witness, the second signature.
 */
const RUNG_OF_CHECK: Readonly<Record<string, number>> = {
  signature: 3,
  signed: 9,
  both_sides_signed: 9,
  witnessed: 7,
  witness: 7,
  countersigned: 11,
  second_signature: 11,
};

/** A check row's way to its rung: a link to the rung's body, which opens every disclosure around it. */
const rungLink = (
  key: string,
  n: number,
  word: (key: string) => string = recordWord,
): HistoryElement =>
  el(
    "a",
    {
      class: "cvh-rung-link cvh-link",
      href: `#cvh-rung-${key}-${n}`,
      "data-opens-rung": String(n),
    },
    word(`record.rung.${n}.title`),
  );

/** A History card's own words for the record pages' rows it shows (#2685, #2688); other pages keep the record words. */
const cardRecordWord = (key: string): string =>
  BASE[`card.${key}`] ?? recordWord(key);
const cardRecordCheck = (n: number): { command?: string; note?: string } => {
  const check = recordCheck(n);
  const note = BASE[`card.record.rung.${n}.check.note`];
  return note === undefined ? check : { ...check, note };
};
/** A History card has no verdict, so its rows leave out the judgment rung. */
const JUDGMENT_RUNG = 10;

/** A string fit for an id: two Histories in one document never share one. */
const idKey = (text: string): string => text.replace(/[^A-Za-z0-9_-]/gu, "_");

/** The view's wording pack, as shipped (neutral words only). */
export const HISTORY_VIEW_WORDING = PACK;

/** A refused input: every reason the view found. */
export class HistoryViewRefused extends Error {
  readonly reasons: readonly string[];
  constructor(reasons: readonly string[]) {
    super(`history-view refused: ${reasons.join("; ")}`);
    this.name = "HistoryViewRefused";
    this.reasons = reasons;
  }
}

// --- the element tree ------------------------------------------------------

/** One element of the page. Attribute values are the view's own tokens. */
export interface HistoryElement {
  readonly tag: string;
  readonly attrs: readonly (readonly [string, string])[];
  readonly children: readonly (HistoryElement | string)[];
}

/** An attribute name: the view's own, never caller text. */
const ATTR_NAME = /^[a-zA-Z][a-zA-Z0-9-]*$/u;
/**
 * An attribute value may hold caller-derived text (a file name, a time, a
 * percent-encoded download) only without the characters whose attribute
 * serialization differs between engines; `&` is written as `&amp;`.
 */
const ATTR_VALUE = /^[^<>"\u00a0]*$/u;

function el(
  tag: string,
  attrs: Readonly<Record<string, string>> | null,
  ...children: readonly (HistoryElement | string | null | false)[]
): HistoryElement {
  // An attribute holds the words a marked string says, never its marks.
  const pairs = Object.entries(attrs ?? {}).map(
    ([name, value]): [string, string] => [
      name,
      hasMarks(value) ? stripMarks(value) : value,
    ],
  );
  for (const [name, value] of pairs)
    if (!ATTR_NAME.test(name) || !ATTR_VALUE.test(value))
      throw new Error(
        `history-view: attribute ${name}=${value} is not a view token`,
      );
  return {
    tag,
    attrs: pairs,
    children: children
      .filter((c): c is HistoryElement | string => c !== null && c !== false)
      .flatMap((c) =>
        typeof c === "string" && hasMarks(c) ? expandMarked(c) : [c],
      ),
  };
}

/**
 * One block of the shared page skeleton (page-skeleton.json, #1282): a wrapper
 * that takes the marker the description names and adds no box of its own (the
 * stylesheet gives it `display: contents`). A block the description does not
 * list is an error, not a new block.
 */
function block(
  id: string,
  ...children: readonly (HistoryElement | string | null | false)[]
): HistoryElement {
  if (!SKELETON.blocks.some((b) => b.id === id))
    throw new Error(`history-view: the page skeleton has no block ${id}`);
  return el("div", { [SKELETON.attribute]: id }, ...children);
}

/**
 * One round stamp (#481): a disc that carries the stamp's name and a mark, and
 * the line that says what its check found beneath it. The disc fills only for
 * a passed check (`filled`); a check that covers some of the deal's steps is a
 * ring (`partial`) and never fills; absent or unchecked is a dashed outline.
 * The mark is a glyph the stylesheet draws, so no state rests on colour alone.
 */
function roundStamp(
  name: string,
  state: string,
  shape: "filled" | "partial" | "failed" | "open" | "reported",
  line: readonly (HistoryElement | string)[],
  reportedWords?: string,
): HistoryElement {
  return el(
    "li",
    {
      class: "cvh-stamp",
      "data-filled": shape === "filled" ? "yes" : "no",
      "data-state": state,
      "data-shape": shape,
    },
    el(
      "span",
      { class: "cvh-stamp-disc" },
      el("span", { class: "cvh-stamp-mark", "aria-hidden": "true" }),
      el("span", { class: "cvh-stamp-name" }, name),
      // The ring's meaning for a reader who cannot see it.
      (shape === "reported" || shape === "partial") &&
        reportedWords !== undefined
        ? el("span", { class: "cvh-sr" }, reportedWords)
        : null,
    ),
    // A stamp this page did not check keeps its dashed ring but says so only to a screen reader: the page says what
    // "not checked here" means once, beside its Checks legend, instead of under every stamp (#601).
    state === "not_checked"
      ? el(
          "span",
          { class: "cvh-stamp-line" },
          el("span", { class: "cvh-sr" }, ...line),
        )
      : // The found sentence is set under all three marks at full width, so it says which mark it belongs to (Sherlock2, #713 step 8b).
        el("span", { class: "cvh-stamp-line" }, name, ": ", ...line),
  );
}

/** Whether a tree holds a row stamp this page did not check, whose words `roundStamp` keeps for screen readers only. */
function hasUncheckedStamp(
  node: HistoryElement | string | null | undefined,
): boolean {
  if (node === null || node === undefined || typeof node === "string")
    return false;
  const attr = (name: string): string | undefined =>
    node.attrs.find(([n]) => n === name)?.[1];
  if (attr("class") === "cvh-stamp" && attr("data-state") === "not_checked")
    return true;
  return node.children.some(hasUncheckedStamp);
}

function escapeText(text: string): string {
  return text.replace(/[&<> ]/gu, (c) =>
    c === "&" ? "&amp;" : c === "<" ? "&lt;" : c === ">" ? "&gt;" : "&nbsp;",
  );
}

/** The tree as HTML, by the HTML fragment serialization rules. */
export function serializeHistoryElement(node: HistoryElement | string): string {
  if (typeof node === "string") return escapeText(node);
  const attrs = node.attrs
    .map(
      ([n, v]) =>
        ` ${n}="${v.replace(/[&"<>]/gu, (c) => (c === "&" ? "&amp;" : c === '"' ? "&quot;" : c === "<" ? "&lt;" : "&gt;"))}"`,
    )
    .join("");
  return `<${node.tag}${attrs}>${node.children.map(serializeHistoryElement).join("")}</${node.tag}>`;
}

const SVG_TAGS: ReadonlySet<string> = new Set([
  "svg",
  "path",
  "circle",
  "ellipse",
]);

/** The tree as DOM, text set as text nodes only. */
export function historyElementToDom(
  node: HistoryElement | string,
  doc: Document,
): Node {
  if (typeof node === "string") return doc.createTextNode(node);
  const out = SVG_TAGS.has(node.tag)
    ? doc.createElementNS("http://www.w3.org/2000/svg", node.tag)
    : doc.createElement(node.tag);
  for (const [n, v] of node.attrs) out.setAttribute(n, v);
  for (const child of node.children)
    out.appendChild(historyElementToDom(child, doc));
  if (node.tag === "li") wireTile(out, node);
  return out;
}

/**
 * A Backed-by tile of a scripted owner page opens its line in place (#918): the whole tile (ring, name and state) toggles the
 * button's `aria-expanded` and the `hidden` of the line the button controls. It is wired here, where every caller's tree becomes
 * DOM, so a page drawn with `buildHistoryView` and this function opens its tiles as `renderHistoryView` does.
 */
function wireTile(li: Element, node: HistoryElement): void {
  const button = node.children.find(
    (c): c is HistoryElement =>
      typeof c !== "string" &&
      c.tag === "button" &&
      c.attrs.some(([n]) => n === "data-tile-button"),
  );
  if (button === undefined) return;
  const id = button.attrs.find(([n]) => n === "aria-controls")?.[1];
  if (id === undefined) return;
  li.addEventListener("click", () => {
    const control = li.querySelector("button[data-tile-button]");
    // Looked up inside this History's own root, never the document: two Histories (or a shadow tree) never reach each other's lines.
    const line = li
      .closest(".cv-history")
      ?.querySelector<HTMLElement>(`[id="${id}"]`);
    if (control === null || line === null || line === undefined) return;
    const open = control.getAttribute("aria-expanded") !== "true";
    control.setAttribute("aria-expanded", open ? "true" : "false");
    line.hidden = !open;
  });
}

// --- reading the input -----------------------------------------------------

type Json = unknown;

class Reader {
  readonly reasons: string[] = [];
  refuse(path: string, why: string): void {
    this.reasons.push(`${path}: ${why}`);
  }
  object(
    v: Json,
    path: string,
    allowed: readonly string[],
    required: readonly string[],
  ): Record<string, Json> | null {
    if (typeof v !== "object" || v === null || Array.isArray(v)) {
      this.refuse(path, "is not an object");
      return null;
    }
    const o = v as Record<string, Json>;
    for (const k of Object.keys(o))
      if (!allowed.includes(k))
        this.refuse(`${path}.${k}`, "is not a member of history-view/v0");
    for (const k of required)
      if (!(k in o)) this.refuse(`${path}.${k}`, "is missing");
    return o;
  }
  string(v: Json, path: string, max = 2000): string | undefined {
    if (typeof v !== "string" || v.length === 0 || v.length > max) {
      this.refuse(path, `is not a string of 1 to ${max} characters`);
      return undefined;
    }
    return v;
  }
  oneOf<T extends string>(
    v: Json,
    path: string,
    values: readonly T[],
  ): T | undefined {
    if (typeof v !== "string" || !(values as readonly string[]).includes(v)) {
      this.refuse(path, `is not one of ${values.join(", ")}`);
      return undefined;
    }
    return v as T;
  }
  bool(v: Json, path: string): boolean | undefined {
    if (typeof v !== "boolean") {
      this.refuse(path, "is not true or false");
      return undefined;
    }
    return v;
  }
  count(v: Json, path: string): number | undefined {
    if (typeof v !== "number" || !Number.isSafeInteger(v) || v < 0) {
      this.refuse(path, "is not a whole number of 0 or more");
      return undefined;
    }
    return v;
  }
  time(v: Json, path: string, ref?: string): Instant | undefined {
    const s = this.string(v, path, 64);
    if (s === undefined) return undefined;
    const t = parseInstant(s);
    if (t === undefined) this.refuse(path, "is not an RFC 3339 time");
    return t === undefined
      ? t
      : { ...t, at: ref ?? `input:${pointerOf(path)}` };
  }
  date(v: Json, path: string, ref?: string): Instant | undefined {
    const s = this.string(v, path, 64);
    if (s === undefined) return undefined;
    const t = /^\d{4}-\d{2}-\d{2}$/u.test(s)
      ? parseInstant(`${s}T00:00:00Z`)
      : parseInstant(s);
    if (t === undefined)
      this.refuse(path, "is not a date (YYYY-MM-DD) or an RFC 3339 time");
    return t === undefined
      ? t
      : { ...t, at: ref ?? `input:${pointerOf(path)}` };
  }
}

interface Instant {
  readonly ms: number;
  /** Where it was read from, a source reference (`input:/pointer` or `card:/pointer`): what its drawn text carries. */
  readonly at?: string;
}

/** `input.rows[2].opened` as the JSON pointer `/rows/2/opened`. */
function pointerOf(path: string): string {
  return (
    "/" +
    path
      .replace(/^input\.?/u, "")
      .replace(/\[(\d+)\]/gu, ".$1")
      .split(".")
      .filter((x) => x !== "")
      .join("/")
  );
}

function parseInstant(s: string): Instant | undefined {
  const m =
    /^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d{1,9}))?([Zz]|[+-]\d{2}:\d{2})$/u.exec(
      s,
    );
  if (!m) return undefined;
  const [, y, mo, d, h, mi, se, , zone = "Z"] = m;
  const month = Number(mo);
  const day = Number(d);
  if (
    month < 1 ||
    month > 12 ||
    day < 1 ||
    day > 31 ||
    Number(h) > 23 ||
    Number(mi) > 59 ||
    Number(se) > 59
  )
    return undefined;
  let ms = Date.UTC(
    Number(y),
    month - 1,
    day,
    Number(h),
    Number(mi),
    Number(se),
  );
  if (new Date(ms).getUTCDate() !== day) return undefined;
  if (zone !== "Z" && zone !== "z") {
    const sign = zone.startsWith("-") ? -1 : 1;
    ms -=
      sign *
      (Number(zone.slice(1, 3)) * 60 + Number(zone.slice(4, 6))) *
      60_000;
  }
  return { ms };
}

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

/** A time's text, marked with the input pointer it was read from and how it is written. */
const timeText = (t: Instant, how: string, text: string): string =>
  t.at === undefined ? text : markedDerived(how, [t.at], text);
function dateOf(t: Instant): string {
  const d = new Date(t.ms);
  return timeText(
    t,
    "date",
    `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`,
  );
}
function minuteOf(t: Instant): string {
  const d = new Date(t.ms);
  const date = `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`;
  return timeText(
    t,
    "minute",
    `${date}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`,
  );
}
function shortMinuteOf(t: Instant): string {
  const d = new Date(t.ms);
  return timeText(
    t,
    "shortminute",
    `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`,
  );
}
const PLACEHOLDER = /\{([a-z_]+)\}/gu;

/** A value the view draws as the input holds it, marked with its input pointer. */
const inputText = (ptr: string, text: string): string =>
  markedDerived("text", [`input:${ptr}`], text);
/** A value the view works out from input values, marked with them. */
const inputDerived = (
  how: string,
  ptrs: readonly string[],
  text: string,
): string =>
  markedDerived(
    how,
    ptrs.map((p) => `input:${p}`),
    text,
  );

/** A word of the dealing pack (shared with the receipt), marked as its key. */
function dealing(
  key: string,
  values: Readonly<Record<string, string>> = {},
): string {
  const t = Object.hasOwn(DEALING_WORDING.entries, key)
    ? DEALING_WORDING.entries[key]
    : undefined;
  if (t === undefined) throw new Error(`history-view: no words for ${key}`);
  return markedWord(key, t, values, PLACEHOLDER);
}

/** The nodes of a marked word whose placeholder `ph` was drawn as a stand-in, with `node` put where the stand-in stood. */
function withNode(
  marked: string,
  stand: string,
  node: HistoryElement,
): (HistoryElement | string)[] {
  const put = (c: HistoryElement | string): HistoryElement | string =>
    typeof c === "string"
      ? c === stand
        ? node
        : c
      : { ...c, children: c.children.map(put) };
  return expandMarked(marked).map(put);
}
function placeholders(text: string): string[] {
  return [...text.matchAll(PLACEHOLDER)].map((m) => m[1] ?? "").sort();
}

function readOverlay(r: Reader, v: Json): Record<string, string> {
  const o = r.object(v, "overlay", ["id", "entries"], ["id", "entries"]);
  if (!o) return {};
  r.string(o["id"], "overlay.id", 200);
  const e = r.object(o["entries"], "overlay.entries", Object.keys(BASE), []);
  const out: Record<string, string> = {};
  if (!e) return out;
  for (const [k, text] of Object.entries(e)) {
    const base = Object.hasOwn(BASE, k) ? BASE[k] : undefined;
    const s = r.string(text, `overlay.entries.${k}`);
    // The pack's own id is a fact about the page, never an overlay's words.
    if (base === undefined || s === undefined) continue;
    if (k === "technical.about.words.value") continue;
    // Nor the trust statement and what it says of a witness: core-owned (#1299).
    if (
      k.startsWith("trust.statement.") ||
      k.startsWith("trust.glyph.") ||
      k.startsWith("trust.checked_witness") ||
      k.startsWith("trust.reported_witness")
    )
      continue;
    if (placeholders(base).join(",") !== placeholders(s).join(","))
      r.refuse(
        `overlay.entries.${k}`,
        `must use the placeholders ${JSON.stringify(placeholders(base))}`,
      );
    else out[k] = s;
  }
  return out;
}

interface Slot {
  readonly state: SlotState;
  readonly by: string | undefined;
  readonly at: Instant | undefined;
  readonly through: { readonly k: number; readonly n: number } | undefined;
  /** The directory's key mark (#638); only a row's passed witness slot reads it. */
  readonly own: boolean;
  /** The domain the host's directory gives the own witness (#782); only with `own`. */
  readonly ownDomain?: string;
  /** The name the reader's directory gives the own witness (#2555); only with `own`. */
  readonly ownName?: string;
  /** The source reference of the slot's object. */
  readonly src?: string;
}

/** What an own witness's entry in the settings list says, and where the input says it (#2555). */
interface OwnDetail {
  readonly pointer: string;
  readonly domain: string | undefined;
  readonly name: string | undefined;
}

/** The settings as checked: `own_witnesses` as places, each entry's words beside them. */
type CheckedSharing = HistorySharing & {
  readonly ownDetails?: ReadonlyMap<number, OwnDetail>;
};

/** The reader's directory's name of an own witness (#2555); a blank one is none. */
function readDirectoryName(
  r: Reader,
  v: Json,
  path: string,
): string | undefined {
  if (typeof v === "string" && v.trim() === "") return undefined;
  return r.string(v, path, 200);
}

/** A host-given domain: a plain hostname, never a URL or markup (#782). */
function readDomain(r: Reader, v: Json, path: string): string | undefined {
  const s = r.string(v, path, 253);
  if (s === undefined) return undefined;
  if (!/^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/.test(s)) {
    r.refuse(path, "is not a plain domain name");
    return undefined;
  }
  return s;
}

function readSlot(
  r: Reader,
  v: Json,
  path: string,
  needBy: boolean,
  allowOwn = false,
  /** The slot's JSON pointer in the input, where the path is not one (a deal id may hold dots, / or ~). */
  pointer?: string,
): Slot {
  const bp = pointer ?? pointerOf(path);
  const o = r.object(
    v,
    path,
    allowOwn
      ? [
          "state",
          "by",
          "at",
          "through",
          "own",
          "own_witness_domain",
          "own_witness_name",
        ]
      : ["state", "by", "at", "through"],
    ["state"],
  );
  const state = o
    ? (r.oneOf(o["state"], `${path}.state`, [
        "passed",
        "failed",
        "none",
        "not_checked",
      ] as const) ?? "not_checked")
    : "not_checked";
  const by = o && "by" in o ? r.string(o["by"], `${path}.by`, 200) : undefined;
  const at =
    o && "at" in o
      ? r.time(o["at"], `${path}.at`, `input:${bp}/at`)
      : undefined;
  let through: Slot["through"];
  if (o && "through" in o) {
    const t = r.object(o["through"], `${path}.through`, ["k", "n"], ["k", "n"]);
    const k = t ? r.count(t["k"], `${path}.through.k`) : undefined;
    const n = t ? r.count(t["n"], `${path}.through.n`) : undefined;
    if (k !== undefined && n !== undefined) {
      if (k > n || n === 0)
        r.refuse(`${path}.through`, "k must be at most n, and n more than 0");
      else through = { k, n };
    }
  }
  let own = false;
  if (o && "own" in o) {
    if (o["own"] !== true) r.refuse(`${path}.own`, "is not true");
    else if (state !== "passed" || by === undefined)
      r.refuse(
        `${path}.own`,
        "is only for a passed witness slot that names its witness",
      );
    else own = true;
  }
  let ownDomain: string | undefined;
  if (o && "own_witness_domain" in o) {
    if (!own)
      r.refuse(`${path}.own_witness_domain`, "is only for an own witness");
    else
      ownDomain = readDomain(
        r,
        o["own_witness_domain"],
        `${path}.own_witness_domain`,
      );
  }
  let ownName: string | undefined;
  if (o && "own_witness_name" in o) {
    if (!own)
      r.refuse(`${path}.own_witness_name`, "is only for an own witness");
    else
      ownName = readDirectoryName(
        r,
        o["own_witness_name"],
        `${path}.own_witness_name`,
      );
  }
  if (state === "passed") {
    if (!o || !("at" in o)) r.refuse(path, "a passed slot needs at");
    if (needBy && !(o && "by" in o))
      r.refuse(path, "a passed second-signature slot needs by");
  }
  return {
    state,
    by,
    at,
    through,
    own,
    ...(ownDomain !== undefined ? { ownDomain } : {}),
    ...(ownName !== undefined ? { ownName } : {}),
    src: `input:${bp}`,
  };
}

/** How the page tells two spellings of a witness's name as one witness (#607). */
function witnessKey(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//u, "")
    .replace(/[./]+$/u, "");
}

/**
 * Whether a whole string is a URL (a scheme, "://" and a host) or a bare dotted hostname with an optional port (#659).
 * The URL parser decides, so a trailing dot, an internationalized name and a bad port are judged as a browser judges
 * them. It never guesses from spaces or capital letters: a string that is neither is the node's words.
 */
function isUrlOrHost(raw: string): boolean {
  if (/\s/u.test(raw)) return false;
  const parse = (s: string): URL | undefined => {
    try {
      return new URL(s);
    } catch {
      return undefined;
    }
  };
  if (/^[a-z][a-z0-9+.-]*:\/\/[^/?#]/iu.test(raw))
    return (parse(raw)?.hostname ?? "") !== "";
  if (/[/?#@\\%]/u.test(raw)) return false;
  return (parse(`http://${raw}`)?.hostname ?? "").includes(".");
}

interface ReadDeal {
  readonly kind: "deal";
  /** Where the input holds this row, a JSON pointer. */
  readonly at: string;
  readonly asked: string;
  readonly outcome: string;
  /**
   * The viewer's own words for `asked` and `outcome`, already marked as pack words, when the row is built from a signed
   * card (#843) and not read from caller text: drawn as they are, where a caller's text is drawn as input.
   */
  readonly askedWord?: string;
  readonly outcomeWord?: string;
  /** What the holder's own records say since the card was signed (#843), drawn as its own line; never the signed status. */
  readonly liveWord?: string | undefined;
  /** The holder's own term line, drawn beneath a ruling on the other side's term that leaves the deal open (#843). */
  readonly termWord?: string | undefined;
  /** The other side's rulings said beside the result, each its own line (#843). */
  readonly theirWords?: readonly string[] | undefined;
  readonly amount: Amount | undefined;
  /** `amount` is a value band's floor: drawn "{amount} or more". */
  readonly floor: boolean;
  /** The other side's display name, or its key reference when it has none (#713 step 8); owner page only, never on a card made to send. */
  readonly counterparty: string | undefined;
  /** The deal's receipt page beside this one, where the reader can open it; else the row is plain (#685). */
  readonly receipt: string | undefined;
  readonly opened: Instant;
  /** Whether `opened` is the card's own opening time, not the agreement's standing in for it. */
  readonly openedKnown?: boolean;
  readonly last: Instant;
  readonly record: string;
  readonly signed: Slot;
  readonly witness: Slot;
  readonly second: Slot;
  /** The operator made this deal before this run (#681); owner page only. */
  readonly sample: boolean;
  /** This holder's own side of the deal (#681); owner page only. The one source of the page's counts and order. */
  readonly result: DealResult | undefined;
  /**
   * What the other side's own statement in this book says about the deal (#692); owner page only. Never the ruling:
   * `result` is this side's. `record` is the sealed record that holds the statement.
   */
  /** The deal's value band as the book records it (#692): the tier the row draws; owner page only. */
  readonly band:
    | { readonly currency: string; readonly decade: number }
    | undefined;
  readonly role?: "bought" | "provided" | undefined;
  readonly otherSide:
    | {
        readonly side: "buyer" | "seller";
        readonly result: "met" | "not_met";
        readonly record: string;
      }
    | undefined;
}

/** The state of a deal from the holder's own side, as the caller says it (#681). */
const DEAL_RESULTS = [
  "met",
  "not_met",
  "ruled_not_met",
  "ruled_for_holder",
  "open",
  "not_evaluable",
] as const;
export type DealResult = (typeof DEAL_RESULTS)[number];

/** A node's checkpoint chain, read (#657). */
interface ReadChain {
  readonly entries: number;
  readonly sealed: Instant;
  readonly anchor: string;
  readonly witness: Slot;
}

const EPOCH: Instant = { ms: 0 };

function readChain(r: Reader, v: Json, path: string): ReadChain | undefined {
  const o = r.object(
    v,
    path,
    ["entries", "last_sealed_at", "anchor", "witness"],
    ["entries", "last_sealed_at", "anchor", "witness"],
  );
  if (!o) return undefined;
  return {
    entries: r.count(o["entries"], `${path}.entries`) ?? 0,
    sealed: r.time(o["last_sealed_at"], `${path}.last_sealed_at`) ?? EPOCH,
    anchor: r.string(o["anchor"], `${path}.anchor`, 200) ?? "",
    witness: readSlot(r, o["witness"], `${path}.witness`, false, true),
  };
}

/** What the owner's page says about the seller, the disputes and the link to a card to share (#692); `ownerOnly` refuses where the page is not the holder's own. */
function readOwnerMembers(
  r: Reader,
  o: Record<string, Json>,
  ho: Record<string, Json> | null | undefined,
  ownerOnly: (path: string) => boolean,
  attrOk: (path: string, v: string | undefined) => boolean,
): {
  readonly site: string | undefined;
  readonly siteDemo: boolean | undefined;
  readonly disputes: { open: number; decided: number } | undefined;
  readonly shareHref: string | undefined;
} {
  const site =
    ho && "site" in ho && ownerOnly("input.holder.site")
      ? r.string(ho["site"], "input.holder.site", 200)
      : undefined;
  // True only when the producer says the site is a demo; the page never infers it from the address.
  const siteDemo =
    ho && "demo" in ho && ownerOnly("input.holder.demo")
      ? r.bool(ho["demo"], "input.holder.demo")
      : undefined;
  if (siteDemo !== undefined && site === undefined)
    r.refuse("input.holder.demo", "needs input.holder.site");
  let disputes: { open: number; decided: number } | undefined;
  if ("disputes" in o && ownerOnly("input.disputes")) {
    const d = r.object(
      o["disputes"],
      "input.disputes",
      ["open", "decided"],
      ["open", "decided"],
    );
    const open = d ? r.count(d["open"], "input.disputes.open") : undefined;
    const decided = d
      ? r.count(d["decided"], "input.disputes.decided")
      : undefined;
    if (open !== undefined && decided !== undefined)
      disputes = { open, decided };
  }
  let shareHref: string | undefined;
  if ("share" in o && ownerOnly("input.share")) {
    const sh = r.object(o["share"], "input.share", ["href"], ["href"]);
    const href = sh
      ? r.string(sh["href"], "input.share.href", 2000)
      : undefined;
    if (href !== undefined) {
      // The page draws a link the builder gives it and nothing else: a relative path or http(s), never a script or
      // data URL (the link is followed by a person, so it must not run anything here).
      const scheme = /^([A-Za-z][A-Za-z0-9+.-]*):/u.exec(href)?.[1];
      if (attrOk("input.share.href", href)) {
        if (
          href.trim() === "" ||
          /[\u0000-\u001f\u007f\s]/u.test(href) ||
          (scheme !== undefined && !/^https?$/iu.test(scheme))
        )
          r.refuse(
            "input.share.href",
            "is not a relative path or an http(s) address",
          );
        else shareHref = href;
      }
    }
  }
  return { site, siteDemo, disputes, shareHref };
}

/** The other side's own statement held in the holder's book (#692): who said it, what, and the record that holds it. */
function readOtherSide(
  r: Reader,
  v: unknown,
  path: string,
):
  | {
      readonly side: "buyer" | "seller";
      readonly result: "met" | "not_met";
      readonly record: string;
    }
  | undefined {
  const so = r.object(
    v,
    path,
    ["side", "result", "record"],
    ["side", "result", "record"],
  );
  if (!so) return undefined;
  const side = r.oneOf(so["side"], `${path}.side`, [
    "buyer",
    "seller",
  ] as const);
  const result = r.oneOf(so["result"], `${path}.result`, [
    "met",
    "not_met",
  ] as const);
  const record = r.string(so["record"], `${path}.record`, 200);
  return side && result && record !== undefined
    ? { side, result, record }
    : undefined;
}

function readRow(
  r: Reader,
  v: Json,
  path: string,
  ownerPage: boolean,
  nodeOwner: boolean,
): ReadDeal | undefined {
  // The H2 checkpoint row is gone (#657): say so once, not once per member it lacks.
  if (isObj(v) && v["kind"] === "checkpoint") {
    r.refuse(
      `${path}.kind`,
      "a checkpoint is not a row: a History page lists deals, and the checkpoint chain goes in `chain`",
    );
    return undefined;
  }
  const o = r.object(
    v,
    path,
    [
      "kind",
      "asked",
      "outcome",
      "money",
      "amount",
      "amount_is_floor",
      "opened_at",
      "last_at",
      "record",
      "both_sides_signed",
      "witness",
      "second_signature",
      "sample",
      "result",
      "other_side",
      "value_band",
      "counterparty",
      "receipt",
      "role",
    ],
    [
      "kind",
      "asked",
      "outcome",
      "opened_at",
      "last_at",
      "record",
      "witness",
      "second_signature",
    ],
  );
  if (!o) return undefined;
  if (o["kind"] !== "deal")
    r.refuse(`${path}.kind`, "must be the page's kind, deal");
  // #681: what the owner's page says about this run and this holder's side. A node page or a copy made to send has no
  // such members; they are refused there, not ignored.
  // A node's owner list also names who each exchange was with and links its receipt (#2914).
  for (const m of [
    "sample",
    "result",
    "other_side",
    "value_band",
    "counterparty",
    "receipt",
  ])
    if (
      m in o &&
      !ownerPage &&
      !(nodeOwner && (m === "counterparty" || m === "receipt"))
    )
      r.refuse(
        `${path}.${m}`,
        "is only for the owner's own page, not a picked selection",
      );
  // One node's list holds what it bought and what it sold, so its owner's rows say which.
  if ("role" in o && !nodeOwner)
    r.refuse(
      `${path}.role`,
      "is only for a node's own page, read by its owner",
    );
  const named = ownerPage || nodeOwner;
  const receiptFile =
    "receipt" in o && named
      ? r.string(o["receipt"], `${path}.receipt`, 160)
      : undefined;
  if (receiptFile !== undefined && !FILE_HTML.test(receiptFile))
    r.refuse(`${path}.receipt`, "is not a plain .html file name");
  if ("counterparty" in o && o["sample"] === true)
    r.refuse(`${path}.counterparty`, "is not for a sample deal");
  // #841, #925: the view says a raw `amount` itself; a host's `money` string is retired and refused by name.
  if ("money" in o)
    r.refuse(
      `${path}.money`,
      "is retired: send amount ({value, assetCode, assetScale}), which the view says itself",
    );
  const rowAmount =
    "amount" in o
      ? readAmount(
          r,
          o["amount"],
          `${path}.amount`,
          `input:${pointerOf(path)}/amount`,
        )
      : undefined;
  let floor = false;
  if ("amount_is_floor" in o) {
    if (o["amount_is_floor"] !== true)
      r.refuse(
        `${path}.amount_is_floor`,
        "is only true, or left out for an exact amount",
      );
    else if (!("amount" in o))
      r.refuse(`${path}.amount_is_floor`, "is given with no amount");
    else floor = true;
  }
  let band: ReadDeal["band"];
  if ("value_band" in o && ownerPage) {
    // A sample deal's expanded line draws no money or tier, so a member for it would be dropped, not shown.
    if ("sample" in o && o["sample"] === true)
      r.refuse(`${path}.value_band`, "is not for a sample deal");
    if ("amount" in o)
      r.refuse(`${path}.value_band`, "is given beside amount; send one");
    const bo = r.object(
      o["value_band"],
      `${path}.value_band`,
      ["currency", "decade"],
      ["currency", "decade"],
    );
    if (bo) {
      const currency = r.string(
        bo["currency"],
        `${path}.value_band.currency`,
        40,
      );
      const decade = bo["decade"];
      if (currency !== undefined && !CURRENCY.test(currency))
        r.refuse(`${path}.value_band.currency`, "is not an asset code");
      else if (
        typeof decade !== "number" ||
        !Number.isSafeInteger(decade) ||
        decade < (currency === "BTC" ? -11 : -30) ||
        decade > 30
      )
        r.refuse(
          `${path}.value_band.decade`,
          "is not a whole power of ten (BTC down to -11, others -30 to 30)",
        );
      else if (currency !== undefined) band = { currency, decade };
    }
  }
  let otherSide: ReadDeal["otherSide"];
  if ("other_side" in o && ownerPage) {
    // A sample deal's expanded line draws no side, so a member for it would be dropped, not shown.
    if ("sample" in o && o["sample"] === true)
      r.refuse(`${path}.other_side`, "is not for a sample deal");
    otherSide = readOtherSide(r, o["other_side"], `${path}.other_side`);
  }
  return {
    kind: "deal",
    band,
    otherSide,
    sample:
      "sample" in o ? r.bool(o["sample"], `${path}.sample`) === true : false,
    result:
      "result" in o
        ? r.oneOf(o["result"], `${path}.result`, DEAL_RESULTS)
        : undefined,
    at: pointerOf(path),
    asked: r.string(o["asked"], `${path}.asked`) ?? "",
    outcome: r.string(o["outcome"], `${path}.outcome`, 200) ?? "",
    amount: rowAmount,
    floor,
    receipt: receiptFile,
    counterparty:
      "counterparty" in o && named
        ? r.string(o["counterparty"], `${path}.counterparty`, 200)
        : undefined,
    role:
      "role" in o && nodeOwner
        ? r.oneOf(o["role"], `${path}.role`, ["bought", "provided"] as const)
        : undefined,
    opened: r.time(o["opened_at"], `${path}.opened_at`) ?? EPOCH,
    openedKnown: "opened_at" in o,
    last: r.time(o["last_at"], `${path}.last_at`) ?? EPOCH,
    record: r.string(o["record"], `${path}.record`, 200) ?? "",
    signed:
      "both_sides_signed" in o
        ? readSlot(
            r,
            o["both_sides_signed"],
            `${path}.both_sides_signed`,
            false,
          )
        : {
            state: "not_checked",
            by: undefined,
            at: undefined,
            through: undefined,
            own: false,
          },
    witness: readSlot(r, o["witness"], `${path}.witness`, false, true),
    second: readSlot(
      r,
      o["second_signature"],
      `${path}.second_signature`,
      true,
    ),
  };
}

// --- the card page (#384) ---------------------------------------------------
//
// A deal page that carries its signed object (`machine`) is drawn from that
// object: the counts from its card, and on the holder's own copy one row per
// deal entry its x-standard-history/v0 block lists. The caller adds only what
// a deal entry does not carry and the holder's own book does (`deals`, keyed
// by the entry's id), and capsulectl verify's answer, which is bound to the
// object by its bundle digest: the SHA-256 of the object's text, which must be
// the bundle's canonical JSON, as capsulectl reports it.

/** SHA-256 of the UTF-8 bytes of `text`, as lowercase hex (synchronous). */
export function sha256Hex(text: string): string {
  const K = [
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1,
    0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3,
    0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786,
    0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147,
    0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
    0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
    0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a,
    0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208,
    0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ];
  const bytes = new TextEncoder().encode(text);
  const len = bytes.length;
  const padded = new Uint8Array(((len + 9 + 63) >> 6) << 6);
  padded.set(bytes);
  padded[len] = 0x80;
  const view = new DataView(padded.buffer);
  view.setUint32(padded.length - 8, Math.floor(len / 0x20000000));
  view.setUint32(padded.length - 4, (len << 3) >>> 0);
  const h = [
    0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c,
    0x1f83d9ab, 0x5be0cd19,
  ];
  const w = new Array<number>(64);
  const rot = (x: number, n: number): number => (x >>> n) | (x << (32 - n));
  for (let off = 0; off < padded.length; off += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4);
    for (let i = 16; i < 64; i++) {
      const a = w[i - 15] ?? 0;
      const b = w[i - 2] ?? 0;
      const s0 = rot(a, 7) ^ rot(a, 18) ^ (a >>> 3);
      const s1 = rot(b, 17) ^ rot(b, 19) ^ (b >>> 10);
      w[i] = ((w[i - 16] ?? 0) + s0 + (w[i - 7] ?? 0) + s1) | 0;
    }
    let [a, b, c, d, e, f, g, k] = h as [
      number,
      number,
      number,
      number,
      number,
      number,
      number,
      number,
    ];
    for (let i = 0; i < 64; i++) {
      const t1 =
        (k +
          (rot(e, 6) ^ rot(e, 11) ^ rot(e, 25)) +
          ((e & f) ^ (~e & g)) +
          (K[i] ?? 0) +
          (w[i] ?? 0)) |
        0;
      const t2 =
        ((rot(a, 2) ^ rot(a, 13) ^ rot(a, 22)) +
          ((a & b) ^ (a & c) ^ (b & c))) |
        0;
      k = g;
      g = f;
      f = e;
      e = (d + t1) | 0;
      d = c;
      c = b;
      b = a;
      a = (t1 + t2) | 0;
    }
    const add = [a, b, c, d, e, f, g, k];
    for (let i = 0; i < 8; i++) h[i] = ((h[i] ?? 0) + (add[i] ?? 0)) | 0;
  }
  return h.map((x) => (x >>> 0).toString(16).padStart(8, "0")).join("");
}

/** The term-row statuses of AAC SH §11.2, in the order the page lists them. */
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
] as const;
type RowStatus = (typeof ROW_STATUSES)[number];

interface TermResult {
  readonly holder: boolean;
  readonly status: RowStatus;
  readonly value: "met" | "not_met" | undefined;
  readonly remedy: string | undefined;
}

interface Amount {
  readonly value: string;
  readonly code: string;
  readonly scale: number;
  /** The source reference of the amount object. */
  readonly at?: string;
}

interface CardDeal {
  /** The source reference of this deal entry. */
  readonly at?: string;
  readonly id: string;
  readonly agreed: Instant;
  readonly role: "provided" | "bought";
  readonly amount: Amount | undefined;
  readonly outcome: "held" | "did_not_hold" | "undecided" | undefined;
  readonly terms: readonly TermResult[] | undefined;
  readonly bothHalves: boolean;
  /** Whether the card counts this deal (its window and left-out rules); false rows say "Not counted". */
  readonly counted: boolean;
  /** The rule that leaves it out, which the row says (#1352 F12). */
  readonly why?: "window" | "shop";
  /** Left out only until its time-stamp comes (SH 12): the row says so, as the header's count does (#1371). */
  readonly waiting?: boolean;
  /** The entry says it has no witness time (SH 14): the card's witness is not this deal's. */
  readonly noWitnessTime?: boolean;
}

interface DealExtra {
  /** The source reference of this deal's extras. */
  readonly at?: string;
  readonly item: string | undefined;
  /**
   * The other side's display name, or its key reference when it has none (#843, #713 step 8): the holder's own record
   * supplies it, since a signed card never names the other side. Owner page only.
   */
  readonly counterparty: string | undefined;
  /** What the other side's own statement in the holder's book says (#692): the deal's own record must be the one it cites. */
  readonly otherSide: ReturnType<typeof readOtherSide>;
  /**
   * The holder's own report is ahead of the card: the status it names for the holder's own term, only where the card still
   * reads that term not due (#843). Drawn as its own line, never in the counts, tiles or headline.
   */
  readonly live: "agreed_so_far" | "waiting" | undefined;
  /** The deal's first and last record times in the holder's book (#843): the page says the last step when it is later. */
  readonly opened: Instant | undefined;
  readonly last: Instant | undefined;
  /** The operator made this deal before this run (#681, #843): drawn as sample history, not counted. */
  readonly sample: boolean;
  readonly amount: Amount | undefined;
  readonly recorded: Slot | undefined;
  readonly witness: Slot | undefined;
  readonly countersigned: Slot | undefined;
  readonly receipt: string | undefined;
  /**
   * The holder's settle record this deal carries, by its capsule id and the SHA-256 of that record (#677): the fact the
   * Done seal rests on. Muse supplies it on the owner's own page; no sent card carries one.
   */
  readonly settle:
    | { readonly record: string; readonly digest: string }
    | undefined;
}

/** The page checks' words for a check's state (#556 markup contract), by this view's own. */
const STATE_WORD: Readonly<Record<string, string>> = {
  pass: "passed",
  passed: "passed",
  fail: "failed",
  reported: "reported",
  not_checked: "not-checked",
  absent: "not-checked",
  withheld: "not-checked",
};

/**
 * The mark each of the four check states draws (#631): a badge and its check row take the mark from the state
 * `STATE_WORD` names, so a check that did not run reads "○" in both and no fifth mark exists.
 */
const STATE_MARK: Readonly<Record<string, string>> = {
  passed: "✓",
  reported: "◐",
  failed: "✗",
  "not-checked": "○",
};

/** capsulectl verify's checks the proof panel shows, in the receipt's order. */
const PROOF_CHECKS = [
  "producer_signatures",
  "interval_coverage",
  "graph_closure",
  "per_record_membership",
  "checkpoint",
] as const;

const FILE_JSON = /^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\.json$/u;
const FILE_HTML = /^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\.html$/u;
const HEX64 = /^[0-9a-f]{64}$/u;
// An amount as the standard card reads one (standard_history_card.js VALUE,
// CURRENCY): an exact integer string, an ISO 4217 code or a CAIP-19 asset id,
// a scale 0 to 255.
const DIGITS = /^(0|[1-9][0-9]{0,299})$/u;
const CURRENCY =
  /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;

function isObj(v: Json): v is Record<string, Json> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function count(v: Json): number | undefined {
  return typeof v === "number" && Number.isSafeInteger(v) && v >= 0
    ? v
    : undefined;
}

function readAmount(
  r: Reader,
  v: Json,
  path: string,
  at?: string,
): Amount | undefined {
  const o = r.object(
    v,
    path,
    ["value", "assetCode", "assetScale"],
    ["value", "assetCode", "assetScale"],
  );
  if (!o) return undefined;
  const value = typeof o["value"] === "string" ? o["value"] : "";
  const code = typeof o["assetCode"] === "string" ? o["assetCode"] : "";
  const scale = o["assetScale"];
  if (
    !DIGITS.test(value) ||
    !CURRENCY.test(code) ||
    typeof scale !== "number" ||
    !Number.isSafeInteger(scale) ||
    scale < 0 ||
    scale > 255
  ) {
    r.refuse(
      path,
      "is not an amount (an integer value, an ISO 4217 or CAIP-19 assetCode, assetScale 0 to 255)",
    );
    return undefined;
  }
  return { value, code, scale, ...(at !== undefined ? { at } : {}) };
}

/** The sample deals' own outcome split, as the caller states it (not read from the sealed card). */
interface SampleSplit {
  readonly held: number;
  readonly didNotHold: number;
  readonly undecided: number;
}

/** The tallies a `standard_history/6` card adds (SH 15.3), read after the card's own check held their form and sums. */
interface CardKinds {
  readonly returns: {
    readonly of: number;
    readonly both: number;
    readonly buyerOnly: number;
    readonly sellerOnly: number;
    readonly usedBoth: number;
    readonly conditionDiffers: number;
  };
  readonly conditionClaims: {
    readonly of: number;
    readonly lost: number;
    /** The holder's raised disputes (`disputes.raised.of`): the total a condition claim is one of (SH 15.3). */
    readonly raised: number;
  };
  readonly deliveries: {
    readonly of: number;
    readonly confirmedByBuyer: number;
    readonly sellerOnly: number;
    readonly other: number;
  };
  readonly kindNotStated: { readonly of: number; readonly count: number };
  /** /7 and /8: the ruled disputes of both sides, by finality (SH 16). */
  readonly rulings?: { readonly final: number; readonly provisional: number };
  /** /8: the seller tallies (SH 17.3). */
  readonly unanswered?: {
    readonly of: number;
    readonly count: number;
    readonly waiting: number;
  };
  readonly agreedForums?: Readonly<Record<AgreedForum, number>>;
  /** /9: every count is self reported (SH 18.1). */
  readonly selfReported?: boolean;
  /** /9: the holder declared itself a business (SH 18.3). */
  readonly business?: boolean;
  /** /9, a business holder: its deals with a payment (SH 18.3). */
  readonly outsidePayment?: {
    readonly of: number;
    readonly settled: number;
    readonly none: number;
  };
}

const AGREED_FORUMS = [
  "of",
  "auto",
  "network",
  "rail",
  "external",
  "none",
] as const;
type AgreedForum = (typeof AGREED_FORUMS)[number];

const RULED = ["for", "against", "split", "no_finding"] as const;
/** The `by_outcome` members, as paths under `disputes`, holding rulings of one finality. */
const rulingPaths = (finality: "final" | "provisional"): readonly string[] =>
  ["raised", "received"].flatMap((side) =>
    RULED.map((k) => `${side}/by_outcome/${k}_${finality}`),
  );

/** A /6 card's tallies, from a card whose own check passed (every member is a count). */
function readKinds(card: Record<string, Json>): CardKinds {
  const t = (name: string): Record<string, Json> =>
    isObj(card[name]) ? card[name] : {};
  const n = (o: Record<string, Json>, k: string): number => count(o[k]) ?? 0;
  const r = t("returns");
  const c = t("condition_claims");
  const d = t("deliveries");
  const k = t("kind_not_stated");
  const disputes = t("disputes");
  const ruled = (finality: "final" | "provisional"): number =>
    rulingPaths(finality).reduce(
      (a, path) =>
        a +
        (count(
          path
            .split("/")
            .reduce<
              Json | undefined
            >((v, m) => (isObj(v) ? v[m] : undefined), disputes),
        ) ?? 0),
      0,
    );
  const u = t("unanswered");
  const f = t("agreed_forums");
  const op = t("outside_payment");
  return {
    ...(card["counts_label"] === "self_reported" ? { selfReported: true } : {}),
    ...(card["holder_business"] === "declared"
      ? {
          business: true,
          outsidePayment: {
            of: n(op, "of"),
            settled: n(op, "settled_outside"),
            none: n(op, "no_outside_record"),
          },
        }
      : {}),
    ...(isFinalitied(card["derivation"])
      ? {
          rulings: {
            final: ruled("final"),
            provisional: ruled("provisional"),
          },
        }
      : {}),
    ...(card["derivation"] === "standard_history/8" ||
    card["derivation"] === "standard_history/9"
      ? {
          unanswered: {
            of: n(u, "of"),
            count: n(u, "count"),
            waiting: n(u, "waiting"),
          },
          agreedForums: Object.fromEntries(
            AGREED_FORUMS.map((m) => [m, n(f, m)]),
          ) as Record<AgreedForum, number>,
        }
      : {}),
    returns: {
      of: n(r, "of"),
      both: n(r, "both"),
      buyerOnly: n(r, "buyer_only"),
      sellerOnly: n(r, "seller_only"),
      usedBoth: n(r, "used_both"),
      conditionDiffers: n(r, "condition_differs"),
    },
    conditionClaims: {
      of: n(c, "of"),
      lost: n(c, "lost"),
      raised: n(
        isObj(card["disputes"]) && isObj(card["disputes"]["raised"])
          ? card["disputes"]["raised"]
          : {},
        "of",
      ),
    },
    deliveries: {
      of: n(d, "of"),
      confirmedByBuyer: n(d, "confirmed_by_buyer"),
      sellerOnly: n(d, "seller_only"),
      other: n(d, "other"),
    },
    kindNotStated: { of: n(k, "of"), count: n(k, "count") },
  };
}

/** The source reference of each /6 count, by the name the page's marks use. */
function kindRefs(cardP: string): Record<string, string> {
  const at = (name: string, part: string): string =>
    `card:${cardP}/${name}/${part}`;
  return {
    retOf: at("returns", "of"),
    retBoth: at("returns", "both"),
    retBuyer: at("returns", "buyer_only"),
    retSeller: at("returns", "seller_only"),
    retUsed: at("returns", "used_both"),
    retDiffers: at("returns", "condition_differs"),
    ccOf: at("condition_claims", "of"),
    ccLost: at("condition_claims", "lost"),
    ccRaised: at("disputes", "raised/of"),
    delOf: at("deliveries", "of"),
    delConfirmed: at("deliveries", "confirmed_by_buyer"),
    delSeller: at("deliveries", "seller_only"),
    delOther: at("deliveries", "other"),
    knsOf: at("kind_not_stated", "of"),
    knsCount: at("kind_not_stated", "count"),
    rulFinal: rulingPaths("final")
      .map((path) => at("disputes", path))
      .join(" "),
    rulProvisional: rulingPaths("provisional")
      .map((path) => at("disputes", path))
      .join(" "),
    rulAll: [...rulingPaths("final"), ...rulingPaths("provisional")]
      .map((path) => at("disputes", path))
      .join(" "),
    opOf: at("outside_payment", "of"),
    opSettled: at("outside_payment", "settled_outside"),
    opNone: at("outside_payment", "no_outside_record"),
    unOf: at("unanswered", "of"),
    unCount: at("unanswered", "count"),
    unWaiting: at("unanswered", "waiting"),
    ...Object.fromEntries(
      AGREED_FORUMS.map((m) => [`af:${m}`, at("agreed_forums", m)]),
    ),
  };
}

/** What the card page reads from the signed object; refusals go to `r`. */
interface CardObject {
  /** Source references into the card, by what they are (absent on a module page's card). */
  readonly refs?: Readonly<Record<string, string>>;
  readonly derivation: string;
  readonly keyId: string;
  readonly signedAt: Instant | undefined;
  /** The bundle itself carries countersignatures (its `countersignatures` member), which this page does not check. */
  readonly bundleCountersigned?: boolean;
  readonly outcomes: {
    readonly of: number;
    readonly held: number;
    readonly didNotHold: number;
    readonly undecided: number;
  };
  readonly waiting: number;
  /** Under /5 (SH 14): how many counted deals were shop purchases paid up front, of how many counted. */
  readonly shopPreauth?: { readonly of: number; readonly count: number };
  /** Under /6 (SH 15): the card's counts by kind, each beside its total. */
  readonly kinds?: CardKinds;
  readonly asOf: Instant | undefined;
  readonly deals: readonly CardDeal[] | undefined;
  /** The ids of the records the card's file holds, with their places in it (absent on a module page's card). */
  readonly sealed?: readonly { readonly at: number; readonly id: string }[];
  /** The card's own `disputes.received` tally (AAC SH §5.4), when the card carries `disputes`. */
  readonly disputesReceived?: DisputeTally;
  /** Why the card's `disputes` is not a tally: refused only on the page that would draw it (a sent card that verified). */
  readonly disputesBad?: string;
  /** #2449 H9: the card's own all-deal tallies of how the counted deals were recorded, remedied and sized; each is absent when the card does not carry it or it is not a tally of the counted deals. */
  readonly happened?: HappenedTally;
  readonly remedy?: RemedyTally;
  readonly bands?: readonly BandTally[];
  readonly unpriced?: OutcomeTally;
}

/** `happened` (SH 4): the counted deals by how they were recorded. */
interface HappenedTally {
  readonly of: number;
  readonly both: number;
  readonly receipt: number;
  readonly none: number;
}
/** `remedied` and `not_honoured` (SH 11.8), each over the card's `did_not_hold` count. */
interface RemedyTally {
  readonly of: number;
  /** `not_honoured.of`, its own total (equal to `of` on a card that passes the card's check). */
  readonly nhOf: number;
  readonly remedied: number;
  readonly notHonoured: number;
}
interface OutcomeTally {
  readonly of: number;
  readonly held: number;
  readonly didNotHold: number;
  readonly undecided: number;
}
/** A value band (SH 5.3): one currency, one tenfold range of amounts (`decade` null is a zero amount). */
interface BandTally extends OutcomeTally {
  readonly currency: string;
  readonly decade: number | null;
}

/**
 * A value band's range in its currency (SH 5.3): decade d is 10^d to below 10^(d+1); null is a zero amount. US dollars
 * read "$10 to under $100", cents below a dollar (#1783); another currency is counted in units of itself.
 */
export function bandRange(decade: number | null, currency: string): string {
  if (decade === null) return "a zero amount";
  if (currency === "USD") {
    const dollars = (e: number): string =>
      e >= 0 && e <= 15
        ? `$${grouped(String(10 ** e))}`
        : e < 0 && e >= -15
          ? `$${(10 ** e).toFixed(Math.max(2, -e))}`
          : `$10^${e}`;
    return `${dollars(decade)} to under ${dollars(decade + 1)}`;
  }
  const edge = (e: number): string =>
    e >= 0 && e <= 15
      ? grouped(String(10 ** e))
      : e < 0 && e >= -15
        ? (10 ** e).toFixed(-e)
        : `10^${e}`;
  return `${edge(decade)} to under ${edge(decade + 1)} units`;
}

const BAND_CURRENCY =
  /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;

/** A tally over `of`: every part a count; else undefined. */
function readOutcomeTally(v: Json): OutcomeTally | undefined {
  if (!isObj(v)) return undefined;
  const of = count(v["of"]);
  const held = count(v["held"]);
  const dnh = count(v["did_not_hold"]);
  const und = count(v["undecided"]);
  if (
    of === undefined ||
    held === undefined ||
    dnh === undefined ||
    und === undefined
  )
    return undefined;
  return { of, held, didNotHold: dnh, undecided: und };
}

/**
 * #2449 H9: `happened`, `remedied` with `not_honoured`, `bands` and `unpriced`. The card's own check (standard-history-card.ts)
 * is the one authority on whether they are tallies of the counted deals (SH 4, 11.4: partitions, bands and `unpriced`
 * summing to `outcomes` per outcome, `remedied` and `not_honoured` over `did_not_hold`, at most that many together); a
 * card that does not pass it, or a part it does not carry, draws that part not at all, and the page makes no figure of its
 * own to stand in for it.
 */
function readFileTallies(
  card: Record<string, Json>,
  derivation: string,
): Pick<CardObject, "happened" | "remedy" | "bands" | "unpriced"> {
  const props = checkCard(card, null, null, null, derivation);
  if (
    props.card_form !== "PASS" ||
    props.counts_integral !== "PASS" ||
    props.denominator !== "PASS"
  )
    return {};
  const out: {
    happened?: HappenedTally;
    remedy?: RemedyTally;
    bands?: BandTally[];
    unpriced?: OutcomeTally;
  } = {};
  const h = card["happened"];
  if (isObj(h)) {
    const of = count(h["of"]);
    const both = count(h["stamped_by_both"]);
    const receipt = count(h["receipt_only"]);
    const none = count(h["no_record"]);
    if (
      of !== undefined &&
      both !== undefined &&
      receipt !== undefined &&
      none !== undefined &&
      both + receipt + none === of
    )
      out.happened = { of, both, receipt, none };
  }
  const rem = card["remedied"];
  const nh = card["not_honoured"];
  if (isObj(rem) && isObj(nh)) {
    const remOf = count(rem["of"]);
    const remN = count(rem["count"]);
    const nhOf = count(nh["of"]);
    const nhN = count(nh["count"]);
    if (
      remOf !== undefined &&
      remN !== undefined &&
      nhOf !== undefined &&
      nhN !== undefined
    )
      out.remedy = { of: remOf, nhOf, remedied: remN, notHonoured: nhN };
  }
  const list = card["bands"];
  if (Array.isArray(list)) {
    const bands: BandTally[] = [];
    for (const b of list) {
      const t = readOutcomeTally(b);
      const cur = isObj(b) ? b["currency"] : undefined;
      const dec = isObj(b) ? b["decade"] : undefined;
      // The currency is drawn, so only an asset code is ever read (SR "Amounts").
      if (
        t === undefined ||
        typeof cur !== "string" ||
        !BAND_CURRENCY.test(cur) ||
        !(
          dec === null ||
          (typeof dec === "number" && Number.isSafeInteger(dec))
        )
      )
        return out;
      bands.push({ ...t, currency: cur, decade: dec });
    }
    out.bands = bands;
    const un =
      derivation === "standard_history/1"
        ? undefined
        : readOutcomeTally(card["unpriced"]);
    if (un !== undefined) out.unpriced = un;
  }
  return out;
}

/**
 * What a dispute's resolution found for the holder (AAC SH §5.4), in the order a sent card's line names them:
 * the adverse finding first (capsule-viewer#900, Steven's ruling A).
 */
const DISPUTE_OUTCOMES = [
  "against",
  "open",
  "for",
  "split",
  "no_finding",
  "withdrawn",
] as const;
type DisputeOutcome = (typeof DISPUTE_OUTCOMES)[number];
/** The classes of process that resolve a dispute (AAC SH §5.4). */
const DISPUTE_FORUMS = ["auto", "network", "rail", "external"] as const;
/** The tokens whose card carries the /6 tallies by kind (SH 15, 16, 17). */
const isKinded = (d: unknown): boolean =>
  d === "standard_history/6" ||
  d === "standard_history/7" ||
  d === "standard_history/8" ||
  d === "standard_history/9";
/** The tokens whose card splits each ruled outcome into provisional and final (SH 16). */
const isFinalitied = (d: unknown): boolean =>
  d === "standard_history/7" ||
  d === "standard_history/8" ||
  d === "standard_history/9";

/** The `by_outcome` members one outcome is counted under. */
const outcomeParts = (k: string, derivation: unknown): readonly string[] =>
  isFinalitied(derivation) && k !== "open" && k !== "withdrawn"
    ? [`${k}_provisional`, `${k}_final`]
    : [k];

/** A dispute tally's `of` and its `by_outcome` counts. */
type DisputeTally = { readonly of: number } & Readonly<
  Record<DisputeOutcome, number>
> & {
    /** /7 and /8: each ruled outcome's rulings that are final and not yet final (SH 16). */
    readonly finality?: Partial<
      Record<
        DisputeOutcome,
        { readonly final: number; readonly provisional: number }
      >
    >;
  };

/**
 * The card's `disputes.received` (AAC SH §5.4: disputes on the holder's counted deals that the holder key did not
 * raise; each outcome is what the resolution found for the holder). A card without `disputes` has none to draw; a
 * `disputes` that is there but is not a tally (a missing side, a bucket that is not a count, buckets that do not add up
 * to `of`) is named, never read as zero.
 */
function readReceivedDisputes(card: Record<string, Json>): {
  disputesReceived?: DisputeTally;
  disputesBad?: string;
} {
  if (!("disputes" in card)) return {};
  const bad = { disputesBad: "its card's received disputes are not a tally" };
  const d = card["disputes"];
  const rd = isObj(d) ? d["received"] : undefined;
  const bo = isObj(rd) ? rd["by_outcome"] : undefined;
  if (!isObj(rd) || !isObj(bo)) return bad;
  const derivation = card["derivation"];
  const members: readonly string[] = DISPUTE_OUTCOMES.flatMap((k) =>
    outcomeParts(k, derivation),
  );
  if (Object.keys(bo).some((k) => k !== "of" && !members.includes(k)))
    return bad;
  const of = count(rd["of"]);
  const byOf = count(bo["of"]);
  const n = DISPUTE_OUTCOMES.map((k) => {
    const parts = outcomeParts(k, derivation).map((m) => count(bo[m]));
    return parts.some((x) => x === undefined)
      ? undefined
      : parts.reduce<number>((a, x) => a + (x ?? 0), 0);
  });
  if (of === undefined || byOf !== of || n.some((x) => x === undefined))
    return bad;
  if (n.reduce<number>((a, x) => a + (x ?? 0), 0) !== of) return bad;
  // by_forum is not drawn, but it counts the same disputes (SH §5.4), so it must be a tally of them too, as the
  // card's own check holds (standard-history-card.ts): a card whose two counts of its disputes disagree is refused.
  const bf = rd["by_forum"];
  if (
    !isObj(bf) ||
    Object.keys(bf).some(
      (k) => k !== "of" && !(DISPUTE_FORUMS as readonly string[]).includes(k),
    ) ||
    count(bf["of"]) !== of
  )
    return bad;
  const f = DISPUTE_FORUMS.map((k) => count(bf[k]));
  if (
    f.some((x) => x === undefined) ||
    f.reduce<number>((a, x) => a + (x ?? 0), 0) !== of
  )
    return bad;
  return {
    disputesReceived: {
      ...(isFinalitied(derivation)
        ? {
            finality: Object.fromEntries(
              RULED.map((k) => [
                k,
                {
                  final: count(bo[`${k}_final`]) ?? 0,
                  provisional: count(bo[`${k}_provisional`]) ?? 0,
                },
              ]),
            ),
          }
        : {}),
      of,
      ...(Object.fromEntries(
        DISPUTE_OUTCOMES.map((k, i) => [k, n[i]!]),
      ) as Record<DisputeOutcome, number>),
    },
  };
}

/** An instant with the card pointer it was read from. */
const atCard = (t: Instant | undefined, ptr: string): Instant | undefined =>
  t === undefined ? t : { ...t, at: `card:${ptr}` };
/** A JSON pointer segment. */
const seg = (k: string | number): string =>
  String(k).replace(/~/gu, "~0").replace(/\//gu, "~1");

function readCardObject(
  r: Reader,
  text: string,
  verified: boolean,
): CardObject | undefined {
  let doc: Json;
  try {
    doc = JSON.parse(text) as Json;
  } catch {
    r.refuse("input.machine.text", "is not JSON");
    return undefined;
  }
  return readCardDoc(r, doc, verified);
}

/** The card object from a parsed bundle (or, for the module page, the verified card set in a bundle's shape). */
function readCardDoc(
  r: Reader,
  doc: Json,
  /** The builder's verify answer for the file is VALID. */
  verified = false,
): CardObject | undefined {
  const bad = (why: string): undefined => {
    r.refuse("input.machine.text", why);
    return undefined;
  };
  if (!isObj(doc)) return bad("is not a bundle");
  const records = doc["records"];
  // The card is the bundle's root record: the one its `root` names, which need not be the first (a bundle that
  // carries earlier cards lists them before it); a bundle without `root` keeps its card first.
  const rootId = doc["root"];
  const ri =
    typeof rootId === "string" && Array.isArray(records)
      ? records.findIndex((x) => isObj(x) && x["capsule_id"] === rootId)
      : 0;
  if (ri < 0) return bad("its root names no record it carries");
  const root = Array.isArray(records) ? records[ri] : undefined;
  if (!isObj(root)) return bad("has no root record");
  const cid = root["capsule_id"];
  const disclosures = doc["disclosures"];
  const disclosed =
    typeof cid === "string" && isObj(disclosures)
      ? disclosures[cid]
      : undefined;
  const card = isObj(disclosed) ? disclosed["agent_input"] : undefined;
  if (!isObj(card)) return bad("discloses no card on its root record");
  const derivation = card["derivation"];
  if (
    typeof derivation !== "string" ||
    !/^standard_history\/[1-9][0-9]*$/u.test(derivation)
  )
    return bad("its card is not a standard_history card");
  if (!/^standard_history\/[1-9]$/u.test(derivation))
    // "No check has failed" is said only of a file that verified.
    return bad(
      verified
        ? BASE["card.module.unknown_version"]!
        : "its card is not a standard_history card",
    );
  // Under /5 the card's own check (standard-history-card.ts, SH 14) holds what `verify` does not read: every deal in
  // the window is counted (`in_window.not_counted` is 0) and `shop_preauth` is a tally of them. A card that fails it
  // is refused here, never drawn as a passing card.
  let shopPreauth: CardObject["shopPreauth"];
  let kinds: CardKinds | undefined;
  if (derivation === "standard_history/5" || isKinded(derivation)) {
    const props = checkCard(card, null, null, null, derivation);
    if (
      props.card_form !== "PASS" ||
      props.counts_integral !== "PASS" ||
      props.denominator !== "PASS"
    )
      return bad(
        derivation === "standard_history/6"
          ? "its standard_history/6 card does not pass the card's own check"
          : derivation === "standard_history/5"
            ? "its standard_history/5 card does not pass the card's own check"
            : `its ${derivation} card does not pass the card's own check`,
      );
    // The card's check holds `shop_preauth` a tally of the counted deals (form, integers, count <= of, of = counted).
    const sp = card["shop_preauth"];
    shopPreauth = {
      of: (isObj(sp) ? count(sp["of"]) : undefined) ?? 0,
      count: (isObj(sp) ? count(sp["count"]) : undefined) ?? 0,
    };
    if (isKinded(derivation)) kinds = readKinds(card);
  }
  const oc = card["outcomes"];
  if (
    isObj(oc) &&
    Object.keys(oc).some(
      (k) => !["of", "held", "did_not_hold", "undecided"].includes(k),
    )
  )
    return bad("its card's outcomes carry a member SH §4 does not have");
  const of = isObj(oc) ? count(oc["of"]) : undefined;
  const held = isObj(oc) ? count(oc["held"]) : undefined;
  const didNotHold = isObj(oc) ? count(oc["did_not_hold"]) : undefined;
  const undecided = isObj(oc) ? count(oc["undecided"]) : undefined;
  if (
    of === undefined ||
    held === undefined ||
    didNotHold === undefined ||
    undecided === undefined ||
    held + didNotHold + undecided !== of
  )
    return bad("its card's outcomes are not a tally");
  const nc = card["not_counted"];
  const waiting = isObj(nc) ? (count(nc["no_witness_time"]) ?? 0) : 0;
  const dr = readReceivedDisputes(card);
  const tallies = readFileTallies(card, derivation);
  const keyId = typeof root["key_id"] === "string" ? root["key_id"] : "";
  const signedAt =
    typeof root["timestamp"] === "string"
      ? atCard(parseInstant(root["timestamp"]), `/records/${ri}/timestamp`)
      : undefined;
  const cardP = `/disclosures/${seg(cid as string)}/agent_input`;
  const extP = "/extensions/x-standard-history~1v0";
  const ext = isObj(doc["extensions"])
    ? doc["extensions"]["x-standard-history/v0"]
    : undefined;
  const asOf =
    isObj(ext) &&
    isObj(ext["as_of"]) &&
    typeof ext["as_of"]["anchor_time"] === "string"
      ? atCard(
          parseInstant(ext["as_of"]["anchor_time"]),
          `${extP}/as_of/anchor_time`,
        )
      : undefined;
  // The card's own counting rule, for each row (V9). A card whose window or anchor this page cannot read counts every
  // row listed: the card's check, not this page, refuses such a card.
  // Every token counts over the card's own window (SH 5.1); the policy's is only compared with it (window_from_policy).
  const windowFrom = card["window"];
  const anchorTime =
    isObj(ext) && isObj(ext["as_of"]) ? ext["as_of"]["anchor_time"] : undefined;
  let deals: CardDeal[] | undefined;
  if (isObj(ext) && "deals" in ext) {
    deals = [];
    const list = ext["deals"];
    if (!Array.isArray(list)) return bad("its deals are not a list");
    for (const [i, d] of list.entries()) {
      const path = `input.machine.text deals[${i}]`;
      if (!isObj(d)) {
        r.refuse(path, "is not a deal entry");
        continue;
      }
      const id = typeof d["deal"] === "string" ? d["deal"] : "";
      const agreed =
        typeof d["agreed_at"] === "string"
          ? atCard(parseInstant(d["agreed_at"]), `${extP}/deals/${i}/agreed_at`)
          : undefined;
      const role = d["role"];
      if (
        id === "" ||
        id.length > 200 ||
        agreed === undefined ||
        (role !== "provided" && role !== "bought")
      ) {
        r.refuse(path, "has no deal id, agreed time or role");
        continue;
      }
      const amount =
        "amount" in d
          ? readAmount(
              r,
              d["amount"],
              `${path}.amount`,
              `card:${extP}/deals/${i}/amount`,
            )
          : undefined;
      const outcome = d["outcome"];
      let terms: TermResult[] | undefined;
      if (Array.isArray(d["rows"])) {
        terms = [];
        for (const row of d["rows"]) {
          const status = isObj(row) ? row["status"] : undefined;
          const value = isObj(row) ? row["value"] : undefined;
          const remedy = isObj(row) ? row["remedy"] : undefined;
          if (
            !isObj(row) ||
            (row["owed_by"] !== "holder" &&
              row["owed_by"] !== "counterparty") ||
            typeof status !== "string" ||
            !(ROW_STATUSES as readonly string[]).includes(status) ||
            (value !== undefined && value !== "met" && value !== "not_met") ||
            (remedy !== undefined && typeof remedy !== "string")
          ) {
            r.refuse(path, "has a row that is not an SH §11.2 row result");
            continue;
          }
          terms.push({
            holder: row["owed_by"] === "holder",
            status: status as RowStatus,
            value: value as "met" | "not_met" | undefined,
            remedy: remedy as string | undefined,
          });
        }
      }
      deals.push({
        at: `card:${extP}/deals/${i}`,
        id,
        agreed,
        role,
        amount,
        outcome:
          outcome === "held" ||
          outcome === "did_not_hold" ||
          outcome === "undecided"
            ? outcome
            : undefined,
        terms,
        bothHalves: d["happened"] === "stamped_by_both",
        ...(d["no_witness_time"] === true ? { noWitnessTime: true } : {}),
        ...dealStanding(d, derivation, windowFrom, anchorTime),
      });
    }
  }
  const countersignatures = doc["countersignatures"];
  return {
    // A non-empty list, as the bundle verifier reads the member.
    ...(Array.isArray(countersignatures) && countersignatures.length > 0
      ? { bundleCountersigned: true }
      : {}),
    sealed: (Array.isArray(records) ? records : []).flatMap((x, at) =>
      isObj(x) && typeof x["capsule_id"] === "string"
        ? [{ at, id: x["capsule_id"] }]
        : [],
    ),
    refs: {
      keyId: `card:/records/${ri}/key_id`,
      derivation: `card:${cardP}/derivation`,
      deals: `card:${extP}/deals`,
      of: `card:${cardP}/outcomes/of`,
      held: `card:${cardP}/outcomes/held`,
      didNotHold: `card:${cardP}/outcomes/did_not_hold`,
      undecided: `card:${cardP}/outcomes/undecided`,
      waiting: `card:${cardP}/not_counted/no_witness_time`,
      shopCount: `card:${cardP}/shop_preauth/count`,
      shopOf: `card:${cardP}/shop_preauth/of`,
      ...(kinds === undefined ? {} : kindRefs(cardP)),
      // Each part's own count, for the /7 and /8 split beside an outcome.
      ...Object.fromEntries(
        RULED.flatMap((k) =>
          (["final", "provisional"] as const).map((part) => [
            `dr:${k}_${part}`,
            `card:${cardP}/disputes/received/by_outcome/${k}_${part}`,
          ]),
        ),
      ),
      ...Object.fromEntries(
        DISPUTE_OUTCOMES.map((k) => [
          `dr:${k}`,
          // Under /7 and /8 a ruled outcome is the sum of its two parts.
          outcomeParts(k, derivation)
            .map((m) => `card:${cardP}/disputes/received/by_outcome/${m}`)
            .join(" "),
        ]),
      ),
      "dr:of": `card:${cardP}/disputes/received/of`,
      ...(tallies.happened === undefined
        ? {}
        : {
            "hap:of": `card:${cardP}/happened/of`,
            "hap:both": `card:${cardP}/happened/stamped_by_both`,
            "hap:receipt": `card:${cardP}/happened/receipt_only`,
            "hap:none": `card:${cardP}/happened/no_record`,
          }),
      ...(tallies.remedy === undefined
        ? {}
        : {
            "rem:of": `card:${cardP}/remedied/of`,
            "rem:n": `card:${cardP}/remedied/count`,
            "nh:of": `card:${cardP}/not_honoured/of`,
            "nh:n": `card:${cardP}/not_honoured/count`,
          }),
      ...(tallies.unpriced === undefined
        ? {}
        : Object.fromEntries(
            ["of", "held", "did_not_hold", "undecided"].map((k) => [
              `unp:${k}`,
              `card:${cardP}/unpriced/${k}`,
            ]),
          )),
      ...Object.fromEntries(
        (tallies.bands ?? []).flatMap((_, i) =>
          ["currency", "decade", "of", "held", "did_not_hold", "undecided"].map(
            (k) => [`band:${i}:${k}`, `card:${cardP}/bands/${i}/${k}`],
          ),
        ),
      ),
    },
    derivation,
    keyId,
    signedAt,
    outcomes: { of, held, didNotHold, undecided },
    waiting,
    ...(shopPreauth === undefined ? {} : { shopPreauth }),
    ...(kinds === undefined ? {} : { kinds }),
    ...dr,
    ...tallies,
    asOf,
    deals,
  };
}

const CARD_TOP = [
  "view",
  "kind",
  "surface",
  "reader",
  "holder",
  "audience",
  "built_at",
  "checked",
  "rows",
  "checks",
  "machine",
  "deals",
  "sample",
  "sample_outcomes",
  "page",
] as const;

/** The term results in a fixed order (the holder's first, then by status, value and remedy), so a line that names a term never
 * depends on the order the card listed them. */
function sortTerms(
  t: readonly TermResult[] | undefined,
): readonly TermResult[] | undefined {
  const remedy = ["not_honoured", "due", "made"];
  const rank = (r: string | undefined): number => {
    const i = remedy.indexOf(r ?? "");
    return i < 0 ? remedy.length : i;
  };
  return t === undefined
    ? t
    : [...t].sort(
        (a, b) =>
          Number(b.holder) - Number(a.holder) ||
          a.status.localeCompare(b.status) ||
          (a.value ?? "").localeCompare(b.value ?? "") ||
          rank(a.remedy) - rank(b.remedy),
      );
}

/**
 * A card row's top line and its seal's mood, from its term results (SH 11.2) or, on a /1 or /2 card, its outcome (#677).
 * The caller's `say` words it; `settled` is whether the holder's settle record is present (the Done seal rests on it).
 * Shared by the card page's rows and the owner's deals page built from a card (#843).
 */
function cardRowLine(
  d: CardDeal,
  settled: boolean,
  say: (
    key: string,
    values?: Readonly<Record<string, string>>,
    ptr?: string,
    when?: string,
  ) => string,
  // The owner page's own-term line reads the holder's rows alone, a subset the page's marks name (#843).
  rowsKey = "rows",
  // How many terms the deal has: the caller's own count where `d.terms` is a subset of them.
  total = d.terms?.length ?? 0,
): { readonly line: string; readonly mood: string } {
  let line: string;
  let mood = "";
  const t = d.terms;
  if (t !== undefined && t.length > 0) {
    const ruled = t.find((x) => x.status === "ruled" && x.value === "not_met");
    if (ruled) {
      mood = "not_as_agreed";
      line = say("card.row.ruled", {
        term: say(ruled.holder ? "card.term.yours" : "card.term.theirs"),
      });
      if (
        ruled.remedy === "made" ||
        ruled.remedy === "due" ||
        ruled.remedy === "not_honoured"
      )
        line += say(`card.row.remedy.${ruled.remedy}`);
    } else if (t.some((x) => x.status === "in_dispute"))
      line = say(
        "card.row.in_dispute",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    else if (t.some((x) => x.status === "in_disagreement"))
      line = say(
        "card.row.in_disagreement",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    else if (
      t.some(
        (x) =>
          x.value === "not_met" &&
          (x.status === "agreed" ||
            x.status === "agreed_so_far" ||
            x.status === "uncontested"),
      )
    ) {
      const stated = t.find(
        (x) =>
          x.value === "not_met" &&
          (x.status === "agreed" ||
            x.status === "agreed_so_far" ||
            x.status === "uncontested"),
      );
      line = say("card.row.not_met", {
        term: say(stated?.holder ? "card.term.yours" : "card.term.theirs"),
      });
      if (stated?.remedy === "made") line += say("card.row.remedy.made");
    } else if (t.every((x) => x.status === "agreed" && x.value === "met")) {
      if (settled) mood = "done";
      line = say(
        "card.row.went",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    } else if (
      t.every(
        (x) =>
          (x.status === "agreed" ||
            x.status === "uncontested" ||
            x.status === "ruled") &&
          x.value === "met",
      )
    )
      line = say(
        "card.row.went.final",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    else if (t.every((x) => x.status === "not_due"))
      line = say(
        "card.row.not_due",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    else if (t.every((x) => x.status === "not_reached"))
      line = say(
        "card.row.not_reached",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/${rowsKey}`,
      );
    else {
      // "Not final yet" is a count label only (#556 Words, #597): a deal's own line names why it is open.
      const has = (st: string): boolean => t.some((x) => x.status === st);
      line = say(
        has("waiting")
          ? total > 1
            ? "card.row.open.waiting.many"
            : "card.row.open.waiting"
          : has("agreed_so_far")
            ? "card.row.open.contest"
            : has("no_statement")
              ? "card.row.open.no_statement"
              : has("not_due")
                ? "card.row.open.not_due"
                : has("not_reached")
                  ? "card.row.open.not_reached"
                  : "card.row.outcome.undecided",
      );
    }
  } else {
    line = say(
      d.outcome === "held"
        ? "card.row.outcome.held"
        : d.outcome === "did_not_hold"
          ? "card.row.outcome.did_not_hold"
          : "card.row.outcome.undecided",
      {},
      d.outcome !== undefined && d.at !== undefined
        ? `${d.at}/outcome`
        : undefined,
    );
  }
  return { line, mood };
}

/**
 * The holder's own side of a deal (#681): one rule over every row of both sides (history-deal-result.ts). A deal with no term
 * results (a /1 or /2 card) says the card's outcome.
 */
function cardResult(d: CardDeal): {
  readonly result: DealResult;
  readonly otherRuledMet: boolean;
  /** The holder's own terms are still open. */
  readonly ownOpen: boolean;
  readonly main: DealResultOf["main"];
  readonly theirNotMet: DealResultOf["theirNotMet"];
} {
  const t = d.terms;
  if (t === undefined || t.length === 0)
    return {
      result:
        d.outcome === "held"
          ? "met"
          : d.outcome === "did_not_hold"
            ? "not_met"
            : d.outcome === "undecided"
              ? "open"
              : "not_evaluable",
      otherRuledMet: false,
      ownOpen: false,
      main: undefined,
      theirNotMet: undefined,
    };
  const r = dealResult(t);
  return {
    result: r.result,
    otherRuledMet: r.theirRuledMet,
    ownOpen: r.ownOpen,
    main: r.main,
    theirNotMet: r.theirNotMet,
  };
}

/** The card still reads the holder's own term as not yet due, the one case a later report of the holder's own can add to. */
function ownNotDue(t: readonly TermResult[] | undefined): boolean {
  return t?.find((x) => x.holder)?.status === "not_due";
}

const NO_SLOT: Slot = {
  state: "none",
  by: undefined,
  at: undefined,
  through: undefined,
  own: false,
};

/**
 * The owner's deals page (section 13) from the signed card and what the holder's own record adds (#843): one row per deal
 * the card counts (and each deal the record marks as sample), worded by the viewer from the card's own term results.
 */
function cardOwnerPage(f: {
  readonly input: unknown;
  readonly words: Record<string, string>;
  readonly surface: "neutral" | "product";
  readonly name: string;
  readonly obj: CardObject;
  readonly extras: ReadonlyMap<string, DealExtra>;
  readonly built: Instant;
  readonly checkedBy: string;
  readonly witnessBy: string | undefined;
  readonly witnessAt: Instant | undefined;
  /** capsulectl verify did not answer VALID for this card: the page says so and shows no rows (the card page's own gate). */
  readonly failed: boolean;
  readonly download: { readonly text: string; readonly file: string };
  readonly dealReport: CheckStatus | undefined;
  readonly owner: ReturnType<typeof readOwnerMembers>;
  readonly incomplete: boolean;
  readonly static: boolean;
}): RowsPageParts {
  const say = (
    key: string,
    values: Readonly<Record<string, string>> = {},
    ptr?: string,
    when?: string,
  ): string => {
    const text = f.words[key] ?? BASE[key];
    if (text === undefined)
      throw new Error(`history-view: no words for ${key}`);
    return markedWord(key, text, values, PLACEHOLDER, when, ptr);
  };
  const cardWitness: Slot =
    f.witnessBy !== undefined && f.witnessAt !== undefined
      ? {
          state: "passed",
          by: f.witnessBy,
          at: f.witnessAt,
          through: undefined,
          own: false,
        }
      : NO_SLOT;
  const rows: ReadDeal[] = [];
  const sources: string[] = [];
  // Newest first, as the rows page takes them (the demo gave them so); the page then groups ruled deals first.
  const deals = [...(f.obj.deals ?? [])].sort(
    (a, b) => b.agreed.ms - a.agreed.ms,
  );
  for (const d of deals) {
    const x = f.extras.get(d.id);
    const sample = x?.sample === true;
    if (!d.counted && !sample) continue;
    const { result, otherRuledMet, ownOpen, main, theirNotMet } = cardResult(d);
    const own = d.terms?.filter((t) => t.holder) ?? [];
    const settled = x?.settle !== undefined;
    // The ruling that names a deal ruled against or for the holder (chosen by rank in history-deal-result.ts, not by row order),
    // said as the ruling gave it, then its remedy.
    const remedyWord = (r: string | undefined): string =>
      r === "made" || r === "due" || r === "not_honoured"
        ? say(`card.row.remedy.${r}`)
        : "";
    const term = (holder: boolean): string =>
      say(holder ? "card.term.yours" : "card.term.theirs");
    const ruledLine =
      main === undefined
        ? undefined
        : say(
            main.value === "not_met" ? "card.row.ruled" : "card.row.ruled.met",
            {
              term: term(main.holder),
            },
          ) + remedyWord(main.remedy);
    const theirsMetLine = say("card.row.ruled.met", {
      term: say("card.term.theirs"),
    });
    // Every other line reads the page's rows: the card's term results less the other side's rulings, which are said as their own
    // lines (so a ruling on their term never picks the line of the holder's own). The rows go in a fixed order, so no order of
    // the card's rows can change which term a line names.
    // The row's line gives the reason for the result above it, never a final word the result does not carry (Sherlock2, #843):
    // a not-met deal says the term that decided it, an open one says why it is open (a term in dispute or in disagreement of
    // either side, else the card's open key), so an unmet term still `agreed_so_far` is not said as "not met" under "still open".
    const pageTerms = sortTerms(
      d.terms?.filter((t) => t.holder || t.status !== "ruled"),
    );
    const decided = (t: TermResult): boolean =>
      t.holder &&
      t.value === "not_met" &&
      (t.status === "agreed" ||
        t.status === "uncontested" ||
        t.status === "agreed_so_far");
    const lineTerms =
      d.terms === undefined || d.terms.length === 0
        ? pageTerms
        : result === "not_met"
          ? sortTerms(d.terms.filter(decided))
          : result === "open"
            ? pageTerms?.map((t) =>
                t.status === "agreed_so_far" ? { ...t, value: undefined } : t,
              )
            : pageTerms;
    const plain = cardRowLine(
      { ...d, terms: lineTerms },
      settled,
      say,
      "page_rows",
      d.terms?.length,
    ).line;
    // A deal that is not met says the term that decided it; their ruling met is then said beside it.
    const theirMetBeside = result === "not_met";
    const line =
      ruledLine ?? (otherRuledMet && !theirMetBeside ? theirsMetLine : plain);
    // The other side's rulings beside the line: met (unless it is the line itself), then not met.
    const theirWords = [
      ...(otherRuledMet && (ruledLine !== undefined || theirMetBeside)
        ? [theirsMetLine]
        : []),
      ...(theirNotMet === undefined
        ? []
        : [
            say("card.row.ruled", { term: say("card.term.theirs") }) +
              remedyWord(theirNotMet.remedy),
          ]),
    ];
    const amount = x?.amount ?? d.amount;
    const exact = x?.amount !== undefined || d.terms === undefined;
    const record = d.id.slice(0, 16);
    if (d.at !== undefined) sources.push(d.at);
    rows.push({
      kind: "deal",
      at: `/deals/${seg(d.id)}`,
      asked: "",
      outcome: "",
      askedWord: say(
        d.role === "bought" ? "card.row.bought" : "card.row.sold",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/role`,
      ),
      // Beneath their ruling met: the holder's own line while that term is open.
      termWord:
        ruledLine === undefined && otherRuledMet && ownOpen
          ? cardRowLine(
              {
                ...d,
                terms: sortTerms(own)?.map((t) =>
                  t.status === "agreed_so_far" ? { ...t, value: undefined } : t,
                ),
              },
              false,
              say,
              "holder_rows",
              d.terms?.length,
            ).line
          : undefined,
      theirWords: theirWords.length > 0 ? theirWords : undefined,
      liveWord:
        x?.live !== undefined && ownNotDue(d.terms)
          ? say("card.row.live", { status: say(`card.status.${x.live}`) })
          : undefined,
      outcomeWord: line,
      amount:
        amount !== undefined && (exact || amount.value !== "0")
          ? amount
          : undefined,
      floor: amount !== undefined && !exact && amount.value !== "0",
      counterparty: x?.counterparty,
      receipt: x?.receipt,
      opened: x?.opened ?? d.agreed,
      openedKnown: x?.opened !== undefined,
      last: x?.last ?? d.agreed,
      record,
      signed: d.bothHalves
        ? { ...NO_SLOT, state: "passed", by: "the other party", at: d.agreed }
        : NO_SLOT,
      // The holder's own time-stamp for the deal, else the card's witness for a deal it counts (a counted deal has its time,
      // SH 12; one still waiting for it is not a row here), as the demo's page gave every row the card's witness.
      witness:
        x?.witness ??
        (d.counted && !d.waiting && d.noWitnessTime !== true
          ? cardWitness
          : NO_SLOT),
      second: x?.countersigned ?? NO_SLOT,
      sample,
      result,
      otherSide: x?.otherSide,
      band: undefined,
    });
  }
  const real = rows.filter((x) => !x.sample);
  const checks: RowsPageParts["checks"] = [
    {
      id: "both_sides_signed",
      status:
        real.length > 0 && real.every((x) => x.signed.state === "passed")
          ? "pass"
          : "not_run",
    },
    {
      id: "witness",
      // The card's witness reads as this page's check only for the deals that carry it: a deal with no witness time does not.
      status:
        f.witnessBy !== undefined &&
        rows.some((x) => !x.sample && x.witness.state === "passed")
          ? "pass"
          : "not_run",
    },
  ];
  if (rows.some((x) => x.second.state === "passed"))
    checks.push({ id: "second_signature", status: "pass" });
  if (f.dealReport !== undefined)
    checks.push({ id: "deal_report", status: f.dealReport });
  if (f.failed) checks.push({ id: "card_verify", status: "fail" });
  // Every check that ran names who ran it and when: capsulectl verify, as the card's input names it, at the page's time
  // (the demo's page did the same for each check it ran).
  if (f.checkedBy !== "")
    for (const c of checks)
      if (c.status !== "not_run") {
        c.ranBy = f.checkedBy;
        c.ranAt = f.built;
      }
  return {
    fromCard: true,
    input: f.input,
    ranByFromChecked: true,
    // The rows are these card entries, with the holder's own record of them (what sample, slots each says).
    ...(sources.length === 0
      ? {}
      : {
          rowSources: [
            ...sources,
            ...(f.witnessBy !== undefined
              ? ["input:/machine/verify/witness"]
              : []),
            ...(isObj(f.input) && "deals" in f.input ? ["input:/deals"] : []),
          ],
        }),
    download: f.download,
    words: f.words,
    surface: f.surface,
    reader: "owner",
    isNode: false,
    node: undefined,
    name: f.name,
    site: f.owner.site,
    siteDemo: f.owner.siteDemo,
    disputes: f.owner.disputes,
    shareHref: f.owner.shareHref,
    incomplete: f.incomplete,
    audienceKind: "private",
    audienceFor: undefined,
    built: f.built,
    where: "builder",
    checkedBy: f.checkedBy,
    drawnWhere: "builder",
    outcome: "answered",
    refusedReason: undefined,
    picked: false,
    statedCoverage: undefined,
    producer: undefined,
    rows,
    chain: undefined,
    rowsShared: true,
    checks,
    periods: [],
    sharing: undefined,
    directory: undefined,
    period: undefined,
    options: f.static ? { static: true } : {},
  };
}

/** The card page's element tree, or every reason it is refused. */
function buildCardPage(
  r: Reader,
  o: Record<string, Json>,
  overlay: unknown,
  options: { readonly static?: boolean },
):
  | { readonly ok: true; readonly tree: HistoryElement }
  | { readonly ok: false; readonly reasons: readonly string[] } {
  // The deals page (#843) also takes what section 13's owner page says beyond the card: the seller, the disputes, a link to share
  // and the deal report's check.
  const allowed: readonly string[] =
    o["page"] === "deals"
      ? [...CARD_TOP, "disputes", "share", "deal_report", "incomplete"]
      : CARD_TOP;
  for (const k of Object.keys(o))
    if (!allowed.includes(k))
      r.refuse(`input.${k}`, "is not a member of a card page");
  if (o["kind"] !== "deal")
    r.refuse("input.kind", "a card page is a deal page");
  const surface =
    r.oneOf(o["surface"], "input.surface", ["neutral", "product"] as const) ??
    "neutral";
  const reader =
    r.oneOf(o["reader"], "input.reader", ["owner", "recipient"] as const) ??
    "recipient";
  let words: Record<string, string> = {};
  if (overlay !== undefined) {
    if (surface !== "product")
      r.refuse("overlay", "a neutral page takes no overlay");
    else words = readOverlay(r, overlay);
  }
  // #843: the owner's own page drawn as the owner's deals page (section 13) from the signed card and what the holder's own
  // record adds, not as the card page. Only the holder's own page has it; the card page itself is unchanged.
  const dealsPage =
    "page" in o &&
    r.oneOf(o["page"], "input.page", ["deals"] as const) === "deals";
  if (dealsPage && reader !== "owner")
    r.refuse("input.page", "is only for the holder's own page");
  // The holder's name is the reader's own record's (#707): a card someone was sent may come with none, the page then says the
  // card's signing key instead; the holder's own page is always named.
  const ho =
    "holder" in o || reader === "owner"
      ? r.object(
          o["holder"],
          "input.holder",
          dealsPage
            ? ["name", "listed_name", "listed_key", "site", "demo"]
            : ["name", "listed_name", "listed_key"],
          [],
        )
      : undefined;
  const name =
    ho && "name" in ho
      ? r.string(ho["name"], "input.holder.name", 200)
      : undefined;
  if (reader === "owner" && ho && !("name" in ho))
    r.refuse("input.holder.name", "is missing");
  // #923: a listing's name heads a card someone was sent, and nothing else; the holder's own page is always named.
  let listedName: string | undefined;
  if (ho && "listed_name" in ho) {
    if (reader === "owner")
      r.refuse(
        "input.holder.listed_name",
        "is only for a card someone was sent",
      );
    else
      listedName = r.string(ho["listed_name"], "input.holder.listed_name", 200);
  }
  // #1090: the key that listing names, for the key line; the page compares it with the card's own signing key.
  let listedKey: string | undefined;
  if (ho && "listed_key" in ho) {
    if (reader === "owner")
      r.refuse(
        "input.holder.listed_key",
        "is only for a card someone was sent",
      );
    else if (!("listed_name" in ho))
      r.refuse("input.holder.listed_key", "needs input.holder.listed_name");
    else {
      listedKey = r.string(ho["listed_key"], "input.holder.listed_key", 64);
      if (listedKey !== undefined && !HEX64.test(listedKey))
        r.refuse("input.holder.listed_key", "is not 64 lowercase hex");
    }
  }
  // What section 13's owner page says beyond the card (#692), read as the rows page reads it; refused unless this is the deals page.
  const ownerMembers = readOwnerMembers(
    r,
    o,
    ho,
    (path) => {
      if (dealsPage) return true;
      r.refuse(path, "is only for the owner's deals page");
      return false;
    },
    (path, v) => {
      if (v === undefined || ATTR_VALUE.test(v)) return true;
      r.refuse(path, "holds a <, >, double quote or no-break space");
      return false;
    },
  );
  const dealReport =
    "deal_report" in o
      ? r.oneOf(o["deal_report"], "input.deal_report", [
          "pass",
          "fail",
          "not_run",
        ] as const)
      : undefined;
  // evidencebook#2597: the holder knows the card leaves deals out, or counts one by an older state.
  let incomplete = false;
  if (dealsPage && "incomplete" in o) {
    if (o["incomplete"] !== true) r.refuse("input.incomplete", "is not true");
    else incomplete = true;
  }
  const au = r.object(o["audience"], "input.audience", ["kind"], ["kind"]);
  const audience = au
    ? r.oneOf(au["kind"], "input.audience.kind", ["private", "shared"] as const)
    : undefined;
  if (reader === "owner" && audience !== undefined && audience !== "private")
    r.refuse("input.audience.kind", "the holder's own page is private");
  if (reader === "recipient" && audience !== undefined && audience !== "shared")
    r.refuse("input.audience.kind", "a card someone was sent is shared");
  const built = r.time(o["built_at"], "input.built_at") ?? EPOCH;
  const ck = r.object(
    o["checked"],
    "input.checked",
    ["where", "by", "readers_own"],
    ["where", "by"],
  );
  let checkedBy: string | undefined;
  let readersOwn = false;
  if (ck) {
    if ("readers_own" in ck) {
      if (ck["readers_own"] !== true)
        r.refuse("input.checked.readers_own", "is not true");
      else if (reader !== "recipient")
        r.refuse(
          "input.checked.readers_own",
          "is only for a card someone was sent",
        );
      else readersOwn = true;
    }
    r.oneOf(ck["where"], "input.checked.where", ["builder"] as const);
    checkedBy = r.string(ck["by"], "input.checked.by", 200);
  }
  if (!Array.isArray(o["rows"]) || o["rows"].length > 0)
    r.refuse(
      "input.rows",
      "must be empty: a card page reads its rows from its object",
    );
  if (!Array.isArray(o["checks"]) || o["checks"].length > 0)
    r.refuse(
      "input.checks",
      "must be empty: a card page shows capsulectl verify's checks",
    );
  const sample =
    "sample" in o ? r.count(o["sample"], "input.sample") : undefined;
  let sampleSplit: SampleSplit | undefined;
  if ("sample_outcomes" in o) {
    const so = r.object(
      o["sample_outcomes"],
      "input.sample_outcomes",
      ["held", "did_not_hold", "undecided"],
      ["held", "did_not_hold", "undecided"],
    );
    const held = so
      ? r.count(so["held"], "input.sample_outcomes.held")
      : undefined;
    const didNotHold = so
      ? r.count(so["did_not_hold"], "input.sample_outcomes.did_not_hold")
      : undefined;
    const undecided = so
      ? r.count(so["undecided"], "input.sample_outcomes.undecided")
      : undefined;
    if (sample === undefined)
      r.refuse("input.sample_outcomes", "needs input.sample");
    else if (
      held !== undefined &&
      didNotHold !== undefined &&
      undecided !== undefined
    ) {
      if (held + didNotHold + undecided !== sample)
        r.refuse("input.sample_outcomes", "does not add up to input.sample");
      else sampleSplit = { held, didNotHold, undecided };
    }
  }

  // The object and capsulectl verify's answer on it.
  const mo = r.object(
    o["machine"],
    "input.machine",
    ["file", "text", "verify"],
    ["file", "text", "verify"],
  );
  const file = mo ? r.string(mo["file"], "input.machine.file", 160) : undefined;
  if (file !== undefined && !FILE_JSON.test(file))
    r.refuse("input.machine.file", "is not a plain .json file name");
  const text = mo
    ? r.string(mo["text"], "input.machine.text", 16_000_000)
    : undefined;
  const vo = mo
    ? r.object(
        mo["verify"],
        "input.machine.verify",
        ["verdict", "bundle_digest", "checks", "witness"],
        ["verdict", "bundle_digest", "checks"],
      )
    : null;
  const verdict = vo
    ? r.oneOf(vo["verdict"], "input.machine.verify.verdict", [
        "VALID",
        "INVALID",
      ] as const)
    : undefined;
  const digest = vo
    ? r.string(vo["bundle_digest"], "input.machine.verify.bundle_digest", 64)
    : undefined;
  if (digest !== undefined && !HEX64.test(digest))
    r.refuse("input.machine.verify.bundle_digest", "is not 64 lowercase hex");
  if (text !== undefined && digest !== undefined && sha256Hex(text) !== digest)
    r.refuse(
      "input.machine.text",
      "is not the bundle capsulectl verify answered for (its SHA-256 is not the bundle_digest)",
    );
  const proof: Record<string, "pass" | "fail" | "withheld"> = {};
  const cko = vo
    ? r.object(
        vo["checks"],
        "input.machine.verify.checks",
        [...PROOF_CHECKS, "witnesses"],
        [],
      )
    : null;
  if (cko)
    for (const [k, v] of Object.entries(cko)) {
      const s = r.oneOf(v, `input.machine.verify.checks.${k}`, [
        "pass",
        "fail",
        "withheld",
      ] as const);
      if (s) proof[k] = s;
    }
  let witnessBy: string | undefined;
  let witnessAt: Instant | undefined;
  if (vo && "witness" in vo) {
    const wo = r.object(
      vo["witness"],
      "input.machine.verify.witness",
      ["by", "at"],
      ["by", "at"],
    );
    witnessBy = wo
      ? r.string(wo["by"], "input.machine.verify.witness.by", 200)
      : undefined;
    witnessAt = wo
      ? r.time(wo["at"], "input.machine.verify.witness.at")
      : undefined;
  }
  if (proof["witnesses"] === "pass" && witnessAt === undefined)
    r.refuse(
      "input.machine.verify.witness",
      "is missing (a passed witness check names its witness and time)",
    );
  if (proof["witnesses"] !== "pass" && vo && "witness" in vo)
    r.refuse(
      "input.machine.verify.witness",
      "is only for a passed witness check",
    );

  const obj =
    text !== undefined
      ? readCardObject(
          r,
          text,
          verdict === "VALID" && proof["producer_signatures"] !== "fail",
        )
      : undefined;
  // A sent card that verified draws its received disputes (#900), so one whose tally does not read is refused rather
  // than drawn as if it had none; the owner's page and a card that did not verify draw no dispute line.
  if (
    obj?.disputesBad !== undefined &&
    reader === "recipient" &&
    verdict === "VALID"
  )
    r.refuse("input.machine.text", obj.disputesBad);
  if (obj && reader === "recipient" && obj.deals !== undefined)
    r.refuse(
      "input.machine.text",
      "carries the holder's deal entries; a card someone was sent never does",
    );
  if (obj && reader === "owner" && obj.deals === undefined)
    r.refuse(
      "input.machine.text",
      "carries no deal entries; the holder's own page is drawn from its own copy",
    );

  // What the holder's own book adds per deal.
  const extras = new Map<string, DealExtra>();
  if ("deals" in o) {
    if (reader !== "owner")
      r.refuse("input.deals", "is only for the holder's own page");
    const dm = r.object(
      o["deals"],
      "input.deals",
      obj?.deals?.map((d) => d.id) ?? [],
      [],
    );
    if (dm)
      for (const [id, v] of Object.entries(dm)) {
        const path = `input.deals.${id}`;
        const e = r.object(
          v,
          path,
          [
            "item",
            "counterparty",
            "other_side",
            "live",
            "opened_at",
            "last_at",
            "sample",
            "amount",
            "recorded",
            "time_stamped",
            "countersigned",
            "receipt",
            "settle",
          ],
          [],
        );
        if (!e) continue;
        const settleObj =
          "settle" in e
            ? r.object(
                e["settle"],
                `${path}.settle`,
                ["record", "digest"],
                ["record", "digest"],
              )
            : undefined;
        const settleRecord = settleObj
          ? r.string(settleObj["record"], `${path}.settle.record`, 200)
          : undefined;
        const settleDigest = settleObj
          ? r.string(settleObj["digest"], `${path}.settle.digest`, 64)
          : undefined;
        if (settleDigest !== undefined && !HEX64.test(settleDigest))
          r.refuse(
            `${path}.settle.digest`,
            "is not a SHA-256 in lower-case hex",
          );
        const receipt =
          "receipt" in e
            ? r.string(e["receipt"], `${path}.receipt`, 160)
            : undefined;
        if (receipt !== undefined && !FILE_HTML.test(receipt))
          r.refuse(`${path}.receipt`, "is not a plain .html file name");
        if ("opened_at" in e !== "last_at" in e)
          r.refuse(path, "gives opened_at and last_at together or neither");
        const cited =
          "other_side" in e
            ? readOtherSide(r, e["other_side"], `${path}.other_side`)
            : undefined;
        // The row names the deal by its first 16 characters; the statement must cite exactly that record to be drawn.
        if (cited !== undefined && cited.record !== id.slice(0, 16))
          r.refuse(
            `${path}.other_side.record`,
            "is not this deal's own record",
          );
        const isSample =
          "sample" in e
            ? r.bool(e["sample"], `${path}.sample`) === true
            : false;
        if ("live" in e && isSample)
          r.refuse(`${path}.live`, "is not for a sample deal");
        // A report can only add to a card that still reads the holder's own term as not due; anything else the card's word stands.
        if (
          "live" in e &&
          !ownNotDue(obj?.deals?.find((d) => d.id === id)?.terms)
        )
          r.refuse(
            `${path}.live`,
            "is only for a deal whose own term the card still reads as not due",
          );
        if (isSample && ("counterparty" in e || "other_side" in e))
          r.refuse(
            path,
            "names a counterparty or the other side for a sample deal",
          );
        extras.set(id, {
          at: `input:/deals/${seg(id)}`,
          item:
            "item" in e ? r.string(e["item"], `${path}.item`, 300) : undefined,
          counterparty:
            "counterparty" in e
              ? r.string(e["counterparty"], `${path}.counterparty`, 200)
              : undefined,
          otherSide: cited,
          live:
            "live" in e
              ? r.oneOf(e["live"], `${path}.live`, [
                  "agreed_so_far",
                  "waiting",
                ] as const)
              : undefined,
          opened:
            "opened_at" in e
              ? r.time(e["opened_at"], `${path}.opened_at`)
              : undefined,
          last:
            "last_at" in e
              ? r.time(e["last_at"], `${path}.last_at`)
              : undefined,
          sample: isSample,
          amount:
            "amount" in e
              ? readAmount(
                  r,
                  e["amount"],
                  `${path}.amount`,
                  `input:/deals/${seg(id)}/amount`,
                )
              : undefined,
          recorded:
            "recorded" in e
              ? readSlot(
                  r,
                  e["recorded"],
                  `${path}.recorded`,
                  false,
                  false,
                  `/deals/${seg(id)}/recorded`,
                )
              : undefined,
          witness:
            "time_stamped" in e
              ? readSlot(
                  r,
                  e["time_stamped"],
                  `${path}.time_stamped`,
                  true,
                  false,
                  `/deals/${seg(id)}/time_stamped`,
                )
              : undefined,
          countersigned:
            "countersigned" in e
              ? readSlot(
                  r,
                  e["countersigned"],
                  `${path}.countersigned`,
                  true,
                  false,
                  `/deals/${seg(id)}/countersigned`,
                )
              : undefined,
          receipt,
          settle:
            settleRecord !== undefined && settleDigest !== undefined
              ? { record: settleRecord, digest: settleDigest }
              : undefined,
        });
      }
  }

  if (
    obj &&
    sample !== undefined &&
    sampleSplit &&
    (sample > obj.outcomes.of ||
      sampleSplit.held > obj.outcomes.held ||
      sampleSplit.didNotHold > obj.outcomes.didNotHold ||
      sampleSplit.undecided > obj.outcomes.undecided)
  )
    r.refuse("input.sample_outcomes", "is more than the card counts");
  if (
    r.reasons.length > 0 ||
    !obj ||
    (reader === "owner" && name === undefined)
  )
    return {
      ok: false,
      reasons: r.reasons.length > 0 ? r.reasons : ["input: no card"],
    };
  if (dealsPage)
    return drawRowsPage(
      cardOwnerPage({
        input: o,
        words,
        surface,
        name: name ?? "",
        obj,
        extras,
        built,
        checkedBy: checkedBy ?? "",
        witnessBy,
        witnessAt,
        failed: verdict !== "VALID",
        download: { text: text ?? "", file: file ?? "" },
        dealReport:
          "deal_report" in o
            ? (dealReport as CheckStatus | undefined)
            : undefined,
        owner: ownerMembers,
        incomplete,
        static: options.static === true,
      }),
    );
  const parts = drawCardParts({
    v3: true,
    owner: reader === "owner",
    words,
    name,
    listedName,
    listedKey,
    obj,
    extras,
    sample,
    sampleSplit,
    failed: verdict !== "VALID",
    machine: {
      text: text ?? "",
      file: file ?? "",
      verdict: verdict ?? "",
      digest: digest ?? "",
      proof,
      witnessBy,
      witnessAt,
      built,
      checkedBy: checkedBy ?? "",
      readersOwn,
    },
  });
  const owner = reader === "owner";
  const tree = el(
    "section",
    {
      class: "cv-history cvh-card",
      "data-history": "view",
      "data-kind": "deal",
      "data-surface": surface,
      "data-perspective": owner ? "yours" : "theirs",
      "data-verdict": parts.failed ? "failed" : "pass",
      // The card page wears the owner page's look (#713 step 8b): paper, one column, the outcome as a centred card.
      "data-layout": "card",
    },
    // The v3 header row: the title on the left, the copy line (tag, SHARED chip, as-of) on the right.
    el(
      "div",
      { class: "cvh-top", "data-surface": "header" },
      parts.header,
      parts.asOfBar,
    ),
    // The shared order (#448): verdict (the hero), facts (the deals), trust (one line, then what this does not
    // show), then the one Technical details disclosure, and the footer. The tiles and badges follow the verdict
    // (#556 H1).
    el(
      "div",
      { class: "cvh-main" },
      // The outcome card (8a's): the seal above the count line, then the tiles and the stamps inside the same card.
      el(
        "section",
        { class: "cvh-outcome" },
        // The seal's words: shown on a card someone was sent, so a sighted buyer reads "Didn't go as agreed" too, not
        // only the red count (#910); the holder's own card keeps them for screen readers, as its deals page does.
        parts.moodWords !== null
          ? el(
              "p",
              owner
                ? { class: "cvh-sr" }
                : { class: "cvh-mood-words", "data-history": "outcome-words" },
              parts.moodWords,
            )
          : null,
        parts.hero,
        parts.tiles,
        // #2449 H7: the status line carries its own title, so no "Backed by" label sits over it.
        parts.badges,
        // H8 (#2422): the mascot is small and sits below the figures, away from the performance headline, so it cannot
        // read as the operator vouching for what the card counts.
        parts.mood !== ""
          ? el(
              "div",
              { class: "cvh-mascot", "data-history": "mascot" },
              sealSvg(parts.mood, 44),
            )
          : null,
      ),
      // H10 (#2422): the disputes are their own block, so at 1280 px they sit in the second column beside the summary.
      parts.disputes,
      parts.rows,
      ...(parts.checks !== null
        ? [parts.checks]
        : [parts.trust, parts.notProven]),
    ),
    el(
      "div",
      { class: "cvh-wide" },
      parts.checks !== null ? null : parts.technical,
      parts.footer,
    ),
  );
  return { ok: true, tree };
}

/** What the caller's page shows beside the card: capsulectl verify's answer and the object's bytes. */
interface MachineFrame {
  readonly text: string;
  readonly file: string;
  readonly verdict: string;
  readonly digest: string;
  readonly proof: Readonly<Record<string, "pass" | "fail" | "withheld">>;
  readonly witnessBy: string | undefined;
  readonly witnessAt: Instant | undefined;
  readonly built: Instant;
  /** `checked.by`: who ran the checks, as the input names it. */
  readonly checkedBy: string;
  /** `checked.readers_own`: the reader's own agent ran them, so a pass is "your verifier's answer" (#872). */
  readonly readersOwn?: boolean;
}

/** What the module's page shows beside the card: the checks this page ran on it (history-view-module.ts). */
export interface ModuleFrame {
  readonly state:
    | "card"
    | "refused"
    | "unreadable"
    | "unknown_version"
    | "unverified"
    | "signature_failed";
  readonly signature: {
    readonly status: "PASS" | "FAIL" | "NOT_PRESENT" | "NOT_CHECKED";
    readonly key: string | null;
  };
  readonly properties: Readonly<Record<string, string>> | undefined;
  readonly fails: readonly string[];
  readonly skipped: readonly string[];
  readonly held:
    | {
        readonly policy: boolean;
        readonly as_of: boolean;
        readonly deals: boolean;
      }
    | undefined;
  readonly witness:
    | {
        readonly status: string;
        readonly shown: boolean;
        readonly witness?: string;
        readonly at?: number | null;
      }
    | undefined;
  readonly registration:
    | {
        readonly status: string;
        readonly shown: boolean;
        readonly service?: string;
        readonly at?: number | null;
      }
    | undefined;
}

/**
 * One card page's inputs: the card object and either the caller's
 * `machine` (the shaped-input page) or the module's checks. A module page has
 * no holder name (no sealed record holds one, evidencebook#1031).
 */
interface CardFrame {
  readonly owner: boolean;
  readonly words: Readonly<Record<string, string>>;
  readonly name: string | undefined;
  /** The holder's name as its listing gives it (#923): the heading only, where `name` is absent. */
  readonly listedName?: string | undefined;
  readonly listedKey?: string | undefined;
  readonly obj: CardObject;
  readonly extras: ReadonlyMap<string, DealExtra>;
  readonly sample: number | undefined;
  readonly sampleSplit?: SampleSplit | undefined;
  /** No counts are drawn. */
  readonly failed: boolean;
  readonly machine?: MachineFrame;
  readonly module?: ModuleFrame;
  /** The card page in the v3 look (#713 step 8b): one Checks card holds the checks, the trust line, what the page does not show and Technical details. */
  readonly v3?: boolean;
}

/** The card page's parts; the caller's page and the module place them. */
interface CardParts {
  readonly failed: boolean;
  readonly header: HistoryElement | null;
  readonly asOfBar: HistoryElement | null;
  readonly tiles: HistoryElement | null;
  readonly badges: HistoryElement | null;
  readonly hero: HistoryElement;
  readonly rows: HistoryElement | null;
  readonly trust: HistoryElement | null;
  readonly notProven: HistoryElement;
  readonly technical: HistoryElement;
  readonly footer: HistoryElement | null;
  /** The seal's mood from the card's own counts ("" draws no seal), the rule step 8a's owner page uses (#713 step 8b). */
  readonly mood: string;
  /** The seal's meaning for a reader who cannot see it (null with no seal, or on a failed card, as the owner page's failed branch). */
  readonly moodWords: HistoryElement | string | null;
  /** The disputes received, a block of its own beside the summary at desktop width (#2422 H10). */
  readonly disputes: HistoryElement | null;
  /** The v3 Checks card (only when the frame asks for it): the parts it holds are then not drawn on their own. */
  readonly checks: HistoryElement | null;
}

/**
 * Whether an input's name for who ran a check names anybody: not one with nothing visible, and not one with a
 * direction control, which could reorder the words after it (#1235).
 */
function namesSomeone(by: string): boolean {
  return (
    /[^\s\p{Cf}\p{Default_Ignorable_Code_Point}]/u.test(by) &&
    !/\p{Bidi_Control}/u.test(by)
  );
}

function drawCardParts(f: CardFrame): CardParts {
  const { owner, words, name, obj, extras, sample, failed } = f;
  // Whose verifier answered: the reader's own, or somebody else's report.
  const ownRun = owner || f.machine?.readersOwn === true;
  // #2422 H5 (Sherlock's ruling, option 1): the headline and every metric draw the signed file's own totals, so a
  // person and an agent reading the download reach the same numbers. The caller's sample count and split are only
  // labelled (one line, which says the file does not mark which deals they are); nothing is computed with them taken out.
  const sampleN = sample ?? 0;
  const real = obj.outcomes;

  const m = f.machine;
  const mod = f.module;
  // The caller's page's own inputs; on a module page they are absent and the
  // parts that read them are not placed.
  const proof: Readonly<Record<string, "pass" | "fail" | "withheld">> =
    m?.proof ?? {};
  const witnessBy = m?.witnessBy;
  const witnessAt = m?.witnessAt;
  const digest = m?.digest;
  const verdict = m?.verdict;
  const file = m?.file;
  const nameV = name === undefined ? "" : inputText("/holder/name", name);
  // A count read from the card, with its source.
  const cnt = (
    k: "of" | "held" | "didNotHold" | "undecided",
    n: number,
  ): string => {
    const text = grouped(String(n));
    const ref = obj.refs?.[k];
    return ref === undefined ? text : markedDerived("grouped", [ref], text);
  };
  const shopV = (k: "shopCount" | "shopOf", n: number): string => {
    const ref = obj.refs?.[k];
    return ref === undefined
      ? grouped(String(n))
      : markedDerived("grouped", [ref], grouped(String(n)));
  };
  // Under /6 (SH 15.3, 15.4): the counts by kind, each beside its total, as one sentence of the viewer's own words
  // each (see kindNotes); no figure is a share. Hidden when the page sets sample
  // deals apart, as the shop line is: the figures are the whole card's.
  const kindNum = (ref: string, n: number): string => {
    const r = obj.refs?.[ref];
    return r === undefined
      ? grouped(String(n))
      : markedDerived(
          r.includes(" ") ? "sum" : "grouped",
          [r],
          grouped(String(n)),
        );
  };
  // Each line is one sentence of the viewer's own words with every count beside its total (Sherlock2's wording for the
  // /6 card, #1561); the holder's own page says "you" where the shared copy says "the holder", as the shop line does.
  // Said once on a page that prints a count of disputes, after the last one (actionstate#3792): under the received
  // disputes when the page has that line, else after the counts by kind.
  const takenInOnly = (): HistoryElement =>
    el(
      "p",
      { class: "cvh-hero-note", "data-history": "disputes-taken-in-only" },
      say("disputes.taken_in_only"),
    );
  const kindNotes = (): HistoryElement[] => {
    const k = obj.kinds;
    if (k === undefined) return [];
    const line = (
      name: string,
      key: string,
      values: Record<string, string>,
      who = true,
    ): HistoryElement =>
      el(
        "p",
        { class: "cvh-hero-note", "data-history": `kind-${name}` },
        say(who ? `${key}.${owner ? "own" : "shared"}` : key, values),
      );
    const r = k.returns;
    const d = k.deliveries;
    const c = k.conditionClaims;
    const retOf = kindNum("retOf", r.of);
    const op = k.outsidePayment;
    return [
      // SH 18: said above the counts by kind; no outside record is never said as a failed payment.
      ...(k.selfReported
        ? [line("self-reported", "card.kind.self_reported", {}, false)]
        : []),
      ...(k.business
        ? [line("holder-business", "card.kind.holder_business", {})]
        : []),
      ...(op === undefined
        ? []
        : [
            line("outside-payment", "card.kind.outside_payment", {
              settled: kindNum("opSettled", op.settled),
              none: kindNum("opNone", op.none),
              of: kindNum("opOf", op.of),
            }),
          ]),
      line("returns", "card.kind.returns", {
        of: retOf,
        both: kindNum("retBoth", r.both),
        buyer_only: kindNum("retBuyer", r.buyerOnly),
        seller_only: kindNum("retSeller", r.sellerOnly),
      }),
      line(
        "returns-used-both",
        "card.kind.returns.used_both",
        { used_both: kindNum("retUsed", r.usedBoth), of: retOf },
        false,
      ),
      line(
        "returns-condition-differs",
        "card.kind.returns.condition_differs",
        {
          condition_differs: kindNum("retDiffers", r.conditionDiffers),
          of: retOf,
        },
        false,
      ),
      line("condition-claims", "card.kind.condition_claims", {
        raised: kindNum("ccRaised", c.raised),
        claims: kindNum("ccOf", c.of),
        lost: kindNum("ccLost", c.lost),
      }),
      ...(k.rulings === undefined
        ? []
        : [
            line(
              "rulings",
              "card.kind.rulings",
              {
                final: kindNum("rulFinal", k.rulings.final),
                provisional: kindNum("rulProvisional", k.rulings.provisional),
                ruled: kindNum(
                  "rulAll",
                  k.rulings.final + k.rulings.provisional,
                ),
              },
              false,
            ),
            line("claim-final", "card.kind.claim_final", {}),
          ]),
      ...(k.unanswered === undefined
        ? []
        : [
            line("unanswered", "card.kind.unanswered", {
              count: kindNum("unCount", k.unanswered.count),
              waiting: kindNum("unWaiting", k.unanswered.waiting),
              of: kindNum("unOf", k.unanswered.of),
            }),
          ]),
      ...(k.agreedForums === undefined
        ? []
        : [
            line(
              "agreed-forums",
              "card.kind.agreed_forums",
              Object.fromEntries(
                AGREED_FORUMS.map((m) => [
                  m,
                  kindNum(`af:${m}`, k.agreedForums![m]),
                ]),
              ),
            ),
          ]),
      line("deliveries", "card.kind.deliveries", {
        of: kindNum("delOf", d.of),
        confirmed_by_buyer: kindNum("delConfirmed", d.confirmedByBuyer),
        seller_only: kindNum("delSeller", d.sellerOnly),
        other: kindNum("delOther", d.other),
      }),
      line(
        "kind-not-stated",
        "card.kind.kind_not_stated",
        {
          count: kindNum("knsCount", k.kindNotStated.count),
          of: kindNum("knsOf", k.kindNotStated.of),
        },
        false,
      ),
      ...(failed || disputesLine() === null ? [takenInOnly()] : []),
    ];
  };
  const slotNum = (s: Slot, which: "k" | "n"): string =>
    s.src === undefined || s.through === undefined
      ? String(s.through?.[which])
      : inputText(
          `${s.src.slice("input:".length)}/through/${which}`,
          String(s.through[which]),
        );
  const slotBy = (s: Slot | undefined): string =>
    s?.by === undefined
      ? ""
      : s.src === undefined
        ? s.by
        : inputText(`${s.src.slice("input:".length)}/by`, s.by);
  // The card's signer key, shortened; a module page's key has no pointer here.
  const keyV = (key: string): string =>
    mod === undefined && obj.refs?.["keyId"] !== undefined && key === obj.keyId
      ? markedDerived("short8_4", [obj.refs["keyId"]], short(key))
      : short(key);
  const amountV = (a: Amount): string =>
    a.at === undefined
      ? amountText(a)
      : markedDerived("amount", [a.at], amountText(a));

  const say = (
    key: string,
    values: Readonly<Record<string, string>> = {},
    /** A token word: the source whose value the key ends in. */
    ptr?: string,
    /** The state a picked phrase is chosen by: the source it is read from. */
    when?: string,
  ): string => {
    const t = words[key] ?? BASE[key];
    if (t === undefined) throw new Error(`history-view: no words for ${key}`);
    return markedWord(key, t, values, PLACEHOLDER, when, ptr);
  };
  const plural = (
    key: string,
    n: number,
    values: Record<string, string> = {},
    nText: string = grouped(String(n)),
  ): string =>
    say(`${key}.${n === 1 ? "one" : "other"}`, {
      n: nText,
      ...values,
    });
  const short = (id: string): string =>
    id.length > 16 ? `${id.slice(0, 8)}…${id.slice(-4)}` : id;
  // A time the scripted page rewrites into the reader's zone.
  const time = (t: Instant): HistoryElement =>
    el(
      "time",
      { datetime: new Date(t.ms).toISOString(), "data-time": "minute" },
      minuteOf(t),
    );
  // Who signed the card, and what that shows. The caller's page takes
  // capsulectl verify's signature check; the module's page its own
  // (readerCardSignature, the root record's strict verdict).
  const sig: "pass" | "fail" | "absent" | "none" = m
    ? (m.proof["producer_signatures"] ?? "absent") === "pass"
      ? "pass"
      : m.proof["producer_signatures"] === "fail"
        ? "fail"
        : "absent"
    : mod?.signature.status === "PASS"
      ? "pass"
      : mod?.signature.status === "FAIL"
        ? "fail"
        : mod?.signature.status === "NOT_PRESENT"
          ? "none"
          : "absent";
  const signerKey =
    mod?.signature.status === "PASS" && mod.signature.key !== null
      ? mod.signature.key
      : obj.keyId;
  // #1090: the key line says the key is the listing's only where the signature passed and the keys are equal in full.
  const namesListing =
    sig === "pass" &&
    f.listedName !== undefined &&
    // One key in either hex case: a card may carry its key_id in upper case and still verify.
    f.listedKey === signerKey.toLowerCase();
  // Header: title, tag, download (the caller's page only: on a module page
  // the core runtime draws the page's title and the bundle's download).
  const download = m
    ? el(
        "a",
        {
          class: "cvh-button",
          href: `data:application/json;charset=utf-8,${encodeURIComponent(m.text)}`,
          download: m.file,
          "data-history": "download",
        },
        say(owner ? "card.download.private" : "card.download"),
      )
    : null;
  const header = !m
    ? null
    : el(
        "header",
        { class: "cvh-header", "data-history": "header" },
        el(
          "h1",
          { class: "cvh-title" },
          name !== undefined
            ? say("card.title.named", { name: nameV })
            : // #923 (Sherlock2, u705): a listing's name, said to be the listing's and not checked; with no
              // name of the reader's own, a card whose signature check failed keeps "History card", so a forged card
              // never gets a listing's name.
              f.listedName !== undefined && !owner && sig !== "fail"
              ? say("card.title.listed", {
                  name: inputText("/holder/listed_name", f.listedName),
                })
              : say(owner ? "card.title" : "card.module.title"),
        ),
        el(
          "p",
          { class: "cvh-tags" },
          el(
            "span",
            { class: "cvh-tag", "data-audience": owner ? "private" : "shared" },
            say(owner ? "card.tag.private" : "card.tag.shared"),
          ),
          // A card someone was sent with no name to give (the sealed card names no one; a name comes only from the reader's own
          // record) says whose key signed it, "Signed by" only where the signature check passed (#707).
          !owner && signerKey !== ""
            ? el(
                "span",
                {
                  // The line that carries a listing's name (up to 200 characters, maybe no space) also takes the
                  // existing small slate rule that wraps anywhere, so the stylesheet and its pin stay as they are.
                  class: namesListing
                    ? "cvh-signer cvh-seller-site"
                    : "cvh-signer",
                  "data-history": "signer",
                },
                name !== undefined
                  ? // H6 (#2422): the seller's name beside the key it is bound to, and what is not confirmed: the signed card
                    // carries no holder name, so the name is this page's own record, never the file's.
                    say(
                      sig === "pass"
                        ? "card.signer.named.pass"
                        : "card.signer.named",
                      { key: keyV(signerKey), name: nameV },
                    )
                  : namesListing
                    ? say(
                        "card.module.signer.listed",
                        {
                          key: keyV(signerKey),
                          name: inputText("/holder/listed_name", f.listedName),
                        },
                        undefined,
                        "input:/holder/listed_key",
                      )
                    : say(
                        sig === "pass"
                          ? "card.module.signer"
                          : "card.module.signer.named",
                        { key: keyV(signerKey) },
                      ),
              )
            : null,
          // A card someone was sent also wears the round SHARED stamp (#481).
          owner
            ? null
            : el(
                "span",
                { class: "cvh-shared-stamp", "data-stamp": "shared" },
                say("card.stamp.shared"),
              ),
          // H4 (#2422): the one persistent sample label, wherever the page's input marks sample deals.
          sampleN > 0
            ? el(
                "span",
                {
                  class: "cvh-shared-stamp cvh-sample-stamp",
                  "data-stamp": "sample",
                },
                say("card.sample.label"),
              )
            : null,
          download,
        ),
      );

  // A sent card's received disputes (#900, Steven's ruling A, Sherlock2's words): one line under the counts, read from
  // the card's own tally and never computed: the total, then each outcome it counts in parentheses (the adverse one
  // first), and no deal count, since one deal can carry several disputes. A card with none, the holder's own page and a
  // failed card draw none. Raised disputes are the holder's own actions, not a signal about them, and are not drawn.
  // Where sample deals are mixed in and not split out, the tally cannot be split from them either, so, as for the
  // outcome counts, a notice says the counts are not shown (Sherlock2, ops u571).
  const disputesLine = (): HistoryElement | null => {
    const d = obj.disputesReceived;
    if (owner || d === undefined || d.of === 0) return null;
    const attrs = {
      class: "cvh-hero-note",
      "data-history": "disputes-received",
    };
    const num = (
      k:
        | DisputeOutcome
        | "of"
        | `${(typeof RULED)[number]}_${"final" | "provisional"}`,
      n: number,
    ): string => {
      const ref = obj.refs?.[`dr:${k}`];
      const text = grouped(String(n));
      return ref === undefined
        ? text
        : markedDerived(ref.includes(" ") ? "sum" : "grouped", [ref], text);
    };
    const named = (k: string): string =>
      name === undefined ? `${k}.unnamed` : k;
    return el(
      "p",
      attrs,
      say("card.disputes.received", { n: num("of", d.of) }) +
        DISPUTE_OUTCOMES.filter((k) => d[k] > 0)
          .map((k) => {
            const said = say(
              k === "against" || k === "for"
                ? named(`card.disputes.${k}`)
                : `card.disputes.${k}`,
              { n: num(k, d[k]), name: nameV },
            );
            const split = d.finality?.[k];
            // A provisional ruling is never shown as decided (SH 16): both parts, a 0 included.
            if (split === undefined) return said;
            const ruled = k as (typeof RULED)[number];
            return (
              said +
              say("card.disputes.finality", {
                final: num(`${ruled}_final`, split.final),
                provisional: num(`${ruled}_provisional`, split.provisional),
              })
            );
          })
          .join(say("card.disputes.sep")) +
        say("card.disputes.end") +
        // H3 (#2422): the deal counts and the dispute tally are two separate tallies of the file, so a reader is told
        // how a count of deals that met their terms and a ruling against the holder can both stand.
        say("card.disputes.separate"),
    );
  };

  // #2449 H9: the card's own all-deal tallies (how the counted deals were recorded, remedied and sized), each drawn only
  // where the card carries it as a tally, each count beside its own total and marked with its pointer into the file.
  // They are the whole card's, so sample deals do not change them (H4: labelled, never subtracted).
  const fileTallies = (): HistoryElement[] => {
    const tn = (ref: string, n: number): string => {
      const p = obj.refs?.[ref];
      return p === undefined
        ? grouped(String(n))
        : markedDerived("grouped", [p], grouped(String(n)));
    };
    const who = owner ? "own" : "shared";
    const out: HistoryElement[] = [];
    const line = (
      key: string,
      values: Record<string, string>,
    ): HistoryElement =>
      el(
        "p",
        { class: "cvh-hero-note", "data-history": key },
        say(`card.${key}.${who}`, values),
      );
    const h = obj.happened;
    if (h !== undefined)
      out.push(
        line("happened", {
          of: tn("hap:of", h.of),
          both: tn("hap:both", h.both),
          receipt: tn("hap:receipt", h.receipt),
          none: tn("hap:none", h.none),
        }),
      );
    const rm = obj.remedy;
    if (rm !== undefined)
      out.push(
        line("remedy", {
          of: tn("rem:of", rm.of),
          remedied: tn("rem:n", rm.remedied),
          not_honoured: tn("nh:n", rm.notHonoured),
          nh_of: tn("nh:of", rm.nhOf),
        }),
      );
    if (
      obj.bands !== undefined &&
      obj.bands.length + (obj.unpriced ? 1 : 0) > 0
    ) {
      const rows: HistoryElement[] = obj.bands.map((b, i) => {
        const refP = (k: string): string | undefined =>
          obj.refs?.[`band:${i}:${k}`];
        const cur = refP("currency");
        const dec = refP("decade");
        const range = bandRange(b.decade, b.currency);
        // A dollar range carries its own sign, so its line names no currency apart.
        const usd = b.currency === "USD" && b.decade !== null;
        return el(
          "li",
          { "data-history": "band" },
          say(`card.band.${usd ? "usd." : ""}${who}`, {
            currency:
              cur === undefined
                ? b.currency
                : markedDerived("text", [cur], b.currency),
            range:
              dec === undefined
                ? range
                : markedDerived(
                    "decade",
                    usd && cur !== undefined ? [dec, cur] : [dec],
                    range,
                  ),
            of: tn(`band:${i}:of`, b.of),
            held: tn(`band:${i}:held`, b.held),
            did_not_hold: tn(`band:${i}:did_not_hold`, b.didNotHold),
            undecided: tn(`band:${i}:undecided`, b.undecided),
          }),
        );
      });
      const u = obj.unpriced;
      if (u !== undefined)
        rows.push(
          el(
            "li",
            { "data-history": "band-unpriced" },
            say(`card.band.unpriced.${who}`, {
              of: tn("unp:of", u.of),
              total: cnt("of", obj.outcomes.of),
              held: tn("unp:held", u.held),
              did_not_hold: tn("unp:did_not_hold", u.didNotHold),
              undecided: tn("unp:undecided", u.undecided),
            }),
          ),
        );
      out.push(
        el(
          "p",
          { class: "cvh-hero-note", "data-history": "bands-head" },
          say("card.bands.head"),
        ),
        el("ul", { class: "cvh-bands", "data-history": "bands" }, ...rows),
      );
    }
    return out;
  };

  // The top line: the card's counts, as its holder reported them. A card someone was sent says them in Steven's words
  // ("didn't go as agreed", "went as agreed": u704, u706, #937); the holder's own card keeps the tiles' "met" and
  // "not met" (#597).
  const oc = real;
  const counts = headlineParts(
    oc,
    owner ? "owner" : "recipient",
    obj.shopPreauth !== undefined,
  )
    .map((p) =>
      say(p.key, {
        ...(p.n !== undefined && { n: cnt("of", p.n) }),
        ...(p.h !== undefined && { h: cnt("held", p.h) }),
        ...(p.k !== undefined && { k: cnt("didNotHold", p.k) }),
        ...(p.u !== undefined && { u: cnt("undecided", p.u) }),
      }),
    )
    .join("");
  // H4 (#2422): sample data is labelled, never subtracted. The count and split come from the page's own input, not from the
  // signed file, so the line says the file does not mark which deals they are. "N of M" is drawn only where the page gave a
  // valid split (the count is then substantiated and no more than the file's total); a bare count draws no number.
  const sampleLine: HistoryElement | null =
    sampleN === 0
      ? null
      : el(
          "p",
          { class: "cvh-hero-note cvh-sample-line", "data-history": "sample" },
          f.sampleSplit !== undefined
            ? say(sampleN === 1 ? "card.sample.of.one" : "card.sample.of", {
                n: inputDerived(
                  "grouped",
                  ["/sample"],
                  grouped(String(sampleN)),
                ),
                of: cnt("of", obj.outcomes.of),
              })
            : say("card.sample.may"),
        );
  const heroLines: (HistoryElement | null)[] = failed
    ? [
        el(
          "p",
          { class: "cvh-hero-line", "data-history": "top-line" },
          say(mod ? `card.module.${mod.state}` : "card.failed"),
        ),
        ...(mod?.state === "refused"
          ? [
              el(
                "ul",
                { class: "cvh-note", "data-history": "fails" },
                ...mod.fails.map((p) =>
                  el("li", null, say(`card.module.property.${p}`)),
                ),
              ),
            ]
          : []),
      ]
    : [
        el(
          "p",
          {
            class: "cvh-hero-line",
            "data-history": "top-line",
            // The markup contract of the page checks (#556): the headline, its outcome in the issue's words, and,
            // only where rows are drawn to hold it against, its count of the rows the card counts (V9).
            "data-headline": "",
            "data-outcome":
              real.didNotHold > 0
                ? "not met"
                : real.of > 0 && real.undecided === 0
                  ? "met"
                  : "not evaluable",
            // A card whose entries do not recount to its own tally (the card's counts_recompute would fail) has no
            // count to hold against its rows, so none is marked.
            ...(owner &&
            sampleN === 0 &&
            f.obj.deals !== undefined &&
            f.obj.deals.length > 0 &&
            f.obj.deals.filter((d) => d.counted).length === real.of
              ? { "data-headline-count": String(real.of) }
              : {}),
          },
          counts,
        ),
        el(
          "p",
          { class: "cvh-hero-note" },
          owner
            ? say("card.reported.owner")
            : name === undefined
              ? say("card.reported.unnamed")
              : say("card.reported", { name: nameV }),
        ),
        // H2 (#2422): the card carries outcomes and roles as separate totals (standard_history/3 on), so for a card someone
        // was sent the page says plainly that it cannot tell which outcomes were as seller and which as buyer. The role
        // by outcome split is agent-action-capsule#505. The holder's own deal rows say each deal's role.
        owner
          ? null
          : el(
              "p",
              { class: "cvh-hero-note", "data-history": "roles-unsplit" },
              say("card.roles.unsplit"),
            ),
        sampleLine,
        // Under /5 (SH 14, Sherlock2 ops ed8b6bbf): the card's count of shop purchases beside the outcomes, shown at 0 too.
        // Hidden whenever the page sets sample deals apart: the figure is the whole card's, and says nothing of how many
        // of the samples were shop purchases, so it would sit beside a headline count of other deals.
        obj.shopPreauth === undefined
          ? null
          : el(
              "p",
              { class: "cvh-hero-note", "data-history": "shop-preauth" },
              say(
                `card.shop_preauth.v5${owner ? ".own" : ""}${obj.shopPreauth.of === 1 ? ".one" : ""}`,
                {
                  n: shopV("shopCount", obj.shopPreauth.count),
                  of: shopV("shopOf", obj.shopPreauth.of),
                },
              ),
            ),
        ...kindNotes(),
        obj.waiting > 0
          ? el(
              "p",
              { class: "cvh-hero-note" },
              plural(
                "card.waiting",
                obj.waiting,
                {},
                obj.refs?.["waiting"] === undefined
                  ? undefined
                  : markedDerived(
                      "grouped",
                      [obj.refs["waiting"]],
                      grouped(String(obj.waiting)),
                    ),
              ),
            )
          : null,
        mod !== undefined && obj.asOf !== undefined
          ? el(
              "p",
              { class: "cvh-hero-note" },
              say("card.as_of.before"),
              time(obj.asOf),
              say("card.as_of.after"),
            )
          : null,
      ];
  // The as-of bar (#556 H1): under the header, the card's own as-of time, then the line that says a newer copy may
  // show more. The module page has no header and keeps its hero note.
  const asOfBar =
    m === undefined || failed || obj.asOf === undefined
      ? null
      : el(
          "p",
          { class: "cvh-asof", "data-history": "as-of" },
          say(owner ? "card.asof.owner" : "card.asof.shared"),
          " ",
          time(obj.asOf),
          " · ",
          say("card.asof.newer"),
        );
  // The trust line (#448): the shared four questions, in the shared pack's order and words, answered from what this
  // page knows of the card. A failed answer also warns in the verdict layer; one the page could not decide is neutral.
  type TrustAnswer = {
    readonly state: "met" | "not_met" | "neutral";
    readonly text: (HistoryElement | string)[];
  };
  const trustAnswers = (): Record<string, TrustAnswer> => {
    // The real deals alone (V9): the trust line must not warn about sample deals the headline leaves out.
    const oc2 = real;
    const say2 = dealing;
    // Only a pass or a fail of capsulectl verify's checkpoint check says anything about the checkpoint: a withheld or
    // absent answer (and a module page, which has none) is "not checked", never "not yet checkpointed".
    const checkpoint = m ? proof["checkpoint"] : undefined;
    const sealedKey =
      checkpoint === "pass"
        ? "trust.rewritten.met"
        : checkpoint === "fail"
          ? "trust.rewritten.not_met"
          : "trust.rewritten.not_checked";
    // The outside time stamp rides on this answer, on the holder's own page only.
    const stamped =
      owner &&
      m !== undefined &&
      proof["witnesses"] === "pass" &&
      witnessAt !== undefined &&
      sealedKey === "trust.rewritten.met";
    const rewritten: (HistoryElement | string)[] = stamped
      ? (() => {
          return withNode(
            say2(`${sealedKey}.time_stamped`, { at: "\u0000" }),
            "\u0000",
            time(witnessAt),
          );
        })()
      : [say2(sealedKey)];
    const deals = obj.deals;
    // "Confirmed by them" is the card's own say-so (each deal's `happened`), so it needs the card to have verified:
    // the signature, the log's links and every record's place in it, as capsulectl verify answered. A deal whose
    // terms the card itself shows in disagreement is not confirmed, and warns.
    const verified =
      m !== undefined &&
      ["producer_signatures", "graph_closure", "per_record_membership"].every(
        (c) => proof[c] === "pass",
      );
    const disagree =
      deals !== undefined &&
      deals.some((d) => d.terms?.some((t) => t.status === "in_disagreement"));
    const both =
      verified &&
      deals !== undefined &&
      deals.length > 0 &&
      deals.every((d) => d.bothHalves);
    // The signer's own line names a signature only where this page knows there is one that passed.
    const signaturePass = m
      ? proof["producer_signatures"] === "pass"
      : mod?.signature.status === "PASS";
    const unsigned = !m && mod?.signature.status === "NOT_PRESENT";
    return {
      rewritten: {
        state:
          sealedKey === "trust.rewritten.not_met"
            ? "not_met"
            : sealedKey === "trust.rewritten.met"
              ? "met"
              : "neutral",
        text: rewritten,
      },
      same_story: disagree
        ? { state: "not_met", text: [say2("trust.same_story.not_met")] }
        : {
            state: both ? "met" : "neutral",
            text: [
              say2(
                both ? "trust.same_story.met" : "trust.same_story.not_checked",
              ),
            ],
          },
      as_offered:
        oc2.didNotHold > 0
          ? {
              state: "not_met",
              // The count of deals that didn't hold, in Steven's phrase (u711, #913).
              text: [
                say2(
                  oc2.didNotHold === 1
                    ? "trust.as_offered.not_met.one"
                    : "trust.as_offered.not_met",
                  { k: cnt("didNotHold", oc2.didNotHold) },
                ),
              ],
            }
          : oc2.undecided > 0
            ? { state: "neutral", text: [say2("trust.as_offered.open")] }
            : oc2.of === 0
              ? // An empty tally says no term came due only when nothing was left out of it: deals still waiting
                // for a time-stamp are not counted, and may have had terms fall due.
                obj.waiting > 0
                ? { state: "neutral", text: [say2("trust.as_offered.open")] }
                : {
                    state: "neutral",
                    text: [say2("trust.as_offered.none_due")],
                  }
              : {
                  state: "met",
                  text: [
                    say2(
                      oc2.of === 1
                        ? "trust.as_offered.met.one"
                        : "trust.as_offered.met",
                    ),
                  ],
                },
      stands_behind: {
        state: "neutral",
        text: [
          say2(
            signaturePass
              ? owner
                ? "trust.stands_behind.not_met.owner"
                : "trust.stands_behind.not_met"
              : unsigned
                ? "trust.stands_behind.unsigned"
                : "trust.stands_behind.signature_not_checked",
          ),
        ],
      },
    };
  };
  const answers = failed ? undefined : trustAnswers();
  const trustLine =
    answers === undefined
      ? null
      : el(
          "div",
          { class: "cvh-trust-block", "data-section": "trust" },
          el("h2", null, say("card.trust.heading")),
          el(
            "p",
            { class: "cvh-hero-note cvh-trust", "data-history": "trust" },
            ...DEALING_WORDING.trust.flatMap((q, i) => {
              const a = answers[q] as TrustAnswer;
              return [
                ...(i > 0 ? [" · "] : []),
                el(
                  "span",
                  { "data-trust": q, "data-trust-state": a.state },
                  ...a.text,
                ),
              ];
            }),
          ),
          // The one gloss on "Sealed" and "Checkpointed", under the line (Sherlock2, ops a556a39b).
          el(
            "p",
            { class: "cvh-note", "data-history": "trust-gloss" },
            dealing("trust.rewritten.gloss"),
          ),
        );
  // Warnings live in the verdict layer only: each failed trust answer, in the shared wrapper, as words in the not-met
  // colour with no emoji (#959, Sherlock2 u712).
  const trustWarnings =
    answers === undefined
      ? []
      : DEALING_WORDING.trust.flatMap((q) => {
          const a = answers[q] as TrustAnswer;
          if (a.state !== "not_met") return [];
          // The headline already says how many deals did not go as agreed ("5 not met", "5 didn't go as agreed"): the as-offered
          // warning would say the same count a second time (hand run 0.36.0, F4). It stays where the headline cannot say it
          // (the sample deals are not split out).
          if (q === "as_offered" && real.didNotHold > 0) return [];
          // A not-met answer is words alone (only the met answer carries a time).
          if (!a.text.every((t) => typeof t === "string"))
            throw new Error(`history-view: ${q} not_met holds a node`);
          return [
            el(
              "p",
              { class: "cvh-hero-note", "data-warning": q },
              dealing("trust.warning", { answer: a.text.join("") }),
            ),
          ];
        });

  // The four tiles (#556 H1): the real deals' counts, one number each, the same four on every History card. Sample
  // deals have a tile of their own and are in none of the four (V9).
  const tile = (k: string, n: string, label: string): HistoryElement =>
    el(
      "li",
      { class: "cvh-tile", "data-tile": k },
      el("span", { class: "cvh-tile-n" }, n),
      el("span", { class: "cvh-tile-label" }, label),
    );
  const tiles =
    failed || m === undefined
      ? null
      : el(
          "ul",
          { class: "cvh-tiles", "data-history": "tiles" },
          ...(
            [
              ["counted", "of", real.of],
              ["held", "held", real.held],
              ["did_not_hold", "didNotHold", real.didNotHold],
              ["undecided", "undecided", real.undecided],
            ] as const
          ).map(([k, c, n]) =>
            tile(
              k,
              cnt(c, n),
              // "1 Deal counted", never "1 Deals counted" (#911); the other tiles name an outcome, not a noun.
              say(
                k === "counted" && n === 1
                  ? "card.tile.counted.one"
                  : `card.tile.${k}`,
              ),
            ),
          ),
        );
  // The three badges (#556 H1) and their trust rows come from this one list (V6), so a badge cannot say what its
  // row does not. A card page checks none of them itself: capsulectl verify did, so a badge it passed reads
  // "reported, not checked here" (Sherlock2, #590), never "passed". "Both sides signed" is about the agreement's two
  // signatures, not its outcome (the issue's words): reported when capsulectl passed the signature and log checks and
  // every deal carries the other side's signed agreement, failed only when capsulectl failed one, and a term in
  // disagreement does not touch it. "Countersigned" is never checked on a card page.
  type BadgeKey = "signed" | "witnessed" | "countersigned";
  const badgeChecks: Readonly<
    Record<BadgeKey, "reported" | "fail" | "absent">
  > = (() => {
    const sigChecks = [
      "producer_signatures",
      "graph_closure",
      "per_record_membership",
    ].map((c) => proof[c]);
    const dl = obj.deals;
    return {
      signed:
        m === undefined
          ? "absent"
          : sigChecks.includes("fail")
            ? "fail"
            : sigChecks.every((c) => c === "pass") &&
                dl !== undefined &&
                dl.length > 0 &&
                dl.every((d) => d.bothHalves)
              ? "reported"
              : "absent",
      witnessed:
        proof["witnesses"] === "pass"
          ? "reported"
          : proof["witnesses"] === "fail"
            ? "fail"
            : "absent",
      // The verifier has no countersign check, so a countersignature the copy carries is the copy's own say-so: the
      // badge and its check row read "reported" (source: this copy) when any deal carries one, "failed" when a
      // carried one failed, and the deal rows keep each deal's own state (#631).
      countersigned: [...extras.values()].some(
        (e) => e.countersigned?.state === "failed",
      )
        ? "fail"
        : [...extras.values()].some((e) => e.countersigned?.state === "passed")
          ? "reported"
          : "absent",
    };
  })();
  // Neither the bundle nor any deal carries a countersignature, so there is none to have checked: absence reads as a
  // fact about this copy, and "not checked here" is left for one it carries (Sherlock2 on #1378).
  const noCountersign =
    obj.bundleCountersigned !== true &&
    [...extras.values()].every(
      (e) => e.countersigned === undefined || e.countersigned.state === "none",
    );
  const badges =
    answers === undefined || m === undefined
      ? null
      : el(
          "div",
          {
            class: `${STATUS_LINE_CLASSES.line} cvh-status-line`,
            "data-history": "status-line",
          },
          el("span", { class: "cv-pill" }, say("card.status.title")),
          el(
            "ul",
            {
              class: `cvh-badges ${STATUS_LINE_CLASSES.items}`,
              "data-history": "badges",
            },
            ...(["signed", "witnessed", "countersigned"] as const)
              .map((k) => [k, badgeChecks[k]] as const)
              .map(([k, c]) => [k, c === "absent" ? "not_checked" : c] as const)
              .map(([k, st], i, all) =>
                el(
                  "li",
                  {
                    // The line between stamps is solid only while every stamp so far is reached (a card stamp is at most reported), as on the
                    // receipt and the owner page (#713 step 3, 8a); the name and the state word are their own lines.
                    class:
                      "cvh-badge-item" +
                      (i > 0 &&
                      all.slice(0, i + 1).every(([, x]) => x === "reported")
                        ? " cvh-badge-joined"
                        : ""),
                    "data-badge": k,
                    // The witness the reader's own verifier checked wears the Checks row's tick: one fact, one mark.
                    "data-state":
                      f.v3 && ownRun && st === "reported" && k === "witnessed"
                        ? "passed"
                        : (STATE_WORD[st] ?? "not-checked"),
                  },
                  el(
                    "span",
                    { class: "cvh-stamp-name" },
                    say(`card.badge.${k}`),
                  ),
                  " ",
                  el(
                    "span",
                    { class: "cvh-stamp-state" },
                    // v3 stamps carry one short state word under the name (the kestrel/maya targets); the legend and the
                    // Checks rows keep the full words.
                    // The reader's own witness here is said as its Checks row says it: one name (#1376, #1299).
                    say(
                      k === "countersigned" &&
                        st === "not_checked" &&
                        noCountersign
                        ? "card.stamp.state.no_countersign"
                        : f.v3 &&
                            ownRun &&
                            st === "reported" &&
                            k === "witnessed"
                          ? "card.stamp.state.yours"
                          : f.v3
                            ? `card.stamp.state.${st}`
                            : `card.badge.state.${st}`,
                    ),
                  ),
                ),
              ),
          ),
        );

  const hero = el(
    "section",
    { class: "cvh-hero", "data-history": "hero" },
    ...heroLines,
    ...trustWarnings,
  );

  // The rows: the holder's own deals, newest first.
  let rowList: HistoryElement | null = null;
  if (owner && !failed && obj.deals !== undefined && obj.deals.length > 0) {
    const sorted = [...obj.deals].sort(
      (a, b) =>
        b.agreed.ms - a.agreed.ms || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0),
    );
    const stamp = (
      nameKey: string,
      state: string,
      line: (HistoryElement | string)[],
      reportOnly = false,
    ): HistoryElement =>
      roundStamp(
        say(nameKey),
        state,
        // A pass this page read from the card's own say-so, not one it checked,
        // is a ring marked "reported", never a filled disc (#481, section 3).
        state === "filled" && reportOnly
          ? "reported"
          : state === "filled" || state === "partial" || state === "failed"
            ? state
            : "open",
        line,
        // Said for a ring whose pass is the copy's own say-so, whatever it covers (a part of the steps too).
        reportOnly ? say("card.stamp.reported") : undefined,
      );
    const slotState = (s: Slot | undefined): string =>
      s === undefined || s.state === "not_checked"
        ? "not_checked"
        : s.state === "passed"
          ? s.through !== undefined && s.through.k < s.through.n
            ? "partial"
            : "filled"
          : s.state === "failed"
            ? "failed"
            : "open";
    const items = sorted.map((d) => {
      const x = extras.get(d.id);
      // No sealed record names the other side yet (evidencebook#1031), so the
      // row never names them (Sherlock2, #384 point 1).
      const title = say(
        d.role === "bought" ? "card.row.bought" : "card.row.sold",
        {},
        undefined,
        d.at === undefined ? undefined : `${d.at}/role`,
      );
      // The row's top line, from its term results (SH §11.2) or, on a /1 or /2
      // card, its outcome. A History row has no settlement facts, so it never
      // says "settled". Its seal is the design's mood for what the row carries (#677): Didn't hold up for a term
      // ruled not met (the rule u559 gives; wider cases wait for Sherlock2's round); Done for
      // every term agreed and met with the holder's settle record present; none otherwise. "Waiting for you" needs
      // the owner's-rules fact no row carries yet, so it is not drawn here.
      const { line, mood } = cardRowLine(d, x?.settle !== undefined, say);
      const t = d.terms;
      const amount = x?.amount ?? d.amount;
      const facts: (HistoryElement | string)[] = [];
      const exact = x?.amount !== undefined || d.terms === undefined;
      // A band whose floor is 0 says nothing about the amount (Sherlock2).
      if (amount !== undefined && (exact || amount.value !== "0"))
        facts.push(
          exact
            ? amountV(amount)
            : say("card.row.amount.band", { amount: amountV(amount) }),
          " · ",
        );
      facts.push(say("card.row.agreed"), " ", time(d.agreed));
      // A side with more than one term numbers them, so the reader can tell
      // them apart (Sherlock2).
      const sides = { yours: 0, theirs: 0 };
      const many = (holder: boolean): boolean =>
        (t ?? []).filter((x) => x.holder === holder).length > 1;
      const label = (holder: boolean): string => {
        const side = holder ? "yours" : "theirs";
        sides[side] += 1;
        return many(holder)
          ? say(`card.term.${side}.label.n`, {
              n:
                d.at === undefined
                  ? String(sides[side])
                  : markedDerived("nth", [`${d.at}/rows`], String(sides[side])),
            })
          : say(`card.term.${side}.label`);
      };
      const termLine =
        t !== undefined && t.length > 0
          ? [...t]
              .sort((a, b) => (a.holder === b.holder ? 0 : a.holder ? -1 : 1))
              .map((x) => {
                const side = label(x.holder);
                // X1 (#556, Sherlock2): a `waiting` term holds one side's statement and the card does not say
                // whose, so the line names neither side ("their side" would be wrong on the seller's own page).
                // The clause is labelled with its term like every other clause (#597), so it does not read as part of
                // the term before it; the statement itself still names neither side.
                if (x.status === "waiting" && x.value !== undefined)
                  return `${side}: ${say(`card.status.waiting.${x.value}`)}`;
                return `${side}: ${say(
                  x.value === "not_met" &&
                    x.status !== "ruled" &&
                    BASE[`card.status.${x.status}.not_met`] !== undefined
                    ? `card.status.${x.status}.not_met`
                    : `card.status.${x.status}`,
                )}${x.status === "ruled" && x.value !== undefined ? say(`card.status.ruled.${x.value}`) : ""}`;
              })
              .join("; ")
          : null;
      // A slot that covers part of the deal's steps says how far, and is not
      // drawn filled (the receipt's partial stamp).
      const part = (
        key: string,
        s: Slot | undefined,
      ): (HistoryElement | string)[] =>
        s?.through !== undefined && s.at !== undefined
          ? [
              say(
                key,
                { k: slotNum(s, "k"), n: slotNum(s, "n") },
                undefined,
                s.src,
              ),
              " · ",
              time(s.at),
            ]
          : [];
      // Both sides signed: their signed agreement is among the holder's records
      // (the row's `happened`). Like the trust line's "Confirmed by them" it needs
      // the card to have verified (signature, links, every record's place), else
      // it says it was not checked here.
      const halfVerified =
        m !== undefined &&
        ["producer_signatures", "graph_closure", "per_record_membership"].every(
          (c) => proof[c] === "pass",
        );
      const bothState = !halfVerified
        ? "not_checked"
        : d.bothHalves
          ? "filled"
          : "open";
      const bothLine = [say(`card.stamp.both_sides.${bothState}`)];
      const ts = x?.witness;
      const tsState = slotState(ts);
      const tsLine =
        tsState === "partial"
          ? [slotBy(ts), " · ", ...part("card.stamp.time_stamped.partial", ts)]
          : tsState === "filled" && ts?.at
            ? [slotBy(ts), " · ", time(ts.at)]
            : [
                say(
                  `card.stamp.time_stamped.${tsState}`,
                  {},
                  undefined,
                  `input:/deals/${seg(d.id)}/time_stamped`,
                ),
              ];
      const cs = x?.countersigned;
      const csState = slotState(cs);
      const csLine =
        csState === "partial"
          ? [
              say("card.stamp.countersigned.by", {
                signer: slotBy(cs),
              }),
              " · ",
              ...part("card.stamp.countersigned.partial", cs),
            ]
          : csState === "filled" && cs?.at
            ? [
                say("card.stamp.countersigned.by", {
                  signer: slotBy(cs),
                }),
                " · ",
                time(cs.at),
                say("card.stamp.countersigned.clock"),
              ]
            : [
                say(
                  `card.stamp.countersigned.${csState}`,
                  {},
                  undefined,
                  `input:/deals/${seg(d.id)}/countersigned`,
                ),
              ];
      return el(
        "li",
        {
          class: "cvh-row",
          "data-history": "row",
          "data-deal-state": mood === "" ? "plain" : mood,
          "data-row": "",
          // A deal the card does not count (outside its window, left out) is marked and says so (V9).
          ...(d.counted ? {} : { "data-sample": "" }),
        },
        d.counted
          ? null
          : el(
              "p",
              { class: "cvh-row-detail", "data-history": "not-counted" },
              say(
                d.waiting === true
                  ? "card.row.not_counted.waiting"
                  : d.why === "shop"
                    ? "card.row.not_counted.shop"
                    : d.why === "window" || obj.shopPreauth !== undefined
                      ? "card.row.not_counted.v5"
                      : "card.row.not_counted",
              ),
            ),
        el(
          "div",
          { class: "cvh-row-head" },
          mood !== "" ? sealSvg(mood) : null,
          el(
            "div",
            null,
            el("p", { class: "cvh-row-title" }, title),
            x?.item !== undefined
              ? el(
                  "p",
                  { class: "cvh-row-item" },
                  x.at === undefined
                    ? x.item
                    : markedDerived("text", [`${x.at}/item`], x.item),
                )
              : null,
            el(
              "p",
              { class: "cvh-row-line", "data-history": "row-line" },
              line,
            ),
            mood !== ""
              ? el("p", { class: "cvh-sr" }, say(`card.seal.${mood}`))
              : null,
          ),
        ),
        el("p", { class: "cvh-row-detail" }, ...facts),
        termLine !== null
          ? el("p", { class: "cvh-row-detail" }, termLine)
          : null,
        // A module page has nothing to fill a row's stamps with (the
        // holder's book is not in the bundle), so it draws none and keeps
        // the words for the other side's half.
        mod && d.bothHalves
          ? el(
              "p",
              { class: "cvh-row-detail", "data-history": "both-halves" },
              say("card.row.both_halves"),
            )
          : null,
        mod
          ? null
          : el(
              "ul",
              { class: "cvh-stamps" },
              stamp("card.stamp.both_sides", bothState, bothLine, true),
              stamp("card.stamp.time_stamped", tsState, tsLine),
              stamp("card.stamp.countersigned", csState, csLine, true),
            ),
        x?.receipt !== undefined
          ? el(
              "p",
              null,
              el(
                "a",
                {
                  class: "cvh-link",
                  href: x.receipt,
                  "data-history": "receipt",
                },
                say("card.row.receipt"),
              ),
            )
          : null,
      );
    });
    rowList = el(
      "section",
      { class: "cvh-rows-block" },
      el("h2", null, say("card.rows.heading")),
      el("ol", { class: "cvh-rows", "data-history": "rows" }, ...items),
    );
  }

  const signed = el(
    "section",
    { class: "cvh-panel", "data-history": "signed" },
    el("h2", null, say("card.signed.heading")),
    el(
      "p",
      null,
      // "Signed by" only when the signature check passed; otherwise the page
      // names the signer the card claims. The signature proves the key, not
      // the name: the name stays a label.
      say(
        (sig === "pass" ? "card.signed.by" : "card.signed.claimed") +
          (owner ? ".owner" : name === undefined ? ".unnamed" : ""),
        name === undefined
          ? { key: keyV(signerKey) }
          : { name: nameV, key: keyV(signerKey) },
      ),
      ...(obj.signedAt !== undefined ? [" · ", time(obj.signedAt)] : []),
    ),
    // What the signature shows is said only when the check passed.
    el(
      "p",
      {
        class: "cvh-note",
        "data-signature": m
          ? (m.proof["producer_signatures"] ?? "absent")
          : (mod?.signature.status ?? "NOT_CHECKED"),
      },
      say(
        sig === "pass"
          ? "card.signed.note"
          : m
            ? sig === "fail"
              ? "card.signed.failed"
              : "card.signed.unchecked"
            : sig === "none"
              ? "card.module.signed.none"
              : "card.module.signed.unchecked",
      ),
    ),
  );

  // "Is this record intact?": capsulectl verify's own answer per check.
  const statuses = PROOF_CHECKS.map((c) => proof[c]);
  const lede = failed
    ? "card.proof.lede.failed"
    : statuses.some((s) => s === "fail") || proof["witnesses"] === "fail"
      ? "card.proof.lede.failed"
      : statuses.every((s) => s === "pass")
        ? "card.proof.lede.passed"
        : "card.proof.lede.partial";
  // `row` names the row for the page checks (#556 V6, V12): the id a badge shares, its state in their words, and who
  // ran the check (the verifier by name, or this page).
  const proofRow = (
    code: string,
    status: string,
    label: (HistoryElement | string)[],
    row: {
      readonly id: string;
      readonly by: "capsulectl" | "page" | "copy";
      /** Why a check that did not run was not checked, drawn after the state word (Sherlock2, #631). */
      readonly reason?: string;
    } = {
      id: code,
      by: "capsulectl",
    },
  ): HistoryElement =>
    el(
      "li",
      {
        class: "cvh-proof-row",
        "data-check": code,
        "data-check-status": status,
        "data-trust-row": row.id,
        "data-state": STATE_WORD[status] ?? "not-checked",
        "data-by": row.by,
      },
      el(
        "span",
        { class: "cvh-mark", "data-status": status },
        STATE_MARK[STATE_WORD[status] ?? "not-checked"] ?? "○",
      ),
      el(
        "span",
        null,
        // A reason begins with the state words itself (Sherlock2, #631), so the status line is not said twice.
        row.reason === undefined
          ? el(
              "span",
              { class: "cvh-sr" },
              // A countersignature is read from the copy; the verifier did not report it.
              `${say(`card.proof.status.${status === "reported" && row.by === "copy" ? "reported_copy" : status}`)}: `,
            )
          : null,
        el("span", null, ...label),
        row.reason === undefined ? null : el("span", null, row.reason),
        // A badge row has no check of the verifier's to name: its key is not words for a reader.
        code.startsWith("badge_") ? null : " ",
        code.startsWith("badge_")
          ? null
          : el(
              "code",
              { class: "cvh-code" },
              m === undefined
                ? code.replace(/_/gu, " ")
                : markedDerived(
                    "checkcode",
                    ["input:/machine/verify/checks"],
                    code.replace(/_/gu, " "),
                  ),
            ),
      ),
    );
  // The trust rows of the badges "Both sides signed" and "Countersigned" (V6): the same list the badges read.
  // Why a check that did not run was not checked (Sherlock2, #631), read from the same values as the badge: the copy
  // carries no such data, or it does and the verifier did not run the test. A row says only what is true of this copy.
  // Each reason is picked from what this copy holds (Sherlock2, #631): a copy that carries nothing says it carries
  // none, a copy that carries the data but was not checked says that.
  const reasonOf = (k: BadgeKey, verifierRan: boolean): string | undefined => {
    if (badgeChecks[k] !== "absent") return undefined;
    if (!verifierRan) return say("card.proof.reason.withheld");
    if (k === "signed") {
      const deals = obj.deals ?? [];
      const without = deals.filter((d) => !d.bothHalves).length;
      return without === deals.length
        ? say("card.proof.reason.signed")
        : plural(
            "card.proof.reason.signed_some",
            without,
            {
              total: markedDerived(
                "len",
                [obj.refs?.["deals"] ?? ""],
                String(deals.length),
              ),
            },
            markedDerived(
              "bothhalves_without",
              [obj.refs?.["deals"] ?? ""],
              grouped(String(without)),
            ),
          );
    }
    return noCountersign
      ? say("card.proof.reason.countersigned")
      : say("card.proof.reason.countersigned_unchecked");
  };
  const badgeRows = (["signed", "countersigned"] as const).map((k) => {
    // "Both sides signed" is absent either because a deal lacks the other side's signature or because a signature
    // check did not pass; only the first is the copy's own lack.
    const verifierRan =
      k !== "signed" ||
      ["producer_signatures", "graph_closure", "per_record_membership"].every(
        (c) => proof[c] === "pass",
      );
    const reason = reasonOf(k, verifierRan);
    return proofRow(
      `badge_${k}`,
      badgeChecks[k],
      [say(`card.proof.badge.${k}`)],
      {
        id: k,
        by:
          k === "countersigned" && badgeChecks[k] !== "absent"
            ? "copy"
            : "capsulectl",
        ...(reason === undefined ? {} : { reason }),
      },
    );
  });
  const witnessStatus = proof["witnesses"] ?? "absent";
  const proofRows = [
    // capsulectl verify ran these and this page re-checks none of them, so a pass is drawn as reported, never
    // passed (#631, #556 V12): the same rule the witnesses row and the badges follow.
    ...PROOF_CHECKS.map((c) =>
      proofRow(c, proof[c] === "pass" ? "reported" : (proof[c] ?? "absent"), [
        say(`card.proof.${c}`),
      ]),
    ),
    proofRow(
      "witnesses",
      // This technical row says what this page ran: capsulectl's pass is "reported", never "passed" (#631). The
      // badge and the Checks row above wear a tick where it is the reader's own verifier (#1299).
      badgeChecks.witnessed === "reported" ? "reported" : witnessStatus,
      witnessStatus === "pass" && witnessAt !== undefined
        ? [
            say("card.proof.witness.filled", {
              witness: inputText("/machine/verify/witness/by", witnessBy ?? ""),
            }),
            " ",
            time(witnessAt),
          ]
        : [
            say(
              witnessStatus === "fail"
                ? "card.proof.witness.failed"
                : "card.proof.witness.open",
            ),
          ],
      {
        id: "witnessed",
        by: "capsulectl",
        ...(witnessStatus === "pass" || witnessStatus === "fail"
          ? {}
          : {
              // A stamp the copy carries on a deal but the verifier did not check is not a copy with no stamp.
              reason: [...extras.values()].some(
                (e) => e.witness !== undefined && e.witness.state !== "none",
              )
                ? say("card.proof.reason.withheld")
                : say("card.proof.reason.witnessed"),
            }),
      },
    ),
    ...badgeRows,
  ];
  // What ran each check, for the page checks (V12): capsulectl's own answer per row. This page runs none itself.
  // Markup only: nothing a reader sees.
  const ranLists = [
    el(
      "ul",
      { "data-checks": "capsulectl", hidden: "" },
      ...[...PROOF_CHECKS, "witnesses"].map((c) =>
        el("li", {
          "data-check": `capsulectl-${c === "witnesses" ? "witnessed" : c}`,
          "data-check-status": proof[c] ?? "absent",
        }),
      ),
    ),
  ];
  const command = `capsulectl verify --bundle ${file ?? ""}`;
  const callerProof = el(
    "section",
    { class: "cvh-panel", "data-history": "proof" },
    el("h2", null, say("card.proof.heading")),
    el(
      "p",
      { class: "cvh-note", "data-proof": lede.split(".").pop() ?? "" },
      say(lede),
    ),
    el("ul", { class: "cvh-proof-list" }, ...proofRows),
    ...ranLists,
    el(
      "div",
      { class: "cvh-check", "data-history": "check" },
      el("p", { class: "cvh-check-title" }, say("card.check.title")),
      el("p", { class: "cvh-note" }, say("card.check.download")),
      el(
        "pre",
        { class: "cvh-command" },
        el(
          "code",
          { "data-verify-command": "download" },
          m === undefined
            ? command
            : markedDerived("verifycmd", ["input:/machine/file"], command),
        ),
      ),
      el(
        "p",
        { class: "cvh-note", "data-expect": digest ?? "" },
        say("card.check.expect", {
          verdict: inputText("/machine/verify/verdict", verdict ?? ""),
          fingerprint: inputDerived(
            "short8_4",
            ["/machine/verify/bundle_digest"],
            short(digest ?? ""),
          ),
        }),
      ),
    ),
  );

  const proofPanel = mod ? moduleChecks(mod, say, time) : callerProof;

  const notProven = el(
    "section",
    { class: "cvh-panel cvh-callout", "data-history": "does-not-show" },
    el("h2", null, dealing("layer.caveats")),
    el(
      "ul",
      null,
      el(
        "li",
        null,
        owner
          ? say("card.not_proven.true.owner")
          : name === undefined
            ? // "Only that its holder signed" only when this page checked the signature.
              say(
                sig === "pass"
                  ? "card.not_proven.true.unnamed"
                  : sig === "none"
                    ? "card.module.not_proven.true.unsigned.none"
                    : "card.module.not_proven.true.unsigned",
              )
            : say("card.not_proven.true", { name: nameV }),
      ),
      el(
        "li",
        null,
        owner
          ? say("card.not_proven.who.owner")
          : say(
              "card.not_proven.who",
              name === undefined ? {} : { name: nameV },
            ),
      ),
      el("li", null, say("card.not_proven.outside")),
    ),
  );

  // "About this file" says what a reader can read: the card's format in words and the key shortened, each raw value
  // under its own closed toggle to open and copy (#1352 F10).
  const withRaw = (plain: string, raw: string): HistoryElement =>
    el(
      "div",
      null,
      el("span", null, plain),
      el(
        "details",
        { class: "cvh-raw" },
        el("summary", null, say("card.technical.full")),
        el("code", null, raw),
      ),
    );
  const kindAbout = (): HistoryElement => {
    const raw =
      obj.refs?.["derivation"] === undefined
        ? obj.derivation
        : markedDerived("text", [obj.refs["derivation"]], obj.derivation);
    const key = `card.technical.format.${obj.derivation}`;
    return BASE[key] === undefined
      ? el("code", null, raw)
      : withRaw(say(key), raw);
  };
  const keyAbout = (): HistoryElement =>
    withRaw(
      keyV(obj.keyId),
      obj.refs?.["keyId"] === undefined
        ? obj.keyId
        : markedDerived("text", [obj.refs["keyId"]], obj.keyId),
    );
  // A separator between ids, so they never copy out as one (#1352).
  const dealIdList = (deals: readonly CardDeal[]): HistoryElement =>
    el(
      "span",
      { class: "cvh-deal-ids" },
      ...deals.flatMap((d, i) => [
        ...(i === 0 ? [] : [", "]),
        el(
          "code",
          { class: "cvh-id" },
          d.at === undefined
            ? d.id
            : markedDerived("text", [`${d.at}/deal`], d.id),
        ),
      ]),
    );
  // The module page's Technical details is its core's (#1151): it takes these parts into its own section.
  const moduleTechnical = el(
    "details",
    { class: "cvh-technical", "data-history": "technical" },
    el("summary", null, dealing("layer.technical")),
    // The shared Technical details parts (#448): a card has no content or payment steps of its own, so its one part is
    // Checks: who signed it, capsulectl's (or the module page's own) answer per check, then the ids and hashes.
    el("h3", { class: "cvh-technical-part" }, dealing("technical.checks")),
    signed,
    proofPanel,
    el(
      "dl",
      null,
      el("dt", null, say("card.technical.card")),
      el("dd", null, kindAbout()),
      el("dt", null, say("card.technical.key")),
      el("dd", null, keyAbout()),
      // The proof fingerprint is capsulectl verify's (the caller's page only).
      ...(m
        ? [
            el("dt", null, say("card.technical.digest")),
            el(
              "dd",
              null,
              el(
                "code",
                null,
                inputText("/machine/verify/bundle_digest", digest ?? ""),
              ),
            ),
          ]
        : []),
      ...(owner && obj.deals !== undefined
        ? [
            el("dt", null, say("card.technical.deals")),
            el("dd", null, dealIdList(obj.deals)),
          ]
        : []),
    ),
  );

  const cardTechnical = (): HistoryElement => {
    const key = idKey(digest ?? obj.keyId);
    // Each line is what its source itself answered, never a badge this page worked out from several answers.
    const reported = new Map<number, HistoryElement[]>();
    const say1 = (
      rung: number,
      answer: "pass" | "fail" | "withheld" | undefined,
      name: string,
      by: string,
    ): void => {
      if (answer === undefined) return;
      const status = answer === "withheld" ? "not_run" : answer;
      reported.set(rung, [
        el(
          "p",
          { "data-reported": String(rung), "data-reported-status": status },
          say(`technical.reported.${status}`, { name, by }),
        ),
      ]);
    };
    // The verifier as the input names it (checked.by), the same name the Witnessed row prints (#1235).
    const checkedBy = m?.checkedBy ?? "";
    const verifier = namesSomeone(checkedBy)
      ? inputText("/checked/by", checkedBy)
      : say("technical.reported.verifier");
    say1(
      3,
      proof["producer_signatures"],
      say("card.proof.producer_signatures"),
      verifier,
    );
    // Both sides' signatures are the other side's rung, where "Both sides signed" opens (#1421). The card's own
    // statement per deal, which no verifier checked (Sherlock2 on #1376): "not checked", reported by this copy, never
    // a verifier's pass.
    say1(
      9,
      // A failed badge may come from another check (graph closure, membership), so it is left to its own row.
      badgeChecks.signed === "reported" ? "withheld" : undefined,
      say("card.proof.badge.signed"),
      say("technical.reported.copy"),
    );
    // A witness that passed with its time is one sentence: who stamped, when, and who reports it.
    if (proof["witnesses"] === "pass" && witnessAt !== undefined)
      reported.set(7, [
        el(
          "p",
          { "data-reported": "7", "data-reported-status": "pass" },
          say("technical.reported.witness.at", {
            witness: inputText("/machine/verify/witness/by", witnessBy ?? ""),
          }),
          " ",
          time(witnessAt),
          " ",
          say("technical.reported.witness.by", { by: verifier }),
        ),
      ]);
    else
      say1(7, proof["witnesses"], say("technical.reported.witness"), verifier);
    // The verifier has no countersign check: a countersignature is this copy's own say-so (#631).
    say1(
      11,
      badgeChecks.countersigned === "reported"
        ? "pass"
        : badgeChecks.countersigned === "fail"
          ? "fail"
          : undefined,
      say("check.second_signature"),
      say("technical.reported.copy"),
    );
    const sealed = obj.sealed ?? [];
    const sealedId = (r: (typeof sealed)[number]): string =>
      markedDerived("text", [`card:/records/${r.at}/capsule_id`], r.id);
    const deals = owner ? (obj.deals ?? []) : [];
    const code = (value: string): HistoryElement => el("code", null, value);
    return el(
      "details",
      { class: "cvh-technical", "data-history": "technical" },
      el("summary", null, dealing("layer.technical")),
      reportedTechnicalDetails<HistoryElement>(el, {
        ...(obj === undefined
          ? { t: recordWord, check: recordCheck }
          : { t: cardRecordWord, check: cardRecordCheck, omit: JUDGMENT_RUNG }),
        voice: owner ? "own" : "shared",
        inclusionSub: say("technical.inclusion"),
        reported,
        ladderNote: say("technical.ladder.none_run.card"),
        rungId: (n) => `cvh-rung-${key}-${n}`,
        checks: [signed, proofPanel],
        recordsLede:
          sealed.length === 0
            ? say("technical.records.none")
            : plural(
                "technical.records.lede",
                sealed.length,
                {},
                markedDerived("len", ["card:/records"], String(sealed.length)),
              ),
        recordGroup: `cvh-rec-${key}`,
        records: sealed.map((r) => ({
          label: say("proof.record", {
            id: markedDerived(
              "short12",
              [`card:/records/${r.at}/capsule_id`],
              r.id.slice(0, 12),
            ),
          }),
          checkpoint: say("technical.record.checkpoint"),
          body: [code(sealedId(r))],
        })),
        about: [
          [say("card.technical.card"), kindAbout()],
          [say("card.technical.key"), keyAbout()],
          ...(m
            ? [
                [
                  say("card.technical.digest"),
                  code(
                    inputText("/machine/verify/bundle_digest", digest ?? ""),
                  ),
                ] as const,
              ]
            : []),
          ...(deals.length === 0
            ? []
            : [[say("card.technical.deals"), dealIdList(deals)] as const]),
        ],
      }),
    );
  };
  const technical = mod === undefined ? cardTechnical() : moduleTechnical;

  const footer = !m
    ? null
    : el(
        "footer",
        { class: "cvh-footer", "data-history": "footer" },
        el("p", { "data-history": "times" }, say("card.footer.utc")),
        el(
          "p",
          null,
          owner
            ? say("card.footer.private")
            : name === undefined
              ? say("card.footer.shared.unnamed")
              : say("card.footer.shared", { name: nameV }),
        ),
        el(
          "p",
          null,
          say("card.footer.built.before"),
          time(m.built),
          say("card.footer.built.after"),
        ),
      );

  // The v3 Checks card (#713 step 8b, the kestrel/maya targets): the three card-level checks as plain rows under a neutral strip
  // that counts the ones this page ran and one legend line, then the trust line and its gloss, what the page does not show,
  // and Technical details as the last row. A failed card keeps its own layout.
  // Deal-only rows (both sides signed, countersigned) are left out of a card that has nothing of either: a one-party
  // card is not "not checked" for them (Sherlock2, capsule-viewer#872 item 3).
  const cardChecks =
    !f.v3 || answers === undefined || m === undefined
      ? []
      : (
          ["signature", "signed", "witnessed", "countersigned"] as const
        ).flatMap((k) => {
          const c =
            k === "signature"
              ? proof["producer_signatures"] === "pass"
                ? "reported"
                : proof["producer_signatures"] === "fail"
                  ? "fail"
                  : "absent"
              : badgeChecks[k];
          if ((k === "signed" || k === "countersigned") && c === "absent")
            return [];
          return [{ k, c }];
        });
  const checkRows =
    answers === undefined || m === undefined
      ? []
      : cardChecks.map(({ k, c }) => {
          // A reader whose own agent ran it (the owner, or `checked.readers_own`) sees "your verifier's answer"; to
          // anyone else the builder reported it, and it is never counted as passed (u672-4; Sherlock2 on #872). "Both sides signed" rests on
          // the card's own statement per deal, which no verifier checked, so it stays "reported" (Sherlock2 on #1376).
          const st =
            c === "absent"
              ? "not_checked"
              : c === "reported" &&
                  ownRun &&
                  k !== "countersigned" &&
                  k !== "signed"
                ? "passed"
                : c;
          return {
            k,
            state: STATE_WORD[st] ?? "not-checked",
            row: el(
              "li",
              {
                "data-check-row": k,
                "data-state": STATE_WORD[st] ?? "not-checked",
              },
              el("span", { class: "cvh-trust-title" }, say(`card.badge.${k}`)),
              rungLink(
                idKey(digest ?? obj.keyId),
                RUNG_OF_CHECK[k]!,
                cardRecordWord,
              ),
              // The row's glyph is drawn on its left, so the state on the right is words alone (the v3 row form).
              el(
                "span",
                { class: "cvh-trust-sub" },
                // A card someone was sent names who reported the witness check, as the input names it (#1235).
                // A name with nothing visible names nobody, and so does one with a direction control, which could
                // reorder "not checked here" after it.
                st === "reported" && !owner && namesSomeone(m.checkedBy)
                  ? say("card.checkrow.state.reported_by", {
                      by: inputText("/checked/by", m.checkedBy),
                    })
                  : say(
                      ownRun && k === "witnessed" && st === "passed"
                        ? "trust.checked_witness"
                        : `card.checkrow.state.${st}`,
                    ),
              ),
            ),
          };
        });
  const checks =
    checkRows.length === 0
      ? null
      : el(
          "section",
          {
            class: "cvh-trust-block cvh-checks",
            "data-section": "trust",
            "data-history": "checked",
          },
          el("h2", null, say("deals.checks.heading")),
          // The trust line (#1285): conflicting on any failed check; sealed when the signature and the witness passed.
          (() => {
            // Sealed only on checks this page itself passed: a verifier's answer, even the owner's own, is not.
            const glyph: TrustGlyphState = checkRows.some(
              (r) => r.state === "failed",
            )
              ? "conflicting"
              : "incomplete";
            return el(
              "p",
              { class: "cvh-trust-line", "data-history": "trust-glyph" },
              ballSvg(glyph, null, 22),
              el(
                "span",
                null,
                say(`trust.glyph.${glyph}`),
                el(
                  "span",
                  { "data-trust-statement": "" },
                  " · ",
                  say(
                    glyph === "conflicting"
                      ? "trust.statement.failed"
                      : // The reader's own verifier checked the witness: say so, never that none vouched (#1299).
                        ownRun &&
                          checkRows.some(
                            (r) => r.k === "witnessed" && r.state === "passed",
                          )
                        ? "trust.statement.own_verifier"
                        : witnessStatement(
                            checkRows.find((r) => r.k === "witnessed")?.state,
                          ),
                  ),
                ),
              ),
            );
          })(),
          el(
            "p",
            { class: "cvh-ran", "data-history": "ran" },
            // "✓ n passed · m not checked here", never "k of n" (u672-1, u325-3); no tick on a zero.
            markedList(
              [
                ...(checkRows.some((r) => r.state === "passed")
                  ? [
                      say("card.checks.passed", {
                        n: inputDerived(
                          "checks:passed",
                          [""],
                          String(
                            checkRows.filter((r) => r.state === "passed")
                              .length,
                          ),
                        ),
                      }),
                    ]
                  : []),
                // A check that failed ran, so it is not among the unchecked.
                ...(checkRows.some((r) => r.state === "failed")
                  ? [
                      say("deals.trust.failed", {
                        n: inputDerived(
                          "tally:failed",
                          [""],
                          String(
                            checkRows.filter((r) => r.state === "failed")
                              .length,
                          ),
                        ),
                      }),
                    ]
                  : []),
                say("card.checks.not_checked", {
                  n: inputDerived(
                    "tally:unchecked",
                    [""],
                    String(
                      checkRows.filter(
                        (r) => r.state !== "passed" && r.state !== "failed",
                      ).length,
                    ),
                  ),
                }),
              ],
              " · ",
            ),
            // #2449 (Sherlock 1): these counts are this page's own verifier result, not a figure of the signed file.
            say("card.checks.source"),
          ),
          el(
            "p",
            { class: "cvh-legend", "data-history": "legend" },
            markedList(
              (["passed", "reported", "not_checked", "fail"] as const)
                .filter((st) =>
                  checkRows.some((r) => r.state === (STATE_WORD[st] ?? "")),
                )
                .map((st) => say(`card.legend.${st}`)),
              " · ",
            ),
          ),
          // What "not checked here" means, said once for the rows above and every deal's stamps below (#601).
          // The note explains "○ Not checked here": where a row or a stamp draws it, and on a card someone was sent,
          // whose reported rows say those words. On the owner's page a ◐ row is explained by the legend alone.
          checkRows.some(
            (r) =>
              r.state === "not-checked" || (!owner && r.state !== "passed"),
          ) || hasUncheckedStamp(rowList)
            ? el(
                "p",
                { class: "cvh-unchecked", "data-history": "unchecked-note" },
                say("unchecked.note"),
              )
            : null,
          el(
            "ul",
            { class: "cvh-trust-rows" },
            // A witness answer the card passes on sits first, under the statement (#1299).
            ...[
              ...checkRows.filter(
                (r) =>
                  r.k === "witnessed" &&
                  (r.state === "passed" || r.state === "reported"),
              ),
              ...checkRows.filter(
                (r) =>
                  r.k !== "witnessed" ||
                  (r.state !== "passed" && r.state !== "reported"),
              ),
            ].map((r) => r.row),
          ),
          // One short closing paragraph, as on the target; the trust line and its gloss move into Technical details.
          notProven,
          trustLine === null
            ? technical
            : {
                ...technical,
                children: [
                  technical.children[0] as HistoryElement,
                  trustLine,
                  ...technical.children.slice(1),
                ],
              },
        );

  // The card's mood (#713 step 8b, the owner page's rule): no seal where the card shows no outcome split (samples it cannot
  // separate, V9) or counts no deal (docs/design/history-view.md, "no real deal, no seal"); a failed card wears the
  // not-as-agreed seal as the owner page's failed branch does; otherwise any deal that did not hold, else any still open, else done.
  // A card someone was sent wears the same seal by its counts: Ethan's order of 2026-12-01 ("where is the seal?!!") replaces
  // the earlier no-seal answer (Q3, Sherlock2's PM answer; docs/design/history-view.md, Their History).
  const mood = failed
    ? "not_as_agreed"
    : real.of === 0
      ? ""
      : real.didNotHold > 0
        ? "not_as_agreed"
        : real.undecided > 0
          ? "waiting"
          : "done";
  return {
    failed,
    header,
    asOfBar,
    tiles,
    badges,
    hero,
    rows: rowList,
    trust: trustLine,
    notProven,
    technical,
    footer,
    mood,
    // H1 (#2422): a sweeping "Every deal went as agreed" is not said over a thin counted history.
    disputes: ((): HistoryElement | null => {
      const line = failed ? null : disputesLine();
      const more = failed ? [] : fileTallies();
      return line === null && more.length === 0
        ? null
        : el(
            "section",
            { class: "cvh-disputes" },
            line,
            line === null ? null : takenInOnly(),
            ...more,
          );
    })(),
    moodWords:
      mood !== "" && !failed
        ? say(
            mood === "done" && real.of < THIN_HISTORY
              ? "card.seal.done.limited"
              : `deals.seal.${mood}`,
          )
        : null,
    checks,
  };
}

/**
 * The module page's own check panel (L2, after the core's verification
 * section): the card's SH 6 properties as this page checked them, what the
 * block does not carry, the snapshot's witness and the card statements'
 * registration under the reader's own list (the Python module's "Which
 * checks ran").
 */
function moduleChecks(
  mod: ModuleFrame,
  say: (key: string, values?: Readonly<Record<string, string>>) => string,
  time: (t: Instant) => HistoryElement,
): HistoryElement {
  const mark = (status: string): string =>
    status === "PASS" ? "✓" : status === "FAIL" ? "✗" : "–";
  const rows = Object.entries(mod.properties ?? {}).map(([p, status]) =>
    el(
      "li",
      { class: "cvh-proof-row", "data-check": p, "data-check-status": status },
      el("span", { class: "cvh-mark", "data-status": status }, mark(status)),
      el(
        "span",
        null,
        el(
          "span",
          { class: "cvh-sr" },
          `${say(`card.module.status.${status}`)}: `,
        ),
        el("span", null, say(`card.module.property.${p}`)),
        mod.skipped.includes(p)
          ? el("span", { class: "cvh-note" }, say("card.module.skipped"))
          : null,
      ),
    ),
  );
  const missing = mod.held
    ? (["policy", "as_of", "deals"] as const).filter((k) => !mod.held![k])
    : [];
  const at = (seconds: number | null | undefined): HistoryElement[] =>
    typeof seconds === "number" && Number.isFinite(seconds)
      ? [time({ ms: seconds * 1000 })]
      : [];
  const w = mod.witness;
  const reg = mod.registration;
  return el(
    "section",
    { class: "cvh-panel", "data-history": "card-checks" },
    el("h2", null, say("card.module.checks.heading")),
    el("p", { class: "cvh-note" }, say("card.module.checks.lead")),
    el("ul", { class: "cvh-proof-list" }, ...rows),
    missing.length > 0
      ? el(
          "p",
          { class: "cvh-note", "data-history": "not-held" },
          say("card.module.not_held", {
            what: missing
              .map((k) => say(`card.module.not_held.${k}`))
              .join(", "),
          }),
        )
      : null,
    w?.shown && w.witness !== undefined
      ? el(
          "p",
          { "data-history": "witness" },
          say("card.module.witness.line", { witness: w.witness }),
          ...(at(w.at).length > 0 ? [" · ", ...at(w.at)] : []),
        )
      : w?.status === "NOT_CHECKED"
        ? el(
            "p",
            { class: "cvh-note", "data-history": "witness" },
            say("card.module.witness.came"),
          )
        : null,
    reg?.shown && reg.service !== undefined
      ? el(
          "p",
          { "data-history": "registration" },
          say("card.module.registration.line", { service: reg.service }),
          ...(at(reg.at).length > 0 ? [" · ", ...at(reg.at)] : []),
          el(
            "span",
            { class: "cvh-note" },
            ` ${say("card.module.registration.note")}`,
          ),
        )
      : reg?.status === "NOT_CHECKED"
        ? el(
            "p",
            { class: "cvh-note", "data-history": "registration" },
            say("card.module.registration.came"),
          )
        : reg?.status === "FAIL"
          ? el(
              "p",
              { class: "cvh-note", "data-history": "registration" },
              say("card.module.registration.failed"),
            )
          : null,
  );
}

/**
 * Whether a missing time is all that leaves `deal` out (SH 12): without it the card would count it. A deal also
 * outside the window, or a shop purchase the derivation leaves out, waits for nothing. An unreadable window or time
 * says nothing: the card's own check is what refuses such a card.
 */
export function waitsForTimeStamp(
  deal: Record<string, unknown>,
  derivation: string,
  window: unknown,
  anchorTime: unknown,
): boolean {
  const { left_out: left, ...rest } = deal;
  if (left !== "no_witness_time" || typeof anchorTime !== "string")
    return false;
  if (typeof window !== "object" || window === null) return false;
  const from = window as { all?: unknown; months?: unknown };
  try {
    return (
      !dealCounted(deal as Json, derivation, window as Json, anchorTime) &&
      dealCounted(
        rest as Json,
        derivation,
        from.all === true ? { all: true } : { months: from.months as Json },
        anchorTime,
      )
    );
  } catch (e) {
    if (e instanceof StandardHistoryInputError) return false;
    throw e;
  }
}

/**
 * Whether the card counts `deal`, and if not, why: the one reading both card pages mark a row from (#1403).
 * `windowFrom` is the window the card counts over: the card's own, whatever its token (SH 5.1). A window or time this
 * view cannot read leaves the row listed as counted: the card's own check is what refuses such a card.
 */
function dealStanding(
  deal: Record<string, unknown>,
  derivation: string,
  windowFrom: unknown,
  anchorTime: unknown,
): Pick<CardDeal, "counted" | "why" | "waiting"> {
  if (!isObj(windowFrom) || typeof anchorTime !== "string")
    return { counted: true };
  try {
    // dealCounted refuses a window it cannot read first, so no malformed window labels a row.
    const w = windowFrom as Json;
    if (dealCounted(deal as Json, derivation, w, anchorTime))
      return { counted: true };
    const why = dealLeftOutBy(deal as Json, derivation, w, anchorTime);
    if (why !== undefined) return { counted: false, why };
    // Only when the missing time is all that leaves it out: without it the deal would count.
    return waitsForTimeStamp(deal, derivation, windowFrom, anchorTime)
      ? { counted: false, waiting: true }
      : { counted: false };
  } catch (e) {
    // The card's strict time reading refuses a time this view reads (an offset, a fraction, a malformed anchor).
    if (e instanceof StandardHistoryInputError) return { counted: true };
    throw e;
  }
}

/** The module page's card, read for the drawer from the module's view model. */
export interface ModuleCard {
  readonly frame: ModuleFrame;
  readonly own: boolean;
  /** The card (the root record's disclosed agent_input); absent unless the card is standard. */
  readonly card: Readonly<Record<string, unknown>> | undefined;
  readonly keyId: string;
  readonly signedAt: string;
  readonly asOf: Readonly<Record<string, unknown>> | undefined;
  /** Entries the module checked with the card's entry rule; absent when none is listed. */
  readonly deals: readonly unknown[] | undefined;
  /** The block carries entries that do not have that form. */
  readonly dealsUnreadable: boolean;
}

/**
 * The drawer's card object from the module's view model. The card and its
 * entries already passed the card's own check (standard-history-card.ts), so
 * this projects them and adds no rule of the shaped-input page (whose limits
 * on ids and amount members are a caller's, not the card's). It reads only
 * the members the card's entry rule checks under the card's token (SH 5.2;
 * 11.2 for /3 to /5): `rows` under /3 to /5, `outcome` under /1 and /2,
 * never the other. A card that is not drawn still names its key in "Who
 * signed this card".
 */
function moduleCardObject(mc: ModuleCard): CardObject {
  const card = mc.card ?? {};
  const byRows =
    card["derivation"] === "standard_history/3" ||
    card["derivation"] === "standard_history/4" ||
    card["derivation"] === "standard_history/5" ||
    isKinded(card["derivation"]);
  const num = (v: unknown): number => (typeof v === "number" ? v : 0);
  const oc = isObj(card["outcomes"]) ? card["outcomes"] : {};
  const nc = isObj(card["not_counted"]) ? card["not_counted"] : {};
  const asOf = mc.asOf?.["anchor_time"];
  // Every token counts over the card's own window (SH 5.1).
  const windowFrom = card["window"];
  const deals =
    mc.deals === undefined
      ? undefined
      : mc.deals.filter(isObj).map((d): CardDeal => {
          const amount = isObj(d["amount"]) ? d["amount"] : undefined;
          const outcome = byRows ? undefined : d["outcome"];
          return {
            id: typeof d["deal"] === "string" ? d["deal"] : "",
            // Checked by the card's entry rule (an IP 5.2 time, a role), so neither fallback is reached.
            agreed:
              (typeof d["agreed_at"] === "string"
                ? parseInstant(d["agreed_at"])
                : undefined) ?? EPOCH,
            role: d["role"] === "bought" ? "bought" : "provided",
            ...dealStanding(d, String(card["derivation"]), windowFrom, asOf),
            amount:
              amount === undefined
                ? undefined
                : {
                    value: String(amount["value"]),
                    code: String(amount["assetCode"]),
                    scale: num(amount["assetScale"]),
                  },
            outcome:
              outcome === "held" ||
              outcome === "did_not_hold" ||
              outcome === "undecided"
                ? outcome
                : undefined,
            terms:
              byRows && Array.isArray(d["rows"])
                ? d["rows"].filter(isObj).map((row) => ({
                    holder: row["owed_by"] === "holder",
                    status: row["status"] as RowStatus,
                    value:
                      row["value"] === "met" || row["value"] === "not_met"
                        ? row["value"]
                        : undefined,
                    remedy:
                      typeof row["remedy"] === "string"
                        ? row["remedy"]
                        : undefined,
                  }))
                : undefined,
            bothHalves: d["happened"] === "stamped_by_both",
          };
        });
  return {
    derivation:
      typeof card["derivation"] === "string" ? card["derivation"] : "",
    keyId: mc.keyId,
    signedAt: parseInstant(mc.signedAt),
    outcomes: {
      of: num(oc["of"]),
      held: num(oc["held"]),
      didNotHold: num(oc["did_not_hold"]),
      undecided: num(oc["undecided"]),
    },
    waiting: num(nc["no_witness_time"]),
    // The card's check (SH 14) already held `shop_preauth` a tally of the counted deals under /5.
    ...((card["derivation"] === "standard_history/5" ||
      isKinded(card["derivation"])) &&
    isObj(card["shop_preauth"])
      ? {
          shopPreauth: {
            of: num(card["shop_preauth"]["of"]),
            count: num(card["shop_preauth"]["count"]),
          },
        }
      : {}),
    ...(isKinded(card["derivation"]) ? { kinds: readKinds(card) } : {}),
    asOf: typeof asOf === "string" ? parseInstant(asOf) : undefined,
    deals,
    // A module card is drawn only after the card's own check accepted it, and that check refuses a `disputes` that
    // is not a partitioned tally (standard-history-card.ts), so a bad tally never reaches a drawn module page. Its
    // received disputes are said only when this page's own signature check passed: a card is drawn without a
    // signature (NOT_PRESENT, NOT_CHECKED), and Steven's ruling draws nothing on a card that did not verify (ops
    // u568), and an unsigned card is one this page did not verify.
    ...(mc.frame.signature.status === "PASS"
      ? readReceivedDisputes(card as Record<string, Json>)
      : {}),
    // #2449 H9: the card's own tallies, said "in the signed file" only where this page's signature check passed, as for
    // the received disputes above; the card's check already held them partitions.
    ...(mc.frame.signature.status === "PASS" &&
    typeof card["derivation"] === "string"
      ? readFileTallies(card as Record<string, Json>, card["derivation"])
      : {}),
  };
}

/**
 * The module page's three regions (history-view-module.ts): L0 the counts
 * and the holder's rows, L1 who signed it and what this does not prove, L2
 * the card's own checks and the technical details. Each region is a
 * `cv-history` element, so the view's stylesheet applies to it.
 */
export function historyModuleCardParts(mc: ModuleCard): {
  readonly L0: HistoryElement;
  readonly L1: HistoryElement;
  readonly L2: HistoryElement;
} {
  const failed = mc.frame.state !== "card" || mc.card === undefined;
  const obj = moduleCardObject(mc);
  const say0 = (key: string): string => {
    const t = BASE[key];
    if (t === undefined) throw new Error(`history-view: no words for ${key}`);
    return markedWord(key, t, {}, PLACEHOLDER);
  };
  const parts = drawCardParts({
    owner: mc.own,
    words: {},
    name: undefined,
    obj,
    extras: new Map(),
    sample: undefined,
    failed,
    module: mc.frame,
  });
  // A card someone was sent opens as a page of its own (#707, Sherlock2): "History card", the key that signed it in the
  // receipt's short form (the sealed card names no one, so there is no name to give), and "Copy made for you", never "Your
  // private copy". A name a reader's own record gives for that key is the caller's, drawn on the input path.
  const header = mc.own
    ? null
    : el(
        "header",
        { class: "cvh-header", "data-history": "header" },
        el("h1", { class: "cvh-title" }, say0("card.module.title")),
        el(
          "p",
          { class: "cvh-tags" },
          el(
            "span",
            { class: "cvh-tag", "data-audience": "shared" },
            say0("card.tag.shared"),
          ),
          mc.keyId === ""
            ? null
            : // "Signed by" only where this page's own check of the signature passed; any other state says the card names the
              // key, which claims nothing (a failed or unchecked signature is never a signer).
              el(
                "span",
                { class: "cvh-signer", "data-history": "signer" },
                markedWord(
                  mc.frame.signature.status === "PASS"
                    ? "card.module.signer"
                    : "card.module.signer.named",
                  BASE[
                    mc.frame.signature.status === "PASS"
                      ? "card.module.signer"
                      : "card.module.signer.named"
                  ]!,
                  { key: `\u2026${mc.keyId.slice(-4)}` },
                  PLACEHOLDER,
                ),
              ),
        ),
      );
  const region = (depth: string, ...children: (HistoryElement | null)[]) =>
    el(
      "section",
      {
        class: "cv-history cvh-card cvh-module",
        "data-history": "view",
        "data-depth": depth,
        "data-kind": "deal",
        "data-perspective": mc.own ? "yours" : "theirs",
        // An unknown version is not a failed card: nothing was checked.
        "data-verdict":
          mc.frame.state === "unknown_version"
            ? "unchecked"
            : parts.failed
              ? "failed"
              : "pass",
      },
      ...children,
    );
  return {
    L0: region(
      "L0",
      header,
      parts.hero,
      parts.disputes,
      parts.rows,
      mc.dealsUnreadable && !failed
        ? el(
            "p",
            { class: "cvh-note", "data-history": "rows-unreadable" },
            say0("card.module.rows.unreadable"),
          )
        : null,
      parts.trust,
      parts.notProven,
    ),
    // The L1 slot stays empty: Technical details is the one disclosure, in the L2 slot (#448).
    L1: region("L1"),
    L2: region("L2", parts.technical),
  };
}

/** The seal drawn at a History row or hero: the shared shapes for `mood`, none of the mood's for an empty one. */
export function sealSvg(mood: string, size = 48): HistoryElement {
  const shapes = sealShapes(mood, size);
  return el(
    "svg",
    {
      viewBox: "0 0 120 120",
      width: String(size),
      height: String(size),
      "aria-hidden": "true",
      focusable: "false",
      class: "cvh-seal-art",
      "data-seal": mood,
    },
    ...shapes.map(([tag, attrs]) => el(tag, attrs)),
  );
}

/** The Action State ball in one trust state (capsule-viewer#1285), named for assistive technology. */
export function ballSvg(
  state: TrustGlyphState,
  label: string | null,
  size = 20,
): HistoryElement {
  return el(
    "svg",
    {
      viewBox: "0 0 100 100",
      width: String(size),
      height: String(size),
      ...(label === null
        ? { "aria-hidden": "true" }
        : { role: "img", "aria-label": label }),
      focusable: "false",
      class: "cvh-trust-glyph cv-trust-glyph",
      "data-trust-glyph": state,
    },
    ...ballShapes(state).map(([tag, attrs]) => el(tag, attrs)),
  );
}

// --- the page --------------------------------------------------------------

const TOP = [
  "view",
  "kind",
  "surface",
  "reader",
  "holder",
  "audience",
  "built_at",
  "checked",
  "outcome",
  "picked",
  "coverage",
  "producer",
  "rows",
  "rows_shared",
  "chain",
  "checks",
  "periods",
  "sharing",
  "signer_directory",
  "period",
  "disputes",
  "share",
] as const;

/**
 * The History view's element tree for `input`, or every reason it is
 * refused. `overlay` is a product caller's words (surface `product` only).
 */
/**
 * RFC 8785 of a parsed JSON value, written out here: the History script ships
 * alone and runs where AAC's encoder cannot load (no TextEncoder at start).
 * Undefined for a string with a lone surrogate, which has no canonical form.
 */
function canonicalJson(value: unknown): string | undefined {
  if (typeof value === "string")
    return /\p{Surrogate}/u.test(value) ? undefined : JSON.stringify(value);
  if (value === null || typeof value !== "object") return JSON.stringify(value);
  const parts = Array.isArray(value)
    ? value.map(canonicalJson)
    : Object.keys(value)
        .sort()
        .map((key) => {
          const name = canonicalJson(key);
          const member = canonicalJson((value as Record<string, unknown>)[key]);
          return name === undefined || member === undefined
            ? undefined
            : `${name}:${member}`;
        });
  if (parts.includes(undefined)) return undefined;
  const body = parts.join(",");
  return Array.isArray(value) ? `[${body}]` : `{${body}}`;
}

/**
 * The input's fingerprint, the SHA-256 of its canonical JSON; undefined for an
 * input with no canonical form (a lone surrogate) or where nothing can encode
 * UTF-8. The page draws without it.
 */
function fingerprintValue(input: unknown): HistoryElement | undefined {
  const canonical = canonicalJson(input);
  if (canonical === undefined || typeof TextEncoder === "undefined")
    return undefined;
  return el(
    "code",
    null,
    inputDerived("fingerprint", [""], sha256Hex(canonical)),
  );
}

/**
 * What the trust statement says of a witness no one's verifier vouched for, by what the page read of it (Sherlock2, #1488
 * V4, ops u389, replacing the 12-11 answer on #1299): a witness the verifier reported is said to be reported, never that
 * none vouched; an answer withheld or missing says this page did not check; only a check that found none says none.
 */
function witnessStatement(state: string | undefined): string {
  if (state === "reported") return "trust.statement.witness_reported";
  if (state === "not-checked") return "trust.statement.witness_unchecked";
  return "trust.statement.no_witness";
}

/** The witness slot's answers on a deals page, read as the trust statement's state (see witnessStatement). */
function witnessSlot(
  states: readonly (string | undefined)[],
  ranHere: boolean,
): string | undefined {
  if (!ranHere && states.includes("passed")) return "reported";
  if (states.includes("not_checked")) return "not-checked";
  return undefined;
}

/** One piece of a card's counts line: a pack key and the numbers its words hold. */
interface CountsPart {
  readonly key: string;
  readonly n?: number;
  readonly h?: number;
  readonly k?: number;
  readonly u?: number;
}

/** Below this many counted deals the card's headline says "Limited history" (#2422 H1; the threshold is the viewer's, not the file's). */
const THIN_HISTORY = 10;

/**
 * The card page's headline (#2422 H1): the numerator and the denominator, "1 of 11 counted deals met its terms", then the
 * deals that did not hold and the ones not final yet, and "Limited history" where the counted history is thin. Never a
 * sweeping line over a few deals. The text a host prints (historyCountsLine) keeps countsParts.
 */
export function headlineParts(
  c: {
    readonly of: number;
    readonly held: number;
    readonly didNotHold: number;
    readonly undecided: number;
  },
  reader: "owner" | "recipient",
  windowed: boolean,
): CountsPart[] {
  if (c.of === 0)
    return [{ key: windowed ? "card.counts.none.v5" : "card.counts.none" }];
  const owner = reader === "owner";
  // No deal is final yet: say that, never "0 of 2 ... met, 0 not met, 2 not final yet" (Sherlock 52c08255).
  if (c.undecided === c.of && c.didNotHold === 0)
    return [
      {
        key: `card.headline.nofinal${windowed ? ".v5" : ""}.${c.of === 1 ? "one" : "other"}`,
        n: c.of,
      },
      {
        key: c.of < THIN_HISTORY ? "card.headline.limited" : "card.counts.end",
      },
    ];
  return [
    {
      key: `card.headline${windowed ? ".v5" : ""}.${c.of === 1 ? "one" : "other"}`,
      n: c.of,
      h: c.held,
    },
    ...(c.didNotHold > 0
      ? [
          {
            key: owner ? "card.counts.didnt" : "card.counts.didnt.theirs",
            k: c.didNotHold,
          },
        ]
      : []),
    ...(c.undecided > 0 ? [{ key: "card.counts.open", u: c.undecided }] : []),
    { key: c.of < THIN_HISTORY ? "card.headline.limited" : "card.counts.end" },
  ];
}

/**
 * The pieces of the counts line, selected by who reads the card: the holder's own card says "met" and "not met"
 * (#597), a card someone was sent says Steven's "didn't go as agreed" (u704, u706, #937). A host that prints the line
 * (historyCountsLine) comes from here; the card page's headline is headlineParts (#2422 H1).
 */
function countsParts(
  c: {
    readonly of: number;
    readonly didNotHold: number;
    readonly undecided: number;
  },
  reader: "owner" | "recipient",
  windowed: boolean,
): CountsPart[] {
  const owner = reader === "owner";
  if (c.of === 0)
    return [{ key: windowed ? "card.counts.none.v5" : "card.counts.none" }];
  const head: CountsPart = {
    key: `${windowed ? "card.counts.v5" : "card.counts"}.${c.of === 1 ? "one" : "other"}`,
    n: c.of,
  };
  // No deal is final yet: say that, never "0 not met, 2 not final yet" (Sherlock 60e18188).
  if (c.undecided === c.of && c.didNotHold === 0)
    return [
      head,
      { key: c.of === 1 ? "card.counts.nofinal.one" : "card.counts.nofinal" },
    ];
  if (c.didNotHold === 0 && c.undecided === 0)
    return [
      head,
      {
        key:
          c.of === 1
            ? owner
              ? "card.counts.all.one"
              : "card.counts.all.one.theirs"
            : owner
              ? "card.counts.all"
              : "card.counts.all.theirs",
      },
    ];
  return [
    head,
    {
      key: owner ? "card.counts.didnt" : "card.counts.didnt.theirs",
      k: c.didNotHold,
    },
    ...(c.undecided > 0 ? [{ key: "card.counts.open", u: c.undecided }] : []),
  ];
}

/**
 * The card's counts line as plain text, for a host that prints it (a chat, a terminal): the same words and the same
 * choice by `reader` as the card page, with no marks. `windowed` is a card of a shop pre-authorization window.
 */
export function historyCountsLine(
  counts: {
    readonly of: number;
    readonly didNotHold: number;
    readonly undecided: number;
  },
  reader: "owner" | "recipient",
  windowed = false,
): string {
  const number = (n: number | undefined): string => grouped(String(n ?? 0));
  return countsParts(counts, reader, windowed)
    .map((p) =>
      (BASE[p.key] ?? `[${p.key}]`).replace(PLACEHOLDER, (_m, name: string) =>
        number(name === "n" ? p.n : name === "k" ? p.k : p.u),
      ),
    )
    .join("");
}

export function buildHistoryView(
  input: unknown,
  overlay?: unknown,
  // A static page runs no script, so nothing on it ran in the reader's browser
  // (capsule-viewer#530): see `where` below.
  options: { readonly static?: boolean } = {},
):
  | { readonly ok: true; readonly tree: HistoryElement }
  | { readonly ok: false; readonly reasons: readonly string[] } {
  const r = new Reader();
  // A deal page that carries its signed object is the card page (#384).
  if (isObj(input) && "machine" in input) {
    if (input["view"] !== HISTORY_VIEW)
      r.refuse("input.view", `is not ${HISTORY_VIEW}`);
    return buildCardPage(r, input, overlay, options);
  }
  const o = r.object(input, "input", TOP, [
    "view",
    "kind",
    "surface",
    "reader",
    "holder",
    "audience",
    "built_at",
    "checked",
    "rows",
    "checks",
  ]);
  if (!o) return { ok: false, reasons: r.reasons };
  if (o["view"] !== HISTORY_VIEW)
    r.refuse("input.view", `is not ${HISTORY_VIEW}`);
  // One template (#657): every History page lists deals. A mesh exchange is a deal, and a node's checkpoint chain is `chain`.
  if (o["kind"] === "checkpoint")
    r.refuse(
      "input.kind",
      "a History page lists deals; send the node's checkpoints as `chain`",
    );
  else if (o["kind"] !== "deal") r.refuse("input.kind", "is not deal");
  const surface =
    r.oneOf(o["surface"], "input.surface", ["neutral", "product"] as const) ??
    "neutral";
  const reader =
    r.oneOf(o["reader"], "input.reader", ["owner", "recipient"] as const) ??
    "recipient";

  let words: Record<string, string> = {};
  if (overlay !== undefined) {
    if (surface !== "product")
      r.refuse("overlay", "a neutral page takes no overlay");
    else words = readOverlay(r, overlay);
  }

  const ho = r.object(
    o["holder"],
    "input.holder",
    ["node", "name", "site", "demo"],
    [],
  );
  const node =
    ho && "node" in ho
      ? r.string(ho["node"], "input.holder.node", 200)
      : undefined;
  const name =
    ho && "name" in ho
      ? r.string(ho["name"], "input.holder.name", 200)
      : undefined;
  // A node page names its node; every other page is a person's own store or a copy made from it.
  const isNode = node !== undefined;
  // #692: what the owner's page says about the seller, the disputes and the link to a card to share. Owner page only,
  // and only where the page draws the v5 layout; refused elsewhere, not ignored.
  const ownerOnly = (path: string): boolean => {
    if (reader === "owner" && !isNode && !("picked" in o)) return true;
    r.refuse(path, "is only for the owner's own page, not a picked selection");
    return false;
  };
  // A value that lands in a page attribute holds none of the characters an attribute cannot carry (see ATTR_VALUE).
  const attrOk = (path: string, v: string | undefined): boolean => {
    if (v === undefined || ATTR_VALUE.test(v)) return true;
    r.refuse(path, "holds a <, >, double quote or no-break space");
    return false;
  };
  const { site, siteDemo, disputes, shareHref } = readOwnerMembers(
    r,
    o,
    ho,
    ownerOnly,
    attrOk,
  );

  const au = r.object(
    o["audience"],
    "input.audience",
    ["kind", "for"],
    ["kind"],
  );
  const audienceKind = au
    ? (r.oneOf(au["kind"], "input.audience.kind", [
        "private",
        "shared",
        "anyone",
      ] as const) ?? "anyone")
    : "anyone";
  const audienceFor =
    audienceKind === "shared" && au
      ? r.string(au["for"], "input.audience.for", 200)
      : undefined;
  if (audienceKind !== "shared" && au && "for" in au)
    r.refuse("input.audience.for", "is only for a shared audience");

  const built = r.time(o["built_at"], "input.built_at") ?? EPOCH;
  const ck = r.object(
    o["checked"],
    "input.checked",
    ["where", "by"],
    ["where", "by"],
  );
  const where = ck
    ? (r.oneOf(ck["where"], "input.checked.where", [
        "page",
        "builder",
      ] as const) ?? "builder")
    : "builder";
  const checkedBy = ck
    ? (r.string(ck["by"], "input.checked.by", 200) ?? "")
    : "";
  // The name lands in a `data-by` attribute on the trust rows, so it holds none of the characters an attribute cannot
  // carry (it threw at draw time before this).
  if (!ATTR_VALUE.test(checkedBy))
    r.refuse(
      "input.checked.by",
      "holds a <, >, double quote or no-break space",
    );
  // `page` says the caller's script ran the checks when the page opened. A
  // static page has no script, so it draws the builder line instead: the
  // checks are the caller's, named by `checked.by`, and none ran here.
  const drawnWhere = options.static === true ? "builder" : where;

  let outcome: "answered" | "refused" | "unreadable" = "answered";
  let refusedReason: string | undefined;
  if ("outcome" in o) {
    if (!isNode) r.refuse("input.outcome", "is only for a node page");
    const oc = r.object(
      o["outcome"],
      "input.outcome",
      ["kind", "reason"],
      ["kind"],
    );
    if (oc) {
      outcome =
        r.oneOf(oc["kind"], "input.outcome.kind", [
          "answered",
          "refused",
          "unreadable",
        ] as const) ?? "answered";
      if (outcome === "refused")
        refusedReason = r.string(oc["reason"], "input.outcome.reason", 200);
      else if ("reason" in oc)
        r.refuse("input.outcome.reason", "is only for a refused answer");
    }
  }

  const picked =
    "picked" in o ? r.bool(o["picked"], "input.picked") === true : false;
  if (picked && isNode) r.refuse("input.picked", "is not for a node page");
  const statedCoverage =
    "coverage" in o
      ? r.oneOf(o["coverage"], "input.coverage", ["holder_selected"] as const)
      : undefined;
  const producer =
    "producer" in o
      ? r.string(o["producer"], "input.producer", 200)
      : undefined;
  if (!isNode && reader === "recipient" && name === undefined)
    r.refuse(
      "input.holder.name",
      "is missing (a deal page shown to someone else names whose it is)",
    );
  else if (picked && name === undefined)
    r.refuse(
      "input.holder.name",
      "is missing (a picked selection names who picked it)",
    );

  const rows: ReadDeal[] = [];
  if (Array.isArray(o["rows"])) {
    if (o["rows"].length > 10_000)
      r.refuse("input.rows", "has more than 10000 rows");
    o["rows"].forEach((row, i) => {
      const read = readRow(
        r,
        row,
        `input.rows[${i}]`,
        // Receipt links and the other side's name are drawn only on the owner's own private page.
        reader === "owner" && audienceKind === "private" && !isNode && !picked,
        reader === "owner" && audienceKind === "private" && isNode,
      );
      if (read) rows.push(read);
    });
    if (outcome !== "answered" && o["rows"].length > 0)
      r.refuse("input.rows", "must be empty unless the node answered");
  } else r.refuse("input.rows", "is not a list");

  // A node's chain (#657): one trust row, never rows.
  let chain: ReadChain | undefined;
  if ("chain" in o) {
    if (!isNode) r.refuse("input.chain", "is only for a node page");
    chain = readChain(r, o["chain"], "input.chain");
    if (chain && outcome !== "answered")
      r.refuse("input.chain", "must be absent unless the node answered");
  }
  // Whether the node showed this reader its exchanges. A node says nothing about any exchange to anyone who asks, so
  // its public summary has no rows by design, and "No deals yet" there would claim it never traded (Sherlock2, #657).
  let rowsShared = true;
  if ("rows_shared" in o) {
    if (!isNode) r.refuse("input.rows_shared", "is only for a node page");
    const v = r.bool(o["rows_shared"], "input.rows_shared");
    if (v === false && rows.length > 0)
      r.refuse("input.rows_shared", "is false but the page lists rows");
    if (v !== undefined) rowsShared = v;
  }

  const checks: {
    id: string;
    status: CheckStatus;
    /** Added by this view, not stated by the input: no one reported it. */
    implied?: true;
    /** Who ran this check and when, as the builder names them (#692); both or neither. Owner page only. */
    ranBy?: string;
    ranAt?: Instant;
  }[] = [];
  if (Array.isArray(o["checks"])) {
    o["checks"].forEach((c, i) => {
      const path = `input.checks[${i}]`;
      const co = r.object(
        c,
        path,
        ["id", "status", "values", "by", "at"],
        ["id", "status"],
      );
      if (!co) return;
      const id = r.oneOf(co["id"], `${path}.id`, HISTORY_CHECK_IDS);
      const status = r.oneOf(co["status"], `${path}.status`, [
        "pass",
        "fail",
        "not_run",
      ] as const);
      if ("values" in co) {
        const vo = r.object(co["values"], `${path}.values`, [], []);
        if (vo && Object.keys(vo).length > 0)
          r.refuse(
            `${path}.values`,
            "names a placeholder the check's words do not have",
          );
      }
      if (id && checks.some((x) => x.id === id))
        r.refuse(`${path}.id`, "is listed twice");
      let ranBy: string | undefined;
      let ranAt: Instant | undefined;
      if ("by" in co || "at" in co) {
        if (!("by" in co && "at" in co))
          r.refuse(path, "names who ran the check or when, but not both");
        else if (ownerOnly(`${path}.by`)) {
          ranBy = r.string(co["by"], `${path}.by`, 32);
          ranAt = r.time(co["at"], `${path}.at`);
          // A short token naming the program that ran the check, never words.
          if (
            ranBy !== undefined &&
            !/^[a-z0-9][a-z0-9._-]{0,31}$/u.test(ranBy)
          )
            r.refuse(
              `${path}.by`,
              "is not a token of lower-case letters, digits, dot, dash and underscore",
            );
          if (typeof co["at"] === "string" && !/Z$/u.test(co["at"]))
            r.refuse(`${path}.at`, "is not a UTC time (ending in Z)");
        }
      }
      // Who ran a check and when is said for a check that ran, whichever way it came out (evidencebook-skills#713: the
      // builder names capsulectl on a failed check too); a check that did not run has no one to name, so it is refused
      // rather than kept as data the page does not show.
      if (ranBy !== undefined && status !== undefined && status === "not_run") {
        r.refuse(`${path}.by`, "names who ran a check that did not run");
        ranBy = undefined;
        ranAt = undefined;
      }
      if (id && status)
        checks.push({
          id,
          status,
          ...(ranBy !== undefined && ranBy !== "" && ranAt !== undefined
            ? { ranBy, ranAt }
            : {}),
        });
    });
    // A person's own store says whether its deals were read with their reports; a node page's rows are what the node
    // gave, so it has no such check to miss (Sherlock2, F10).
    if (!isNode && !checks.some((x) => x.id === "deal_report"))
      checks.push({ id: "deal_report", status: "not_run", implied: true });
  } else r.refuse("input.checks", "is not a list");
  // The seller card, the Disputes tile, the share button, the other side's line and a named verifier are drawn by the
  // owner's v5 layout only; a page whose rows name neither a result nor a sample draws none of it, so it is refused
  // rather than silently dropping what the builder sent (#692).
  if (
    (site !== undefined ||
      disputes !== undefined ||
      shareHref !== undefined ||
      rows.some(
        (x) =>
          x.otherSide !== undefined ||
          x.band !== undefined ||
          (x.counterparty !== undefined && !isNode),
      ) ||
      checks.some((c) => c.ranBy !== undefined)) &&
    !rows.some((x) => x.sample || x.result !== undefined)
  )
    r.refuse(
      "input",
      "names the seller's site, disputes, a share link, the other side, a counterparty, a value band or who ran a check, which only the owner's page draws when a row names its result or is a sample",
    );

  const periods: {
    from: Instant;
    to: Instant;
    cells: { what: string; value: string | undefined; at: string }[];
  }[] = [];
  if ("periods" in o) {
    if (!isNode) r.refuse("input.periods", "is only for a node page");
    if (Array.isArray(o["periods"]))
      o["periods"].forEach((p, i) => {
        const path = `input.periods[${i}]`;
        const po = r.object(
          p,
          path,
          ["from", "to", "cells"],
          ["from", "to", "cells"],
        );
        if (!po) return;
        const from = r.date(po["from"], `${path}.from`);
        const to = r.date(po["to"], `${path}.to`);
        const cells: { what: string; value: string | undefined; at: string }[] =
          [];
        if (Array.isArray(po["cells"]))
          po["cells"].forEach((c, j) => {
            const co = r.object(
              c,
              `${path}.cells[${j}]`,
              ["what", "value", "withheld"],
              ["what"],
            );
            const what = co
              ? r.string(co["what"], `${path}.cells[${j}].what`, 200)
              : undefined;
            const withheld = co !== null && "withheld" in co;
            if (withheld && co["withheld"] !== true)
              r.refuse(`${path}.cells[${j}].withheld`, "is not true");
            if (co && withheld === "value" in co)
              r.refuse(
                `${path}.cells[${j}]`,
                "carries either a value or withheld: true",
              );
            const value =
              co && "value" in co
                ? r.string(co["value"], `${path}.cells[${j}].value`, 40)
                : undefined;
            if (what !== undefined)
              cells.push({ what, value, at: pointerOf(`${path}.cells[${j}]`) });
          });
        else r.refuse(`${path}.cells`, "is not a list");
        if (from && to) periods.push({ from, to, cells });
      });
    else r.refuse("input.periods", "is not a list");
  }

  let sharing: CheckedSharing | undefined;
  if (isNode && !("sharing" in o))
    r.refuse(
      "input.sharing",
      "is missing (a node page says what its node shares)",
    );
  if ("sharing" in o) {
    if (!isNode) r.refuse("input.sharing", "is only for a node page");
    const keys = [
      "standard_history",
      "history_segments",
      "record_at_completion",
      "adjudications",
      "exchange_corroboration",
      "adjudicate_differing_twins",
      "witnesses",
      "own_witnesses",
      "own_witness_domain",
      "own_witness_details",
      "share_deal_half",
      "stranger_safe",
      "stranger_may_be_refused",
    ];
    const so = r.object(o["sharing"], "input.sharing", keys, []);
    if (so) {
      let witnesses: string[] | undefined;
      if ("witnesses" in so) {
        witnesses = [];
        if (Array.isArray(so["witnesses"]))
          for (const [i, w] of so["witnesses"].entries()) {
            const s = r.string(w, `input.sharing.witnesses[${i}]`, 300);
            if (s !== undefined) witnesses.push(s);
          }
        else r.refuse("input.sharing.witnesses", "is not a list");
      }
      let ownWitnesses: number[] | undefined;
      if ("own_witnesses" in so) {
        ownWitnesses = [];
        if (witnesses === undefined)
          r.refuse(
            "input.sharing.own_witnesses",
            "is only for a sharing block that lists witnesses",
          );
        else if (Array.isArray(so["own_witnesses"]))
          for (const [i, w] of so["own_witnesses"].entries()) {
            const at = `input.sharing.own_witnesses[${i}]`;
            const place = count(w);
            if (place === undefined || place >= witnesses.length)
              r.refuse(at, "is not a place in the witnesses list");
            else if (ownWitnesses.includes(place))
              r.refuse(at, "is listed twice");
            else ownWitnesses.push(place);
          }
        else r.refuse("input.sharing.own_witnesses", "is not a list");
      }
      const ownDetails = new Map<number, OwnDetail>();
      if ("own_witness_details" in so) {
        const list = so["own_witness_details"];
        if (Array.isArray(list))
          for (const [i, w] of list.entries()) {
            const at = `input.sharing.own_witness_details[${i}]`;
            const entry = r.object(
              w,
              at,
              ["place", "own_witness_domain", "own_witness_name"],
              ["place"],
            );
            if (!entry) continue;
            const place = count(entry["place"]);
            if (place === undefined || !ownWitnesses?.includes(place))
              r.refuse(at, "is not a place in own_witnesses");
            else if (ownDetails.has(place)) r.refuse(at, "is listed twice");
            else
              ownDetails.set(place, {
                pointer: `/sharing/own_witness_details/${i}`,
                domain:
                  "own_witness_domain" in entry
                    ? readDomain(
                        r,
                        entry["own_witness_domain"],
                        `${at}.own_witness_domain`,
                      )
                    : undefined,
                name:
                  "own_witness_name" in entry
                    ? readDirectoryName(
                        r,
                        entry["own_witness_name"],
                        `${at}.own_witness_name`,
                      )
                    : undefined,
              });
          }
        else r.refuse("input.sharing.own_witness_details", "is not a list");
      }
      let strangerSafe: string[] | undefined;
      if ("stranger_safe" in so) {
        strangerSafe = [];
        if (Array.isArray(so["stranger_safe"]))
          for (const [i, w] of so["stranger_safe"].entries()) {
            const t = r.string(w, `input.sharing.stranger_safe[${i}]`, 80);
            if (t !== undefined) strangerSafe.push(t);
          }
        else r.refuse("input.sharing.stranger_safe", "is not a list");
      }
      // Every member is optional: one the node does not state stays absent
      // and is named in the one closing "this node's settings don't say" line.
      const stated: Record<string, unknown> = {};
      let wrong = false;
      const take = (k: string, parse: () => unknown) => {
        if (!(k in so)) return;
        const v = parse();
        if (v === undefined) wrong = true;
        else stated[k] = v;
      };
      const on = (k: string) =>
        take(k, () => r.bool(so[k], `input.sharing.${k}`));
      const one = (k: string, values: readonly string[]) =>
        take(k, () => r.oneOf(so[k], `input.sharing.${k}`, values));
      const onOrSigned = (k: string) =>
        take(k, () =>
          so[k] === "signed_requesters"
            ? so[k]
            : r.bool(so[k], `input.sharing.${k}`),
        );
      onOrSigned("standard_history");
      one("history_segments", ["off", "counterparties", "peers"]);
      let ownWitnessDomain: string | undefined;
      if ("own_witness_domain" in so) {
        if (ownWitnesses === undefined || ownWitnesses.length === 0)
          r.refuse(
            "input.sharing.own_witness_domain",
            "is only for a sharing block with own witnesses",
          );
        else
          ownWitnessDomain = readDomain(
            r,
            so["own_witness_domain"],
            "input.sharing.own_witness_domain",
          );
      }
      one("record_at_completion", ["counterparty", "off"]);
      one("adjudications", ["deliver_to_subjects", "when_asked", "off"]);
      onOrSigned("exchange_corroboration");
      if ("stranger_may_be_refused" in so) {
        const at = "input.sharing.stranger_may_be_refused";
        if (so["stranger_may_be_refused"] !== true) r.refuse(at, "is not true");
        else if (strangerSafe === undefined || strangerSafe.length === 0)
          r.refuse(
            at,
            "is only beside a stranger_safe list that names something",
          );
        else stated["stranger_may_be_refused"] = true;
      }
      on("adjudicate_differing_twins");
      one("share_deal_half", ["counterparty"]);
      if (!wrong)
        sharing = {
          ...(stated as HistorySharing),
          ...(witnesses !== undefined ? { witnesses } : {}),
          ...(ownWitnesses !== undefined && ownWitnesses.length > 0
            ? {
                own_witnesses: ownWitnesses.sort((a, b) => a - b),
                ownDetails,
              }
            : {}),
          ...(ownWitnessDomain !== undefined
            ? { own_witness_domain: ownWitnessDomain }
            : {}),
          ...(strangerSafe !== undefined
            ? { stranger_safe: strangerSafe }
            : {}),
        };
    }
  }

  let directory: string | undefined;
  if ("signer_directory" in o) {
    if (isNode) r.refuse("input.signer_directory", "is not for a node page");
    directory = r.string(o["signer_directory"], "input.signer_directory", 300);
    if (directory !== undefined && !directory.startsWith("https://"))
      r.refuse("input.signer_directory", "is not an https:// address");
  }

  let period: { from: Instant; to: Instant } | undefined;
  if ("period" in o) {
    const po = r.object(
      o["period"],
      "input.period",
      ["from", "to"],
      ["from", "to"],
    );
    const from = po ? r.date(po["from"], "input.period.from") : undefined;
    const to = po ? r.date(po["to"], "input.period.to") : undefined;
    if (from && to) period = { from, to };
  }

  // One witness is one witness however the page spells it (witnessKey), so two spellings that disagree about the mark
  // would give the page two answers for one name: refuse them rather than let the first one seen decide (#638).
  {
    const marks = new Map<string, boolean>();
    const seen = (raw: string, own: boolean, path: string) => {
      const key = witnessKey(raw);
      const before = marks.get(key);
      if (before !== undefined && before !== own)
        r.refuse(path, "names a witness the input marks both ways");
      marks.set(key, own);
    };
    rows.forEach((x, i) => {
      if (x.witness.state === "passed" && x.witness.by !== undefined)
        seen(x.witness.by, x.witness.own, `input.rows[${i}].witness`);
    });
    if (
      chain &&
      chain.witness.state === "passed" &&
      chain.witness.by !== undefined
    )
      seen(chain.witness.by, chain.witness.own, "input.chain.witness");
    sharing?.witnesses?.forEach((w, i) =>
      seen(
        w,
        sharing?.own_witnesses?.includes(i) === true,
        `input.sharing.witnesses[${i}]`,
      ),
    );
  }

  if (r.reasons.length > 0) return { ok: false, reasons: r.reasons };
  return drawRowsPage({
    input,
    words,
    surface,
    reader,
    isNode,
    node,
    name,
    site,
    siteDemo,
    disputes,
    shareHref,
    audienceKind,
    audienceFor,
    built,
    where,
    checkedBy,
    drawnWhere,
    outcome,
    refusedReason,
    picked,
    statedCoverage,
    producer,
    rows,
    chain,
    rowsShared,
    checks,
    periods,
    sharing,
    directory,
    period,
    options,
  });
}

/** What buildHistoryView read from a rows input, and what the owner deals page (section 13) draws from. */
interface RowsPageParts {
  /** The page is drawn from a signed History card, whose Technical details use the card's words. */
  readonly fromCard?: boolean;
  readonly input: unknown;
  /**
   * Where this page's rows come from, when not `input:/rows` (#843): the card's deals and the holder's own record of them. A
   * count over the rows is marked with these, so a reader can work it out again from the card.
   */
  readonly rowSources?: readonly string[];
  /** Who ran each check is the input's `checked.by` (a card input has no `checks` list to say it). */
  readonly ranByFromChecked?: boolean;
  /** The signed card's own text and file name, when the page is built from a card (#843): offered as the card page offers it. */
  readonly download?: { readonly text: string; readonly file: string };
  readonly words: Record<string, string>;
  readonly surface: "neutral" | "product";
  readonly reader: "owner" | "recipient";
  readonly isNode: boolean;
  readonly node: string | undefined;
  readonly name: string | undefined;
  readonly site: string | undefined;
  readonly siteDemo: boolean | undefined;
  readonly disputes: { open: number; decided: number } | undefined;
  readonly shareHref: string | undefined;
  /** The card leaves deals out (card pages only, #2597): no "all went as agreed" and the headline counts the card's deals. */
  readonly incomplete?: boolean;
  readonly audienceKind: "private" | "shared" | "anyone";
  readonly audienceFor: string | undefined;
  readonly built: Instant;
  readonly where: "page" | "builder";
  readonly checkedBy: string;
  readonly drawnWhere: "page" | "builder";
  readonly outcome: "answered" | "refused" | "unreadable";
  readonly refusedReason: string | undefined;
  readonly picked: boolean;
  readonly statedCoverage: "holder_selected" | undefined;
  readonly producer: string | undefined;
  readonly rows: ReadDeal[];
  readonly chain: ReadChain | undefined;
  readonly rowsShared: boolean;
  readonly checks: {
    id: string;
    status: CheckStatus;
    implied?: true;
    ranBy?: string;
    ranAt?: Instant;
  }[];
  readonly periods: {
    from: Instant;
    to: Instant;
    cells: { what: string; value: string | undefined; at: string }[];
  }[];
  readonly sharing: CheckedSharing | undefined;
  readonly directory: string | undefined;
  readonly period: { from: Instant; to: Instant } | undefined;
  readonly options: { readonly static?: boolean };
}

function drawRowsPage(
  p: RowsPageParts,
):
  | { readonly ok: true; readonly tree: HistoryElement }
  | { readonly ok: false; readonly reasons: readonly string[] } {
  const {
    input,
    words,
    surface,
    reader,
    isNode,
    node,
    name,
    site,
    siteDemo,
    disputes,
    shareHref,
    audienceKind,
    audienceFor,
    built,
    where,
    checkedBy,
    drawnWhere,
    outcome,
    refusedReason,
    picked,
    statedCoverage,
    producer,
    rows,
    chain,
    rowsShared,
    checks,
    periods,
    sharing,
    directory,
    period,
    options,
    rowSources,
    ranByFromChecked,
  } = p;
  // A mark on the rows names where they come from: the input's `rows`, or what a card-driven page draws them from (#843).
  const inputDerived = (
    how: string,
    ptrs: readonly string[],
    text: string,
  ): string =>
    markedDerived(
      how,
      ptrs.flatMap((ptr) =>
        ptr === "/rows" && rowSources !== undefined
          ? rowSources
          : [`input:${ptr}`],
      ),
      text,
    );

  const say = (
    key: string,
    values: Readonly<Record<string, string>> = {},
    /** A token word: the source whose value the key ends in. */
    ptr?: string,
    /** The state a picked phrase is chosen by: the source it is read from. */
    when?: string,
  ): string => {
    const text = words[key] ?? BASE[key];
    if (text === undefined)
      throw new Error(`history-view: no words for ${key}`);
    return markedWord(key, text, values, PLACEHOLDER, when, ptr);
  };
  /** A row's amount in the view's own words (#841): the amount, or the floor "{amount} or more" when the row says so. */
  const rowAmount = (x: ReadDeal): string | undefined => {
    const a = x.amount;
    if (a === undefined) return undefined;
    const ptr = `input:${x.at}/amount`;
    // One exact form (#844): "1,500 sat", and the floor of a band beside "or more" in the same unit.
    const text = markedDerived("amount", [ptr], amountText(a));
    if (!x.floor) return text;
    return say(
      "row.amount.floor",
      { amount: text },
      undefined,
      `input:${x.at}/amount_is_floor`,
    );
  };
  const plural = (
    key: string,
    n: number,
    values: Record<string, string> = {},
    nText: string = String(n),
  ): string =>
    say(`${key}.${n === 1 ? "one" : "other"}`, { n: nText, ...values });
  const short = (id: string): string => (id.length > 12 ? id.slice(0, 12) : id);
  const nameV = inputText("/holder/name", name ?? "");
  const rowsN = inputDerived("len", ["/rows"], String(rows.length));

  // One verdict for the page (design note §4).
  const failedCheck = checks.some(
    (c) => c.status === "fail" && !SLOT_CHECKS.has(c.id),
  );
  const failed = failedCheck;
  // The owner's own page draws the v5 layout (#681) when the builder says what happened in each deal: a row that
  // names its result or is a sample. A page whose rows say neither draws the plain list, as before.
  const ownerNamed =
    reader === "owner" &&
    !isNode &&
    !picked &&
    outcome === "answered" &&
    (p.incomplete === true ||
      rows.some((x) => x.sample || x.result !== undefined));
  // The layout stays off for a failed page (#793: only who ran each passed check follows `ownerNamed`, never the layout).
  const dealsMode = ownerNamed && !failed;
  // A time said inside a sentence: on the owner's layout the scripted page rewrites it into the reader's zone, named
  // (D1), as it does the `<time>` elements; the static page keeps UTC.
  // An owner's store with no deals yet keeps the plain layout, and says its times in the same zone as a page with a
  // deal (#2838).
  const ownEmpty =
    reader === "owner" &&
    !isNode &&
    !picked &&
    outcome === "answered" &&
    rows.length === 0;
  const minuteV = (t: Instant): string =>
    (dealsMode || ownEmpty) && t.at !== undefined
      ? markedDerived("minute", [t.at], minuteOf(t), stripMarks(minuteOf(t)))
      : minuteOf(t);
  const allPass =
    (rows.length > 0 || chain !== undefined) &&
    checks
      .filter((c) => !SLOT_CHECKS.has(c.id) && c.status !== "not_run")
      .every((c) => c.status === "pass") &&
    (!isNode ||
      checks.some(
        (c) => c.id === "checkpoint_signatures" && c.status === "pass",
      ));
  // The headline says a check holds only when its row reads "passed" (#619, #556 V6 and V12), and a row reads
  // "passed" only for a check this page ran in the reader's browser: a check the builder ran is "reported, not
  // checked here", and the headline then drops the claim.
  const ranHere = drawnWhere === "page";
  const claimsPass = allPass && ranHere;

  const statusOf = (id: string): CheckStatus | undefined =>
    checks.find((c) => c.id === id)?.status;
  const dealRecorded = statusOf("deal_report") === "pass";
  // When the deal_report check did not run, the checks list says so once for
  // the card (Sherlock2, F10); when it failed, the page draws no rows at all.
  const witnessFailed = statusOf("witness") === "fail";
  const secondFailed = statusOf("second_signature") === "fail";
  // The seal's first lines say how the records are locked; only checks that
  // passed may say it.
  // Only checks this page ran say it (#619): the builder's pass is reported, so its page says the records were not
  // checked here.
  const lockChecks = isNode
    ? ["checkpoint_signatures", "checkpoint_chain", "consistency"]
    : ["deal_report"];
  const lockChecked =
    ranHere && lockChecks.every((id) => statusOf(id) === "pass");

  // The witness's name, once per page (#607, #619): the first mention in reading order (the rows, then the settings
  // list) keeps the name the node gave; each later mention is "the witness". Two different witnesses are each said in
  // full, since "the witness" would not say which. `RECEIPT_CORE.nameWitnesses` does this over a DOM; this view builds a
  // string, so it applies the same rule as it builds, and marks each mention the way that function does (the page
  // checks read the marks). The name is a string the node supplies, so the page never calls a witness Action State's
  // own from it: only a key mark on that very slot or settings entry (`own`, `own_witnesses`, #638), which the reader's
  // directory sets, adds the domain, as the receipt's `own` mark does (Sherlock2, #619).
  const witnessNames = new Set<string>(
    [
      ...rows.flatMap((x) =>
        x.witness.state === "passed" && x.witness.by !== undefined
          ? [x.witness.by]
          : [],
      ),
      ...(chain?.witness.state === "passed" && chain.witness.by !== undefined
        ? [chain.witness.by]
        : []),
      ...(sharing?.witnesses ?? []),
    ].map(witnessKey),
  );
  // What each own mention says of the directory beyond the phrase, so shortening never drops it (#2555).
  const directoryWords = new WeakMap<HistoryElement, string>();
  const WITNESS_MARK = "\u0000";
  const witnessMention = (
    raw: string,
    own: boolean,
    ptr?: string,
    domain?: string,
    domainPtr?: string,
    directoryName?: string,
    namePtr?: string,
  ): HistoryElement => {
    const key = witnessKey(raw);
    const mention = el(
      "span",
      {
        "data-witness-mention": "",
        "data-witness-name": key,
        "data-witness-own": own ? "true" : "false",
        "data-witness-done": "full",
      },
      own
        ? // The key says it is ours, so the page says so in its own words, whatever name the node gave (#638).
          // Told apart by the domain, else by the name the reader's directory gives it, never the node's (#2555).
          say("witness.own") +
            (domain !== undefined
              ? say("witness.domain", {
                  domain:
                    domainPtr === undefined
                      ? domain
                      : inputText(domainPtr, domain),
                })
              : directoryName !== undefined
                ? say("witness.directory", {
                    name:
                      namePtr === undefined
                        ? directoryName
                        : inputText(namePtr, directoryName),
                  })
                : "")
        : // No key marks it, so the name is the node's own words: quoted, unless the whole string is a URL or a
          // bare hostname, which read as the node's string without help (#659, Sherlock2).
          !isUrlOrHost(raw)
          ? say("witness.quoted", {
              name: ptr === undefined ? raw : inputText(ptr, raw),
            })
          : ptr === undefined
            ? raw
            : inputText(ptr, raw),
    );
    const word =
      domain !== undefined
        ? `domain:${domain}`
        : directoryName !== undefined
          ? `name:${directoryName}`
          : undefined;
    if (own && word !== undefined) directoryWords.set(mention, word);
    return mention;
  };
  // A pack line with each WITNESS_MARK replaced, in order, by a mention.
  const withMentions = (
    text: string,
    mentions: readonly HistoryElement[],
  ): (string | HistoryElement)[] => {
    // The line is a marked word: the stand-ins are replaced inside its nodes, so the marks stay whole.
    let used = 0;
    const put = (c: string | HistoryElement): (string | HistoryElement)[] => {
      if (typeof c !== "string")
        return [{ ...c, children: c.children.flatMap(put) }];
      const parts = c.split(WITNESS_MARK);
      return parts.flatMap((part, i) =>
        i < parts.length - 1 ? [part, mentions[used++]!] : [part],
      );
    };
    const out = expandMarked(text).flatMap(put);
    // A pack line that drops its placeholder would lose the name: fail loudly, as `say` does.
    if (used !== mentions.length)
      throw new Error("history-view: a witness line lost its placeholder");
    return out;
  };

  // A time the scripted page rewrites into the reader's own zone, named (D1, #556); the static page says it in UTC.
  const timeEl = (t: Instant): HistoryElement =>
    el(
      "time",
      { datetime: new Date(t.ms).toISOString(), "data-time": "minute" },
      minuteOf(t),
    );

  // Header. A card titled with its holder's name (header.title.person) names
  // the holder in its callout too, from the same field (Sherlock2, F10).
  const personTitle =
    !isNode && reader !== "owner" && audienceKind !== "shared";
  let title: string;
  // A node page leads with its short key, the one identifier it can stand behind. A name its caller passes (#1382)
  // follows as the node's own words: quoted, unless it is a URL or a bare hostname, as a witness name is (#659).
  if (isNode) {
    const key = inputDerived("short12", ["/holder/node"], short(node ?? ""));
    title =
      name !== undefined && namesSomeone(name)
        ? say("header.title.node.named", {
            node: key,
            name: isUrlOrHost(name)
              ? nameV
              : say("witness.quoted", { name: nameV }),
          })
        : say("header.title.node", { node: key });
  } else if (reader === "owner")
    title =
      dealsMode && name !== undefined
        ? say("header.title.person", { name: nameV })
        : say("header.title.owner");
  else
    title =
      audienceKind === "shared"
        ? say("header.title.shared", { name: nameV })
        : say("header.title.person", { name: nameV });
  // A page for anyone who asks wears the copy tag (#556 header), and keeps what the node gives as its subtitle.
  const badge =
    audienceKind === "private"
      ? say("card.tag.private")
      : audienceKind === "shared"
        ? say("badge.shared", {
            who: inputText("/audience/for", audienceFor ?? ""),
          })
        : say("card.tag.anyone");
  const badgeLine = el(
    "p",
    { class: "cvh-badge", "data-audience": audienceKind },
    badge,
  );
  // The as-of bar (#556 H2): the copy's own time, then the line that says a newer copy may show more.
  const asOfBar = el(
    "p",
    { class: "cvh-asof", "data-history": "as-of" },
    // Only the owner's own copy says "Your copy"; a copy made for someone else or for anyone who asks says "This copy" (#745; Sherlock2
    // 2026-12-01, reversing #619 item 2): the header tag already says who the copy is for.
    // On the owner's deals page the tag already says whose copy it is: the header reads "Your private copy · <time>" (the v3
    // target; Sherlock2's 8a nit), with no "Your copy as of" before the time.
    ...(dealsMode
      ? []
      : [
          say(
            audienceKind === "private" ? "card.asof.owner" : "card.asof.shared",
          ),
          " ",
        ]),
    dealsMode ? timeEl(built) : minuteV(built),
    // The owner's deals page says "A newer copy may show more." once, in its footer (the v3 target), not in the header line.
    ...(dealsMode ? [] : [" · ", say("card.asof.newer")]),
  );
  // The owner's deals page is one line: the title on the left, the tag and the as-of line on the right (#713 step 8).
  const header = el(
    "header",
    {
      class: "cvh-header",
      "data-history": "header",
    },
    el("h1", { class: "cvh-title" }, title),
    period
      ? el(
          "p",
          { class: "cvh-scope" },
          say("scope.period", {
            from: dateOf(period.from),
            to: dateOf(period.to),
          }),
        )
      : null,
    dealsMode
      ? el("div", { class: "cvh-header-side" }, badgeLine, asOfBar)
      : badgeLine,
    p.download
      ? el(
          "a",
          {
            class: "cvh-button",
            href: `data:application/json;charset=utf-8,${encodeURIComponent(p.download.text)}`,
            download: p.download.file,
            "data-history": "download",
          },
          say("card.download.private"),
        )
      : null,
  );

  // Hero.
  const heroLines: string[] = [];
  let drawRows = false;
  if (outcome === "refused") {
    // The node's own token (`no_checkpoint`) is a record, not a headline: it is said in the trust section (V5).
    heroLines.push(say("hero.refused"));
  } else if (outcome === "unreadable") heroLines.push(say("hero.unreadable"));
  else if (failed) heroLines.push(say("hero.failed"));
  else if (rows.length === 0) {
    if (!isNode) heroLines.push(say("hero.none.deals"));
    else {
      // A node shows no exchange to anyone who asks, so an empty list there is not "no deals yet" (Sherlock2, #657).
      const stem = rowsShared ? "hero.none.yet" : "hero.none.shown";
      heroLines.push(
        chain
          ? plural(
              `${stem}.chain`,
              chain.entries,
              {},
              inputText("/chain/entries", String(chain.entries)),
            )
          : say(stem),
      );
    }
  } else {
    drawRows = true;
    if (isNode) {
      // The page's first line: this run's count, their outcomes and when the log was last sealed (#556 V1, #657).
      const counts = new Map<string, number>();
      for (const x of rows) {
        const w = x.outcome.toLowerCase();
        counts.set(w, (counts.get(w) ?? 0) + 1);
      }
      heroLines.push(
        plural(
          "hero.node.deals",
          rows.length,
          {
            outcomes: inputDerived(
              "outcomes",
              ["/rows"],
              [...counts].map(([w, n]) => `${n} ${w}`).join(", "),
            ),
            sealed: chain
              ? say("hero.node.sealed", { at: minuteOf(chain.sealed) })
              : "",
          },
          rowsN,
        ),
      );
    } else
      heroLines.push(
        picked
          ? plural("hero.deals.picked", rows.length, { name: nameV }, rowsN)
          : plural("hero.deals", rows.length, {}, rowsN),
      );
  }
  const hero = el(
    "section",
    { class: "cvh-hero", "data-history": "hero" },
    // The seal's mood is this page's own result (#556): a history that did not verify frowns; any other has no mood,
    // and a page with no mood draws no seal, as the receipt does (Sherlock2, #677).
    failed ? sealSvg("not_as_agreed") : null,
    el(
      "div",
      { class: "cvh-hero-text" },
      ...heroLines.map((line, i) =>
        el(
          "p",
          i === 0
            ? {
                class: "cvh-hero-line",
                "data-headline": "",
                // The first line claims no check: it counts what the node gave and says when the log was last sealed.
                "data-claims": "",
              }
            : { class: "cvh-hero-note" },
          line,
        ),
      ),
    ),
  );

  // Rows.
  // The owner's own page speaks of "your records"; a node's page and a copy made to send do not (Sherlock2, #657).
  const ownerVoice = reader === "owner" && !isNode;
  const slotThrough = (s: Slot, which: "k" | "n"): string =>
    s.src === undefined || s.through === undefined
      ? String(s.through?.[which])
      : inputText(
          `${s.src.slice("input:".length)}/through/${which}`,
          String(s.through[which]),
        );
  const slotLine = (
    s: Slot,
    second: boolean,
    signed = false,
  ): (string | HistoryElement)[] => {
    if (signed) {
      if (s.state === "passed")
        return [say(ownerVoice ? "slot.signed.owner" : "slot.signed.other")];
      if (s.state === "failed") return [say("slot.failed")];
      if (s.state === "none")
        return [
          say(ownerVoice ? "slot.signed.none.owner" : "slot.signed.none.other"),
        ];
      return [say("slot.unchecked")];
    }
    if (s.state === "passed") {
      const at = s.at ? minuteOf(s.at) : "";
      const line: (string | HistoryElement)[] = second
        ? [
            say("slot.second.by", {
              by:
                s.src === undefined
                  ? (s.by ?? "")
                  : inputText(`${s.src.slice("input:".length)}/by`, s.by ?? ""),
              at,
            }),
          ]
        : s.by !== undefined
          ? withMentions(say("slot.timestamped.by", { at, by: WITNESS_MARK }), [
              witnessMention(
                s.by,
                s.own,
                s.src === undefined
                  ? undefined
                  : `${s.src.slice("input:".length)}/by`,
                s.ownDomain,
                s.src === undefined
                  ? undefined
                  : `${s.src.slice("input:".length)}/own_witness_domain`,
                s.ownName,
                s.src === undefined
                  ? undefined
                  : `${s.src.slice("input:".length)}/own_witness_name`,
              ),
            ])
          : [say("slot.timestamped.at", { at })];
      if (s.through && s.through.k < s.through.n)
        line.push(
          "\u00a0· ",
          say("slot.part", {
            k: slotThrough(s, "k"),
            n: slotThrough(s, "n"),
          }),
        );
      return line;
    }
    if (s.state === "failed") return [say("slot.failed")];
    if (s.state === "none")
      return [say(second ? "slot.second.none" : "slot.timestamped.none")];
    return [say("slot.unchecked")];
  };
  const stamp = (
    nameKey: string,
    filled: boolean,
    state: string,
    line: string | readonly (string | HistoryElement)[] | null,
  ): HistoryElement =>
    roundStamp(
      say(nameKey),
      state,
      filled
        ? "filled"
        : state === "partial"
          ? "partial"
          : state === "failed"
            ? "failed"
            : "open",
      line === null ? [] : typeof line === "string" ? [line] : line,
    );
  // A slot that passed but covers only some of the deal's steps is a ring, not a
  // filled disc (#481); its line already says "through step k of n".
  const slotShape = (s: Slot): string =>
    s.state === "passed" && s.through && s.through.k < s.through.n
      ? "partial"
      : s.state;
  // "Both sides signed" fills only when its own check passed too, so a row's stamp, the page badge and the trust row
  // read one state: a passed slot beside a failed check is failed, and beside a check that did not pass or did not run
  // it is "Not checked here" (#657, Codex round 1).
  const signedOf = (row: ReadDeal): Slot =>
    row.signed.state === "passed" && statusOf("both_sides_signed") !== "pass"
      ? statusOf("both_sides_signed") === "fail"
        ? { ...row.signed, state: "failed" }
        : { ...row.signed, state: "not_checked" }
      : row.signed;
  // Its disc says where the pass came from, as the badge and trust row do: filled only when this page ran the check, a
  // ring "reported" when the builder did, and a ring too when the slot covers only some of the deal's steps.
  const signedStamp = (row: ReadDeal): HistoryElement => {
    const sg = signedOf(row);
    const part = sg.through !== undefined && sg.through.k < sg.through.n;
    const shape =
      sg.state === "passed"
        ? part
          ? "partial"
          : drawnWhere === "page"
            ? "filled"
            : "reported"
        : sg.state === "failed"
          ? "failed"
          : "open";
    return roundStamp(
      say("stamp.signed"),
      // The source follows who ran the check; the coverage only shapes the disc and its line.
      sg.state === "passed" && drawnWhere !== "page" ? "reported" : sg.state,
      shape,
      [
        ...slotLine(sg, false, true),
        ...(sg.state === "passed" && sg.through !== undefined && part
          ? [
              "\u00a0· ",
              say("slot.part", {
                k: slotThrough(sg, "k"),
                n: slotThrough(sg, "n"),
              }),
            ]
          : []),
      ],
      sg.state === "passed" && drawnWhere !== "page"
        ? say("card.stamp.reported")
        : undefined,
    );
  };
  const slotStamps = (row: ReadDeal): HistoryElement[] => [
    signedStamp(row),
    stamp(
      "stamp.witnessed",
      slotShape(row.witness) === "passed",
      slotShape(row.witness),
      slotLine(row.witness, false),
    ),
    stamp(
      "stamp.countersigned",
      slotShape(row.second) === "passed",
      slotShape(row.second),
      slotLine(row.second, true),
    ),
  ];
  let rowList: HistoryElement | null = null;
  if (drawRows) {
    const items = rows.map((x) => {
      const detail = [
        ...(x.role !== undefined
          ? [say(x.role === "bought" ? "card.row.bought" : "card.row.sold")]
          : []),
        x.outcomeWord ?? inputText(`${x.at}/outcome`, x.outcome),
        ...(x.amount !== undefined
          ? [rowAmount(x)!]
          : [say("row.amount.none")]),
        say("row.opened", { at: minuteOf(x.opened) }),
        say("row.last", { at: minuteOf(x.last) }),
      ].join(" · ");
      return el(
        "li",
        { class: "cvh-row", "data-history": "row", "data-row": "" },
        el(
          "p",
          { class: "cvh-row-title" },
          x.askedWord ?? inputText(`${x.at}/asked`, x.asked),
          ...(x.counterparty !== undefined
            ? [" · ", inputText(`${x.at}/counterparty`, x.counterparty)]
            : []),
        ),
        el("p", { class: "cvh-row-detail" }, detail),
        x.receipt !== undefined
          ? el(
              "p",
              { class: "cvh-row-detail" },
              el(
                "a",
                {
                  class: "cvh-link",
                  href: x.receipt,
                  "data-history": "receipt",
                },
                say("card.row.receipt"),
              ),
            )
          : null,
        el(
          "ul",
          { class: "cvh-stamps" },
          // RECORDED means checkpointed (Steven, #384): the deal report check
          // says each deal was read with its own report, not that a checkpoint
          // covers it, so it fills no RECORDED stamp here.
          ...slotStamps(x),
        ),
      );
    });
    rowList = el(
      "section",
      { class: "cvh-rows-block" },
      el("h2", null, say("rows.heading.deals")),
      el("ol", { class: "cvh-rows", "data-history": "rows" }, ...items),
    );
  }

  const periodBlock =
    outcome === "answered" && !failed && periods.length > 0
      ? el(
          "section",
          { class: "cvh-periods", "data-history": "periods" },
          el("h2", null, say("periods.heading")),
          el(
            "ul",
            null,
            ...periods.map((p) =>
              el(
                "li",
                null,
                el(
                  "p",
                  null,
                  say("periods.row", {
                    from: dateOf(p.from),
                    to: dateOf(p.to),
                  }),
                ),
                el(
                  "ul",
                  null,
                  ...p.cells.map((c) =>
                    el(
                      "li",
                      null,
                      c.value === undefined
                        ? say("periods.cell.withheld", {
                            what: inputText(`${c.at}/what`, c.what),
                          })
                        : say("periods.cell", {
                            what: inputText(`${c.at}/what`, c.what),
                            value: inputText(`${c.at}/value`, c.value),
                          }),
                    ),
                  ),
                ),
              ),
            ),
          ),
        )
      : null;

  const callout =
    outcome === "answered" && !failed
      ? el(
          "aside",
          { class: "cvh-callout", "data-history": "does-not-show" },
          el("h2", null, dealing("layer.caveats")),
          el(
            "p",
            null,
            isNode
              ? say(rowsShared ? "callout.node.rows" : "callout.node.summary")
              : picked
                ? say("callout.deals.picked", { name: nameV })
                : personTitle
                  ? say("callout.deals.named", { name: nameV })
                  : say("callout.deals"),
          ),
        )
      : null;

  let shares: HistoryElement | null = null;
  if (sharing) {
    const stranger = sharing.stranger_safe;
    const refusable = sharing.stranger_may_be_refused === true;
    // The summary line is drawn only when the node answers checkpoints to a stranger (#1391). A node that states no
    // stranger list keeps it (Sherlock2); a list its rules may refuse names the summary among its items instead.
    const summary =
      stranger === undefined ||
      (!refusable && stranger.includes("checkpoints"));
    const lines: (string | readonly (string | HistoryElement)[])[] = summary
      ? [say("shares.summary")]
      : [];
    // Stated only by a Goose node's policy; a node that does not state them
    // gets no line. They sit right after the first line, which they extend.
    // A token the pack names is drawn by its plain name, any other as it is.
    if (sharing.share_deal_half === "counterparty")
      lines.push(say("shares.dealhalf.counterparty"));
    if (stranger !== undefined) {
      // The summary line already says "checkpoints".
      const listed = stranger
        .map((t, i) => ({ t, i }))
        .filter(({ t }) => !(summary && t === "checkpoints"));
      lines.push(
        listed.length > 0
          ? say(refusable ? "shares.stranger.refusable" : "shares.stranger", {
              items: markedList(
                listed.map(({ t, i }) =>
                  (words[`shares.stranger.token.${t}`] ??
                    BASE[`shares.stranger.token.${t}`]) !== undefined
                    ? say(
                        `shares.stranger.token.${t}`,
                        {},
                        `input:/sharing/stranger_safe/${i}`,
                      )
                    : inputText(`/sharing/stranger_safe/${i}`, t),
                ),
                ", ",
              ),
            })
          : say(summary ? "shares.stranger.none" : "shares.stranger.nothing"),
      );
    }
    const unstated: string[] = [];
    if (sharing.standard_history === undefined) unstated.push("standard");
    else
      lines.push(
        say(
          sharing.standard_history === "signed_requesters"
            ? "shares.standard.signed"
            : sharing.standard_history
              ? "shares.standard.on"
              : "shares.standard.off",
        ),
      );
    if (sharing.history_segments === "counterparties")
      lines.push(say("shares.segments.counterparties"));
    else if (sharing.history_segments === "peers")
      lines.push(say("shares.segments.peers"));
    else if (sharing.history_segments === "off")
      lines.push(
        sharing.record_at_completion === "counterparty"
          ? `${say("shares.segments.off")} ${say("shares.segments.off.sealed")}`
          : say("shares.segments.off"),
      );
    else unstated.push("segments");
    if (sharing.exchange_corroboration === undefined)
      unstated.push("corroboration");
    else if (sharing.exchange_corroboration)
      lines.push(
        say(
          sharing.exchange_corroboration === "signed_requesters"
            ? "shares.corroboration.signed"
            : "shares.corroboration.on",
        ),
      );
    if (sharing.record_at_completion === undefined) unstated.push("completion");
    else
      lines.push(
        say(
          sharing.record_at_completion === "counterparty"
            ? "shares.completion.on"
            : "shares.completion.off",
        ),
      );
    if (sharing.adjudications === undefined) unstated.push("adjudications");
    else
      lines.push(
        say(
          sharing.adjudications === "deliver_to_subjects"
            ? "shares.adjudications.on"
            : sharing.adjudications === "when_asked"
              ? "shares.adjudications.when_asked"
              : "shares.adjudications.off",
        ),
      );
    if (sharing.adjudicate_differing_twins === undefined)
      unstated.push("twins");
    else if (sharing.adjudicate_differing_twins)
      lines.push(say("shares.twins.on"));
    if (sharing.witnesses === undefined) unstated.push("witnesses");
    else
      lines.push(
        sharing.witnesses.length > 0
          ? withMentions(
              say("shares.witnesses", {
                witnesses: markedList(
                  sharing.witnesses.map(() => WITNESS_MARK),
                  ", ",
                ),
              }),
              sharing.witnesses.map((w, i) => {
                const detail = sharing.ownDetails?.get(i);
                return witnessMention(
                  w,
                  sharing.own_witnesses?.includes(i) === true,
                  `/sharing/witnesses/${i}`,
                  detail?.domain ?? sharing.own_witness_domain,
                  detail?.domain !== undefined
                    ? `${detail.pointer}/own_witness_domain`
                    : "/sharing/own_witness_domain",
                  detail?.name,
                  detail && `${detail.pointer}/own_witness_name`,
                );
              }),
            )
          : say("shares.witnesses.none"),
      );
    // A row's time-stamp can outlast the setting that made it (#3634: said only where a row has one).
    if (
      sharing.witnesses !== undefined &&
      sharing.witnesses.length === 0 &&
      drawRows &&
      rows.some((row) => row.witness.state === "passed")
    )
      lines.push(say("shares.witnesses.none.earlier"));
    // The signed-request rule is the mesh plugin's, carried by its policy; a
    // policy that states no segments setting does not vouch for it. A stated
    // stranger_safe allowlist already says what a stranger gets, so the rule
    // is not also listed as unstated beside it (#266).
    if (sharing.history_segments !== undefined) lines.push(say("shares.never"));
    else if (sharing.stranger_safe === undefined) unstated.push("never");
    // One closing sentence names every setting the node does not state.
    if (unstated.length > 0)
      lines.push(
        unstated.length === 1
          ? say("shares.unstated.one", {
              item: say(`shares.unstated.${unstated[0]}`),
            })
          : say("shares.unstated", {
              items: markedList(
                unstated.map((k) => say(`shares.unstated.${k}`)),
                "; ",
              ),
            }),
      );
    shares = el(
      "section",
      { class: "cvh-shares", "data-history": "shares" },
      el("h2", null, say("shares.heading")),
      el(
        "ul",
        null,
        ...lines.map((l) =>
          el("li", null, ...(typeof l === "string" ? [l] : l)),
        ),
      ),
      el(
        "p",
        { class: "cvh-note" },
        say("shares.as_of", { at: minuteV(built) }),
      ),
    );
  }

  // The checks, once (#556 V6, V12): badges and trust rows are read from this one list. A check the builder ran is
  // "reported, not checked here"; "passed" is only for a check this page ran in the reader's browser, and says so.
  // A check the builder ran reads "passed" only when the input names the check, who ran it and when (#692, Sherlock2:
  // the page shows the verifier's answer and says so); a pass with no such names stays "reported".
  // On every owner page that draws the builder's per-deal results, a failed one included (#793, Steven's #790 ruling):
  // a failed check does not change who ran the checks that passed, so each named pass keeps its program and time.
  const namedRun = (id: string | undefined): boolean =>
    ownerNamed &&
    id !== undefined &&
    checks.find((c) => c.id === id)?.ranBy !== undefined;
  const CHECK_OF_BADGE_EARLY: Readonly<Record<string, string>> = {
    signed: "both_sides_signed",
    witnessed: "witness",
    countersigned: "second_signature",
  };
  const stateWord = (st: CheckStatus, id?: string): string =>
    st === "fail"
      ? "failed"
      : st === "not_run"
        ? "not-checked"
        : drawnWhere === "page" || namedRun(id)
          ? "passed"
          : "reported";
  const ranBy =
    drawnWhere === "page" ? "page" : checkedBy === "" ? "builder" : checkedBy;
  const shown = drawRows ? rows : [];
  // The owner page's totals (the Backed-by badges, the tiles' k of n and the Checks counts) cover the deals this run made;
  // a sample deal is "not counted" and keeps its record (#871, Sherlock2 2026-12-02). `shown` stays every row for the
  // records list and for a failed stamp, which no sample is allowed to hide.
  const sampleOut = dealsMode && drawRows;
  const counted = sampleOut ? shown.filter((x) => !x.sample) : shown;
  const nRows = counted.length;
  // A page of sample deals only has no deals to total: no "0 of 0" is drawn, the sample line carries the page.
  const noTotals = sampleOut && nRows === 0;
  const countOf = (pick: (x: ReadDeal) => string): number =>
    counted.filter((x) => pick(x) === "passed").length;
  const signedBoth = countOf((x) => signedOf(x).state);
  // Rows whose own slot says they carry the signed agreement, whether or not a check confirmed it.
  const signedCarried = countOf((x) => x.signed.state);
  const stamped = countOf((x) => x.witness.state);
  const countersigned = countOf((x) => x.second.state);
  // Each badge reads the row slots and its own check from the one list, so the three row stamps, the page badge and
  // the trust row cannot disagree (V6): a slot that passed fills the badge only when the page's check for it passed.
  const badgeState = (
    check: string,
    count: number,
    slotOf: (x: ReadDeal) => Slot,
    // A check that covers only some deals (a book partly countersigned, evidencebook-skills#641) reads passed for the
    // deals that carry it, the line beside it saying how many ("1 of 2 rows carry it").
    partial = false,
  ): string =>
    statusOf(check) === "fail" ||
    shown.some((x) => slotOf(x).state === "failed")
      ? "failed"
      : nRows > 0 &&
          (count === nRows || (partial && count > 0)) &&
          statusOf(check) === "pass"
        ? stateWord("pass", check)
        : "not-checked";
  const badgeStates: Record<"signed" | "witnessed" | "countersigned", string> =
    {
      signed: badgeState("both_sides_signed", signedBoth, signedOf),
      witnessed: badgeState("witness", stamped, (x) => x.witness),
      countersigned: badgeState(
        "second_signature",
        countersigned,
        (x) => x.second,
        true,
      ),
    };
  // "None" is a fact, not a check (#790): when every deal's countersignature slot says none and nothing failed, the
  // countersigned row says so, is drawn without a mark and is left out of every count and the denominator.
  const countersignNone =
    dealsMode &&
    drawRows &&
    nRows > 0 &&
    counted.every((x) => x.second.state === "none") &&
    // A failed countersignature on a sample row still fails the stamp; "none" never hides it.
    !shown.some((x) => x.second.state === "failed") &&
    statusOf("second_signature") !== "fail";
  const nShown = sampleOut
    ? inputDerived("count:real:all", ["/rows"], String(nRows))
    : inputDerived(drawRows ? "len" : "none", ["/rows"], String(nRows));
  // The same marks over the real rows alone when samples are left out of the totals.
  const scope = sampleOut ? "real:" : "";
  const kSigned = {
    k: inputDerived(
      `slotpass:${scope}both_sides_signed`,
      ["/rows", "/checks"],
      String(signedBoth),
    ),
    n: nShown,
  };
  const kStamped = {
    k: inputDerived(`slotpass:${scope}witness`, ["/rows"], String(stamped)),
    n: nShown,
  };
  const kCounter = {
    k: inputDerived(
      `slotpass:${scope}second_signature`,
      ["/rows"],
      String(countersigned),
    ),
    n: nShown,
  };
  type TrustText = string | readonly (string | HistoryElement)[];
  // A trust row leads with its state. "Not checked here" is said once, in the note under the pills, so such a row
  // leads with its mark alone (#601).
  const rowLead = (st: string): string =>
    st === "not-checked"
      ? `${say("trust.lead.not-checked")} `
      : `${say(`trust.state.${st}`)}: `;
  const trustRows: {
    id: string;
    state: string;
    by: string;
    text: TrustText;
    status?: CheckStatus;
    /** What the check says in one line when its owner-page row or Backed-by tile is opened (#825, #918): one line, said once. */
    line?: string;
  }[] = [
    ...(drawRows && !noTotals
      ? (
          [
            [
              "signed",
              // Only when no row carries a signed agreement and no check ran does the line say the copy holds none (#753).
              // "Carry it" counts the rows whose own slot says they carry the agreement, whatever the check found: the check
              // sets the badge's state, not how many rows carry one (Codex, plan review and round 1).
              signedCarried > 0 || statusOf("both_sides_signed") !== undefined
                ? say("trust.badge.signed.rows", {
                    k: inputDerived(
                      `slotcarried:${scope}both_sides_signed`,
                      ["/rows"],
                      String(signedCarried),
                    ),
                    n: nShown,
                  })
                : say("trust.badge.signed"),
            ],
            ["witnessed", say("trust.badge.witnessed", kStamped)],
            ["countersigned", say("trust.badge.countersigned", kCounter)],
          ] as const
        ).map(([id, text]) => ({
          id,
          state: badgeStates[id],
          by:
            id === "signed" && statusOf("both_sides_signed") === undefined
              ? "none"
              : (checks.find((c) => c.id === CHECK_OF_BADGE_EARLY[id])?.ranBy ??
                ranBy),
          // The state is shown beside the explanation, as it is on the badge (one list, V6).
          text: `${rowLead(badgeStates[id])}${text}`,
          // "None" is a fact: its opened line is the row's own words, "No countersignature" (u332).
          line:
            id === "countersigned" && countersignNone
              ? say("deals.trust.sub.none")
              : // A failed stamp says so on its opened line, as its row did before it opened.
                badgeStates[id] === "failed"
                ? `${rowLead("failed")}${text}`
                : text,
        }))
      : []),
    ...checks.map((c) => ({
      id: c.id,
      status: c.status,
      state: stateWord(c.status, c.id),
      by: c.ranBy ?? ranBy,
      text:
        stateWord(c.status, c.id) === "not-checked"
          ? `${rowLead("not-checked")}${say(`check.${c.id}`)}`
          : say("check.line", {
              status: say(`trust.state.${stateWord(c.status, c.id)}`),
              name: say(`check.${c.id}`),
            }),
      // A check not run here says what "not checked here" means (u331); one that passed says what it covers; any other
      // state keeps the row's own words, so an opened row never claims what its mark does not.
      line:
        stateWord(c.status, c.id) === "not-checked"
          ? say("unchecked.note")
          : stateWord(c.status, c.id) === "passed"
            ? say(`check.${c.id}`)
            : say("check.line", {
                status: say(`trust.state.${stateWord(c.status, c.id)}`),
                name: say(`check.${c.id}`),
              }),
    })),
  ];
  // The checkpoint chain: one row here, never rows above (#657). Its state is the checks that say what the chain's
  // signatures, links and growth prove: a failed one fails it, all of them passing fills it, anything else leaves it
  // unchecked. "By the witness" only when the witness slot passed, and a witness is Action State's only by the key mark.
  if (chain) {
    const links = ["checkpoint_signatures", "checkpoint_chain", "consistency"];
    const chainState = links.some((id) => statusOf(id) === "fail")
      ? "failed"
      : links.every((id) => statusOf(id) === "pass")
        ? links.every((id) => namedRun(id))
          ? stateWord("pass", links[0])
          : stateWord("pass")
        : "not-checked";
    const w = chain.witness;
    // A failed witness time stamp is the chain row's own failure, never hidden behind the signature checks passing.
    const rowState = w.state === "failed" ? "failed" : chainState;
    const line: (string | HistoryElement)[] = [
      rowLead(rowState),
      plural(
        "chain.line",
        chain.entries,
        { at: minuteOf(chain.sealed) },
        inputText("/chain/entries", String(chain.entries)),
      ),
      ...(w.state === "passed" && w.by !== undefined
        ? withMentions(say("chain.by", { by: WITNESS_MARK }), [
            witnessMention(
              w.by,
              w.own,
              "/chain/witness/by",
              w.ownDomain,
              "/chain/witness/own_witness_domain",
              w.ownName,
              "/chain/witness/own_witness_name",
            ),
          ])
        : []),
      ...(w.state === "failed" ? [say("chain.witness.failed")] : []),
      // What one entry is, so the count is never read as deals (#506).
      say("chain.entry.meaning"),
    ];
    trustRows.push({ id: "chain", state: rowState, by: ranBy, text: line });
  }

  // The page's trust glyph (#1285), from the same rows the Checks card draws: a failed row, or a failed witness, is
  // conflicting; no failed row and a witness receipt that passed (the chain's, or every row's) is sealed; anything else,
  // incomplete. The page's other rows (a signature this copy does not carry) do not hold a witnessed page back.
  const trustGlyph: TrustGlyphState = trustRows.some(
    (r) => r.state === "failed",
  )
    ? "conflicting"
    : (
          chain !== undefined
            ? // The chain's witness counts only where this page ran the chain's checks (the row reads passed).
              chain.witness.state === "passed" &&
              trustRows.find((r) => r.id === "chain")?.state === "passed"
            : // A witness answer this page did not check is a verifier's report, never green (#1299).
              ranHere &&
              rows.length > 0 &&
              // A row's witness covers all its steps: a partial one (k of n) leaves the page incomplete.
              rows.every(
                (x) =>
                  x.witness.state === "passed" &&
                  (x.witness.through === undefined ||
                    x.witness.through.k === x.witness.through.n),
              )
        )
      ? "sealed"
      : "incomplete";
  // The one trust statement (#1299), in AAC's words: said whenever the page is not sealed.
  // A page with a chain says it too (#1552, Sherlock2): "only part" when a row's witness passed here and the chain's
  // witness was checked and found none; a chain witness this page did not check keeps the "did not check" statement.
  const witnessedInPart =
    ranHere &&
    rows.some((x) => x.witness.state === "passed") &&
    (chain === undefined || chain.witness.state === "none");
  // A witness whose answer the reader's own verifier checked, over the whole page: it vouched, though this page did
  // not check it (#1299, Sherlock2).
  const ownVerifierWitness =
    !ranHere &&
    trustRows.some(
      (r) =>
        (r.id === "witnessed" || r.id === "witness" || r.id === "chain") &&
        r.state === "passed",
    ) &&
    (chain !== undefined
      ? chain.witness.state === "passed"
      : rows.length > 0 &&
        rows.every(
          (x) =>
            x.witness.state === "passed" &&
            (x.witness.through === undefined ||
              x.witness.through.k === x.witness.through.n),
        ));
  const trustStatement =
    trustGlyph === "sealed"
      ? null
      : el(
          "span",
          { "data-trust-statement": "" },
          " · ",
          say(
            trustGlyph === "conflicting"
              ? "trust.statement.failed"
              : ownVerifierWitness
                ? "trust.statement.own_verifier"
                : witnessedInPart
                  ? "trust.statement.partial_witness"
                  : witnessStatement(
                      // The witness slot's own answer (chain or a row), never another check's row: an answer this page only
                      // passes on (its verifier's, not its own run) is reported, one withheld is not checked (#1488 V4).
                      witnessSlot(
                        [
                          chain?.witness.state,
                          ...rows.map((x) => x.witness.state),
                        ],
                        ranHere,
                      ),
                    ),
          ),
        );

  const tile = (k: string, n: string, label: string): HistoryElement =>
    el(
      "li",
      { class: "cvh-tile", "data-tile": k },
      el("span", { class: "cvh-tile-n" }, n),
      el("span", { class: "cvh-tile-label" }, label),
    );
  let tiles: HistoryElement | null = null;
  if (drawRows && !noTotals)
    tiles = el(
      "ul",
      { class: "cvh-tiles", "data-history": "tiles" },
      tile("deals", nShown, say("tile.deals")),
      tile("witnessed", say("tile.fraction", kStamped), say("tile.witnessed")),
      tile(
        "countersigned",
        say("tile.fraction", kCounter),
        say("tile.countersigned"),
      ),
    );
  // Anchors from a stamp to its check row are unique to this page: two Histories in one document never share an id.
  const anchorKey = `${(rows[0]?.record ?? "page").replace(/[^A-Za-z0-9_-]/gu, "_")}`;
  const checkAnchor = (k: string): string => `cvh-check-${anchorKey}-${k}`;
  // The Backed-by tiles of a scripted owner page open their check's line under the row of tiles (#918); the lines are the rows' own.
  // A static page has no script to open them, so its tiles stay links to the check rows.
  const tileOpens = dealsMode && options.static !== true;
  const tileLineId = (k: string): string => `cvh-tile-line-${anchorKey}-${k}`;
  let reached = true;
  const badges =
    drawRows && !noTotals
      ? el(
          "ul",
          { class: "cvh-badges", "data-history": "badges" },
          ...(["signed", "witnessed", "countersigned"] as const).map((k, i) => {
            // The line between stamps is solid only while every stamp so far is reached (passed or reported); a gap ends it and nothing after
            // it rejoins (the receipt's rule, #713 step 3).
            reached =
              reached &&
              (badgeStates[k] === "passed" || badgeStates[k] === "reported");
            const state =
              k === "countersigned" && countersignNone
                ? // Nothing exists to check, so the stamp says none, with no count (#790, Sherlock2).
                  say("badge.none")
                : k === "countersigned" &&
                    badgeStates[k] === "passed" &&
                    countersigned < nRows
                  ? // A book countersigned for some deals only reads its count, not "passed" (evidencebook-skills#641).
                    [
                      el(
                        "span",
                        { class: "cvh-frac" },
                        say("badge.partial", kCounter),
                      ),
                    ]
                  : // The v3 stamp: its state, then how many deals it covers ("Unchecked · 11 of 11" in the target; #713 step 8b).
                    [
                      // A stamp not checked here leads with its mark alone; the legend beside the stamps names it (#815 item 2,
                      // Sherlock2).
                      badgeStates[k] === "not-checked"
                        ? say("trust.lead.not-checked")
                        : say(`trust.state.${badgeStates[k]}`),
                      // The bare mark and its fraction read "○ 0 of 2" (Sherlock2); a state word keeps its dot.
                      // The dot stays with the state word: a narrow stamp breaks after it, never before it (actionstate#2816).
                      badgeStates[k] === "not-checked" ? " " : "\u00a0· ",
                      // The fraction never breaks across lines (#872 item 6).
                      el(
                        "span",
                        { class: "cvh-frac" },
                        say(
                          "tile.fraction",
                          {
                            signed: kSigned,
                            witnessed: kStamped,
                            countersigned: kCounter,
                          }[k],
                        ),
                      ),
                    ];
            return el(
              "li",
              {
                class:
                  "cvh-badge-item" +
                  (i > 0 && reached ? " cvh-badge-joined" : ""),
                "data-badge": k,
                "data-state": badgeStates[k],
              },
              // The name goes to its check in "How you can trust this history" (an arrow: it goes elsewhere, #713 tap grammar), the state is
              // its own line beneath.
              // On a scripted owner page the name is a button that opens its line in place, as the v3 targets do (#918); a static
              // page keeps the jump to the check row.
              tileOpens
                ? el(
                    "button",
                    {
                      type: "button",
                      class: "cvh-stamp-name cvh-tile-button",
                      "aria-expanded": "false",
                      "aria-controls": tileLineId(k),
                      "data-tile-button": k,
                    },
                    say(`card.badge.${k}`),
                  )
                : el(
                    "a",
                    { class: "cvh-stamp-name", href: `#${checkAnchor(k)}` },
                    say(`card.badge.${k}`),
                  ),
              " ",
              el(
                "span",
                { class: "cvh-stamp-state" },
                ...(typeof state === "string" ? [state] : state),
              ),
            );
          }),
        )
      : null;

  // The one place the stamps' bare ○ is named (#815 item 2): drawn only when a stamp shows it.
  const badgeLegend =
    badges !== null &&
    (["signed", "witnessed", "countersigned"] as const).some(
      (k) =>
        badgeStates[k] === "not-checked" &&
        !(k === "countersigned" && countersignNone),
    )
      ? el(
          "p",
          {
            class: "cvh-legend cvh-stamp-legend",
            "data-history": "stamp-legend",
          },
          say("card.legend.not_checked"),
        )
      : null;

  // How you can trust this history: summary pills, one row per check, then the records (node key, anchors, record
  // ids), which V5 keeps out of everything above this section.
  // The checklist counts each check once (#681): a badge row and the check it reads are one line. Where the input lists
  // that check, the badge row carries the check's status (so the page lists every check it was given, in the input's
  // order, and the badge and its row still read one state, V6) and the check's own row is left out. A check the builder
  // ran ("reported") counts as not checked here.
  const CHECK_OF_BADGE: Readonly<Record<string, string>> = {
    signed: "both_sides_signed",
    witnessed: "witness",
    countersigned: "second_signature",
  };
  const BADGE_OF_CHECK = new Map(
    Object.entries(CHECK_OF_BADGE).map(([b, c]) => [c, b]),
  );
  // Some check passed on the verifier's word, not this page's (#692): the count then says "checks passed", never
  // "of this page's checks", and the footer says the page did not re-check.
  const verifierPassed =
    ownerNamed &&
    drawnWhere !== "page" &&
    checks.some((c) => c.status === "pass" && c.ranBy !== undefined);
  const trustShown = dealsMode
    ? trustRows
        // The badge rows stand for their checks; with no badge rows (a page of sample deals only) the checks keep their own rows.
        .filter(
          (r) =>
            noTotals || !(r.status !== undefined && BADGE_OF_CHECK.has(r.id)),
        )
        .map((r) => {
          const check = CHECK_OF_BADGE[r.id];
          const status =
            r.status === undefined && check !== undefined
              ? statusOf(check)
              : undefined;
          return status === undefined ? r : { ...r, status };
        })
        .sort((a, b) => {
          const at = (r: (typeof trustRows)[number]): number =>
            checks.findIndex((c) => c.id === (CHECK_OF_BADGE[r.id] ?? r.id));
          return at(a) - at(b);
        })
    : trustRows;
  // The row keeps the badge's state (V6: a badge and its row read one state); `none` marks it as a fact.
  const isWitnessRow = (r: { id: string }): boolean =>
    r.id === "witnessed" ||
    r.id === "witness" ||
    (r.id === "chain" && chain?.witness.state === "passed");
  // A page with a witness answer puts its row right under the statement, so a reader sees both together; where the
  // page only passes the answer on (it did not check it), the row says so in its own words (#1299).
  const witnessAnswered =
    chain?.witness.state === "passed" ||
    rows.some((x) => x.witness.state === "passed");
  const witnessReported = witnessAnswered && !ranHere;
  const trustCounted = (
    witnessAnswered
      ? [
          ...trustShown.filter(isWitnessRow),
          ...trustShown.filter((r) => !isWitnessRow(r)),
        ]
      : trustShown
  ).map((r) => ({
    ...r,
    none: countersignNone && r.id === "countersigned",
  }));
  const countedRows = trustCounted.filter((r) => !r.none);
  const TALLY: readonly (readonly [string, readonly string[]])[] = [
    ["passed", ["passed"]],
    ["unchecked", ["reported", "not-checked"]],
    ["failed", ["failed"]],
  ];
  const tally = dealsMode
    ? el(
        "ul",
        { class: "cvh-pills cvh-tally cvh-ran", "data-history": "tally" },
        ...TALLY.map(([group, states], i) => {
          // The parts of the one tally are joined by " · " in the text itself (Sherlock2, #825).
          const sep = i > 0 ? [" · "] : [];
          const n = countedRows.filter((r) => states.includes(r.state)).length;
          const nText = inputDerived(`tally:${group}`, [""], String(n));
          // Nothing unchecked: "0 not checked" is left out (Sherlock2, #1488 V4, ops u389).
          if (group === "unchecked" && n === 0) return null;
          // Every pass came from the verifier, so the strip says so; if this page ran some it does not (same ruling).
          const allByVerifier = countedRows
            .filter((r) => r.state === "passed")
            .every((r) => r.by !== undefined && r.by !== "none");
          if (verifierPassed && group !== "failed")
            return el(
              "li",
              { class: "cvh-pill", "data-state": group },
              ...sep,
              group === "passed"
                ? // A tick beside zero would contradict itself (#825); the verifier's own strip is "N passed", not "N of M"
                  // (Sherlock2, #825: a bare N of M reads as M-N failed).
                  say(
                    n === 0
                      ? "deals.trust.verifier.passed.zero"
                      : allByVerifier
                        ? "deals.trust.verifier.passed.by"
                        : "deals.trust.verifier.passed",
                    { k: nText },
                  )
                : say("deals.trust.unchecked.verifier", { n: nText }),
            );
          return el(
            "li",
            {
              class: "cvh-pill",
              "data-state": group,
              ...(n === 0 ? { "data-zero": "" } : {}),
            },
            ...sep,
            // A tick beside zero would contradict itself.
            say(
              group === "passed" && n === 0
                ? "deals.trust.passed.zero"
                : `deals.trust.${group}`,
              { n: inputDerived(`tally:${group}`, [""], String(n)) },
            ),
          );
        }),
      )
    : null;
  const coverage = dealsMode
    ? (() => {
        const items: HistoryElement[] = [];
        for (const x of rows)
          for (const [name, s2] of [
            ["stamp.signed", signedOf(x)],
            ["stamp.witnessed", x.witness],
            ["stamp.countersigned", x.second],
          ] as const) {
            const part =
              s2.state === "passed" &&
              s2.through !== undefined &&
              s2.through.k < s2.through.n;
            if (!part && s2.state !== "failed") continue;
            items.push(
              el(
                "li",
                { "data-coverage": s2.state },
                x.askedWord ?? inputText(`${x.at}/asked`, x.asked),
                " · ",
                timeEl(x.opened),
                ": ",
                say(name),
                " ",
                ...(part
                  ? [
                      say("slot.part", {
                        k: slotThrough(s2, "k"),
                        n: slotThrough(s2, "n"),
                      }),
                    ]
                  : [say("slot.failed")]),
              ),
            );
          }
        return items.length === 0
          ? null
          : el(
              "ul",
              { class: "cvh-coverage", "data-history": "coverage" },
              ...items,
            );
      })()
    : null;
  const pills = (
    ["passed", "reported", "not-checked", "failed"] as const
  ).flatMap((st) => {
    const n = trustRows.filter((r) => r.state === st).length;
    return n === 0
      ? []
      : [
          el(
            "li",
            { class: "cvh-pill", "data-state": st },
            say(`trust.pill.${st}`, {
              n: inputDerived("pillrows", [""], String(n)),
            }),
          ),
        ];
  });
  const tdKey = idKey(rows[0]?.record ?? node ?? "page");
  /** What was reported about one check, and by whom: the page ran none of the rungs. */
  const reportedLine = (
    id: string,
    status: CheckStatus,
    by: string | undefined,
    at: number,
  ): HistoryElement =>
    el(
      "p",
      { "data-reported": id, "data-reported-status": status },
      say(`technical.reported.${status}`, {
        name: say(
          id === "deal_report"
            ? "technical.reported.deal_report"
            : `check.${id}`,
        ),
        by:
          by === undefined
            ? inputText("/checked/by", checkedBy)
            : inputText(
                ranByFromChecked ? "/checked/by" : `/checks/${at}/by`,
                by,
              ),
      }),
    );
  // Who ran the check and when, from the input's own `by`/`at` (#692): the words name that program, never a fixed one.
  const ranWords = (
    r: { state: string },
    id: string,
  ): { at: string; by: string } | undefined => {
    if (r.state !== "passed" && r.state !== "failed") return undefined;
    if (drawnWhere === "page") return undefined;
    const idx = checks.findIndex((c) => c.id === id);
    const c = checks[idx];
    return c?.ranAt === undefined || c.ranBy === undefined
      ? undefined
      : {
          at: minuteV(c.ranAt),
          by: inputText(
            ranByFromChecked ? "/checked/by" : `/checks/${idx}/by`,
            c.ranBy,
          ),
        };
  };
  // The owner layout's checklist line (#681, Sherlock2): a title, then a small grey line with the state and what it
  // covers, as the mock draws it; the state's own mark leads the grey line, and only a passed check reads green.
  const TRUST_FRACTION: Readonly<Record<string, typeof kSigned>> = {
    signed: kSigned,
    witnessed: kStamped,
    countersigned: kCounter,
  };
  const dealsTrustLine = (
    r: (typeof trustRows)[number] & { none?: boolean },
  ): HistoryElement[] => {
    const key = r.id === "deal_report" ? "deal_report" : r.id;
    const words =
      r.id === "signed" ||
      r.id === "witnessed" ||
      r.id === "countersigned" ||
      r.id === "deal_report"
        ? say(`deals.trust.title.${key}`)
        : undefined;
    if (words === undefined)
      return [
        ...[typeof r.text === "string" ? r.text : r.text.join("")].map((t) =>
          el("span", { class: "cvh-trust-title" }, t),
        ),
      ];
    // "None" is a fact: no mark, no count of rows, no state word (#790).
    // The row says it once, under "Countersigned" (Sherlock2, #877 item 3, ops u388, which replaces u332 (1)).
    if (r.none)
      return [
        el(
          "span",
          { class: "cvh-trust-title" },
          say("deals.trust.title.countersigned_none"),
        ),
        el("span", { class: "cvh-trust-sub" }, say("deals.trust.sub.none")),
      ];
    const fraction = TRUST_FRACTION[r.id];
    // A book countersigned for some deals only (evidencebook-skills#641, Sherlock2): the state stays "passed" and the
    // count and the deals without one are said in her sentence.
    const partialCounter =
      r.id === "countersigned" &&
      r.state === "passed" &&
      countersigned > 0 &&
      countersigned < nRows;
    if (partialCounter) {
      // Only a deal the verifier found with no second signature is said to have none; one it did not check stays unsaid.
      const noneN = counted.filter((x) => x.second.state === "none").length;
      return [
        el("span", { class: "cvh-trust-title" }, words),
        el(
          "span",
          { class: "cvh-trust-sub" },
          say("trust.state.passed"),
          " · ",
          say("deals.trust.sub.partial.signed", kCounter),
          ...(noneN > 0
            ? [
                " ",
                plural(
                  "deals.trust.sub.partial.rest",
                  noneN,
                  {},
                  inputDerived(
                    `slotpass:${scope}second_signature_other`,
                    ["/rows"],
                    String(noneN),
                  ),
                ),
              ]
            : []),
        ),
      ];
    }
    return [
      el("span", { class: "cvh-trust-title" }, words),
      el(
        "span",
        { class: "cvh-trust-sub" },
        say(`trust.state.${r.state}`),
        ...(fraction !== undefined
          ? [" · ", say("tile.fraction", fraction)]
          : []),
        ...(r.id === "signed" ? [" · ", say("deals.trust.sub.signed")] : []),
      ),
    ];
  };
  // What the page proves and what it does not. The positive half is only said when the checks behind it ran (the
  // ones that unlock "Locked as it happened"); otherwise the line says the page could not check how the records were
  // kept. A page with no rows says nothing here.
  const closing =
    outcome === "answered" && !failed && (drawRows || chain !== undefined)
      ? el(
          "p",
          {
            class: "cvh-closing",
            "data-history": "closing",
            "data-claims": lockChecked ? lockChecks.join(" ") : "",
          },
          say(
            `closing.${isNode ? "node" : "deals"}${
              lockChecked ? "" : verifierPassed ? ".verifier" : ".unchecked"
            }`,
          ),
          // The owner page's footer line already gives the time of the checks, so its closing does not say it again.
          ...(dealsMode
            ? []
            : [" ", say("closing.at", { at: minuteV(built) })]),
        )
      : null;

  const legendStates = (
    ["passed", "reported", "not-checked", "failed"] as const
  ).filter((st) => countedRows.some((r) => r.state === st));
  const legend =
    legendStates.length === 0
      ? null
      : el(
          "p",
          { class: "cvh-legend", "data-history": "legend" },
          markedList(
            legendStates.map((st) => say(`deals.legend.${st}`)),
            " · ",
          ),
        );
  // What "not checked here" means, said once per page in the trust section (#601). It names a verifier (u276), and a tool
  // name never appears above the trust section (#556 V5), so it is not moved up beside a node page's badges.
  const uncheckedNote =
    countedRows.some((r) => r.state === "not-checked") ||
    hasUncheckedStamp(rowList)
      ? el(
          "p",
          { class: "cvh-unchecked", "data-history": "unchecked-note" },
          say("unchecked.note"),
        )
      : null;
  const trust =
    trustRows.length === 0 && node === undefined && !chain && shown.length === 0
      ? null
      : el(
          "section",
          {
            class: "cvh-trust-block",
            "data-section": "trust",
            "data-history": "checked",
          },
          el(
            "h2",
            null,
            say(dealsMode ? "deals.checks.heading" : "card.trust.heading"),
          ),
          // The trust line (#1285): the ball and its state in words, visible in every layout (the card layout hides the heading).
          el(
            "p",
            { class: "cvh-trust-line", "data-history": "trust-glyph" },
            ballSvg(trustGlyph, null, 22),
            el("span", null, say(`trust.glyph.${trustGlyph}`), trustStatement),
          ),
          (drawRows || chain !== undefined) && lockChecked
            ? el(
                "p",
                null,
                el("strong", null, say("seal.title")),
                " ",
                say(isNode ? "seal.chain" : "seal.deals"),
              )
            : null,
          // v3 Checks card (#713 step 8b): a neutral strip says how many of the checks this page ran itself, one legend line
          // gives the marks the rows use; the pills are gone.
          // The tally is the one count above the rows, drawn as the Checks strip (#825); "No countersignature" is said once, on its row (#877, u388).
          dealsMode ? tally : null,
          dealsMode ? legend : null,
          dealsMode
            ? null
            : pills.length > 0
              ? el("ul", { class: "cvh-pills" }, ...pills)
              : null,
          // What "not checked here" means, said once for the rows below and every deal's stamps above (#601).
          dealsMode ? null : uncheckedNote,
          // A slot that covers only part of a deal's steps, or failed, is said row by row (the badge counts it whole).
          dealsMode ? coverage : null,
          el(
            "ul",
            { class: "cvh-trust-rows" },
            ...trustCounted.map((r) => {
              const rung = RUNG_OF_CHECK[r.id];
              const link =
                rung === undefined
                  ? []
                  : [
                      rungLink(
                        tdKey,
                        rung,
                        p.fromCard === true ? cardRecordWord : recordWord,
                      ),
                    ];
              return el(
                "li",
                {
                  // `cvh-check` rows are the input's checks, one each, carrying its status; the badge rows are
                  // read from the rows' slots and are not checks of the input.
                  class:
                    (r.status === undefined ? "cvh-badge-row" : "cvh-check") +
                    (dealsMode && r.line !== undefined && !r.none
                      ? " cvh-check-row"
                      : ""),
                  ...(r.status !== undefined
                    ? { "data-status": r.status }
                    : {}),
                  "data-trust-row": r.id,
                  ...(r.id === "signed" ||
                  r.id === "witnessed" ||
                  r.id === "countersigned"
                    ? { id: checkAnchor(r.id) }
                    : {}),
                  "data-state": r.state,
                  "data-by": r.by,
                  ...(r.none ? { "data-fact": "none" } : {}),
                },
                ...(dealsMode
                  ? r.line !== undefined && !r.none
                    ? // A check row opens to one line saying what it covers and what it does not (#825), a native disclosure so a
                      // static page opens it too.
                      [
                        el(
                          "details",
                          null,
                          el("summary", null, ...dealsTrustLine(r)),
                          ...(r.id === "deal_report"
                            ? [
                                el(
                                  "p",
                                  { class: "cvh-check-note" },
                                  say("deals.trust.deal_report"),
                                ),
                              ]
                            : []),
                          el("p", { class: "cvh-check-line" }, r.line),
                          // What a check that passed, or is reported to have, does not prove (Steven's v5 mock, #685). Under a failed or unrun one the words
                          // would read as if it had proven the rest.
                          ...((r.id === "signed" || r.id === "witnessed") &&
                          (r.state === "passed" || r.state === "reported")
                            ? [
                                el(
                                  "p",
                                  { class: "cvh-check-note" },
                                  say(`deals.trust.not_proven.${r.id}`),
                                ),
                              ]
                            : []),
                          ...link,
                        ),
                      ]
                    : [...dealsTrustLine(r), ...(r.none ? [] : link)]
                  : [
                      // One box, so the line flows as text in the row's grid (#1381).
                      el(
                        "span",
                        { class: "cvh-check-text" },
                        ...(typeof r.text === "string" ? [r.text] : r.text),
                      ),
                      // A failed owner page still says who ran each passed check (#793).
                      ...(ownerNamed
                        ? (() => {
                            const ran = ranWords(
                              r,
                              CHECK_OF_BADGE[r.id] ?? r.id,
                            );
                            return ran === undefined
                              ? []
                              : [
                                  " ",
                                  el(
                                    "span",
                                    { class: "cvh-trust-sub" },
                                    say("deals.trust.sub.verifier", ran),
                                  ),
                                ];
                          })()
                        : []),
                      ...link,
                    ]),
                // A reported witness answer says in its own words that the page did not check it (#1299).
                ...(!(r.id === "chain" && r.state === "reported") &&
                isWitnessRow(r) &&
                witnessReported
                  ? [
                      el(
                        "p",
                        {
                          class: "cvh-check-note",
                          "data-witness-reported": "",
                        },
                        say(
                          r.state === "passed"
                            ? dealsMode
                              ? "trust.checked_witness"
                              : "trust.checked_witness.other"
                            : dealsMode
                              ? "trust.reported_witness"
                              : "trust.reported_witness.other",
                        ),
                      ),
                    ]
                  : []),
              );
            }),
          ),
          // What the builder named as having run each passed check, for the page checks (V12). Markup only.
          verifierPassed
            ? el(
                "ul",
                { "data-checks": "named", hidden: "" },
                ...trustRows
                  .filter((r) => r.state === "passed")
                  .map((r) =>
                    el("li", {
                      "data-check": r.id,
                      "data-check-status": "pass",
                      "data-by": r.by,
                    }),
                  ),
              )
            : null,
          // What this page itself ran, for the page checks (V12). Markup only: nothing a reader sees.
          drawnWhere === "page"
            ? el(
                "ul",
                { "data-checks": "page", hidden: "" },
                ...[
                  ...checks
                    .filter((c) => c.status !== "not_run")
                    .map((c) => c.id),
                  // A badge this page read from its own checks and rows is something it ran (V12).
                  ...trustRows
                    .filter(
                      (r) =>
                        r.status === undefined &&
                        r.by !== "none" &&
                        r.state === "passed",
                    )
                    .map((r) => r.id),
                ].map((id) => el("li", { "data-check": id })),
              )
            : null,
          checks.some((c) => c.status === "pass" || c.status === "fail")
            ? el(
                "p",
                { class: "cvh-note" },
                drawnWhere === "page"
                  ? say("checked.where.page", {
                      by: inputText("/checked/by", checkedBy),
                    })
                  : dealsMode
                    ? say("deals.checked.builder", { at: minuteV(built) })
                    : say("checked.where.builder", {
                        at: minuteV(built),
                        by: inputText("/checked/by", checkedBy),
                      }),
              )
            : null,
          outcome === "refused" && refusedReason !== undefined
            ? el(
                "p",
                { class: "cvh-note", "data-history": "refused-reason" },
                say("hero.refused.reason", {
                  reason: inputText("/outcome/reason", refusedReason),
                }),
              )
            : null,
          directory !== undefined
            ? el(
                "p",
                { class: "cvh-note", "data-history": "directory" },
                say("seal.directory", {
                  directory: inputText("/signer_directory", directory),
                }),
              )
            : null,
          dealsMode ? closing : null,
        );
  // The owner's v5 layout (#681): a headline from this run's real results, the sample line, the tiles and badges, then
  // the deals (ruled ones first, the operator's sample deals folded into one row). Every count and order below is read
  // from `rows[].result` and `rows[].sample`, never from the rows' words.
  let dealsLayout: (HistoryElement | null)[] | undefined;
  // "Make a card you can share" sits under a Next heading after the Checks card, as the receipt's Next does (Sherlock2, #713 step 8b).
  let dealsNext: HistoryElement | null = null;
  if (dealsMode) {
    const real = rows.filter((x) => !x.sample);
    const samples = rows.filter((x) => x.sample);
    const kinds = DEAL_RESULTS;
    const countOf2 = (list: readonly ReadDeal[], k: DealResult): number =>
      list.filter((x) => x.result === k).length;
    const known = (list: readonly ReadDeal[]): boolean =>
      list.every((x) => x.result !== undefined);
    const cnt = (scope: "real" | "sample", what: string, n: number): string =>
      inputDerived(`count:${scope}:${what}`, ["/rows"], String(n));
    // "ruled against you", "all met" or "2 met, 1 ruled against you": only said when every deal of the group names its result.
    const whatOf = (list: readonly ReadDeal[], scope: "real" | "sample") => {
      const present = kinds.filter((k) => countOf2(list, k) > 0);
      if (present.length === 1) return say(`deals.all.${present[0]!}`);
      return markedList(
        present.map((k) =>
          say(`deals.count.${k}`, { n: cnt(scope, k, countOf2(list, k)) }),
        ),
        ", ",
      );
    };
    const realN = cnt("real", "all", real.length);
    const sampleN = cnt("sample", "all", samples.length);
    const realKnown = real.length > 0 && known(real);
    const ruledN = countOf2(real, "ruled_not_met");
    const against = ruledN + countOf2(real, "not_met") > 0;
    // A card that leaves deals out counts "deals on this card", never all of the holder's (#2597).
    const head = p.incomplete === true ? "deals.head.on_card" : "deals.head";
    const headline =
      real.length === 0
        ? say(`${head}.none`)
        : realKnown
          ? plural(head, real.length, { what: whatOf(real, "real") }, realN)
          : plural(`${head}.bare`, real.length, {}, realN);
    const newest = real.reduce<ReadDeal | undefined>(
      (a, x) => (a === undefined || x.opened.ms > a.opened.ms ? x : a),
      undefined,
    );
    const tileOf = (
      k: string,
      label: string,
      value: string | HistoryElement,
      note: string | HistoryElement | null,
    ): HistoryElement =>
      el(
        "li",
        { class: "cvh-tile", "data-tile": k },
        el("span", { class: "cvh-tile-label" }, label),
        el("span", { class: "cvh-tile-n" }, value),
        note === null ? null : el("span", { class: "cvh-tile-note" }, note),
      );
    const dealTiles = el(
      "ul",
      { class: "cvh-tiles", "data-history": "tiles" },
      tileOf(
        "deals",
        say("deals.tile.deals"),
        plural("deals.tile.deals.value", real.length, {}, realN),
        newest ? timeEl(newest.opened) : null,
      ),
      realKnown
        ? tileOf(
            "ruled",
            say("deals.tile.ruled"),
            cnt("real", "ruled_not_met", ruledN),
            ruledN > 0 ? say("deals.tile.ruled.note") : null,
          )
        : null,
      disputes !== undefined
        ? tileOf(
            "disputes",
            say("deals.tile.disputes"),
            inputText("/disputes/open", String(disputes.open)),
            say("deals.tile.disputes.note", {
              n: inputText("/disputes/decided", String(disputes.decided)),
            }),
          )
        : null,
    );
    const resultLine = (x: ReadDeal): string =>
      x.result === undefined
        ? (x.outcomeWord ?? inputText(`${x.at}/outcome`, x.outcome))
        : say(`deals.result.${x.result}`);
    // A deal ruled against the holder is one red line, the caller's own words ("Delivery ruled not met"); every other
    // deal says its result and keeps the caller's words beneath.
    const isRuledResult = (x: ReadDeal): boolean =>
      x.result === "ruled_not_met" || x.result === "ruled_for_holder";
    const mainLine = (x: ReadDeal): string =>
      isRuledResult(x) && (x.outcome !== "" || x.outcomeWord !== undefined)
        ? (x.outcomeWord ?? inputText(`${x.at}/outcome`, x.outcome))
        : resultLine(x);
    // The tier a row's value band names (#692): the band's floor, with the band it stands for in the tip.
    const tierOf = (x: ReadDeal): HistoryElement => {
      const b = x.band!;
      const at = `${x.at}/value_band`;
      const floor = inputDerived(
        "tier:floor",
        [at],
        bandFloorText(b.currency, b.decade),
      );
      const ceiling = inputDerived(
        "tier:ceiling",
        [at],
        bandFloorText(b.currency, b.decade + 1),
      );
      return el(
        "span",
        {
          class: "cvh-tier",
          title: say("deals.tier.tip", { floor, ceiling }),
        },
        say("deals.tier", { floor }),
      );
    };
    // The seal at a deal's card: the same mood the page's headline draws for one deal (none where the result is not known).
    const moodOfDeal = (x: ReadDeal): string =>
      x.sample || x.result === undefined
        ? ""
        : x.result === "ruled_not_met"
          ? "not_as_agreed"
          : x.result === "open" || x.result === "not_met"
            ? "waiting"
            : x.result === "not_evaluable"
              ? ""
              : "done";
    // A ruled deal's own line opens: the ruling, the record, when the other side signed, and the receipt only where
    // the input names one (#685; Sherlock2).
    const ruledOpen = (x: ReadDeal): HistoryElement => {
      const sg = signedOf(x);
      return el(
        "details",
        { class: "cvh-deal-open" },
        el("summary", { class: "cvh-deal-what" }, mainLine(x)),
        el(
          "p",
          { class: "cvh-deal-more" },
          say(
            x.result === "ruled_not_met"
              ? "deals.row.ruled.against"
              : "deals.row.ruled.for",
          ),
        ),
        el(
          "p",
          { class: "cvh-deal-more" },
          say("proof.record", {
            id: inputDerived(
              "short12",
              [`${x.at}/record`],
              x.record.slice(0, 12),
            ),
          }),
        ),
        sg.state === "passed" && sg.at !== undefined
          ? el(
              "p",
              { class: "cvh-deal-more", "data-history": "other-signed" },
              ...withNode(
                say("deals.row.other_signed", { at: "\u0000" }),
                "\u0000",
                timeEl(sg.at),
              ),
            )
          : null,
        x.receipt !== undefined ? receiptLink(x.receipt) : null,
      );
    };
    const receiptLink = (href: string): HistoryElement =>
      el(
        "p",
        null,
        el(
          "a",
          { class: "cvh-link", href, "data-history": "receipt" },
          say("card.row.receipt"),
        ),
      );
    const opens = (x: ReadDeal): boolean => !x.sample && isRuledResult(x);
    const dealRow = (x: ReadDeal): HistoryElement =>
      el(
        "li",
        {
          class: "cvh-deal",
          "data-history": "row",
          "data-row": "",
          // The card-driven owner page names each deal row by its record, so a test finds the row it changed (#843).
          ...(x.at.startsWith("/deals/") ? { "data-deal": x.at.slice(7) } : {}),
          ...(x.result !== undefined ? { "data-result": x.result } : {}),
          ...(x.sample ? { "data-sample": "" } : {}),
        },
        moodOfDeal(x) !== "" ? sealSvg(moodOfDeal(x), 44) : null,
        // First line: what and when on the left, the amount on the right (a sample row keeps its tag).
        el(
          "p",
          { class: "cvh-deal-meta" },
          el(
            "span",
            { class: "cvh-deal-when" },
            ballSvg(trustGlyph, say(`trust.glyph.${trustGlyph}`), 20),
            x.askedWord ?? inputText(`${x.at}/asked`, x.asked),
            ...(x.counterparty !== undefined
              ? [
                  " · ",
                  el(
                    "span",
                    { class: "cvh-deal-with" },
                    inputText(`${x.at}/counterparty`, x.counterparty),
                  ),
                ]
              : []),
            " · ",
            // A date the card gives as the opening says so (#2838); one that stands in for it is left bare.
            x.openedKnown
              ? say("row.opened", { at: minuteV(x.opened) })
              : timeEl(x.opened),
            ...(x.sample
              ? [
                  " · ",
                  el(
                    "span",
                    { class: "cvh-sample-tag" },
                    say("deals.sample.tag"),
                  ),
                  // Keeps "not counted" a word of its own where a reader of the text joins the next line to it.
                  " ",
                ]
              : []),
          ),
          // A row with no amount or band says so (#815 item 3), a fact about the record, not that nothing was paid.
          el(
            "span",
            { class: "cvh-deal-amount" },
            el("span", { class: "cvh-sep" }, " · "),
            x.amount !== undefined
              ? rowAmount(x)!
              : x.band !== undefined
                ? tierOf(x)
                : say("row.amount.none"),
          ),
        ),
        // A ruled deal leads with the caller's own words, its result small beneath; any other deal leads with its result and keeps
        // the caller's words beneath (#713 step 8, the target's order).
        opens(x)
          ? ruledOpen(x)
          : el("p", { class: "cvh-deal-what" }, mainLine(x)),
        ...(() => {
          // The other side's result rides on the status line (one line, not two: Sherlock2, #713 step 8b); a deal with no status
          // line keeps it on a line of its own. Drawn only when the record it cites is one of this book's own records.
          const side =
            x.otherSide !== undefined &&
            rows.some((y) => y.record === x.otherSide?.record)
              ? el(
                  "span",
                  {
                    class: "cvh-deal-side",
                    "data-other-side": x.otherSide.result,
                  },
                  say(`deals.side.${x.otherSide.side}.${x.otherSide.result}`),
                )
              : null;
          const status =
            isRuledResult(x) &&
            (x.outcome !== "" || x.outcomeWord !== undefined)
              ? x.result === "ruled_not_met"
                ? say("deals.tile.ruled")
                : resultLine(x)
              : x.result !== undefined &&
                  !isRuledResult(x) &&
                  // The status line says what the result line above does not: a row whose outcome word is the result's own word
                  // ("Met" twice on an opened sample row) says it once (#877, u695).
                  stripMarks(x.outcomeWord ?? x.outcome) !==
                    (words[`deals.result.${x.result}`] ??
                      BASE[`deals.result.${x.result}`])
                ? (x.outcomeWord ?? inputText(`${x.at}/outcome`, x.outcome))
                : null;
          return status === null && side === null
            ? []
            : [
                el(
                  "p",
                  { class: "cvh-deal-detail" },
                  ...(status === null ? [] : [status]),
                  ...(status !== null && side !== null ? [" · "] : []),
                  ...(side === null ? [] : [side]),
                ),
              ];
        })(),
        x.termWord !== undefined
          ? el("p", { class: "cvh-deal-detail", "data-term": "" }, x.termWord)
          : null,
        ...(x.theirWords ?? []).map((w) =>
          el("p", { class: "cvh-deal-detail", "data-their": "" }, w),
        ),
        x.liveWord !== undefined
          ? el("p", { class: "cvh-deal-detail", "data-live": "" }, x.liveWord)
          : null,
        // The last step, when it is not the opening: said in the reader's zone like every time here.
        x.last.ms !== x.opened.ms &&
          x.result !== "ruled_not_met" &&
          x.result !== "ruled_for_holder"
          ? el(
              "p",
              { class: "cvh-deal-detail" },
              say("row.last", { at: minuteV(x.last) }),
            )
          : null,
        x.receipt !== undefined && !opens(x) ? receiptLink(x.receipt) : null,
      );
    // Ruled deals first, the ones ruled against the holder before those ruled for them.
    const isRuled = (x: ReadDeal): boolean =>
      x.result === "ruled_not_met" || x.result === "ruled_for_holder";
    const ruledRows = [
      ...real.filter((x) => x.result === "ruled_not_met"),
      ...real.filter((x) => x.result === "ruled_for_holder"),
    ];
    const otherRows = rows.filter((x) => x.sample || !isRuled(x));
    const sealMood =
      !realKnown || real.length === 0
        ? ""
        : ruledN > 0
          ? "not_as_agreed"
          : real.some((x) => x.result === "open" || x.result === "not_met")
            ? "waiting"
            : real.some((x) => x.result === "not_evaluable")
              ? ""
              : "done";
    // No "every deal went as agreed" over a card that leaves deals out; a waiting or not-as-agreed seal stays.
    const mood = p.incomplete === true && sealMood === "done" ? "" : sealMood;
    dealsNext =
      shareHref !== undefined
        ? el(
            "section",
            { class: "cvh-share", "data-history": "share" },
            el("h2", null, say("deals.next")),
            el(
              "a",
              {
                class: "cvh-share-button",
                href: inputText("/share/href", shareHref),
              },
              say("deals.share.button"),
            ),
            el("p", { class: "cvh-note" }, say("deals.share.hint")),
          )
        : null;
    dealsLayout = [
      // Who this is, small, above the card (not inside it: the v3 target has no such block; #692 keeps it).
      site !== undefined
        ? el(
            "div",
            { class: "cvh-seller", "data-history": "seller" },
            el(
              "p",
              { class: "cvh-seller-name" },
              say("deals.seller.you", { name: nameV }),
            ),
            el(
              "p",
              { class: "cvh-seller-site" },
              siteDemo === true
                ? say("deals.seller.site", {
                    site: inputText("/holder/site", site),
                  })
                : say("deals.seller.site.bare", {
                    site: inputText("/holder/site", site),
                  }),
            ),
          )
        : null,
      el(
        "section",
        { class: "cvh-outcome", "data-history": "hero" },
        el(
          "div",
          { class: "cvh-hero" },
          mood !== "" ? sealSvg(mood, 96) : null,
          mood !== ""
            ? el("p", { class: "cvh-sr" }, say(`deals.seal.${mood}`))
            : null,
          el(
            "div",
            { class: "cvh-hero-text" },
            el(
              "p",
              {
                class: "cvh-hero-line",
                "data-headline": "",
                "data-claims": "",
                ...(against ? { "data-state": "against" } : {}),
              },
              headline,
            ),
            // The one line the design puts under the headline when sample rows exist (history-view.md:757-767).
            samples.length > 0
              ? el(
                  "p",
                  { class: "cvh-cap", "data-history": "sample-cap" },
                  plural("deals.cap.samples", samples.length, {}, sampleN),
                )
              : null,
          ),
        ),
        el(
          "p",
          { class: "cvh-why", "data-history": "does-not-show" },
          say("deals.why"),
        ),
        dealTiles,
        disputes === undefined
          ? null
          : el(
              "p",
              {
                class: "cvh-hero-note",
                "data-history": "disputes-taken-in-only",
              },
              say("disputes.taken_in_only"),
            ),
        badges === null
          ? null
          : el("p", { class: "cvh-backed" }, say("deals.backed")),
        badges,
        badgeLegend,
        badges !== null && tileOpens
          ? el(
              "div",
              { class: "cvh-tile-lines", "data-history": "tile-lines" },
              ...(["signed", "witnessed", "countersigned"] as const).map((k) =>
                el(
                  "p",
                  {
                    class: "cvh-tile-line",
                    id: tileLineId(k),
                    "data-tile-line": k,
                    hidden: "",
                  },
                  trustRows.find((r) => r.id === k)?.line ?? "",
                ),
              ),
            )
          : null,
      ),
      el(
        "section",
        { class: "cvh-rows-block" },
        el("h2", null, say("deals.heading")),
        el("p", { class: "cvh-note" }, say("deals.sub")),
        el(
          "ol",
          { class: "cvh-rows cvh-deals", "data-history": "rows" },
          ...ruledRows.map(dealRow),
          ...otherRows.filter((x) => !x.sample).map(dealRow),
        ),
        // The operator's sample deals are one chevron card that opens to them, marked and not counted (#706, #713 step 8): its
        // own two lines, the count and who made them.
        samples.length === 0
          ? null
          : el(
              "details",
              { class: "cvh-samples", "data-history": "samples" },
              el(
                "summary",
                { class: "cvh-samples-head" },
                el(
                  "span",
                  { class: "cvh-samples-title" },
                  plural("deals.samples.head", samples.length, {}, sampleN),
                ),
                el(
                  "span",
                  { class: "cvh-samples-sub" },
                  known(samples)
                    ? say("deals.samples.sub", {
                        what: whatOf(samples, "sample"),
                      })
                    : say("deals.samples.sub.bare"),
                ),
              ),
              el(
                "ol",
                { class: "cvh-rows cvh-deals cvh-sample-rows" },
                ...otherRows.filter((x) => x.sample).map(dealRow),
              ),
            ),
      ),
    ];
  }

  // The shared Technical details section (#693), last on the page. The input holds no record bytes, so this page runs
  // no rung: each reads NOT_CHECKED, and the matching one says what was reported about it and by whom.
  const reported = new Map<number, HistoryElement[]>();
  const otherChecks: HistoryElement[] = [];
  checks.forEach((c, at) => {
    if (c.implied === true) return;
    const line = reportedLine(c.id, c.status, c.ranBy, at);
    const rung = RUNG_OF_CHECK[c.id];
    if (rung === undefined) otherChecks.push(line);
    else reported.set(rung, [...(reported.get(rung) ?? []), line]);
  });
  const technical = el(
    "details",
    { class: "cvh-technical", "data-history": "technical" },
    el("summary", null, dealing("layer.technical")),
    reportedTechnicalDetails<HistoryElement>(el, {
      ...(p.fromCard !== true
        ? { t: recordWord, check: recordCheck }
        : { t: cardRecordWord, check: cardRecordCheck, omit: JUDGMENT_RUNG }),
      voice: reader === "owner" ? "own" : "shared",
      inclusionSub: say("technical.inclusion"),
      reported,
      ladderNote: say("technical.ladder.none_run"),
      rungId: (n) => `cvh-rung-${tdKey}-${n}`,
      checks: [
        ...otherChecks,
        ...(dealsMode && uncheckedNote !== null ? [uncheckedNote] : []),
      ],
      recordsLede:
        shown.length === 0
          ? say("technical.records.none")
          : plural(
              "technical.records.lede",
              shown.length,
              {},
              inputDerived("len", ["/rows"], String(shown.length)),
            ),
      recordGroup: `cvh-rec-${tdKey}`,
      records: shown.map((x) => ({
        label: say("proof.record", {
          id: inputDerived("short12", [`${x.at}/record`], short(x.record)),
        }),
        checkpoint: say("technical.record.checkpoint"),
        body: [el("code", null, inputText(`${x.at}/record`, x.record))],
      })),
      // v15's labels, each from what this input holds or saying it holds none
      // (capsule-viewer#1347, #693: the same names on every page).
      about: [
        [
          reader === "owner"
            ? say("technical.about.book")
            : name !== undefined
              ? say("technical.about.book.theirs", {
                  name: inputText("/holder/name", name),
                })
              : node !== undefined
                ? say("technical.about.book.node")
                : say("technical.about.book"),
          name !== undefined
            ? inputText("/holder/name", name)
            : node !== undefined
              ? el("code", null, inputText("/holder/node", node))
              : say("technical.about.unstated"),
        ] as const,
        ...(node !== undefined
          ? [
              [
                say("technical.about.node"),
                el("code", null, inputText("/holder/node", node)),
              ] as const,
            ]
          : []),
        ...(chain
          ? [
              [
                say("technical.about.checkpoint"),
                el("code", null, inputText("/chain/anchor", chain.anchor)),
              ] as const,
            ]
          : []),
        [
          say("technical.about.fingerprint"),
          fingerprintValue(input) ?? say("technical.about.unstated"),
        ] as const,
        [
          say("technical.about.contract"),
          say("technical.about.contract.none"),
        ] as const,
        [
          say("technical.about.completeness"),
          say(
            statedCoverage === "holder_selected" || picked
              ? "technical.about.completeness.holder_selected"
              : "technical.about.unstated",
          ),
        ] as const,
        [
          say("technical.about.extensions"),
          say("technical.about.extensions.none"),
        ] as const,
        [
          say("technical.about.words"),
          el("code", null, say("technical.about.words.value")),
        ] as const,
        [
          say("technical.about.producer"),
          producer === undefined || producer === null
            ? say("technical.about.unstated")
            : inputText("/producer", producer),
        ] as const,
        [
          say("technical.about.checked_by"),
          inputText("/checked/by", checkedBy),
        ] as const,
      ],
    }),
  );

  const tree = el(
    "section",
    {
      class: "cv-history",
      "data-history": "view",
      "data-kind": "deal",
      ...(dealsMode ? { "data-layout": "deals" } : {}),
      // A page made to send (the saved mesh page) prints UTC wherever it is opened, so the localizer skips it (D1, #556;
      // Sherlock2, #1536, ops u390).
      ...(reader === "recipient" ? { "data-perspective": "theirs" } : {}),
      "data-surface": surface,
      "data-verdict": failed ? "failed" : claimsPass ? "pass" : "unchecked",
    },
    // The shared skeleton (#1282): header, answer, trust, body, then the closing line, then the proofs.
    block("header", header, dealsMode ? null : asOfBar),
    el(
      "div",
      { class: "cvh-main cvh-wide" },
      block(
        "answer",
        ...(dealsLayout !== undefined
          ? dealsLayout.slice(0, 2)
          : [hero, tiles, callout, badges, badgeLegend]),
      ),
      block("trust", trust),
      block(
        "body",
        ...(dealsLayout !== undefined
          ? [...dealsLayout.slice(2), dealsNext]
          : [rowList, periodBlock, shares]),
      ),
      // On the owner's page the closing sits inside the Checks card (v3); a page with no Checks card keeps it outside.
      dealsMode && trust !== null ? null : closing,
      dealsMode
        ? el(
            "p",
            { class: "cvh-note", "data-history": "times" },
            say("card.asof.newer"),
          )
        : reader === "recipient"
          ? el(
              "p",
              { class: "cvh-note", "data-history": "times" },
              say("card.footer.utc"),
            )
          : null,
      block("proofs", technical),
    ),
  );
  return {
    ok: true,
    tree:
      witnessNames.size > 1
        ? tree
        : shortenLaterWitnessMentions(
            tree,
            // Built through `el`, which turns the pack's marked words into their elements.
            () => el("span", null, say("witness.short")).children,
            (mention) => directoryWords.get(mention),
          ),
  };
}

/**
 * The witness's full name goes at its first mention in reading order (#607), whatever order the code built the
 * mentions in (#1282: the trust block comes before the settings list). Every mention is built from its own
 * source in full; the later ones are shortened here. With two different witnesses every one stays in full,
 * since "the witness" would not say which. So do the mentions of one name when the reader's directory says two
 * different things of it (domains or names, as shown), and the first mention that says the one thing it says
 * (#2555).
 */
function shortenLaterWitnessMentions(
  root: HistoryElement,
  short: () => HistoryElement["children"],
  words: (mention: HistoryElement) => string | undefined,
): HistoryElement {
  const attr = (e: HistoryElement, name: string): string | undefined =>
    e.attrs.find(([k]) => k === name)?.[1];
  // Everything the directory says of each name, over the whole page, before any mention is shortened.
  const all = new Map<string, Set<string>>();
  const collect = (n: HistoryElement | string): void => {
    if (typeof n === "string") return;
    const word = words(n);
    if (word !== undefined) {
      const key = attr(n, "data-witness-name") ?? "";
      all.set(key, (all.get(key) ?? new Set()).add(word));
    }
    n.children.forEach(collect);
  };
  collect(root);
  const seen = new Map<string, Set<string>>();
  const rebuild = (n: HistoryElement | string): HistoryElement | string => {
    if (typeof n === "string") return n;
    if (attr(n, "data-witness-mention") === undefined)
      return { ...n, children: n.children.map(rebuild) };
    const key = attr(n, "data-witness-name") ?? "";
    const word = words(n);
    const earlier = seen.get(key);
    const said = earlier ?? new Set<string>();
    seen.set(key, said);
    const fresh = word !== undefined && !said.has(word);
    if (word !== undefined) said.add(word);
    if (earlier === undefined || fresh || (all.get(key)?.size ?? 0) > 1)
      return n;
    return {
      ...n,
      attrs: n.attrs.map(
        ([k, v]) => [k, k === "data-witness-done" ? "short" : v] as const,
      ),
      children: short(),
    };
  };
  return rebuild(root) as HistoryElement;
}

/** The History view as HTML text; throws HistoryViewRefused on a refused input. */
export function historyViewHtml(input: unknown, overlay?: unknown): string {
  const built = buildHistoryView(input, overlay, { static: true });
  if (!built.ok) throw new HistoryViewRefused(built.reasons);
  return serializeHistoryElement(built.tree);
}

/**
 * Numbers each DOM draw. The count is held on the host's document, which every embedded copy of the runtime shares
 * (#1173), and is the record pages' own counter.
 */
const RECORD_GROUPS = Symbol.for("capsuleviewer.recordGroups");

/**
 * The same History drawn twice into one document keeps its own rung ids, links and record fold group, whether or
 * not it is attached yet. (A static page is one text; two copies of it are the host's to keep apart.)
 */
function ownTechnicalNames(container: Element): void {
  const doc = container.ownerDocument as Document & {
    [RECORD_GROUPS]?: number;
  };
  const n = (doc[RECORD_GROUPS] = (doc[RECORD_GROUPS] ?? 0) + 1);
  for (const [selector, attr] of [
    ['[id^="cvh-rung-"]', "id"],
    ['a[href^="#cvh-rung-"]', "href"],
    ['details[name^="cvh-rec-"]', "name"],
  ] as const)
    for (const node of container.querySelectorAll(selector))
      node.setAttribute(attr, `${node.getAttribute(attr)}-i${n}`);
}

/** What a refused page says. A card of an unknown version says only that: no field name, no lead-in. */
function refusalText(reasons: readonly string[]): string {
  const unknown = BASE["card.module.unknown_version"]!;
  if (reasons.includes(`input.machine.text: ${unknown}`)) return unknown;
  return (BASE["refused"] ?? "").replace("{reasons}", () => reasons.join("; "));
}

/**
 * Draws the History view into `container`, replacing what it holds. A
 * refused input draws one visible refusal line and returns false.
 */
export function renderHistoryView(
  input: unknown,
  container: Element,
  overlay?: unknown,
  options: { readonly localTime?: boolean } = {},
): boolean {
  const doc = container.ownerDocument;
  const built = buildHistoryView(input, overlay);
  const node = built.ok
    ? historyElementToDom(built.tree, doc)
    : historyElementToDom(
        el(
          "p",
          { class: "cvh-refused", "data-history": "refused" },
          refusalText(built.reasons),
        ),
        doc,
      );
  container.replaceChildren(node);
  ownTechnicalNames(container);
  if (built.ok && options.localTime !== false) localTimes(container, overlay);
  return built.ok;
}

/**
 * A card page's times in the reader's own zone (the static page says them in
 * UTC), and its footer saying so. Pages without such times are unchanged.
 */
/** An R6 time ("Nov 3, 2026, 18:07 UTC", the text a marked time carries) as an RFC 3339 instant, or "". */
function utcText(text: string): string {
  const m = /^([A-Z][a-z]{2}) (\d{1,2}), (\d{4}), (\d{2}):(\d{2}) UTC$/u.exec(
    text,
  );
  const mo = m === null ? -1 : MONTHS.indexOf(m[1]!);
  return m === null || mo < 0
    ? ""
    : new Date(
        Date.UTC(Number(m[3]), mo, Number(m[2]), Number(m[4]), Number(m[5])),
      ).toISOString();
}

function localTimes(container: Element, overlay: unknown): void {
  // D1 (#556): a copy made to send, the shareable card, prints UTC; only the owner's own copy is put in their zone.
  if (container.querySelector('[data-perspective="theirs"]') !== null) return;
  const times = container.querySelectorAll(
    'time[data-time], data[data-derive="minute"][data-time]',
  );
  if (times.length === 0) return;
  const view = container.ownerDocument.defaultView as
    | (Window & { Intl?: typeof Intl })
    | null;
  const I = view?.Intl ?? Intl;
  const fmt = new I.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  });
  for (const t of times) {
    // A `<time>` carries its instant in `datetime`; a time inside a sentence is a marked value that carries it.
    const at = Date.parse(
      t.getAttribute("datetime") ?? utcText(t.getAttribute("data-time") ?? ""),
    );
    if (Number.isNaN(at)) continue;
    // The time's words stay a marked value: the zone changes its text, not its source.
    (t.querySelector("data[data-src]") ?? t).textContent = fmt.format(
      new Date(at),
    );
  }
  const note = container.querySelector('[data-history="times"]');
  const words =
    isObj(overlay) && isObj(overlay["entries"])
      ? overlay["entries"]["card.footer.local"]
      : undefined;
  if (note) {
    // The sentence stays the pack word it is: its key is on the node.
    const word = container.ownerDocument.createElement("data");
    word.setAttribute("data-src", "pack");
    word.setAttribute("data-key", "card.footer.local");
    word.textContent =
      typeof words === "string" ? words : (BASE["card.footer.local"] ?? "");
    note.replaceChildren(word);
  }
}

/**
 * The shared section's stylesheet as History inserts it: only inside History's own fold (a bundle module page keeps
 * its core's section as it is), colours and radii from the kit's tokens (#713), and without the rules for an opened
 * record's anatomy, which a page with no record bytes never draws.
 */
function historyTechnicalCss(css: string): string {
  const scope = ".cvh-technical>.td";
  const scoped = (rule: string): string => {
    const open = rule.indexOf("{");
    const selectors = rule
      .slice(0, open)
      .trim()
      .split(",")
      .map((selector) =>
        /^\.td(?![-\w])/u.test(selector)
          ? `${scope}${selector.slice(".td".length)}`
          : `${scope} ${selector}`,
      );
    return `${selectors.join(",")}${rule.slice(open)}`;
  };
  const rules =
    css
      .replace(/\/\*[\s\S]*?\*\//gu, "")
      .match(/@media[^{]*\{(?:[^{}]*\{[^{}]*\})*\}|[^{}@]+\{[^{}]*\}/gu) ?? [];
  return (
    rules
      .filter((rule) => !rule.includes(".cv-record-body"))
      .map((rule) => {
        const text = rule.trim();
        if (!text.startsWith("@media")) return scoped(text);
        const open = text.indexOf("{");
        const inner =
          text.slice(open + 1, -1).match(/[^{}]+\{[^{}]*\}/gu) ?? [];
        return `${text.slice(0, open)}{${inner.map(scoped).join("")}}`;
      })
      .join("")
      .replace(/var\((--l3-[a-z-]+),#[0-9a-f]+\)/gu, "var($1)")
      .replace(
        /color:#2e7d5b;color:light-dark\(#2e7d5b,#7fd8a2\)/gu,
        "color:var(--cv-color-positive-fg)",
      )
      .replace(
        /color:#b5462f;color:light-dark\(#b5462f,#ff9a92\)/gu,
        "color:var(--cv-color-negative-fg)",
      )
      .replace(/#8e8e93/gu, "var(--cv-color-text-muted)")
      .replace(/#1d1d1f/gu, "var(--cv-color-accent)")
      .replace(/#fff\b/gu, "var(--cv-color-surface)")
      .replace(/border-radius:99px/gu, "border-radius:var(--cv-radius-pill)")
      .replace(/border-radius:1[02]px/gu, "border-radius:var(--cv-radius-card)")
      // The receipts' px sizes, as rem here: a History page follows the reader's root font size (#1370).
      .replace(
        /(font(?:-size)?:\s*(?:\d{3}\s+)?)(\d+(?:\.\d+)?)px/gu,
        (_, head: string, px: string) => `${head}${Number(px) / 16}rem`,
      )
  );
}

/** The view's stylesheet: one column under 900px, two above, print, and a dark palette (with its own background) on a dark screen. */
export const historyViewStyles = `${HISTORY_TOKENS_CSS}${historyTechnicalCss(TECHNICAL_DETAILS_CSS)}.cvh-rung-link{display:block;grid-column:2/-1;font-size:0.75rem}[data-check-row] .cvh-trust-sub,.cvh-technical [data-reported]{overflow-wrap:anywhere;min-width:0}.cv-history .cvh-technical{--l3-line:var(--cv-color-border);--l3-sunken:var(--cv-color-surface-sunken);--l3-muted:var(--cv-color-text-muted);--l3-ok:var(--cv-color-positive-fg);--l3-ok-bg:var(--cv-color-positive-bg);--l3-bad:var(--cv-color-negative-fg);--l3-bad-bg:var(--cv-color-negative-bg);--l3-neutral-bg:var(--cv-color-neutral-bg);--l3-caution:var(--cv-color-caution-fg);--l3-caution-bg:var(--cv-color-caution-bg)}.cv-history .cvh-technical{min-width:0}.cv-history:not([data-layout=card]) .cvh-technical{padding-inline:0}.cvh-deal-ids>.cvh-id{display:inline-block;margin-right:.6em}.cv-history .cvh-technical .td-rb code{overflow-wrap:anywhere;word-break:break-all}.cv-history .cvh-technical .td-foot{grid-template-columns:auto minmax(0,1fr)}.cv-history .cvh-technical .td-foot dd{min-width:0;overflow-wrap:anywhere}.cv-history .cvh-technical .td-foot code{overflow-wrap:anywhere;word-break:break-all}.cv-history .cvh-technical .td{display:grid;grid-template-columns:minmax(0,1fr)}.cv-history .cvh-technical .td h3.td-h{color:var(--cv-color-text-muted)}.cv-history .cvh-technical .td summary{font-weight:400;color:inherit}.cv-history .cvh-technical .td :is(.l3-note,[data-reported],.cvh-unchecked){font-size:0.8125rem}.cv-history{--cvh-ink:var(--cv-color-text);--cvh-slate:var(--cv-color-text-muted);--cvh-line:var(--cv-color-border);--cvh-cream:var(--cv-color-surface-sunken);--cvh-navy:var(--cv-color-accent);--cvh-ok:var(--cv-color-positive-fg);--cvh-bad:var(--cv-color-negative-fg);font:1rem/1.45 system-ui,sans-serif;color:var(--cvh-ink);max-width:1120px;margin:0 auto;padding:16px;display:grid;gap:16px}
.cv-history h1{font-size:1.375rem;margin:0}.cv-history h2{font-size:0.9375rem;margin:0 0 8px;color:var(--cvh-navy)}
.cvh-header p{margin:4px 0}.cvh-badge{display:inline-block;border:1px solid var(--cvh-line);border-radius:6px;padding:2px 8px;font-size:0.75rem;font-weight:700;letter-spacing:.02em}
.cvh-badge[data-audience=private]{background:var(--cv-color-caution-bg);border-color:var(--cv-color-action-bg)}.cvh-built,.cvh-note,.cvh-unchecked{color:var(--cvh-slate);font-size:0.8125rem}
.cvh-hero-line{font-size:1.25rem;font-weight:700;margin:0}.cvh-hero-note{margin:6px 0 0;color:var(--cvh-slate)}.cvh-hero-note[data-warning]{color:var(--cvh-bad)}
.cvh-chips{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}.cvh-chip{background:var(--cvh-cream);border-radius:999px;padding:3px 10px;font-size:0.8125rem}
.cvh-rows{list-style:none;padding:0;margin:0}.cvh-row{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:10px 12px;margin:0 0 10px}
.cvh-row p{margin:0 0 4px}.cvh-row-title{font-weight:700}.cvh-row-detail{color:var(--cvh-slate);font-size:0.875rem;overflow-wrap:anywhere}
.cvh-proof summary{cursor:pointer;font-size:0.8125rem;color:var(--cvh-slate)}.cvh-proof code{font-size:0.75rem;word-break:break-all}
.cvh-stamps{list-style:none;padding:0;margin:8px 0 0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-seal-slot{border:2px solid var(--cvh-navy);border-radius:999px;padding:2px 10px;font-size:0.75rem;color:var(--cvh-navy)}
.cvh-seal-slot[data-filled=no]{border-style:dotted;border-color:var(--cv-color-text-muted);color:var(--cvh-slate)}
.cvh-stamp{flex:1 1 104px;max-width:140px;min-width:0;display:flex;flex-direction:column;align-items:center;gap:6px;text-align:center;font-size:0.8125rem;color:var(--cvh-slate)}
.cvh-stamp-disc{box-sizing:border-box;width:104px;height:104px;border:3px dashed var(--cv-color-text-muted);border-radius:50%;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:6px;color:var(--cvh-slate)}
.cvh-stamp[data-shape=filled] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);background:var(--cv-color-positive-bg);color:var(--cvh-ok)}
.cvh-stamp[data-shape=partial] .cvh-stamp-disc,.cvh-stamp[data-shape=reported] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);color:var(--cvh-ok)}
.cvh-stamp[data-shape=failed] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-bad);background:var(--cv-color-negative-bg);color:var(--cvh-bad)}
.cvh-stamp-mark{font-size:1.25rem;font-weight:700;line-height:1;min-height:20px}.cvh-stamp[data-shape=filled] .cvh-stamp-mark::before{content:"\\2713"}.cvh-stamp[data-shape=partial] .cvh-stamp-mark::before,.cvh-stamp[data-shape=reported] .cvh-stamp-mark::before{content:"\\25D0"}.cvh-stamp[data-shape=failed] .cvh-stamp-mark::before{content:"\\2717"}.cvh-stamp-name{font-weight:800;font-size:0.75rem;line-height:1.2;overflow-wrap:normal;word-break:normal;hyphens:none}.cvh-stamp-line{margin:0;overflow-wrap:anywhere}
.cvh-shared-stamp{display:inline-flex;align-items:center;justify-content:center;width:104px;height:104px;box-sizing:border-box;border:3px solid var(--cvh-navy);border-radius:50%;color:var(--cvh-navy);transform:rotate(-8deg);font-size:0.75rem;font-weight:800;letter-spacing:.4px}
.cvh-callout,.cvh-shares,.cvh-seal,.cvh-periods{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:12px}
.cvh-callout{background:var(--cvh-cream)}.cvh-callout p,.cvh-seal p{margin:0 0 6px}.cvh-shares ul,.cvh-periods ul{margin:0;padding-left:18px}
.cvh-seal-title{font-weight:700}.cvh-checked summary{cursor:pointer;font-weight:700;color:var(--cvh-navy)}
.cvh-check[data-status=fail]{color:var(--cvh-bad)}.cvh-check[data-status=pass]{color:var(--cvh-ok)}
.cvh-main,.cvh-side{display:grid;gap:16px;align-content:start}.cv-history [data-block]{display:contents}.cvh-refused{border:1px solid var(--cvh-bad);color:var(--cvh-bad);padding:8px 12px;border-radius:8px}

.cvh-card .cvh-header{display:flex;flex-wrap:wrap;gap:8px 16px;align-items:center;justify-content:space-between}.cvh-tags{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:0}
.cvh-tag{border-radius:999px;padding:2px 10px;font-size:0.8125rem;background:var(--cv-color-neutral-bg);color:var(--cv-color-neutral-fg)}.cvh-tag[data-audience=private]{background:var(--cv-color-caution-bg);color:var(--cv-color-caution-fg)}
.cvh-button{display:inline-block;border-radius:var(--cv-radius-pill);padding:6px 12px;font-weight:600;text-decoration:none;background:var(--cv-color-info-bg);color:var(--cv-color-info-fg)}
.cvh-card .cvh-hero,.cvh-panel,.cvh-card .cvh-row{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:14px 16px}
.cvh-card .cvh-hero-line{font-size:1.5rem;line-height:1.25}.cvh-card .cvh-row{border-radius:var(--cv-radius-card)}.cvh-card .cvh-row[data-deal-state=not_as_agreed]{border-color:var(--cv-color-negative-fg);border-width:2px}
.cvh-hero:has(>.cvh-hero-text){display:flex;gap:12px;align-items:center}.cvh-hero-text{display:grid;gap:4px}.cvh-pills{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}.cvh-pill{border:1px solid var(--cvh-line);border-radius:999px;padding:2px 10px;font-size:0.8125rem}.cvh-pill[data-state=failed]{border-color:var(--cvh-bad);color:var(--cvh-bad)}.cvh-trust-rows{list-style:none;padding:0;margin:0 0 8px;display:grid;gap:4px}.cvh-closing{margin:0;color:var(--cvh-slate);font-size:0.875rem}.cvh-trust-block{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:12px}
.cvh-asof{grid-column:1/-1;margin:0;color:var(--cvh-slate);font-size:0.875rem}
.cvh-tiles{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.cvh-tile{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:10px 12px;display:grid;gap:2px}.cvh-tile-n{font-size:1.5rem;font-weight:700}.cvh-tile-label{font-size:0.8125rem;color:var(--cvh-slate)}.cvh-tiles>.cvh-tile:last-child:nth-child(odd){grid-column:1/-1}
.cvh-badges{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}.cvh-badge-item{border:1px solid var(--cvh-line);border-radius:999px;padding:3px 12px;font-size:0.8125rem}.cvh-badge-item[data-state=passed]{border-color:var(--cvh-ok);color:var(--cvh-ok)}.cvh-badge-item[data-state=failed]{border-color:var(--cvh-bad);color:var(--cvh-bad)}
.cvh-trust-line{display:flex;gap:8px;align-items:center;margin:0 0 8px;font-size:0.875rem;color:var(--cvh-slate)}.cvh-trust-glyph{flex:none}.cvh-deal-when .cvh-trust-glyph{margin-right:6px;vertical-align:middle}.cvh-row-head{display:flex;gap:12px;align-items:flex-start}.cvh-seal-art{flex:none}.cvh-row-item{font-weight:600}.cvh-row-line{font-size:1.0625rem}
.cvh-panel p{margin:0 0 8px}.cvh-panel ul{margin:0;padding-left:18px}.cvh-proof-list{list-style:none;padding:0!important;display:grid;gap:8px}
.cvh-proof-row{display:grid;grid-template-columns:20px minmax(0,1fr);gap:8px}.cvh-proof-row span span{display:block}.cvh-mark{font-weight:700;text-align:center}
.cvh-mark[data-status=pass]{color:var(--cvh-ok)}.cvh-mark[data-status=fail]{color:var(--cvh-bad)}.cvh-code{display:block;font-size:0.75rem;color:var(--cvh-slate)}
.cvh-sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.cvh-card .cvh-check{background:var(--cvh-cream);border-radius:8px;padding:10px 12px;margin-top:12px}.cvh-check-title{font-weight:700}
.cvh-command{margin:0 0 8px;white-space:pre-wrap;overflow-wrap:anywhere;font:0.8125rem ui-monospace,Menlo,monospace}
.cvh-wide{display:grid;gap:12px}.cvh-technical summary{cursor:pointer;font-weight:700;color:var(--cvh-navy)}.cvh-technical dd{margin:0 0 8px;overflow-wrap:anywhere}.cvh-id{display:block}
.cvh-footer{font-size:0.8125rem;color:var(--cvh-slate)}.cvh-footer p{margin:0 0 4px}.cvh-link{color:var(--cvh-navy);font-weight:600}
.cvh-outcome{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:16px;display:grid;gap:12px}.cvh-outcome .cvh-hero{display:flex;gap:12px;align-items:center}.cvh-outcome .cvh-seal-art{width:56px;height:56px;flex:none}.cvh-outcome .cvh-hero-line{font-size:1.5rem;line-height:1.2}.cvh-outcome .cvh-hero-line[data-state=against]{color:var(--cvh-bad)}.cvh-why{margin:0;color:var(--cvh-slate)}.cvh-cap{margin:4px 0 0;font-size:0.875rem;color:var(--cvh-slate)}.cvh-outcome .cvh-badge-item .cvh-stamp-state{padding:0 8px;text-wrap:balance}
.cvh-outcome .cvh-tiles{grid-template-columns:repeat(2,minmax(0,1fr))}.cvh-tile-note{font-size:0.75rem;color:var(--cvh-slate)}
.cvh-outcome .cvh-badges{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-deals .cvh-deal{border:1px solid var(--cvh-line);border-left-width:4px;border-radius:var(--cv-radius-card);padding:10px 12px;margin:0 0 10px;background:var(--cv-color-surface)}.cvh-deal[data-result=ruled_not_met],.cvh-deal[data-result=not_met]{border-left-color:var(--cvh-bad)}.cvh-deal[data-result=met]{border-left-color:var(--cvh-ok)}
.cvh-deal-meta{margin:0;font-size:0.8125rem;color:var(--cvh-slate)}.cvh-deal-what{margin:2px 0 0;font-weight:700}.cvh-deal[data-result=ruled_not_met] .cvh-deal-what,.cvh-deal[data-result=not_met] .cvh-deal-what{color:var(--cvh-bad)}.cvh-deal-detail,.cvh-deal-more{margin:2px 0 0;font-size:0.875rem;color:var(--cvh-slate)}.cvh-deal-open>summary,.cvh-raw>summary{cursor:pointer;list-style:none}.cvh-deal-open>summary::-webkit-details-marker,.cvh-raw>summary::-webkit-details-marker{display:none}.cvh-deal-open>summary::after,.cvh-raw>summary::after{content:"\\203A";content:"\\203A" / "";display:inline-block;margin-left:6px;color:var(--cvh-slate)}.cvh-deal-open[open]>summary::after,.cvh-raw[open]>summary::after{transform:rotate(90deg)}.cvh-raw>summary{font-size:0.75rem;color:var(--cvh-slate)}.cvh-raw code{overflow-wrap:anywhere}
.cvh-signer{font-size:0.8125rem;color:var(--cvh-slate)}
.cvh-panel,.cvh-outcome,.cvh-deals .cvh-deal{box-shadow:var(--cv-shadow-card)}
.cv-history summary{list-style:none;cursor:pointer}.cv-history summary::-webkit-details-marker{display:none}
.cvh-proof>summary::after,.cvh-technical>summary::after,.cvh-checked>summary::after{content:"\\203A";content:"\\203A" / "";color:var(--cvh-slate);font-size:1.25rem;line-height:1;margin-left:8px}
.cvh-proof>summary,.cvh-technical>summary,.cvh-checked>summary{display:flex;align-items:center;justify-content:space-between;gap:8px}
.cv-history details[open]>summary::after{transform:rotate(90deg)}
.cvh-link{text-decoration:underline}.cvh-link::after{content:"\\00a0\\2192";content:"\\00a0\\2192" / ""}
.cv-history a:focus-visible,.cv-history button:focus-visible,.cv-history summary:focus-visible{outline:none;box-shadow:var(--cv-focus-ring);border-radius:var(--cv-radius-chip)}
.cvh-sample-tag{white-space:nowrap;border:1px solid var(--cvh-line);border-radius:999px;padding:0 8px;font-size:0.75rem;color:var(--cvh-slate)}
.cvh-tally{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}
.cvh-tally .cvh-pill[data-state][data-zero]{border-color:var(--cvh-line);color:var(--cvh-slate)}
.cvh-seller{display:grid;gap:2px}.cvh-seller-name{margin:0;font-weight:700}.cvh-seller-site{margin:0;font-size:0.8125rem;color:var(--cvh-slate);overflow-wrap:anywhere}.cvh-deal-side{margin:2px 0 0;font-size:0.8125rem;color:var(--cvh-slate)}.cvh-share{display:grid;gap:6px}.cvh-share-button{display:block;text-align:center;padding:13px;border-radius:var(--cv-radius-pill);background:var(--cv-color-action-bg);color:var(--cv-color-action-fg);font-weight:700;text-decoration:none}.cvh-share .cvh-note{margin:0;text-align:center}
.cvh-deal[data-result=ruled_for_holder]{border-left-color:var(--cv-color-judged-fg)}
.cvh-trust-rows li{display:grid;gap:1px}.cvh-trust-rows>li>.cvh-check-text{grid-column:2/-1;min-width:0}.cvh-trust-rows li[data-status]{color:var(--cvh-ink)}.cvh-trust-title{font-weight:600}.cvh-trust-sub{font-size:0.8125rem;color:var(--cvh-slate)}.cvh-trust-rows li[data-state=passed] .cvh-trust-sub{color:var(--cvh-ok)}.cvh-trust-rows li[data-state=failed] .cvh-trust-sub{color:var(--cvh-bad)}
@media screen and (prefers-color-scheme:dark){.cv-history{background:var(--cv-color-surface);color-scheme:dark}}
@media (max-width:360px){.cv-history .cvh-stamp-name{font-size:min(0.75rem,3.75vw)}}
@media (min-width:900px){.cv-history{grid-template-columns:minmax(0,3fr) minmax(0,2fr)}.cvh-header{grid-column:1/-1}.cvh-wide{grid-column:1/-1}}
/* The v3 owner page (#713 step 8): one narrow centred column on paper edge to edge, a header of title then tag and time, the outcome as one centred card with its seal at 96 px, the three stamps as big circles on a line, one card per deal with a 44 px seal, the sample deals as one chevron card. */
.cv-history:is([data-layout=deals],[data-layout=card]){max-width:none;margin:0;padding:16px 16px 32px;box-sizing:border-box;min-height:100vh;display:grid;grid-template-columns:minmax(0,480px);justify-content:center;align-content:start;background:var(--cv-color-paper)}
.cv-history:is([data-layout=deals],[data-layout=card]) :is(.cvh-header,.cvh-wide,.cvh-main){grid-column:auto}
/* The v3 Checks card (#713 step 8b): one card holding a neutral strip, one legend line, plain rows with the mark on the left and the count on the right, the closing paragraph and Technical details as a chevron row. */
:is([data-layout=deals],[data-layout=card]) .cvh-trust-block{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card);padding:18px 16px 6px}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block>h2{margin:0 0 12px;font-size:1.125rem}.cvh-tally.cvh-ran{list-style:none;display:flex;flex-wrap:wrap;gap:0 6px}.cvh-tally.cvh-ran .cvh-pill{border:0;padding:0;font-size:inherit;color:inherit}.cvh-fact{margin:0 0 8px;font-size:0.8125rem;color:var(--cvh-slate)}.cvh-ran{margin:0 0 8px;border:1.5px solid var(--cv-color-text);border-radius:var(--cv-radius-pill);padding:8px 16px;font-weight:600;font-size:0.875rem;background:var(--cv-color-surface)}.cvh-legend{margin:0 0 4px;font:0.75rem ui-monospace,SFMono-Regular,Menlo,monospace;color:var(--cvh-slate)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows{gap:0;margin:0}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li{display:grid;grid-template-columns:1.25rem minmax(0,1fr) auto;column-gap:10px;align-items:baseline;padding:12px 0;border-top:1px solid var(--cvh-line)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li::before{grid-column:1;grid-row:1/span 3;font-size:0.875rem;color:var(--cvh-slate);content:"\\25CB";content:"\\25CB" / ""}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-fact=none]::before{content:"";content:"" / ""}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=passed]::before{content:"\\2713";content:"\\2713" / "";color:var(--cv-color-positive-fg)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=reported]::before{content:"\\25D0";content:"\\25D0" / "";color:var(--cv-color-text)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=failed]::before{content:"\\2717";content:"\\2717" / "";color:var(--cv-color-negative-fg)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-title{grid-column:2;font-weight:600}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-sub{grid-column:3;text-align:right;font:0.75rem ui-monospace,SFMono-Regular,Menlo,monospace;max-width:16rem}@media (max-width:480px){:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-sub{grid-column:2;text-align:left;max-width:none}}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block .cvh-closing{border-top:1px solid var(--cvh-line);padding:12px 0;font-size:0.8125rem}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block .cvh-records{margin:0;border-top:1px solid var(--cvh-line);padding:12px 0}
/* The card page (#713 step 8b): the outcome as 8a's centred card; the SHARED mark a small chip beside the tag; Download a text link; the sample count one quiet line. */
.cv-history[data-layout=card] .cvh-main{display:grid;gap:12px;min-width:0}.cvh-checks .cvh-trust-block,.cvh-checks .cvh-callout{border:0;border-top:1px solid var(--cvh-line);border-radius:0;box-shadow:none;background:transparent;padding:12px 0;margin:0}.cvh-checks .cvh-trust-block>h2{display:none}.cvh-checks .cvh-callout>h2{font-size:0.875rem;margin:0 0 4px}.cvh-checks .cvh-callout ul{margin:0;padding-left:18px;font-size:0.8125rem;color:var(--cvh-slate)}.cvh-checks .cvh-technical{border-top:1px solid var(--cvh-line);padding:12px 0;margin:0}.cv-history[data-layout=card] .cvh-outcome{display:grid;gap:12px;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);background:var(--cv-color-surface);box-shadow:var(--cv-shadow-card);padding:20px 16px}.cv-history[data-layout=card] .cvh-outcome>.cvh-hero{border:0;box-shadow:none;background:transparent;padding:0;margin:0;display:grid;justify-items:center;text-align:center}.cv-history[data-layout=card] .cvh-tags{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px;margin:4px 0 0}@media (min-width:560px){.cv-history[data-layout=card] .cvh-header{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;gap:4px 16px}.cv-history[data-layout=card] .cvh-header .cvh-tags{margin:0;justify-content:flex-end}}.cv-history[data-layout=card] .cvh-shared-stamp{width:auto;height:auto;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-pill);padding:2px 10px;font-size:0.6875rem;letter-spacing:.12em;transform:none;box-shadow:none}.cv-history[data-layout=card] .cvh-button{background:none;border:0;padding:0;color:var(--cv-color-link);text-decoration:underline;font-size:0.8125rem;font-weight:400}.cv-history[data-layout=card] .cvh-stamp-name::after{content:none}.cv-history[data-layout=card] .cvh-outcome .cvh-tiles{gap:1px;background:var(--cvh-line)}.cv-history[data-layout=card] .cvh-outcome .cvh-tile{background:var(--cv-color-surface)}.cv-history[data-layout=card] .cvh-outcome .cvh-tile+.cvh-tile{border-left:0}
.cvh-header-side{display:block;text-align:left;color:var(--cvh-slate);font-size:0.8125rem}.cvh-header-side p{display:inline;margin:0}.cvh-header-side .cvh-badge+.cvh-asof::before{content:" · "}.cvh-header-side .cvh-badge{border:0;background:none;padding:0;border-radius:0;font-size:0.8125rem;font-weight:400;color:var(--cvh-slate)}
.cvh-outcome{text-align:center;justify-items:center}.cvh-outcome .cvh-hero{flex-direction:column;text-align:center}.cvh-outcome .cvh-hero-text{justify-items:center}.cvh-outcome .cvh-seal-art{width:96px;height:96px}.cvh-outcome .cvh-tiles{width:100%;text-align:left}
.cvh-outcome .cvh-tiles{gap:0;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);overflow:hidden}.cvh-outcome .cvh-tile{border:0;border-radius:0;background:transparent;box-shadow:none;padding:12px 14px}.cvh-outcome .cvh-tile+.cvh-tile{border-left:1px solid var(--cvh-line)}
.cv-history[data-layout=deals] .cvh-outcome .cvh-tile:nth-child(odd){border-left:0}.cv-history[data-layout=deals] .cvh-outcome .cvh-tile:nth-child(n+3){border-top:1px solid var(--cvh-line)}.cv-history[data-layout=deals] .cvh-outcome .cvh-tile:last-child:nth-child(odd){grid-column:1/-1}
/* A tile's rows start at its top, so the values of two tiles of one row share a baseline whatever the notes under them take (#1424). */
.cv-history[data-layout=deals] .cvh-outcome .cvh-tile{align-content:start}
.cvh-backed{margin:6px 0 0;font:600 0.6875rem ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:.14em;text-transform:uppercase;color:var(--cvh-slate);text-align:center}
.cvh-outcome .cvh-badges{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:0;width:100%}
.cvh-outcome .cvh-badge-item{grid-row:span 3;grid-template-rows:subgrid;border:0;border-radius:0;padding:0;display:grid;justify-items:center;align-content:start;gap:2px;text-align:center;font-size:0.8125rem;color:inherit;position:relative}
.cvh-outcome .cvh-badge-item::before{content:"";display:grid;place-items:center;width:56px;height:56px;border-radius:50%;box-sizing:border-box;border:2.5px dashed var(--cvh-line);background:var(--cv-color-surface);position:relative;z-index:1;font-size:1.25rem;font-weight:700;line-height:1;margin-bottom:6px}
.cvh-outcome .cvh-badge-item::after{content:"";position:absolute;top:27px;right:50%;width:100%;border-top:2px dashed var(--cvh-line);z-index:0}.cvh-outcome .cvh-badge-item:first-child::after{display:none}.cvh-outcome .cvh-badge-joined::after{border-top-style:solid;border-top-color:var(--cv-color-text)}
.cvh-outcome .cvh-badge-item[data-state=passed]::before{content:"\\2713";border:2.5px solid var(--cv-color-positive-fg);background:var(--cv-color-positive-bg);color:var(--cv-color-positive-fg)}.cvh-outcome .cvh-badge-item[data-state=reported]::before{content:"\\25D0";border:2.5px solid var(--cv-color-text);color:var(--cv-color-text-muted)}.cvh-outcome .cvh-badge-item[data-state=failed]::before{content:"\\2717";border:2.5px solid var(--cv-color-negative-fg);background:var(--cv-color-negative-bg);color:var(--cv-color-negative-fg)}
.cvh-stamp-name{display:block;color:inherit;text-decoration:none;font-weight:600}.cvh-stamp-name::after{content:"\\00a0\\203A";content:"\\00a0\\203A" / ""}.cvh-outcome .cvh-badge-item .cvh-stamp-name::before{content:"";position:absolute;left:50%;top:9px;width:38px;height:38px;margin-left:-19px;border-radius:50%;z-index:1;pointer-events:none;background:repeating-conic-gradient(var(--cvh-line) 0 8deg,transparent 8deg 16deg);-webkit-mask:radial-gradient(circle,transparent 0 17px,var(--cv-color-text) 17.5px 19px,transparent 19.5px);mask:radial-gradient(circle,transparent 0 17px,var(--cv-color-text) 17.5px 19px,transparent 19.5px)}.cvh-badge-item[data-state=passed] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-positive-fg) 0 8deg,transparent 8deg 16deg)}.cvh-badge-item[data-state=failed] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-negative-fg) 0 8deg,transparent 8deg 16deg)}.cvh-badge-item[data-state=reported] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-text) 0 8deg,transparent 8deg 16deg)}.cvh-stamp-state{display:block;color:var(--cvh-slate);font-size:0.75rem}.cvh-frac{white-space:nowrap}
/* A deal row's three stamps in the v3 form (#713 step 8b): a small circle mark with the name beside it and what its check found under the name, the three on one line and wrapping where they do not fit, not the 104 px discs the Backed by row keeps. */
.cvh-row .cvh-stamps{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px;margin:8px 0 0}
.cvh-row .cvh-stamp{display:contents}
.cvh-row .cvh-stamp .cvh-stamp-disc{order:1;display:inline-flex;flex-direction:row;align-items:center;gap:4px;width:auto;height:auto;border:0;border-radius:0;background:none;padding:0}
.cvh-row .cvh-stamp-mark{box-sizing:border-box;width:18px;height:18px;min-height:0;border:2px dashed var(--cv-color-text-muted);border-radius:50%;display:flex;align-items:center;justify-content:center;font-size:0.6875rem;color:var(--cvh-slate);flex:none}
.cvh-row .cvh-stamp[data-shape=filled] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-ok);background:var(--cv-color-positive-bg);color:var(--cvh-ok)}
.cvh-row .cvh-stamp[data-shape=partial] .cvh-stamp-mark,.cvh-row .cvh-stamp[data-shape=reported] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-ok);color:var(--cvh-ok)}
.cvh-row .cvh-stamp[data-shape=failed] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-bad);background:var(--cv-color-negative-bg);color:var(--cvh-bad)}
.cvh-row .cvh-stamp-name{text-align:left;font-size:0.8125rem;font-weight:700;color:var(--cv-color-text)}
.cvh-row .cvh-stamp-name::after{content:none}
.cvh-row .cvh-stamp-line{order:2;flex:0 0 100%;text-align:left;color:var(--cvh-slate);font-size:0.8125rem}
.cvh-deals .cvh-deal{border-left-width:1px}.cvh-deals .cvh-deal:has(>.cvh-seal-art){display:grid;grid-template-columns:44px minmax(0,1fr);column-gap:12px}.cvh-deals .cvh-deal>.cvh-seal-art{grid-row:1/span 6;width:44px;height:44px}.cvh-deals .cvh-deal:has(>.cvh-seal-art)>:not(.cvh-seal-art){grid-column:2}
.cvh-deal-meta{display:flex;justify-content:space-between;align-items:baseline;gap:2px 8px}.cvh-deal-when{min-width:0;overflow-wrap:anywhere}.cvh-deal-amount{flex:none;max-width:45%;overflow-wrap:anywhere;text-align:right;margin-left:auto;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:0.75rem}.cvh-sep{display:none}.cvh-deal-with{font-weight:600}
.cvh-deal[data-result^=ruled] .cvh-deal-what{color:var(--cvh-bad)}.cvh-deal[data-sample] .cvh-deal-what{color:var(--cvh-slate);font-weight:400}.cvh-sample-rows .cvh-deal{box-shadow:none;background:transparent}
.cvh-samples{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);background:var(--cv-color-surface);box-shadow:var(--cv-shadow-card);padding:10px 12px;margin-top:12px}.cvh-samples>summary{display:flex;align-items:center;justify-content:space-between;gap:8px;color:var(--cvh-slate)}.cvh-samples>summary::after{content:"\\203A";content:"\\203A" / "";font-size:1.25rem;line-height:1;margin-left:8px}.cvh-samples[open]>summary::after{transform:rotate(90deg)}.cvh-sample-rows{margin-top:10px}
@media (min-width:560px){.cv-history[data-layout=deals] .cvh-header:has(>.cvh-header-side){display:grid;grid-template-columns:minmax(0,max-content) minmax(12rem,1fr);align-items:baseline;gap:4px 16px}.cv-history[data-layout=deals] .cvh-header>*{grid-column:1/-1;min-width:0}.cv-history[data-layout=deals] .cvh-header>.cvh-title{grid-column:1;grid-row:1;overflow-wrap:anywhere}.cv-history[data-layout=deals] .cvh-header>.cvh-header-side{grid-column:2;grid-row:1;max-width:none;text-align:right}.cv-history[data-layout=deals] .cvh-header>.cvh-button{justify-self:end}}
.cv-history[data-layout=deals] .cvh-rows-block{display:grid;grid-template-columns:auto minmax(0,1fr);gap:0 12px;align-items:baseline}.cv-history[data-layout=deals] .cvh-rows-block>h2{grid-column:1}.cv-history[data-layout=deals] .cvh-rows-block>.cvh-note:first-of-type{grid-column:2;text-align:right;font-size:0.75rem;margin:0}.cv-history[data-layout=deals] .cvh-rows-block>ol,.cv-history[data-layout=deals] .cvh-rows-block>details{grid-column:1/-1}
/* The owner page draws its headings and numbers in the mono face, as the v3 targets do (#713 step 8b). */
.cv-history[data-layout=deals] .cvh-deal{border-left-color:var(--cvh-line)}
.cv-history[data-layout=deals]{grid-template-columns:minmax(0,600px);--cvh-mono:ui-monospace,"SF Mono",SFMono-Regular,Menlo,monospace}.cv-history[data-layout=deals] :is(h1,h2,h3,h4,.cvh-tile-n,.cvh-hero-line){font-family:var(--cvh-mono);font-weight:600}
.cv-history[data-layout=deals] .cvh-seller{display:block;margin:0}.cv-history[data-layout=deals] .cvh-seller p{display:inline;margin:0;font-size:0.75rem;font-weight:400;color:var(--cvh-slate)}.cv-history[data-layout=deals] .cvh-seller-name::after{content:" · "}
.cv-history[data-layout=deals] .cvh-share{display:flex;flex-wrap:wrap;align-items:center;gap:6px 12px}.cv-history[data-layout=deals] .cvh-share-button{display:inline-block;padding:7px 18px;font-size:0.875rem}.cv-history[data-layout=deals] .cvh-share .cvh-note{text-align:left;font-size:0.75rem;flex:1 1 14rem}
.cvh-samples>summary.cvh-samples-head{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:2px 8px;align-items:baseline}.cvh-samples-title{grid-column:1;font-weight:600;color:var(--cv-color-text)}.cvh-samples-sub{grid-column:1;font-size:0.75rem;color:var(--cvh-slate)}.cvh-samples>summary::after{grid-column:2;grid-row:1/span 2;align-self:center}
/* The card page built on the v3 target's structure (targets-v3/kestrel-history.html; #713 step 8b): a 600 px column, the mono face for headings, numbers and labels, the header on one row, label-over-value tiles on hairlines, the Backed by row, and one Checks card. */
.cv-history[data-layout=card]{grid-template-columns:minmax(0,600px);padding:20px 16px 64px;row-gap:12px;--cvh-mono:ui-monospace,"SF Mono",SFMono-Regular,Menlo,monospace;color:var(--cv-color-text)}[data-layout=card] :is(h1,h2,h3,h4){font-family:var(--cvh-mono);font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-top{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:4px 12px;padding:4px 4px 0}[data-layout=card] .cvh-top .cvh-header{display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 10px;margin:0;padding:0;border:0}[data-layout=card] .cvh-top .cvh-title{font-size:1.25rem;margin:0;overflow-wrap:anywhere}.cv-history [data-ptr^="input:/holder/"]{unicode-bidi:isolate}[data-layout=card] .cvh-top .cvh-tags{margin:0;gap:4px 8px;font-size:0.75rem}[data-layout=card] .cvh-top .cvh-tag{background:none;border:0;padding:0;font-size:0.75rem;color:var(--cvh-slate)}[data-layout=card] .cvh-top .cvh-asof{margin:0;font-size:0.75rem;color:var(--cvh-slate)}[data-layout=card] .cvh-outcome{padding:28px 24px 24px;gap:22px;border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card)}[data-layout=card] .cvh-outcome .cvh-mood-words{margin:0;font-size:0.9375rem;font-weight:600;text-align:center;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-hero-line{font-family:var(--cvh-mono);font-size:1.4375rem;line-height:1.25;font-weight:600;text-wrap:balance;text-align:center;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-hero-line[data-outcome="not met"]{color:var(--cv-color-negative-fg)}[data-layout=card] .cvh-outcome .cvh-tiles{grid-template-columns:repeat(2,minmax(0,1fr));border:1px solid var(--cvh-line);border-radius:8px}[data-layout=card] .cvh-outcome .cvh-tile{display:flex;flex-direction:column-reverse;justify-content:flex-end;gap:2px;padding:12px 14px;min-height:0}[data-layout=card] .cvh-outcome .cvh-tile-n{font-family:var(--cvh-mono);font-size:1.0625rem;font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-tile-label{font-size:0.75rem;color:var(--cvh-slate)}[data-layout=card] .cvh-backed{font:600 0.6875rem var(--cvh-mono);letter-spacing:.14em;text-transform:uppercase;color:var(--cvh-slate);text-align:center;margin:0}[data-layout=card] .cvh-outcome .cvh-badge-item{font-size:0.84375rem}[data-layout=card] .cvh-outcome .cvh-stamp-name{font-weight:500}[data-layout=card] .cvh-outcome .cvh-stamp-state{font-size:0.75rem}[data-layout=card] .cvh-checks{padding:0;overflow:hidden;border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card)}[data-layout=card] .cvh-checks>h2{font-size:1.0625rem;margin:0;padding:20px 24px 10px}[data-layout=card] .cvh-checks>.cvh-trust-line{padding:0 24px}[data-layout=card] .cvh-checks>.cvh-ran{margin:0 24px 10px;border:2.5px solid var(--cv-color-accent);padding:10px 14px;font-size:0.84375rem;font-weight:500}[data-layout=card] .cvh-checks>.cvh-technical>.cvh-trust-block{border:0;padding:0 24px 12px}[data-layout=card] .cvh-checks>.cvh-legend{margin:0;padding:0 24px 14px;font:0.75rem var(--cvh-mono);color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-unchecked{margin:0;padding:0 24px 14px;font-size:0.75rem;line-height:1.5;color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-trust-rows>li{grid-template-columns:16px minmax(0,1fr) auto;column-gap:12px;padding:12px 24px;border-top:1px solid var(--cv-color-neutral-bg)}[data-layout=card] .cvh-checks>.cvh-trust-rows>li::before{font-family:var(--cvh-mono);font-weight:600}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-title{font-size:0.84375rem;font-weight:500}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-sub{grid-column:3;font:0.75rem var(--cvh-mono);color:var(--cvh-slate);text-align:right}@media (max-width:480px){[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-sub{grid-column:2;text-align:left}}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-title{overflow-wrap:normal;word-break:normal}[data-layout=card] .cvh-checks>.cvh-trust-block,[data-layout=card] .cvh-checks>.cvh-callout{margin:0;padding:0 24px;border:0;font-size:0.75rem;line-height:1.5;color:var(--cvh-slate);display:inline}[data-layout=card] .cvh-checks>.cvh-trust-block{display:block;border-top:1px solid var(--cvh-line);padding-top:14px}[data-layout=card] .cvh-checks>.cvh-trust-block>*,[data-layout=card] .cvh-checks>.cvh-callout>*,[data-layout=card] .cvh-checks>.cvh-callout li{display:inline;margin:0;padding:0;font-size:0.75rem;color:var(--cvh-slate);font-weight:400}[data-layout=card] .cvh-checks>.cvh-trust-block>h2{display:none}[data-layout=card] .cvh-checks>.cvh-callout>h2{display:block;margin:0 0 4px;font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-checks>.cvh-callout{display:block;padding:14px 24px;border-top:1px solid var(--cvh-line)}[data-layout=card] .cvh-checks>.cvh-callout li::after{content:" "}[data-layout=card] .cvh-checks>.cvh-trust-block>p+p::before{content:" "}[data-layout=card] .cvh-checks>.cvh-technical{margin:0;border-top:1px solid var(--cvh-line);padding:0}[data-layout=card] .cvh-checks>.cvh-technical>summary{display:flex;align-items:center;gap:12px;min-height:56px;padding:10px 24px;font-size:0.84375rem;font-weight:600;font-family:inherit;cursor:pointer;list-style:none}[data-layout=card] .cvh-checks>.cvh-technical>summary::before{content:"\\2699";content:"\\2699" / "";width:16px;font-family:var(--cvh-mono);color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-technical>summary::after{content:"\\203A";content:"\\203A" / "";margin-left:auto;font:1.25rem var(--cvh-mono);color:var(--cv-color-text-muted)}[data-layout=card] .cvh-checks>.cvh-technical[open]>summary::after{transform:rotate(90deg)}[data-layout=card] .cvh-checks>.cvh-technical>:not(summary){padding:0 24px}[data-layout=card] .cvh-footer,[data-layout=card] [data-history=footer]{text-align:center;font-size:0.75rem;color:var(--cvh-slate)}
/* A card someone was sent reads down its left edge: its header tags on a line of their own, its check statuses under their rows (#1393). */
.cv-history[data-layout=card] .cvh-header .cvh-tags:has([data-audience=shared]){flex-basis:100%;justify-content:flex-start}
.cv-history[data-layout=card]:has([data-audience=shared]) .cvh-checks>.cvh-trust-rows>li>.cvh-trust-sub{grid-column:2;text-align:left;max-width:none}
/* An owner-page check row is a disclosure (#825): the row's grid moves from the li to its summary, one chevron says it opens (#713 step 2), and the opened line sits under the title. A Backed-by tile is a button that opens its line in place (#918). */
.cv-history .cvh-trust-rows>li.cvh-check-row{display:block;padding:0}
.cv-history .cvh-trust-rows>li.cvh-check-row[data-state]::before{content:none}
.cvh-check-row>details>summary{display:grid;grid-template-columns:1.25rem minmax(0,1fr) auto 1rem;column-gap:10px;align-items:baseline;padding:12px 0;list-style:none;cursor:pointer}
.cvh-check-row>details>summary::-webkit-details-marker{display:none}
.cvh-check-row>details>summary::before{grid-column:1;grid-row:1/span 3;font-size:0.875rem;color:var(--cvh-slate);content:"\\25CB";content:"\\25CB" / ""}
.cvh-check-row[data-state=passed]>details>summary::before{content:"\\2713";content:"\\2713" / "";color:var(--cv-color-positive-fg)}
.cvh-check-row[data-state=reported]>details>summary::before{content:"\\25D0";content:"\\25D0" / "";color:var(--cv-color-text)}
.cvh-check-row[data-state=failed]>details>summary::before{content:"\\2717";content:"\\2717" / "";color:var(--cv-color-negative-fg)}
.cvh-check-row>details>summary::after{content:"\\203A";content:"\\203A" / "";grid-column:4;grid-row:1;color:var(--cv-color-text-muted);font-size:1.25rem;line-height:1}
.cvh-check-row>details[open]>summary::after{transform:rotate(90deg)}
.cvh-check-row>details>summary>.cvh-trust-title{grid-column:2;font-weight:600}
.cvh-check-row>details>summary>.cvh-trust-sub{grid-column:3;text-align:right;font:0.75rem ui-monospace,SFMono-Regular,Menlo,monospace;max-width:16rem}
.cvh-check-row[data-state=passed]>details>summary>.cvh-trust-sub{color:var(--cvh-ok)}
.cvh-check-row[data-state=failed]>details>summary>.cvh-trust-sub{color:var(--cvh-bad)}
/* The "No countersignature" fact is no disclosure and has no chevron: its value ends where the other rows' do, before the chevron's column (#1445 N3). */
.cv-history .cvh-trust-rows>li[data-fact=none]>.cvh-trust-sub{margin-right:calc(1rem + 10px)}
.cvh-check-line,.cvh-check-note{margin:0;padding:0 0 12px calc(1.25rem + 10px);font-size:0.75rem;line-height:1.5;color:var(--cvh-slate)}
@media (max-width:480px){.cvh-check-row>details>summary>.cvh-trust-sub{grid-column:2;grid-row:2;text-align:left;max-width:none}}
/* #2449 H7: the card page's signature, witness and countersignature as the compact evidence-status line's rows (core-strip.ts), not rings. */
.cvh-status-line{display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 12px;font-size:0.875rem;line-height:1.3;border-top:1px solid var(--cvh-line);padding-top:8px}
.cvh-status-line .cv-pill{font-weight:700}
.cvh-outcome .cvh-status-line .cvh-badges{display:flex;flex-wrap:wrap;gap:2px 14px;width:auto}
.cvh-outcome .cvh-status-line .cvh-badge-item{display:inline-flex;gap:4px;justify-items:start;align-content:normal;text-align:left;font-size:0.875rem;position:static}
.cvh-outcome .cvh-status-line .cvh-badge-item::before,.cvh-outcome .cvh-status-line .cvh-badge-item::after,.cvh-outcome .cvh-status-line .cvh-badge-item .cvh-stamp-name::before,.cvh-outcome .cvh-status-line .cvh-stamp-name::after{display:none;content:none}
.cvh-status-line .cvh-stamp-name{display:inline;font-weight:400;text-transform:uppercase;letter-spacing:.04em;font-size:0.6875rem;color:var(--cvh-slate)}
.cvh-status-line .cvh-badge-item[data-state=failed]{color:var(--cvh-bad);font-weight:600}
@media (max-width:520px){.cvh-outcome .cvh-status-line .cvh-badges{display:grid;grid-template-columns:max-content minmax(0,1fr);gap:2px 8px;width:100%}.cvh-outcome .cvh-status-line .cvh-badge-item{display:grid;grid-template-columns:subgrid;grid-column:1/-1;align-items:baseline;justify-items:start}}
.cvh-badge-item:has(>.cvh-tile-button){cursor:pointer}
.cvh-tile-button{width:100%;padding:0;background:none;border:0;font:inherit;color:inherit;cursor:pointer;text-align:inherit}
.cvh-tile-line{margin:0;font-size:0.8125rem;line-height:1.5;color:var(--cvh-slate);text-align:center}
.cvh-tile-lines{display:contents}
.cvh-stamp-legend{margin:0;font-size:0.75rem;color:var(--cvh-slate);text-align:center}
@media print{.cv-history{max-width:none;grid-template-columns:1fr}.cvh-proof code{display:block}}.cvh-mascot{display:flex;justify-content:center;opacity:.9}.cvh-disputes{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:12px 16px;text-align:center}.cvh-disputes .cvh-hero-note{margin:0}.cvh-disputes .cvh-hero-note+.cvh-hero-note{margin-top:6px}.cvh-bands{list-style:none;margin:6px 0 0;padding:0;font-size:0.8125rem;line-height:1.5;color:var(--cvh-slate)}.cvh-bands li+li{margin-top:4px}.cv-history[data-layout=card] .cvh-mascot .cvh-seal-art{width:44px;height:44px}
@media (min-width:960px){.cv-history[data-layout=card]{grid-template-columns:minmax(0,1080px)}.cv-history[data-layout=card] .cvh-main{grid-template-columns:minmax(0,1fr) minmax(0,1fr);grid-template-rows:auto 1fr auto;align-items:start;column-gap:16px}.cv-history[data-layout=card] .cvh-main>.cvh-outcome{grid-column:1;grid-row:1/span 2}.cv-history[data-layout=card] .cvh-main>:not(.cvh-outcome):not(.cvh-rows-block){grid-column:2}.cv-history[data-layout=card] .cvh-main>.cvh-rows-block{grid-column:1/-1;grid-row:3}}
`;

/** A whole static page (no script) holding the History view; throws HistoryViewRefused. */
export function historyViewDocument(
  input: unknown,
  overlay?: unknown,
  title = "History",
): string {
  const body = historyViewHtml(input, overlay);
  return `<!doctype html>\n<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeText(title)}</title><style>body{margin:0}${historyViewStyles}</style></head><body>${body}</body></html>\n`;
}
