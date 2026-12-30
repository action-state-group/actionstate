// SPDX-License-Identifier: BSD-3-Clause
import { firstScreenTemplate } from "./first-screen-wording.js";
import { shortHex } from "./record-page.js";
import { trustBall, type TrustGlyphState } from "./trust-glyph.js";
import { recordTarget } from "./record-scope.js";
import {
  claimRef,
  claimText,
  claimsDerived,
  expandMarksIn,
  modelText,
  sourcedDerived,
  sourcedList,
} from "./report-marks.js";
import {
  parseJudgeProbabilities,
  type ConversationTranscript,
  type ReportState,
  type ResultClaim,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { isNestedRecord, signedEvidence } from "./case-nested.js";
import { relabelBuilt } from "./checkpoint-checked.js";
import type { Words } from "./contract-report-wording.js";
import { tagSource } from "./report-legend.js";

/**
 * The three levels of a human-facing report:
 *
 *   summary  -- what was checked and the result per rule, in plain words
 *   level 1  -- toggle: the conversations behind a line, listed as cards,
 *               each a header line (its case, result, why, model)
 *   level 2  -- toggle: one case, opened (capsule-viewer#963, section 6a of
 *               docs/design/report-visual-redesign.md): its card shows its
 *               rules, the spot check and the conversation in place, none a
 *               toggle of its own (`caseCard`); elsewhere, the proofs a
 *               level-1 toggle holds
 *   level 3  -- the lowest level, one record's page (record-page.ts): its
 *               producer envelope, its capsule JSON and the ladder of what
 *               each proof proves. Steven's Outcomes frame 8 draws it, so the
 *               old bar on a third level is lifted for it and for nothing
 *               else. It is reached by a link from a card's proofs or from
 *               "Records in this bundle", and it sits at the record's entry
 *               in the core's records list, never inside a level-1 or
 *               level-2 toggle, and holds no toggle (`nestingProblems`).
 *
 * A reader toggles once to see the conversations, toggles again to open one
 * of them, and follows a link from there to a record's page. No <details> ever sits inside more than one other <details>, a
 * level-1 toggle never holds another level-1 toggle, and the cards' toggles
 * go no deeper than level 2.
 *
 * Shared by both groupings of the contract-report module (contract-report.ts:
 * outcome-report-view.ts and compliance-view.ts). Everything here draws only
 * from values the callers already read from the verified bundle; it reads
 * nothing itself. Its words come from the card's wording pack (`Words`).
 * Toggles are native <details> (keyboard-accessible, no script-driven modal);
 * a toggle's body is built the first time it is opened, a case's card
 * included, so a month of conversations does not multiply the page's DOM
 * for content nobody read. A page that runs no script has every
 * body built before it is written (`fillForNoScript`).
 */

function element(tag: string, text?: string): HTMLElement {
  const value = document.createElement(tag);
  if (text !== undefined) value.textContent = text;
  return value;
}

/** A count and its noun, as one word of the first screen's pack. */
function counting(key: string, said: string, count: number): HTMLElement {
  return packWord("span", `${key}.${count === 1 ? "one" : "many"}`, {
    n: said,
  });
}

/** A first-screen word outside the report pack, marked with its key, each placeholder's value in its own mark. */
function packWord(
  tag: string,
  key: string,
  vars: Readonly<Record<string, string | number | Node>> = {},
): HTMLElement {
  const value = element(tag);
  // The template split at its placeholders: every odd part is a name.
  firstScreenTemplate(key)
    .split(/\{(\w+)\}/u)
    .forEach((part, i) => {
      if (i % 2 === 0) {
        if (part !== "") value.append(part);
        return;
      }
      const filled = vars[part]!;
      const slot = element("span");
      slot.append(typeof filled === "object" ? filled : String(filled));
      slot.dataset.ph = part;
      value.append(slot);
    });
  value.dataset.src = "pack";
  value.dataset.key = key;
  return value;
}

function el(tag: string, className: string, text?: string): HTMLElement {
  const value = element(tag, text);
  value.className = className;
  return value;
}

// ---------------------------------------------------------------------------
// Toggles
// ---------------------------------------------------------------------------

/**
 * A level-1 or level-2 toggle. `summary` is what the closed toggle says;
 * `build` makes the body on first open (or at once with `eager`).
 */
export function levelToggle(
  level: 1 | 2,
  summary: string | HTMLElement,
  build: () => Node,
  options: { className?: string; eager?: boolean } = {},
): HTMLDetailsElement {
  const details = document.createElement("details");
  details.className = `lv lv${level}${options.className === undefined ? "" : ` ${options.className}`}`;
  details.dataset.level = String(level);
  const head = document.createElement("summary");
  head.append(toggleGlyph());
  if (typeof summary === "string") head.append(summary);
  else head.append(summary);
  details.append(head);
  deferBody(details, build, options.eager === true);
  return details;
}

/**
 * The toggle's glyph, drawn first in its summary (the Terms Pack toggle
 * frame): the triangle itself comes from the stylesheet, closed or open, so
 * it is not text a reader copies and it is the same on a static page. Its
 * colour says who opens the region (`details.lv[data-opened-by]`, set by
 * `applyDepth` for a region the view's depth opened; the reader's click is
 * the default).
 */
export function toggleGlyph(): HTMLElement {
  const glyph = el("span", "tg");
  glyph.setAttribute("aria-hidden", "true");
  return glyph;
}

/**
 * A <details> whose body is built the first time it opens, or at once with
 * `eager`, into the toggle itself or into `into` (a table row's detail cell). Until then it is marked `data-body="pending"`, and
 * `fillPendingBodies` can build it without opening it.
 */
export function deferBody(
  details: HTMLDetailsElement,
  build: () => Node,
  eager = false,
  into: HTMLElement = details,
): void {
  const fill = (): void => {
    if (details.dataset.body !== "pending") return;
    pendingToggles.delete(details);
    details.dataset.body = "built";
    into.append(expandMarksIn(build()));
    paintCaseGlyphs(into);
    anchorCases(into);
    openBuiltToDepth(into);
    openSoleCard(into);
    relabelBuilt(into);
  };
  // A toggle the view opened that the reader then closes is the reader's.
  details.addEventListener("toggle", () => {
    if (!details.open) delete details.dataset.openedBy;
  });
  details.dataset.body = "pending";
  // A body built into a cell outside the toggle (an expandable row's detail
  // row) is shown by that toggle, which is not its ancestor; an eager body
  // too, so revealing or printing a card in it knows the toggle.
  if (into !== details) bodyOwners.set(into, details);
  bodyHosts.set(details, into);
  if (eager) {
    fill();
    return;
  }
  pendingToggles.set(details, fill);
  details.addEventListener("toggle", () => {
    if (details.open) fill();
  });
}

/** Each toggle's pending fill, keyed weakly by the toggle. */
const pendingToggles = new WeakMap<HTMLDetailsElement, () => void>();

/** The toggle that shows a body built outside it, keyed weakly by the body's host. */
const bodyOwners = new WeakMap<HTMLElement, HTMLDetailsElement>();

/** Where each toggle builds its body (itself, or a detail row's cell), keyed weakly by the toggle. */
const bodyHosts = new WeakMap<HTMLDetailsElement, HTMLElement>();

/**
 * Opens a toggle, its body built now, and in what it shows the card of each
 * case (`caseCard`): what a not-met link opens (capsule-viewer#963, section
 * 6a; presentation contract 9.1: every not_met claim of the row shown, not
 * only the first). A case with no card in that body (an EU row's reference
 * to a session listed elsewhere) opens its card where the page holds it
 * (`revealCase`). Returns the cards opened, in `caseIds` order, each once.
 */
export function openCasesIn(
  toggle: HTMLDetailsElement,
  caseIds: readonly string[],
): HTMLDetailsElement[] {
  const doc = toggle.ownerDocument;
  if (!toggle.open || toggle.dataset.body === "pending") openToggle(toggle);
  const host = bodyHosts.get(toggle) ?? toggle;
  const cards: HTMLDetailsElement[] = [];
  for (const caseId of new Set(caseIds)) {
    let card = [
      ...host.querySelectorAll<HTMLDetailsElement>("details[data-case-card]"),
    ].find((c) => c.dataset.case === caseId);
    if (card === undefined) {
      revealCase(doc, caseId);
      card =
        doc
          .getElementById(caseAddress(caseId))
          ?.closest<HTMLDetailsElement>("details[data-case-card]") ?? undefined;
    }
    if (card === undefined) continue;
    showThroughStatus(card);
    if (!card.open) openToggle(card);
    cards.push(card);
  }
  return cards;
}

/**
 * Builds every body under `root` that `selector` names and is still
 * pending -- toggle bodies and conversation bodies alike, and the ones those
 * bodies bring -- leaving every toggle open or closed as it was. The static
 * package builds every body this way (`fillForNoScript`), so a toggle a
 * reader opens on a page that runs no script is not empty. Returns how
 * many bodies it built.
 */
export function fillPendingBodies(
  root: ParentNode,
  selector = '[data-body="pending"]',
): number {
  let built = 0;
  for (;;) {
    const pending = [...root.querySelectorAll<HTMLElement>(selector)];
    const fills = pending
      .map((host) =>
        host.localName === "details"
          ? pendingToggles.get(host as HTMLDetailsElement)
          : undefined,
      )
      .filter((fill): fill is () => void => fill !== undefined);
    if (fills.length === 0) return built;
    for (const fill of fills) fill();
    built += fills.length;
  }
}

/**
 * For a page that runs no script (the static package,
 * presentation-builder.ts): builds every body still pending under `root`,
 * and the ones those bodies bring, so opening any toggle shows what it
 * shows where script runs (capsule-viewer#67). Each conversation is kept
 * once, in the core's records section: a card's conversation becomes a
 * link to it (`linkConversations`), including the conversations a body
 * brings when it is built. Every toggle stays open or closed as it was,
 * except where the host opened a region to L2, as on the scripted page.
 * Returns how many bodies it built; a body with no fill registered here
 * stays pending, for the caller to report.
 */
export function fillForNoScript(root: ParentNode): number {
  // Every view's panel, in view order, then the bodies they bring, and again
  // while a built body brings another panel.
  let built = 0;
  for (;;) {
    const panels = fillPanels(root);
    linkConversations(root);
    const more = fillPendingBodies(root, '[data-body="pending"]');
    if (panels + more === 0) return built;
    built += panels + more;
  }
}

/**
 * The one nesting rule for every report page (SEAMS ruling 11): a level-2
 * toggle may sit inside a level-1 toggle, and nothing deeper. Returns every
 * breach in `root`, by the summary text of the offending toggle: a toggle
 * inside two others, a level-1 toggle inside another toggle, or a level-2
 * toggle inside anything but a level-1 toggle (another level 2, say). A
 * level-3 record page (`data-level="3"`) keeps to the same rule from the
 * other side: it sits in no level-1 or level-2 toggle and holds no toggle.
 * The static page's view toggles (`details[name="cv-views"]`, the views of
 * capsule-viewer#801, and the choices inside a view, all marked
 * `data-view-choice`) are page chrome, not report levels: the rule counts
 * the toggles inside a view, and a view toggle is never counted as an
 * ancestor (docs/design/report-views.md section 6, No script), and so is a
 * first screen's fold (`data-first-fold`).
 * Empty when the page keeps the rule. Run it over a page with every toggle
 * opened, so lazily built bodies are counted.
 */
export function nestingProblems(root: ParentNode): string[] {
  const problems: string[] = [];
  for (const details of root.querySelectorAll("details")) {
    // The first screen's two folds hold the page, they are not a level of it
    // (actionstate#3307).
    const chrome = (d: HTMLElement): boolean =>
      d.dataset.viewChoice !== undefined || d.dataset.firstFold !== undefined;
    if (chrome(details)) continue;
    const outer: HTMLDetailsElement[] = [];
    for (
      let at = details.parentElement?.closest("details");
      at !== null && at !== undefined;
      at = at.parentElement?.closest("details")
    )
      if (!chrome(at)) outer.push(at);
    const name = JSON.stringify(
      details.querySelector(":scope > summary")?.textContent ?? "",
    );
    if (outer.length > 1)
      problems.push(`${name} is nested ${outer.length + 1} toggles deep`);
    else if (outer.length === 1 && outer[0]!.dataset.level !== undefined) {
      if (details.dataset.level !== "2")
        problems.push(`${name} is not level 2 but sits inside a toggle`);
      else if (outer[0]!.dataset.level !== "1")
        problems.push(
          `${name} is level 2 but sits inside a level-${outer[0]!.dataset.level} toggle, not a level-1 one`,
        );
    }
  }
  for (const page of root.querySelectorAll<HTMLElement>('[data-level="3"]')) {
    const name = JSON.stringify(page.dataset.recordPage ?? "");
    if (
      page.closest('details[data-level="1"], details[data-level="2"]') !== null
    )
      problems.push(
        `record page ${name} sits inside a level-1 or level-2 toggle`,
      );
    if (page.querySelector("details") !== null)
      problems.push(`record page ${name} holds a toggle`);
  }
  return problems;
}

/**
 * At depth L2 everything is open (presentation contract section 9.1),
 * including the toggles a body holds when it is built after the page was
 * drawn: inside a region the host opened to L2 (`data-open-all`), a newly
 * built body's toggles open too.
 */
export function openBuiltToDepth(body: HTMLElement): void {
  if (body.closest("[data-open-all]") === null) return;
  for (const toggle of body.querySelectorAll<HTMLDetailsElement>("details.lv"))
    if (!toggle.open) {
      toggle.dataset.openedBy = "view";
      openToggle(toggle);
    }
}

/** Opens a toggle and builds its body now (tests, print). */
export function openToggle(details: HTMLDetailsElement): void {
  details.open = true;
  // The event of the element's own window: a static page is drawn into a
  // document that is not the global one.
  const view = details.ownerDocument.defaultView;
  details.dispatchEvent(new (view === null ? Event : view.Event)("toggle"));
}

/**
 * A case's card (capsule-viewer#963, docs/design/report-visual-redesign.md
 * section 6a): one conversation of the Outcomes page or one session of the
 * EU AI Act page, as the level-2 toggle of the list that holds it. Its
 * summary is the card's header line; its body, built the first time it
 * opens (`foldCase`), shows the rules, the spot check and the conversation
 * in place, none of them a toggle of its own, so the page keeps two levels
 * (`nestingProblems`). The caller fills in the header and the card's marks
 * (`data-case`, `data-conversation`, ...), then calls `foldCase`.
 */
export function caseCard(className: string): HTMLDetailsElement {
  const card = document.createElement("details");
  card.className = `lv lv2 ${className}`;
  card.dataset.level = "2";
  card.dataset.caseCard = "";
  return card;
}

/**
 * Gives a card (`caseCard`) its summary, `head` with the toggle's glyph
 * first, and its body, built the first time the card opens, into a slot
 * that holds the case's address (`anchorCases`): a link to the case lands
 * inside the card, so a browser opens the card around it even on a page
 * that runs no script. Closed when its list opens; a list of one card opens
 * it (`openSoleCard`). Printing opens it when its list is open
 * (`watchPrint`).
 */
export function foldCase(
  card: HTMLDetailsElement,
  head: HTMLElement,
  build: () => Node,
): void {
  const summary = document.createElement("summary");
  summary.className = head.className;
  summary.append(toggleGlyph(), ...head.childNodes);
  // The report's trust glyph, the same ball as its trust line's (#1285), beside the card's title. A card is built before
  // it is attached, and a list can build its cards long after the page was drawn, so the report that holds the card
  // (the nearest `data-trust-state`) is read once the card has been placed: at the end of the page's draw
  // (`paintCaseGlyphs`) for the cards already there, and in a microtask for one built later.
  queueMicrotask(() => paintCaseGlyph(card));
  const slot = el("div", "conv-slot");
  slot.dataset.caseSlot = "";
  card.append(summary, slot);
  deferBody(card, build, false, slot);
  watchPrint(card.ownerDocument);
}

/**
 * A list of exactly one case's card opens that card when the list's body is
 * built (section 6a); a longer list leaves every card closed, header lines
 * only.
 */
function openSoleCard(body: HTMLElement): void {
  if (body.closest("[data-case-card]") !== null) return;
  const cards = body.querySelectorAll<HTMLDetailsElement>(
    "details[data-case-card]",
  );
  if (cards.length === 1 && !cards[0]!.open) openToggle(cards[0]!);
}

/** Whether every toggle that shows `node` is open: each <details> around it, and the owner of each detail row that holds it. */
function shownOpen(node: Element): boolean {
  for (let at = node.parentElement; at !== null; at = at.parentElement) {
    if (at.localName === "details" && !(at as HTMLDetailsElement).open)
      return false;
    // A view or choice not shown (capsule-viewer#801) is not printed.
    if ((at as HTMLElement).hidden) return false;
    const owner = bodyOwners.get(at);
    if (owner !== undefined && !owner.open) return false;
  }
  return true;
}

const printWatched = new WeakSet<Document>();

/** The trust glyph on one case card's head, taken from the report that holds the card; none twice, none outside a report. */
function paintCaseGlyph(card: HTMLElement): void {
  const summary = card.querySelector(":scope > summary");
  const trust = card.closest<HTMLElement>("[data-trust-state]")?.dataset
    .trustState as TrustGlyphState | undefined;
  if (
    summary === null ||
    trust === undefined ||
    summary.querySelector("[data-trust-glyph]") !== null
  )
    return;
  summary.firstElementChild?.after(trustBall(card.ownerDocument, trust, 20));
}

/** The glyph on every case card already on the page (#1285); a card a list builds later paints itself. */
export function paintCaseGlyphs(root: ParentNode): void {
  for (const card of root.querySelectorAll<HTMLElement>(
    "details[data-case-card]",
  ))
    paintCaseGlyph(card);
}

/**
 * One `beforeprint` listener per document: every case's card inside a list
 * that is already open is opened for the print, its body built now, since a
 * folded card on paper would lose its evidence (section 6a); a card in a
 * closed list stays as it is, as every other toggle does. `afterprint`
 * closes again only the cards it opened, so each card is left as the reader
 * had it. A page that runs no script has every body built already and shows
 * a closed card's body in print through `levelCss`'s print rule
 * (`::details-content`); a card in a closed list stays hidden with its list.
 */
function watchPrint(doc: Document): void {
  const view = doc.defaultView;
  if (view === null || printWatched.has(doc)) return;
  printWatched.add(doc);
  let opened: HTMLDetailsElement[] = [];
  view.addEventListener("beforeprint", () => {
    for (const card of doc.querySelectorAll<HTMLDetailsElement>(
      "details[data-case-card]:not([open])",
    ))
      if (shownOpen(card)) {
        openToggle(card);
        opened.push(card);
      }
  });
  view.addEventListener("afterprint", () => {
    for (const card of opened) card.open = false;
    opened = [];
  });
}

// ---------------------------------------------------------------------------
// Result words: from the card's wording pack
// ---------------------------------------------------------------------------

/**
 * Result words never come from the bundle: presentation contract section 6
 * forbids a bundle-carried setting from choosing wording. They come from the
 * card's wording pack (contract-report-wording.ts), which ships with the
 * viewer. The default packs speak the plain set (met, not met, did not
 * apply, could not decide); a pack may speak the grade ladder (established,
 * failed, not present, inconclusive, not checked) instead, and so tell the
 * three undecided cases apart.
 */

export type RuleVerdict =
  | "met"
  | "not_met"
  | "not_evaluable"
  | "failed"
  | "unsupported"
  | "not_applicable"
  // Result v0 section 4.2: judged, its own count, never met.
  | "out_of_scope"
  // Result v0 section 4.3: readiness only, never counted (EU card only:
  // the outcome card draws no criterion for a later claim).
  | "not_yet_in_force";

export type Tone = "ok" | "bad" | "na" | "ne";

export interface Worded {
  readonly word: string;
  readonly tone: Tone;
}

/**
 * Whether a judge ran on one rule, as far as the bundle shows: `yes` when
 * its disclosed report states a judge pin, `no` when the disclosed report
 * states none, `withheld` when the bundle withholds the report, `unknown`
 * when the report is supplied but does not match what was sealed, cannot be
 * read or does not check out, or is not carried at all. In every case but
 * `yes` and `no` the bundle cannot say.
 */
export type Judged = "yes" | "no" | "withheld" | "unknown" | "recomputed";

export function judgedOf(
  reportState: ReportState | undefined,
  judgePinDigest: string | undefined,
  /** A recomputed rule has no judge: its own words, whatever a report says (#1353). */
  tier?: string,
): Judged {
  if (tier === "recomputed") return "recomputed";
  if (reportState === "withheld") return "withheld";
  if (reportState !== "disclosed") return "unknown";
  return judgePinDigest === undefined ? "no" : "yes";
}

/** Each drawn model's placeholder claims (`placeholderClaims`), for `ruleHelp`. */
export const PLACEHOLDER_CLAIMS = new WeakMap<object, ReadonlySet<string>>();

/**
 * The sentence that says what a rule's result label means, by the claim's own
 * method (#2995 B), or undefined where this page cannot say which it was.
 */
export function ruleHelp(
  verdict: RuleVerdict | "no_claim",
  claim: {
    readonly tier: string | undefined;
    readonly judged: Judged;
    readonly reportState: ReportState | undefined;
    /** The claim's judge pin names a mock, or says no model read the case. */
    readonly placeholder: boolean;
    /** The conversation's own date is before the rule's first day. */
    readonly beforeInForce?: boolean;
  },
  w: Words,
): string | undefined {
  const help = (key: string): string => w.t(`${w.grouping}.help.${key}`);
  if (verdict === "no_claim" || verdict === "out_of_scope")
    return help(verdict);
  // "Not yet in force" is judged against the report's own date, so the
  // sentence about the conversation is said only where its date shows it.
  if (verdict === "not_yet_in_force")
    return claim.beforeInForce === true ? help(verdict) : undefined;
  if (verdict !== "met" && verdict !== "not_met" && verdict !== "not_evaluable")
    return undefined;
  if (claim.tier === "recomputed")
    // "Did not settle it" only where the check's report shows that it ran.
    return verdict !== "not_evaluable" || claim.reportState === "disclosed"
      ? help(`code.${verdict}`)
      : undefined;
  if (claim.tier !== "judged") return undefined;
  if (claim.placeholder) return help("placeholder");
  return verdict !== "not_evaluable" || claim.judged === "yes"
    ? help(`judged.${verdict}`)
    : undefined;
}

/**
 * One rule's result in words, from the card's own grouping prefix
 * (`lines.verdict.*` or `groups.verdict.*`: the bare `verdict.*` namespace
 * stays contract-report/v1 §3's). `judged` picks among the pack's four
 * words for a rule nobody could decide: a judge ran and could not decide
 * (`.not_evaluable.judged`), none ran (`.unjudged`), the bundle
 * withholds the report that would say which (`.withheld`), or a judge's
 * report is cited but this bundle does not carry a readable copy of it --
 * mismatched, unreadable, invalid, or simply not carried (`.unavailable`),
 * never `.withheld`, which would claim more than those states show. A
 * failed or unsupported claim failed verification, or its evidence is
 * missing; it is never "not checked".
 */
export function ruleWord(
  verdict: RuleVerdict,
  judged: Judged,
  w: Words,
): Worded {
  const v = (key: string): string => w.t(`${w.grouping}.verdict.${key}`);
  switch (verdict) {
    case "failed":
      return { word: v("failed"), tone: "ne" };
    case "unsupported":
      return { word: v("unsupported"), tone: "ne" };
    case "met":
      return { word: v("met"), tone: "ok" };
    case "not_met":
      return { word: v("not_met"), tone: "bad" };
    case "not_applicable":
      return { word: v("not_applicable"), tone: "na" };
    case "out_of_scope":
      return { word: v("out_of_scope"), tone: "na" };
    case "not_yet_in_force":
      return { word: v("not_yet_in_force"), tone: "na" };
    case "not_evaluable":
      return {
        word: v(
          judged === "yes"
            ? "not_evaluable.judged"
            : judged === "no"
              ? "not_evaluable.unjudged"
              : judged === "withheld"
                ? "not_evaluable.withheld"
                : judged === "recomputed"
                  ? "not_evaluable.recomputed"
                  : "not_evaluable.unavailable",
        ),
        tone: "ne",
      };
  }
}

/**
 * The line the Jev backend synthesizes where it took no verdict: its answer was
 * below the pinned minimum confidence (judge/judges/jev_judge.py).
 */
const UNTAKEN =
  /^jev choice \S+ at confidence=\S+ is below the pinned min_confidence=/u;

/** Whether `rationale` is a line the Jev backend synthesized, not the judge's words. */
export function isJudgeLine(rationale: string): boolean {
  return /^jev choice:/u.test(rationale) || UNTAKEN.test(rationale);
}

/**
 * The judge's note in plain words. A sealed rationale that is the judge
 * backend's own synthesized line ("jev choice: not_met (probabilities={...},
 * confidence=...)") reads "The judge gave this verdict a probability of 78%."
 * (`judge.note.sure`); any other rationale (a recomputed check's own
 * explanation) is shown as sealed.
 * Display only: the sealed record keeps the line. The pages' proofs show the
 * note too, not the line.
 */
export function judgeNote(
  rationale: string,
  verdict: string,
  w: Words,
  /** The model object holding `rationale`, where the card registered its model: the note names it (#533). */
  from?: object,
): string {
  const pin = (from as { judgePinDigest?: string } | undefined)?.judgePinDigest;
  // A mock judge's synthesized line is not a reading of the conversation (#1353).
  if (pin !== undefined && w.mockPins?.has(pin) === true)
    return w.t("judge.note.mock");
  if (UNTAKEN.test(rationale)) return w.t("judge.note.untaken");
  if (!/^jev choice:/u.test(rationale))
    return from === undefined
      ? rationale
      : modelText(w, from, "rationale", rationale);
  // The same parse the model uses for P (anchored on the probabilities
  // block, a value only in [0, 1]), so the note and the proofs agree.
  const probabilities = parseJudgeProbabilities(rationale).probabilities ?? {};
  const p = Object.hasOwn(probabilities, verdict)
    ? probabilities[verdict]
    : undefined;
  return p === undefined || !Number.isFinite(p) || p < 0 || p > 1
    ? rationale
    : w.t("judge.note.sure", {
        p:
          from === undefined
            ? String(Math.round(p * 100))
            : modelText(
                w,
                from,
                "rationale",
                String(Math.round(p * 100)),
                `judgesure:${verdict}`,
              ),
      });
}

export function wordPill(worded: Worded, key: string): HTMLElement {
  const pill = el("span", `pill ${worded.tone}`, worded.word);
  pill.dataset.pill = key;
  return pill;
}

/** The task and trial a case id names, or undefined for any other id. */
function caseNumbers(
  parts: readonly string[],
): { at: number; task: string; trial?: string } | undefined {
  const at = parts.findIndex((p) => /^task-[0-9]+$/u.test(p));
  if (at === -1) return undefined;
  const task = parts[at]!.slice("task-".length);
  const trial = /^trial-([0-9]+)$/u.exec(parts[at + 1] ?? "")?.[1];
  return trial === undefined ? { at, task } : { at, task, trial };
}

/**
 * Cases by task number, then trial number, across days
 * (capsule-viewer#1223). Ids that name no task follow the numbered ones, as
 * their own group, so the order stays total.
 */
export function byCaseNumber(a: string, b: string): number {
  const x = caseNumbers(a.split(":"));
  const y = caseNumbers(b.split(":"));
  // Digit runs compared as numbers of any size; `Number` would round them.
  const digits = (m: string, n: string): number =>
    m.localeCompare(n, "en", { numeric: true });
  if (x === undefined || y === undefined)
    return Number(x === undefined) - Number(y === undefined) || digits(a, b);
  return (
    digits(x.task, y.task) ||
    digits(x.trial ?? "", y.trial ?? "") ||
    digits(a, b)
  );
}

/**
 * `tau2:airline:<model>:task-20:trial-1` reads "Conversation 20, trial 1" with
 * the model beside it; the older `tau2:airline:task-20:trial-0` reads
 * "Conversation 20"; any other id is shown whole. Proofs keeps the whole id.
 */
export function caseParts(
  conversationId: string,
  w: Words,
  /** Where the id is read from (a source reference to a string that holds it), so its parts name it (#533). */
  src?: string,
): {
  label: string;
  model?: string;
} {
  const parts = conversationId.split(":");
  const numbers = caseNumbers(parts);
  if (numbers === undefined) return { label: conversationId };
  const { at, task, trial } = numbers;
  const model = at > 2 ? parts.slice(2, at).join(":") : undefined;
  const part = (how: string, text: string): string =>
    src === undefined ? text : sourcedDerived(w, how, [src], text);
  return {
    label:
      // Trial 0 is the first run of its task, so only a later one says which.
      trial === undefined || trial === "0"
        ? w.t("case.label", { task: part("casetask", task) })
        : w.t("case.label.trial", {
            task: part("casetask", task),
            trial: part("casetrial", trial),
          }),
    ...(model === undefined || model.length === 0 ? {} : { model }),
  };
}

// ---------------------------------------------------------------------------
// The conversation, readable
// ---------------------------------------------------------------------------

/** The pack's label for a transcript role; an unknown role is shown as the transcript names it. */
function roleLabel(role: string, w: Words): string {
  return role === "user" ||
    role === "assistant" ||
    role === "tool" ||
    role === "system"
    ? w.t(`chat.role.${role}`)
    : role;
}

/** The text with every whitespace character outside JSON strings removed. */
function jsonWithoutSpace(text: string): string {
  let out = "";
  let inString = false;
  let escaped = false;
  for (const ch of text) {
    if (inString) {
      out += ch;
      if (escaped) escaped = false;
      else if (ch === "\\") escaped = true;
      else if (ch === '"') inString = false;
    } else if (ch === '"') {
      inString = true;
      out += ch;
    } else if (!/\s/u.test(ch)) out += ch;
  }
  return out;
}

/**
 * A sealed tool result, shown verbatim. It is indented for
 * reading only when doing so changes nothing but whitespace: JSON.parse then
 * JSON.stringify must give back exactly the original once whitespace outside
 * strings is set aside. A number JSON cannot hold exactly
 * (`{"id":12345678901234567890}`), a duplicate key, an escape written
 * differently: any of these, and the original text is shown as it is.
 */
export function exactText(text: string): { text: string; indented: boolean } {
  const trimmed = text.trim();
  if (!trimmed.startsWith("{") && !trimmed.startsWith("[")) {
    return { text, indented: false };
  }
  let value: unknown;
  try {
    value = JSON.parse(trimmed);
  } catch {
    return { text, indented: false };
  }
  if (JSON.stringify(value) !== jsonWithoutSpace(trimmed))
    return { text, indented: false };
  return { text: JSON.stringify(value, null, 2), indented: true };
}

/**
 * The conversation as a chat: who said what, and each tool the agent called
 * with its arguments. The words come from the transcript the caller has
 * already tied to the judged case by digest (`verified`), or to the case
 * every claim cites when the reports are withheld (`cited`, said as such);
 * nothing is reworded. Otherwise returns a note: that the report ties no
 * conversation to the case (`absent`; the page's Records section may still
 * draw a conversation the report does not tie, #962), or why it is not shown.
 */
export function renderChat(
  transcript: ConversationTranscript,
  caseRecord: string | undefined,
  w: Words,
  /** The case record whose contents this copy withholds (`--payloads none`, #889), when no report names one: the note says the contents are withheld, never that the record is unstated (#940). */
  withheldRecord?: string,
): HTMLElement {
  const wrap = el("div", "chat");
  wrap.dataset.transcript = transcript.state;
  if (transcript.state !== "verified" && transcript.state !== "cited") {
    wrap.append(
      el(
        "p",
        "absent",
        transcript.state === "absent"
          ? caseRecord !== undefined
            ? w.t("chat.absent")
            : withheldRecord !== undefined
              ? w.t("chat.absent.withheld")
              : w.t("chat.absent.unstated")
          : w.t("chat.not-shown", {
              reason: transcript.reason ?? w.t("chat.not-shown.default-reason"),
            }),
      ),
    );
    return wrap;
  }
  const turns = transcript.turns ?? [];
  const calls = turns.reduce((n, t) => n + t.toolCalls.length, 0);
  wrap.append(
    el(
      "p",
      "chat-k",
      w.t("chat.lede", {
        messages: String(turns.length),
        calls: w.p("chat.calls", calls, { n: String(calls) }),
        state: w.t(
          transcript.state === "cited"
            ? "chat.state.cited"
            : "chat.state.verified",
        ),
      }),
    ),
  );
  wrap.append(renderTurns(turns, w));
  return wrap;
}

/**
 * The turns of a conversation as a chat, and nothing else: who said what,
 * each tool call with its arguments, each tool result as sealed. It states
 * nothing about where the turns came from or what was checked; its caller
 * does (renderChat for a card, the core's record entry for a record).
 */
export function renderTurns(
  turns: NonNullable<ConversationTranscript["turns"]>,
  w: Words,
): HTMLElement {
  const list = el("ol", "turns");
  turns.forEach((turn, index) => {
    const role =
      turn.role === "user" ||
      turn.role === "assistant" ||
      turn.role === "tool" ||
      turn.role === "system"
        ? turn.role
        : "other";
    const item = el("li", `turn ${role}`);
    item.dataset.turn = String(index);
    item.dataset.role = turn.role;
    item.append(el("div", "who", roleLabel(turn.role, w)));
    if (turn.content !== undefined && turn.content.length > 0) {
      if (role === "tool") {
        const shown = exactText(turn.content);
        const pre = tagSource(el("pre", "say", shown.text), "payload");
        pre.dataset.exact = shown.indented ? "indented" : "verbatim";
        item.append(pre);
      } else item.append(tagSource(el("div", "say", turn.content), "payload"));
    }
    for (const call of turn.toolCalls) {
      const line = el("div", "call");
      line.dataset.toolCall = call.name;
      line.append(el("span", "call-k", w.t("chat.called")));
      line.append(el("b", "", call.name));
      // The arguments as the outcome report model hands them over. At
      // agent-action-capsule 0.5.0 `transcriptTurns` re-serialises them
      // with JSON.stringify, so they are not the sealed bytes: a number
      // JSON cannot hold exactly is already rounded there. Never claimed
      // verbatim; this page rewords nothing further.
      if (call.arguments.length > 0) {
        const args = tagSource(el("code", "call-a", call.arguments), "payload");
        args.dataset.kind = "tool-call";
        args.dataset.exact = "as-modelled";
        line.append(" ", args);
      }
      item.append(line);
    }
    list.append(item);
  });
  return list;
}

/** The address of a record in the core's records section (evidence-graph-view.ts). */
export function recordAddress(recordId: string): string {
  return `record-${recordId}`;
}

// ---------------------------------------------------------------------------
// Show evidence (capsule-viewer#83)
// ---------------------------------------------------------------------------

/** The address of a number on the page, beside `recordAddress`: the core's "Cited by" links point here. */
export function numberAddress(key: string): string {
  return `n-${key.replace(/[^A-Za-z0-9_.:-]/gu, "_")}`;
}

/** The Show-evidence component (static/show_evidence.js), when a host loaded it beside the runtime. */
interface ShowEvidenceComponent {
  resolve(result: ResultRoot, claim: ResultClaim): unknown;
  render(model: unknown, doc: Document): HTMLElement;
}

function showEvidenceComponent(): ShowEvidenceComponent | undefined {
  const found = (globalThis as { CapsuleViewerShowEvidence?: unknown })
    .CapsuleViewerShowEvidence as Partial<ShowEvidenceComponent> | undefined;
  return typeof found?.resolve === "function" &&
    typeof found.render === "function"
    ? (found as ShowEvidenceComponent)
    : undefined;
}

/**
 * The readable name of each cited record: the session its claim belongs to
 * (`caseParts` of the claim id's session part), else "record n" in the order
 * cited. Two records of one session read "task 1, trial 0" and "task 1, trial 0 (2)".
 */
function citedNames(
  claims: readonly ResultClaim[],
  digests: readonly string[],
  w: Words,
): Map<string, string> {
  const base = new Map<string, string>();
  for (const claim of claims) {
    const sep = claim.id.indexOf("::");
    if (sep <= 0) continue;
    const session = claim.id.slice(0, sep);
    const label = caseParts(session, w, claimRef(claim, "id")).label;
    // `caseParts` shows an id it cannot read whole: that is no name for a
    // reader (it can be a digest), so the record reads "record n" instead.
    if (label === session) continue;
    for (const ref of claim.evidence)
      if (!base.has(ref.digest)) base.set(ref.digest, label);
  }
  const seen = new Map<string, number>();
  const names = new Map<string, string>();
  digests.forEach((digest, i) => {
    const label =
      base.get(digest) ?? w.t("evidence.record", { n: String(i + 1) });
    const n = (seen.get(label) ?? 0) + 1;
    seen.set(label, n);
    names.set(digest, n === 1 ? label : `${label} (${n})`);
  });
  return names;
}

/** The disclosed payload of the record `digest`, or nothing. */
function disclosed(
  result: ResultRoot,
  digest: string,
): Record<string, unknown> {
  const input = result.records?.get(digest)?.agentInput;
  return input?.state === "disclosed" &&
    typeof input.payload === "object" &&
    input.payload !== null
    ? (input.payload as Record<string, unknown>)
    : {};
}

/**
 * The one case `claim` cites by its `case_bundle` records, or nothing where they
 * name none or several, or where any cited record cannot be read: it could be
 * another case's.
 */
export function citedCase(
  claim: ResultClaim,
  result: ResultRoot,
): string | undefined {
  const cases = new Set<string>();
  for (const ref of claim.evidence) {
    const header = disclosed(result, ref.digest);
    if (result.records.get(ref.digest)?.agentInput.state !== "disclosed")
      return undefined;
    if (header["record_type"] !== "case_bundle") continue;
    const statement = header["statement"] as
      | Record<string, unknown>
      | undefined;
    const name = statement?.["case"];
    if (typeof name !== "string" || name.trim() === "") return undefined;
    cases.add(name);
  }
  return cases.size === 1 ? [...cases][0] : undefined;
}

const claimCases = new WeakMap<ResultClaim, string>();

/** Note each claim's case where the Result is at hand, for a row drawn without it. */
export function noteClaimCases(result: ResultRoot): void {
  for (const claim of result.claims) {
    const name = citedCase(claim, result);
    if (name !== undefined) claimCases.set(claim, name);
  }
}

export function claimCase(claim: ResultClaim): string | undefined {
  return claimCases.get(claim);
}

/**
 * Show evidence for one number: what a count counts, as records.
 * `counted` holds one entry per thing the number counts: the claim behind
 * it, or undefined where the page counted it with no claim (a conversation
 * no claim judged on this rule). Every cited digest comes from the claims'
 * own `evidence[]` as agent-action-capsule's Result reader resolved it; this
 * page infers no citation.
 *
 * - A number that counts nothing draws nothing: there is nothing to show.
 * - A number whose claims cite at least one record in this bundle draws a
 *   `<details>` at the number's address (`numberAddress`): "Show evidence"
 *   (or `summary`, where one cell holds more than one number), and under it the cited records, each a link to its entry in the core's
 *   records section, then each cited digest the bundle does not carry, said
 *   so, how many were counted from a claim that cites nothing, and how many
 *   with no claim. The list is built at once,
 *   so a page that runs no script (the static package) carries it as it is.
 *   Where a host loaded the Show-evidence component, opening the toggle also
 *   draws each claim side by side under the list.
 * - A number with no record to show draws a label instead: "unsupported"
 *   when it counts claims whose evidence is not disclosed in this bundle, or
 *   that cite none,
 *   "interpretation" when no claim stands behind it at all.
 *
 * The toggle counts as level 2 (the proofs' level) and holds no other
 * toggle. It is not an `lv` toggle, so depth L1 leaves it closed; depth L2
 * opens it with everything else (report-front.ts `applyDepth`). The core's "Cited by"
 * lists (evidence-graph-view.ts) read `data-cites` and `data-evidence-name`
 * back from it.
 */
export function evidenceAction(
  key: string,
  name: string,
  counted: readonly (ResultClaim | undefined)[],
  result: ResultRoot,
  w: Words,
  what?: string,
  /** Marks the uncited count with where it comes from, when the caller can name that (the count has no claim to point at, #1597). */
  markUncited: (n: string) => string = (n) => n,
  /** The count is of conversations: a list with more records than conversations says why (#2416 E). */
  explainExtra = false,
  /** The number's column, where `what` does not name it on the button: said when every record is withheld. */
  column: string | undefined = what,
): HTMLElement | undefined {
  if (counted.length === 0) return undefined;
  const claims = counted.filter((c): c is ResultClaim => c !== undefined);
  const cited = new Set<string>();
  const missing = new Set<string>();
  for (const claim of claims)
    for (const ref of signedEvidence(claim))
      (ref.resolved ? cited : missing).add(ref.digest);
  // Claims that cite nothing at all (AAC reads them unsupported): counted
  // apart, so a list's parts add up to the number it stands under.
  const citeNothing = claims.filter(
    (c) => signedEvidence(c).length === 0,
  ).length;
  if (cited.size === 0) {
    const kind = claims.length > 0 ? "unsupported" : "interpretation";
    const key2 =
      kind === "interpretation"
        ? "evidence.label.interpretation"
        : missing.size === 0
          ? "evidence.label.no-evidence"
          : "evidence.label.unsupported";
    const label = el("span", "cv-ev-label", w.t(key2));
    label.dataset.evidenceLabel = kind;
    if (key2 === "evidence.label.no-evidence")
      label.dataset.evidenceReason = "no-evidence";
    label.dataset.evidenceFor = key;
    return label;
  }
  const details = document.createElement("details");
  details.className = "cv-ev";
  details.dataset.level = "2";
  details.id = numberAddress(key);
  details.dataset.evidenceFor = key;
  details.dataset.evidenceName = name;
  details.dataset.cites = [...cited].join(" ");
  // The toggle names what it opens: the records it lists (cited here plus
  // those the bundle does not carry) and, where the cell holds more than
  // one number, which one (capsule-viewer#1283).
  // The list of a set's cases is cited beside each case's own record. It is no
  // conversation's, so it is neither counted with them nor named as one.
  const caseList = new Set(
    [...cited].filter(
      (digest) => disclosed(result, digest)["record_type"] === "case_set",
    ),
  );
  // A record whose content is withheld could be anything, the case list
  // included, so it is never named as a conversation's.
  const unknown = new Set(
    [...cited].filter(
      (digest) => result.records?.get(digest)?.agentInput.state === "withheld",
    ),
  );
  const aside = new Set([...caseList, ...unknown]);
  // Where these are all the number cites, they are the records counted.
  const apart =
    aside.size < cited.size || missing.size > 0 ? aside : new Set<string>();
  const own = [...cited].filter((digest) => !apart.has(digest));
  const listed = own.length + missing.size;
  const n = claimsDerived(
    w,
    "evidence-records",
    claims,
    listed.toLocaleString(),
  );
  const label =
    what === undefined
      ? w.p("evidence.show", listed, { n })
      : w.p("evidence.show.for", listed, { what, n });
  const summary = element("summary", label);
  // Every record withheld: the button says what the records stand behind,
  // since none of them can say it itself.
  if (unknown.size === cited.size && missing.size === 0) {
    // Only a check that cites a record stands behind one.
    const citing = claims.filter((c) => signedEvidence(c).length > 0).length;
    const behind = packWord(
      "span",
      column === undefined ? "records.behind.plain" : "records.behind",
      {
        records: counting("records.count", n, listed),
        checks: counting(
          "checks.count",
          claimsDerived(w, "withheld-checks", claims, citing.toLocaleString()),
          citing,
        ),
        ...(column === undefined ? {} : { what: column }),
      },
    );
    // A phone can wrap the longer words.
    behind.className = "cv-ev-said";
    summary.replaceChildren(behind);
  }
  if (apart.size > 0) {
    // One box, so a chip laid out as a row does not part the words, and a
    // phone can wrap them.
    const said = el("span", "cv-ev-said", label);
    summary.replaceChildren(said);
    if ([...apart].some((digest) => caseList.has(digest)))
      said.append(packWord("span", "records.case-list.suffix"));
    const unsaid = [...apart].filter((digest) => unknown.has(digest)).length;
    if (unsaid > 0)
      said.append(
        packWord(
          "span",
          unsaid === 1
            ? "records.withheld.suffix"
            : "records.withheld.suffix.many",
          {
            n: claimsDerived(
              w,
              "withheld-count",
              claims,
              unsaid.toLocaleString(),
            ),
          },
        ),
      );
  }
  summary.setAttribute("aria-label", `${summary.textContent}: ${name}`);
  details.append(summary);
  const body = el("div", "cv-ev-body");
  body.append(el("p", "cv-ev-k", w.t("evidence.records")));
  const list = el("ul", "cv-ev-list");
  // A record is named as the reader knows it, the session it belongs to
  // ("task 1, trial 0"), never by its digest: a digest is printed only in the
  // trust section and the core's records section the link lands on (#594, V5).
  const names = citedNames(claims, [...own, ...missing], w);
  for (const digest of [...own, ...apart]) {
    const item = element("li");
    item.dataset.cited = digest;
    // Named apart, it is not one of the records the list counts.
    if (apart.has(digest)) item.dataset.caseList = digest;
    // A withheld record is told apart by its place in the whole list, and by
    // its short id.
    const link = caseList.has(digest)
      ? packWord("a", "records.case-list.item")
      : unknown.has(digest)
        ? packWord("a", "records.withheld.item", {
            k: claimsDerived(
              w,
              `withheld-place:${digest}`,
              // The list's claims are named once, on its summary's count.
              [],
              ([...own, ...apart].indexOf(digest) + 1).toLocaleString(),
            ),
            n: claimsDerived(
              w,
              `withheld-of:${digest}`,
              [],
              (cited.size + missing.size).toLocaleString(),
            ),
            id: claimsDerived(w, `withheld-id:${digest}`, [], shortHex(digest)),
          })
        : element("a", names.get(digest));
    link.setAttribute("href", `#${recordAddress(digest)}`);
    item.append(link);
    list.append(item);
  }
  for (const digest of missing) {
    const item = element("li");
    item.dataset.missing = digest;
    item.append(`${names.get(digest)} ${w.t("evidence.not-in-bundle")}`);
    list.append(item);
  }
  if (citeNothing > 0) {
    const item = element("li", w.p("evidence.no-evidence", citeNothing));
    item.dataset.noEvidence = String(citeNothing);
    list.append(item);
  }
  const uncited = counted.length - claims.length;
  if (uncited > 0) {
    const item = element(
      "li",
      w.p("evidence.uncited", uncited, {
        n: markUncited(uncited.toLocaleString()),
      }),
    );
    item.dataset.uncited = String(uncited);
    list.append(item);
  }
  body.append(list);
  // One line for the extra record, read from how the counted claims cite the
  // records (never assumed): a record cited by several of them is the shared
  // one, else a claim that cites more than one record has its own.
  if (explainExtra && listed > counted.length) {
    const cites = new Map<string, number>();
    for (const claim of claims)
      for (const ref of new Set(signedEvidence(claim).map((r) => r.digest)))
        if (!apart.has(ref)) cites.set(ref, (cites.get(ref) ?? 0) + 1);
    const shared = [...cites.values()].some((n) => n > 1);
    const own = claims.some(
      (c) =>
        new Set(
          signedEvidence(c)
            .map((r) => r.digest)
            .filter((digest) => !apart.has(digest)),
        ).size > 1,
    );
    if (shared || own) {
      const why = el(
        "p",
        "cv-ev-why",
        w.t(shared ? "evidence.extra.shared" : "evidence.extra.own"),
      );
      why.dataset.evidenceExtra = shared ? "shared" : "own";
      body.append(why);
    }
  }
  details.append(body);
  // Where script runs and a host loaded the component, each claim side by
  // side, drawn the first time the toggle opens; a static page has none.
  details.addEventListener("toggle", () => {
    const component = showEvidenceComponent();
    if (!details.open || component === undefined) return;
    if (body.querySelector(":scope > .cv-ev-sides") !== null) return;
    const sides = el("div", "cv-ev-sides");
    for (const claim of new Set(claims))
      sides.append(
        component.render(
          component.resolve(result, claim),
          details.ownerDocument,
        ),
      );
    body.append(sides);
  });
  return details;
}

/** The record a shown conversation's transcript is kept in, if it states one. */
function conversationRecord(
  transcript: ConversationTranscript,
): string | undefined {
  return (transcript.state === "verified" || transcript.state === "cited") &&
    transcript.transcriptRecordId !== undefined
    ? transcript.transcriptRecordId
    : undefined;
}

/**
 * The line holding the `chat.in-records` link to a conversation's record in
 * the core's records section, revealing it on click. Undefined when the
 * transcript states no record or the record is nested (a nested record has
 * no entry in the page's record list to link to). Drawn above and below the
 * chat, in a case's conversation block (`conversationFold`) or, where that
 * block is not drawn, in the spot check's first column (spot-check.ts).
 */
export function conversationRecordBar(
  transcript: ConversationTranscript,
  w: Words,
): HTMLElement | undefined {
  const record = conversationRecord(transcript);
  if (record === undefined || isNestedRecord(record)) return undefined;
  const line = el("div", "chat-bar");
  const link = el("a", "chat-records", w.t("chat.in-records"));
  link.setAttribute("href", `#${recordAddress(record)}`);
  link.addEventListener("click", () => revealRecord(link, record));
  line.append(link);
  return line;
}

/**
 * A conversation in place in its card (capsule-viewer#963: the card is the
 * level-2 toggle, so the conversation is not a toggle of its own): a
 * heading, then the chat with a link to the record in the core's records
 * section above and below it. The in-place copy carries no address; only
 * the records section's entry does.
 *
 * Beside it sits the same link worded for a page that runs no script,
 * hidden: the static package (presentation-builder.ts) keeps one copy of
 * each conversation, in the records section, and swaps the in-place block
 * for that link when the record is there (`linkConversations`).
 */
export function conversationFold(
  transcript: ConversationTranscript,
  caseRecord: string | undefined,
  w: Words,
  /** As `renderChat`'s. */
  withheldRecord?: string,
): HTMLElement {
  const wrap = el("div", "chat-fold");
  const record = conversationRecord(transcript);
  const bar = () => conversationRecordBar(transcript, w);
  const block = el("div", "chat-in-place");
  block.dataset.section = "conversation";
  block.append(el("h4", "chat-h", w.t("card.h.conversation")));
  const body = el("div", "chat-body");
  const top = bar();
  if (top !== undefined) body.append(top);
  body.append(renderChat(transcript, caseRecord, w, withheldRecord));
  const bottom = bar();
  if (bottom !== undefined) body.append(bottom);
  block.append(body);
  // A nested record has no entry in the page's record list to link to.
  if (record !== undefined && !isNestedRecord(record)) {
    block.dataset.record = record;
    const link = el("a", "chat-static", w.t("chat.read"));
    link.setAttribute("href", `#${recordAddress(record)}`);
    link.hidden = true;
    wrap.append(link);
  }
  wrap.append(block);
  return wrap;
}

/**
 * The regions the depth control has closed (report-front.ts
 * `installDepthControl`), each with what opens it: a link, a hash or a
 * reveal that lands inside one asks it to open first, so a closed level
 * never hides a target (presentation contract I2, capsule-viewer#1283).
 */
const depthOpeners = new WeakMap<Element, () => void>();

/** Registers `open` as what opens `region` when something inside it is asked for. */
export function onDepthReveal(region: Element, open: () => void): void {
  depthOpeners.set(region, open);
}

/** Opens each depth-closed region around `target`, so it can be shown and focused. */
export function revealDepth(target: Element | null): void {
  for (let at = target; at !== null; at = at.parentElement)
    depthOpeners.get(at)?.();
}

/**
 * Opens a record's entry in the core's records section, and every toggle
 * around it, so the link's target is in view when the browser scrolls to
 * it. A browser that opens a closed <details> for a fragment does the same
 * on a page that runs no script.
 */
export function revealRecord(from: Node, recordId: string): void {
  const target = recordTarget(from, recordAddress(recordId));
  if (target === null) return;
  revealDepth(target);
  for (
    let at: Element | null = target.parentElement?.closest("details") ?? null;
    at !== null;
    at = at.parentElement?.closest("details") ?? null
  )
    if (!(at as HTMLDetailsElement).open) openToggle(at as HTMLDetailsElement);
  target.scrollIntoView?.();
}

/**
 * The address of a case's card on a report page (capsule-viewer#243,
 * docs/design/report-views.md "Case address"): the per-conversation card
 * of the Outcomes page and the per-session card of the EU AI Act page,
 * each marked `data-case` with the case id its claim ids carry
 * (`<case id>::<criterion>`). A page address only: it means something only
 * inside a page that draws that card.
 */
export function caseAddress(caseId: string): string {
  return `case-${caseId}`;
}

/**
 * The address of one rule of a case's card (#1281): `rule-`, the case id and
 * the rule's ref, each percent-encoded, joined by `/`. It never equals a
 * case's address (`case-<id>`), whatever the ids are, and holds no two
 * (case, rule) pairs the same. It sits on the rule's row of the card's rule
 * table, which every card draws.
 */
export function ruleAddress(caseId: string, rule: string): string {
  return `rule-${encodeURIComponent(caseId)}/${encodeURIComponent(rule)}`;
}

/**
 * A link to a case's card: `caseAddress`, percent-encoded as a fragment. With
 * a `rule` it is a link to that rule's row on the card, which the card marks
 * (`markRule`; with no script, `:target`): the fragment is the row's address,
 * the row's id verbatim: a browser matches a fragment against ids as written first, so two ids that differ only in escapes cannot meet.
 */
export function caseHref(caseId: string, rule?: string): string {
  return rule === undefined
    ? `#${encodeURIComponent(caseAddress(caseId))}`
    : `#${ruleAddress(caseId, rule)}`;
}

/** Unmarks the rule a link to a card's rule marked. */
function clearRuleMarks(doc: Document): void {
  for (const old of doc.querySelectorAll("[data-rule-marked]"))
    old.removeAttribute("data-rule-marked");
}

/**
 * Marks the rule a link to a card's rule names, and no other: the rows
 * `ruleAddress` holds (`data-rule-marked`), scrolled to.
 */
export function markRule(doc: Document, caseId: string, rule: string): void {
  clearRuleMarks(doc);
  const row = doc.getElementById(ruleAddress(caseId, rule));
  if (row === null) return;
  row.setAttribute("data-rule-marked", "");
  // The spot check's two columns for the rule, in the same card.
  for (const col of row
    .closest("[data-case]")
    ?.querySelectorAll("[data-spot-rule]") ?? [])
    if (col.getAttribute("data-spot-rule") === rule)
      col.setAttribute("data-rule-marked", "");
  row.scrollIntoView?.();
}

/** The cases each toggle's body lists cards for, keyed weakly by the toggle. */
const toggleCases = new WeakMap<HTMLDetailsElement, ReadonlySet<string>>();

/** Says which cases' cards a toggle's body lists, so `revealCase` can build just that toggle. */
export function listsCases(
  details: HTMLDetailsElement,
  caseIds: Iterable<string>,
): void {
  toggleCases.set(details, new Set(caseIds));
}

/**
 * Whether the page has a card for a case: one that holds its address, or a
 * pending toggle that lists it (`listsCases`), which `revealCase` would build.
 */
export function caseHasHome(from: Node, caseId: string): boolean {
  const doc = from.nodeType === 9 ? (from as Document) : from.ownerDocument!;
  if (doc.getElementById(caseAddress(caseId)) !== null) return true;
  return [
    ...doc.querySelectorAll<HTMLDetailsElement>('details[data-body="pending"]'),
  ].some(
    (details) =>
      pendingToggles.has(details) &&
      toggleCases.get(details)?.has(caseId) === true,
  );
}

/**
 * Opens the card that holds a case's address and every toggle that shows
 * it: each <details> around it, and the toggle of an expandable row whose
 * detail row holds it. Cards are built when their toggle first opens, and
 * one case can be listed under several toggles, so when no card holds the
 * address yet the first pending toggle in page order that lists the case
 * (`listsCases`) is built, which anchors its card (`anchorCases`). A case
 * the page draws no card for (on the EU AI Act page, a session no test
 * lists) builds and opens nothing.
 */
export function revealCase(from: Node, caseId: string): void {
  const doc = from.nodeType === 9 ? (from as Document) : from.ownerDocument!;
  // Only anchorCases gives a card its address, so both packagings agree.
  let target = doc.getElementById(caseAddress(caseId));
  if (target === null) {
    const home = [
      ...doc.querySelectorAll<HTMLDetailsElement>(
        'details[data-body="pending"]',
      ),
    ].find(
      (details) =>
        pendingToggles.has(details) &&
        toggleCases.get(details)?.has(caseId) === true,
    );
    if (home === undefined) return;
    pendingToggles.get(home)!();
    target = doc.getElementById(caseAddress(caseId));
    if (target === null) return;
  }
  revealAround(target);
}

/**
 * An element a Status filter hides (a conversation's card or a rule row in it,
 * #2421) gives the filter back to All: a link or an address that names it must
 * show it. The filter's own state is the radio, so choosing All is a click.
 */
export function showThroughStatus(target: Element): void {
  const scope = target.closest<HTMLElement>("[data-viewset]");
  const filter = scope?.dataset.statusFilter;
  if (scope === null || scope === undefined || filter === undefined) return;
  const held = target.closest<HTMLElement>("[data-case-status]");
  if (held !== null && held.dataset.caseStatus !== filter)
    scope
      .querySelector<HTMLInputElement>('.vs-status input[value="all"]')
      ?.click();
}

/**
 * Shows an element where it is: the view that holds it, when that view is
 * not the one shown (capsule-viewer#801), then every toggle that shows it,
 * each <details> around it and the toggle of each expandable row whose
 * detail row holds it; then scrolls to it.
 */
export function revealAround(target: Element): void {
  revealDepth(target);
  showThroughStatus(target);
  // Every view or choice around it that is not shown, outermost first.
  const panes: HTMLElement[] = [];
  for (let at = target.parentElement; at !== null; at = at.parentElement)
    if (panelShowers.has(at)) panes.unshift(at);
  for (const pane of panes) panelShowers.get(pane)!();
  const shows: HTMLDetailsElement[] = [];
  for (let at = target.parentElement; at !== null; at = at.parentElement) {
    if (at.localName === "details") shows.push(at as HTMLDetailsElement);
    const owner = bodyOwners.get(at);
    if (owner !== undefined) shows.push(owner);
  }
  for (const toggle of shows.reverse()) if (!toggle.open) openToggle(toggle);
  target.scrollIntoView?.();
}

/** The `name` of the static page's view toggles (capsule-viewer#801). */
export const VIEW_TOGGLES = "cv-views";

/** Each view panel's pending build, keyed weakly by the panel. */
const pendingPanels = new WeakMap<HTMLElement, () => void>();

/** What shows each view panel (checks its view), keyed weakly by the panel. */
const panelShowers = new WeakMap<HTMLElement, () => void>();

/**
 * Registers what shows a view's or choice's pane (checks its choice), so
 * `revealAround` can show a target's pane; `deferPanel` registers it for a
 * pane built on first show, and a pane built at draw registers it here.
 */
export function showsPanel(panel: HTMLElement, show: () => void): void {
  panelShowers.set(panel, show);
}

/**
 * A view's panel (`[data-view-panel]`, capsule-viewer#801) whose
 * body is built the first time its view is shown, and never again: `build`
 * gives what goes after the panel's chart slots. A built panel runs what a
 * built toggle body runs (`expandMarksIn`, `anchorCases`, `openBuiltToDepth`)
 * and then `afterBuild`, the host's depth policy. `show` checks the panel's
 * view, for `revealAround`. Panels are not toggles: `fillPendingBodies`
 * never builds one; `fillPanels` and `fillForNoScript` do.
 */
export function deferPanel(
  panel: HTMLElement,
  build: () => Node,
  show: () => void,
  afterBuild: (panel: HTMLElement) => void = () => {},
): void {
  showsPanel(panel, show);
  panel.dataset.panel = "pending";
  pendingPanels.set(panel, () => {
    if (panel.dataset.panel !== "pending") return;
    pendingPanels.delete(panel);
    panel.dataset.panel = "built";
    panel.append(expandMarksIn(build()));
    paintCaseGlyphs(panel);
    anchorCases(panel);
    openBuiltToDepth(panel);
    afterBuild(panel);
    relabelBuilt(panel);
  });
}

/** Builds a view's panel now if it is still pending; says whether it built it. */
export function fillPanel(panel: HTMLElement): boolean {
  const fill = pendingPanels.get(panel);
  if (fill === undefined) return false;
  fill();
  return true;
}

/** Builds every pending view panel and choice pane under `root`, in page order, and the ones they bring. Returns how many. */
export function fillPanels(root: ParentNode): number {
  let built = 0;
  for (;;) {
    let more = 0;
    for (const panel of root.querySelectorAll<HTMLElement>(
      '[data-panel="pending"]',
    ))
      if (fillPanel(panel)) more++;
    if (more === 0) return built;
    built += more;
  }
}

/**
 * Where script runs: shows whatever a page address names (capsule-viewer#801).
 * An id the page holds is shown where it is (`revealAround`); an id with a
 * view's prefix (`cv-<view>-`) builds that view's panel first; any other
 * id is looked for once more after every pending panel of the All
 * obligations view is built. Says whether it found the target.
 */
export function revealTarget(doc: Document, id: string): boolean {
  let target = doc.getElementById(id);
  if (target === null) {
    // A view's own addresses, and a Week cell's evidence (`n-week-…`,
    // report-view-render.ts renderCalendarWeeks), which By day / week holds.
    const view =
      /^cv-(day|contact|obligation)-/u.exec(id)?.[1] ??
      (id.startsWith("n-week-") ? "day" : undefined);
    const panel = doc.querySelector<HTMLElement>(
      `[data-view-panel="${view ?? "all"}"]`,
    );
    if (panel !== null) {
      fillPanel(panel);
      target = doc.getElementById(id);
      // A choice inside the view (Day or Week, the picked requirement) that
      // holds it: every choice of that view is built.
      if (target === null && fillPanels(panel) > 0)
        target = doc.getElementById(id);
    }
  }
  if (target === null) return false;
  revealAround(target);
  return true;
}

/**
 * Gives each card under `root` that has no address yet the case's address,
 * unless another card of that case already holds it on the page (or in the
 * tree `root` sits in, before it is placed). Every toggle body runs it once
 * it is built (`deferBody`), so the page that runs script and the static
 * page, which build their bodies in the same order, anchor the same card:
 * the first one built. Returns how many it anchored.
 */
export function anchorCases(root: ParentNode): number {
  // Cards only: a calendar's case link carries `data-case` too, and comes
  // before the cards in By day / week (capsule-viewer#801).
  const cards = root.querySelectorAll<HTMLElement>("[data-case]:not(a)");
  if (cards.length === 0) return 0;
  const top = (root as Node).getRootNode();
  // A page not yet placed in a document has no id index: its addresses are
  // collected once per tree and kept here, not looked up card by card.
  let held: Set<string> | undefined;
  if (top.nodeType !== 9) {
    held = treeAddresses.get(top);
    if (held === undefined) {
      held = new Set(
        [
          ...(top as ParentNode).querySelectorAll<HTMLElement>(
            "[data-case]:not(a)[id], [data-case]:not(a) > [data-case-slot][id]",
          ),
        ].map((e) => e.id),
      );
      treeAddresses.set(top, held);
    }
  }
  let anchored = 0;
  for (const card of cards) {
    // A card in a view other than All obligations takes that view's own
    // address, so `#case-` always names All's card (capsule-viewer#801).
    const view =
      card.closest<HTMLElement>("[data-view-panel]")?.dataset.viewPanel;
    const address =
      view === undefined || view === "all"
        ? caseAddress(card.dataset.case!)
        : `cv-${view}-${caseAddress(card.dataset.case!)}`;
    // A case's card holds its address in its body's slot (`foldCase`), so
    // a link lands inside the card and the browser opens it.
    const holder =
      card.querySelector<HTMLElement>(":scope > [data-case-slot]") ?? card;
    if (holder.id !== "") continue;
    if (
      held === undefined
        ? (top as Document).getElementById(address) !== null
        : held.has(address)
    )
      continue;
    holder.id = address;
    held?.add(address);
    anchored++;
  }
  return anchored;
}

/** The case addresses already held in a tree not placed in a document, keyed weakly by its root. */
const treeAddresses = new WeakMap<Node, Set<string>>();

const hashWatched = new WeakSet<Document>();

/** Open what the window's current address names: a record, a case, or a view's own id. */
export function revealAddress(doc: Document): void {
  const view = doc.defaultView;
  if (view === null) return;
  const hash = view.location.hash;
  // Only a rule address marks a rule: any other address, none included
  // (back to the page's own), unmarks.
  if (!hash.startsWith("#rule-")) clearRuleMarks(doc);
  const prefix = hash.startsWith("#record-")
    ? "#record-"
    : hash.startsWith("#case-")
      ? "#case-"
      : hash.startsWith("#rule-")
        ? "#rule-"
        : undefined;
  if (prefix === undefined) {
    // Any other address: a view's own ids and the numbers it cites
    // (capsule-viewer#801) are shown in their view. A target already on
    // screen is left where the browser or its link put it: a link that
    // lands somewhere of its own (a not-met link on its first claim) has
    // run before this handler, and scrolling to the target would undo it.
    if (hash.length < 2) return;
    try {
      const id = decodeURIComponent(hash.slice(1));
      if (doc.getElementById(id)?.checkVisibility?.() === true) return;
      revealTarget(doc, id);
    } catch {
      // A fragment that does not decode names nothing.
    }
    return;
  }
  try {
    const rest = hash.slice(prefix.length);
    if (prefix === "#record-") revealRecord(doc, decodeURIComponent(rest));
    else if (prefix === "#rule-") {
      const at = rest.indexOf("/");
      if (at < 0) return;
      const id = decodeURIComponent(rest.slice(0, at));
      const rule = decodeURIComponent(rest.slice(at + 1));
      revealCase(doc, id);
      markRule(doc, id, rule);
    } else {
      revealCase(doc, decodeURIComponent(rest));
    }
  } catch {
    // A fragment that does not decode names no record and no case.
  }
}

/**
 * Where script runs: a page opened at a record's address (`#record-<id>`)
 * or a case's (`#case-<id>`), or whose address changes to one, opens that
 * record's entry or that case's card and every fold around it, as a link
 * to it does (`revealRecord`, `revealCase`). One listener per document.
 */
export function revealRecordsByHash(doc: Document): void {
  const view = doc.defaultView;
  if (view === null) return;
  const go = (): void => revealAddress(doc);
  go();
  if (hashWatched.has(doc)) return;
  hashWatched.add(doc);
  view.addEventListener("hashchange", go);
  // A link to the anchor the address already holds raises no hashchange: if its target is
  // closed again (the depth control's Summary), open it before the browser follows the link.
  doc.addEventListener(
    "click",
    (event) => {
      // A plain click that stays in this tab: not a new tab, a modified or a prevented click.
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link = (event.target as Element | null)?.closest?.("a[href^='#']");
      // The window the link opens in: its own target, else the page's <base target>.
      const where =
        link?.getAttribute("target") ??
        doc.querySelector("base[target]")?.getAttribute("target");
      if (where !== null && where !== undefined && where !== "_self") return;
      const href = link?.getAttribute("href");
      if (
        link === null ||
        link === undefined ||
        href === null ||
        href === undefined ||
        href.length < 2
      )
        return;
      // The link must stay in this document once a <base href> has resolved it.
      const here = new URL(doc.URL);
      const there = new URL((link as HTMLAnchorElement).href);
      here.hash = "";
      there.hash = "";
      if (here.href !== there.href) return;
      try {
        const id = decodeURIComponent(href.slice(1));
        if (doc.getElementById(id)?.checkVisibility?.() === false)
          revealTarget(doc, id);
      } catch {
        // A fragment that does not decode names nothing.
      }
    },
    true,
  );
}

/**
 * For a page that runs no script: every in-place conversation whose record
 * the core's records section holds becomes a link to it, so the page keeps
 * one copy of each conversation however many cards cite it, built or not.
 * A conversation whose record is not there (none is stated, or its
 * transcript is absent or does not check) stays in place with its state
 * note. Returns how many it linked.
 */
export function linkConversations(root: ParentNode): number {
  let linked = 0;
  const ids = new Set(
    [
      ...root.querySelectorAll<HTMLElement>(
        "details.cv-record > .cv-record-anchor[id]",
      ),
    ].map((e) => e.id),
  );
  for (const block of root.querySelectorAll<HTMLElement>(
    '[data-section="conversation"][data-record]',
  )) {
    const link = block.parentElement?.querySelector<HTMLElement>(
      ":scope > a.chat-static",
    );
    if (!ids.has(recordAddress(block.dataset.record!)) || link == null)
      continue;
    link.hidden = false;
    block.remove();
    linked++;
  }
  // The spot check draws the conversation once per card: its chat becomes
  // the same link, where the record is there to link to.
  for (const column of root.querySelectorAll<HTMLElement>(
    ".sc-happened[data-record]",
  )) {
    const link = column.querySelector<HTMLElement>(":scope > a.chat-static");
    if (!ids.has(recordAddress(column.dataset.record!)) || link == null)
      continue;
    column.querySelector(":scope > .chat")?.remove();
    // the in-records bars link to the same entry: the card keeps one link
    column.querySelectorAll(":scope > .chat-bar").forEach((b) => b.remove());
    link.hidden = false;
    linked++;
  }
  return linked;
}

// ---------------------------------------------------------------------------
// contract-report/v1 section 3 words shared by both groupings
// ---------------------------------------------------------------------------

/**
 * The pack's `report.summary` line under the card's title, or nothing: the
 * module has no summary of its own, so a pack that sets none shows none.
 */
export function reportSummary(w: Words): HTMLElement | undefined {
  const text = w.section3("report.summary");
  if (text === undefined) return undefined;
  const p = el("p", "rsum", text);
  p.dataset.reportSummary = "";
  return p;
}

/**
 * One claim's assurance, as sealed on it (contract-report/v1 section 2:
 * assurance stays on the claim): its tier, grade, sufficiency and carrier
 * status, each in the layered section 3 word, or its raw value when no layer
 * has one. The raw values ride on the element as data.
 */
export function assuranceRow(
  claim: ResultClaim,
  w: Words,
): [string, string, Record<string, string>] {
  // A failed claim's sealed sufficiency is the producer's word, never drawn.
  const sufficiency = claim.failed ? "failed" : claim.sufficiency;
  return [
    w.t("card.pf.assurance"),
    w.t("card.pf.assurance.line", {
      tier: w.enumWord("tier", claim.tier),
      grade: w.enumWord("grade", claim.grade),
      sufficiency: w.enumWord("sufficiency", sufficiency),
      status: w.enumWord("status", claim.presentation.status),
    }),
    {
      tier: claim.tier,
      grade: claim.grade,
      sufficiency,
      status: claim.presentation.status,
    },
  ];
}

/**
 * The red mark on a claim sealed WITHHELD (the Terms Pack toggle frame's red
 * tier mark): the holder declined to disclose what the claim rests on. It
 * says only that. The digests the claim cites are not printed in the row:
 * hashes are drawn only in the trust section (#556, "Commands, keys, hashes,
 * issue numbers: only in the trust section"), where `withheldCitations`
 * lists them. It never states a level or a tier that would open it (nothing
 * in the Result carries one, and a holder's uniform refusal exists so as not
 * to characterize what it withholds), and it is drawn for no other status: an
 * absent or mismatched carrier is a different finding. A claim that failed
 * verification is not marked: its sealed status no longer stands once
 * verification failed.
 */
export function withheldMark(
  claim: ResultClaim,
  w: Words,
): HTMLElement | undefined {
  if (!isWithheld(claim)) return undefined;
  const mark = tagSource(el("span", "wh", w.t("card.mark.withheld")), "core");
  mark.dataset.mark = "withheld";
  return mark;
}

function isWithheld(claim: ResultClaim): boolean {
  return claim.presentation.status === "WITHHELD" && !claim.failed;
}

/**
 * The digests each WITHHELD claim cites, one line per claim in the page's
 * words ("Withheld by the holder · cites ..."), for the trust section: the
 * row carries the mark, this is where a reader finds what it cites. Undefined
 * when no claim is withheld.
 */
export function withheldCitations(
  claims: readonly ResultClaim[],
  w: Words,
): HTMLElement | undefined {
  const cited = claims.filter(
    (claim) => isWithheld(claim) && claim.evidence.length > 0,
  );
  if (cited.length === 0) return undefined;
  const list = el("ul", "wh-cites");
  for (const claim of cited) {
    // The claim it belongs to, as the page names it, before its citation.
    const item = el("li", "");
    item.dataset.cites = claim.id;
    item.append(
      tagSource(
        el("code", "cid", claimText(w, claim, "id", claim.id)),
        "producer",
      ),
      " ",
      tagSource(
        el(
          "span",
          "",
          w.t("card.mark.withheld.cited", {
            // Each digest is the claim's own evidence entry (#533).
            digests: sourcedList(
              w,
              signedEvidence(claim).map((e, i) =>
                claimText(w, claim, `evidence/${i}/digest`, e.digest),
              ),
              ", ",
            ),
          }),
        ),
        "core",
      ),
    );
    list.append(item);
  }
  return list;
}

/**
 * A wording layer the host supplied was refused (contract-report/v1 section
 * 3): one line at the top of the card, so a reader never takes the default
 * words for the ones the page was built to show.
 */
export function refusedWordingNotice(w: Words): HTMLElement | undefined {
  if (w.source.refused === undefined) return undefined;
  const p = tagSource(el("p", "wref", w.t("card.wording.refused")), "core");
  p.dataset.wording = "refused";
  p.dataset.refusal = w.source.refused.reason;
  return p;
}

// ---------------------------------------------------------------------------
// Proofs: one definition list, ids in monospace
// ---------------------------------------------------------------------------

export function proofList(
  rows: readonly (
    | readonly [string, string]
    | readonly [string, string, Readonly<Record<string, string>>]
  )[],
): HTMLElement {
  const dl = el("dl", "pf");
  for (const [k, v, data] of rows) {
    const dd = element("dd", v);
    for (const [key, value] of Object.entries(data ?? {}))
      dd.dataset[key] = value;
    dl.append(element("dt", k), dd);
  }
  return dl;
}

/** The toggles', chat's and proofs' styles, scoped under the card's class. */
export function levelCss(scope: string): string {
  const s = `.${scope}`;
  return `
${s} details.lv{border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-surface,#fff);margin-top:8px;padding:0}
${s} details.lv > summary{cursor:pointer;list-style:none;padding:8px 12px;font-size:13.5px;font-weight:600;color:var(--navy)}
${s} details.lv > summary::-webkit-details-marker{display:none}
@media print{${s} details[data-case-card]:not([open])::details-content{content-visibility:visible;display:block}}
${s} details.lv > summary .tg{display:inline-block;width:1em;margin-right:6px;color:var(--reader,var(--aac-lit-amber-ink-9a5311,#9A5311));font-size:12px;line-height:1}
${s} details.lv > summary .tg:before{content:"\\25B8"}
${s} details.lv[open] > summary .tg:before{content:"\\25BE"}
${s} details.lv[data-opened-by="view"] > summary .tg{color:var(--navy)}
${s} .wh[data-mark="withheld"]:not(.cv-src){color:var(--bad,var(--aac-lit-bad-b3261e,#B3261E))}
${s} .wh{display:inline-block;color:var(--bad,var(--aac-lit-bad-b3261e,#B3261E));font-weight:600;font-size:12.5px}
${s} .wh:before{content:"\\25B8";content:"\\25B8" / "";display:inline-block;width:1em;margin-right:6px;font-size:12px}
${s} .wh[data-row]:before{content:none}
${s} details.lv1.line{border:0;background:transparent;margin-top:4px}
${s} details.lv1.line > summary{padding:2px 0;font-size:13px}
${s} details.lv1.line > .convs,${s} details.lv1.line > .why-missed{margin-top:8px}
${s} tr.drill-row > td{padding:0 10px 12px;border-bottom:1px solid var(--line)}
${s} details.cv-ev{display:block;margin-top:2px;font-weight:400;text-align:left}
${s} details.cv-ev > summary{cursor:pointer;font-size:11.5px;font-weight:600;color:var(--navy);white-space:nowrap}
@media (max-width:600px){${s} .cv-ev-said{white-space:normal}}
${s} details.cv-ev > .cv-ev-body{white-space:normal;margin:6px 0;padding:8px 10px;border:1px dashed var(--aac-lit-dash,#BFC4CC);border-radius:8px;background:var(--aac-lit-paper,#FAF8F4);font-size:12px;min-width:16em}
${s} .cv-ev-k{margin:0 0 4px;color:var(--slate)}
${s} ul.cv-ev-list{margin:0;padding-left:16px;display:grid;gap:2px}
${s} ul.cv-ev-list code{font-family:ui-monospace,Menlo,monospace;font-size:11px;word-break:break-all}
${s} .cv-ev-label{white-space:normal;display:block;margin-top:2px;font-size:11px;font-weight:400;color:var(--slate);text-align:left}
${s} .cv-ev-sides{display:grid;gap:10px;margin-top:8px}
${s} .cv-side-cols{display:grid;grid-template-columns:repeat(auto-fit,minmax(14em,1fr));gap:10px}
${s} .cv-side-producer i{color:var(--slate)}
${s} .cv-side-payload{margin:4px 0;font-family:ui-monospace,Menlo,monospace;font-size:11px;word-break:break-word}
${s} details.lv2{background:var(--aac-lit-paper,#FAF8F4);border-style:dashed}
${s} details.lv2 > summary{color:var(--slate);font-weight:600}
${s} details.lv2 > .pf-b{padding:4px 14px 14px;font-size:12.5px}
${s} details.lv2 > .sc-body{padding:6px 14px 14px;display:grid;gap:14px}
${s} .sc-card{border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-surface,#fff);padding:10px 12px}
${s} .sc-t{margin:0 0 8px;font-size:14px;color:var(--navy)}
${s} .sc-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px;align-items:start}
${s} .sc-happened{grid-column:1;grid-row:1 / span var(--span)}
${s} .sc-criterion{grid-column:2;grid-row:var(--row)}
${s} .sc-verdict{grid-column:3;grid-row:var(--row)}
${s} .sc-name{font-weight:700;color:var(--navy);margin-bottom:4px}
@media (max-width:820px){${s} .sc-grid{grid-template-columns:minmax(0,1fr)}${s} .sc-col{grid-column:1;grid-row:auto}}
${s} :is(.sc-col,tr.crit-row,tr[data-crit],.ck)[data-rule-marked],${s} :is(tr[data-crit],.ck):target{box-shadow:inset 3px 0 0 var(--navy);background:var(--hl,#fff8e1)}
/* A link to a rule's row keeps its case's heading on screen above it. */
${s} :is(tr[data-crit],.ck){scroll-margin-top:45vh}
${s} .sc-h{margin:0 0 6px;font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}
${s} .sc-box{border:1px solid var(--line);border-radius:8px;background:var(--aac-lit-paper,#FAF8F4);padding:8px 10px;margin-bottom:8px}
${s} .sc-v.ok{background:var(--ok-l)}
${s} .sc-v.bad{background:var(--bad-l)}
${s} .sc-v.ne{background:var(--gold-l)}
${s} .sc-k{font-size:11.5px;font-weight:600;color:var(--slate);margin:4px 0 2px}
${s} .sc-q{margin:0;font-style:italic;white-space:pre-wrap}
${s} .sc-gap{margin:6px 0;font-size:12px;color:var(--slate)}
${s} .sc-facts{margin:6px 0;font-family:ui-monospace,Menlo,monospace;font-size:11px;word-break:break-all;color:var(--slate)}
${s} .convs{display:grid;gap:12px}
${s} .conv{border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-surface,#fff)}
${s} .conv-h{display:grid;grid-template-columns:110px auto 1fr auto;gap:10px;align-items:center;padding:8px 12px;font-size:13.5px;background:var(--aac-lit-paper,#FAF8F4);border-bottom:1px solid var(--line);border-radius:10px 10px 0 0}
${s} .conv-h .cid{font-weight:700;color:var(--navy)}
${s} .conv-h .cwhy{color:var(--slate)}
${s} .conv-h .cmodel{color:var(--slate);font-family:ui-monospace,Menlo,monospace;font-size:11.5px;white-space:nowrap}
${s} details.lv2.conv{background:var(--aac-lit-surface,#fff);border-style:solid;margin-top:0}
${s} details.lv2.conv > summary.conv-h{grid-template-columns:1em 110px auto 1fr auto;font-weight:400;color:var(--ink)}
${s} details.lv2.conv:not([open]) > summary.conv-h{border-bottom:0;border-radius:10px}
${s} details.lv2.conv > summary.conv-h .tg{margin:0}
${s} details.lv2.conv > summary.conv-h > :nth-child(n+6){grid-column:2 / -1}
@media (min-width:761px){${s} details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]){grid-template-columns:1em auto 110px auto 1fr auto}${s} details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]) > .pill{justify-self:start}${s} details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]) > :nth-child(6){grid-column:auto}${s} details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]) > :nth-child(n+7){grid-column:2 / -1}}
${s} .sc-in-place > .sc-body{display:grid;gap:14px}
${s} .chat-in-place,${s} .sc-in-place{margin-top:12px}
${s} .chat-in-place > h4,${s} .sc-in-place > h4{margin:16px 0 6px}
${s} .conv-b{padding:4px 16px 16px;font-size:13.5px;font-weight:400;color:var(--ink)}
${s} .conv-b h4{font-size:11.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:16px 0 6px}
${s} .conv-b .small{font-size:12.5px;color:var(--slate);margin:6px 0}
${s} .conv-b .muted{color:var(--slate)}
${s} .why-missed h5{font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:14px 0 6px}
${s} .why-missed table{border-collapse:collapse;font-size:13px;margin:0 0 8px}
${s} .why-missed td{padding:3px 12px 3px 0;border-bottom:1px solid var(--line)}
${s} .why-missed td.n{text-align:right;font-variant-numeric:tabular-nums;font-weight:700;color:var(--bad)}
${s} .why-missed .rsn-h{margin:16px 0 6px;font-size:13.5px;font-weight:700;color:var(--navy)}
${s} .chat .absent{margin:0;padding:10px 12px;border:1px dashed var(--aac-lit-dash,#BFC4CC);border-radius:10px;background:var(--aac-lit-paper,#FAF8F4);color:var(--slate);word-break:break-word;font-size:13px}
${s} .chat .chat-k{font-size:12.5px;color:var(--slate);margin:4px 0 6px}
${s} .chat ol.turns{list-style:none;margin:0;padding:10px;display:grid;gap:6px;max-height:620px;overflow:auto;border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-paper,#FAF8F4)}
${s} .chat li.turn{border-radius:10px;padding:6px 10px;max-width:86%;background:var(--aac-lit-surface,#fff);border:1px solid var(--line);font-size:13.5px}
${s} .chat li.turn.user{justify-self:end;background:var(--person-l);border-color:transparent}
${s} .chat li.turn.assistant{justify-self:start}
${s} .chat li.turn.tool,${s} .chat li.turn.system{justify-self:center;max-width:96%;border-style:dashed;background:var(--aac-lit-surface,#fff)}
${s} .chat li.turn .who{font-size:10.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin-bottom:2px}
${s} .chat-body{padding:4px 12px 12px}
${s} .chat-bar{display:flex;align-items:center;gap:12px;margin:6px 0;font-size:13px}
${s} .chat-bar .chat-close{font-weight:600}
${s} .chat-bar .chat-records{margin-left:auto}
${s} a.chat-static:not([hidden]){display:inline-block;margin-top:8px;font-size:13.5px;font-weight:600}
${s} .chat li.turn .say{white-space:pre-wrap;word-break:break-word}
${s} .chat li.turn pre.say{margin:0;font-family:ui-monospace,Menlo,monospace;font-size:11.5px;max-height:180px;overflow:auto;color:var(--slate)}
${s} .chat li.turn.system .say{max-height:120px;overflow:auto;font-size:12px;color:var(--slate)}
${s} .chat .call{margin-top:4px;font-size:12.5px;background:var(--gold-l);border-radius:6px;padding:3px 8px;word-break:break-word}
${s} .chat .call .call-k{color:var(--slate)}
${s} .chat .call b{font-family:ui-monospace,Menlo,monospace;color:var(--navy);font-size:12px}
${s} .chat .call .call-a{font-family:ui-monospace,Menlo,monospace;font-size:11.5px;color:var(--ink);white-space:pre-wrap;word-break:break-all}
${s} dl.pf{display:grid;grid-template-columns:200px 1fr;gap:4px 12px;margin:6px 0;font-size:12px}
${s} dl.pf dt{color:var(--slate)}
${s} dl.pf dd{margin:0;font-family:ui-monospace,Menlo,monospace;word-break:break-all;color:var(--navy)}
${s} .pf-b p{margin:8px 0;color:var(--slate)}
${s} .pf-b h5{font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--slate);margin:14px 0 4px}
${s} .pill{display:inline-block;padding:1px 9px;border-radius:99px;font-size:12px;font-weight:700;white-space:nowrap;text-align:center}
${s} .pill.ok{background:var(--ok-l);color:var(--ok)}
${s} .pill.bad{background:var(--bad-l);color:var(--bad)}
${s} .pill.na{background:var(--aac-lit-sunken,#EEF0F3);color:var(--slate);border:1px dashed var(--aac-lit-dash,#BFC4CC)}
${s} .pill.ne{background:var(--gold-l);color:var(--aac-lit-amber-ink-8a5a12,#8A5A12)}
${s} dl.prov{display:grid;grid-template-columns:110px 1fr;gap:4px 12px;margin:14px 0 0;padding:10px 12px;border:1px solid var(--line);border-radius:10px;background:var(--aac-lit-surface,#fff);font-size:12.5px}
${s} dl.prov dt{color:var(--slate);font-weight:600}
${s} dl.prov dd{margin:0;color:var(--ink);word-break:break-word}
@media (max-width:760px){${s} dl.pf,${s} dl.prov{grid-template-columns:1fr}${s} .chat li.turn{max-width:100%}${s} .conv-h{grid-template-columns:1fr auto}${s} .conv-h .cmodel{display:none}${s} details.lv2.conv > summary.conv-h{grid-template-columns:1em 1fr auto}${s} details.lv2.conv > summary.conv-h:has(> [data-trust-glyph]){grid-template-columns:1em auto 1fr auto}${s} details.lv2.conv > summary.conv-h > :nth-child(n+4){grid-column:2 / -1}${s} .conv.session .conv-h .cid{white-space:nowrap}${s} .conv.session .conv-h .pill{white-space:normal}}
`;
}
