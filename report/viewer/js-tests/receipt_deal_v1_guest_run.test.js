// The deal receipt when its caller says the run is a guest run, which takes no dispute (#1110): the same sealed records
// drawn twice, by default and with `host.guestRun`. With it the main page announces no window and offers no dispute or
// challenge; what the records carry is still shown, and Technical details keep the sealed contest-window end.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const SELLER = JSON.parse(readFileSync(join(DATA, "counterparty-copy.bundle.json"), "utf8"));
const PASS = { status: "pass", findings: [] };
const ENV = {
  audience: null,
  verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
  assurance: () => ({
    bundle_digest: "cb525e5c".padEnd(60, "0") + "b59a", witnesses: "withheld", countersignatures: [], report_checked: "pass",
    counterparty_half: "verified",
    checks: { producer_signatures: PASS, interval_coverage: PASS, graph_closure: PASS, per_record_membership: PASS, checkpoint: PASS },
    verify_command: "capsulectl deal verify --bundle receipt.html",
  }),
};
const SENTENCE = "You cannot dispute a deal in the guest run.";
// Any word that announces or offers a way to contest; the one sentence and "has not contested it so far" are not offers.
const OFFERS = /disput|challeng|raise a problem|contest window|open to/i;

// Both renders come from one model, so from the same sealed records.
async function twice(edit = (c) => c, editModel = () => {}) {
  const bundle = structuredClone(SELLER);
  const x = bundle.extensions["x-deal-report/v0"];
  x.agent_input = edit(x.agent_input);
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", ENV);
  const ctx = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  const model = await module.buildModel(ctx);
  editModel(model);
  const draw = (extra) => {
    const el = () => lib.document.createElement("div");
    const host = { L0: el(), L1: el(), L2: el(), depth: "L2", ...extra };
    module.render(model, host, {});
    return host;
  };
  return { plain: draw({}), guest: draw({ guestRun: true }), again: draw({}) };
}
const q = (root, sel) => root.querySelector(sel);
const text = (root, sel) => q(root, sel)?.textContent ?? null;

const OPEN_AT = "2026-11-25T14:00:00Z"; // before the fixture's window end, 2026-11-25T14:36:25Z
const keep = (over = {}) => (c) => ({ ...c, audience: "keep", ...over });
const open = (m) => { m.as_of = OPEN_AT; };
const waiting = (c) => ({ ...c, settled: false, rows: c.rows.map((r) => ({ ...r, status: "waiting", value: null })) });

function offersNothing({ guest }) {
  expect(text(guest.L0, "[data-no-dispute]")).toBe(SENTENCE);
  expect(guest.L0.querySelectorAll("[data-no-dispute]")).toHaveLength(1);
  expect(guest.L0.textContent.replace(SENTENCE, "")).not.toMatch(OFFERS);
  for (const sel of ['[data-tile="challenge"]', '[data-surface="problem"]', '[data-surface="challenge"]'])
    expect(q(guest.L0, sel)).toBeNull();
}

