// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom

// A signature this page could not check (ML-DSA) is never drawn as failed
// (capsule-viewer#1066). Showing it verified waits on agent-action-capsule#901.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, expect, it, vi } from "vitest";
import * as aac from "@action-state-group/agent-action-capsule";
import { contractReportWords } from "../src/contract-report-wording.js";
import { readerCardSignature } from "../src/card-signature.js";
import { dealStandaloneReportFailures } from "../src/deal-standalone-report.js";
import { ladder, renderRecordPage } from "../src/record-page.js";

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const real =
    await original<typeof import("@action-state-group/agent-action-capsule")>();
  return {
    ...real,
    verifyProducerEnvelope: vi.fn(real.verifyProducerEnvelope),
    isVerifiedBundleContext: vi.fn(real.isVerifiedBundleContext),
  };
});

type Obj = Record<string, any>;

const read = (...path: string[]): Obj =>
  JSON.parse(readFileSync(resolve(process.cwd(), ...path), "utf8"));

const keep = (): Obj =>
  read(
    "..",
    "tests",
    "testdata",
    "receipt",
    "main-standalone-keep.bundle.json",
  );

afterEach(() => vi.mocked(aac.verifyProducerEnvelope).mockClear());

const notChecked = {
  ok: false,
  findings: [],
  signatureNotChecked: "no ML-DSA here",
} as never;
const unresolved = {
  ok: false,
  findings: [{ code: "envelope_key_unresolved", detail: "no key" }],
} as never;

for (const [name, answer] of [
  ["no verifier here", notChecked],
  ["no candidate key", unresolved],
] as const) {
  it(`gives a standalone report no answer, never a failure: ${name}`, async () => {
    vi.mocked(aac.verifyProducerEnvelope).mockResolvedValue(answer);
    expect(await dealStandaloneReportFailures(keep())).toBeNull();
  });

  it(`still reports another failed check: ${name}`, async () => {
    vi.mocked(aac.verifyProducerEnvelope).mockResolvedValue(answer);
    const bundle = keep();
    bundle.checkpoint.root = "0".repeat(64);
    expect(await dealStandaloneReportFailures(bundle)).toEqual(["checkpoint"]);
  });
}

it("draws an unchecked record signature as not checked, and names ML-DSA", async () => {
  const vectors = read(
    "test",
    "testdata",
    "aac-vectors",
    "bundle",
    "strict",
    "vectors.json",
  );
  const context = await aac.buildVerifiedBundleContext(
    vectors.cases.find((c: Obj) => c.id === "pos-signed-whole-log").bundle,
  );
  const [first] = context.recordIndex.keys();
  const unchecked = {
    ...context,
    strict: {
      ...context.strict!,
      records: context.strict!.records.map((r) => ({
        ...r,
        signature: "unchecked" as const,
      })),
    },
  };
  const rung = ladder(
    {
      context: unchecked,
      capsuleId: first!,
      stamps: [],
      result: undefined,
      voice: "shared",
    },
    await contractReportWords("generic"),
  ).find((r) => r.n === 3)!;
  expect(rung.status).toBe("NOT_CHECKED");
});

it("keeps the History card's signature not checked for an unchecked record", async () => {
  vi.mocked(aac.isVerifiedBundleContext).mockReturnValueOnce(true);
  const context = {
    root: "r",
    strict: { records: [{ capsuleId: "r", signature: "unchecked" }] },
  };
  expect((await readerCardSignature(context)).status).toBe("NOT_CHECKED");
});

it("without crypto.subtle, an ML-DSA record's signature is not checked", async () => {
  vi.stubGlobal("crypto", {
    getRandomValues: crypto.getRandomValues.bind(crypto),
  });
  try {
    const context = await aac.buildVerifiedBundleContext(
      read("test", "fixtures", "mldsa", "key-unresolved.bundle.json"),
    );
    const [first] = context.recordIndex.keys();
    const rung = ladder(
      {
        context,
        capsuleId: first!,
        stamps: [],
        result: undefined,
        voice: "shared",
      },
      await contractReportWords("generic"),
    ).find((r) => r.n === 3)!;
    expect(rung.status).toBe("NOT_CHECKED");
    expect((await readerCardSignature(context)).status).toBe("NOT_CHECKED");
  } finally {
    vi.unstubAllGlobals();
  }
});

it("fails the signer when the other record is known bad, though one is unchecked", async () => {
  vi.mocked(aac.verifyProducerEnvelope)
    .mockResolvedValueOnce(notChecked)
    .mockResolvedValueOnce({ ok: false, findings: [] } as never);
  expect(await dealStandaloneReportFailures(keep())).toEqual(["signer"]);
});

it("fails the signer when key_id cannot name the envelope's kid", async () => {
  vi.mocked(aac.verifyProducerEnvelope).mockResolvedValue({
    ok: false,
    kid: new Uint8Array(32),
    findings: [{ code: "envelope_key_unresolved", detail: "no key" }],
  } as never);
  expect(await dealStandaloneReportFailures(keep())).toEqual(["signer"]);
});

it("without crypto.subtle, still reports a wrong checkpoint", async () => {
  vi.stubGlobal("crypto", {
    getRandomValues: crypto.getRandomValues.bind(crypto),
  });
  try {
    expect(await dealStandaloneReportFailures(keep())).toBeNull();
    const bundle = keep();
    bundle.checkpoint.root = "0".repeat(64);
    expect(await dealStandaloneReportFailures(bundle)).toEqual(["checkpoint"]);
    const unsigned = keep();
    unsigned.extensions["x-deal-report/v0"].record.signature = "";
    expect(await dealStandaloneReportFailures(unsigned)).toEqual(["signer"]);
  } finally {
    vi.unstubAllGlobals();
  }
});

it.each([
  ["3830", "-49 · ML-DSA-65"],
  ["3831", "-50 · ML-DSA-87"],
])("names the ML-DSA algorithm of an envelope (%s)", async (cbor, name) => {
  const bundle = read(
    "test",
    "fixtures",
    "mldsa",
    "key-unresolved.bundle.json",
  );
  bundle.records[0].signature = bundle.records[0].signature.replace(
    "013830",
    `01${cbor}`,
  );
  const context = await aac.buildVerifiedBundleContext(bundle);
  const page = renderRecordPage(
    {
      context,
      capsuleId: bundle.records[0].capsule_id,
      stamps: [],
      result: undefined,
      voice: "shared",
    },
    await contractReportWords("generic"),
  );
  expect(page.textContent).toContain(name);
});
