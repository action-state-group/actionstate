// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A check this page did not run is never stated as fact (evidencebook#3754): on each copy (the buyer's, the
 * seller's, the one made for the other side) the badge, the footer and the half row say it was not checked.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import {
  ARD_RUN,
  FIXTURES,
  drawPage,
  type Obj,
} from "./helpers/receipt-deal-v1-pages.js";

type Model = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as unknown as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Model>;
    render(model: unknown, host: object): void;
  };
};

async function ownCopy(role: string): Promise<Element> {
  const bundle = ARD_RUN[2]!.bundle() as Obj;
  const mod = core.createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const m = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  m.role = role;
  m.counterparty_half = undefined;
  m.counterparty_half_page = undefined;
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  const both = document.createElement("div");
  both.append(host.L0, host.L2);
  return both;
}

const text = (e: Element | null): string =>
  (e?.textContent ?? "").replace(/\s+/gu, " ").trim();

function saysNothingUnchecked(root: Element): void {
  const badge = text(root.querySelector('[data-badge-name="signed"]'));
  expect(badge).toMatch(/Agreement signatures.*not checked here/u);
  expect(badge).not.toContain("Both sides signed");
  expect(badge.match(/not checked here/gu)).toHaveLength(1);
  const closing = text(root.querySelector('[data-surface="closing"]'));
  expect(closing).not.toContain("agreement both sides signed");
  const page = text(root);
  const stated = page.match(/half matches/gu)?.length ?? 0;
  const hedged =
    page.match(/Not checked here: whether .{0,60}?half matches/gu)?.length ?? 0;
  expect(hedged).toBe(stated);
}

describe("a check not run is not stated as fact", () => {
  it("the buyer's copy", async () => {
    saysNothingUnchecked(await ownCopy("buyer"));
  });
  it("the seller's copy", async () => {
    saysNothingUnchecked(await ownCopy("seller"));
  });
  it("the copy made for the other side", async () => {
    const root = await drawPage(
      FIXTURES.find((f) => f.name === "counterparty-copy")!,
      "report",
    );
    saysNothingUnchecked(root);
    expect(text(root.querySelector('[data-surface="closing"]'))).toContain(
      "This copy holds an agreement that names both sides. Whether both signed it was not checked here.",
    );
  });
});

describe("a copy made for someone never calls its reader 'the holder' or 'the other side'", () => {
  for (const f of [...FIXTURES, ...ARD_RUN]) {
    // In a report, and as the file sent on its own (no carrier).
    it.each(["report", null] as const)(
      `${f.name} %s`,
      async (carrier) => {
        const root = await drawPage(f, carrier);
        const madeForSomeone = (root.textContent ?? "").includes(
          "Copy made for the",
        );
        // The verification ladder's rung title is the record page's own, shared with every record.
        const said = [...root.querySelectorAll('[data-src="pack"]')]
          .map((e) => e.textContent ?? "")
          .filter((t) => /\bholder|other side/iu.test(t));
        expect(madeForSomeone ? said : []).toEqual([]);
        root.parentElement?.remove();
      },
      20_000,
    );
  }
});

it("the release that reads the newer log format is one fixed version (#3754)", () => {
  const words = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "../go/receipt/wording-en.json"),
      "utf8",
    ),
  ) as Record<string, unknown>;
  expect(JSON.stringify(words)).toMatch(
    /"receipt_page\.verify\.since":"Needs capsulectl from actionstate \d+\.\d+\.\d+ or newer\./u,
  );
});
