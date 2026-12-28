// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#383 (Sherlock2's ruling on the deal-view lines the viewer
// gains): the lines evidencebook's deal view drew on an x-deal-v0 copy, drawn
// by the receipt modules (the buyer receipt and the seller copy), each saying
// only what the page itself checked:
// - line 3: who the deal was with and their words accepting the offer,
//   recomputed against what the deal sealed.
// - line 4: each act came after the holder's yes, recomputed from the order
//   of the copy's deal log.
// - line 5: the sealed report's authority blocks, shown as the holder's
//   sealed text, never as the page's check.
// - line 8: the deal's id in the card's title, and the referee an
//   adjudicator's copy names.
//
// Where a fixture carries no such data, it is STUBBED onto the stand-in
// context of a real fixture (the sealed report's members, a record's
// disclosed agent_input), as js-tests/receipt_settlement.test.js stubs its
// legs: the module never verifies, so it reads them as it would read a
// verified copy's. Every name, key and nonce is synthetic.
import { createHash, createHmac } from "node:crypto";
import { describe, expect, it } from "vitest";
import { caseInputs, loadScript, receiptGolden, renderInto } from "./receiptScripts.js";

// The fixture's records whose capsule id starts with a key of `payloads` have
// their disclosed agent_input replaced by that function's answer; `report`
// merges members into the sealed report (the deal_report record's `report`).
function stub(context, { payloads = {}, report, top } = {}) {
  const pick = (table, id) => Object.entries(table).find(([k]) => id.startsWith(k))?.[1];
  const resolved = new Map(context.resolvedDisclosures);
  for (const [id, entry] of resolved) {
    if (entry.agent_input.state !== "disclosed") continue;
    let payload = entry.agent_input.payload;
    const edit = pick(payloads, id);
    if (edit) payload = edit(structuredClone(payload));
    if (payload && payload.type === "deal_report" && (report || top)) payload = { ...payload, ...(top || {}), report: { ...payload.report, ...(report || {}) } };
    resolved.set(id, { ...entry, agent_input: { state: "disclosed", payload } });
  }
  // A standalone report (x-deal-report/v0) is the bundle's, not a record's.
  let bundle = context.bundle;
  const standalone = bundle.extensions && bundle.extensions["x-deal-report/v0"];
  if (standalone && (report || top)) {
    const content = { ...standalone.agent_input, ...(top || {}), report: { ...standalone.agent_input.report, ...(report || {}) } };
    bundle = { ...bundle, extensions: { ...bundle.extensions, "x-deal-report/v0": { ...standalone, agent_input: content } } };
  }
  return { ...context, bundle, resolvedDisclosures: resolved };
}

// The module as a page runs it, on a fixture's copy, stubbed; drawn at L2.
async function draw(name, { audience = "keep", kind = "unilateral", carrier, ...stubbed } = {}) {
  const c = receiptGolden().cases.find((x) => x.name === name && x.audience === audience);
  const lib = loadScript(kind);
  const { context, env } = caseInputs(c);
  const module = lib.api.createModule(kind, { audience: env.audience, verification: () => env.verification(context) });
  const ctx = stub(context, stubbed);
  expect(await module.canRender(ctx)).toBe(true);
  const model = await module.buildModel(ctx);
  const doc = lib.document;
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L2" };
  if (carrier) {
    const panel = doc.createElement("section");
    panel.setAttribute("data-receipt-carrier", carrier);
    panel.append(host.L0, host.L1, host.L2);
    doc.body.append(panel);
  }
  module.render(model, host, {});
  const receipt = model.receipt || model;
  const lines = (rung) => [...host.L0.querySelectorAll(`[data-rung="${rung}"]`)].map((n) => n.textContent);
  return { model, receipt, host, lines };
}

// ---- line 3 -----------------------------------------------------------------

const KEY = "a5".repeat(32);
// dealprofile.Fingerprint over an already normalized value.
const fp = (kind, normalized, key = KEY) => createHmac("sha256", Buffer.from(key, "hex")).update(`x-deal-v0/fp\u0000${kind}\u0000${normalized}`).digest("hex");
const NONCE = "3c".repeat(32);
// dealprofile.CommitText: SHA-256 over JCS({nonce, text}).
const commit = (text, nonce = NONCE) => createHash("sha256").update(JSON.stringify({ nonce, text })).digest("hex");
const ACCEPTANCE = "counterparty-acceptance-observation";
const WORDS = "Yes, the cat sticker is yours for 4 dollars.";

