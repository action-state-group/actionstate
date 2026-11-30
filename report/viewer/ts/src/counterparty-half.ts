// SPDX-License-Identifier: Apache-2.0
// The other side's signed agreement an x-deal-v1 keep copy carries
// (`extensions["x-deal-v1-counterparty-half"]`), checked by the page itself
// (capsule-viewer#701; Sherlock2: a badge ticks only where the check ran on
// this page). capsulectl reports the same half as `verified`; the receipt's
// BOTH SIDES SIGNED stamp is drawn checked only when this check also passes.
//
// The check is the four things "both sides signed the same terms" says:
//   1. the half is a bundle that verifies, and its agreement record is signed
//      by the key the holder's sealed agreement names as its counterparty;
//   2. the holder's own agreement is authenticated the same way (its record
//      is in this copy, signed, its header attested by the record and its
//      payload bound to the header's commitment), so no embedded value the
//      comparison reads is taken on trust;
//   3. the half names the holder's signing key as its own counterparty;
//   4. both agreements seal the same deal, offer and terms (rows) digests, and
//      the offerer's agreement saw exactly the acceptor's record (`seen`).
//
// A half the copy does not carry in full (a record, header or payload left
// out, the sides or `seen` not stated) cannot be checked: the result is null
// and the stamp reads as capsulectl reported it. Only a half that is carried
// and does not hold is `fail`.

import {
  buildVerifiedBundleContext,
  bundleVerified,
  jcs,
  sha256Hex,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";

/** `pass`: every condition held. `fail`: a half is carried and one condition did not hold. */
export type CounterpartyHalfFinding = "pass" | "fail";

type Obj = Record<string, unknown>;
const obj = (v: unknown): Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v) ? (v as Obj) : {};
const str = (v: unknown): string | null => (typeof v === "string" ? v : null);
const isObj = (v: unknown): v is Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v);
const HEX64 = /^[0-9a-f]{64}$/u;

// The JCS-SHA-256 of a value, null when it has no canonical form.
async function digestOf(value: unknown): Promise<string | null> {
  try {
    return await sha256Hex(jcs(value));
  } catch {
    return null;
  }
}

// An agreement as the copy seals it: the record's agreement body and the
// `x-deal-v1` block beside it, read only once its chain holds. The record's
// agent-input digest names the header; the header's first commitment names the
// payload.
interface Agreement {
  readonly capsuleId: string;
  readonly keyId: string;
  readonly body: Obj;
  readonly block: Obj;
}

// `absent`: something the check reads is not carried in this copy (the record, its header or its payload), so the page
// could not run the check and claims nothing. `bad`: it is carried and does not hold (a signature, a digest, a kind).
type Authenticated = Agreement | "absent" | "bad";

async function authenticated(
  context: VerifiedBundleContext,
  record: unknown,
  header: unknown,
  payload: unknown,
): Promise<Authenticated> {
  const rec = obj(record);
  const capsuleId = str(rec["capsule_id"]);
  const listed = obj(context.bundle)["records"];
  const bundled = (Array.isArray(listed) ? listed : []).find(
    (r: unknown) => obj(r)["capsule_id"] === capsuleId,
  );
  const strict = context.strict?.records.find((r) => r.capsuleId === capsuleId);
  if (
    capsuleId === null ||
    bundled === undefined ||
    strict === undefined ||
    header === undefined ||
    payload === undefined
  )
    return "absent";
  if (!isObj(header) || !isObj(payload)) return "bad";
  // The record the page verified is the one the book pair carries, and it is signed.
  if (
    !strict.identityOk ||
    strict.signature !== "authored" ||
    strict.keyId === null ||
    (await digestOf(bundled)) !== (await digestOf(rec))
  )
    return "bad";
  const attested = str(
    obj(obj(rec["model_attestation"])["compute_attestation"])[
      "agent_input_digest"
    ],
  );
  if (attested === null || (await digestOf(header)) !== attested) return "bad";
  const commitments = obj(header)["payload_commitments"];
  const commitment = Array.isArray(commitments) ? str(commitments[0]) : null;
  if (commitment === null || (await digestOf(payload)) !== commitment)
    return "bad";
  const body = obj(obj(payload)["body"]);
  if (body["kind"] !== "agreement") return "bad";
  return {
    capsuleId,
    keyId: strict.keyId,
    body,
    block: obj(obj(payload)["x-deal-v1"]),
  };
}

