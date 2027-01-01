// SPDX-License-Identifier: Apache-2.0
// The page's check of everything the x-deal-v1 book carries (`extensions["x-deal-v1"].book`, evidencebook
// `xdealv1.ReportBook`) against the records that seal it (actionstate#4117): each carried record's identity and
// signature, its header against the record's agent_input digest, its payload against the header's commitment, each
// keyed value against its key, and the offer against the digest the agreement cites. Digests and signatures only: the
// deal rules (`xdealv1.VerifyReportBundle`) are not run here, so a copy that passes this still reads "Checked in part".
// Not checked either: the stamp proofs of `received`, and the checkpoint signatures and inclusion proofs of `words`.

import {
  ComputationFailedError,
  computeCapsuleId,
  ed25519Available,
  jcs,
  sha256Hex,
  verifyRecordSignature,
  type VerifiedBundleContextOptions,
} from "@action-state-group/agent-action-capsule";

type Obj = Record<string, unknown>;
type Keys = NonNullable<VerifiedBundleContextOptions["candidateKeys"]>;

const isObj = (v: unknown): v is Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v);

/** Thrown where a carried part cannot be read or does not hold; its message names the part. */
class Broken extends Error {}

function object(value: unknown, what: string): Obj {
  if (!isObj(value)) throw new Broken(`${what} is not an object`);
  return value;
}

const digest = (value: unknown): Promise<string> => sha256Hex(jcs(value));

async function same(
  value: unknown,
  want: unknown,
  what: string,
): Promise<void> {
  if (typeof want !== "string" || (await digest(value)) !== want)
    throw new Broken(`${what} does not match what was sealed`);
}

const agentInput = (capsule: Obj): unknown => {
  const attestation = capsule["model_attestation"];
  const compute = isObj(attestation)
    ? attestation["compute_attestation"]
    : undefined;
  return isObj(compute) ? compute["agent_input_digest"] : undefined;
};

async function identity(capsule: Obj, what: string): Promise<void> {
  const id = capsule["capsule_id"];
  if (
    typeof id !== "string" ||
    (await computeCapsuleId(
      capsule as Parameters<typeof computeCapsuleId>[0],
    )) !== id
  )
    throw new Broken(`${what}: the record's id is not its content's`);
}

/** The ML-DSA key a pair carries beside its record (`public_key`, hex); undefined for any other. */
function pairKey(pair: Obj): Keys[number] | undefined {
  const hex = pair["public_key"];
  if (typeof hex !== "string" || !/^(?:[0-9a-f]{2})+$/u.test(hex))
    return undefined;
  const pub = Uint8Array.from(hex.match(/../gu)!, (b) => parseInt(b, 16));
  const alg = pub.length === 1952 ? -49 : pub.length === 2592 ? -50 : 0;
  return alg === 0 ? undefined : ({ kty: 7, alg, crv: 0, pub } as Keys[number]);
}

/**
 * A pair's record: its identity and producer signature. A signature this runtime cannot check (no key for an ML-DSA one,
 * no Ed25519 here) is not checked, never a bad one (#1428); the digests are checked all the same.
 */
async function record(pair: Obj, keys: Keys, what: string): Promise<Obj> {
  const capsule = object(pair["record"], `${what}'s record`);
  await identity(capsule, what);
  const own = pairKey(pair);
  if (pair["public_key"] !== undefined && own === undefined)
    throw new Broken(`${what}'s public key cannot be read`);
  const { verdict } = await verifyRecordSignature(
    capsule,
    own === undefined ? keys : [own, ...keys],
  );
  if (verdict === "unclaimed" || (verdict === "invalid" && ed25519Available()))
    throw new Broken(`${what}'s signature does not verify`);
  return capsule;
}

