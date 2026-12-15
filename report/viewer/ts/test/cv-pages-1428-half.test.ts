// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1428 item 1: the other side's half is verified with the reader's ML-DSA keys, and a half whose agreement
// signature this page could not check reads not checked, never fail. The fixture is a real keep copy; the library's answer
// for the half is what its own ML-DSA vector gives without the key (signature "unchecked", verdict INCOMPLETE, the
// bundle still verified), set here because the fixture's agreement is signed with Ed25519.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const asked: { bundle: unknown; options: unknown }[] = [];
const unchecked = new Set<string>();
vi.mock("@action-state-group/agent-action-capsule", async (importOriginal) => {
  const real =
    await importOriginal<
      typeof import("@action-state-group/agent-action-capsule")
    >();
  return {
    ...real,
    buildVerifiedBundleContext: async (bundle: unknown, options?: unknown) => {
      asked.push({ bundle, options });
      const context = await real.buildVerifiedBundleContext(
        bundle,
        options as never,
      );
      if (context.strict === undefined) return context;
      const records = context.strict.records.map((r) =>
        unchecked.has(r.capsuleId) ? { ...r, signature: "unchecked" } : r,
      );
      return unchecked.size === 0 ||
        !context.strict.records.some((r) => unchecked.has(r.capsuleId))
        ? context
        : {
            ...context,
            strict: { ...context.strict, verdict: "INCOMPLETE", records },
          };
    },
  };
});
const { buildVerifiedBundleContext } = await import(
  "@action-state-group/agent-action-capsule"
);
const { checkCounterpartyHalfLines } = await import(
  "../src/counterparty-half.js"
);

const load = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;
const HALF = "x-deal-v1-counterparty-half";

describe("the other side's half and the reader's ML-DSA keys (#1428)", () => {
  it("builds the half with the reader's candidate keys", async () => {
    const b = load("buyer-paid/keep-copy.bundle.json");
    const keys = [{ stub: true }] as never;
    asked.length = 0;
    unchecked.clear();
    await checkCounterpartyHalfLines(await buildVerifiedBundleContext(b), keys);
    const forHalf = asked.find(
      (a) => (a.options as Obj | undefined)?.["candidateKeys"] === keys,
    );
    expect(forHalf).toBeDefined();
    expect(JSON.stringify(forHalf!.bundle)).toBe(
      JSON.stringify(b["extensions"][HALF]["bundle"]),
    );
  });

  it("a half whose agreement signature could not be checked claims nothing, never fail", async () => {
    const b = load("buyer-paid/keep-copy.bundle.json");
    const half = b["extensions"][HALF]["bundle"];
    unchecked.clear();
    unchecked.add(half["records"][0]["capsule_id"]);
    const result = await checkCounterpartyHalfLines(
      await buildVerifiedBundleContext(b),
    );
    unchecked.clear();
    expect(result?.finding ?? null).not.toBe("fail");
    expect(result?.lines.signature ?? null).not.toBe("fail");
  });

  it("a half whose signature could not be checked still fails when its payload was changed", async () => {
    const b = load("buyer-paid/keep-copy.bundle.json");
    const half = b["extensions"][HALF]["bundle"];
    const payloads = half["extensions"]["evidencebook/payloads"] as Obj;
    for (const key of Object.keys(payloads)) payloads[key] = "e30";
    unchecked.clear();
    unchecked.add(half["records"][0]["capsule_id"]);
    const result = await checkCounterpartyHalfLines(
      await buildVerifiedBundleContext(b),
    );
    unchecked.clear();
    expect(result?.finding).toBe("fail");
  });

  it("an altered half is still a failure", async () => {
    const b = load("buyer-paid/keep-copy.bundle.json");
    const half = b["extensions"][HALF]["bundle"];
    const sig = half["records"][0]["signature"] as string;
    half["records"][0]["signature"] =
      (sig[0] === "0" ? "1" : "0") + sig.slice(1);
    unchecked.clear();
    const result = await checkCounterpartyHalfLines(
      await buildVerifiedBundleContext(b),
    );
    expect(result?.finding).toBe("fail");
  });
});
