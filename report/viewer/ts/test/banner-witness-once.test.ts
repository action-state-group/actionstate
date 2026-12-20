import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { AAC_NO_WITNESS_SENTENCE } from "../src/evidence-graph-view.js";

describe("the banner says no witness once (capsule-viewer#1346)", () => {
  it("holds the stripped sentence to AAC's own words", () => {
    const aac = readFileSync(
      new URL(
        "../node_modules/@action-state-group/agent-action-capsule/dist/verification-page.js",
        import.meta.url,
      ),
      "utf8",
    );
    expect(aac).toContain(AAC_NO_WITNESS_SENTENCE);
  });
});
