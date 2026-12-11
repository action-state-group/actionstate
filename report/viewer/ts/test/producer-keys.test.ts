// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#1418: the key that signed a Bundle's own records is a
// producer key, so its countersignature is never an independent one, on the
// page's stamps and in what the verifier report's reader takes as the holder.
import { sign as edSign } from "node:crypto";
import { describe, expect, it } from "vitest";
import {
  buildVerifiedBundleContext,
  bundleDigest,
  countersignV1SigningInput,
  createEd25519Identity,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { pageCountersignatureStamps } from "../src/verifier-report.js";
import { sealEvidenceBundle, TEST_KEYS } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function countersigned(signer: "a" | "c"): Promise<Obj> {
  const { bundle } = await sealEvidenceBundle({
    root: "deal",
    records: [{ capsule_id: "deal", key_id: TEST_KEYS.a }],
  });
  const identity = createEd25519Identity(
    new Uint8Array(32).fill(signer.charCodeAt(0)),
  );
  const unsigned = {
    type: "countersign/v1",
    signer: { id: "checker", key_id: TEST_KEYS[signer] },
    over: await bundleDigest(bundle),
    statement: {
      checks: [{ name: "chain consistency", result: "established" }],
      recomputed_at: "2026-09-15T00:00:00Z",
      scope: { ledger_id: "sealed-fixture-log", closure_depth: 2 },
    },
  };
  const signature = Buffer.from(
    edSign(null, countersignV1SigningInput(unsigned), identity.privateKey),
  ).toString("hex");
  return { ...bundle, countersignatures: [{ ...unsigned, signature }] };
}

const countersigners = [
  { name: "Checker Inc", key_ids: [TEST_KEYS.a, TEST_KEYS.c] },
];
const kinds = async (bundle: Obj): Promise<string[]> =>
  (
    await pageCountersignatureStamps(
      await buildVerifiedBundleContext(bundle, {
        countersigners: countersigners as never,
      }),
    )
  ).map((s) => s.kind);

describe("a countersignature by the records' own key", () => {
  it("is not independent", async () => {
    expect(await kinds(await countersigned("a"))).toEqual(["not-independent"]);
  });

  it("another key's stays independent", async () => {
    expect(await kinds(await countersigned("c"))).toEqual(["resolved"]);
  });

  it("is not drawn as independent on the page", async () => {
    const root = document.createElement("main");
    await renderEvidenceGraph(await countersigned("a"), root, undefined, {
      countersigners: countersigners as never,
    });
    expect(root.textContent).toMatch(/not independent/iu);
  });
});
