// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A mesh payment's card says the amount the deal was agreed at and when it closed (actionstate#2909): the signed
 * invoiced term as the records carry it, and the close record's time folded into "Where it stands".
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderReceipt } from "../src/receipt.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(kind: string, env: object): Obj;
};

/** The mesh payer fixture, its model given an agreed price and a close time. */
async function cards(inject = true): Promise<Map<string, string>> {
  const real = core.createModule.bind(core);
  vi.spyOn(core, "createModule").mockImplementation((kind, env) => {
    const mod = real(kind, env);
    const build = mod["buildModel"].bind(mod);
    mod["buildModel"] = async (context: unknown) => {
      const m = await build(context);
      if (!inject) return m;
      m.mesh_payment = true;
      m.headline.amount = "not_present";
      m.headline.state = "closed";
      m.closed_at = "2026-12-17T18:34:55Z";
      const agreed = m.steps.find((s: Obj) => s.section === "authorized");
      agreed.disclosure = "disclosed";
      agreed.facts.push({ name: "price", value: "1,000 msat", kind: "amount" });
      return m;
    };
    return mod;
  });
  const bundle = JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "..",
        "tests",
        "testdata",
        "receipt",
        "mesh-payer-selected.bundle.json",
      ),
      "utf8",
    ),
  );
  const host = document.createElement("div");
  document.body.replaceChildren(host);
  await renderReceipt(bundle, host, { depth: "L2" });
  const out = new Map<string, string>();
  for (const dt of host.querySelectorAll("dt")) {
    const name = dt.textContent!.trim();
    if (!out.has(name))
      out.set(
        name,
        (dt.nextElementSibling?.textContent ?? "").replace(/\s+/gu, " ").trim(),
      );
  }
  return out;
}

afterEach(() => vi.restoreAllMocks());

describe("the payment card's amount and date (#2909)", () => {
  it("reads the close time from the close record itself", async () => {
    const card = await cards(false);
    const said = new Intl.DateTimeFormat("en-US", {
      month: "short",
      day: "numeric",
      year: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short",
    }).format(new Date("2026-09-21T14:14:00Z"));
    expect(card.get("Where it stands")?.replace(/\s+/gu, " ")).toBe(
      `Closed ${said.replace(/\s+/gu, " ")}`,
    );
  });

  it("says the agreed amount, and closed with the close record's time, with no date row", async () => {
    const card = await cards();
    expect(card.get("Amount invoiced when the deal was agreed")).toBe(
      "1,000 msat",
    );
    expect(card.get("Where it stands")).toMatch(/^Closed .*2026/u);
    expect(card.has("Closed")).toBe(false);
  });
});
