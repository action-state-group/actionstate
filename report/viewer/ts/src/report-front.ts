// SPDX-License-Identifier: Apache-2.0
/**
 * The pieces of a contract report that every grouping shares, placed by the
 * contract-report layout note (docs/design/contract-report-layout.md):
 *
 * - L0 opens with the core's strip (core-strip.ts): the mock-judge mark and
 *   the imported line (a Result on backfill alone) and the sealed aggregate
 *   are the core's, never a grouping's.
 * - Rows that open in place (expandableRow).
 * - The bundle's anchors (`checkAnchorRows`), rows of Technical details'
 *   "About this file" (technical-details.ts).
 * - The host's depth applied to the module's own toggles (presentation
 *   contract section 9.1). The core's section is never touched here.
 */
import { sourced, sourcedDerived } from "./report-marks.js";
import type { Words } from "./contract-report-wording.js";
import {
  VIEW_TOGGLES,
  deferBody,
  deferPanel,
  showsPanel,
  fillPanel,
  onDepthReveal,
  revealAddress,
  openToggle,
  toggleGlyph,
} from "./report-levels.js";

/** The three host regions a contract report writes into, and the host's depth. */
export interface ReportLevels {
  readonly L0: HTMLElement;
  readonly L1: HTMLElement;
  readonly L2: HTMLElement;
  readonly depth: "L0" | "L1" | "L2";
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag);
  if (className !== "") node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

const fmt = (n: number): string => n.toLocaleString("en-US");

function bundleObject(bundle: unknown): Record<string, unknown> {
  return typeof bundle === "object" && bundle !== null && !Array.isArray(bundle)
    ? (bundle as Record<string, unknown>)
    : {};
}

/**
 * The bundle's own anchors (producer key, log, checkpoint root and size,
 * record count), as the rows of Technical details' "About this file": the
 * one place a key or a hash of the file is printed (#693; it was the anchors
 * of "Check this report yourself").
 */
export function checkAnchorRows(
  bundle: unknown,
  w: Words,
): (readonly [string, HTMLElement])[] {
  const b = bundleObject(bundle);
  const v = (src: string, text: string): string => sourced(w, src, text);
  const rows: (readonly [string, HTMLElement])[] = [];
  const cell = (label: string, value: string, key: string): void => {
    const code = el("code", "", value);
    code.dataset.anchor = key;
    rows.push([label, code]);
  };
  const extensions = bundleObject(b.extensions);
  const producerKey = bundleObject(extensions["producer-key/v1"]).public_key;
  if (typeof producerKey === "string")
    cell(
      w.t("front.check.key"),
      v("bundle:/extensions/producer-key~1v1/public_key", producerKey),
      "producer-key",
    );
  const checkpoint = bundleObject(b.checkpoint);
  if (typeof checkpoint.log_id === "string")
    cell(
      w.t("front.check.log"),
      v("bundle:/checkpoint/log_id", checkpoint.log_id),
      "log",
    );
  if (
    typeof checkpoint.root === "string" &&
    typeof checkpoint.mmr_size === "number"
  )
    cell(
      w.t("front.check.root"),
      `${v("bundle:/checkpoint/root", checkpoint.root)} · ${sourcedDerived(
        w,
        "number-en",
        ["bundle:/checkpoint/mmr_size"],
        fmt(checkpoint.mmr_size),
      )}`,
      "checkpoint",
    );
  if (Array.isArray(b.records))
    cell(
      w.t("front.check.records"),
      sourcedDerived(w, "len-en", ["bundle:/records"], fmt(b.records.length)),
      "records",
    );
  return rows;
}

/**
 * A table row that opens its full-width detail row, with no script needed:
 * the row's name (the rule, test or obligation it opens) becomes the
 * summary of a level-1 disclosure in its first cell, and the stylesheet
 * shows the detail row while that disclosure is open. The row stays a
 * table row and the disclosure takes its name from the row's own words.
 * The detail's body is built when it first opens (or at once with
 * `eager`); a click anywhere on the row opens it too. `key` names the
 * detail row's id from what the row is, so every packaging of one bundle
 * draws the same ids.
 */
