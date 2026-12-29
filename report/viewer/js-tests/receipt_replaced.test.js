import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { loadScript, renderInto, ROOT } from "./receiptScripts.js";

// actionstate#3809: a later offer that replaces the deal's agreement. The report and its book carry `replacement` on the two
// sides' own copies only; the page draws none of the newer terms and says which of the two things it does not know.
const DATA = join(ROOT, "tests", "testdata", "deal-v1");
const read = (file) => JSON.parse(readFileSync(join(DATA, file), "utf8"));
const { cases } = read("replaced-cases.json");
const keep = read("keep-copy.bundle.json");
const NEWER = "This page does not show the newer terms.";
const UNKNOWN = "This copy does not show whether this agreement was later replaced.";

/** A copy built from a case: its sealed report (hex JSON of the Capsule pair) and its x-deal-v1 extension. */
function copyOf({ report, extension }) {
  const pair = JSON.parse(Buffer.from(report, "hex").toString("utf8"));
  const bundle = structuredClone(keep);
  bundle.extensions["x-deal-report/v0"] = pair;
  bundle.extensions["x-deal-v1"] = structuredClone(extension);
  return bundle;
}

async function draw(bundle) {
  const lib = loadScript("deal");
  const module = lib.api.createModule("deal", {
    audience: null,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: {} }),
  });
  const context = { bundle, records: bundle.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
  const model = await module.buildModel(context);
  expect(await module.canRender(context)).toBe(true);
  const host = renderInto(lib, module, model, "L0");
  return [...host.L0.querySelectorAll('[data-surface="replacement"]')].map((p) => p.textContent);
}

describe("a replaced agreement", () => {
  it.each(Object.keys(cases))("says the newer terms are not shown: %s", async (name) => {
    expect(await draw(copyOf(cases[name]))).toEqual([NEWER]);
  });

  it("says nothing on a side's own copy that carries no replacement", async () => {
    expect(await draw(structuredClone(keep))).toEqual([]);
    expect(await draw(read("counterparty-copy.bundle.json"))).toEqual([]);
  });

  it("says a copy that is neither side's own does not show it", async () => {
    expect(await draw(read("view-model/adjudicator-copy.bundle.json"))).toEqual([UNKNOWN]);
  });

  it("refuses a report and book that do not carry it together", async () => {
    const memberOnly = copyOf(cases["not agreed"]);
    delete memberOnly.extensions["x-deal-v1"].book.replacement;
    await expect(draw(memberOnly)).rejects.toThrow(/together or not at all/u);
    const bookOnly = copyOf(cases["not agreed"]);
    delete bookOnly.extensions["x-deal-report/v0"].agent_input.replacement;
    await expect(draw(bookOnly)).rejects.toThrow(/together or not at all/u);
  });

  it("refuses a state its book's agreements do not match", async () => {
    const agreed = copyOf(cases["not agreed"]);
    const both = copyOf(cases["replaced, the holder's offer"]).extensions["x-deal-v1"].book.replacement.agreements;
    agreed.extensions["x-deal-v1"].book.replacement.agreements = both;
    await expect(draw(agreed)).rejects.toThrow(/both new agreements/u);
    const without = copyOf(cases["replaced, the holder's offer"]);
    delete without.extensions["x-deal-v1"].book.replacement.agreements;
    await expect(draw(without)).rejects.toThrow(/both new agreements/u);
  });

  it("refuses it on a copy that is neither side's own", async () => {
    const copy = copyOf(cases["not agreed"]);
    copy.extensions["x-deal-report/v0"].agent_input.audience = "audit";
    await expect(draw(copy)).rejects.toThrow(/only the two sides' own copies/u);
  });

  it("draws none of the newer offer's terms", async () => {
    const copy = copyOf(cases["replaced, the holder's offer"]);
    const offer = copy.extensions["x-deal-v1"].book.replacement.offer;
    const MARK = "newer-terms-mark-3809";
    const marked = (v) => (typeof v === "string" ? MARK : Array.isArray(v) ? v.map(marked) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, marked(x)])) : v);
    offer.agent_input = marked(offer.agent_input);
    expect(JSON.stringify(offer)).toContain(MARK);
    const lib = loadScript("deal");
    const module = lib.api.createModule("deal", {
      audience: null,
      verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
      assurance: () => ({ witnesses: "withheld", countersignatures: [], report_checked: "pass", checks: {} }),
    });
    const context = { bundle: copy, records: copy.records, resolvedDisclosures: new Map(), root: null, completeness: { memberships: {} } };
    const host = renderInto(lib, module, await module.buildModel(context), "L2");
    // The proof file the page offers for download is the copy itself; what a reader sees is the text.
    for (const level of [host.L0, host.L1, host.L2]) expect(level.textContent).not.toContain(MARK);
  });
});
