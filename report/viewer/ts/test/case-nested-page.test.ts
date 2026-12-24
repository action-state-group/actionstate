// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// actionstate#3110: whatever keys a page holds, an ML-DSA case set reads
// "Incomplete" without its key and "Conflicting" (the page's word for a failed
// check) on a bad signature, never "Passed".
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parseCoseKey } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";

type Obj = Record<string, unknown>;
const read = (path: string) =>
  JSON.parse(readFileSync(resolve(process.cwd(), path), "utf8")) as {
    candidate_keys: string[];
    bundle: Obj;
  };
const cases = read("test/testdata/ml-dsa-case-set.json");
const other = read("../tests/testdata/verifier/mldsa-record.json");
const parse = (hex: string[]) =>
  hex.map((h) => parseCoseKey(Uint8Array.from(Buffer.from(h, "hex"))));

/** The page's "Record integrity" line. */
async function integrity(bundle: Obj, keys: string[]): Promise<string> {
  const root = document.createElement("main");
  await renderEvidenceGraph(structuredClone(bundle), root, undefined, {
    candidateKeys: parse(keys),
  });
  const leaves = [...root.querySelectorAll("*")]
    .filter((e) => e.children.length === 0)
    .map((e) => e.textContent?.trim() ?? "")
    .filter((t) => t !== "");
  return leaves[leaves.indexOf("Record integrity") + 1]!;
}

describe("an ML-DSA case set page", async () => {
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );

  it.runIf(capable)("passes under its own key", async () => {
    expect(await integrity(cases.bundle, cases.candidate_keys)).toBe("Passed");
  });

  it.runIf(capable)("is not checked under a key it lacks", async () => {
    expect(await integrity(cases.bundle, other.candidate_keys)).toBe(
      "Incomplete",
    );
  });

  it.runIf(capable)("fails on a bad signature under its key", async () => {
    const bundle = structuredClone(cases.bundle);
    const record = (bundle.records as Obj[])[0]!;
    const s = String(record.signature);
    record.signature = s.slice(0, -2) + (s.endsWith("00") ? "01" : "00");
    expect(await integrity(bundle, cases.candidate_keys)).toBe("Conflicting");
  });
});
