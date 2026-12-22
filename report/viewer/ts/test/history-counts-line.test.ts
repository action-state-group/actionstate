// SPDX-License-Identifier: Apache-2.0
// The card's counts line as text for a host (capsule-viewer#845): one choice of words by the reader, the card page's own.
import { describe, expect, it } from "vitest";
import { headlineParts, historyCountsLine } from "../src/history-view.js";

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
  it("no deal final yet: said once, either reader; with a final deal the line stays (Sherlock 60e18188)", () => {
    for (const reader of ["owner", "recipient"] as const) {
      expect(historyCountsLine(c(2, 0, 2), reader)).toBe(
        "2 deals, none final yet",
      );
      expect(historyCountsLine(c(1, 0, 1), reader)).toBe(
        "1 deal, not final yet",
      );
      expect(historyCountsLine(c(12, 0, 12), reader, true)).toBe(
        "12 deals in the window, none final yet",
      );
    }
    expect(historyCountsLine(c(3, 0, 2), "owner")).toBe(
      "3 deals, 0 not met, 2 not final yet",
    );
    // A deal that did not hold is final: the line keeps it (Codex P2).
    expect(historyCountsLine(c(2, 1, 2), "owner")).toBe(
      "2 deals, 1 not met, 2 not final yet",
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

  it("the card page's headline says the same where no deal is final yet, (Sherlock 52c08255)", () => {
    const say = (parts: ReturnType<typeof headlineParts>) =>
      parts.map((p) => p.key + (p.n === undefined ? "" : `:${p.n}`));
    for (const reader of ["owner", "recipient"] as const) {
      expect(
        say(
          headlineParts(
            { of: 2, held: 0, didNotHold: 0, undecided: 2 },
            reader,
            false,
          ),
        ),
      ).toEqual(["card.headline.nofinal.other:2", "card.headline.limited"]);
      expect(
        say(
          headlineParts(
            { of: 1, held: 0, didNotHold: 0, undecided: 1 },
            reader,
            false,
          ),
        ),
      ).toEqual(["card.headline.nofinal.one:1", "card.headline.limited"]);
      expect(
        say(
          headlineParts(
            { of: 12, held: 0, didNotHold: 0, undecided: 12 },
            reader,
            true,
          ),
        ),
      ).toEqual(["card.headline.nofinal.v5.other:12", "card.counts.end"]);
      // A deal that did not hold is final: the headline stays (Codex round 2).
      expect(
        say(
          headlineParts(
            { of: 2, held: 0, didNotHold: 1, undecided: 2 },
            reader,
            false,
          ),
        )[0],
      ).toBe("card.headline.other:2");
      // A final deal among them: the headline stays.
      expect(
        say(
          headlineParts(
            { of: 3, held: 1, didNotHold: 0, undecided: 2 },
            reader,
            false,
          ),
        )[0],
      ).toBe("card.headline.other:3");
    }
  });
});
