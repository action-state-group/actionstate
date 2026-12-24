// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#2566: whose key an ML-DSA page was checked with, a reader's own
// key, a swapped key, and the record's algorithm on rung 3.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import { parseCoseKey } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { otherSideLine, readKeyFile } from "../src/reader-keys.js";

const vector = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "../tests/testdata/verifier/mldsa-record.json"),
    "utf8",
  ),
) as { candidate_keys: string[]; bundle: unknown; altered: unknown };
const bytes = (hex: string) => Uint8Array.from(Buffer.from(hex, "hex"));
const keys = vector.candidate_keys.map((hex) => parseCoseKey(bytes(hex)));
/** The same key type, one byte of the public key changed: no record names it. */
const swapped = keys.map((key) => {
  const pub = Uint8Array.from(key.pub);
  pub[0]! ^= 1;
  return { ...key, pub };
});

async function draw(bundle: unknown, options: object = {}) {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, options);
  return root;
}
const verify = (root: HTMLElement) =>
  root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify;
const note = (root: HTMLElement) =>
  root.querySelector<HTMLElement>("[data-reader-key]")!;

describe("an ML-DSA page", async () => {
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );

  it("with no key offers the reader one and claims none was used", async () => {
    const root = await draw(vector.bundle);
    expect(note(root).dataset.readerKey).toBe("none");
    expect(note(root).textContent).not.toContain("match");
  });

  it.runIf(capable)(
    "says nothing matched on a page that did not verify",
    async () => {
      const root = await draw(vector.altered, {
        candidateKeys: keys,
        candidateKeysSource: "page",
      });
      expect(root.querySelector("[data-refusal]")).not.toBeNull();
      expect(note(root).textContent).not.toContain("match");
    },
  );

  it("says the page's writer supplied the key", async () => {
    const root = await draw(vector.bundle, {
      candidateKeys: keys,
      candidateKeysSource: "page",
    });
    if (capable)
      expect(note(root).textContent).toContain("supplied by whoever made");
    // the vector also holds Ed25519 records, which pass
    if (capable)
      expect(note(root).textContent).toContain("Ed25519 signatures match");
  });

  it("with a swapped key reads not checked, never verified or failed", async () => {
    const root = await draw(vector.bundle, {
      candidateKeys: swapped,
      candidateKeysSource: "page",
    });
    expect(verify(root)).toBe("incomplete");
    expect(root.textContent).toContain("producer_signature_unchecked");
    expect(root.querySelector("[data-refusal]")).toBeNull();
    expect(note(root).textContent).not.toContain("match");
  });

  it("says a loaded key that names no record checked nothing", async () => {
    const root = await draw(vector.bundle, {
      candidateKeys: swapped,
      candidateKeysSource: "reader",
    });
    expect(note(root).textContent).toContain("checked no ML-DSA signatures");
    expect(note(root).textContent).not.toContain("reopen the page");
  });

  it.runIf(capable)(
    "words each algorithm's records apart on the page's ladder",
    async () => {
      const root = await draw(vector.bundle, { candidateKeys: keys });
      const rung = root.querySelector('[data-page-ladder] li[data-rung="3"]')!;
      const counts = [
        ...rung.querySelectorAll<HTMLElement>("[data-algorithm]"),
      ];
      expect(
        counts.map((line) => [line.dataset.algorithm, line.textContent]),
      ).toEqual(
        expect.arrayContaining([
          ["ML-DSA-65", expect.stringContaining("1 of 1")],
          ["Ed25519", expect.stringContaining("2 of 2")],
        ]),
      );
      expect(rung.textContent).toContain("thumbprint");
      expect(rung.textContent).toContain("Make PEM from this record's key_id");
      expect(rung.querySelector("small")!.textContent).toContain("(2)");
      expect(root.textContent).toContain("ML-DSA-65 over Sig_structure");
      expect(root.textContent).toContain("Ed25519 over Sig_structure");
    },
  );

  it("is drawn again with the key the reader loads", async () => {
    const root = await draw(vector.bundle);
    const input = note(root).querySelector("input")!;
    // jsdom's Blob has no arrayBuffer, so a file is what the page reads of one.
    Object.defineProperty(input, "files", {
      value: vector.candidate_keys.map((cose_key) => {
        const file = new TextEncoder().encode(JSON.stringify({ cose_key }));
        return { arrayBuffer: async () => file.buffer };
      }),
    });
    input.dispatchEvent(new Event("change"));
    await vi.waitFor(
      () => expect(note(root)?.dataset.readerKey).toBe("reader"),
      { timeout: 10_000 },
    );
    if (capable)
      expect(root.textContent).not.toContain("producer_signature_unchecked");
  });

  it("reads a key as bytes, hex or a record-key.json, and nothing else", () => {
    const hex = vector.candidate_keys[0]!;
    for (const file of [
      bytes(hex),
      new TextEncoder().encode(`${hex}\n`),
      new TextEncoder().encode(JSON.stringify({ cose_key: hex })),
    ])
      expect(readKeyFile(file)?.pub).toEqual(keys[0]!.pub);
    expect(readKeyFile(new TextEncoder().encode("{}"))).toBeUndefined();
    expect(readKeyFile(new TextEncoder().encode("no key"))).toBeUndefined();
  });

  it("words one record of the other side in the singular", () => {
    expect(otherSideLine(1, 1)).not.toMatch(/\d|records/u);
    expect(otherSideLine(1, 3)).toContain("1 of the other side's 3 records");
  });
});
