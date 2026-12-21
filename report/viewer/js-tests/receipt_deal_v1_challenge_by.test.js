// The adjudicator's deadline for challenging a ruling (`ruling.challenge_by`, evidencebook x-deal-v1 sections 5 and 10;
// capsule-viewer#1586, Sherlock2's confirmation on evidencebook#2006). The page shows the date the ruling states, judged
// against the report's status time, and never derives one.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

const RULED = JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "deal-v1", "ruled-dispute.bundle.json"), "utf8"));
// The fixture's status time is 2026-11-27T14:51:23Z; its ruling record and that record's payload digest.
const RECORD = "e6abc639939660cdda9781118a8d4d9ef41f4130da2ea4bded0df45b4c066a99";
const RULING_DIGEST = "3f9b6caca78d77a57fda57a059f63c875b0aa78c12a6f71a072f5fc25f6579bf";
const DISPUTE = "8b0dc2e82b5142f3eacccfe4731ba91cd01af49d3197a9cc338049753a35bae0";
const OPEN = "2026-12-04T14:50:36Z";
const PASSED = "2026-11-27T14:51:00Z";

// A payload is read only where it hashes to what the signed record attests, so the edit re-commits it: header, then record.
const canonical = (v) =>
  Array.isArray(v) ? `[${v.map(canonical).join(",")}]`
  : v !== null && typeof v === "object" ? `{${Object.keys(v).sort().map((k) => `${JSON.stringify(k)}:${canonical(v[k])}`).join(",")}}`
  : JSON.stringify(v);
const digest = (v) => createHash("sha256").update(canonical(v)).digest("hex");
function challenge(b, ruling) {
  const pair = b.extensions["x-deal-v1"].book.relied_on[DISPUTE];
  pair.payload.body = { kind: "challenge", ruling: { digest: ruling, digest_alg: "SHA-256", type: "deal-record" }, grounds_commitment: "0".repeat(64) };
  pair.header.payload_commitments[0] = digest(pair.payload);
  for (const record of [pair.record, ...b.records.filter((r) => r.capsule_id === DISPUTE)])
    record.model_attestation.compute_attestation.agent_input_digest = digest(pair.header);
}

// The copy with each ruled row's ruling edited, and its dispute record turned into a challenge of *challenged*.
function bundle({ challengeBy, challenged, rows = (r) => r }) {
  const b = structuredClone(RULED);
  const report = b.extensions["x-deal-report/v0"].agent_input;
  report.rows = rows(report.rows.map((r) => (r.ruling && challengeBy !== undefined ? { ...r, ruling: { ...r.ruling, challenge_by: challengeBy } } : r)));
  if (challenged !== undefined) challenge(b, challenged);
  return b;
}

async function draw(b, trust, edit = () => {}) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({ bundle_digest: "ab".repeat(32), witnesses: "absent", countersignatures: [], report_checked: "pass" }),
  });
  const ctx = { bundle: b, records: b.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  if (!(await module.canRender(ctx))) return { shown: false };
  const model = await module.buildModel(ctx);
  edit(model);
  const el = () => lib.document.createElement("div");
  const host = trust === undefined ? renderInto(lib, module, model, "L2") : { L0: el(), L1: el(), L2: el(), depth: "L2", trust };
  if (trust !== undefined) module.render(model, host, {});
  const q = (sel) => host.L0.querySelector(sel) || host.L2.querySelector(sel);
  const text = (sel) => (q(sel) === null ? null : q(sel).textContent);
  return {
    shown: true, model,
    tileLabel: text('[data-tile="challenge"] .cv-rcpt-card__label'),
    tileTime: q('[data-tile="challenge"] [data-time]')?.getAttribute("data-time") ?? null,
    row: text('[data-surface="challenge"] .cv-rcpt-proof__note'),
    command: text('[data-surface="challenge"] code'),
    callout: text('[data-callout="challenged"] .cv-rcpt-callout__head'),
    problem: q('[data-surface="problem"]'),
  };
}