// The keep copy's counterparty_profile (269d0d1c) seals the fingerprints, in
// its x-deal-v0 block; its check (ac2584f7) is made the acceptance.
const sealsIds = (ids) => (p) => ({ ...p, "x-deal-v0": { ...p["x-deal-v0"], counterparty: { ids } } });
const accepts = (text, nonce = NONCE) => (p) => ({ ...p, body: { ...p.body, kind: ACCEPTANCE, content_commitment: commit(text, nonce) } });
const PROFILE = "269d0d1c";
const CHECK = "ac2584f7";
function idOf(name, prefix) {
  const c = receiptGolden().cases.find((x) => x.name === name);
  return caseInputs(c).context.records.map((r) => r.capsule_id).find((id) => id.startsWith(prefix));
}

describe("line 3: who the deal was with and their words accepting (#383)", () => {
  const profile = idOf("keep", PROFILE);
  const check = idOf("keep", CHECK);
  const SEALED = { payee: fp("payee", "example stickers"), domain: fp("domain", "example.com") };

  it("names the other party and quotes their words when each recomputes to what the deal sealed", async () => {
    const { receipt, lines } = await draw("keep", {
      payloads: { [PROFILE]: sealsIds(SEALED), [CHECK]: accepts(WORDS) },
      report: {
        counterparty_openings: { key: KEY, steps: [{ step: profile, payee: "The Example Stickers, Inc.", domain: "https://shop.example.com:8443/cart?x=1" }] },
        acceptance_openings: [{ step: check, nonce: NONCE, text: WORDS }],
      },
    });
    expect(receipt.counterparty_named).toEqual({ who: "The Example Stickers, Inc. (https://shop.example.com:8443/cart?x=1)", unchecked: false, accepted: [{ step: check, text: WORDS }] });
    expect(lines("counterparty")).toEqual(["With The Example Stickers, Inc. (https://shop.example.com:8443/cart?x=1), as this page checked against what the deal sealed for them."]);
    expect(lines("accepted")).toEqual([`Their words accepting the offer, checked in this page against what was sealed: “${WORDS}”`]);
  });

  it("normalizes each kind as dealprofile does before the fingerprint", async () => {
    const cases = [
      ["phone", "(555) 010-0199 ext. 12", "+15550100199"],
      ["phone", "+44 20 7946 0958", "+442079460958"],
      ["email", "  Sales@Example.COM ", "sales@example.com"],
      ["payee", "Sales@Example.com", "sales@example.com"],
      ["payee", "555-010-0199", "+15550100199"],
      ["name", "STRASSE Gmbh", "strasse"],
      ["name", "Straße GmbH", "strasse"],
      ["name", "the Acme co. LLC", "acme"],
      ["domain", "WWW.Example.co.uk.", "example.co.uk"],
      ["domain", "user@mail.example.org", "example.org"],
    ];
    for (const [kind, raw, normalized] of cases) {
      const { receipt } = await draw("keep", {
        payloads: { [PROFILE]: sealsIds({ [kind]: fp(kind, normalized) }) },
        report: { counterparty_openings: { key: KEY, steps: [{ step: profile, [kind]: raw }] } },
      });
      expect(receipt.counterparty_named, `${kind} ${raw}`).toEqual({ who: raw, unchecked: false, accepted: [] });
    }
  });

  it("shows nothing it could not recompute, and says so", async () => {
    const cases = [
      // A value whose fingerprint differs.
      { ids: SEALED, steps: [{ step: profile, payee: "Another Shop" }] },
      // The wrong key.
      { ids: SEALED, key: "b6".repeat(32), steps: [{ step: profile, payee: "Example Stickers" }] },
      // No key at all, or not hex.
      { ids: SEALED, key: null, steps: [{ step: profile, payee: "Example Stickers" }] },
      { ids: SEALED, key: "zz", steps: [{ step: profile, payee: "Example Stickers" }] },
      // A step that seals no fingerprint of that kind, or that is not in the copy.
      { ids: { name: SEALED.payee }, steps: [{ step: profile, payee: "Example Stickers" }] },
      { ids: SEALED, steps: [{ step: "00".repeat(32), payee: "Example Stickers" }] },
      // A name in another script or in punycode: this page does not follow IDNA.
      { ids: { domain: fp("domain", "bücher.example") }, steps: [{ step: profile, domain: "bücher.example" }] },
      { ids: { domain: fp("domain", "xn--bcher-kva.example") }, steps: [{ step: profile, domain: "xn--bcher-kva.example" }] },
    ];
    for (const { ids, key = KEY, steps } of cases) {
      const { receipt, lines } = await draw("keep", {
        payloads: { [PROFILE]: sealsIds(ids) },
        report: { counterparty_openings: { key, steps } },
      });
      expect(receipt.counterparty_named, JSON.stringify(steps)).toEqual({ who: null, unchecked: true, accepted: [] });
      expect(lines("counterparty")).toEqual(["Part of who this deal was with could not be checked against what the deal sealed, so this page does not show it."]);
    }
  });

  it("lets the last entry for a field decide it, and verifies a step's field once", async () => {
    const later = await draw("keep", {
      payloads: { [PROFILE]: sealsIds(SEALED) },
      report: { counterparty_openings: { key: KEY, steps: [{ step: profile, domain: "example.com" }, { step: check, domain: "example.com" }] } },
    });
    // The check seals no fingerprint: the later entry unnames the domain.
    expect(later.receipt.counterparty_named).toEqual({ who: null, unchecked: true, accepted: [] });
    const twice = await draw("keep", {
      payloads: { [PROFILE]: sealsIds(SEALED) },
      report: { counterparty_openings: { key: KEY, steps: [{ step: profile, payee: "Example Stickers" }, { step: profile, payee: "Example Stickers" }] } },
    });
    expect(twice.receipt.counterparty_named).toEqual({ who: null, unchecked: true, accepted: [] });
    // One field that recomputes still names them, beside the warning for another.
    const mixed = await draw("keep", {
      payloads: { [PROFILE]: sealsIds(SEALED) },
      report: { counterparty_openings: { key: KEY, steps: [{ step: profile, payee: "Example Stickers", domain: "example.net" }] } },
    });
    expect(mixed.receipt.counterparty_named).toEqual({ who: "Example Stickers", unchecked: true, accepted: [] });
    // Its source is the one value that recomputed, never the one that did not (the view-model note's section 2).
    expect(mixed.receipt.sources.counterparty_named.from.slice(1).map((f) => f.path)).toEqual(["/agent_input/report/counterparty_openings/steps/0/payee"]);
    expect(mixed.lines("counterparty")).toHaveLength(2);
  });

  it("quotes no acceptance that does not open to its sealed commitment", async () => {
    const { receipt, lines } = await draw("keep", {
      payloads: { [CHECK]: accepts(WORDS) },
      report: {
        acceptance_openings: [
          { step: check, nonce: NONCE, text: "Yes, for 3 dollars." }, // other words
          { step: check, nonce: NONCE, text: WORDS }, // the step a second time
          { step: profile, nonce: NONCE, text: WORDS }, // a step that is no acceptance
          { step: check }, // no opening
          "not an opening",
        ],
      },
    });
    expect(receipt.counterparty_named.accepted.map((a) => a.text)).toEqual([null, null, null, null, null]);
    expect(lines("accepted")).toEqual(Array(5).fill("Their words accepting the offer could not be checked against what was sealed, so this page does not show them."));
    // The opening that recomputes, alone, is quoted.
    const alone = await draw("keep", { payloads: { [CHECK]: accepts(WORDS) }, report: { acceptance_openings: [{ step: check, nonce: NONCE, text: WORDS }] } });
    expect(alone.lines("accepted")).toHaveLength(1);
    expect(alone.lines("counterparty")).toEqual([]);
  });

  it("does not quote an acceptance whose record is withheld from the copy", async () => {
    // The adjudicator's copy withholds the check (ac2584f7).
    const { receipt } = await draw("adjudicator", { audience: "adjudicator", report: { acceptance_openings: [{ step: idOf("adjudicator", CHECK), nonce: NONCE, text: WORDS }] } });
    expect(receipt.counterparty_named.accepted).toEqual([{ step: idOf("adjudicator", CHECK), text: null }]);
  });

  it("draws on the seller copy too, from its own report", async () => {
    // seller-keep's claim (4b477906) seals the fingerprint, in its x-deal-v0 block.
    const claim = idOf("seller-keep", "4b477906");
    const { receipt, lines } = await draw("seller-keep", {
      kind: "seller",
      payloads: { "4b477906": sealsIds({ name: fp("name", "example buyer a") }) },
      report: { counterparty_openings: { key: KEY, steps: [{ step: claim, name: "Example Buyer A" }] } },
    });
    expect(receipt.counterparty_named.who).toBe("Example Buyer A");
    expect(lines("counterparty")).toEqual(["With Example Buyer A, as this page checked against what the deal sealed for them."]);
  });

  it("draws nothing when the copy opens neither, as capsulectl's counterparty copies do (u499)", async () => {
    for (const [name, kind] of [["counterparty", "unilateral"], ["main-buyer-counterparty", "unilateral"], ["main-standalone-counterparty", "unilateral"], ["main-seller-counterparty", "seller"], ["seller-counterparty", "seller"], ["keep", "unilateral"], ["seller-keep", "seller"]]) {
      const audience = name.includes("counterparty") ? "counterparty" : "keep";
      const c = receiptGolden().cases.find((x) => x.name === name && x.audience === audience);
      const lib = loadScript(kind);
      const { context, env } = caseInputs(c);
      const module = lib.api.createModule(kind, env);
      const model = await module.buildModel(context);
      expect((model.receipt || model).counterparty_named, name).toBeUndefined();
      const host = renderInto(lib, module, model, "L2");
      expect(host.L0.querySelector('[data-rung="counterparty"], [data-rung="accepted"]'), name).toBeNull();
    }
  });
});

