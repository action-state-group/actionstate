// The line a seller is told beside the signatures (#4284): the buyer's agent signed, and nothing shows a person approved.
// It asserts a signature, so it is said only where the buyer's signature was verified: absent, unchecked and failed
// signatures say nothing. The buyer's own page never says it.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, ROOT } from "./receiptScripts.js";

const SELLER = JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "deal-v1", "counterparty-copy.bundle.json"), "utf8"));
const LINE = "The buyer's agent signed this. Nothing here shows that a person approved it.";
const PASS = { status: "pass", findings: [] };

async function said({ assurance = {}, verification = {}, model: edit = () => {} } = {}) {
  const env = {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [], ...verification }),
    assurance: () => ({
      bundle_digest: "cb525e5c".padEnd(60, "0") + "b59a", witnesses: "withheld", countersignatures: [], report_checked: "pass",
      counterparty_half: "verified",
      checks: { producer_signatures: PASS, interval_coverage: PASS, graph_closure: PASS, per_record_membership: PASS, checkpoint: PASS },
      ...assurance,
    }),
  };
  const bundle = structuredClone(SELLER);
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", env);
  const model = await module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
  edit(model);
  const el = () => lib.document.createElement("div");
  const host = { L0: el(), L1: el(), L2: el(), depth: "L2" };
  module.render(model, host, {});
  return [...host.L0.querySelectorAll("[data-buyer-agent-signed]")].map((e) => e.textContent);
}

// The fixture is a seller's copy that carries the buyer's statements and not their agreement. These add it, as a
// record of the buyer's book that the report rule verified.
const buyersAgreement = (m) => {
  m.sealed_steps.find((s) => s.book.value === "other").kind.value = "agree";
};
const asBuyer = (m) => {
  m.role = "buyer";
  m.sealed_steps.forEach((s) => { s.book.value = s.book.value === "other" ? "holder" : "other"; });
};

describe("#4284: the seller is told that the buyer's agent signed", () => {
  it("says it where the buyer's carried half verified, or the buyer's agreement is a verified record", async () => {
    expect(await said()).toEqual([LINE]);
    expect(await said({ assurance: { counterparty_half: null }, model: buyersAgreement })).toEqual([LINE]);
  });

  it("says nothing where the copy carries no signature of the buyer's on the agreement", async () => {
    expect(await said({ assurance: { counterparty_half: null } })).toEqual([]);
  });

  // Without a passing report no receipt is drawn at all, so no line either.
  it("draws no receipt, so says nothing, where the signatures were not checked or the report failed", async () => {
    for (const report_checked of [null, "fail"])
      await expect(said({ assurance: { report_checked }, model: buyersAgreement })).rejects.toThrow("passing check");
  });

  it("says nothing where a signature check failed", async () => {
    expect(await said({ assurance: { counterparty_half: "failed" }, model: buyersAgreement })).toEqual([]);
    expect(await said({ model: (m) => { m.counterparty_half_page = "fail"; } })).toEqual([]);
    expect(await said({ assurance: { checks: { producer_signatures: { status: "fail", findings: [] } } } })).toEqual([]);
    expect(await said({ verification: { strict_fail: { signatures: true } } })).toEqual([]);
  });

  it("says it on the buyer's copy made for the seller, and not on the buyer's other copies", async () => {
    const copy = (audience) => (m) => { asBuyer(m); holdersAgreement(m); m.audience = audience; };
    expect(await said({ assurance: { counterparty_half: null }, model: copy("counterparty") })).toEqual([LINE]);
    for (const audience of ["keep", "adjudicator", "audit"])
      expect(await said({ assurance: { counterparty_half: null }, model: (m) => { copy(audience)(m); m.report.audience = audience; } })).toEqual([]);
  });

  it("says nothing on the buyer's copy where the seller signed nothing", async () => {
    const alone = (counted) => (m) => {
      m.role = "buyer";
      m.sealed_steps = m.sealed_steps.filter((s) => s.book.value !== "other");
      m.rests_on.counterparty = counted === null ? null : { counted, fork_at: null, conflict: null };
      holdersAgreement(m);
    };
    expect(await said({ model: alone(null) })).toEqual([]);
    expect(await said({ model: alone(0) })).toEqual([]);
    // The report counted the seller's signed records, and the copy carries none of them.
    expect(await said({ model: alone(1) })).toEqual([LINE]);
  });
});

function holdersAgreement(m) {
  m.sealed_steps.find((s) => s.book.value === "holder").kind.value = "agree";
}
