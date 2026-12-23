// SPDX-License-Identifier: BSD-3-Clause

// The options a host passes beside the audience and wording when it builds an
// html or embedded page (capsule-viewer#846): the deal receipts it carries,
// its own re-check command and verifier report, and whose copy the page is.
// They are the TypeScript twin of the members of Go's emitter.OfflineOptions of
// the same names (not CaseDays, which only Go's builder carries), checked the same way (go/emitter/presentation.go checkReceipts,
// checkSettings, verifierReportValue) and written into the page's options the
// same way (renderOptions), so both builders write the same page.

import { jcs } from "@action-state-group/agent-action-capsule";
import {
  UNSEALED_REASONS,
  type UnsealedReason,
} from "./generic-report-view.js";

/** The host members of the build options, named as Go's OfflineOptions names them. */
export interface HostPageOptions {
  /**
   * The deal receipts the page carries, by deal id: each deal's receipt
   * bundle as the JSON text the node served, kept exactly as given. Giving
   * any of `receipts`, `receiptsWithheld`, `receiptsNotClosed` or
   * `receiptsUnsealed`, even
   * empty, marks the page as a deal report.
   */
  readonly receipts?: Readonly<Record<string, string>>;
  /** Deal ids whose receipt the holder's disclosure policy keeps off the page on purpose. */
  readonly receiptsWithheld?: readonly string[];
  /** Deal ids that had no settlement or delivery when the page was built. */
  readonly receiptsNotClosed?: readonly string[];
  /** Deals the node sealed no deal for, so no receipt can exist, by deal id, each with why where the records show it or "" (evidencebook#2481). */
  readonly receiptsUnsealed?: Readonly<Record<string, UnsealedReason | "">>;
  /** Each claim's deal, by claim id, as the page's builder decided it; refused without a receipt option. */
  readonly receiptDeals?: Readonly<Record<string, string>>;
  /** The host's own re-check command, as plain text, shown in the "For checkers" section; "" shows none. */
  readonly verifierHint?: string;
  /** The exact command that checks the file outside the page, shown when the viewer cannot verify it; "" shows none. */
  readonly verifyCommand?: string;
  /**
   * The host's own verifier report of this bundle (for example capsulectl's
   * `capsule-cli-result/v1`) as a parsed JSON value whose numbers are
   * integers. The page reads it only when it is this bundle's, and shows it
   * as the verifier's report, never as a check the page made.
   */
  readonly verifierReport?: unknown;
  /** `"shared"` for a copy its builder made to send (times read in UTC), `"private"` or omitted for the holder's own. */
  readonly trustCopy?: "private" | "shared" | "";
}

/** A `__proto__` member at any depth: the page reads its options as an object literal, where that name sets the prototype. */
function hasProtoMember(value: unknown): boolean {
  if (typeof value !== "object" || value === null) return false;
  if (Array.isArray(value)) return value.some(hasProtoMember);
  return Object.keys(value).some(
    (name) =>
      name === "__proto__" ||
      hasProtoMember((value as Record<string, unknown>)[name]),
  );
}

/** The member names, for a packaging that cannot carry them to refuse them. */
export const HOST_PAGE_OPTION_NAMES = [
  "receipts",
  "receiptsWithheld",
  "receiptsNotClosed",
  "receiptsUnsealed",
  "receiptDeals",
  "verifierHint",
  "verifyCommand",
  "verifierReport",
  "trustCopy",
] as const;

/** Which of the host members were given (a refused packaging names them). */
export function givenHostOptions(options: HostPageOptions): string[] {
  return HOST_PAGE_OPTION_NAMES.filter((name) => {
    const value = options[name];
    return name === "verifierHint" ||
      name === "verifyCommand" ||
      name === "trustCopy"
      ? value !== undefined && value !== ""
      : value !== undefined;
  });
}

const isId = (id: string): boolean => id !== "" && id !== "__proto__";

/**
 * Check the host members and return the members the page's options carry,
 * or throw `fail(message)`. Mirrors Go: an empty or `__proto__` id is
 * refused (the page reads its options as an object literal), a deal id is in
 * at most one of the three receipt lists and once, each receipt text is
 * JSON, deals need a receipt option, and the trust copy is private or shared.
 */
