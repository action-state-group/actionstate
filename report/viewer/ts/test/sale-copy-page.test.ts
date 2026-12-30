// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A sale's x-deal-v0 section never names a sealed report, so the page does not
// say `capsulectl deal verify` calls an honest sale copy INVALID for that
// (actionstate#4259). The claim counts only when the records support it, and
// the page, which makes one of `deal verify`'s checks of a sale's threads
// (those carried are those listed present), never says a sale passed.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { dealStandaloneReportFailures } from "../src/deal-standalone-report.js";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { checkReceipt, receiptModules } from "../src/receipt.js";
import {
  markRuledSentence,
  RULED_BANNER,
} from "./helpers/ruled-partial-sentence.js";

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

const SALE_SENTENCE =
  "This page does not check a sale's threads in full; capsulectl deal verify --bundle <file> does.";

const saleLine = (el: HTMLElement): Element | null =>
  el.querySelector("[data-banner-detail] [data-sale-threads]");

describe("an honest sale copy (#4259)", () => {
  for (const path of HONEST) {
    it(`is not called INVALID, nor passed: ${path}`, async () => {
      const b = read(path);
      expect(await dealStandaloneReportFailures(b)).toBeNull();
      const el = await page(b);
      expect(el.textContent).not.toContain(SAYS_INVALID);
      expect(el.textContent).not.toContain("names no sealed report");
      expect(el.textContent).not.toContain("Checks passed");
      expect(verifyState(el)).toBe("incomplete");
      expect(saleLine(el)?.textContent).toBe(SALE_SENTENCE);
      expect(saleLine(el)?.querySelector("code.cv-mono")?.textContent).toBe(
        "capsulectl deal verify --bundle <file>",
      );
      // The one node the page rules let name a tool here (actionstate#4280).
      markRuledSentence(RULED_BANNER);
      expect(
        [...el.querySelectorAll("[data-ruled-sentence]")].map(
          (n) => n.textContent,
        ),
      ).toEqual([SALE_SENTENCE]);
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
      expect(saleLine(el)).toBeNull();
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

// `deal verify` refuses each as carried_threads_are_not_the_present_ones.
const THREADS =
  "Didn't verify: the sale threads this file carries are not the ones it lists as present.";

const unmatched: [string, () => Obj][] = [
  [
    "the carried threads emptied",
    () => {
      const b = sale();
      b["extensions"]["x-deal-sale/v0"].threads = {};
      return b;
    },
  ],
  [
    "one thread dropped (sale-thread-dropped.json)",
    () => read(`${DEAL}/deal-verify/sale-thread-dropped.json`),
  ],
  [
    "a carried thread under another id",
    () => {
      const b = sale();
      const threads = b["extensions"]["x-deal-sale/v0"].threads;
      const [id] = Object.keys(threads);
      threads["deal-0000000000000000"] = threads[id!];
      delete threads[id!];
      return b;
    },
  ],
  [
    "the carried threads emptied beside an x-deal-v1 entry",
    () => {
      const b = sale();
      b["extensions"]["x-deal-sale/v0"].threads = {};
      b["extensions"]["x-deal-v1"] = {};
      return b;
    },
  ],
  [
    "the list of threads removed",
    () => {
      const b = sale();
      delete b["extensions"]["x-deal-v0"].sale_threads;
      return b;
    },
  ],
];

describe("a sale copy without the threads it lists (#4259)", () => {
  for (const [why, make] of unmatched) {
    it(`is drawn as failed: ${why}`, async () => {
      const b = make();
      expect(await dealStandaloneReportFailures(b)).toEqual(["threads"]);
      const el = await page(b);
      expect(verifyState(el)).toBe("failed");
      expect(
        el.querySelector(
          '[data-checks="failed"] [data-check="deal-report-threads"]',
        )?.textContent,
      ).toBe(THREADS);
      expect(el.textContent).not.toContain("Checks passed");
      expect(el.textContent).not.toContain(SAYS_INVALID);
      expect(saleLine(el)).toBeNull();
      expect((await checkReceipt(b)).kind).toBe("did_not_verify");
    });
  }
});
