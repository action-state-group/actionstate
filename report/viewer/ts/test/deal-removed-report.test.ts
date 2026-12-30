// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// An x-deal-v0 copy without the standalone report `capsulectl deal verify
// --bundle` needs is never drawn as passed, and the copies verify accepts are
// not failed for it (actionstate#4165, the rule of actionstate#4117). The
// cases follow Go's `DealReportEntry` branch by branch
// (deal/go/internal/deal/deal_verify_entry.go).

import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { dealStandaloneReportFailures } from "../src/deal-standalone-report.js";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { checkReceipt, receiptModules } from "../src/receipt.js";

type Obj = Record<string, any>;

const testdata = resolve(process.cwd(), "..", "tests", "testdata");
const read = (name: string): Obj =>
  JSON.parse(
    readFileSync(join(testdata, "receipt", `${name}.bundle.json`), "utf8"),
  ) as Obj;
const keep = (): Obj => read("main-standalone-keep");

async function page(bundle: Obj): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  document.body.innerHTML = "";
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(bundle, root, undefined, { depth: "L2", registry });
  return root;
}

const report = "x-deal-report/v0";
const cadence = "x-cadence-witness/v0";
const ABSENT =
  "Didn't verify: this file names a deal report it does not carry.";
const UNNAMED =
  "The receipt's text is not shown: this copy names no sealed report, so its text could not be checked.";

// Each is refused by `deal verify --bundle`.
const refused: [string, (e: Obj) => void, string, string][] = [
  [
    "the report removed",
    (e) => {
      delete e[report];
    },
    "absent",
    ABSENT,
  ],
  [
    "the report and the cadence witness removed",
    (e) => {
      delete e[report];
      delete e[cadence];
    },
    "absent",
    ABSENT,
  ],
  [
    "the report removed and the section emptied",
    (e) => {
      delete e[report];
      e["x-deal-v0"] = {};
    },
    "unnamed",
    UNNAMED,
  ],
  [
    "the report and the cadence witness removed, the section emptied",
    (e) => {
      delete e[report];
      delete e[cadence];
      e["x-deal-v0"] = {};
    },
    "unnamed",
    UNNAMED,
  ],
];

describe("an x-deal-v0 copy with its standalone report removed (#4165)", () => {
  for (const [why, edit, failure, line] of refused) {
    it(`is drawn as failed, saying why: ${why}`, async () => {
      const b = keep();
      edit(b["extensions"]);
      expect(await dealStandaloneReportFailures(b)).toEqual([failure]);
      const root = await page(b);
      expect(
        root.querySelector("[data-verify]")?.getAttribute("data-verify"),
      ).toBe("failed");
      expect(root.dataset["trustState"]).not.toMatch(/^(checked|sealed)$/u);
      expect(root.textContent).not.toContain("Checks passed");
      expect(root.querySelector("[data-receipt-module]")).toBeNull();
      expect(
        root.querySelector(
          `[data-checks="failed"] [data-check="deal-report-${failure}"]`,
        )?.textContent,
      ).toBe(line);
      expect(root.textContent?.includes(ABSENT)).toBe(failure === "absent");
    });

    it(`is not a checked receipt: ${why}`, async () => {
      const b = keep();
      edit(b["extensions"]);
      expect((await checkReceipt(b)).kind).not.toBe("checked");
    });
  }
});

// A copy whose report is sealed in its log, and the report's record.
const inLog = (): [Obj, string] => {
  const b = read("main-buyer-keep");
  return [b, b["extensions"]["x-deal-v0"].sealed_report as string];
};

