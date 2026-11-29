// The v1 receipt's top surface, as Steven's design draws it (capsule-viewer#382), on real copies:
// the ARD run's seller copy of deal-fe219bb1ab3d4dec (tests/testdata/deal-v1/counterparty-copy.bundle.json:
// agreement, payment received, delivery recorded as done, statement) and evidencebook's buyer keep copy
// (keep-copy.bundle.json: the agreement only). Every line says only what the copy holds or what
// capsulectl verify reported; the ladder, the records table and the rests-on lines stay, under
// "For checkers" (L1) and "Technical details" (L2).
//   * the header names the receipt by the holder's role, as its own sealed agreement states it;
//   * the seal and the top line follow Sherlock2's table (buzz 368bf508, 12969602): Done only when
//     settled, every term "both say the same" with value met, and the holder's settle record held;
//     "Didn't go as agreed" only on a final ruling of not met; otherwise no seal, a line in words;
//   * the steps are the records the copy carries, each once, each opening to what it records;
//   * the proof panel is capsulectl's answer per check; the stamps each from their own evidence;
//   * a shared copy, or a page shown to others, never says "your" or shows the holder's time.
import { createHash } from "node:crypto";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { CLOSE_TIMEOUT_MS, findChrome, launch } from "./headlessChrome.js";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const SELLER = JSON.parse(readFileSync(join(DATA, "counterparty-copy.bundle.json"), "utf8"));
const BUYER = JSON.parse(readFileSync(join(DATA, "keep-copy.bundle.json"), "utf8"));
const PASS = { status: "pass", findings: [] };
const ALL_PASS = {
  producer_signatures: PASS, interval_coverage: PASS, graph_closure: PASS, per_record_membership: PASS, checkpoint: PASS,
  witnesses: { status: "withheld", findings: ["witness_receipt_absent"] },
};

// The copy with its report edited by *edit* (the page rechecks no report digest: capsulectl's check is given).
function bundleOf(source, edit = (c) => c, editBundle = () => {}) {
  const b = structuredClone(source);
  const x = b.extensions["x-deal-report/v0"];
  x.agent_input = edit(x.agent_input);
  editBundle(b);
  return b;
}
const asKeep = (c) => ({ ...c, audience: "keep" });
function envOf(over = {}) {
  return {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "cb525e5c".padEnd(60, "0") + "b59a", witnesses: "withheld", countersignatures: [], report_checked: "pass",
      counterparty_half: "verified", checks: ALL_PASS, verify_command: "capsulectl deal verify --bundle receipt.html", ...over,
    }),
  };
}
async function draw(bundle, { assurance = {}, depth = "L2", carrier = null } = {}) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", envOf(assurance));
  const ctx = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  expect(await module.canRender(ctx)).toBe(true);
  const model = await module.buildModel(ctx);
  let host;
  if (carrier === null) host = renderInto(lib, module, model, depth);
  else {
    const doc = lib.document;
    const outer = doc.createElement("div");
    outer.setAttribute("data-receipt-carrier", carrier);
    host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth };
    outer.append(host.L0, host.L2, host.L2);
    module.render(model, host, {});
  }
  return { lib, model, host, text: [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n") };
}
const q = (root, sel) => root.querySelector(sel);
const rows = (over) => (c) => ({ ...c, rows: c.rows.map((r) => ({ ...r, ...over })) });

describe("the header and the top line", () => {
  it("names the receipt by the holder's own sealed role: a seller's copy is a sale receipt", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe("Sale receipt");
    expect(q(host.L0, '[data-banner="private"]').textContent).toBe("Private: your copy");
    const buyer = await draw(bundleOf(BUYER));
    expect(q(buyer.host.L0, "[data-receipt-title]").textContent).toBe("Order receipt");
  });

  it("a role the agreement's payload does not open is not named: the plain deal receipt", async () => {
    // Both places the agreement's payload can be read from no longer hold the sealed one.
    const b = bundleOf(BUYER, (c) => c, (x) => {
      const agreement = x.extensions["x-deal-v1"].book.agreement;
      agreement.payload.body.role = "seller";
      delete x.extensions["evidencebook/payloads"][agreement.header.payload_commitments[0]];
    });
    const { host, model } = await draw(b);
    expect(model.role).toBe(null);
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe("Deal receipt");
    // A verified half shows the other party's agreement, not its role: the neutral words (#461, Codex round 1).
    expect(q(host.L2, '[data-check="counterparty_half"] .cv-rcpt-proof__label').textContent).toBe("The other side's signed agreement");
    expect(q(host.L2, '[data-else="half"]').textContent).toContain("This copy carries the other side's signed agreement.");
  });

  it("Done: settled, every term both say the same and met, and the holder's payment record held", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe("done");
    expect(q(host.L0, "svg[data-seal]").getAttribute("aria-hidden")).toBe("true");
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Sale settled, as your records show");
    expect(q(host.L0, "[data-mood]").textContent).toBe("Done: recorded as settled, and both sides say the same");
    expect(host.L0.textContent).toContain("Intact, not true");
  });

  it("settled with a term only uncontested: the settled line, and no seal (silence is not agreement)", async () => {
    const { host } = await draw(bundleOf(SELLER, (c) => rows({ status: "uncontested" })(asKeep(c))));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("settled");
  });

  it("settled with every term not reached: says no term came due, no seal", async () => {
    const { host } = await draw(bundleOf(SELLER, (c) => rows({ status: "not_reached", value: null })(asKeep(c))));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Settled: no term came due");
  });

  it("settled after a conceded failure was remedied: its own line, no seal", async () => {
    const { host } = await draw(bundleOf(SELLER, (c) => ({ ...asKeep(c), rows: [{ ...c.rows[0], value: "not_met", remedy: "made", remedy_made: true }, c.rows[1]] })));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Settled after a remedy: Payment as agreed not met, remedy made");
  });

  it("a final ruling of not met: Didn't go as agreed, the term in words, and its remedy", async () => {
    const ruled = (c) => ({ ...asKeep(c), settled: false, rows: [c.rows[0], { ...c.rows[1], status: "ruled", remedy: "none", ruling: { final: true, value: "not_met", against: "seller" } }] });
    const { host } = await draw(bundleOf(SELLER, ruled));
    expect(q(host.L0, "svg[data-seal]").getAttribute("data-seal")).toBe("not_as_agreed");
    expect(q(host.L0, "[data-mood]").textContent).toBe("Didn't go as agreed");
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Ruled: Delivery not met");
    expect(q(host.L0, "[data-remedy]").getAttribute("data-remedy")).toBe("none");
  });

  // #538: the Status card says the ruling for a deal with a ruled term, never the agreement's start state.
  describe("the Status card of a ruled deal", () => {
    const ruledWith = (ruling, extra = {}) => (c) => ({
      ...asKeep(c), settled: false,
      rows: [c.rows[0], { ...c.rows[1], status: "ruled", remedy: "none", ruling, ...extra }],
    });
    const card = async (edit) => {
      const { host } = await draw(bundleOf(SELLER, edit));
      return q(host.L0, "[data-card-status]").textContent;
    };

    it("a ruling of not met: 'Ruled not met'", async () => {
      expect(await card(ruledWith({ final: true, value: "not_met", against: "seller" }))).toBe("Ruled not met");
    });
    it("every ruled term's ruling met: 'Ruled met'", async () => {
      expect(await card(ruledWith({ final: true, value: "met", against: null }))).toBe("Ruled met");
    });
    it("a ruling that is neither met nor not met: plain 'Ruled', never 'Agreement: started'", async () => {
      expect(await card(ruledWith({ final: true, value: "", against: null }))).toBe("Ruled");
    });
    it("one ruled term not met beside another still disputed: 'Ruled not met'", async () => {
      const edit = (c) => {
        const out = ruledWith({ final: true, value: "not_met", against: "seller" })(c);
        out.rows = [{ ...c.rows[0], status: "in_dispute" }, out.rows[1]];
        return out;
      };
      expect(await card(edit)).toBe("Ruled not met");
    });
    // Two ruled terms: the card reads every ruled term, not the first, and an unreadable ruling is never "met".
    const twoRuled = (a, b) => (c) => ({
      ...asKeep(c), settled: false,
      rows: [{ ...c.rows[0], status: "ruled", remedy: "none", ruling: a }, { ...c.rows[1], status: "ruled", remedy: "none", ruling: b }],
    });
    const MET = { final: true, value: "met", against: null };
    const NOT_MET = { final: true, value: "not_met", against: "seller" };
    it("two ruled terms, met then not met: 'Ruled not met'", async () => {
      expect(await card(twoRuled(MET, NOT_MET))).toBe("Ruled not met");
    });
    it("two ruled terms, both met: 'Ruled met'", async () => {
      expect(await card(twoRuled(MET, MET))).toBe("Ruled met");
    });
    it("two ruled terms, met and a ruling of no known value: 'Ruled', not 'Ruled met'", async () => {
      expect(await card(twoRuled(MET, { final: true, value: "", against: null }))).toBe("Ruled");
    });
    it("a deal with no ruled term keeps its terms' shared status", async () => {
      expect(await card((c) => ({ ...c, rows: c.rows.map((r) => ({ ...r, status: "waiting" })) }))).toBe("Waiting for the other side");
    });
  });

  it("paid but the terms still waiting for the other side: says so, no seal (the demo's case)", async () => {
    const { host } = await draw(bundleOf(SELLER, (c) => ({ ...rows({ status: "waiting" })(asKeep(c)), settled: false })));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Payment recorded as received. Waiting for the buyer to say it too");
    expect(q(host.L0, "[data-card-status]").textContent).toBe("Waiting for the other side");
  });

  it("in dispute: says so, no seal; never a Waiting-for-you seal on a receipt", async () => {
    const { host, text } = await draw(bundleOf(SELLER, (c) => ({ ...rows({ status: "in_dispute" })(asKeep(c)), settled: false })));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(q(host.L0, "[data-top-line]").textContent).toBe("In dispute before the adjudicator");
    expect(text).not.toMatch(/Waiting for you/);
  });

  it("terms all at one status read in plain words, and one step is one step (Sherlock2's design review)", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Nothing is due yet");
    expect(host.L2.textContent).toContain("1 sealed step in this copy.");
    const mixed = await draw(bundleOf(SELLER, (c) => ({ ...asKeep(c), settled: false, rows: [{ ...c.rows[0], status: "not_due", value: null }, { ...c.rows[1], status: "agreed_so_far" }] })));
    expect(q(mixed.host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("terms");
  });

  it("no top line claims the deal closed or done unless the Done seal is earned", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
    expect(host.L0.textContent).not.toMatch(/closed|\bdone\b/i);
  });
});

