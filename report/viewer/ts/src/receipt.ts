// SPDX-License-Identifier: Apache-2.0
/**
 * The receipt for a browser consumer (capsule-viewer#383, CV-TS): the
 * same receipt modules the Go package `receipt` ships to Go page builders,
 * built from the one source (go/receipt/receipt_core.js), for a page that
 * bundles them itself, such as a saved receipt page or an exchanges row.
 *
 * It verifies the bundle with agent-action-capsule's runtime, resolves it
 * among the receipt modules at the reader's audience, and draws the
 * receipt the module chose. It never draws a receipt the runtime did not
 * verify. The words are the receipt modules' own (the example English
 * pack), so a consumer carries no receipt words of its own.
 */
import { addRecordScope } from "./record-scope.js";
import { revealRecordsByHash } from "./report-levels.js";
import {
  buildVerifiedBundleContext,
  bundleDrawable,
  Sha256UnavailableError,
  VERIFICATION_BANNER_LINES,
  verificationBanner,
  type VerifiedBundleContext,
  type VerifiedBundleContextOptions,
} from "@action-state-group/agent-action-capsule";
import {
  PresentationRegistry,
  type PresentationHost,
  type PresentationModule,
} from "./presentation-registry.js";
import {
  dealSaleClaimUnmet,
  dealStandaloneReport,
  dealStandaloneReportFailures,
} from "./deal-standalone-report.js";
import {
  checkpointEarlierForm,
  checkpointNotChecked,
} from "./checkpoint-checked.js";
import {
  memberOptions,
  rememberCandidateKeys,
  snapshotCandidateKeys,
} from "./candidate-keys.js";
import { bundleVerified } from "@action-state-group/agent-action-capsule";
import { renderReceiptTechnicalDetails } from "./evidence-graph-view.js";
import { paymentPreimageCheck } from "./payment-preimage.js";
import {
  PROVIDER_RECEIPT,
  providerReceiptContext,
  verifierReportReading,
  withVerifierReport,
  type VerifierReading,
} from "./verifier-report.js";
import { RECEIPT_CORE, RECEIPT_MANIFESTS } from "./receipt-core.generated.js";
import { besideEarlierForm, selectionOnly } from "./receipt-selection.js";

/** The receipt kinds, as go/receipt names them. */
export const RECEIPT_KINDS = [
  "unilateral",
  "seller",
  "bilateral",
  "deal",
  "provider",
] as const;
export type ReceiptKind = (typeof RECEIPT_KINDS)[number];

/** What a receipt check found. */
export type ReceiptResult =
  /** Verified and drawn (or drawable) by `module`. */
  | {
      readonly kind: "checked";
      readonly module: string;
      /** A two-sided receipt both sides stamped. */
      readonly both: boolean;
      /**
       * The runtime's banner line for the state it reached. When the runtime
       * draws no not-checked list for an incomplete verdict, the line also
       * names what was not run (capsule-viewer#523), since a row or saved
       * page shows this line and no list.
       */
      readonly runtimeLine: string;
      /** Records in the bundle, and how many are tied to a signed checkpoint. */
      readonly records: { readonly total: number; readonly tied: number };
    }
  /** The bundle did not verify, or could not be read: do not rely on it. */
  | { readonly kind: "did_not_verify"; readonly line: string }
  /**
   * This page cannot check it, so renderReceipt() leaves its host empty:
   * this browser cannot verify (no SHA-256 or Ed25519), or, with `reason`
   * `report_rule`, the copy is an x-deal-v1 receipt whose report passes only
   * under its profile's own rule, which no page runs yet (#405); with
   * `downgraded`, the copy is an x-deal-v0 receipt that names no sealed
   * report to check its inline text against (#452).
   */
  | {
      readonly kind: "cannot_check";
      readonly reason?: "report_rule" | "downgraded";
    }
  /** Verified, but no receipt module draws it (not a deal receipt or a provider's own receipt). */
  | { readonly kind: "no_module" };

