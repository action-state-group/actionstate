// SPDX-License-Identifier: Apache-2.0

/**
 * The page's check of a deal copy's standalone report (capsule-cli#294,
 * capsule-viewer#397): an x-deal-v0 copy whose report rides in
 * `x-deal-report/v0`, on no log, bound to the deal checkpoint the copy is
 * made at. It applies what `capsulectl deal verify --bundle` applies
 * (evidencebook `capsulectl/internal/deal/deal_verify_entry.go` and
 * `deal_verify_report.go` `standaloneReportEntry`, the x-deal-v0 path), so a
 * receipt page reads the report only when this check passed, as it reads it
 * only when capsulectl reported it passed:
 *
 *  1. the x-deal-v0 section is a pointer alone (`sealed_report`), with no
 *     x-deal-v1 section beside it, and `x-deal-report/v0` is exactly
 *     `{record, agent_input}`, its record the pointer's Capsule and a deal
 *     report (`action_id` `capsulectl-deal-report`);
 *  2. the record's producer signature verifies under its own `key_id`, and
 *     that key is the verified key of the deal's last step (the record at
 *     the highest log position whose evidence record header is a step's);
 *  3. its agent_input matches the digest the record's Capsule commits;
 *  4. its payload is a `deal_report` of the bundle's deal (its `deal_id` is
 *     the log id's suffix after `deal/`) under the x-deal-v0 profile, for a
 *     copy audience;
 *  5. its `deal_checkpoint` is the bundle's checkpoint (log id, MMR size,
 *     root) and holds nothing else;
 *  6. the bundle holds no report record;
 *  7. its lifecycle's `as_of` is the checkpoint's signed time, to the
 *     nanosecond.
 *
 * A copy with no `x-deal-report/v0` is checked too (actionstate#4165): it
 * fails where `deal verify` fails it (Go `DealReportEntry`), because its
 * section names a report the file does not carry, or names none where one
 * was sealed or the copy holds deal steps (`unnamedReportFailures`). An
 * x-deal-v0 report sealed in the log is checked only as far as that; its
 * disclosure is the bundle's own check.
 *
 * The x-deal-v1 report is not checked here yet: it passes only under the
 * profile's own rule (evidencebook `xdealv1.VerifyReportBundle`), which this
 * page does not run, so a v1 copy gets no answer and its receipt declines.
 */

import { readEnvelope } from "./record-page.js";
import {
  ed25519Available,
  verifyDisclosureEnvelope,
  verifyProducerEnvelope,
  type ParsedJson,
} from "@action-state-group/agent-action-capsule";

type Obj = Record<string, unknown>;

const DEAL_V0 = "x-deal-v0";
const DEAL_V1 = "x-deal-v1";
const STANDALONE = "x-deal-report/v0";
const POINTER = "sealed_report";
const REPORT_ACTION = "capsulectl-deal-report";
const STEP_TYPES = new Set(["deal_step", "step_completed", "step_failed"]);
const COPY_AUDIENCES = new Set(["counterparty", "adjudicator", "keep"]);
const SALE = "x-deal-sale/v0";
const HISTORY_AUDIENCE = "history";
const TASK_AUTHORITY = "task-authority/v0";
const SALE_ID = /^sale-[0-9a-f]{16}$/u;

const isObj = (value: unknown): value is Obj =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const obj = (value: unknown): Obj => (isObj(value) ? value : {});

/**
 * The status of a copy's x-deal-v0 report: `pass` or `fail` as
 * `capsulectl deal verify --bundle` would report it, or null when there is
 * nothing this page checks and nothing it fails (no `x-deal-report/v0` on a
 * copy verify does not refuse for that, an x-deal-v1 copy), or when a
 * signature cannot be checked here and nothing else fails.
 */
export async function dealStandaloneReport(
  bundle: unknown,
): Promise<"pass" | "fail" | null> {
  const failed = await dealStandaloneReportFailures(bundle);
  return failed === null ? null : failed.length === 0 ? "pass" : "fail";
}

