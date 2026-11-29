// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// A receipt on a copy its builder made to send says its times in UTC, so the
// recipient reads the times the sender saw (capsule-viewer#618,
// evidencebook#1156); an own copy says them in the reader's zone.

import { afterEach, describe, expect, it } from "vitest";
import {
  FIXTURES,
  drawPage,
  moduleRegions,
  type Carrier,
  type Fixture,
} from "./helpers/receipt-deal-v1-pages.js";

const fixture = FIXTURES.find((f) => f.name === "ruled-dispute")!;

async function read(
  zone: string,
  copy: "shared" | undefined,
  carrier: Carrier = null,
): Promise<{ times: string[]; text: string }> {
  process.env["TZ"] = zone;
  const given: Fixture = {
    ...fixture,
    options: () => ({
      ...(fixture.options?.() ?? {}),
      ...(copy === undefined ? {} : { trust: { copy } }),
    }),
  };
  const regions = moduleRegions(await drawPage(given, carrier));
  expect(regions).toHaveLength(3);
  return {
    times: regions.flatMap((r) =>
      [...r.querySelectorAll("[data-time]")].map((n) => n.textContent ?? ""),
    ),
    text: regions.map((r) => r.textContent ?? "").join("\n"),
  };
}

/** Every time the page says anywhere (the core's lines beside the module's), in document order. */
async function allTimes(
  zone: string,
  copy: "shared" | undefined,
  base: Fixture,
  report?: () => Record<string, unknown>,
): Promise<string[]> {
  process.env["TZ"] = zone;
  const given: Fixture = {
    ...base,
    report: report ?? base.report,
    options: () => ({
      ...(base.options?.() ?? {}),
      ...(copy === undefined ? {} : { trust: { copy } }),
    }),
  };
  const root = await drawPage(given, null);
  return [...root.querySelectorAll("[data-time]")].map(
    (n) => n.textContent ?? "",
  );
}

const ZONE = process.env["TZ"];
afterEach(() => {
  if (ZONE === undefined) delete process.env["TZ"];
  else process.env["TZ"] = ZONE;
});

describe("receipt times on a sent copy", () => {
  it("a shared copy prints the same named-UTC times in UTC and Tokyo, and names no other zone", async () => {
    const utc = await read("UTC", "shared");
    const tokyo = await read("Asia/Tokyo", "shared");
    expect(utc.times.length).toBeGreaterThan(0);
    expect(tokyo.times).toEqual(utc.times);
    for (const time of utc.times) expect(time).toMatch(/ UTC$/u);
    expect(tokyo.text).not.toMatch(/GMT\+9/u);
  });

  it("the same copy without trust.copy still prints the reader's zone, so the test can tell them apart", async () => {
    const utc = await read("UTC", undefined);
    const tokyo = await read("Asia/Tokyo", undefined);
    expect(tokyo.times).not.toEqual(utc.times);
    expect(tokyo.times.join(" ")).toMatch(/GMT\+9/u);
  });

  it("a receipt carried in a shared report keeps the flag", async () => {
    const utc = await read("UTC", "shared", "report");
    const tokyo = await read("Asia/Tokyo", "shared", "report");
    expect(tokyo.times).toEqual(utc.times);
    expect(tokyo.text).not.toMatch(/GMT\+9/u);
  });

  it("the core's own countersigned-copy and witness lines on a receipt page read in UTC too, and in the reader's zone on an own copy", async () => {
    const countersigned = FIXTURES.find(
      (f) => f.name === "countersigned/same-checkpoint+copy",
    )!;
    const keep = FIXTURES.find((f) => f.name === "keep-copy")!;
    const witnessed = (): Record<string, unknown> => {
      const report = keep.report();
      (report["extensions"] as Record<string, unknown>[]).find(
        (e) => e["kind"] === "x-deal-v1",
      )!["witnessed"] = {
        status: "verified",
        witness: "W",
        at: "2026-11-25T14:41:19Z",
      };
      return report;
    };
    for (const [base, report] of [
      [countersigned, undefined],
      [keep, witnessed],
    ] as const) {
      const utc = await allTimes("UTC", "shared", base, report);
      const tokyo = await allTimes("Asia/Tokyo", "shared", base, report);
      expect(utc.length, base.name).toBeGreaterThan(0);
      expect(tokyo, base.name).toEqual(utc);
      for (const time of tokyo) expect(time, base.name).toMatch(/ UTC$/u);
      const own = await allTimes("Asia/Tokyo", undefined, base, report);
      expect(own.join(" "), base.name).toMatch(/GMT\+9/u);
    }
  });
});