/** A book pair {record, header, payload}: the record it is sealed as, and its payload. */
async function bookPair(
  value: unknown,
  keys: Keys,
  what: string,
): Promise<{ readonly id: string; readonly payload: Obj }> {
  const pair = object(value, what);
  const capsule = await record(pair, keys, what);
  const header = object(pair["header"], `${what}'s header`);
  const payload = object(pair["payload"], `${what}'s payload`);
  await same(header, agentInput(capsule), `${what}'s header`);
  const commitments = header["payload_commitments"];
  if (!Array.isArray(commitments) || commitments.length !== 1)
    throw new Broken(`${what}'s header does not commit to one payload`);
  await same(payload, commitments[0], `${what}'s payload`);
  return { id: capsule["capsule_id"] as string, payload };
}

/** Book pairs keyed by record id. */
async function keyed(value: unknown, keys: Keys, what: string): Promise<void> {
  for (const [id, pair] of Object.entries(object(value, what)))
    if ((await bookPair(pair, keys, `${what} ${id}`)).id !== id)
      throw new Broken(`${what} ${id} holds another record`);
}

/** The offer, sent whole {record, agent_input}: the one the agreement cites. */
async function offer(
  value: unknown,
  cited: unknown,
  keys: Keys,
): Promise<void> {
  const pair = object(value, "the offer");
  const capsule = await record(pair, keys, "the offer");
  const input = object(pair["agent_input"], "the offer's details");
  await same(input, agentInput(capsule), "the offer's details");
  await same(input, cited, "the offer the agreement cites");
}

/** An opening {nonce, text} of a commitment; a text left out or null is read as empty, as Go reads it. */
async function opens(
  opening: unknown,
  commitment: unknown,
  what: string,
): Promise<void> {
  const o = object(opening, what);
  await same({ nonce: o["nonce"], text: o["text"] ?? "" }, commitment, what);
}

/** Whether a carried seller opens nothing, as Go reads it: each part left out or null, or a name whose nonce and text are. */
function statesNothing(carried: unknown): boolean {
  if (carried == null) return true;
  return Object.entries(object(carried, "the opening's seller")).every(
    ([part, value]) => {
      if (part === "domain") return value === null;
      if (part !== "name") return false;
      if (value === null) return true;
      return Object.entries(object(value, "the seller's name")).every(
        ([member, v]) =>
          (member === "nonce" || member === "text") && (v === null || v === ""),
      );
    },
  );
}

/** The seller's name and domain the intent commits to, and their openings: none where it names no seller. */
async function openedSeller(sealed: unknown, carried: unknown): Promise<void> {
  if (sealed === undefined) {
    if (!statesNothing(carried))
      throw new Broken(
        "a seller opening is carried, and the intent names no seller",
      );
    return;
  }
  const seller = object(sealed, "the intent's seller");
  const texts = object(carried, "the opening's seller");
  await opens(texts["name"], seller["name_commitment"], "the seller's name");
  const domain = seller["domain_commitment"];
  if ((domain === undefined || domain === "") !== (texts["domain"] == null))
    throw new Broken("the seller's domain opening does not fit the intent");
  if (texts["domain"] != null)
    await opens(texts["domain"], domain, "the seller's domain");
}

/** What the deal was opened with (actionstate#4320): any of the four openings, each of its own commitment. */
async function openedWith(sealed: unknown, carried: unknown): Promise<void> {
  if (carried == null) return;
  const values = object(sealed, "the intent's opened_with");
  for (const [part, opening] of Object.entries(
    object(carried, "the opening's opened_with"),
  )) {
    if (!["deal_type", "channel", "rail", "refundable"].includes(part))
      throw new Broken(
        `the opening's opened_with carries ${part}, which cannot be read`,
      );
    if (opening === null) continue;
    await opens(
      opening,
      object(values[part], `the intent's ${part}`)["commitment"],
      `the deal's ${part}`,
    );
  }
}

/** The holder's opening intent, the one the agreement cites, and what it commits to: the seller, what the deal was opened with. */
async function openingMember(value: unknown, cited: unknown): Promise<void> {
  const op = object(value, "the opening");
  const intent = object(op["intent"], "the opening's intent");
  await same(intent, cited, "the opening's intent");
  const body = object(intent["body"], "the intent's body");
  if (body["seller"] === undefined && body["opened_with"] === undefined)
    throw new Broken("the opening's intent commits to nothing it opens");
  await openedSeller(body["seller"], op["seller"]);
  await openedWith(body["opened_with"], op["opened_with"]);
}