export interface ReceiptOptions {
  /** The reader's audience; default `keep`, the owner's own copy. */
  readonly audience?: string;
  /** Opened at this depth; default `L0`. */
  readonly depth?: "L0" | "L1" | "L2";
  /**
   * `report` when the receipt is carried in a report, `page` when it is
   * saved as a page for anyone to check (capsule-viewer#395): the owner's
   * copy then reads as a shared copy and never addresses the reader as its
   * owner. Left out, it is the owner's own copy.
   */
  readonly carrier?: "report" | "page";
  /**
   * capsulectl's own report of this bundle (`capsulectl deal verify
   * --bundle`), for an x-deal-v1 copy whose report no page can check itself
   * (#405). Read only when it is this bundle's: a pass draws the receipt,
   * saying capsulectl reported it and this page did not check it; a fail is
   * `did_not_verify`; any other report is ignored (verifier-report.ts).
   */
  readonly verifierReport?: unknown;
  /**
   * The reader's COSE_Key public keys for ML-DSA records. Without the key such
   * a record's signature reads not checked, never failed (#1066).
   */
  readonly candidateKeys?: VerifiedBundleContextOptions["candidateKeys"];
}

type Draw = (model: unknown, host: PresentationHost) => void | Promise<void>;

interface Core {
  createModule(kind: ReceiptKind, env: object): PresentationModule;
  shownRows(model: unknown): {
    term: string;
    status: string;
    shown: string;
    words: string;
  }[];
  WORDS: Record<string, string>;
  nameWitnesses(root: HTMLElement): void;
}
const core = RECEIPT_CORE as Core;

/** The receipt modules, each with the manifest go/receipt ships for it. */
export function receiptModules(): PresentationModule[] {
  return RECEIPT_KINDS.map((kind) => {
    const module = core.createModule(kind, {
      localTime: true,
      // A carried copy is verified with the keys its parent bundle was (#1428).
      memberContext: (
        bundle: unknown,
        _id: unknown,
        parent?: { bundle?: unknown },
      ) => buildVerifiedBundleContext(bundle, memberOptions(parent?.bundle)),
      reportCheck: dealStandaloneReport,
      // The x-deal-v0 receipts' settlement line checks each Lightning leg's proof (#383).
      preimageCheck: paymentPreimageCheck,
    });
    return {
      ...module,
      manifest: (RECEIPT_MANIFESTS as Record<string, unknown>)[
        kind
      ] as PresentationModule["manifest"],
    };
  });
}

/**
 * A composed/v1 block that failed, or a carried copy whose own completeness
 * claims failed. The runtime's page gate reads neither (the composed status
 * and each member's claims are reported apart), so the receipt check does.
 */
export function composedFailed(context: VerifiedBundleContext): boolean {
  return context.extensions.some((extension) => {
    const composed = (extension as { composed?: unknown }).composed as
      | {
          malformed?: boolean;
          status?: string;
          members?: readonly {
            bundle?: Record<string, { status?: string; findings?: unknown }>;
          }[];
        }
      | undefined;
    if (!composed) return false;
    if (composed.malformed || composed.status === "fail") return true;
    return (composed.members ?? []).some(
      (member) =>
        member.bundle !== undefined &&
        ["graphClosure", "intervalCoverage", "perRecordMembership"].some(
          (claim) => {
            const result = member.bundle?.[claim];
            if (result?.status !== "fail") return false;
            // A member whose membership claim fails only on records bound to no log position is Incomplete, as the page's
            // own side reads it (ops u357, #1551), not failed.
            return !(
              claim === "perRecordMembership" && onlyUnbound(result.findings)
            );
          },
        ),
    );
  });
}

// Sherlock2, #1534: why a checkpoint refused for the order of its claims did not verify. The library names the refusal
// (`checkpoint_claims_not_deterministic`); the viewer makes no order check of its own.
const CLAIMS_ORDER_LINE =
  "The signature holds, but the checkpoint's claims are not in deterministic CBOR order, as the format requires. Nothing here shows the content was changed after signing.";

