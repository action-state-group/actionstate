// The provider receipt's trust section (capsule-viewer#832): each check by who ran it. A row says passed or failed
// only for a check this page ran itself (its strict claims, its own verifier's claims); what the node itself recorded
// is reported by the node, never passed; anything else is not checked here. The page's own module env is used (no
// verification given), as a page draws it: capsulectl's report never reaches this module (ts/src/verifier-report.ts).
import { describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { loadScript, readBundle, readVerify } from "./receiptScripts.js";

const FIXTURE = "mesh-provider-selected";
const KEY = "3f11aa82ed86b6c08b34322dbdd2dffaf81f890bd243c9bf33c6e66a07b3557b";
const RECEIPT = { ts_url: "https://witness.example/ts", entry_hash: "00", receipt_b64: "AA==", leaf_index: 0, tree_size: 1 };

// The page's strict result: each claim's status by name ("pass", "fail"), and the witness result if any.
function strictOf(claims, witnesses) {
  return { verdict: "VALID", kindOk: true, claims: Object.entries(claims).map(([name, status]) => ({ name, status })), ...(witnesses ? { witnesses } : {}) };
}

// AAC's strict claims for the fixture in the page's runtime (ts/test/receipt-provider-trust.test.ts holds them).
const STRICT = { signatures: "pass", checkpoint: "pass", graph_closure: "pass", per_record_membership: "pass", interval_coverage: "withheld" };
// The fixture follows no link (closure_depth 0); a copy that asks for its links followed, for the closure row's states.
const DEPTH_2 = (b) => { b.completeness.closure_depth = 2; };

async function draw({ edit, claims = STRICT, witnesses, countersignatures, countersigned, carrier } = {}) {
  const bundle = structuredClone(readBundle(FIXTURE));
  if (edit) edit(bundle);
  const base = standInContext(bundle, { verify: readVerify(FIXTURE) });
  const context = { ...base, strict: strictOf(claims, witnesses), ...(countersignatures ? { countersignatures } : {}), ...(countersigned ? { countersigned } : {}) };
  const lib = loadScript("provider");
  const module = lib.api.createModule("provider", { audience: "keep" });
  expect(await module.canRender(context)).toBe(true);
  const model = await module.buildModel(context);
  const doc = lib.document;
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L0" };
  if (carrier) {
    const wrap = doc.createElement("div");
    wrap.setAttribute("data-receipt-carrier", carrier);
    wrap.append(host.L0, host.L1, host.L2);
  }
  module.render(model, host, {});
  const section = host.L0.querySelector('[data-surface="trust"]');
  const row = (key) => section.querySelector(`[data-trust-row="${key}"]`);
  return {
    section,
    row,
    state: (key) => row(key)?.getAttribute("data-check-state") ?? null,
    by: (key) => row(key)?.getAttribute("data-by") ?? null,
    label: (key) => row(key)?.querySelector(".cv-rcpt-proof__label")?.textContent ?? null,
    note: (key) => [...(row(key)?.querySelectorAll(".cv-rcpt-proof__note") ?? [])].map((n) => n.textContent).join(" | "),
  };
}

describe("the provider receipt's trust section (#832)", () => {
  it("a check this page ran and passed is passed, marked as the page's, inside the passed fold", async () => {
    const p = await draw({ edit: DEPTH_2 });
    expect(p.state("producer_signatures")).toBe("passed");
    expect(p.by("producer_signatures")).toBe("page");
    expect(p.row("producer_signatures").hasAttribute("data-page-ran")).toBe(true);
    expect(p.label("producer_signatures")).toBe("Each record is signed by this node's key");
    expect(p.state("checkpoint")).toBe("passed");
    expect(p.state("per_record_membership")).toBe("passed");
    expect(p.state("graph_closure")).toBe("passed");
    expect(p.row("producer_signatures").closest('[data-trust-fold="passed"]')).not.toBeNull();
    expect(p.section.querySelector('[data-pill="passed"]').textContent).toBe("✓ Show the checks that passed");
    expect(p.section.querySelector("[data-trust-summary]").textContent).toBe("✓ 4 passed · 2 reported by this node · 1 not checked here");
  });

  // The real fixture: closure_depth 0, so the closure check followed no link and its pass says nothing (Codex on #832).
  it("a file that asks for no link followed: the closure row is not checked here, with the reason", async () => {
    const p = await draw();
    expect(p.state("graph_closure")).toBe("not_checked");
    expect(p.note("graph_closure")).toContain("Not checked here: this file asks that no links between its records be followed.");
    // A ○ row names the question; the hedged finding is only ever a ✓ or ✗ title (Sherlock2 on #1025).
    expect(p.label("graph_closure")).toBe("Whether anything the records point to is missing from this file");
    expect(p.section.querySelector("[data-trust-summary]").textContent).toBe("✓ 3 passed · 2 reported by this node · 2 not checked here");
  });

  // The walk starts at the root record and goes only as deep as the file asks; a record it does not reach is never read.
  // So a pass speaks only of the links it followed, at every depth (Codex on #832).
  it("a closure pass speaks only of the links followed, at any depth", async () => {
    for (const depth of [1, 2, 3, 10]) {
      const p = await draw({ edit: (b) => { b.completeness.closure_depth = depth; } });
      expect(p.state("graph_closure"), String(depth)).toBe("passed");
      expect(p.label("graph_closure"), String(depth)).toBe("Nothing the records point to is missing from this file, as far as it asks for links to be followed");
    }
  });

  // A plain claim may pass on values the page could not authenticate; the row follows the strict claim (Codex on #832).
  it("membership and closure follow the page's strict claims, not its plain ones", async () => {
    const p = await draw({ edit: DEPTH_2, claims: { ...STRICT, per_record_membership: "withheld", graph_closure: "fail" } });
    expect(p.state("per_record_membership")).toBe("not_checked");
    expect(p.note("per_record_membership")).toContain("this page's own check gave no answer");
    expect(p.state("graph_closure")).toBe("failed");
  });

  it("a check this page ran and failed is failed, first, and not folded", async () => {
    const p = await draw({ claims: { ...STRICT, signatures: "fail" } });
    expect(p.state("producer_signatures")).toBe("failed");
    expect(p.row("producer_signatures").closest("[data-trust-fold]")).toBeNull();
    expect(p.section.querySelector(".cv-rcpt-proof > li").getAttribute("data-trust-row")).toBe("producer_signatures");
    expect(p.section.querySelector("[data-trust-summary]").textContent).toContain("1 failed");
  });

  it("a strict claim with no answer (withheld, or none) is not checked here, never failed", async () => {
    const p = await draw({ claims: { signatures: "withheld" } });
    expect(p.state("producer_signatures")).toBe("not_checked");
    expect(p.state("checkpoint")).toBe("not_checked");
    // Not a bare ○: the reason is on the row's face (Sherlock2 on #832).
    expect(p.note("producer_signatures")).toContain("Not checked here: this page's own check gave no answer for it.");
  });

  it("what the node recorded (its payments, the exchange) is reported by the node, never passed, and never folded as a verifier's", async () => {
    const p = await draw();
    for (const key of ["payments", "exchange"]) {
      expect(p.state(key)).toBe("reported");
      expect(p.by(key)).toBe("producer");
      expect(p.row(key).closest("[data-trust-fold]")).toBeNull();
    }
    expect(p.label("payments")).toBe("The payments were received and settled");
    expect(p.note("payments")).toContain("Reported by this node, not checked here: this page checks no Lightning payment proof.");
    expect(p.label("exchange")).toBe("The model was served as recorded");
    expect(p.section.textContent).not.toContain("your verifier");
  });

  it("the interval check of a producer-selected file is not checked here, with the reason", async () => {
    const p = await draw();
    expect(p.state("interval_coverage")).toBe("not_checked");
    expect(p.note("interval_coverage")).toContain("this node chose which records to put in this file");
  });

  // An absence is a fact, not a check (Steven's u689; u325-3): a line of its own, no row, outside the count.
  it("no witness evidence in this record: a fact line, not a row, and not counted", async () => {
    const p = await draw();
    expect(p.row("witnesses")).toBeNull();
    expect(p.section.querySelector('[data-trust-fact="witnesses"]').textContent).toBe("This file carries no witness time-stamp");
  });

  it("a witness named but not verified here is told apart from no evidence", async () => {
    const p = await draw({ edit: (b) => { b.checkpoint.witnesses = [RECEIPT]; } });
    expect(p.state("witnesses")).toBe("not_checked");
    expect(p.note("witnesses")).toContain("This file carries a time-stamp from https://witness.example/ts, but this page did not check it.");
    expect(p.note("witnesses")).not.toContain("No witness evidence");
  });

  it("a failed witness is named only when the receipt that failed is one this page names", async () => {
    const edit = (b) => { b.checkpoint.witnesses = [RECEIPT, { ...RECEIPT, ts_url: "https://other.example/ts" }]; };
    const second = await draw({ edit, witnesses: { status: "fail", receipts: [{ status: "withheld" }, { status: "fail" }] } });
    expect(second.note("witnesses")).toContain("The time-stamp from https://other.example/ts did not verify.");
    const unmatched = await draw({ edit, witnesses: { status: "fail", receipts: [] } });
    expect(unmatched.note("witnesses")).toContain("A witness time-stamp in this file did not verify.");
  });

  it("a witness list that is not a list is unreadable, not no evidence", async () => {
    const p = await draw({ edit: (b) => { b.checkpoint.witnesses = { ts_url: "https://witness.example/ts" }; } });
    expect(p.section.querySelector('[data-trust-fact="witnesses"]')).toBeNull();
    expect(p.note("witnesses")).toContain("This file carries a witness entry this page cannot read.");
  });

  it("a witness receipt the page's strict check passed is passed; one it failed is failed", async () => {
    const edit = (b) => { b.checkpoint.witnesses = [RECEIPT]; };
    const passed = await draw({ edit, witnesses: { status: "pass", receipts: [{ status: "pass" }] } });
    expect(passed.state("witnesses")).toBe("passed");
    const failed = await draw({ edit, witnesses: { status: "fail", receipts: [{ status: "fail" }] } });
    expect(failed.state("witnesses")).toBe("failed");
    expect(failed.note("witnesses")).toContain("The time-stamp from https://witness.example/ts did not verify.");
  });

  it("a witness entry the page cannot read is not called no evidence", async () => {
    const p = await draw({ edit: (b) => { b.checkpoint.witnesses = [{ ...RECEIPT, is_stub: true }]; } });
    expect(p.note("witnesses")).toContain("This file carries a witness entry this page cannot read.");
  });

  it("names who made the record by its key, and no one else signed it", async () => {
    const p = await draw();
    const producer = p.section.querySelector("[data-trust-producer]");
    expect(producer.getAttribute("data-trust-producer")).toBe("one");
    expect(producer.textContent).toBe(`Made by this node and signed with its own key, ${KEY}. This file does not say who runs the node.`);
    expect(p.row("countersigned")).toBeNull();
    expect(p.section.querySelector('[data-trust-fact="countersigned"]').textContent).toBe("No countersignature");
  });

  it("closes with what the page shows and does not, only over the node's own checked key", async () => {
    const closing = async (opts) => (await draw(opts)).section.parentElement.querySelector('[data-provider="closing"]')?.textContent ?? null;
    expect(await closing()).toBe("This page shows that this node signed these records. It does not show that the payments arrived, that the model served was the one named, or that these are all the records the node has.");
    expect(await closing({ edit: (b) => { b.extensions["producer-key/v1"].public_key = "ff".repeat(32); } })).toBeNull();
  });

  // #2902: without a passed signature check the line never says the node made the records.
  it.each([
    ["fail", `The records in this file name the key ${KEY}, but not every signature could be confirmed as made with it. Don't rely on what this file says.`],
    ["withheld", `The records in this file name the key ${KEY}. This page did not check their signatures, so it can't confirm who signed them.`],
  ])("a signature check that is %s says only what the records name", async (signatures, line) => {
    const p = await draw({ claims: { ...STRICT, signatures } });
    expect(p.section.querySelector("[data-trust-producer]").textContent).toBe(line);
  });

  it("keys that do not agree are each named, and no row says this node's key", async () => {
    const p = await draw({ edit: (b) => { b.extensions["producer-key/v1"].public_key = "ff".repeat(32); } });
    const producer = p.section.querySelector("[data-trust-producer]");
    expect(producer.getAttribute("data-trust-producer")).toBe("keys");
    expect(producer.textContent).toBe(`The records in this file name these keys: ${KEY}.`);
    expect(p.label("producer_signatures")).toBe("Each record is signed by the key it names");
    // One rule everywhere (Sherlock2 on #832): no line says "this node"; each says the node that made this file.
    expect(p.section.textContent).not.toMatch(/this node/i);
    expect(p.note("payments")).toContain("Reported by the node that made this file, not checked here: this page checks no Lightning payment proof.");
  });

  // AAC's own entries are always "unverified"; the row reads the page's classification of each (its stamps' kinds).
  it("a carried countersignature follows the page's own check of it", async () => {
    const countersignatures = [{ value: {}, status: "unverified" }];
    const unchecked = await draw({ countersignatures, countersigned: [{ kind: "unverified" }] });
    expect(unchecked.state("countersigned")).toBe("not_checked");
    expect(unchecked.note("countersigned")).toContain("This file carries a countersignature this page could not check.");
    const invalid = await draw({ countersignatures, countersigned: [{ kind: "invalid" }] });
    expect(invalid.state("countersigned")).toBe("failed");
    expect(invalid.note("countersigned")).toContain("A countersignature in this file did not verify.");
    // One that failed decides the row; else one from another signer decides the line (Sherlock2 on #832).
    const mixed = await draw({ countersignatures: [...countersignatures, ...countersignatures], countersigned: [{ kind: "resolved" }, { kind: "invalid" }] });
    expect(mixed.state("countersigned")).toBe("failed");
    const both = await draw({ countersignatures: [...countersignatures, ...countersignatures], countersigned: [{ kind: "not_independent" }, { kind: "resolved" }] });
    expect(both.note("countersigned")).toContain("is not tied to any record key in this file");
    const other = await draw({ countersignatures, countersigned: [{ kind: "resolved", name: "x" }] });
    expect(other.state("countersigned")).toBe("passed");
    const own = await draw({ countersignatures, countersigned: [{ kind: "not_independent" }] });
    expect(own.note("countersigned")).toContain("This file carries a countersignature this page checked, but it is not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's.");
  });

  // A key match can only downgrade a signer, so an unmatched one is never called independent or another party (#1482).
  // The title is one for every kind.
  it.each([
    ["resolved", "This file carries a countersignature this page checked. The key that made it is not tied to any record key in this file."],
    ["unresolved_signer", "This file carries a countersignature this page checked, from a key it cannot name and cannot tie to any record key in this file."],
    ["not_independent", "This file carries a countersignature this page checked, but it is not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's."],
    ["invalid", "A countersignature in this file did not verify."],
    ["unverified", "This file carries a countersignature this page could not check."],
  ])("a %s countersigner's row is titled Countersignature and says what was found", async (kind, note) => {
    const p = await draw({ countersignatures: [{ value: {}, status: "unverified" }], countersigned: [{ kind, name: "x" }] });
    expect(p.label("countersigned")).toBe("Countersignature");
    // A row not checked here carries its mark as a second note.
    expect(p.note("countersigned").split(" | ")[0]).toBe(note);
    if (kind === "resolved" || kind === "unresolved_signer")
      expect(p.row("countersigned").textContent).not.toMatch(/independent|anyone else/i);
  });

  it("a book signed with more than one key: the same not-independent reason (#1936)", async () => {
    const p = await draw({
      countersignatures: [{ value: {}, status: "unverified" }],
      countersigned: [{ kind: "not_independent" }],
      edit: (b) => { b.records[0].key_id = "f".repeat(64); },
    });
    expect(p.note("countersigned")).toContain("This file carries a countersignature this page checked, but it is not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's.");
  });
  // agent-action-capsule renamed three kinds in 0.24.0; a page runtime built with an earlier one hands over the old names.
  it.each([["not-independent", "not_independent"], ["unresolved-signer", "unresolved_signer"], ["hollow", "none"]])("reads the earlier kind %s as %s", async (earlier, kind) => {
    const note = async (k) => (await draw({ countersignatures: [{ value: {}, status: "unverified" }], countersigned: [{ kind: k }] })).note("countersigned");
    expect(await note(earlier)).toBe(await note(kind));
  });

  it("records that name no key: said so, with no key and no claim of who made them", async () => {
    const p = await draw({ edit: (b) => { for (const r of b.records) delete r.key_id; } });
    const producer = p.section.querySelector("[data-trust-producer]");
    expect(producer.getAttribute("data-trust-producer")).toBe("none");
    expect(producer.textContent).toBe("No record in this file names the key that signed it.");
    // No key agrees, so the section speaks of the node that made this file, and rows 1 and 2 are not checked here.
    expect(p.section.textContent).not.toMatch(/this node/i);
    for (const key of ["producer_signatures", "checkpoint"]) {
      expect(p.state(key)).toBe("not_checked");
      expect(p.note(key)).toContain("Not checked here: no record in this file names the key that signed it.");
    }
  });

  // Every line is a pack entry: a key the pack lacks would draw as "[provider.trust...]".
  it("draws no missing pack key, in any state these tests draw", async () => {
    const cases = [{}, { edit: DEPTH_2 }, { claims: { ...STRICT, signatures: "fail" } }, { edit: (b) => { for (const r of b.records) delete r.key_id; } }];
    for (const c of cases) expect((await draw(c)).section.textContent).not.toMatch(/\[provider\./u);
  });

  it("a shared copy's section never says you", async () => {
    const p = await draw({ carrier: "page" });
    // The title is "Checks" on every copy (Sherlock2's u672-2).
    expect(p.section.querySelector("h3").textContent).toBe("Checks");
    expect(p.section.textContent).not.toMatch(/\byou\b/i);
  });
});
