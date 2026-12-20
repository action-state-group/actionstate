// The v1 deal receipt refuses what VerifyReportBundle's vectors refuse where they read the x-deal-v1
// extension's shape (evidencebook#588, #597; capsule-viewer#330), against the cases in
// testdata/deal-v1/report-bundle/vectors.json. The payment-legs table these cases once also drew is gone
// (#693 step 5); the shape checks stay.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto } from "./receiptScripts.js";

const vectors = JSON.parse(readFileSync(new URL("../tests/testdata/deal-v1/report-bundle-vectors.json", import.meta.url), "utf8"));

const context = (report, extension) => ({
  bundle: {
    records: [],
    extensions: {
      "x-deal-v1": extension,
      "x-deal-report/v0": { record: { capsule_id: extension.sealed_report, action_id: "capsulectl-deal-report" }, agent_input: report },
    },
  },
  records: [], resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} },
});
const env = (audience) => ({
  audience,
  verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
  assurance: () => ({ bundle_digest: "ab".repeat(32), witnesses: "absent", countersignatures: [], report_checked: "pass" }),
});
async function draw(report, extension, namedReport) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", env(report.audience));
  const ctx = context(report, extension);
  if (namedReport !== undefined) ctx.bundle.extensions["x-deal-report/v0"].record.capsule_id = namedReport;
  if (!(await module.canRender(ctx))) return { shown: false };
  const model = await module.buildModel(ctx);
  const host = renderInto(lib, module, model, "L1");
  return { shown: true, host, model };
}
const legsOf = (extension) => Object.entries(extension.book.relied_on).filter(([, pair]) => pair.record.settlement !== undefined);

describe("the deal/v1 receipt declines a report whose extension shape the producer refuses", () => {
  // The refusals of VerifyReportBundle's vectors that read the extension's shape, which this page reads too. The ones
  // that need a signer or a log (signed by no party, a record of another deal, past a log's size, a referee) are
  // capsulectl's check, not this page's.
  const SHAPE_REFUSALS = ["wrong sealed_report", "a relied-on record missing", "a record no row relies on", "a key that is not its pair's id", "an unknown member", "a null relied_on", "no book", "a keep copy withheld"];
  for (const name of SHAPE_REFUSALS) {
    it(`declines what the producer refuses: ${name}`, async () => {
      const c = vectors.cases.find((x) => x.name === name);
      expect(c.want.error).toBeDefined();
      // A wrong sealed_report names a report this bundle does not carry: the page finds the report by the named id.
      const { shown } = await draw(c.report, c.extension, name === "wrong sealed_report" ? "other-report" : undefined);
      expect(shown).toBe(false);
    });
  }

  it("declines an adjudicator's copy whose pair is not keyed by its id, though no row names it", async () => {
    const c = vectors.cases.find((x) => x.name === "adjudicator-copy");
    const ext = structuredClone(c.extension);
    const [k, pair] = Object.entries(ext.book.relied_on)[0];
    pair.record.capsule_id = "0".repeat(64);
    expect(k).not.toBe(pair.record.capsule_id);
    expect((await draw(c.report, ext)).shown).toBe(false);
  });

  it("declines listed rows that name no record beside a book that holds some, but not a withheld or not-started copy", async () => {
    const keep = vectors.cases.find((x) => x.name === "keep-copy");
    const empty = { ...keep.report, rows: [] };
    expect((await draw(empty, keep.extension)).shown).toBe(false);
    const adj = vectors.cases.find((x) => x.name === "adjudicator-copy");
    expect((await draw(adj.report, adj.extension)).shown).toBe(true);
    const ns = vectors.cases.find((x) => x.name === "not-started-keep-copy");
    expect((await draw(ns.report, ns.extension)).shown).toBe(true);
  });
});
