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

/** The checkpoint's signature was verified. */
export function checkpointChecked(context: VerifiedBundleContext): boolean {
  return verificationBanner(context, []).checkpoint === "verified";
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
// Each separately verified bundle's rows answer to the nearest host that says
// so, so a checked receipt inside an unchecked report keeps its own rows.
const ROWS = "data-checkpoint-rows";
const NOT_CHECKED = "not-checked";
const watching = new WeakMap<HTMLElement, MutationObserver>();

const underUnchecked = (node: Element): boolean =>
  node.closest(`[${ROWS}]`)?.getAttribute(ROWS) === NOT_CHECKED;

function relabelRows(node: HTMLElement): void {
  const own = (selector: string): HTMLElement[] =>
    [...node.querySelectorAll<HTMLElement>(selector)].filter(underUnchecked);
  for (const row of own(
    '[data-seal="checkpointed"], [data-record-status="checkpointed"]',
  )) {
    if (row.dataset.seal !== undefined) row.dataset.seal = "not_checked";
    if (row.dataset.recordStatus !== undefined)
      row.dataset.recordStatus = "not_checked";
    row.classList.remove("seal-checkpointed");
    row.textContent = NOT_CHECKED_ROW;
  }
  for (const count of own('[data-coverage-status="checkpointed"]')) {
    count.dataset.coverageStatus = "not_checked";
    count.textContent = `${count.dataset.count} × ${NOT_CHECKED_ROW}`;
  }
  // "0 records uncheckpointed" says every record is under the checkpoint.
  for (const line of own('[data-coverage="uncheckpointed"][data-count="0"]'))
    line.remove();
}

/** Relabels now, and whatever a click or a fold adds to `host` later. */
function watch(host: HTMLElement): void {
  host.setAttribute(ROWS, NOT_CHECKED);
  relabelRows(host);
  const view = host.ownerDocument.defaultView ?? globalThis.window;
  if (view === undefined) return;
  const observer = new view.MutationObserver(() => relabelRows(host));
  observer.observe(host, { childList: true, subtree: true });
  watching.set(host, observer);
}

/**
 * Drops `host`'s mark before it is drawn again. The returned function puts it
 * back, for a render that fails and restores what `host` showed.
 */
export function suspendCheckpointMark(host: HTMLElement): () => void {
  const before = host.getAttribute(ROWS);
  watching.get(host)?.disconnect();
  watching.delete(host);
  host.removeAttribute(ROWS);
  return () => {
    if (before === NOT_CHECKED) watch(host);
    else if (before !== null) host.setAttribute(ROWS, before);
  };
}

/**
 * Under a checkpoint nobody checked, no row of `host` reads "checkpointed"
 * (capsule-viewer#1398). Call it once `host` is drawn. `inside` says `host`
 * will sit within another bundle's page, so a checked one must say so too.
 */
export function markUncheckedCheckpoint(
  host: HTMLElement,
  context: VerifiedBundleContext,
  inside = host.parentElement?.closest(`[${ROWS}]`) != null,
): void {
  suspendCheckpointMark(host);
  if (checkpointNotChecked(context)) watch(host);
  else if (inside) host.setAttribute(ROWS, "checked");
}

/**
 * Relabels a body just built under an unchecked checkpoint, at once: a page
 * written for no script is read before any observer runs.
 */
export function relabelBuilt(body: HTMLElement): void {
  if (underUnchecked(body)) relabelRows(body);
}