export function expandableRow(
  row: HTMLElement,
  name: HTMLElement,
  detail: HTMLElement,
  build: () => Node,
  key: string,
  eager = false,
): HTMLDetailsElement {
  row.classList.add("x");
  detail.classList.add("x-detail");
  detail.id = `cr-x-${key.replace(/[^A-Za-z0-9_.-]/gu, "_")}`;
  const cell = detail.firstElementChild as HTMLElement;
  const toggle = document.createElement("details");
  toggle.className = "lv lv1 rx";
  toggle.dataset.level = "1";
  const summary = document.createElement("summary");
  summary.setAttribute("aria-controls", detail.id);
  name.replaceWith(toggle);
  summary.append(toggleGlyph(), name);
  toggle.append(summary);
  deferBody(toggle, build, eager, cell);
  // The summary's own click toggles natively; anywhere else on the row
  // does the same.
  row.addEventListener("click", (event) => {
    // Nor does a click on a link or in a number's Show-evidence toggle
    // (report-levels.ts `evidenceAction`): reading a number's evidence
    // leaves the row as it was.
    if ((event.target as Element).closest("summary, a, .cv-ev") !== null)
      return;
    if (toggle.open) toggle.open = false;
    else openToggle(toggle);
  });
  return toggle;
}

/** A front card: the frame's centred white card, for blocks outside the sheet. */
export function frontCard(...children: HTMLElement[]): HTMLElement {
  const card = el("div", "front-card");
  card.append(...children);
  return card;
}

/**
 * Open the module's own toggles to the host's depth (presentation contract
 * section 9.1): at L0 none; at L1 the toggles in the L1 region; at L2 every
 * toggle in every region, including the ones a toggle builds when it opens
 * (see `openBuiltToDepth`). The core's section is the core's.
 */
export function applyDepth(levels: ReportLevels): void {
  if (levels.depth === "L0") return;
  const regions =
    levels.depth === "L1" ? [levels.L1] : [levels.L0, levels.L1, levels.L2];
  for (const region of regions) {
    if (levels.depth === "L2") region.dataset.openAll = "";
    // A case's card is level 2 (report-levels.ts `caseCard`): open at L2 only.
    for (const toggle of region.querySelectorAll<HTMLDetailsElement>(
      levels.depth === "L2" ? "details.lv" : "details.lv:not([data-case-card])",
    )) {
      toggle.dataset.openedBy = "view";
      openToggle(toggle);
    }
    // A number's Show-evidence list (report-levels.ts `evidenceAction`) is
    // the proofs' level: open at L2 only.
    if (levels.depth === "L2")
      for (const toggle of region.querySelectorAll<HTMLDetailsElement>(
        "details.cv-ev",
      ))
        toggle.open = true;
  }
}

/**
 * The host's depth over one view's panel or choice built after the page was
 * drawn (capsule-viewer#801): what `applyDepth` opens in a region opens here
 * too, so a panel built late opens as one built at draw would. At L1 its
 * level-1 toggles, at L2 every toggle and Show evidence list.
 */
export function applyPaneDepth(
  pane: HTMLElement,
  depth: ReportLevels["depth"],
): void {
  if (depth === "L0") return;
  for (const toggle of pane.querySelectorAll<HTMLDetailsElement>(
    depth === "L2" ? "details.lv" : "details.lv:not([data-case-card])",
  )) {
    if (toggle.open) continue;
    toggle.dataset.openedBy = "view";
    openToggle(toggle);
  }
  if (depth === "L2")
    for (const toggle of pane.querySelectorAll<HTMLDetailsElement>(
      "details.cv-ev",
    ))
      toggle.open = true;
}

/**
 * The views of one report page (capsule-viewer#801, docs/design/report-views.md
 * section 6), in Steven's order: All obligations first, then By day / week,
 * By contact and By obligation.
 */
export const VIEWS = ["all", "day", "contact", "obligation"] as const;
export type ViewName = (typeof VIEWS)[number];

/** One choice of a choice group: its key, its words, and how its pane is built. */
export interface Choice {
  readonly key: string;
  readonly label: string;
  /** Builds the pane's body the first time it is shown; undefined: the pane is filled by the caller now. */
  readonly build?: () => Node;
}

/** A drawn choice group: its node and each choice's pane, by key. */
export interface ChoiceGroup {
  readonly node: HTMLElement;
  readonly panes: ReadonlyMap<string, HTMLElement>;
  /** With `keep` and script, the radio row, which the caller places where it belongs; else absent (the row is in `node`). */
  readonly pick?: HTMLElement;
}

