// What a copy says of the two agents' signatures on the agreement (#4284), decided by what the file carries, and the
// referee's closing line on a copy that holds one party's records (#4294). Only the first test pins the words; the rest
// read them from the wording pack, so a change of text changes the pack and that one test.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, ROOT } from "./receiptScripts.js";

const SELLER = JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "deal-v1", "counterparty-copy.bundle.json"), "utf8"));
const WORDS = JSON.parse(readFileSync(join(ROOT, "go", "receipt", "wording-en.json"), "utf8")).entries;
const PASS = { status: "pass", findings: [] };
const say = (...keys) => keys.map((k) => WORDS["deal." + k]).join(" ");
const AGENT = say("signature.agent_signed", "signature.no_person");
const NOT_FROM_BUYER = say("signature.says.seller", "signature.not_carried.seller", "signature.no_person");
const NOT_FROM_SELLER = say("signature.says.buyer", "signature.not_carried.buyer", "signature.agent_signed", "signature.no_person");

async function page({ assurance = {}, verification = {}, model: edit = () => {} } = {}) {
  const env = {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [], ...verification }),
    assurance: () => ({
      bundle_digest: "cb525e5c".padEnd(60, "0") + "b59a", witnesses: "withheld", countersignatures: [], report_checked: "pass",
      counterparty_half: null,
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
  const all = (selector) => [...host.L0.querySelectorAll(selector)];
  const row = all('[data-trust-row="counterparty_half"]')[0];
  return {
    line: all("[data-buyer-agent-signed]").map((e) => e.textContent),
    row: row === undefined ? "" : row.textContent,
    state: row === undefined ? null : row.getAttribute("data-check-state"),
    stamp: row === undefined ? null : row.getAttribute("data-stamp"),
    badge: all('[data-badge="counterparty_half"]').length,
    closing: all('[data-surface="closing"]').map((e) => e.textContent).join(""),
    text: [host.L0, host.L1, host.L2].map((e) => e.textContent).join("\n"),
  };
}

// The fixture is a seller's copy that carries the buyer's statements and not their agreement. These add it, as a
// record of the buyer's book that the report rule verified.
const buyersAgreement = (m) => {
  m.sealed_steps.find((s) => s.book.value === "other").kind.value = "agree";
};
const holdersAgreement = (m) => {
  m.sealed_steps.find((s) => s.book.value === "holder").kind.value = "agree";
};
// The books swap sides; the seller's own agreement goes, so the buyer's copy does not carry it.
const asBuyer = (m) => {
  m.role = "buyer";
  m.sealed_steps.forEach((s) => {
    if (s.kind.value === "agree") s.kind.value = "statement";
    s.book.value = s.book.value === "other" ? "holder" : "other";
  });
};
const audience = (name) => (m) => { m.audience = name; m.report.audience = name; };
const both = (...edits) => (m) => edits.forEach((e) => e(m));

// A copy that does not carry the other side's signature: never a badge, a stamp, or those words anywhere on it.
function notCarried(got, sentences, state = "reported") {
  expect(got.row).toContain(sentences);
  expect([got.state, got.stamp, got.badge]).toEqual([state, null, 0]);
  expect(got.line).toEqual([]);
  expect(got.text).not.toMatch(/both sides signed this|signed by both/i);
  expect(got.text).not.toContain(say("badge.signed"));
}

describe("#4284: what a copy says of the signatures is decided by what it carries", () => {
  it("says it in these words", () => {
    expect(AGENT).toBe("The buyer's agent signed this. Nothing here shows that a person approved it.");
    expect(NOT_FROM_BUYER).toBe("The seller says both sides signed. This copy does not carry the buyer's signature on the agreement. Nothing here shows that a person approved it.");
    expect(NOT_FROM_SELLER).toBe("The buyer says both sides signed. This copy does not carry the seller's signature on the agreement. The buyer's agent signed this. Nothing here shows that a person approved it.");
  });

  it("on a seller's copy without the buyer's agreement, says what the seller says and what is not carried", async () => {
    notCarried(await page(), NOT_FROM_BUYER);
  });

  it("on a copy that carries the buyer's agreement, keeps Both sides signed and says whose it is", async () => {
    const full = await page({ model: both(buyersAgreement, audience("adjudicator")) });
    expect(full.line).toEqual([AGENT]);
    expect(full.badge).toBe(1);
    expect(full.text).toContain(say("badge.signed"));
    expect(full.text).not.toContain(say("signature.not_carried.seller"));
    expect(full.text).not.toContain(say("signature.says.seller"));
    // Ticked only where this page checked the signature.
    expect(full.state).toBe("not_checked");
    const half = await page({ assurance: { counterparty_half: "verified" } });
    expect([half.line, half.state]).toEqual([[AGENT], "reported"]);
  });

  it("on the buyer's copy without the seller's agreement, says the same of the seller", async () => {
    for (const to of ["counterparty", "adjudicator", "audit"])
      notCarried(await page({ model: both(asBuyer, holdersAgreement, audience(to)) }), NOT_FROM_SELLER);
  });

  it("says nothing of it on the buyer's own page", async () => {
    const got = await page({ model: both(asBuyer, holdersAgreement, audience("keep")) });
    expect(got.line).toEqual([]);
    expect(got.text).not.toContain(say("signature.agent_signed"));
    expect(got.text).not.toContain(say("signature.not_carried.buyer"));
    expect(got.badge).toBe(1);
  });

  it("leaves out what the seller says where their report does not say both signed", async () => {
    const got = await page({ model: (m) => { m.agreement.value.state = "awaiting_agreement"; m.agreement.value.by = null; } });
    notCarried(got, say("signature.not_carried.seller", "signature.no_person"), "not_checked");
    expect(got.text).not.toContain(say("signature.says.seller"));
  });

  it("does not say no person approved on a copy that carries the buyer's approval", async () => {
    const approved = (m) => {
      const s = structuredClone(m.sealed_steps.find((x) => x.book.value === "other"));
      s.kind.value = "approval_notice";
      m.sealed_steps.push(s);
    };
    const full = await page({ model: both(buyersAgreement, approved) });
    expect(full.line).toEqual([say("signature.agent_signed")]);
    const short = await page({ model: approved });
    expect(short.row).toContain(say("signature.not_carried.seller"));
    expect(short.text).not.toContain(say("signature.no_person"));
  });

  // Without a passing report no receipt is drawn at all, so no line either.
  it("draws no receipt, so says nothing, where the signatures were not checked or the report failed", async () => {
    for (const report_checked of [null, "fail"])
      await expect(page({ assurance: { report_checked }, model: buyersAgreement })).rejects.toThrow("passing check");
  });

  it("says nothing of whose signature it is where a signature check failed", async () => {
    const failures = [
      { assurance: { counterparty_half: "failed" }, model: buyersAgreement },
      { assurance: { counterparty_half: "verified" }, model: (m) => { m.counterparty_half_page = "fail"; } },
      { assurance: { checks: { producer_signatures: { status: "fail", findings: [] } } }, model: buyersAgreement },
      { verification: { strict_fail: { signatures: true } }, model: buyersAgreement },
    ];
    for (const failure of failures) {
      const got = await page(failure);
      expect(got.line).toEqual([]);
      expect(got.text).not.toContain(say("signature.agent_signed"));
    }
  });
});

describe("#4294: a referee's copy with one party's records does not say Both books'", () => {
  const only = (book) => both((m) => { m.sealed_steps = m.sealed_steps.filter((s) => s.book.value === book); }, audience("adjudicator"));
  // This page ran the signatures check, or only the verifier reported it.
  const ran = { strict_pass: { signatures: true, checkpoint: true }, checks: ["graph closure", "interval coverage", "per record membership"].map((name) => ({ name, outcome: "verified" })) };

  it("names the one party whose records it holds, in both forms", async () => {
    for (const [book, party] of [["holder", "seller"], ["other", "buyer"]]) {
      for (const [verification, key] of [[ran, "closing.adjudicator"], [{}, "closing.reported.adjudicator"]]) {
        const got = await page({ verification, model: only(book) });
        expect(got.closing).toContain(say(key + ".one_book." + party));
        expect(got.closing).not.toContain("Both books");
      }
    }
  });

  it("says Both books' where the copy holds both", async () => {
    const got = await page({ model: audience("adjudicator") });
    expect(got.closing).toContain(say("closing.reported.adjudicator"));
  });

  it("names no party where the referee's own record is in the copy", async () => {
    const ruled = (m) => {
      const s = structuredClone(m.sealed_steps.find((x) => x.book.value === "holder"));
      s.book.value = "adjudicator";
      m.sealed_steps.push(s);
    };
    const got = await page({ model: both(only("holder"), ruled) });
    expect(got.closing).toContain(say("closing.reported.adjudicator.one_book"));
    expect(got.closing).not.toContain("Both books");
  });
});