/** The holder's own words: each line's record, header, Capsule and opening. */
async function words(value: unknown): Promise<void> {
  const lines = object(value, "the words")["lines"];
  if (!Array.isArray(lines)) throw new Broken("the words carry no lines");
  for (const raw of lines) {
    const line = object(raw, "a line of the words");
    const rec = object(line["record"], "a line's record");
    await same(rec, line["record_id"], "a line's record");
    const header = object(line["header"], "a line's header");
    const commitments = header["payload_commitments"];
    if (
      !Array.isArray(commitments) ||
      commitments.length !== 1 ||
      commitments[0] !== line["record_id"]
    )
      throw new Broken("a line's header does not commit to its record");
    const capsule = object(line["capsule"], "a line's Capsule");
    await same(header, agentInput(capsule), "a line's header");
    await identity(capsule, "a line");
    const openings = line["openings"];
    if (!Array.isArray(openings) || openings.length !== 1)
      throw new Broken("a line does not carry one opening");
    const member = object(openings[0], "a line's opening")["member"];
    if (member !== "verbatim_commitment" && member !== "said_commitment")
      throw new Broken("a line opens no words");
    await opens(
      openings[0],
      object(rec["body"], "a line's body")[member],
      "a line's words",
    );
  }
}

async function check(extension: unknown, keys: Keys): Promise<void> {
  const book = object(
    object(extension, "the x-deal-v1 section")["book"],
    "the book",
  );
  const agreement = await bookPair(book["agreement"], keys, "the agreement");
  const body = object(agreement.payload["body"], "the agreement's body");
  if (body["kind"] !== "agreement")
    throw new Broken("the book's agreement is not one");
  const cited = (name: string): unknown => {
    const ref = body[name];
    return isObj(ref) ? ref["digest"] : undefined;
  };
  if (book["relied_on"] === undefined)
    throw new Broken("the book carries no relied_on");
  // Null is left out, as Go reads these (`ReportBook`: pointers, a map and a slice). A null offer is not: Go keeps it
  // as raw bytes and refuses it.
  const omissible = new Set([
    "records",
    "received",
    "received_other",
    "opening",
    "words",
  ]);
  for (const [member, value] of Object.entries(book)) {
    if (value === null && omissible.has(member)) continue;
    switch (member) {
      case "agreement":
        break;
      case "relied_on":
      case "records":
        await keyed(value, keys, member);
        break;
      case "offer":
        await offer(value, cited("offer"), keys);
        break;
      case "received":
        await keyed(object(value, member)["records"], keys, member);
        break;
      case "received_other":
        if (!Array.isArray(value))
          throw new Broken("received_other is not a list");
        for (const other of value)
          await keyed(object(other, member)["records"], keys, member);
        break;
      case "opening":
        await openingMember(value, cited("intent"));
        break;
      case "words":
        await words(value);
        break;
      default:
        throw new Broken(`the book carries ${member}, which cannot be read`);
    }
  }
}

/**
 * The part of an x-deal-v1 copy's book that does not hold or cannot be read, or null where all of it holds (or the bundle
 * is no x-deal-v1 copy).
 */
export async function dealBookFailure(
  bundle: unknown,
  candidateKeys?: VerifiedBundleContextOptions["candidateKeys"],
): Promise<string | null> {
  const extensions = isObj(bundle) ? bundle["extensions"] : undefined;
  if (!isObj(extensions) || !("x-deal-v1" in extensions)) return null;
  try {
    await check(extensions["x-deal-v1"], candidateKeys ?? []);
  } catch (err) {
    // A computation the platform failed to run is neither a pass nor a failed check.
    if (err instanceof ComputationFailedError) throw err;
    return err instanceof Error ? err.message : "the book cannot be read";
  }
  return null;
}
