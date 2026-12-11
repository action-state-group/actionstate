// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#1066: an ML-DSA record is verified with its key, and without
// the key the page says it was not checked, never that it failed.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  buildVerifiedBundleContext,
  parseCoseKey,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { signaturesNotChecked } from "../src/counterparty-half.js";

const vector = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "../tests/testdata/verifier/mldsa-record.json"),
    "utf8",
  ),
) as { candidate_keys: string[]; bundle: unknown; altered: unknown };
const candidateKeys = vector.candidate_keys.map((hex) =>
  parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
);
const signatures = async (bundle: unknown, keys = candidateKeys) =>
  (
    await buildVerifiedBundleContext(bundle, { candidateKeys: keys })
  ).strict!.claims.find((c) => c.name === "signatures")!;
async function draw(bundle: unknown, keys?: typeof candidateKeys) {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    keys === undefined ? {} : { candidateKeys: keys },
  );
  for (const style of root.querySelectorAll("style")) style.remove();
  return root;
}

describe("an ML-DSA-65 record", async () => {
  // The library reports ML-DSA as available until its first probe, so this
  // asks WebCrypto itself (Node before 24.7 has none: CI's Node 22).
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );

  it.runIf(capable)("is verified with its key", async () => {
    expect((await signatures(vector.bundle)).status).toBe("pass");
    const root = await draw(vector.bundle, candidateKeys);
    expect(root.querySelector("[data-refusal]")).toBeNull();
    expect(root.textContent).not.toContain("did not check any record");
    expect(root.textContent).not.toContain("producer_signature_unchecked");
  });

  it("without the key reads not checked, never failed", async () => {
    const root = await draw(vector.bundle);
    expect(root.querySelector("[data-refusal]")).toBeNull();
    expect(
      root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify,
    ).toBe("incomplete");
    expect(root.textContent).toContain("producer_signature_unchecked");
    expect(root.textContent).not.toContain("did not verify");
  });

  it.runIf(capable)("with an altered signature is refused", async () => {
    const root = await draw(vector.altered, candidateKeys);
    expect(root.querySelector("[data-refusal]")).not.toBeNull();
  });
});

describe("the other side's half with an ML-DSA record it holds no key for", () => {
  const half = (claims: unknown[], verdict = "INCOMPLETE") =>
    ({ strict: { verdict, claims } }) as never;
  const unchecked = {
    name: "signatures",
    status: "withheld",
    findings: ["producer_signature_unchecked:ab"],
  };

  it("is not checked, never failed", () => {
    expect(signaturesNotChecked(half([unchecked]))).toBe(true);
  });

  it("stays a failure for an unsigned record, a failed check or an INVALID verdict", () => {
    expect(
      signaturesNotChecked(
        half([{ ...unchecked, findings: ["producer_signature_unclaimed:ab"] }]),
      ),
    ).toBe(false);
    expect(
      signaturesNotChecked(
        half([unchecked, { name: "checkpoint", status: "fail", findings: [] }]),
      ),
    ).toBe(false);
    expect(signaturesNotChecked(half([unchecked], "INVALID"))).toBe(false);
  });
});
