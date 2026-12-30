// SPDX-License-Identifier: Apache-2.0
/**
 * The first screen (actionstate#3307, "build F fixed"): one model a renderer
 * fills and one drawing of it, with the whole existing page behind a fold.
 */

import { CORE_STRIP_CSS } from "./core-strip.js";
import { firstScreenWord as word } from "./first-screen-wording.js";
import { tallySentence } from "./tally-sentence.js";
import { copyTile } from "./technical-details-tree.js";
import { trustSeal, type TrustGlyphState } from "./trust-glyph.js";

/** The closed set of limit types. Any other state keeps the page's own words. */
export type LimitKind = "failed" | "not-run" | "missing" | "approval";

export interface FirstScreenLimit {
  readonly kind: LimitKind;
  readonly text: string;
}

export interface FirstScreenModel {
  readonly subject: string;
  /** Who the producer states deployed the agent, and the case set's period (#3749). */
  readonly stated?: string;
  readonly headline?: string;
  readonly limits: readonly FirstScreenLimit[];
  readonly counts: readonly {
    readonly value: string;
    readonly label: string;
    readonly bucket?: string;
    /** The strip's own mark where the claims give another number. */
    readonly mismatch?: string;
  }[];
  readonly story?: string;
  /** That every record behind the Result was backfilled (#303). */
  readonly imported?: string;
  /** What the counts count, where the page says so itself (#1044, #2416). */
  readonly notes?: readonly string[];
  /** That nobody but the record holder stands behind the file (#3440). */
  readonly alone?: string;
  readonly facts?: string;
  readonly date?: string;
  readonly check: { readonly line: string; readonly failed: boolean };
  readonly seal: TrustGlyphState;
  /** The missing outside witness is all that keeps the file incomplete. */
  readonly witnessOnly: boolean;
}

/** A tile of a report's counts, as the strip drew it. */
export interface FirstScreenTile {
  readonly bucket: string;
  readonly value: string;
  readonly label: string;
  readonly mismatch?: string;
}

/** The report strip's tiles; the judge label inside a caption is left out. */
export function stripTiles(root: ParentNode): FirstScreenTile[] {
  return [...root.querySelectorAll<HTMLElement>(".cv-strip .agg-bucket")].map(
    (tile) => {
      const value = tile.querySelector("b")?.textContent ?? "";
      const caption = tile.querySelector("span")?.cloneNode(true) as
        | HTMLElement
        | undefined;
      for (const extra of caption?.querySelectorAll(".agg-judge") ?? [])
        extra.remove();
      const mismatch = tile.querySelector("[data-count-mismatch]")?.textContent;
      return {
        ...(mismatch ? { mismatch } : {}),
        // The rows the page could not check have a tile of their own, drawn
        // with the undecided tile's colour (core-strip.ts).
        bucket:
          tile.dataset.bucket === "not_checked"
            ? "not_checked"
            : (["met", "not_met", "not_evaluable", "out_of_scope"].find((b) =>
                tile.classList.contains(b),
              ) ?? ""),
        value,
        label: (caption?.textContent ?? "")
          .split(" · ")[0]!
          .replace(/\s*\(.*\)$/u, "")
          .trim(),
      };
    },
  );
}

/** The headline's states, in the order it says them: not met first. */
const HEADLINE_PARTS = [
  ["not-met", "not_met"],
  ["undecided", "not_evaluable"],
  ["unchecked", "not_checked"],
  ["out-of-scope", "out_of_scope"],
  ["met", "met"],
] as const;

/**
 * "Of 190 rule checks: 26 not met, 2 could not be decided, 162 met.": the form
 * ruled for a set (#3497), over the strip's own tiles. None where a tile is
 * marked as differing from what the claims give: a sentence would state it
 * as fact.
 */
