// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1171: Technical details' time form and its wording.
import { describe, expect, it } from "vitest";
import GENERIC from "../src/wording/contract-report-generic.en.json" with { type: "json" };
import OUTCOMES from "../src/wording/contract-report-outcomes.en.json" with { type: "json" };
import EU from "../src/wording/contract-report-eu-ai-act.en.json" with { type: "json" };
import { copyTime } from "../src/report-trust.js";
import { wordingProblems, wordsOf } from "../src/contract-report-wording.js";
import { sealedInstant } from "../src/evidence-graph-view.js";

describe("Technical details' times (R6)", () => {
  const at = new Date("2026-12-01T22:45:16Z");

  it("says a shared copy's time on a 24-hour clock in UTC, without seconds", () => {
    expect(copyTime(at, "shared")).toBe("Dec 1, 2026, 22:45 UTC");
  });

  it("writes a private copy in the reader's own zone, named", () => {
    const zone = process.env["TZ"];
    try {
      process.env["TZ"] = "America/Los_Angeles";
      expect(copyTime(at, "private")).toBe("Dec 1, 2026, 2:45 PM PST");
      process.env["TZ"] = "America/Chicago";
      expect(copyTime(at, "private")).toBe("Dec 1, 2026, 4:45 PM CST");
    } finally {
      if (zone === undefined) delete process.env["TZ"];
      else process.env["TZ"] = zone;
    }
  });
});

describe("sealedInstant", () => {
  it("refuses a time Date would move to another instant", () => {
    expect(sealedInstant("2026-02-31T14:45:00Z")).toBeUndefined();
    expect(sealedInstant("2026-02-01T24:00:00Z")).toBeUndefined();
    expect(sealedInstant("2026-02-01T23:60:00Z")).toBeUndefined();
    expect(sealedInstant("2026-02-01T14:45:00+02:00")?.toISOString()).toBe(
      "2026-02-01T12:45:00.000Z",
    );
  });
});

describe("rung wording", () => {
  for (const pack of [GENERIC, OUTCOMES, EU]) {
    const entries: Record<string, string> = pack.entries;
    it(`${pack.id}: no issue numbers, and rung 9 asks`, () => {
      expect(entries["record.rung.6.check"]).toBe(
        "This page did not compare this checkpoint with one the reader kept earlier.",
      );
      expect(entries["record.rung.8.check"]).toBe(
        "This page did not check who controls this key: it reads no controller record.",
      );
      expect(entries["record.rung.9.check"]).toBe(
        "Ask for the cited record and its proof material.",
      );
    });
  }

  it("a pack may not add a note under the rung 6 and 8 check lines (#2502)", () => {
    for (const pack of [GENERIC, OUTCOMES, EU])
      for (const n of [6, 8]) {
        const key = `record.rung.${n}.check.note`;
        expect(
          wordingProblems(
            {
              id: "test/note@1",
              locale: "en",
              entries: { [key]: "Controller verified." },
            },
            pack,
          ),
          key,
        ).toEqual([
          `test/note@1: ${key}: this rung's check line states what the page did not check and takes no note`,
        ]);
      }
  });

  it("a pack still carrying the earlier rung 6 and 8 text passes and renders the new default (#2502)", () => {
    for (const pack of [GENERIC, OUTCOMES, EU]) {
      const earlier = {
        id: "test/earlier@1",
        locale: "en",
        entries: {
          "record.rung.6.check": "Not available in the tools yet.",
          "record.rung.8.check": "Not available in the tools yet.",
        },
      };
      expect(wordingProblems(earlier, pack)).toEqual([]);
      const words = wordsOf(pack, { pack: earlier });
      expect(words.t("record.rung.6.check")).toBe(
        pack.entries["record.rung.6.check"],
      );
      expect(words.t("record.rung.8.check")).toBe(
        pack.entries["record.rung.8.check"],
      );
    }
  });

  it("a bare bundle's rung 11 names no contract, Result or month", () => {
    for (const key of ["sub", "proves.own", "proves.shared"])
      expect(
        (GENERIC.entries as Record<string, string>)[`record.rung.11.${key}`],
      ).not.toMatch(/contract|Result|month/u);
  });
});
