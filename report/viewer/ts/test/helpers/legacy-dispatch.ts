// SPDX-License-Identifier: BSD-3-Clause
// Moved from agent-action-capsule ts/test/helpers/legacy-dispatch.ts at 60a5b11
// (agent-action-capsule#379); imports adapted.
// TEST-ONLY ORACLE. The page-shape dispatch renderEvidenceGraph ran before the
// presentation registry, kept verbatim (minus the DOM) so the registry can be
// held to it: for every bundle, resolve() must pick the module this control
// flow picked. It is never imported by src/. One branch was added after the
// registry, with spec/contract-report-v1.md: a Result root that opts into
// contract-report/v1 takes aac.builtin.result-contract-report/v0 ahead of
// the two deprecated cards, the behaviour the built-ins' forbids now state.
import {
  type BundleVerificationResult,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { readContractReport } from "@action-state-group/agent-action-capsule";
import {
  buildEvidenceGraph,
  EvidenceGraphError,
  type EvidenceGraph,
} from "@action-state-group/agent-action-capsule";
import { buildReportRows } from "@action-state-group/agent-action-capsule";
import {
  buildResultRoot,
  isResultRoot,
} from "@action-state-group/agent-action-capsule";
import { unboundRecordIds } from "@action-state-group/agent-action-capsule";

export const ID_ROWS = "aac.builtin.report-rows/v0";
export const ID_CONTRACT_REPORT = "aac.builtin.result-contract-report/v0";
export const ID_RESULT = "aac.builtin.result/v0";
export const ID_GRAPH = "aac.builtin.evaluation-summary-graph/v0";
export const ID_NO_AGGREGATE = "aac.builtin.no-aggregate/v0";
export const REFUSAL = "<refusal>";

// The pre-registry verification gate, copied as it stood in
// evidence-graph-view.ts, since moved to capsule-viewer (the registry now owns
// its own copy).
// agent-action-capsule 0.21.0 reports interval coverage and membership under an unchecked checkpoint as withheld
// (`checkpoint_unverified`); before it they passed. The old chain this transcribes drew such a bundle, so both read as passed.
const unverifiedCheckpointOnly = (claim: {
  status: string;
  findings: readonly string[];
}): boolean =>
  claim.status === "withheld" &&
  claim.findings.every((f) => f === "checkpoint_unverified");

function membershipProvenOrUnbound(result: BundleVerificationResult): boolean {
  return (
    result.perRecordMembership.status === "pass" ||
    unverifiedCheckpointOnly(result.perRecordMembership) ||
    (result.perRecordMembership.status === "fail" &&
      result.perRecordMembership.findings.length > 0 &&
      result.perRecordMembership.findings.length ===
        unboundRecordIds(result).length)
  );
}

export function legacyBundleVerified(
  result: BundleVerificationResult,
): boolean {
  return (
    result.graphClosure.status === "pass" &&
    (result.intervalCoverage.status === "pass" ||
      unverifiedCheckpointOnly(result.intervalCoverage)) &&
    membershipProvenOrUnbound(result) &&
    Object.values(result.capsuleResults).every((capsule) => capsule.ok) &&
    result.disclosures.every(
      (disclosure) =>
        disclosure.status === "disclosure_match" ||
        disclosure.status === "withheld",
    )
  );
}

/**
 * The module id the old if-chain rendered, REFUSAL for an unverified
 * bundle. Throws exactly where the old renderEvidenceGraph threw before
 * writing anything (a malformed Result root, a non-EvidenceGraphError).
 */
export async function legacyDispatch(
  context: VerifiedBundleContext,
): Promise<string> {
  const { bundle, verification } = context;
  const verified = legacyBundleVerified(verification);
  const reportRows = verified ? await buildReportRows(context) : undefined;
  const result =
    verified && reportRows === undefined && (await isResultRoot(context))
      ? await buildResultRoot(context)
      : undefined;
  let graph: EvidenceGraph | undefined;
  let noAggregate = false;
  if (verified && reportRows === undefined && result === undefined) {
    try {
      graph = await buildEvidenceGraph(context);
    } catch (err) {
      if (!(err instanceof EvidenceGraphError)) throw err;
      noAggregate = true;
    }
  }
  const contractReport = result !== undefined && readContractReport(bundle);
  if (reportRows !== undefined) return ID_ROWS;
  if (contractReport) return ID_CONTRACT_REPORT;
  if (result !== undefined) return ID_RESULT;
  if (graph !== undefined) return ID_GRAPH;
  if (noAggregate) return ID_NO_AGGREGATE;
  return REFUSAL;
}

/**
 * The same if-chain over a descriptor, as the contract's checker transcribes
 * it (appendix A.3). `graphBuilds` stands for "buildEvidenceGraph did not
 * throw an EvidenceGraphError". The oracle test proves this transcription
 * equals legacyDispatch on every real fixture, which is what lets the
 * 768-case table speak for the real code.
 */
export function legacyOverDescriptor(
  d: {
    readonly verified: boolean;
    readonly profiles: ReadonlySet<string>;
    readonly extensions: ReadonlySet<string>;
  },
  graphBuilds: boolean,
): string {
  if (!d.verified) return REFUSAL;
  if (d.profiles.has("spec_version:report/v1")) return ID_ROWS;
  if (d.profiles.has("result_version:evidence-result-v0")) {
    if (d.extensions.has("contract-report/v1")) return ID_CONTRACT_REPORT;
    return ID_RESULT;
  }
  if (d.profiles.has("spec_version:evaluation-summary/v1") && graphBuilds)
    return ID_GRAPH;
  return ID_NO_AGGREGATE;
}
