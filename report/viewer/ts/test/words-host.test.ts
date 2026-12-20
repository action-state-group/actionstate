// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The words a host can print (capsule-viewer#845): the receipt model and each term's shown status, the time form, and the
// command that prints them. The status is tested against the page drawn from the same record.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { plainTime } from "../src/plain-time.js";
import { receiptModel } from "../src/receipt.js";
import {
  ARD_RUN,
  FIXTURES,
  drawPage,
} from "./helpers/receipt-deal-v1-pages.js";
import { run } from "../src/words-cli.js";

const DATA = resolve(process.cwd(), "..", "tests", "testdata", "receipt");
const read = (name: string): Record<string, unknown> =>
  JSON.parse(readFileSync(resolve(DATA, name), "utf8")) as Record<
    string,
    unknown
  >;

describe("plainTime: one fixed form, the zone named by the caller", () => {
  const ms = Date.UTC(2026, 10, 25, 18, 16, 32);
  it("says the same instant in the zone it is given", () => {
    expect(plainTime(ms, "UTC")).toBe("2026-11-25 18:16:32 UTC");
    expect(plainTime(ms, "America/Chicago")).toBe("2026-11-25 12:16:32 CST");
    expect(plainTime(Date.UTC(2026, 6, 1, 17, 0, 0), "America/Chicago")).toBe(
      "2026-07-01 12:00:00 CDT",
    );
  });
  it("uses the 24-hour clock at midnight", () => {
    expect(plainTime(Date.UTC(2026, 0, 1, 0, 5, 9), "UTC")).toBe(
      "2026-01-01 00:05:09 UTC",
    );
  });
  it("keeps four digits of year and refuses a year that has not", () => {
    expect(plainTime(Date.UTC(2026, 0, 1), "Pacific/Kiritimati")).toBe(
      "2026-01-01 14:00:00 GMT+14",
    );
    expect(() => plainTime(-62135596800000, "UTC")).toThrow(RangeError);
    expect(() => plainTime(253402300800000, "UTC")).toThrow(RangeError);
    expect(plainTime(Date.UTC(1000, 0, 2), "UTC")).toBe(
      "1000-01-02 00:00:00 UTC",
    );
  });
  it("refuses an unknown zone or a non-time, never the machine's zone", () => {
    expect(() => plainTime(ms, "Nowhere/Land")).toThrow();
    expect(() => plainTime(Number.NaN, "UTC")).toThrow(RangeError);
  });
});

describe("receiptModel: the model the page draws from, and each term's shown status", () => {
  it("is JSON, and on every deal fixture its shown statuses are the page's own, term by term", async () => {
    let checkedRows = 0;
    for (const f of [...FIXTURES, ...ARD_RUN]) {
      const out = await receiptModel(f.bundle(), {
        verifierReport: f.report(),
      });
      if (out.result.kind !== "checked") continue;
      expect(JSON.parse(JSON.stringify(out)), f.name).toEqual(out);
      document.body.replaceChildren();
      const page = await drawPage(f, null);
      for (const row of out.rows) {
        const el = page.querySelector(`[data-row-term="${row.term}"]`);
        if (el === null) continue;
        expect(el.getAttribute("data-row-shown"), `${f.name} ${row.term}`).toBe(
          row.shown,
        );
        expect(el.getAttribute("data-row-status")).toBe(row.status);
        checkedRows++;
      }
    }
    expect(checkedRows).toBeGreaterThan(10);
  });
  it("says Payment recorded for a settled term the report still has waiting", async () => {
    const f = ARD_RUN.find((x) => x.name === "ard-run/alder-clean")!;
    const out = await receiptModel(f.bundle(), { verifierReport: f.report() });
    expect(out.rows.map((r) => [r.shown, r.words])).toContainEqual([
      "payment_recorded",
      "Payment recorded",
    ]);
  });
  it("is null with the page's own reason when nothing is drawn", async () => {
    const out = await receiptModel({ not: "a bundle" });
    expect(out.model).toBeNull();
    expect(out.result.kind).not.toBe("checked");
    expect(out.rows).toEqual([]);
  });
});

describe("the command", () => {
  it("prints the counts line and the time", async () => {
    expect(
      await run([
        "counts",
        "--reader",
        "owner",
        "--of",
        "3",
        "--not-met",
        "0",
        "--open",
        "2",
      ]),
    ).toBe("3 deals, 0 not met, 2 not final yet");
    expect(
      await run([
        "time",
        "--zone",
        "America/Chicago",
        "--iso",
        "2026-11-25T18:16:32Z",
      ]),
    ).toBe("2026-11-25 12:16:32 CST");
  });
  it("prints a receipt model from a file", async () => {
    const out = JSON.parse(
      await run([
        "receipt-model",
        resolve(DATA, "bilateral-settled-keep.bundle.json"),
        "--verify",
        resolve(DATA, "bilateral-settled-keep.verify.json"),
      ]),
    ) as { result: { kind: string } };
    expect(out.result.kind).toBe("checked");
  });
  it("refuses a time with no offset, never reading it in the machine's zone", async () => {
    await expect(
      run(["time", "--zone", "UTC", "--iso", "2026-11-25T18:16:32"]),
    ).rejects.toThrow(/offset/);
    expect(
      await run([
        "time",
        "--zone",
        "UTC",
        "--iso",
        "2026-11-25T18:16:32+01:00",
      ]),
    ).toBe("2026-11-25 17:16:32 UTC");
  });
  it("is strict about every input", async () => {
    const bad = (a: string[]) => expect(run(a)).rejects.toThrow();
    await bad(["time", "--zone", "UTC"]);
    await bad(["time", "--zone", "UTC", "--ms", ""]);
    await bad(["time", "--zone", "UTC", "--ms", "1.5"]);
    await bad([
      "time",
      "--zone",
      "UTC",
      "--ms",
      "0",
      "--iso",
      "2026-11-25T18:16:32Z",
    ]);
    await bad(["time", "--zone", "UTC", "--iso", "2026-02-30T00:00:00Z"]);
    await bad(["time", "--zone", "UTC", "--iso", "2026-11-25 18:16:32Z"]);
    await bad(["time", "--zone", "UTC", "--iso", "2025-02-29T12:00:00Z"]);
    expect(
      await run(["time", "--zone", "UTC", "--iso", "2024-02-29T12:00:00Z"]),
    ).toBe("2024-02-29 12:00:00 UTC");
    expect(
      await run(["time", "--zone", "UTC", "--iso", "9999-12-30T23:59:59Z"]),
    ).toBe("9999-12-30 23:59:59 UTC");
    await bad(["time", "--zone", "UTC", "--iso", "9999-12-31T00:00:00Z"]);
    await bad([
      "counts",
      "--reader",
      "owner",
      "--of",
      "9007199254740993",
      "--not-met",
      "0",
      "--open",
      "0",
    ]);
  });
  it("refuses a bad call with its usage", async () => {
    await expect(run(["nope"])).rejects.toThrow(/usage/);
    await expect(run(["counts", "--reader", "x"])).rejects.toThrow();
  });
});
