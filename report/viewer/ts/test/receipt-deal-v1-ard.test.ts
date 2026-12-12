// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The npm package's x-deal-v1 receipt on Steven's ARD run deal (2026-11-25):
// the counterparty copy of deal-fe219bb1ab3d4dec with capsulectl's verify
// report, a paid deal whose two terms both read met. Terms in words and
// sides that never break inside a word (#429), the terms' standing on the
// deal line (#430), the records table's times in the reader's zone (#431),
// why no payment record is shown (#432), and the named-witness yes as the
// report's (#424). Then the holder's own keep copy (keep-copy.bundle.json),
// the case Steven ran on Maya's copy, on a page with capsulectl's report.
// Only the holder's own page shows a record's time and named-witness flag
// (Sherlock2, u239).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";
import {
  RECEIPT_CORE,
  RECEIPT_MANIFESTS,
} from "../src/receipt-core.generated.js";

type Obj = Record<string, unknown>;
const data = (name: string): string =>
  readFileSync(
    resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
    "utf8",
  );
const bundle = (): Obj =>
  JSON.parse(data("counterparty-copy.bundle.json")) as Obj;
const report = (): Obj =>
  JSON.parse(data("counterparty-copy.verify.json")) as Obj;

// The format the receipt's localTimes writes, in this run's own zone.
const local = (iso: string): string =>
  new Intl.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }).format(new Date(iso));

async function drawn(): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const result = await renderReceipt(bundle(), host, {
    verifierReport: report(),
    depth: "L2",
  });
  expect(result.kind).toBe("checked");
  return host;
}

// Each term's backing records (its toggle's list): the term, then the record's cells in the order drawn.
function rows(root: HTMLElement): { term: Element; cells: Element[] }[] {
  return Array.from(root.querySelectorAll("details[data-td-term]")).flatMap(
    (term) =>
      Array.from(
        term.querySelectorAll("[data-basis]:not([data-basis-payment])"),
      ).map((li) => ({
        term: term.querySelector("summary .td-t")!,
        cells: Array.from(li.querySelectorAll(":scope > span > *")).filter(
          (c) => !c.getAttribute("data-key")?.startsWith("deal.sep."),
        ),
      })),
  );
}

describe("the x-deal-v1 receipt of the ARD run's deal, from the npm package", () => {
  it("#429: terms in words, sides as words, and the receipt's own stylesheet pinned", async () => {
    const host = await drawn();
    const basis = rows(host);
    expect(
      basis.map((r) => [r.term.textContent, r.cells[1]!.textContent]),
    ).toEqual([
      ["Payment as agreed", "buyer"],
      ["Payment as agreed", "seller"],
      ["Delivery", "buyer"],
      ["Delivery", "seller"],
    ]);
    for (const r of basis)
      for (const node of [r.term, r.cells[1]!])
        expect(
          node.matches(".cv-receipt-word") ||
            node.querySelector(".cv-receipt-word") !== null,
        ).toBe(true);
    expect(
      basis[0]!.term.querySelector("[data-row-id]")?.getAttribute("title"),
    ).toBe("paid_as_agreed");
    const style = document.getElementById("cv-receipt-css");
    expect(style?.textContent).toContain(
      "[data-receipt-module] .cv-receipt-word { overflow-wrap: normal; }",
    );
    const manifest = (
      RECEIPT_MANIFESTS as unknown as Record<
        string,
        { executable: { style_sha256: string[] } }
      >
    )["deal"]!;
    expect(manifest.executable.style_sha256).toHaveLength(3);
  });

  it("u239: the counterparty's copy lists the records with no record time and no named-witness column", async () => {
    const host = await drawn();
    expect(rows(host)).toHaveLength(4);
    expect(host.querySelector('[data-time="2026-11-25T14:31:31Z"]')).toBeNull();
    expect(host.textContent).not.toContain("Time from a named witness");
    expect(host.textContent).not.toContain(local("2026-11-25T14:31:31Z"));
    expect(host.textContent).not.toContain("2026-11-25T14:31:31Z");
  });

  it("#693 step 5: no section says 'No payment record' or why, and no 'Where it stands' row repeats the headline", async () => {
    const host = await drawn();
    expect(host.querySelector("[data-legs], [data-legs-why]")).toBeNull();
    expect(host.textContent).not.toMatch(
      /No payment record is among|Payment records the terms/,
    );
    expect(
      host.querySelector(
        "[data-where-it-stands], [data-deal-state], [data-deal-terms]",
      ),
    ).toBeNull();
    // The terms table keeps each term's status.
    expect(host.querySelector("[data-row-status]")).not.toBeNull();
  });

  it("#431 and #424: the same copy as its holder's own says each time in the reader's zone, and 'your report'", async () => {
    const { L2 } = await edited((content) => {
      content["audience"] = "keep";
    });
    expect(rows(L2).length).toBeGreaterThan(0);
    for (const { cells } of rows(L2)) {
      const time = cells[2]!;
      expect(
        (time.matches("[data-time]")
          ? time
          : time.querySelector("[data-time]")
        )?.getAttribute("data-time"),
      ).toBe("2026-11-25T14:31:31Z");
      expect(time.textContent).toBe(local("2026-11-25T14:31:31Z"));
      expect(cells[3]!.textContent).toBe("yes, as your report states it");
    }
    expect(L2.textContent).not.toContain("2026-11-25T14:31:31Z");
  });
});