/**
 * The checkpoint was refused only for its claims order. A failed record or producer signature, or any other finding on
 * the checkpoint, comes first: the sentence is then not said, as it would claim nothing changed.
 */
function claimsOrderOnly(context: VerifiedBundleContext): boolean {
  const claims = context.strict?.claims ?? [];
  const checkpoint = claims.find((c) => c.name === "checkpoint");
  return (
    checkpoint?.status === "fail" &&
    checkpoint.findings.includes("checkpoint_claims_not_deterministic") &&
    checkpoint.findings.every(
      (f) => f === "checkpoint_claims_not_deterministic",
    ) &&
    // A failed claim about the content comes first: a record or producer signature, the graph, a disclosure that does not
    // match its record. Interval coverage and membership fail with the checkpoint here (its certificate cannot be read), so
    // they are not among them.
    !claims.some(
      (c) =>
        c.status === "fail" &&
        ["records", "signatures", "graph_closure", "disclosures"].includes(
          c.name,
        ),
    )
  );
}

/** True when a claim's findings are all `membership_record_unbound:` ones, and there is at least one. */
function onlyUnbound(findings: unknown): boolean {
  return (
    Array.isArray(findings) &&
    findings.length > 0 &&
    findings.every(
      (f) =>
        typeof f === "string" && f.startsWith("membership_record_unbound:"),
    )
  );
}

type Verified = {
  /**
   * The copy's section names no sealed report and `deal verify` refuses it:
   * only the module's `downgraded` line may stand for it (#452).
   */
  readonly downgradedOnly: boolean;
  readonly context: VerifiedBundleContext;
  readonly runtimeLine: string;
  readonly records: { readonly total: number; readonly tied: number };
};

async function verified(
  bundle: unknown,
  given: ReceiptOptions["candidateKeys"],
): Promise<Verified | ReceiptResult> {
  const candidateKeys = snapshotCandidateKeys(given);
  const refused = {
    kind: "did_not_verify",
    line: VERIFICATION_BANNER_LINES.refused,
  } as const;
  let value: unknown = bundle;
  let context: VerifiedBundleContext;
  try {
    if (typeof bundle === "string") value = JSON.parse(bundle);
    context = await buildVerifiedBundleContext(
      value,
      candidateKeys === undefined ? {} : { candidateKeys },
    );
    rememberCandidateKeys(context.bundle, candidateKeys);
  } catch (error) {
    if (error instanceof Sha256UnavailableError)
      return { kind: "cannot_check" };
    return refused;
  }
  // No strict result: no Ed25519 here, so a producer-selected bundle
  // cannot be checked in this browser.
  if (context.strict === undefined) return { kind: "cannot_check" };
  const banner = verificationBanner(context, []);
  if (banner.state === "failed")
    return {
      kind: "did_not_verify",
      line: `${banner.line}${claimsOrderOnly(context) ? ` ${CLAIMS_ORDER_LINE}` : ""}`,
    };
  if (!bundleDrawable(context.verification) || composedFailed(context))
    return refused;
  // A deal copy whose standalone report fails the page's own check did not
  // verify, and says so, never as a receipt that is simply not there
  // (Sherlock2, #398 follow-up). A copy that names no sealed report is left
  // to the receipt module, which says that in its own words (#452).
  const failures = (await dealStandaloneReportFailures(value)) ?? [];
  const downgradedOnly = failures.length === 1 && failures[0] === "unnamed";
  if (failures.length > 0 && !downgradedOnly) return refused;
  // No receipt says a file with an unsupported sale section was checked.
  if (await dealSaleClaimUnmet(value)) return { kind: "cannot_check" };
  const records = (value as { records?: unknown }).records;
  const total = Array.isArray(records) ? records.length : 0;
  return {
    downgradedOnly,
    context,
    runtimeLine: runtimeLine(context, banner),
    // A record is tied to a signed checkpoint only where its signature was checked (#1398).
    records: {
      total,
      tied: checkpointNotChecked(context)
        ? 0
        : Math.max(0, total - banner.uncheckpointed),
    },
  };
}

