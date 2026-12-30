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

import { checkpointNotChecked } from "./checkpoint-checked.js";
import {
  buildVerifiedBundleContext,
  bundleDrawable,
  bundleVerified,
  jcs,
  sha256Hex,
  type VerifiedBundleContext,
  type VerifiedBundleContextOptions,
} from "@action-state-group/agent-action-capsule";

/** `pass`: every condition held. `fail`: a half is carried and one condition did not hold. */
export type CounterpartyHalfFinding =
  | "pass"
  | "fail"
  | "checkpoint_not_checked";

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
  // An ML-DSA signature this page was not given the key for (or cannot check) is not checked, and is never a bad one
  // (#1428); everything else the page can check about the record is still checked, so a changed header or payload fails.
  const signatureNotChecked =
    strict.identityOk && strict.signature === "unchecked";
  if (
    !strict.identityOk ||
    (strict.signature !== "authored" && !signatureNotChecked) ||
    (strict.keyId === null && !signatureNotChecked) ||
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
  if (signatureNotChecked || strict.keyId === null) return "absent";
  return {
    capsuleId,
    keyId: strict.keyId,
    body,
    block: obj(obj(payload)["x-deal-v1"]),
  };
}

// The payload a header's first commitment names, from a bundle's `evidencebook/payloads` (base64url JSON): undefined when
// the bundle does not carry it, null when it carries bytes that do not hash to the commitment or are not JSON.
export async function committedPayload(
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

/**
 * How many of the contents a bundle's `evidencebook/payloads` carries do not hash to the name they are carried
 * under (actionstate#3799), of how many, and those names. Missing entries are not looked for here.
 */
export async function payloadsMismatched(bundle: unknown): Promise<{
  readonly bad: number;
  readonly of: number;
  readonly names: readonly string[];
}> {
  const entries = Object.entries(
    obj(obj(obj(bundle)["extensions"])["evidencebook/payloads"]),
  );
  const names: string[] = [];
  for (const [commitment, encoded] of entries) {
    // The same strings the receipt script's own decoder accepts, and no others.
    if (
      typeof encoded !== "string" ||
      !/^[A-Za-z0-9_\-+/]*={0,2}$/u.test(encoded)
    ) {
      names.push(commitment);
      continue;
    }
    let bytes: Uint8Array<ArrayBuffer>;
    try {
      const clean = encoded.replace(/=+$/u, "");
      const raw = atob(clean.replace(/-/gu, "+").replace(/_/gu, "/"));
      bytes = Uint8Array.from(raw, (c) => c.charCodeAt(0));
    } catch {
      names.push(commitment);
      continue;
    }
    if ((await sha256Hex(bytes)) !== commitment) names.push(commitment);
  }
  return { bad: names.length, of: entries.length, names };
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
  const lines = agreeLines(mine, theirs);
  if (!lines.keys || !lines.same) return "fail";
  return lines.relation;
}

/**
 * Each condition of `agree` on its own, so the half's page can draw each as a line of its own: `keys` (each agreement is
 * signed by the key the other names), `same` (the deal, offer and terms digests are the same) and `relation` (the
 * offerer's agreement saw exactly the acceptor's record; `unknown` when the sides or `seen` are not stated).
 */
export function agreeLines(
  mine: HalfAgreement,
  theirs: HalfAgreement,
): {
  readonly keys: boolean;
  readonly same: boolean;
  readonly relation: "pass" | "fail" | "unknown";
} {
  const same = (a: unknown, b: unknown): boolean =>
    typeof a === "string" && a !== "" && a === b;
  const keys =
    same(mine.body["counterparty_key"], theirs.keyId) &&
    same(theirs.body["counterparty_key"], mine.keyId);
  const sameTerms =
    same(mine.block["deal_id"], theirs.block["deal_id"]) &&
    same(
      obj(mine.body["offer"])["digest"],
      obj(theirs.body["offer"])["digest"],
    ) &&
    same(mine.body["rows_digest"], theirs.body["rows_digest"]);
  const sides = [mine.body["side"], theirs.body["side"]];
  const [offerer, acceptor] =
    sides[0] === "offerer" && sides[1] === "acceptor"
      ? [mine, theirs]
      : sides[0] === "acceptor" && sides[1] === "offerer"
        ? [theirs, mine]
        : [null, null];
  let relation: "pass" | "fail" | "unknown";
  if (offerer === null || acceptor === null)
    relation = sides.every((x) => x === "offerer" || x === "acceptor")
      ? "fail"
      : "unknown";
  else {
    const seen = offerer.block["seen"];
    relation =
      typeof seen !== "string" || seen === ""
        ? "unknown"
        : seen === acceptor.capsuleId
          ? "pass"
          : "fail";
  }
  return { keys, same: sameTerms, relation };
}

/** One condition of the half's check: `null` where the page could not run it (the copy does not carry what it reads). */
export type HalfLine = "pass" | "fail" | null;

/**
 * The half's check, line by line, the three things #703 runs (capsule-viewer#708): `signature` (the half is a bundle that
 * verifies and its agreement is signed, bound to its header and payload), `keys` (each agreement is signed by the key the
 * other names) and `same` (the same deal, offer and terms, and the offerer saw exactly the acceptor's record).
 */
export interface CounterpartyHalfLines {
  readonly signature: HalfLine;
  readonly keys: HalfLine;
  readonly same: HalfLine;
}

export interface CounterpartyHalfResult {
  /** The page's overall finding; null where the lines run do not settle it (the sides or `seen` are not stated). */
  readonly finding: CounterpartyHalfFinding | null;
  readonly lines: CounterpartyHalfLines;
}

/**
 * The half's signature line: its agreement is authenticated AND signed by the key the holder's own agreement names. `null`
 * where either agreement is not carried in full or the holder's names no counterparty key.
 */
export function signatureLine(
  mine: HalfAgreement | "absent" | "bad",
  theirs: HalfAgreement | "absent" | "bad",
): HalfLine {
  if (theirs === "bad") return "fail";
  if (theirs === "absent" || typeof mine !== "object") return null;
  const named = mine.body["counterparty_key"];
  if (typeof named !== "string" || named === "") return null;
  return named === theirs.keyId ? "pass" : "fail";
}

/**
 * The page's finding on the other side's half and each line of it, or null when the page cannot run the check (no half in
 * this copy, no strict result, no Ed25519 here), so the stamp reads as capsulectl reported it. A half that is carried and
 * fails any condition is `fail`, never null.
 */
export async function checkCounterpartyHalfLines(
  shown: VerifiedBundleContext,
  candidateKeys?: VerifiedBundleContextOptions["candidateKeys"],
): Promise<CounterpartyHalfResult | null> {
  const extensions = obj(obj(shown.bundle)["extensions"]);
  const carried = obj(extensions["x-deal-v1-counterparty-half"])["bundle"];
  if (carried === undefined || shown.strict === undefined) return null;
  let half: VerifiedBundleContext;
  try {
    half = await buildVerifiedBundleContext(
      carried,
      candidateKeys === undefined ? {} : { candidateKeys },
    );
  } catch {
    return {
      finding: "fail",
      lines: { signature: "fail", keys: null, same: null },
    };
  }
  // No Ed25519 for the half: nothing was checked, so nothing is claimed.
  if (half.strict === undefined) return null;
  // Nobody checked the half's checkpoint, and nothing else is wrong with the
  // half as a bundle (#1407). Its agreement is still compared below: a
  // mismatch is a failure whatever the checkpoint.
  // bundleDrawable, not bundleVerified: since agent-action-capsule 0.21.0 a bundle whose checkpoint was not verified is no
  // longer "verified", and what this reads is that nothing failed (the library's doc: verified, or only an unchecked checkpoint).
  const unchecked =
    bundleDrawable(half.verification) && checkpointNotChecked(half);
  // A record whose ML-DSA signature this page could not check leaves the half incomplete, never failed (#1428): its
  // agreement is then not read (authenticated says absent), so no line of it is claimed.
  const signatureNotChecked =
    bundleDrawable(half.verification) &&
    half.strict.records.some((r) => r.signature === "unchecked");
  if (
    !unchecked &&
    !signatureNotChecked &&
    (!bundleVerified(half.verification) || half.strict.verdict !== "VALID")
  )
    return {
      finding: "fail",
      lines: { signature: "fail", keys: null, same: null },
    };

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
  const signature = signatureLine(mine, theirs);
  // A half that is carried and wrong is a failure; one the copy does not carry in full cannot be checked, and says nothing.
  if (mine === "bad" || theirs === "bad")
    return {
      finding: "fail",
      lines: {
        signature,
        keys: mine === "bad" ? "fail" : null,
        same: mine === "bad" ? "fail" : null,
      },
    };
  // Where nothing below fails, an unchecked checkpoint is all there is to say, and no line is claimed.
  const notChecked: CounterpartyHalfResult = {
    finding: "checkpoint_not_checked",
    lines: { signature: null, keys: null, same: null },
  };
  if (mine === "absent" || theirs === "absent")
    return unchecked && signature !== "fail"
      ? notChecked
      : signature === null
        ? null
        : { finding: null, lines: { signature, keys: null, same: null } };
  const found = agreeLines(mine, theirs);
  const lines: CounterpartyHalfLines = {
    signature,
    keys: found.keys ? "pass" : "fail",
    same: !found.same
      ? "fail"
      : found.relation === "pass"
        ? "pass"
        : found.relation === "fail"
          ? "fail"
          : null,
  };
  const finding = agree(mine, theirs);
  if (unchecked && finding !== "fail" && signature !== "fail")
    return notChecked;
  return { finding: finding === "unknown" ? null : finding, lines };
}

/**
 * The page's check of the holder's own agreement, the one signature a copy without the other side's half still carries
 * (#4284): the same authentication the half's check gives it (`authenticated`). `null` where the copy does not carry the
 * agreement in full or the page could not check its signature.
 */
export async function checkOwnAgreement(
  shown: VerifiedBundleContext,
): Promise<"pass" | "fail" | null> {
  const extensions = obj(obj(shown.bundle)["extensions"]);
  const pair = obj(obj(obj(extensions["x-deal-v1"])["book"])["agreement"]);
  if (shown.strict === undefined) return null;
  const mine = await authenticated(
    shown,
    pair["record"],
    pair["header"],
    pair["payload"],
  );
  return mine === "absent" ? null : mine === "bad" ? "fail" : "pass";
}

/**
 * The page's finding on the other side's half, or null when the page cannot run the check (see
 * `checkCounterpartyHalfLines`, which also says each line of it).
 */
export async function checkCounterpartyHalf(
  shown: VerifiedBundleContext,
  candidateKeys?: VerifiedBundleContextOptions["candidateKeys"],
): Promise<CounterpartyHalfFinding | null> {
  return (
    (await checkCounterpartyHalfLines(shown, candidateKeys))?.finding ?? null
  );
}
