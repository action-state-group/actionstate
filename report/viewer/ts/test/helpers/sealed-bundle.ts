// SPDX-License-Identifier: BSD-3-Clause
import {
  MmrTree,
  createCheckpointIdentity,
  inclusionProof,
  rangeProof,
  signCheckpoint,
} from "@action-state-group/cll";
// Imported directly (not via src/index.js) so this helper also loads under
// the jsdom test environment, where the emitter's node:fs shell read cannot.
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { computeCapsuleId } from "@action-state-group/agent-action-capsule";
import {
  createEd25519Identity,
  signCapsuleId,
} from "@action-state-group/agent-action-capsule";

/**
 * Seal a hand-written evidence bundle into one the bundle verifier accepts.
 *
 * Fixtures are easiest to read with alias identities ("root", "act") and no
 * digests, but the evidence-graph model only accepts a disclosed payload whose
 * JCS SHA-256 equals the digest its record committed to, and the view only
 * renders rows from a bundle that verifies. This helper keeps the readable
 * source and derives the honest form at test time:
 *
 * - every record gets the format-4 fields Class 1 requires (existing fields
 *   win; an agent-action-capsule reference gets digest_alg SHA-256), a
 *   committed digest for each member disclosed for it, and a real
 *   capsule_id;
 * - every string value anywhere in the bundle (references, chain, payload
 *   contents, completeness.missing, root) that equals an alias is rewritten
 *   to the sealed capsule_id, in dependency order; disclosures are re-keyed;
 * - the records are appended, in their given order (or by existing
 *   membership seq), to a fresh MMR, and a completeness certificate plus
 *   checkpoint are built over it.
 *
 * - a record whose `key_id` is one of TEST_KEYS gets a real local Producer
 *   Envelope (`signature`, hex COSE_Sign1 over its sealed capsule_id) from
 *   that key's deterministic test seed -- unless it already carries a
 *   `signature` over that id, or `options.unsigned` / `options.signWith` say
 *   otherwise.
 *
 * Countersignatures are never carried over: they sign the old bundle digest.
 */

type Obj = Record<string, unknown>;

export interface SealedBundle {
  readonly bundle: Obj;
  /** alias (the capsule_id written in the source) -> sealed capsule_id */
  readonly ids: Readonly<Record<string, string>>;
}

const DISCLOSURE_MEMBERS = ["agent_input", "agent_output"] as const;

const BODY_DEFAULTS: Obj = {
  spec_version: "draft-mih-scitt-agent-action-capsule-04",
  format_version: "4",
  canonicalization_id: "jcs",
  action_type: "fyi",
  operator: "sealed-fixture",
  developer: "sealed-fixture@v1",
  timestamp: "2026-09-14T00:00:00Z",
  assurance: {
    effect_mode: "not_applicable",
    attestation_mode: "self_attested",
    ledger_mode: "standalone",
  },
};

const isObj = (value: unknown): value is Obj =>
  value !== null && typeof value === "object" && !Array.isArray(value);

function rewrite(value: unknown, ids: ReadonlyMap<string, string>): unknown {
  if (typeof value === "string") return ids.get(value) ?? value;
  if (Array.isArray(value)) return value.map((item) => rewrite(item, ids));
  if (isObj(value))
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, rewrite(item, ids)]),
    );
  return value;
}

function mentions(value: unknown, out: Set<string>): void {
  if (typeof value === "string") out.add(value);
  else if (Array.isArray(value)) value.forEach((item) => mentions(item, out));
  else if (isObj(value))
    for (const item of Object.values(value)) mentions(item, out);
}

const hex = (bytes: Uint8Array): string =>
  Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");

/** Deterministic test signers: seed = 32 bytes of the name's char code. */
const SIGNERS = Object.fromEntries(
  (["a", "b", "c"] as const).map((name) => [
    name,
    createEd25519Identity(new Uint8Array(32).fill(name.charCodeAt(0))),
  ]),
) as Record<"a" | "b" | "c", ReturnType<typeof createEd25519Identity>>;

/** The test signers' key_ids (raw Ed25519 public key, 64 hex). */
export const TEST_KEYS = Object.freeze({
  a: hex(SIGNERS.a.publicKey),
  b: hex(SIGNERS.b.publicKey),
  c: hex(SIGNERS.c.publicKey),
});
const SIGNER_BY_KEY = new Map(
  (Object.keys(SIGNERS) as ("a" | "b" | "c")[]).map((name) => [
    TEST_KEYS[name],
    SIGNERS[name],
  ]),
);