/** Whether the bundle declares `completeness.closure_depth` 0: no link was followed. */
function closureNotFollowed(context: VerifiedBundleContext): boolean {
  const bundle: unknown = context.bundle;
  if (typeof bundle !== "object" || bundle === null) return false;
  const completeness = (bundle as { completeness?: unknown }).completeness;
  if (typeof completeness !== "object" || completeness === null) return false;
  return (completeness as { closure_depth?: unknown }).closure_depth === 0;
}

/**
 * The banner line, naming what was not run when the runtime's verdict is
 * incomplete and it draws no not-checked list (capsule-viewer#523). A
 * producer selection whose only unchecked claim is that nothing was left out
 * (a Mesh node's receipt) says so in Sherlock2's words; any other such
 * verdict carries the runtime's own sentence for it, as the full page's
 * banner detail does.
 */
function runtimeLine(
  context: VerifiedBundleContext,
  banner: ReturnType<typeof verificationBanner>,
): string {
  if (banner.line !== VERIFICATION_BANNER_LINES.incompleteNoList)
    return banner.line;
  const earlier = checkpointEarlierForm(context);
  if (selectionOnly(earlier ? besideEarlierForm(context) : context)) {
    // At closure_depth 0 no linked record was followed, so the closure check
    // is a second one not run (evidencebook#2502).
    const line = fill(
      closureNotFollowed(context)
        ? "row.page.not_run.selection_closure"
        : "row.page.not_run.selection",
    );
    // An earlier-form checkpoint is said after it, in its released sentence.
    return earlier ? `${line} ${fill("verify.earlier_form.why")}` : line;
  }
  return banner.detail === ""
    ? banner.line
    : `${banner.line}. ${banner.detail}`;
}

type Found =
  | { readonly result: ReceiptResult }
  | (Verified & {
      /** capsulectl's passing report of this copy, or null. */
      readonly reading: VerifierReading | null;
      readonly module: PresentationModule;
      readonly model: unknown;
    });

async function resolved(
  bundle: unknown,
  audience: string,
  verifierReport?: unknown,
  candidateKeys?: ReceiptOptions["candidateKeys"],
): Promise<Found> {
  const found = await verified(bundle, candidateKeys);
  if ("kind" in found) return { result: found };
  let checked = found;
  let passing: VerifierReading | null = null;
  // capsulectl's report is relied on only for a bundle whose own checks all passed, as the page does (evidence-graph-view.ts
  // drawVerifiedContext): a bundle with an unchecked checkpoint is shown as the page's own incomplete finding.
  if (
    verifierReport !== undefined &&
    bundleVerified(checked.context.verification)
  ) {
    const reading = await verifierReportReading(
      checked.context,
      verifierReport,
    );
    if (reading?.kind === "fail")
      return {
        result: {
          kind: "did_not_verify",
          line: VERIFICATION_BANNER_LINES.refused,
        },
      };
    if (reading?.kind === "pass") passing = reading;
    if (reading?.kind === "pass")
      checked = {
        ...checked,
        context: withVerifierReport(checked.context, reading),
      };
  }
  const registry = new PresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const resolution = await registry.resolve(checked.context, audience, "html");
  const refusedResult: Found = {
    result: { kind: "did_not_verify", line: VERIFICATION_BANNER_LINES.refused },
  };
  if (resolution.kind !== "module")
    return checked.downgradedOnly
      ? refusedResult
      : { result: { kind: "no_module" } };
  // The registry's canRender built the model once already; building it again
  // costs a second pass over a two-sided receipt's carried copies, which the
  // modules' contract (canRender, then buildModel) asks for.
  // The provider receipt's model reads the page's own countersignature classification (#832), as on a page.
  const model = await resolution.module.buildModel(
    resolution.module.manifest.id === PROVIDER_RECEIPT
      ? await providerReceiptContext(checked.context)
      : checked.context,
  );
  if (
    checked.downgradedOnly &&
    (model as { reason?: unknown } | null)?.reason !== "downgraded"
  )
    return refusedResult;
  return { ...checked, reading: passing, module: resolution.module, model };
}

