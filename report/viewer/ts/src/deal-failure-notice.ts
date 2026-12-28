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
  next: "Get a new copy of this file and open it here. If someone sent it to you, ask them to send it again. If you made it from your own records, make it again.",
  bought:
    "What was bought is not shown: this file did not verify, so nothing in it can be relied on.",
});

/** The finding codes that have an approved plain sentence (#3923); the codes themselves stay in Technical details. */
const CODE_WORDS: readonly (readonly [string, string])[] = [
  [
    "citation_dangling",
    "A step points to another step that is not in this file.",
  ],
  ["range_proof_invalid", "This file cannot show that it holds every step."],
  ["record_identity_invalid", "A step's contents do not match its ID."],
];

/** The banner's failure line in plain words, and the sentence with the codes it replaces, or null when it has none. */
export function dealBannerDetail(detail: string): {
  plain: string;
  codes: string | null;
} {
  const codes = /What failed: .*\.$/.exec(detail)?.[0] ?? null;
  if (codes === null) return { plain: detail, codes };
  const words = CODE_WORDS.filter(([code]) => codes.includes(code)).map(
    ([, sentence]) => sentence,
  );
  const rest = detail.slice(0, detail.length - codes.length).trim();
  return { plain: [rest, ...words].filter(Boolean).join(" "), codes };
}

/**
 * The step number of the one record whose contents no longer match its ID,
 * worked out from the other records only, never from what the failed record
 * says about itself: every other record verified and states its own step, no
 * record is missing from the log, and exactly one number of 1..N is left.
 * Null otherwise.
 */
export function dealAlteredSteps(
  bundle: unknown,
  verification: {
    readonly intervalCoverage: { readonly status: string };
    readonly disclosures: readonly {
      readonly capsuleId: string;
      readonly member: string;
      readonly status: string;
    }[];
  },
  records: readonly {
    capsuleId: string;
    identityOk: boolean;
    signature: string;
  }[],
): number[] | null {
  const failed = records.filter((r) => !r.identityOk);
  if (failed.length !== 1 || verification.intervalCoverage.status !== "pass")
    return null;
  const disclosures = obj(obj(bundle)["disclosures"]);
  const taken = new Set<unknown>();
  for (const r of records) {
    if (!r.identityOk) continue;
    const matched = verification.disclosures.some(
      (d) =>
        d.capsuleId === r.capsuleId &&
        d.member === "agent_input" &&
        d.status === "disclosure_match",
    );
    const seq = obj(obj(disclosures[r.capsuleId])["agent_input"])["seq"];
    if (r.signature !== "authored" || !matched) return null;
    if (!Number.isInteger(seq) || taken.has(seq)) return null;
    taken.add(seq);
  }
  const left = records.map((_, i) => i + 1).filter((step) => !taken.has(step));
  return left.length === 1 ? left : null;
}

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
  /** dealAlteredSteps' answer. */
  readonly alteredSteps: readonly number[] | null;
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
    out.push(
      input.alteredSteps?.length === 1
        ? `The contents of step ${input.alteredSteps[0]} do not match what was sealed.`
        : DEAL_FAILURE_WORDS.changed,
    );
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
