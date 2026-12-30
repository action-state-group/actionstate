// SPDX-License-Identifier: Apache-2.0
// actionstate#3667: a Mesh payer's receipt says who was paid and whose account the amount is, and, where the holder's
// node confirmed the other side's record, says so instead of "No record". actionstate#3689: a copy made to send says
// its times in UTC.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { caseInputs, loadScript, readBundle, receiptGolden, ROOT } from "./receiptScripts.js";

const read = (file) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "mesh-billed", file), "utf8"));
const NAME = "deal-receipt-final-amount";
const THEIRS = "ab".repeat(32);

function drawInto(lib, module, model, carrier = null) {
  const doc = lib.document;
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth: "L0" };
  const wrap = doc.createElement("div");
  if (carrier) wrap.setAttribute("data-receipt-carrier", carrier);
  wrap.append(host.L0, host.L1, host.L2);
  module.render(model, host, {});
  return { host, wrap };
}

async function draw({ member, carrier = null, edit = () => {} } = {}) {
  const bundle = read(`${NAME}.bundle.json`);
  edit(bundle);
  if (member !== undefined) bundle.extensions["x-mesh-other-side-v1"] = member;
  const context = standInContext(bundle, { verify: read(`${NAME}.verify.json`) });
  const lib = loadScript("unilateral");
  const module = lib.registered[0];
  expect(await module.canRender(context)).toBe(true);
  return drawInto(lib, module, await module.buildModel(context), carrier).host.L0;
}

const cards = (l0) => [...l0.querySelectorAll(".cv-metric")].map((m) => [...m.querySelectorAll("dt, dd")].map((n) => n.textContent));
const card = (l0, label) => cards(l0).find((c) => c[0] === label);
const side = (l0) => [...l0.querySelectorAll('[data-half="missing"] p')].map((p) => p.textContent);
const CONFIRMED = { statement: "confirmed", their_record_id: THEIRS, role: "payer" };

describe("a Mesh payer's receipt (#3667)", () => {
  it("names the node its accounting says charged, beside the amount, as the payer's own account", async () => {
    const bundle = read(`${NAME}.bundle.json`);
    const pointer = bundle.extensions["x-mesh-settlement-v1"].final_accounted;
    const peer = bundle.records.find((r) => r.capsule_id === pointer).model_attestation.compute_attestation["x-mesh-settlement-v1"].target_peer_id;
    expect(peer).toBeTruthy();
    const l0 = await draw();
    expect(card(l0, "Charged by")).toEqual(["Charged by", peer, "Node id, from your node's account of the charge, not checked here"]);
    expect(card(l0, "Amount charged")[2]).toBe("Your node's account of the charge, not checked here");
    expect(card(l0, "Amount billed")).toBeUndefined();
  });

  it("says it is the holder's node in a copy drawn for others", async () => {
    const l0 = await draw({ carrier: "page", member: CONFIRMED });
    expect(card(l0, "Amount charged")[2]).toBe("The account of the charge by the holder's node, not checked here");
    expect(card(l0, "Charged by")[2]).toBe("Node id, from the account of the charge by the holder's node, not checked here");
  });

  it("says a charge above the first invoice, with both figures and no reason", async () => {
    const l0 = await draw();
    expect(l0.querySelector("[data-over]").textContent).toBe("Charged 1,500 sat, more than the first invoice of 1 sat. This receipt does not say why.");
    expect(l0.querySelector("[data-rest]")).toBeNull();
  });

  it("calls the figure on the deal the first invoice, on a smaller charge too", async () => {
    const l0 = await draw();
    expect(card(l0, "First invoice, known when the deal was sealed")).toBeDefined();
    expect(l0.textContent).not.toContain("Amount agreed");
  });

  it("says the other side is confirmed, and names their record", async () => {
    expect(side(await draw({ member: CONFIRMED }))).toEqual([
      "Their side",
      "Confirmed. Your node checked their signed record, and it matches this request and answer. This page did not check that. Their record is not in this file.",
      `Their record's id: ${THEIRS}`,
    ]);
  });

  it.each([
    ["no member", undefined],
    ["another statement", { ...CONFIRMED, statement: "declined" }],
    ["the provider's role", { ...CONFIRMED, role: "provider" }],
    ["no record id", { ...CONFIRMED, their_record_id: "x" }],
  ])("keeps No record with %s", async (_, member) => {
    expect(side(await draw({ member }))).toEqual(["Their side", "No record. Nothing from their side is in this receipt."]);
  });

  it("keeps No record where the id named is a record this file carries", async () => {
    const theirs = read(`${NAME}.bundle.json`).records[0].capsule_id;
    expect(side(await draw({ member: { ...CONFIRMED, their_record_id: theirs } }))).toEqual(["Their side", "No record. Nothing from their side is in this receipt."]);
  });

  it("says it on the provider's receipt too", async () => {
    const bundle = structuredClone(readBundle("mesh-provider-selected"));
    bundle.extensions = { ...bundle.extensions, "x-mesh-other-side-v1": { ...CONFIRMED, role: "provider" } };
    const context = standInContext(bundle, { verify: JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "receipt", "mesh-provider-selected.verify.json"), "utf8")) });
    const lib = loadScript("provider");
    const module = lib.registered[0];
    expect(await module.canRender(context)).toBe(true);
    const { wrap } = drawInto(lib, module, await module.buildModel(context));
    expect(wrap.textContent).toContain(`This page did not check that. Their record is not in this file.Their record's id: ${THEIRS}`);
  });
});