const bothSides = (model: unknown): boolean =>
  typeof model === "object" &&
  model !== null &&
  (model as { case?: unknown }).case === "both";

function result(found: Found): ReceiptResult {
  if ("result" in found) return found.result;
  const model = found.model as { cannot_check?: unknown; reason?: unknown };
  if (
    typeof model === "object" &&
    model !== null &&
    model.cannot_check === true
  )
    return model.reason === "report_rule" || model.reason === "downgraded"
      ? { kind: "cannot_check", reason: model.reason }
      : { kind: "cannot_check" };
  return {
    kind: "checked",
    module: found.module.manifest.id,
    both: bothSides(found.model),
    runtimeLine: found.runtimeLine,
    records: found.records,
  };
}

/** Check a receipt bundle (its JSON text, or the parsed value) without drawing it. */
export async function checkReceipt(
  bundle: unknown,
  options: ReceiptOptions = {},
): Promise<ReceiptResult> {
  return result(
    await resolved(
      bundle,
      options.audience ?? "keep",
      options.verifierReport,
      options.candidateKeys,
    ),
  );
}

/**
 * What a host that prints the receipt needs (capsule-viewer#845): the page's own result, the model `buildModel` built (the
 * one the page draws from, never sealed), and for a deal receipt each term's status as the page shows it with its words.
 * Nothing here the page does not show; a host prints it and decides nothing. `model` is null when no receipt was drawn.
 */
export interface ReceiptModelOutput {
  readonly result: ReceiptResult;
  readonly model: unknown;
  readonly rows: readonly {
    readonly term: string;
    readonly status: string;
    readonly shown: string;
    readonly words: string;
  }[];
}

/** Check a receipt bundle and return its model as JSON-able data, for a host that prints the receipt. */
export async function receiptModel(
  bundle: unknown,
  options: ReceiptOptions = {},
): Promise<ReceiptModelOutput> {
  const found = await resolved(
    bundle,
    options.audience ?? "keep",
    options.verifierReport,
    options.candidateKeys,
  );
  const done = result(found);
  if (done.kind !== "checked" || "result" in found)
    return { result: done, model: null, rows: [] };
  return {
    result: done,
    model: found.model,
    rows: core.shownRows(found.model),
  };
}

/**
 * Draw a receipt bundle into `host`: its children are replaced by the L0, L1
 * and L2 regions of the receipt, or emptied when the result is not
 * `checked`, so a host drawn into before never keeps an earlier receipt.
 */
export async function renderReceipt(
  bundle: unknown,
  host: HTMLElement,
  options: ReceiptOptions = {},
): Promise<ReceiptResult> {
  const found = await resolved(
    bundle,
    options.audience ?? "keep",
    options.verifierReport,
    options.candidateKeys,
  );
  if (options.carrier === "report" || options.carrier === "page")
    host.setAttribute("data-receipt-carrier", options.carrier);
  else host.removeAttribute("data-receipt-carrier");
  // Not checked: nothing is drawn. For a copy this page can't check (an
  // x-deal-v1 report, #405) the line is the page lines' (receiptPageLines),
  // said once there.
  const done = result(found);
  if (done.kind !== "checked" || "result" in found) {
    host.replaceChildren();
    addRecordScope(host);
    return done;
  }
  const doc = host.ownerDocument;
  const region = (name: string): HTMLElement => {
    const node = doc.createElement("div");
    node.dataset.region = name;
    return node;
  };
  const regions = { L0: region("L0"), L1: region("L1"), L2: region("L2") };
  host.replaceChildren(regions.L0, regions.L1, regions.L2);
  // The receipt modules draw from the model and the host alone; they take
  // no core services and set no chrome class.
  await (found.module.render as unknown as Draw)(found.model, {
    ...regions,
    depth: options.depth ?? "L0",
    setChromeClass: () => undefined,
  });
  // The deal receipt's Technical details, as the full page draws them (#693).
  await renderReceiptTechnicalDetails(
    host,
    found.context,
    found.module,
    found.reading,
    options.depth ?? "L0",
  );
  // A receipt drawn on its own is its own page: the witness's name is decided
  // over it once, in L0, L1, L2 order (#607).
  core.nameWitnesses(host);
  // Another receipt in this document may hold the same records (#1152).
  // The page may be open at an address this receipt has only now.
  addRecordScope(host);
  revealRecordsByHash(host.ownerDocument);
  return done;
}

