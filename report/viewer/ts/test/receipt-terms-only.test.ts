// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A deal whose buyer agreed and whose shop keeps no records, with nothing after (actionstate#2903, Sherlock): the page
 * says the terms are recorded and never "Not started". Any other not-started deal reads as before.
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { read, type Obj } from "./helpers/receipt-deal-v1-pages.js";

const core = RECEIPT_CORE as {
  createModule(kind: string, env: object): Obj;
};

/** The shop-unsigned fixture, read by a model that says nothing has started yet. */
async function draw(
  unsigned: boolean,
  extra: object = {},
  role: string | null = "buyer",
): Promise<string> {
  vi.restoreAllMocks();
  const real = core.createModule.bind(core);
  vi.spyOn(core, "createModule").mockImplementation((kind, env) => {
    const mod = real(kind, env) as any; // eslint-disable-line @typescript-eslint/no-explicit-any
    const build = mod.buildModel.bind(mod);
    mod.buildModel = async (context: unknown) => {
      const m = await build(context);
      const a = m.agreement.value ?? m.agreement;
      a.state = "not_started";
      m.rows_state = "not_started";
      m.settled = false;
      m.shop_unsigned = unsigned;
      m.role = role;
      return m;
    };
    return mod;
  });
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  const el = document.createElement("main");
  document.body.replaceChildren(el);
  await renderEvidenceGraph(
    read("shop-unsigned", "shop.bundle.json"),
    el,
    undefined,
    {
      registry,
      verifierReport: read("shop-unsigned", "shop.verify.json"),
      depth: "L2",
      ...extra,
    },
  );
  return (el.textContent ?? "").replace(/\s+/gu, " ");
}

afterEach(() => vi.restoreAllMocks());

describe("a shop with no records and only the buyer's agreement (#2903)", () => {
  it("says the terms are recorded, in the buyer's own words, and never 'Not started'", async () => {
    const page = await draw(true);
    expect(page).toContain("Terms recorded, no payment result yet");
    expect(page).toContain("You agreed to this order's terms.");
    expect(page).not.toMatch(/not started/iu);
  });

  it("says the buyer agreed on a copy someone else reads", async () => {
    const page = await draw(true, { trust: { copy: "shared" } });
    expect(page).toContain("The buyer agreed to this order's terms.");
    expect(page).not.toContain("You agreed to this order's terms.");
    expect(page).not.toMatch(/not started/iu);
  });

  it("claims no buyer's agreement where the record names no buyer", async () => {
    for (const role of ["seller", null]) {
      const page = await draw(true, {}, role);
      expect(page).not.toContain("agreed to this order's terms");
      expect(page).not.toContain("Terms recorded, no payment result yet");
    }
  });

  it("keeps today's words where the other side can still agree", async () => {
    const page = await draw(false);
    expect(page).toContain("Nothing is agreed yet");
    expect(page).not.toContain("Terms recorded, no payment result yet");
  });
});