describe("each branch of DealReportEntry without x-deal-report/v0", () => {
  it("a report sealed in the log and disclosed gets no answer, never a pass", async () => {
    const [b] = inLog();
    expect(await dealStandaloneReportFailures(b)).toBeNull();
  });

  it("a named report whose payload is dropped is absent", async () => {
    const [b, id] = inLog();
    delete b["disclosures"][id].agent_input;
    expect(await dealStandaloneReportFailures(b)).toEqual(["absent"]);
  });

  it("a name that is no report record is absent", async () => {
    const [b] = inLog();
    b["extensions"]["x-deal-v0"].sealed_report = "0".repeat(64);
    expect(await dealStandaloneReportFailures(b)).toEqual(["absent"]);
  });

  it("a second disclosed report beside the named one is said as a second", async () => {
    const [b, id] = inLog();
    const record = b["records"].find((r: Obj) => r.capsule_id === id);
    const other = "1".repeat(64);
    b["records"].push({ ...record, capsule_id: other });
    b["disclosures"][other] = b["disclosures"][id];
    expect(await dealStandaloneReportFailures(b)).toEqual(["second"]);
  });

  it("a disclosed report that does not match its record fails the page by the bundle's own check", async () => {
    const [b, id] = inLog();
    b["disclosures"][id].agent_input = { type: "deal_report" };
    const root = await page(b);
    expect(
      root.querySelector("[data-verify]")?.getAttribute("data-verify"),
    ).toBe("failed");
    expect(root.textContent).not.toContain("Checks passed");
  });

  it("a section naming none beside a sealed report record is unnamed", async () => {
    const [b] = inLog();
    b["extensions"]["x-deal-v0"] = { did_line: "A line nobody sealed." };
    expect(await dealStandaloneReportFailures(b)).toEqual(["unnamed"]);
    delete b["extensions"]["x-deal-v0"];
    expect(await dealStandaloneReportFailures(b)).toEqual(["unnamed"]);
  });

  const stripped = (section: unknown, more: Obj = {}): Obj => {
    const b = keep();
    delete b["extensions"][report];
    Object.assign(b["extensions"], more);
    b["extensions"]["x-deal-v0"] = section;
    return b;
  };

  it("takes a claimed sale section only on a sale's records", async () => {
    const claimed = stripped({}, { "x-deal-sale/v0": {} });
    expect(await dealStandaloneReportFailures(claimed)).toEqual(["unnamed"]);
    const root = await page(claimed);
    expect(
      root.querySelector("[data-verify]")?.getAttribute("data-verify"),
    ).toBe("failed");
    expect(root.textContent).not.toContain("Checks passed");
    for (const name of [
      "deal-verify/sale.json",
      "v0-old-copies/sale.json",
      "deal/v0-sale-store/sale-bundle.json",
    ]) {
      const sale = JSON.parse(
        readFileSync(
          resolve(
            process.cwd(),
            "../../../deal/go/internal/deal/testdata",
            name,
          ),
          "utf8",
        ),
      ) as Obj;
      expect(await dealStandaloneReportFailures(sale), name).toBeNull();
    }
  });

  it("leaves what verify leaves: a history copy, no section", async () => {
    expect(
      await dealStandaloneReportFailures(
        stripped({ audience: "history", deal_id: "d" }),
      ),
    ).toBeNull();
    const none = stripped({});
    delete none["extensions"]["x-deal-v0"];
    expect(await dealStandaloneReportFailures(none)).toBeNull();
    // A section that is not an object is none to Go.
    expect(await dealStandaloneReportFailures(stripped("x"))).toBeNull();
    const stepless = stripped({});
    for (const r of stepless["records"]) delete r.evidence_record_header;
    expect(await dealStandaloneReportFailures(stepless)).toBeNull();
  });

  it("takes no near copy of the history form on a copy with steps", async () => {
    for (const section of [
      { audience: "history", deal_id: null },
      { audience: "history" },
      { audience: "keep", deal_id: "d" },
      { audience: "history", deal_id: "d", more: 1 },
      { sealed_report: 1 },
    ])
      expect(
        await dealStandaloneReportFailures(stripped(section)),
        JSON.stringify(section),
      ).toEqual(["unnamed"]);
  });
});

// Every bundle fixture of this package is one a producer cut, but for those
// named here; none may be failed for a report it does not carry or name.
describe("the fixtures' honest copies", () => {
  // Synthetic: its pointer is 64 zeros and it holds no report record.
  const SYNTHETIC = ["unilateral-deal-bundle.json"];
  const bundles = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
      e.isDirectory()
        ? bundles(join(dir, e.name))
        : e.name.endsWith(".json") && !SYNTHETIC.includes(e.name)
          ? [join(dir, e.name)]
          : [],
    );

  it("none is failed as absent or unnamed", async () => {
    const failed: string[] = [];
    let read = 0;
    for (const file of [
      ...bundles(testdata),
      ...bundles(resolve(process.cwd(), "test", "testdata")),
    ]) {
      let value: unknown;
      try {
        value = JSON.parse(readFileSync(file, "utf8"));
      } catch {
        continue;
      }
      if (!Array.isArray((value as Obj | null)?.["records"])) continue;
      read++;
      const found = (await dealStandaloneReportFailures(value)) ?? [];
      if (found.includes("absent") || found.includes("unnamed"))
        failed.push(`${file}: ${found.join()}`);
    }
    expect(failed).toEqual([]);
    expect(read).toBeGreaterThan(200);
  }, 60000);
});