/** `name`, or `name-2`, `name-3`, ... : the first no element on the page holds yet. */
function pageName(name: string): string {
  const taken = (n: string): boolean =>
    document.getElementsByName(n).length > 0;
  if (!taken(name)) return name;
  let k = 2;
  while (taken(`${name}-${String(k)}`)) k++;
  return `${name}-${String(k)}`;
}

/**
 * One exclusive choice, drawn once for a page that runs script and once for
 * a page that runs none (capsule-viewer#801, The switcher and No script):
 * with script, a native radio group whose checked choice's pane is the only
 * one shown; with none, one exclusive group of native toggles
 * (`<details name>`), the first open, so a followed link opens the toggle
 * that holds its target. A pane's body is built the first time its choice
 * is shown (`deferPanel`); a page with no script has every pane built before
 * it is serialized (`fillForNoScript`). `name` names the group on the page
 * (`cv-views` for the views); `kind` marks each pane, as
 * `data-view-panel` for the views or `data-choice-pane` for a choice inside
 * a view; `afterBuild` runs on each pane built (the host's depth policy).
 * `keep` names a choice whose pane is never hidden and never a toggle: the
 * page's own body (#2421), which the other choices add to; choosing another
 * choice marks it `data-list-hidden` instead (what the CSS hides is the
 * conversation list), and the radio row is returned for the caller to place
 * in the section it filters.
 */
export function choiceGroup(
  name: string,
  legend: string,
  choices: readonly Choice[],
  noScript: boolean,
  kind: "view" | "choice",
  afterBuild: (pane: HTMLElement) => void = () => {},
  keep?: string,
): ChoiceGroup {
  const group = el("div", kind === "view" ? "vs" : "vs-choice");
  group.dataset[kind === "view" ? "viewset" : "choiceGroup"] = name;
  // The group's name on the page: `name`, unless another report already on
  // this page holds a group of that name, so two reports mounted side by side
  // keep their choices apart.
  const unique = pageName(name);
  const panes = new Map<string, HTMLElement>();
  const pane = (choice: Choice): HTMLElement => {
    // A <div>, not a <section>: a page's own section rule (the EU page's
    // padded, bordered `.cc section`) is not a view's.
    const node = el("div", "vs-pane");
    if (kind === "view") node.dataset.viewPanel = choice.key;
    else node.dataset.choicePane = choice.key;
    panes.set(choice.key, node);
    return node;
  };
  if (noScript) {
    choices.forEach((choice, i) => {
      if (choice.key === keep) {
        // The kept pane is the page's body: drawn plain, never a toggle.
        const body = pane(choice);
        group.append(body);
        showsPanel(body, () => {});
        return;
      }
      const toggle = document.createElement("details");
      toggle.className = "vs-view";
      toggle.setAttribute("name", unique);
      toggle.dataset.viewChoice = choice.key;
      if (i === 0 && keep === undefined) toggle.open = true;
      const summary = el("summary", "", choice.label);
      const body = pane(choice);
      toggle.append(summary, body);
      group.append(toggle);
      const open = (): void => {
        toggle.open = true;
      };
      if (choice.build !== undefined)
        deferPanel(body, choice.build, open, afterBuild);
      else showsPanel(body, open);
    });
    if (kind === "choice") {
      const first = panes.get(choices[0]?.key ?? "");
      if (first !== undefined) fillPanel(first);
    }
    return { node: group, panes };
  }
  const pick = document.createElement("fieldset");
  pick.className = "vs-pick";
  // The views' own row, as the tests and the page's other code find it.
  if (kind === "view") pick.dataset.viewPick = "";
  pick.append(el("legend", "", legend));
  if (keep === undefined) group.append(pick);
  const inputs = new Map<string, HTMLInputElement>();
  const show = (key: string): void => {
    for (const [k, p] of panes) {
      if (k === keep) {
        if (key === keep) delete p.dataset.listHidden;
        else p.dataset.listHidden = "";
      } else p.hidden = k !== key;
    }
    const input = inputs.get(key);
    if (input !== undefined && !input.checked) input.checked = true;
    const shown = panes.get(key);
    if (shown !== undefined) fillPanel(shown);
  };
  choices.forEach((choice, i) => {
    const label = document.createElement("label");
    const input = document.createElement("input");
    input.type = "radio";
    input.name = unique;
    input.value = choice.key;
    inputs.set(choice.key, input);
    if (i === 0) input.checked = true;
    input.addEventListener("change", () => {
      if (input.checked) show(choice.key);
    });
    label.append(input, el("span", "", choice.label));
    pick.append(label);
    const body = pane(choice);
    if (i !== 0 && choice.key !== keep) body.hidden = true;
    group.append(body);
    if (choice.build !== undefined)
      deferPanel(body, choice.build, () => show(choice.key), afterBuild);
    else showsPanel(body, () => show(choice.key));
  });
  // A choice inside a view is drawn with its view: its first pane is built
  // now. The views' own first, All obligations, is the caller's to fill.
  if (kind === "choice") {
    const first = panes.get(choices[0]?.key ?? "");
    if (first !== undefined) fillPanel(first);
  }
  return keep === undefined
    ? { node: group, panes }
    : { node: group, panes, pick };
}

