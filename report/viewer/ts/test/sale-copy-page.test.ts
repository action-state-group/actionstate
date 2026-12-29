// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A sale's x-deal-v0 section never names a sealed report, so the page does not
// say `capsulectl deal verify` calls an honest sale copy INVALID for that
// (actionstate#4259). The claim counts only when the records support it, and
// the page, which does not check a sale's threads, never says a sale passed.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { dealStandaloneReportFailures } from "../src/deal-standalone-report.js";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { checkReceipt, receiptModules } from "../src/receipt.js";

type Obj = Record<string, any>;

const root = resolve(process.cwd(), "..", "..", "..");
const read = (path: string): Obj =>
  JSON.parse(readFileSync(resolve(root, path), "utf8")) as Obj;
const DEAL = "deal/go/internal/deal/testdata";
const sale = (): Obj => read(`${DEAL}/deal-verify/sale.json`);
const deal = (): Obj =>
  read("report/viewer/tests/testdata/receipt/main-standalone-keep.bundle.json");

// Each is a sale copy `deal verify` accepts.
const HONEST = [
  `${DEAL}/deal-verify/sale.json`,
  `${DEAL}/v0-old-copies/sale.json`,
  `${DEAL}/deal/v0-sale-store/sale-bundle.json`,
  ...[
    "promise-11-vectors",
    "rc20-pickup-area-vectors",
    "represent-check-vectors",
    "sale-replay-vectors",
    "sale-standalone-report-vectors",
  ].map((d) => `engine/go/guard/testdata/${d}/sale.bundle.json`),
];

const SAYS_INVALID = "reports this copy as INVALID (sealed_report_not_named)";

async function page(bundle: Obj): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  document.body.innerHTML = "";
  const el = document.createElement("main");
  document.body.append(el);
  await renderEvidenceGraph(bundle, el, undefined, { depth: "L2", registry });
  return el;
}

const verifyState = (el: HTMLElement): string | null | undefined =>
  el.querySelector("[data-verify]")?.getAttribute("data-verify");

describe("an honest sale copy (#4259)", () => {
  for (const path of HONEST) {
    it(`is not called INVALID, nor passed: ${path}`, async () => {
      const b = read(path);
      expect(await dealStandaloneReportFailures(b)).toBeNull();
      const el = await page(b);
      expect(el.textContent).not.toContain(SAYS_INVALID);
      expect(el.textContent).not.toContain("names no sealed report");
      expect(el.textContent).not.toContain("Checks passed");
      expect(verifyState(el)).not.toBe("failed");
      expect((await checkReceipt(b)).kind).not.toBe("checked");
    });
  }
});

// Each still draws what `deal verify` says of a copy whose report is gone.
const downgraded: [string, () => Obj][] = [
  [
    "a deal copy without its report",
    () => {
      const b = deal();
      delete b["extensions"]["x-deal-report/v0"];
      b["extensions"]["x-deal-v0"] = {};
      return b;
    },
  ],
  [
    "a deal copy claiming a sale section",
    () => {
      const b = deal();
      delete b["extensions"]["x-deal-report/v0"];
      b["extensions"]["x-deal-v0"] = {};
      b["extensions"]["x-deal-sale/v0"] = { threads: {} };
      return b;
    },
  ],
  [
    "a sale whose task authority is withheld",
    () => {
      const b = sale();
      for (const d of Object.values<Obj>(b["disclosures"]))
        if (d["agent_input"]?.type === "task-authority/v0")
          delete d["agent_input"];
      return b;
    },
  ],
];

describe("a copy that only looks like a sale's (#4259)", () => {
  for (const [why, make] of downgraded) {
    it(`is still failed: ${why}`, async () => {
      const b = make();
      expect(await dealStandaloneReportFailures(b)).toEqual(["unnamed"]);
      const el = await page(b);
      expect(verifyState(el)).toBe("failed");
      expect(el.textContent).toContain("names no sealed report");
      expect(el.textContent).not.toContain("Checks passed");
    });
  }

  it("is still failed: a sale with a report record in its log", async () => {
    const b = sale();
    b["records"].push({
      ...b["records"][0],
      capsule_id: "1".repeat(64),
      action_id: "capsulectl-deal-report",
    });
    expect(await dealStandaloneReportFailures(b)).toEqual(["unnamed"]);
    const el = await page(b);
    expect(verifyState(el)).toBe("failed");
    expect(el.textContent).not.toContain("Checks passed");
  });
});