export function ruleHeadline(
  tiles: readonly FirstScreenTile[],
): string | undefined {
  if (tiles.some((t) => t.mismatch !== undefined)) return undefined;
  const num = (text: string): number => Number(text.replace(/[,\s]/gu, ""));
  const of = (bucket: string): number =>
    tiles
      .filter((t) => t.bucket === bucket)
      .reduce((sum, t) => sum + num(t.value), 0);
  return tallySentence(
    HEADLINE_PARTS.map(([key, bucket]) => [key, of(bucket)] as const),
    {
      one: (key) => word(`headline.one.${key}`),
      all: (total) => word("headline.all", { total }),
      of: (total) => word("headline.of", { total }),
      part: (key, n) => word(`headline.part.${key}`, { n }),
    },
  );
}

/**
 * The first screen where a part of the report cannot be read (#3541): the
 * failure comes first and says why, no tally, count or note is shown, and the
 * file reads neither as passing nor as merely incomplete.
 */
export function withUnreadable(
  model: FirstScreenModel,
  totals: { readonly passed: number; readonly failed: number },
): FirstScreenModel {
  const { headline: _headline, notes: _notes, ...rest } = model;
  // One failed check where no other check says it.
  const failed = Math.max(totals.failed, 1);
  return {
    ...rest,
    limits: [
      { kind: "failed", text: word("limit.unreadable") },
      ...model.limits,
    ],
    counts: [],
    check: {
      failed: true,
      line: word(failed === 1 ? "check.failed.one" : "check.failed", {
        failed,
        passed: totals.passed,
      }),
    },
    seal: "conflicting",
  };
}

