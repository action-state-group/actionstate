// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#791: a claim that cites a `case_bundle` record sealed with
// `payloads: "none"` was judged on conversation text this copy does not
// carry: the case bundle holds the records' headers and Capsules only
// (evidencebook report/caseset.go `CaseBundleStatement`). Sherlock2's
// condition on that default (rule R13, withheld is shown as withheld): the
// judged rows say so.
//
// `markCaseTextWithheld` reads each claim where the Result root is built
// and again at each exported renderer's entry (idempotent); the renderers (the claims table, the contract-report layouts) ask
// `caseTextWithheld` and draw `caseTextNote`, so no renderer needs the
// Result to answer. Only a disclosed header whose `statement.payloads` is
// "none" counts: an unreadable header or statement asserts nothing.
import type {
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";

// Sherlock2's wording (Buzz thread on #791): the mechanism ("case bundle",
// "headers only") is not for the face of the page.
export const CASE_TEXT_WITHHELD_CLAIM_NOTE =
  "The conversation text this claim was judged on is not in this copy.";
export const CASE_TEXT_WITHHELD_CONVERSATION_NOTE =
  "The text of this conversation is not in this copy.";

const withheld = new WeakSet<ResultClaim>();

function object(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

export function markCaseTextWithheld(result: ResultRoot): ResultRoot {
  for (const claim of result.claims) {
    const none = claim.evidence.some((ref) => {
      const record = result.records.get(ref.digest);
      if (record === undefined || record.agentInput.state !== "disclosed")
        return false;
      const header = object(record.agentInput.payload);
      return (
        header.record_type === "case_bundle" &&
        object(header.statement).payloads === "none"
      );
    });
    if (none) withheld.add(claim);
  }
  return result;
}

export function caseTextWithheld(claim: ResultClaim | undefined): boolean {
  return claim !== undefined && withheld.has(claim);
}

/**
 * The note, or undefined when no given claim was judged on withheld text.
 * `claim` names one claim; `conversation` is the one note a block of rules
 * judged over one conversation carries, drawn in the block's header so it is
 * seen with the block folded and stays with it however a reader reaches a
 * rule.
 */
export function caseTextNote(
  kind: "claim" | "conversation",
  ...claims: readonly (ResultClaim | undefined)[]
): HTMLElement | undefined {
  if (!claims.some(caseTextWithheld)) return undefined;
  const note = document.createElement(kind === "claim" ? "p" : "span");
  note.className = "small";
  note.dataset.caseTextWithheld = kind;
  note.textContent =
    kind === "claim"
      ? CASE_TEXT_WITHHELD_CLAIM_NOTE
      : CASE_TEXT_WITHHELD_CONVERSATION_NOTE;
  return note;
}
