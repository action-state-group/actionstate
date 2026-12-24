// SPDX-License-Identifier: BSD-3-Clause
// actionstate#2566: a bundle carries no ML-DSA public key, so a page over
// ML-DSA records says whose key it checked with and lets a reader load their
// own. A key counts only for records whose signed kid names it.
import {
  buildVerifiedBundleContext,
  parseCoseKey,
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
  otherSideMany: ENTRIES["reader-key.other-side.matched.many"],
  otherSideManyPage: ENTRIES["reader-key.other-side.matched.many.page"],
  listed: ENTRIES["reader-key.listed.matched"],
  listedPage: ENTRIES["reader-key.listed.matched.page"],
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
  /** Other signed (Ed25519) records, and how many of those passed. */
  others: number;
  othersPassed: number;
}

function count(context: VerifiedBundleContext): Counted {
  const claim = context.strict?.claims.find((c) => c.name === "signatures");
  const left = (id: string): boolean =>
    claim === undefined ||
    claim.findings.some(
      (f) => f.startsWith("producer_signature_") && f.endsWith(`:${id}`),
    );
  const counted: Counted = {
    total: 0,
    passed: 0,
    kids: [],
    missing: 0,
    others: 0,
    othersPassed: 0,
  };
  for (const [id, record] of context.recordIndex) {
    const hex = (record as { signature?: unknown }).signature;
    if (typeof hex !== "string") continue;
    if (mldsaName(hex) === undefined) {
      counted.others += 1;
      if (!left(id)) counted.othersPassed += 1;
    } else {
      counted.total += 1;
      if (!left(id)) counted.passed += 1;
      if (claim?.findings.includes(`producer_signature_unchecked:${id}`))
        counted.missing += 1;
      counted.kids.push(readEnvelope(hex)?.kid);
    }
  }
  return counted;
}

/** The other side's records a deal copy carries beside its own (x-deal-v1), verified with the same keys. */
async function otherSide(
  context: VerifiedBundleContext,
  keys: ReaderKey[] | undefined,
): Promise<Counted | "unreadable" | undefined> {
  const half = (
    context.bundle as {
      extensions?: Record<string, { bundle?: unknown } | undefined>;
    }
  ).extensions?.["x-deal-v1-counterparty-half"]?.bundle;
  if (half === undefined) return undefined;
  try {
    return count(
      await buildVerifiedBundleContext(
        half,
        keys === undefined ? {} : { candidateKeys: keys },
      ),
    );
  } catch {
    return "unreadable";
  }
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

/** The line for the other side's `records`, all matching the reader's keys or the page's. */
export function matchedLine(records: number, reader: boolean): string {
  if (records === 1)
    return reader ? WORDS.otherSideMatched : WORDS.otherSideMatchedPage;
  return (reader ? WORDS.otherSideMany : WORDS.otherSideManyPage).replace(
    "{total}",
    String(records),
  );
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
  redraw: (keys: ReaderKey[]) => Promise<void>,
): Promise<void> {
  root.querySelectorAll("[data-reader-key]").forEach((node) => node.remove());
  const own = count(context);
  const half = await otherSide(context, keys);
  const theirs = half === "unreadable" ? undefined : half;
  const total = own.total + (theirs?.total ?? 0);
  const passed = own.passed + (theirs?.passed ?? 0);
  if (total === 0) return;
  const signers = new Set([...own.kids, ...(theirs?.kids ?? [])]).size;
  const others = own.others + (theirs?.others ?? 0);
  const ed25519Passed =
    others > 0 && others === own.othersPassed + (theirs?.othersPassed ?? 0);
  const box = document.createElement("section");
  box.dataset.readerKey = source ?? "none";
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
      : source === "reader" && passed === 0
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
  const records = theirs === undefined ? 0 : theirs.total + theirs.others;
  const missing = theirs?.missing ?? 0;
  if (missing > 0) say("unchecked", otherSideLine(missing, records));
  if (
    half === "unreadable" ||
    (theirs !== undefined &&
      theirs.total - theirs.passed + theirs.others - theirs.othersPassed >
        missing)
  )
    say("failed", WORDS.otherSideFailed);
  // Which side the keys matched, where they matched only one of the two.
  // Never a match beside a page that did not verify.
  const matched =
    source !== undefined && root.querySelector("[data-refusal]") === null;
  const reader = source === "reader";
  // The other side's records and none of this page's own: say so, and narrow
  // the page's "checked no record" line to the listed ones.
  if (
    matched &&
    own.total > 0 &&
    own.passed === 0 &&
    theirs !== undefined &&
    theirs.others === 0 &&
    theirs.total > 0 &&
    theirs.passed === theirs.total
  ) {
    say("matched", matchedLine(records, reader));
    const bullet = root.querySelector<HTMLElement>(
      'li[data-not-shown="signature.unchecked"]',
    );
    if (bullet !== null) bullet.textContent = WORDS.notShownListed;
  }
  // The one listed record, while the other side's are not all checked.
  if (
    matched &&
    own.total === 1 &&
    own.others === 0 &&
    own.passed === 1 &&
    half !== undefined &&
    passed < total + (half === "unreadable" ? 1 : 0)
  ) {
    const line = document.createElement("p");
    line.dataset.listed = "matched";
    line.textContent = reader ? WORDS.listed : WORDS.listedPage;
    box.prepend(line);
  }
  // The browser's own file control says "No file chosen" after the page is
  // drawn again with the keys, so a button opens it instead.
  const load = document.createElement("button");
  load.type = "button";
  load.textContent = WORDS.load;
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
    if (loaded.length > 0) await redraw(loaded);
  });
  box.append(load, input, problem);
  const verdict = root.querySelector("[data-verify]");
  // Below the whole verdict bar, so it sits at the same place on every page.
  if (verdict?.parentElement == null) root.append(box);
  else verdict.parentElement.after(box);
}