// The run's copy with its report edited by *edit*, drawn by the module with
// capsulectl's check given (the edit changes the bundle, so a verify report
// for the original bytes would not be this bundle's).
async function edited(
  edit: (content: Obj) => void,
): Promise<{ L0: HTMLElement; L1: HTMLElement; L2: HTMLElement }> {
  const b = bundle();
  const ext = b["extensions"] as Obj;
  const pair = ext["x-deal-report/v0"] as Obj;
  const content = structuredClone(pair["agent_input"]) as Obj;
  edit(content);
  pair["agent_input"] = content;
  const core = RECEIPT_CORE as {
    createModule(
      kind: string,
      env: object,
    ): {
      buildModel(context: unknown): unknown;
      render(model: unknown, host: object): void;
    };
  };
  const module = core.createModule("deal", {
    localTime: true,
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const model = await module.buildModel({
    bundle: { records: [], extensions: ext },
    records: [],
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  const L0 = document.createElement("div");
  const L1 = document.createElement("div");
  const L2 = document.createElement("div");
  module.render(model, { L0, L1, L2, depth: "L2" });
  return { L0, L1, L2 };
}

// The holder's own keep copy, the case Steven ran on Maya's copy: its one
// term is not due yet and rests on no record, and capsulectl's report is
// given to the page as a page gives it (#405 route 1).
describe("the holder's x-deal-v1 keep copy on a page, with capsulectl's report", () => {
  const keepBundle = (): Obj =>
    JSON.parse(data("keep-copy.bundle.json")) as Obj;
  const keepReport = (witnessed?: Obj): Obj => {
    const r = JSON.parse(data("keep-copy.verify.json")) as Obj;
    const entry = (r["extensions"] as Obj[]).find(
      (e) => e["kind"] === "x-deal-v1",
    )!;
    if (witnessed !== undefined) entry["witnessed"] = witnessed;
    return r;
  };
  const HEADER =
    "This file carries no witness receipt, so this page could not check a time-stamp itself.";
  async function keepPage(verifierReport: Obj): Promise<HTMLElement> {
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(keepBundle(), root, undefined, {
      depth: "L2",
      registry,
      verifierReport,
    });
    return root;
  }

  it("says capsulectl's verified time-stamp once, in its voice, in place of the header line (u219): the core's line (#489)", async () => {
    const root = await keepPage(
      keepReport({
        status: "verified",
        witness: "W",
        at: "2026-11-25T14:41:19Z",
      }),
    );
    expect(root.textContent).not.toContain(HEADER);
    // The page core draws no witness notice above a receipt's headline (#682); the module's check list and the Witnessed
    // circle's tip say it, and the receipt module draws no line of its own.
    expect(root.querySelector('[data-rung="witness"]')).toBeNull();
    expect(root.querySelector("[data-witness-notice]")).toBeNull();
    const line = root.querySelector('[data-tip-for="witnesses"]')?.textContent;
    expect(line).toContain("Witness time-stamp: ");
    expect(line).toContain(" at ");
    // With no verified time-stamp reported there is no notice above the headline either, and the row says so.
    const none = await keepPage(keepReport());
    expect(none.querySelector("[data-witness-notice]")).toBeNull();
    expect(
      none.querySelector('[data-tip-for="witnesses"]')?.textContent,
    ).toContain("not checked here");
    // Said once, in the strip's circle: Checks has no row for it (hand run 0.36.0, F1).
    expect(none.querySelector('[data-trust-row="witnesses"]')).toBeNull();
  });

  it("#693 step 5: a deal whose term rests on no record shows no tally and no why line", async () => {
    const root = await keepPage(keepReport());
    expect(
      root.querySelector(
        "[data-deal-state], [data-deal-terms], [data-legs-why]",
      ),
    ).toBeNull();
    // Its term rests on no record, so there is no named-witness row to word.
    expect(root.textContent).toContain("No record is listed for any term.");
    expect(root.textContent).not.toContain("as your report states it");
  });
});
