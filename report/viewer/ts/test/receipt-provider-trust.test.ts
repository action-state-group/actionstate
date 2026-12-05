// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The provider receipt's trust section on the real page (capsule-viewer#832): the core runtime verifies the bundle,
// runs its strict check, and the provider module draws each check by who ran it. A check is passed only where this
// page ran it; the node's own records are reported by the node; an absence is a fact line, not a row (u689).
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";
import { providerReceiptContext } from "../src/verifier-report.js";

type Obj = Record<string, unknown>;
const receipt = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "receipt", name),
      "utf8",
    ),
  ) as Obj;

describe("the provider receipt's trust section on the real page (#832)", () => {
  // js-tests/receipt_mesh_surface.test.js draws the checked-in provider golden with this strict result (PROVIDER_STRICT).
  it("the runtime's strict check of the fixture is the one the golden is drawn with", async () => {
    const context = await buildVerifiedBundleContext(
      receipt("mesh-provider-selected.bundle.json"),
    );
    const strict = context.strict as unknown as {
      kindOk: boolean;
      claims: { name: string; status: string }[];
      witnesses: unknown;
    };
    expect(strict.kindOk).toBe(true);
    expect(strict.claims.map((c) => [c.name, c.status])).toEqual([
      ["records", "pass"],
      ["signatures", "pass"],
      ["graph_closure", "pass"],
      ["checkpoint", "pass"],
      ["interval_coverage", "withheld"],
      ["per_record_membership", "pass"],
    ]);
    expect(strict.witnesses).toEqual({
      status: "withheld",
      findings: ["witness_receipt_absent"],
      receipts: [],
    });
  });

  it("draws each check by who ran it, with capsulectl's report beside the bundle or without it", async () => {
    for (const verifierReport of [
      receipt("mesh-provider-selected.verify.json"),
      undefined,
    ]) {
      const registry = createPresentationRegistry();
      for (const module of receiptModules()) registry.register(module);
      const root = document.createElement("main");
      document.body.append(root);
      await renderEvidenceGraph(
        receipt("mesh-provider-selected.bundle.json"),
        root,
        undefined,
        {
          depth: "L2",
          audience: "keep",
          registry,
          ...(verifierReport ? { verifierReport } : {}),
        },
      );
      const section = root.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.provider/v0"] [data-surface="trust"]',
      );
      expect(section).not.toBeNull();
      const state = (key: string) =>
        section
          ?.querySelector(`[data-trust-row="${key}"]`)
          ?.getAttribute("data-check-state") ?? null;
      expect(section?.querySelector("h3")?.textContent).toBe("Checks");
      for (const key of [
        "producer_signatures",
        "checkpoint",
        "per_record_membership",
      ])
        expect(state(key), key).toBe("passed");
      // The fixture's closure_depth is 0: the closure check followed no link.
      expect(state("graph_closure")).toBe("not_checked");
      expect(state("interval_coverage")).toBe("not_checked");
      expect(state("payments")).toBe("reported");
      expect(state("exchange")).toBe("reported");
      expect(state("witnesses")).toBeNull();
      expect(state("countersigned")).toBeNull();
      expect(section?.querySelector("[data-trust-summary]")?.textContent).toBe(
        "✓ 3 passed · 2 reported by this node · 2 not checked here",
      );
      expect(section?.querySelector("[data-trust-producer]")?.textContent).toBe(
        "Made by this node, signed with its key 3f11aa82ed86b6c08b34322dbdd2dffaf81f890bd243c9bf33c6e66a07b3557b.",
      );
      expect(
        [...(section?.querySelectorAll("[data-trust-fact]") ?? [])].map(
          (n) => n.textContent,
        ),
      ).toEqual(["No witness time stamp", "No countersignature"]);
      root.remove();
    }
  });

  // The page classifies each countersignature itself (AAC's entries are all "unverified"); the module reads that, so the
  // row and the page's own check list agree (Codex on #832).
  it("a countersignature the page finds invalid is a failed row", async () => {
    const bundle = receipt("mesh-provider-selected.bundle.json");
    bundle["countersignatures"] = [{}];
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      audience: "keep",
      registry,
    });
    const row = root.querySelector(
      '[data-surface="trust"] [data-trust-row="countersigned"]',
    );
    expect(row?.getAttribute("data-check-state")).toBe("failed");
    expect(row?.textContent).toContain(
      "A countersignature in this file did not verify.",
    );
    // The page's own check list says the same of it: one classification on the page (Codex on #832).
    expect(
      root.querySelector(
        'ul[data-checks="failed"] > li[data-check="countersignatures"]',
      ),
    ).not.toBeNull();
    expect(root.querySelector('[data-trust-fact="countersigned"]')).toBeNull();
    root.remove();
  });

  // One classification per page (Codex on #832): the provider context takes the stamps the page classified for its banner
  // and check list, and never classifies again. A kind no classifier would give this fixture shows it used the stamps.
  it("the provider context carries the page's own stamps, not a second classification", async () => {
    const context = await buildVerifiedBundleContext(
      receipt("mesh-provider-selected.bundle.json"),
    );
    const given = await providerReceiptContext(context, [
      { kind: "resolved", name: "Page's own" } as never,
    ]);
    expect(
      (given as unknown as { countersigned: unknown }).countersigned,
    ).toEqual([{ kind: "resolved", name: "Page's own" }]);
    expect(given.bundle).toBe(context.bundle);
  });

  // The standalone export builds the same provider model as the page (providerReceiptContext): its row agrees.
  it("the standalone receipt export reads the page's own countersignature check too", async () => {
    const bundle = receipt("mesh-provider-selected.bundle.json");
    bundle["countersignatures"] = [{}];
    const host = document.createElement("div");
    document.body.append(host);
    expect((await renderReceipt(bundle, host)).kind).toBe("checked");
    const row = host.querySelector(
      '[data-surface="trust"] [data-trust-row="countersigned"]',
    );
    expect(row?.getAttribute("data-check-state")).toBe("failed");
    host.remove();
  });

  // A record whose signature does not verify fails the page's own check before any receipt is drawn, so a "failed" signature
  // row is reached only where the strict claim fails without that (js-tests/receipt_provider_trust.test.js holds the row).
  it("a record signature that does not verify draws no provider receipt and no trust section", async () => {
    const bundle = receipt("mesh-provider-selected.bundle.json");
    const records = bundle["records"] as Obj[];
    const sig = records[0]!["signature"] as string;
    records[0]!["signature"] =
      sig.slice(0, -4) + (sig.endsWith("0000") ? "1111" : "0000");
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      audience: "keep",
      registry,
    });
    expect(
      root.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.provider/v0"]',
      ),
    ).toBeNull();
    expect(root.querySelector('[data-surface="trust"]')).toBeNull();
    root.remove();
  });
});