export function hostRenderOptions(
  options: HostPageOptions,
  fail: (message: string) => never,
): Record<string, unknown> {
  const {
    receipts,
    receiptsWithheld,
    receiptsNotClosed,
    receiptsUnsealed,
    receiptDeals,
  } = options;
  if (
    receiptDeals !== undefined &&
    receipts === undefined &&
    receiptsWithheld === undefined &&
    receiptsNotClosed === undefined &&
    receiptsUnsealed === undefined
  )
    fail("receipt deals are given for a page that carries no receipts");
  const dealId = (deal: string): void => {
    if (!isId(deal))
      fail(`receipt deal id ${JSON.stringify(deal)} is empty or __proto__`);
  };
  for (const [claim, deal] of Object.entries(receiptDeals ?? {})) {
    if (!isId(claim))
      fail(
        `receipt deals: claim id ${JSON.stringify(claim)} is empty or __proto__`,
      );
    dealId(deal);
  }
  // A list, the form before reasons, would read as deals "0", "1", …
  if (
    receiptsUnsealed !== undefined &&
    (receiptsUnsealed === null ||
      typeof receiptsUnsealed !== "object" ||
      Array.isArray(receiptsUnsealed))
  )
    fail("receipts unsealed is not an object of deal id to reason");
  const seen = new Set<string>();
  for (const list of [
    receiptsWithheld ?? [],
    receiptsNotClosed ?? [],
    Object.keys(receiptsUnsealed ?? {}),
  ])
    for (const deal of list) {
      dealId(deal);
      if (
        seen.has(deal) ||
        (receipts !== undefined && Object.hasOwn(receipts, deal))
      )
        fail(
          `receipt for deal ${JSON.stringify(deal)} is given more than once (carried, withheld, not closed or unsealed)`,
        );
      seen.add(deal);
    }
  for (const [deal, reason] of Object.entries(receiptsUnsealed ?? {}))
    if (reason !== "" && !UNSEALED_REASONS.includes(reason))
      fail(
        `receipt for deal ${JSON.stringify(deal)}: ${JSON.stringify(reason)} is not a reason a deal is unsealed`,
      );
  for (const [deal, text] of Object.entries(receipts ?? {})) {
    dealId(deal);
    try {
      JSON.parse(text);
    } catch {
      fail(`receipt for deal ${JSON.stringify(deal)} is not JSON`);
    }
  }
  if (
    options.trustCopy !== undefined &&
    options.trustCopy !== "" &&
    options.trustCopy !== "private" &&
    options.trustCopy !== "shared"
  )
    fail("trust copy is not private or shared");
  if (options.verifierReport !== undefined) {
    try {
      jcs(options.verifierReport);
    } catch (e) {
      fail(
        `verifier report cannot be carried: ${e instanceof Error ? e.message : String(e)}; no page is written`,
      );
    }
    if (hasProtoMember(options.verifierReport))
      fail(
        `verifier report has a member named "__proto__", which the page's options would read as a prototype; no page is written`,
      );
  }

  const out: Record<string, unknown> = {};
  if (
    receipts !== undefined ||
    receiptsWithheld !== undefined ||
    receiptsNotClosed !== undefined ||
    receiptsUnsealed !== undefined
  ) {
    const carried: Record<string, unknown> = {};
    for (const [deal, text] of Object.entries(receipts ?? {}))
      carried[deal] = text;
    for (const deal of receiptsWithheld ?? []) carried[deal] = null;
    for (const deal of receiptsNotClosed ?? [])
      carried[deal] = { state: "not-closed" };
    for (const [deal, reason] of Object.entries(receiptsUnsealed ?? {}))
      carried[deal] =
        reason === "" ? { state: "unsealed" } : { state: "unsealed", reason };
    out["receipts"] = carried;
  }
  if (receiptDeals !== undefined) out["receiptDeals"] = { ...receiptDeals };
  if (options.verifierHint !== undefined && options.verifierHint !== "")
    out["verifierHint"] = options.verifierHint;
  if (options.verifyCommand !== undefined && options.verifyCommand !== "")
    out["verifyCommand"] = options.verifyCommand;
  if (options.verifierReport !== undefined)
    out["verifierReport"] = options.verifierReport;
  if (options.trustCopy !== undefined && options.trustCopy !== "")
    out["trust"] = { copy: options.trustCopy };
  return out;
}
