// SPDX-License-Identifier: BSD-3-Clause

// Why a claim could not be checked, when a value caused it (actionstate#2110):
// the producer's `x-not-evaluable` member {kind, field, record?, path?}, which
// the pinned Result reader drops, read from the verified Result document. The
// member never carries the value. The value is shown only from the payload of
// the record it names, and only when this copy discloses it.

import type {
  CitedRecord,
  ResultClaim,
  ResultRoot,
} from "@action-state-group/agent-action-capsule";

import { signedEvidence } from "./case-nested.js";
import type { Words } from "./contract-report-wording.js";
import { tagSource } from "./report-legend.js";
import { withheldMark } from "./report-levels.js";

type Obj = Record<string, unknown>;

const MAX_VALUE = 200;

type Unusable =
  | { readonly say: "zero" | "unknown" | "absent"; readonly field: string }
  | { readonly say: "shown"; readonly field: string; readonly value: string };

const found = new WeakMap<ResultClaim, Unusable>();

const isObj = (v: unknown): v is Obj =>
  typeof v === "object" && v !== null && !Array.isArray(v);

/** The record's own sealed input: an evidence-book record's `agentInput` is the book's header, never read. */
function sealedInput(
  record: CitedRecord,
): CitedRecord["agentInput"] | undefined {
  if (record.carriedInput !== undefined) return record.carriedInput;
  const { payload } = record.agentInput;
  return isObj(payload) && payload.record_type === "published_capsule"
    ? undefined
    : record.agentInput;
}

/** `path` walked as the producer walks it: members of plain objects only. */
function valueAt(payload: unknown, path: string): string | undefined {
  let at = payload;
  for (const part of path.split(".")) {
    if (!isObj(at) || !Object.hasOwn(at, part)) return undefined;
    at = at[part];
  }
  if (!["string", "number", "boolean"].includes(typeof at)) return undefined;
  const text = String(at);
  const points = [...text];
  return points.length > MAX_VALUE
    ? `${points.slice(0, MAX_VALUE).join("")}…`
    : text;
}

function unusable(
  claim: ResultClaim,
  member: unknown,
  result: ResultRoot,
): Unusable | undefined {
  if (!isObj(member)) return undefined;
  const { kind, field, record, path } = member;
  if (typeof field !== "string" || field === "") return undefined;
  // `path` may be empty: the producer writes a member named "" that way.
  if (record !== undefined && (typeof record !== "string" || record === ""))
    return undefined;
  if (path !== undefined && typeof path !== "string") return undefined;
  if (kind === "zero_divisor") return { say: "zero", field };
  if (kind !== "unusable_value") return undefined;
  const unknown: Unusable = { say: "unknown", field };
  if (
    typeof record !== "string" ||
    typeof path !== "string" ||
    !signedEvidence(claim).some((e) => e.digest === record)
  )
    return unknown;
  const cited = result.records.get(record);
  const input = cited === undefined ? undefined : sealedInput(cited);
  // A case set's claim cites a case_bundle record. Its own header is what says so, never a payload
  // it carries; the record is disclosed while the case's payloads are left out of it, and no path of
  // the case is a path of the header.
  const header =
    cited?.agentInput.state === "disclosed" && isObj(cited.agentInput.payload)
      ? cited.agentInput.payload
      : {};
  if (header.record_type === "case_bundle")
    return isObj(header.statement) && header.statement.payloads === "none"
      ? { say: "absent", field }
      : unknown;
  if (input === undefined) return unknown;
  if (input.state === "withheld") return { say: "absent", field };
  if (input.state !== "disclosed") return unknown;
  const value = valueAt(input.payload, path);
  return value === undefined ? unknown : { say: "shown", field, value };
}

/** Reads `x-not-evaluable` of each not_evaluable claim of `result` from its verified `document`. */
export function markUnusableValues(
  result: ResultRoot,
  document: Obj | undefined,
): void {
  const claims = document?.claims;
  if (!Array.isArray(claims)) return;
  const members = new Map(
    claims
      .filter(isObj)
      .map((claim) => [claim.id, claim["x-not-evaluable"]] as const),
  );
  for (const claim of result.claims) {
    if (claim.failed || claim.verdict !== "not_evaluable") continue;
    const read = unusable(claim, members.get(claim.id), result);
    if (read !== undefined) found.set(claim, read);
  }
}

/** The claim's line, or nothing: a withheld claim keeps its own sentence. */
export function unusableLine(claim: ResultClaim, w: Words): HTMLElement[] {
  const read = found.get(claim);
  if (read === undefined || withheldMark(claim, w) !== undefined) return [];
  const line = tagSource(
    document.createElement("p"),
    "core",
  ) as HTMLParagraphElement;
  line.className = "rreason";
  line.dataset.unusable = read.say;
  // A later claim's line shows under its readiness label, as its reason does.
  if (claim.later) line.append(w.t("generic.later.readiness"), " ");
  line.append(
    w.t(`generic.unusable.${read.say}`, {
      field: read.field,
      ...(read.say === "shown" ? { value: read.value } : {}),
    }),
  );
  return [line];
}