// ---- line 4 -----------------------------------------------------------------

// main-standalone-keep places its steps in a book: its check (762d140a, seq 8)
// asks to pay, its verdict (7f8c6534, 10) answers the check, the user's
// approval (42bdb703, 11) proceeds on the verdict, and its action (04a4b4c4,
// 12) is authorized by the approval.
const STANDALONE = "main-standalone-keep";
function digestOf(name, prefix) {
  const c = receiptGolden().cases.find((x) => x.name === name);
  const r = caseInputs(c).context.records.find((x) => x.capsule_id.startsWith(prefix));
  return r.evidence_record_header.payload_commitments[0];
}
const body = (patch) => (p) => ({ ...p, body: { ...p.body, ...patch } });
const block = (patch) => (p) => ({ ...p, "x-deal-v0": { ...p["x-deal-v0"], ...patch } });
const both = (...edits) => (p) => edits.reduce((q, e) => e(q), p);
const OWN_YES = "How each was approved, as recorded: your yes is in your words, recorded by your agent.";

describe("line 4: each act came after the holder's yes (#383)", () => {
  const D = (prefix) => digestOf(STANDALONE, prefix);
  const yes = async (stubbed = {}, opts = {}) => {
    const out = await draw(opts.name || STANDALONE, { audience: opts.audience || "keep", kind: opts.kind || "unilateral", carrier: opts.carrier, ...stubbed });
    const lines = out.lines("after-yes");
    const line = out.host.L0.querySelector('[data-rung="after-yes"]');
    // The line's source (the view-model note's section 2) is compared apart: `src`.
    const { src, ...model } = out.receipt.after_yes || {};
    return { yes: out.receipt.after_yes === undefined ? undefined : model, src, text: lines[0], count: lines.length, state: line && line.getAttribute("data-after-yes") };
  };

  it("passes when each act follows its approval, which answers the check's verdict first", async () => {
    const { yes: model, text, state } = await yes();
    expect(model).toEqual({ state: "passed", approvers: ["user"] });
    expect(state).toBe("passed");
    expect(text).toBe(`Each act came after your yes: passed, recomputed in this page from the order of this log. ${OWN_YES}`);
  });

  it("fails, naming the act, when an act was sealed without an approval", async () => {
    const cases = [
      { "e4c5d1d2": both(block({ record_type: "outcome", refs: [] }), body({ status: "unchecked_action" })) },
      { "e4c5d1d2": both(block({ record_type: "disclosure", refs: [] }), body({ authority: "none" })) },
      { "e4c5d1d2": both(block({ record_type: "claim", refs: [] }), body({ unchecked: true })) },
    ];
    for (const payloads of cases) {
      const { yes: model, src, text, state } = await yes({ payloads });
      expect(model.state).toBe("failed");
      expect(model.why).toBe("unapproved");
      expect(model.act.step.startsWith("e4c5d1d2")).toBe(true);
      // The act it names is read from that record.
      expect(src).toEqual({ derived: "after_yes", from: [{ record: model.act.step, path: "/agent_input/body/action" }] });
      expect(state).toBe("failed");
      // The act is named by its line in the sealed report.
      expect(text).toBe("Each act came after your yes: failed; “Noted the payee for this profile's own history (never shared)” was taken without your yes.");
    }
  });

  it("fails, naming the act, when it does not follow its approval in this log", async () => {
    const order = "Each act came after your yes: failed; “Pay done, as checked” does not follow its approval in this log.";
    const cases = {
      "the approval does not proceed": { "42bdb703": body({ proceed: false }) },
      "an earlier answer to the same verdict": { "e4c5d1d2": block({ record_type: "approval", refs: [{ rel: "approves", digest: D("7f8c6534") }] }) },
      "standing intent on a verdict that did not pass": { "42bdb703": body({ approver: "standing_intent" }) },
      "the check asked about another act": { "762d140a": body({ action: "refund" }) },
      "the approval names no verdict": { "42bdb703": block({ refs: [] }) },
      "the act cites a step that is not an approval": { "04a4b4c4": block({ refs: [{ rel: "authorized_by", digest: D("e4c5d1d2") }] }) },
      "the act cites a later step": { "04a4b4c4": block({ refs: [{ rel: "authorized_by", digest: D("04a4b4c4") }] }) },
      "the act cites nothing in this log": { "04a4b4c4": block({ refs: [{ rel: "authorized_by", digest: "00".repeat(32) }] }) },
    };
    for (const [why, payloads] of Object.entries(cases)) {
      const { yes: model, text } = await yes({ payloads });
      expect(model, why).toEqual({ state: "failed", why: "order", act: { step: expect.stringMatching(/^04a4b4c4/), action: "pay" }, approvers: [] });
      expect(text, why).toBe(order);
    }
  });

  it("names an act with no sealed line by its action, else as a step", async () => {
    // The report's own step lines are dropped, so the act is named from its record.
    const report = { steps: [] };
    const named = await yes({ report, payloads: { "42bdb703": body({ proceed: false }) } });
    expect(named.text).toBe("Each act came after your yes: failed; the pay step does not follow its approval in this log.");
    const unnamed = await yes({ report, payloads: { "42bdb703": body({ proceed: false }), "04a4b4c4": body({ action: undefined }), "762d140a": body({ action: undefined }) } });
    expect(unnamed.text).toBe("Each act came after your yes: failed; a step does not follow its approval in this log.");
  });

  it("is missing when an approval's check is withheld from the copy", async () => {
    const { yes: model, text, state } = await yes({ payloads: { "762d140a": () => undefined } });
    expect(model).toEqual({ state: "missing", act: { step: expect.stringMatching(/^04a4b4c4/), action: "pay" }, approvers: [] });
    expect(state).toBe("missing");
    expect(text).toBe("Each act came after your yes: missing; the approval for “Pay done, as checked” is not in this copy.");
  });

  it("is not checked when any step is withheld, since that step may be an act", async () => {
    const { yes: model, text, state } = await yes({ payloads: { f2f75311: () => undefined } });
    expect(model).toEqual({ state: "withheld", approvers: ["user"] });
    expect(state).toBe("withheld");
    expect(text).toBe(`Each act came after your yes: not checked here; steps are withheld from this copy. ${OWN_YES}`);
  });

  it("is not drawn when the log holds no act and withholds nothing", async () => {
    const { yes: model, count } = await yes({ payloads: { "04a4b4c4": block({ record_type: "intent", refs: [] }) } });
    expect(model).toBeUndefined();
    expect(count).toBe(0);
  });

  it("reads typed records: an evaluation that says DO, or the user's own approval of an ASK", async () => {
    const typed = (type, refs, b) => () => ({ type, refs, body: b });
    const checks = [{ rel: "checks", digest: D("762d140a") }];
    const evaluation = (disposition) => ({
      "7f8c6534": typed("action-evaluation/v0", checks, { disposition }),
      "04a4b4c4": block({ refs: [{ rel: "authorized_by", digest: D("7f8c6534") }] }),
    });
    const go = await yes({ payloads: evaluation("DO") });
    expect(go.yes).toEqual({ state: "passed", approvers: ["task_authority"] });
    expect(go.text).toBe("Each act came after your yes: passed, recomputed in this page from the order of this log. How each was approved, as recorded: allowed by the task you gave your agent, recorded by your agent.");
    expect((await yes({ payloads: evaluation("ASK") })).yes.state).toBe("failed");
    const approval = (authority) => ({
      "7f8c6534": typed("action-evaluation/v0", checks, { disposition: "ASK" }),
      "42bdb703": typed("action-approval/v0", [{ rel: "approves", digest: D("7f8c6534") }], { authority, proceed: true }),
    });
    expect((await yes({ payloads: approval("user_approval") })).yes).toEqual({ state: "passed", approvers: ["user"] });
    expect((await yes({ payloads: approval("standing_rule") })).yes.state).toBe("failed");
    // The user's approval answers only an ASK: not a DENY, a DO or an evaluation with no disposition.
    for (const disposition of ["DENY", "DO", undefined]) {
      const payloads = { ...approval("user_approval"), "7f8c6534": typed("action-evaluation/v0", checks, disposition === undefined ? {} : { disposition }) };
      expect((await yes({ payloads })).yes, String(disposition)).toMatchObject({ state: "failed", why: "order" });
    }
  });

  it("fails an action record that cites no authority, in either form", async () => {
    const typedAct = () => ({ type: "action-record/v0", refs: [], body: { action: "pay" } });
    for (const [form, act] of [["x-deal", block({ refs: [] })], ["typed", typedAct]]) {
      const { yes: model } = await yes({ payloads: { "04a4b4c4": act } });
      expect(model, form).toMatchObject({ state: "failed", why: "order", act: { step: expect.stringMatching(/^04a4b4c4/) } });
    }
  });

  it("names the holder, never \"your\", on another's copy or a page for others", async () => {
    const shared = await yes({}, { carrier: "report" });
    expect(shared.text).toBe("Each act came after the holder's yes: passed, recomputed in this page from the order of this log. How each was approved, as recorded: the holder's yes is in their words, recorded by their agent.");
    const theirs = await yes({}, { name: "main-standalone-counterparty", audience: "counterparty" });
    // The counterparty's copy withholds the act itself: no act is read, and none is approved.
    expect(theirs.yes).toEqual({ state: "withheld", approvers: [] });
    expect(theirs.text).toBe("Each act came after the holder's yes: not checked here; steps are withheld from this copy.");
  });

  it("is not checked on a copy whose steps have no place in a book, on either module", async () => {
    for (const [name, kind] of [["keep", "unilateral"], ["seller-keep", "seller"]]) {
      const { yes: model, text } = await yes({}, { name, kind });
      expect(model, name).toEqual({ state: "unplaced", approvers: [] });
      expect(text, name).toBe("Each act came after your yes: not checked here. This copy's steps have no position in the deal's book, so this page can't tell which came first.");
    }
  });
});