/**
 * The page's one view switcher (capsule-viewer#801, #2421): the views as one
 * choice group named `cv-views` (`choiceGroup`), with All the page's own body,
 * always shown, and the others (By day / week, By contact, and on the EU page
 * By obligation) shown after it. The Group row is not a page-level row: it is
 * returned for the caller to draw in the Conversations section. The first
 * view is filled by the caller at draw; each other view is built by its
 * `builds` entry the first time it is shown. Printing needs no listener: the
 * stylesheet hides the other views and shows the list whatever is chosen
 * (#1281, docs/design/report-views.md, Print).
 */
export function viewSwitcher(
  w: Words,
  builds: Readonly<
    Record<Exclude<ViewName, "all" | "obligation">, () => Node>
  > & { readonly obligation?: () => Node },
  noScript: boolean,
  afterBuild: (pane: HTMLElement) => void = () => {},
): {
  node: HTMLElement;
  /** The Group radio row (script only), for the caller to place where it filters. */
  pick: HTMLElement | undefined;
  panels: Readonly<Record<ViewName, HTMLElement>>;
} {
  const keys = VIEWS.filter((key) => key !== "obligation" || builds.obligation);
  const { node, panes, pick } = choiceGroup(
    VIEW_TOGGLES,
    w.t("viewset.group"),
    keys.map((key) => ({
      key,
      label: w.t(key === "all" ? "viewset.list" : `viewset.${key}`),
      ...(key === "all" ? {} : { build: builds[key]! }),
    })),
    noScript,
    "view",
    afterBuild,
    "all",
  );
  // A view the page does not offer still has a pane object, so the slots and
  // the callers that name it stay uniform; nothing shows it.
  const none = document.createElement("div");
  none.hidden = true;
  return {
    node,
    pick,
    panels: {
      all: panes.get("all")!,
      day: panes.get("day")!,
      contact: panes.get("contact")!,
      obligation: panes.get("obligation") ?? none,
    },
  };
}

/**
 * The Conversations Status filter (#2421): All / Met / Missed / Could not
 * decide, as one radio row that sets `data-status-filter` on `scope`, the
 * switcher's node, whose stylesheet hides the conversations and rows of
 * another status. Drawn only where script runs.
 */
export function statusPick(w: Words, scope: HTMLElement): HTMLElement {
  const pick = document.createElement("fieldset");
  pick.className = "vs-pick vs-status";
  pick.append(el("legend", "", w.t("viewset.status")));
  const name = pageName("cv-status");
  const choices: readonly (readonly [string, string])[] = [
    ["all", w.t("viewset.status.all")],
    ["met", w.t("viewset.status.met")],
    ["missed", w.t("viewset.status.missed")],
    ["undecided", w.t("viewset.status.notdecided")],
  ];
  choices.forEach(([key, label], i) => {
    const input = document.createElement("input");
    input.type = "radio";
    input.name = name;
    input.value = key;
    if (i === 0) input.checked = true;
    input.addEventListener("change", () => {
      if (!input.checked) return;
      if (key === "all") delete scope.dataset.statusFilter;
      else scope.dataset.statusFilter = key;
    });
    const row = document.createElement("label");
    row.append(input, el("span", "", label));
    pick.append(row);
  });
  return pick;
}

