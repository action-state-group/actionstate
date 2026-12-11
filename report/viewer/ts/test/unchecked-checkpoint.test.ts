// SPDX-License-Identifier: BSD-3-Clause
// Runs in node with its own JSDOM document: signed fixtures do not verify
// under vitest's jsdom environment.
// capsule-viewer#1398: a bundle whose checkpoint signature was not checked is
// never read as checked, and never said to have failed. Each surface gets both
// readings of such a bundle: the pinned library's (plain claims `pass` with
// `checkpoint_unverified`) and the later one (`withheld` with the same
// finding, agent-action-capsule#907 and #910), made here by rewriting the
// context the pinned library builds.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { VerifiedBundleContext } from "@action-state-group/agent-action-capsule";

const later = vi.hoisted(() => ({
  value: undefined as undefined | "unsigned" | "uncovered",
}));

vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const actual =
    await original<typeof import("@action-state-group/agent-action-capsule")>();
  const withheld = { status: "withheld", findings: ["checkpoint_unverified"] };
  return {
    ...actual,
    buildVerifiedBundleContext: async (bundle: unknown) => {
      const context = await actual.buildVerifiedBundleContext(bundle);
      if (later.value === undefined) return context;
      const finding =
        later.value === "unsigned"
          ? "checkpoint_signature_absent"
          : "checkpoint_unverified";
      const { signedCheckpoint: _, ...strict } = context.strict!;
      return {
        ...context,
        verification: {
          ...context.verification,
          intervalCoverage: withheld,
          perRecordMembership: withheld,
        },
        strict: {
          ...strict,
          verdict: "INCOMPLETE",
          checkpointAuthenticated: false,
          claims: strict.claims.map((c) =>
            c.name === "checkpoint"
              ? { ...c, status: "withheld", findings: [finding] }
              : c,
          ),
        },
      } as VerifiedBundleContext;
    },
  };
});

const { buildResultRoot, buildVerifiedBundleContext } = await import(
  "@action-state-group/agent-action-capsule"
);
const { withNestedCases } = await import("../src/case-nested.js");
const { buildHistorySelectionModel, renderHistorySelectionModel } =
  await import("../src/history-selection-module.js");
const { describeContext } = await import("../src/presentation-registry.js");
const { packCitation } = await import("../src/studio-pack.js");
const { chartBundleSource } = await import("./helpers/chart-bundle.js");
const { makeCaseSet, nestCases } = await import("./helpers/case-set.js");
const { pickBundle } = await import("./helpers/history-selection-bundle.js");
const { sealEvidenceBundle } = await import("./helpers/sealed-bundle.js");

type Obj = Record<string, unknown>;

const page = new JSDOM().window;
globalThis.document = page.document;
globalThis.HTMLElement = page.HTMLElement;

const NOT_CHECKED = "packCitation: the bundle's checkpoint was not checked";
const DID_NOT_VERIFY = "packCitation: the bundle does not verify";

async function resultBundle(signCheckpoint: boolean): Promise<Obj> {
  const { source } = await chartBundleSource();
  return (await sealEvidenceBundle(source, { signCheckpoint })).bundle;
}

/** A disclosed payload changed after sealing: a real failure. */
function tampered(bundle: Obj): Obj {
  const copy = structuredClone(bundle);
  const disclosures = copy["disclosures"] as Record<string, Obj>;
  (disclosures[copy["root"] as string]!["agent_input"] as Obj)["added"] = true;
  return copy;
}

/** A checkpoint signature that is there and wrong: a real failure. */
function badSignature(bundle: Obj): Obj {
  const copy = structuredClone(bundle);
  const checkpoint = copy["checkpoint"] as Obj;
  const cose = Buffer.from(checkpoint["cose"] as string, "base64url");
  cose[cose.length - 1]! ^= 1;
  checkpoint["cose"] = cose.toString("base64url");
  return copy;
}

/** The readings of a bundle whose checkpoint was not checked, now and later. */
const UNCHECKED = [
  { name: "unsigned, pinned library", signed: false, reading: undefined },
  { name: "unsigned, later library", signed: false, reading: "unsigned" },
  { name: "signed by no covering key", signed: true, reading: "uncovered" },
] as const;

beforeEach(() => {
  later.value = undefined;
});

describe("packCitation", () => {
  it("cites a bundle whose checkpoint signature verified", async () => {
    const citation = await packCitation(await resultBundle(true));
    expect(citation.bundle_digest).toMatch(/^[0-9a-f]{64}$/u);
  });

  it.each(UNCHECKED)(
    "refuses, saying not checked: $name",
    async ({ signed, reading }) => {
      const bundle = await resultBundle(signed);
      later.value = reading;
      await expect(packCitation(bundle)).rejects.toThrow(NOT_CHECKED);
    },
  );

  it("says a real failure did not verify", async () => {
    for (const bundle of [
      tampered(await resultBundle(true)),
      tampered(await resultBundle(false)),
      badSignature(await resultBundle(true)),
    ])
      await expect(packCitation(bundle)).rejects.toThrow(DID_NOT_VERIFY);
  });
});

