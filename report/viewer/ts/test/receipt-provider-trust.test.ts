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
      // A row the page did not check says so while it is closed (actionstate#3000).
      for (const key of ["payments", "exchange"])
        expect(
          section?.querySelector(`[data-trust-row="${key}"] summary`)
            ?.textContent,
          key,
        ).toContain("Reported by this node, not checked here");
      expect(state("witnesses")).toBeNull();
      expect(state("countersigned")).toBeNull();
      expect(section?.querySelector("[data-trust-summary]")?.textContent).toBe(
        "✓ 3 passed · 2 reported by this node · 2 not checked here",
      );
      expect(section?.querySelector("[data-trust-producer]")?.textContent).toBe(
        "Made by this node and signed with its own key, 3f11aa82ed86b6c08b34322dbdd2dffaf81f890bd243c9bf33c6e66a07b3557b. This file does not say who runs the node.",
      );
      expect(
        [...(section?.querySelectorAll("[data-trust-fact]") ?? [])].map(
          (n) => n.textContent,
        ),
      ).toEqual([
        "This file carries no witness time-stamp",
        "No countersignature",
      ]);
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

// The provider receipt's banner (#1027): the page's one count of checks is its Checks section ("✓ 3 passed"), so the banner
// carries none, never in the refused "N of M checks passed" form (PM ruling 2026-11-30, u672 item 1), and its details line
// says its finding in words, never as a verifier token. The full count stays in "How this page was checked", inside it.
describe("the provider receipt's banner carries no second count and no token (#1027)", () => {
  const draw = async (modules = receiptModules()): Promise<HTMLElement> => {
    const registry = createPresentationRegistry();
    for (const module of modules) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(
      receipt("mesh-provider-selected.bundle.json"),
      root,
      undefined,
      {
        audience: "keep",
        registry,
        verifierReport: receipt("mesh-provider-selected.verify.json"),
      },
    );
    return root;
  };
  const TOKEN = /\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b/u;

  it("draws no count in the banner and its details line in words", async () => {
    const root = await draw();
    expect(
      root.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.provider/v0"]',
      ),
    ).not.toBeNull();
    const bar = root.querySelector<HTMLElement>(".cv-shell-bar")!;
    expect(bar.querySelector("[data-verify-summary]")?.textContent).toBe("");
    expect(bar.textContent).not.toMatch(/\d+ of \d+ checks/u);
    const detail = root.querySelector("[data-banner-detail]")?.textContent;
    // AAC 0.18.0 adds its witness sentence to an unwitnessed page's details (#1320).
    expect(detail).toBe(
      "This page did not check whether anything was left out, because the producer chose which records this file holds.",
    );
    expect(detail).not.toMatch(TOKEN);
    // The Checks section is the page's one count.
    expect(root.querySelector("[data-trust-summary]")?.textContent).toBe(
      "✓ 3 passed · 2 reported by this node · 2 not checked here",
    );
    // The page's checks sit in Technical details (#693), as on the deal receipt: no count of the numbered checks
    // there either (u672 item 1, u332 item 2).
    const checked = root.querySelector<HTMLElement>(
      '[data-level="L2"] [data-page="verification"]',
    )!;
    expect(checked.querySelector("[data-checked-line]")).toBeNull();
    // The reader gets words; the verifier's own sentence, its token included, stays on the attribute for checkers.
    const said = checked.querySelector<HTMLElement>("[data-checked-detail]")!;
    expect(said.textContent).toBe(
      "This page did not check interval coverage." +
        " This checkpoint is in the earlier form of draft -01. Its signature, its claims and any consistency proof it carries are valid, but it is not verified under the current checkpoint format." +
        " No witness receipt covers this log's checkpoint, so only its producer vouches for it.",
    );
    expect(said.dataset.checkedDetail).toBe(
      "This page did not check interval coverage (selection_not_checkable)." +
        " This checkpoint is in the earlier form of draft -01. Its signature, its claims and any consistency proof it carries are valid, but it is not verified under the current checkpoint format." +
        " No witness receipt covers this log's checkpoint, so only its producer vouches for it.",
    );
    root.remove();
  });

  it("a provider module that fails and is discarded brings the banner's count and the verifier's details line back", async () => {
    const modules = receiptModules().map((module) =>
      module.manifest.id === "capsuleviewer.receipt.provider/v0"
        ? {
            ...module,
            render: (): never => {
              throw new Error("fails on purpose");
            },
          }
        : module,
    );
    const root = await draw(modules);
    expect(
      root.querySelector('[data-refusal="presentation-failed"]'),
    ).not.toBeNull();
    // The provider fixture declares closure_depth 0: the closure walk follows no link, so it is not counted as passed (#2502).
    expect(root.querySelector("[data-verify-summary]")?.textContent).toMatch(
      /^7 of 9 checks passed, 2 not run/u,
    );
    expect(root.querySelector("[data-banner-detail]")?.textContent).toBe(
      "This page did not check whether anything was left out, because the producer chose which records this file holds.",
    );
    expect(
      root.querySelector("details[data-checked] > summary")?.textContent,
    ).toMatch(/^How this page was checked · 7 of 9 checks passed/u);
    root.remove();
  });
});
