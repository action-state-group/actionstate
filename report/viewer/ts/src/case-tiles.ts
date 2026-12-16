// SPDX-License-Identifier: BSD-3-Clause
/**
 * The tiles a case-set page opens its own part with (capsule-viewer#887):
 * whole conversations (sessions on the EU page) by their status, each beside
 * the number of conversations it is of, as the site sample's tiles count
 * conversations. Resolved and Missed are always drawn; Could not be
 * verified, Could not decide, Nothing applied and Informational only only
 * when a conversation has that status, so a conversation where nothing applied never reads as
 * undecided (Sherlock2, capsule-viewer#887). The sealed evaluation tiles
 * stay the core strip's, above them (presentation contract section 9.1);
 * moving these above the strip is capsule-viewer#903.
 */
function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export interface CaseTile {
  /** The status it counts, as the page's other counts name it. */
  readonly status: string;
  readonly label: string;
  /** The count as drawn, already marked with its source. */
  readonly shown: string;
  readonly count: number;
  /** "of N conversations", the denominator in the page's unit. */
  readonly of: string;
  /** Drawn even at zero. */
  readonly always: boolean;
}

export function renderCaseTiles(
  tiles: readonly CaseTile[],
  unit: "conversations" | "sessions",
  total: number,
  /** A placeholder judge's name, said on each tile its verdicts counted. */
  judge?: string,
): HTMLElement {
  const row = el("div", "case-tiles");
  row.dataset.surface = "case-tiles";
  row.dataset.unit = unit;
  row.dataset.total = String(total);
  for (const tile of tiles) {
    if (!tile.always && tile.count === 0) continue;
    const box = el("div", `case-tile ${tile.status}`);
    box.dataset.status = tile.status;
    box.dataset.count = String(tile.count);
    box.append(el("b", "", tile.shown));
    const caption = el("div", "case-tile-cap");
    caption.append(
      el("span", "", tile.label),
      ...(judge === undefined
        ? []
        : [
            document.createTextNode(" · "),
            el("span", "case-tile-judge", judge),
          ]),
      document.createTextNode(" · "),
      el("span", "case-tile-of", tile.of),
    );
    box.append(caption);
    row.append(box);
  }
  return row;
}

/** The tiles' rules, scoped under the card's root class. */
export function caseTilesCss(scope: string): string {
  return `
${scope} .case-tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));grid-auto-rows:1fr;gap:10px;margin:0 0 28px}
${scope} .case-tile{display:flex;flex-direction:column;gap:4px;border:1px solid var(--line);border-radius:10px;padding:12px 16px;background:var(--aac-lit-surface,#fff)}
${scope} .case-tile b{font-family:Georgia,"Iowan Old Style",Cambria,serif;font-size:32px;line-height:1.1;font-variant-numeric:tabular-nums;color:var(--navy)}
${scope} .case-tile.resolved b{color:var(--ok)}
${scope} .case-tile.missed b{color:var(--bad)}
${scope} .case-tile-cap{font-size:12.5px;color:var(--slate);overflow-wrap:anywhere}
`;
}
