// SPDX-License-Identifier: BSD-3-Clause
// actionstate#2566: a bundle carries no ML-DSA public key, so a page over
// ML-DSA records says whose key it checked with and lets a reader load their
// own. A key counts only for records whose signed kid names it.
import {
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
  unmatched: ENTRIES["reader-key.unmatched"],
  unmatchedWithPageKeys: ENTRIES["reader-key.unmatched.page-keys"],
} as const;

/** How many ML-DSA records the bundle holds, and how many of their signatures passed. */
function mldsaSignatures(context: VerifiedBundleContext): {
  total: number;
  passed: number;
  signers: number;
  /** Signed Ed25519 records are there too, and every one of them passed. */
  ed25519Passed: boolean;
} {
  const claim = context.strict?.claims.find((c) => c.name === "signatures");
  const ids = [...context.recordIndex]
    .filter(
      ([, record]) =>
        mldsaName((record as { signature?: unknown }).signature) !== undefined,
    )
    .map(([id]) => id);
  const left = ids.filter(
    (id) =>
      claim === undefined ||
      claim.findings.some(
        (f) => f.startsWith("producer_signature_") && f.endsWith(`:${id}`),
      ),
  );
  const signers = new Set(
    ids.map((id) => {
      const record = context.recordIndex.get(id) as unknown as {
        signature: string;
      };
      return readEnvelope(record.signature)?.kid;
    }),
  ).size;
  const others = [...context.recordIndex]
    .filter(
      ([id, record]) =>
        !ids.includes(id) &&
        typeof (record as { signature?: unknown }).signature === "string",
    )
    .map(([id]) => id);
  return {
    total: ids.length,
    passed: ids.length - left.length,
    signers,
    ed25519Passed:
      others.length > 0 &&
      others.every(
        (id) =>
          claim?.findings.some(
            (f) => f.startsWith("producer_signature_") && f.endsWith(`:${id}`),
          ) === false,
      ),
  };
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

/**
 * On a drawn page over ML-DSA records: beside the verdict, what a passed check
 * under this key shows (or that the loaded key names no record), and the
 * reader's control. A partly checked page keeps only its own "did not check"
 * line.
 */
export function addReaderKeyControl(
  context: VerifiedBundleContext,
  root: HTMLElement,
  source: "page" | "reader" | undefined,
  pageHadKeys: boolean,
  redraw: (keys: ReaderKey[]) => Promise<void>,
): void {
  root.querySelectorAll("[data-reader-key]").forEach((node) => node.remove());
  const { total, passed, signers, ed25519Passed } = mldsaSignatures(context);
  if (total === 0) return;
  const box = document.createElement("section");
  box.dataset.readerKey = source ?? "none";
  const words =
    source !== undefined &&
    passed === total &&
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
    const keys: ReaderKey[] = [];
    for (const file of Array.from(input.files ?? [])) {
      const key = readKeyFile(new Uint8Array(await file.arrayBuffer()));
      if (key === undefined) {
        problem.textContent = WORDS.unreadable;
        return;
      }
      keys.push(key);
    }
    if (keys.length > 0) await redraw(keys);
  });
  box.append(load, input, problem);
  const verdict = root.querySelector("[data-verify]");
  // Below the whole verdict bar, so it sits at the same place on every page.
  if (verdict?.parentElement == null) root.append(box);
  else verdict.parentElement.after(box);
}
