// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// The Origin label and the case-set notice's "added later" sentence are written
// from the same fields (`backfillOnly`, `sourceBackfillOnly`), so they cannot
// disagree (#2416 B). One fixture renders both.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { renderPageNotices } from "../src/page-notices.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function page(mark: {
  backfillOnly?: true;
  sourceBackfillOnly?: true;
  own?: number;
}): Promise<{ origin: string[]; notice: string }> {
  const name = "airline-case-set-week";
  const { after } = renderPageNotices({
    caseSet: { cases: [{ line: "case 1" }], limit: "Limit.", ...mark },
  });
  document.body.innerHTML = after;
  const main = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    testdata(`${name}.bundle.json`),
    main,
    undefined,
    testdata(`${name}.options.json`),
  );
  const origin = [...main.querySelectorAll(".cv-label")]
    .map((e) => e.textContent ?? "")
    .filter((t) => t.startsWith("Origin"));
  return {
    origin,
    notice: document.querySelector(".aac-banner[data-case-set]")!.textContent!,
  };
}

describe("the Origin label follows the case-set notice", () => {
  it("every case holds imported records: the chip says Includes, the notice says every case holds some", async () => {
    const { origin, notice } = await page({ sourceBackfillOnly: true, own: 2 });
    expect(origin).toEqual([
      "Origin Includes imported records (holder's mark)",
    ]);
    expect(notice).toContain("Every case holds records the holder marks");
  });
  it("every case is imported: the chip says Imported", async () => {
    const { origin } = await page({ backfillOnly: true });
    expect(origin).toEqual(["Origin Imported records (holder's mark)"]);
  });
  it("no mark in the notice: no chip", async () => {
    expect((await page({})).origin).toEqual([]);
  });
});
