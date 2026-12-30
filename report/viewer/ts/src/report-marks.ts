// SPDX-License-Identifier: BSD-3-Clause
/**
 * The contract report's source marks (capsule-viewer#533, family 3): the report's drawers build their text from
 * `markWords` (contract-report-wording.ts) and values marked with their source (`valueText`), and assign it as
 * text as they always did. `expandMarksIn` turns each marked text node into the nodes the anti-hardcode check
 * reads (history-marks.ts: a pack word `data-src="pack"` with `data-key`, a value `data-src="value"` with its
 * source in `data-ptr`) and strips the marks from every attribute, so the words a reader sees are unchanged.
 *
 * A value is `data-src="value"`, not the legend's `field` class: report-legend.ts styles `[data-src="field"]` as
 * a record's typed field, and a mark must change no style.
 */
import type { HistoryElement } from "./history-view.js";
import {
  expandMarked,
  hasMarks,
  markedDerived,
  markedList,
  markedValue,
  stripMarks,
} from "./history-marks.js";

export const VALUE_SRC = "value";

/** A value the report shows as its source holds it, marked with the source (`bundle:/…` or `words:…`). */
export const valueText = (src: string, text: string): string =>
  markedDerived("text", [src], text);

/** A value worked out from its sources (`how` names the rule the check recomputes). */
export const derivedText = (
  how: string,
  srcs: readonly string[],
  text: string,
): string => markedDerived(how, srcs, text);

/** A value formatted from one source by a named formatter. */
export const formattedText = (src: string, fmt: string, text: string): string =>
  markedValue(src, fmt, text);

/** The text a marked string shows, for code that reads it as data (a comparison, an id). */
export const plain = stripMarks;

function toDom(doc: Document, n: HistoryElement | string): Node {
  if (typeof n === "string") return doc.createTextNode(n);
  const e = doc.createElement(n.tag);
  for (const [k, v] of n.attrs) e.setAttribute(k, v);
  for (const c of n.children) e.append(toDom(doc, c));
  return e;
}

/** Expands every marked text node and strips the marks from every attribute under `root`; returns `root`. */
export function expandMarksIn<T extends Node>(root: T): T {
  const doc = root.ownerDocument ?? (root as unknown as Document);
  const texts: Text[] = [];
  const visit = (node: Node): void => {
    if (node.nodeType === 3) {
      if (hasMarks(node.nodeValue ?? "")) texts.push(node as Text);
      return;
    }
    if (node.nodeType === 1) {
      const el = node as Element;
      for (const a of Array.from(el.attributes))
        if (hasMarks(a.value)) el.setAttribute(a.name, stripMarks(a.value));
      // A style or script holds no words of a pack.
      if (el.tagName === "STYLE" || el.tagName === "SCRIPT") return;
    }
    node.childNodes.forEach(visit);
  };
  visit(root);
  for (const t of texts) {
    const nodes = expandMarked(t.nodeValue ?? "", VALUE_SRC).map((n) =>
      toDom(doc, n),
    );
    t.replaceWith(...nodes);
  }
  breakLongNames(root);
  return root;
}

/**
 * A place to break after every `.` and `_` of `name`'s text, so a name that
 * does not fit its line is not cut inside a word (#4187). The text, and so what
 * is copied, is unchanged.
 */
export function breakName(name: Element): void {
  const doc = name.ownerDocument;
  const walk = doc.createTreeWalker(name, 4 /* NodeFilter.SHOW_TEXT */);
  const texts: Text[] = [];
  while (walk.nextNode() !== null) texts.push(walk.currentNode as Text);
  for (const text of texts) {
    // A fragment, not an argument list: a long name holds more pieces than a call can take.
    const nodes = doc.createDocumentFragment();
    (text.nodeValue ?? "").split(/(?<=[._])/u).forEach((part, i) => {
      if (i > 0) nodes.append(doc.createElement("wbr"));
      nodes.append(part);
    });
    text.replaceWith(nodes);
  }
}

/**
 * `breakName` over each `[data-breakable]` element under `root`. It runs after
 * the marks are expanded: a mark split in two would not expand.
 */
function breakLongNames(root: Node): void {
  const within = root as Element | DocumentFragment;
  if (typeof within.querySelectorAll !== "function") return;
  for (const name of within.querySelectorAll("[data-breakable]")) {
    name.removeAttribute("data-breakable");
    breakName(name);
  }
}

