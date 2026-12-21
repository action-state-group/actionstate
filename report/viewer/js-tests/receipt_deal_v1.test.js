// The v1 deal receipt (capsuleviewer.receipt.deal/v1) against evidencebook's
// sealed report, docs/design/461-deal-profile.md section 9: each row's computed
// status is shown as the report gives it, the deal-level line is the start state
// and "settled" or nothing, and a copy that withholds the rows says so. The
// reports here are fixtures written from section 9; they are held to the
// producer's real output once that is on evidencebook main (capsule-viewer#322).
import { describe, expect, it } from "vitest";
import { loadScript, manifestOf, renderInto, KINDS, v1Extension } from "./receiptScripts.js";

const ROW = {
  id: "as_described", owed_by: "seller", owed: {},
  due: "2026-11-04T09:12:00Z", window_end: "2026-11-18T09:12:00Z",
  status: "agreed", value: "met", remedy: null, remedy_made: false, local: false, check: "not_recomputed",
  ruling: null, relied_on: [{ record: "rec-1", side: "buyer", time: "2026-11-03T10:00:00Z", witnessed: true }],
};
const content = (over = {}) => ({
  type: "deal_report", profile: "x-deal-v1", deal_id: "deal-1", audience: "keep", nonce: "0".repeat(64),
  as_of: "2026-11-10T12:00:00Z", deal_checkpoint: { log_id: "l", mmr_size: 7, root: "ab" }, pack_digest: "sha256:pack",
  start: { state: "started", local: false, by: "offerer_in_time" }, settled: false, rows_state: "listed", rows: [ROW],
  rests_on: { own: { log_id: "l", size: 7, last: "rec-1" }, counterparty: { log_id: "m", counted: 6, last: "rec-9", fork_at: 0 }, counterparty_layer: true, witnesses: [] },
  report: { scope: "One deal." },
  ...over,
});
const context = (c, extensions = {}) => ({
  bundle: {
    records: [],
    extensions: {
      "x-deal-v1": v1Extension(c),
      "x-deal-report/v0": { record: { capsule_id: "rep-1", action_id: "capsulectl-deal-report" }, agent_input: c },
      ...extensions,
    },
  },
  records: [], resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} },
});
const env = (audience = null) => ({
  audience,
  verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
  assurance: () => ({ bundle_digest: "ab".repeat(32), witnesses: "absent", countersignatures: [], report_checked: "pass" }),
});

async function page(c, depth = "L2", audience = null, extensions) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", env(audience));
  const ctx = context(c, extensions);
  if (!(await module.canRender(ctx))) return { lib, module, shown: false };
  const model = await module.buildModel(ctx);
  const host = renderInto(lib, module, model, depth);
  return { lib, module, model, host, shown: true, text: [host.L0, host.L2, host.L2].map((h) => h.textContent).join("\n") };
}

