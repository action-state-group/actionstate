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
 */
export function choiceGroup(
  name: string,
  legend: string,
  choices: readonly Choice[],
  noScript: boolean,
  kind: "view" | "choice",
  afterBuild: (pane: HTMLElement) => void = () => {},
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
      const toggle = document.createElement("details");
      toggle.className = "vs-view";
      toggle.setAttribute("name", unique);
      toggle.dataset.viewChoice = choice.key;
      if (i === 0) toggle.open = true;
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
  pick.append(el("legend", "", legend));
  group.append(pick);
  const inputs = new Map<string, HTMLInputElement>();
  const show = (key: string): void => {
    for (const [k, p] of panes) p.hidden = k !== key;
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
    if (i !== 0) body.hidden = true;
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
  return { node: group, panes };
}

/**
 * The page's one view switcher (capsule-viewer#801): the four views as one
 * choice group named `cv-views` (`choiceGroup`). All obligations is filled
 * by the caller at draw; each other view is built by its `builds` entry the
 * first time it is shown.
 */
/** The All obligations panels of the page's view switchers, held weakly: a render that is dropped is not kept alive by the print listeners. */
const printPanes = new Set<WeakRef<HTMLElement>>();
let printWatched = false;

/**
 * Printing from another view shows All obligations' cards (#1281;
 * docs/design/report-views.md, Print): while the page prints, each switcher's
 * All panel shows its cards and what no card says, though another view is
 * shown. One pair of listeners serves every switcher.
 */
function watchPrinting(): void {
  if (printWatched || typeof window === "undefined") return;
  printWatched = true;
  window.addEventListener("beforeprint", () => {
    for (const ref of printPanes) {
      const pane = ref.deref();
      if (pane === undefined) printPanes.delete(ref);
      else if (pane.hidden) {
        pane.hidden = false;
        pane.dataset.printCardsOnly = "";
      }
    }
  });
  window.addEventListener("afterprint", () => {
    for (const ref of printPanes) {
      const pane = ref.deref();
      if (pane === undefined) printPanes.delete(ref);
      else if ("printCardsOnly" in pane.dataset) {
        delete pane.dataset.printCardsOnly;
        pane.hidden = true;
      }
    }
  });
}

export function viewSwitcher(
  w: Words,
  builds: Readonly<Record<Exclude<ViewName, "all">, () => Node>>,
  noScript: boolean,
  afterBuild: (pane: HTMLElement) => void = () => {},
): { node: HTMLElement; panels: Readonly<Record<ViewName, HTMLElement>> } {
  const { node, panes } = choiceGroup(
    VIEW_TOGGLES,
    w.t("viewset.legend"),
    VIEWS.map((key) => ({
      key,
      label: w.t(`viewset.${key}`),
      ...(key === "all" ? {} : { build: builds[key] }),
    })),
    noScript,
    "view",
    afterBuild,
  );
  // Printing a view prints the page's one copy of each case's card, which is
  // in All obligations (#1281; docs/design/report-views.md, Print): while the
  // page prints, All's panel shows its cards and what no card says, though
  // another view is shown.
  const all = panes.get("all")!;
  for (const ref of printPanes)
    if (ref.deref() === undefined) printPanes.delete(ref);
  printPanes.add(new WeakRef(all));
  watchPrinting();
  return {
    node,
    panels: {
      all,
      day: panes.get("day")!,
      contact: panes.get("contact")!,
      obligation: panes.get("obligation")!,
    },
  };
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
details.vs-view{margin:8px 0}
details.vs-view>summary{cursor:pointer;font-weight:700;padding:8px 0}
.vs-choice .vs-pick{margin:8px 0}
.vs-row{display:flex;flex-wrap:wrap;gap:4px 12px;align-items:baseline}
.vs-group{margin:12px 0}
.vs-group>h3{margin:0 0 6px;font-size:1em;overflow-wrap:anywhere}
@media print{.vs-pick{display:none}.vs-view[data-view-choice="all"]:not([open])::details-content{content-visibility:visible;display:block}.vs-view[data-view-choice="all"]:not([open])>summary{display:none}.vs-view[data-view-choice="all"]:not([open]) .vs-pane>:not([data-view-conversations]):not([data-spot-gaps]){display:none}.vs-pane[data-print-cards-only]>:not([data-view-conversations]):not([data-spot-gaps]){display:none}}
`;
