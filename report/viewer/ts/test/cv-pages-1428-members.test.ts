// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1428 item 1: each copy a two-sided receipt carries is verified with the reader's ML-DSA keys, in the
// receipt module's member context and in the Technical details' member records.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";

const asked: { bundle: unknown; options: unknown }[] = [];
vi.mock("@action-state-group/agent-action-capsule", async (importOriginal) => {
  const real =
    await importOriginal<
      typeof import("@action-state-group/agent-action-capsule")
    >();
  return {
    ...real,
    buildVerifiedBundleContext: (bundle: unknown, options?: unknown) => {
      asked.push({ bundle, options });
      return real.buildVerifiedBundleContext(bundle, options as never);
    },
  };
});
const { parseCoseKey } = await import(
  "@action-state-group/agent-action-capsule"
);
const { renderReceipt } = await import("../src/receipt.js");

const read = (...parts: string[]): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "..", "tests", ...parts), "utf8"),
  ) as Record<string, unknown>;

describe("a two-sided receipt's carried copies and the reader's ML-DSA keys (#1428)", () => {
  it("verifies every carried copy with the candidate keys", async () => {
    const vector = read("testdata", "verifier", "mldsa-record.json") as {
      candidate_keys: string[];
    };
    const keys = vector.candidate_keys.map((hex) =>
      parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
    );
    const bundle = read(
      "testdata",
      "receipt",
      "bilateral-settled-keep.bundle.json",
    );
    const composed = (bundle["extensions"] as Record<string, any>)[
      "composed/v1"
    ]; // eslint-disable-line @typescript-eslint/no-explicit-any
    const members = composed["members"] as { bundle: unknown }[];
    expect(members.length).toBeGreaterThan(1);
    const host = document.createElement("div");
    document.body.append(host);
    asked.length = 0;
    const drawn = await renderReceipt(bundle, host, {
      verifierReport: read(
        "testdata",
        "receipt",
        "bilateral-settled-keep.verify.json",
      ),
      depth: "L2",
      candidateKeys: keys,
    });
    expect(drawn.kind).toBe("checked");
    for (const member of members) {
      const calls = asked.filter(
        (a) => JSON.stringify(a.bundle) === JSON.stringify(member.bundle),
      );
      expect(calls.length).toBeGreaterThan(0);
      // A copy of the keys, with the same bytes (never the caller's own array).
      for (const call of calls)
        expect(
          JSON.stringify(
            (call.options as Record<string, unknown>)["candidateKeys"],
            (_k, v) =>
              ArrayBuffer.isView(v)
                ? [...new Uint8Array(v.buffer, v.byteOffset, v.byteLength)]
                : v,
          ),
        ).toBe(
          JSON.stringify(keys, (_k, v) =>
            ArrayBuffer.isView(v)
              ? [...new Uint8Array(v.buffer, v.byteOffset, v.byteLength)]
              : v,
          ),
        );
    }
    document.body.replaceChildren();
  });
});

describe("the keys reach the carried copies however the page is drawn (#1428)", () => {
  it("a context the caller built is drawn with the caller's keys, and a later change of the caller's array changes nothing", async () => {
    const { buildVerifiedBundleContext } = await import(
      "@action-state-group/agent-action-capsule"
    );
    const { renderEvidenceGraph } = await import("../src/browser.js");
    const { candidateKeysOf } = await import("../src/candidate-keys.js");
    const bundle = read(
      "testdata",
      "receipt",
      "bilateral-settled-keep.bundle.json",
    );
    const keys: unknown[] = [{ stub: true }];
    const context = await buildVerifiedBundleContext(bundle);
    const host = document.createElement("div");
    document.body.append(host);
    await renderEvidenceGraph(context, host, undefined, {
      candidateKeys: keys as never,
    });
    keys.length = 0;
    expect(candidateKeysOf(context.bundle)).toHaveLength(1);
    document.body.replaceChildren();
  });
});

describe("the keys belong to one render (#1428)", () => {
  it("a later render of the same context with no keys does not inherit them, and a key's bytes changed by the caller change nothing", async () => {
    const { buildVerifiedBundleContext } = await import(
      "@action-state-group/agent-action-capsule"
    );
    const { renderEvidenceGraph } = await import("../src/browser.js");
    const { candidateKeysOf, snapshotCandidateKeys } = await import(
      "../src/candidate-keys.js"
    );
    const bundle = read(
      "testdata",
      "receipt",
      "bilateral-settled-keep.bundle.json",
    );
    const context = await buildVerifiedBundleContext(bundle);
    const host = document.createElement("div");
    document.body.append(host);
    const keys = [{ kty: 7, pub: new Uint8Array([1, 2, 3]) }];
    await renderEvidenceGraph(context, host, undefined, {
      candidateKeys: keys as never,
    });
    keys[0]!.pub[0] = 9;
    expect(
      (candidateKeysOf(context.bundle) as unknown as { pub: Uint8Array }[])[0]!
        .pub[0],
    ).toBe(1);
    expect(snapshotCandidateKeys(undefined)).toBeUndefined();
    await renderEvidenceGraph(context, host);
    expect(candidateKeysOf(context.bundle)).toBeUndefined();
    document.body.replaceChildren();
  });
});

describe("the options the caller gave still reach the render when keys are given (#1428)", () => {
  it("a registry given beside the keys is the one consulted", async () => {
    const { renderEvidenceGraph } = await import("../src/browser.js");
    const bundle = read(
      "testdata",
      "receipt",
      "bilateral-settled-keep.bundle.json",
    );
    let asked = 0;
    const registry = {
      resolve: async () => {
        asked++;
        return { kind: "no-presentation", refused: [] } as never;
      },
    };
    const host = document.createElement("div");
    document.body.append(host);
    await renderEvidenceGraph(bundle, host, undefined, {
      registry: registry as never,
      candidateKeys: [],
    });
    expect(asked).toBeGreaterThan(0);
    document.body.replaceChildren();
  });
});