describe("the cards and the stamps", () => {
  it("the amount the holder's own payment record states, once, in its recorded asset (u203, #476)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const paid = q(host.L0, '[data-card="paid"]');
    expect(q(paid, ".cv-rcpt-card__label").textContent).toBe("Payment");
    expect(q(paid, ".cv-rcpt-card__value").textContent).toBe("2,000 msat");
    expect(q(paid, ".cv-rcpt-card__note").textContent).toBe("Recorded as received");
    expect(q(host.L0, '[data-card="other"]').textContent).toContain("Their signed agreement: checked");
    // The page checks no payment proof: nothing on the surface says "paid" in its own voice.
    expect(host.L0.textContent).not.toMatch(/\bPaid\b/);
  });

  it("a copy with no payment record draws no amount card", async () => {
    const { host } = await draw(bundleOf(BUYER));
    expect(q(host.L0, '[data-card="paid"]')).toBeNull();
  });

  it("the stamp row is three round stamps: Both sides signed, Witnessed, Countersigned; RECORDED is no stamp (#481)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const names = [...host.L2.querySelectorAll(".cv-rcpt-stamp")].map((li) => [li.getAttribute("data-stamp"), q(li, ".cv-rcpt-stamp__name").textContent]);
    expect(names).toEqual([["both_sides", "Both sides signed"], ["time_stamped", "Witnessed"], ["countersigned", "Countersigned"]]);
    expect(q(host.L2, '[data-stamp="recorded"]')).toBeNull();
    // Every stamp is a disc with its own line beneath, and a mark the stylesheet draws as a glyph, never colour alone.
    host.L2.querySelectorAll(".cv-rcpt-stamp").forEach((li) => { expect(q(li, ".cv-rcpt-stamp__disc")).not.toBeNull(); expect(q(li, ".cv-rcpt-stamp__text")).not.toBeNull(); expect(q(li, ".cv-rcpt-stamp__mark").textContent).toBe(""); });
    expect(readFileSync(join(ROOT, "go", "receipt", "receipt.css"), "utf8")).toContain("\\2713");
  });

  it("BOTH SIDES SIGNED: filled only when the other side's signed agreement verified; failed, absent and unchecked never fill", async () => {
    const stamp = async (assurance) => {
      const li = q((await draw(bundleOf(SELLER, asKeep), { assurance })).host.L2, '[data-stamp="both_sides"]');
      return [li.getAttribute("data-stamp-state"), li.className.replace("cv-rcpt-stamp ", "")];
    };
    expect(await stamp({ counterparty_half: "verified" })).toEqual(["filled", "cv-rcpt-stamp--reported"]);
    // The ring says what it means to a reader who cannot see it; a filled or open stamp has no such text.
    const sr = async (assurance) => q((await draw(bundleOf(SELLER, asKeep), { assurance })).host.L2, '[data-stamp="both_sides"] .cv-rcpt-sr')?.textContent ?? null;
    expect(await sr({ counterparty_half: "verified" })).toBe("Reported, not checked here");
    expect(await sr({ counterparty_half: null })).toBeNull();
    expect(await stamp({ counterparty_half: "failed" })).toEqual(["failed", "cv-rcpt-stamp--failed"]);
    expect(await stamp({ counterparty_half: null })).toEqual(["open", "cv-rcpt-stamp--open"]);
    expect(await stamp({ counterparty_half: null, checks: null })).toEqual(["not_checked", "cv-rcpt-stamp--open"]);
  });

  it("a checkpoint that covers fewer steps than the book is still said in the trust line, no longer as a stamp", async () => {
    // An MMR of 4 nodes holds 3 leaves; the holder's own book has 4 records.
    const partial = await draw(bundleOf(SELLER, (c) => ({ ...asKeep(c), deal_checkpoint: { ...c.deal_checkpoint, mmr_size: 4 } })));
    expect(partial.host.L0.textContent).toContain("not yet checkpointed");
  });

  it("TIME-STAMPED: the holder's own book's witness time on the holder's own page only, matching the proof row", async () => {
    const witnessed = { book_witnessed: { status: "verified", witness: "Action State's witness", at: "2026-11-25T14:31:31Z" } };
    const own = await draw(bundleOf(SELLER, asKeep), { assurance: witnessed });
    expect(q(own.host.L2, '[data-stamp="time_stamped"]').getAttribute("data-stamp-state")).toBe("filled");
    // A witness time capsulectl reported, which this page did not check, is a ring, never a filled disc.
    expect(q(own.host.L2, '[data-stamp="time_stamped"]').getAttribute("data-stamp-shape")).toBe("reported");
    expect(q(own.host.L2, '[data-check="witnesses"]').getAttribute("data-check-status")).toBe("pass");
    // The stamp says what was checked; the proof panel names capsulectl as the source (u219, #461).
    expect(q(own.host.L2, '[data-stamp="time_stamped"] .cv-rcpt-stamp__text').textContent).toMatch(/^Action State's witness · .+$/);
    expect(q(own.host.L2, '[data-stamp="time_stamped"]').textContent).not.toContain("capsulectl");
    for (const carrier of ["report", "page"]) {
      const shown = await draw(bundleOf(SELLER, asKeep), { assurance: witnessed, carrier });
      expect(q(shown.host.L2, '[data-stamp="time_stamped"]').getAttribute("data-stamp-state")).toBe("not_checked");
      expect(q(shown.host.L2, '[data-check="witnesses"]').getAttribute("data-check-status")).toBe("absent");
      expect(shown.host.L0.textContent).not.toContain("Action State's witness");
    }
    const theirs = await draw(bundleOf(SELLER), { assurance: witnessed });
    expect(q(theirs.host.L2, '[data-stamp="time_stamped"]').getAttribute("data-stamp-state")).toBe("not_checked");
    const failed = await draw(bundleOf(SELLER, asKeep), { assurance: { book_witnessed: { status: "failed" } } });
    expect(q(failed.host.L2, '[data-stamp="time_stamped"]').getAttribute("data-stamp-state")).toBe("failed");
    expect(q(failed.host.L2, '[data-check="witnesses"]').getAttribute("data-check-status")).toBe("fail");
  });

  it("COUNTERSIGNED never fills from the other side's verified half, nor from a countersignature this page did not check", async () => {
    const none = await draw(bundleOf(SELLER, asKeep));
    expect(q(none.host.L2, '[data-stamp="countersigned"]').getAttribute("data-stamp-state")).toBe("open");
    const unchecked = await draw(bundleOf(SELLER, asKeep), { assurance: { countersignatures: ["unverified"] } });
    expect(q(unchecked.host.L2, '[data-stamp="countersigned"]').getAttribute("data-stamp-state")).toBe("not_checked");
  });
});

describe("what happened, step by step", () => {
  it("one step per record the copy carries, each once, in the copy's order, opening to what it records", async () => {
    const { host, model } = await draw(bundleOf(SELLER, asKeep));
    // Technical details holds the steps in two parts, Content then Payment steps (#448), each numbered from 1.
    const steps = [...host.L2.querySelectorAll("[data-step]")];
    // The other side's statement the rows rely on is carried only in the book's relied_on: a step too (#476),
    // after the holder's statement its block says it had seen.
    expect(steps.map((s) => s.getAttribute("data-step-kind"))).toEqual(["agree", "perform", "statement", "statement", "settle"]);
    expect(steps.map((s) => q(s, ".cv-rcpt-step__title").textContent)).toEqual([
      "Deal agreed", "Recorded as done: delivered",
      "You said: Delivery: met; Payment as agreed: met", "The other side said: Delivery: met; Payment as agreed: met",
      "Payment recorded as received: 2,000 msat",
    ]);
    const relied = Object.keys(SELLER.extensions["x-deal-v1"].book.relied_on);
    const carried = new Set(SELLER.records.map((r) => r.capsule_id).concat(relied));
    expect(model.sealed_steps.map((s) => s.record).sort()).toEqual([...carried].sort());
    const settle = steps[4];
    expect(q(settle, "[data-record-id]").getAttribute("data-record-id")).toBe(SELLER.records[1].capsule_id);
    // The step names its record by the short id; the full id is listed once, under "For checkers" (#548, #550).
    expect(q(settle, ".cv-rcpt-fullid")).toBeNull();
    expect(q(host.L2, `[data-inventory-record="${SELLER.records[1].capsule_id}"]`).textContent).toBe(SELLER.records[1].capsule_id);
    expect(settle.querySelector(":scope > details details")).toBeNull();
    expect(settle.textContent).toContain("payee_observed · settled");
  });

  it("the agreement no term relies on is a step too, and a record whose payload is not the sealed one is withheld", async () => {
    const b = bundleOf(SELLER, asKeep, (x) => {
      const payloads = x.extensions["evidencebook/payloads"];
      const key = Object.keys(payloads).find((k) => JSON.parse(Buffer.from(payloads[k], "base64url").toString())["x-deal-v1"].record_type === "perform");
      payloads[key] = Buffer.from(JSON.stringify({ body: { act: "forged" }, "x-deal-v1": { record_type: "perform" } })).toString("base64url");
    });
    const { host } = await draw(b);
    const kinds = [...host.L2.querySelectorAll("[data-step]")].map((s) => s.getAttribute("data-step-kind"));
    expect(kinds).toEqual(["agree", "withheld", "statement", "statement", "settle"]);
    expect(host.L2.textContent).not.toContain("forged");
    expect(host.L2.textContent).toContain("A sealed step whose contents are not in this copy");
  });

  it("a shared copy, or the holder's copy shown to others, shows no record time (Sherlock2, u239)", async () => {
    for (const drawn of [await draw(bundleOf(SELLER)), await draw(bundleOf(SELLER, asKeep), { carrier: "report" })]) {
      // The report's own "as of" time is the holder's report's, shown on every copy as before; a record's is not.
      // Both parts of Technical details (Content and Payment steps) hold step rows, and none shows a record time.
      for (const part of ["steps", "payment-steps"]) {
        expect(drawn.host.L2.querySelectorAll(`[data-surface="${part}"] .cv-rcpt-step__time`).length).toBeGreaterThan(0);
        expect(drawn.host.L2.querySelector(`[data-surface="${part}"] [data-time]`) === null).toBe(true);
        expect([...drawn.host.L2.querySelectorAll(`[data-surface="${part}"] .cv-rcpt-step__time`)].every((e) => e.textContent === "")).toBe(true);
      }
      expect(drawn.host.L0.querySelector('[data-card="paid"] [data-time]') === null).toBe(true);
    }
    const own = await draw(bundleOf(SELLER, asKeep));
    expect(q(own.host.L2, '[data-step="1"] .cv-rcpt-step__time [data-time]').getAttribute("data-time")).toBe("2026-11-25T14:31:25Z");
  });

  it("a shared copy says the holder's words, never 'your'", async () => {
    const { host } = await draw(bundleOf(SELLER));
    expect(q(host.L2, '[data-step="3"] .cv-rcpt-step__title').textContent).toBe("The holder said: Delivery: met; Payment as agreed: met");
    expect(q(host.L0, "[data-top-line]").textContent).toBe("Sale settled, as the holder's records show");
    // The footer says "your time zone" of the reader, on every copy.
    expect(host.L0.textContent.replace(q(host.L0, '[data-surface="footer"]').textContent, "")).not.toMatch(/\byour\b/i);
    expect(q(host.L0, '[data-banner="private"]')).toBeNull();
  });
});

