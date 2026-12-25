// SPDX-License-Identifier: BSD-3-Clause
// actionstate#2566: a bundle carries no ML-DSA public key, so a page over
// ML-DSA records says whose key it checked with and lets a reader load their
// own. A key counts only for records whose signed kid names it.
import {
  buildVerifiedBundleContext,
  parseCoseKey,
  UNVERIFIED_BUNDLE_REFUSAL,
  VERIFICATION_BANNER_LINES,
  type VerificationBanner,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { mldsaName, readEnvelope } from "./record-page.js";
import PACK from "./wording/ml-dsa.en.json" with { type: "json" };

export type ReaderKey = ReturnType<typeof parseCoseKey>;

const ENTRIES = PACK.entries;
const WORDS = {
  page: ENTRIES["reader-key.page"],
  reader: ENTRIES["reader-key.reader"],
  load: ENTRIES["reader-key.load"],
  unreadable: ENTRIES["reader-key.unreadable"],
  readerMany: ENTRIES["reader-key.reader.many"],
  pageMany: ENTRIES["reader-key.page.many"],
  ed25519: ENTRIES["reader-key.ed25519"],
  otherSide: ENTRIES["reader-key.other-side"],
  otherSideOne: ENTRIES["reader-key.other-side.one"],
  otherSideMatched: ENTRIES["reader-key.other-side.matched"],
  otherSideMatchedPage: ENTRIES["reader-key.other-side.matched.page"],
  otherSideFailed: ENTRIES["reader-key.other-side.failed"],
  notShownListed: ENTRIES["reader-key.not-shown.listed"],
  unmatched: ENTRIES["reader-key.unmatched"],
  unmatchedWithPageKeys: ENTRIES["reader-key.unmatched.page-keys"],
} as const;

interface Counted {
  /** ML-DSA records, how many of their signatures passed, and by kid. */
  total: number;
  passed: number;
  kids: (string | undefined)[];
  /** ML-DSA records left unchecked because the key they name was not given. */
  missing: number;
  /** Entries with no signature to check: no `signature` and no `key_id`, or not a record at all. */
  unsigned: number;
  /** Signatures, of any algorithm, that did not verify. */
  invalid: number;
  /** Other signed (Ed25519) records, and how many of those passed. */
  others: number;
  othersPassed: number;
}

/**
 * The verifier's own verdict on each record the bundle lists, kept or refused;
 * undefined where the verdicts cannot be set beside their records.
 */
function count(context: VerifiedBundleContext): Counted | undefined {
  const counted: Counted = {
    total: 0,
    passed: 0,
    kids: [],
    missing: 0,
    unsigned: 0,
    invalid: 0,
    others: 0,
    othersPassed: 0,
  };
  const listed = (context.bundle as { records?: unknown }).records;
  if (!Array.isArray(listed)) return undefined;
  // The verifier gives no result for an entry that is not an object. Any entry
  // kept here that it skipped leaves the two lengths apart.
  const records = listed.filter(
    (entry) =>
      typeof entry === "object" && entry !== null && !Array.isArray(entry),
  );
  if (context.strict && records.length !== context.strict.records.length)
    return undefined;
  counted.unsigned = listed.length - records.length;
  (context.strict?.records ?? []).forEach((record, index) => {
    if (record.signature === "unclaimed") {
      counted.unsigned += 1;
      return;
    }
    const hex = (records[index] as { signature?: unknown } | undefined)
      ?.signature;
    const passed = record.signature === "authored" ? 1 : 0;
    if (record.signature === "invalid") counted.invalid += 1;
    if (typeof hex !== "string" || mldsaName(hex) === undefined) {
      counted.others += 1;
      counted.othersPassed += passed;
      return;
    }
    counted.total += 1;
    counted.passed += passed;
    counted.kids.push(readEnvelope(hex)?.kid);
    // `kid` is set only where no key given resolved it: a runtime without
    // ML-DSA leaves a signature unchecked for another reason.
    if (record.signature === "unchecked" && record.kid !== undefined)
      counted.missing += 1;
  });
  return counted;
}

/** The other side's records a deal copy carries beside its own (x-deal-v1), verified with the same keys. */
async function otherSide(
  context: VerifiedBundleContext,
  keys: ReaderKey[] | undefined,
): Promise<Counted | "unreadable" | undefined> {
  const part = (
    context.bundle as {
      extensions?: Record<string, { bundle?: unknown } | null | undefined>;
    }
  ).extensions?.["x-deal-v1-counterparty-half"];
  if (part === undefined) return undefined;
  // A part that names no bundle cannot be read.
  const half = part?.bundle;
  if (half === undefined) return "unreadable";
  try {
    return (
      count(
        await buildVerifiedBundleContext(
          half,
          keys === undefined ? {} : { candidateKeys: keys },
        ),
      ) ?? "unreadable"
    );
  } catch {
    return "unreadable";
  }
}

export type OtherSide = "passed" | "failed" | "unchecked";

/**
 * What the other side's signatures add to the page's own checks: "failed" where
 * one does not verify (or the part cannot be read), "unchecked" where one was
 * not checked or a record carries none, or the part holds no record (it is
 * under no checkpoint of this page's, so only a signature holds a record of it
 * to what was sealed), "passed" where all were, undefined where there is no part.
 */
export async function otherSideSignatures(
  context: VerifiedBundleContext,
  keys: ReaderKey[] | undefined,
): Promise<OtherSide | undefined> {
  const half = await otherSide(context, keys);
  if (half === undefined) return undefined;
  if (half === "unreadable" || half.invalid > 0) return "failed";
  if (
    half.unsigned > 0 ||
    half.total + half.others === 0 ||
    half.passed < half.total ||
    half.othersPassed < half.others
  )
    return "unchecked";
  return "passed";
}

/**
 * The banner with the other side's signatures counted: never better than the
 * page's own checks. Used by the page and by the static builder.
 */
export function withOtherSide(
  banner: VerificationBanner,
  other: OtherSide | undefined,
): VerificationBanner {
  if (other === undefined || other === "passed" || banner.state === "failed")
    return banner;
  return other === "failed"
    ? {
        ...banner,
        state: "failed",
        verdict: "invalid",
        line: VERIFICATION_BANNER_LINES.refused,
        detail: "",
        refusal: UNVERIFIED_BUNDLE_REFUSAL,
      }
    : {
        ...banner,
        state: "incomplete",
        verdict: "incomplete",
        line: VERIFICATION_BANNER_LINES.incomplete,
      };
}

/** The algorithms the bundle's record signatures name, checked or not. */
export function signedWith(bundle: unknown): "ed25519" | "mldsa" | "mixed" {
  const records = (bundle as { records?: unknown } | null | undefined)?.records;
  let mldsa = 0;
  let others = 0;
  for (const record of Array.isArray(records) ? records : []) {
    const hex = (record as { signature?: unknown } | null)?.signature;
    if (typeof hex !== "string") continue;
    if (mldsaName(hex) === undefined) others += 1;
    else mldsa += 1;
  }
  return mldsa === 0 ? "ed25519" : others === 0 ? "mldsa" : "mixed";
}

/** A COSE_Key file, its hex, or a JSON file with a `cose_key` member (a store's record-key.json). */
export function readKeyFile(bytes: Uint8Array): ReaderKey | undefined {
  let text = new TextDecoder().decode(bytes).trim();
  try {
    if (text.startsWith("{"))
      text = String((JSON.parse(text) as { cose_key?: unknown }).cose_key);
    const key = parseCoseKey(
      /^(?:[0-9a-fA-F]{2})+$/u.test(text)
        ? Uint8Array.from(text.match(/../gu)!, (pair) => parseInt(pair, 16))
        : bytes,
    );
    return key.alg === -49 || key.alg === -50 ? key : undefined;
  } catch {
    return undefined;
  }
}

/** The line for the other side's unchecked signatures, `unchecked` of its `records`. */
export function otherSideLine(unchecked: number, records: number): string {
  return records === 1
    ? WORDS.otherSideOne
    : WORDS.otherSide
        .replace("{n}", String(unchecked))
        .replace("{total}", String(records));
}

/**
 * The line saying which side the keys matched: the `records` of that side, all
 * naming `signers` keys, checked with the reader's keys or the page maker's.
 */
export function matchedLine(
  side: "listed" | "other-side",
  records: number,
  signers: number,
  reader: boolean,
): string {
  const page = reader ? "" : ".page";
  if (records === 1)
    return ENTRIES[`reader-key.${side}.matched${page}` as const];
  const one = signers === 1 ? ".one-key" : "";
  return ENTRIES[
    `reader-key.${side}.matched.many${page}${one}` as const
  ].replace("{total}", String(records));
}

/**
 * On a drawn page over ML-DSA records: beside the verdict, what a passed check
 * under this key shows (or that the loaded key names no record), and the
 * reader's control. A partly checked page keeps only its own "did not check"
 * line.
 */
export async function addReaderKeyControl(
  context: VerifiedBundleContext,
  root: HTMLElement,
  source: "page" | "reader" | undefined,
  pageHadKeys: boolean,
  keys: ReaderKey[] | undefined,
  /** Absent on a page that runs no script: it takes no key. */
  redraw: ((keys: ReaderKey[]) => Promise<void>) | undefined,
): Promise<void> {
  // Another render may take the root while the other side is verified.
  const drawn = root.firstElementChild;
  root.querySelectorAll("[data-reader-key]").forEach((node) => node.remove());
  const own = count(context);
  if (own === undefined) return;
  const half = await otherSide(context, keys);
  const theirs = half === "unreadable" ? undefined : half;
  if (root.firstElementChild !== drawn) return;
  const total = own.total + (theirs?.total ?? 0);
  const passed = own.passed + (theirs?.passed ?? 0);
  if (total === 0) return;
  const signers = new Set([...own.kids, ...(theirs?.kids ?? [])]).size;
  const others = own.others + (theirs?.others ?? 0);
  const ed25519Passed =
    others > 0 && others === own.othersPassed + (theirs?.othersPassed ?? 0);
  const box = document.createElement("section");
  box.dataset.readerKey = source ?? "none";
  // Over a receipt, the note and its button keep the receipt card's column.
  const receipt = root.querySelector("[data-receipt-module]") !== null;
  if (receipt) {
    box.style.width = "100%";
    box.style.maxWidth = "37.5rem";
    box.style.marginInline = "auto";
  }
  const words =
    source !== undefined &&
    passed === total &&
    half !== "unreadable" &&
    // never a match beside a page that did not verify
    root.querySelector("[data-refusal]") === null
      ? signers > 1
        ? source === "reader"
          ? WORDS.readerMany
          : WORDS.pageMany
        : WORDS[source]
      : source === "reader" &&
          // every one names a key that was not loaded
          own.missing + (theirs?.missing ?? 0) === total
        ? pageHadKeys
          ? WORDS.unmatchedWithPageKeys
          : WORDS.unmatched
        : undefined;
  if (words !== undefined) {
    const note = document.createElement("p");
    note.textContent = words;
    box.append(note);
    // Beside a match only: Ed25519 has the same limit.
    if (ed25519Passed && passed === total && source !== undefined) {
      const also = document.createElement("p");
      also.textContent = WORDS.ed25519;
      box.append(also);
    }
  }
  // The page's own "did not check" line covers its own records only.
  const say = (kind: string, text: string): void => {
    const line = document.createElement("p");
    line.dataset.otherSide = kind;
    line.textContent = text;
    box.append(line);
  };
  const records =
    theirs === undefined ? 0 : theirs.total + theirs.others + theirs.unsigned;
  const missing = theirs?.missing ?? 0;
  if (missing > 0) say("unchecked", otherSideLine(missing, records));
  // Not passed is not failed: a runtime without ML-DSA leaves a signature
  // unchecked, which the page's lists say.
  if (half === "unreadable" || (theirs?.invalid ?? 0) > 0)
    say("failed", WORDS.otherSideFailed);
  // Which side the keys matched, where they matched only one of the two.
  // Never a match beside a page that did not verify.
  const matched =
    source !== undefined && root.querySelector("[data-refusal]") === null;
  const reader = source === "reader";
  // The other side's records and none of this page's own: narrow the page's
  // "checked no record" line to the listed ones, and say so where all matched.
  if (
    matched &&
    own.passed === 0 &&
    theirs !== undefined &&
    theirs.passed > 0
  ) {
    const bullet = root.querySelector<HTMLElement>(
      'li[data-not-shown="signature.unchecked"]',
    );
    if (bullet !== null) bullet.textContent = WORDS.notShownListed;
    if (
      theirs.unsigned === 0 &&
      theirs.others === 0 &&
      theirs.passed === theirs.total
    )
      say(
        "matched",
        matchedLine("other-side", records, new Set(theirs.kids).size, reader),
      );
  }
  // Every listed record matched, while the other side's are not all checked.
  if (
    matched &&
    own.total > 0 &&
    own.others === 0 &&
    own.passed === own.total &&
    half !== undefined &&
    passed < total + (half === "unreadable" ? 1 : (theirs?.unsigned ?? 0))
  ) {
    const line = document.createElement("p");
    line.dataset.listed = "matched";
    line.textContent = matchedLine(
      "listed",
      own.total,
      new Set(own.kids).size,
      reader,
    );
    box.prepend(line);
  }
  // No key helps a page that did not verify, or one whose ML-DSA signatures all
  // passed with the reader's own keys. A presentation refused on a page that
  // verified as far as it could still takes a key.
  const done =
    root.querySelector('[data-verify="failed"]') !== null ||
    (source === "reader" && passed === total && half !== "unreadable");
  if (redraw === undefined || done) {
    place(root, box);
    return;
  }
  // The browser's own file control says "No file chosen" after the page is
  // drawn again with the keys, so a button opens it instead.
  const load = document.createElement("button");
  load.type = "button";
  load.textContent = WORDS.load;
  if (root.querySelector("[data-receipt-module]") !== null)
    load.style.cssText =
      "font:inherit;cursor:pointer;padding:0.375rem 0.875rem;border-radius:999px;border:1px solid var(--cv-color-border,#d0d7de);background:transparent;color:inherit";
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = true;
  input.hidden = true;
  load.addEventListener("click", () => input.click());
  const problem = document.createElement("p");
  input.addEventListener("change", async () => {
    const loaded: ReaderKey[] = [];
    for (const file of Array.from(input.files ?? [])) {
      const key = readKeyFile(new Uint8Array(await file.arrayBuffer()));
      if (key === undefined) {
        problem.textContent = WORDS.unreadable;
        return;
      }
      loaded.push(key);
    }
    // Another file may have been drawn here while these were read.
    if (loaded.length > 0 && root.contains(box)) await redraw(loaded);
  });
  box.append(load, input, problem);
  place(root, box);
}

function place(root: HTMLElement, box: HTMLElement): void {
  if (box.childElementCount === 0) return;
  const verdict = root.querySelector("[data-verify]");
  // Below the whole verdict bar, so it sits at the same place on every page.
  if (verdict?.parentElement == null) root.append(box);
  else verdict.parentElement.after(box);
}
