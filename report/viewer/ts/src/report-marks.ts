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
  return root;
}
