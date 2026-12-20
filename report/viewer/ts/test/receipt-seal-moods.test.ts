// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The receipt's seal mood follows the top line the page draws (capsule-viewer#690, #677): Didn't go as agreed on a ruled
// not-met term, Done on a settled, paid deal whose terms both sides agree met, Waiting while a started deal is open, and
// no seal when the copy failed, has not started or has nothing to read. Every mood is held on the real fixtures.
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  CARRIERS,
  FIXTURES,
  drawPage,
  moduleRegions,
} from "./helpers/receipt-deal-v1-pages.js";

const WAITING = new Set([
  "going",
  "other_said",
  "holder_said",
  "paid_other_said",
  "paid_holder_said",
  "paid_none_said",
  "paid_only",
  "other_not_met",
  "in_dispute",
  "in_disagreement",
  "open",
]);

describe("the receipt's seal mood, from real fixtures (#690)", () => {
  const zone = process.env["TZ"];
  beforeAll(() => {
    process.env["TZ"] = "America/Chicago";
  });
  afterAll(() => {
    if (zone === undefined) delete process.env["TZ"];
    else process.env["TZ"] = zone;
  });
  it("draws the mood its top line supports, and every mood appears", async () => {
    const seen = new Map<string, Set<string>>();
    for (const fixture of FIXTURES) {
      for (const carrier of CARRIERS) {
        const root = await drawPage(fixture, carrier);
        for (const region of moduleRegions(root)) {
          const head = region.querySelector("[data-top-line]");
          if (head === null) continue;
          const line = head.getAttribute("data-top-line")!;
          const seal = region.querySelector(".cv-rcpt-top .cv-rcpt-seal");
          const mood = seal?.getAttribute("data-seal") ?? "none";
          const label = `${fixture.name} / ${carrier ?? "own"}: ${line}`;
          if (line === "ruled_not_met")
            expect(mood, label).toBe("not_as_agreed");
          else if (line === "settled")
            expect(["done", "none"], label).toContain(mood);
          else if (WAITING.has(line) || line.startsWith("all."))
            expect(mood, label).toBe("waiting");
          else expect(mood, label).toBe("none");
          // The seal has a face: more than the body and head shapes.
          if (seal !== null)
            expect(seal.childNodes.length, label).toBeGreaterThan(8);
          // The mood is also said in words beside it.
          if (mood !== "none")
            expect(
              region.querySelector(`[data-mood="${mood}"]`),
              label,
            ).not.toBeNull();
          if (!seen.has(mood)) seen.set(mood, new Set());
          seen.get(mood)!.add(line);
        }
      }
    }
    for (const mood of ["done", "waiting", "not_as_agreed"])
      expect(seen.has(mood), `fixtures draw ${mood}`).toBe(true);
  });
});
