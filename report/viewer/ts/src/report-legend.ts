// SPDX-License-Identifier: BSD-3-Clause
import type { Words } from "./contract-report-wording.js";

/**
 * The two legends a report page draws at the head of L0 (the Terms Pack
 * frames "The toggle" and "The words"):
 *
 *   - the toggle legend: which glyph means open, closed, or "no toggle,
 *     the core draws it", and who opens what (levelCss colours the glyph);
 *   - the source strip: the five places a word on the page comes from, each
 *     in the style the page gives it everywhere (`tagSource`).
 *
 * Every word is the card's wording pack's (`legend.*`); this file holds no
 * text. The styles are one stylesheet (`legendCss`) that a page adds once.
 */

/** Where a phrase on a report comes from, as the canvas names the five. */
export const WORD_SOURCES = [
  "core",
  "pack",
  "field",
  "payload",
  "producer",
] as const;
export type WordSource = (typeof WORD_SOURCES)[number];

/**
 * Marks `node` as words from `source`. The style is the page stylesheet's:
 * the pack's own words are the page's plain sans, so a pack-source node is
 * marked and not restyled.
 */
export function tagSource<T extends HTMLElement>(
  node: T,
  source: WordSource,
): T {
  node.dataset.src = source;
  return node;
}

/**
 * A typed field of a record, shown with its path, as recorded (the canvas's
 * `effect: fee_applied`): the value is the record's, the path names where a
 * reader finds it in the record view. Monospace, blue (`field` source).
 */
export function fieldText(path: string, value: string): HTMLElement {
  const node = tagSource(document.createElement("code"), "field");
  node.dataset.path = path;
  node.textContent = `${path}: ${value}`;
  return node;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

/** The toggle legend and the source strip. */
export function renderLegend(w: Words): HTMLElement {
  const legend = el("div", "cv-legend");
  legend.dataset.legend = "words-and-toggles";

  const toggles = el("p", "cv-legend-toggles");
  toggles.dataset.legend = "toggles";
  const item = (glyph: string, cls: string, word: string): void => {
    const entry = el("span", "cv-legend-item");
    const mark = el("span", `cv-lg ${cls}`, glyph);
    mark.setAttribute("aria-hidden", "true");
    entry.append(mark, word);
    toggles.append(entry);
  };
  item("▾", "view", w.t("legend.toggle.open"));
  item("▸", "reader", w.t("legend.toggle.closed"));
  item("■", "core", w.t("legend.toggle.core"));
  legend.append(toggles, el("p", "cv-legend-note", w.t("legend.toggle.note")));

  const strip = el("p", "cv-legend-sources");
  strip.dataset.legend = "sources";
  strip.append(el("span", "cv-legend-lead", w.t("legend.src.lead")));
  // All five, in the canvas's order. Not every word on a page is tagged node
  // by node, so the last line says unmarked text is the viewer's or the
  // report's own.
  for (const source of WORD_SOURCES) {
    const entry = el("span", "cv-legend-item");
    const chip = el("span", "cv-src");
    chip.dataset.src = source;
    chip.textContent = w.t(`legend.src.${source}`);
    entry.append(chip, w.t(`legend.src.${source}.is`));
    strip.append(entry);
  }
  strip.append(el("span", "cv-legend-item", w.t("legend.src.unmarked")));
  legend.append(strip);
  return legend;
}

/** The legends' and the five source styles' stylesheet, scoped to a page's class. */
export function legendCss(scope: string): string {
  const s = `.${scope}`;
  return `
${s} .cv-legend{margin:0 auto 16px;max-width:1080px;font-size:12.5px;color:var(--slate)}
${s} .cv-legend p{margin:4px 0}
${s} .cv-legend-item{display:inline-block;margin-right:18px}
${s} .cv-lg{display:inline-block;width:1em;margin-right:6px;font-size:12px}
${s} .cv-lg.view{color:var(--navy)}
${s} .cv-lg.reader{color:var(--aac-lit-amber-ink-9a5311,#9A5311)}
${s} .cv-lg.core{color:var(--slate)}
${s} .cv-legend-note{text-align:right}
${s} .cv-legend-lead{font-weight:700;margin-right:12px;color:var(--ink)}
${s} .cv-src{display:inline-block;margin-right:6px;padding:0 7px;border-radius:5px;font-size:11px;font-weight:600;line-height:1.6}
${s} .cv-src[data-src="core"]{background:var(--aac-lit-blue-l-e4eef9,#E4EEF9);color:var(--aac-lit-core,#1F5C99)}
${s} .cv-src[data-src="pack"]{background:var(--aac-lit-green-l,#E1F0E6);color:var(--aac-lit-ok-ink-1e6b3a,#1E6B3A)}
${s} .cv-src[data-src="field"]{background:var(--aac-lit-amber-l-fbefd2,#FBEFD2);color:var(--aac-lit-amber-ink,#8A5A0B)}
${s} .cv-src[data-src="payload"]{background:var(--aac-lit-warm-l,#F2EEE8);color:var(--aac-lit-brown,#4A4339);border:1px solid var(--aac-lit-warm-line-2,#D9D2C6)}
${s} .cv-src[data-src="producer"]{background:var(--aac-lit-violet-l,#ECE6F8);color:var(--aac-lit-violet,#5B3FA0)}
${s} [data-src="core"]:not(.cv-src){font-family:system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--aac-lit-core,#1F5C99)}
${s} [data-src="field"]:not(.cv-src){font-family:ui-monospace,Menlo,monospace;font-size:.92em;color:var(--aac-lit-core,#1F5C99)}
${s} [data-src="payload"]:not(.cv-src){background:var(--aac-lit-warm-l,#F2EEE8);border:1px solid var(--aac-lit-warm-line,#E3DCCF);border-radius:6px;padding:2px 6px;color:var(--ink)}
${s} [data-src="payload"][data-kind="tool-call"]:not(.cv-src){border-style:dashed;font-family:ui-monospace,Menlo,monospace}
${s} [data-src="producer"]:not(.cv-src){font-style:italic}
`;
}