/**
 * Which of the report's checks failed, so a page can name each (Sherlock2,
 * #412):
 *  - `report`: it is not this deal's report (conditions 1 and 4: the
 *    pointer, the record, the payload's type, profile, audience and deal);
 *  - `second`: the log holds a report record beside it, so the page can't
 *    tell which report counts (6);
 *  - `signer`: it is not signed by the key of the deal's last step (2);
 *  - `capsule`: its payload is not the one its Capsule commits (3);
 *  - `checkpoint`: it is not bound to this bundle's checkpoint and time (5, 7).
 * Without `x-deal-report/v0`:
 *  - `absent`: the section names a report the file does not carry;
 *  - `unnamed`: the section names none, and one was sealed or the copy holds
 *    deal steps;
 *  - `second`: the named report is disclosed and so is another.
 * With or without it, on a sale's copy:
 *  - `threads`: the threads carried are not the ones listed as present.
 * An empty list is a pass. Null when there is nothing this page checks, as
 * for dealStandaloneReport. When the record itself cannot be read
 * (condition 1), only `report` is given: the other checks have nothing to
 * read.
 */
export type StandaloneReportFailure =
  | "report"
  | "second"
  | "signer"
  | "capsule"
  | "checkpoint"
  | "absent"
  | "unnamed"
  | "threads";

export async function dealStandaloneReportFailures(
  bundle: unknown,
): Promise<StandaloneReportFailure[] | null> {
  const value = obj(bundle);
  const extensions = obj(value["extensions"]);
  // Go verifies a sale's records whatever else the file carries, so this runs
  // before the x-deal-v1 early return.
  const unmatched = await saleThreadsUnmatched(value, extensions);
  if (DEAL_V1 in extensions) return unmatched ? ["threads"] : null;
  const found = await (STANDALONE in extensions
    ? standaloneReportFailures(value, extensions)
    : unnamedReportFailures(value, extensions));
  return unmatched ? [...(found ?? []), "threads"] : found;
}

/**
 * Whether a sale's copy carries other threads than it lists as present: Go's
 * `carried_threads_are_not_the_present_ones` (saleBundleEntry,
 * deal/go/internal/deal/deal_verify_sale.go), reached only on a sale's records.
 * It is the one check of a sale's threads this page makes (actionstate#4259):
 * the listed openings and each carried bundle are not checked here.
 */
async function saleThreadsUnmatched(
  value: Obj,
  extensions: Obj,
): Promise<boolean> {
  if (!(SALE in extensions) || (await dealSaleClaimUnmet(value))) return false;
  const listed = obj(extensions[DEAL_V0])["sale_threads"];
  const present = new Set<unknown>();
  for (const raw of Array.isArray(listed) ? listed : []) {
    const entry = obj(raw);
    if (entry["member"] === "present") present.add(entry["thread_id"]);
  }
  const carried = Object.keys(obj(obj(extensions[SALE])["threads"]));
  return (
    carried.length !== present.size || carried.some((id) => !present.has(id))
  );
}

/**
 * A copy with no `x-deal-report/v0`, branch for branch as Go's
 * `DealReportEntry` reads one (deal/go/internal/deal/deal_verify_entry.go).
 */
async function unnamedReportFailures(
  value: Obj,
  extensions: Obj,
): Promise<StandaloneReportFailure[] | null> {
  const records = Array.isArray(value["records"]) ? value["records"] : [];
  const disclosures = obj(value["disclosures"]);
  // The log's report records, and those whose payload the file discloses.
  const reports = new Set<string>();
  for (const raw of records) {
    const record = obj(raw);
    const id = record["capsule_id"];
    if (
      typeof id === "string" &&
      id !== "" &&
      record["action_id"] === REPORT_ACTION
    )
      reports.add(id);
  }
  const disclosed = [...reports].filter((id) =>
    Object.hasOwn(obj(disclosures[id]), "agent_input"),
  );
  const section = extensions[DEAL_V0];
  const deal = isObj(section) ? section : undefined;
  const id = deal?.[POINTER];

  // A report sealed in the log. One that is disclosed and does not match its
  // record is carried, and the bundle's own disclosure check fails it.
  if (typeof id === "string") {
    if (!disclosed.includes(id)) return ["absent"];
    // No answer, never a pass: a pass says this page checked a standalone report.
    return disclosed.length === 1 ? null : ["second"];
  }
  // A history copy withholds every payload and carries no report text.
  if (
    deal !== undefined &&
    Object.keys(deal).length === 2 &&
    deal["audience"] === HISTORY_AUDIENCE &&
    (deal["deal_id"] ?? null) !== null &&
    disclosed.length === 0
  )
    return null;
  if (reports.size > 0) return ["unnamed"];
  if (deal === undefined) return null;
  // A sale's section names no report. The claim alone is not taken: Go also
  // fails `x-deal-sale/v0` on records that are no sale's (`not_a_sale_bundle`).
  if (SALE in extensions && !(await dealSaleClaimUnmet(value))) return null;
  for (const raw of records) {
    const type = (await recordHeader(value, obj(raw)))?.["record_type"];
    if (typeof type === "string" && STEP_TYPES.has(type)) return ["unnamed"];
  }
  return null;
}

