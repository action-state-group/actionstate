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
 * covers it) and strict verification found nothing wrong. A surface that
 * refuses such a bundle says it was not checked, never that it failed
 * (capsule-viewer#1066).
 */
export function checkpointNotChecked(context: VerifiedBundleContext): boolean {
  const { checkpoint } = verificationBanner(context, []);
  return (
    (checkpoint === "absent" || checkpoint === "unverified") &&
    context.strict?.verdict !== "INVALID"
  );
}

const NOT_CHECKED_ROW = "checkpoint not checked here";
const MARKED = "[data-checkpoint-not-checked]";

function relabelRows(node: HTMLElement): void {
  for (const row of node.querySelectorAll<HTMLElement>(
    '[data-seal="checkpointed"], [data-record-status="checkpointed"]',
  )) {
    if (row.dataset.seal !== undefined) row.dataset.seal = "not_checked";
    if (row.dataset.recordStatus !== undefined)
      row.dataset.recordStatus = "not_checked";
    row.classList.remove("seal-checkpointed");
    row.textContent = NOT_CHECKED_ROW;
  }
  for (const count of node.querySelectorAll<HTMLElement>(
    '[data-coverage-status="checkpointed"]',
  )) {
    count.dataset.coverageStatus = "not_checked";
    count.textContent = `${count.dataset.count} × ${NOT_CHECKED_ROW}`;
  }
  // "0 records uncheckpointed" says every record is under the checkpoint.
  for (const line of node.querySelectorAll('[data-coverage="uncheckpointed"]'))
    line.remove();
}

/**
 * Under a checkpoint nobody checked, no row of `host` reads "checkpointed"
 * (capsule-viewer#1398). Call it once `host` is drawn; a fold built later is
 * relabelled by `relabelBuilt`.
 */
export function markUncheckedCheckpoint(
  host: HTMLElement,
  context: VerifiedBundleContext,
): void {
  if (!checkpointNotChecked(context)) {
    delete host.dataset.checkpointNotChecked;
    return;
  }
  host.dataset.checkpointNotChecked = "";
  relabelRows(host);
}

/** Relabels a body just built inside a host `markUncheckedCheckpoint` marked. */
export function relabelBuilt(body: HTMLElement): void {
  if (body.closest(MARKED) !== null) relabelRows(body);
}
