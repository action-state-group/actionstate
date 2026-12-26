// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// actionstate#3418 part 1b (Sherlock's words, Steven's "yes headline"): "Sealed"
// only where a witness check passed, "Checks passed" with its limit line where
// every check passed and the file carries no witness receipt, "Incomplete" only
// where something the file should hold is not checked.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { CHECKS_PASSED_LIMIT, trustGlyphState } from "../src/trust-glyph.js";
import { OWN_COPY_NO_WITNESS_RECEIPT_LINE } from "../src/evidence-graph-view.js";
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

  it("the Outcomes report's status box names the witness where it is all that is missing (#3446)", async () => {
    const testdata = (file: string): Record<string, unknown> =>
      JSON.parse(
        readFileSync(resolve(process.cwd(), "test", "testdata", file), "utf8"),
      ) as Record<string, unknown>;
    document.body.replaceChildren();
    const page = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(
      testdata("airline-case-set-week.bundle.json"),
      page,
      undefined,
      testdata("airline-case-set-week.options.json"),
    );
    expect(
      page.querySelector(".cv-status-line .cv-trust-word")?.textContent,
    ).toBe("Incomplete: no outside witness has registered these records.");
    expect(page.textContent).not.toContain("Checks passed");
  });

  it("says on a seller's own copy that the file carries no witness receipt, and leaves the passed-on copy as it was (#3457)", async () => {
    const draw = (name: "seller" | "seller-shared") =>
      drawPage(
        {
          name: `shop-unsigned/${name}`,
          bundle: () => read("shop-unsigned", `${name}.bundle.json`),
          report: () => read("shop-unsigned", `${name}.verify.json`),
        },
        // No carrier: the holder's own page. A "page" carrier is one saved for others.
        null,
      );
    const own = await draw("seller");
    expect(own.querySelector(".cv-pill")?.textContent).toBe(
      OWN_COPY_NO_WITNESS_RECEIPT_LINE,
    );
    expect(own.textContent).not.toContain("did not check whether a witness");
    const shared = await draw("seller-shared");
    expect(shared.querySelector(".cv-pill")?.textContent).toBe(
      CHECKS_PASSED_LIMIT,
    );
    expect(shared.textContent).not.toContain("Your own records may hold one");
  });

  it("keeps the old witness line on an x-deal-v0 page", async () => {
    const bundle = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "main-standalone-keep.bundle.json",
        ),
        "utf8",
      ),
    ) as Record<string, unknown>;
    document.body.replaceChildren();
    const page = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, page);
    expect(page.querySelector(".cv-pill")?.textContent).toContain(
      "No outside witness has vouched for this log",
    );
    expect(page.textContent).not.toContain(CHECKS_PASSED_LIMIT);
  });
});
