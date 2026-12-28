// SPDX-License-Identifier: BSD-3-Clause
// capsule-viewer#862: a page drawn over a case-set Result reads each cited
// case's nested bundle. evidencebook's `book result build` cites, for each
// claim, the case's `case_bundle` record and the `case_set` record, never the
// case book's own records (design 1210, section 2): the reports, the
// conversation and the judge pin are inside the `case_bundle`'s payload, an
// Evidence Bundle v2 held in the outer bundle's `evidencebook/payloads`
// extension under the digest the record's header commits to.
//
// This module resolves that payload with the same verifier the page uses and
// derives a Result root whose matched claims cite the nested report and the
// nested conversation first (what a report.sh Result already looks like), so
// every reader of the root (agent-action-capsule's report model, the EU card,
// the provenance tally, the core strip's mock mark, the proof rows) reads one
// resolution. Nothing here is taken on the producer's word:
//
// - the payload's bytes hash to the commitment the header states, its own
//   digest is the header's `bundle_digest`, it verifies, its signed
//   checkpoint is the {log_id, entries, root} the statement lists, and it is
//   rooted at the subject root of the statement's case;
// - a case sealed with `payloads: "none"` is never opened, whatever it
//   carries (the page says the text is withheld, case-text-withheld.ts), and
//   a claim that cites more than one case_bundle is left as it was;
// - a report counts for a claim only when its `case_id` is the claim's case,
//   its `clause_id` the claim's requirement and its contract the claim's, and
//   exactly one does; none, or two, leaves the claim as it was (a gap, never
//   a pick);
// - the conversation is cited only when its own case fields name the claim's
//   case, so another case's text is never reachable from a claim;
// - a nested record never replaces an outer one with the same id.
import { memberOptions } from "./candidate-keys.js";
import { modelText } from "./report-marks.js";
import {
  buildVerifiedBundleContext,
  bundleVerified,
  committedDigest,
  sha256Hex,
  unboundRecordIds,
  verifiedPayload,
  type CitedRecord,
  type ResultClaim,
  type ResultRoot,
  type VerifiedBundleContext,
  type VerifiedBundleContextOptions,
} from "@action-state-group/agent-action-capsule";

type Obj = Record<string, unknown>;

/** The nested record ids a derived claim cites beyond what the Result's producer signed. */
const derived = new WeakMap<ResultClaim, ResultClaim["evidence"]>();

/**
 * A nested record's id on the page: the case bundle's record id and the id
 * inside it. Its own namespace, so it never equals (never aliases, shadows or
 * overwrites) a record of the outer bundle, and a link can tell it at sight.
 */
const NESTED = "nested:";

function nestedId(bundleRecord: string, inner: string): string {
  return `${NESTED}${bundleRecord}/${inner}`;
}

/** The record id a reader can look up: the inner id of a nested record, any other id as it is. */
export function shownRecordId(id: string): string {
  return isNestedRecord(id) ? id.slice(id.indexOf("/") + 1) : id;
}

/**
 * A record id as the page says it: `modelText` for an ordinary id, the inner
 * id alone for a nested one. A nested id's model value is the lookup key,
 * not what the page says, marked `innerid`: the check recomputes it from the model value by dropping the key namespace.
 */
export function idText(
  w: Parameters<typeof modelText>[0],
  model: object,
  field: string,
  id: string,
): string {
  return isNestedRecord(id)
    ? modelText(w, model, field, shownRecordId(id), "innerid")
    : modelText(w, model, field, id);
}

/** Whether `id` names a record inside a case bundle, which the page's record list does not hold. */
export function isNestedRecord(id: string): boolean {
  return id.startsWith(NESTED);
}

/**
 * The citations of `claim` as the Result's producer signed them: the nested
 * report and conversation `withNestedCases` added are read by the report
 * model but are not records of the page's own list, so no link points at them.
 */
export function signedEvidence(claim: ResultClaim): ResultClaim["evidence"] {
  return derived.get(claim) ?? claim.evidence;
}

const BOOK_PAYLOADS = "evidencebook/payloads";

// A case is not carried when its case_bundle header states the payload
// commitment and the bundle does not hold the payload under it (the holder
// left the book out; the page keeps only the commitment, evidencebook#2180).
// Read from the bundle, never inferred from a failed check or a missing date.
const notCarriedClaims = new WeakSet<ResultClaim>();
const notCarriedRoots = new WeakSet<ResultRoot>();