/**
 * The switcher's stylesheet: inserted once per report beside the frame's,
 * and listed in the page's CSP (core-runtime-styles.ts, which the runtime
 * build turns into go/emitter/runtime-style-hashes.txt). The checked choice's look is a
 * `:has()` rule; the page with script hides every pane but the checked one.
 */
export const VIEWSET_CSS = `
.vs-pick{display:flex;flex-wrap:wrap;align-items:center;gap:6px;margin:16px 0 12px;padding:0;border:0;min-width:0}
.vs-pick legend{float:left;margin:0 6px 0 0;padding:0;font-weight:700}
.vs-pick label{display:inline-flex;align-items:center;gap:6px;padding:6px 12px;border:1px solid var(--rpt-line,var(--aac-lit-line-d0d5dd,#d0d5dd));border-radius:999px;cursor:pointer;background:var(--rpt-surface,var(--aac-lit-surface,#fff))}
.vs-pick label:has(input:checked){border-color:var(--rpt-brand,var(--aac-lit-navy-1f3a5f,#1f3a5f));font-weight:700}
.vs-pick input{margin:0}
.vs-pane[hidden]{display:none}
.vs-claim,.vs-pick label{min-width:0;max-width:100%;overflow-wrap:anywhere}
.vs-claim code{overflow-wrap:anywhere;word-break:break-word}
details.vs-view{margin:8px 0}
details.vs-view>summary{cursor:pointer;font-weight:700;padding:8px 0}
.vs-choice .vs-pick{margin:8px 0}
.vs-row{display:flex;flex-wrap:wrap;gap:4px 12px;align-items:baseline;position:relative}.vs-row>.vs-at{position:absolute}
.vs-group{margin:12px 0}
.vs-group>h3{margin:0 0 6px;font-size:1em;overflow-wrap:anywhere}
.vs-controls{display:flex;flex-wrap:wrap;gap:0 24px;margin:8px 0}
[data-list-hidden] [data-view-conversations],[data-list-hidden] [data-spot-gaps]{display:none}
@media screen{
[data-status-filter="met"] [data-case-status]:not([data-case-status="met"]):not(:has(:target)),[data-status-filter="missed"] [data-case-status]:not([data-case-status="missed"]):not(:has(:target)),[data-status-filter="undecided"] [data-case-status]:not([data-case-status="undecided"]):not(:has(:target)){display:none}
[data-status-filter="met"] .vs-group:not(:has([data-case-status="met"])),[data-status-filter="missed"] .vs-group:not(:has([data-case-status="missed"])),[data-status-filter="undecided"] .vs-group:not(:has([data-case-status="undecided"])){display:none}
}
@media print{.vs-pick{display:none}.vs-pane[data-view-panel]:not([data-view-panel="all"]),details.vs-view{display:none}[data-list-hidden] [data-view-conversations],[data-list-hidden] [data-spot-gaps]{display:block}}
`;

// ---------------------------------------------------------------------------
// The depth control (capsule-viewer#1283)
// ---------------------------------------------------------------------------

/** The page's three views of the contract's three levels (presentation contract section 9.1). */
export const DEPTH_VIEWS = ["summary", "review", "audit"] as const;
export type DepthView = (typeof DEPTH_VIEWS)[number];

/** The control's words: the core's, like the verification banner's. */
export const DEPTH_WORDS = {
  group: "How much to show",
  summary: "Summary",
  review: "Review",
  audit: "Audit",
} as const;

/** What the chosen view shows, said under the control so a closed level is never silent. */
const DEPTH_HINTS: Readonly<Record<DepthView, string>> = {
  summary:
    "The answer and how it was checked. Review adds the rules and conversations; Audit adds the records and proofs.",
  review:
    "The answer, the rules and the conversations. Audit adds the records and proofs.",
  audit:
    "Everything: the answer, the rules and conversations, the records and proofs.",
};

/**
 * The hints of a file of plain records (actionstate#4106): it has no rules or conversations, so it has no Review view,
 * and no hint promises one.
 */
const PLAIN_DEPTH_HINTS: Readonly<Record<DepthView, string>> = {
  summary: "The result of the checks. Audit adds the records and proofs.",
  review: "The result of the checks. Audit adds the records and proofs.",
  audit:
    "Everything in this file: the result of the checks, the records and their proofs.",
};