/** A JSON pointer segment (RFC 6901). */
export const seg = (k: string | number): string =>
  String(k).replace(/~/gu, "~0").replace(/\//gu, "~1");

const isObj = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

/**
 * Where each claim object the page draws sits in the bundle: the Result's own `claims` list, read once when the
 * card draws (a lazily built body later reads the same claim objects). Keyed by the parsed claim, so a value read
 * from it names the field of the claim it came from.
 */
const claimAt = new WeakMap<object, string>();

/**
 * Registers the claims of `claims` (parsed from the bundle's root Result) by their id. The claims list is where
 * `resultDocument` (chart-dataset.ts) reads the document: the root's disclosed member (`root.member`, by default
 * `agent_input`) itself, or, for a book-form Result such as a case set's, that member's `statement` (#950).
 */
export function registerClaims(
  claims: readonly { readonly id: string }[],
  bundle: unknown,
  root: {
    readonly capsuleId?: string;
    readonly member?: string;
    readonly form?: "payload" | "book";
  } = {},
): void {
  if (!isObj(bundle)) return;
  const id = root.capsuleId ?? bundle["root"];
  if (typeof id !== "string") return;
  const member = root.member ?? "agent_input";
  const book = root.form === "book";
  const disclosures = bundle["disclosures"];
  const doc = isObj(disclosures) ? disclosures[id] : undefined;
  const input = isObj(doc) ? doc[member] : undefined;
  const document = book && isObj(input) ? input["statement"] : input;
  const raw = isObj(document) ? document["claims"] : undefined;
  if (!Array.isArray(raw)) return;
  const base = `/disclosures/${seg(id)}/${seg(member)}${book ? "/statement" : ""}/claims`;
  const index = new Map<string, number>();
  raw.forEach((c, i) => {
    if (isObj(c) && typeof c["id"] === "string" && !index.has(c["id"]))
      index.set(c["id"], i);
  });
  for (const claim of claims) {
    const i = index.get(claim.id);
    if (i !== undefined) claimAt.set(claim, `${base}/${i}`);
  }
}

/** The bundle pointer of a registered claim, or undefined. */
export const claimPointer = (claim: object): string | undefined =>
  claimAt.get(claim);

/** A field of a claim as the bundle holds it (`field` is its raw member, a pointer below the claim). */
export function claimText(
  w: { readonly marked?: boolean },
  claim: object,
  field: string,
  text: string,
): string {
  const at = claimAt.get(claim);
  return at === undefined || w.marked !== true
    ? text
    : valueText(`bundle:${at}/${field}`, text);
}

/** A value worked out from a list of claims (`how` names the rule the check recomputes from them). */
export function claimsDerived(
  w: { readonly marked?: boolean },
  how: string,
  claims: readonly object[],
  text: string,
): string {
  const at = claims.map((c) => claimAt.get(c));
  if (w.marked !== true || at.some((a) => a === undefined)) return text;
  // A list of no claims still names its source: the Result's claim list, for a count of 0.
  return derivedText(
    how,
    at.length === 0 ? ["bundle:"] : at.map((a) => `bundle:${a!}`),
    text,
  );
}

/** Marks only where the words are marked: a helper the core strip also calls with plain words leaves its text plain. */
export const sourced = (
  w: { readonly marked?: boolean },
  src: string,
  text: string,
): string => (w.marked === true ? valueText(src, text) : text);
export const sourcedDerived = (
  w: { readonly marked?: boolean },
  how: string,
  srcs: readonly string[],
  text: string,
): string => (w.marked === true ? derivedText(how, srcs, text) : text);
/**
 * capsule-viewer#906: how many of a bundle's records it shows and how many
 * are included sealed, or undefined when the bundle has no records list or every
 * record is shown. A record is shown when the bundle shows any of it: a
 * disclosure entry carrying its `agent_input` or `agent_output`, or the
 * header the record carries inline (`evidence_record_header`, chart-dataset.ts). The others are
 * the digest-only capsules evidencebook carries beside the selected records
 * so that the book's membership can be proved (evidencebook bundle.go), so the
 * record count follows the bundle, not the report's period: a week built
 * after its month can carry more.
 */
export function recordSplit(
  bundle: unknown,
): { readonly disclosed: number; readonly headerOnly: number } | undefined {
  const b = bundle as { records?: unknown; disclosures?: unknown } | null;
  const records = b?.records;
  const disclosures = b?.disclosures;
  if (
    !Array.isArray(records) ||
    typeof disclosures !== "object" ||
    disclosures === null
  )
    return undefined;
  // Shown: a disclosure entry that carries the record's input or output, as
  // the verifier reads one (an empty entry is not a disclosure), or a header
  // the record carries inline.
  const disclosed = records.filter((r) => {
    // chart-dataset.ts RECORD_HEADER_MEMBER, spelled here so the marks
    // module stays free of the chart reader.
    const inline = (r as Record<string, unknown> | null)?.[
      "evidence_record_header"
    ];
    if (typeof inline === "object" && inline !== null) return true;
    const id = (r as { capsule_id?: unknown } | null)?.capsule_id;
    if (typeof id !== "string" || !Object.hasOwn(disclosures, id)) return false;
    const entry = (disclosures as Record<string, unknown>)[id];
    return (
      typeof entry === "object" &&
      entry !== null &&
      (Object.hasOwn(entry, "agent_input") ||
        Object.hasOwn(entry, "agent_output"))
    );
  }).length;
  const headerOnly = records.length - disclosed;
  return headerOnly === 0 ? undefined : { disclosed, headerOnly };
}

/** The sentence `key` says of a bundle's record split, with a leading space and each count marked as recomputed from the bundle, or "" when every record is disclosed. */
export function recordSplitText(
  w: {
    readonly marked?: boolean;
    t(key: string, values?: Record<string, string>): string;
  },
  key: string,
  bundle: unknown,
): string {
  const split = recordSplit(bundle);
  if (split === undefined) return "";
  const srcs = ["bundle:/records", "bundle:/disclosures"];
  return (
    " " +
    w.t(key, {
      disclosed: sourcedDerived(
        w,
        "disclosed",
        srcs,
        split.disclosed.toLocaleString(),
      ),
      headers: sourcedDerived(
        w,
        "headeronly",
        srcs,
        split.headerOnly.toLocaleString(),
      ),
    })
  );
}

export const sourcedList = (
  w: { readonly marked?: boolean },
  items: readonly string[],
  sep: string,
): string => (w.marked === true ? markedList(items, sep) : items.join(sep));

/**
 * Where each object of a card's model sits in it (a JSON pointer), registered when the card draws: a value the
 * card reads from a model object names `model:<pointer>/<field>`, and the check rebuilds the same model from the
 * bundle (the model's own builder over the library's reading) and reads the field there. Maps are not walked:
 * a value read through one names its object by other means.
 */
const modelAt = new WeakMap<object, string>();

export function registerModel(model: object): void {
  // Within one model an object held twice is named by its first place; a later model takes over any object it
  // shares with an earlier one (a builder makes its own copies, so none should be shared).
  const seen = new WeakSet<object>();
  const walk = (v: unknown, at: string): void => {
    if (typeof v !== "object" || v === null) return;
    if (seen.has(v)) return;
    seen.add(v);
    modelAt.set(v, at);
    // A Map is read as an object keyed by its keys (the check rebuilds the model with `plainModel`).
    if (v instanceof Map)
      for (const [k, x] of v) walk(x, `${at}/${seg(String(k))}`);
    else if (Array.isArray(v)) v.forEach((x, i) => walk(x, `${at}/${i}`));
    else
      for (const [k, x] of Object.entries(v as Record<string, unknown>))
        walk(x, `${at}/${seg(k)}`);
  };
  walk(model, "");
}

/** A field of a registered model object, marked with its model pointer (and how its text is written from it). */
export function modelText(
  w: { readonly marked?: boolean },
  obj: object,
  field: string,
  text: string,
  how = "text",
): string {
  const at = modelAt.get(obj);
  return at === undefined || w.marked !== true
    ? text
    : derivedText(how, [`model:${at}/${seg(field)}`], text);
}

/** The model pointer of a registered object, or undefined. */
export const modelPointer = (obj: object): string | undefined =>
  modelAt.get(obj);

/**
 * A value worked out from model objects or their fields (`how` names the rule the check recomputes from them):
 * each source is `[object]` (the object's own pointer) or `[object, field]`.
 */
export function modelDerived(
  w: { readonly marked?: boolean },
  how: string,
  sources: readonly (readonly [object, string?])[],
  text: string,
): string {
  if (w.marked !== true) return text;
  const refs: string[] = [];
  for (const [obj, field] of sources) {
    const at = modelAt.get(obj);
    if (at === undefined) return text;
    refs.push(
      field === undefined ? `model:${at}` : `model:${at}/${seg(field)}`,
    );
  }
  return derivedText(how, refs, text);
}

/** The source reference of a registered model object's field, or undefined (a value drawn elsewhere names it). */
export const modelRef = (obj: object, field: string): string | undefined => {
  const at = modelAt.get(obj);
  return at === undefined ? undefined : `model:${at}/${seg(field)}`;
};

/** The source reference of a registered claim's field, or undefined. */
export const claimRef = (claim: object, field: string): string | undefined => {
  const at = claimAt.get(claim);
  return at === undefined ? undefined : `bundle:${at}/${field}`;
};

/** The model as plain data, each Map an object keyed by its keys: the shape `registerModel` names pointers in. */
export function plainModel(v: unknown): unknown {
  if (v instanceof Map)
    return Object.fromEntries(
      [...v].map(([k, x]) => [String(k), plainModel(x)]),
    );
  if (Array.isArray(v)) return v.map(plainModel);
  if (typeof v === "object" && v !== null)
    return Object.fromEntries(
      Object.entries(v as Record<string, unknown>).map(([k, x]) => [
        k,
        plainModel(x),
      ]),
    );
  return v;
}

/** A registered model object as a source reference (the state a picked phrase is picked for), or undefined. */
export const modelSelf = (obj: object): string | undefined => {
  const at = modelAt.get(obj);
  return at === undefined ? undefined : `model:${at}`;
};
