// SPDX-License-Identifier: BSD-3-Clause
import ML_DSA_PACK from "./wording/ml-dsa.en.json" with { type: "json" };
import {
  committedDigest,
  disclosureOf,
  logCoordinates,
  verifiedPayload,
  type CountersignatureStamp,
  type ResultRoot,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { RECEIPT_PAGE_WORDS } from "./receipt-core-words.generated.js";
import { conversationTurns } from "./record-content.js";
import { DEFAULT_PACKS, type Words } from "./contract-report-wording.js";
import type { CountersignedCopyStamp } from "./countersigned-copy.js";

/**
 * The lowest level (Steven's Outcomes frame 8): one record's envelope, its
 * capsule JSON, and the ladder of what each proof proves and its status on
 * this page. Level 3 of a report: a reader reaches it from a card's "Proofs"
 * link or from "Records in this bundle", and every record in the bundle has
 * the same page. It sits at the record's entry in the core's records list,
 * so it is a toggle of its own and never inside a level-1 or level-2 toggle
 * (`nestingProblems`), and it holds no toggle.
 *
 * Everything here is read from the verified context: the record's own bytes,
 * AAC's strict result, the membership claim, the witness receipts, the
 * countersignature stamps and the sealed Result. A rung whose material the
 * bundle does not carry says so (`NOT_PRESENT`), and a rung this page does
 * not run says so (`NOT_CHECKED`); nothing is filled in. The words are the
 * wording pack's (`record.*`), in the holder's voice (second person) in their
 * own preview and in the third person once shared.
 */

/** A rung's status on this page: the verifier's words, kept as data. */
export type RungStatus =
  | "PASS"
  | "FAIL"
  | "NOT_PRESENT"
  | "NOT_CHECKED"
  | "INCONCLUSIVE";

/** Whose copy this is: the holder's own preview or one that was shared. */
export type RecordVoice = "own" | "shared";

export interface RecordPageInput {
  readonly context: VerifiedBundleContext;
  readonly capsuleId: string;
  readonly stamps: readonly CountersignatureStamp[];
  /**
   * The countersigned copy the page checked itself (#456): the same finding
   * the COUNTERSIGNED stamp reads. It covers the shown file's first `k`
   * records, and rung 11 reads it for those (#559).
   */
  readonly countersignedCopy?: CountersignedCopyStamp | undefined;
  readonly result?: ResultRoot | undefined;
  readonly voice: RecordVoice;
  /**
   * A shared receipt copy's record view: the record's own times are left
   * out (Sherlock2's u239: only the holder's own page shows a record's
   * time; capsule-viewer#482).
   */
  readonly timesWithheld?: boolean;
}

/**
 * The members that hold a record's own time: the capsule's `timestamp`, a
 * payload's `committed_at`, a leg's `observed_at` and an x-deal-v1 step's
 * `at`. Each is left out only when its value is a time, so a member of the
 * same name that holds anything else stays.
 */
const RECORD_TIME_MEMBERS: ReadonlySet<string> = new Set([
  "timestamp",
  "committed_at",
  "observed_at",
  "at",
]);
const TIME_VALUE = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/u;

/** `value` with every record time (RECORD_TIME_MEMBERS) left out, at any depth. */
export function withoutRecordTimes(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(withoutRecordTimes);
  if (value === null || typeof value !== "object") return value;
  const out: Record<string, unknown> = {};
  for (const [key, member] of Object.entries(value))
    if (
      !(
        RECORD_TIME_MEMBERS.has(key) &&
        typeof member === "string" &&
        TIME_VALUE.test(member)
      )
    )
      out[key] = withoutRecordTimes(member);
  return out;
}

const object = (value: unknown): Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};

const HEX = /^[0-9a-f]+$/u;
const ANY_HEX = /^[0-9a-fA-F]+$/u;

/** A digest or key shortened to its first and last four, as the canvas draws them. */
export function shortHex(value: string): string {
  return value.length > 12 && HEX.test(value)
    ? `${value.slice(0, 4)}…${value.slice(-4)}`
    : value;
}

// ---------------------------------------------------------------------------
// The envelope: COSE_Sign1, read just far enough to draw it
// ---------------------------------------------------------------------------

/** What an attached Producer Envelope says, read from its bytes. */
export interface EnvelopeView {
  readonly alg?: number;
  readonly contentType?: string;
  readonly kid?: string;
  readonly unprotectedEntries: number;
  readonly payloadHex?: string;
  readonly signatureBytes: number;
  readonly tagged: boolean;
}

type Cbor = bigint | Uint8Array | string | Cbor[] | Map<Cbor, Cbor> | null;

function readCbor(
  bytes: Uint8Array,
  at: { i: number },
  depth = 0,
): Cbor | undefined {
  if (depth > 6 || at.i >= bytes.length) return undefined;
  const head = bytes[at.i++]!;
  const major = head >> 5;
  const info = head & 31;
  let n: number;
  if (info < 24) n = info;
  else if (info < 28) {
    const size = 1 << (info - 24);
    if (size > 4 || at.i + size > bytes.length) return undefined;
    n = 0;
    for (let k = 0; k < size; k++) n = n * 256 + bytes[at.i++]!;
  } else if (major === 7 && info === 22) return null;
  else return undefined;
  switch (major) {
    case 0:
      return BigInt(n);
    case 1:
      return -1n - BigInt(n);
    case 2:
    case 3: {
      if (at.i + n > bytes.length) return undefined;
      const slice = bytes.slice(at.i, at.i + n);
      at.i += n;
      return major === 2 ? slice : new TextDecoder().decode(slice);
    }
    case 4: {
      const out: Cbor[] = [];
      for (let k = 0; k < n; k++) {
        const item = readCbor(bytes, at, depth + 1);
        if (item === undefined) return undefined;
        out.push(item);
      }
      return out;
    }
    case 5: {
      const out = new Map<Cbor, Cbor>();
      for (let k = 0; k < n; k++) {
        const key = readCbor(bytes, at, depth + 1);
        const value = readCbor(bytes, at, depth + 1);
        if (key === undefined || value === undefined) return undefined;
        out.set(key, value);
      }
      return out;
    }
    case 6:
      return readCbor(bytes, at, depth + 1);
    default:
      return undefined;
  }
}

