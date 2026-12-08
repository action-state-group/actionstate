// SPDX-License-Identifier: Apache-2.0
// capsule-viewer#1171: Technical details' time form and its wording.
import { describe, expect, it } from "vitest";
import GENERIC from "../src/wording/contract-report-generic.en.json" with { type: "json" };
import OUTCOMES from "../src/wording/contract-report-outcomes.en.json" with { type: "json" };
import EU from "../src/wording/contract-report-eu-ai-act.en.json" with { type: "json" };
import { sectionTime } from "../src/report-trust.js";

describe("sectionTime", () => {
  const at = new Date("2026-12-01T22:45:16Z");

  it("writes v15's form in UTC on a shared copy, without seconds", () => {
    expect(sectionTime(at, "shared")).toBe("Dec 1, 2026 · 10:45 PM UTC");
  });

  it("writes a private copy in the reader's own zone, named", () => {
    const zone = process.env["TZ"];
    try {
      process.env["TZ"] = "America/Los_Angeles";
      expect(sectionTime(at, "private")).toBe("Dec 1, 2026 · 2:45 PM PST");
      process.env["TZ"] = "America/Chicago";
      expect(sectionTime(at, "private")).toBe("Dec 1, 2026 · 4:45 PM CST");
    } finally {
      if (zone === undefined) delete process.env["TZ"];
      else process.env["TZ"] = zone;
    }
  });
});

describe("rung wording", () => {
  for (const pack of [GENERIC, OUTCOMES, EU]) {
    const entries: Record<string, string> = pack.entries;
    it(`${pack.id}: no issue numbers, and rung 9 asks`, () => {
      expect(entries["record.rung.6.check"]).toBe("not yet available");
      expect(entries["record.rung.8.check"]).toBe("not yet available");
      expect(entries["record.rung.9.check"]).toBe(
        "Ask for the cited record and its proof material.",
      );
    });
  }

  it("a bare bundle's rung 11 names no contract, Result or month", () => {
    for (const key of ["sub", "proves.own", "proves.shared"])
      expect(
        (GENERIC.entries as Record<string, string>)[`record.rung.11.${key}`],
      ).not.toMatch(/contract|Result|month/u);
  });
});
