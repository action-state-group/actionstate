// SPDX-License-Identifier: Apache-2.0
// actionstate#4008: a row of the checks list states its result only where the check passed or was reported. Not checked
// or failed, its title asks the question and the folded row says why.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const read = (file) => JSON.parse(readFileSync(join(DATA, file), "utf8"));
const COPIES = {
  shared: { bundle: read("counterparty-copy.bundle.json"), says: "The other side's half matches the holder's", holder: "seller" },
  adjudicator: { bundle: read("view-model/adjudicator-copy.bundle.json"), says: "The seller's half matches the buyer's", holder: "buyer" },
};
const PASS = { status: "pass", findings: [] };
const NAMES = ["producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"];
const checks = (of) => ({ ...Object.fromEntries(NAMES.map((n) => [n, of])), witnesses: { status: "withheld", findings: ["witness_receipt_absent"] } });

async function rows(bundle, assurance, ran = [], strict = undefined) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: ran, strict_pass: strict }),
    assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS), ...assurance }),
  });
  const context = { bundle: structuredClone(bundle), records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, await module.buildModel(context), "L2");
  return (key) => {
    const row = host.L0.querySelector(`li[data-trust-row="${key}"]`);
    if (row === null) return null;
    const note = row.querySelector("summary .cv-rcpt-proof__note");
    return [row.getAttribute("data-check-state"), row.querySelector(".cv-rcpt-proof__label").textContent, note === null ? null : note.textContent];
  };
}

const HALF = "Whether the two halves match";

describe.each(Object.entries(COPIES))("the other half on the %s copy", (_, { bundle, says }) => {
  it.each([
    ["no answer", {}, ["not_checked", "No signed agreement from the other side in this copy", null]],
    ["a checkpoint the page could not check", { counterparty_half: "verified", counterparty_half_page: "checkpoint_not_checked" },
      ["not_checked", HALF, "Not checked here: this page couldn't check the signature on the checkpoint in their half."]],
    ["a failed one", { counterparty_half: "failed" }, ["failed", HALF, "Failed: this check did not pass."]],
    ["one the verifier reported", { counterparty_half: "verified" }, ["reported", says, null]],
    ["one the page checked", { counterparty_half: "verified", counterparty_half_page: "pass" }, ["passed", says, null]],
  ])("is headed by what was checked: %s", async (_, assurance, expected) => {
    expect((await rows(bundle, assurance))("counterparty_half")).toEqual(expected);
  });
});

const TITLES = {
  producer_signatures: "Whether each record is signed by a key the deal names",
  interval_coverage: "Whether a step is missing from first to last",
  graph_closure: "Whether the records it points to are here",
  per_record_membership: "Whether every step is in this deal's log",
  checkpoint: "Whether anything was changed after sealing",
};

describe.each(Object.entries(COPIES))("the proof rows on the %s copy", (_, { bundle }) => {
  it.each([
    ["not_checked", null, "Not checked here: no check gave this page an answer."],
    ["failed", checks({ status: "fail", findings: [] }), "Failed: this check did not pass."],
  ])("ask the question where %s", async (state, given, reason) => {
    const row = await rows(bundle, { checks: given });
    for (const [key, title] of Object.entries(TITLES)) expect([key, row(key)]).toEqual([key, [state, title, reason]]);
  });
});

describe("the other rows that state a result", () => {
  it("says no verifier answered, not that nothing checked, where the page ran the test itself", async () => {
    const row = await rows(COPIES.shared.bundle, { checks: null }, [{ name: "graph closure", outcome: "verified" }]);
    expect(row("graph_closure")).toEqual(["not_checked", TITLES.graph_closure, "Not checked here: this page has no verifier's answer for this test."]);
  });

  it("says the same of a checkpoint signature the page checked itself", async () => {
    const row = await rows(COPIES.shared.bundle, { checks: null }, [], { checkpoint: true });
    expect(row("checkpoint")[2]).toBe("Not checked here: this page has no verifier's answer for this test.");
  });

  it("asks whether the only signature holds where only the agent signed and no check ran", async () => {
    const [state, title, reason] = (await rows(read("shop-unsigned/seller-shared.bundle.json"), {}))("counterparty_half");
    expect([state, title]).toEqual(["not_checked", "Whether the seller's agent's signature holds"]);
    expect(reason).toMatch(/^Not checked here: no check gave this page an answer\. .+ did not sign this record\.$/u);
  });
});

describe.each(Object.entries(COPIES))("the stamps on the %s copy", (_, { bundle, holder }) => {
  const stamps = async (assurance) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", {
      audience: null,
      verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
      assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS), ...assurance }),
    });
    const context = { bundle: structuredClone(bundle), records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    await module.canRender(context);
    const host = renderInto(lib, module, await module.buildModel(context), "L2");
    return [...host.L0.querySelectorAll(".cv-rcpt-circle__button")].map((b) => [
      b.querySelector(".cv-rcpt-circle__label").textContent,
      b.querySelector(".cv-rcpt-circle__name + .cv-rcpt-sr").textContent,
    ]);
  };

  it.each([
    ["no answer", {}, "Not checked here.", "Other side: not in this copy"],
    ["a failed half", { counterparty_half: "failed" }, `The ${holder}'s verifier reported: the check did not pass.`],
    ["a half the page failed", { counterparty_half: "verified", counterparty_half_page: "fail" }, "Checked here: the check did not pass."],
    ["a half with a bad signature", { counterparty_half: "verified", counterparty_half_page: "fail", counterparty_half_lines: { signature: "fail" } }, "Checked here: at least one does not verify."],
    ["halves that differ", { counterparty_half: "verified", counterparty_half_page: "fail", counterparty_half_lines: { signature: "pass", same: "fail" } }, "Checked here: the two sides do not match."],
    ["a reported half", { counterparty_half: "verified" }, "Reported, not checked here."],
    ["a half the page checked", { counterparty_half: "verified", counterparty_half_page: "pass" }, "Checked here: both verify."],
  ])("are named for what they are about, and say what was found: %s", async (_, assurance, expected, name = "Signatures of both sides") => {
    const drawn = await stamps(assurance);
    expect(drawn[0]).toEqual([name, expected]);
    for (const [drawnName] of drawn) expect([name, "Witness time-stamp", "Countersignature"]).toContain(drawnName);
  });
});