/** Whether `claim` cites a case whose book this copy leaves out. */
export const caseNotCarried = (claim: ResultClaim | undefined): boolean =>
  claim !== undefined && notCarriedClaims.has(claim);

const ambiguousClaims = new WeakSet<ResultClaim>();
const contradictedClaims = new WeakSet<ResultClaim>();

/**
 * Whether the one report shown for the claim's case says another verdict, or
 * was reached the other way (judged or recomputed): the report stays, so the
 * page marks the mismatch, but the copy every reader of the page gets has no
 * reason, and for the other way no type or judge pin (actionstate#3264).
 */
export const reportContradicts = (claim: ResultClaim | undefined): boolean =>
  claim !== undefined && contradictedClaims.has(claim);

/** The record without the payload members a contradicting report may not lend. */
export function withoutLent(
  record: CitedRecord,
  report: Obj,
  claim: Pick<ResultClaim, "tier">,
): CitedRecord {
  // The other way round: judged or recomputed, the verdict aside.
  const type = str(report.epistemic_type);
  const otherWay =
    (type === "semantic_judgment" && claim.tier === "recomputed") ||
    (type === "recomputed_determination" && claim.tier === "judged");
  const strip = (input: unknown): unknown => {
    if (!isObject(input) || !isObject(input.payload)) return input;
    const payload = { ...input.payload };
    delete payload.rationale;
    if (otherWay) {
      delete payload.epistemic_type;
      delete payload.judge_pin_digest;
      delete payload.judge_pin;
    }
    return { ...input, payload };
  };
  return {
    ...record,
    agentInput: strip(record.agentInput),
    ...(record.carriedInput === undefined
      ? {}
      : { carriedInput: strip(record.carriedInput) }),
  } as CitedRecord;
}

export function contradicts(
  report: Obj,
  claim: Pick<ResultClaim, "verdict" | "tier">,
): boolean {
  const verdict = str(report.verdict);
  const type = str(report.epistemic_type);
  return (
    (verdict !== undefined && verdict !== claim.verdict) ||
    (type === "semantic_judgment" && claim.tier === "recomputed") ||
    (type === "recomputed_determination" && claim.tier === "judged")
  );
}

/**
 * Whether the claim's case holds several judgments of its rule and the page
 * cannot tell which one the verdict rests on (actionstate#3220).
 */
export const reasonAmbiguous = (claim: ResultClaim | undefined): boolean =>
  claim !== undefined && ambiguousClaims.has(claim);

/** Whether the page's Result cites at least one case this copy leaves out. */
export const resultHasNotCarried = (root: ResultRoot | undefined): boolean =>
  root !== undefined && notCarriedRoots.has(root);
const HEX64 = /^[0-9a-f]{64}$/u;
/** The `record_type` of a judge's report in a case bundle. */
const REPORT_TYPES: ReadonlySet<string> = new Set([
  "clause-report/v1",
  "evaluation-report/v1",
]);