// The words as plain text: a command the pack marks with backticks, which a
// receipt page draws as code, loses only the backticks here, since callers
// draw these strings as text (Sherlock2 on capsule-viewer#454).
const fill = (
  key: string,
  values: Record<string, string | number> = {},
): string =>
  (core.WORDS[key] ?? `[${key}]`)
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\{(\w+)\}/g, (_, name: string) => String(values[name]));

/**
 * The one-line label an exchanges row shows for a result, in the receipt
 * modules' words; null where the result has no label. It is for the owner's
 * own row only, never for a receipt carried in a report: its words address
 * the owner (Sherlock2, #387).
 */
export function receiptLabel(
  result: ReceiptResult | { kind: "no_record" },
): string | null {
  const key =
    result.kind === "checked"
      ? result.both
        ? "row.both"
        : "row.one_sided"
      : result.kind === "no_record"
        ? "row.none"
        : result.kind === "cannot_check"
          ? result.reason === "report_rule"
            ? "row.cannot_check.report_rule.row"
            : result.reason === "downgraded"
              ? "row.cannot_check.downgraded.row"
              : "row.cannot_check"
          : result.kind === "did_not_verify"
            ? "row.did_not_verify"
            : null;
  return key === null ? null : fill(key);
}

/**
 * The lines a saved receipt page shows above the receipt, and their tone:
 * `ok` only for a receipt both sides stamped, `warn` for one side's own
 * receipt, `bad` for one not checked or not verified. Null for `no_module`.
 * With `carrier: "page"` (a node's receipt saved as a page for anyone to
 * check), the label never addresses the reader as the owner: one side's own
 * receipt is "this node's receipt only" (capsule-viewer#395). A report draws
 * no page lines, so it takes no carrier here.
 */
export function receiptPageLines(
  result: ReceiptResult,
  options: { readonly carrier?: "page" } = {},
): { tone: "ok" | "warn" | "bad"; lines: string[] } | null {
  switch (result.kind) {
    case "checked":
      return {
        tone: result.both ? "ok" : "warn",
        lines: [
          fill("row.page.receipt", {
            label:
              options.carrier === "page" && !result.both
                ? fill("row.one_sided.page")
                : (receiptLabel(result) ?? ""),
          }),
          fill("row.page.records_tied", result.records),
          result.runtimeLine,
        ],
      };
    case "cannot_check":
      return {
        tone: "bad",
        lines: [
          result.reason === "report_rule"
            ? `${fill("row.cannot_check.report_rule")} ${fill("row.cannot_check.report_rule_pointer")}`
            : result.reason === "downgraded"
              ? fill("row.cannot_check.downgraded")
              : `${fill("row.cannot_check")}. ${fill("row.cannot_check_pointer")}`,
          ...(result.reason === "downgraded"
            ? [fill("row.cannot_check.downgraded_verdict")]
            : []),
        ],
      };
    case "did_not_verify":
      return {
        tone: "bad",
        lines: [`${fill("row.did_not_verify")}.`, result.line],
      };
    default:
      return null;
  }
}
