// SPDX-License-Identifier: Apache-2.0
// The reader's ML-DSA keys a bundle was verified with (capsule-viewer#1428), so a copy the bundle carries is verified with
// the same keys wherever it is verified: the page, the receipt API and a presentation module in the runtime, which asks for
// them through EvidenceGraph.candidateKeysOf(context.bundle). Keyed by the bundle object, which every context derived from
// it shares, and held weakly.
import type { VerifiedBundleContextOptions } from "@action-state-group/agent-action-capsule";

type Keys = NonNullable<VerifiedBundleContextOptions["candidateKeys"]>;
const kept = new WeakMap<object, Keys>();

/** The caller's keys as they are now, each with its own bytes: a later change of the caller's array or key bytes reaches neither the verification nor the map. */
export function snapshotCandidateKeys(
  keys: VerifiedBundleContextOptions["candidateKeys"],
): Keys | undefined {
  return keys === undefined
    ? undefined
    : Object.freeze(structuredClone([...keys]));
}

/** Records the keys a bundle is verified with now, so a render with none does not inherit an earlier render's; a bundle that is not an object records nothing. */
export function rememberCandidateKeys(
  bundle: unknown,
  keys: VerifiedBundleContextOptions["candidateKeys"],
): void {
  if (typeof bundle !== "object" || bundle === null) return;
  if (keys === undefined) kept.delete(bundle);
  else kept.set(bundle, keys);
}

/** The keys a bundle was verified with, or undefined. */
export function candidateKeysOf(bundle: unknown): Keys | undefined {
  return typeof bundle === "object" && bundle !== null
    ? kept.get(bundle)
    : undefined;
}

/** The options a carried copy is verified with: the parent bundle's keys, when it had any. */
export function memberOptions(parent: unknown): VerifiedBundleContextOptions {
  const candidateKeys = candidateKeysOf(parent);
  return candidateKeys === undefined ? {} : { candidateKeys };
}
