// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// #705: the Payment tile's second unit follows a separator that is a dot and a no-break space, so a narrow tile can
// break before the dot but never after it. The 393 px golden (both-sides-checked-393.png) shows it drawn.
import { describe, expect, it } from "vitest";
import {
  FIXTURES,
  drawPage,
  moduleRegions,
} from "./helpers/receipt-deal-v1-pages.js";

describe("the amount tile's two units (#705)", () => {
  it("joins the units with a dot and a no-break space, never a breaking space after the dot", async () => {
    let pairs = 0;
    for (const fixture of FIXTURES) {
      const root = await drawPage(fixture, null);
      for (const region of moduleRegions(root)) {
        for (const unit of region.querySelectorAll(".cv-rcpt-unit")) {
          pairs += 1;
          const sep = unit.previousSibling;
          expect(sep?.textContent, fixture.name).toBe(" · ");
        }
      }
    }
    expect(pairs).toBeGreaterThan(0);
  });
});
