// SPDX-License-Identifier: Apache-2.0
// A receipt module that refuses its file (#1135): the static page is still
// built, says it could not check the file and states no verification result.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import { buildPresentation } from "../src/presentation-builder.js";
import { createPresentationRegistry } from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { usePresentationHarness } from "./helpers/presentation-harness.js";

usePresentationHarness();

describe("a static page of a receipt the module refuses (#1135)", () => {
  it("an x-deal-v1 copy with no report", async () => {
    const bundle: unknown = JSON.parse(
      readFileSync("../tests/testdata/deal-v1/keep-copy.bundle.json", "utf8"),
    );
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const built = await buildPresentation(bundle, {
      presentation: "auto",
      audience: "*",
      format: "static",
      registry,
    });
    if (built.format !== "static") throw new Error(built.format);
    expect(built.verification).toBe("unable");
    expect(built.html).toContain('data-built-verification="unable"');
    expect(built.html).toContain("check it with a full verifier");
    expect(built.html).not.toContain("Verification result when this page");
    expect(built.html).not.toContain(VERIFICATION_BANNER_LINES.verified);
    // The whole notice, its command as code (#1211).
    const root = document.createElement("div");
    root.innerHTML = built.html;
    const notice = root.querySelector(
      '[data-cannot-check-reason="report_rule"]',
    );
    expect(notice?.textContent).toBe(
      "This page can't check this receipt as a deal, so it gives no deal report and no verdict on the deal. The checks shown here don't verify the deal. To check the deal, run capsulectl deal verify --bundle <file> on the receipt file. It needs the capsulectl-deal plugin.",
    );
    expect(notice?.querySelector("code")?.textContent).toBe(
      "capsulectl deal verify --bundle <file>",
    );
  });
});