/**
 * Whether the file claims a sale section its records do not support: Go's
 * `saleBundleEntry` asks first for a sale record and a sale's task authority,
 * each disclosed and matching its record (`not_a_sale_bundle`). Such a file
 * never passes.
 */
export async function dealSaleClaimUnmet(value: unknown): Promise<boolean> {
  const bundle = obj(value);
  if (!(SALE in obj(bundle["extensions"]))) return false;
  const records = Array.isArray(bundle["records"]) ? bundle["records"] : [];
  let sale = false;
  let authority = false;
  for (const raw of records) {
    const record = obj(raw);
    const id = record["capsule_id"];
    if (typeof id !== "string") continue;
    const input = obj(obj(bundle["disclosures"])[id])["agent_input"];
    if (!isObj(input) || !(await matches(record, input))) continue;
    if (input["type"] === TASK_AUTHORITY) {
      const chain = input["chain_id"];
      if (typeof chain === "string" && SALE_ID.test(chain)) authority = true;
    } else if (obj(input[DEAL_V0])["record_type"] === "sale") sale = true;
  }
  return !(sale && authority);
}

/** Whether a disclosed agent_input is the one the record's Capsule commits. */
async function matches(record: Obj, input: Obj): Promise<boolean> {
  const capsule: Record<string, ParsedJson> = {};
  for (const [k, v] of Object.entries(record))
    if (k !== "signature" && k !== "key_id") capsule[k] = v as ParsedJson;
  const checked = await verifyDisclosureEnvelope({
    capsule,
    disclosures: { agent_input: input as ParsedJson },
  });
  return checked.ok && checked.disclosuresMatched === 1;
}

async function standaloneReportFailures(
  value: Obj,
  extensions: Obj,
): Promise<StandaloneReportFailure[] | null> {
  const failed = new Set<StandaloneReportFailure>();
  // 1. A pointer-only section naming the record the extension carries.
  const section = extensions[DEAL_V0];
  if (!isObj(section) || Object.keys(section).length !== 1) return ["report"];
  const id = section[POINTER];
  const x = extensions[STANDALONE];
  if (typeof id !== "string" || !isObj(x) || Object.keys(x).length !== 2)
    return ["report"];
  const record = x["record"];
  const input = x["agent_input"];
  if (
    !isObj(record) ||
    !isObj(input) ||
    record["capsule_id"] !== id ||
    record["action_id"] !== REPORT_ACTION
  )
    return ["report"];

  // 2. Signed by the deal's last step's key. A signature this page cannot
  // check (ML-DSA with no key or no verifier here) is not a failed one: with
  // no other failure the report gets no answer (#1066).
  const reportKey = await verifiedProducerKey(record);
  const last = await lastStepRecord(value);
  const lastKey = last && (await verifiedProducerKey(last));
  const unchecked = reportKey === NOT_CHECKED || lastKey === NOT_CHECKED;
  // What is already known to be wrong fails whatever the other side is.
  if (
    reportKey === undefined ||
    lastKey === undefined ||
    (!unchecked && lastKey !== reportKey)
  )
    failed.add("signer");

  // 3. The disclosed payload is the one the Capsule commits.
  const capsule: Record<string, ParsedJson> = {};
  for (const [k, v] of Object.entries(record))
    if (k !== "signature" && k !== "key_id") capsule[k] = v as ParsedJson;
  const disclosed = await verifyDisclosureEnvelope({
    capsule,
    disclosures: { agent_input: input as ParsedJson },
  });
  if (!disclosed.ok || disclosed.disclosuresMatched !== 1)
    failed.add("capsule");

  // 4. This deal's report, under x-deal-v0, for a copy audience.
  const logId = obj(value["completeness_certificate"])["log_id"];
  const audience = input["audience"];
  if (
    typeof logId !== "string" ||
    !logId.startsWith("deal/") ||
    input["type"] !== "deal_report" ||
    input["profile"] !== DEAL_V0 ||
    typeof audience !== "string" ||
    !COPY_AUDIENCES.has(audience) ||
    input["deal_id"] !== logId.slice("deal/".length)
  )
    failed.add("report");

  // 5. Bound to this bundle's checkpoint and nothing else.
  const checkpoint = obj(value["checkpoint"]);
  const bound = input["deal_checkpoint"];
  const boundSize = isObj(bound) ? jsonUint(bound["mmr_size"]) : undefined;
  const size = jsonUint(checkpoint["mmr_size"]);
  if (
    !isObj(bound) ||
    Object.keys(bound).length !== 3 ||
    typeof logId !== "string" ||
    bound["log_id"] !== logId ||
    boundSize === undefined ||
    size === undefined ||
    boundSize !== size ||
    bound["root"] !== checkpoint["root"]
  )
    failed.add("checkpoint");

  // 6. No report record beside it.
  const records = Array.isArray(value["records"]) ? value["records"] : [];
  if (records.some((r) => obj(r)["action_id"] === REPORT_ACTION))
    failed.add("second");

  // 7. As of the checkpoint's signed time.
  const asOf = instant(obj(obj(input["report"])["lifecycle"])["as_of"]);
  const signed = instant(checkpoint["timestamp"]);
  if (asOf === undefined || signed === undefined || asOf !== signed)
    failed.add("checkpoint");

  if (unchecked && failed.size === 0) return null;
  // In the order the page runs them, for the lines it draws.
  return (
    ["report", "second", "signer", "capsule", "checkpoint"] as const
  ).filter((f) => failed.has(f));
}

