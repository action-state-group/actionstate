// SPDX-License-Identifier: BSD-3-Clause
/**
 * Was the bundle's checkpoint signature checked? `bundleVerified` does not
 * answer that: it is the gate for drawing a page, and it is true for a bundle
 * whose checkpoint nobody signed (capsule-viewer#1398). A surface that vouches
 * for a bundle asks here too. Both answers are read from
 * agent-action-capsule's banner, so they hold however its plain claims report
 * an unchecked checkpoint.
 */
import {
  verificationBanner,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";

// The banner's value for a checkpoint whose signature was checked, signed in the
// draft -01 claims form (agent-action-capsule#1203).
const EARLIER_FORM = "earlier-form";

const banneredCheckpoint = (context: VerifiedBundleContext): string =>
  verificationBanner(context, []).checkpoint;

/**
 * A banner's checkpoint value that says the signature was checked: verified, or
 * in an earlier form, which a page never words as verified
 * (markUncheckedCheckpoint). The witness notice is drawn under either.
 */
export function checkedValue(checkpoint: string): boolean {
  return checkpoint === "verified" || checkpoint === EARLIER_FORM;
}

/** The checkpoint's signature was checked (checkedValue). */
export function checkpointChecked(context: VerifiedBundleContext): boolean {
  return checkedValue(banneredCheckpoint(context));
}

/** The checkpoint was checked, in an earlier form. */
export function checkpointEarlierForm(context: VerifiedBundleContext): boolean {
  return banneredCheckpoint(context) === EARLIER_FORM;
}

/**
 * The checkpoint's signature was not checked (it has none, or no key here
 * covers it) and nothing was found wrong: strict verification where it ran,
 * else the plain checks. A surface that refuses such a bundle says it was not
 * checked, never that it failed (capsule-viewer#1066).
 */
export function checkpointNotChecked(context: VerifiedBundleContext): boolean {
  const { checkpoint } = verificationBanner(context, []);
  if (checkpoint !== "absent" && checkpoint !== "unverified") return false;
  if (context.strict !== undefined) return context.strict.verdict !== "INVALID";
  const v = context.verification;
  return (
    [v.graphClosure, v.intervalCoverage, v.perRecordMembership].every(
      (c) => c.status !== "fail",
    ) &&
    Object.values(v.capsuleResults).every((r) => r.ok) &&
    v.disclosures.every(
      (d) => d.status === "disclosure_match" || d.status === "withheld",
    )
  );
}

const NOT_CHECKED_ROW = "checkpoint not checked here";
const FAILED_ROW = "checkpoint did not verify";
// Each separately verified bundle's rows answer to the nearest host that says
// so, so a checked receipt inside an unchecked report keeps its own rows.
const ROWS = "data-checkpoint-rows";
const COPY = "data-checkpoint-copy";
const NOT_CHECKED = "not-checked";
const FAILED = "failed";
const EARLIER_ROW = "checkpointed, earlier form";
export const EARLIER_TITLE =
  "This file's log is signed and the signature holds, but it uses an older format, so this page doesn't call it verified.";
// A carried copy's checkpoint is not this file's log (receipt_core.js says the same of its copies).
export const EARLIER_COPY_TITLE =
  "The checkpoint is written in the format of an earlier draft, so this page does not call it verified.";
const watching = new WeakMap<HTMLElement, MutationObserver>();

const isRelabelled = (mark: string): boolean =>
  mark === NOT_CHECKED || mark === FAILED || mark === EARLIER_FORM;

// What a host held when it was marked ahead of a redraw: an earlier draw's, under no new mark.
const earlierDraw = new WeakMap<Element, readonly Node[]>();

/** The mark `node`'s rows answer to when it says they do not read "checkpointed", else null. */
const unverifiedMark = (node: Element): string | null => {
  const host = node.closest(`[${ROWS}]`);
  if (host === null || earlierDraw.get(host)?.some((old) => old.contains(node)))
    return null;
  const mark = host.getAttribute(ROWS);
  return mark !== null && isRelabelled(mark) ? mark : null;
};

const earlierTitle = (node: Element): string =>
  node.closest(`[${ROWS}]`)?.hasAttribute(COPY) === true
    ? EARLIER_COPY_TITLE
    : EARLIER_TITLE;

/** The sentence in the open, once, under the count list or else the first row: a phone never shows a title. */
function explainInOpen(node: HTMLElement, at: Element | undefined): void {
  if (at === undefined || node.querySelector("[data-earlier-form-why]")) return;
  const why = node.ownerDocument.createElement("p");
  why.dataset.earlierFormWhy = "true";
  why.textContent = earlierTitle(at);
  let under = at.closest("ul, table") ?? at;
  // A receipt states what was bought, from whom and for how much under its
  // circles: the sentence goes under those, so it never pushes them off the
  // first screen of a phone.
  const tiles = node.querySelector('[data-tile="item"]')?.parentElement;
  if (
    tiles != null &&
    under.compareDocumentPosition(tiles) & Node.DOCUMENT_POSITION_FOLLOWING
  )
    under = tiles;
  under.after(why);
}

function relabelRows(node: HTMLElement): void {
  const own = (selector: string): HTMLElement[] =>
    [...node.querySelectorAll<HTMLElement>(selector)].filter(
      (found) => unverifiedMark(found) !== null,
    );
  const words = (found: Element): [string, string] => {
    const mark = unverifiedMark(found);
    if (mark === FAILED) return ["failed", FAILED_ROW];
    if (mark === EARLIER_FORM) return ["earlier_form", EARLIER_ROW];
    return ["not_checked", NOT_CHECKED_ROW];
  };
  for (const row of own(
    '[data-seal="checkpointed"], [data-record-status="checkpointed"]',
  )) {
    const [state, said] = words(row);
    if (row.dataset.seal !== undefined) row.dataset.seal = state;
    if (row.dataset.recordStatus !== undefined)
      row.dataset.recordStatus = state;
    if (state === "earlier_form") row.title = earlierTitle(row);
    // A row checked in an earlier form was checked, and keeps that look.
    if (state !== "earlier_form") row.classList.remove("seal-checkpointed");
    row.textContent = said;
  }
  for (const count of own('[data-coverage-status="checkpointed"]')) {
    const [state, said] = words(count);
    count.dataset.coverageStatus = state;
    if (state === "earlier_form") count.title = earlierTitle(count);
    count.textContent = `${count.dataset.count} × ${said}`;
  }
  // "0 records uncheckpointed" says every record is under the checkpoint,
  // which holds under a checked one in an earlier form.
  for (const line of own('[data-coverage="uncheckpointed"][data-count="0"]'))
    if (unverifiedMark(line) !== EARLIER_FORM) line.remove();
  explainInOpen(
    node,
    own('[data-coverage-status="earlier_form"]')[0] ??
      own('[data-seal="earlier_form"], [data-record-status="earlier_form"]')[0],
  );
}

/**
 * Sets `host`'s answer, dropping any earlier one: `NOT_CHECKED`, `FAILED` or
 * `EARLIER_FORM` relabels its rows now and whatever a draw, a click or a fold adds later.
 */
function setMark(host: HTMLElement, mark: string | null, now = true): void {
  watching.get(host)?.disconnect();
  watching.delete(host);
  if (mark !== EARLIER_FORM)
    for (const why of host.querySelectorAll(":scope p[data-earlier-form-why]"))
      why.remove();
  if (mark === null) {
    host.removeAttribute(ROWS);
    return;
  }
  host.setAttribute(ROWS, mark);
  if (!isRelabelled(mark)) return;
  // An earlier draw's rows, and what a reader opens in them while the new one
  // is built, are never relabelled.
  if (now) earlierDraw.delete(host);
  else earlierDraw.set(host, [...host.childNodes]);
  relabelRows(host);
  const view = host.ownerDocument.defaultView ?? globalThis.window;
  if (view === undefined) return;
  const observer = new view.MutationObserver(() => relabelRows(host));
  observer.observe(host, { childList: true, subtree: true });
  watching.set(host, observer);
}

/**
 * Under a checkpoint nobody checked, one that did not verify, or one checked in
 * an earlier form, no row of `host` reads "checkpointed", whatever else the bundle's checks found
 * (capsule-viewer#1398, #1407). Call it before `host` is drawn, so a page around it
 * never relabels a checked bundle's rows. `inside` says `host` sits within
 * another bundle's page, so a checked one must say so too. The returned
 * function puts the earlier mark back, for a draw that fails and restores what
 * `host` showed. `now` false leaves the rows `host` shows already alone: they
 * are an earlier draw's. `copy` says `host` holds a carried copy's rows, whose
 * earlier form is said of that checkpoint, not of this file's log.
 */
export function markUncheckedCheckpoint(
  host: HTMLElement,
  context: VerifiedBundleContext,
  inside = host.parentElement?.closest(`[${ROWS}]`) != null,
  now = true,
  copy = false,
): () => void {
  if (copy) host.setAttribute(COPY, "true");
  const before = host.getAttribute(ROWS);
  const checkpoint = banneredCheckpoint(context);
  setMark(
    host,
    checkpoint === "invalid"
      ? FAILED
      : checkpoint === EARLIER_FORM
        ? EARLIER_FORM
        : checkpoint !== "verified"
          ? NOT_CHECKED
          : inside
            ? "checked"
            : null,
    now,
  );
  return () => setMark(host, before);
}

/**
 * Relabels a body just built under a marked checkpoint, at once: a page
 * written for no script is read before any observer runs.
 */
export function relabelBuilt(body: HTMLElement): void {
  if (unverifiedMark(body) !== null) relabelRows(body);
}