export interface SealOptions {
  /**
   * Aliases of records to seal and supply in `records` but leave OUT of the
   * log: no MMR leaf, no membership entry, no inclusion proof. Models the
   * real corpus, where records sit outside any checkpoint (self-witnessed
   * ledgers whose later records were never checkpointed).
   */
  readonly uncheckpointed?: readonly string[];
  /** Aliases whose `key_id` is left as a stated key: no `signature` is attached. */
  readonly unsigned?: readonly string[];
  /** Alias -> test signer whose key signs the envelope, whatever `key_id` states. */
  readonly signWith?: Readonly<Record<string, "a" | "b" | "c">>;
  /**
   * Sign the checkpoint: a real cll COSE checkpoint (`checkpoint.cose`) over
   * the fixture log, from a deterministic test seed, with the JSON copy
   * carrying log_id, key_id and timestamp as the signed values.
   */
  readonly signCheckpoint?: boolean;
  /**
   * The log's leaf format. "cll-02", the default, is what every log made
   * before evidence-interop/3 has and what a certificate that names no `leaf`
   * means; for "mmr-profile-01" the certificate names it.
   */
  readonly leafFormat?: "cll-02" | "mmr-profile-01";
}

export async function sealEvidenceBundle(
  source: Obj,
  options: SealOptions = {},
): Promise<SealedBundle> {
  const sourceRecords = (source.records as Obj[]).filter(isObj);
  const uncheckpointed = new Set(options.uncheckpointed ?? []);
  const sourceDisclosures = isObj(source.disclosures) ? source.disclosures : {};
  const certificate = isObj(source.completeness_certificate)
    ? source.completeness_certificate
    : {};
  const memberships = isObj(certificate.memberships)
    ? certificate.memberships
    : {};
  const seqOf = (alias: string): number | undefined => {
    const member = memberships[alias];
    const coordinates = isObj(member) ? member.log_coordinates : undefined;
    return isObj(coordinates) && typeof coordinates.seq === "number"
      ? coordinates.seq
      : undefined;
  };
  const aliases = sourceRecords.map((record) => record.capsule_id as string);
  const ordered = aliases.every((alias) => seqOf(alias) !== undefined)
    ? [...aliases].sort((left, right) => seqOf(left)! - seqOf(right)!)
    : aliases;
  const byAlias = new Map(
    sourceRecords.map((record) => [record.capsule_id as string, record]),
  );

  const ids = new Map<string, string>();
  const sealed = new Map<string, Obj>();
  const disclosures: Obj = {};
  const pending = new Set(aliases);
  while (pending.size > 0) {
    let progressed = false;
    for (const alias of pending) {
      const record = byAlias.get(alias)!;
      const entry = isObj(sourceDisclosures[alias])
        ? sourceDisclosures[alias]
        : undefined;
      const dependencies = new Set<string>();
      mentions(record, dependencies);
      mentions(entry, dependencies);
      dependencies.delete(alias);
      if (
        [...dependencies].some(
          (dependency) => byAlias.has(dependency) && !ids.has(dependency),
        )
      )
        continue;
      const body: Obj = {
        ...BODY_DEFAULTS,
        action_id: alias,
        ...(rewrite(record, ids) as Obj),
      };
      delete body.capsule_id;
      if (Array.isArray(body.references))
        body.references = body.references.map((reference) =>
          isObj(reference) &&
          reference.type === "agent-action-capsule" &&
          reference.digest_alg === undefined
            ? { digest_alg: "SHA-256", ...reference }
            : reference,
        );
      const payloads =
        entry === undefined ? undefined : (rewrite(entry, ids) as Obj);
      if (payloads !== undefined) {
        const attestation = isObj(body.model_attestation)
          ? { ...body.model_attestation }
          : {};
        const compute = isObj(attestation.compute_attestation)
          ? { ...attestation.compute_attestation }
          : {};
        for (const member of DISCLOSURE_MEMBERS)
          if (Object.hasOwn(payloads, member))
            compute[`${member}_digest`] = await jsonDigest(payloads[member]);
        attestation.compute_attestation = compute;
        body.model_attestation = attestation;
      }
      let id = await computeCapsuleId(body as never);
      // A signature carried over from an earlier seal of an edited record
      // signs the old id, which refuses the page. It is dropped, and a test
      // key signs the new id below; a key no test holds cannot, so the record
      // then names no key at all.
      if (
        body.signature !== undefined &&
        /^[0-9a-f]{64}$/u.test(alias) &&
        id !== alias
      ) {
        delete body.signature;
        if (!SIGNER_BY_KEY.has(body.key_id as string)) {
          delete body.key_id;
          id = await computeCapsuleId(body as never);
        }
      }
      const signer =
        options.signWith?.[alias] !== undefined
          ? SIGNERS[options.signWith[alias]]
          : typeof body.key_id === "string"
            ? SIGNER_BY_KEY.get(body.key_id)
            : undefined;
      if (
        signer !== undefined &&
        body.signature === undefined &&
        !(options.unsigned ?? []).includes(alias)
      )
        body.signature = hex(signCapsuleId(id, signer));
      ids.set(alias, id);
      sealed.set(alias, { ...body, capsule_id: id });
      if (payloads !== undefined) disclosures[id] = payloads;
      pending.delete(alias);
      progressed = true;
    }
    if (!progressed)
      throw new Error(
        `cyclic capsule references among: ${[...pending].join(", ")}`,
      );
  }

  const records = ordered.map((alias) => sealed.get(alias)!);
  const logged = ordered
    .filter((alias) => !uncheckpointed.has(alias))
    .map((alias) => sealed.get(alias)!);
  const leafFormat = options.leafFormat ?? "cll-02";
  const tree = new MmrTree(undefined, { leafFormat });
  for (const record of logged)
    await tree.appendHexIdentity(record.capsule_id as string);
  const size = tree.size;
  const proofs = await Promise.all(
    logged.map((_, index) => inclusionProof(tree, BigInt(index), size)),
  );
  const range = await rangeProof(tree, 0n, BigInt(logged.length - 1), size);
  const logId =
    typeof certificate.log_id === "string"
      ? certificate.log_id
      : "sealed-fixture-log";
  const members: Obj = {};
  logged.forEach((record, index) => {
    const proof = proofs[index]!;
    members[record.capsule_id as string] = {
      log_coordinates: { log_id: logId, seq: index + 1, leaf_index: index },
      inclusion_proof: {
        ...proof,
        witness: [...proof.witness],
        peaks_left: [...proof.peaks_left],
        peaks_right: [...proof.peaks_right],
      },
    };
  });
  const root = hex(await tree.root());
  let checkpoint: Obj = { root, mmr_size: Number(size) };
  if (options.signCheckpoint === true) {
    const signed = await signCheckpoint({
      logId,
      mmrSize: size,
      peaks: tree.peakHashes(),
      previousSize: 0n,
      previousPeaks: [],
      timestamp: "2026-09-14T00:00:00Z",
      identity: createCheckpointIdentity(new Uint8Array(32).fill(0x6b)),
    });
    checkpoint = {
      log_id: signed.logId,
      root: signed.root,
      mmr_size: Number(signed.mmrSize),
      key_id: signed.keyId,
      timestamp: signed.timestamp,
      cose: Buffer.from(signed.cose).toString("base64url"),
    };
  }

  const {
    records: _records,
    disclosures: _disclosures,
    completeness_certificate: _certificate,
    checkpoint: _checkpoint,
    countersignatures: _countersignatures,
    ...rest
  } = source;
  return {
    ids: Object.fromEntries(ids),
    bundle: {
      bundle_version: "2",
      bundle_kind: "evidence-bundle/v2",
      completeness: {
        closure_depth: 2,
        records_mode: "complete",
        payloads_mode: "all",
        suppressed_fields: [],
        missing: [],
      },
      ...(rewrite(rest, ids) as Obj),
      records,
      disclosures,
      completeness_certificate: {
        log_id: logId,
        range_root: root,
        ...(leafFormat === "cll-02" ? {} : { leaf: leafFormat }),
        first_seq: 1,
        last_seq: logged.length,
        body_digests: logged.map((record) => record.capsule_id),
        range_proof: {
          from_seq: 1,
          to_seq: logged.length,
          size: Number(size),
          from_index: range.from_index,
          to_index: range.to_index,
          witness: [...range.witness],
        },
        memberships: members,
      },
      checkpoint,
    },
  };
}

/**
 * `sealEvidenceBundle` with the checkpoint signed: for a test that needs a bundle that verifies. Since agent-action-capsule
 * 0.21.0 a bundle with an unsigned checkpoint is no longer "verified" (it is drawn as incomplete), so the pages and builders
 * that rely on a verified bundle need this one; a test of the unsigned reading keeps `sealEvidenceBundle`.
 */
export async function sealSignedBundle(
  source: Obj,
  options: SealOptions = {},
): Promise<SealedBundle> {
  return sealEvidenceBundle(source, { signCheckpoint: true, ...options });
}