/** The same hints on a receipt, whose levels hold other things (capsule-viewer#1346). */
const RECEIPT_DEPTH_HINTS: Readonly<Record<DepthView, string>> = {
  summary:
    "The answer and how it was checked. Review adds why; Audit adds the records and proofs.",
  review: "The answer and why. Audit adds the records and proofs.",
  audit: "Everything: the answer, why, and the records and proofs.",
};

/** The control's stylesheet, inserted with it: a core runtime style, so the page's CSP lists its hash. */
export const DEPTH_CONTROL_CSS = `
.cv-depth{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin:0 0 16px;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;font-size:14px}
.cv-depth-label{color:inherit;margin-right:4px}
.cv-depth-hint{flex-basis:100%;margin:0;font-size:13px;color:inherit}
.cv-depth button{font:inherit;padding:6px 14px;border:1px solid #C9CED6;border-radius:8px;background:#fff;color:#1F2933;cursor:pointer;min-height:32px}
@supports (color:light-dark(#000,#fff)){.cv-depth button{border-color:light-dark(#C9CED6,#3d4954);background:light-dark(#fff,#1e242a);color:light-dark(#1F2933,#eef1f3)}}
.cv-depth button[aria-pressed="true"]{background:#1F5C99;border-color:#1F5C99;color:#fff}
.cv-depth button:focus-visible{outline:2px solid #1F5C99;outline-offset:2px}
@supports (color:light-dark(#000,#fff)){.cv-depth button[aria-pressed="true"]{background:light-dark(#1F5C99,#a9c4d8);border-color:light-dark(#1F5C99,#a9c4d8);color:light-dark(#fff,#121212)}.cv-depth button:focus-visible{outline-color:light-dark(#1F5C99,#a9c4d8)}}
@media(max-width:520px){.cv-depth{margin-bottom:6px;gap:4px 6px}.cv-depth .cv-depth-label{flex-basis:100%}.cv-depth[data-depth-receipt] .cv-depth-label{display:none}.cv-depth button{padding:3px 12px;min-height:26px}.cv-depth[data-depth-receipt] .cv-depth-hint[data-depth-hint]{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);clip-path:inset(50%);white-space:nowrap;margin:0;padding:0}}
.cv-depth[data-depth-receipt][data-depth-card]{box-sizing:border-box;width:100%;max-width:var(--cv-rcpt-card-width,37.5rem);margin-inline:auto}
@media print{.cv-depth{display:none}}
`;

/** The view a `?depth=` value names; anything else names none. */
export function readDepthView(search: string): DepthView | undefined {
  const value = new URLSearchParams(search).get("depth");
  return (DEPTH_VIEWS as readonly string[]).includes(value ?? "")
    ? (value as DepthView)
    : undefined;
}

export interface DepthControlInput {
  /** The page's level-1 region and level-2 region, closed on screen by the views that hide them. */
  readonly L1: HTMLElement;
  readonly L2: HTMLElement;
  /** Where the control goes: it is placed right after this node. */
  readonly after: HTMLElement | null;
  /** The control's parent when `after` is none: it goes first in it. */
  readonly into: HTMLElement;
  /** The report's own root: it records the view shown, so one report's Summary restyles no other. */
  readonly report: HTMLElement;
  /**
   * On a Result page, the part of level 0 a module draws after the strip, the counts and the identity
   * line: the sheet of rules and cases, which Summary leaves to Review. Everything after the control
   * in this node is wrapped and closed with level 1 (contract 9.1 gives level 0 one screen).
   */
  readonly body?: HTMLElement;
  readonly initial: DepthView;
  /** The view an address that names none restores to; Audit when absent. */
  readonly fallback?: DepthView;
  /** A receipt page's control: in its card column, with the receipt's own hints. */
  /** The receipt is the one narrow centred card (x-deal-v1): the control takes its width. */
  readonly card?: boolean;
  readonly receipt?: boolean;
  /** Level 1 holds only a list of records: no Review view, and level 1 is shown with level 2. */
  readonly plain?: boolean;
  /** The window whose address carries `?depth=`; undefined where the page does not own it (an embedded copy). */
  readonly address?: Window;
  /** The page this control belongs to, whose claim on `address` it checks before it reads or writes it. */
  readonly page?: Element;
}