describe("is this record intact, and check it yourself", () => {
  it("the tool is named once, under For checkers, before the command; nothing above it names a tool or a command (#549)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const checkers = [...host.L2.querySelectorAll("section")].find((x) => /^For checkers/.test((x.querySelector("h3,h4,summary") || {}).textContent || ""));
    expect(checkers).toBeTruthy();
    const tool = checkers.textContent.indexOf("The verifier is capsulectl verify, the command that checks this file.");
    expect(tool).toBeGreaterThanOrEqual(0);
    expect(checkers.textContent.indexOf("capsulectl deal verify")).toBeGreaterThan(tool);
    const above = host.L0.textContent + host.L2.textContent.slice(0, host.L2.textContent.indexOf(checkers.textContent));
    const hit = above.match(/.{60}capsulectl.{60}/i);
    expect(hit && hit[0]).toBeNull();
    expect(q(host.L2, '[data-surface="proof"] [data-surface="check"]')).toBeNull();
  });

  it("each check as capsulectl verify reported it, the time stamp row from the same decision as the stamp", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const shown = [...host.L2.querySelectorAll("[data-check]")].map((r) => [r.getAttribute("data-check"), r.getAttribute("data-check-status")]);
    expect(shown).toEqual([
      ["producer_signatures", "pass"], ["interval_coverage", "pass"], ["graph_closure", "pass"], ["per_record_membership", "pass"], ["checkpoint", "pass"],
      ["counterparty_half", "pass"], ["witnesses", "absent"],
    ]);
    expect(q(host.L2, "[data-proof]").textContent).toBe("Yes. The verifier passed every test when this page was made. The page shows its answer; it did not re-check by itself.");
    expect(host.L0.textContent).not.toMatch(/\bVerified\b/);
  });

  it("no answer from capsulectl: every row is not in this copy and the page says so; a failed check says no", async () => {
    const none = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: null, counterparty_half: null } });
    expect([...none.host.L2.querySelectorAll("[data-check-status]")].every((r) => r.getAttribute("data-check-status") === "absent")).toBe(true);
    expect(q(none.host.L2, "[data-proof]").getAttribute("data-proof")).toBe("none");
    const failed = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: { ...ALL_PASS, graph_closure: { status: "fail", findings: ["x"] } } } });
    expect(q(failed.host.L2, "[data-proof]").getAttribute("data-proof")).toBe("failed");
  });

  it("prints capsulectl's command and the fingerprint to expect; with no command it says how to check", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L2, '[data-verify-command="page"]').textContent).toBe("capsulectl deal verify --bundle receipt.html");
    // The downloaded file is checked by its own name, not the page's.
    expect(q(host.L2, '[data-verify-command="download"]').textContent).toBe("capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json");
    expect(q(host.L2, "[data-expect]").textContent).toBe("Expect: VALID, proof fingerprint cb525e5c…b59a (a code that changes if anything in the proof changes except its countersignatures).");
    const bare = await draw(bundleOf(SELLER, asKeep), { assurance: { verify_command: null } });
    expect(q(bare.host.L2, '[data-verify-command="page"]')).toBeNull();
    expect(q(bare.host.L2, '[data-verify-command="download"]')).not.toBeNull();
    // A producer selection capsulectl read INCOMPLETE expects that verdict, not VALID.
    const selection = await draw(bundleOf(SELLER, asKeep), { assurance: { verdict: "INCOMPLETE" } });
    expect(q(selection.host.L2, "[data-expect]").textContent).toBe("Expect: INCOMPLETE, proof fingerprint cb525e5c…b59a (a code that changes if anything in the proof changes except its countersignatures).");
  });

  it("Download proof file saves the copy itself: its JCS, which is the file the page carries", async () => {
    const b = bundleOf(SELLER, asKeep);
    const { host, model, lib } = await draw(b);
    const link = q(host.L2, "[data-proof-download]");
    expect(link.getAttribute("download")).toBe("deal-fe219bb1ab3d4dec.bundle.json");
    expect(model.proof_file).toBe(lib.api.jcs(b));
    expect(JSON.parse(model.proof_file)).toEqual(b);
    // jsdom cannot follow the download; the module's own listener runs first and sets the file's URL.
    link.addEventListener("click", (e) => e.preventDefault());
    link.dispatchEvent(new lib.window.MouseEvent("click", { cancelable: true }));
    expect(link.getAttribute("href")).not.toBe("#");
  });
});

