// SPDX-License-Identifier: BSD-3-Clause
/**
 * What a buyer reads first when a deal receipt does not verify (capsule-viewer#557).
 *
 * A deal copy that fails its checks is refused: no receipt is drawn
 * (docs/design/receipt-view-model.md, "the existing tamper tests"), so the page
 * is AAC's refusal banner and its ten checks in AAC's own words. This notice
 * goes above that banner, only on a deal receipt, and says in plain words that
 * the record cannot be trusted, which part failed and what to do next. The
 * words are Sherlock2's (Buzz db648632, 0ddfb166 in the #557 thread), under
 * the wording delegation; nothing here names a tool (u299).
 */
export const DEAL_FAILURE_WORDS = Object.freeze({
  headline: "This record can't be trusted",
  changed: "A step was changed after it was sealed.",
  missing: "A step is missing from the log.",
  unclear: "The steps don't line up: one may be missing or changed.",
  unbound: "The check report this page carries does not match this file.",
  next: "Ask for the file again and open it here.",
});

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj =>
  typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Obj) : {};

/** An x-deal-v1 receipt: the copies this notice speaks for. */
export function isDealReceipt(bundle: unknown): boolean {
  return "x-deal-v1" in obj(obj(bundle)["extensions"]);
}

/** The holder's role as the copy's own sealed agreement states it, else null. */
export function dealHolderRole(bundle: unknown): "buyer" | "seller" | null {
  const agreement = obj(
    obj(obj(obj(bundle)["extensions"])["x-deal-v1"])["book"],
  )["agreement"];
  const role = obj(obj(obj(agreement)["payload"])["body"])["role"];
  return role === "buyer" || role === "seller" ? role : null;
}

/** Whether the file's log is in the newer format, which older releases do not read. */
export function newerLogFormat(bundle: unknown): boolean {
  return (
    obj(obj(bundle)["completeness_certificate"])["leaf"] === "mmr-profile-01"
  );
}

/**
 * The records a deal's book carries that are not among the file's own
 * `records`, each by whose key signed it: the holder's, the other side's,
 * or an adjudicator's (neither of the two the agreement names).
 */
export function dealRecordsOutside(
  bundle: unknown,
  records: ReadonlyMap<string, unknown>,
): ("buyer" | "seller" | "adjudicator")[] {
  const role = dealHolderRole(bundle);
  const book = obj(obj(obj(obj(bundle)["extensions"])["x-deal-v1"])["book"]);
  const agreement = obj(book["agreement"]);
  const holderKey = obj(agreement["record"])["key_id"];
  const otherKey = obj(obj(agreement["payload"])["body"])["counterparty_key"];
  if (role === null) return [];
  const outside = new Map<string, "buyer" | "seller" | "adjudicator">();
  for (const pair of [agreement, ...Object.values(obj(book["relied_on"]))]) {
    const record = obj(obj(pair)["record"]);
    const id = record["capsule_id"];
    if (typeof id !== "string" || records.has(id)) continue;
    outside.set(
      id,
      record["key_id"] === holderKey
        ? role
        : record["key_id"] === otherKey
          ? role === "buyer"
            ? "seller"
            : "buyer"
          : "adjudicator",
    );
  }
  return [...outside.values()];
}

/** The sentence for a check this notice has no plain cause for: AAC's own words for it, so nothing fails silently. */
function otherCheck(words: string): string {
  const w = words.replace(/\.$/, "");
  return `A check failed: ${w.charAt(0).toLowerCase()}${w.slice(1)}.`;
}

export interface DealFailureInput {
  /** The ids of the checks the page ran and failed (VerificationCheckLists.failed). */
  readonly failed: readonly string[];
  /** capsulectl reported the other side's signed agreement as failed. */
  readonly halfFailed: boolean;
  /** capsulectl's report failed the copy for a reason the page cannot name. */
  readonly reportFailedOther: boolean;
  /** The carried check report names another file (#1135): the page's own finding. */
  readonly unbound: boolean;
  readonly role: "buyer" | "seller" | null;
  /** AAC's words for a failed check id (verificationCheckWords). */
  readonly words: (id: string) => string;
}

/**
 * One sentence per cause, in Sherlock2's order: the first match of changed,
 * missing and unclear wins (the closure, membership and disclosure checks also fail
 * for a dropped step, so alone they name no cause), then the other side's agreement,
 * then any check without a plain cause.
 */
export function dealFailureCauses(input: DealFailureInput): string[] {
  const failed = new Set(input.failed);
  const out: string[] = [];
  if (failed.has("record-digests") || failed.has("producer-signatures"))
    out.push(DEAL_FAILURE_WORDS.changed);
  else if (failed.has("range")) out.push(DEAL_FAILURE_WORDS.missing);
  else if (
    failed.has("closure") ||
    failed.has("membership") ||
    failed.has("disclosures")
  )
    out.push(DEAL_FAILURE_WORDS.unclear);
  if (input.unbound) out.push(DEAL_FAILURE_WORDS.unbound);
  if (input.halfFailed) {
    const side =
      input.role === "buyer"
        ? "The seller's"
        : input.role === "seller"
          ? "The buyer's"
          : "The other side's";
    out.push(`${side} signed agreement didn't verify.`);
  }
  const named = new Set([
    "record-digests",
    "producer-signatures",
    "range",
    "closure",
    "membership",
    // A record that is changed or gone no longer matches the digest a disclosed value committed to.
    "disclosures",
  ]);
  for (const id of input.failed)
    if (!named.has(id)) out.push(otherCheck(input.words(id)));
  if (out.length === 0 && input.reportFailedOther)
    out.push("The verifier did not pass this file.");
  return out;
}