/** The page that owns each window's `?depth=` address: the first one drawn there while it is on screen. */
const addressOwner = new WeakMap<Window, WeakRef<Element>>();

/** Whether this page may read and write the window's address; two pages in one window cannot share it. */
export function claimDepthAddress(win: Window, page: Element): boolean {
  const held = addressOwner.get(win)?.deref();
  if (held !== undefined && held !== page && held.isConnected) return false;
  addressOwner.set(win, new WeakRef(page));
  return true;
}

/** Whether the page still holds the window's address (a page put back after another took it does not). */
function ownsAddress(win: Window, page: Element | undefined): boolean {
  return page === undefined || addressOwner.get(win)?.deref() === page;
}

/** What a window's events do to a control, held by the control's own node. */
interface WindowControl {
  print(on: boolean): void;
  /** The window went back or forward to a history entry: show the view its address names. */
  restore?(): void;
}
const windowControls = new WeakMap<HTMLElement, WindowControl>();
/** Per window, the controls its events switch: weakly held, so a page that goes away is not kept alive by its window. */
const windowWatch = new WeakMap<Window, Set<WeakRef<HTMLElement>>>();

/** One set of listeners per window, however many pages it draws. */
function watchWindow(win: Window | null, group: HTMLElement): void {
  if (win === null) return;
  let watched = windowWatch.get(win);
  if (watched === undefined) {
    const set = new Set<WeakRef<HTMLElement>>();
    watched = set;
    windowWatch.set(win, set);
    const each = (act: (c: WindowControl) => void): void => {
      for (const ref of set) {
        const node = ref.deref();
        const control =
          node === undefined ? undefined : windowControls.get(node);
        // Only a page that was collected goes; one taken out of the document for a moment may come back.
        if (node === undefined || control === undefined) set.delete(ref);
        else if (node.isConnected) act(control);
      }
    };
    // Capture, so print opens the levels before a card's own print listener looks at them.
    win.addEventListener("beforeprint", () => each((c) => c.print(true)), true);
    win.addEventListener("afterprint", () => each((c) => c.print(false)), true);
    // Back or forward to a history entry: the view its address names, then the anchor reveals what it
    // needs (a reveal raises the view, never lowers it). Link clicks and reveals raise no popstate.
    win.addEventListener("popstate", () => each((c) => c.restore?.()));
  }
  watched.add(new WeakRef(group));
}

/**
 * The visible depth control: Summary (the answer and its trust line, level 0
 * only), Review (levels 0 and 1) and Audit (every level). A view that does
 * not show a level closes its region on screen; the region stays in the
 * document and in print, and a link, an address or a reveal that lands
 * inside a closed region opens it first (`revealDepth`), so no finding or
 * target is ever hidden (contract I2). The toggles keep their own state. The
 * chosen view is written to `?depth=` where the page owns its address, so a
 * shared link opens at the same view, and the hash is left alone.
 */
