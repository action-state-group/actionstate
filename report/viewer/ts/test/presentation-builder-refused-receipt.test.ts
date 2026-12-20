// SPDX-License-Identifier: Apache-2.0
// A receipt module that refuses its file (#1135): the static page is still
// built, says it could not check the file and states no verification result.
// Its banner is `incomplete`: the checks ran and the records show (#1214).
import { readFileSync } from "node:fs";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import { buildPresentation } from "../src/presentation-builder.js";
import { createPresentationRegistry } from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { withoutEd25519 } from "./helpers/without-ed25519.js";
import { usePresentationHarness } from "./helpers/presentation-harness.js";

usePresentationHarness();

describe("a static page of a receipt the module refuses (#1135)", () => {
  async function build() {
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
    return built;
  }

  it("an x-deal-v1 copy with no report", async () => {
    const built = await build();
    expect(built.verification).toBe("incomplete");
    expect(built.html).toContain('data-built-verification="incomplete"');
    expect(built.html).toContain('data-verify="incomplete"');
    // AAC 0.18.0 (#1320): the banner is its one witness line; the notice below says the deal was not checked.
    expect(built.html).toContain("No outside witness has vouched for this log");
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

  it("a refused receipt on an unwitnessed log never says a check of the bundle was not run (#1320)", async () => {
    const built = await build();
    expect(built.html).not.toContain(
      "none of the bundle's checks failed, but some were not run",
    );
  });

  // The static page is the offline file, which has no witness directory: a
  // directory the caller's context holds does not make it `verified` there, so
  // building from such a context agrees with the page and states the witness
  // line AAC gives, not "every check passed" (#1320).
  it("a witnessed log built from a context with a witness directory states what the page shows", async () => {
    const vectors = JSON.parse(
      readFileSync("test/testdata/aac-parent-log-witness/vectors.json", "utf8"),
    ) as {
      witness_directory: unknown;
      cases: { id: string; bundle: unknown }[];
    };
    const bundle = vectors.cases.find(
      (c) => c.id === "pos-witnessed-whole",
    )!.bundle;
    const context = await buildVerifiedBundleContext(bundle, {
      witnessDirectory: vectors.witness_directory,
    });
    const built = await buildPresentation(context, {
      presentation: "auto",
      audience: "*",
      format: "static",
    });
    if (built.format !== "static") throw new Error(built.format);
    expect(built.verification).toBe("incomplete");
    expect(built.html).toContain(
      `incomplete (${VERIFICATION_BANNER_LINES.witnessUnchecked})`,
    );
    expect(built.html).not.toContain("every check ran and passed");
  });

  it("states the result when the bundle's own check is incomplete (#1214)", async () => {
    withoutEd25519();
    const built = await build();
    expect(built.verification).toBe("incomplete");
    expect(built.html).toContain("Verification result when this page");
  });
});
