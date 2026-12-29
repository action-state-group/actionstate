// SPDX-License-Identifier: BSD-3-Clause
import {
  claimsDerived,
  sourced,
  sourcedDerived,
  sourcedList,
} from "./report-marks.js";
import {
  asString,
  isObject,
  jcs,
  reportState,
  verifyJudgePin,
  sha256Hex,
  type BundleVerificationResult,
  type CitedRecord,
  type JudgePinComponents,
  type ObjectValue,
  type ResultClaim,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import {
  buildVerificationPageModel,
  type ParentWitnessEntry,
} from "@action-state-group/agent-action-capsule";
import { VIEWER_BUILD, type ViewerBuild } from "./viewer-build.js";
import { DEFAULT_WORDS, type Words } from "./contract-report-wording.js";

/**
 * Who judged, who witnessed, and what verified: one folded line at the top
 * of L1 of every contract report (a few words per entry), with the full
 * lines inside, so a reader does not have to open the proofs to learn it. Its words are the card's wording pack's (`prov.*`); "Witnessed
 * by" follows AAC's strict witness status alone (`witnessLine`).
 *
 * Every value comes from the verified bundle, or, for "this page", from the
 * viewer's own build constants (viewer-build.ts). Nothing is inferred: a
 * fact the bundle does not carry reads "not stated", and withheld reports
 * read "withheld". Values from the bundle are untrusted and are only ever
 * set as text.
 *
 * The block is the same in every packaging of a page (offline file,
 * fragment, embedded, static): it names no run-time fact such as the
 * page's own script digest.
 */

// ---------------------------------------------------------------------------
// The judge, as the cited reports state it
// ---------------------------------------------------------------------------

const MOCK_WORD = /\bmock\b/i;
/** How evidencebook-skills' jev_judge.py stamps the id of any stand-in backend, a mock or not. */
const NO_MODEL_READ = /\bno model read\b/i;

/** One distinct judge pin across the cited reports. */
export interface JudgePinCount {
  readonly digest: string;
  readonly count: number;
  /**
   * How many of `count` are the Result's own `x-judge-pin` on a claim whose
   * report is not disclosed (capsule-viewer#828): the producer's sealed
   * statement, not a read of the withheld report.
   */
  readonly producerStated?: number;
  /** The model the reports name for this pin, only when every report with this pin names the same components and they recompute to it. */
  readonly model?: string;
  /** `model` without the quote marks, capped alike: for a header that sets the name as a plain value (capsule-viewer#1454). */
  readonly modelName?: string;
  /**
   * Components that recompute to this pin name a mock `model_id` (#1143):
   * read from the id as sealed, before it is shortened for display, and even
   * when only some reports with this pin carry them.
   */
  readonly mock?: true;
  /** Components that recompute to this pin say no model read the case (#1143), read as `mock` is. */
  readonly noModel?: true;
  /** Why no model is named: the reports carry no components, carry different ones, or theirs do not recompute to the pin. */
  readonly modelNotShown?:
    | "not_stated"
    | "partly_stated"
    | "differs"
    | "does_not_recompute";
}

export interface JudgeTally {
  /** What the judged claims' `x-spec-approval` says of the run; absent where none states it. */
  readonly approval?: SpecApproval;
  /** Claims citing a report, carried or not. */
  readonly cited: number;
  /** Claims citing a report this bundle does not carry. */
  readonly notCarried: number;
  readonly pins: readonly JudgePinCount[];
  readonly withheld: number;
  /** Reports supplied but not matching their commitment, not an object, or whose capsule is missing or does not check out (`reportState` mismatch, unreadable, invalid). */
  readonly unread: number;
  /** Recomputed (`recomputed_determination`) reports that name a checker (`checker_ref`), by checker; a bare `checker_ref` alone no longer puts a report here. */
  readonly checkers: readonly {
    readonly ref: string;
    readonly count: number;
  }[];
  /** Disclosed reports that state they were recomputed (`recomputed_determination`) but name no checker. */
  readonly recomputedUnnamed: number;
  /** Disclosed reports naming neither a judge pin nor a checker, and not stating they were recomputed. */
  readonly unnamed: number;
  /** Cited claims of the judged tier: what "judge not stated" is counted against. */
  readonly judged: number;
  /** Of `unnamed`, those of a claim that states no tier: the count is then against every cited result. */
  readonly unnamedUntiered: number;
}

/**
 * A claim's cited report, when the bundle discloses it. A book record's own
 * agent_input is the book's header; the report is the input of the capsule
 * it carries.
 */
function reportPayload(
  records: ReadonlyMap<string, CitedRecord>,
  claim: ResultClaim,
): ObjectValue | undefined {
  const digest = claim.evidence[0]?.digest;
  if (digest === undefined) return undefined;
  const record = records.get(digest);
  if (record === undefined) return undefined;
  const input = record.carriedInput ?? record.agentInput;
  if (input.state !== "disclosed") return undefined;
  return isObject(input.payload) ? input.payload : undefined;
}

/**
 * A pin `judge/judge_bundle.py` writes (`judge/instrument_pin.py` `build_pin`):
 * its digest is over Python's own JSON of these members, not over the
 * prompt/axes components AAC recomposes.
 */
interface BundlePin {
  readonly modelId: string;
  readonly modelVersion?: undefined;
  readonly bundlePin: Readonly<Record<string, string | readonly string[]>>;
}

type PinParts = JudgePinComponents | BundlePin;

const BUNDLE_PIN_KEYS = [
  "input_refs",
  "model_hosting",
  "model_id",
  "prompt_template_hash",
  "schema_hash",
] as const;

/** Whether `a` sorts strictly before `b` in Python's order of strings. */
function codePointsBefore(a: string, b: string): boolean {
  const x = [...a].map((c) => c.codePointAt(0)!);
  const y = [...b].map((c) => c.codePointAt(0)!);
  for (let i = 0; i < x.length && i < y.length; i++)
    if (x[i] !== y[i]) return x[i]! < y[i]!;
  return x.length < y.length;
}

/** `value` as a `build_pin` pin: exactly its members, and nothing else. */
function bundlePin(value: ObjectValue): BundlePin | undefined {
  const keys = Object.keys(value).sort();
  if (keys.join() !== BUNDLE_PIN_KEYS.join()) return undefined;
  const refs = value.input_refs;
  // What build_pin writes: a non-empty list of distinct names, sorted as
  // Python sorts them (by code point).
  if (
    !Array.isArray(refs) ||
    refs.length === 0 ||
    !refs.every((r) => typeof r === "string") ||
    !refs.every((r, i) => i === 0 || codePointsBefore(refs[i - 1]!, r))
  )
    return undefined;
  for (const key of BUNDLE_PIN_KEYS)
    if (key !== "input_refs" && typeof value[key] !== "string")
      return undefined;
  return {
    modelId: value.model_id as string,
    bundlePin: value as BundlePin["bundlePin"],
  };
}

/** Python's `json.dumps(pin, sort_keys=True)` of a pin's strings and string lists. */
function pythonJson(pin: BundlePin["bundlePin"]): string {
  const text = (s: string): string =>
    JSON.stringify(s).replace(
      /[\u007f-\uffff]/g,
      (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`,
    );
  const value = (v: string | readonly string[]): string =>
    typeof v === "string" ? text(v) : `[${v.map(text).join(", ")}]`;
  return `{${Object.keys(pin)
    .sort()
    .map((k) => `${text(k)}: ${value(pin[k]!)}`)
    .join(", ")}}`;
}

function pinComponents(value: unknown): PinParts | undefined {
  if (!isObject(value)) return undefined;
  const bundle = bundlePin(value);
  if (bundle !== undefined) return bundle;
  const modelId = asString(value.model_id);
  const promptDigest = asString(value.prompt_digest);
  const axesDigest = asString(value.axes_digest);
  if (
    modelId === undefined ||
    promptDigest === undefined ||
    axesDigest === undefined
  )
    return undefined;
  const modelVersion = asString(value.model_version);
  return {
    modelId,
    ...(modelVersion === undefined ? {} : { modelVersion }),
    promptDigest,
    axesDigest,
    ...(isObject(value.sampling_params)
      ? { samplingParams: value.sampling_params }
      : {}),
  };
}

/** A claim's own `x-judge-pin`: `{pin_digest, pin}`, as the Result's producer sealed it. */
export interface StatedJudgePin {
  readonly digest: string;
  readonly components: PinParts | undefined;
}

const stated = new WeakMap<ResultClaim, StatedJudgePin>();

// Worst first: the page says the worst any claim states, so one unapproved claim is never hidden by others.
const APPROVALS = [
  "not_approved",
  "skipped",
  "criteria_only",
  "approved",
] as const;
/** Whether a person's yes to the judge's criteria is on record (actionstate#3944, judge/pack_approval.py). */
export type SpecApproval = (typeof APPROVALS)[number];
const approvals = new WeakMap<ResultClaim, SpecApproval>();

/**
 * Remember each claim's `x-judge-pin` and `x-spec-approval` as the Result document states it, by
 * the claim object (evidencebook-skills#749's run_case_set.py writes it on a
 * judged claim; a recomputed claim carries none). AAC's `ResultClaim` drops
 * claim members it does not read, so they are read from the document, where
 * the Result root is built (idempotent, like `markCaseTextWithheld`). A claim
 * whose pin has no `pin_digest` string is left out. `tallyJudges` reads it
 * only for a claim whose report names no pin the page can read.
 */
export function registerStatedJudgePins(
  result: { readonly claims: readonly ResultClaim[] },
  document: unknown,
): void {
  if (!isObject(document) || !Array.isArray(document.claims)) return;
  const byId = new Map<string, unknown>();
  for (const claim of document.claims)
    if (isObject(claim) && asString(claim.id) !== undefined)
      byId.set(claim.id as string, claim);
  for (const claim of result.claims) {
    const raw = byId.get(claim.id);
    if (!isObject(raw)) continue;
    const approval = raw["x-spec-approval"];
    if (isObject(approval)) {
      // A status this page does not know is not read as a yes.
      const known = APPROVALS.find((a) => a === approval.status);
      approvals.set(claim, known ?? "not_approved");
    }
    const pin = raw["x-judge-pin"];
    if (!isObject(pin)) continue;
    const digest = asString(pin.pin_digest);
    // A blank digest names no pin, so it never disagrees with a stated one.
    if (digest === undefined || digest.trim() === "") continue;
    stated.set(claim, { digest, components: pinComponents(pin.pin) });
  }
}

/** The judge pin a claim states itself (`x-judge-pin`), when the Result's producer did. */
export function statedJudgePin(claim: ResultClaim): StatedJudgePin | undefined {
  return stated.get(claim);
}

/**
 * The judge pin read for one claim: its report's `judge_pin_digest`, else the
 * claim's own `x-judge-pin` where the report names none the page can read (a
 * withheld or uncarried report, or a cited record that is not a report). A
 * recomputed claim or report has none, and a claim that cites no report none.
 */
export function claimJudgePin(
  records: ReadonlyMap<string, CitedRecord>,
  claim: ResultClaim,
): (StatedJudgePin & { readonly producerStated: boolean }) | undefined {
  if (claim.evidence[0]?.digest === undefined) return undefined;
  const state = reportState(records, claim);
  const producer = claim.tier === "recomputed" ? undefined : stated.get(claim);
  const own =
    producer === undefined ? undefined : { ...producer, producerStated: true };
  if (state === "not_carried" || state === "withheld") return own;
  if (state !== "disclosed") return undefined;
  const payload = reportPayload(records, claim);
  // "Recomputed" is decided by epistemic_type alone, checked before any
  // judge pin: a report can carry both a judge_pin_digest (kept for
  // traceability) and epistemic_type: "recomputed_determination", and
  // the card's own tier (keyed purely on epistemic_type) calls that
  // recomputed, not judged. Checking the pin first would contradict it,
  // the same way a bare checker_ref on a semantic_judgment report would.
  if (asString(payload?.epistemic_type) === "recomputed_determination")
    return undefined;
  const digest = asString(payload?.judge_pin_digest);
  return digest === undefined
    ? own
    : {
        digest,
        components: pinComponents(payload?.judge_pin),
        producerStated: false,
      };
}

/** Of the counts in `pins`, how many a mock judge, another stand-in (#1150) and a model judged; a pin that names no model is in none. */
export function splitJudgePins(pins: readonly JudgePinCount[]): {
  readonly mock: number;
  readonly standIn: number;
  readonly model: number;
} {
  let mock = 0;
  let standIn = 0;
  let model = 0;
  for (const pin of pins)
    if (pin.mock === true) mock += pin.count;
    else if (pin.noModel === true) standIn += pin.count;
    else if (pin.model !== undefined) model += pin.count;
  return { mock, standIn, model };
}

/**
 * Count the judge pins the cited reports state, each distinct pin with its
 * count (never one picked for all), with the model named only where the
 * reports' own components recompute to that pin.
 */
export async function tallyJudges(
  records: ReadonlyMap<string, CitedRecord>,
  claims: readonly ResultClaim[],
): Promise<JudgeTally> {
  let cited = 0;
  let notCarried = 0;
  let withheld = 0;
  let unread = 0;
  let unnamed = 0;
  let recomputedUnnamed = 0;
  let judged = 0;
  let unnamedUntiered = 0;
  const pins = new Map<
    string,
    {
      count: number;
      parts: Map<string, PinParts>;
      bare: number;
      producerStated: number;
    }
  >();
  const checkers = new Map<string, number>();
  const addPin = (
    digest: string,
    parts: PinParts | undefined,
    producerStated: boolean,
  ): void => {
    const entry = pins.get(digest) ?? {
      count: 0,
      parts: new Map<string, PinParts>(),
      bare: 0,
      producerStated: 0,
    };
    entry.count += 1;
    if (producerStated) entry.producerStated += 1;
    if (parts === undefined) entry.bare += 1;
    // Keyed by jcs's canonical bytes, not JSON.stringify: two reports
    // can state the same pin components with their keys in a different
    // order and still recompute to the same digest.
    else entry.parts.set(new TextDecoder().decode(jcs(parts)), parts);
    pins.set(digest, entry);
  };
  // Where any claim states a status, a judged claim that states none is not approved.
  const said = new Set(
    claims
      .filter(
        (c) =>
          c.type !== "calibration" &&
          // A claim the page draws as judged, or counts a judge for, is judged
          // whatever its tier says.
          (c.tier !== "recomputed" ||
            claimJudgePin(records, c) !== undefined ||
            (c.evidence[0]?.digest !== undefined &&
              asString(reportPayload(records, c)?.epistemic_type) ===
                "semantic_judgment")),
      )
      .map((c) => approvals.get(c)),
  );
  const approval = claims.some((c) => approvals.has(c))
    ? APPROVALS.find(
        (a) => said.has(a) || (a === "not_approved" && said.has(undefined)),
      )
    : undefined;
  for (const claim of claims) {
    // A claim with no evidence cites no report; one whose report is not in
    // the bundle still counts toward "N of M", as not carried.
    if (claim.evidence[0]?.digest === undefined) continue;
    const state = reportState(records, claim);
    cited += 1;
    if (claim.tier === "judged") judged += 1;
    const pin = claimJudgePin(records, claim);
    if (pin !== undefined) {
      addPin(pin.digest, pin.components, pin.producerStated);
      continue;
    }
    // A recomputed claim had no judge, so a report left out of the page is
    // not a judge's report withheld (actionstate#2908, #2801).
    if (
      claim.tier === "recomputed" &&
      (state === "not_carried" || state === "withheld")
    ) {
      recomputedUnnamed += 1;
      continue;
    }
    if (state === "not_carried") {
      notCarried += 1;
      continue;
    }
    if (state === "withheld") {
      withheld += 1;
      continue;
    }
    if (state !== "disclosed") {
      unread += 1;
      continue;
    }
    const payload = reportPayload(records, claim);
    if (asString(payload?.epistemic_type) === "recomputed_determination") {
      // Recomputed, so no judged result to count an unstated judge against.
      if (claim.tier === "judged") judged -= 1;
      const checker = asString(payload?.checker_ref);
      if (checker !== undefined)
        checkers.set(checker, (checkers.get(checker) ?? 0) + 1);
      else recomputedUnnamed += 1;
      continue;
    }
    // A recomputed claim had no judge to name (actionstate#2801).
    if (claim.tier === "recomputed") {
      recomputedUnnamed += 1;
      continue;
    }
    unnamed += 1;
    if (claim.tier !== "judged") unnamedUntiered += 1;
  }
  const counted: JudgePinCount[] = [];
  for (const [digest, entry] of pins) {
    let model: string | undefined;
    let modelName: string | undefined;
    let modelNotShown: JudgePinCount["modelNotShown"];
    // Each distinct set of components is checked against the pin once.
    const recomputes = async (parts: PinParts): Promise<boolean> =>
      "bundlePin" in parts
        ? (await sha256Hex(
            new TextEncoder().encode(pythonJson(parts.bundlePin)),
          )) === digest
        : (
            await verifyJudgePin({
              pinned: true,
              judgePinDigest: digest,
              judgePin: parts,
            })
          ).judgePinRecomputes === true;
    let mock = false;
    let noModel = false;
    for (const parts of entry.parts.values()) {
      const isMock = MOCK_WORD.test(parts.modelId);
      const readNothing = NO_MODEL_READ.test(parts.modelId);
      if (!(isMock || readNothing) || !(await recomputes(parts))) continue;
      mock ||= isMock;
      noModel ||= readNothing;
    }
    if (entry.parts.size === 0) modelNotShown = "not_stated";
    else if (entry.parts.size > 1) modelNotShown = "differs";
    else if (entry.bare > 0) modelNotShown = "partly_stated";
    else {
      const parts = [...entry.parts.values()][0]!;
      if (mock || noModel || (await recomputes(parts))) {
        const named =
          parts.modelVersion === undefined
            ? parts.modelId
            : `${parts.modelId} ${parts.modelVersion}`;
        model = quoted(named);
        modelName = capped(named);
      } else modelNotShown = "does_not_recompute";
    }
    counted.push({
      digest,
      count: entry.count,
      ...(mock ? { mock: true as const } : {}),
      ...(noModel ? { noModel: true as const } : {}),
      ...(entry.producerStated === 0
        ? {}
        : { producerStated: entry.producerStated }),
      ...(model === undefined ? {} : { model }),
      ...(modelName === undefined ? {} : { modelName }),
      ...(modelNotShown === undefined ? {} : { modelNotShown }),
    });
  }
  counted.sort((a, b) => b.count - a.count || (a.digest < b.digest ? -1 : 1));
  return {
    ...(approval === undefined ? {} : { approval }),
    cited,
    notCarried,
    pins: counted,
    withheld,
    unread,
    checkers: [...checkers]
      .map(([ref, count]) => ({ ref, count }))
      .sort((a, b) => b.count - a.count || (a.ref < b.ref ? -1 : 1)),
    recomputedUnnamed,
    unnamed,
    judged,
    unnamedUntiered,
  };
}

// ---------------------------------------------------------------------------
// The three lines
// ---------------------------------------------------------------------------

export type ProvenanceState = "stated" | "withheld" | "not-stated" | "mixed";

export interface ProvenanceLine {
  readonly key: "judge" | "witness" | "verifier";
  readonly label: string;
  readonly text: string;
  /** A few words for the folded one-line summary; `text` is the whole line. */
  readonly brief: string;
  readonly state: ProvenanceState;
  /** The witness line only: AAC's status for the bundle's receipts. */
  readonly witness?: WitnessStatus;
  /**
   * The witness line with status "absent": whether the file carries any
   * witness evidence at all (a chain through a parent log counts), so a row
   * that says "none in this file" never contradicts one that carries it.
   */
  readonly witnessEvidenceCarried?: boolean;
  /** The start of `text` that the core words itself, when it does. */
  readonly coreLead?: string;
}

const fmt = (n: number): string => n.toLocaleString();
/** A bundle-supplied string, quoted and capped, so it can never read as this page's own words. */
const capped = (value: string): string =>
  value.length > 120 ? `${value.slice(0, 120)}…` : value;
const quoted = (value: string): string => JSON.stringify(capped(value));
const HEX_DIGEST = /^[0-9a-f]+$/iu;
/**
 * The short form, but only for a value shaped like a hex digest: both
 * pin.digest and checkpoint.root are bundle-supplied, and truncating
 * anything else as though it were a digest would print it as this page's
 * own text (e.g. the string "VERIFIED BY ") instead of quoting it as the
 * bundle's.
 */
const short = (digest: string): string =>
  HEX_DIGEST.test(digest)
    ? digest.length > 12
      ? `${digest.slice(0, 12)}…`
      : digest
    : quoted(digest);

/**
 * Whether any judge pin the cited reports state names a mock backend. It
 * fails closed (decision D4): a model id that says "mock" may weaken the
 * page, but nothing here ever reads a model id as proof of a live judge.
 */
export function judgedByMock(tally: JudgeTally): boolean {
  return tally.pins.some(
    (pin) => pin.model !== undefined && MOCK_WORD.test(pin.model),
  );
}

/** The claims the sealed totals' buckets count: a calibration claim and one not yet in force are not among them. */
export function countedClaims(
  result: ResultRoot,
): (ids: readonly string[] | undefined) => ResultClaim[] {
  const byId = new Map(result.claims.map((claim) => [claim.id, claim]));
  return (ids) =>
    (ids ?? []).flatMap((id) => {
      const claim = byId.get(id);
      return claim === undefined || claim.type === "calibration" || claim.later
        ? []
        : [claim];
    });
}

/** The counted evaluations of the judged tier. */
export function judgedCounted(result: ResultRoot): ResultClaim[] {
  const { met, notMet, notEvaluable, outOfScope } = result.buckets;
  return [met, notMet, notEvaluable, outOfScope]
    .flatMap(countedClaims(result))
    .filter((c) => c.tier === "judged");
}

/**
 * The claims whose judge pin names a mock, or says no model read the case
 * (#2995 B), so a rule's own line can say its verdict is a placeholder. The pin
 * is the one the page reads for the claim: its report's, else the producer's
 * `x-judge-pin` where the report is withheld or not carried.
 */
export async function placeholderClaims(
  result: ResultRoot,
): Promise<ReadonlySet<string>> {
  const { pins } = await tallyJudges(result.records, result.claims);
  const mock = new Set(
    pins.filter((p) => p.mock || p.noModel).map((p) => p.digest),
  );
  return new Set(
    result.claims
      .filter((claim) =>
        mock.has(claimJudgePin(result.records, claim)?.digest ?? ""),
      )
      .map((claim) => claim.id),
  );
}

type PlaceholderKind = "mock" | "standin" | "both";

/** The kind of placeholder judge a tally's checked pins name (#1150). */
function placeholderKind(tally: JudgeTally): PlaceholderKind | undefined {
  const mock = tally.pins.some((pin) => pin.mock);
  const standIn = tally.pins.some((pin) => pin.noModel && !pin.mock);
  if (mock && standIn) return "both";
  return mock ? "mock" : standIn ? "standin" : undefined;
}

/**
 * Which front notice the judge pins call for (#1150), as the `front.*` key's
 * tail. Its kind and "some" are read from the counted judged evaluations; an
 * evaluation with no readable pin is not a placeholder's, so it keeps "some".
 * A placeholder named only outside them is still said, as "some".
 */
export async function placeholderNotice(
  result: ResultRoot,
  tally: JudgeTally,
): Promise<PlaceholderKind | `${PlaceholderKind}.some` | undefined> {
  const judged = judgedCounted(result);
  const counted = await tallyJudges(result.records, judged);
  const kind = placeholderKind(counted);
  if (kind !== undefined) {
    const flagged = counted.pins
      .filter((pin) => pin.mock || pin.noModel)
      .reduce((n, pin) => n + pin.count, 0);
    return flagged === judged.length ? kind : `${kind}.some`;
  }
  const elsewhere = placeholderKind(tally);
  if (elsewhere !== undefined)
    return judged.length === 0 ? elsewhere : `${elsewhere}.some`;
  // "mock" only in a pin's version still weakens the page (D4), without
  // calling every verdict a placeholder: the totals count it as a model's.
  return judgedByMock(tally) ? "mock.some" : undefined;
}

/**
 * The `front.headline.*` key's tail when every counted judged verdict is a
 * placeholder's (evidencebook-skills#965): the module's headline then opens
 * with it, so mock-judge counts never read as findings. Some-but-not-all
 * stays with the core strip's own "some" mark.
 */
export async function headlinePlaceholder(
  result: ResultRoot,
): Promise<PlaceholderKind | undefined> {
  // No counted judged verdict means nothing to qualify: a mock calibration
  // claim alone must not turn "0 of 2 sessions" into "Mock judge: 0 of 2".
  if (judgedCounted(result).length === 0) return undefined;
  const notice = await placeholderNotice(
    result,
    await tallyJudges(result.records, result.claims),
  );
  return notice === "mock" || notice === "standin" || notice === "both"
    ? notice
    : undefined;
}

/** Why a pin names no model: the reports state none, differ, or do not recompute to the pin. */
export function pinModelNotShown(w: Words, pin: JudgePinCount): string {
  return w.t(
    pin.modelNotShown === "does_not_recompute"
      ? "prov.judge.model.does-not-recompute"
      : pin.modelNotShown === "differs"
        ? "prov.judge.model.differs"
        : pin.modelNotShown === "partly_stated"
          ? "prov.judge.model.partly-stated"
          : "prov.judge.model.not-stated",
  );
}

/** "Judged by", from the tally alone. */
export function judgeLine(
  tally: JudgeTally,
  w: Words = DEFAULT_WORDS.lines,
  /** The claims the tally counts: a figure on a marked card names them as its source (#533). */
  claims?: readonly ResultClaim[],
  /** Which of the Result's claims those are, by the card's own rule: the check recomputes the list from it. */
  population = "all",
): ProvenanceLine {
  const label = w.t("prov.judge.label");
  const t = (field: string, text: string): string =>
    claims === undefined || w.marked !== true
      ? text
      : claimsDerived(w, `judge@${population}:${field}`, claims, text);
  const of = (field: string, n: number): string =>
    w.t("prov.of", {
      count: t(field, fmt(n)),
      total: t("cited", fmt(tally.cited)),
    });
  const approved = (judged: string): string =>
    tally.approval === undefined
      ? judged
      : `${judged}. ${w.t(`prov.judge.approval.${tally.approval}`)}`;
  if (tally.cited === 0)
    return {
      key: "judge",
      label,
      text: approved(w.t("prov.judge.none")),
      brief: w.t("prov.brief.judge.not-stated"),
      state: "not-stated",
    };
  const parts: string[] = [];
  for (const [i, pin] of tally.pins.entries()) {
    const model =
      (pin.model === undefined ? undefined : t(`pin.${i}.model`, pin.model)) ??
      pinModelNotShown(w, pin);
    parts.push(
      w.t("prov.judge.pin", {
        model,
        pin: t(`pin.${i}.digest`, short(pin.digest)),
        of: of(`pin.${i}.count`, pin.count),
      }) +
        (pin.producerStated === undefined
          ? ""
          : ` ${w.t("prov.judge.producer-stated", {
              n: t(`pin.${i}.producerStated`, fmt(pin.producerStated)),
            })}`),
    );
  }
  if (tally.withheld > 0)
    parts.push(
      w.t(
        tally.withheld === tally.cited
          ? "prov.judge.all-withheld"
          : "prov.judge.some-withheld",
        { of: of("withheld", tally.withheld) },
      ),
    );
  if (tally.notCarried > 0)
    parts.push(
      w.t("prov.judge.not-carried", { of: of("notCarried", tally.notCarried) }),
    );
  if (tally.unread > 0)
    parts.push(w.t("prov.judge.unread", { of: of("unread", tally.unread) }));
  const recomputed =
    tally.checkers.reduce((n, c) => n + c.count, 0) + tally.recomputedUnnamed;
  if (recomputed > 0) {
    const by = tally.checkers.map((c, i) =>
      w.t("prov.judge.checker", {
        checker: t(`checker.${i}.ref`, quoted(c.ref)),
        count: t(`checker.${i}.count`, fmt(c.count)),
      }),
    );
    // With no checker named at all, the sentence stops at "not judged".
    if (tally.recomputedUnnamed > 0 && by.length > 0)
      by.push(
        w.t("prov.judge.checker-not-stated", {
          count: t("recomputedUnnamed", fmt(tally.recomputedUnnamed)),
        }),
      );
    parts.push(
      by.length === 0
        ? w.t("prov.judge.recomputed-unnamed", {
            of: of("recomputed", recomputed),
          })
        : w.t("prov.judge.recomputed", {
            of: of("recomputed", recomputed),
            by: sourcedList(w, by, ", "),
          }),
    );
  }
  if (tally.unnamed > 0)
    parts.push(
      tally.unnamedUntiered > 0
        ? w.t("prov.judge.unnamed", { of: of("unnamed", tally.unnamed) })
        : w.t("prov.judge.unnamed-judged", {
            of: w.t("prov.of", {
              count: t("unnamed", fmt(tally.unnamed)),
              total: t("judged", fmt(tally.judged)),
            }),
          }),
    );
  const pinned = tally.pins.length;
  // Withheld when every result that could have had a judge has its report
  // withheld; a recomputed one had none (actionstate#2908).
  const state: ProvenanceState =
    tally.withheld > 0 && tally.withheld === tally.cited - recomputed
      ? "withheld"
      : pinned > 1 ||
          (pinned === 1 &&
            (tally.withheld > 0 ||
              tally.notCarried > 0 ||
              tally.unread > 0 ||
              tally.unnamed > 0))
        ? "mixed"
        : pinned === 1
          ? "stated"
          : "not-stated";
  // No pin at all, and nothing else to say: the plain absence.
  if (parts.length === 0) parts.push(w.t("prov.judge.nothing"));
  return {
    key: "judge",
    label,
    text: approved(sourcedList(w, parts, "; ")),
    // "mixed" with one pin means some results name no pin; only two or
    // more pins are "several".
    // A mock judge is said once, by the L0 mark (report-front.ts,
    // decision D5 (b)); the brief leaves the judge out rather than say it
    // again. The judge's full line stays in the opened block.
    brief: judgedByMock(tally)
      ? ""
      : w.t(
          state === "mixed" && pinned === 1
            ? "prov.brief.judge.partial"
            : `prov.brief.judge.${state}`,
        ),
    state,
  };
}

export interface WitnessEntry {
  /** Its place in the checkpoint's `witnesses` (#533: a value drawn from it names that entry). */
  readonly index?: number;
  readonly url?: string;
  readonly treeSize?: number;
  readonly stub: boolean;
  /** Not an object: no witness can be read from it. */
  readonly malformed: boolean;
}

/**
 * Mirrors agent-action-capsule's witness.ts isRecord/RECORD_FIELDS (ts/v0.5.0;
 * neither is exported from the package, so this is a local copy): an entry
 * is a receipt only when it has every one of these fields, not merely when
 * it is some object.
 */
const RECEIPT_FIELDS = [
  "ts_url",
  "entry_hash",
  "receipt_b64",
  "leaf_index",
  "tree_size",
] as const;

function isReceipt(
  value: unknown,
): value is ObjectValue & { readonly ts_url: string } {
  return (
    isObject(value) &&
    typeof value.ts_url === "string" &&
    RECEIPT_FIELDS.every((name) => Object.hasOwn(value, name))
  );
}

export function witnessEntries(checkpoint: unknown): WitnessEntry[] {
  if (!isObject(checkpoint) || !Array.isArray(checkpoint.witnesses)) return [];
  return checkpoint.witnesses.map((w: unknown, index): WitnessEntry => {
    // Mirrors upstream verifyWitnessReceipts (AAC ts/v0.5.0 witness.ts:588-599):
    // isReceipt (its isRecord) runs first, and is_stub is only ever checked
    // on a full record. A stub is a declared placeholder on an otherwise
    // complete record, never a licence to omit the other receipt fields.
    if (!isReceipt(w)) return { stub: false, malformed: true };
    if (w.is_stub === true) return { stub: true, malformed: false };
    const size = w.tree_size;
    return {
      index,
      url: w.ts_url,
      ...(typeof size === "number" && Number.isSafeInteger(size)
        ? { treeSize: size }
        : {}),
      stub: false,
      malformed: false,
    };
  });
}

/**
 * What AAC's strict verifier made of the bundle's witness receipts, and
 * nothing else (evidencebook#115, Steven's ruling of 2026-10-25):
 * `verified` when one passed and none failed (AAC `pass`), `invalid` when
 * one failed or an entry is malformed (`fail`), `not-checked` when the
 * receipts are carried but none could be checked here (`withheld`, or no
 * strict result on this runtime), and `absent` when the bundle carries no
 * receipt to check.
 */
export type WitnessStatus = "verified" | "not-checked" | "invalid" | "absent";

type StrictWitnesses = NonNullable<
  BundleVerificationResult["strict"]
>["witnesses"];

/**
 * The bundle's readable witness receipts, each with whether AAC's strict
 * verifier passed it. When AAC did not fail the list it read every entry as
 * a receipt, so its results are the bundle's entries one for one and in
 * order; otherwise none reads as passed.
 */
function checkedWitnessEntries(
  all: readonly WitnessEntry[],
  aac: StrictWitnesses | undefined,
): (WitnessEntry & { readonly passed: boolean })[] {
  const results =
    aac !== undefined && aac !== null && aac.receipts.length === all.length
      ? aac.receipts
      : undefined;
  return all.flatMap((e, i) =>
    e.stub || e.malformed
      ? []
      : [{ ...e, passed: results?.[i]?.status === "pass" }],
  );
}

/**
 * The witness status of `bundle` under `verified`: the one decision the
 * "Witnessed by" line (`witnessLine`) and the banner's witness notice
 * (`witnessNotice`) both draw from, so the two never disagree.
 */
export function witnessStatus(
  bundle: unknown,
  verified: BundleVerificationResult,
): WitnessStatus {
  const aac = verified.strict?.witnesses ?? undefined;
  if (aac?.status === "fail") return "invalid";
  const checkpoint = isObject(bundle) ? bundle.checkpoint : undefined;
  const entries = checkedWitnessEntries(witnessEntries(checkpoint), aac);
  if (entries.length === 0) return "absent";
  return entries.some((e) => e.passed) ? "verified" : "not-checked";
}

/**
 * The notice under a verified or incomplete banner when no witness receipt
 * was checked (capsule-viewer#162, from evidencebook#209): the bundle then
 * checks only against its holder's own signatures. The Python pages' own
 * sentences (shell.py NOT_WITNESSED and WITNESS_UNREPORTED).
 */
export const WITNESS_NOTICE_LINES = {
  "not-witnessed":
    "No witness this verifier trusts has vouched for this log: this file checks only against its holder's own signatures. Without such a receipt for its checkpoint, it could be a private copy of the log.",
  "witness-unreported":
    "No witness result: none was reported to this page, so it does not show whether any witness has seen this log. What it shows was checked only against its holder's own signatures.",
  // Every x-deal-v1 page: no x-deal-v1 copy ever carries witness evidence
  // (u219), so the page speaks of this file, never of the holder's log
  // (Sherlock2, evidencebook#935). An x-deal-v0 copy that carries none,
  // as none has since u225, too (Sherlock2 u286, capsule-viewer#527).
  "file-no-receipt":
    "This file carries no witness receipt, so this page could not check a time-stamp itself.",
} as const;

export type WitnessNotice = keyof typeof WITNESS_NOTICE_LINES;

/**
 * Which witness notice, if any, goes under the banner: `witness-unreported`
 * when this runtime reached no strict result (`verified.strict` absent), so
 * there is no witness result at all; `not-witnessed` when the bundle
 * carries no receipt or none could be checked here; none when a receipt
 * passed, or when the witness check failed (the banner fails then). The
 * banner shows it only when its state is verified or incomplete and the
 * checkpoint's signature verified: with no signed checkpoint there is
 * nothing for a witness to cover. An x-deal-v1 bundle gets `file-no-receipt`
 * in place of either: no x-deal-v1 copy carries witness evidence (u219), so
 * the page speaks of this file, never of the holder's log. An x-deal-v0
 * bundle gets it too when it carries no witness evidence (u225, ruled u286,
 * capsule-viewer#527); one written before u225 carries its chain, and when
 * that could not be checked here it keeps `not-witnessed`.
 */
export function witnessNotice(
  bundle: unknown,
  verified: BundleVerificationResult,
): WitnessNotice | undefined {
  const status = witnessStatus(bundle, verified);
  if (status === "verified" || status === "invalid") return undefined;
  const extensions = isObject(bundle) ? bundle.extensions : undefined;
  if (isObject(extensions) && "x-deal-v1" in extensions)
    return "file-no-receipt";
  if (
    isObject(extensions) &&
    "x-deal-v0" in extensions &&
    !carriesWitnessEvidence(bundle)
  )
    return "file-no-receipt";
  return verified.strict === undefined ? "witness-unreported" : "not-witnessed";
}

/**
 * Every extension name a witness chain has been carried under, newest
 * first: `parent-log-witness/v1` (Evidence Bundle -03), then the names
 * capsule-cli's deal bundles used before it. Read by presence alone; this
 * page checks no chain itself (agent-action-capsule's strict result
 * carries `parentWitness`, capsule-viewer#237).
 */
export const WITNESS_CHAIN_EXTENSIONS = [
  "parent-log-witness/v1",
  "x-cadence-witness/v0",
  "cadence-witness/v0",
  "x-deal-cadence-v0",
] as const;

/**
 * Whether `bundle` carries any witness evidence, read by presence alone so
 * the page never says a file has no receipt when it carries one, however
 * malformed (u286): an entry in its checkpoint's witness list, a witness
 * chain under any name it has been carried under, or either in a copy a
 * `composed/v1` member carries.
 */
function carriesWitnessEvidence(bundle: unknown): boolean {
  if (!isObject(bundle)) return false;
  const checkpoint = bundle.checkpoint;
  if (isObject(checkpoint)) {
    const witnesses = checkpoint.witnesses;
    if (
      witnesses !== undefined &&
      witnesses !== null &&
      !(Array.isArray(witnesses) && witnesses.length === 0)
    )
      return true;
  }
  const extensions = bundle.extensions;
  if (!isObject(extensions)) return false;
  if (WITNESS_CHAIN_EXTENSIONS.some((name) => Object.hasOwn(extensions, name)))
    return true;
  const composed = extensions["composed/v1"];
  const members = isObject(composed) ? composed.members : undefined;
  return (
    Array.isArray(members) &&
    members.some((m) => isObject(m) && carriesWitnessEvidence(m.bundle))
  );
}

// A checkpoint witnessed through a parent log (parent-log-witness/v1). AAC
// computes the extent and verifies every link; this only draws the result
// (J.8), set on the model only when its strict check passed. `entries` is the
// leaf count of the covered checkpoint, so the witness covers entries 1 to
// `entries` and not the rest. The wording is Sherlock2's (capsule-viewer#237,
// Buzz message 1820d0aa7ea16203935db04ea2c034154922a7d1cd70ccec55a9faa06337f087 (channel 0d760ea3-529d-4dec-b309-24184967f8e0)).
export function parentWitnessLine(parent: ParentWitnessEntry): string {
  const lead = "witnessed through a parent log: ";
  if (parent.whole)
    return parent.of === 1
      ? `${lead}its only entry`
      : `${lead}all ${parent.of} entries`;
  const covered =
    parent.entries === 1 ? "entry 1" : `entries 1\u2013${parent.entries}`;
  const first = parent.entries + 1;
  const rest =
    first === parent.of
      ? `entry ${parent.of} is`
      : `entries ${first}\u2013${parent.of} are`;
  return `${lead}${covered} of ${parent.of}; ${rest} not covered by this witness`;
}

/**
 * The entries of a Merkle Mountain Range of `size` nodes, undefined for a
 * size no tree has. evidence-graph-view's mmrLeafCount, repeated here: that
 * module imports this one, and evaluating it first breaks the built pages.
 */
function logEntries(size: number): number | undefined {
  if (!Number.isSafeInteger(size) || size < 0) return undefined;
  let left = size;
  let entries = 0;
  let peak = 1;
  while (peak * 2 + 1 <= left) peak = peak * 2 + 1;
  for (; peak >= 1; peak = (peak - 1) / 2)
    if (peak <= left) {
      left -= peak;
      entries += (peak + 1) / 2;
    }
  return left === 0 ? entries : undefined;
}

/**
 * What the holder's log held at the checkpoint, and which of those records
 * this file carries (actionstate#3439). The checkpoint's size counts tree
 * nodes, not records, so the count is worked out from it; a size no tree has
 * is said as a tree size. The range is named only when the certificate's
 * range holds exactly the records the file carries.
 */
function logSizeFact(bundle: unknown, size: number, w: Words): string {
  const records = logEntries(size);
  const carried = isObject(bundle) ? bundle.records : undefined;
  if (records === undefined || !Array.isArray(carried))
    return w.t("prov.witness.size.tree", {
      size: sourcedDerived(
        w,
        "number",
        ["bundle:/checkpoint/mmr_size"],
        fmt(size),
      ),
    });
  const values = {
    records: sourcedDerived(
      w,
      "mmrleaves",
      ["bundle:/checkpoint/mmr_size"],
      fmt(records),
    ),
    carried: sourcedDerived(w, "len", ["bundle:/records"], fmt(carried.length)),
  };
  const certificate = isObject(bundle)
    ? bundle.completeness_certificate
    : undefined;
  const first = isObject(certificate) ? certificate.first_seq : undefined;
  const last = isObject(certificate) ? certificate.last_seq : undefined;
  if (
    typeof first !== "number" ||
    typeof last !== "number" ||
    !Number.isSafeInteger(first) ||
    first < 1 ||
    last > records ||
    last - first + 1 !== carried.length
  )
    return w.p("prov.witness.size.held", records, values);
  return w.p("prov.witness.size.held.range", records, {
    ...values,
    first: sourcedDerived(
      w,
      "number",
      ["bundle:/completeness_certificate/first_seq"],
      fmt(first),
    ),
    last: sourcedDerived(
      w,
      "number",
      ["bundle:/completeness_certificate/last_seq"],
      fmt(last),
    ),
  });
}

/**
 * "Witnessed by": the bundle's witness receipts, the status AAC's strict
 * verifier gave each, and the checkpoint they would cover. A receipt reads
 * as witnessed only when AAC passed it (`prov.witness.verified`). One AAC
 * withheld keeps SEAMS ruling 12's "stated by the bundle, not checked here"
 * (`prov.witness.stated`), and when AAC failed any entry nothing reads as
 * witnessed and the failing receipts are named with AAC's reason
 * (`prov.witness.invalid`, `prov.witness.failed`). Without `verified.strict` (this runtime reached
 * no strict verdict) every receipt is not checked.
 */
export function witnessLine(
  bundle: unknown,
  verified: BundleVerificationResult,
  w: Words = DEFAULT_WORDS.lines,
): ProvenanceLine {
  const checkpoint = isObject(bundle) ? bundle.checkpoint : undefined;
  const page = buildVerificationPageModel(bundle, verified, undefined, {
    ...(verified.strict === undefined ? {} : { strict: verified.strict }),
  });
  const logId = isObject(checkpoint) ? asString(checkpoint.log_id) : undefined;
  const facts: string[] = [];
  // The checkpoint's own members (#533): the page's model read them from the bundle's checkpoint.
  if (logId !== undefined)
    facts.push(
      w.t("prov.witness.log", {
        log: sourcedDerived(
          w,
          "quoted",
          ["bundle:/checkpoint/log_id"],
          quoted(logId),
        ),
      }),
    );
  if (page.checkpointRoot !== undefined)
    facts.push(
      w.t("prov.witness.root", {
        root: sourcedDerived(
          w,
          "shortdigest",
          ["bundle:/checkpoint/root"],
          short(page.checkpointRoot),
        ),
      }),
    );
  if (page.checkpointSize !== undefined)
    facts.push(logSizeFact(bundle, page.checkpointSize, w));
  const unchecked = [
    verified.intervalCoverage,
    verified.perRecordMembership,
  ].some((claim) => claim.findings.includes("checkpoint_unverified"));
  const about =
    facts.length === 0
      ? []
      : [
          w.t(
            isObject(checkpoint) && typeof checkpoint.cose === "string"
              ? unchecked
                ? "prov.witness.about.unchecked"
                : "prov.witness.about"
              : "prov.witness.about.unsigned",
            { facts: sourcedList(w, facts, ", ") },
          ),
        ];
  const label = w.t("prov.witness.label");
  const aac = verified.strict?.witnesses ?? undefined;
  const all = witnessEntries(checkpoint);
  const status = witnessStatus(bundle, verified);

  if (status === "invalid" && aac !== undefined) {
    // AAC failed a receipt or found an entry it cannot read: nothing on
    // this line reads as witnessed, whatever else passed.
    const failed = aac.receipts
      .filter((r) => r.status === "fail")
      .map((r) =>
        w.t("prov.witness.failed-entry", {
          witness: quoted(r.tsUrl),
          reason: quoted(r.reason),
        }),
      );
    const unreadable = aac.findings.filter((f) =>
      f.startsWith("witness_receipt_malformed:"),
    ).length;
    const parts = [
      w.t("prov.witness.invalid"),
      ...(failed.length === 0
        ? []
        : [w.t("prov.witness.failed", { witnesses: failed.join("; ") })]),
      ...(unreadable === 0
        ? []
        : [
            w.p("prov.witness.invalid.unreadable", unreadable, {
              n: fmt(unreadable),
            }),
          ]),
      // AAC fails only on a failed receipt or an unreadable entry; should
      // it fail on anything else, its findings are named as it states them.
      ...(failed.length === 0 && unreadable === 0 && aac.findings.length > 0
        ? [
            w.t("prov.witness.invalid.findings", {
              findings: aac.findings.map(quoted).join("; "),
            }),
          ]
        : []),
    ];
    return {
      key: "witness",
      label,
      text: [...parts, ...about].join(" "),
      brief: w.t("prov.brief.witness.invalid"),
      state: "mixed",
      witness: "invalid",
    };
  }

  const entries = checkedWitnessEntries(all, aac);
  const stubs = all.filter((e) => e.stub).length;
  const malformed = all.filter((e) => e.malformed).length;
  const others = [
    stubs === 0
      ? ""
      : w.p("prov.witness.stubs", stubs, {
          n: sourcedDerived(
            w,
            "witnessstubs",
            ["bundle:/checkpoint/witnesses"],
            fmt(stubs),
          ),
        }),
    malformed === 0
      ? ""
      : w.p("prov.witness.malformed", malformed, {
          n: sourcedDerived(
            w,
            "witnessmalformed",
            ["bundle:/checkpoint/witnesses"],
            fmt(malformed),
          ),
        }),
  ].filter((t) => t !== "");
  const besides =
    others.length === 0
      ? []
      : [
          w.t("prov.witness.besides", {
            others:
              others.length === 1
                ? others[0]!
                : w.t("prov.witness.both", { a: others[0]!, b: others[1]! }),
          }),
        ];
  // A parent log's chain the page's own strict check verified witnesses this
  // log (#1471): the row says what Technical details says.
  if (status === "absent" && page.parentWitness !== undefined) {
    const chain = parentWitnessLine(page.parentWitness);
    return {
      key: "witness",
      label,
      text: [`${chain}.`, ...besides, ...about].join(" "),
      // The chain's sentence is the core's, not the pack's: the trust row draws it as such.
      coreLead: `${chain}.`,
      brief: chain,
      state: "stated",
      witness: "verified",
    };
  }
  if (status === "absent")
    return {
      key: "witness",
      label,
      text: [w.t("prov.witness.none"), ...besides, ...about].join(" "),
      brief: w.t("prov.brief.witness.not-stated"),
      state: "not-stated",
      witness: "absent",
      witnessEvidenceCarried: carriesWitnessEvidence(bundle),
    };
  const name = (e: WitnessEntry): string => {
    // The entry's own members (#533).
    const at = `bundle:/checkpoint/witnesses/${e.index ?? -1}`;
    const url =
      e.url === undefined
        ? w.t("prov.witness.receipt-not-stated")
        : sourcedDerived(w, "quoted", [`${at}/ts_url`], quoted(e.url));
    return e.treeSize === undefined
      ? url
      : w.t("prov.witness.entry", {
          witness: url,
          size: sourcedDerived(
            w,
            "number",
            [`${at}/tree_size`],
            fmt(e.treeSize),
          ),
        });
  };
  const passed = entries.filter((e) => e.passed).map(name);
  const stated = entries.filter((e) => !e.passed).map(name);
  return {
    key: "witness",
    label,
    text: [
      ...(passed.length === 0
        ? []
        : [w.t("prov.witness.verified", { witnesses: passed.join("; ") })]),
      ...(stated.length === 0
        ? []
        : [w.t("prov.witness.stated", { witnesses: stated.join("; ") })]),
      ...besides,
      ...about,
    ].join(" "),
    brief: w.t(
      passed.length > 0
        ? stated.length === 0 && others.length === 0
          ? "prov.brief.witness.verified"
          : "prov.brief.witness.partly-checked"
        : others.length === 0
          ? "prov.brief.witness.stated"
          : "prov.brief.witness.mixed",
    ),
    state: others.length === 0 ? "stated" : "mixed",
    witness: status,
  };
}

/** "Verified by": the code that drew this page, and the producer the bundle names. */
export function verifierLine(
  bundle: unknown,
  /** The page's own build; `null` where a host's build states none. */
  build: ViewerBuild | null = VIEWER_BUILD,
  w: Words = DEFAULT_WORDS.lines,
): ProvenanceLine {
  const b = (field: string, text: string): string =>
    build === VIEWER_BUILD ? sourced(w, `build:${field}`, text) : text;
  const ran =
    build === null
      ? w.t("prov.verifier.ran.not-stated")
      : w.t(
          `prov.verifier.ran${build.cllVersion === undefined ? "" : ".cll"}`,
          {
            // This page's own build (viewer-build.ts) when it draws with it; a host's build has no source here.
            viewer: b("viewer", build.viewer),
            // A build with changes after its version is that version only
            // in name: the line says so rather than state the release.
            viewerVersion:
              build.unreleased === true
                ? `${build.viewerVersion} plus unreleased changes`
                : b("viewerVersion", build.viewerVersion),
            commit:
              build.commit === undefined
                ? w.t("prov.verifier.commit.not-stated")
                : b("commit", build.commit),
            verifier: b("verifier", build.verifier),
            verifierVersion: b("verifierVersion", build.verifierVersion),
            ...(build.cllVersion === undefined
              ? {}
              : { cll: b("cllVersion", build.cllVersion) }),
          },
        );
  const report =
    isObject(bundle) && isObject(bundle.verification)
      ? bundle.verification
      : undefined;
  const producer = asString(report?.producer);
  const version =
    asString(report?.version) ?? asString(report?.producer_version);
  const built =
    producer === undefined
      ? w.t("prov.verifier.built.not-stated")
      : w.t("prov.verifier.built", {
          producer: sourcedDerived(
            w,
            "quoted",
            ["bundle:/verification/producer"],
            quoted(producer),
          ),
          version:
            version === undefined
              ? w.t("prov.verifier.version.not-stated")
              : w.t("prov.verifier.version", {
                  version: sourcedDerived(
                    w,
                    "quoted",
                    [
                      asString(report?.version) !== undefined
                        ? "bundle:/verification/version"
                        : "bundle:/verification/producer_version",
                    ],
                    quoted(version),
                  ),
                }),
        });
  return {
    key: "verifier",
    label: w.t("prov.verifier.label"),
    text: w.t("prov.verifier.text", { ran, built }),
    brief: w.t(
      build === null
        ? "prov.brief.verifier.not-stated"
        : "prov.brief.verifier.stated",
    ),
    state: build === null ? "not-stated" : "stated",
  };
}

export async function provenanceLines(
  records: ReadonlyMap<string, CitedRecord>,
  claims: readonly ResultClaim[],
  bundle: unknown,
  verified: BundleVerificationResult,
  w: Words = DEFAULT_WORDS.lines,
  /** The card's rule for which claims these are (`all`: the Result's); a card that names none leaves its figures unsourced. */
  population?: string,
): Promise<ProvenanceLine[]> {
  return [
    judgeLine(
      await tallyJudges(records, claims),
      w,
      population === undefined ? undefined : claims,
      population,
    ),
    witnessLine(bundle, verified, w),
    verifierLine(bundle, VIEWER_BUILD, w),
  ];
}
