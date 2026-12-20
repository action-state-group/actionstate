// SPDX-License-Identifier: Apache-2.0
// The card's counts line as text for a host (capsule-viewer#845): one choice of words by the reader, the card page's own.
import { describe, expect, it } from "vitest";
import { historyCountsLine } from "../src/history-view.js";

const c = (of: number, didNotHold: number, undecided: number) => ({
  of,
  didNotHold,
  undecided,
});

describe("historyCountsLine", () => {
  it("the holder's own card says met and not met", () => {
    expect(historyCountsLine(c(3, 0, 2), "owner")).toBe(
      "3 deals, 0 not met, 2 not final yet",
    );
    expect(historyCountsLine(c(3, 1, 0), "owner")).toBe("3 deals, 1 not met");
    expect(historyCountsLine(c(3, 0, 0), "owner")).toBe(
      "3 deals, every one was met.",
    );
    expect(historyCountsLine(c(1, 0, 0), "owner")).toBe(
      "1 deal, and it was met.",
    );
  });
  it("a card someone was sent says it in Steven's words", () => {
    expect(historyCountsLine(c(3, 0, 2), "recipient")).toBe(
      "3 deals, 0 didn't go as agreed, 2 not final yet",
    );
    expect(historyCountsLine(c(3, 0, 0), "recipient")).toBe(
      "3 deals, every one went as agreed.",
    );
    expect(historyCountsLine(c(1, 0, 0), "recipient")).toBe(
      "1 deal, and it went as agreed.",
    );
  });
  it("no deals, and a window", () => {
    expect(historyCountsLine(c(0, 0, 0), "owner")).toBe("No deals yet.");
    expect(historyCountsLine(c(0, 0, 0), "owner", true)).toBe(
      "No deals in the window.",
    );
    expect(historyCountsLine(c(12, 0, 0), "owner", true)).toBe(
      "12 deals in the window, every one was met.",
    );
    expect(historyCountsLine(c(1234, 0, 0), "owner")).toContain("1,234 deals");
  });
});