const toHex = (bytes: Uint8Array): string =>
  [...bytes].map((b) => b.toString(16).padStart(2, "0")).join("");

/** The envelope's parts, or undefined when `hex` is not a COSE_Sign1 this page can read. */
export function readEnvelope(hex: string): EnvelopeView | undefined {
  if (hex.length % 2 !== 0 || !ANY_HEX.test(hex)) return undefined;
  const bytes = Uint8Array.from(
    hex.match(/../gu)!.map((pair) => parseInt(pair, 16)),
  );
  // COSE_Sign1 is CBOR tag 18 (0xd2) over a four-item array, and nothing else.
  const tagged = bytes[0] === 0xd2;
  if (!tagged) return undefined;
  const at = { i: 1 };
  const outer = readCbor(bytes, at);
  if (at.i !== bytes.length) return undefined;
  if (!Array.isArray(outer) || outer.length !== 4) return undefined;
  const [protectedBytes, unprotected, payload, signature] = outer;
  if (
    !(protectedBytes instanceof Uint8Array) ||
    !(unprotected instanceof Map) ||
    !(signature instanceof Uint8Array)
  )
    return undefined;
  const headers = readCbor(protectedBytes, { i: 0 });
  if (!(headers instanceof Map)) return undefined;
  const get = (label: bigint): Cbor | undefined => {
    for (const [k, v] of headers) if (k === label) return v;
    return undefined;
  };
  const alg = get(1n);
  const contentType = get(3n);
  const kid = get(4n);
  return {
    ...(typeof alg === "bigint" ? { alg: Number(alg) } : {}),
    ...(typeof contentType === "string" ? { contentType } : {}),
    ...(kid instanceof Uint8Array ? { kid: toHex(kid) } : {}),
    unprotectedEntries: unprotected.size,
    ...(payload instanceof Uint8Array ? { payloadHex: toHex(payload) } : {}),
    signatureBytes: signature.length,
    tagged,
  };
}

// ---------------------------------------------------------------------------
// The capsule JSON: each member in clear or by digest
// ---------------------------------------------------------------------------

/** How a member sits in the capsule: in the clear, or only its digest. */
export type FieldTag =
  | "clear"
  | "digest-only"
  | "bodies-by-digest"
  | "commitment";

export interface FieldRow {
  readonly label: string;
  readonly value: string;
  readonly tags: readonly FieldTag[];
  readonly note?: "recomputed";
}

/** The members the envelope carries, not part of the capsule JSON the id is over. */
const ENVELOPE_MEMBERS: ReadonlySet<string> = new Set(["signature", "key_id"]);

/** The canvas's rows, in its order; a row is drawn when the record carries any of its members. */
const FIELD_ROWS: readonly (readonly string[])[] = [
  ["spec_version"],
  ["format_version", "canonicalization_id"],
  ["capsule_id"],
  ["action_id", "action_type"],
  ["operator", "developer"],
  ["timestamp", "epoch_id"],
  ["model_attestation"],
  ["effect"],
  ["assurance"],
  ["disposition"],
  ["constraints"],
  ["chain"],
  ["references"],
  ["agent_input_digest", "agent_output_digest", "evidence_digest"],
  ["selective_disclosure"],
];

function show(value: unknown, depth = 0): string {
  if (typeof value === "string") return shortHex(value);
  if (typeof value === "number" || typeof value === "boolean")
    return String(value);
  if (value === null) return "null";
  if (Array.isArray(value)) {
    const items = value.map((v) => show(v, depth + 1));
    return depth > 0 ? `[${items.join(", ")}]` : items.join(" · ");
  }
  // Members in canonical order: the same text whichever way the bundle was
  // packaged (record-content.ts `canonicalText`).
  const entries = Object.entries(object(value)).sort(([a], [b]) =>
    a < b ? -1 : a > b ? 1 : 0,
  );
  if (depth > 1) return `{${entries.length} members}`;
  return entries.map(([k, v]) => `${k} ${show(v, depth + 1)}`).join(" · ");
}

const hasDigest = (value: unknown): boolean =>
  Object.entries(object(value)).some(
    ([k, v]) => k.endsWith("_digest") || hasDigest(v),
  );

function tagsOf(members: readonly string[], record: Record<string, unknown>) {
  const present = members.filter((m) => Object.hasOwn(record, m));
  if (present.every((m) => m.endsWith("_digest"))) {
    const tags: FieldTag[] = ["digest-only"];
    return tags;
  }
  if (present.some((m) => /disclos|commit/u.test(m))) {
    const tags: FieldTag[] = ["commitment"];
    return tags;
  }
  const tags: FieldTag[] = ["clear"];
  if (present.some((m) => hasDigest(record[m]))) tags.push("bodies-by-digest");
  return tags;
}

/** The capsule's members as rows: the canvas's, then any member it has no row for. */
export function fieldRows(record: Record<string, unknown>): FieldRow[] {
  const drawn = new Set<string>();
  const rows: FieldRow[] = [];
  const add = (members: readonly string[]): void => {
    const present = members.filter((m) => Object.hasOwn(record, m));
    if (present.length === 0) return;
    for (const m of present) drawn.add(m);
    rows.push({
      label: present.join(" · "),
      value: present.map((m) => show(record[m])).join(" · "),
      tags: tagsOf(present, record),
      ...(present[0] === "capsule_id" ? { note: "recomputed" as const } : {}),
    });
  };
  for (const members of FIELD_ROWS) add(members);
  for (const key of Object.keys(record))
    if (!drawn.has(key) && !ENVELOPE_MEMBERS.has(key)) add([key]);
  return rows;
}

// ---------------------------------------------------------------------------
// The ladder
// ---------------------------------------------------------------------------

export interface Rung {
  readonly n: number;
  readonly key: string;
  readonly status: RungStatus;
  /** The status's own words beside the token, or undefined. */
  readonly note?: string;
  /** The line under the rung's name. */
  readonly sub: string;
  /** True on the content rung where a committed member is not in this file. */
  readonly notCarried?: boolean;
}

/**
 * Why a committed member's content is not shown (actionstate#4105), drawn once
 * beside the content rung's count. It states what the file holds and no cause.
 */
