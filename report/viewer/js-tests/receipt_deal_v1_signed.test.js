// Who signed, by what the copy holds (#4394): nothing says or suggests both sides signed unless this copy carries the other
// side's signed agreement.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const copy = (name) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "deal-v1", name), "utf8"));
const VIEWS = { "the buyer's page": copy("keep-copy.bundle.json"), "the shop's page": copy("counterparty-copy.bundle.json") };
const PASS = { status: "pass", findings: [] };
const CHECKS = Object.fromEntries(["producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"].map((n) => [n, PASS]));
CHECKS.witnesses = { status: "withheld", findings: ["witness_receipt_absent"] };
const LINE = "No signed agreement from the other side in this copy";
const NOT_ARRIVED = "No signed agreement from the other side had arrived when this page was made.";
const CIRCLE_LEFT_OUT = "Other side: not in this copy";
const CIRCLE_NOT_RECEIVED = "Other side: not received";
const CIRCLE_YOURS_LEFT_OUT = "Your signed half: not in this copy";
const YOURS = "Your own signed half is not in this copy. Compare this copy with your own records.";
const HELD = "If this check passes, both sides signed the agreement. It says nothing about the outcome.";

// The copy with their half in it, as `deal report` puts it there; the page reads only that it has records.
const carrying = (source, n = 1) => {
  const b = structuredClone(source);
  b.extensions["x-deal-v1-counterparty-half"] = { bundle: { records: Array.from({ length: n }, (_, i) => ({ capsule_id: String(i + 1).repeat(64) })) } };
  return b;
};

async function draw(source, proof, half) {
  const bundle = structuredClone(source);
  const rests = bundle.extensions["x-deal-report/v0"].agent_input.rests_on;
  rests.counterparty_proof = proof;
  if (proof !== "held") delete rests.counterparty;
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({ bundle_digest: "c".repeat(64), witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: CHECKS,
      verify_command: "capsulectl deal verify --bundle receipt.html", ...(half === null ? {} : { counterparty_half: half }) }),
  });
  const model = await module.buildModel({ bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } });
  const host = renderInto(lib, module, model, "L2");
  const all = (sel) => [host.L0, host.L1, host.L2].flatMap((h) => [...h.querySelectorAll(sel)]);
  return {
    text: [host.L0, host.L1, host.L2].map((h) => h.textContent).join("\n"),
    circle: all('[data-badge="counterparty_half"] .cv-rcpt-circle__label').map((n) => n.textContent),
  };
}

describe.each(Object.entries(VIEWS))("who signed, by what the copy holds: %s", (_, source) => {
  it("after, with their agreement in this copy: the circle and its line are as before", async () => {
    const { text, circle } = await draw(carrying(source), "held", "verified");
    expect(circle).toEqual(["Both sides signed"]);
    expect(text).toContain("Both sides signed the agreement, not its outcome.");
    expect(text).not.toContain(LINE);
  });

  it("after, their agreement in this copy and no check run: not said to be missing", async () => {
    for (const n of [1, 2]) {
      const { text, circle } = await draw(carrying(source, n), "held", null);
      expect(circle).toEqual(["Both sides signed"]);
      expect(text).not.toContain(LINE);
      expect(text).not.toContain(NOT_ARRIVED);
    }
  });

  it("after, held and left out of this copy: the copy says so, and what a passed check would show", async () => {
    const { text, circle } = await draw(source, "held", null);
    // On a copy made for the other side the half left out is the reader's own (actionstate#4572 finding 2).
    const forReader = source === VIEWS["the shop's page"];
    expect(circle).toEqual([forReader ? CIRCLE_YOURS_LEFT_OUT : CIRCLE_LEFT_OUT]);
    expect(text).toContain(forReader ? YOURS : LINE);
    if (forReader) expect(text).not.toContain(LINE);
    // What a passed check would show is said to the holder only: the reader's own half needs the line alone.
    if (forReader) expect(text).not.toContain(HELD);
    else expect(text).toContain(HELD);
    expect(text).not.toContain("Both sides signed");
    expect(text).not.toContain("half matches");
  });

  it("before the other side agrees: nothing says or suggests that both sides signed", async () => {
    const { text, circle } = await draw(source, "not_yet", null);
    expect(circle).toEqual([CIRCLE_NOT_RECEIVED]);
    expect(text).toContain(NOT_ARRIVED);
    expect(text).not.toContain(LINE);
    expect(text).not.toMatch(/both sides signed/i);
    expect(text).not.toContain("half matches");
  });
});