describe("ruling.challenge_by", () => {
  it("before the deadline: the tile and the row say until when", async () => {
    const p = await draw(bundle({ challengeBy: OPEN }));
    expect(p.tileLabel).toBe("Either side can challenge until");
    expect(p.tileTime).toBe(OPEN);
    expect(p.row).toContain("Until Dec 4, 2026");
    expect(p.command).toContain(RULING_DIGEST);
    // `deal challenge` takes the ruling's digest, never its record id (evidencebook#2550).
    expect(p.command).not.toContain(RECORD);
  });

  it("after the deadline: the tile says could, and no row or other action is offered", async () => {
    const p = await draw(bundle({ challengeBy: PASSED }));
    expect(p.tileLabel).toBe("Either side could challenge until");
    expect(p.tileTime).toBe(PASSED);
    expect(p.row).toBeNull();
    expect(p.problem).toBeNull();
  });

  it("with no member: the interim line, no tile and no date from the dispute window", async () => {
    const p = await draw(bundle({}));
    expect(p.tileLabel).toBeNull();
    expect(p.row).toBe("The adjudicator sets the deadline; this copy doesn't show it.");
  });

  it("declines a report whose challenge_by is not an RFC 3339 UTC time to the second", async () => {
    for (const bad of ["2026-12-04", "2026-12-04T14:50:36.5Z", "2026-12-04T14:50:36+01:00", "not_set", "", null, 7])
      expect((await draw(bundle({ challengeBy: bad }))).shown).toBe(false);
  });

  it("of two open rulings, offers the one whose deadline ends first", async () => {
    const two = (rows) => [
      { ...rows[0], status: "ruled", ruling: { ...rows[1].ruling, record: "f".repeat(64), challenge_by: "2026-12-10T00:00:00Z" } },
      rows[1],
    ];
    const p = await draw(bundle({ challengeBy: OPEN, rows: two }));
    expect(p.tileTime).toBe(OPEN);
    expect(p.command).toContain(RULING_DIGEST);
  });

  describe("a challenge the records carry", () => {
    // The challenge record's own time is 2026-11-27T14:49:49Z.
    it("made after the deadline of the ruling it names is said with both dates", async () => {
      const p = await draw(bundle({ challengeBy: "2026-11-27T14:49:00Z", challenged: RULING_DIGEST }));
      expect(p.callout).toMatch(/^Challenged on Nov 27, 2026.+, after the adjudicator's deadline of Nov 27, 2026.+\.$/);
      expect(p.callout).not.toMatch(/invalid|refused/i);
    });

    it("on a copy the host says is shared, gives no late line", async () => {
      const p = await draw(bundle({ challengeBy: "2026-11-27T14:49:00Z", challenged: RULING_DIGEST }), { copy: "shared" });
      expect(p.callout).not.toBeNull();
      expect(p.callout).not.toContain("after the adjudicator's deadline");
    });

    it("of two, picks the late one on the holder's own page only", async () => {
      // The record's challenge is in time; a second, later one is not.
      const later = (model) => {
        const first = model.sealed_steps.find((s) => s.kind.value === "dispute" && s.dispute?.value?.kind === "challenge");
        model.sealed_steps.push({ ...first, time: { ...first.time, value: "2026-11-27T14:55:00Z" } });
      };
      const b = () => bundle({ challengeBy: "2026-11-27T14:50:00Z", challenged: RULING_DIGEST });
      const own = await draw(b(), undefined, later);
      expect(own.callout).toContain("14:55");
      expect(own.callout).toContain("after the adjudicator's deadline");
      const shared = await draw(b(), { copy: "shared" }, later);
      expect(shared.callout).toContain("14:49");
      expect(shared.callout).not.toContain("14:55");
    });

    it("made at the deadline is not after it", async () => {
      const p = await draw(bundle({ challengeBy: "2026-11-27T14:49:49Z", challenged: RULING_DIGEST }));
      expect(p.callout).not.toContain("after the adjudicator's deadline");
      expect(p.callout).toContain("Challenged on");
    });

    it("that names no ruling of this copy is dated against no deadline", async () => {
      const p = await draw(bundle({ challengeBy: "2026-11-27T14:49:00Z", challenged: "0".repeat(64) }));
      expect(p.callout).not.toContain("after the adjudicator's deadline");
    });
  });
});
