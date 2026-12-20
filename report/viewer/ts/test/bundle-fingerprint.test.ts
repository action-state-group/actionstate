// SPDX-License-Identifier: Apache-2.0
// The proof fingerprint the receipt shows is the bundle's digest, which the
// page words as "a new report of the same deal is a new file with a new code;
// adding a countersignature does not change it" (#733). A run
// of the ARD demo showed the fingerprint differ between two pages of one
// deal, because every `deal report` seals a fresh report record into the
// file; this pins what the digest covers, on the real verifier.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";

type Obj = Record<string, unknown>;
const bundle = (): Obj =>
  JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "deal-v1",
        "countersigned",
        "countersigned-copy.bundle.json",
      ),
      "utf8",
    ),
  ) as Obj;
const digest = async (value: unknown): Promise<unknown> =>
  (await buildVerifiedBundleContext(value)).verification.bundleDigest;

describe("what the proof fingerprint covers (#733)", () => {
  it("a countersignature does not change it", async () => {
    const withSignatures = bundle();
    expect(Array.isArray(withSignatures["countersignatures"])).toBe(true);
    expect(
      (withSignatures["countersignatures"] as unknown[]).length,
    ).toBeGreaterThan(0);
    const without = { ...withSignatures };
    delete without["countersignatures"];
    const d = await digest(withSignatures);
    expect(typeof d).toBe("string");
    expect(await digest(without)).toBe(d);
  });

  it("the key order of the file does not change it", async () => {
    const original = bundle();
    const reordered = Object.fromEntries(Object.entries(original).reverse());
    expect(await digest(reordered)).toBe(await digest(original));
  });

  it("any other change to the contents does: a new report record in the extensions is a new fingerprint", async () => {
    const original = bundle();
    const changed = JSON.parse(JSON.stringify(original)) as Obj;
    (changed["extensions"] as Obj)["x-report-record-test"] = { nonce: "a" };
    expect(await digest(changed)).not.toBe(await digest(original));
  });
});