export function renderFirstScreen(
  doc: Document,
  model: FirstScreenModel,
): HTMLElement {
  const make = (tag: string, className: string, text?: string): HTMLElement => {
    const node = doc.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  const screen = make("section", "cv-first");
  screen.dataset.firstScreen = "";
  const style = doc.createElement("style");
  style.textContent = FIRST_SCREEN_CSS;
  screen.append(style);
  screen.append(make("p", "cv-first-subject", model.subject));
  if (model.stated !== undefined)
    screen.append(make("p", "cv-first-date cv-first-stated", model.stated));
  if (model.headline !== undefined)
    screen.append(make("h1", "cv-first-headline", model.headline));
  const check = make("div", "cv-first-check");
  check.dataset.failed = String(model.check.failed);
  const said = make("div", "");
  said.append(
    make("p", "cv-first-kicker", word("check.kicker")),
    make("p", "cv-first-line", model.check.line),
  );
  // The pause mark says what it means in words beside it (#3307). "Checks
  // passed" (#3418) is drawn with the same pause mark, so it says them too.
  if (
    !model.check.failed &&
    (model.seal === "incomplete" || model.seal === "checked")
  )
    check.append(
      said,
      make(
        "p",
        "cv-first-mark",
        word(model.witnessOnly ? "check.limits" : "check.incomplete"),
      ),
    );
  else check.append(said);
  check.append(trustSeal(doc, model.seal, 56));
  // A failure comes before any limit.
  if (model.check.failed) screen.append(check);
  if (model.limits.length > 0) {
    const box = make("div", "cv-first-limits");
    box.append(make("h2", "", word("limits.title")));
    for (const limit of model.limits) {
      const line = make("p", "");
      line.dataset.limit = limit.kind;
      line.append(
        make("b", "", word(`limit.${limit.kind}`)),
        ` · ${limit.text}`,
      );
      box.append(line);
    }
    screen.append(box);
  }
  if (model.story !== undefined)
    screen.append(make("p", "cv-first-story", model.story));
  if (model.imported !== undefined)
    screen.append(make("p", "cv-first-story", model.imported));
  if (model.counts.length > 0) {
    const counts = make("ul", "cv-first-counts");
    for (const count of model.counts) {
      const item = make("li", "");
      if (count.bucket) item.dataset.bucket = count.bucket;
      item.append(
        make("strong", "", count.value),
        make("span", "", count.label),
      );
      if (count.mismatch !== undefined)
        item.append(make("em", "cv-first-mismatch", count.mismatch));
      counts.append(item);
    }
    screen.append(counts);
  }
  for (const note of model.notes ?? [])
    screen.append(make("p", "cv-first-note", note));
  if (model.alone !== undefined)
    screen.append(make("p", "cv-first-alone", model.alone));
  if (model.facts !== undefined)
    screen.append(make("p", "cv-first-facts", model.facts));
  if (model.date !== undefined)
    screen.append(make("p", "cv-first-date", model.date));
  if (!model.check.failed) screen.append(check);
  return screen;
}

export interface FirstScreenEvidence {
  readonly result: string;
  readonly signer?: string;
}

/**
 * Put `screen` first in `root`, then the technical receipt behind one fold and
 * everything the page already held behind another, unchanged. The receipt's
 * fingerprint and command are the technical details' own; a second copy of
 * the receipt prints, so it is on paper with the folds closed.
 */
export function foldBehind(
  root: HTMLElement,
  screen: HTMLElement,
  evidence: FirstScreenEvidence,
): void {
  const doc = root.ownerDocument;
  const make = (tag: string, className: string, text?: string): HTMLElement => {
    const node = doc.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  const receipt = make("div", "cv-first-receipt");
  for (const [label, value] of [
    [word("evidence.result"), evidence.result],
    [word("evidence.signer"), evidence.signer],
  ] as const) {
    if (value === undefined) continue;
    const row = make("p", "");
    row.append(make("b", "", label), make("code", "", value));
    receipt.append(row);
  }
  for (const tile of root.querySelectorAll(
    "[data-overview] .cv-over-tile, [data-technical-details] > .cv-over-tile",
  )) {
    const code = tile.querySelector("code");
    const label = tile.querySelector(".cv-over-bar b")?.textContent;
    if (code === null || !label) continue;
    receipt.append(
      copyTile(
        doc,
        label,
        code.textContent ?? "",
        code.className.replace("cv-over-", ""),
      ),
    );
  }
  const signed = screen.querySelector(".cv-first-line")?.textContent ?? "";
  receipt.append(make("p", "cv-first-said", signed));
  const paper = receipt.cloneNode(true) as HTMLElement;
  paper.classList.add("cv-first-print");

  const full = make("details", "cv-first-fold");
  full.dataset.firstFold = "full";
  const body = make("div", "cv-first-body");
  body.append(...root.childNodes);
  full.append(make("summary", "", word("fold.full")), body);
  const short = make("details", "cv-first-fold");
  short.dataset.firstFold = "evidence";
  // The fold names a command only where the page has one.
  const command = receipt.querySelector(".cv-over-command") !== null;
  short.append(
    make(
      "summary",
      "",
      word(command ? "fold.evidence" : "fold.evidence.no-command"),
    ),
    receipt,
  );
  // The design's card (#3307): the first screen and both folds, one width.
  const card = make("div", "cv-first-card");
  card.dataset.failed =
    screen.querySelector<HTMLElement>(".cv-first-check")!.dataset.failed!;
  card.append(screen, short, paper, full);
  root.append(card);
  linkNotMet(screen, full as HTMLDetailsElement, body);
  linkOtherJudgments(screen, full as HTMLDetailsElement, body);
  // A link on the folded page still opens what it points at.
  full.addEventListener("click", (event) => {
    const at = (event.target as Element).closest?.("a[href^='#']");
    if (at !== null && at !== undefined)
      (full as HTMLDetailsElement).open = true;
  });
}

// The page's header and its first region are styled as direct children of the
// report root; behind the fold they are one level down, so those rules are said
// again for them.
const ROOT_CHILDREN = [
  '> header[data-presentation="header"]',
  '> :is([data-region="L0"], [data-region="L0-strip"])',
];
const FOLDED_ROOT_CSS = CORE_STRIP_CSS.split("\n")
  .flatMap((line) =>
    ROOT_CHILDREN.filter((child) => line.includes(child)).map((child) =>
      line.replaceAll(
        child,
        `> .cv-first-card > .cv-first-fold > .cv-first-body ${child}`,
      ),
    ),
  )
  .join("\n");

/**
 * The "Not met" count is the link to what was not met (#605): it opens the
 * fold and follows the page's own link to the one row, or, with several rows,
 * lands on the page's list of those links.
 */
function linkNotMet(
  screen: HTMLElement,
  full: HTMLDetailsElement,
  body: HTMLElement,
): void {
  const tile = screen.querySelector<HTMLElement>('li[data-bucket="not_met"]');
  const links = body.querySelectorAll<HTMLAnchorElement>(
    "[data-core-counts] [data-failed-rows] a[href^='#']",
  );
  const first = links[0];
  if (tile === null || first === undefined) return;
  const link = screen.ownerDocument.createElement("a");
  link.setAttribute("href", first.getAttribute("href")!);
  link.append(...tile.childNodes);
  tile.append(link);
  link.addEventListener("click", (event) => {
    event.preventDefault();
    full.open = true;
    if (links.length === 1) {
      first.click();
      return;
    }
    first.focus();
    first.scrollIntoView?.({ block: "center" });
  });
}

/**
 * The report's lines for results with a judgment that differs, said again under
 * the first screen's counts, each opening its list in the full record
 * (actionstate#3585). The words are the report's own lines.
 */
function linkOtherJudgments(
  screen: HTMLElement,
  full: HTMLDetailsElement,
  body: HTMLElement,
): void {
  const doc = screen.ownerDocument;
  // Under the counts and the words that say what they count.
  let after =
    [...screen.querySelectorAll(":scope > .cv-first-note")].at(-1) ??
    screen.querySelector(":scope > .cv-first-counts");
  if (after === null) return;
  for (const list of body.querySelectorAll<HTMLDetailsElement>(
    'details[data-drill^="other-judgments"]',
  )) {
    const line = doc.createElement("p");
    line.className = "cv-first-note";
    line.dataset.otherJudgments = list.dataset.drill!;
    // A static page runs no script: a fragment naming something inside the list
    // is what opens it.
    const target = doc.createElement("span");
    target.id = list.dataset.drill!;
    list.append(target);
    const link = doc.createElement("a");
    link.setAttribute("href", `#${target.id}`);
    link.textContent = list.querySelector("summary")?.textContent ?? "";
    link.addEventListener("click", (event) => {
      event.preventDefault();
      full.open = true;
      for (let node = list.parentElement; node; node = node.parentElement)
        if (node.tagName === "DETAILS")
          (node as HTMLDetailsElement).open = true;
      list.open = true;
      list.querySelector<HTMLElement>("summary")?.focus();
      list.scrollIntoView?.({ block: "center" });
    });
    line.append(link);
    after.after(line);
    after = line;
  }
}

export const FIRST_SCREEN_CSS = `
.cv-first-card{border-top:7px solid #225969;background:var(--aac-bg,#fff);}
.cv-first-card[data-failed="true"]{border-top-color:#b02d17;}
@media screen{body:has(.cv-first-card){background:#eeeee9;background:light-dark(#eeeee9,#1c1c1a);}body:has(.cv-first-card) #app.cv-shell-chrome{padding-inline:0 !important;}.cv-first-body{padding:0 var(--aac-report-gutter,16px);}}
@media screen and (max-width:640px){body:has(>.aac-banner[data-case-set]) .cv-first-body{padding-inline:12px;}}
@media screen and (min-width:761px){.cv-first-card{max-width:760px;margin:32px auto;border-radius:16px;box-shadow:0 8px 40px #18304414;}.cv-first-card>[data-first-fold="full"]:not([open])>summary{border-radius:0 0 16px 16px;}.cv-first-card:has(>[data-first-fold="full"][open]){max-width:var(--aac-report-width,1040px);}}
.cv-first{margin:0 0 0;padding:20px 20px 16px;color:var(--aac-fg,#172b40);text-align:left;}
@media screen and (min-width:761px){.cv-first{padding:24px 28px 16px;}}
.cv-first-card>[data-first-fold="full"]:not([open])>summary{border-bottom:0;}
.cv-first-subject,.cv-first-kicker{margin:0 0 8px;font-size:13px;font-weight:700;letter-spacing:.09em;text-transform:uppercase;color:color-mix(in srgb,#2f8aa8 50%,currentColor);overflow-wrap:anywhere;}
.cv-first .cv-first-headline{margin:0 0 16px;font-size:34px;line-height:1.1;font-weight:800;letter-spacing:-.02em;}
.cv-first-limits{margin:0 0 16px;padding:12px 16px;border-left:3px solid #6b7280;background:rgba(107,114,128,.1);}
.cv-first-limits h2{margin:0 0 6px;font-size:16px;}
.cv-first-limits p{margin:6px 0 0;font-size:15px;line-height:1.4;}
.cv-first-limits p::before{content:"\\25CB";margin-right:7px;}
.cv-first-limits p[data-limit="missing"]::before{content:"\\2205";}
.cv-first-limits p[data-limit="failed"]::before{content:"\\2715";}
.cv-first-story{margin:0 0 14px;font-size:16px;}
.cv-first-counts{display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);gap:8px;max-width:520px;margin:0 0 16px;padding:0;list-style:none;}
.cv-first-counts li{display:flex;flex-direction:column;margin:0;font-size:12px;line-height:1.3;}
.cv-first-counts a{display:flex;flex-direction:column;color:inherit;text-decoration:underline;text-underline-offset:3px;}
.cv-first-counts strong{font-size:22px;}
.cv-first-mismatch{font-style:normal;font-weight:600;color:color-mix(in srgb,#d92d20 75%,currentColor);}
.cv-first-note{margin:-8px 0 14px;font-size:13px;}
.cv-first-alone{margin:0 0 14px;font-size:16px;font-weight:600;}
.cv-first-facts{margin:0 0 14px;font-size:15px;font-weight:700;}
.cv-first-date{margin:0 0 14px;font-size:13px;opacity:.75;}
.cv-first-stated{margin:0 0 8px;overflow-wrap:anywhere;}
.cv-first-check{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:14px 0;border-top:1px solid rgba(107,114,128,.3);}
.cv-first-check p{margin:0;}
.cv-first-check .cv-first-mark{margin-left:auto;font-size:13px;font-weight:700;text-align:right;}
.cv-first-check .cv-first-line{font-size:18px;font-weight:700;}
.cv-first-check[data-failed="true"] .cv-first-line{color:color-mix(in srgb,#d92d20 75%,currentColor);}
.cv-first-fold>summary{padding:16px 18px;font-weight:700;cursor:pointer;list-style:none;display:flex;justify-content:space-between;gap:12px;border-bottom:1px solid rgba(107,114,128,.3);}
.cv-first-fold>summary::after{content:"+";}
.cv-first-fold[open]>summary::after{content:"\\2212";}
.cv-first-fold[data-first-fold="evidence"]>summary{background:#172b40;color:#fff;}
.cv-first-fold[data-first-fold="full"]>summary{color:color-mix(in srgb,#2f8aa8 50%,currentColor);}
.cv-first-receipt{padding:12px 18px;font-size:14px;overflow-wrap:anywhere;}
.cv-first-receipt code{display:block;overflow-wrap:anywhere;white-space:pre-wrap;}
.cv-first-print{display:none;}
.aac-static-notice~#app .cv-over-copy{display:none;}
.cv-first,.cv-first-fold{box-sizing:border-box;}
.cv-first-body>header[data-presentation="header"]{margin:28px 0 14px;}
@media print{.cv-first-fold[data-first-fold="full"]::details-content{content-visibility:visible;display:block;}.cv-first-print{display:block;}.cv-first-print button{display:none;}}
${FOLDED_ROOT_CSS}
`;
