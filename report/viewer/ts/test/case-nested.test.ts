// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3110: a nested case bundle is verified under the page's keys, so
// a bad ML-DSA signature in it keeps the case closed. The fixture is
// capsulectl-book's case set over a test ML-DSA-65 store (`case set seal
// --payloads selected`, `result build`, `disclose --payloads selected`).
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  buildResultRoot,
  buildVerifiedBundleContext,
  parseCoseKey,
} from "@action-state-group/agent-action-capsule";
import { rememberCandidateKeys } from "../src/candidate-keys.js";
import { caseContactsOf, withNestedCases } from "../src/case-nested.js";

type Obj = Record<string, unknown>;
const fixture = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "test/testdata/ml-dsa/case-set.json"),
    "utf8",
  ),
) as { candidate_keys: string[]; bundle: Obj };
const keys = fixture.candidate_keys.map((hex) =>
  parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
);
const PAYLOADS = "evidencebook/payloads";

/**
 * How many cases an opened nested bundle gave the page: the contact its
 * subject root commits to is shown only when the bundle verified.
 */
async function opened(badSignature: boolean, keyed: boolean): Promise<number> {
  const bundle = structuredClone(fixture.bundle);
  const root = await buildResultRoot(await buildVerifiedBundleContext(bundle));
  if (badSignature) {
    const payloads = (bundle.extensions as Obj)[PAYLOADS] as Obj;
    for (const [id, record] of root.records) {
      const input = structuredClone(record.agentInput) as { payload?: Obj };
      const header = input.payload;
      if (header?.record_type !== "case_bundle") continue;
      const commitments = header.payload_commitments as string[];
      const nested = JSON.parse(
        Buffer.from(
          payloads[commitments[0]!] as string,
          "base64url",
        ).toString(),
      ) as { records: Obj[] };
      for (const r of nested.records) {
        const s = String(r.signature);
        r.signature = s.slice(0, -2) + (s.endsWith("00") ? "01" : "00");
      }
      const bytes = Buffer.from(JSON.stringify(nested));
      const commitment = createHash("sha256").update(bytes).digest("hex");
      payloads[commitment] = bytes.toString("base64url");
      commitments[0] = commitment;
      // The statement names the altered bundle's own digest, so the signature
      // check is the only one left to close it.
      const check = await buildVerifiedBundleContext(nested);
      (header.statement as Obj).bundle_digest = check.verification.bundleDigest;
      (root.records as Map<string, unknown>).set(id, {
        ...record,
        agentInput: input,
      });
    }
  }
  if (keyed) rememberCandidateKeys(bundle, keys);
  const out = await withNestedCases(root, bundle);
  return caseContactsOf(out)?.size ?? 0;
}

describe("a nested ML-DSA case bundle", async () => {
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );

  it.runIf(capable)("opens under the page's key", async () => {
    expect(await opened(false, true)).toBeGreaterThan(0);
  });

  it.runIf(capable)(
    "stays closed when the page's key shows a bad signature",
    async () => {
      expect(await opened(true, true)).toBe(0);
    },
  );

  // With no key the signature is unchecked, as on the page's own records.
  it.runIf(capable)("opens unchecked with no key", async () => {
    expect(await opened(true, false)).toBeGreaterThan(0);
  });
});
