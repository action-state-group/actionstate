// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3110: a nested case bundle is verified under the page's keys, so
// a bad ML-DSA signature in it is caught.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import * as aac from "@action-state-group/agent-action-capsule";
import { rememberCandidateKeys } from "../src/candidate-keys.js";
import { withNestedCases } from "../src/case-nested.js";

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const real = await original<typeof aac>();
  return {
    ...real,
    buildVerifiedBundleContext: vi.fn(real.buildVerifiedBundleContext),
  };
});

type Obj = Record<string, unknown>;
const vector = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "../tests/testdata/verifier/mldsa-record.json"),
    "utf8",
  ),
) as { candidate_keys: string[]; bundle: Obj };
const keys = vector.candidate_keys.map((hex) =>
  aac.parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
);

/** The vector with the last byte of its ML-DSA signature changed. */
function badSignature(): Obj {
  const bundle = structuredClone(vector.bundle);
  const record = (bundle.records as Obj[]).find(
    (r) => String(r.signature ?? "").length > 2000,
  )!;
  const signature = String(record.signature);
  record.signature =
    signature.slice(0, -2) + (signature.endsWith("00") ? "01" : "00");
  return bundle;
}

/** An outer bundle whose one claim cites a case bundle it carries. */
function outerWith(nested: Obj) {
  const bytes = Buffer.from(JSON.stringify(nested));
  const commitment = createHash("sha256").update(bytes).digest("hex");
  const record = {
    capsuleId: "case",
    agentInput: {
      state: "disclosed",
      payload: {
        record_type: "case_bundle",
        statement: { case: "c", payloads: "selected" },
        payload_commitments: [commitment],
      },
    },
  };
  const bundle = {
    extensions: {
      "evidencebook/payloads": { [commitment]: bytes.toString("base64url") },
    },
  };
  const root = {
    records: new Map([["case", record]]),
    claims: [
      {
        id: "c::r",
        requirementRef: "r",
        contractRef: "",
        evidence: [{ digest: "case" }],
      },
    ],
  };
  return { bundle, root: root as never };
}

/** The nested check the last draw made: whether its bundle verified. */
async function nestedCheck(): Promise<boolean> {
  const context = await vi
    .mocked(aac.buildVerifiedBundleContext)
    .mock.results.at(-1)!.value;
  return aac.bundleVerified(context.verification);
}

describe("a nested case bundle", async () => {
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );

  it.runIf(capable)(
    "is checked under the keys its page has at each draw",
    async () => {
      const { bundle, root } = outerWith(badSignature());
      await withNestedCases(root, bundle);
      // With no key the signature is unchecked, as on the page's own records.
      expect(await nestedCheck()).toBe(true);
      rememberCandidateKeys(bundle, keys);
      await withNestedCases(root, bundle);
      expect(await nestedCheck()).toBe(false);
    },
  );

  it.runIf(capable)("passes with the key and a good signature", async () => {
    const { bundle, root } = outerWith(vector.bundle);
    rememberCandidateKeys(bundle, keys);
    await withNestedCases(root, bundle);
    expect(await nestedCheck()).toBe(true);
  });
});