// ---- line 5 -----------------------------------------------------------------

describe("a problem spotted says why it is set apart in words, with no mark (#959)", () => {
  it("draws each anomaly under Problems spotted and its side, as its text alone", async () => {
    const { host } = await draw("keep", { report: { anomalies: [{ side: "agent", text: "Charged twice.", steps: [] }] } });
    const titled = (root, level, text) =>
      [...root.querySelectorAll(`section.cv-section > h${level}.cv-section__title`)].find((h) => h.textContent === text)?.parentElement;
    const problems = [host.L0, host.L1, host.L2].map((h) => titled(h, 2, "Problems spotted")).find(Boolean);
    expect(problems).toBeDefined();
    const agent = titled(problems, 3, "Agent side");
    expect(agent).toBeDefined();
    expect([...agent.querySelectorAll('[data-sealed-text="item"]')].map((n) => n.textContent)).toEqual(["Charged twice."]);
  });
});

describe("line 5: the authority blocks, as the holder's report states them (#383)", () => {
  const section = (host) => host.L1.querySelector('[data-authority="sealed"]');

  it("shows the seller's own copy's blocks as sealed text, each layer with its step", async () => {
    const { receipt, host } = await draw("seller-keep", { kind: "seller" });
    expect(receipt.authority_sealed.order).toBe("Each action's layers are listed in the order it relied on them (its sealed authority basis), each with its own time.");
    expect(receipt.authority_sealed.blocks.map((b) => [b.action, b.covered, b.layers.map((l) => l.layer)])).toEqual([
      ["offer $2000.00", true, ["task_authority", "evaluation", "user_approval", "action"]],
      ["offer $1900.00", true, ["task_authority", "evaluation", "action"]],
      ["commit $1900.00", true, ["task_authority", "evaluation", "action"]],
      ["told the counterparty: street address", true, ["task_authority", "evaluation", "user_approval", "action"]],
    ]);
    const s = section(host);
    expect(s.querySelector("h2").textContent).toBe("Authority, as the holder's report states it");
    expect(s.textContent).toContain("This page shows it as sealed and does not check it.");
    expect(s.querySelector('[data-sealed-text="authority-order"]').textContent).toBe(receipt.authority_sealed.order);
    // Every layer's text is the report's own, marked sealed, with its step listed under it.
    const texts = [...s.querySelectorAll('[data-sealed-text="item"]')].map((n) => n.textContent);
    const layers = receipt.authority_sealed.blocks.flatMap((b) => b.layers);
    expect(texts).toHaveLength(layers.length);
    layers.forEach((l, i) => expect(texts[i].endsWith(l.text)).toBe(true));
    expect(s.querySelectorAll('[data-authority-block="covered"]')).toHaveLength(4);
    expect(s.querySelectorAll("[data-authority-uncovered]")).toHaveLength(0);
    // A layer's note is the report's too.
    expect([...s.querySelectorAll('[data-sealed-text="authority-note"]')].map((n) => n.textContent)).toContain("On the card the check showed you.");
    // Sealed text, not a check: no rung and no verdict of the page's own.
    expect(s.querySelector("[data-rung]")).toBeNull();
  });

  it("flags an act the authority did not cover", async () => {
    const blocks = [
      { action: "pay $40.00", step: "aa".repeat(32), covered: false, layers: [{ layer: "action", at: "2026-10-09T19:37:30Z", step: "aa".repeat(32), text: "Done: pay $40.00" }] },
      { action: "commit $1900.00", step: "bb".repeat(32), covered: true, layers: [{ layer: "action", at: "2026-10-09T19:37:30Z", step: "bb".repeat(32), text: "Done: commit $1900.00" }] },
    ];
    const { receipt, host } = await draw("seller-keep", { kind: "seller", report: { authority: blocks, authority_order: undefined } });
    expect(receipt.authority_sealed.order).toBeNull();
    const s = section(host);
    expect(s.querySelector('[data-sealed-text="authority-order"]')).toBeNull();
    const uncovered = s.querySelector('[data-authority-block="uncovered"]');
    // No emoji marks it (#959, u712): the line under the title says why it is set apart.
    expect(uncovered.querySelector("h3").textContent).toBe("pay $40.00");
    expect(uncovered.querySelector("[data-authority-uncovered]").textContent).toBe("The holder's report says this act was not covered by what it relied on.");
    // The flagged line is its time and its sealed text, nothing before them.
    const flagged = uncovered.querySelector('[data-sealed-text="item"]');
    const when = flagged.querySelector("[data-time]");
    expect(when).not.toBeNull();
    expect(flagged.textContent).toBe(`${when.textContent} · Done: pay $40.00`);
    expect(s.querySelector('[data-authority-block="covered"] h3').textContent).toBe("commit $1900.00");
  });

  it("is not shown on a shared copy, whose report carries no blocks", async () => {
    for (const [name, audience] of [["seller-counterparty", "counterparty"], ["seller-adjudicator", "adjudicator"], ["main-seller-counterparty", "counterparty"]]) {
      const { receipt, host } = await draw(name, { kind: "seller", audience });
      expect(receipt.authority_sealed, name).toBeUndefined();
      expect(section(host), name).toBeNull();
    }
  });

  it("draws on the buyer receipt too when its report carries blocks, and none from a report without them", async () => {
    const blocks = [{ action: "pay $4.00", step: "cc".repeat(32), covered: true, layers: [{ layer: "user_approval", at: "2026-10-09T17:43:23Z", step: "cc".repeat(32), text: "Approved by you: \"yes\"" }] }];
    const { host } = await draw("keep", { report: { authority: blocks, authority_order: "In order." } });
    expect(section(host).querySelector('[data-sealed-text="authority-order"]').textContent).toBe("In order.");
    const plain = await draw("keep");
    expect(plain.receipt.authority_sealed).toBeUndefined();
    expect(section(plain.host)).toBeNull();
    // An empty list, or entries that are not blocks, are no section.
    expect((await draw("keep", { report: { authority: [] } })).receipt.authority_sealed).toBeUndefined();
    expect((await draw("keep", { report: { authority: ["x", 1] } })).receipt.authority_sealed).toBeUndefined();
  });
});

