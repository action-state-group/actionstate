// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The source check recomputes a Day by day "No cases" day (#931): a day
// strictly between two of the report's days that neither the days nor a
// not-yet-in-force conversation holds. A tampered day fails.

import { describe, expect, it } from "vitest";
import { deriveReport } from "./helpers/contract-report-adapter.js";

/** A drawn Day by day list with one empty-day row per text; the derivation is asked about row `at`. */
const row = (texts: readonly string[], at: number): Element => {
  const list = document.createElement("div");
  list.className = "cal";
  let target: Element | undefined;
  for (const [i, text] of texts.entries()) {
    const item = document.createElement("div");
    item.className = "day";
    item.dataset.noCases = "true";
    const dn = document.createElement("div");
    dn.className = "dn";
    const value = document.createElement("data");
    value.textContent = text;
    dn.append(value);
    item.append(dn);
    list.append(item);
    if (i === at) target = value;
  }
  return target!;
};
const days = [{ date: "2025-06-01" }, { date: "2025-06-04" }];
const gap = (
  texts: readonly string[],
  at: number,
  later: unknown[] = [],
  over = days,
): string | null | undefined =>
  deriveReport("gapday", [over, later], [], undefined, row(texts, at));

describe("the gapday derivation", () => {
  it("gives each drawn empty day the day it must be, in order", () => {
    expect(gap(["2025-06-02", "2025-06-03"], 0)).toBe("2025-06-02");
    expect(gap(["2025-06-02", "2025-06-03"], 1)).toBe("2025-06-03");
  });
  it("leaves out a day a not-yet-in-force conversation holds", () => {
    expect(gap(["2025-06-03"], 0, [{ dated: { date: "2025-06-02" } }])).toBe(
      "2025-06-03",
    );
  });
  it("never yields a day that is not a calendar day, and an extra row has none", () => {
    const month = [{ date: "2025-06-30" }, { date: "2025-07-02" }];
    expect(gap(["2025-07-01"], 0, [], month)).toBe("2025-07-01");
    expect(gap(["2025-06-31", "2025-07-01"], 1, [], month)).toBeNull();
  });
});
