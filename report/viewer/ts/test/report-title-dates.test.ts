// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1353: a report title on a phone never breaks inside a date ("2025-" / "11-03").
import { describe, expect, it } from "vitest";
import { titleParts } from "../src/title-dates.js";

describe("a report title's dates", () => {
  it("are each kept whole, the words around them left to wrap", () => {
    expect(titleParts("Outcomes — 2025-11-03 to 2025-11-09 (UTC)")).toEqual([
      { text: "Outcomes — ", date: false },
      { text: "2025-11-03", date: true },
      { text: " to ", date: false },
      { text: "2025-11-09", date: true },
      { text: " (UTC)", date: false },
    ]);
  });

  it("leaves a title with no date as one piece", () => {
    expect(titleParts("EU AI Act")).toEqual([
      { text: "EU AI Act", date: false },
    ]);
  });
});