// ---- line 8 -----------------------------------------------------------------

describe("line 8: the deal's id in the title, and the referee an adjudicator's copy names (#383)", () => {
  const title = (host) => host.L0.querySelector("h2");
  const referee = (host) => host.L0.querySelector('[data-rung="referee"]');
  const NAMED = "The referee this side named, as its sealed report states it: Example Arbitration Desk. This page does not check that the other side named the same one, or that the name belongs to any particular person.";

  it("names the deal after the title, on both modules", async () => {
    expect(title((await draw("keep")).host).textContent).toBe("Deal report · deal-9afcfc8782fedcca");
    expect(title((await draw("seller-keep", { kind: "seller" })).host).textContent).toBe("Sale receipt · deal-5e11e7b1c7c1e0a1");
    expect(title((await draw("counterparty", { audience: "counterparty" })).host).querySelector("[data-deal-id]").getAttribute("data-deal-id")).toBe("deal-9afcfc8782fedcca");
  });

  it("names no deal when the sealed report names none", async () => {
    const { host } = await draw("keep", { report: { deal_id: undefined } });
    expect(title(host).textContent).toBe("Deal report");
    expect(title(host).querySelector("[data-deal-id]")).toBeNull();
  });

  it("names the referee an adjudicator's copy seals, on both modules", async () => {
    const buyer = await draw("adjudicator", { audience: "adjudicator", top: { referee: "Example Arbitration Desk" } });
    expect(buyer.receipt.referee).toBe("Example Arbitration Desk");
    expect(referee(buyer.host).textContent).toBe(NAMED);
    const seller = await draw("seller-adjudicator", { kind: "seller", audience: "adjudicator", top: { referee: "Example Arbitration Desk" } });
    expect(referee(seller.host).textContent).toBe(NAMED);
    // The shared copy's own note stays first.
    expect(seller.host.L0.querySelector('[data-shared="adjudicator"]')).not.toBeNull();
  });

  it("names no referee on any other copy, or when the copy seals none", async () => {
    for (const [name, audience, kind] of [["keep", "keep", "unilateral"], ["counterparty", "counterparty", "unilateral"], ["seller-keep", "keep", "seller"]]) {
      const { receipt, host } = await draw(name, { audience, kind, top: { referee: "Example Arbitration Desk" } });
      expect(receipt.referee, name).toBeUndefined();
      expect(referee(host), name).toBeNull();
    }
    for (const value of [undefined, "", 7]) {
      const { receipt, host } = await draw("adjudicator", { audience: "adjudicator", top: { referee: value } });
      expect(receipt.referee).toBeUndefined();
      expect(referee(host)).toBeNull();
    }
  });
});