describe("the deal/v1 receipt", () => {
  it("registers one module whose manifest requires x-deal-v1 and forbids x-deal-v0", () => {
    const lib = loadScript("deal");
    expect(lib.registered.map((m) => m.manifest.id)).toEqual(["capsuleviewer.receipt.deal/v1"]);
    const m = manifestOf("deal");
    expect(m.requires.extensions.required).toEqual(["x-deal-v1"]);
    expect(m.forbids.extensions).toContain("x-deal-v0");
    expect(m.audiences).toEqual(["keep", "counterparty", "adjudicator", "*"]);
  });

  it("shows each row's status as the report gives it, and never computes one", async () => {
    const statuses = ["not_reached", "not_due", "no_statement", "waiting", "uncontested", "agreed_so_far", "agreed", "in_disagreement", "in_dispute", "ruled"];
    const rows = statuses.map((status, i) => ({ ...ROW, id: `row_${i}`, status, remedy: status === "ruled" ? "due" : null }));
    const { host } = await page(content({ rows }), "L1");
    const shown = [...host.L2.querySelectorAll("[data-row-status]")].map((e) => [e.closest("details").querySelector("[data-row-id]").getAttribute("data-row-id"), e.getAttribute("data-row-status")]);
    expect(shown).toEqual(statuses.map((s, i) => [`row_${i}`, s]));
    // The relied-on records are steps too (#476), so the rows' table is found by its status cells.
    expect(host.L2.querySelector('[data-row-status="agreed_so_far"]').textContent).toBe("Both say the same so far");
  });

  // Technical details carry no "Where it stands" row: the headline above says it (#693 step 5), so no deal-level
  // line repeats it, whatever the start state; and no close, no done is said anywhere.
  it("Technical details have no deal-level 'Where it stands' row; no close, no done", async () => {
    const open = await page(content({ settled: false }), "L0");
    const done = await page(content({ settled: true }), "L0");
    const waiting = await page(content({ start: { state: "awaiting_agreement", local: false, by: null }, settled: false, rows_state: "not_started", rows: [] }), "L0");
    for (const p of [open, done, waiting]) {
      expect(p.host.L2.querySelector("[data-where-it-stands], [data-deal-state], [data-settled], [data-deal-terms]")).toBeNull();
      expect(p.host.L2.textContent).not.toMatch(/Where it stands/);
    }
    for (const p of [open, done]) expect(p.text).not.toMatch(/closed|close\b/i);
  });

  it("a settled flag on a deal that has not started shows nothing", async () => {
    const p = await page(content({ start: { state: "not_started", local: false, by: null }, settled: true, rows_state: "not_started", rows: [] }), "L0");
    expect(p.host.L2.querySelector("[data-settled]")).toBeNull();
    expect(p.host.L2.querySelector('[data-rows-state="not_started"]').textContent).toBe("Nothing is agreed yet, so there are no terms to show.");
    // The header names the receipt by the holder's role as its agreement states it; this copy carries none (#382).
    expect(p.host.L0.querySelector("[data-receipt-title]").textContent).toBe("Deal receipt");
  });

  it("one test per audience: keep and counterparty list the rows; the adjudicator's copy says withheld, not no rows", async () => {
    for (const audience of ["keep", "counterparty"]) {
      const p = await page(content({ audience }), "L1", audience);
      expect(p.host.L2.querySelectorAll("[data-row-status]").length).toBe(1);
      expect(p.host.L0.querySelector("[data-banner=private]") !== null).toBe(audience === "keep");
    }
    const adj = await page(content({ audience: "adjudicator", rows_state: "withheld", rows: [] }), "L1", "adjudicator");
    expect(adj.host.L2.querySelectorAll("[data-row-status]").length).toBe(0);
    expect(adj.host.L2.querySelector('[data-rows-state="withheld"]').textContent).toBe("The holder has not shared each term's status with this reader.");
    expect(adj.host.L2.textContent).not.toMatch(/no rows/i);
    expect(adj.host.L2.querySelector('[data-shared="adjudicator"]')).not.toBeNull();
  });

  it("declines a copy cut for another audience, and rows listed where the state says none", async () => {
    expect((await page(content({ audience: "counterparty" }), "L0", "keep")).shown).toBe(false);
    expect((await page(content({ rows_state: "withheld" }))).shown).toBe(false);
  });

  it("declines a word outside section 9's closed sets instead of wording it itself", async () => {
    expect((await page(content({ rows: [{ ...ROW, status: "closed" }] }))).shown).toBe(false);
    expect((await page(content({ start: { state: "closed", local: false, by: null } }))).shown).toBe(false);
    expect((await page(content({ rows_state: "hidden" }))).shown).toBe(false);
    expect((await page(content({ rows: [{ ...ROW, check: "maybe" }] }))).shown).toBe(false);
    expect((await page(content({ profile: "x-deal-v0" }))).shown).toBe(false);
  });

  it("reads x-deal-v1, never x-deal-v0: a bundle carrying both is declined", async () => {
    expect((await page(content(), "L0", null, { "x-deal-v0": { sealed_report: "rep-1" } })).shown).toBe(false);
  });

  it("shows no late line (section 9 leaves late undefined), and the as_of as the holder's time", async () => {
    const without = await page(content());
    expect(without.text).not.toMatch(/Late/);
    const withLate = await page(content({ rows: [{ ...ROW, late: { statements: [{ side: "seller", value: "met", record: "r" }], disputes: [] } }] }));
    expect(withLate.shown).toBe(true);
    expect(withLate.text).not.toMatch(/Late/);
    expect(withLate.text).toMatch(/Payment check: not recomputed/);
    // A time is shown as written for a page with no script (the reader's own
    // zone replaces it when the page draws), and the data keeps UTC (#423).
    expect(without.text).toMatch(/Your copy's own reading at Nov 10, 2026, 12:00 UTC\./);
    // The witness is said once, on rung 7, not here (#693 step 5).
    expect(without.text).not.toMatch(/No witness attests this time/);
    const asOf = [without.host.L0, without.host.L2, without.host.L2].map((h) => h.querySelector("[data-as-of] [data-time]")).find(Boolean);
    expect(asOf.getAttribute("data-time")).toBe("2026-11-10T12:00:00Z");
  });

  it("shows a deadline in one zone, the reader's own (D1, ruled u660, after #423); a deadline that is not a UTC time refuses the copy", async () => {
    const p = await page(content({ rows: [{ ...ROW, due: "2026-11-01T23:59:59Z", window_end: "not_set" }] }));
    const row = p.host.L2.querySelector("[data-row-id]").closest("details");
    expect(row.textContent).toContain("Nov 1, 2026, 23:59 UTC");
    expect(row.textContent).not.toContain("(23:59 UTC)");
    // The deadline is the one time among the term's own fields; the records it rests on say their own times.
    expect([...row.querySelectorAll(".cv-rcpt-fields [data-time]")].map((n) => n.getAttribute("data-time"))).toEqual(["2026-11-01T23:59:59Z"]);
    // The model already refuses a deadline that is not an RFC 3339 UTC time, so none is ever drawn converted.
    for (const due of ["2026-11-01", "2026-11-01T10:00:00+05:00", "2026-02-30T10:00:00Z"])
      expect((await page(content({ rows: [{ ...ROW, due }] }))).shown).toBe(false);
  });

  it("marks a local row and shows not_set dates and the ruling", async () => {
    const p = await page(content({ rows: [{ ...ROW, status: "ruled", local: true, due: "not_set", remedy: "none", ruling: { record: "r", value: "not_met", against: "seller", final: true, remedy_due: null } }] }));
    expect(p.text).toMatch(/Holder's time only: this result rests on a record with no time of its own from a named witness/);
    expect(p.text).toMatch(/not set/);
    expect(p.text).toMatch(/Ruling: not met, against the seller/);
    const bare = await page(content({ rows: [{ ...ROW, status: "ruled", remedy: "none", ruling: { record: "r", value: "not_met", against: null, final: true, remedy_due: null } }] }));
    expect(bare.text).toMatch(/Ruling: not met(?!, against)/);
    expect(p.text).not.toMatch(/Statement: /);
  });

  it("an adjudicator's copy that omits rests_on.counterparty, witnesses and the layer shows no zero for them", async () => {
    const adj = await page(content({ audience: "adjudicator", rows_state: "withheld", rows: [], rests_on: { own: { log_id: "l", size: 7, last: "rec-1" } } }), "L2", "adjudicator");
    expect(adj.text).not.toMatch(/Witnesses the agreement names/);
    expect(adj.text).not.toMatch(/other side's log/);
    const keep = await page(content());
    expect(keep.text).toMatch(/Witnesses the agreement names: 0/);
  });

  it("says '1 record' for a log of one record and 'records' for any other count", async () => {
    const said = async (size, counted) => (await page(content({ rests_on: { own: { log_id: "l", size, last: "rec-1" }, counterparty: { log_id: "m", counted, last: "rec-9", fork_at: 0 }, counterparty_layer: true, witnesses: [] } }))).text;
    for (const [size, counted, own, theirs] of [
      [1, 2, "held 1 record.", "counted to 2 records."],
      [2, 1, "held 2 records.", "counted to 1 record."],
      [0, 0, "held 0 records.", "counted to 0 records."],
    ]) {
      const text = await said(size, counted);
      expect(text).toContain(`The holder's own log ${own}`);
      expect(text).toContain(`The other side's log was ${theirs}`);
    }
    // A missing count of the holder's draws no line; a missing count of the other side's reads the dash.
    const none = await said(null, null);
    expect(none).not.toMatch(/holder's own log held/i);
    expect(none).toContain("The other side's log was counted to - records.");
  });

  it("says a second agreement of the other side exists, with both record ids and no word like fraud (#2240)", async () => {
    const A = "a".repeat(64), B = "b".repeat(64), C = "c".repeat(64);
    const withConflict = (conflict, counted = 6, fork_at = 0) => content({ rests_on: { own: { log_id: "l", size: 7, last: "rec-1" }, counterparty: { log_id: "m", counted, last: "rec-9", fork_at, conflict }, counterparty_layer: true, witnesses: [] } });
    const first = (await page(withConflict({ basis: "first_received", agreement: A, others: [{ log_id: "n", record_id: B }] }))).text;
    expect(first).toContain("The other side signed a second agreement for this offer. This report counts the first.");
    expect(first).toContain("Agreement counted: " + A);
    expect(first).toContain("Other agreement: " + B);
    expect(first).not.toMatch(/fraud|forg|attack|cheat/i);
    expect(first).toContain("The other side's log was counted to 6 records.");
    const named = (await page(withConflict({ basis: "named", agreement: A, others: [{ log_id: "n", record_id: B }, { log_id: "o", record_id: C }] }))).text;
    expect(named).toContain("This report counts the one your own records name.");
    expect(named).toContain("Other agreement: " + B);
    expect(named).toContain("Other agreement: " + C);
    const none = (await page(withConflict({ basis: "first_received", others: [{ log_id: "n", record_id: B }] }, 0, 1))).text;
    expect(none).toContain("The other side signed more than one agreement for this offer. This report counts none of them.");
    expect(none).not.toContain("Agreement counted:");
    // Separate from the fork line: both show.
    expect(none).toContain("The other side's log forks at record 1.");
    // Without a second agreement the report reads as it did.
    const plain = (await page(content())).text;
    expect(plain).not.toMatch(/second agreement|Other agreement/);
    for (const bad of [
      { basis: "later", agreement: A, others: [{ log_id: "n", record_id: B }] },
      { basis: "named", agreement: A, others: [] },
      { basis: "named", agreement: A, others: [{ log_id: "n" }] },
      { basis: "named", agreement: "", others: [{ log_id: "n", record_id: B }] },
      "x",
    ]) expect((await page(withConflict(bad))).shown, JSON.stringify(bad)).toBe(false);
  });

  // evidencebook#2550: a provisional ruling (final false, on a row not ruled) shows with its record digest and the
  // word "provisional", never as decided; the problems list does not call it ruled.
  it("shows a provisional ruling with its digest, labeled provisional", async () => {
    const D = "6b267a988b8c8a740551218ff0edb570dc63a33a41a0b09ac4d2ef81054c7a8e";
    const row = { ...ROW, status: "in_dispute", value: null, ruling: { record: "r".repeat(64), digest: D, value: "not_met", against: "seller", final: false, remedy_due: null } };
    const p = await page(content({ rows: [row] }), "L2");
    expect(p.shown).toBe(true);
    expect(p.text).toMatch(/Provisional ruling: /);
    expect(p.text).not.toMatch(/ruled not met/);
    const cell = p.host.L2.querySelector("[data-ruling-digest]");
    expect(cell.getAttribute("data-ruling-digest")).toBe(D);
    // A final ruling with a digest shows it too; one sealed before #2550 without it still shows, with no digest.
    const ruled = { ...ROW, status: "ruled", value: "not_met", remedy: "due", ruling: { record: "r".repeat(64), digest: D, value: "not_met", against: "seller", final: true, remedy_due: null } };
    const f = await page(content({ rows: [ruled] }), "L2");
    expect(f.text).toMatch(/Ruling: /);
    expect(f.text).not.toMatch(/Provisional ruling/);
    expect(f.host.L2.querySelector("[data-ruling-digest]").getAttribute("data-ruling-digest")).toBe(D);
    const { digest: _d, ...legacyRuling } = ruled.ruling;
    const legacy = await page(content({ rows: [{ ...ruled, ruling: legacyRuling }] }), "L2");
    expect(legacy.shown).toBe(true);
    expect(legacy.host.L2.querySelector("[data-ruling-digest]")).toBeNull();
    // Declined, as VerifyReport refuses them: a provisional ruling without a digest, a provisional ruling on a ruled
    // row, a final ruling on a row not ruled, and a digest that is not 64 lowercase hex.
    const { digest: _e, ...noDigest } = row.ruling;
    for (const bad of [
      { ...row, ruling: noDigest },
      { ...ruled, ruling: { ...ruled.ruling, final: false } },
      { ...row, ruling: { ...row.ruling, final: true } },
      { ...row, ruling: { ...row.ruling, digest: D.toUpperCase() } },
    ]) expect((await page(content({ rows: [bad] }))).shown, JSON.stringify(bad)).toBe(false);
  });

  it("declines malformed members instead of showing a value the producer never asserted", async () => {
    for (const bad of [
      { rows: null }, { rows: {} }, { rows: [null] },
      { rows: [{ ...ROW, due: "waived" }] }, { rows: [{ ...ROW, window_end: "2026-13-45T99:00:00Z" }] }, { rows: [{ ...ROW, due: "2026-11-04" }] },
      { rows: [{ ...ROW, due: "2026-02-30T09:12:00Z" }] }, { rows: [{ ...ROW, window_end: "2026-11-04T24:00:00Z" }] },
      { rows: [{ ...ROW, ruling: { value: "not_met", against: "seller", final: false } }] },
      { rows: [{ ...ROW, ruling: { value: "not_met", against: "seller", final: "yes" } }] },
      { rows: [{ ...ROW, relied_on: [{ record: "r", side: "buyer", time: null, witnessed: "true" }] }] },
      { rows: [{ ...ROW, relied_on: null }] },
      { rows: [{ ...ROW, local: "no" }] },
      { rows: [{ ...ROW, ruling: { value: "not_met", against: "referee", final: true } }] },
      { rows: [{ ...ROW, ruling: { value: "not_met", against: "", final: true } }] },
      { rows: [{ ...ROW, ruling: { value: "not_met", against: 7, final: true } }] },
      { settled: "false" },
      { rests_on: { own: {}, counterparty_layer: "yes", witnesses: [] } },
      { rests_on: { own: {}, witnesses: {} } },
    ]) expect((await page(content(bad))).shown, JSON.stringify(bad)).toBe(false);
  });

  it("stamps its own module id (/v1) on the page and in its manifest, and shows how the report was checked", async () => {
    const p = await page(content(), "L1");
    expect(p.host.L2.querySelector("[data-receipt-module]").getAttribute("data-receipt-module")).toBe("capsuleviewer.receipt.deal/v1");
    expect(p.module.manifest.id).toBe("capsuleviewer.receipt.deal/v1");
    expect(p.host.L2.querySelector('[data-sealed="x-deal-report"]').textContent).toMatch(/signature check as: pass/);
  });

  it("the three x-deal-v0 modules decline a v1 bundle", async () => {
    for (const kind of KINDS) {
      const lib = loadScript(kind);
      const module = lib.api.createModule(kind, env());
      expect(await module.canRender(context(content()))).toBe(false);
    }
  });
});
