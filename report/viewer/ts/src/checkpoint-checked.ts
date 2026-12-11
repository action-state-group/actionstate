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
