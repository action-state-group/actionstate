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
import { reportSealedDay } from "@action-state-group/agent-action-capsule";
import { caseDaysOf, isDay } from "./case-day.js";
import { caseNotCarried } from "./case-nested.js";

// Sherlock's wording (Buzz, actionstate#2535): the mechanism ("case bundle",
// "headers only") is not for the face of the page.
export const CASE_TEXT_WITHHELD_CLAIM_NOTE =
  "The holder withheld the conversation text this claim was judged on, so it is not in this copy.";
// A claim a rule computed from the records (tier "recomputed") had no judge, so it was not "judged on" anything (#1549,
// Sherlock2: "checked on" is wrong when the claim could not be checked).
export const CASE_TEXT_WITHHELD_CHECKED_NOTE =
  "The holder withheld the conversation text in this claim's records, so it is not in this copy.";
export const CASE_TEXT_WITHHELD_CONVERSATION_NOTE =
  "The holder withheld the text of this conversation, so it is not in this copy.";

// The conversation row of a case whose book this copy leaves out (evidencebook#2524). Sherlock's
// wording (Buzz, final unless Steven overrides): it replaces "not stated" on the row.
export const CASE_NOT_CARRIED_ROW_NOTE =
  "Not in this copy, to keep the page small. Ask the holder for it with an Evidence Request.";

/**
 * The row's note, or undefined unless every given claim cites a case left out of this copy. Not a
 * `.cmodel`: a narrow screen hides that column, and this reason must stay on the row.
 */
export function caseNotCarriedNote(
  ...claims: readonly (ResultClaim | undefined)[]
): HTMLElement | undefined {
  // A rule that did not apply has no claim; it neither makes nor breaks the row.
  const own = claims.filter((c) => c !== undefined);
  if (own.length === 0 || !own.every((c) => caseNotCarried(c)))
    return undefined;
  const note = document.createElement("span");
  note.className = "small";
  note.dataset.caseNotCarried = "row";
  note.textContent = CASE_NOT_CARRIED_ROW_NOTE;
  return note;
}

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
  // The conversation block's note is shared by many claims and keeps its words; one claim's says how it was reached.
  const ruleOnly = claims.every(
    (c) => c === undefined || !caseTextWithheld(c) || c.tier === "recomputed",
  );
  note.textContent =
    kind === "claim"
      ? ruleOnly
        ? CASE_TEXT_WITHHELD_CHECKED_NOTE
        : CASE_TEXT_WITHHELD_CLAIM_NOTE
      : CASE_TEXT_WITHHELD_CONVERSATION_NOTE;
  return note;
}

/**
 * capsule-viewer#889: what a `--payloads none` page can say of a case from
 * what travels, when no report says it: the one `case_bundle` record the
 * conversation's claims cite (its id, the case record a `selected` page
 * names, #888) and the UTC day its disclosed header says it was committed,
 * the day the case record was sealed (evidencebook `book case set seal`).
 * Undefined unless the claims cite exactly one distinct disclosed
 * case_bundle record, sealed with `payloads: "none"`, whose
 * `statement.case` is this conversation (`<id>` or `urn:<id>`), so another
 * case's record or day is never shown. `sealedDay` is absent when
 * `committed_at` is not an RFC 3339 UTC time on a real calendar day.
 */
export interface WithheldCase {
  readonly recordId: string;
  readonly sealedDay?: string;
}

const COMMITTED = /^(\d{4}-\d{2}-\d{2})T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/u;

export function withheldCaseOf(
  result: ResultRoot,
  claims: readonly ResultClaim[],
  conversationId: string,
): WithheldCase | undefined {
  const ids = new Set<string>();
  for (const claim of claims)
    for (const ref of claim.evidence) {
      const record = result.records.get(ref.digest);
      if (record?.agentInput.state !== "disclosed") continue;
      if (object(record.agentInput.payload).record_type === "case_bundle")
        ids.add(ref.digest);
    }
  if (ids.size !== 1) return undefined;
  const recordId = [...ids][0]!;
  const header = object(result.records.get(recordId)!.agentInput.payload);
  const statement = object(header.statement);
  if (
    statement.payloads !== "none" ||
    (statement.case !== conversationId &&
      statement.case !== `urn:${conversationId}`)
  )
    return undefined;
  const day =
    typeof header.committed_at === "string"
      ? COMMITTED.exec(header.committed_at)?.[1]
      : undefined;
  return day !== undefined && isDay(day)
    ? { recordId, sealedDay: day }
    : { recordId };
}

/**
 * capsule-viewer#889: the day a withheld case's sealing is dated by, when
 * nothing else dates it: the day its case record (`found`) was committed,
 * only when the page dates the case by that same record (its `caseDays`
 * entry, case-day.ts), every claim of the conversation was judged on text
 * this copy withholds, and no claim's report states a day. Otherwise
 * undefined, and the sealed day stays what the reports say.
 */
export function withheldSealedDay(
  result: ResultRoot,
  claims: readonly ResultClaim[],
  found: WithheldCase,
): string | undefined {
  if (
    found.sealedDay === undefined ||
    caseDaysOf(result)?.get(found.recordId) === undefined ||
    claims.length === 0 ||
    !claims.every((claim) => caseTextWithheld(claim)) ||
    claims.some((claim) => reportSealedDay(result.records, claim) !== undefined)
  )
    return undefined;
  return found.sealedDay;
}
