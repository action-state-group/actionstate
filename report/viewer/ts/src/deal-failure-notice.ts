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
import { committedPayload } from "./counterparty-half.js";

export const DEAL_FAILURE_WORDS = Object.freeze({
  headline: "This record can't be trusted",
  changed: "A step was changed after it was sealed.",
  missing: "A step is missing from the log.",
  unclear: "The steps don't line up: one may be missing or changed.",
  unbound: "The check report this page carries does not match this file.",
  values: "Some values shown in this file also do not match what was sealed.",
  unconfirmed:
    "The file's maker states it holds every record. This page's checks did not confirm that.",
  unconfirmedPart:
    "The file's maker states it does not hold every record. This page's checks did not confirm which records it holds.",
  unconfirmedOther:
    "The file's maker makes a statement about which records it holds. This page's checks did not confirm it.",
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

/**
 * Whether a disclosed value was compared with its record's digest and differs.
 * The verifier also says `disclosure_mismatch`, with no member, for a value it
 * could not compare (its record is missing or does not match its ID): that
 * value may be as it was sealed, so it is never said to differ.
 */
export function valueMismatch(
  disclosures: readonly {
    readonly member: string;
    readonly status: string;
  }[],
): boolean {
  return disclosures.some(
    (d) => d.member !== "" && d.status === "disclosure_mismatch",
  );
}

/**
 * What the completeness statement says where a check of what the file holds
 * failed (#3983): the maker's declaration as the maker's, never as a value.
 * A mode this page does not know is not repeated. Undefined where the file
 * states none.
 */
export function unconfirmedWords(
  recordsMode: string | undefined,
): string | undefined {
  if (recordsMode === undefined) return undefined;
  if (recordsMode === "complete") return DEAL_FAILURE_WORDS.unconfirmed;
  return recordsMode === "declared_incomplete"
    ? DEAL_FAILURE_WORDS.unconfirmedPart
    : DEAL_FAILURE_WORDS.unconfirmedOther;
}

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

/** The verified receipt's own titles (go/receipt/wording-en.json, deal.surface.title*). */
const TITLES = {
  buyer: "Order receipt",
  seller: "Sale receipt",
  other: "Deal receipt",
} as const;

/**
 * Which receipt this is and when the copy was made, for a copy that did not
 * verify (#3985, #3992). Every value is the file's own, said as the file says
 * it: nothing here was confirmed. "Private copy" is said only of a copy whose
 * own report names the holder (`keep`); a time is said only when the report
 * states one with its zone.
 */
export function dealFailureHeading(
  bundle: unknown,
  time: (written: string) => string | undefined,
): { readonly title: string; readonly asOf: string | undefined } {
  const report = obj(
    obj(obj(obj(bundle)["extensions"])["x-deal-report/v0"])["agent_input"],
  );
  const title = TITLES[dealHolderRole(bundle) ?? "other"];
  const written = report["as_of"];
  const at = typeof written === "string" ? time(written) : undefined;
  return {
    title:
      report["audience"] === "keep"
        ? `${title} · your private copy, as the file says · not verified`
        : `${title}, as the file says · not verified`,
    asOf: at === undefined ? undefined : `Copy as of ${at}, as the file says.`,
  };
}

/**
 * The file's record count (#3984). Where the file carries records as the other
 * side's copy, they are not in the count, and are named as the file names them:
 * nothing about them is said to be verified.
 */
export function dealRecordsWord(bundle: unknown, count: number): string {
  const words = `${count} ${count === 1 ? "record" : "records"} in this file`;
  const half = obj(obj(bundle)["extensions"])["x-deal-v1-counterparty-half"];
  const theirs = obj(obj(half)["bundle"])["records"];
  const carried =
    Array.isArray(theirs) &&
    theirs.some((r) => {
      const id = obj(r)["capsule_id"];
      return typeof id === "string" && id !== "";
    });
  return carried
    ? `${words}, and, as the file says, the other side's signed agreement`
    : words;
}

/**
 * The one altered step's number where the file says that step was a payment,
 * and this page's checks did not confirm it (#4038). The type is read from the
 * payload the failed record's disclosure names, which no passed check ties to
 * the record. A refund or a remedy is not said to be "the payment".
 */
export async function dealAlteredPaymentStep(
  bundle: unknown,
  disclosures: readonly {
    readonly capsuleId: string;
    readonly member: string;
    readonly status: string;
  }[],
  records: readonly { capsuleId: string; identityOk: boolean }[],
  alteredSteps: readonly number[] | null,
): Promise<number | undefined> {
  const failed = records.filter((r) => !r.identityOk);
  if (alteredSteps?.length !== 1 || failed.length !== 1) return undefined;
  const id = failed[0]!.capsuleId;
  const confirmed = disclosures.some(
    (d) =>
      d.capsuleId === id &&
      d.member === "agent_input" &&
      d.status === "disclosure_match",
  );
  if (confirmed) return undefined;
  const header = obj(obj(obj(bundle)["disclosures"])[id])["agent_input"];
  if (obj(header)["seq"] !== alteredSteps[0]) return undefined;
  const payload = obj(await committedPayload(obj(bundle), header));
  const body = obj(payload["body"]);
  const block = obj(payload["x-deal-v1"]);
  // The payload is that step's own, of the same deal, and states a leg.
  // The deal is the one the other records name, from values the page matched.
  const deals = new Set(
    disclosures
      .filter(
        (d) =>
          d.capsuleId !== id &&
          d.member === "agent_input" &&
          d.status === "disclosure_match",
      )
      .map(
        (d) =>
          obj(obj(obj(obj(bundle)["disclosures"])[d.capsuleId])["agent_input"])[
            "subject_ref"
          ],
      ),
  );
  const [dealId] = deals;
  return block["record_type"] === "settle" &&
    block["seq"] === alteredSteps[0] &&
    deals.size === 1 &&
    typeof dealId === "string" &&
    dealId !== "" &&
    obj(header)["subject_ref"] === dealId &&
    block["deal_id"] === dealId &&
    (body["leg"] === "payer" || body["leg"] === "payee") &&
    !("reverses" in body) &&
    !("remedy_for" in body)
    ? alteredSteps[0]
    : undefined;
}

/** The sentence for a check this notice has no plain cause for: AAC's own words for it, so nothing fails silently. */
function otherCheck(words: string): string {
  const w = words.replace(/\.$/, "");
  return `A check failed: ${w.charAt(0).toLowerCase()}${w.slice(1)}.`;
}

export interface DealFailureInput {
  /** The ids of the checks the page ran and failed (VerificationCheckLists.failed). */
  readonly failed: readonly string[];
  /** A disclosed value was compared with its record's digest and differs (valueMismatch). */
  readonly valueMismatch: boolean;
  /** capsulectl reported the other side's signed agreement as failed. */
  readonly halfFailed: boolean;
  /** capsulectl's report failed the copy for a reason the page cannot name. */
  readonly reportFailedOther: boolean;
  /** The carried check report names another file (#1135): the page's own finding. */
  readonly unbound: boolean;
  readonly role: "buyer" | "seller" | null;
  /** dealAlteredSteps' answer. */
  readonly alteredSteps: readonly number[] | null;
  /** dealAlteredPaymentStep's answer. */
  readonly alteredPayment?: number | undefined;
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
  if (failed.has("record-digests") || failed.has("producer-signatures")) {
    out.push(
      input.alteredSteps?.length === 1
        ? `The contents of step ${input.alteredSteps[0]} do not match what was sealed.`
        : DEAL_FAILURE_WORDS.changed,
    );
    if (input.alteredPayment !== undefined)
      out.push(
        `The file says step ${input.alteredPayment} was the payment. This page's checks did not confirm that.`,
      );
  } else if (failed.has("range")) out.push(DEAL_FAILURE_WORDS.missing);
  else if (
    failed.has("closure") ||
    failed.has("membership") ||
    failed.has("disclosures")
  )
    out.push(DEAL_FAILURE_WORDS.unclear);
  // "Also": the disclosed-values check failing always adds one of the sentences above first (#3986).
  if (failed.has("disclosures") && input.valueMismatch)
    out.push(DEAL_FAILURE_WORDS.values);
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