export function notCarriedLine(): HTMLElement {
  const line = el(
    "p",
    "l3-note",
    RECEIPT_PAGE_WORDS["receipt_page.content.not_carried"]!,
  );
  line.dataset.notCarried = "";
  return line;
}

const REF_TYPE = "agent-action-capsule";

/**
 * The Countersign rung's reading of the stamps alone, before any countersigned
 * copy covers a record. The stamp text reads it too, so a stamp says "not
 * checked here" exactly when this is NOT_CHECKED (#1468).
 */
export function countersignRungStatus(
  stamps: readonly CountersignatureStamp[],
): RungStatus {
  const kinds = new Set(stamps.map((s) => s.kind));
  return stamps.length === 0 || (kinds.size === 1 && kinds.has("none"))
    ? "NOT_PRESENT"
    : kinds.has("invalid")
      ? "FAIL"
      : stamps.every(
            (s) =>
              s.kind === "resolved" &&
              s.statement.checks.length > 0 &&
              s.statement.checks.every((c) => c.result === "established"),
          )
        ? "PASS"
        : "NOT_CHECKED";
}

/** The ladder for one record, each rung from what the verified context holds. */
export function ladder(input: RecordPageInput, w: Words): Rung[] {
  const { context, capsuleId } = input;
  const raw = object(context.recordIndex.get(capsuleId));
  const strict = context.strict?.records.find((r) => r.capsuleId === capsuleId);
  const t = (key: string, vars?: Record<string, string | number>) =>
    w.t(key, vars);
  const rungs: Rung[] = [];
  const add = (
    n: number,
    key: string,
    status: RungStatus,
    note: string | undefined,
    sub: string,
    notCarried = false,
  ): void => {
    rungs.push({
      n,
      key,
      status,
      sub,
      ...(note === undefined ? {} : { note }),
      ...(notCarried ? { notCarried } : {}),
    });
  };

  // 1 Payload digest: the verifier accepted the record's identity.
  add(
    1,
    "payload",
    context.recordIndex.has(capsuleId) &&
      (strict === undefined || strict.identityOk)
      ? "PASS"
      : "FAIL",
    undefined,
    t("record.rung.1.sub"),
  );

  // 2 Content digests: each committed member that was supplied matches.
  const fields = ["agent_input", "agent_output"] as const;
  const committed = fields.filter(
    (f) =>
      context.recordIndex.has(capsuleId) &&
      committedDigest(context.recordIndex.get(capsuleId)!, f) !== undefined,
  );
  const states = committed.map(
    (f) => disclosureOf(context, capsuleId, f).state,
  );
  const matched = states.filter((s) => s === "disclosed").length;
  const mismatched = states.filter((s) => s === "disclosure_mismatch").length;
  add(
    2,
    "content",
    mismatched > 0 ? "FAIL" : matched > 0 ? "PASS" : "NOT_PRESENT",
    committed.length === 0
      ? t("record.rung.2.none")
      : t("record.rung.2.count", { n: matched, of: committed.length }),
    t("record.rung.2.sub"),
    states.includes("withheld"),
  );

  // 3 Producer envelope: AAC's per-record signature verdict.
  const envelope = raw.signature !== undefined;
  add(
    3,
    "envelope",
    strict === undefined
      ? envelope
        ? "NOT_CHECKED"
        : "NOT_PRESENT"
      : strict.signature === "authored"
        ? "PASS"
        : strict.signature === "invalid"
          ? "FAIL"
          : strict.signature === "unchecked"
            ? "NOT_CHECKED"
            : "NOT_PRESENT",
    strict === undefined && envelope
      ? mldsaName(raw.signature) === undefined
        ? t("record.rung.3.unchecked")
        : mlDsaWords("record.rung.3.unchecked.mldsa")
      : undefined,
    mldsaName(raw.signature) === undefined
      ? t("record.rung.3.sub")
      : mlDsaWords("record.rung.3.sub.mldsa", {
          algorithm: mldsaName(raw.signature)!,
        }),
  );

  // 4 Chain: the parent the record names is a record of this bundle.
  const chain = object(raw.chain);
  const parent =
    typeof chain.parent_capsule_id === "string"
      ? chain.parent_capsule_id
      : undefined;
  add(
    4,
    "chain",
    parent === undefined
      ? "NOT_PRESENT"
      : context.recordIndex.has(parent)
        ? "PASS"
        : "NOT_CHECKED",
    parent !== undefined && !context.recordIndex.has(parent)
      ? t("record.rung.4.parent-absent")
      : undefined,
    parent === undefined
      ? t("record.rung.4.sub.none")
      : t("record.rung.4.sub", { parent: shortHex(parent) }),
  );

  // 5 Inclusion: the record's log coordinates under the checkpoint.
  const at = logCoordinates(context.completeness.memberships, capsuleId);
  // AAC's strict claim, not the plain one: the plain reading passes a
  // membership under a checkpoint nobody authenticated.
  const membership = context.strict?.claims.find(
    (c) => c.name === "per_record_membership",
  );
  const named = membership?.findings.some((f) => f.endsWith(`:${capsuleId}`));
  let inclusion: RungStatus = "NOT_CHECKED";
  let inclusionNote: string | undefined;
  if (at === undefined) inclusion = "NOT_PRESENT";
  else if (context.strict === undefined || membership === undefined)
    inclusionNote = t("record.rung.5.unanchored");
  else if (!context.strict.checkpointAuthenticated)
    inclusionNote = t("record.rung.5.unanchored");
  else if (membership.status === "pass") inclusion = "PASS";
  else if (membership.status === "fail") {
    if (named) inclusion = "FAIL";
    else inclusionNote = t("record.rung.5.other");
  }
  add(
    5,
    "inclusion",
    inclusion,
    inclusionNote,
    at === undefined
      ? t("record.rung.5.sub.none")
      : t("record.rung.5.sub", { leaf: at.leafIndex, seq: at.seq }),
  );

  // 6 Checkpoint consistency: no retained head travels in a bundle.
  add(
    6,
    "consistency",
    "NOT_CHECKED",
    t("record.rung.6.gap"),
    t("record.rung.6.sub"),
  );

  // 7 Witness receipt: AAC's strict receipt results.
  const receipts = context.strict?.witnesses?.receipts ?? [];
  const passed = receipts.filter((r) => r.status === "pass").length;
  add(
    7,
    "witness",
    receipts.length === 0
      ? context.strict === undefined
        ? "NOT_CHECKED"
        : "NOT_PRESENT"
      : receipts.some((r) => r.status === "fail")
        ? "FAIL"
        : passed === receipts.length
          ? "PASS"
          : "NOT_CHECKED",
    context.strict === undefined
      ? t("record.rung.7.note-unread")
      : receipts.length === 0
        ? t("record.rung.7.none")
        : t("record.rung.7.count", { n: passed, of: receipts.length }),
    t("record.rung.7.sub"),
  );

  // 8 Controller binding: not read by this page yet (a producer gap).
  add(
    8,
    "controller",
    "NOT_CHECKED",
    t("record.rung.8.gap"),
    t("record.rung.8.sub"),
  );

  // 9 References: each cited record is one this bundle carries.
  const refs = (Array.isArray(raw.references) ? raw.references : []).filter(
    (r) => object(r).type === REF_TYPE && typeof object(r).digest === "string",
  );
  const here = refs.filter((r) =>
    context.recordIndex.has(object(r).digest as string),
  ).length;
  add(
    9,
    "references",
    refs.length === 0
      ? "NOT_PRESENT"
      : here === refs.length
        ? "PASS"
        : "NOT_CHECKED",
    refs.length === 0
      ? undefined
      : t("record.rung.9.count", { n: here, of: refs.length }),
    t("record.rung.9.sub"),
  );

  // 10 Judgment: the sealed Result names this record.
  const result = input.result;
  const citing =
    result === undefined
      ? 0
      : result.claims.filter((c) =>
          c.evidence.some((e) => e.digest === capsuleId),
        ).length;
  const isResult = result?.capsuleId === capsuleId;
  add(
    10,
    "judgment",
    isResult || citing > 0 ? "PASS" : "NOT_PRESENT",
    isResult
      ? t("record.rung.10.is-result")
      : citing > 0
        ? t("record.rung.10.count", { n: citing })
        : undefined,
    t("record.rung.10.sub"),
  );

  // 11 Countersign: the stamps the page classified, and the countersigned
  // copy it checked (#559). The COUNTERSIGNED stamp reads that copy, so the
  // rung reads it too: a record the copy covers (the shown file's first k)
  // is PASS unless the file's own countersignature failed, so the rung and
  // the stamp never answer "did a countersigner sign this?" differently.
  const own = countersignRungStatus(input.stamps);
  const copy = input.countersignedCopy;
  const position = (input.context.strict?.records ?? []).findIndex(
    (r) => r.capsuleId === capsuleId,
  );
  const covered = copy !== undefined && position >= 0 && position < copy.k;
  add(
    11,
    "countersign",
    covered && own !== "FAIL" ? "PASS" : own,
    undefined,
    t("record.rung.11.sub"),
  );
  return rungs;
}