const NOT_CHECKED = Symbol("not checked");

/** A record's producer key, hex, when its signature verifies under its own key_id. */
async function verifiedProducerKey(
  record: Obj,
): Promise<string | undefined | typeof NOT_CHECKED> {
  const id = record["capsule_id"];
  const signature = hexBytes(record["signature"]);
  const key = record["key_id"];
  if (typeof id !== "string" || id === "" || signature === undefined)
    return undefined;
  if (typeof key !== "string" || hexBytes(key) === undefined) return undefined;
  // What is not an envelope at all fails with no crypto to run.
  if (!ed25519Available())
    return readEnvelope(record["signature"] as string) === undefined
      ? undefined
      : NOT_CHECKED;
  const result = await verifyProducerEnvelope(id, signature);
  if (
    result.signatureNotChecked !== undefined ||
    result.findings[0]?.code === "envelope_key_unresolved"
  ) {
    // Two ids of one length name one key only when they are equal, so a
    // key_id that differs from the envelope's kid fails with no key needed.
    const named = hexBytes(key)!;
    const kid = result.kid;
    return kid !== undefined &&
      kid.length === named.length &&
      kid.some((b, i) => b !== named[i])
      ? undefined
      : NOT_CHECKED;
  }
  if (!result.ok || result.publicKey === undefined) return undefined;
  const verified = Array.from(result.publicKey, (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
  return verified === key.toLowerCase() ? key : undefined;
}

/**
 * The deal's last step: the record at the highest log position whose
 * evidence record header (see recordHeader) is a step's. As in Go
 * (`lastStepRecord`), a position must be a non-negative integer above 0: the
 * search starts at 0 and takes only a greater one.
 */
async function lastStepRecord(value: Obj): Promise<Obj | undefined> {
  const memberships = obj(
    obj(value["completeness_certificate"])["memberships"],
  );
  const records = Array.isArray(value["records"]) ? value["records"] : [];
  let last: Obj | undefined;
  let lastSeq = 0n;
  for (const raw of records) {
    const record = obj(raw);
    const type = (await recordHeader(value, record))?.["record_type"];
    if (typeof type !== "string" || !STEP_TYPES.has(type)) continue;
    const id = record["capsule_id"];
    if (typeof id !== "string") continue;
    const seq = jsonUint(obj(obj(memberships[id])["log_coordinates"])["seq"]);
    if (seq !== undefined && seq > lastSeq) {
      last = record;
      lastSeq = seq;
    }
  }
  return last;
}

/**
 * A record's evidence record header, as Go's `recordHeader` reads it: the
 * embedded `evidence_record_header` (an x-deal-v0 record's), taken as the
 * bundle states it; else the record's disclosed agent_input
 * (`disclosures[<capsule_id>].agent_input`, an x-deal-v1 book record's),
 * only when it matches the digest the record's Capsule commits. Undefined
 * when it has neither.
 */
async function recordHeader(value: Obj, record: Obj): Promise<Obj | undefined> {
  const embedded = record["evidence_record_header"];
  if (isObj(embedded)) return embedded;
  const id = record["capsule_id"];
  if (typeof id !== "string" || id === "") return undefined;
  const disclosed = obj(obj(value["disclosures"])[id])["agent_input"];
  if (!isObj(disclosed)) return undefined;
  const capsule: Record<string, ParsedJson> = {};
  for (const [k, v] of Object.entries(record))
    if (k !== "signature" && k !== "key_id") capsule[k] = v as ParsedJson;
  const checked = await verifyDisclosureEnvelope({
    capsule,
    disclosures: { agent_input: disclosed as ParsedJson },
  });
  return checked.ok && checked.disclosuresMatched === 1 ? disclosed : undefined;
}

/**
 * A JSON non-negative integer, as evidencebook's JSONUint reads one from a
 * bundle decoded with UseNumber: a number only, never a string, and never -0
 * (strconv.ParseUint refuses "-0"). One limit of the page's JSON.parse: a
 * number written `22.0` or `2.2e1` arrives here as 22, which Go refuses; the
 * page cannot see the spelling.
 */
export function jsonUint(value: unknown): bigint | undefined {
  return typeof value === "number" &&
    Number.isSafeInteger(value) &&
    value >= 0 &&
    !Object.is(value, -0)
    ? BigInt(value)
    : undefined;
}

function hexBytes(value: unknown): Uint8Array | undefined {
  if (
    typeof value !== "string" ||
    value.length % 2 !== 0 ||
    !/^[0-9a-fA-F]*$/u.test(value)
  )
    return undefined;
  const out = new Uint8Array(value.length / 2);
  for (let i = 0; i < out.length; i++)
    out[i] = parseInt(value.slice(2 * i, 2 * i + 2), 16);
  return out;
}

/**
 * An RFC 3339 time as one comparable instant, to the nanosecond, as Go's
 * time.Parse(time.RFC3339Nano) reads it and Equal compares it: the year read
 * as written (0000-9999), an upper-case T and Z, any number of fraction
 * digits of which nine are kept. Undefined when it is not one. Go's general
 * parser also takes a comma before the fraction and a one-digit hour, which
 * this refuses: capsulectl writes neither, and a refusal here only declines
 * a receipt Go would pass, never the other way.
 */
export function instant(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  const m =
    /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?(?:(Z)|([+-])(\d{2}):(\d{2}))$/u.exec(
      value,
    );
  if (m === null) return undefined;
  const [, y, mo, d, h, mi, s, frac, z, sign, oh, om] = m;
  const fields = [y, mo, d, h, mi, s].map(Number) as [
    number,
    number,
    number,
    number,
    number,
    number,
  ];
  const [year, month, day, hour, minute, second] = fields;
  if (
    month < 1 ||
    month > 12 ||
    day < 1 ||
    day > civil(year, month + 1, 0).getUTCDate() ||
    hour > 23 ||
    minute > 59 ||
    second > 59
  )
    return undefined;
  let offset = 0;
  if (z === undefined) {
    const offHour = Number(oh);
    const offMinute = Number(om);
    if (offHour > 23 || offMinute > 59) return undefined;
    offset = (sign === "-" ? -1 : 1) * (offHour * 60 + offMinute) * 60;
  }
  const at = civil(year, month, day);
  at.setUTCHours(hour, minute, second, 0);
  const seconds = BigInt(at.getTime() / 1000) - BigInt(offset);
  // Go reads any number of fraction digits and keeps nine.
  const nanos = (frac ?? "").slice(0, 9).padEnd(9, "0");
  return `${seconds}.${nanos}`;
}

/**
 * A UTC date with the year taken as written: Date.UTC reads a year 0-99 as
 * 1900-1999, setUTCFullYear does not.
 */
function civil(year: number, month: number, day: number): Date {
  const at = new Date(0);
  at.setUTCFullYear(year, month - 1, day);
  return at;
}
