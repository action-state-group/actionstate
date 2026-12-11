// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1422: the receipt says its verification covers every step
// only when the page checked every step's record and its place in the log.
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, readBundle, readVerify } from "./receiptScripts.js";

const NAME = "main-buyer-keep";
const FULL = "covers every step's sealed record";

async function scope(edit = () => {}, strict, editVerify = () => {}) {
  const bundle = readBundle(NAME);
  edit(bundle);
  const verify = readVerify(NAME);
  editVerify(verify);
  const context = standInContext(bundle, { verify });
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  const model = await module.buildModel(strict ? { ...context, strict: { kindOk: true, ...strict } } : context);
  const root = lib.document.createElement("div");
  lib.document.body.appendChild(root);
  module.render(model, { L0: root, L1: root, L2: root, depth: "L2" });
  const note = root.querySelector("[data-scope]");
  const all = [...root.querySelectorAll("p")].some((p) => p.textContent.includes(FULL));
  return { said: note?.getAttribute("data-scope") ?? (all ? "all" : null), text: (note ?? root).textContent, steps: model.steps, verification: model.verification, page: root.textContent };
}

const cited = (steps) => steps.find((s) => s.section !== "report").capsule_id;

describe("what the receipt says its verification covers", () => {
  it("says every step when each record is here with its place in the log", async () => {
    const page = await scope();
    expect(page.said).toBe("all");
  });

  it("counts the steps when a step's record is not in this copy", async () => {
    const { steps } = await scope();
    const gone = cited(steps);
    const page = await scope((b) => {
      b.records = b.records.filter((r) => r.capsule_id !== gone);
    });
    expect(page.said).toBe("some");
    expect(page.text).not.toContain(FULL);
    expect(page.text).toMatch(/only some steps \(\d+ of them\)/);
  });

  it("counts the steps when a record has no place in the log", async () => {
    const { steps } = await scope();
    const gone = cited(steps);
    const page = await scope((b) => {
      delete b.completeness_certificate.memberships[gone];
    });
    expect(page.said).toBe("some");
    expect(page.text).toContain(`only some steps (${steps.length - 1} of them)`);
  });

  it("claims no step when the page did not check the checkpoint", async () => {
    const page = await scope(undefined, { verdict: "INCOMPLETE", claims: [{ name: "checkpoint", status: "withheld", findings: [] }] });
    expect(page.said).toBe("none");
    expect(page.text).toContain("did not verify any step's place");
  });

  it("claims no WITHHELD step is at its place in the log when the checkpoint was not checked", async () => {
    const page = await scope(undefined, { verdict: "INCOMPLETE", claims: [{ name: "checkpoint", status: "withheld", findings: [] }] });
    expect(page.page).not.toContain("proven present and unchanged, at their place in the log");
  });

  it("reads incomplete, never verified, with records not yet checkpointed", async () => {
    const page = await scope(undefined, {
      verdict: "INVALID",
      refusals: [],
      claims: [{ name: "checkpoint", status: "pass", findings: [] }],
    });
    expect(page.verification.outcome).toBe("incomplete");
    expect(page.verification.checks.at(-1)).toMatchObject({ name: "records not yet checkpointed", outcome: "not_checked" });
  });

  it("counts a signature it could not check (an ML-DSA record without its key) beside the unsigned ones", async () => {
    const id = "ab".repeat(32);
    const page = await scope(undefined, {
      verdict: "INCOMPLETE",
      claims: [{ name: "signatures", status: "withheld", findings: [`producer_signature_unchecked:${id}`] }],
    });
    expect(page.verification.outcome).toBe("incomplete");
    expect(page.verification.unsigned).toMatchObject({ records: 1 });
  });

  it("reads incomplete with records not yet checkpointed and an unsigned record beside them, never failed", async () => {
    const id = "ab".repeat(32);
    const page = await scope(undefined, {
      verdict: "INVALID",
      refusals: [],
      claims: [
        { name: "checkpoint", status: "pass", findings: [] },
        { name: "signatures", status: "withheld", findings: [`producer_signature_unclaimed:${id}`] },
      ],
    });
    expect(page.verification.outcome).toBe("incomplete");
    expect(page.verification.checks.map((c) => c.outcome)).not.toContain("failed");
  });

  it("does not say a WITHHELD step is at its place in the log when that step has none", async () => {
    const { steps } = await scope();
    const id = steps.find((x) => x.section !== "report").capsule_id;
    const strict = { verdict: "INVALID", refusals: [], claims: [{ name: "checkpoint", status: "pass", findings: [] }] };
    const withheld = (verify) => {
      for (const d of verify.disclosures) if (d.capsule_id === id) d.status = "withheld";
    };
    // The step is WITHHELD and has its place: the sentence is said.
    const placed = await scope((b) => {}, strict, withheld);
    expect(placed.page).toContain("proven present and unchanged, at their place in the log");
    // The same step has no place in the log (not yet in a checkpoint): it is not said.
    const unplaced = await scope((b) => { delete b.completeness_certificate.memberships[id]; }, strict, withheld);
    expect(unplaced.page).not.toContain("proven present and unchanged, at their place in the log");
  });
});