const UNCHECKED_TEXT =
  "This page did not check this file's checkpoint signature, so no receipts are shown from it.";

async function pickModel(bundle: Obj) {
  return buildHistorySelectionModel(await buildVerifiedBundleContext(bundle));
}

describe("the History pick page", () => {
  it("draws a pick whose checkpoint signature verified", async () => {
    const model = await pickModel((await pickBundle()).bundle);
    expect(model.state).toBe("pick");
    expect(model.rows).toHaveLength(2);
  });

  it.each(UNCHECKED)(
    "shows no receipts and says not checked: $name",
    async ({ signed, reading }) => {
      const { bundle } = await pickBundle({ unsigned: !signed });
      later.value = reading;
      const model = await pickModel(bundle);
      expect(model).toEqual({ state: "unchecked" });
      const L0 = document.createElement("div");
      renderHistorySelectionModel(model, { L0 });
      expect(L0.querySelector("h2")?.textContent).toBe(
        "This page could not confirm this file",
      );
      expect(L0.querySelector("p")?.textContent).toBe(UNCHECKED_TEXT);
      expect(L0.querySelectorAll('[data-hs="row"]')).toHaveLength(0);
    },
  );

  it("keeps its words for a real failure", async () => {
    const signed = (await pickBundle()).bundle;
    const badRoot = (await pickBundle({ unsigned: true, rootSignature: "bad" }))
      .bundle;
    for (const bundle of [badSignature(signed), badRoot])
      expect(await pickModel(bundle)).toEqual({ state: "unverified" });
  });
});

describe("the descriptor", () => {
  // Not changed: `verified` is the gate for drawing a page, and the page says
  // what was not checked (contract section 4.2).
  it("still lets a page with an unsigned checkpoint be drawn", async () => {
    const context = await buildVerifiedBundleContext(await resultBundle(false));
    expect(describeContext(context).verified).toBe(true);
  });
});

/** A case set whose one case is a nested bundle, as sealed or with the nested checkpoint's signature removed. */
async function nestedEvidence(signed: boolean): Promise<string[]> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
  await nestCases(source, { cases: 1 });
  if (!signed) {
    const payloads = (source["extensions"] as Obj)[
      "evidencebook/payloads"
    ] as Record<string, string>;
    const [old] = Object.keys(payloads) as [string];
    const nested = JSON.parse(
      Buffer.from(payloads[old]!, "base64url").toString("utf8"),
    ) as Obj;
    delete (nested["checkpoint"] as Obj)["cose"];
    const bytes = Buffer.from(JSON.stringify(nested));
    const commitment = createHash("sha256").update(bytes).digest("hex");
    delete payloads[old];
    payloads[commitment] = bytes.toString("base64url");
    const header = Object.values(source["disclosures"] as Record<string, Obj>)
      .map((d) => d["agent_input"] as Obj)
      .find((h) => (h?.["payload_commitments"] as string[])?.[0] === old)!;
    header["payload_commitments"] = [commitment];
    (header["statement"] as Obj)["bundle_digest"] = (
      await buildVerifiedBundleContext(nested)
    ).verification.bundleDigest;
  }
  const { bundle } = await sealEvidenceBundle(source);
  const context = await buildVerifiedBundleContext(bundle);
  const root = await withNestedCases(await buildResultRoot(context), bundle);
  return root.claims
    .flatMap((c) => c.evidence.map((e) => e.digest))
    .filter((digest) => digest.startsWith("nested:"));
}

describe("a nested case bundle", () => {
  it("is opened when its checkpoint is signed, and not when it is not", async () => {
    expect((await nestedEvidence(true)).length).toBeGreaterThan(0);
    expect(await nestedEvidence(false)).toEqual([]);
  });
});

describe("a record list's checkpoint standing (#762, #1398)", () => {
  it.each([
    { signCheckpoint: true, seal: "checkpointed" },
    { signCheckpoint: false, seal: "checkpoint not checked here" },
  ])("reads $seal", async ({ signCheckpoint, seal }) => {
    const { bundle } = await sealEvidenceBundle(
      {
        root: "only",
        records: [
          {
            capsule_id: "only",
            action_type: "fyi",
            action_id: "order-1",
            timestamp: "2026-11-29T12:00:00Z",
          },
        ],
      },
      { signCheckpoint },
    );
    const view = new JSDOM("<main></main>").window;
    Object.assign(globalThis, {
      window: view,
      document: view.document,
      HTMLElement: view.HTMLElement,
      Node: view.Node,
    });
    const { renderEvidenceGraph } = await import(
      "../src/evidence-graph-view.js"
    );
    const root = view.document.querySelector("main")!;
    await renderEvidenceGraph(bundle, root);
    expect(
      root.querySelector('[data-records="listed"] [data-seal]')?.textContent,
    ).toBe(seal);
  });
});