// ---------------------------------------------------------------------------
// The page
// ---------------------------------------------------------------------------

/** Rung 11 stands for the whole file: it passed, and no countersigned copy covers only part of it. */
export function countersignedWhole(
  status: RungStatus,
  copy: CountersignedCopyStamp | undefined,
): boolean {
  return status === "PASS" && (copy === undefined || copy.k >= copy.n);
}

export function el(
  tag: string,
  className?: string,
  text?: string,
): HTMLElement {
  const node = document.createElement(tag);
  if (className !== undefined) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

const ALG_NAMES: ReadonlyMap<number, string> = new Map([
  [-8, "EdDSA, Ed25519"],
  [-49, "ML-DSA-65"],
  [-50, "ML-DSA-87"],
]);

/** A sentence of this page about ML-DSA records (wording/ml-dsa.en.json), with its {names} filled. */
function mlDsaWords(
  key: string,
  values: Readonly<Record<string, string | number>> = {},
): string {
  const text = (ML_DSA_PACK.entries as Readonly<Record<string, string>>)[key]!;
  return text.replace(/\{(\w+)\}/gu, (_all, name: string) =>
    String(values[name]),
  );
}

/**
 * The name of a record's ML-DSA algorithm, from its protected header, or
 * undefined: the words that name Ed25519 or a raw public key are not its
 * (actionstate#2566).
 */
export function mldsaName(signature: unknown): string | undefined {
  const alg =
    typeof signature === "string" ? readEnvelope(signature)?.alg : undefined;
  return alg === -49 || alg === -50 ? ALG_NAMES.get(alg) : undefined;
}

/** The envelope card: protected header, unprotected header, payload, signature. */
function envelopeCard(
  input: RecordPageInput,
  w: Words,
  explained: boolean,
): HTMLElement {
  // `explained`: the page says once what each part of an envelope is
  // (`anatomyNote`), so this record shows only its own values (#1281).
  const k = (key: string): string => (explained ? `${key}.short` : key);
  const { context, capsuleId } = input;
  const voice = input.voice;
  const raw = object(context.recordIndex.get(capsuleId));
  const card = el("section", "l3-card");
  card.dataset.l3 = "envelope";
  card.append(el("h4", "l3-k", w.t(k("record.envelope.title"))));
  const hex = typeof raw.signature === "string" ? raw.signature : undefined;
  const view = hex === undefined ? undefined : readEnvelope(hex);
  if (hex === undefined) {
    const none = el("p", "l3-note", w.t("record.envelope.none"));
    none.dataset.l3 = "no-envelope";
    card.append(none);
  } else if (view === undefined) {
    const bad = el("p", "l3-note", w.t("record.envelope.unreadable"));
    bad.dataset.l3 = "unreadable-envelope";
    card.append(bad);
  } else {
    const covered = (cls: string, tag: string): HTMLElement => {
      const chip = el("span", `l3-chip ${cls}`, tag);
      return chip;
    };
    const prot = el("div", "l3-box l3-prot");
    prot.dataset.l3 = "protected";
    const ph = el("p", "l3-h");
    ph.append(
      el("b", "", w.t("record.env.protected")),
      " ",
      covered("l3-green", w.t("record.env.covered")),
    );
    prot.append(ph);
    const dl = el("dl", "l3-kv");
    const row = (k: string, v: string): void => {
      dl.append(el("dt", "", k), el("dd", "", v));
    };
    if (view.alg !== undefined)
      row(
        w.t("record.env.alg"),
        `${view.alg} · ${ALG_NAMES.get(view.alg) ?? w.t("record.env.alg.other")}`,
      );
    if (view.contentType !== undefined)
      row(w.t("record.env.content-type"), view.contentType);
    if (view.kid !== undefined)
      row(
        w.t("record.env.kid"),
        mldsaName(hex) !== undefined && !explained
          ? mlDsaWords("record.env.kid.value.mldsa", {
              kid: shortHex(view.kid),
              bytes: view.kid.length / 2,
            })
          : w.t(k("record.env.kid.value"), {
              kid: shortHex(view.kid),
              bytes: view.kid.length / 2,
            }),
      );
    prot.append(dl);
    const un = el("div", "l3-box l3-unprot");
    un.dataset.l3 = "unprotected";
    const uh = el("p", "l3-h");
    uh.append(
      el("b", "", w.t("record.env.unprotected")),
      " ",
      covered("l3-grey", w.t("record.env.not-signed")),
    );
    un.append(
      uh,
      el(
        "p",
        "",
        view.unprotectedEntries === 0
          ? w.t(k("record.env.unprotected.empty"))
          : // An envelope with entries says the evidence caution in full
            // on its own card, where it matters (#1281).
            w.t("record.env.unprotected.entries", {
              n: view.unprotectedEntries,
            }),
      ),
    );
    const pay = el("div", "l3-box l3-payload");
    pay.dataset.l3 = "payload";
    const yh = el("p", "l3-h");
    yh.append(
      el("b", "", w.t("record.env.payload")),
      " ",
      covered("l3-green", w.t("record.env.covered")),
    );
    pay.append(
      yh,
      el(
        "p",
        "",
        view.payloadHex !== undefined && view.payloadHex === capsuleId
          ? w.t(k("record.env.payload.is-id"), {
              bytes: view.payloadHex.length / 2,
            })
          : w.t("record.env.payload.other"),
      ),
    );
    const sig = el("div", "l3-box l3-sig");
    sig.dataset.l3 = "signature";
    sig.append(
      el(
        "p",
        "",
        mldsaName(hex) !== undefined && !explained
          ? mlDsaWords("record.env.signature.mldsa", {
              bytes: view.signatureBytes,
              algorithm: mldsaName(hex)!,
            })
          : w.t(k("record.env.signature"), { bytes: view.signatureBytes }),
      ),
    );
    card.append(prot, un, pay, sig);
  }
  if (!explained)
    card.append(el("p", "l3-note", w.t(`record.envelope.foot.${voice}`)));
  return card;
}

function tagWord(tag: FieldTag, w: Words): string {
  return w.t(`record.tag.${tag}`);
}

/** The capsule JSON card: every member, in clear or by digest. */
function capsuleCard(
  input: RecordPageInput,
  w: Words,
  explained: boolean,
): HTMLElement {
  const stored = input.context.recordIndex.get(input.capsuleId);
  const raw = object(
    input.timesWithheld === true ? withoutRecordTimes(stored) : stored,
  );
  const card = el("section", "l3-card");
  card.dataset.l3 = "capsule";
  card.append(
    el(
      "h4",
      "l3-k",
      w.t(explained ? "record.capsule.title.short" : "record.capsule.title"),
    ),
  );
  const dl = el("dl", "l3-fields");
  for (const row of fieldRows(raw)) {
    const dt = el("dt", "", row.label);
    const dd = el("dd");
    dd.append(row.value);
    if (row.note === "recomputed")
      dd.append(" · ", w.t("record.capsule.recomputed"));
    for (const tag of row.tags) {
      const chip = el("span", `l3-chip l3-tag-${tag}`, tagWord(tag, w));
      chip.dataset.tag = tag;
      dd.append(" ", chip);
    }
    dl.append(dt, dd);
  }
  card.append(dl);
  return card;
}

/**
 * The producer's own description of a record's disclosed output (#1322): the
 * members its wording pack names (`record.payload.<member>.label`, optionally
 * `record.payload.<member>.format` as `text`, `amount` or `list`) as labelled lines,
 * each label marked as the producer's words, never as something this page
 * checked. A member the pack does not name is drawn raw and marked as not
 * described by the producer: the page never guesses a label. The full payload
 * stays one click away. Nothing is drawn unless the pack names a member, so a
 * record with no pack reads as it did.
 */
function decisionCard(
  input: RecordPageInput,
  w: Words,
  fold: boolean,
): HTMLElement | undefined {
  const sealed = verifiedPayload(
    input.context,
    input.capsuleId,
    "agent_output",
  );
  // A shared copy leaves a record's own times out of every view of it, and
  // its full payload then says it is not exactly what was sealed.
  const payload =
    input.timesWithheld === true ? withoutRecordTimes(sealed) : sealed;
  if (payload === null || typeof payload !== "object" || Array.isArray(payload))
    return undefined;
  const members = Object.entries(payload as Record<string, unknown>).sort(
    ([a], [b]) => (a < b ? -1 : a > b ? 1 : 0),
  );
  const label = (key: string): string | undefined =>
    Object.hasOwn(w.entries, `record.payload.${key}.label`)
      ? w.entries[`record.payload.${key}.label`]
      : undefined;
  if (!members.some(([key]) => label(key) !== undefined)) return undefined;
  const card = el("section", "l3-card");
  card.dataset.l3 = "decision";
  card.append(el("h4", "l3-k", w.t("record.decision.title")));
  card.append(el("p", "l3-sub", w.t("record.decision.producer")));
  const dl = el("dl", "l3-fields");
  for (const [key, value] of members) {
    const words = label(key);
    const dt = words === undefined ? el("dt", "", key) : el("dt");
    if (words !== undefined) {
      const mark = el("i", "", words);
      mark.dataset.source = "producer";
      dt.append(mark);
    }
    // A format is the producer's description of a member it labelled: a raw
    // member keeps its JSON boundaries.
    const dd = el(
      "dd",
      "",
      payloadValue(
        value,
        words === undefined
          ? undefined
          : w.entries[`record.payload.${key}.format`],
      ),
    );
    if (words === undefined) {
      const chip = el("span", "l3-chip l3-tag-raw", w.t("record.decision.raw"));
      chip.dataset.tag = "raw";
      dd.append(" ", chip);
    }
    dl.append(dt, dd);
  }
  card.append(dl);
  // The record body shows the payload in full unless it is drawn as a
  // conversation, which carries only some of its members.
  if (fold || conversationTurns(payload) !== undefined) {
    const trimmed =
      payload !== sealed && JSON.stringify(payload) !== JSON.stringify(sealed);
    const full = el("details", "l3-full");
    full.append(
      el(
        "summary",
        "",
        w.t(trimmed ? "record.decision.full.withheld" : "record.decision.full"),
      ),
    );
    full.append(el("pre", "", JSON.stringify(payload, sortedKeys, 2)));
    card.append(full);
  }
  return card;
}

/** A payload value as text. Decimal strings stay exactly as sealed: an amount is never rounded or parsed. */
function payloadValue(value: unknown, format: string | undefined): string {
  if (format === "list" && Array.isArray(value))
    return value.map((v) => payloadValue(v, undefined)).join(", ");
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean")
    return String(value);
  return JSON.stringify(value, sortedKeys);
}

/** JSON.stringify replacer: object members in canonical order. */
function sortedKeys(_key: string, value: unknown): unknown {
  if (value === null || typeof value !== "object" || Array.isArray(value))
    return value;
  return Object.fromEntries(
    Object.entries(value).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
  );
}

/** The ladder table. */
function ladderCard(input: RecordPageInput, w: Words): HTMLElement {
  // Rung 3 has its own words on an ML-DSA record (actionstate#2566).
  const raw = object(input.context.recordIndex.get(input.capsuleId));
  const suffix = mldsaName(raw.signature) === undefined ? "" : ".mldsa";
  const voice = input.voice;
  const card = el("section", "l3-card l3-ladder");
  card.dataset.l3 = "ladder";
  card.append(el("h3", "l3-title", w.t("record.ladder.title")));
  const table = el("table", "l3-table");
  const head = el("tr");
  for (const key of [
    "record.ladder.col.n",
    "record.ladder.col.proof",
    "record.ladder.col.proves",
    "record.ladder.col.status",
    "record.ladder.col.check",
  ])
    head.append(el("th", "", w.t(key)));
  const thead = el("thead");
  thead.append(head);
  table.append(thead);
  const body = el("tbody");
  for (const rung of ladder(input, w)) {
    const tr = el("tr");
    tr.dataset.rung = String(rung.n);
    tr.dataset.rungStatus = rung.status;
    tr.append(el("td", "l3-n", String(rung.n)));
    const name = el("td", "l3-proof");
    name.append(
      el("b", "", w.t(`record.rung.${rung.n}.title`)),
      el("div", "l3-sub", rung.sub),
    );
    // Rung 11's sentence only where the countersignature passed for the whole
    // file (capsule-viewer#1346): a partial copy covers some records only.
    const silent =
      rung.n === 11 &&
      !countersignedWhole(rung.status, input.countersignedCopy);
    tr.append(
      name,
      el(
        "td",
        "",
        silent
          ? ""
          : rung.n === 3 && suffix !== ""
            ? mlDsaWords(`record.rung.3.proves.${voice}${suffix}`)
            : w.t(`record.rung.${rung.n}.proves.${voice}`),
      ),
    );
    const status = el("td");
    const chip = el("span", `l3-status l3-s-${rung.status}`, rung.status);
    chip.dataset.status = rung.status;
    status.append(chip);
    if (rung.note !== undefined) status.append(" ", rung.note);
    if (rung.notCarried) status.append(notCarriedLine());
    tr.append(status, checkCell(w, rung.n, rung.n === 3 ? suffix : ""));
    body.append(tr);
  }
  table.append(body);
  card.append(table);
  return card;
}

/** Rung 3's words for records of one algorithm: `name` is an ML-DSA algorithm, or undefined for Ed25519. */
export function rung3Words(
  w: Words,
  voice: RecordVoice,
  name: string | undefined,
): {
  readonly sub: string;
  readonly proves: string;
  readonly check: { readonly command?: string; readonly note?: string };
  /** What the envelope's signature part is (`anatomyNote`). */
  readonly anatomy: string;
} {
  if (name === undefined)
    return {
      sub: w.t("record.rung.3.sub"),
      proves: w.t(`record.rung.3.proves.${voice}`),
      check: rungCheck(w, 3),
      anatomy: w.t("record.env.signature", { bytes: 64 }),
    };
  return {
    sub: mlDsaWords("record.rung.3.sub.mldsa", { algorithm: name }),
    proves: mlDsaWords(`record.rung.3.proves.${voice}.mldsa`),
    check: rungCheck(w, 3, ".mldsa"),
    anatomy: mlDsaWords("record.env.signature.mldsa", {
      bytes: name === "ML-DSA-87" ? 4627 : 3309,
      algorithm: name,
    }),
  };
}

/**
 * A rung's command, if the pack in use has one: the core names no host's
 * command (#532). The note says what the default command leaves to the
 * reader, so it never sits beside a host's own command.
 */
export function rungCheck(
  w: Words,
  n: number,
  suffix = "",
): { readonly command?: string; readonly note?: string } {
  const key = `record.rung.${n}.check`;
  const command = w.section3(key);
  if (command === undefined) return {};
  const note =
    command === DEFAULT_PACKS[w.grouping].entries[key]
      ? suffix === ""
        ? w.section3(`${key}.note`)
        : mlDsaWords(`${key}.note${suffix}`)
      : undefined;
  return { command, ...(note === undefined ? {} : { note }) };
}

function checkCell(w: Words, n: number, suffix: string): HTMLElement {
  const { command, note } = rungCheck(w, n, suffix);
  const cell = el("td", "l3-cmd");
  // A line break for each of the command's own (a `\` continuation must stay
  // one when copied): elements, so the page's styles and their hashes stay.
  (command ?? "").split("\n").forEach((line, i) => {
    if (i > 0) cell.append(el("br"));
    cell.append(line);
  });
  if (note !== undefined) cell.append(el("div", "l3-note", note));
  return cell;
}

/**
 * What each part of a record's envelope and capsule is, said once for a page
 * that lists many records (#1281); each record then shows only its own values
 * (`renderRecordPage`'s `explained`). The words are the ones a record page
 * says under its own cards, with the constants of the formats (a SHA-256 id is
 * 32 bytes, an Ed25519 signature 64).
 */
export function anatomyNote(w: Words, voice: RecordVoice): HTMLElement {
  const card = el("section", "l3-card l3-anatomy");
  card.dataset.l3 = "anatomy";
  card.append(el("h4", "l3-k", w.t("record.envelope.title")));
  for (const text of [
    w.t(`record.envelope.foot.${voice}`),
    w.t("record.env.unprotected.empty"),
    w.t("record.env.payload.is-id", { bytes: 32 }),
    w.t("record.env.signature", { bytes: 64 }),
    w.t("record.capsule.title"),
  ]) {
    const line = el("p", "l3-note", text);
    // The page-wide ladder words this line again where a record is ML-DSA.
    if (text === w.t("record.env.signature", { bytes: 64 }))
      line.dataset.l3 = "anatomy-signature";
    card.append(line);
  }
  return card;
}

/** The three-column footer: why the order, what a status means, what the SDK gives. */
export function footer(w: Words): HTMLElement {
  const foot = el("section", "l3-card l3-foot");
  foot.dataset.l3 = "foot";
  for (const key of ["order", "status", "sdk"]) {
    const col = el("p");
    col.append(
      el("b", "", w.t(`record.foot.${key}.k`)),
      ` ${w.t(`record.foot.${key}`)}`,
    );
    foot.append(col);
  }
  return foot;
}

/**
 * The record page for `input.capsuleId`, in the record's entry. On a receipt
 * page the ladder and its footer are drawn once for the whole page
 * (renderPageLadder), so `ladder` is false there.
 */
export function renderRecordPage(
  input: RecordPageInput,
  w: Words,
  options: {
    readonly ladder?: boolean;
    readonly explained?: boolean;
    /** False where the page around the record already shows its payload in full: the decision card then draws no fold of its own. */
    readonly fullPayload?: boolean;
  } = {},
): HTMLElement {
  const page = el("div", "cv-l3");
  page.dataset.level = "3";
  page.dataset.recordPage = input.capsuleId;
  page.dataset.voice = input.voice;
  const cols = el("div", "l3-cols");
  const explained = options.explained === true;
  cols.append(
    envelopeCard(input, w, explained),
    capsuleCard(input, w, explained),
  );
  page.append(cols);
  const decision = decisionCard(input, w, options.fullPayload !== false);
  if (decision !== undefined) page.append(decision);
  if (options.ladder !== false) page.append(ladderCard(input, w), footer(w));
  return page;
}

/** Stands for the receipt's one witness line in a rung's note; the line's own nodes are drawn in its place. */
export const WITNESS_LINE = "\u0000witness-line";

/** What the page's one ladder counts each rung over: every record it shows. */
export interface PageLadderInput {
  readonly context: VerifiedBundleContext;
  readonly capsuleIds: readonly string[];
  readonly stamps: readonly CountersignatureStamp[];
  readonly countersignedCopy?: CountersignedCopyStamp | undefined;
  readonly result?: ResultRoot | undefined;
  readonly voice: RecordVoice;
  /**
   * The one line a receipt page says about the witness (#693 step 5): what
   * capsulectl reported about the holder's own book's time stamp. Rung 7
   * carries it when the file holds no witness receipt, so the witness is
   * said once, here. `status` is PASS when the holder's own capsulectl checked
   * the stamp on the holder's own book, FAIL when it could not confirm it and
   * NOT_CHECKED when it reported none.
   */
  readonly witnessLine?:
    | {
        readonly node: HTMLElement;
        readonly status: RungStatus;
        /** capsulectl's answer, as the line says it. */
        readonly answer: "pass" | "fail" | "withheld";
      }
    | undefined;
}

/** The words the page's one ladder adds: its lede, a count and a list of records. */
export interface PageLadderWords {
  lede(n: number): string;
  count(k: number, n: number): string;
  records(ids: string): string;
  /** The line under rung 5's name, whose per-record line names one record's leaf and seq. */
  inclusionSub(): string;
}

export const STATUS_ORDER: readonly RungStatus[] = [
  "FAIL",
  "INCONCLUSIVE",
  "NOT_CHECKED",
  "NOT_PRESENT",
  "PASS",
];

/**
 * Rung 7 on a receipt page carries capsulectl's one time-stamp line (#693
 * step 5). A line that says capsulectl reported the stamp failed always
 * shows, whatever the file's own receipts say; any other only stands in for
 * a rung that found no receipt to check.
 */
export function withWitnessLine(
  rung: Rung,
  line: PageLadderInput["witnessLine"],
): Rung {
  if (rung.n !== 7 || line === undefined) return rung;
  // A stamp capsulectl reports failed always shows; one it reports verified or not found stands in for a rung
  // that found no receipt to check, and stays under a rung the file's own receipts already failed.
  const shows =
    line.status === "FAIL"
      ? rung.status !== "FAIL"
      : rung.status === "NOT_PRESENT" ||
        (rung.status === "NOT_CHECKED" && line.status === "PASS");
  return shows ? { ...rung, status: line.status, note: WITNESS_LINE } : rung;
}

/** The page's styles, drawn once beside the records list. */
export const RECORD_PAGE_CSS = `
/* One column that never grows past its container: an implicit auto column took the widest unbreakable content, and a record's page scrolled sideways at 393px (capsule-viewer#897). */
.cv-l3{display:grid;grid-template-columns:minmax(0,1fr);gap:12px;margin:8px 0}
/* The page's colours. In a host that declares a dark scheme (color-scheme: light dark) they take the kit-dark values, as a receipt does (#391); a page that declares none, and a browser without light-dark(), keep the light ones (capsule-viewer#899). */
.cv-l3{--l3-surface:#fff;--l3-line:#E3DED3;--l3-info-bg:#E4ECF7;--l3-info-line:#B9CBE4;--l3-sunken:#F4F1EA;--l3-caution-bg:#FBEFD9;--l3-caution-line:#E9CE9B;--l3-caution:#7A4A00;--l3-muted:#5B5547;--l3-ok-bg:#E8F1EA;--l3-ok:#1F5F34;--l3-bad-bg:#F8E3E0;--l3-bad:#9A1F12;--l3-neutral-bg:#ECE9E1;--l3-rule:#1F2A44}
@supports (color: light-dark(#000, #fff)){.cv-l3{--l3-surface:light-dark(#fff,#20272e);--l3-line:light-dark(#E3DED3,#3d4954);--l3-info-bg:light-dark(#E4ECF7,#2c353e);--l3-info-line:light-dark(#B9CBE4,#3d4954);--l3-sunken:light-dark(#F4F1EA,#2c353e);--l3-caution-bg:light-dark(#FBEFD9,#3a3122);--l3-caution-line:light-dark(#E9CE9B,#8a5e12);--l3-caution:light-dark(#7A4A00,#e8a33d);--l3-muted:light-dark(#5B5547,#c2cad1);--l3-ok-bg:light-dark(#E8F1EA,#243b2d);--l3-ok:light-dark(#1F5F34,#7fd8a2);--l3-bad-bg:light-dark(#F8E3E0,#46271f);--l3-bad:light-dark(#9A1F12,#ff9a92);--l3-neutral-bg:light-dark(#ECE9E1,#2c353e);--l3-rule:light-dark(#1F2A44,#dee3e7)}}
.cv-l3 .l3-banner{margin:0;padding:10px 14px;border-radius:8px;background:var(--l3-info-bg);border:1px solid var(--l3-info-line);font-size:13.5px}
.cv-l3 .l3-cols{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,22rem),1fr));gap:12px}
.cv-l3 .l3-card{border:1px solid var(--l3-line);border-radius:10px;padding:12px 14px;background:var(--l3-surface);min-width:0}
.cv-l3 .l3-k{margin:0 0 8px;font-size:11.5px;letter-spacing:.05em;text-transform:uppercase}
.cv-l3 .l3-title{margin:0 0 8px;font-size:20px}
.cv-l3 .l3-box{border:1px solid var(--l3-line);border-radius:8px;padding:8px 10px;margin:0 0 8px;font-size:13px}
.cv-l3 .l3-prot{background:var(--l3-info-bg);border-color:var(--l3-info-line)}
.cv-l3 .l3-unprot{background:var(--l3-sunken);border-style:dashed}
.cv-l3 .l3-payload{background:var(--l3-caution-bg);border-color:var(--l3-caution-line)}
.cv-l3 .l3-h{margin:0 0 4px}
.cv-l3 .l3-kv{display:grid;grid-template-columns:max-content 1fr;gap:2px 12px;margin:0;font-family:ui-monospace,Menlo,monospace;font-size:12px}
.cv-l3 .l3-kv dd,.cv-l3 .l3-fields dd{margin:0;overflow-wrap:anywhere}
.cv-l3 .l3-fields{display:grid;grid-template-columns:minmax(7rem,max-content) 1fr;gap:4px 12px;margin:0;font-size:12.5px}
.cv-l3 .l3-fields dt{font-family:ui-monospace,Menlo,monospace;font-size:11.5px;color:var(--l3-muted)}
.cv-l3 .l3-chip{display:inline-block;padding:0 6px;border-radius:5px;font-size:10.5px;background:var(--l3-ok-bg);color:var(--l3-ok)}
.cv-l3 .l3-grey,.cv-l3 .l3-tag-digest-only,.cv-l3 .l3-tag-commitment{background:var(--l3-caution-bg);color:var(--l3-caution)}
.cv-l3 .l3-note{margin:6px 0 0;font-size:12px;color:var(--l3-muted)}
.cv-l3 .l3-table{width:100%;border-collapse:collapse;font-size:13px}
.cv-l3 .l3-table th{text-align:left;font-size:11px;letter-spacing:.05em;text-transform:uppercase;padding:6px;border-bottom:2px solid var(--l3-rule)}
.cv-l3 .l3-table td{vertical-align:top;padding:8px 6px;border-bottom:1px solid var(--l3-line)}
.cv-l3 .l3-n{font-family:Georgia,serif;font-size:18px;white-space:nowrap;width:2.5em}
.cv-l3 .l3-table th:first-child{white-space:nowrap}
.cv-l3 .l3-proof{width:12.5rem}
.cv-l3 .l3-proof b,.cv-l3 .l3-proof .l3-sub{overflow-wrap:break-word;word-break:normal}
.cv-l3 .l3-sub{font-size:12px;color:var(--l3-muted);overflow-wrap:anywhere}
.cv-l3 .l3-cmd{font-family:ui-monospace,Menlo,monospace;font-size:12px;word-break:normal;overflow-wrap:break-word}
.cv-l3 .l3-status{display:inline-block;padding:0 6px;border-radius:5px;font-size:11px;font-family:ui-monospace,Menlo,monospace;background:var(--l3-neutral-bg)}
.cv-l3 .l3-s-PASS{background:var(--l3-ok-bg);color:var(--l3-ok)}
.cv-l3 .l3-s-FAIL{background:var(--l3-bad-bg);color:var(--l3-bad)}
.cv-l3 .l3-foot{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,16rem),1fr));gap:16px;font-size:12.5px}
.cv-l3 .l3-foot p{margin:0}
@media (max-width:40rem){.cv-l3 .l3-table,.cv-l3 .l3-table tbody,.cv-l3 .l3-table tr,.cv-l3 .l3-table td{display:block}.cv-l3 .l3-table thead{display:none}.cv-l3 .l3-table tr{border-bottom:1px solid var(--l3-line);padding:6px 0}.cv-l3 .l3-table td{border:0;padding:3px 6px}.cv-l3 .l3-n,.cv-l3 .l3-proof{width:auto}.cv-l3 .l3-fields{grid-template-columns:minmax(0,1fr)}.cv-l3 .l3-fields dt{overflow-wrap:anywhere}}
/* A receipt page's checked section, as a card (capsule-viewer#489). */
details.cv-checked--card{border:1px solid color-mix(in srgb,currentColor 18%,transparent);border-radius:10px;padding:12px 16px;margin:16px 0}
details.cv-checked--card>summary{cursor:pointer}
details.cv-checked--card[open]>summary{margin-bottom:8px}
`;