describe("a copy made to send says UTC (#3689)", () => {
  // In a zone that is not UTC, or a time said in the reader's zone reads the same as one kept in UTC (CI runs in UTC).
  const zone = process.env.TZ;
  beforeAll(() => { process.env.TZ = "America/Chicago"; });
  afterAll(() => { if (zone === undefined) delete process.env.TZ; else process.env.TZ = zone; });

  it.each([["keep", "unilateral"], ["bilateral-keep", "bilateral"]])("%s", async (name, kind) => {
    const c = receiptGolden().cases.find((x) => x.name === name && x.audience === "keep");
    for (const carrier of ["page", "report", null]) {
      const lib = loadScript(kind);
      const { context, env } = caseInputs({ ...c, bundle: structuredClone(readBundle(name)) });
      const module = lib.api.createModule(kind, { ...env, localTime: true });
      const { wrap } = drawInto(lib, module, await module.buildModel(context), carrier);
      const times = [...wrap.querySelectorAll("[data-time]")];
      expect(times.length).toBeGreaterThan(0);
      const utc = times.filter((t) => t.textContent.endsWith(" UTC")).length;
      expect([carrier, utc]).toEqual([carrier, carrier === null ? 0 : times.length]);
    }
  });

  it("a shared copy opened with nothing around it", async () => {
    const c = receiptGolden().cases.find((x) => x.name === "counterparty");
    expect(c).toBeDefined();
    const lib = loadScript("unilateral");
    const { context, env } = caseInputs({ ...c, bundle: structuredClone(readBundle(c.name)) }, null);
    const module = lib.api.createModule("unilateral", { ...env, localTime: true });
    const { wrap } = drawInto(lib, module, await module.buildModel(context));
    const times = [...wrap.querySelectorAll("[data-time]")].map((t) => t.textContent);
    expect(times.length).toBeGreaterThan(0);
    expect(times.filter((t) => !t.endsWith(" UTC"))).toEqual([]);
  });

  it("two shared halves opened with nothing around them", async () => {
    const c = receiptGolden().cases.find((x) => x.name === "bilateral-counterparty");
    const lib = loadScript("bilateral");
    const { context, env } = caseInputs({ ...c, bundle: structuredClone(readBundle(c.name)) }, null);
    const module = lib.api.createModule("bilateral", { ...env, localTime: true });
    const { wrap } = drawInto(lib, module, await module.buildModel(context));
    const times = [...wrap.querySelectorAll("[data-time]")].map((t) => t.textContent);
    expect(times.length).toBeGreaterThan(0);
    expect(times.filter((t) => !t.endsWith(" UTC"))).toEqual([]);
  });
});