describe("what the list of steps says beside the steps", () => {
  const steps = async (change) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { audience: null, verification: () => ({ verifier: "test", outcome: "verified", checks: [] }), assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }) });
    const { bundle } = COPIES.shared;
    const context = { bundle: structuredClone(bundle), records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    await module.canRender(context);
    const model = await module.buildModel(context);
    change(model);
    return renderInto(lib, module, model, "L2").L0.querySelector('[data-surface="steps"]');
  };
  const said = (panel, mark) => [...panel.querySelectorAll(mark)].map((n) => n.textContent);
  // The shared copy's holder is the seller, so the buyer's records are in the other book.
  const act = (step, value) => {
    step.kind = { value: "perform", src: { bundle: "/records" } };
    step.act = { value, src: { bundle: "/records" } };
    step.book = { value: /^return_received_/.test(value) ? "holder" : "other", src: { bundle: "/records" } };
  };

  it("says that the other side's book has two versions, on the receipt itself", async () => {
    expect(said(await steps(() => {}), "[data-fork]")).toEqual([]);
    const panel = await steps((m) => { m.rests_on.counterparty.fork_at = 2; });
    expect(said(panel, "[data-fork]")).toEqual(["The buyer signed two different records for one place: the buyer's book has two versions from record 2."]);
  });

  it("does not take the buyer's own claim of receipt for the seller's record", async () => {
    const panel = await steps((m) => {
      act(m.sealed_steps[0], "return_unused");
      act(m.sealed_steps[1], "return_received_unused");
      m.sealed_steps[1].book = m.sealed_steps[0].book;
    });
    expect(said(panel, "[data-no-receipt]")).toHaveLength(1);
  });

  it("reads a return only off a performance record", async () => {
    const panel = await steps((m) => {
      act(m.sealed_steps[0], "return_unused");
      m.sealed_steps[0].kind = { value: "claim", src: { bundle: "/records" } };
    });
    expect(said(panel, "[data-no-receipt]")).toEqual([]);
  });

  it("names neither side where the holder's role is not known", async () => {
    const panel = await steps((m) => { m.role = null; m.rests_on.counterparty.fork_at = 2; });
    expect(said(panel, "[data-fork]")).toEqual(["The other side signed two different records for one place: its book has two versions from record 2."]);
  });

  it.each([
    ["a return with no record of receiving it", ["return_unused"], ["This file does not carry the seller's record of the return."]],
    ["a return the file also shows received", ["return_unused", "return_received_unused"], []],
    ["no return", [], []],
  ])("says what the file lacks: %s", async (_, acts, expected) => {
    const panel = await steps((m) => { acts.forEach((value, i) => act(m.sealed_steps[i], value)); });
    expect(said(panel, "[data-no-receipt]")).toEqual(expected);
  });
});

// actionstate#4526: a countersigned mark on the face names the signer and what the directory says of their independence.
describe("the countersigned mark on the face", () => {
  const { bundle } = COPIES.shared;
  const mark = async (change) => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", {
      audience: null,
      verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
      assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: checks(PASS) }),
    });
    const context = { bundle: structuredClone(bundle), records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    await module.canRender(context);
    const model = await module.buildModel(context);
    change(model);
    const host = renderInto(lib, module, model, "L2");
    return host.L0.querySelector('li[data-badge="countersigned"] .cv-rcpt-circle__label').textContent;
  };
  const copy = (independent) => (model) => {
    model.countersigned_copy = { name: "Example Countersigner", at: "2026-10-01T12:00:00Z", k: 3, n: 3, independent };
  };
  it.each([
    ["listed as independent", copy(true), "Countersigned by Example Countersigner"],
    ["not listed", copy(false), "Countersigned by Example Countersigner · not listed as independent"],
    ["no finding", (model) => { model.countersigned = [{ kind: "resolved", name: "Example Countersigner", at: "2026-10-01T12:00:00Z" }]; },
      "Countersigned by Example Countersigner · independence not checked"],
    // Checked over part of the records and not listed: the label says the second; the mark says the first (#4040).
    ["part, not listed", (model) => { copy(false)(model); model.countersigned_copy.k = 1; },
      "Countersigned by Example Countersigner · not listed as independent"],
    ["a copy with no finding", copy(undefined), "Countersigned by Example Countersigner · independence not checked"],
    ["no countersignature", () => {}, "Countersignature"],
  ])("%s", async (_, change, said) => {
    expect(await mark(change)).toBe(said);
  });
});
