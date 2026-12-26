// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3418 part 1b (Sherlock's words, Steven's "yes headline"): "Sealed"
// only where a witness check passed, "Checks passed" with its limit line where
// every check passed and the file carries no witness receipt, "Incomplete" only
// where something the file should hold is not checked.

import { describe, expect, it } from "vitest";
import { CHECKS_PASSED_LIMIT, trustGlyphState } from "../src/trust-glyph.js";
import { drawPage, read } from "./helpers/receipt-deal-v1-pages.js";

const passed = { bannerState: "incomplete", verdict: "valid" } as const;

describe("the headline state", () => {
  it("is Sealed where a witness check passed, on the holder's own copy too", () => {
    expect(trustGlyphState({ ...passed, witness: "verified" })).toBe("sealed");
    expect(
      trustGlyphState({
        ...passed,
        witness: "absent",
        bookWitnessVerified: true,
      }),
    ).toBe("sealed");
  });

  it("is Checks passed, never sealed, with no witness receipt", () => {
    expect(trustGlyphState({ ...passed, witness: "absent" })).toBe("checked");
    expect(
      trustGlyphState({ bannerState: "verified", witness: "absent" }),
    ).toBe("checked");
  });

  it("stays Incomplete where something is not checked", () => {
    for (const facts of [
      { ...passed, witness: "not-checked" as const },
      { ...passed, witness: "absent" as const, open: true },
      { bannerState: "incomplete", witness: "absent" as const },
      {
        bannerState: "incomplete",
        verdict: "invalid",
        witness: "absent" as const,
      },
    ])
      expect(trustGlyphState(facts)).toBe("incomplete");
  });

  it("is Conflicting on a failed check, whatever the witness", () => {
    expect(
      trustGlyphState({ bannerState: "failed", witness: "verified" }),
    ).toBe("conflicting");
  });

  it("draws the word and the limit line on a receipt with no witness receipt", async () => {
    const el = await drawPage(
      {
        name: "cash/cash-one",
        bundle: () => read("cash", "cash-one.bundle.json"),
        report: () => read("cash", "cash-one.verify.json"),
      },
      "page",
    );
    expect(el.querySelector("[data-trust-word]")?.textContent).toBe(
      "Checks passed",
    );
    expect(el.querySelector(".cv-pill")?.textContent).toBe(CHECKS_PASSED_LIMIT);
    expect(el.querySelector('[data-trust-glyph="sealed"]')).toBeNull();
  });
});
