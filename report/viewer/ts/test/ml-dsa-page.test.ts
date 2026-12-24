// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#2566: whose key an ML-DSA page was checked with, a reader's own
// key, a swapped key, and the record's algorithm on rung 3.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import {
  JsonNumber,
  parseCoseKey,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { checkedSummaryLine } from "../src/evidence-graph-view.js";
import { PresentationAmbiguityError } from "../src/presentation-registry.js";
import { matchedLine, otherSideLine, readKeyFile } from "../src/reader-keys.js";
import { readEnvelope } from "../src/record-page.js";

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
/** An unwitnessed page is "incomplete" either way: its verdict tells them apart. */
const verdict = (root: HTMLElement) =>
  root.querySelector<HTMLElement>("[data-verify]")!.dataset.verdict;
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
      expect(note(root)?.textContent ?? "").not.toContain("match");
      expect(root.querySelector("[data-reader-key] button")).toBeNull();
    },
  );

  it.runIf(capable)("says the page's writer supplied the key", async () => {
    const root = await draw(vector.bundle, {
      candidateKeys: keys,
      candidateKeysSource: "page",
    });
    expect(note(root).textContent).toContain("supplied by whoever made");
    // the vector also holds Ed25519 records, which pass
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
    if (capable) {
      expect(root.textContent).not.toContain("producer_signature_unchecked");
      expect(note(root).querySelector("button")).toBeNull();
    }
  });

  /** What choosing these keys' files in the page's own control does. */
  const choose = (root: HTMLElement, hexes: string[]) => {
    const input = note(root).querySelector("input")!;
    Object.defineProperty(input, "files", {
      value: hexes.map((cose_key) => {
        const file = new TextEncoder().encode(JSON.stringify({ cose_key }));
        return { arrayBuffer: async () => file.buffer };
      }),
    });
    input.dispatchEvent(new Event("change"));
  };

  it.runIf(capable)(
    "keeps the button after a wrong key and takes the right one",
    async () => {
      const root = await draw(vector.bundle);
      // the same key, one byte of its public key (the end of the COSE_Key) changed
      const hex = vector.candidate_keys[0]!;
      const wrong = hex.slice(0, -1) + (hex.endsWith("0") ? "1" : "0");
      choose(root, [wrong]);
      await vi.waitFor(
        () => expect(note(root)?.dataset.readerKey).toBe("reader"),
        { timeout: 10_000 },
      );
      expect(note(root).textContent).toContain("checked no ML-DSA signatures");
      expect(note(root).querySelector("button")).not.toBeNull();
      choose(root, vector.candidate_keys);
      await vi.waitFor(
        () => expect(note(root)?.textContent).toContain("match the public key"),
        { timeout: 10_000 },
      );
      expect(root.textContent).not.toContain("producer_signature_unchecked");
      expect(note(root).querySelector("button")).toBeNull();
    },
  );

  /** `bundle` with its ML-DSA record signed by a fresh key, and that key. */
  async function resigned(bundle: unknown) {
    const pair = (await crypto.subtle.generateKey(
      { name: "ML-DSA-65" },
      false,
      ["sign", "verify"],
    )) as CryptoKeyPair;
    const pub = new Uint8Array(
      await crypto.subtle.exportKey("raw-public" as "raw", pair.publicKey),
    );
    const hexOf = (b: Uint8Array) => Buffer.from(b).toString("hex");
    const coseKey =
      vector.candidate_keys[0]!.slice(0, -2 * pub.length) + hexOf(pub);
    const kid = hexOf(
      new Uint8Array(await crypto.subtle.digest("SHA-256", bytes(coseKey))),
    );
    const own = bundle as {
      records: { signature: string; key_id: string }[];
    };
    const records = [];
    for (const record of own.records) {
      if (record.signature.length < 1000) {
        records.push(record);
        continue;
      }
      // tag 18, [protected, {}, payload of 32 bytes, signature of 3309]
      const old = record.signature.replace(record.key_id, kid);
      const protectedLength = parseInt(old.slice(6, 8), 16);
      const header = old.slice(4, 8 + 2 * protectedLength);
      const payload = old.slice(header.length + 6, header.length + 74);
      const toSign = `846a${hexOf(new TextEncoder().encode("Signature1"))}${header}40${payload}`;
      const signature = new Uint8Array(
        await crypto.subtle.sign(
          { name: "ML-DSA-65" },
          pair.privateKey,
          bytes(toSign),
        ),
      );
      records.push({
        ...record,
        key_id: kid,
        signature: old.slice(0, -2 * signature.length) + hexOf(signature),
      });
    }
    return { bundle: { ...own, records }, coseKey };
  }

  it.runIf(capable)(
    "adds a second party's key to the first one loaded",
    async () => {
      const theirs = await resigned(vector.bundle);
      const root = await draw({
        ...(vector.bundle as object),
        extensions: {
          "x-deal-v1-counterparty-half": { bundle: theirs.bundle },
        },
      });
      choose(root, [theirs.coseKey]);
      await vi.waitFor(
        () => expect(note(root)?.dataset.readerKey).toBe("reader"),
        { timeout: 10_000 },
      );
      // theirs matched; this page's own record still waits for its key
      expect(root.querySelector("[data-other-side]")).toBeNull();
      expect(root.textContent).toContain("producer_signature_unchecked");
      expect(note(root).querySelector("button")).not.toBeNull();
      choose(root, vector.candidate_keys);
      await vi.waitFor(
        () =>
          expect(root.textContent).not.toContain(
            "producer_signature_unchecked",
          ),
        { timeout: 10_000 },
      );
      await vi.waitFor(() => expect(note(root)).not.toBeNull());
      expect(root.querySelector("[data-other-side]")).toBeNull();
      expect(note(root).querySelector("button")).toBeNull();
    },
  );

  it("still offers the button where only the presentation was refused", async () => {
    const registry = {
      resolve() {
        throw new PresentationAmbiguityError(["a", "b"]);
      },
    };
    const root = await draw(vector.bundle, { registry });
    expect(root.querySelector("[data-refusal]")).not.toBeNull();
    expect(verify(root)).toBe("incomplete");
    await vi.waitFor(() =>
      expect(note(root).querySelector("button")).not.toBeNull(),
    );
  });

  it.runIf(capable)(
    "keeps the button where the page's writer supplied the key",
    async () => {
      const root = await draw(vector.bundle, {
        candidateKeys: keys,
        candidateKeysSource: "page",
      });
      expect(note(root).querySelector("button")).not.toBeNull();
    },
  );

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

  it.each(["listed", "other-side"] as const)(
    "words every variant of a match on the %s records",
    (side) => {
      for (const reader of [true, false]) {
        const who = reader ? "you loaded" : "whoever made this page";
        const one = matchedLine(side, 1, 1, reader);
        expect(one).toContain(who);
        expect(one).not.toMatch(/\d|records/u);
        const oneKey = matchedLine(side, 3, 1, reader);
        expect(oneKey).toContain("3 records");
        expect(oneKey).toContain(who);
        expect(oneKey).toContain(
          reader ? "the public key you" : "a public key",
        );
        const keysMany = matchedLine(side, 3, 2, reader);
        expect(keysMany).toContain("public keys");
        expect(keysMany).toContain(who);
      }
    },
  );

  it("words one record of the other side in the singular", () => {
    expect(otherSideLine(1, 1)).not.toMatch(/\d|records/u);
    expect(otherSideLine(1, 3)).toContain("1 of the other side's 3 records");
  });

  describe("with the other side's records in the file", () => {
    type MlDsaRecord = { signature: string; key_id?: string };
    type Bundle = { records: { signature?: string }[] };
    const own = vector.bundle as Bundle;
    const isMlDsa = (r: { signature?: string }) => r.signature!.length > 1000;
    const flip = (hex: string, i: number) =>
      hex.slice(0, i) + (hex[i] === "0" ? "1" : "0") + hex.slice(i + 1);
    const changed = (edit: (r: MlDsaRecord) => MlDsaRecord): Bundle => ({
      ...own,
      records: own.records.map((r) =>
        isMlDsa(r) ? edit(r as MlDsaRecord) : r,
      ),
    });
    /** Names a key nobody gave. */
    const unnamed = changed((r) => {
      const kid = readEnvelope(r.signature)!.kid!;
      return {
        ...r,
        signature: flip(r.signature, r.signature.indexOf(kid)),
        key_id: flip(kid, 0),
      };
    });
    const forged = changed((r) => ({
      ...r,
      signature: flip(r.signature, r.signature.length - 1),
    }));
    /** The other side's part with its ML-DSA record alone: every record a real part carries is signed. */
    const theirs = (bundle: Bundle): Bundle => ({
      ...bundle,
      records: bundle.records.filter(isMlDsa),
    });
    // The extension is under no checkpoint of the page's: without its
    // signature nothing holds a record of it to what was sealed.
    const bare = (record: object) => {
      const {
        signature: _signature,
        key_id: _keyId,
        ...rest
      } = record as MlDsaRecord & { action_type?: string };
      return { ...rest, action_type: "fyi.changed" };
    };
    const withHalf = (bundle: Bundle, half: Bundle) => ({
      ...bundle,
      extensions: { "x-deal-v1-counterparty-half": { bundle: half } },
    });
    const page = { candidateKeys: keys, candidateKeysSource: "page" };

    it.runIf(capable)(
      "claims no match while the other side's key is missing",
      async () => {
        const root = await draw(withHalf(own, unnamed), page);
        expect(note(root).textContent).toContain(
          "because the keys they name were not given",
        );
        expect(note(root).textContent).not.toContain("ML-DSA signatures match");
      },
    );

    it.runIf(capable)("gives no missing-key reason for a bad one", async () => {
      const root = await draw(withHalf(own, forged), page);
      expect(note(root).textContent).toContain("did not pass");
      expect(note(root).textContent).not.toContain("not given");
      expect(note(root).textContent).not.toContain("ML-DSA signatures match");
    });

    it.runIf(capable)(
      "says a key matched only the other side's record",
      async () => {
        // Only the ML-DSA record signed, on each side: a signature is outside
        // the record's id, so the bundle still verifies.
        const only = (bundle: Bundle): Bundle => ({
          ...bundle,
          records: bundle.records.map((r) => {
            if (isMlDsa(r)) return r;
            const {
              signature: _signature,
              key_id: _keyId,
              ...rest
            } = r as { signature?: string; key_id?: string };
            return rest;
          }),
        });
        const root = await draw(withHalf(only(unnamed), theirs(own)), {
          candidateKeys: keys,
          candidateKeysSource: "reader",
        });
        expect(note(root).textContent).toContain(
          "other side's record that this file carries matches the public key you loaded",
        );
        expect(root.textContent).toContain("any record listed below");
        expect(root.textContent).not.toContain("checked no record's");
        // one record there with no signature: not "the other side's matched"
        const part = theirs(own);
        const short = await draw(
          withHalf(only(unnamed), {
            ...part,
            records: [...part.records, bare(own.records[0]!)],
          } as Bundle),
          { candidateKeys: keys, candidateKeysSource: "reader" },
        );
        expect(short.querySelector("[data-other-side='matched']")).toBeNull();
      },
    );

    const only = (bundle: Bundle): Bundle => ({
      ...bundle,
      records: bundle.records.map((r) => {
        if (isMlDsa(r)) return r;
        const {
          signature: _signature,
          key_id: _keyId,
          ...rest
        } = r as { signature?: string; key_id?: string };
        return rest;
      }),
    });

    it.runIf(capable)(
      "says the key matched the listed record when the other side's is missing",
      async () => {
        const root = await draw(withHalf(only(own), theirs(unnamed)), {
          candidateKeys: keys,
          candidateKeysSource: "reader",
        });
        expect(note(root).textContent).toContain(
          "on the record listed below matches the public key you loaded",
        );
        expect(note(root).textContent).toContain("was not given");
      },
    );

    const summary = (root: HTMLElement) =>
      /(\d+) passed · (\d+) failed · (\d+) not checked/u
        .exec(root.textContent!)!
        .slice(1)
        .map(Number);

    it.runIf(capable)(
      "counts the other side's missing key as a check not run",
      async () => {
        const alone = await draw(only(own), page);
        const root = await draw(withHalf(only(own), theirs(unnamed)), page);
        const [passed, failed, notChecked] = summary(alone);
        expect(summary(root)).toEqual([passed, failed, notChecked! + 1]);
        expect(verify(root)).toBe("incomplete");
        expect(root.querySelector("[data-verify]")!.textContent).toContain(
          "some were not run",
        );
        const line = root.querySelector(
          '[data-checks="not-checked"] [data-check="other-side-signatures"]',
        );
        expect(line?.textContent).toBe(
          "The producer signatures on the other side's records that this file carries.",
        );
      },
    );

    it.runIf(capable)(
      "counts the other side's passed signatures as a check passed",
      async () => {
        const alone = await draw(only(own), page);
        const root = await draw(withHalf(only(own), theirs(own)), page);
        const [passed, failed, notChecked] = summary(alone);
        expect(summary(root)).toEqual([passed! + 1, failed, notChecked]);
      },
    );

    it.runIf(capable)(
      "fails the page on the other side's bad signature",
      async () => {
        const root = await draw(withHalf(own, forged), page);
        expect(verify(root)).toBe("failed");
        expect(root.textContent).toContain("1 check on this page failed");
        expect(root.querySelector("[data-refusal]")).not.toBeNull();
        const line = root.querySelector(
          '[data-checks="failed"] [data-check="deal-report-other-side-signature"]',
        );
        expect(line?.textContent).toBe(
          "The other side's signed agreement in this file did not pass this page's check. If this is your own copy, your records are still in your book: make a new copy from there.",
        );
      },
    );

    it.runIf(capable)(
      "fails on a record of the other side that lost its signature",
      async () => {
        const stripped = changed((r) => {
          const { signature: _signature, ...rest } = r;
          return rest as MlDsaRecord;
        });
        const root = await draw(withHalf(own, stripped), page);
        expect(verify(root)).toBe("failed");
      },
    );

    it.runIf(capable).each([
      [
        "a changed record with neither signature nor key_id",
        own.records.map(bare),
      ],
      [
        "one such record among signed ones",
        [...own.records, bare(own.records[0]!)],
      ],
      ["no record at all", []],
      ["an entry that is not a record", [...own.records, "x"]],
    ])(
      "is incomplete on the other side's part holding %s",
      async (_, records) => {
        const signed = await draw(withHalf(own, theirs(own)), page);
        const root = await draw(
          withHalf(own, { ...own, records } as Bundle),
          page,
        );
        expect(verdict(signed)).toBe("valid");
        expect(verify(root)).toBe("incomplete");
        expect(verdict(root)).toBe("incomplete");
        expect(root.querySelector("[data-other-side='matched']")).toBeNull();
      },
    );

    it("is incomplete on an unsigned other side where this runtime checks no ML-DSA", async () => {
      const root = await draw(
        withHalf(own, { ...own, records: own.records.map(bare) } as Bundle),
      );
      expect(verdict(root)).toBe("incomplete");
    });

    it.runIf(capable)(
      "counts an unsigned record among the other side's records",
      async () => {
        const part = theirs(unnamed);
        const root = await draw(
          withHalf(own, {
            ...part,
            records: [...part.records, bare(own.records[0]!)],
          } as Bundle),
          page,
        );
        expect(
          root.querySelector("[data-other-side='unchecked']")?.textContent,
        ).toBe(otherSideLine(1, 2));
      },
    );

    it.each([{}, null])(
      "fails on an other side's part with no bundle (%j)",
      async (part) => {
        const root = await draw({
          ...own,
          extensions: { "x-deal-v1-counterparty-half": part },
        });
        expect(verify(root)).toBe("failed");
      },
    );

    it.runIf(capable)(
      "does not call a loaded key unused when its signature is damaged",
      async () => {
        const root = await draw(only(forged), {
          candidateKeys: keys,
          candidateKeysSource: "reader",
        });
        expect(note(root)?.textContent ?? "").not.toContain(
          "No record in this file",
        );
      },
    );

    it("offers no key loading on a page that runs no script", async () => {
      const root = await draw(vector.bundle, { noScript: true });
      expect(root.querySelector("[data-reader-key] button")).toBeNull();
    });

    it.runIf(capable)(
      "keeps each result beside its record when an entry is not one",
      async () => {
        const padded = {
          ...unnamed,
          records: [null as never, ...unnamed.records],
        };
        const root = await draw(withHalf(own, padded), page);
        expect(note(root).textContent).not.toContain("ML-DSA signatures match");
      },
    );

    it.runIf(capable).each([
      ["a number kept with its spelling", new JsonNumber("1")],
      ["a string", "x"],
    ])("claims no match past %s among the records", async (_name, entry) => {
      const padded = {
        ...unnamed,
        records: [entry as never, ...unnamed.records],
      };
      const root = await draw(withHalf(own, padded), page);
      expect(root.textContent).not.toContain("ML-DSA signatures match");
    });

    it.each([{}, "bad"])(
      "draws a page whose other side lists records as %j",
      async (records) => {
        const root = await draw(
          withHalf(own, { records: records as never }),
          page,
        );
        expect(verify(root)).toBe("failed");
        expect(root.textContent).not.toContain("ML-DSA signatures match");
      },
    );

    it.runIf(capable)(
      "does not redraw a key over a page drawn while it was read",
      async () => {
        const root = await draw(vector.bundle);
        let read: (bytes: ArrayBuffer) => void = () => undefined;
        const input = root.querySelector<HTMLInputElement>(
          "[data-reader-key] input",
        )!;
        Object.defineProperty(input, "files", {
          value: [
            {
              arrayBuffer: () =>
                new Promise<ArrayBuffer>((resolve) => (read = resolve)),
            },
          ],
        });
        input.dispatchEvent(new Event("change"));
        await renderEvidenceGraph(only(own), root);
        const drawn = root.firstElementChild;
        read(bytes(vector.candidate_keys[0]!).buffer as ArrayBuffer);
        await new Promise((resolve) => setTimeout(resolve, 50));
        expect(root.firstElementChild).toBe(drawn);
      },
    );
  });

  it("counts the other side's passed signatures in the summary line", () => {
    const model = {
      checks: [{ status: "pass" }],
      records: [],
      checkLists: { failed: [], notChecked: [] },
    };
    expect(checkedSummaryLine(true, model)).toContain("1 of 1 checks");
    expect(
      checkedSummaryLine(true, { ...model, otherSidePassed: true }),
    ).toContain("2 of 2 checks");
  });
});