describe("review round 1: payments, the summary, countersignatures and withheld terms", () => {
  const settleIndex = SELLER.records.findIndex((r) => r.settlement);
  const withStatus = (status) => (x) => { x.records[settleIndex].settlement.status = status; };

  it("a payment record not settled is never 'received': its title, card and the top line say its status", async () => {
    for (const status of ["pending", "failed", "reversed"]) {
      const { host } = await draw(bundleOf(SELLER, (c) => ({ ...rows({ status: "waiting" })(asKeep(c)), settled: false }), withStatus(status)));
      expect(q(host.L2, '[data-surface="payment-steps"] [data-step="1"] .cv-rcpt-step__title').textContent).toBe(`Payment recorded as ${status}: 2,000 msat`);
      expect(q(host.L0, '[data-card="paid"] .cv-rcpt-card__label').textContent).toBe("Payment");
      expect(q(host.L0, '[data-card="paid"]').textContent).toContain(`Recorded as ${status}`);
      expect(q(host.L0, "[data-top-line]").textContent).toBe("Waiting for the buyer to say it too");
      // The "this page checks no payment proof" line says "settled" (#507), so a leg not settled does not draw it.
      expect([host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n")).not.toContain("That the payment was made");
    }
    // One leg settled and one reversed still draws the line, once (Sherlock2 on #599).
    const mixed = await draw(bundleOf(SELLER, asKeep, (x) => {
      x.records.push({ ...structuredClone(x.records[settleIndex]), capsule_id: "f".repeat(64) });
      x.records[x.records.length - 1].settlement.status = "reversed";
    }));
    const said = [mixed.host.L0, mixed.host.L1, mixed.host.L2].map((h) => h.textContent).join("\n").split("That the payment was made").length - 1;
    expect(said).toBe(1);
    const settled = await draw(bundleOf(SELLER, asKeep, withStatus("pending")));
    expect(q(settled.host.L0, "svg[data-seal]")).toBeNull();
  });

  it("two payment records of the holder's: no amount is picked and no seal is drawn", async () => {
    const b = bundleOf(SELLER, asKeep, (x) => { x.records.push({ ...structuredClone(x.records[settleIndex]), capsule_id: "f".repeat(64) }); });
    const { host } = await draw(b);
    expect(q(host.L0, '[data-card="paid"] .cv-rcpt-card__value').textContent).toBe("2 payment records; see the steps");
    expect(q(host.L0, "svg[data-seal]")).toBeNull();
  });

  it("a check capsulectl ran but withheld for this copy is marked not run, and the summary does not say every test passed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: { ...ALL_PASS, interval_coverage: { status: "withheld", findings: ["selection_not_checkable"] } } } });
    expect(q(host.L2, '[data-check="interval_coverage"]').getAttribute("data-check-status")).toBe("withheld");
    expect(q(host.L2, '[data-check="interval_coverage"]').textContent).toContain("not run on this copy");
    expect(q(host.L2, "[data-proof]").getAttribute("data-proof")).toBe("partial");
  });

  it("a failed outside time stamp makes the summary say a test failed, a withheld check beside it or not", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: { book_witnessed: { status: "failed" } } });
    expect(q(host.L2, "[data-proof]").getAttribute("data-proof")).toBe("failed");
    const withheld = { ...ALL_PASS, interval_coverage: { status: "withheld", findings: ["selection_not_checkable"] } };
    const both = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: withheld, book_witnessed: { status: "failed" } } });
    expect(q(both.host.L2, "[data-proof]").getAttribute("data-proof")).toBe("failed");
  });

  it("COUNTERSIGNED: filled only by a resolved signer the page verified; a producer's, an unlisted or a failed one says so", async () => {
    const state = async (countersigned) => {
      const stamp = q((await draw(bundleOf(SELLER, asKeep), { assurance: { countersigned } })).host.L2, '[data-stamp="countersigned"]');
      return [stamp.getAttribute("data-stamp-state"), q(stamp, ".cv-rcpt-stamp__text").textContent];
    };
    const [filled, text] = await state([{ kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00Z" }]);
    expect(filled).toBe("filled");
    // The page checks a countersignature itself, so it is the one stamp that fills as a disc.
    const cs = q((await draw(bundleOf(SELLER, asKeep), { assurance: { countersigned: [{ kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00Z" }] } })).host.L2, '[data-stamp="countersigned"]');
    expect(cs.getAttribute("data-stamp-shape")).toBe("filled");
    expect(text).toMatch(/^Acme Audit signed this record too · .+, by their clock$/);
    // AAC's classifier keeps fractions of a second; the stamp still fills, said to the second.
    const [fraction] = await state([{ kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00.123Z" }]);
    expect(fraction).toBe("filled");
    expect((await state([{ kind: "resolved", name: "Acme Audit", at: "yesterday" }]))[0]).toBe("not_checked");
    expect((await state([{ kind: "invalid", name: null, at: null }]))[0]).toBe("failed");
    expect((await state([{ kind: "not-independent", name: null, at: null }]))[0]).toBe("self");
    expect((await state([{ kind: "unresolved-signer", name: null, at: null }]))[0]).toBe("unresolved");
    expect((await state([{ kind: "unverified", name: null, at: null }]))[0]).toBe("not_checked");
    expect((await state([]))[0]).toBe("open");
  });

  it("Technical details say what the COUNTERSIGNED stamp says when the page carries a countersigned copy (#544)", async () => {
    const both = async (assurance) => {
      const { host } = await draw(bundleOf(SELLER, asKeep), { assurance });
      const stamp = q(host.L2, '[data-stamp="countersigned"]');
      return { state: stamp.getAttribute("data-stamp-state"), top: q(stamp, ".cv-rcpt-stamp__text").textContent, line: q(host.L2, '[data-rung="countersign"]').textContent };
    };
    const copy = { name: "Example Countersigner", at: "2026-11-25T15:00:00Z", k: 2, n: 2, independent: true };
    const ok = await both({ countersigned_copy: copy });
    expect(ok.state).toBe("filled");
    expect(ok.top).toMatch(/^Countersigned by Example Countersigner at .+, through record 2 of 2\.$/);
    // A copy that covers only some records is a ring and never fills (#481).
    const some = await both({ countersigned_copy: { ...copy, k: 1 } });
    expect(some.state).toBe("partial");
    expect(some.top).toMatch(/^Countersigned by Example Countersigner at .+, through record 1 of 2 only\.$/);
    expect(some.line).toBe(some.top);
    expect(ok.line).toBe(ok.top);
    expect(ok.line).not.toContain("No countersignature");
    const unlisted = await both({ countersigned_copy: { ...copy, independent: false } });
    expect(unlisted.line).toBe(unlisted.top);
    expect(unlisted.line).toContain("does not list it as independent");
    // A valid copy decides both lines even when a countersignature on this very bundle failed.
    const failedHere = await both({ countersigned_copy: copy, countersignatures: ["invalid"] });
    expect(failedHere.line).toBe(failedHere.top);
    // A copy the page could not use (no valid time): the stamp stays open and the line is the unchanged one.
    const badTime = await both({ countersigned_copy: { ...copy, at: "yesterday" } });
    expect(badTime.state).toBe("open");
    expect(badTime.line).toMatch(/^No countersignature in this copy/);
    // Uncountersigned: unchanged.
    const none = await both({});
    expect(none.state).toBe("open");
    expect(none.line).toMatch(/^No countersignature in this copy/);
  });

  it("an adjudicator's copy, whose terms are withheld, never reads as having no problems", async () => {
    const adj = (c) => ({ ...c, audience: "adjudicator", rows_state: "withheld", rows: [] });
    const b = bundleOf(SELLER, adj, (x) => { x.extensions["x-deal-v1"].book.relied_on = {}; });
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", { ...envOf(), audience: "adjudicator" });
    const ctx = { bundle: b, records: b.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    const host = renderInto(lib, module, await module.buildModel(ctx), "L2");
    expect(q(host.L2, '[data-else="problems"]').textContent).toBe("Problems spottedNot shown: each term's status is withheld from this reader");
  });

  it("no record time in any level of a shared copy, the checkers' payment table included (u239)", async () => {
    // The payment term relies on the seller's settle record, so the checkers' payment table has a row.
    const settle = SELLER.records[settleIndex];
    const withLeg = (c) => ({ ...c, rows: c.rows.map((r) => (r.id === "paid_as_agreed" ? { ...r, relied_on: [...r.relied_on, { record: settle.capsule_id, side: "seller", time: null, witnessed: false }] } : r)) });
    const addPair = (x) => { x.extensions["x-deal-v1"].book.relied_on[settle.capsule_id] = { record: structuredClone(settle) }; };
    const shared = await draw(bundleOf(SELLER, withLeg, addPair));
    const legRow = q(shared.host.L2, `[data-leg-record="${settle.capsule_id}"]`).closest("tr");
    expect(legRow.querySelector("[data-time]") === null).toBe(true);
    expect(legRow.textContent).toContain("no time");
    const own = await draw(bundleOf(SELLER, (c) => withLeg(asKeep(c)), addPair));
    expect(q(own.host.L2, `[data-leg-record="${settle.capsule_id}"]`).closest("tr").querySelector("[data-time]") === null).toBe(false);
  });
});

describe("the technical layer stays, under For checkers and Technical details", () => {
  it("L1 lists every sealed record once and the copy's own facts, then where the deal stands and its terms", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    // One disclosure, "Technical details" (the L2 slot's); the L1 slot is empty, and "For checkers" is a labelled section inside it.
    expect(q(host.L2, "summary").textContent).toBe("Technical details");
    expect(host.L1.textContent).toBe("");
    expect(host.L2.textContent).toContain("For checkers: every sealed record");
    const ids = [...host.L2.querySelectorAll("[data-inventory-record]")].map((e) => e.getAttribute("data-inventory-record"));
    // The bundle's records in their order, with the relied-on record the copy carries only in its book (#476).
    const bundled = SELLER.records.map((r) => r.capsule_id);
    expect(ids.filter((id) => bundled.includes(id))).toEqual(bundled);
    expect(ids).toHaveLength(new Set(bundled.concat(Object.keys(SELLER.extensions["x-deal-v1"].book.relied_on))).size);
    expect(q(host.L2, '[data-inventory="facts"]').textContent).toContain("capsuleviewer.receipt.wording.en/v1");
    expect(q(host.L2, '[data-inventory="facts"]').textContent).toContain("Producer versionnot recorded");
    expect(q(host.L2, "[data-deal-state]")).not.toBeNull();
    expect(host.L2.querySelectorAll("[data-row-status]").length).toBe(2);
  });

  it("L2 keeps the ladder of rungs, the records each term rests on and what the report rests on", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    expect(q(host.L2, "summary").textContent).toBe("Technical details");
    expect(q(host.L2, '[data-rung="witness"]')).not.toBeNull();
    expect(q(host.L2, '[data-rung="countersign"]')).not.toBeNull();
    expect(q(host.L2, '[data-cv="verification-details"]')).not.toBeNull();
    expect(host.L2.textContent).toContain("What this report rests on");
    expect(q(host.L2, "[data-pack]")).not.toBeNull();
  });
});

const chromePath = findChrome();
describe.skipIf(!chromePath)("on a phone, in headless Chromium: one column, nothing wider than the screen", () => {
  let browser, tab, dir;
  beforeAll(async () => {
    dir = mkdtempSync(join(tmpdir(), "cv-deal-surface-"));
    browser = await launch(chromePath);
    tab = await browser.newPage();
  }, 150000);
  afterAll(async () => {
    if (browser) await browser.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }, CLOSE_TIMEOUT_MS);

  for (const width of [360, 390, 1280]) {
    it(`at ${width}px, every drawer and the technical layers open`, async () => {
      const { lib, host } = await draw(bundleOf(SELLER, asKeep));
      const styles = [...lib.document.head.querySelectorAll("style")].map((s) => s.outerHTML).join("");
      const body = [host.L0, host.L1, host.L2].map((h) => h.innerHTML).join("").replace(/<details(?![^>]*\bopen\b)/g, "<details open");
      const file = join(dir, `surface-${width}.html`);
      writeFileSync(file, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${body}</main></body></html>`);
      await tab.open(pathToFileURL(file).href, { width, media: "screen" });
      await tab.evaluate("document.fonts.ready.then(() => true)");
      // The surface (L0) never scrolls sideways; the checkers' tables may scroll inside their own wrap.
      const overflow = await tab.evaluate(`(() => {
        const limit = document.documentElement.clientWidth + 1;
        return [...document.querySelectorAll('[data-receipt-surface] *')]
          .filter((e) => !e.closest('.cv-table-wrap') && e.getBoundingClientRect().right > limit)
          .map((e) => e.tagName + '.' + e.getAttribute('class'));
      })()`);
      expect(overflow).toEqual([]);
      const cards = await tab.evaluate(`getComputedStyle(document.querySelector('.cv-rcpt-cards')).gridTemplateColumns.split(' ').length`);
      expect(cards).toBeGreaterThanOrEqual(1);
      // The verdict's amount is the largest text on the first screen (#448): bigger than the sentence beside it and the cards.
      const sizes = await tab.evaluate(`(() => { const px = (sel) => parseFloat(getComputedStyle(document.querySelector(sel)).fontSize); return [px('.cv-rcpt-amount'), px('.cv-rcpt-headline'), px('.cv-rcpt-card__value')]; })()`);
      expect(sizes[0]).toBeGreaterThan(sizes[1]);
      expect(sizes[0]).toBeGreaterThan(sizes[2]);
    }, 60000);
  }
});

// capsule-viewer#461 (Steven's 11-26 hand run): the receipt names no one the copy does not name, says
// capsulectl once above the fold, and keeps the verify commands.
describe("#461: who and what, and capsulectl said once", () => {
  const witnessed = { book_witnessed: { status: "verified", witness: "Action State's witness", at: "2026-11-25T14:31:31Z" } };
  // "capsulectl" in L0 outside "Check it yourself", whose commands stay (item 3).
  const attributions = (host) => {
    const l0 = host.L0.cloneNode(true);
    l0.querySelector('[data-surface="check"]')?.remove();
    return (l0.textContent.match(/capsulectl/g) || []).length;
  };

  it("item 1: the hero names no party and no item when the copy carries none, and fills nothing in", async () => {
    for (const drawn of [await draw(bundleOf(SELLER, asKeep)), await draw(bundleOf(SELLER)), await draw(bundleOf(BUYER))]) {
      const hero = q(drawn.host.L0, ".cv-rcpt-hero").textContent;
      // The Alder copy's only near hints: the record's operator (the holder's own) and the seller's own perform observation.
      expect(hero).not.toMatch(/alder|badge|ard-/i);
    }
  });

  it("item 2: capsulectl is said at most once above the fold; the proof panel, in Technical details, carries the attribution as the verifier (#549), on own, shared, seller and buyer copies", async () => {
    const cases = [
      await draw(bundleOf(SELLER, asKeep), { assurance: witnessed }),
      await draw(bundleOf(SELLER)),
      await draw(bundleOf(SELLER, asKeep), { assurance: witnessed, carrier: "report" }),
      await draw(bundleOf(BUYER, asKeep), { assurance: witnessed }),
      await draw(bundleOf(SELLER, asKeep), { assurance: { ...witnessed, checks: null } }),
      await draw(bundleOf(SELLER, asKeep), { assurance: { ...witnessed, checks: { ...ALL_PASS, graph_closure: { status: "fail", findings: ["x"] } } } }),
    ];
    for (const { host } of cases) {
      expect(attributions(host)).toBeLessThanOrEqual(1);
      expect(q(host.L2, '[data-surface="proof"] [data-proof]').textContent).toMatch(/\bthe verifier\b/i);
    }
  });

  it("item 2: the card, stamp, time stamp row and tile say what was checked", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: witnessed });
    expect(q(host.L0, '[data-card="other"] .cv-rcpt-card__value').textContent).toBe("Their signed agreement: checked");
    expect(q(host.L2, '[data-check="witnesses"] .cv-rcpt-proof__label').textContent).toMatch(/^Witness time stamp: Action State's witness at .+, on your own book$/);
    expect(q(host.L2, '[data-else="half"]').textContent).toContain("This copy carries the buyer's signed agreement. It covers their agreement only, not anything after it.");
    const shared = await draw(bundleOf(SELLER));
    expect(q(shared.host.L2, '[data-else="half"]').textContent).toContain("This copy carries the other side's signed agreement.");
    expect(q(shared.host.L2, '[data-check="counterparty_half"] .cv-rcpt-proof__label').textContent).toBe("The other side's signed agreement");
    const buyer = await draw(bundleOf(BUYER, asKeep));
    expect(q(buyer.host.L2, '[data-check="counterparty_half"] .cv-rcpt-proof__label').textContent).toBe("The seller's signed agreement");
  });

  it("item 2: the other side's agreement is a proof row as capsulectl reported it, and a failed one makes the summary say no", async () => {
    const row = (host) => q(host.L2, '[data-check="counterparty_half"]');
    const lede = (host) => q(host.L2, "[data-proof]");
    const ok = await draw(bundleOf(SELLER, asKeep));
    expect(row(ok.host).getAttribute("data-check-status")).toBe("pass");
    expect(lede(ok.host).getAttribute("data-proof")).toBe("passed");
    const none = await draw(bundleOf(SELLER, asKeep), { assurance: { counterparty_half: null } });
    expect(row(none.host)).toBeNull();
    expect(q(none.host.L0, '[data-card="other"] .cv-rcpt-card__value').textContent).toBe("Not in this copy");
    for (const checks of [ALL_PASS, { ...ALL_PASS, checkpoint: { status: "withheld", findings: [] } }, null]) {
      const failed = await draw(bundleOf(SELLER, asKeep), { assurance: { counterparty_half: "failed", checks } });
      expect(row(failed.host).getAttribute("data-check-status")).toBe("fail");
      expect(lede(failed.host).getAttribute("data-proof")).toBe("failed");
      expect(lede(failed.host).textContent).toBe("No. The verifier failed a test when this page was made. The page shows its answers; it did not re-check by itself.");
    }
  });

  it("item 2: with no per-test answer, the rows capsulectl did answer are still attributed to it", async () => {
    for (const assurance of [{ checks: null }, { checks: null, counterparty_half: null, ...witnessed }]) {
      const { host } = await draw(bundleOf(SELLER, asKeep), { assurance });
      expect(q(host.L2, "[data-proof]").getAttribute("data-proof")).toBe("some");
      expect(q(host.L2, "[data-proof]").textContent).toBe("These are the only answers the verifier gave this page; a test marked – was not among them. Download the proof file and check it yourself.");
    }
    const nothing = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: null, counterparty_half: null } });
    expect(q(nothing.host.L2, "[data-proof]").getAttribute("data-proof")).toBe("none");
  });

  it("item 3: Check it yourself keeps both verify commands", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: witnessed });
    const check = q(host.L2, '[data-surface="check"]');
    expect(q(check, '[data-verify-command="page"]').textContent).toBe("capsulectl deal verify --bundle receipt.html");
    expect(q(check, '[data-verify-command="download"]').textContent).toBe("capsulectl deal verify --bundle deal-fe219bb1ab3d4dec.bundle.json");
  });
});

// The golden pages: the surface (L0, toggles closed) of the holder's own copy, a shared copy, the buyer's keep
// copy with its sealed offer, and a paid buyer's keep copy with its sealed offer (#512), each one self-contained
// HTML page, its styles inlined and no script. The PNGs in tests/goldens/ are screenshots of these pages; the
// pages themselves are checked in beside them
// (receipt-deal-v1-<name>.html, capsule-viewer#509) so a reader outside these tests can open a current deal receipt.
// Fonts differ between machines, so the PNGs' pixels are not compared; the pages' bytes are. Regenerate both with
//   UPDATE_GOLDENS=1 npx vitest run js-tests/receipt_deal_v1_surface.test.js
const GOLDENS = join(ROOT, "tests", "goldens");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
const witnessed = { book_witnessed: { status: "verified", witness: "Action State's witness", at: "2026-11-25T14:31:31Z" } };
const GOLDEN_PAGES = [
  { name: "own", bundle: () => bundleOf(SELLER, asKeep), assurance: witnessed },
  { name: "shared", bundle: () => bundleOf(SELLER), assurance: {} },
  // The buyer's keep copy with the buyer's own sealed offer: the item in the hero (#461 item 1).
  {
    name: "item",
    bundle: () => JSON.parse(readFileSync(join(DATA, "offer", "keep-copy.bundle.json"), "utf8")),
    assurance: { deal_offer: JSON.parse(readFileSync(join(DATA, "offer", "offer.json"), "utf8")) },
  },
  // The buyer's keep copy of a deal paid in full and settled, with the buyer's sealed offer (buyer-paid/,
  // capsule-viewer#512): what was bought, the amount paid and to whom, on the buyer's own page.
  {
    name: "buyer-paid",
    bundle: () => JSON.parse(readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8")),
    assurance: { deal_offer: JSON.parse(readFileSync(join(DATA, "buyer-paid", "keep-copy.offer.json"), "utf8")) },
  },
  // The adjudicator copy the buyer cut of a disputed deal (view-model/adjudicator-copy, capsule-viewer#556): the
  // rows are withheld, so no term, name or payee is on the page.
  {
    name: "adjudicator",
    widths: [393, 1440],
    bundle: () => JSON.parse(readFileSync(join(DATA, "view-model", "adjudicator-copy.bundle.json"), "utf8")),
    assurance: {},
  },
  // The same copy with the witness time stamp capsulectl could not verify (#557; the answer is stated, as the own page's
  // is: a standalone keep copy carries no witness receipt for capsulectl to fail). The one failed copy that reaches the
  // receipt: the page refuses a copy whose checks or agreement fail, and the other three failure goldens are that refusal.
  {
    name: "bad-witness",
    bundle: () => JSON.parse(readFileSync(join(DATA, "buyer-paid", "keep-copy.bundle.json"), "utf8")),
    assurance: {
      deal_offer: JSON.parse(readFileSync(join(DATA, "buyer-paid", "keep-copy.offer.json"), "utf8")),
      book_witnessed: { status: "failed", witness: "Action State's witness", independent: null },
    },
  },
];
async function goldenPage(page) {
  const { lib, host } = await draw(page.bundle(), { assurance: page.assurance, depth: "L0" });
  const styles = [...lib.document.head.querySelectorAll("style")].map((e) => e.outerHTML).join("");
  return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title>${styles}</head><body class="cv-kit"><main class="cv-page">${host.L0.innerHTML}</main></body></html>\n`;
}

describe("the golden pages are checked in as the receipt draws them now (#509)", () => {
  // The pages are compared without a browser, but their PNGs are drawn only in one: an update without
  // Chromium would rewrite the pages and leave the PNGs beside them stale.
  it.runIf(UPDATE)("UPDATE_GOLDENS=1 has a Chromium to redraw the PNGs with", () => {
    expect(chromePath, "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs").toBeTruthy();
  });
  for (const page of GOLDEN_PAGES) {
    it(`receipt-deal-v1-${page.name}.html`, async () => {
      const html = await goldenPage(page);
      const path = join(GOLDENS, `receipt-deal-v1-${page.name}.html`);
      if (UPDATE) writeFileSync(path, html);
      expect(existsSync(path), `golden ${path} is not committed; run with UPDATE_GOLDENS=1`).toBe(true);
      // A plain equality, not toBe: on a stale page the message is the command, not a 30 kB diff.
      expect(readFileSync(path, "utf8") === html, `golden ${path} differs from what the receipt draws now; run with UPDATE_GOLDENS=1`).toBe(true);
      // Self-contained: no script, nothing loaded from elsewhere.
      expect(html).not.toMatch(/<script|<link|<img|<iframe|\burl\(|@import/i);
    });
  }
});

// capsule-viewer#512: the buyer-paid page answers a buyer's "what was bought and paid, to whom". The fixture's own
// facts are checked first, so a regenerated golden cannot accept a copy that is not a paid buyer's keep copy.
describe("the paid buyer's own receipt (#512)", () => {
  const page = GOLDEN_PAGES.find((p) => p.name === "buyer-paid");
  it("the fixture: the buyer's keep copy, settled, its row agreed and met, offer price = row owed = payment", () => {
    const b = page.bundle();
    const report = b.extensions["x-deal-report/v0"].agent_input;
    expect(report).toMatchObject({ audience: "keep", settled: true });
    expect(report.rows).toHaveLength(1);
    expect(report.rows[0]).toMatchObject({ id: "paid_as_agreed", owed_by: "buyer", status: "agreed", value: "met", owed: { amount_minor: 4500, currency: "USD" } });
    const offer = page.assurance.deal_offer.body;
    expect(offer).toMatchObject({ role: "buyer", terms: { item: "Oak desk lamp", quantity: 1, price_minor: 4500, currency: "USD" } });
    expect(offer.terms_rows.rows[0].owed).toEqual(report.rows[0].owed);
    // The one payment record: the buyer's own, settled, for the price (its settlement member, as capsulectl sealed it).
    const paid = b.records.filter((r) => r.settlement).map((r) => r.settlement);
    expect(paid).toEqual([expect.objectContaining({ sealer_role: "payer", status: "settled", amount: { assetCode: "USD", assetScale: 2, value: "4500" } })]);
  });

  it("the page: an order receipt naming the item, quantity and total, the amount paid, and the seller as the other side", async () => {
    const { host } = await draw(page.bundle(), { assurance: page.assurance, depth: "L0" });
    expect(q(host.L0, "[data-receipt-title]").textContent).toBe("Order receipt");
    expect(q(host.L0, '[data-banner="private"]').textContent).toBe("Private: your copy");
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("settled");
    expect(q(host.L0, "[data-hero-item]").textContent).toBe("Oak desk lamp");
    expect(q(host.L0, "[data-hero-terms]").textContent).toBe("Quantity: 1 · Total: 45.00 USD");
    const paid = q(host.L0, '[data-card="paid"]');
    expect(paid.querySelector(".cv-rcpt-card__value").textContent).toBe("45.00 USD");
    expect(paid.querySelector(".cv-rcpt-card__note").textContent).toBe("Recorded as settled");
    const other = q(host.L0, '[data-card="other"]');
    expect(other.querySelector(".cv-rcpt-card__label").textContent).toBe("Seller's side");
    expect(other.querySelector(".cv-rcpt-card__value").textContent).toBe("Their signed agreement: checked");
  });

  // evidencebook-skills#507: the Payment card and the Payment steps show a recorded payment from the sealed log,
  // while the section on the records the terms rest on shows none (the terms rest on the sides' statements). The
  // section's line speaks for that section only; it never says the page shows no payment.
  it("#507: a page that shows a recorded payment never says it does not show a payment", async () => {
    const { host } = await draw(page.bundle(), { assurance: page.assurance });
    expect(q(host.L0, '[data-card="paid"] .cv-rcpt-card__note').textContent).toBe("Recorded as settled");
    expect(q(host.L2, '[data-surface="payment-steps"]')).not.toBeNull();
    const why = q(host.L2, "[data-legs-why]");
    expect(why).not.toBeNull();
    expect(why.textContent).toMatch(/this section shows none\.$/);
    expect([host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n")).not.toMatch(/does not show or check a payment/);
    // Sherlock2 on #599: the page says once that it checks no payment proof, under what it does not show.
    expect([host.L0, host.L1, host.L2].map((h) => q(h, '[data-surface="not-proven"]')).find((x) => x).textContent).toContain("That the payment was made. The amount and \"settled\" are as recorded; this page checks no payment proof.");
    // A page that shows no payment does not say it.
    const none = await draw(bundleOf(BUYER));
    expect(none.text).not.toContain("That the payment was made");
  });
});

// capsule-viewer#557: a failed deal receipt says on its first screen that the record can't be trusted and which part
// failed, in Sherlock2's words; nothing on it reads settled, done or verified. Only the failed witness time stamp reaches
// the receipt through the page runtime (a copy whose checks or agreement fail is refused: ts/test/deal-failure-goldens.test.ts);
// the module still holds every other failed answer to the same rule, for the embedders that hand it one.
describe("a failed deal receipt (#557)", () => {
  const page = GOLDEN_PAGES.find((p) => p.name === "bad-witness");
  const failedOf = async (assurance, bundle = page.bundle()) => draw(bundle, { assurance: { deal_offer: page.assurance.deal_offer, ...assurance }, depth: "L0" });
  const NOT_POSITIVE = /Settled|\bYes\b|\bDone\b|Verified|Sealed and checkpointed|Confirmed by them|As offered|Countersigned by/;
  const failedFirstScreen = (host, causes) => {
    expect(q(host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("failed");
    expect(q(host.L0, "[data-top-line]").textContent).toBe("This record can't be trusted");
    expect([...host.L0.querySelectorAll("[data-failure-cause]")].map((e) => e.textContent)).toEqual(causes);
    expect(q(host.L0, "[data-failure-next]").textContent).toBe("Ask for the file again and open it here.");
    // No seal, no amount as a verdict, no card or trust answer that reads settled or checked-and-fine.
    expect(host.L0.querySelector("[data-seal],[data-mood],[data-verdict-amount],[data-hero-item]")).toBeNull();
    expect(host.L0.querySelector('[data-trust-state="met"]')).toBeNull();
    expect(host.L0.textContent).not.toMatch(NOT_POSITIVE);
    expect(q(host.L0, '[data-card="status"] [data-card-status]').textContent).toBe("Can't be trusted");
    expect(q(host.L0, '[data-card="paid"] .cv-rcpt-card__note').textContent).toBe("As recorded, not trusted");
    // The caveats do not say the record was unchanged (the twin's point on #580).
    expect(q(host.L0, '[data-surface="not-proven"]').textContent).not.toMatch(/wasn't changed after sealing/);
    // No date read from the failed record stands as fact: the dispute window is not drawn (Sherlock2, on #580).
    expect(q(host.L0, '[data-card="window"]')).toBeNull();
  };

  it("a bad witness time stamp: the first screen says so; no stamp or trust answer says 'Changed after sealing'", async () => {
    const { host } = await draw(page.bundle(), { assurance: page.assurance, depth: "L0" });
    failedFirstScreen(host, ["The witness time stamp didn't verify."]);
    expect(host.L0.textContent).not.toMatch(/Changed after sealing/);
    // The other side's agreement did verify; the card says the time stamp did not (Sherlock2, on #580).
    expect(q(host.L0, '[data-card="other"] .cv-rcpt-card__value').textContent).toBe("Their signed agreement: checked. The time stamp was not.");
    // Said once, on the first screen: the trust line has nothing of its own to add for a witness.
    expect(q(host.L0, '[data-surface="trust"]')).toBeNull();
    // The same page read as the happy path is untouched: the existing goldens stay as they were.
    const calm = await draw(page.bundle(), { assurance: { deal_offer: page.assurance.deal_offer }, depth: "L0" });
    expect(q(calm.host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("settled");
  });

  it("a failed answer of any kind makes the same first screen: a changed step, a missing one, steps that do not line up, the other side's agreement, a verdict with no cause", async () => {
    const fail = (name) => ({ ...ALL_PASS, [name]: { status: "fail", findings: ["x"] } });
    const cases = [
      [{ checks: fail("producer_signatures") }, ["A step was changed after it was sealed."], "Changed after sealing"],
      [{ checks: fail("checkpoint") }, ["A step was changed after it was sealed."], "Changed after sealing"],
      [{ checks: fail("interval_coverage") }, ["A step is missing from the log."], "A step is missing"],
      // A failed closure or membership names no cause, and when interval_coverage failed too the step is "missing" only.
      [{ checks: fail("graph_closure") }, ["The steps don't line up: one may be missing or changed."], "The steps don't line up: one may be missing or changed."],
      [{ checks: { ...fail("graph_closure"), interval_coverage: { status: "fail", findings: ["x"] } } }, ["A step is missing from the log."], "A step is missing"],
      [{ counterparty_half: "failed" }, ["The seller's signed agreement didn't verify."], null],
      [{ verdict: "INVALID" }, ["The verifier did not pass this file."], null],
    ];
    for (const [assurance, causes, trust] of cases) {
      const { host } = await failedOf(assurance);
      failedFirstScreen(host, causes);
      if (trust !== null) expect(q(host.L0, '[data-trust="rewritten"]').textContent).toBe(trust);
    }
    // The proof summary under Technical details agrees: an INVALID verdict with every named check passed says no, never "Yes".
    const invalid = await failedOf({ verdict: "INVALID" });
    expect(q(invalid.host.L2, "[data-proof]").getAttribute("data-proof")).toBe("failed");
    expect(invalid.host.L2.textContent).not.toMatch(/\bYes\./);
    // More than one cause: one sentence each, the record's first.
    const both = await failedOf({ checks: fail("producer_signatures"), counterparty_half: "failed", book_witnessed: page.assurance.book_witnessed });
    failedFirstScreen(both.host, ["A step was changed after it was sealed.", "The seller's signed agreement didn't verify.", "The witness time stamp didn't verify."]);
  });

  it("the other side is named by the holder's side: a seller's copy says the buyer's agreement", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: { counterparty_half: "failed" }, depth: "L0" });
    expect([...host.L0.querySelectorAll("[data-failure-cause]")].map((e) => e.textContent)).toEqual(["The buyer's signed agreement didn't verify."]);
  });

  it("a passed check, a withheld one and no answer at all are not failures", async () => {
    for (const assurance of [{}, { checks: null }, { checks: { ...ALL_PASS, checkpoint: { status: "withheld", findings: [] } } }, { verdict: "VALID" }]) {
      const { host } = await failedOf(assurance);
      expect(host.L0.querySelector("[data-failure-cause]"), JSON.stringify(assurance)).toBeNull();
    }
  });
});

// #461 in a real browser: on the first screen (900px high, as headlessChrome.js opens every page) the
// surface says capsulectl at most once outside "Check it yourself", at a phone's width and a desktop's.
describe.skipIf(!chromePath)("#461 above the fold, in headless Chromium, with its goldens", () => {
  let browser, tab, dir;
  beforeAll(async () => {
    dir = mkdtempSync(join(tmpdir(), "cv-deal-461-"));
    browser = await launch(chromePath);
    tab = await browser.newPage();
  }, 150000);
  afterAll(async () => {
    if (browser) await browser.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }, CLOSE_TIMEOUT_MS);

  for (const width of [390, 1280, 393, 1440]) {
    for (const page of GOLDEN_PAGES.filter((p) => (p.widths || [390, 1280]).includes(width))) {
      it(`the ${page.name} copy at ${width}px`, async () => {
        // The same page the HTML golden holds, so the PNG is a screenshot of the checked-in page.
        const file = join(dir, `${page.name}-${width}.html`);
        writeFileSync(file, await goldenPage(page));
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        await tab.evaluate("document.fonts.ready.then(() => true)");
        const said = await tab.evaluate(`(() => {
          const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
          const out = [];
          for (let n = walker.nextNode(); n; n = walker.nextNode()) {
            if (!/capsulectl/.test(n.textContent) || n.parentElement.closest('[data-surface="check"]')) continue;
            const r = n.parentElement.getBoundingClientRect();
            if (r.top < window.innerHeight && r.height > 0) out.push(n.textContent);
          }
          return out;
        })()`);
        expect(said.length).toBeLessThanOrEqual(1);
        const shot = await tab.screenshot();
        const path = join(GOLDENS, `receipt-deal-v1-${page.name}-${width}.png`);
        if (UPDATE) writeFileSync(path, shot);
        expect(existsSync(path), `golden ${path} is not committed; run with UPDATE_GOLDENS=1`).toBe(true);
        expect(readFileSync(path).readUInt32BE(16)).toBe(width);
      }, 60000);
    }
  }
});

// #461 item 1 at the module: the item from the holder's own sealed offer (tests/testdata/deal-v1/offer, a real deal
// written by capsulectl), drawn only when its SHA-256 over JCS is the digest the copy's own sealed agreement cites.
describe("#461: the item from the holder's sealed offer, in the module", () => {
  const OFFER_DIR = join(DATA, "offer");
  const KEEP = JSON.parse(readFileSync(join(OFFER_DIR, "keep-copy.bundle.json"), "utf8"));
  const OFFER = JSON.parse(readFileSync(join(OFFER_DIR, "offer.json"), "utf8"));
  const ITEM = "200 conference badges, delivered by Friday";
  const item = async (bundle, offer) => {
    const { host, model } = await draw(bundle, { assurance: { deal_offer: offer } });
    return { model: model.item === null ? null : model.item.value, drawn: q(host.L0, ".cv-rcpt-hero [data-hero-item]")?.textContent ?? null, host };
  };
  const edited = (edit) => { const o = structuredClone(OFFER); edit(o); return o; };

  it("the offer the agreement cites: its terms.item, in the hero", async () => {
    const got = await item(structuredClone(KEEP), OFFER);
    expect(got).toMatchObject({ model: ITEM, drawn: ITEM });
  });

  // The agreement re-sealed to cite *offer*, its hash chain redone (payload -> header commitment -> the record's
  // agent_input_digest), as a module sees it: the record's signature is the runtime's to check before any module
  // draws (ts/test/receipt-deal-v1-item.test.ts shows a page refuses such a copy).
  const citing = async (offer) => {
    const { lib } = await draw(structuredClone(KEEP));
    const digest = lib.api.recordDigest;
    const b = structuredClone(KEEP);
    const pair = b.extensions["x-deal-v1"].book.agreement;
    pair.payload.body.offer.digest = digest(offer);
    pair.header.payload_commitments = [digest(pair.payload)];
    const record = b.records.find((r) => r.capsule_id === pair.record.capsule_id);
    record.model_attestation.compute_attestation.agent_input_digest = digest(pair.header);
    pair.record = record;
    return b;
  };

  it("anything else draws no item: none given, another offer, a record that is not a propose record", async () => {
    for (const offer of [undefined, null, "text", edited((o) => { o.body.terms.item = "another"; })]) {
      expect((await item(structuredClone(KEEP), offer)).drawn).toBeNull();
    }
    // Cited by the agreement, but not a propose record.
    const agreeKind = edited((o) => { o["x-deal-v1"].record_type = "agree"; });
    expect((await item(await citing(agreeKind), agreeKind)).drawn).toBeNull();
  });

  it("an offer that is not canonical JSON (a non-integer number) has no digest and draws no item", async () => {
    const { lib } = await draw(structuredClone(KEEP));
    const o = edited((x) => { x.body.terms.quantity = 1.5; });
    expect(lib.api.recordDigest(o)).toBeNull();
    expect((await item(structuredClone(KEEP), o)).drawn).toBeNull();
  });

  it("on an offer the agreement cites: a missing, blank or non-string item draws nothing; a padded one is trimmed", async () => {
    // The chain helper itself works: the agreement now cites a changed offer, and its item is drawn.
    const changed = edited((x) => { x.body.terms.item = "changed"; });
    expect((await item(await citing(changed), changed)).drawn).toBe("changed");
    for (const value of [undefined, "   ", 7, null]) {
      const o = edited((x) => { if (value === undefined) delete x.body.terms.item; else x.body.terms.item = value; });
      expect((await item(await citing(o), o)).drawn).toBeNull();
    }
    const padded = edited((x) => { x.body.terms.item = `  ${ITEM}  `; });
    expect((await item(await citing(padded), padded)).drawn).toBe(ITEM);
  });

  it("an agreement payload that is not the sealed one draws no item, even with the offer it now names", async () => {
    const b = structuredClone(KEEP);
    const forged = edited((o) => { o.body.terms.item = "forged"; });
    const { lib } = await draw(structuredClone(KEEP));
    b.extensions["x-deal-v1"].book.agreement.payload.body.offer.digest = lib.api.recordDigest(forged);
    // The header still commits to the sealed agreement, so the page reads that one, which cites the real offer.
    expect((await item(b, forged)).drawn).toBeNull();
  });

  it("on the holder's own page only: a shared copy, or the holder's copy carried in a report or page, shows no item", async () => {
    const asShared = structuredClone(KEEP);
    const x = asShared.extensions["x-deal-report/v0"];
    x.agent_input = { ...x.agent_input, audience: "counterparty" };
    expect((await item(asShared, OFFER)).drawn).toBeNull();
    for (const carrier of ["report", "page"]) {
      const { host } = await draw(structuredClone(KEEP), { assurance: { deal_offer: OFFER }, carrier });
      expect(q(host.L0, "[data-hero-item]")).toBeNull();
      expect(host.L0.textContent).not.toContain(ITEM);
    }
  });

  it("names nothing about the seller: no key id, no name", async () => {
    const real = await item(structuredClone(KEEP), OFFER);
    const hero = q(real.host.L0, ".cv-rcpt-hero").textContent;
    const counterparty = KEEP.extensions["x-deal-v1"].book.agreement.payload.body.counterparty_key;
    expect(hero).not.toContain(counterparty.slice(0, 8));
    expect(hero.replace(ITEM, "")).not.toMatch(/seller:|from [A-Z]/);
  });
});

// capsule-viewer#448: the one layer order and the shared status words (docs/design/dealing-order.md). The pack
// ts/src/wording/dealing.en.json holds them; the script has them compiled in (go generate), so these tests read the
// pack and hold the page to it.
describe("#448: the shared layer order and trust line", () => {
  const PACK = JSON.parse(readFileSync(join(ROOT, "ts", "src", "wording", "dealing.en.json"), "utf8"));
  const label = (key) => PACK.entries[key];

  it("L0 holds verdict, facts, trust, then the caveats; Technical details is the one disclosure, collapsed", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { depth: "L0" });
    const order = [...host.L0.querySelectorAll("[data-surface]")].map((e) => e.getAttribute("data-surface")).filter((n) => ["header", "top", "cards", "trust", "not-proven", "footer"].includes(n));
    // verdict (top: sentence, amount), facts (cards), trust, caveats
    expect(order).toEqual(["header", "top", "cards", "trust", "not-proven", "footer"]);
    expect(q(host.L0, '[data-surface="not-proven"] h3').textContent).toBe(label("layer.caveats"));
    const disclosures = [...host.L0.querySelectorAll("details"), ...host.L1.querySelectorAll("details")];
    expect(disclosures).toHaveLength(0);
    const outer = [...host.L2.querySelectorAll("details")].filter((d) => d.parentElement.closest("details") === null && d.closest('[data-surface="steps"], [data-surface="payment-steps"]') === null);
    expect(outer).toHaveLength(1);
    expect(q(host.L2, "summary").textContent).toBe(label("layer.technical"));
    expect(outer[0].open).toBe(false);
  });

  it("Technical details holds its parts in the pack's order, each under the pack's label", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const heads = [...host.L2.querySelectorAll("h4.cv-rcpt-h")].map((e) => e.textContent);
    const want = PACK.technical.map((part) => label("technical." + part));
    expect(heads.filter((h) => want.includes(h))).toEqual(want);
    // "For checkers" is a labelled section inside it, after the checks heading.
    expect(host.L2.textContent.indexOf(label("technical.checks"))).toBeLessThan(host.L2.textContent.indexOf("For checkers: every sealed record"));
  });

  it("the trust line answers the four questions in the pack's order, in the pack's words", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep), { assurance: { book_witnessed: { status: "verified", witness: "W", at: "2026-11-25T14:31:31Z" } } });
    const answers = [...host.L0.querySelectorAll("[data-trust]")];
    expect(answers.map((a) => a.getAttribute("data-trust"))).toEqual(PACK.trust);
    expect(answers[0].textContent).toMatch(new RegExp("^" + label("trust.rewritten.met") + " · " + label("word.time_stamped")));
    expect(answers[1].textContent).toBe(label("trust.same_story.met"));
    expect(answers[2].textContent).toBe(label("trust.as_offered.absent"));
    expect(answers[3].textContent).toBe(label("trust.stands_behind.not_met.owner"));
  });

  it("one gloss on Sealed and Checkpointed sits under the trust line (Sherlock2, ops a556a39b)", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const gloss = host.L0.querySelectorAll("[data-trust-gloss]");
    expect(gloss).toHaveLength(1);
    expect(gloss[0].textContent).toBe(label("trust.rewritten.gloss"));
    expect(q(host.L0, '[data-surface="trust"]').parentElement.contains(gloss[0])).toBe(true);
  });

  it("a copy for others says the holder's signature and no time stamp", async () => {
    const { host } = await draw(bundleOf(SELLER));
    const answers = [...host.L0.querySelectorAll("[data-trust]")];
    expect(answers[3].textContent).toBe(label("trust.stands_behind.not_met"));
    expect(answers[0].textContent).not.toContain(label("word.time_stamped"));
  });

  it("warnings live in the verdict layer only, and only for a failed answer", async () => {
    const calm = await draw(bundleOf(SELLER, asKeep));
    expect(calm.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    const failed = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: { ...ALL_PASS, checkpoint: { status: "fail", findings: ["x"] } } } });
    // A failed copy says it in the verdict layer's own failed first screen (#557: the headline and its cause), not as a
    // warning line beside a settled one; the trust line holds the failed answer.
    expect(failed.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    expect(q(failed.host.L0, "[data-top-line]").getAttribute("data-top-line")).toBe("failed");
    expect(q(failed.host.L0, '[data-trust="rewritten"]').textContent).toBe(label("trust.rewritten.not_met"));
    expect(failed.host.L2.querySelectorAll("[data-warning]")).toHaveLength(0);
    // A withheld checkpoint answer is not checked: neutral, no warning, never "not yet checkpointed".
    const open = await draw(bundleOf(SELLER, asKeep), { assurance: { checks: { ...ALL_PASS, checkpoint: { status: "withheld", findings: [] } } } });
    expect(open.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    expect(q(open.host.L0, '[data-trust="rewritten"]').textContent).toBe(label("trust.rewritten.not_checked"));
  });

  it("a ruled term answers 'Not as offered' and warns in the verdict", async () => {
    const ruled = (c) => ({ ...asKeep(c), settled: false, rows: [c.rows[0], { ...c.rows[1], status: "ruled", remedy: "none", ruling: { final: true, value: "not_met", against: "seller" } }] });
    const { host } = await draw(bundleOf(SELLER, ruled));
    expect(q(host.L0, '[data-trust="as_offered"]').textContent).toBe(label("trust.as_offered.not_met"));
    expect(q(host.L0, '[data-warning="as_offered"]')).not.toBeNull();
  });

  it("'As offered' needs the offer on this page and every listed term met: not from an offer the page leaves out, not from open or withheld terms", async () => {
    const OFFER_DIR = join(DATA, "offer");
    const KEEP = JSON.parse(readFileSync(join(OFFER_DIR, "keep-copy.bundle.json"), "utf8"));
    const OFFER = JSON.parse(readFileSync(join(OFFER_DIR, "offer.json"), "utf8"));
    const asked = (host) => q(host.L0, '[data-trust="as_offered"]').textContent;
    const settledMet = (c) => ({ ...c, settled: true, rows: c.rows.map((r) => ({ ...r, status: "agreed", value: "met" })) });
    const given = { assurance: { deal_offer: OFFER } };
    // The holder's own page, the offer capsulectl gave, a settled deal with every term met: exactly As offered.
    expect(asked((await draw(bundleOf(KEEP, settledMet), given)).host)).toBe(label("trust.as_offered.met"));
    // One term still open: neutral, never As offered.
    const open = (c) => ({ ...settledMet(c), settled: false, rows: settledMet(c).rows.map((r, i) => (i === 0 ? { ...r, status: "not_due", value: null } : r)) });
    expect(asked((await draw(bundleOf(KEEP, open), given)).host)).toBe("Not final yet");
    // The terms withheld from this reader decide nothing.
    // (A keep copy never withholds its terms, so the built model is edited: the offer is shown, the terms are not.)
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", envOf(given.assurance));
    const b = bundleOf(KEEP, settledMet);
    const ctx = { bundle: b, records: b.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    const model = await module.buildModel(ctx);
    expect(model.item).not.toBeNull();
    model.rows_state = "withheld";
    model.rows = [];
    expect(asked(renderInto(lib, module, model, "L2"))).toBe("Terms not shown in this copy");
    // An offer the page leaves out (a carried report, a page for others) is not claimed, even on a settled, all-met deal.
    for (const carrier of ["report", "page"]) {
      const { host } = await draw(bundleOf(KEEP, settledMet), { ...given, carrier });
      expect(asked(host)).toBe(label("trust.as_offered.absent"));
    }
  });

  it("a disagreement is said before a failed check of the other side's agreement", async () => {
    const disagree = (c) => ({ ...asKeep(c), settled: false, rows: c.rows.map((r, i) => (i === 0 ? { ...r, status: "in_disagreement" } : r)) });
    const { host } = await draw(bundleOf(SELLER, disagree), { assurance: { counterparty_half: "failed" } });
    expect(q(host.L0, '[data-trust="same_story"]').textContent).toBe(label("trust.same_story.not_met"));
    // The failed agreement makes the copy a failed one (#557): its cause is on the first screen.
    expect(q(host.L0, '[data-failure-cause="half"]')).not.toBeNull();
  });

  it("a failed signature check warns, in words that name its question (Sherlock2, ops 2cea6e0f)", async () => {
    const half = await draw(bundleOf(SELLER, asKeep), { assurance: { counterparty_half: "failed" } });
    expect(q(half.host.L0, '[data-trust="same_story"]').textContent).toBe(label("trust.same_story.failed"));
    expect(q(half.host.L0, '[data-failure-cause="half"]').textContent).toBe("The buyer's signed agreement didn't verify.");
    const sig = await draw(bundleOf(SELLER, asKeep), { assurance: { countersigned: [{ kind: "invalid", name: null, at: null }] } });
    expect(q(sig.host.L0, '[data-trust="stands_behind"]').textContent).toBe(label("trust.stands_behind.failed"));
    expect(q(sig.host.L0, '[data-warning="stands_behind"]')).not.toBeNull();
    // Not checked is neutral, and each slot's words name its question: no bare "Not checked here" in the line.
    const none = await draw(bundleOf(SELLER, asKeep), { assurance: { countersignatures: ["unverified"], checks: null } });
    expect(q(none.host.L0, '[data-trust="stands_behind"]').textContent).toBe(label("trust.stands_behind.not_checked"));
    expect(q(none.host.L0, '[data-trust="rewritten"]').textContent).toBe(label("trust.rewritten.not_checked"));
    expect(none.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    expect(q(none.host.L0, '[data-surface="trust"]').textContent).not.toMatch(/Not checked here|Didn't verify/);
  });

  it("'As offered' on a settled deal: not met by a term not met (remedied, or agreed or uncontested as not met), neutral when none came due, 'Not final yet' only while open", async () => {
    const OFFER_DIR = join(DATA, "offer");
    const KEEP = JSON.parse(readFileSync(join(OFFER_DIR, "keep-copy.bundle.json"), "utf8"));
    const OFFER = JSON.parse(readFileSync(join(OFFER_DIR, "offer.json"), "utf8"));
    const given = { assurance: { deal_offer: OFFER } };
    const draws = (edit) => draw(bundleOf(KEEP, edit), given);
    const settled = (rowEdit) => (c) => ({ ...asKeep(c), settled: true, rows: c.rows.map((r, i) => (i === 0 ? { ...r, ...rowEdit } : { ...r, status: "agreed", value: "met" })) });
    // Remedied: a conceded failure with the remedy made.
    const remedied = await draws(settled({ status: "agreed", value: "not_met", remedy: "made", remedy_made: true }));
    expect(q(remedied.host.L0, '[data-top-line]').getAttribute("data-top-line")).toBe("remedied");
    expect(q(remedied.host.L0, '[data-trust="as_offered"]').textContent).toBe(label("trust.as_offered.not_met"));
    expect(q(remedied.host.L0, '[data-warning="as_offered"]')).not.toBeNull();
    // Agreed as not met, and uncontested as not met.
    for (const status of ["agreed", "uncontested"]) {
      const d = await draws(settled({ status, value: "not_met", remedy: null, remedy_made: false }));
      expect(q(d.host.L0, '[data-trust="as_offered"]').textContent, status).toBe(label("trust.as_offered.not_met"));
      expect(q(d.host.L0, '[data-warning="as_offered"]'), status).not.toBeNull();
    }
    // No term came due: neutral.
    const none = await draws((c) => ({ ...asKeep(c), settled: true, rows: c.rows.map((r) => ({ ...r, status: "not_reached", value: null })) }));
    expect(q(none.host.L0, '[data-top-line]').getAttribute("data-top-line")).toBe("none_due");
    expect(q(none.host.L0, '[data-trust="as_offered"]').textContent).toBe(label("trust.as_offered.none_due"));
    expect(none.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    // Settled, but a term is still waiting or in dispute and none is not met: neutral "Terms not settled yet", never "Not final yet".
    const waiting = await draws((c) => ({ ...asKeep(c), settled: true, rows: c.rows.map((r, i) => (i === 0 ? { ...r, status: "waiting", value: null } : { ...r, status: "agreed", value: "met" })) }));
    expect(q(waiting.host.L0, '[data-trust="as_offered"]').textContent).toBe(label("trust.as_offered.open"));
    expect(waiting.host.L0.querySelectorAll("[data-warning]")).toHaveLength(0);
    // Settled and listed with no terms at all: nothing was held back, so "No term came due", not "Terms not shown".
    const empty = await draws((c) => ({ ...asKeep(c), settled: true, rows: [] }));
    expect(q(empty.host.L0, '[data-trust="as_offered"]').textContent).toBe(label("trust.as_offered.none_due"));
    // Open (not settled): Not final yet, neutral.
    const open = await draws((c) => ({ ...asKeep(c), settled: false, rows: c.rows.map((r) => ({ ...r, status: "waiting", value: null })) }));
    expect(q(open.host.L0, '[data-trust="as_offered"]').textContent).toBe("Not final yet");
  });

  it("the page names the shared pack beside the receipt's own", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const text = host.L2.textContent;
    expect(text).toContain("capsuleviewer.receipt.wording.en/v1");
    expect(text).toContain(PACK.id);
    expect(text).toContain(createHash("sha256").update(readFileSync(join(ROOT, "ts", "src", "wording", "dealing.en.json"))).digest("hex"));
  });

  it("the verdict carries the amount beside its sentence; the facts carry the dispute window", async () => {
    const { host } = await draw(bundleOf(SELLER, asKeep));
    const top = q(host.L0, '[data-surface="top"]');
    expect(q(top, "[data-top-line]")).not.toBeNull();
    expect(q(top, "[data-verdict-amount]").textContent).toContain("2,000 msat");
    expect(q(host.L0, '[data-surface="cards"] [data-card="window"]')).not.toBeNull();
    // The fixture's window closed before its status time (#564), so the card says it ended.
    expect(q(host.L0, '[data-card="window"] .cv-rcpt-card__label').textContent).toBe("Dispute window ended");
  });
});

// #564: the window card against the status time, and a deadline's time printed once where only one zone shows.
describe("#564: the dispute window and the times it prints", () => {
  const END = "2026-11-04T23:59:59Z";
  async function drawAt(edit, { localTime = false, tz = null, intl } = {}) {
    const lib = loadScript("deal");
    if (intl !== undefined) lib.window.Intl = intl;
    const module = lib.api.createModule("deal", { ...envOf(), localTime });
    const bundle = bundleOf(SELLER, asKeep);
    const ctx = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    const model = await module.buildModel(ctx);
    edit(model);
    const before = process.env.TZ;
    if (tz !== null) process.env.TZ = tz;
    try {
      return renderInto(lib, module, model, "L0");
    } finally {
      if (tz !== null) { if (before === undefined) delete process.env.TZ; else process.env.TZ = before; }
    }
  }
  const windows = (ends) => (m) => { m.rows_state = "listed"; m.rows = ends.map((end) => ({ ...m.rows[0], window_end: end })); };
  const withAsOf = (asOf, ends = [END]) => (m) => { windows(ends)(m); m.as_of = asOf; };
  const label = (host) => q(host.L0, '[data-card="window"] .cv-rcpt-card__label').textContent;
  const value = (host) => q(host.L0, '[data-card="window"] .cv-rcpt-card__value').textContent;
  const footer = (host) => q(host.L0, '[data-surface="footer"]').textContent;

  it("reads ended when the window ended before, or at, the status time, and ends when it is after", async () => {
    expect(label(await drawAt(withAsOf("2026-11-06T09:00:00Z")))).toBe("Dispute window ended");
    expect(label(await drawAt(withAsOf(END)))).toBe("Dispute window ended");
    expect(label(await drawAt(withAsOf("2026-11-04T23:59:58Z")))).toBe("Dispute window ends");
  });

  it("says nothing of an ended window when the status time is missing or not an instant", async () => {
    expect(label(await drawAt(withAsOf("")))).toBe("Dispute window ends");
    expect(label(await drawAt(withAsOf("yesterday")))).toBe("Dispute window ends");
  });

  it("goes by the last window of several, in any order, and shows no card when none is a time", async () => {
    const early = "2026-11-01T00:00:00Z";
    const asOf = "2026-11-05T00:00:00Z";
    expect(label(await drawAt(withAsOf(asOf, [early, END])))).toBe("Dispute window ended");
    expect(label(await drawAt(withAsOf(asOf, [END, early])))).toBe("Dispute window ended");
    const late = "2026-11-09T00:00:00Z";
    expect(label(await drawAt(withAsOf(asOf, [early, late])))).toBe("Dispute window ends");
    expect(label(await drawAt(withAsOf(asOf, [late, early])))).toBe("Dispute window ends");
    const none = await drawAt(withAsOf(asOf, ["not_set"]));
    expect(q(none.L0, '[data-card="window"]')).toBeNull();
  });

  it("prints a deadline once, in UTC, on a page with no script, and its footer says UTC", async () => {
    const host = await drawAt(withAsOf("2026-11-06T09:00:00Z"));
    expect(value(host)).toBe("Nov 4, 2026, 23:59 UTC");
    expect(footer(host)).toMatch(/^Times are in UTC\./);
    expect(footer(host)).not.toContain("your time zone");
  });

  it("prints it once for a reader whose zone is UTC, and keeps the UTC bracket for any other zone", async () => {
    const utc = await drawAt(withAsOf("2026-11-06T09:00:00Z"), { localTime: true, tz: "UTC" });
    expect(value(utc)).toMatch(/^Nov 4, 2026.*UTC$/);
    expect(value(utc)).not.toContain("(");
    expect(footer(utc)).toMatch(/^Times are in your time zone\./);
    const chicago = await drawAt(withAsOf("2026-11-06T09:00:00Z"), { localTime: true, tz: "America/Chicago" });
    expect(value(chicago)).toMatch(/^Nov 4, 2026.*\(23:59 UTC\)$/);
    expect(footer(chicago)).toMatch(/^Times are in your time zone\./);
  });

  it("falls back to one UTC time and the UTC footer when the browser cannot make a local formatter", async () => {
    for (const intl of [{ DateTimeFormat: function () { throw new Error("no formatter"); } }, {}]) {
      const host = await drawAt(withAsOf("2026-11-06T09:00:00Z"), { localTime: true, tz: "America/Chicago", intl });
      expect(value(host)).toBe("Nov 4, 2026, 23:59 UTC");
      expect(footer(host)).toMatch(/^Times are in UTC\./);
    }
  });
});