export function installDepthControl(input: DepthControlInput): void {
  const doc = input.L1.ownerDocument;
  const group = doc.createElement("div");
  group.className = "cv-depth";
  group.setAttribute("role", "group");
  group.setAttribute("aria-label", DEPTH_WORDS.group);
  group.dataset.depthControl = "";
  const plain = input.plain === true;
  const hints =
    input.receipt === true
      ? RECEIPT_DEPTH_HINTS
      : plain
        ? PLAIN_DEPTH_HINTS
        : DEPTH_HINTS;
  // A plain file's Review would add nothing: an address that asks for it gets Audit.
  const shown = (view: DepthView): DepthView =>
    plain && view === "review" ? "audit" : view;
  if (input.receipt === true) group.dataset.depthReceipt = "";
  if (input.card === true) group.dataset.depthCard = "";
  const label = doc.createElement("span");
  label.className = "cv-depth-label";
  label.textContent = DEPTH_WORDS.group;
  group.append(label);
  const style = doc.createElement("style");
  style.textContent = DEPTH_CONTROL_CSS;
  group.append(style);
  const buttons = new Map<DepthView, HTMLButtonElement>();
  const hint = doc.createElement("p");
  hint.className = "cv-depth-hint";
  hint.dataset.depthHint = "";
  let current: DepthView = shown(input.initial);
  // The screen's views only: print, like a page with no script, shows every level.
  let printing = false;
  let sheet: HTMLElement | undefined;
  // The producer's findings are presentation text in level 1, which Summary closes: on Summary one
  // line stands where the section was, with its own heading and count, and links into it (the link
  // opens Review). Every finding stays one click away.
  const findings = input.L1.querySelector<HTMLElement>(
    '[data-section="findings"]',
  );
  let findingsLine: HTMLParagraphElement | undefined;
  const heading = findings?.querySelector("h2")?.textContent?.trim() ?? "";
  // A section with no heading of its own has no words for the line: it is left out.
  if (findings !== null && heading !== "") {
    if (findings.id === "") findings.id = "producer-findings";
    const count = findings.querySelectorAll("[data-finding]").length;
    findingsLine = doc.createElement("p");
    findingsLine.className = "cv-depth-hint";
    findingsLine.dataset.findingsLine = "";
    findingsLine.hidden = true;
    const link = doc.createElement("a");
    link.href = `#${findings.id}`;
    link.textContent = `${heading}: ${count}, shown in Review`;
    findingsLine.append(link);
  }
  const apply = (): void => {
    if (findingsLine !== undefined)
      findingsLine.hidden = printing || current !== "summary";
    if (sheet !== undefined)
      sheet.hidden = printing ? false : current === "summary";
    input.L1.hidden = printing
      ? false
      : plain
        ? current !== "audit"
        : current === "summary";
    input.L2.hidden = printing ? false : current !== "audit";
    for (const [name, button] of buttons)
      button.setAttribute("aria-pressed", String(name === current));
    group.dataset.depthView = current;
    input.report.dataset.depthShown = current;
    hint.textContent = hints[current];
  };
  const choose = (next: DepthView, write: boolean): void => {
    current = shown(next);
    apply();
    const win = input.address;
    // Only the page that owns the window's address writes it.
    if (write && win !== undefined && ownsAddress(win, input.page)) {
      try {
        const url = new URL(win.location.href);
        url.searchParams.set("depth", current);
        win.history.replaceState(win.history.state, "", url);
      } catch {
        // An address that cannot be rewritten keeps the view for this page only.
      }
    }
  };
  for (const name of DEPTH_VIEWS.filter((view) => shown(view) === view)) {
    const button = doc.createElement("button");
    button.type = "button";
    button.textContent = DEPTH_WORDS[name];
    button.addEventListener("click", () => choose(name, true));
    buttons.set(name, button);
    group.append(button);
  }
  // What a link, address or reveal inside a closed region needs: the view that shows it.
  onDepthReveal(input.L1, () => {
    if (current === "summary") choose("review", false);
  });
  onDepthReveal(input.L2, () => {
    if (current !== "audit") choose("audit", false);
  });
  const win = input.address;
  windowControls.set(group, {
    print: (on) => {
      printing = on;
      apply();
    },
    ...(win === undefined
      ? {}
      : {
          restore: () => {
            if (!ownsAddress(win, input.page)) return;
            choose(
              readDepthView(win.location.search) ?? input.fallback ?? "audit",
              false,
            );
            // A fragment navigation raises popstate too: what the address names opens again.
            revealAddress(doc);
          },
        }),
  });
  watchWindow(doc.defaultView, group);
  group.append(hint);
  if (findingsLine !== undefined) group.append(findingsLine);
  if (input.after === null) input.into.prepend(group);
  else input.after.after(group);
  if (input.body !== undefined) {
    const after = [...input.body.childNodes].slice(
      [...input.body.childNodes].indexOf(group) + 1,
    );
    // A notice the module put first (a refused wording layer, a missing contract text) stays on every
    // view: with one, the sheet is left open.
    const NOTICE = '[data-wording="refused"], [data-contract-text]';
    const noticed = after.some((n) => {
      const el = n as Partial<Element>;
      return (
        el.querySelector !== undefined &&
        (el.matches?.(NOTICE) === true || el.querySelector(NOTICE) !== null)
      );
    });
    if (after.length > 0 && !noticed) {
      sheet = doc.createElement("div");
      sheet.dataset.region = "L0-sheet";
      sheet.append(...after);
      input.body.append(sheet);
      onDepthReveal(sheet, () => {
        if (current === "summary") choose("review", false);
      });
    }
  }
  apply();
}