describe("#1110: a guest run offers no dispute", () => {
  it("a normal delivery: the window tile goes, the sentence is said, and the records are as before", async () => {
    const drawn = await twice(keep(), open);
    expect(text(drawn.plain.L0, '[data-tile="challenge"]')).toContain("Either side can dispute until");
    expect(q(drawn.plain.L0, "[data-no-dispute]")).toBeNull();
    offersNothing(drawn);
    expect(text(drawn.guest.L0, "[data-top-line]")).toBe(text(drawn.plain.L0, "[data-top-line]"));
    expect(drawn.guest.L2.textContent).toContain("Dispute window ends");
    expect(drawn.guest.L2.textContent).toBe(drawn.plain.L2.textContent);
    // The option is this render's alone.
    expect(drawn.again.L0.innerHTML).toBe(drawn.plain.L0.innerHTML);
  });

  it("an ended window's tile goes too", async () => {
    const drawn = await twice(keep());
    expect(text(drawn.plain.L0, '[data-tile="challenge"]')).toContain("Either side could dispute until");
    offersNothing(drawn);
  });

  it("both sides said met, not settled: who said what stays, the window sentence goes", async () => {
    const drawn = await twice((c) => ({ ...keep()(c), settled: false, rows: c.rows.map((r) => ({ ...r, status: "agreed_so_far", value: "met" })) }), (m) => {
      open(m);
      m.sealed_steps.forEach((s) => { s.leg = null; });
    });
    expect(text(drawn.plain.L0, "[data-going]")).toContain("Either side can dispute a term until");
    expect(text(drawn.guest.L0, "[data-going]")).toMatch(/^Both sides said .+ (was|were) met\.$/);
    offersNothing(drawn);
  });

  for (const [view, edit, editModel, said] of [
    ["the buyer's own", keep(), (m) => { m.role = "buyer"; }, "The seller said"],
    ["the seller's own", keep(), () => {}, "The buyer said"],
    // A sent copy is read by the other side: the statement it records is the reader's own (actionstate#4572 finding 1).
    ["a sent", (c) => c, () => {}, "you said"],
  ]) {
    it(`the other side said not met, ${view} view: the first sentence only`, async () => {
      const drawn = await twice((c) => waiting(edit(c)), (m) => {
        open(m);
        editModel(m);
        const other = m.sealed_steps.filter((s) => s.book.value === "other" && s.statements);
        expect(other.length).toBeGreaterThan(0);
        other.forEach((s) => s.statements.value.forEach((st) => { st.value = "not_met"; }));
      });
      const plain = text(drawn.plain.L0, "[data-top-line]");
      expect(plain).toContain(said);
      expect(plain).toContain("dispute it until");
      // A holder's own page offers the action by default; a sent copy never does.
      expect(q(drawn.plain.L0, '[data-surface="problem"]') !== null).toBe(view !== "a sent");
      expect(text(drawn.guest.L0, "[data-top-line]")).toBe(plain.slice(0, plain.indexOf("not met.") + "not met.".length));
      offersNothing(drawn);
    });
  }

  it("'open to dispute' leaves the all-agreed-so-far line", async () => {
    const drawn = await twice((c) => ({ ...keep()(c), settled: false }), (m) => {
      open(m);
      m.rows.forEach((r) => { r.status = "agreed_so_far"; r.value = null; });
    });
    expect(text(drawn.plain.L0, "[data-top-line]")).toBe("Both sides say the same so far; still open to dispute");
    expect(text(drawn.guest.L0, "[data-top-line]")).toBe("Both sides say the same so far");
    offersNothing(drawn);
  });

  it("a ruling the records carry is still shown, with its disclosure; only the challenge goes", async () => {
    const ruled = (c) => ({
      ...keep({ settled: false })(c),
      rows: [c.rows[0], { ...c.rows[1], status: "ruled", remedy: "none", ruling: { final: true, value: "not_met", against: "seller", independence: "shared_operator", record: c.rows[1].relied_on[0].record } }],
    });
    const drawn = await twice(ruled, open);
    expect(q(drawn.plain.L0, '[data-surface="challenge"]')).not.toBeNull();
    const { guest, plain } = drawn;
    expect(text(guest.L0, "[data-top-line]")).toBe("Ruled: Delivery not met");
    expect(text(guest.L0, '[data-tile="state"]')).toBe(text(plain.L0, '[data-tile="state"]'));
    expect(q(guest.L0, '[data-disclosure="adjudicator"]')).not.toBeNull();
    expect(q(plain.L0, '[data-surface="about"]')).not.toBeNull();
    expect(text(guest.L0, '[data-surface="about"]')).toBe(text(plain.L0, '[data-surface="about"]'));
    expect(q(guest.L0, '[data-surface="challenge"]')).toBeNull();
    expect(q(guest.L0, '[data-tile="challenge"]')).toBeNull();
  });

  it("a dispute and a challenge the records carry are still said", async () => {
    const ruled = (c) => ({ ...keep({ settled: false })(c), rows: [c.rows[0], { ...c.rows[1], status: "ruled", remedy: "none", ruling: { final: true, value: "not_met", against: "seller" } }] });
    const challenged = await twice(ruled, (m) => {
      const step = m.sealed_steps[m.sealed_steps.length - 1];
      step.kind = { value: "dispute", src: step.kind.src };
      step.dispute = { value: { kind: "challenge", row: "delivered", forum: "", adjudicator: "" }, src: step.kind.src };
    });
    // A ruled deal draws no window tile at all (the challenge window is the adjudicator's, which no copy states, #869).
    expect(q(challenged.plain.L0, '[data-tile="challenge"]')).toBeNull();
    expect(q(challenged.guest.L0, '[data-tile="challenge"]')).toBeNull();
    expect(q(challenged.plain.L0, '[data-callout="challenged"]')).not.toBeNull();
    expect(text(challenged.guest.L0, '[data-callout="challenged"]')).toBe(text(challenged.plain.L0, '[data-callout="challenged"]'));
    const disputed = await twice((c) => ({ ...keep({ settled: false })(c), rows: c.rows.map((r) => ({ ...r, status: "in_dispute" })) }), open);
    expect(text(disputed.guest.L0, "[data-top-line]")).toBe("In dispute before the adjudicator");
  });

  it("with no adjudicator line the money row is titled for the money alone", async () => {
    const drawn = await twice(keep(), (m) => {
      m.sealed_steps.forEach((s) => { if (s.leg) s.rail = "simulated"; });
    });
    const title = (host) => text(host.L0, '[data-surface="about"] .cv-rcpt-proof__label');
    // No adjudicator, no adjudicator in the title, on any page but the operator's (#3457).
    expect(title(drawn.plain)).toBe("About the money");
    expect(title(drawn.guest)).toBe("About the money");
  });

  it("only the boolean true turns it on at the module's host", async () => {
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", ENV);
    const ctx = { bundle: SELLER, records: SELLER.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    const model = await module.buildModel(ctx);
    const el = () => lib.document.createElement("div");
    const host = { L0: el(), L1: el(), L2: el(), depth: "L0", guestRun: "true" };
    module.render(model, host, {});
    expect(q(host.L0, "[data-no-dispute]")).toBeNull();
  });
});
