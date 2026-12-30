// SPDX-License-Identifier: Apache-2.0
/**
 * Whether a receipt's incomplete verdict comes only from a producer
 * selection (capsule-viewer#523): every strict claim passed with no
 * finding, except interval coverage, withheld only because the producer
 * chose the records. Internal to receipt.ts; not a package export.
 */
import {
  isProducerSelection,
  SELECTION_NOT_CHECKABLE,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";

const EARLIER_FINDING = "checkpoint_earlier_form";

/**
 * `context` without what an earlier-form checkpoint alone adds to the strict
 * claims, so a caller can ask what else was left unchecked. The caller says
 * the earlier form in its own words.
 */
export function besideEarlierForm(
  context: Pick<VerifiedBundleContext, "strict" | "verification">,
): Pick<VerifiedBundleContext, "strict" | "verification"> {
  const strict = context.strict;
  if (strict === undefined) return context;
  return {
    verification: context.verification,
    strict: {
      ...strict,
      claims: strict.claims.map((claim) => {
        const findings = claim.findings.filter((f) => f !== EARLIER_FINDING);
        if (findings.length === claim.findings.length) return claim;
        return {
          ...claim,
          findings,
          status: claim.name === "checkpoint" ? "pass" : claim.status,
        };
      }),
    },
  };
}

export function selectionOnly(
  context: Pick<VerifiedBundleContext, "strict" | "verification">,
): boolean {
  const strict = context.strict;
  if (strict === undefined || !isProducerSelection(context.verification))
    return false;
  return strict.claims.every((claim) =>
    claim.name === "interval_coverage"
      ? claim.findings.length === 1 &&
        claim.findings[0] === SELECTION_NOT_CHECKABLE
      : claim.status === "pass" && claim.findings.length === 0,
  );
}
