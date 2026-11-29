// SPDX-License-Identifier: BSD-3-Clause
import { describe, expect, it } from "vitest";
import { pollUntil, WAIT_CEILING_MS } from "./helpers/hang-ceiling.js";

describe("the hang ceiling's polling wait", () => {
  it("returns once the predicate holds, polling it until then", async () => {
    let calls = 0;
    await pollUntil(() => ++calls >= 3, "never", 1);
    expect(calls).toBe(3);
  });

  it("throws its own message at the ceiling, never returning early", async () => {
    await expect(
      pollUntil(() => false, "it never drew", 1, 30),
    ).rejects.toThrow("it never drew");
  });

  it("is below the suite's hang ceiling, so a wait ends itself first", () => {
    expect(WAIT_CEILING_MS).toBeLessThan(20 * 60_000);
  });
});