function isObject(value: unknown): value is Obj {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function str(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

/** The bytes of a base64url string, or undefined when it is not one. */
function decodeBase64Url(text: string): Uint8Array | undefined {
  if (!/^[A-Za-z0-9_-]*={0,2}$/u.test(text)) return undefined;
  const standard = text.replace(/-/gu, "+").replace(/_/gu, "/");
  try {
    const binary = atob(standard + "=".repeat((4 - (standard.length % 4)) % 4));
    return Uint8Array.from(binary, (c) => c.charCodeAt(0));
  } catch {
    return undefined;
  }
}

/** The leaves of a Merkle mountain range of `size` nodes. */
function leafCount(size: number): number | undefined {
  if (!Number.isSafeInteger(size) || size < 0) return undefined;
  let leaves = 0;
  let rest = size;
  while (rest > 0) {
    let height = 0;
    while (2 ** (height + 2) - 1 <= rest) height += 1;
    leaves += 2 ** height;
    rest -= 2 ** (height + 1) - 1;
  }
  return leaves;
}

/** What one verified case bundle gives: its judge's reports, and the commitment to the person its case is about. */
interface NestedCase {
  readonly context: VerifiedBundleContext;
  /** Disclosed reports' inputs, by capsule id. */
  readonly reports: ReadonlyMap<string, Obj>;
  /**
   * The subject root's committed `counterparty_ref` (evidencebook#1209): the
   * commitment only, as a bundle carries it; the opening stays in the
   * holder's store and no bundle carries it.
   */
  readonly counterparty?: string;
}

/** Whether the report was reached by computation. `epistemic_type` alone says how a report was reached (a
 * recomputed one may still carry a pin for traceability). */
function isRecomputed(report: Obj, claim: { readonly tier: string }): boolean {
  const type = str(report.epistemic_type);
  return type === undefined
    ? claim.tier === "recomputed" && str(report.judge_pin_digest) === undefined
    : type === "recomputed_determination";
}

/** A judgment of the claim's rule, sealed in its case, other than the one the claim rests on (actionstate#3585). */
export interface OtherJudgment {
  readonly verdict: string;
  /** The judge's model, as its pin states it, else "" (the report names none). */
  readonly judge: string;
  /** The judgment's period, `day:YYYY-MM-DD` as sealed, else "". */
  readonly period: string;
}

export interface OtherJudgments {
  /**
   * The judge of the report the claim rests on, "" where that report names none; null where the Result does not
   * say which judgment it rests on, and `others` then holds every one of them: none is picked.
   */
  readonly judge: string | null;
  readonly others: readonly OtherJudgment[];
}

const judgeOf = (report: Obj): string =>
  isObject(report.judge_pin) ? (str(report.judge_pin.model_id) ?? "") : "";

/**
 * Every judgment among `forRule` besides the claim's own report `own`, by capsule id; without `own`, every
 * judgment. A recomputed report is not a judgment, so it is never one of them. The claim's own report and its
 * verdict stay what they are.
 */
export function otherJudgments(
  forRule: readonly (readonly [string, Obj])[],
  own: readonly [string, Obj] | undefined,
  claim: { readonly tier: string },
): OtherJudgments {
  return {
    judge: own === undefined ? null : judgeOf(own[1]),
    others: forRule
      .filter(([id, report]) => id !== own?.[0] && !isRecomputed(report, claim))
      .sort(([a], [b]) => (a < b ? -1 : 1))
      .map(([, report]) => ({
        verdict: str(report.verdict) ?? "",
        judge: judgeOf(report),
        period: str(report.period) ?? "",
      })),
  };
}

const othersByClaim = new WeakMap<ResultClaim, OtherJudgments>();

/** The other judgments sealed for the claim's rule in its case; undefined when there is none. */
export function otherJudgmentsOf(
  claim: ResultClaim,
): OtherJudgments | undefined {
  return othersByClaim.get(claim);
}

/**
 * The one report a claim rests on, when its case holds several for the rule
 * (the same book judged again; actionstate#3220). A lone report is read as it
 * is (the page says where its pin differs from the claim's), unless both its
 * pin and its verdict are another's, which is not this judgment. Of several, a
 * recomputed result rests on a recomputed report only; then those with the claim's
 * verdict: the first by capsule id when the claim states its pin, which is the
 * one the producer rolls up (judge/rollup_day.py `_group`), else only when
 * they all give the same reason. More than one returned means the page cannot
 * tell.
 */
export function claimsReport(
  matches: readonly (readonly [string, Obj])[],
  claim: { readonly verdict: string; readonly tier: string },
  pinDigest: string | undefined,
): readonly (readonly [string, Obj])[] {
  const another = (report: Obj): boolean =>
    pinDigest !== undefined &&
    str(report.judge_pin_digest) !== undefined &&
    report.judge_pin_digest !== pinDigest &&
    report.verdict !== claim.verdict;
  if (matches.length < 2)
    return matches.filter(([, report]) => !another(report));
  // A recomputed result rests on a recomputed report, and a judged one never does.
  const its = matches.filter(
    ([, report]) =>
      isRecomputed(report, claim) === (claim.tier === "recomputed"),
  );
  const own = its
    .filter(
      ([, report]) =>
        report.verdict === claim.verdict &&
        (pinDigest === undefined || report.judge_pin_digest === pinDigest),
    )
    .sort(([a], [b]) => (a < b ? -1 : 1));
  if (own.length === 0) return matches;
  if (pinDigest !== undefined) return own.slice(0, 1);
  return new Set(own.map(([, report]) => report.rationale)).size === 1
    ? own.slice(0, 1)
    : matches;
}

/** The judge pin digest each claim of the Result document states (`x-judge-pin`), by claim id. */
function statedPinDigests(document: unknown): ReadonlyMap<string, string> {
  const out = new Map<string, string>();
  if (!isObject(document) || !Array.isArray(document.claims)) return out;
  for (const claim of document.claims) {
    if (!isObject(claim) || !isObject(claim["x-judge-pin"])) continue;
    const id = str(claim.id);
    const digest = str(claim["x-judge-pin"].pin_digest);
    if (id !== undefined && digest !== undefined) out.set(id, digest);
  }
  return out;
}

/** Whether the record is a disclosed case_bundle, valid or not. */
function isCaseBundle(record: CitedRecord | undefined): boolean {
  return (
    record !== undefined &&
    record.agentInput.state === "disclosed" &&
    isObject(record.agentInput.payload) &&
    record.agentInput.payload.record_type === "case_bundle"
  );
}

/** The outer case_bundle header's statement and payload commitment, or undefined. */
function caseBundleHeader(
  record: CitedRecord | undefined,
): { statement: Obj; commitment: string } | undefined {
  if (record === undefined || record.agentInput.state !== "disclosed")
    return undefined;
  const header = record.agentInput.payload;
  if (!isObject(header) || header.record_type !== "case_bundle")
    return undefined;
  const statement = header.statement;
  if (!isObject(statement)) return undefined;
  const commitments = header.payload_commitments;
  // Exactly one commitment, as report/go caseset.go reads a case_bundle record.
  const commitment =
    Array.isArray(commitments) && commitments.length === 1
      ? commitments[0]
      : undefined;
  return typeof commitment === "string" && HEX64.test(commitment)
    ? { statement, commitment }
    : undefined;
}

/** Whether the outer bundle holds the payload a case_bundle header commits to. */
function holdsPayload(outer: Obj, commitment: string): boolean {
  const carried = outer[BOOK_PAYLOADS];
  return isObject(carried) && str(carried[commitment]) !== undefined;
}

/**
 * The case records the Result cites whose payload the file carries, each with its commitment and the case its header
 * names. Only a well-formed, disclosed case_bundle header counts (caseBundleHeader); each such payload is checked
 * against its commitment as its case is opened, so one that does not match drops that case and not the page
 * (actionstate#3799).
 */
export function carriedCaseRecords(
  bundle: unknown,
  result: ResultRoot | undefined,
): readonly { readonly commitment: string; readonly name: string }[] {
  const outer: Obj =
    isObject(bundle) && isObject(bundle.extensions) ? bundle.extensions : {};
  if (result === undefined) return [];
  const out: { commitment: string; name: string }[] = [];
  for (const record of new Set(result.records.values())) {
    const header = caseBundleHeader(record);
    if (header === undefined || !holdsPayload(outer, header.commitment))
      continue;
    out.push({
      commitment: header.commitment,
      name: str(header.statement.case) ?? "a case it does not name",
    });
  }
  return out;
}

/**
 * The payload names that records other than case records commit to, in their disclosed inputs or their record
 * headers.
 */
export function payloadNamesOutsideCases(bundle: unknown): ReadonlySet<string> {
  const out = new Set<string>();
  if (!isObject(bundle)) return out;
  // Each header is read by its own type: a record's inline header and its disclosed input can differ, and either
  // one naming a payload for something else is enough.
  const add = (header: unknown): void => {
    if (!isObject(header) || header.record_type === "case_bundle") return;
    const named = header.payload_commitments;
    if (Array.isArray(named))
      for (const name of named) if (typeof name === "string") out.add(name);
  };
  const disclosures = isObject(bundle.disclosures) ? bundle.disclosures : {};
  for (const entry of Object.values(disclosures))
    add(isObject(entry) ? entry.agent_input : undefined);
  for (const record of Array.isArray(bundle.records) ? bundle.records : [])
    if (isObject(record)) add(record.evidence_record_header);
  return out;
}

/** Open one case bundle: every check above, or undefined. */
async function openCase(
  outer: Obj,
  header: { statement: Obj; commitment: string },
  keys: VerifiedBundleContextOptions,
): Promise<NestedCase | undefined> {
  const { statement, commitment } = header;
  const carried = outer[BOOK_PAYLOADS];
  const text = isObject(carried) ? str(carried[commitment]) : undefined;
  if (text === undefined) return undefined;
  const bytes = decodeBase64Url(text);
  if (bytes === undefined) return undefined;
  if ((await sha256Hex(bytes)) !== commitment) return undefined;
  let nested: unknown;
  try {
    nested = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    return undefined;
  }
  if (!isObject(nested)) return undefined;
  // Under the page's keys, so a bad ML-DSA signature keeps the case closed (#3110).
  const context = await buildVerifiedBundleContext(nested, keys);
  if (!bundleVerified(context.verification)) return undefined;
  // Both digests must be there to be equal: a bundle whose digest cannot be
  // computed, or a statement that names none, is refused.
  const bundleDigest = context.verification.bundleDigest;
  if (
    typeof bundleDigest !== "string" ||
    typeof statement.bundle_digest !== "string" ||
    bundleDigest !== statement.bundle_digest
  )
    return undefined;
  // The statement's {log_id, entries, root} is the nested bundle's signed
  // checkpoint, read from its authenticated fields, not from the JSON copy.
  const signed = context.strict?.signedCheckpoint;
  if (context.strict?.checkpointAuthenticated !== true || signed === undefined)
    return undefined;
  if (
    signed.log_id !== statement.log_id ||
    signed.root !== statement.root ||
    leafCount(signed.mmr_size) !== statement.entries
  )
    return undefined;
  // Rooted at the subject root of the statement's case.
  const root =
    context.root === undefined || unboundAt(context, context.root)
      ? undefined
      : verifiedPayload(context, context.root, "agent_input");
  if (
    !isObject(root) ||
    root.record_type !== "subject_root" ||
    !isObject(root.statement) ||
    root.statement.subject_id !== statement.case
  )
    return undefined;
  // Only a record the log binds counts: the verifier lets an unbound one pass.
  const unbound = new Set(unboundRecordIds(context.verification));
  const reports = new Map<string, Obj>();
  for (const record of context.records) {
    if (unbound.has(record.capsule_id)) continue;
    const input = verifiedPayload(context, record.capsule_id, "agent_input");
    if (
      isObject(input) &&
      typeof input.record_type === "string" &&
      REPORT_TYPES.has(input.record_type) &&
      typeof input.case_id === "string" &&
      typeof input.clause_id === "string"
    )
      reports.set(record.capsule_id, input);
  }
  const commitments = root.field_commitments;
  const counterparty = isObject(commitments)
    ? str(commitments.counterparty_ref)
    : undefined;
  return {
    context,
    reports,
    ...(counterparty !== undefined && HEX64.test(counterparty)
      ? { counterparty }
      : {}),
  };
}

/**
 * Records a case's committed contact as one more verified root states it.
 * Two roots of one case that name different contacts leave the case with
 * none, whatever order the claims cite them in: claim order never picks the
 * person (capsule-viewer#801).
 */
export function noteContact(
  found: Map<string, string>,
  conflicted: Set<string>,
  caseId: string,
  contact: string,
): void {
  if (conflicted.has(caseId)) return;
  const prior = found.get(caseId);
  if (prior !== undefined && prior !== contact) {
    found.delete(caseId);
    conflicted.add(caseId);
  } else found.set(caseId, contact);
}

/**
 * The committed contacts a Result's case roots give: undefined when no root
 * commits one, else the cases whose roots agree (possibly none). A case
 * whose roots disagree is in neither, so it reads "No contact recorded" and
 * never falls back to the subject history's grouping (one view never mixes
 * two sources, docs/design/report-views.md, Contacts).
 */
export function committedContacts(
  found: ReadonlyMap<string, string>,
  conflicted: ReadonlySet<string>,
): ReadonlyMap<string, string> | undefined {
  return found.size > 0 || conflicted.size > 0 ? found : undefined;
}

/** Each case's committed contact (`counterparty_ref`), by case id, for a Result root `withNestedCases` read. */
const contacts = new WeakMap<ResultRoot, ReadonlyMap<string, string>>();

/**
 * The committed contact of each case whose case bundle verified and is
 * rooted at that case's subject root (capsule-viewer#801, Contacts):
 * undefined for a root `withNestedCases` did not read or with none.
 */
export function caseContactsOf(
  root: ResultRoot,
): ReadonlyMap<string, string> | undefined {
  return contacts.get(root);
}

/** Whether the log does not bind the nested record (the verifier lets one pass). */
function unboundAt(context: VerifiedBundleContext, id: string): boolean {
  return unboundRecordIds(context.verification).includes(id);
}

/** The claim's case: the part of its id before `::`. */
function caseOf(claim: ResultClaim): string {
  const at = claim.id.indexOf("::");
  return at < 0 ? claim.id : claim.id.slice(0, at);
}

/** The case ids a conversation's own `case` fields state (the model-less one last). */
function caseIdsOf(input: unknown): string[] {
  const c = isObject(input) && isObject(input.case) ? input.case : undefined;
  if (c === undefined) return [];
  const part = (v: unknown): string | undefined =>
    typeof v === "string" || typeof v === "number" ? String(v) : undefined;
  const [benchmark, domain, task, trial] = [
    c.benchmark,
    c.domain,
    c.task_id,
    c.trial,
  ].map(part);
  if ([benchmark, domain, task, trial].includes(undefined)) return [];
  const ids = [`${benchmark}:${domain}:task-${task}:trial-${trial}`];
  const model = str(c.agent_model);
  if (model !== undefined && model.length > 0)
    ids.unshift(`${benchmark}:${domain}:${model}:task-${task}:trial-${trial}`);
  return ids;
}

/** The record as the report model reads it: `carries` makes its input the case's own (a conversation). */
function cited(
  context: VerifiedBundleContext,
  capsuleId: string,
  carries: boolean,
  pageId: string,
): CitedRecord | undefined {
  const record = context.recordIndex.get(capsuleId);
  const resolved = context.resolvedDisclosures.get(capsuleId);
  if (record === undefined || resolved === undefined) return undefined;
  const agentInput = resolved.agent_input;
  const inputDigest = committedDigest(record, "agent_input");
  const actionId = str((record as unknown as Obj).action_id);
  return {
    capsuleId: pageId,
    agentInput,
    agentOutput: resolved.agent_output,
    cites: [],
    ...(inputDigest === undefined ? {} : { agentInputDigest: inputDigest }),
    ...(carries && inputDigest !== undefined
      ? {
          carriedInput: agentInput,
          carriedCapsuleId: capsuleId,
          carriedInputDigest: inputDigest,
          ...(actionId === undefined ? {} : { carriedActionId: actionId }),
        }
      : {}),
  };
}

/**
 * `root` with each claim whose case bundle yields exactly one matching report
 * citing that report first and the case's conversation next, and the nested
 * records added to `records`. `root` itself when nothing matches, so a page
 * with no case bundle, a withheld one or a refused one is drawn as before.
 */
export async function withNestedCases(
  root: ResultRoot,
  bundle: unknown,
  drawn: VerifiedBundleContextOptions = memberOptions(bundle),
  document?: unknown,
): Promise<ResultRoot> {
  const pins = statedPinDigests(document);
  // A bundle with no extensions holds no payload at all.
  const outer: Obj =
    isObject(bundle) && isObject(bundle.extensions) ? bundle.extensions : {};
  const opened = new Map<string, NestedCase | undefined>();
  const found = new Map<string, string>();
  const conflicted = new Set<string>();
  const records = new Map(root.records);
  let changed = false;
  let anyNotCarried = false;
  const claims: ResultClaim[] = [];
  const strippedPages = new Set<string>();
  const citing: [ResultClaim, string][] = [];
  for (const claim of root.claims) {
    // One case bundle, sealed with its text: a claim citing more than one,
    // or a withheld one, is left as it was.
    const bundles = claim.evidence.flatMap((ref) => {
      const record = root.records.get(ref.digest);
      return isCaseBundle(record) ? [record!] : [];
    });
    const only = bundles.length === 1 ? bundles[0] : undefined;
    const header = caseBundleHeader(only);
    if (header !== undefined && !holdsPayload(outer, header.commitment)) {
      notCarriedClaims.add(claim);
      anyNotCarried = true;
      claims.push(claim);
      continue;
    }
    if (
      only === undefined ||
      header === undefined ||
      header.statement.payloads !== "selected"
    ) {
      claims.push(claim);
      continue;
    }
    if (!opened.has(only.capsuleId))
      opened.set(only.capsuleId, await openCase(outer, header, drawn));
    const nested = opened.get(only.capsuleId);
    const caseId = caseOf(claim);
    // The contact is the claim's case's only when the bundle's root is
    // (`statement.case` is the case id, bare or `urn:`, as case-day.ts reads it).
    const said = header.statement.case;
    if (
      nested?.counterparty !== undefined &&
      (said === caseId || said === `urn:${caseId}`)
    )
      noteContact(found, conflicted, caseId, nested.counterparty);
    const forRule =
      nested === undefined
        ? []
        : [...nested.reports].filter(([, report]) => {
            const contract = str(report.contract_ref);
            return (
              report.case_id === caseId &&
              report.clause_id === claim.requirementRef &&
              (contract === undefined ||
                claim.contractRef === "" ||
                contract === claim.contractRef)
            );
          });
    const matches = claimsReport(forRule, claim, pins.get(claim.id));
    // Where the Result does not say which judgment it rests on (no pin and several judgments, or none of
    // them is the claim's), every judgment is listed and none is picked (actionstate#3585).
    const every = otherJudgments(forRule, undefined, claim);
    const unsaid =
      claim.tier !== "recomputed" &&
      every.others.length > 1 &&
      (matches.length > 1 || pins.get(claim.id) === undefined);
    // A computed result rests on no judgment: each one sealed for its rule is another.
    const computed = claim.tier === "recomputed" && every.others.length > 0;
    // An unsaid one is linked to no report, so no judgment's evidence or reason is lent to it.
    if (nested === undefined || unsaid || matches.length !== 1) {
      if (unsaid || matches.length > 1) ambiguousClaims.add(claim);
      if (unsaid || computed) othersByClaim.set(claim, every);
      claims.push(claim);
      continue;
    }
    const [reportId, report] = matches[0]!;
    const reportPage = nestedId(only.capsuleId, reportId);
    const reportRecord = cited(nested.context, reportId, false, reportPage);
    if (reportRecord === undefined) {
      claims.push(claim);
      continue;
    }
    // Claims citing one report share its copy: once one of them is contradicted
    // nothing is lent to any, and a later claim never puts it back.
    const held = records.get(reportPage) ?? reportRecord;
    records.set(
      reportPage,
      contradicts(report, claim) ? withoutLent(held, report, claim) : held,
    );
    const keys = [reportPage];
    // The conversation only when the log binds it and its own case fields
    // say it is this case's.
    const source = str(report.source_capsule_id);
    const sourcePage =
      source === undefined ? undefined : nestedId(only.capsuleId, source);
    const conversation =
      source === undefined ||
      sourcePage === undefined ||
      unboundAt(nested.context, source)
        ? undefined
        : cited(nested.context, source, true, sourcePage);
    if (
      conversation !== undefined &&
      sourcePage !== undefined &&
      conversation.agentInput.state === "disclosed" &&
      caseIdsOf(conversation.agentInput.payload).includes(caseId)
    ) {
      records.set(sourcePage, records.get(sourcePage) ?? conversation);
      keys.push(sourcePage);
    }
    const next: ResultClaim = {
      ...claim,
      evidence: [
        ...keys.map((digest) => ({ digest, resolved: true })),
        ...claim.evidence.filter((ref) => !keys.includes(ref.digest)),
      ],
    };
    derived.set(next, claim.evidence);
    const judged = computed
      ? every
      : otherJudgments(forRule, matches[0]!, claim);
    if (judged.others.length > 0) othersByClaim.set(next, judged);
    if (contradicts(report, claim)) strippedPages.add(reportPage);
    citing.push([next, reportPage]);
    claims.push(next);
    changed = true;
  }
  for (const [claim, page] of citing)
    if (strippedPages.has(page)) contradictedClaims.add(claim);
  const out = changed ? { ...root, claims, records } : root;
  if (anyNotCarried) notCarriedRoots.add(out);
  const committed = committedContacts(found, conflicted);
  if (committed !== undefined) contacts.set(out, committed);
  return out;
}
