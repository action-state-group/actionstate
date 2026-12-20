// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1534: a checkpoint whose signature holds but whose claims are not in deterministic CBOR order
// (agent-action-capsule ts 0.21.0 returns `checkpoint_claims_not_deterministic`) reads as an encoding refusal, never
// as a bad signature. The two files are capsule-evidence test-vectors/evidence-file/, byte for byte; the claims-order
// refusal is the library's, so the viewer makes no order check of its own.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { checkReceipt } from "../src/receipt.js";

const vector = (name: string): string =>
  readFileSync(
    resolve(process.cwd(), "test", "testdata", "evidence-file", `${name}.json`),
    "utf8",
  );
const ENCODING =
  "Not valid: the signature holds, but the checkpoint's claims are not in deterministic CBOR order, as the format requires.";

describe.each(["two-node-provider", "two-node-requester"])("%s", (name) => {
  it("the Evidence Graph page says it is the encoding, the signature holds and nothing shows a change after signing", async () => {
    document.body.replaceChildren();
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(JSON.parse(vector(name)), root, undefined, {});
    const copy = root.cloneNode(true) as Element;
    copy.querySelectorAll("style, script").forEach((e) => e.remove());
    const text = (copy.textContent ?? "").replace(/\s+/gu, " ");
    expect(text).toContain(ENCODING);
    expect(text).toContain(
      "Nothing here shows the content was changed after signing.",
    );
    expect(text).not.toMatch(
      /signature (is |was )?(invalid|failed|does not verify)|tampered|malformed/iu,
    );
  });

  it("the receipt entry refuses it and says why, never that the signature is bad (Sherlock2)", async () => {
    const result = await checkReceipt(vector(name));
    expect(result.kind).toBe("did_not_verify");
    expect(JSON.stringify(result)).toContain(
      "This bundle did not verify: do not rely on it The signature holds, but the checkpoint's claims are not in deterministic CBOR order, as the format requires. Nothing here shows the content was changed after signing.",
    );
    expect(JSON.stringify(result)).not.toMatch(/tampered|malformed/iu);
  });

  it("says nothing of an unchanged content when a disclosure does not match its record", async () => {
    const bundle = JSON.parse(vector(name)) as {
      records: { capsule_id: string }[];
      disclosures?: Record<string, unknown>;
    };
    bundle.disclosures = {
      ...bundle.disclosures,
      [bundle.records[0]!.capsule_id]: { agent_input: { changed: true } },
    };
    const result = await checkReceipt(JSON.stringify(bundle));
    expect(JSON.stringify(result)).not.toContain("Nothing here shows");
  });

  it("says nothing of an unchanged content when a record's signature also failed", async () => {
    const bundle = JSON.parse(vector(name)) as {
      records: { signature?: string }[];
    };
    bundle.records[0]!.signature = "AAAA";
    const result = await checkReceipt(JSON.stringify(bundle));
    expect(JSON.stringify(result)).not.toContain("Nothing here shows");
  });
});