// The payload a header's first commitment names, from a bundle's `evidencebook/payloads` (base64url JSON): undefined when
// the bundle does not carry it, null when it carries bytes that do not hash to the commitment or are not JSON.
async function committedPayload(
  bundle: Obj,
  header: unknown,
): Promise<unknown> {
  const commitments = obj(header)["payload_commitments"];
  const commitment = Array.isArray(commitments) ? str(commitments[0]) : null;
  if (commitment === null || !HEX64.test(commitment)) return undefined;
  const encoded = str(
    obj(obj(obj(bundle)["extensions"])["evidencebook/payloads"])[commitment],
  );
  if (encoded === null) return undefined;
  let bytes: Uint8Array<ArrayBuffer>;
  try {
    const raw = atob(encoded.replace(/-/gu, "+").replace(/_/gu, "/"));
    bytes = Uint8Array.from(raw, (c) => c.charCodeAt(0));
  } catch {
    return null;
  }
  if ((await sha256Hex(bytes)) !== commitment) return null;
  try {
    return JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
  } catch {
    return null;
  }
}

/** Two authenticated agreements, as the holder's and the half's. */
export interface HalfAgreement {
  readonly capsuleId: string;
  readonly keyId: string;
  readonly body: Record<string, unknown>;
  readonly block: Record<string, unknown>;
}

/**
 * Whether two authenticated agreements are each other's: each is signed by the key the other names, both seal the same deal,
 * offer and terms (rows) digests, and the offerer's agreement saw exactly the acceptor's record (`seen`). `unknown` when the
 * copy does not say which side is which or the offerer's `seen` is not carried: nothing is established, nothing is claimed.
 * Pure, so each condition is tested on its own.
 */
export function agree(
  mine: HalfAgreement,
  theirs: HalfAgreement,
): "pass" | "fail" | "unknown" {
  const same = (a: unknown, b: unknown): boolean =>
    typeof a === "string" && a !== "" && a === b;
  const keys =
    same(mine.body["counterparty_key"], theirs.keyId) &&
    same(theirs.body["counterparty_key"], mine.keyId) &&
    same(mine.block["deal_id"], theirs.block["deal_id"]) &&
    same(
      obj(mine.body["offer"])["digest"],
      obj(theirs.body["offer"])["digest"],
    ) &&
    same(mine.body["rows_digest"], theirs.body["rows_digest"]);
  if (!keys) return "fail";
  const sides = [mine.body["side"], theirs.body["side"]];
  const [offerer, acceptor] =
    sides[0] === "offerer" && sides[1] === "acceptor"
      ? [mine, theirs]
      : sides[0] === "acceptor" && sides[1] === "offerer"
        ? [theirs, mine]
        : [null, null];
  if (offerer === null || acceptor === null)
    return sides.every((x) => x === "offerer" || x === "acceptor")
      ? "fail"
      : "unknown";
  const seen = offerer.block["seen"];
  if (typeof seen !== "string" || seen === "") return "unknown";
  return seen === acceptor.capsuleId ? "pass" : "fail";
}

/**
 * The page's finding on the other side's half, or null when the page cannot
 * run the check (no half in this copy, no strict result, no Ed25519 here), so
 * the stamp reads as capsulectl reported it. A half that is carried and fails
 * any condition is `fail`, never null.
 */
export async function checkCounterpartyHalf(
  shown: VerifiedBundleContext,
): Promise<CounterpartyHalfFinding | null> {
  const extensions = obj(obj(shown.bundle)["extensions"]);
  const carried = obj(extensions["x-deal-v1-counterparty-half"])["bundle"];
  if (carried === undefined || shown.strict === undefined) return null;
  let half: VerifiedBundleContext;
  try {
    half = await buildVerifiedBundleContext(carried);
  } catch {
    return "fail";
  }
  // No Ed25519 for the half: nothing was checked, so nothing is claimed.
  if (half.strict === undefined) return null;
  if (!bundleVerified(half.verification) || half.strict.verdict !== "VALID")
    return "fail";

  // The holder's own agreement, authenticated before any of its values is read.
  const pair = obj(obj(obj(extensions["x-deal-v1"])["book"])["agreement"]);
  const mine = await authenticated(
    shown,
    pair["record"],
    pair["header"],
    pair["payload"],
  );
  // The half's agreement: its one record, its header from the disclosure the
  // bundle carries and its payload from the bundle's own payloads.
  const records = half.strict.records;
  const theirRecord = Array.isArray(obj(carried)["records"])
    ? (obj(carried)["records"] as unknown[]).find(
        (r) => obj(r)["capsule_id"] === records[0]?.capsuleId,
      )
    : undefined;
  const disclosed = obj(obj(carried)["disclosures"])[
    records[0]?.capsuleId ?? ""
  ];
  const header = isObj(disclosed) ? disclosed["agent_input"] : undefined;
  const theirs =
    records.length === 1 && theirRecord !== undefined
      ? await authenticated(
          half,
          theirRecord,
          header,
          await committedPayload(obj(carried), header),
        )
      : "absent";
  // A half that is carried and wrong is a failure; one the copy does not carry in full cannot be checked, and says nothing.
  if (mine === "bad" || theirs === "bad") return "fail";
  if (mine === "absent" || theirs === "absent") return null;
  const found = agree(mine, theirs);
  return found === "unknown" ? null : found;
}
